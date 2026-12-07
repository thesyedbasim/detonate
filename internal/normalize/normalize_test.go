package normalize

import (
	"testing"

	"github.com/thesyedbasim/detonate/internal/event"
)

var meta = event.Meta{
	Package: "left-pad", Version: "1.0.0", Run: 1,
	Home: "/home/sandbox", AppDir: "/home/sandbox/app",
	Honeytokens: map[string]string{"/home/sandbox/.npmrc": "npmrc"},
}

// One process started by the package's lifecycle script (pid 300), so file
// and network events from pid 300 are attributed to the package ("self").
var scriptExec = event.Event{Seq: 1, Kind: event.KindExec, Phase: event.PhaseInstall, PID: 300, PPID: 100,
	Binary: "/bin/sh", Cwd: "/home/sandbox/app/node_modules/left-pad"}

func TestSingleEvents(t *testing.T) {
	cases := []struct {
		name string
		ev   event.Event
		want []string // feature keys, sorted; empty means dropped
	}{
		{"credential read is kept with its path",
			open("/home/sandbox/.aws/credentials", "read"),
			[]string{"install|self|file.read:credential:~/.aws/credentials"}},
		{"honeytoken read also emits a canary feature",
			open("/home/sandbox/.npmrc", "read"),
			[]string{"install|self|canary.touch:npmrc", "install|self|file.read:credential:~/.npmrc"}},
		{"system library read is dropped as noise",
			open("/usr/lib/node_modules/npm/index.js", "read"),
			nil},
		{"system write is kept: writing under /usr is unusual",
			open("/usr/local/bin/helper", "write"),
			[]string{"install|self|file.write:system:/usr/local/bin/helper"}},
		{"own-package file collapses to its category",
			open("/home/sandbox/app/node_modules/left-pad/lib/index.js", "read"),
			[]string{"install|self|file.read:package_own"}},
		{"random tmp name collapses to its category",
			open("/tmp/npm-91234-7f3a9c2e1b/out.bin", "write"),
			[]string{"install|self|file.write:tmp"}},
		{"another process's environment is env_snoop, pid templated",
			open("/proc/4711/environ", "read"),
			[]string{"install|self|file.read:env_snoop:/proc/<N>/environ"}},
		{"shell rc write is persistence",
			open("/home/sandbox/.bashrc", "write"),
			[]string{"install|self|file.write:persistence:~/.bashrc"}},
		{"authorized_keys write is persistence, not just ssh_key",
			open("/home/sandbox/.ssh/authorized_keys", "write"),
			[]string{"install|self|file.write:persistence:~/.ssh/authorized_keys"}},
		{"ssh private key read",
			open("/home/sandbox/.ssh/id_ed25519", "read"),
			[]string{"install|self|file.read:ssh_key:~/.ssh/id_ed25519"}},
		{"~/.npm cache is not confused with ~/.npmrc",
			open("/home/sandbox/.npm/_cacache/index-v5/ab/cd", "write"),
			[]string{"install|self|file.write:cache"}},
		{"hex in a kept path becomes <RAND>",
			open("/home/sandbox/.config/app-3f9a2b7c11/token", "read"),
			[]string{"install|self|file.read:home:~/.config/app-<RAND>/token"}},
		{"dns host is lowercased, trailing dot removed",
			event.Event{Seq: 2, Kind: event.KindDNS, Phase: event.PhaseInstall, PID: 300, Host: "Evil.Example."},
			[]string{"install|self|net.dns:evil.example"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev := tc.ev
			if ev.Seq < 2 {
				ev.Seq = 2
			}
			got := keysWithout(Normalize(event.Log{Source: "t", Meta: meta, Events: []event.Event{scriptExec, ev}}),
				"install|self|exec:sh")
			if !equal(got, tc.want) {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}

func TestOrigins(t *testing.T) {
	events := []event.Event{
		// npm itself: pid 100, started in the app dir -> install root -> tool
		{Seq: 1, Kind: event.KindExec, Phase: event.PhaseInstall, PID: 100, PPID: 1, Binary: "/usr/bin/node", Cwd: "/home/sandbox/app"},
		{Seq: 2, Kind: event.KindOpen, Phase: event.PhaseInstall, PID: 100, Path: "/home/sandbox/.npmrc", Mode: "read"},
		// a dependency's lifecycle script (scoped package)
		{Seq: 3, Kind: event.KindExec, Phase: event.PhaseInstall, PID: 200, PPID: 100, Binary: "/bin/sh", Cwd: "/home/sandbox/app/node_modules/@acme/helper"},
		// its child inherits the origin even though its cwd says nothing
		{Seq: 4, Kind: event.KindExec, Phase: event.PhaseInstall, PID: 201, PPID: 200, Binary: "/usr/bin/curl", Cwd: "/tmp"},
		// the package's own script, nested under the dependency's node_modules
		{Seq: 5, Kind: event.KindExec, Phase: event.PhaseInstall, PID: 300, PPID: 100, Binary: "/bin/sh", Cwd: "/home/sandbox/app/node_modules/x/node_modules/left-pad"},
		// import phase: the harness's node runs require(); unseen pid -> self
		{Seq: 6, Kind: event.KindOpen, Phase: event.PhaseImport, PID: 900, Path: "/home/sandbox/.npmrc", Mode: "read"},
	}
	got := keys(Normalize(event.Log{Source: "t", Meta: meta, Events: events}))
	want := []string{
		"import|self|canary.touch:npmrc",
		"import|self|file.read:credential:~/.npmrc",
		"install|dep:@acme/helper|exec:curl",
		"install|dep:@acme/helper|exec:sh",
		"install|self|exec:sh",
		"install|tool|canary.touch:npmrc",
		"install|tool|exec:node",
		"install|tool|file.read:credential:~/.npmrc",
	}
	if !equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestConnectNamedByDNSAnswer(t *testing.T) {
	events := []event.Event{
		scriptExec,
		{Seq: 2, Kind: event.KindDNS, Phase: event.PhaseInstall, PID: 300, Host: "sink.example", Answers: []string{"10.99.0.53"}},
		{Seq: 3, Kind: event.KindConnect, Phase: event.PhaseInstall, PID: 300, Addr: "10.99.0.53", Port: 443},
		{Seq: 4, Kind: event.KindConnect, Phase: event.PhaseInstall, PID: 300, Addr: "203.0.113.7", Port: 8080},
	}
	got := keysWithout(Normalize(event.Log{Source: "t", Meta: meta, Events: events}), "install|self|exec:sh")
	want := []string{
		"install|self|net.connect:203.0.113.7:8080",
		"install|self|net.connect:sink.example:443",
		"install|self|net.dns:sink.example",
	}
	if !equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestEvidencePointsAtFirstEvent(t *testing.T) {
	events := []event.Event{scriptExec, open("/home/sandbox/.bashrc", "write"), open("/home/sandbox/.bashrc", "write")}
	events[1].Seq, events[2].Seq = 7, 9
	for _, f := range Normalize(event.Log{Source: "run1.jsonl", Meta: meta, Events: events}) {
		if f.ID == "file.write:persistence:~/.bashrc" && f.Evidence != "run1.jsonl#7" {
			t.Errorf("evidence = %s, want run1.jsonl#7", f.Evidence)
		}
	}
}

func open(p, mode string) event.Event {
	return event.Event{Seq: 2, Kind: event.KindOpen, Phase: event.PhaseInstall, PID: 300, Path: p, Mode: mode}
}

// A downloaded binary with a random name must not look new in every run.
func TestExecRandomNameCollapses(t *testing.T) {
	got := Normalize(event.Log{Meta: event.Meta{Package: "p", Version: "1", Home: "/h", AppDir: "/h/app"},
		Events: []event.Event{{Seq: 1, Kind: event.KindExec, Phase: event.PhaseInstall, PID: 1, Binary: "/tmp/x/tool-9f8e7d6c5b4a"}}})
	if len(got) != 1 || got[0].ID != "exec:tool-<RAND>" {
		t.Errorf("got %+v", got)
	}
}
