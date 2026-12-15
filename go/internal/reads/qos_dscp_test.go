package reads

import (
	"reflect"
	"strings"
	"testing"
)

// The DSCP override (basic mode) and out of profile DSCP (advanced mode)
// tables, as .253 answered them in the full OID survey: 64 rows each,
// every value mapping to itself.
func TestQosReadsTheDscpOverrideAndOutOfProfileMaps(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	got, err := r.ReadQos()
	if err != nil {
		t.Fatal(err)
	}
	d := got.(M)
	if d["dscpOverride"] != false {
		t.Errorf("dscpOverride = %v, want false", d["dscpOverride"])
	}
	if d["advancedPortsTrusted"] != false {
		t.Errorf("advancedPortsTrusted = %v, want false", d["advancedPortsTrusted"])
	}
	over, pol := d["dscpOverrideMap"].(L), d["policedDscpMap"].(L)
	if len(over) != 64 || len(pol) != 64 {
		t.Fatalf("rows: override %d, policed %d; want 64 each", len(over), len(pol))
	}
	if !reflect.DeepEqual(over[10], M{"dscp": 10, "to": 10.0}) {
		t.Errorf("override[10] = %v", over[10])
	}
	if !reflect.DeepEqual(pol[46], M{"dscp": 46, "violate": 46.0, "exceed": 46.0}) {
		t.Errorf("policed[46] = %v", pol[46])
	}
}

func TestQosDscpRemapsSendOnePDUAndPutBack(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.SetQosDscpRemap("override", 10.0, 12.0, nil); err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); !reflect.DeepEqual(got, []string{qosDscpOverride + ".2.10=12"}) {
		t.Errorf("override sent %q", got)
	}
	// .253 sends DSCP 10, 16 and 24 to queue 6 and DSCP 8 to queue 1; the
	// switch remarks only within a queue.
	if _, err := r.SetQosDscpRemap("policed", 10.0, 8.0, nil); err == nil || !strings.Contains(err.Error(), "same queue") {
		t.Errorf("10 to 8 (another queue): %v", err)
	}
	if _, err := r.SetQosDscpRemap("policed", 10.0, 16.0, 24.0); err != nil {
		t.Fatal(err)
	}
	got := sent(sw)
	if len(got) != 1 || got[0] != qosPolicedDscp+".2.10=16 "+qosPolicedDscp+".3.10=24" {
		t.Errorf("policed sent %q", got)
	}
	if out, err := r.RestoreQosMap("override"); err != nil || out["changed"] != 1 {
		t.Fatalf("restore override: %v %v", out, err)
	}
	if got := sent(sw); !reflect.DeepEqual(got, []string{qosDscpOverride + ".2.10=10"}) {
		t.Errorf("restore override sent %q", got)
	}
	if out, err := r.RestoreQosMap("policed"); err != nil || out["changed"] != 2 {
		t.Fatalf("restore policed: %v %v", out, err)
	}
	if got := sent(sw); !reflect.DeepEqual(got, []string{qosPolicedDscp + ".2.10=10 " + qosPolicedDscp + ".3.10=10"}) {
		t.Errorf("restore policed sent %q", got)
	}
}

func TestQosDscpRemapRefusesBadInput(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	for _, c := range []struct{ which, dscp, to any }{{"override", 64.0, 1.0}, {"override", 1.0, 70.0}, {"queue", 1.0, 1.0}, {"override", 1.0, nil}} {
		if _, err := r.SetQosDscpRemap(c.which, c.dscp, c.to, nil); err == nil {
			t.Errorf("%v: no error", c)
		}
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
}

func TestQosDscpOverrideNeedsBasicModeAndDscpTrust(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	// .253 is in basic mode with the basic trust DSCP.
	out, err := r.SetQosDscpOverride(true)
	if err != nil {
		t.Fatal(err)
	}
	if got := sent(sw); !reflect.DeepEqual(got, []string{qosCfg(6) + "=1"}) {
		t.Errorf("sent %q (via %v)", got, out["via"])
	}
	if _, err := r.SetQosTrust("cos"); err != nil {
		t.Fatal(err)
	}
	sent(sw)
	if _, err := r.SetQosDscpOverride(false); err != nil {
		t.Fatal(err)
	}
	sent(sw)
	if _, err := r.SetQosDscpOverride(true); err == nil {
		t.Error("turned on with the trust on CoS")
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
}
