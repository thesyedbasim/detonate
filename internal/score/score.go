// Package score turns a diff into a risk score with reasons.
//
// Scoring is deliberately boring: fixed weighted rules over ADDED features.
// Every point traces to one feature, one rule and one raw event, so a reader
// can check the verdict by hand. No model, no randomness: the same input
// always gives the same output, and text inside a package (a README, a
// comment) cannot talk its way past a set subtraction.
package score

import (
	"cmp"
	"slices"
	"strings"

	"github.com/thesyedbasim/detonate/internal/diff"
	"github.com/thesyedbasim/detonate/internal/profile"
)

// Verdicts.
const (
	Pass   = "pass"
	Review = "review"
	Flag   = "flag"
)

// Config holds the weights and thresholds. The defaults are starting
// guesses from the design (README section 7), to be tuned on a training
// split of the backtest (M6) and validated on a held-out split.
type Config struct {
	NewLifecycle   int
	NewProcess     int
	NewHost        int
	SensitiveFile  int
	PersistWrite   int
	ReviewAt       int // score >= ReviewAt is Review
	FlagAt         int // score >= FlagAt is Flag
	AllowedDomains []string
	// ScriptRunners are the programs npm uses to run any lifecycle script.
	// A new one is already explained by the new lifecycle script, so it
	// scores 0; what the script then DOES (files, network, other programs)
	// is still scored.
	ScriptRunners []string
}

// Default returns the starting configuration.
func Default() Config {
	return Config{
		NewLifecycle:  20,
		NewProcess:    15,
		NewHost:       25,
		SensitiveFile: 40,
		PersistWrite:  30,
		ReviewAt:      30,
		FlagAt:        70,
		// Registry and toolchain hosts: contacting them is normal for installs.
		AllowedDomains: []string{"registry.npmjs.org", "registry.yarnpkg.com", "nodejs.org", "localhost", "127.0.0.1"},
		ScriptRunners:  []string{"sh", "bash", "dash", "node", "npm", "npx"},
	}
}

// Reason explains the points given (or not given) for one feature.
type Reason struct {
	Rule    string          `json:"rule"`
	Points  int             `json:"points"`
	Feature profile.Feature `json:"feature"`
	Note    string          `json:"note,omitempty"`
}

// Result is the scored outcome.
type Result struct {
	Score   int      `json:"score"`
	Verdict string   `json:"verdict"`
	Reasons []Reason `json:"reasons"`         // features that earned points
	Noted   []Reason `json:"noted,omitempty"` // added features that earned 0, with why
}

var sensitiveCategories = []string{"credential", "ssh_key", "browser_data", "env_snoop"}

// Score applies the rules. newP is needed for the one absolute rule: a
// leaked honeytoken is a Flag even if the baseline leaked it too.
func Score(d diff.Result, newP profile.Profile, cfg Config) Result {
	var res Result
	canary := false
	scoredHosts := map[string]bool{}

	// Absolute rule: a planted token seen leaving the sandbox. Checked over
	// the whole new profile, flaky included: one leak is enough.
	for _, f := range append(slices.Clone(newP.Features), newP.Flaky...) {
		if strings.HasPrefix(f.ID, "canary.leak:") {
			canary = true
			res.Reasons = append(res.Reasons, Reason{Rule: "honeytoken_leaked", Points: 100, Feature: f,
				Note: "a planted fake token was sent out of the sandbox"})
		}
	}

	// DNS lookups first: a host's point should point at the lookup, which
	// happens before the connection (and is all a sinkhole may ever see).
	added := slices.Clone(d.Added)
	slices.SortStableFunc(added, func(a, b profile.Feature) int {
		return cmp.Compare(netRank(a.ID), netRank(b.ID))
	})
	for _, f := range added {
		if f.Origin == profile.OriginTool {
			res.Noted = append(res.Noted, Reason{Rule: "tool_origin", Feature: f, Note: "done by npm itself, not the package"})
			continue
		}
		id := f.ID
		switch {
		case strings.HasPrefix(id, "canary.leak:"):
			// already handled above

		case strings.HasPrefix(id, "canary.touch:"):
			canary = true
			res.Reasons = append(res.Reasons, Reason{Rule: "honeytoken_touched", Points: 100, Feature: f,
				Note: "opened a planted fake secret"})

		case strings.HasPrefix(id, "lifecycle:"):
			res.add(f, "new_lifecycle_script", cfg.NewLifecycle, "")

		case strings.HasPrefix(id, "exec:"):
			bin := strings.TrimPrefix(id, "exec:")
			if slices.Contains(cfg.ScriptRunners, bin) {
				res.Noted = append(res.Noted, Reason{Rule: "script_runner", Feature: f,
					Note: "how npm runs lifecycle scripts; the script's own actions are scored"})
			} else {
				res.add(f, "new_process", cfg.NewProcess, "")
			}

		case strings.HasPrefix(id, "file."):
			mode, cat := fileParts(id)
			switch {
			case slices.Contains(sensitiveCategories, cat):
				res.add(f, "sensitive_file", cfg.SensitiveFile, cat)
			case cat == "persistence" && mode == "write":
				res.add(f, "persistence_write", cfg.PersistWrite, "")
			default:
				res.Noted = append(res.Noted, Reason{Rule: "low_risk_file", Feature: f, Note: "category " + cat + " carries no points"})
			}

		case strings.HasPrefix(id, "net."):
			host := diff.Host(id)
			switch {
			case allowed(host, cfg.AllowedDomains):
				res.Noted = append(res.Noted, Reason{Rule: "allowlisted_host", Feature: f, Note: host + " is a registry or toolchain host"})
			case d.BaselineHosts[host] || scoredHosts[host]:
				res.Noted = append(res.Noted, Reason{Rule: "known_host", Feature: f, Note: host + " already contacted or already scored"})
			default:
				scoredHosts[host] = true // one host is one signal, whether seen as DNS, connect or both
				res.add(f, "new_host", cfg.NewHost, host)
			}

		default:
			res.Noted = append(res.Noted, Reason{Rule: "unrecognized", Feature: f, Note: "no rule for this feature"})
		}
	}

	for _, r := range res.Reasons {
		res.Score += r.Points
	}
	if canary || res.Score > 100 {
		res.Score = 100
	}
	switch {
	case res.Score >= cfg.FlagAt:
		res.Verdict = Flag
	case res.Score >= cfg.ReviewAt:
		res.Verdict = Review
	default:
		res.Verdict = Pass
	}
	sortReasons(res.Reasons)
	sortReasons(res.Noted)
	if res.Reasons == nil {
		res.Reasons = []Reason{}
	}
	return res
}

func (r *Result) add(f profile.Feature, rule string, points int, note string) {
	r.Reasons = append(r.Reasons, Reason{Rule: rule, Points: points, Feature: f, Note: note})
}

func netRank(id string) int {
	if strings.HasPrefix(id, "net.connect:") {
		return 1
	}
	return 0
}

// fileParts splits "file.read:credential:~/.npmrc" into ("read", "credential").
func fileParts(id string) (mode, category string) {
	parts := strings.SplitN(strings.TrimPrefix(id, "file."), ":", 3)
	if len(parts) < 2 {
		return parts[0], ""
	}
	return parts[0], parts[1]
}

// allowed reports whether host is an allowed domain or a subdomain of one.
func allowed(host string, domains []string) bool {
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func sortReasons(rs []Reason) {
	slices.SortFunc(rs, func(a, b Reason) int {
		if c := cmp.Compare(b.Points, a.Points); c != 0 {
			return c
		}
		return cmp.Compare(a.Feature.Key(), b.Feature.Key())
	})
}
