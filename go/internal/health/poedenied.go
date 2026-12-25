package health

import (
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The PoE port faults check warns on power refused within poeDeniedWindow.
// The switch counts refusals since it started, so the count alone says
// nothing about now. A device still short of power asks again within
// minutes, so half an hour with no new refusal means it is over; and it is
// several full reads (every 5 minutes), so one is not missed between them.
const poeDeniedWindow = 30 * time.Minute

// Rise is how much a counter rose, and over how long.
type Rise struct {
	N    float64
	Span time.Duration
}

// The refused power counts read of each switch, by port. Full reads and the
// 30-second checks share them, so both judge a port alike.
var (
	poeDeniedMu   sync.Mutex
	poeDeniedHist = map[string]map[string][]CountSample{}
)

// notePoeDenied keeps the refused power counts of the PoE ports just read.
func notePoeDenied(key string, ports []Row, now time.Time) {
	poeDeniedMu.Lock()
	defer poeDeniedMu.Unlock()
	hist := poeDeniedHist[key]
	if hist == nil {
		hist = map[string][]CountSample{}
		poeDeniedHist[key] = hist
	}
	for _, r := range ports {
		if n := num(r, "pethPsePortPowerDeniedCounter"); finite(n) {
			hist[indexOf(r)] = addCount(hist[indexOf(r)], now, n, poeDeniedWindow)
		}
	}
}

// poeDenied is each port of a switch that was refused power recently, by the
// port's index in the PoE table.
func poeDenied(key string, now time.Time) map[string]Rise {
	poeDeniedMu.Lock()
	defer poeDeniedMu.Unlock()
	out := map[string]Rise{}
	for ix, hist := range poeDeniedHist[key] {
		in := inWindow(hist, now, poeDeniedWindow)
		if n := in[len(in)-1].N - in[0].N; n > 0 {
			out[ix] = Rise{n, now.Sub(in[0].At)}
		}
	}
	return out
}

// PoeDeniedRecent is what BuildAlerts reads as h.poeDeniedRecent, from the
// collections made of the switch so far.
func PoeDeniedRecent(target map[string]any, now time.Time) map[string]Rise {
	return poeDenied(switchKey(snmpx.TargetFrom(target)), now)
}

func switchKey(t snmpx.Target) string { return t.Host + ":" + itoa(t.Port) }
