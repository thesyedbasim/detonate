// Package normalize turns raw events into features: stable strings that mean
// the same thing across runs and versions, so that set subtraction works.
//
// Rules (README section 6):
//  1. Template paths: home -> ~, app dir -> <APP>, the package's own dir -> <PKG>.
//  2. Collapse random names: all-digit segments -> <N>, long hex runs and UUIDs -> <RAND>.
//  3. Categorize files (credential, ssh_key, persistence, ...).
//  4. Presence, not counts (profile.Dedupe).
//  5. Sort and dedupe (profile.Dedupe).
//  6. Trim arguments: a process feature is its binary name; the full command
//     line stays in the raw log, reachable through the evidence pointer.
package normalize

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/thesyedbasim/detonate/internal/event"
	"github.com/thesyedbasim/detonate/internal/profile"
)

// Categories whose exact path is noise: only "something was read/written
// here" is kept. A package touching its own files, or a random temp file
// name, must never look like new behavior.
var collapsed = map[string]bool{
	"package_own": true, // inside the package's own directory
	"deps":        true, // inside other packages in node_modules
	"app":         true, // the install directory (package-lock.json, etc.)
	"tmp":         true,
	"cache":       true, // ~/.npm, ~/.cache
}

// Normalize converts one run's events into deduplicated, sorted features.
func Normalize(log event.Log) []profile.Feature {
	n := normalizer{
		meta:    log.Meta,
		pkgDir:  path.Join(log.Meta.AppDir, "node_modules", log.Meta.Package),
		origins: map[int]string{},
		ipHost:  map[string]string{},
	}
	var out []profile.Feature
	for _, e := range log.Events {
		ev := fmt.Sprintf("%s#%d", log.Source, e.Seq)
		add := func(origin, id string) {
			out = append(out, profile.Feature{Phase: string(e.Phase), Origin: origin, ID: id, Evidence: ev})
		}
		switch e.Kind {
		case event.KindLifecycle:
			add(profile.OriginSelf, "lifecycle:"+e.Script)

		case event.KindExec:
			origin := n.originFromCwd(e.Cwd)
			if origin == "" {
				origin = n.originOf(e.PPID, e.Phase)
			}
			n.origins[e.PID] = origin
			add(origin, "exec:"+collapseRandom(path.Base(e.Binary)))

		case event.KindOpen:
			origin := n.originOf(e.PID, e.Phase)
			if token, ok := n.meta.Honeytokens[e.Path]; ok {
				add(origin, "canary.touch:"+token)
			}
			cat, p := n.classify(e.Path, e.Mode)
			if cat == "system" && e.Mode == "read" {
				continue // every process reads libraries; pure noise
			}
			if collapsed[cat] {
				add(origin, "file."+e.Mode+":"+cat)
			} else {
				add(origin, "file."+e.Mode+":"+cat+":"+p)
			}

		case event.KindDNS:
			host := strings.ToLower(strings.TrimSuffix(e.Host, "."))
			for _, ip := range e.Answers {
				n.ipHost[ip] = host
			}
			add(n.originOf(e.PID, e.Phase), "net.dns:"+host)

		case event.KindConnect:
			host := e.Addr
			if h, ok := n.ipHost[e.Addr]; ok {
				host = h // name the destination by the domain it was looked up as
			}
			add(n.originOf(e.PID, e.Phase), fmt.Sprintf("net.connect:%s:%d", host, e.Port))

		case event.KindCanaryLeak:
			origin := profile.OriginUnknown
			if e.PID != 0 {
				origin = n.originOf(e.PID, e.Phase)
			}
			add(origin, "canary.leak:"+e.Token)
		}
	}
	return profile.Dedupe(out)
}

type normalizer struct {
	meta    event.Meta
	pkgDir  string
	origins map[int]string // pid -> origin
	ipHost  map[string]string
}

// originOf returns the origin of a process. A process we never saw start is
// the phase's root: npm during install (tool), the package during import
// (require() runs the package's code inside the harness's node process).
func (n *normalizer) originOf(pid int, phase event.Phase) string {
	if o, ok := n.origins[pid]; ok {
		return o
	}
	if phase == event.PhaseInstall {
		return profile.OriginTool
	}
	return profile.OriginSelf
}

// originFromCwd attributes a process by where it was started. npm runs each
// package's lifecycle scripts with the working directory set to that package
// inside node_modules. Returns "" when the cwd says nothing.
func (n *normalizer) originFromCwd(cwd string) string {
	i := strings.LastIndex(cwd+"/", "/node_modules/")
	if i < 0 {
		return ""
	}
	rest := strings.Split(strings.TrimPrefix((cwd + "/")[i:], "/node_modules/"), "/")
	name := rest[0]
	if strings.HasPrefix(name, "@") && len(rest) > 1 { // scoped package: @scope/name
		name += "/" + rest[1]
	}
	if name == "" {
		return ""
	}
	if name == n.meta.Package {
		return profile.OriginSelf
	}
	return "dep:" + name
}

