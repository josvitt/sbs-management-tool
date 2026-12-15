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

// A PnP timer write whose read-back leaves that timer out does not panic:
// the check sees no timer and the write is reported as not kept.
func TestPnpTimerMissingFromReadBack(t *testing.T) {
	for _, p := range []M{{}, {"timers": M{}}, {"timers": M{"reconnect": M{"value": 60}}}} {
		if x := pnpTimerOf(p, "watchdog"); x != nil {
			t.Errorf("%v: got %v", p, x)
		}
	}
	if x := pnpTimerOf(M{"timers": M{"watchdog": M{"value": 90}}}, "watchdog"); x == nil || Number(x["value"]) != 90 {
		t.Errorf("present timer: %v", x)
	}
}
