// Package event defines the raw event log: the contract between the sandbox
// (which observes a package) and the pure analysis code (which explains it).
//
// A log is JSON Lines. Line 1 is a "meta" record describing the run; every
// other line is one observed event. The format is deliberately observer-
// agnostic: an eBPF observer (M2) or gVisor's trace feed (M5) is translated
// into these records, so nothing downstream depends on how events were seen.
package event

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Kind is the type of an event.
type Kind string

const (
	KindMeta       Kind = "meta"        // run description, always line 1
	KindExec       Kind = "exec"        // a process started a program
	KindOpen       Kind = "open"        // a process opened a file
	KindDNS        Kind = "dns"         // a DNS lookup (seen by the sinkhole)
	KindConnect    Kind = "connect"     // an outbound connection attempt
	KindLifecycle  Kind = "lifecycle"   // a lifecycle script declared in package.json (static fact)
	KindCanaryLeak Kind = "canary_leak" // a planted token value seen leaving in a request (logging proxy)
)

// Phase is when an event happened.
type Phase string

const (
	PhaseStatic  Phase = "static"  // read from the package without running it
	PhaseInstall Phase = "install" // during `npm install`
	PhaseImport  Phase = "import"  // during `require(pkg)`
)

// Meta describes one sandbox run of one package version.
type Meta struct {
	Package string `json:"package"`
	Version string `json:"version"`
	Run     int    `json:"run"`
	// Home and AppDir let normalize turn absolute paths into templates (~, <APP>, <PKG>).
	Home   string `json:"home"`
	AppDir string `json:"app_dir"`
	// Honeytokens maps each planted fake-secret file (absolute path) to a short name.
	Honeytokens map[string]string `json:"honeytokens,omitempty"`
}

// Event is one observed action. Only the fields relevant to its Kind are set.
type Event struct {
	Seq   int   `json:"seq"`
	Kind  Kind  `json:"kind"`
	Phase Phase `json:"phase"`

	PID  int `json:"pid,omitempty"`
	PPID int `json:"ppid,omitempty"`

	// exec
	Binary string   `json:"binary,omitempty"`
	Argv   []string `json:"argv,omitempty"`
	Cwd    string   `json:"cwd,omitempty"`

	// open
	Path string `json:"path,omitempty"`
	Mode string `json:"mode,omitempty"` // "read" or "write"

	// dns, connect, canary_leak
	Host    string   `json:"host,omitempty"`
	Answers []string `json:"answers,omitempty"`
	Addr    string   `json:"addr,omitempty"`
	Port    int      `json:"port,omitempty"`

	// lifecycle
	Script  string `json:"script,omitempty"`
	Command string `json:"command,omitempty"`

	// canary_leak
	Token string `json:"token,omitempty"`
}

// Log is one parsed run.
type Log struct {
	Source string // file name, used in evidence pointers
	Meta   Meta
	Events []Event
}

// ReadFile parses a log file.
func ReadFile(path string) (Log, error) {
	f, err := os.Open(path)
	if err != nil {
		return Log{}, err
	}
	defer f.Close()
	return Read(f, filepath.Base(path))
}

// Read parses a log and validates it strictly: unknown fields, unknown kinds,
// missing phases and out-of-order sequence numbers are errors. Hand-written
// test logs are only trustworthy if typos fail loudly.
func Read(r io.Reader, source string) (Log, error) {
	log := Log{Source: source}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	line, lastSeq := 0, 0
	for sc.Scan() {
		line++
		raw := bytes.TrimSpace(sc.Bytes())
		if len(raw) == 0 {
			continue
		}
		if line == 1 {
			var m struct {
				Kind Kind `json:"kind"`
				Meta
			}
			if err := strictUnmarshal(raw, &m); err != nil {
				return Log{}, fmt.Errorf("%s:%d: meta: %w", source, line, err)
			}
			if m.Kind != KindMeta {
				return Log{}, fmt.Errorf("%s:%d: first line must be kind \"meta\"", source, line)
			}
			if m.Package == "" || m.Version == "" || m.Home == "" || m.AppDir == "" {
				return Log{}, fmt.Errorf("%s:%d: meta needs package, version, home and app_dir", source, line)
			}
			log.Meta = m.Meta
			continue
		}
		var e Event
		if err := strictUnmarshal(raw, &e); err != nil {
			return Log{}, fmt.Errorf("%s:%d: %w", source, line, err)
		}
		if err := validate(e, lastSeq); err != nil {
			return Log{}, fmt.Errorf("%s:%d: %w", source, line, err)
		}
		lastSeq = e.Seq
		log.Events = append(log.Events, e)
	}
	if err := sc.Err(); err != nil {
		return Log{}, err
	}
	if line == 0 {
		return Log{}, fmt.Errorf("%s: empty log", source)
	}
	return log, nil
}

func strictUnmarshal(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func validate(e Event, lastSeq int) error {
	if e.Seq <= lastSeq {
		return fmt.Errorf("seq %d must be greater than %d", e.Seq, lastSeq)
	}
	switch e.Phase {
	case PhaseStatic, PhaseInstall, PhaseImport:
	default:
		return fmt.Errorf("unknown phase %q", e.Phase)
	}
	switch e.Kind {
	case KindExec:
		if e.Binary == "" {
			return fmt.Errorf("exec needs binary")
		}
	case KindOpen:
		if e.Path == "" || (e.Mode != "read" && e.Mode != "write") {
			return fmt.Errorf("open needs path and mode read|write")
		}
	case KindDNS:
		if e.Host == "" {
			return fmt.Errorf("dns needs host")
		}
	case KindConnect:
		if e.Addr == "" || e.Port == 0 {
			return fmt.Errorf("connect needs addr and port")
		}
	case KindLifecycle:
		if e.Script == "" {
			return fmt.Errorf("lifecycle needs script")
		}
	case KindCanaryLeak:
		if e.Token == "" {
			return fmt.Errorf("canary_leak needs token")
		}
	default:
		return fmt.Errorf("unknown kind %q", e.Kind)
	}
	return nil
}

// Marshal writes a log as JSON Lines: the meta record, then one line per event.
// The result round-trips through Read.
func Marshal(l Log) ([]byte, error) {
	var buf bytes.Buffer
	meta, err := json.Marshal(struct {
		Kind Kind `json:"kind"`
		Meta
	}{KindMeta, l.Meta})
	if err != nil {
		return nil, err
	}
	buf.Write(meta)
	buf.WriteByte('\n')
	for _, e := range l.Events {
		b, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}
