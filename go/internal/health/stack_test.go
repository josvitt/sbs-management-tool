package health

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// collectRecorded is one full collection of a recorded switch.
func collectRecorded(t *testing.T, name string) map[string]any {
	t.Helper()
	t.Setenv("SNMP_MAX_RPS", "100000")
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	sw, err := testswitch.Load(root, name)
	if err != nil {
		t.Fatal(err)
	}
	a, err := testswitch.Listen(sw, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	db := mib.Load(filepath.Join(root, "public", "mib", "oid-db.json"))
	h, err := Collect(db, map[string]any{"host": "127.0.0.1", "port": float64(a.Port), "version": "2c", "community": "recorded"}, "", Opts{})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAStackShowsEachUnitItsRoleAndItsLinks(t *testing.T) {
	h := collectRecorded(t, "switch-stack")
	units := rowsOf(h, "stackUnits")
	if len(units) != 2 {
		t.Fatalf("stackUnits: %d rows, want 2", len(units))
	}
	want := []struct{ role, ports string }{{"Active", "26"}, {"Standby", "26"}}
	for i, u := range units {
		if got := dispOr(u, "role"); got != want[i].role {
			t.Errorf("unit %d role %q, want %q", i+1, got, want[i].role)
		}
		if got := dispOr(u, "ports"); got != want[i].ports {
			t.Errorf("unit %d ports %q, want %q", i+1, got, want[i].ports)
		}
		if dispOr(u, "serial") == "" || dispOr(u, "boot") != "2.0.18" || dispOr(u, "unitAfterReboot") != dispOr(u, "unit") {
			t.Errorf("unit %d identity: serial %q boot %q after reboot %q", i+1, dispOr(u, "serial"), dispOr(u, "boot"), dispOr(u, "unitAfterReboot"))
		}
		if dispOr(u, "stackCapable") != fmt.Sprintf("te%d/0/1, te%d/0/2, te%d/0/3, te%d/0/4", i+1, i+1, i+1, i+1) {
			t.Errorf("unit %d can stack on %q", i+1, dispOr(u, "stackCapable"))
		}
		if rpm := jsNumber(valOr(u, "fanRpm")); !finite(rpm) || rpm < 1000 {
			t.Errorf("unit %d fan %v rpm", i+1, valOr(u, "fanRpm"))
		}
		if t0 := jsNumber(valOr(u, "tempC")); !finite(t0) || t0 < 20 {
			t.Errorf("unit %d temperature %v", i+1, valOr(u, "tempC"))
		}
		if dispOr(u, "model") != "C1300-24MGP-4X" {
			t.Errorf("unit %d model %q", i+1, dispOr(u, "model"))
		}
	}
	var active []string
	for _, l := range rowsOf(h, "stackLinks") {
		if dispOr(l, "state") == "active" {
			active = append(active, dispOr(l, "port")+">"+dispOr(l, "neighbourPort"))
		}
	}
	if strings.Join(active, " ") != "te1/0/1>te2/0/1 te2/0/1>te1/0/1" {
		t.Errorf("active stacking links %v", active)
	}
	if h["stackTopology"] != "chain" {
		t.Errorf("topology %v", h["stackTopology"])
	}
	perUnit := map[string]int{}
	for _, s := range rowsOf(h, "sensors") {
		perUnit[jsString(valOr(s, "unit"))]++
	}
	if perUnit["1"] != 5 || perUnit["2"] != 5 {
		t.Errorf("sensors per unit %v", perUnit)
	}
	for _, a := range h["alerts"].([]Alert) {
		if a["area"] == "Stack" {
			t.Errorf("a healthy stack raised %q", a["message"])
		}
	}
}

func TestAStandaloneSwitchReadsNoStackDetail(t *testing.T) {
	h := collectRecorded(t, "switch-253")
	if _, ok := h["stackUnits"]; ok {
		t.Errorf("a standalone switch has stackUnits")
	}
}

func TestStackAlerts(t *testing.T) {
	h := map[string]any{"stackUnits": []Row{
		{"index": "1", "role": cell(2, "Active"), "software": cell("4.1.9.92"), "tempC": cell(80), "tempWarnC": cell(74), "tempCritC": cell(79)},
		{"index": "2", "role": cell(4, "Member"), "software": cell("4.1.8.0"), "fan": cell(3, "critical (3)"), "unitAfterReboot": cell(3)},
	}}
	var got []string
	stackAlerts(h, func(sev, area, msg string) { got = append(got, sev+": "+msg) })
	want := []string{
		"critical: Unit 1 is at 80°C, past its critical 79°C.",
		"warning: Unit 2 becomes unit 3 at the next reboot.",
		"critical: Unit 2 fan: critical (3)",
		"warning: The units run different software: unit 1 4.1.9.92, unit 2 4.1.8.0.",
		"warning: No unit is standing by: if the active unit stops, the whole stack stops.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestStackNumberingAndStackPortAlerts(t *testing.T) {
	alerts := func(units ...Row) []string {
		var got []string
		for _, u := range units {
			u["role"] = cell(3, "Standby")
			u["software"] = cell("4.1.9.92")
		}
		units[0]["role"] = cell(2, "Active")
		stackAlerts(map[string]any{"stackUnits": units}, func(sev, area, msg string) { got = append(got, sev+": "+msg) })
		return got
	}
	check := func(name string, got, want []string) {
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: got\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	check("all auto", alerts(Row{"index": "1", "unitAfterReboot": cell(0, "auto")}, Row{"index": "2", "unitAfterReboot": cell(0, "auto")}), nil)
	check("mixed", alerts(Row{"index": "1", "unitAfterReboot": cell(1)}, Row{"index": "2", "unitAfterReboot": cell(0, "auto")}),
		[]string{"warning: Some units are numbered automatically at the next reboot and some by hand: number them all by hand, or set them all to auto."})
	check("same number", alerts(Row{"index": "1", "unitAfterReboot": cell(1)}, Row{"index": "2", "unitAfterReboot": cell(1)}),
		[]string{"warning: Unit 2 becomes unit 1 at the next reboot.", "critical: Units 1 and 2 all take number 1 at the next reboot: the stack will not form."})
	check("stack ports", alerts(Row{"index": "1", "stackPortsNext": cell("te1/0/1, te1/0/3"), "stackPortsNow": cell("te1/0/1, te1/0/2")}, Row{"index": "2"}),
		[]string{"warning: Unit 1 stacks on te1/0/1, te1/0/3 from its next reboot (now te1/0/1, te1/0/2)."})
}

func TestStackPortBitsAreTheUnitsOwnPortNumbersLowestBitFirst(t *testing.T) {
	b := make([]byte, 16)
	b[6] = 0x05 // .253 with te1 and te3 chosen, 8 Dec 2026
	if got := fmt.Sprint(StackPortBits(b, 1)); got != "[49 51]" {
		t.Errorf("unit 1: %s", got)
	}
	if got := fmt.Sprint(StackPortBits(b, 53)); got != "[101 103]" {
		t.Errorf("unit 2: %s", got)
	}
}

// A bitmap longer than any switch has is read only as far as maxPortBitmapBytes.
func TestPortBitmapsAreReadToALimit(t *testing.T) {
	huge := strings.Repeat("\xff", 64*1024)
	if n := len(StackPortBits([]byte(huge), 1)); n != maxPortBitmapBytes*8 {
		t.Fatalf("stack bits %d", n)
	}
	if n := len(decodePortList(strings.Repeat("FF", 64*1024), true)); n != maxPortBitmapBytes*8 {
		t.Fatalf("port list %d", n)
	}
	if got := decodePortList("C0 00 01", true); fmt.Sprint(got) != "[1 2 24]" {
		t.Fatalf("short list %v", got)
	}
}
