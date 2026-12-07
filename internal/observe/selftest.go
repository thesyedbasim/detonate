package observe

import (
	"fmt"
	"path"
	"strings"

	"github.com/thesyedbasim/detonate/internal/event"
)

// The self-test (sandbox/selftest.js) is run inside the box while observing.
const (
	selfTestScript = "detonate-selftest.js"
	selfTestOpen   = "/tmp/.detonate-selftest-"
)

func isSelfTest(e event.Event) bool {
	return e.Kind == event.KindExec && len(e.Argv) >= 2 && path.Base(e.Argv[1]) == selfTestScript
}

// stripSelfTest removes the self-test processes and their children from the
// events and checks that each of the runs recorded all n actions of each kind.
func stripSelfTest(events []event.Event, parent map[int]int, n, runs int) ([]event.Event, error) {
	probe := map[int]bool{}
	for _, e := range events {
		if isSelfTest(e) {
			probe[e.PID] = true
		}
	}
	inProbe := func(pid int) bool {
		for hops := 0; pid != 0 && hops < 8; hops++ {
			if probe[pid] {
				return true
			}
			pid = parent[pid]
		}
		return false
	}
	var kept []event.Event
	var started, execs, opens, connects int
	for _, e := range events {
		if !inProbe(e.PID) {
			kept = append(kept, e)
			continue
		}
		switch {
		case isSelfTest(e):
			started++
		case e.Kind == event.KindExec && e.Binary == "/bin/true":
			execs++
		case e.Kind == event.KindOpen && strings.HasPrefix(e.Path, selfTestOpen):
			opens++
		case e.Kind == event.KindConnect && e.Port == 9:
			connects++
		}
	}
	want := n * runs
	if started < runs || execs < want || opens < want || connects < want {
		return nil, fmt.Errorf("observer self-test failed: recorded %d/%d probes, %d/%d execs, %d/%d opens, %d/%d connects; the observer is losing events, so this run cannot be trusted",
			started, runs, execs, want, opens, want, connects, want)
	}
	return kept, nil
}
