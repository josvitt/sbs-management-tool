package reads

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// recorded is a reader on a recorded switch, and the switch, to see what
// was sent to it.
func recorded(t *testing.T, name string) (*R, *testswitch.Switch) {
	t.Helper()
	root, err := testswitch.Root()
	if err != nil {
		t.Skip(err)
	}
	sw, err := testswitch.Load(root, name)
	if err != nil {
		t.Fatal(err)
	}
	a, err := testswitch.Listen(sw, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	s, err := snmpx.Open(snmpx.TargetFrom(map[string]any{"host": "127.0.0.1", "port": float64(a.Port), "version": "2c", "community": "recorded"}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return New(s, mib.Load(filepath.Join(root, "public", "mib", "oid-db.json"))), sw
}

// sent is every SET the switch got, one line a PDU: oid=value, ...
func sent(sw *testswitch.Switch) []string {
	var out []string
	for _, pdu := range sw.TakeSets() {
		var vbs []string
		for _, vb := range pdu {
			vbs = append(vbs, fmt.Sprintf("%s=%d", vb.OID, vb.Num()))
		}
		out = append(out, strings.Join(vbs, " "))
	}
	return out
}

func TestTheStackActionsSendOnePDUEach(t *testing.T) {
	r, sw := recorded(t, "switch-stack")
	cases := []struct {
		name string
		do   func() (M, error)
		want string
	}{
		{"locate", func() (M, error) { return r.LocateUnit(2.0, 10.0) }, ledUnit + "=2 " + ledPattern + "=1 " + ledTimeout + "=10"},
		{"locate default", func() (M, error) { return r.LocateUnit(1.0, nil) }, ledUnit + "=1 " + ledPattern + "=1 " + ledTimeout + "=30"},
		{"clear", r.ClearStackCounters, clearStackCounters + "=1"},
		{"reload", func() (M, error) { return r.ReloadUnit(2.0) }, reloadUnit + "=2"},
		{"make active", func() (M, error) { return r.MakeActive(2.0) }, forceController + "=2"},
		{"renumber", func() (M, error) { return r.RenumberUnit(2.0, 3.0) }, unitIDAfterReset + ".2=3"},
	}
	for _, c := range cases {
		if _, err := c.do(); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := sent(sw); len(got) != 1 || got[0] != c.want {
			t.Errorf("%s sent %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReloadingTheActiveUnitSaysSo(t *testing.T) {
	r, _ := recorded(t, "switch-stack")
	out, err := r.ReloadUnit(1.0)
	if err != nil || out["wasActive"] != true {
		t.Errorf("reload unit 1: %v %v", out, err)
	}
	out, err = r.ReloadUnit(2.0)
	if err != nil || out["wasActive"] != false {
		t.Errorf("reload unit 2: %v %v", out, err)
	}
}

func TestTheStackActionsRefuseWhatTheStackCannotDo(t *testing.T) {
	r, sw := recorded(t, "switch-stack")
	cases := []struct {
		name string
		do   func() (M, error)
		want string
	}{
		{"no such unit", func() (M, error) { return r.LocateUnit(5.0, nil) }, "There is no unit 5"},
		{"not a unit", func() (M, error) { return r.ReloadUnit("x") }, "must be a unit number"},
		{"too long", func() (M, error) { return r.LocateUnit(1.0, 61.0) }, "seconds must be 2 to 60"},
		{"already active", func() (M, error) { return r.MakeActive(1.0) }, "already the active unit"},
		{"number taken", func() (M, error) { return r.RenumberUnit(2.0, 1.0) }, "Unit 1 already has number 1"},
		{"bad number", func() (M, error) { return r.RenumberUnit(2.0, 9.0) }, "to must be a unit number"},
	}
	for _, c := range cases {
		if _, err := c.do(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("a refused action sent %q", got)
	}
}

func TestASingleSwitchIsNotRestartedOrSwitchedAsAStack(t *testing.T) {
	r, sw := recorded(t, "switch-253")
	if _, err := r.ReloadUnit(1.0); err == nil || !strings.Contains(err.Error(), "is not a stack") {
		t.Errorf("reload: %v", err)
	}
	if _, err := r.MakeActive(1.0); err == nil || !strings.Contains(err.Error(), "is not a stack") {
		t.Errorf("make active: %v", err)
	}
	if got := sent(sw); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
}
