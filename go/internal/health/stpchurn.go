package health

import "time"

// StpSample is the switch's spanning-tree topology change count
// (dot1dStpTopChanges) as read at a time.
type StpSample struct {
	At time.Time
	N  float64
}

// The Spanning tree check warns on churn: stpChurn or more topology changes
// within stpWindow. One change (a PC plugged in, a link brought up) is what
// a tree is for, so it raises nothing.
const (
	stpWindow = 10 * time.Minute
	stpChurn  = 3
)

// StpRecent adds the count read now to hist and keeps what the window needs:
// the reads inside it and the newest one before it, as the baseline. It
// says how many changes the window holds and how long it spans. A count
// lower than before (the switch restarted) starts the history again.
func StpRecent(hist []StpSample, now time.Time, n float64) ([]StpSample, float64, time.Duration) {
	if len(hist) > 0 && n < hist[len(hist)-1].N {
		hist = nil
	}
	hist = append(append([]StpSample{}, hist...), StpSample{At: now, N: n})
	start := 0
	for i := range hist {
		if now.Sub(hist[i].At) > stpWindow {
			start = i // the newest read before the window
		}
	}
	hist = hist[start:]
	return hist, n - hist[0].N, now.Sub(hist[0].At)
}

// noteStpChurn puts what StpRecent found where buildAlerts reads it.
func noteStpChurn(h map[string]any, changes float64, span time.Duration) {
	h["stpRecentChanges"] = changes
	h["stpRecentMs"] = float64(span.Milliseconds())
}
