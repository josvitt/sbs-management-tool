package reads

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLldpPagesReadTheRecording(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	st, err := r.ReadLldpStatus()
	if err != nil {
		t.Fatal(err)
	}
	g := st["global"].(M)
	if g["chassisIdSubtype"] != "MAC address" || g["chassisId"] != "00:00:5e:00:53:01" || g["portIdSubtype"] != "Interface name" {
		t.Errorf("global %v", g)
	}
	if j, _ := json.Marshal(g["capEnabled"]); string(j) != `["Bridge","Router"]` {
		t.Errorf("capabilities %s", j)
	}
	ports := st["ports"].(L)
	if len(ports) != 28 {
		t.Fatalf("%d ports", len(ports))
	}
	p9 := ports[0].(M)
	if p9["neighbours"] != 1 || p9["admin"] != "txAndRx" || p9["remotePoe"] == nil || p9["localPoe"] == nil {
		t.Errorf("port 1 %v", p9)
	}
	l, err := r.ReadLldpLocal(1)
	if err != nil {
		t.Fatal(err)
	}
	if l["portId"] != "gi1/0/1" || l["portDesc"] != "GigabitEthernet1/0/1" || l["maxFrame"] == nil {
		t.Errorf("local %v", l)
	}
	if m := l["management"].(M); m["ipv4"] != "192.0.2.10" {
		t.Errorf("management %v", m)
	}
	if inv := l["inventory"].(M); inv["model"] != "C1300-24MGP-4X" {
		t.Errorf("inventory %v", inv)
	}
	if med := l["med"].(M); med["deviceClass"] != "Network connectivity" {
		t.Errorf("med %v", med)
	}
	if _, err := r.ReadLldpLocal(4000); err == nil {
		t.Error("a port the switch has not accepted")
	}

	if _, err := r.SetLldpMedNotify(4, true); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sent(sw), "|"); !strings.Contains(got, lldpMedPorts+".3.4=1") {
		t.Errorf("sent %s", got)
	}
	if _, err := r.SetLldpMedNotify(4, "yes"); err == nil {
		t.Error("a non-boolean accepted")
	}
}
