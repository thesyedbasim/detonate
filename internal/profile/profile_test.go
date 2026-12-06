package profile

import "testing"

func f(id string) Feature {
	return Feature{Phase: "install", Origin: OriginSelf, ID: id, Evidence: "x"}
}

func TestBuildStableAndFlaky(t *testing.T) {
	runs := [][]Feature{
		{f("exec:node"), f("net.dns:a.example"), f("net.dns:retry.example")},
		{f("exec:node"), f("net.dns:a.example")},
		{f("net.dns:a.example"), f("exec:node"), f("exec:node")}, // order and duplicates must not matter
	}
	p := Build("pkg", "1.0.0", runs)
	if got := keys(p.Features); !equal(got, []string{"install|self|exec:node", "install|self|net.dns:a.example"}) {
		t.Errorf("stable = %v", got)
	}
	if got := keys(p.Flaky); !equal(got, []string{"install|self|net.dns:retry.example"}) {
		t.Errorf("flaky = %v", got)
	}
}

func TestOriginIsPartOfIdentity(t *testing.T) {
	tool := Feature{Phase: "install", Origin: OriginTool, ID: "file.read:credential:~/.npmrc"}
	self := Feature{Phase: "install", Origin: OriginSelf, ID: "file.read:credential:~/.npmrc"}
	if got := Dedupe([]Feature{tool, self}); len(got) != 2 {
		t.Fatalf("npm reading ~/.npmrc must not hide the package reading it; got %d features", len(got))
	}
}

func TestBehaviorHashIgnoresEvidenceAndOrder(t *testing.T) {
	a := Build("p", "1", [][]Feature{{{Phase: "install", Origin: "self", ID: "exec:sh", Evidence: "run1.jsonl#3"}, f("exec:node")}})
	b := Build("p", "1", [][]Feature{{f("exec:node"), {Phase: "install", Origin: "self", ID: "exec:sh", Evidence: "run7.jsonl#9"}}})
	if a.BehaviorHash != b.BehaviorHash {
		t.Errorf("same behavior, different hash: %s vs %s", a.BehaviorHash, b.BehaviorHash)
	}
	c := Build("p", "1", [][]Feature{{f("exec:node")}})
	if a.BehaviorHash == c.BehaviorHash {
		t.Error("different behavior, same hash")
	}
}

func keys(fs []Feature) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Key())
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
