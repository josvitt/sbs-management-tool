package reads

import (
	"strings"
	"testing"
)

func TestCdpReadsAndWritesTheRecording(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	v, err := r.ReadCdp()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	ports := m["ports"].(L)
	if len(ports) != 28 || m["enabled"] != false {
		t.Fatalf("ports %d, enabled %v", len(ports), m["enabled"])
	}
	p4 := ports[3].(M)
	if p4["ifIndex"] != 4 || p4["enabled"] != true || p4["logVoice"] != true || p4["logDuplex"] != true || p4["stats"] == nil {
		t.Errorf("port 4 %v", p4)
	}
	if _, err := r.SetCdpInterface(M{"ifIndex": 4, "logVoice": false, "enabled": false}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(sent(sw), "|")
	if !strings.Contains(got, "1.3.6.1.4.1.9.9.23.1.1.1.1.2.4=2") || !strings.Contains(got, V+".137.10.0=") {
		t.Errorf("sent %s", got)
	}
	v, _ = r.ReadCdp()
	p4 = v.(M)["ports"].(L)[3].(M)
	p3 := v.(M)["ports"].(L)[2].(M)
	if p4["logVoice"] != false || p4["enabled"] != false || p4["logNative"] != true || p3["logVoice"] != true {
		t.Errorf("after: port 4 %v, port 3 %v", p4, p3)
	}
	if _, err := r.SetCdpInterface(M{"ifIndex": 4}); err == nil {
		t.Error("nothing to change accepted")
	}
	l, err := r.ReadCdpLocal(1)
	if err != nil {
		t.Fatal(err)
	}
	if c := l["capabilities"].(L); len(c) != 3 || c[0] != "Router" || c[1] != "Switch" || c[2] != "IGMP" || l["portId"] != "gi1/0/1" || l["duplex"] != "full" {
		t.Errorf("local %v", l)
	}
	sent(sw)
	if _, err := r.ClearCdpCounters(nil); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".137.5.0=1" {
		t.Errorf("clear %q", got)
	}
}
