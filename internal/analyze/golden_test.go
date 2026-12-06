package analyze

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/thesyedbasim/detonate/internal/profile"
	"github.com/thesyedbasim/detonate/internal/score"
)

// Run `go test ./internal/analyze -update` (on the Mac: the VM mount is
// read-only) to rewrite the golden files after an INTENDED change, then
// review the diff in git before committing.
var update = flag.Bool("update", false, "rewrite golden files")

// Each directory in testdata/cases is one scenario:
//
//	<version>.run<N>.jsonl  raw event logs, hand-written
//	expect.json             verdict and score decided by hand, before running
//	golden/                 generated profiles and report; any change shows in git
//
// The highest version is the new one; the others are its baseline.
func TestGoldenCases(t *testing.T) {
	dirs, err := filepath.Glob("testdata/cases/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases found: %v", err)
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) { runCase(t, dir) })
	}
}

type expectation struct {
	Verdict   string `json:"verdict"`
	Score     int    `json:"score"`
	KnownMiss bool   `json:"known_miss"`
	Why       string `json:"why"`
}

func runCase(t *testing.T, dir string) {
	byVersion := map[string][]string{}
	logs, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	for _, l := range logs {
		v := strings.SplitN(filepath.Base(l), ".run", 2)[0]
		byVersion[v] = append(byVersion[v], l)
	}
	versions := make([]string, 0, len(byVersion))
	for v := range byVersion {
		versions = append(versions, v)
	}
	slices.SortFunc(versions, compareVersions)
	if len(versions) < 2 {
		t.Fatalf("need at least two versions, have %v", versions)
	}

	profiles := map[string]profile.Profile{}
	for _, v := range versions {
		slices.Sort(byVersion[v])
		p, err := ProfileFromLogs(byVersion[v]...)
		if err != nil {
			t.Fatal(err)
		}
		profiles[v] = p
		golden(t, filepath.Join(dir, "golden", v+".profile.json"), mustMarshal(t, p))
	}

	newV := versions[len(versions)-1]
	var baselines []profile.Profile
	for i := len(versions) - 2; i >= 0; i-- { // most recent first
		baselines = append(baselines, profiles[versions[i]])
	}
	rep, err := Compare(profiles[newV], baselines, score.Default())
	if err != nil {
		t.Fatal(err)
	}
	golden(t, filepath.Join(dir, "golden", "report.json"), mustJSON(t, rep))
	golden(t, filepath.Join(dir, "golden", "report.txt"), []byte(rep.Text()))

	var want expectation
	b, err := os.ReadFile(filepath.Join(dir, "expect.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if rep.Verdict != want.Verdict || rep.Score != want.Score {
		t.Errorf("got %s %d, expected %s %d (%s)\n%s", rep.Verdict, rep.Score, want.Verdict, want.Score, want.Why, rep.Text())
	}
}

// golden compares got with the file, or rewrites the file with -update.
func golden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from golden file; if the change is intended, run with -update and review the git diff\n--- got ---\n%s", path, got)
	}
}

func mustMarshal(t *testing.T, p profile.Profile) []byte {
	b, err := p.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustJSON(t *testing.T, v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// compareVersions orders dotted numeric versions (1.10.0 after 1.9.0).
func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x - y
		}
	}
	return 0
}
