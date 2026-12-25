package health

import "time"

// CountSample is a counter of the switch's as read at a time: the topology
// changes (dot1dStpTopChanges), or a port's refused power (PoeDeniedRecent).
type CountSample struct {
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

// StpRecent adds the count read now to hist. It says how many changes the
// window holds and how long it spans.
func StpRecent(hist []CountSample, now time.Time, n float64) ([]CountSample, float64, time.Duration) {
	hist = addCount(hist, now, n, stpWindow)
	return hist, n - hist[0].N, now.Sub(hist[0].At)
}

// addCount adds the count read now to hist and keeps what the window needs
// (inWindow). A count lower than before (the switch restarted) starts the
// history again.
func addCount(hist []CountSample, now time.Time, n float64, window time.Duration) []CountSample {
	if len(hist) > 0 && n < hist[len(hist)-1].N {
		hist = nil
	}
	return inWindow(append(append([]CountSample{}, hist...), CountSample{At: now, N: n}), now, window)
}

// inWindow is the reads inside the window and the newest one before it, as
// the baseline.
func inWindow(hist []CountSample, now time.Time, window time.Duration) []CountSample {
	start := 0
	for i := range hist {
		if now.Sub(hist[i].At) > window {
			start = i // the newest read before the window
		}
	}
	return hist[start:]
}

// noteStpChurn puts what StpRecent found where buildAlerts reads it.
func noteStpChurn(h map[string]any, changes float64, span time.Duration) {
	h["stpRecentChanges"] = changes
	h["stpRecentMs"] = float64(span.Milliseconds())
}
