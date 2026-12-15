package reads

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The VLAN groups are encoded as the rows .253 made and read back
// (vlan-extras-probe, 14 Dec 2026): the group number and createAndGo in one
// PDU, the protocol value length-prefixed, and the VLAN of a MAC group's
// mapping as Gauge32.
func TestTheVlanGroupsSendTheProbedRows(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	mac, sub, proto := V+".48.45.1.", V+".48.49.1.", "1.3.6.1.2.1.17.7.1.5.1.1."
	groups := []struct {
		body M
		want string
	}{
		{M{"kind": "mac", "mac": "00:00:5e:00:53:00", "mask": 48.0, "group": 7.0}, mac + "3.0.0.94.0.83.0.48=7 " + mac + "4.0.0.94.0.83.0.48=4"},
		{M{"kind": "mac", "mac": "00-00-5e-00-53-ff", "mask": 40.0, "group": 7.0}, mac + "3.0.0.94.0.83.0.40=7 " + mac + "4.0.0.94.0.83.0.40=4"},
		{M{"kind": "subnet", "ip": "192.0.2.77", "prefix": 24.0, "group": 8.0}, sub + "3.192.0.2.0.24=8 " + sub + "4.192.0.2.0.24=4"},
		{M{"kind": "protocol", "frame": "ethernet", "value": "0x0800", "group": 9.0}, proto + "3.1.2.8.0=9 " + proto + "4.1.2.8.0=4"},
		{M{"kind": "protocol", "frame": "llc", "value": "aaaa", "group": 9.0}, proto + "3.5.2.170.170=9 " + proto + "4.5.2.170.170=4"},
	}
	for _, c := range groups {
		out, err := r.AddVlanGroup(c.body)
		if err != nil {
			t.Errorf("%v: %v", c.body, err)
			continue
		}
		if got := sent(sw); len(got) != 1 || got[0] != c.want {
			t.Errorf("%v sent %q, want %q", c.body, got, c.want)
		}
		if out["via"] != "createAndGo" {
			t.Errorf("%v: via %v", c.body, out["via"])
		}
	}

	// A mapping: Gauge32 for a MAC group, Integer for the others; a
	// second write of the same mapping changes only its VLAN.
	if _, err := r.SetVlanGroupMap(M{"kind": "mac", "ifIndex": 4.0, "group": 7.0, "vlan": 1.0}); err != nil {
		t.Fatal(err)
	}
	pdus := sw.TakeSets()
	if len(pdus) != 1 || len(pdus[0]) != 2 || pdus[0][0].OID != V+".48.46.1.2.4.7" || pdus[0][0].Type != testswitch.Gauge32 || pdus[0][1].Num() != 4 {
		t.Errorf("MAC mapping sent %+v", pdus)
	}
	if _, err := r.SetVlanGroupMap(M{"kind": "subnet", "ifIndex": 4.0, "group": 8.0, "vlan": 1.0}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".48.50.1.2.4.8=1 "+V+".48.50.1.3.4.8=4" {
		t.Errorf("subnet mapping sent %q", got)
	}
	if _, err := r.SetVlanGroupMap(M{"kind": "subnet", "ifIndex": 4.0, "group": 8.0, "vlan": 2.0}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".48.50.1.2.4.8=2" {
		t.Errorf("subnet mapping change sent %q", got)
	}

	// The read shows them all.
	got, err := r.ReadVlanExtras()
	if err != nil {
		t.Fatal(err)
	}
	g := got.(M)["groups"].(M)
	if n := len(g["mac"].(L)); n != 2 {
		t.Errorf("%d MAC groups", n)
	}
	if p := g["protocol"].(L); len(p) != 2 || p[0].(M)["value"] != "0800" || p[0].(M)["frame"] != "ethernet" {
		t.Errorf("protocol groups %v", p)
	}
	if s := g["subnet"].(L); len(s) != 1 || s[0].(M)["ip"] != "192.0.2.0" || s[0].(M)["prefix"] != 24 {
		t.Errorf("subnet groups %v", s)
	}
	m := got.(M)["mappings"].(M)
	if s := m["subnet"].(L); len(s) != 1 || s[0].(M)["vlan"] != 2.0 {
		t.Errorf("subnet mappings %v", s)
	}

	// A group still mapped keeps its last row; the mapping goes first.
	if _, err := r.RemoveVlanGroup(M{"kind": "subnet", "ip": "192.0.2.0", "prefix": 24.0}); err == nil {
		t.Error("a mapped subnet group was removed")
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("the refused removal reached the switch: %q", got)
	}
	if _, err := r.RemoveVlanGroupMap(M{"kind": "subnet", "ifIndex": 4.0, "group": 8.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RemoveVlanGroup(M{"kind": "subnet", "ip": "192.0.2.0", "prefix": 24.0}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 2 || got[1] != sub+"4.192.0.2.0.24=6" {
		t.Errorf("removal sent %q", got)
	}
}

// GVRP: the switch-wide status, and a port's three settings in one PDU,
// "Dynamic VLAN Creation" and "GVRP Registration" as the inverse of the
// switch's restricted and forbidden flags.
func TestGvrpWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetGvrp(true); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != "1.3.6.1.2.1.17.7.1.1.5.0=1" {
		t.Errorf("sent %q", got)
	}
	if _, err := r.SetGvrpPort(4.0, M{"gvrp": true, "dynamicCreation": false, "registration": false}); err != nil {
		t.Fatal(err)
	}
	want := "1.3.6.1.2.1.17.7.1.4.5.1.4.4=1 1.3.6.1.2.1.17.7.1.4.5.1.7.4=1 " + V + ".64.8.1.1.4=1"
	if got := sent(sw); len(got) != 1 || got[0] != want {
		t.Errorf("sent %q, want %q", got, want)
	}
	got, err := r.ReadVlanExtras()
	if err != nil {
		t.Fatal(err)
	}
	gv := got.(M)["gvrp"].(M)
	if gv["on"] != true {
		t.Errorf("on %v", gv["on"])
	}
	for _, p := range gv["ports"].(L) {
		if p.(M)["ifIndex"] == 4 && (p.(M)["gvrp"] != true || p.(M)["dynamicCreation"] != false || p.(M)["registration"] != false) {
			t.Errorf("port 4 %v", p)
		}
	}
	if _, err := r.SetGvrpPort(4.0, M{}); err == nil {
		t.Error("an empty change was taken")
	}
}

// Bad bodies never reach the switch.
func TestBadVlanGroupsAreRefusedBeforeTheSwitch(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	for _, b := range []M{
		{"kind": "vlan", "group": 1.0},
		{"kind": "mac", "mac": "00:00:5e:00:53", "group": 1.0},
		{"kind": "mac", "mac": "00:00:5e:00:53:00", "mask": 8.0, "group": 1.0},
		{"kind": "subnet", "ip": "192.0.2.0", "prefix": 33.0, "group": 1.0},
		{"kind": "subnet", "ip": "192.0.2.0", "prefix": 24.0, "group": 0.0},
		{"kind": "protocol", "frame": "ethernet", "value": "0500", "group": 1.0},
		{"kind": "protocol", "frame": "snap", "value": "0800", "group": 1.0},
		{"kind": "protocol", "frame": "ethernet", "value": "08", "group": 1.0},
	} {
		if _, err := r.AddVlanGroup(b); err == nil {
			t.Errorf("%v was taken", b)
		}
		if got := sent(sw); len(got) != 0 {
			t.Errorf("%v reached the switch: %q", b, got)
		}
	}
	for _, b := range []M{
		{"kind": "mac", "ifIndex": 4.0, "group": 99.0, "vlan": 1.0},
		{"kind": "mac", "ifIndex": 4.0, "group": 7.0, "vlan": 4095.0},
	} {
		if _, err := r.SetVlanGroupMap(b); err == nil {
			t.Errorf("%v was taken", b)
		}
		if got := sent(sw); len(got) != 0 {
			t.Errorf("%v reached the switch: %q", b, got)
		}
	}
}