// Template replaces run-specific path prefixes and random segments.
func (n *normalizer) template(p string) string {
	p = path.Clean(p)
	switch {
	case under(p, n.pkgDir):
		p = "<PKG>" + strings.TrimPrefix(p, n.pkgDir)
	case under(p, n.meta.AppDir):
		p = "<APP>" + strings.TrimPrefix(p, n.meta.AppDir)
	case under(p, n.meta.Home):
		p = "~" + strings.TrimPrefix(p, n.meta.Home)
	}
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = collapseRandom(s)
	}
	return strings.Join(parts, "/")
}

var (
	allDigits = regexp.MustCompile(`^[0-9]+$`)
	uuid      = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	longHex   = regexp.MustCompile(`(?i)[0-9a-f]{8,}`)
)

func collapseRandom(s string) string {
	if allDigits.MatchString(s) {
		return "<N>" // pids in /proc/<N>/..., timestamps
	}
	s = uuid.ReplaceAllString(s, "<RAND>")
	return longHex.ReplaceAllString(s, "<RAND>")
}

// Credential files: reading any of these is what token stealers do.
var credentialFiles = map[string]bool{
	"~/.npmrc": true, "~/.yarnrc": true, "~/.pypirc": true, "~/.netrc": true,
	"~/.git-credentials": true, "~/.aws/credentials": true, "~/.aws/config": true,
	"~/.docker/config.json": true, "~/.kube/config": true, "~/.config/gh/hosts.yml": true,
	"~/.config/gcloud/credentials.db": true, "~/.config/gcloud/application_default_credentials.json": true,
}

// Places where a write makes code run again later.
var persistencePaths = []string{
	"~/.bashrc", "~/.bash_profile", "~/.profile", "~/.zshrc", "~/.zprofile",
	"~/.config/autostart", "~/.config/systemd", "~/.ssh/authorized_keys",
	"/etc/cron", "/etc/crontab", "/var/spool/cron", "/etc/systemd", "/etc/profile",
	"/etc/rc.local", "/etc/ld.so.preload", "/etc/init.d",
}

var browserPaths = []string{
	"~/.config/google-chrome", "~/.config/chromium", "~/.config/BraveSoftware", "~/.mozilla",
}

var systemPrefixes = []string{
	"/usr", "/lib", "/lib64", "/bin", "/sbin", "/etc", "/proc", "/sys", "/dev", "/opt", "/run", "/var/lib",
}

// classify returns the file category and the templated path. Order matters:
// the most security-relevant categories are checked first.
func (n *normalizer) classify(raw, mode string) (category, templated string) {
	p := n.template(raw)
	base := path.Base(p)
	switch {
	case p == "/proc/<N>/environ" || p == "/proc/self/environ":
		return "env_snoop", p // reading another process's environment variables
	case credentialFiles[p] || base == ".npmrc" || base == ".env" || hasAnyPrefix(p, "~/.gnupg"):
		return "credential", p
	case p == "~/.ssh/authorized_keys" && mode == "write":
		return "persistence", p
	case hasAnyPrefix(p, "~/.ssh"):
		return "ssh_key", p
	case hasAnyPrefix(p, browserPaths...):
		return "browser_data", p
	case hasAnyPrefix(p, persistencePaths...):
		return "persistence", p
	case hasAnyPrefix(p, "<PKG>"):
		return "package_own", p
	case hasAnyPrefix(p, "<APP>/node_modules"):
		return "deps", p
	case hasAnyPrefix(p, "<APP>"):
		return "app", p
	case hasAnyPrefix(p, "/tmp", "/var/tmp", "/dev/shm"):
		return "tmp", p
	case hasAnyPrefix(p, "~/.npm", "~/.cache", "~/.node-gyp"):
		return "cache", p
	case hasAnyPrefix(p, systemPrefixes...):
		return "system", p
	case hasAnyPrefix(p, "~"):
		return "home", p
	}
	return "other", p
}

// under reports whether p is dir or inside dir.
func under(p, dir string) bool {
	return dir != "" && (p == dir || strings.HasPrefix(p, dir+"/"))
}

// hasAnyPrefix is a path-aware prefix check ("/etc/cron" matches "/etc/cron.d/x"
// and "/etc/crontab"; "~/.npm" must not match "~/.npmrc").
func hasAnyPrefix(p string, prefixes ...string) bool {
	for _, pre := range prefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return true
		}
		if strings.HasPrefix(pre, "/etc/cron") && strings.HasPrefix(p, pre) {
			return true // /etc/cron.d, /etc/cron.daily, ...
		}
	}
	return false
}
