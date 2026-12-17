package api

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/collector"
)

// A page holding a read gets only the parts of the next read that changed,
// and the parts that went; a page holding a read the server does not
// remember gets the whole read.
func TestTheSnapshotRouteSendsOnlyWhatChanged(t *testing.T) {
	s := &Server{deltas: newDeltaCache()}
	snap := func(data map[string]any) *collector.Snapshot {
		return &collector.Snapshot{At: 1, Host: "h", Target: map[string]any{"host": "h"}, Data: data}
	}
	decode := func(b []byte) map[string]any {
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	first := decode(s.snapshotAnswer(snap(map[string]any{"collectedAt": "A", "ports": []any{1.0, 2.0}, "vlans": map[string]any{"x": 1.0}, "gone": 3.0}), "", true))
	if first["delta"] != nil || first["data"].(map[string]any)["gone"] != 3.0 {
		t.Fatalf("the first answer is not the whole read: %v", first)
	}
	next := decode(s.snapshotAnswer(snap(map[string]any{"collectedAt": "B", "ports": []any{1.0, 2.0}, "vlans": map[string]any{"x": 2.0}}), "A", true))
	if next["delta"] != true || next["base"] != "A" {
		t.Fatalf("not a delta: %v", next)
	}
	var keys []string
	for k := range next["data"].(map[string]any) {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if !reflect.DeepEqual(keys, []string{"collectedAt", "vlans"}) {
		t.Fatalf("changed parts %v", keys)
	}
	if !reflect.DeepEqual(next["removed"], []any{"gone"}) {
		t.Fatalf("removed %v", next["removed"])
	}
	whole := decode(s.snapshotAnswer(snap(map[string]any{"collectedAt": "C", "ports": []any{1.0}}), "unknown", true))
	if whole["delta"] != nil || whole["data"].(map[string]any)["ports"] == nil {
		t.Fatalf("an unknown base did not get the whole read: %v", whole)
	}
}
