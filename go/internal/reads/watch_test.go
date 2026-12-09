package reads

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// A module in a port in use for stacking (te1/0/1 and te2/0/1 on the
// recorded stack: ifIndex 49 and 101, which rlifPresentTable leaves out) is
// named by its ifName, so the page need not know the port.
func TestSfpModulesCarryTheirPortName(t *testing.T) {
	r, sw := recorded(t, "switch-stack")
	str := func(s string) testswitch.Value {
		return testswitch.Value{Type: testswitch.OctetString, Bytes: []byte(s)}
	}
	var extra []testswitch.Varbind
	for _, ifx := range []string{"49", "101"} {
		at := ".1.5." + ifx
		extra = append(extra,
			testswitch.Varbind{OID: componentsT + ".4" + at, Value: str("CISCO-AVAGO     ")},
			testswitch.Varbind{OID: componentsT + ".5" + at, Value: str("10G BASE-SR")},
			testswitch.Varbind{OID: componentsT + ".10" + at, Value: str("AVA1727A59E     ")})
	}
	sw.Reset(extra)
	l, err := r.readSfp()
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{49: "te1/0/1", 101: "te2/0/1"}
	if len(l) != 2 {
		t.Fatalf("got %d modules, want 2: %v", len(l), l)
	}
	for _, x := range l {
		m := x.(M)
		if ifx := m["ifIndex"].(int); m["port"] != want[ifx] {
			t.Errorf("ifIndex %d: port %v, want %s", ifx, m["port"], want[ifx])
		}
	}
}
