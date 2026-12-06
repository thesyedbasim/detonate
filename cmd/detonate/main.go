// Command detonate analyzes raw sandbox event logs.
//
//	detonate profile [-o out.json] RUN.jsonl...        build one version's profile from its runs
//	detonate compare [-json] -new NEW.json -baseline OLD.json [-baseline OLDER.json ...]
//
// The sandbox that produces the logs arrives in M2; until then the logs are
// the hand-written ones in internal/analyze/testdata/cases.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/thesyedbasim/detonate/internal/analyze"
	"github.com/thesyedbasim/detonate/internal/profile"
	"github.com/thesyedbasim/detonate/internal/score"
)

const usage = `usage:
  detonate profile [-o out.json] RUN.jsonl...
  detonate compare [-json] -new NEW.json -baseline OLD.json [-baseline OLDER.json ...]
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "profile":
		err = cmdProfile(os.Args[2:])
	case "compare":
		var flagged bool
		flagged, err = cmdCompare(os.Args[2:])
		if err == nil && flagged {
			os.Exit(1) // non-zero on Flag, so scripts and CI can react
		}
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "detonate:", err)
		os.Exit(2)
	}
}

func cmdProfile(args []string) error {
	fs := flag.NewFlagSet("profile", flag.ExitOnError)
	out := fs.String("o", "", "write the profile here instead of stdout")
	fs.Parse(args)
	p, err := analyze.ProfileFromLogs(fs.Args()...)
	if err != nil {
		return err
	}
	b, err := p.Marshal()
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = os.Stdout.Write(b)
		return err
	}
	return os.WriteFile(*out, b, 0o644)
}

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func cmdCompare(args []string) (flagged bool, err error) {
	fs := flag.NewFlagSet("compare", flag.ExitOnError)
	newPath := fs.String("new", "", "profile of the new version")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	var basePaths list
	fs.Var(&basePaths, "baseline", "profile of a previous version, most recent first (repeatable)")
	fs.Parse(args)
	if *newPath == "" || len(basePaths) == 0 {
		return false, fmt.Errorf("need -new and at least one -baseline")
	}
	newP, err := profile.Load(*newPath)
	if err != nil {
		return false, err
	}
	var baselines []profile.Profile
	for _, p := range basePaths {
		b, err := profile.Load(p)
		if err != nil {
			return false, err
		}
		baselines = append(baselines, b)
	}
	rep, err := analyze.Compare(newP, baselines, score.Default())
	if err != nil {
		return false, err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(rep)
	} else {
		_, err = fmt.Print(rep.Text())
	}
	return rep.Verdict == score.Flag, err
}
