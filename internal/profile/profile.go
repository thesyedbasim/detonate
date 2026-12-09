// Package profile holds behavior profiles: the set of normalized features one
// package version showed, plus the stable/flaky split across repeated runs.
package profile

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

// SchemaVersion changes whenever the meaning of features changes, so old
// profiles are never silently compared with new ones.
const SchemaVersion = 1

// Origin values. Dependencies are "dep:<name>".
const (
	OriginTool    = "tool"    // npm or the harness itself, never scored
	OriginSelf    = "self"    // the package under test
	OriginUnknown = "unknown" // seen, but not attributable to a process (e.g. proxy events)
)

// Feature is one normalized behavior.
type Feature struct {
	Phase  string `json:"phase"`
	Origin string `json:"origin"`
	ID     string `json:"id"` // e.g. "file.read:credential:~/.npmrc"
	// Evidence points at the raw event that produced the feature ("run1.jsonl#42").
	// It is not part of the identity: the same behavior in two runs is one feature.
	Evidence string `json:"evidence"`
}

// Key is the feature's identity for set operations.
func (f Feature) Key() string { return f.Phase + "|" + f.Origin + "|" + f.ID }

// Profile is the behavior of one package version.
type Profile struct {
	SchemaVersion int    `json:"schema_version"`
	Package       string `json:"package"`
	Version       string `json:"version"`
	Runs          int    `json:"runs"`
	// BehaviorHash is a hash of the stable feature keys only: identical
	// behavior gives an identical hash, whatever the evidence pointers say.
	BehaviorHash string    `json:"behavior_hash"`
	Features     []Feature `json:"features"`        // stable set: seen in every run
	Flaky        []Feature `json:"flaky,omitempty"` // seen in some runs only
}

// Dedupe sorts features by key and keeps the first occurrence of each key
// (so evidence points at the earliest event). Presence, not counts.
func Dedupe(fs []Feature) []Feature {
	seen := make(map[string]bool, len(fs))
	out := make([]Feature, 0, len(fs))
	for _, f := range fs {
		if !seen[f.Key()] {
			seen[f.Key()] = true
			out = append(out, f)
		}
	}
	SortFeatures(out)
	return out
}

// SortFeatures orders features by phase, origin, id.
func SortFeatures(fs []Feature) {
	slices.SortFunc(fs, func(a, b Feature) int { return cmp.Compare(a.Key(), b.Key()) })
}

// Build makes a profile from the feature sets of N runs of the same version.
// Stable = intersection (in every run). Flaky = union minus intersection.
// Flaky behavior is kept for the report but never scored.
func Build(pkg, version string, runs [][]Feature) Profile {
	p := Profile{SchemaVersion: SchemaVersion, Package: pkg, Version: version, Runs: len(runs)}
	count := map[string]int{}
	first := map[string]Feature{}
	for _, run := range runs {
		for _, f := range Dedupe(run) {
			if _, ok := first[f.Key()]; !ok {
				first[f.Key()] = f
			}
			count[f.Key()]++
		}
	}
	for key, n := range count {
		if n == len(runs) {
			p.Features = append(p.Features, first[key])
		} else {
			p.Flaky = append(p.Flaky, first[key])
		}
	}
	if p.Features == nil {
		p.Features = []Feature{}
	}
	SortFeatures(p.Features)
	SortFeatures(p.Flaky)
	p.BehaviorHash = hashKeys(p.Features)
	return p
}

func hashKeys(fs []Feature) string {
	var b strings.Builder
	for _, f := range fs {
		b.WriteString(f.Key())
		b.WriteByte('\n')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// KeySet returns the keys of the given features (stable and, if asked, flaky).
func (p Profile) KeySet(includeFlaky bool) map[string]Feature {
	m := make(map[string]Feature, len(p.Features)+len(p.Flaky))
	for _, f := range p.Features {
		m[f.Key()] = f
	}
	if includeFlaky {
		for _, f := range p.Flaky {
			m[f.Key()] = f
		}
	}
	return m
}

// FileStem is the name the sandbox gives a version's files. A scoped package
// name contains "/", which a file name cannot.
func FileStem(pkg, version string) string {
	return strings.ReplaceAll(pkg+"-"+version, "/", "__")
}

// Marshal returns canonical JSON: same profile, same bytes.
func (p Profile) Marshal() ([]byte, error) {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Load reads a profile file and checks its schema version.
func Load(path string) (Profile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, err
	}
	var p Profile
	if err := json.Unmarshal(b, &p); err != nil {
		return Profile{}, fmt.Errorf("%s: %w", path, err)
	}
	if p.SchemaVersion != SchemaVersion {
		return Profile{}, fmt.Errorf("%s: schema_version %d, this build expects %d", path, p.SchemaVersion, SchemaVersion)
	}
	return p, nil
}
