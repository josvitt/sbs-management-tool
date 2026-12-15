package reads

import (
	"strings"
	"testing"
)

func TestAsvReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadAsv()
	if err != nil {
		t.Fatal(err)
	}
	m := v.(M)
	if m["vlan"] != 0.0 || m["cos"] != 5.0 || m["aging"] != 1440.0 {
		t.Errorf("settings %v %v %v", m["vlan"], m["cos"], m["aging"])
	}
	if l := m["sources"].(L); len(l) != 0 {
		t.Errorf("sources %v", l)
	}
	ifs := m["interfaces"].(L)
	// 28 ports and Po1, as on .253.
	if len(ifs) != 29 || ifs[0].(M)["ifIndex"] != 1 || ifs[0].(M)["enabled"] != false || ifs[28].(M)["ifIndex"] != 1000 {
		t.Errorf("interfaces %d %v", len(ifs), ifs)
	}
}

func TestAsvSourceIndexDecoding(t *testing.T) {
	// The rows .253 made (gui-extras-probe, 15 Dec 2026): OUI 00:11:aa is
	// the MAC with its last three bytes 0, then true (1); a MAC address
	// ends in false (2).
	mac, oui, ok := asvSourceOf([]int{0, 17, 170, 0, 0, 0, 1})
	if !ok || !oui || asvSourceText(mac, oui) != "00:11:aa" {
		t.Errorf("oui %v %v %v", mac, oui, ok)
	}
	mac, oui, ok = asvSourceOf([]int{0, 17, 170, 1, 2, 3, 2})
	if !ok || oui || asvSourceText(mac, oui) != "00:11:aa:01:02:03" {
		t.Errorf("mac %v %v %v", mac, oui, ok)
	}
	if _, _, ok = asvSourceOf([]int{0, 17, 170, 1, 2, 3, 3}); ok {
		t.Error("a TruthValue of 3")
	}
}

func TestAsvWritesSendOnePDUEach(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetAsvSettings(M{"vlan": 11, "cos": 4, "aging": 60}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".48.80.0=11 "+V+".48.81.0=4 "+V+".48.82.0=60" {
		t.Errorf("settings %q", got)
	}
	for _, bad := range []M{{"cos": 8}, {"aging": 0}, {"aging": 43201}, {"vlan": 4095}, {}} {
		if _, err := r.SetAsvSettings(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, err := r.AddAsvSource(M{"type": "oui", "source": "00-11-AA", "description": "cameras"}); err != nil {
		t.Fatal(err)
	}
	ix := "0.17.170.0.0.0.1"
	if got := sent(sw); len(got) != 1 || got[0] != V+".48.83.1.3."+ix+"=0 "+V+".48.83.1.6."+ix+"=4" {
		t.Errorf("add %q", got)
	}
	l := r.readAsvSources()
	if len(l) != 1 || l[0].(M)["source"] != "00:11:aa" || l[0].(M)["type"] != "oui" || l[0].(M)["description"] != "cameras" {
		t.Fatalf("read back %v", l)
	}
	if _, err := r.AddAsvSource(M{"type": "oui", "source": "00:11:aa"}); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("second add: %v", err)
	}
	if _, err := r.AddAsvSource(M{"type": "mac", "source": "00:11:aa"}); err == nil {
		t.Error("a 3-byte MAC address accepted")
	}
	if _, err := r.AddAsvSource(M{"type": "mac", "source": "00:11:aa:01:02:03"}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".48.83.1.6.0.17.170.1.2.3.2=4" {
		t.Errorf("add mac %q", got)
	}
	if _, err := r.SetAsvSourceDescription(M{"key": ix, "description": "door"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DeleteAsvSource(M{"key": ix}); err != nil {
		t.Fatal(err)
	}
	sent(sw)
	if l := r.readAsvSources(); len(l) != 1 || l[0].(M)["type"] != "mac" {
		t.Errorf("after delete %v", l)
	}
	if _, err := r.SetAsvInterface(M{"ifIndex": 4, "enabled": true}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".48.84.1.1.4=1" {
		t.Errorf("interface %q", got)
	}
}

func TestSnmpFilterWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	v, _ := r.ReadSnmpFilters()
	if l := v.(M)["filters"].(L); len(l) != 0 {
		t.Fatalf("recording %v", l)
	}
	if _, err := r.AddSnmpFilter(M{"name": "sbslab", "subtree": "ip", "included": true}); err != nil {
		t.Fatal(err)
	}
	// The row .253 made from the same SET (gui-extras-probe, 15 Dec 2026).
	ix := "6.115.98.115.108.97.98.1.3.6.1.2.1.4"
	if got := sent(sw); len(got) != 1 || got[0] != "1.3.6.1.6.3.13.1.3.1.3."+ix+"=1 1.3.6.1.6.3.13.1.3.1.5."+ix+"=4" {
		t.Errorf("add %q", got)
	}
	v, _ = r.ReadSnmpFilters()
	l := v.(M)["filters"].(L)
	if len(l) != 1 || l[0].(M)["name"] != "sbslab" || l[0].(M)["subtree"] != "1.3.6.1.2.1.4" || l[0].(M)["subtreeName"] != "ip" || l[0].(M)["included"] != true {
		t.Fatalf("read back %v", l)
	}
	if _, err := r.SetSnmpFilter(M{"key": ix, "included": false}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != "1.3.6.1.6.3.13.1.3.1.3."+ix+"=2" {
		t.Errorf("change %q", got)
	}
	for _, bad := range []M{{"name": "", "subtree": "1.3.6"}, {"name": "has space", "subtree": "1.3.6"}, {"name": "x", "subtree": "1.3.x"}, {"name": "x", "subtree": "1"}} {
		if _, err := r.AddSnmpFilter(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, err := r.DeleteSnmpFilter(M{"key": ix}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != "1.3.6.1.6.3.13.1.3.1.5."+ix+"=6" {
		t.Errorf("delete %q", got)
	}
}

func TestQosRateLimitWithBurst(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	v, err := r.ReadQos()
	if err != nil {
		t.Fatal(err)
	}
	var p4 M
	for _, x := range v.(M)["ports"].(L) {
		if x.(M)["ifIndex"] == 4 {
			p4 = x.(M)
		}
	}
	if p4 == nil || p4["rateLimit"] != 64000.0 || p4["rateBurst"] != 128000.0 {
		t.Fatalf("gi1/0/4 %v", p4)
	}
	if _, err := r.SetQosRateLimit(4, 2000, 5000); err != nil {
		t.Fatal(err)
	}
	// One PDU, as .253 took it (gui-extras-probe): the rate and the burst
	// of the port's storm control row for traffic "all".
	if got := sent(sw); len(got) != 1 || got[0] != V+".77.12.1.2.4.6=2000 "+V+".77.12.1.5.4.6=5000" {
		t.Errorf("rate and burst %q", got)
	}
	if _, err := r.SetQosRateLimit(4, 2000, 2999); err == nil {
		t.Error("a burst under 3000 accepted")
	}
	if _, err := r.SetQosRateLimit(4, 0, 5000); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".77.12.1.2.4.6=0" {
		t.Errorf("off %q", got)
	}
}
