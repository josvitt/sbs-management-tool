package reads

import "testing"

// Plug and Play off and back on, on the recording of .253 (on, looking for
// its server): one PDU each, on the static table's "next" row, and the
// state in force decides.
func TestPlugAndPlayOffAndBackOn(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	next := V + ".234.6.1"
	out, err := r.SetAutoProvision("pnp", false)
	if err != nil {
		t.Fatalf("off: %v", err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != next+".28.1=1 "+next+".29.1=2" {
		t.Errorf("off sent %q", got)
	}
	if out["via"] != "next row disable, owner static" {
		t.Errorf("off via %v", out["via"])
	}
	s, err := r.GetScalars(systemScalars, 15)
	if err != nil {
		t.Fatal(err)
	}
	if p := autoProvisionFrom(s)["pnp"].(M); p["on"] != false {
		t.Errorf("after off pnp reads %v", p)
	}
	if _, err := r.SetAutoProvision("pnp", true); err != nil {
		t.Fatalf("on: %v", err)
	}
	if got := sent(sw); len(got) != 1 || got[0] != next+".28.1=0" {
		t.Errorf("on sent %q", got)
	}
}
