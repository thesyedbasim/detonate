// Package site turns saved results into static HTML pages. It only reads what
// the pipeline already wrote; it never detects or scores anything.
//
// Package names, file paths, host names and log lines come from the package
// under test, so all of them are untrusted text. They reach a page only
// through html/template, which escapes them, and every page forbids scripts.
package site

import (
	"bufio"
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/thesyedbasim/detonate/internal/analyze"
	"github.com/thesyedbasim/detonate/internal/diff"
	"github.com/thesyedbasim/detonate/internal/profile"
)

//go:embed pages.tmpl
var pagesTmpl string

var tmpl = template.Must(template.New("site").Parse(pagesTmpl))

// release is one compared version: a row on the index and a page of its own.
type release struct {
	analyze.Report
	File    string
	Domains []string
	Secrets []string
	Points  []point
	Flaky   []profile.Feature
	Runs    int
	Seen    []version // the new version first, then each baseline
}

type point struct {
	Rule     string
	Points   int
	Note     string
	Feature  profile.Feature
	RawEvent string // the log line the evidence points at, if the log is there
}

// version is everything one version was seen doing.
type version struct {
	Version string
	New     bool
	Missing bool    // no profile file for this baseline
	Package []group // the package and its dependencies
	Tool    []group // npm and the harness
}

type group struct {
	Title string
	Items []item
}

type item struct {
	profile.Feature
	Added bool // not in any baseline
	Flaky bool // seen in some runs only
}

// Build reads every *.report.json in dir, with the profiles and run logs next
// to it, and returns the pages as file name to content.
func Build(dir string) (map[string][]byte, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.report.json"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no *.report.json files in %s", dir)
	}
	logs := logCache{dir: dir, files: map[string]map[int]string{}}
	var releases []release
	for _, p := range paths {
		r, err := load(dir, p, &logs)
		if err != nil {
			return nil, err
		}
		releases = append(releases, r)
	}
	// Riskiest first.
	slices.SortFunc(releases, func(a, b release) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Package, b.Package), cmp.Compare(a.Version, b.Version))
	})

	pages := map[string][]byte{}
	render := func(file, name string, data any) error {
		if _, taken := pages[file]; taken {
			return fmt.Errorf("two reports would both write %s", file)
		}
		var b bytes.Buffer
		if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
			return err
		}
		pages[file] = b.Bytes()
		return nil
	}
	if err := render("index.html", "index", releases); err != nil {
		return nil, err
	}
	for _, r := range releases {
		if err := render(r.File, "release", r); err != nil {
			return nil, err
		}
	}
	return pages, nil
}

// Write saves the pages into dir, creating it if needed.
func Write(dir string, pages map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, b := range pages {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func load(dir, path string, logs *logCache) (release, error) {
	var r release
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r.Report); err != nil {
		return r, fmt.Errorf("%s: %w", path, err)
	}
	if r.Package == "" || r.Version == "" {
		return r, fmt.Errorf("%s: not a report: no package or version", path)
	}
	r.File = fileName(r.Package, r.Version)

	newP, err := loadProfile(dir, r.Package, r.Version)
	if err != nil {
		return r, err
	}
	r.Runs, r.Flaky = newP.Runs, newP.Flaky
	r.Domains, r.Secrets = domains(newP), secrets(newP)

	for _, x := range r.Reasons {
		r.Points = append(r.Points, point{Rule: x.Rule, Points: x.Points, Note: x.Note, Feature: x.Feature,
			RawEvent: logs.line(x.Feature.Evidence)})
	}

	added := map[string]bool{}
	for _, f := range r.Added {
		added[f.Key()] = true
	}
	seen := describe(newP, added)
	seen.New = true
	r.Seen = []version{seen}
	for _, v := range r.Baseline {
		p, err := loadProfile(dir, r.Package, v)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			r.Seen = append(r.Seen, version{Version: v, Missing: true})
		case err != nil:
			return r, err
		default:
			r.Seen = append(r.Seen, describe(p, nil))
		}
	}
	return r, nil
}

