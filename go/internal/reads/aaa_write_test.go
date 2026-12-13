package reads

import (
	"testing"
)

// The accounting writes: one SET each, of the number the MIB gives the
// method, read back from the switch; values the app does not offer never
// reach it.
func TestAccountingSendsOneSetAndReadsItBack(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	cases := []struct {
		setting string
		value   any
		want    string
	}{
		{"management", "radius", V + ".79.55.0=2"},
		{"management", "tacacs", V + ".79.55.0=3"},
		{"management", "none", V + ".79.55.0=1"},
		{"dot1x", "radius", V + ".79.56.0=2"},
		{"interim", 30.0, V + ".79.89.0=30"},
		{"interim", 0.0, V + ".79.89.0=0"},
	}
	for _, c := range cases {
		out, err := r.SetAccounting(c.setting, c.value)
		if err != nil {
			t.Errorf("%s %v: %v", c.setting, c.value, err)
			continue
		}
		if got := sent(sw); len(got) != 1 || got[0] != c.want {
			t.Errorf("%s %v sent %q, want %q", c.setting, c.value, got, c.want)
		}
		if out["via"] != "one SET" {
			t.Errorf("%s %v: via %v", c.setting, c.value, out["via"])
		}
	}
	for _, c := range []struct {
		setting string
		value   any
	}{{"dot1x", "tacacs"}, {"management", "local"}, {"interim", 65536.0}, {"interim", -1.0}, {"interim", 1.5}, {"other", 1.0}} {
		if _, err := r.SetAccounting(c.setting, c.value); err == nil {
			t.Errorf("%s %v was taken", c.setting, c.value)
		}
		if got := sent(sw); len(got) != 0 {
			t.Errorf("%s %v reached the switch: %q", c.setting, c.value, got)
		}
	}
}

// Password recovery on is rlAAAPasswordRecoveryDisable false (2).
func TestPasswordRecoveryWritesTheDisableObject(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	for _, c := range []struct {
		on   bool
		want string
	}{{false, V + ".79.70.0=1"}, {true, V + ".79.70.0=2"}} {
		if _, err := r.SetPasswordRecovery(c.on); err != nil {
			t.Errorf("on %v: %v", c.on, err)
		}
		// The SET, then the same value again to see the switch is free.
		if got := sent(sw); len(got) != 2 || got[0] != c.want || got[1] != c.want {
			t.Errorf("on %v sent %q, want %q twice", c.on, got, c.want)
		}
	}
}

// The recorded switch's settings as the readers give them.
func TestTheAaaAndPasswordReads(t *testing.T) {
	r, _ := recorded(t, "switch-253")
	sys, err := r.ReadSystem()
	if err != nil {
		t.Fatal(err)
	}
	u := sys.(M)["users"].(M)
	if u["passwordRecovery"] != true {
		t.Errorf("passwordRecovery %v", u["passwordRecovery"])
	}
	if rules := u["rules"].(M); rules["notOld"] != nil {
		t.Errorf("notOld with complexity off: %v", rules["notOld"])
	}
	list := u["list"].(L)
	if len(list) != 1 || list[0].(M)["passwordSet"] != "2026-12-08" || list[0].(M)["passwordExpires"] != nil {
		t.Errorf("users %v", list)
	}
	acc, err := r.ReadAccess()
	if err != nil {
		t.Fatal(err)
	}
	m := acc.(M)["methods"].(M)
	if m["authorizeConsole"] != false || m["authorizeConfig"] != false {
		t.Errorf("command authorization %v %v", m["authorizeConsole"], m["authorizeConfig"])
	}
	if acc.(M)["signIn"].(M)["passwordHistory"] != 0.0 {
		t.Errorf("passwordHistory %v", acc.(M)["signIn"].(M)["passwordHistory"])
	}
}

func TestPasswordDate(t *testing.T) {
	for in, want := range map[string]any{"08-Dec-2026": "2026-12-08", "": nil, "2026/12/08": "2026/12/08"} {
		if got := passwordDate([]byte(in)); got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}
