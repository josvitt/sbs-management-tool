package reads

import (
	"strings"
	"testing"
)

// The IPv6 first hop security read, on the recording of .253 (11 Dec
// 2026: every feature off, every setting at its default, the switch's two
// built-in policies for each feature).
func TestFhsReadsTheRecording(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	got, err := r.ReadFhs()
	if err != nil {
		t.Fatal(err)
	}
	d := got.(M)
	if d["supported"] != true {
		t.Fatalf("supported %v", d["supported"])
	}
	for _, f := range d["features"].(L) {
		if len(f.(M)["vlans"].(L)) != 0 {
			t.Errorf("%v is on for %v", f.(M)["key"], f.(M)["vlans"])
		}
	}
	set := d["settings"].(M)
	nb := set["binding"].(M)
	if nb["lifetime"] != 300 || nb["maxPerVlan"] != nil || nb["addressConfig"] != "autoconfig-manual" || nb["logBinding"] != false {
		t.Errorf("binding settings %v", nb)
	}
	ra := set["raGuard"].(M)
	if ra["hopLimitMin"] != 0 || ra["managedFlag"] != "off" || ra["prefMax"] != "off" {
		t.Errorf("RA guard settings %v", ra)
	}
	if nd := set["ndInspection"].(M); nd["secLevelMin"] != nil || nd["validateMac"] != false {
		t.Errorf("ND inspection settings %v", nd)
	}
	if dg := set["dhcpGuard"].(M); dg["prefMin"] != nil || dg["prefMax"] != nil {
		t.Errorf("DHCPv6 guard settings %v", dg)
	}
	var names []string
	for _, p := range d["policies"].(L) {
		pm := p.(M)
		names = append(names, pm["feature"].(string)+":"+pm["name"].(string))
		if pm["builtin"] != true {
			t.Errorf("%v is not built in", pm)
		}
	}
	if len(names) != 11 || !strings.Contains(strings.Join(names, " "), "sourceGuard:port_default") {
		t.Errorf("policies %v", names)
	}
	if _, ok := d["counters"]; ok {
		t.Error("the counters are read while every feature is off")
	}
}

// Turning a feature on for a VLAN writes its whole list with the one bit
// set, in one PDU, and reads it back; off clears it again.
func TestFhsVlanOnAndOff(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	out, err := r.SetFhsVlan("raGuard", 12.0, true)
	if err != nil {
		t.Fatal(err)
	}
	pdus := sw.TakeSets()
	if len(pdus) != 1 || len(pdus[0]) != 1 || pdus[0][0].OID != fhsEnableOID(3, 0) {
		t.Fatalf("on sent %v", pdus)
	}
	b := pdus[0][0].Value.Bytes
	if len(b) != 128 || b[1] != 0x10 {
		t.Errorf("list %x", b)
	}
	if out["via"] == nil {
		t.Errorf("no via: %v", out)
	}
	on, _, _ := r.FhsEnabled()
	if len(on["raGuard"]) != 1 || on["raGuard"][0] != 12 || len(on["dhcpGuard"]) != 0 {
		t.Errorf("after on: %v", on)
	}
	if _, err := r.SetFhsVlan("raGuard", 12.0, false); err != nil {
		t.Fatal(err)
	}
	on, _, _ = r.FhsEnabled()
	if len(on["raGuard"]) != 0 {
		t.Errorf("after off: %v", on)
	}
	if _, err := r.SetFhsVlan("nonsense", 12.0, true); err == nil {
		t.Error("an unknown feature was taken")
	}
}

// The switch-wide settings: each one PDU, "none" written as the MIB's -2,
// and a min above its max refused before anything is sent.
func TestFhsSettings(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetFhsSettings(M{"binding.maxPerVlan": 100.0, "raGuard.managedFlag": "must-be-on"}); err != nil {
		t.Fatal(err)
	}
	got := sent(sw)
	want := []string{fhsOID(4, "12.0") + "=100", fhsOID(3, "10.0") + "=2"}
	if strings.Join(got, ";") != strings.Join(want, ";") {
		t.Errorf("sent %q, want %q", got, want)
	}
	if _, err := r.SetFhsSettings(M{"binding.maxPerVlan": nil}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != fhsOID(4, "12.0")+"=-2" {
		t.Errorf("none sent %q", got)
	}
	if _, err := r.SetFhsSettings(M{"raGuard.hopLimitMin": 200.0, "raGuard.hopLimitMax": 100.0}); err == nil || !strings.Contains(err.Error(), "is more than") {
		t.Errorf("min above max: %v", err)
	}
	if _, err := r.SetFhsSettings(M{"binding.lifetime": 10.0}); err == nil || !strings.Contains(err.Error(), "must be") {
		t.Errorf("lifetime 10: %v", err)
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("a refused change sent %q", got)
	}
	// Raising both hop limits above the max: max goes first.
	if _, err := r.SetFhsSettings(M{"raGuard.hopLimitMax": 100.0}); err != nil {
		t.Fatal(err)
	}
	sent(sw)
	if _, err := r.SetFhsSettings(M{"raGuard.hopLimitMin": 150.0, "raGuard.hopLimitMax": 200.0}); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 2 || !strings.HasPrefix(got[0], fhsOID(3, "9.0")) {
		t.Errorf("raising both sent %q", got)
	}
}
