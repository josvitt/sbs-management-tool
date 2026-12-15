package reads

import (
	"strings"
	"testing"
)

// fhsFind is the reader's policy (or port attachment, port > 0) by name.
func fhsFind(t *testing.T, r *R, feature, name string, port int) M {
	t.Helper()
	got, err := r.ReadFhs()
	if err != nil {
		t.Fatal(err)
	}
	if port > 0 {
		for _, a := range got.(M)["portAttachments"].(L) {
			if a := a.(M); a["feature"] == feature && a["policy"] == name && a["ifIndex"] == port {
				return a
			}
		}
		return nil
	}
	for _, p := range got.(M)["policies"].(L) {
		if p := p.(M); p["feature"] == feature && p["name"] == name {
			return p
		}
	}
	return nil
}

// fhsInts is a reader VLAN list as ints.
func fhsInts(v any) []int {
	var out []int
	if l, ok := v.(L); ok {
		for _, x := range l {
			out = append(out, x.(int))
		}
	}
	return out
}

// An RA guard policy is made the way .253 took it (fhs-attach-probe, 15 Dec
// 2026): every setting, the ones not given as inherit (-1), and createAndGo
// in one PDU, indexed by the name as IMPLIED octets.
func TestFhsPolicyIsMadeInOnePDU(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetFhsPolicy("raGuard", "sbsdoc", map[string]any{"role": "router", "hopLimitMin": 10.0}, true); err != nil {
		t.Fatal(err)
	}
	ix := ".115.98.115.100.111.99"
	got := sent(sw)
	if len(got) != 1 {
		t.Fatalf("sent %q", got)
	}
	for _, want := range []string{fhsOID(3, "1.1.2"+ix) + "=2", fhsOID(3, "1.1.3"+ix) + "=10", fhsOID(3, "1.1.4"+ix) + "=-1", fhsOID(3, "1.1.13"+ix) + "=4"} {
		if !strings.Contains(got[0]+" ", want+" ") {
			t.Errorf("the PDU has no %s: %s", want, got[0])
		}
	}
	p := fhsFind(t, r, "raGuard", "sbsdoc", 0)
	if p == nil {
		t.Fatal("the reader does not list the new policy")
	}
	if set := p["settings"].(M); set["role"] != "router" || set["hopLimitMin"] != 10 {
		t.Errorf("settings %v", set)
	}

	// An edit sends only the setting changed.
	if _, err := r.SetFhsPolicy("raGuard", "sbsdoc", map[string]any{"hopLimitMin": "inherit"}, false); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != fhsOID(3, "1.1.3"+ix)+"=-1" {
		t.Errorf("edit sent %q", got)
	}

	// The same name again, a built-in name and a bad name are refused before
	// anything is sent.
	for _, name := range []string{"sbsdoc", "vlan_default", "two words", strings.Repeat("x", 33)} {
		if _, err := r.SetFhsPolicy("raGuard", name, map[string]any{}, true); err == nil {
			t.Errorf("%q was taken", name)
		}
	}
	if _, err := r.SetFhsPolicy("raGuard", "sbsdoc", map[string]any{"hopLimitMin": 300.0}, false); err == nil {
		t.Error("a hop limit of 300 was taken")
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("a refused change reached the switch: %q", got)
	}

	if _, err := r.DeleteFhsPolicy("raGuard", "sbsdoc"); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != fhsOID(3, "1.1.13"+ix)+"=6" {
		t.Errorf("delete sent %q", got)
	}
	if fhsFind(t, r, "raGuard", "sbsdoc", 0) != nil {
		t.Error("the deleted policy is still listed")
	}
}

