// Package analyze wires the pure stages together:
//
//	raw logs --normalize--> features --profile.Build--> profile (stable set)
//	profile + baseline profiles --diff--> added/removed --score--> report
package analyze

import (
	"fmt"
	"strings"

	"github.com/thesyedbasim/detonate/internal/diff"
	"github.com/thesyedbasim/detonate/internal/event"
	"github.com/thesyedbasim/detonate/internal/normalize"
	"github.com/thesyedbasim/detonate/internal/profile"
	"github.com/thesyedbasim/detonate/internal/score"
)

// ProfileFromLogs builds one version's profile from its N run logs.
func ProfileFromLogs(paths ...string) (profile.Profile, error) {
	if len(paths) == 0 {
		return profile.Profile{}, fmt.Errorf("no run logs given")
	}
	var runs [][]profile.Feature
	var first event.Meta
	for i, p := range paths {
		log, err := event.ReadFile(p)
		if err != nil {
			return profile.Profile{}, err
		}
		if i == 0 {
			first = log.Meta
		} else if log.Meta.Package != first.Package || log.Meta.Version != first.Version {
			return profile.Profile{}, fmt.Errorf("%s is %s@%s, expected %s@%s: all runs must be the same version",
				p, log.Meta.Package, log.Meta.Version, first.Package, first.Version)
		}
		runs = append(runs, normalize.Normalize(log))
	}
	return profile.Build(first.Package, first.Version, runs), nil
}

// Report is the full outcome of comparing one version with its baseline.
type Report struct {
	Package   string            `json:"package"`
	Version   string            `json:"version"`
	Baseline  []string          `json:"baseline_versions"`
	Score     int               `json:"score"`
	Verdict   string            `json:"verdict"`
	Reasons   []score.Reason    `json:"reasons"`
	Noted     []score.Reason    `json:"noted,omitempty"`
	Added     []profile.Feature `json:"added"`
	Removed   []profile.Feature `json:"removed"`
	Unchanged int               `json:"unchanged"`
	Flaky     []profile.Feature `json:"flaky_ignored,omitempty"`
}

// Compare scores newP against baselines (most recent first).
func Compare(newP profile.Profile, baselines []profile.Profile, cfg score.Config) (Report, error) {
	for _, b := range baselines {
		if b.Package != newP.Package {
			return Report{}, fmt.Errorf("baseline is %s, new version is %s", b.Package, newP.Package)
		}
	}
	d := diff.Compare(newP, baselines...)
	s := score.Score(d, newP, cfg)
	r := Report{
		Package: newP.Package, Version: newP.Version, Baseline: []string{},
		Score: s.Score, Verdict: s.Verdict, Reasons: s.Reasons, Noted: s.Noted,
		Added: d.Added, Removed: d.Removed, Unchanged: d.Unchanged, Flaky: newP.Flaky,
	}
	for _, b := range baselines {
		r.Baseline = append(r.Baseline, b.Version)
	}
	return r, nil
}

// Text renders the report for a terminal. Every scored line shows its
// evidence pointer so a reader can open the raw event behind each point.
func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s@%s vs %s\n", r.Package, r.Version, strings.Join(r.Baseline, ", "))
	fmt.Fprintf(&b, "verdict: %s (score %d)\n", strings.ToUpper(r.Verdict), r.Score)
	if len(r.Reasons) > 0 {
		b.WriteString("\npoints:\n")
		for _, x := range r.Reasons {
			fmt.Fprintf(&b, "  +%-3d %-20s %s [%s, %s]  evidence %s\n",
				x.Points, x.Rule, x.Feature.ID, x.Feature.Phase, x.Feature.Origin, x.Feature.Evidence)
		}
	}
	if len(r.Noted) > 0 {
		b.WriteString("\nnew but not scored:\n")
		for _, x := range r.Noted {
			fmt.Fprintf(&b, "  %s [%s, %s]: %s\n", x.Feature.ID, x.Feature.Phase, x.Feature.Origin, x.Note)
		}
	}
	if len(r.Removed) > 0 {
		b.WriteString("\nremoved (not scored):\n")
		for _, f := range r.Removed {
			fmt.Fprintf(&b, "  %s [%s, %s]\n", f.ID, f.Phase, f.Origin)
		}
	}
	if len(r.Flaky) > 0 {
		b.WriteString("\nflaky, ignored (not seen in every run):\n")
		for _, f := range r.Flaky {
			fmt.Fprintf(&b, "  %s [%s, %s]\n", f.ID, f.Phase, f.Origin)
		}
	}
	fmt.Fprintf(&b, "\n%d unchanged features\n", r.Unchanged)
	return b.String()
}
