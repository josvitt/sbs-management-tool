package health

import (
	"strings"
	"testing"
	"time"
)

func stpAlerts(h map[string]any) []string {
	var out []string
	for _, a := range buildAlerts(h, nil) {
		if a["area"] == "Spanning tree" {
			out = append(out, a["message"].(string))
		}
	}
	return out
}

// One topology change is what a tree is for: only several within the
// window warn, and a restart (the count going down) starts again.
func TestStpChurnNotOneChange(t *testing.T) {
	t0 := time.Date(2026, 12, 17, 5, 0, 0, 0, time.UTC)
	hist, n, _ := StpRecent(nil, t0, 10)
	if n != 0 {
		t.Fatalf("first read: %v changes", n)
	}
	hist, n, _ = StpRecent(hist, t0.Add(30*time.Second), 11)
	h := map[string]any{}
	noteStpChurn(h, n, time.Minute)
	if got := stpAlerts(h); len(got) != 0 {
		t.Fatalf("one change warned: %v", got)
	}
	hist, _, _ = StpRecent(hist, t0.Add(60*time.Second), 12)
	hist, n, span := StpRecent(hist, t0.Add(90*time.Second), 13)
	noteStpChurn(h, n, span)
	got := stpAlerts(h)
	if len(got) != 1 || !strings.Contains(got[0], "changed 3 times in the last 2 minutes") {
		t.Fatalf("three changes: %v", got)
	}
	// Twelve minutes on, with no more changes, the window is quiet again.
	hist, n, _ = StpRecent(hist, t0.Add(12*time.Minute), 13)
	if n != 0 {
		t.Fatalf("quiet window counted %v", n)
	}
	// A restart: the count starts again from the switch's new number.
	_, n, _ = StpRecent(hist, t0.Add(13*time.Minute), 1)
	if n != 0 {
		t.Fatalf("after a restart: %v", n)
	}
	// With no earlier read, nothing is said.
	if got := stpAlerts(map[string]any{}); len(got) != 0 {
		t.Fatalf("no history warned: %v", got)
	}
}
