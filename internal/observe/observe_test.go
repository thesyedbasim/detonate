package observe

import (
	"strings"
	"testing"

	"github.com/thesyedbasim/detonate/internal/event"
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
