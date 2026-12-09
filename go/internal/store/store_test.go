package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	}
	return 0
}

func TestHistoryAppendThinAndFile(t *testing.T) {
	dir := t.TempDir()
	h := NewHistory(dir)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	h.Now = func() time.Time { return now }
	ms := float64(now.UnixMilli())
	old := ms - 40*day
	// Two points a minute apart over a month old: one is kept (hourly).
	added := h.Append("10.0.0.1", []map[string]any{{"t": old, "cpu": 5}, {"t": old + 60000, "cpu": 6}, {"t": ms - 1000, "cpu": 7, "fan": nil}}, num)
	if added != 3 {
		t.Fatalf("added %d", added)
	}
	if got := h.Get("10.0.0.1", 0); len(got) != 2 {
		t.Fatalf("kept %d, want 2 after thinning", len(got))
	}
	if h.Append("10.0.0.1", []map[string]any{{"t": ms - 5000, "cpu": 1}}, num) != 0 {
		t.Fatal("rewrote the past")
	}
	h.Flush()
	b, err := os.ReadFile(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"series":{"10.0.0.1":[{"t":`) {
		t.Fatalf("file %s", b)
	}
	again := NewHistory(dir)
	if len(again.Get("10.0.0.1", 0)) != 2 {
		t.Fatal("not loaded back")
	}
	again.Forget("")
	if len(again.Hosts()) != 0 {
		t.Fatal("forget all")
	}
}

func TestEventsFileAndRecent(t *testing.T) {
	e := NewEvents(t.TempDir())
	if filepath.Base(e.FileFor("..evil/host")) != "__evil_host.log" {
		t.Fatalf("file %s", e.FileFor("..evil/host"))
	}
	e.Record("10.0.0.1", Obj{{K: "type", V: "reboot"}})
	e.Record("10.0.0.1", Obj{{K: "type", V: "alert"}, {K: "state", V: "raised"}})
	got := e.Recent("10.0.0.1", RecentOpts{Type: "alert"})
	if len(got) != 1 {
		t.Fatalf("got %d", len(got))
	}
	var m map[string]any
	_ = json.Unmarshal(got[0], &m)
	if m["host"] != "10.0.0.1" || m["state"] != "raised" {
		t.Fatalf("record %v", m)
	}
	if !strings.HasPrefix(string(got[0]), `{"at":"`) {
		t.Fatal("key order")
	}
}

// The generations count comes from a query string; a huge one must not make
// ReadLines build a name for every generation before it reads anything.
func TestRecentIgnoresAHugeGenerationCount(t *testing.T) {
	e := NewEvents(t.TempDir())
	e.Record("10.0.0.1", Obj{{K: "type", V: "reboot"}})
	done := make(chan int, 1)
	go func() { done <- len(e.Recent("10.0.0.1", RecentOpts{Generations: 1e10})) }()
	select {
	case n := <-done:
		if n != 1 {
			t.Fatalf("got %d events", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Recent did not return with generations=1e10")
	}
	if n := len(ReadLines(e.FileFor("10.0.0.1"), 0, 1e10)); n != 1 {
		t.Fatalf("ReadLines got %d lines", n)
	}
}

func TestTrimDirDeletesOldestFirst(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-time.Hour)
	for i, name := range []string{"a.log", "b.log", "c.log", "d.log"} {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, make([]byte, 100), 0o600); err != nil {
			t.Fatal(err)
		}
		at := base.Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(f, at, at)
	}
	if n := TrimDir(dir, 250); n != 2 {
		t.Fatalf("deleted %d", n)
	}
	for name, want := range map[string]bool{"a.log": false, "b.log": false, "c.log": true, "d.log": true} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s kept=%v", name, err == nil)
		}
	}
	if n := TrimDir(dir, 250); n != 0 {
		t.Fatalf("deleted %d within the limit", n)
	}
}