// A VLAN attachment is the policy's own four VLAN lists (.5). A VLAN takes
// one policy per feature: attaching a second moves the VLAN to it.
func TestFhsPolicyVlansAreItsLists(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	for _, n := range []string{"sbsa", "sbsb"} {
		if _, err := r.SetFhsPolicy("raGuard", n, map[string]any{}, true); err != nil {
			t.Fatal(err)
		}
	}
	sw.TakeSets()
	if _, err := r.SetFhsPolicyVlans("raGuard", "sbsa", "12,3990"); err != nil {
		t.Fatal(err)
	}
	got := sentBytes(sw)
	ix := impliedIx("sbsa")
	if len(got) != 1 || !strings.Contains(got[0], fhsOID(3, "5.1.2."+ix)+"=0010") || !strings.Contains(got[0], fhsOID(3, "5.1.5."+ix)+"=") {
		t.Errorf("sent %q", got)
	}
	if v := fhsInts(fhsFind(t, r, "raGuard", "sbsa", 0)["vlans"]); len(v) != 2 {
		t.Errorf("sbsa VLANs %v", v)
	}
	if _, err := r.SetFhsPolicyVlans("raGuard", "sbsb", "12"); err != nil {
		t.Fatal(err)
	}
	if v := fhsInts(fhsFind(t, r, "raGuard", "sbsa", 0)["vlans"]); len(v) != 1 || v[0] != 3990 {
		t.Errorf("VLAN 12 stayed on sbsa too: %v", v)
	}
	// The built-in policies' lists are the switch's: refused.
	if _, err := r.SetFhsPolicyVlans("raGuard", "vlan_default", "12"); err == nil {
		t.Error("vlan_default's lists were written")
	}
	if _, err := r.SetFhsPolicyVlans("raGuard", "sbsa", ""); err != nil {
		t.Fatal(err)
	}
	if v := fhsInts(fhsFind(t, r, "raGuard", "sbsa", 0)["vlans"]); len(v) != 0 {
		t.Errorf("detached sbsa still has %v", v)
	}
}

// A port attachment for all VLANs is createAndGo with the lists all ones,
// the last ending fc (VLANs 4095 and 4096 clear), as .253 makes them.
func TestFhsPortAttachmentForAllVlans(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetFhsPolicy("raGuard", "sbsp", map[string]any{}, true); err != nil {
		t.Fatal(err)
	}
	sw.TakeSets()
	if _, err := r.SetFhsPortPolicy("raGuard", 4.0, "sbsp", "all", true); err != nil {
		t.Fatal(err)
	}
	got := sentBytes(sw)
	ix := "4." + impliedIx("sbsp")
	if len(got) != 1 || !strings.Contains(got[0], fhsOID(3, "2.1.6."+ix)+"="+strings.Repeat("ff", 127)+"fc") || !strings.HasSuffix(got[0], fhsOID(3, "2.1.7."+ix)+"=4") {
		t.Errorf("sent %q", got)
	}
	a := fhsFind(t, r, "raGuard", "sbsp", 4)
	if a == nil || len(fhsInts(a["vlans"])) != 4094 {
		t.Fatalf("attachment %v", a)
	}
	if _, err := r.SetFhsPortPolicy("raGuard", 4.0, "vlan_default", "all", true); err == nil {
		t.Error("a built-in policy was attached to a port")
	}
	if _, err := r.RemoveFhsPortPolicy("raGuard", 4.0, "sbsp"); err != nil {
		t.Fatal(err)
	}
	if fhsFind(t, r, "raGuard", "sbsp", 4) != nil {
		t.Error("the removed attachment is still listed")
	}
}

// FHS Status on the recording: no policy on gi1/0/4 in VLAN 1, so each
// feature answers with its defaults, from the default configuration.
func TestFhsActiveReadsTheDefaults(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	got, err := r.ReadFhsActive(4.0, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	d := got.(M)
	if d["supported"] != true {
		t.Fatalf("supported %v", d["supported"])
	}
	fs := d["features"].(L)
	if len(fs) != 6 {
		t.Fatalf("%d features", len(fs))
	}
	for _, f := range fs {
		f := f.(M)
		if f["answered"] != true {
			t.Errorf("%v did not answer", f["key"])
			continue
		}
		for _, s := range f["settings"].(L) {
			if from := s.(M)["from"]; from != "default" && from != "global" {
				t.Errorf("%v %v comes from %v", f["key"], s.(M)["key"], from)
			}
		}
	}
	if _, err := r.ReadFhsActive(4.0, 5000.0); err == nil {
		t.Error("VLAN 5000 was read")
	}
}
