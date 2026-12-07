package observe

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/thesyedbasim/detonate/internal/event"
	"github.com/thesyedbasim/detonate/internal/gvisor"
)

// TranslateGVisor builds the same event log as Translate from gVisor's trace
// feed (as written by cmd/gvisor-sink). Differences from the eBPF observer:
// only successful execs are reported, every exec has a working directory, and
// relative paths are already absolute.
func TranslateGVisor(r io.Reader, opt Options) (event.Log, error) {
	var evs []raw
	parent := map[int]int{}
	dec := json.NewDecoder(r)
	for dec.More() {
		var rec gvisor.Record
		if err := dec.Decode(&rec); err != nil {
			return event.Log{}, fmt.Errorf("gVisor record: %w", err)
		}
		if rec.Dropped > 0 {
			return event.Log{}, fmt.Errorf("gVisor dropped %d trace messages; this run cannot be trusted", rec.Dropped)
		}
		ev := event.Event{PID: rec.PID, PPID: rec.PPID}
		switch rec.Kind {
		case "clone":
			parent[rec.Child] = rec.PID
			continue
		case "exec":
			ev.Kind, ev.Binary, ev.Argv, ev.Cwd = event.KindExec, rec.Path, rec.Argv, rec.Cwd
			if rec.PPID != 0 {
				parent[rec.PID] = rec.PPID
			}
		case "open":
			ev.Kind, ev.Path, ev.Mode = event.KindOpen, rec.Path, openMode(int(rec.Flags))
		case "connect":
			ev.Kind, ev.Addr, ev.Port = event.KindConnect, rec.Addr, rec.Port
		default:
			return event.Log{}, fmt.Errorf("unknown gVisor record kind %q", rec.Kind)
		}
		evs = append(evs, raw{ts: rec.TS, ev: ev, idx: len(evs)})
	}
	// gVisor traces from the moment the box starts, so the harness's own setup
	// (planting the honeytokens) is in the feed. Observation begins at the
	// first self-test.
	if opt.SelfTest > 0 {
		for i, e := range evs {
			if isSelfTest(e.ev) {
				start := e.ts
				evs = evs[i:]
				sink := opt.Sinkhole[:0:0]
				for _, s := range opt.Sinkhole {
					if s.TS >= start {
						sink = append(sink, s)
					}
				}
				opt.Sinkhole = sink
				break
			}
		}
	}
	return assemble(evs, parent, opt)
}
