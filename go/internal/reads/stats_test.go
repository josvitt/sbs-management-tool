package reads

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The Statistics pages' read on .253's recording (OID survey, 11-12 Dec
// 2026): every front-panel port and the port channel carry the Interface,
// Etherlike and RMON counters, each port its sFlow counts. 802.1X was on
// when the collection was recorded, so the EAPOL counters are read; GVRP
// is off, so its counters are not.
func TestStatsReadsEachPortsCounters(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	v, err := r.ReadStats()
	if err != nil {
		t.Fatal(err)
	}
	d := v.(M)
	byIf := func(key string) map[int]M {
		out := map[int]M{}
		for _, x := range d[key].(L) {
			m := x.(M)
			out[int(Number(m["ifIndex"]))] = m
		}
		return out
	}
	ifs := byIf("interfaces")
	if len(ifs) != 29 || ifs[1000] == nil {
		t.Errorf("interface counters for %d interfaces, want the 28 ports and Po1", len(ifs))
	}
	if g := ifs[1]; g == nil || Number(g["rxOctets"]) <= 0 || g["txUnicast"] == nil || g["rxErrors"] == nil {
		t.Errorf("gi1/0/1's interface counters: %v", g)
	}
	el := byIf("etherlike")
	if g := el[1]; g == nil || g["fcsErrors"] == nil || g["pauseRx"] == nil || g["macRxErrors"] == nil {
		t.Errorf("gi1/0/1's Etherlike counters: %v", el[1])
	}
	rm := byIf("rmon")
	if g := rm[1]; g == nil || Number(g["packets"]) <= 0 || g["pkts1024up"] == nil || g["dropEvents"] == nil {
		t.Errorf("gi1/0/1's RMON statistics: %v", rm[1])
	}
	sf := byIf("sflow")
	if len(sf) != 28 || sf[4] == nil || sf[4]["samples"] == nil {
		t.Errorf("sFlow statistics for %d ports, gi1/0/4: %v", len(sf), sf[4])
	}
	if eap := d["eap"].(M); eap["on"] != true || len(eap["ports"].(L)) != 28 {
		t.Errorf("802.1X is on in the recording: on %v, %d ports", eap["on"], len(eap["ports"].(L)))
	}
	if gv := d["gvrp"].(M); gv["on"] != false || len(gv["ports"].(L)) != 0 {
		t.Errorf("GVRP is off on .253, so nothing is read: %v", gv)
	}
	pol := d["policers"].(M)
	if len(pol["single"].(L)) != 0 || len(pol["aggregate"].(L)) != 0 {
		t.Errorf("no policer statistics in basic mode: %v", pol)
	}
}

// With 802.1X and GVRP on, their counters are read for each port, under
// the names the switch's own pages use.
func TestStatsReadsEapAndGvrpWhenOn(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	n := func(v int64) testswitch.Value { return testswitch.Value{Type: testswitch.Counter32, Uint: uint64(v)} }
	extra := []testswitch.Varbind{
		{OID: dot1xAuthOn, Value: testswitch.Value{Type: testswitch.Integer, Int: 1}},
		{OID: gvrpOn, Value: testswitch.Value{Type: testswitch.Integer, Int: 1}},
	}
	for c := 1; c <= 12; c++ {
		extra = append(extra, testswitch.Varbind{OID: gvrpStats + "." + itoa(c) + ".3", Value: n(int64(100 + c))})
	}
	for c := 1; c <= 7; c++ {
		extra = append(extra, testswitch.Varbind{OID: gvrpErrors + "." + itoa(c) + ".3", Value: n(int64(c))})
	}
	sw.Reset(extra)
	v, err := r.ReadStats()
	if err != nil {
		t.Fatal(err)
	}
	d := v.(M)
	eap := d["eap"].(M)
	ports := eap["ports"].(L)
	if eap["on"] != true || len(ports) != 28 {
		t.Fatalf("802.1x EAP: on %v, %d ports", eap["on"], len(ports))
	}
	// gi1/0/1 sent 6 EAPOL EAP authenticator frames in the survey.
	if p := ports[0].(M); int(Number(p["ifIndex"])) != 1 || Number(p["authEapTx"]) != 6 || p["lastSource"] != nil {
		t.Errorf("gi1/0/1's EAPOL counters: %v", p)
	}
	gv := d["gvrp"].(M)
	var g3 M
	for _, x := range gv["ports"].(L) {
		if m := x.(M); int(Number(m["ifIndex"])) == 3 {
			g3 = m
		}
	}
	if g3 == nil {
		t.Fatalf("no GVRP counters for gi1/0/3: %v", gv)
	}
	rx, tx, e := g3["rx"].(M), g3["tx"].(M), g3["errors"].(M)
	// RJE (1) is Join Empty received, SLA (12) Leave All sent; InvAlen (5)
	// is the invalid attribute length, InvEvent (6) the invalid event.
	if Number(rx["joinEmpty"]) != 101 || Number(rx["leaveAll"]) != 106 || Number(tx["joinEmpty"]) != 107 || Number(tx["leaveAll"]) != 112 ||
		Number(e["invalidAttributeLength"]) != 5 || Number(e["invalidEvent"]) != 6 {
		t.Errorf("gi1/0/3's GVRP counters: %v", g3)
	}
}
