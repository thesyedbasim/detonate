package score

import (
	"testing"

	"github.com/thesyedbasim/detonate/internal/diff"
	"github.com/thesyedbasim/detonate/internal/profile"
)

func feat(origin, id string) profile.Feature {
	return profile.Feature{Phase: "install", Origin: origin, ID: id, Evidence: "run1.jsonl#1"}
}

func run(base []profile.Feature, added ...profile.Feature) Result {
	b := profile.Build("p", "1", [][]profile.Feature{base})
	n := profile.Build("p", "2", [][]profile.Feature{append(append([]profile.Feature{}, base...), added...)})
	return Score(diff.Compare(n, b), n, Default())
}

func TestRules(t *testing.T) {
	cases := []struct {
		name    string
		base    []profile.Feature
		added   []profile.Feature
		score   int
		verdict string
	}{
		{"nothing new", []profile.Feature{feat("self", "exec:sh")}, nil, 0, Pass},
		// README worked example: 20 + 25 + 40 = 85
		{"worked example", nil, []profile.Feature{
			feat("self", "lifecycle:postinstall"),
			feat("self", "net.dns:evil.example"),
			feat("self", "file.read:credential:~/.aws/credentials")}, 85, Flag},
		{"postinstall that only prints: the shell is not scored twice", nil, []profile.Feature{
			feat("self", "lifecycle:postinstall"), feat("self", "exec:sh")}, 20, Pass},
		{"curl to a new host", []profile.Feature{feat("self", "lifecycle:postinstall")}, []profile.Feature{
			feat("self", "exec:curl"), feat("self", "net.dns:sink.example"), feat("self", "net.connect:sink.example:80")}, 40, Review},
		{"new port on a known host is not a new host",
			[]profile.Feature{feat("self", "net.connect:cdn.example:443")},
			[]profile.Feature{feat("self", "net.connect:cdn.example:8443")}, 0, Pass},
		{"allowlisted registry", nil, []profile.Feature{feat("self", "net.dns:registry.npmjs.org")}, 0, Pass},
		{"persistence write", nil, []profile.Feature{feat("self", "file.write:persistence:~/.bashrc")}, 30, Review},
		{"persistence read scores nothing", nil, []profile.Feature{feat("self", "file.read:persistence:~/.bashrc")}, 0, Pass},
		{"tmp write scores nothing", nil, []profile.Feature{feat("self", "file.write:tmp")}, 0, Pass},
		{"npm itself is never scored", nil, []profile.Feature{feat("tool", "net.dns:weird.example"), feat("tool", "canary.touch:npmrc")}, 0, Pass},
		{"dependency behavior is scored and attributed", nil, []profile.Feature{
			feat("dep:helper", "exec:curl"), feat("dep:helper", "net.dns:x.example")}, 40, Review},
		{"honeytoken touched jumps to 100", nil, []profile.Feature{feat("self", "canary.touch:npmrc")}, 100, Flag},
		{"sum is capped at 100", nil, []profile.Feature{
			feat("self", "file.read:credential:~/.npmrc"), feat("self", "file.read:ssh_key:~/.ssh/id_rsa"),
			feat("self", "file.read:env_snoop:/proc/<N>/environ")}, 100, Flag},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := run(tc.base, tc.added...)
			if r.Score != tc.score || r.Verdict != tc.verdict {
				t.Errorf("got %d %s, want %d %s; reasons %+v", r.Score, r.Verdict, tc.score, tc.verdict, r.Reasons)
			}
			for _, reason := range r.Reasons {
				if reason.Feature.Evidence == "" {
					t.Errorf("reason %s has no evidence pointer", reason.Rule)
				}
			}
		})
	}
}

// A leak is never legitimate, so it flags even when the baseline leaked too
// (it would mean the baseline was already compromised) and even when flaky.
func TestLeakIsAbsolute(t *testing.T) {
	leak := profile.Feature{Phase: "import", Origin: "unknown", ID: "canary.leak:github_token"}
	b := profile.Build("p", "1", [][]profile.Feature{{leak}})
	n := profile.Build("p", "2", [][]profile.Feature{{leak}})
	if r := Score(diff.Compare(n, b), n, Default()); r.Verdict != Flag {
		t.Errorf("leak present in both versions: got %s", r.Verdict)
	}
	n2 := profile.Build("p", "2", [][]profile.Feature{{}})
	n2.Flaky = []profile.Feature{leak}
	if r := Score(diff.Compare(n2, b), n2, Default()); r.Verdict != Flag {
		t.Errorf("flaky leak: got %s", r.Verdict)
	}
}
