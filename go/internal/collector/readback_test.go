package collector

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// A write is read back onto the snapshot: the written scalar and row cell
// take the switch's answer, and only the panels whose last read touched a
// written column are read again.
func TestWriteReadBack(t *testing.T) {
	readbackDelay, targetedDelay, targetedFloor = 50*time.Millisecond, 10*time.Millisecond, 10*time.Millisecond
	var mu sync.Mutex
	var moduleReads []string
	var asked [][]string
	host := "192.0.2.90"
	c := New(Deps{
		Probe: up,
		Collect: func(map[string]any, CollectOpts) (map[string]any, error) {
			return map[string]any{"collectedAt": "t1", "alerts": []map[string]any{}, "summary": map[string]any{},
				"scalars": map[string]map[string]any{"sysLocation": {"value": "old", "oid": "1.3.6.1.2.1.1.6.0"}},
				"vlans":   []map[string]any{{"index": "5", "vlanName": map[string]any{"value": "old"}}}}, nil
		},
		CollectModules: func(_ map[string]any, keys []string, _ <-chan struct{}) (map[string]any, map[string][]string, error) {
			mu.Lock()
			moduleReads = append(moduleReads, strings.Join(keys, ","))
			mu.Unlock()
			out, cols := map[string]any{}, map[string][]string{}
			for _, k := range keys {
				out[k] = map[string]any{"ok": true}
				if k == "system" {
					cols[k] = []string{"rlTimeZoneOffset"}
				} else {
					cols[k] = []string{"rlFlashFile"}
				}
			}
			return out, cols, nil
		},
		ReadBack: func(_ map[string]any, oids []string) ([]map[string]any, error) {
			mu.Lock()
			asked = append(asked, oids)
			mu.Unlock()
			return []map[string]any{
				{"oid": "1.3.6.1.2.1.1.6.0", "column": "sysLocation", "index": "0", "value": "new"},
				{"oid": "1.3.6.1.2.1.17.7.1.4.3.1.1.5", "column": "vlanName", "index": "5", "value": "new"},
				{"oid": "1.3.6.1.4.1.9.6.1.101.55.1.1.0", "column": "rlTimeZoneOffset", "index": "0", "value": 90},
			}, nil
		},
		ColumnOf: func(oid string) string {
			return map[string]string{"1.3.6.1.2.1.1.6.0": "sysLocation", "1.3.6.1.2.1.17.7.1.4.3.1.1.5": "vlanName",
				"1.3.6.1.4.1.9.6.1.101.55.1.1.0": "rlTimeZoneOffset"}[oid]
		},
		ScalarsFromModules: ScalarsFromModules,
		EveryCycle:         []string{"captures"},
		OnSettings:         []string{"system", "flash"},
		LoadSwitches:       func() []map[string]any { return []map[string]any{{"target": target(host)}} },
	})
	c.Start(false)
	defer c.Stop()
	c.pollOnce(map[string]any{"target": target(host)}, true)
	mu.Lock()
	moduleReads = nil
	mu.Unlock()

	// Two writes in one burst: one read-back of both.
	c.AfterWrite(host, []string{"1.3.6.1.2.1.1.6.0", "1.3.6.1.2.1.17.7.1.4.3.1.1.5"})
	c.AfterWrite(host, []string{"1.3.6.1.4.1.9.6.1.101.55.1.1.0", "1.3.6.1.2.1.1.6.0"})
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		done := len(moduleReads) > 0
		mu.Unlock()
		if done || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || len(asked[0]) != 3 {
		t.Fatalf("read back %v, want one GET of the 3 written OIDs", asked)
	}
	if strings.Join(moduleReads, "|") != "system" {
		t.Fatalf("panels read again %v, want only system", moduleReads)
	}
	var loc, vlan any
	c.SnapshotJSON(host, func(s *Snapshot) {
		loc = s.Data["scalars"].(map[string]map[string]any)["sysLocation"]["value"]
		vlan = rows(s.Data["vlans"])[0]["vlanName"].(map[string]any)["value"]
	})
	if loc != "new" || vlan != "new" {
		t.Fatalf("snapshot sysLocation %v, vlanName %v; want both new", loc, vlan)
	}
}

// The panels a write touched are read again at once: not after the write's
// quiet time, and not behind a full read in flight (16 Dec lab run: the
// time zone showed 55 s after it was written during the first full read).
func TestAWriteIsReadAgainWithoutWaitingForTheHold(t *testing.T) {
	readbackDelay = 20 * time.Millisecond
	var mu sync.Mutex
	var moduleReads []string
	host := "192.0.2.91"
	zone := "UTC" // what the switch answers; the write below sets TST
	c := New(Deps{
		Probe: up,
		Collect: func(map[string]any, CollectOpts) (map[string]any, error) {
			return map[string]any{"collectedAt": "t1", "alerts": []map[string]any{}, "summary": map[string]any{}}, nil
		},
		CollectModules: func(_ map[string]any, keys []string, _ <-chan struct{}) (map[string]any, map[string][]string, error) {
			mu.Lock()
			moduleReads = append(moduleReads, strings.Join(keys, ","))
			z := zone
			mu.Unlock()
			out, cols := map[string]any{}, map[string][]string{}
			for _, k := range keys {
				out[k] = map[string]any{"zone": z}
				cols[k] = []string{"rlTimeZoneOffset"}
			}
			return out, cols, nil
		},
		ReadBack: func(_ map[string]any, oids []string) ([]map[string]any, error) {
			return []map[string]any{{"oid": oids[0], "column": "rlTimeZoneOffset", "index": "0", "value": 90}}, nil
		},
		ColumnOf:     func(string) string { return "rlTimeZoneOffset" },
		OnSettings:   []string{"system"},
		LoadSwitches: func() []map[string]any { return []map[string]any{{"target": target(host)}} },
	})
	c.Start(false)
	defer c.Stop()
	c.pollOnce(map[string]any{"target": target(host)}, true)
	mu.Lock()
	moduleReads = nil
	zone = "TST"
	mu.Unlock()

	// The write's hold stands (15 s) and a full read is in flight.
	c.HoldForWrite(host)
	c.mu.Lock()
	f := c.startFlightLocked(KeyOf(target(host)))
	c.mu.Unlock()
	defer c.endFlight(KeyOf(target(host)), f)

	c.AfterWrite(host, []string{"1.3.6.1.4.1.9.6.1.101.55.1.1.0"})
	deadline := time.Now().Add(2 * time.Second)
	for {
		var shown any
		c.SnapshotJSON(host, func(s *Snapshot) {
			if m, ok := s.Data["system"].(map[string]any); ok {
				shown = m["zone"]
			}
		})
		if shown == "TST" {
			return
		}
		if time.Now().After(deadline) {
			mu.Lock()
			defer mu.Unlock()
			t.Fatalf("the written panel not on the snapshot within 2 s (panels read %v)", moduleReads)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
