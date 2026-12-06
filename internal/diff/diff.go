// Package diff compares a new version's profile with its baseline.
//
// Diff is set subtraction. Each package is its own baseline: behavior that
// the package always had (even scary-looking behavior) is not a signal; only
// behavior it starts doing is.
package diff

import (
	"strings"

	"github.com/thesyedbasim/detonate/internal/profile"
)

// Result of comparing a new profile with its baseline.
type Result struct {
	Added     []profile.Feature `json:"added"`   // stable in the new version, absent from every baseline version: scored
	Removed   []profile.Feature `json:"removed"` // in the most recent baseline, gone now: reported, never scored
	Unchanged int               `json:"unchanged"`
	// BaselineHosts is every network host the baseline contacted, so scoring
	// can tell "new host" from "known host, new port".
	BaselineHosts map[string]bool `json:"-"`
}

// Compare diffs newP against baselines (most recent first).
//
// The baseline is the UNION of all given versions, stable and flaky features
// included: a telemetry call that happened to be skipped in the previous
// version must not look new. The new version's flaky features are never
// "added": behavior must show up in every run to count.
func Compare(newP profile.Profile, baselines ...profile.Profile) Result {
	base := map[string]bool{}
	r := Result{BaselineHosts: map[string]bool{}}
	for _, b := range baselines {
		for key, f := range b.KeySet(true) {
			base[key] = true
			if h := Host(f.ID); h != "" {
				r.BaselineHosts[h] = true
			}
		}
	}
	for _, f := range newP.Features {
		if base[f.Key()] {
			r.Unchanged++
		} else {
			r.Added = append(r.Added, f)
		}
	}
	if len(baselines) > 0 {
		now := newP.KeySet(true)
		for _, f := range baselines[0].Features {
			if _, ok := now[f.Key()]; !ok {
				r.Removed = append(r.Removed, f)
			}
		}
	}
	profile.SortFeatures(r.Added)
	profile.SortFeatures(r.Removed)
	if r.Added == nil {
		r.Added = []profile.Feature{}
	}
	if r.Removed == nil {
		r.Removed = []profile.Feature{}
	}
	return r
}

// Host returns the network host a feature refers to, or "" if it is not a
// network feature. "net.connect:sink.example:443" -> "sink.example".
func Host(id string) string {
	switch {
	case strings.HasPrefix(id, "net.dns:"):
		return strings.TrimPrefix(id, "net.dns:")
	case strings.HasPrefix(id, "net.connect:"):
		hp := strings.TrimPrefix(id, "net.connect:")
		if i := strings.LastIndex(hp, ":"); i >= 0 {
			return hp[:i]
		}
		return hp
	}
	return ""
}
