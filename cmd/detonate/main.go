// Command detonate analyzes raw sandbox event logs.
//
//	detonate profile [-o out.json] RUN.jsonl...        build one version's profile from its runs
//	detonate translate ... RAW.json                    eBPF observer output to a raw event log
//	detonate compare [-json] -new NEW.json -baseline OLD.json [-baseline OLDER.json ...]
//	detonate site -in RESULTS_DIR -o OUT_DIR           static HTML pages from saved reports
//
// The sandbox that produces the logs arrives in M2; until then the logs are
// the hand-written ones in internal/analyze/testdata/cases.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/thesyedbasim/detonate/internal/analyze"
	"github.com/thesyedbasim/detonate/internal/event"
	"github.com/thesyedbasim/detonate/internal/observe"
	"github.com/thesyedbasim/detonate/internal/profile"
	"github.com/thesyedbasim/detonate/internal/score"
	"github.com/thesyedbasim/detonate/internal/sinkhole"
	"github.com/thesyedbasim/detonate/internal/site"
)

const usage = `usage:
  detonate profile [-o out.json] RUN.jsonl...
  detonate translate -package P -version V -run N -home H -app-dir A [-honeytoken PATH=NAME ...] [-o out.jsonl] RAW.json
  detonate compare [-json] -new NEW.json -baseline OLD.json [-baseline OLDER.json ...]
  detonate site -in RESULTS_DIR -o OUT_DIR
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
	case "translate":
		err = cmdTranslate(os.Args[2:])
	case "compare":
		var flagged bool
		flagged, err = cmdCompare(os.Args[2:])
		if err == nil && flagged {
			os.Exit(1) // non-zero on Flag, so scripts and CI can react
		}
	case "site":
		err = cmdSite(os.Args[2:])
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

func cmdSite(args []string) error {
	fs := flag.NewFlagSet("site", flag.ExitOnError)
	in := fs.String("in", "", "folder with *.report.json, *.profile.json and run logs")
	out := fs.String("o", "", "folder to write the HTML pages into")
	fs.Parse(args)
	if *in == "" || *out == "" {
		return fmt.Errorf("need -in and -o")
	}
	pages, err := site.Build(*in)
	if err != nil {
		return err
	}
	return site.Write(*out, pages)
}

func cmdTranslate(args []string) error {
	fs := flag.NewFlagSet("translate", flag.ExitOnError)
	m := event.Meta{}
	fs.StringVar(&m.Package, "package", "", "package name")
	fs.StringVar(&m.Version, "version", "", "package version")
	fs.IntVar(&m.Run, "run", 1, "run number")
	fs.StringVar(&m.Home, "home", "", "home directory inside the sandbox")
	fs.StringVar(&m.AppDir, "app-dir", "", "app directory inside the sandbox")
	out := fs.String("o", "", "write the log here instead of stdout")
	var tokens list
	fs.Var(&tokens, "honeytoken", "planted fake-secret file as PATH=NAME (repeatable)")
	sinkLog := fs.String("sinkhole-log", "", "JSON Lines written by cmd/sinkhole during the run")
	sinkIP := fs.String("sinkhole-ip", "", "the sinkhole's address")
	pkgJSON := fs.String("package-json", "", "package.json of the version under test (for lifecycle scripts)")
	observer := fs.String("observer", "ebpf", "what produced the input: ebpf or gvisor")
	selfTest := fs.Int("selftest", 0, "fail unless the observer self-test with this many actions was fully recorded")
	selfTestRuns := fs.Int("selftest-runs", 2, "how many times the self-test ran")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("need exactly one RAW.json input")
	}
	if len(tokens) > 0 {
		m.Honeytokens = map[string]string{}
		for _, t := range tokens {
			p, n, ok := strings.Cut(t, "=")
			if !ok {
				return fmt.Errorf("bad -honeytoken %q, want PATH=NAME", t)
			}
			m.Honeytokens[p] = n
		}
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	opt := observe.Options{Meta: m, SinkIP: *sinkIP, SelfTest: *selfTest, SelfTestRuns: *selfTestRuns}
	if *sinkLog != "" {
		if opt.Sinkhole, err = readSinkhole(*sinkLog); err != nil {
			return err
		}
	}
	if *pkgJSON != "" {
		b, err := os.ReadFile(*pkgJSON)
		if err != nil {
			return err
		}
		var p struct {
			Scripts map[string]string `json:"scripts"`
		}
		if err := json.Unmarshal(b, &p); err != nil {
			return fmt.Errorf("%s: %w", *pkgJSON, err)
		}
		opt.Scripts = p.Scripts
	}
	translate, ok := map[string]func(io.Reader, observe.Options) (event.Log, error){
		"ebpf": observe.Translate, "gvisor": observe.TranslateGVisor,
	}[*observer]
	if !ok {
		return fmt.Errorf("unknown -observer %q", *observer)
	}
	log, err := translate(f, opt)
	if err != nil {
		return err
	}
	b, err := event.Marshal(log)
	if err != nil {
		return err
	}
	if *out == "" {
		_, err = os.Stdout.Write(b)
		return err
	}
	return os.WriteFile(*out, b, 0o644)
}

func readSinkhole(path string) ([]sinkhole.Record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []sinkhole.Record
	dec := json.NewDecoder(f)
	for dec.More() {
		var r sinkhole.Record
		if err := dec.Decode(&r); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, r)
	}
	return out, nil
}
