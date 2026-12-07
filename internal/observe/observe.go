// Package observe translates the eBPF observer's output (sandbox/observer.bt,
// run with bpftrace -f json) into the raw event log of internal/event.
//
// The observer sees syscalls: process launches (execve), file opens (openat)
// and connection attempts (connect). It cannot see environment-variable reads,
// DNS names (only the IP the resolver was asked on), request contents, or
// anything that stays inside one process's memory. Those gaps are what M3's
// honeytokens, sinkhole and logging proxy are for.
package observe

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/thesyedbasim/detonate/internal/event"
	"github.com/thesyedbasim/detonate/internal/sinkhole"
)

// Options describes the run being translated.
type Options struct {
	Meta event.Meta
	// Sinkhole holds what the fake internet saw; SinkIP is its address.
	Sinkhole []sinkhole.Record
	SinkIP   string
	// SelfTest, if set, is the number of actions of each kind the self-test
	// performs, and SelfTestRuns how often it ran. Translate then fails unless
	// all of them, the install and the import were recorded.
	SelfTest     int
	SelfTestRuns int
	// Scripts are the package.json "scripts" of the version under test.
	Scripts map[string]string
}

// lifecycleScripts are the ones npm runs by itself when a package is installed.
var lifecycleScripts = []string{"preinstall", "install", "postinstall"}

type raw struct {
	ts  uint64
	ev  event.Event
	idx int // input order, to keep the sort stable
}

// kindFork is internal: fork records only teach us each pid's parent.
const (
	kindFork   event.Kind = "fork"
	kindArg    event.Kind = "arg"    // argv entry: Seq is its index, Binary its text
	kindEnv    event.Kind = "env"    // npm_package_json of an exec: Path is the package.json
	kindResult event.Kind = "result" // exec outcome: Seq is the return value
)

// The observer prints at most 8 argv entries per exec; longer command lines are cut.

// Translate reads bpftrace JSON lines and returns the event log.
func Translate(r io.Reader, opt Options) (event.Log, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var evs []raw
	line := 0
	for sc.Scan() {
		line++
		b := strings.TrimSpace(sc.Text())
		if b == "" {
			continue
		}
		var rec struct {
			Type string `json:"type"`
			Data any    `json:"data"`
		}
		if err := json.Unmarshal([]byte(b), &rec); err != nil {
			return event.Log{}, fmt.Errorf("line %d: %w", line, err)
		}
		if rec.Type != "printf" {
			continue // attached_probes, lost_events, etc.
		}
		s, ok := rec.Data.(string)
		if !ok {
			continue
		}
		ts, ev, ok, err := parseRecord(strings.TrimRight(s, "\n"))
		if err != nil {
			return event.Log{}, fmt.Errorf("line %d: %w", line, err)
		}
		if ok {
			evs = append(evs, raw{ts: ts, ev: ev, idx: len(evs)})
		}
	}
	if err := sc.Err(); err != nil {
		return event.Log{}, err
	}
	// bpftrace merges per-CPU buffers, so output order is not time order.
	sort.SliceStable(evs, func(i, j int) bool {
		if evs[i].ts != evs[j].ts {
			return evs[i].ts < evs[j].ts
		}
		return evs[i].idx < evs[j].idx
	})
	parent := map[int]int{} // pid -> parent pid, from fork events
	for _, e := range evs {
		if e.ev.Kind == kindFork {
			parent[e.ev.PID] = e.ev.PPID
		}
	}
	// Join argv entries onto the exec they belong to (same pid and timestamp).
	type key struct {
		pid int
		ts  uint64
	}
	args := map[key][]string{}
	for _, e := range evs {
		if e.ev.Kind == kindArg {
			k := key{e.ev.PID, e.ts}
			for len(args[k]) <= e.ev.Seq {
				args[k] = append(args[k], "")
			}
			args[k][e.ev.Seq] = e.ev.Binary
		}
	}
	// An exec attempt failed if the same pid's next result record is negative.
	failed := map[key]bool{}
	pending := map[int]key{}
	for _, e := range evs {
		switch e.ev.Kind {
		case event.KindExec:
			pending[e.ev.PID] = key{e.ev.PID, e.ts}
		case kindResult:
			if k, ok := pending[e.ev.PID]; ok {
				if e.ev.Seq < 0 {
					failed[k] = true
				}
				delete(pending, e.ev.PID)
			}
		}
	}
	// npm_package_json names the package a lifecycle script runs for. Its
	// directory is the working directory npm gave the script, which is what
	// normalize attributes behavior by. Descendants inherit through ppid.
	cwds := map[key]string{}
	for _, e := range evs {
		if e.ev.Kind == kindEnv {
			cwds[key{e.ev.PID, e.ts}] = path.Dir(e.ev.Path)
		}
	}
	var joined []raw
	for _, e := range evs {
		if e.ev.Kind == kindFork || e.ev.Kind == kindArg || e.ev.Kind == kindResult || e.ev.Kind == kindEnv {
			continue
		}
		e.ev.PPID = parent[e.ev.PID] // 0 when unseen (the first process was forked before observing began)
		if e.ev.Kind == event.KindExec {
			if failed[key{e.ev.PID, e.ts}] {
				continue
			}
			// The observer cannot tell a missing argv entry (NULL) from an empty
			// one, and reading past argv runs into the environment. Stop at the
			// first empty entry.
			var argv []string
			for _, a := range args[key{e.ev.PID, e.ts}] {
				if a == "" {
					break
				}
				argv = append(argv, a)
			}
			e.ev.Argv = argv
			e.ev.Cwd = cwds[key{e.ev.PID, e.ts}]
		}
		joined = append(joined, e)
	}
	return assemble(joined, parent, opt)
}

