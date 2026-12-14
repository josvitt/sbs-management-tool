package reads

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// A private VLAN is made the way .253 took it (vlan-more-probe, 14 Dec
// 2026): each secondary's type row, then the primary's, each with
// createAndGo in one PDU, then one association row per secondary.
func TestPrivateVlanSendsTheProbedRows(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	pt, pm := V+".48.59.1.", V+".48.60.1."
	if _, err := r.SetPrivateVlan(M{"primary": 10.0, "isolated": 11.0, "shared": "12,123"}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		pt + "2.11=2 " + pt + "4.11=4", pt + "2.12=3 " + pt + "4.12=4", pt + "2.123=3 " + pt + "4.123=4", pt + "2.10=1 " + pt + "4.10=4",
		pm + "7.10.11=4", pm + "7.10.12=4", pm + "7.10.123=4",
	}
	if got := sent(sw); len(got) != len(want) {
		t.Fatalf("sent %q", got)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("PDU %d: %q, want %q", i, got[i], want[i])
			}
		}
	}
	got, err := r.ReadVlanMore()
	if err != nil {
		t.Fatal(err)
	}
	pv := got.(M)["private"].(M)["vlans"].(L)
	if len(pv) != 1 || pv[0].(M)["primary"] != 10 || pv[0].(M)["isolated"] != 11 || len(pv[0].(M)["shared"].([]int)) != 2 {
		t.Errorf("private VLANs %v", pv)
	}

	// An edit drops community 123 and the isolated VLAN, and adds 998.
	if _, err := r.SetPrivateVlan(M{"primary": 10.0, "shared": []any{12.0, 998.0}}); err != nil {
		t.Fatal(err)
	}
	want = []string{pm + "7.10.11=6", pt + "4.11=6", pm + "7.10.123=6", pt + "4.123=6", pt + "2.998=3 " + pt + "4.998=4", pm + "7.10.998=4"}
	if got := sent(sw); len(got) != len(want) {
		t.Fatalf("edit sent %q", got)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("edit PDU %d: %q, want %q", i, got[i], want[i])
			}
		}
	}

	// A VLAN of one private VLAN can't join another.
	if _, err := r.SetPrivateVlan(M{"primary": 11.0, "isolated": 12.0}); err == nil {
		t.Error("VLAN 12 joined a second private VLAN")
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("the refused change reached the switch: %q", got)
	}

	if _, err := r.RemovePrivateVlan(M{"primary": 10.0}); err != nil {
		t.Fatal(err)
	}
	want = []string{pm + "7.10.12=6", pt + "4.12=6", pm + "7.10.998=6", pt + "4.998=6", pt + "4.10=6"}
	if got := sent(sw); len(got) != len(want) {
		t.Fatalf("removal sent %q", got)
	}
}

// The multicast TV writes: a group range with its count, an access port's
// TV VLAN and a CPE VLAN's TV VLAN as Gauge32, and the tunneling CoS.
func TestMulticastTvWrites(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	g := V + ".55.2.10.1."
	if _, err := r.AddTvGroup(M{"vlan": 10.0, "start": "239.255.0.1", "end": "239.255.0.4"}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != g+"4.10.239.255.0.1=4 "+g+"3.10.239.255.0.1=4" {
		t.Errorf("group sent %q", got)
	}
	if _, err := r.SetAccessTvVlan(M{"ifIndex": 4.0, "vlan": 10.0}); err != nil {
		t.Fatal(err)
	}
	pdus := sw.TakeSets()
	if len(pdus) != 1 || pdus[0][0].OID != V+".48.62.1.2.4" || pdus[0][0].Type != testswitch.Gauge32 || pdus[0][0].Num() != 10 {
		t.Errorf("access port sent %+v", pdus)
	}
	if _, err := r.AddCpeVlan(M{"cpe": 300.0, "vlan": 10.0}); err != nil {
		t.Fatal(err)
	}
	pdus = sw.TakeSets()
	if len(pdus) != 1 || len(pdus[0]) != 2 || pdus[0][0].OID != V+".48.51.1.2.300" || pdus[0][0].Type != testswitch.Gauge32 || pdus[0][1].Num() != 4 {
		t.Errorf("CPE map sent %+v", pdus)
	}
	if _, err := r.SetTunnelCos(M{"cos": 3.0}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != V+".48.79.0=3" {
		t.Errorf("CoS sent %q", got)
	}
	got, err := r.ReadVlanMore()
	if err != nil {
		t.Fatal(err)
	}
	tv := got.(M)["tv"].(M)
	if gr := tv["groups"].(L); len(gr) != 1 || gr[0].(M)["end"] != "239.255.0.4" || gr[0].(M)["size"] != int64(4) {
		t.Errorf("groups %v", gr)
	}
	if c := tv["cpe"].(L); len(c) != 1 || c[0].(M)["cpe"] != 300 {
		t.Errorf("cpe %v", c)
	}
	for _, p := range tv["ports"].(L) {
		if p.(M)["ifIndex"] == 4 && p.(M)["tvVlan"] != 10.0 {
			t.Errorf("port 4 %v", p)
		}
	}
	if m := got.(M)["mapping"].(M); m["cos"] != 3.0 || m["max"] != 0.0 {
		t.Errorf("mapping %v", m)
	}
	if _, err := r.RemoveTvGroup(M{"vlan": 10.0, "start": "239.255.0.1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RemoveCpeVlan(M{"cpe": 300.0}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 2 || got[0] != g+"3.10.239.255.0.1=6" || got[1] != V+".48.51.1.3.300=6" {
		t.Errorf("removals sent %q", got)
	}
}

// Bad bodies never reach the switch.
func TestBadVlanMoreWritesAreRefusedBeforeTheSwitch(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	try := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s was taken", what)
		}
		if got := sent(sw); len(got) != 0 {
			t.Errorf("%s reached the switch: %q", what, got)
		}
	}
	_, err := r.SetPrivateVlan(M{"primary": 1.0})
	try("VLAN 1 as primary", err)
	_, err = r.SetPrivateVlan(M{"primary": 10.0, "isolated": 10.0})
	try("the primary as its own isolated VLAN", err)
	_, err = r.SetPrivateVlan(M{"primary": 10.0, "shared": "3001"})
	try("a VLAN the switch doesn't have", err)
	_, err = r.AddTvGroup(M{"vlan": 10.0, "start": "192.0.2.1"})
	try("a unicast group", err)
	_, err = r.AddTvGroup(M{"vlan": 10.0, "start": "239.255.255.255", "size": 2.0})
	try("a range past 239.255.255.255", err)
	_, err = r.SetTunnelCos(M{"cos": 8.0})
	try("CoS 8", err)
	_, err = r.SetCustomerTvVlans(M{"ifIndex": 4.0, "vlans": "10"})
	try("customer VLANs on an access port", err)
}
