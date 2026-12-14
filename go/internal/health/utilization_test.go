package health

import (
	"testing"
	"time"
)

// Port Utilization is the bytes moved between two full reads against the
// port's speed: 1 Gb/s for 300 s moves 37.5 GB at full use. A port whose
// counters went back (cleared) or that has no speed has no figure.
func TestPortUtilizationFromTwoReads(t *testing.T) {
	row := func(ix string, speed, in, out float64) Row {
		return Row{"index": ix, "rlifPresentHighSpeed": Cell{"value": speed},
			"rlifPresentHCInOctets": Cell{"value": in}, "rlifPresentHCOutOctets": Cell{"value": out}}
	}
	prev := &Previous{Interfaces: []PrevIf{
		{Index: "1", InOctets: 1000.0, OutOctets: 1000.0},
		{Index: "2", InOctets: 5e9, OutOctets: 0.0},
		{Index: "3", InOctets: 0.0, OutOctets: 0.0},
	}}
	got := portUtilization([]Row{
		row("1", 1000, 1000+3.75e9, 1000+37.5e9), // 10% in, 100% out
		row("2", 1000, 1e9, 1e6),                 // cleared: in went back
		row("3", 0, 1e6, 1e6),                    // down: no speed
		row("4", 1000, 1e6, 1e6),                 // not read last time
	}, prev, 300*time.Second)
	ports := got["ports"].([]any)
	if got["seconds"] != 300.0 || len(ports) != 2 {
		t.Fatalf("got %v", got)
	}
	p1, p2 := ports[0].(map[string]any), ports[1].(map[string]any)
	if p1["index"] != "1" || p1["rx"] != 10.0 || p1["tx"] != 100.0 {
		t.Errorf("gi1/0/1: %v", p1)
	}
	if p2["index"] != "2" || p2["rx"] != nil || p2["tx"] == nil {
		t.Errorf("a cleared counter has no figure, the other still has one: %v", p2)
	}
}
