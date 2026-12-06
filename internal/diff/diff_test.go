package diff

import (
	"testing"

	"github.com/thesyedbasim/detonate/internal/profile"
)

func prof(version string, stable []string, flaky ...string) profile.Profile {
	mk := func(ids []string) [][]profile.Feature {
		var fs []profile.Feature
		for _, id := range ids {
			fs = append(fs, profile.Feature{Phase: "install", Origin: "self", ID: id})
		}
		return [][]profile.Feature{fs}
	}
	p := profile.Build("pkg", version, mk(stable))
	for _, id := range flaky {
		p.Flaky = append(p.Flaky, profile.Feature{Phase: "install", Origin: "self", ID: id})
	}
	return p
}

func ids(fs []profile.Feature) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

func TestAddedRemovedUnchanged(t *testing.T) {
	v1 := prof("1", []string{"exec:sh", "lifecycle:postinstall", "net.dns:old.example"})
	v2 := prof("2", []string{"exec:sh", "lifecycle:postinstall", "exec:curl"})
	r := Compare(v2, v1)
	if got := ids(r.Added); len(got) != 1 || got[0] != "exec:curl" {
		t.Errorf("added = %v", got)
	}
	if got := ids(r.Removed); len(got) != 1 || got[0] != "net.dns:old.example" {
		t.Errorf("removed = %v", got)
	}
	if r.Unchanged != 2 {
		t.Errorf("unchanged = %d", r.Unchanged)
	}
}

// The telemetry example from README section 6: v1.1 skipped a host that
// v1.0 and v1.2 both contact. Previous-only flags it; the union does not.
func TestUnionBaselinePreventsFalseAlarm(t *testing.T) {
	v10 := prof("1.0", []string{"net.dns:telemetry.example"})
	v11 := prof("1.1", []string{})
	v12 := prof("1.2", []string{"net.dns:telemetry.example"})
	if got := ids(Compare(v12, v11).Added); len(got) != 1 {
		t.Fatalf("previous-only baseline should (wrongly) flag the host; added = %v", got)
	}
	if got := ids(Compare(v12, v11, v10).Added); len(got) != 0 {
		t.Errorf("union baseline should not flag a known host; added = %v", got)
	}
}

func TestFlakyHandling(t *testing.T) {
	base := prof("1", []string{"exec:sh"}, "net.dns:cdn.example")
	next := prof("2", []string{"exec:sh", "net.dns:cdn.example"}, "net.dns:retry.example")
	r := Compare(next, base)
	if len(r.Added) != 0 {
		t.Errorf("baseline flaky counts as known, new flaky is never added; added = %v", ids(r.Added))
	}
}

func TestHost(t *testing.T) {
	for id, want := range map[string]string{
		"net.dns:a.example":             "a.example",
		"net.connect:a.example:443":     "a.example",
		"net.connect:203.0.113.7:8080":  "203.0.113.7",
		"file.read:credential:~/.npmrc": "",
	} {
		if got := Host(id); got != want {
			t.Errorf("Host(%q) = %q, want %q", id, got, want)
		}
	}
}
