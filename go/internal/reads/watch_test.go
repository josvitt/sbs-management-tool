package reads

import (
	"strings"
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

// The component table lists chips, flash and software as well as modules,
// and on .253 (C1300, 4.1.9.92) their model and serial columns come back
// empty. Only the modules' model and serial are read; the other rows cost
// their vendor alone.
func TestSfpModulesSkipTheOtherComponentsColumns(t *testing.T) {
	r, sw := recorded(t, "switch-stack")
	str := func(s string) testswitch.Value {
		return testswitch.Value{Type: testswitch.OctetString, Bytes: []byte(s)}
	}
	// The rows of .253's own table (OID survey, 12 Dec 2026), per unit.
	parts := []struct{ at, vendor, model, serial string }{
		{".2.1", "Marvell", "98DXC258", ""}, {".2.2", "Marvell", "98DXC258", ""},
		{".3.1", "Marvell", "88E1680", ""}, {".4.1", "Macronix", "MX30LF4G28AD 512MB", ""},
		{".6.1", "TI", "", ""}, {".7.1", "Lattice", "640HC", ""}, {".8.1", "", "", ""},
		{".9.1", "Linux", "", ""}, {".10.1", "Marvell", "", ""}, {".12.1", "OpenBSD", "", ""},
		{".13.1", "OpenSSL", "", ""}, {".14.0", "ST", "STM32G030C6T6TR", ""},
	}
	var extra []testswitch.Varbind
	for unit, ifx := range map[string]string{"1": "49", "2": "101"} {
		rows := append(parts, struct{ at, vendor, model, serial string }{".5." + ifx, "CISCO-AVAGO     ", "10G BASE-SR", "AVA1727A59E     "})
		for _, p := range rows {
			at := "." + unit + p.at
			extra = append(extra,
				testswitch.Varbind{OID: componentsT + ".4" + at, Value: str(p.vendor)},
				testswitch.Varbind{OID: componentsT + ".5" + at, Value: str(p.model)},
				testswitch.Varbind{OID: componentsT + ".6" + at, Value: str("")},
				testswitch.Varbind{OID: componentsT + ".10" + at, Value: str(p.serial)},
				testswitch.Varbind{OID: componentsT + ".11" + at, Value: str("")})
		}
	}
	sw.Reset(extra)
	mods, err := r.readModules()
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 2 {
		t.Fatalf("got %d modules, want 2: %v", len(mods), mods)
	}
	for _, m := range mods {
		if m.vendor != "CISCO-AVAGO" || m.kind != "10G BASE-SR" || m.serial != "AVA1727A59E" {
			t.Errorf("ifIndex %d: %v %v %v", m.ifIndex, m.vendor, m.kind, m.serial)
		}
	}
	for _, oid := range sw.TakeSent() {
		for _, c := range []string{".10.", ".11."} {
			if strings.HasPrefix(oid, componentsT+c) && !strings.Contains(oid, ".5.49") && !strings.Contains(oid, ".5.101") {
				t.Errorf("read %s, the serial of a part that is not a module", oid)
			}
		}
	}
}
