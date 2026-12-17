package collector

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// After a restart the page has the read kept on disk at once, marked as
// restored with its time; the first full read replaces it and is kept in
// turn; a switch no longer saved has its kept read deleted.
func TestTheLastReadIsShownAtStartAndKeptAfterEachFullRead(t *testing.T) {
	old := InitialDelay
	InitialDelay = time.Hour
	defer func() { InitialDelay = old }()
	tg := target("10.0.0.9")
	key := KeyOf(tg)
	readAt := time.UnixMilli(1765000000000)
	var mu sync.Mutex
	saved := map[string][]byte{}
	switches := []map[string]any{{"target": tg}}
	done := make(chan struct{}, 4)
	c := New(Deps{Probe: up,
		Collect: func(t map[string]any, o CollectOpts) (map[string]any, error) {
			d, _ := emptyCollect(t, o)
			d["mark"] = "fresh"
			return d, nil
		},
		LoadSwitches: func() []map[string]any { mu.Lock(); defer mu.Unlock(); return switches },
		LoadLast: func(k string) ([]byte, time.Time) {
			if k != key {
				return nil, time.Time{}
			}
			return []byte(`{"mark":"disk","interfaces":[]}`), readAt
		},
		SaveLast: func(k string, _ time.Time, js []byte) {
			mu.Lock()
			saved[k] = js
			mu.Unlock()
			done <- struct{}{}
		},
	})
	c.Start(true)
	defer c.Stop()
	c.mu.Lock()
	snap := c.snapshots[key]
	if snap == nil || snap.Data["mark"] != "disk" || snap.At != readAt.UnixMilli() {
		c.mu.Unlock()
		t.Fatalf("no restored snapshot at start: %+v", snap)
	}
	if r, _ := snap.Data["restored"].(map[string]any); r == nil || !strings.HasPrefix(r["at"].(string), "2025-12-06") {
		c.mu.Unlock()
		t.Fatalf("not marked restored: %v", snap.Data["restored"])
	}
	c.mu.Unlock()

	c.Nudge(tg)
	<-done
	c.mu.Lock()
	if c.snapshots[key].Data["mark"] != "fresh" || c.state[key].restored != nil {
		c.mu.Unlock()
		t.Fatal("the first full read did not replace the restored one")
	}
	c.mu.Unlock()
	mu.Lock()
	var kept map[string]any
	json.Unmarshal(saved[key], &kept)
	mu.Unlock()
	if kept["mark"] != "fresh" {
		t.Fatalf("the full read was not kept: %v", kept)
	}

	mu.Lock()
	switches = nil
	mu.Unlock()
	c.Reload()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if saved[key] != nil {
		t.Fatal("the kept read of a removed switch was not deleted")
	}
}

// A switch with nothing to show yet gets its health tables on the page as
// soon as they are read, marked firstPart and not complete, then the whole
// read.
func TestAFirstReadShowsItsHealthTablesBeforeItsSettings(t *testing.T) {
	gate := make(chan struct{})
	reading := make(chan struct{})
	c := New(Deps{Probe: up, Collect: emptyCollect,
		OnSettings: []string{"system"},
		CollectModules: func(_ map[string]any, keys []string, _ <-chan struct{}) (map[string]any, map[string][]string, error) {
			close(reading)
			<-gate
			return map[string]any{"system": map[string]any{"ok": true}}, nil, nil
		}})
	c.Start(false)
	defer c.Stop()
	tg := target("10.0.0.10")
	key := KeyOf(tg)
	done := make(chan struct{})
	go func() { c.Nudge(tg); close(done) }()
	<-reading
	c.mu.Lock()
	snap := c.snapshots[key]
	if snap == nil || snap.Data["firstPart"] != true || snap.Data["complete"] != false {
		c.mu.Unlock()
		t.Fatalf("the health tables were not shown first: %+v", snap)
	}
	c.mu.Unlock()
	close(gate)
	<-done
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.snapshots[key].Data
	if d["firstPart"] != nil || d["system"] == nil {
		t.Fatalf("the whole read did not replace the first part: %v", d)
	}
}

// A save (unsaved to saved) trips the config pull but does not make the next
// full read re-read every setting; a change (saved to unsaved) does both.
func TestASaveDoesNotRereadTheSettings(t *testing.T) {
	st := freshState()
	yes, no := true, false
	noteConfigFlag(st, &no)
	gen := st.settingsGen
	noteConfigFlag(st, &yes)
	if st.settingsGen != gen || !st.configTripPending {
		t.Fatalf("a save: gen %d -> %d, trip %v", gen, st.settingsGen, st.configTripPending)
	}
	st.configTripPending = false
	noteConfigFlag(st, &no)
	if st.settingsGen != gen+1 || !st.configTripPending {
		t.Fatalf("a change: gen %d -> %d, trip %v", gen, st.settingsGen, st.configTripPending)
	}
}
