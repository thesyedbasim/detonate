package site

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thesyedbasim/detonate/internal/analyze"
	"github.com/thesyedbasim/detonate/internal/profile"
	"github.com/thesyedbasim/detonate/internal/score"
)

// Run `go test ./internal/site -update` (on the Mac) after an INTENDED change
// to the pages, then review the diff in git.
var update = flag.Bool("update", false, "rewrite golden files")

const cases = "../analyze/testdata/cases"

// results lays out a folder the way the sandbox does, from a saved case.
func results(t *testing.T, name, pkg, old, new string) string {
	t.Helper()
	dir := t.TempDir()
	copyFile := func(from, to string) {
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, to), b)
	}
	c := filepath.Join(cases, name)
	for _, v := range []string{old, new} {
		copyFile(filepath.Join(c, "golden", v+".profile.json"), pkg+"-"+v+".profile.json")
		copyFile(filepath.Join(c, v+".run1.jsonl"), v+".run1.jsonl")
	}
	copyFile(filepath.Join(c, "golden", "report.json"), name+".report.json")
	return dir
}

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGoldenPages(t *testing.T) {
	pages, err := Build(results(t, "reads-fake-npmrc", "env-config", "3.2.0", "3.2.1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 {
		t.Fatalf("want index and one release page, got %d pages", len(pages))
	}
	for name, got := range pages {
		path := filepath.Join("testdata", "golden", name)
		if *update {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, path, got)
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v (run with -update to create it)", err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from golden file; if intended, run with -update and review the diff", name)
		}
	}
}

// Everything on a page can be chosen by the package under test.
func TestHostileTextIsEscaped(t *testing.T) {
	const attack = `"><script>alert(1)</script>`
	dir := t.TempDir()
	run := []profile.Feature{}
	for _, id := range []string{"net.dns:" + attack, "exec:" + attack, "file.read:other:" + attack, "canary.leak:" + attack} {
		run = append(run, profile.Feature{Phase: "install", Origin: "dep:" + attack, ID: id, Evidence: "a.jsonl#1"})
	}
	newP := profile.Build("evil", "2.0.0", [][]profile.Feature{run})
	oldP := profile.Build("evil", "1.0.0", [][]profile.Feature{{}})
	rep, err := analyze.Compare(newP, []profile.Profile{oldP}, score.Default())
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "evil.report.json"), b)
	b, err = newP.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "evil-2.0.0.profile.json"), b)
	write(t, filepath.Join(dir, "a.jsonl"), []byte(`{"seq":1,"path":"<script>x</script>"}`+"\n"))

	pages, err := Build(dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, page := range pages {
		if bytes.Contains(page, []byte("<script")) {
			t.Errorf("%s contains an unescaped script tag", name)
		}
		if !bytes.Contains(page, []byte("&lt;script&gt;")) {
			t.Errorf("%s does not show the hostile text at all", name)
		}
	}
	// The baseline has no saved profile; the page says so instead of failing.
	if !strings.Contains(string(pages["evil-2.0.0.html"]), "No profile saved") {
		t.Error("missing baseline profile is not reported")
	}
}

func TestEvidenceStaysInResultsFolder(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "results")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "outside.jsonl"), []byte(`{"seq":1}`+"\n"))
	write(t, filepath.Join(dir, "inside.jsonl"), []byte(`{"seq":1}`+"\n"))
	c := logCache{dir: dir, files: map[string]map[int]string{}}
	for evidence, want := range map[string]string{
		"inside.jsonl#1":                  `{"seq":1}`,
		"inside.jsonl#2":                  "",
		"inside.jsonl":                    "",
		"../outside.jsonl#1":              "",
		root + "/outside.jsonl#1":         "",
		"not-a-log.txt#1":                 "",
		"missing.jsonl#1":                 "",
		"inside.jsonl#not-a-line-number1": "",
	} {
		if got := c.line(evidence); got != want {
			t.Errorf("line(%q) = %q, want %q", evidence, got, want)
		}
	}
}

func TestScopedPackage(t *testing.T) {
	dir := t.TempDir()
	b, err := profile.Build("@scope/name", "2.0.0", [][]profile.Feature{{}}).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "@scope__name-2.0.0.profile.json"), b)
	write(t, filepath.Join(dir, "x.report.json"), []byte(`{"package":"@scope/name","version":"2.0.0","verdict":"pass"}`))
	pages, err := Build(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pages["_scope_name-2.0.0.html"]; !ok {
		t.Error("no page for the scoped package")
	}
}

func TestBadInput(t *testing.T) {
	for name, content := range map[string]string{
		"no reports":     "",
		"not JSON":       "{",
		"not a report":   "{}",
		"path as a name": `{"package":"../x","version":"1"}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if content != "" {
				write(t, filepath.Join(dir, "x.report.json"), []byte(content))
			}
			if _, err := Build(dir); err == nil {
				t.Error("want an error")
			}
		})
	}
}
