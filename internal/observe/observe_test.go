package observe

import (
	"fmt"
	"strings"
	"testing"

	"github.com/thesyedbasim/detonate/internal/event"
	"github.com/thesyedbasim/detonate/internal/sinkhole"
)

func rec(data string) string {
	b := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\t", `\t`, "\n", `\n`).Replace(data)
	return `{"type": "printf", "data": "` + b + `"}` + "\n"
}

func TestTranslate(t *testing.T) {
	in := `{"type": "attached_probes", "data": {"probes": 3}}` + "\n" +
		// out of time order on purpose: bpftrace merges per-CPU buffers
		rec("X\t60\t10\t/usr/local/bin/sh\n") + rec("R\t61\t10\t-2\n") + // failed PATH attempt
		rec("R\t101\t10\t0\n") +
		rec("E\t100\t10\t/home/node/app/node_modules/x/package.json\n") +
		rec("O\t300\t11\t0\t/home/node/.npmrc\n") +
		rec("F\t50\t1\t10\n") +
		rec("X\t100\t10\t/usr/bin/sh\n") +
		rec("A\t100\t10\t2\tnpm install x\n") + rec("A\t100\t10\t0\tsh\n") + rec("A\t100\t10\t1\t-c\n") + rec("A\t100\t10\t3\t\n") + rec("A\t100\t10\t4\tNODE_VERSION=22\n") +
		rec("O\t310\t11\t65\t/home/node/app/out.txt\n") +
		rec("C\t320\t11\t4\t203.0.113.9\t80\n") +
		rec("C\t321\t11\t4\t0.0.0.0\t0\n") + // dropped: no port
		rec("X\t900\t20\t/usr/local/bin/node\n") +
		rec("A\t900\t20\t0\tnode\n") + rec("A\t900\t20\t1\t-e\n") + rec("A\t900\t20\t2\trequire(\"x\")\n") +
		rec("O\t910\t20\t0\t/home/node/app/node_modules/x/index.js\n") +
		`{"type": "lost_events", "data": {"events": 0}}` + "\n"
	log, err := Translate(strings.NewReader(in), Options{Meta: event.Meta{Package: "x", Version: "1", Home: "/home/node", AppDir: "/home/node/app"}})
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		kind  event.Kind
		phase event.Phase
		key   string
	}
	exp := []want{
		{event.KindExec, event.PhaseInstall, "/usr/bin/sh"},
		{event.KindOpen, event.PhaseInstall, "/home/node/.npmrc"},
		{event.KindOpen, event.PhaseInstall, "/home/node/app/out.txt"},
		{event.KindConnect, event.PhaseInstall, "203.0.113.9"},
		{event.KindExec, event.PhaseImport, "/usr/local/bin/node"},
		{event.KindOpen, event.PhaseImport, "/home/node/app/node_modules/x/index.js"},
	}
	if len(log.Events) != len(exp) {
		t.Fatalf("got %d events, want %d: %+v", len(log.Events), len(exp), log.Events)
	}
	for i, w := range exp {
		e := log.Events[i]
		key := e.Binary + e.Path + e.Addr
		if e.Seq != i+1 || e.Kind != w.kind || e.Phase != w.phase || key != w.key {
			t.Errorf("event %d = %+v, want %+v", i, e, w)
		}
	}
	if got := log.Events[0].Cwd; got != "/home/node/app/node_modules/x" {
		t.Errorf("exec cwd = %q, want the package dir from npm_package_json", got)
	}
	if got := log.Events[0].PPID; got != 1 {
		t.Errorf("exec ppid = %d, want 1 from the fork record", got)
	}
	if got := log.Events[2].Mode; got != "write" {
		t.Errorf("flags 65 (O_WRONLY|O_CREAT) mode = %q, want write", got)
	}
	if got := log.Events[1].Mode; got != "read" {
		t.Errorf("flags 0 mode = %q, want read", got)
	}
	if got := strings.Join(log.Events[0].Argv, "|"); got != "sh|-c|npm install x" {
		t.Errorf("argv = %q (cut at the first empty entry, so no environment leaks in)", got)
	}
}

func TestTranslateBadJSON(t *testing.T) {
	if _, err := Translate(strings.NewReader("not json\n"), Options{}); err == nil {
		t.Fatal("want error for malformed line")
	}
}