// assemble is shared by both observers: it merges the sinkhole's records, adds
// static facts, assigns phases and sequence numbers, and checks the self-test.
func assemble(evs []raw, parent map[int]int, opt Options) (event.Log, error) {
	// The sinkhole shares the observer's clock, so its records slot in by time.
	for _, r := range opt.Sinkhole {
		var ev event.Event
		switch r.Kind {
		case "dns":
			ev = event.Event{Kind: event.KindDNS, Host: r.Host, Answers: []string{opt.SinkIP}, Port: r.Port}
		case "leak":
			ev = event.Event{Kind: event.KindCanaryLeak, Host: r.Host, Token: r.Token, Port: r.Port}
		default:
			continue // plain requests: the connect event already records them
		}
		evs = append(evs, raw{ts: r.TS, ev: ev, idx: len(evs)})
	}
	sort.SliceStable(evs, func(i, j int) bool {
		if evs[i].ts != evs[j].ts {
			return evs[i].ts < evs[j].ts
		}
		return evs[i].idx < evs[j].idx
	})
	log := event.Log{Meta: opt.Meta}
	for _, name := range lifecycleScripts {
		if cmd, ok := opt.Scripts[name]; ok {
			log.Events = append(log.Events, event.Event{
				Seq: len(log.Events) + 1, Kind: event.KindLifecycle, Phase: event.PhaseStatic, Script: name, Command: cmd})
		}
	}
	// The sinkhole cannot know which process spoke to it. The observer can: take
	// the latest connect to the same server port before the record. Two processes
	// talking at the same instant could be confused.
	lastConnect := map[int]int{} // server port -> pid
	phase := event.PhaseInstall
	n := len(log.Events)
	for _, e := range evs {
		i := n
		n++
		if e.ev.Kind == event.KindExec && isImportMarker(e.ev) {
			phase = event.PhaseImport
		}
		switch e.ev.Kind {
		case event.KindConnect:
			if e.ev.Port != 53 || e.ev.Addr == opt.SinkIP {
				lastConnect[e.ev.Port] = e.ev.PID
			}
			if e.ev.Port == 53 && e.ev.Addr == opt.SinkIP {
				n-- // the resolver's own connection is plumbing, not behavior
				continue
			}
		case event.KindDNS, event.KindCanaryLeak:
			e.ev.PID = lastConnect[e.ev.Port]
			e.ev.PPID = parent[e.ev.PID]
			e.ev.Port = 0
		}
		e.ev.Seq = i + 1
		e.ev.Phase = phase
		log.Events = append(log.Events, e.ev)
	}
	if opt.SelfTest > 0 {
		kept, err := stripSelfTest(log.Events, parent, opt.SelfTest, opt.SelfTestRuns)
		if err != nil {
			return event.Log{}, err
		}
		var installed, imported bool
		for i := range kept {
			kept[i].Seq = i + 1
			installed = installed || (kept[i].Kind == event.KindExec && path.Base(kept[i].Binary) == "npm")
			imported = imported || (kept[i].Kind == event.KindExec && isImportMarker(kept[i]))
		}
		if !installed || !imported {
			return event.Log{}, fmt.Errorf("observer missed the harness's own commands (npm install seen: %v, import seen: %v); this run cannot be trusted", installed, imported)
		}
		log.Events = kept
	}
	return log, nil
}