// loadProfile finds <package>-<version>.profile.json, the sandbox's naming.
func loadProfile(dir, pkg, ver string) (profile.Profile, error) {
	name := pkg + "-" + ver + ".profile.json"
	if filepath.Base(name) != name {
		return profile.Profile{}, fmt.Errorf("unsupported package or version name %q %q", pkg, ver)
	}
	return profile.Load(filepath.Join(dir, name))
}

var unsafeInName = regexp.MustCompile(`[^A-Za-z0-9._-]`)

func fileName(pkg, ver string) string {
	return unsafeInName.ReplaceAllString(pkg+"-"+ver, "_") + ".html"
}

// domains lists the hosts the package (not npm) asked for or connected to.
func domains(p profile.Profile) []string {
	set := map[string]bool{} // host -> seen in every run
	for _, f := range p.Flaky {
		if h := diff.Host(f.ID); h != "" && f.Origin != profile.OriginTool {
			set[h] = false
		}
	}
	for _, f := range p.Features {
		if h := diff.Host(f.ID); h != "" && f.Origin != profile.OriginTool {
			set[h] = true
		}
	}
	var out []string
	for h, stable := range set {
		if !stable {
			h += " (some runs)"
		}
		out = append(out, h)
	}
	slices.Sort(out)
	return out
}

// secrets says which planted fake secrets the package opened or sent out. A
// leak counts whoever it is attributed to, as it does in scoring.
func secrets(p profile.Profile) []string {
	var out []string
	for _, f := range append(slices.Clone(p.Features), p.Flaky...) {
		if name, ok := strings.CutPrefix(f.ID, "canary.leak:"); ok {
			out = append(out, name+" sent out")
		}
		if name, ok := strings.CutPrefix(f.ID, "canary.touch:"); ok && f.Origin != profile.OriginTool {
			out = append(out, name+" opened")
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

var families = []struct{ prefix, title string }{
	{"canary.", "Fake secrets"},
	{"lifecycle:", "Lifecycle scripts"},
	{"exec:", "Programs run"},
	{"net.", "Network"},
	{"file.", "Files"},
	{"", "Other"},
}

func describe(p profile.Profile, added map[string]bool) version {
	var pkg, tool []item
	collect := func(features []profile.Feature, flaky bool) {
		for _, f := range features {
			it := item{Feature: f, Added: added[f.Key()], Flaky: flaky}
			if f.Origin == profile.OriginTool {
				tool = append(tool, it)
			} else {
				pkg = append(pkg, it)
			}
		}
	}
	collect(p.Features, false)
	collect(p.Flaky, true)
	return version{Version: p.Version, Package: grouped(pkg), Tool: grouped(tool)}
}

func grouped(items []item) []group {
	byFamily := make([][]item, len(families))
	for _, it := range items {
		i := slices.IndexFunc(families, func(f struct{ prefix, title string }) bool {
			return strings.HasPrefix(it.ID, f.prefix)
		})
		byFamily[i] = append(byFamily[i], it)
	}
	var out []group
	for i, its := range byFamily {
		if len(its) > 0 {
			slices.SortFunc(its, func(a, b item) int { return cmp.Compare(a.Key(), b.Key()) })
			out = append(out, group{Title: families[i].title, Items: its})
		}
	}
	return out
}

// logCache looks up evidence pointers such as "name.run1.jsonl#42".
type logCache struct {
	dir   string
	files map[string]map[int]string // log file -> seq -> line
}

func (c *logCache) line(evidence string) string {
	name, num, ok := strings.Cut(evidence, "#")
	seq, err := strconv.Atoi(num)
	// Only a log sitting in the results folder: the pointer is data, not a path to trust.
	if !ok || err != nil || filepath.Base(name) != name || !strings.HasSuffix(name, ".jsonl") {
		return ""
	}
	lines, ok := c.files[name]
	if !ok {
		lines = readLog(filepath.Join(c.dir, name))
		c.files[name] = lines
	}
	return lines[seq]
}

// readLog indexes a log by sequence number. A missing log only means the page
// shows the pointer without the line.
func readLog(path string) map[int]string {
	out := map[int]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var e struct {
			Seq int `json:"seq"`
		}
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Seq > 0 {
			out[e.Seq] = sc.Text()
		}
	}
	return out
}