func TestTranslateSinkholeAndLifecycle(t *testing.T) {
	in := rec("C\t100\t7\t4\t10.99.0.53\t53\n") + // resolver connect: used for the pid, then dropped
		rec("C\t300\t7\t4\t10.99.0.53\t443\n")
	log, err := Translate(strings.NewReader(in), Options{
		SinkIP:  "10.99.0.53",
		Scripts: map[string]string{"postinstall": "node p.js", "test": "ignored"},
		Sinkhole: []sinkhole.Record{
			{TS: 200, Kind: "dns", Host: "sink.example", Port: 53},
			{TS: 350, Kind: "http", Host: "sink.example", Port: 443},
			{TS: 360, Kind: "leak", Host: "sink.example", Port: 443, Token: "github_token"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, e := range log.Events {
		if e.Seq != i+1 {
			t.Errorf("seq %d at index %d", e.Seq, i)
		}
		got = append(got, fmt.Sprintf("%s %s pid=%d %s%s%s%s", e.Kind, e.Phase, e.PID, e.Script, e.Host, e.Addr, e.Token))
	}
	want := []string{
		"lifecycle static pid=0 postinstall",
		"dns install pid=7 sink.example",
		"connect install pid=7 10.99.0.53",
		"canary_leak install pid=7 sink.examplegithub_token",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSelfTest(t *testing.T) {
	exec := func(ts, pid int, bin string, argv ...string) string {
		out := rec(fmt.Sprintf("X\t%d\t%d\t%s\n", ts, pid, bin))
		for i, a := range argv {
			out += rec(fmt.Sprintf("A\t%d\t%d\t%d\t%s\n", ts, pid, i, a))
		}
		return out
	}
	probe := exec(10, 5, "/usr/local/bin/node", "node", "/tmp/detonate-selftest.js", "1") +
		rec("O\t11\t5\t0\t/tmp/.detonate-selftest-0\n") +
		rec("F\t12\t5\t6\n") + exec(13, 6, "/bin/true", "/bin/true") +
		rec("C\t14\t5\t4\t127.0.0.1\t9\n")
	work := exec(20, 7, "/usr/local/bin/npm", "npm", "install") +
		exec(30, 8, "/usr/local/bin/node", "node", "-e", "require(\"x\")")
	opt := Options{SelfTest: 1, SelfTestRuns: 1}

	log, err := Translate(strings.NewReader(probe+work), opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Events) != 2 || log.Events[0].Seq != 1 || log.Events[1].Seq != 2 {
		t.Errorf("self-test events must be removed and the rest renumbered: %+v", log.Events)
	}
	lossy := strings.Replace(probe, rec("O\t11\t5\t0\t/tmp/.detonate-selftest-0\n"), "", 1)
	if _, err := Translate(strings.NewReader(lossy+work), opt); err == nil {
		t.Error("a lost open must fail the run")
	}
	if _, err := Translate(strings.NewReader(work), opt); err == nil {
		t.Error("a missing self-test must fail the run")
	}
	if _, err := Translate(strings.NewReader(probe), opt); err == nil {
		t.Error("missing install and import must fail the run")
	}
}

func TestTranslateGVisor(t *testing.T) {
	in := `{"ts":1,"kind":"open","pid":2,"path":"/home/node/.npmrc","flags":65}
{"ts":10,"kind":"exec","pid":5,"path":"/usr/local/bin/node","argv":["node","/tmp/detonate-selftest.js","1"]}
{"ts":11,"kind":"open","pid":5,"path":"/tmp/.detonate-selftest-0"}
{"ts":12,"kind":"clone","pid":5,"child":6}
{"ts":13,"kind":"exec","pid":6,"path":"/bin/true","argv":["/bin/true"]}
{"ts":14,"kind":"connect","pid":5,"addr":"127.0.0.1","port":9}
{"ts":20,"kind":"exec","pid":7,"path":"/usr/local/bin/npm","argv":["npm","install"],"cwd":"/home/node/app"}
{"ts":30,"kind":"exec","pid":8,"path":"/usr/local/bin/node","argv":["node","-e","require(\"x\")"]}
`
	log, err := TranslateGVisor(strings.NewReader(in), Options{SelfTest: 1, SelfTestRuns: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(log.Events) != 2 || log.Events[0].Cwd != "/home/node/app" || log.Events[1].Phase != event.PhaseImport {
		t.Errorf("want only npm and the import (setup and self-test removed): %+v", log.Events)
	}
	if _, err := TranslateGVisor(strings.NewReader(`{"ts":1,"kind":"open","pid":1,"path":"/a","dropped":3}`), Options{}); err == nil {
		t.Error("dropped messages must fail the run")
	}
}