// isImportMarker: the harness starts the import phase with `node -e require("pkg")`.
func isImportMarker(e event.Event) bool {
	return len(e.Argv) >= 3 && e.Argv[0] == "node" && e.Argv[1] == "-e" && strings.HasPrefix(e.Argv[2], "require(")
}

func parseRecord(s string) (uint64, event.Event, bool, error) {
	f := strings.Split(s, "\t")
	if len(f) < 2 {
		return 0, event.Event{}, false, nil
	}
	ts, err := strconv.ParseUint(f[1], 10, 64)
	if err != nil {
		return 0, event.Event{}, false, fmt.Errorf("bad timestamp %q", f[1])
	}
	switch f[0] {
	case "F": // F ts parent child: not an event; used to fill in parent pids
		if len(f) < 4 {
			return 0, event.Event{}, false, fmt.Errorf("short fork record")
		}
		parent, _ := strconv.Atoi(f[2])
		child, _ := strconv.Atoi(f[3])
		return ts, event.Event{Kind: kindFork, PID: child, PPID: parent}, true, nil
	case "X": // X ts pid filename (argv arrives as A records)
		if len(f) < 4 {
			return 0, event.Event{}, false, fmt.Errorf("short exec record")
		}
		pid, _ := strconv.Atoi(f[2])
		return ts, event.Event{Kind: event.KindExec, PID: pid, Binary: f[3]}, f[3] != "", nil
	case "R": // R ts pid ret: result of the pid's most recent exec attempt
		if len(f) < 4 {
			return 0, event.Event{}, false, fmt.Errorf("short exec-result record")
		}
		pid, _ := strconv.Atoi(f[2])
		ret, _ := strconv.Atoi(f[3])
		return ts, event.Event{Kind: kindResult, PID: pid, Seq: ret}, true, nil
	case "E": // E ts pid package.json-path: npm_package_json from the exec's environment
		if len(f) < 4 {
			return 0, event.Event{}, false, fmt.Errorf("short env record")
		}
		pid, _ := strconv.Atoi(f[2])
		return ts, event.Event{Kind: kindEnv, PID: pid, Path: f[3]}, true, nil
	case "A": // A ts pid index arg: one argv entry of the exec with the same ts and pid
		if len(f) < 5 {
			return 0, event.Event{}, false, fmt.Errorf("short argv record")
		}
		pid, _ := strconv.Atoi(f[2])
		idx, _ := strconv.Atoi(f[3])
		return ts, event.Event{Kind: kindArg, PID: pid, Seq: idx, Binary: f[4]}, true, nil
	case "O": // O ts pid flags path
		if len(f) < 5 {
			return 0, event.Event{}, false, fmt.Errorf("short open record")
		}
		pid, _ := strconv.Atoi(f[2])
		flags, _ := strconv.Atoi(f[3])
		if f[4] == "" {
			return 0, event.Event{}, false, nil
		}
		return ts, event.Event{Kind: event.KindOpen, PID: pid, Path: f[4], Mode: openMode(flags)}, true, nil
	case "C": // C ts pid family addr port
		if len(f) < 6 {
			return 0, event.Event{}, false, fmt.Errorf("short connect record")
		}
		pid, _ := strconv.Atoi(f[2])
		port, _ := strconv.Atoi(f[5])
		if port == 0 || f[4] == "" {
			return 0, event.Event{}, false, nil
		}
		return ts, event.Event{Kind: event.KindConnect, PID: pid, Addr: f[4], Port: port}, true, nil
	}
	return 0, event.Event{}, false, nil
}

// openMode maps open(2) flags to read or write: O_WRONLY (1), O_RDWR (2), O_CREAT (0x40), O_TRUNC (0x200).
func openMode(flags int) string {
	if flags&0x3 != 0 || flags&0x40 != 0 || flags&0x200 != 0 {
		return "write"
	}
	return "read"
}
