package e2e

import (
	"fmt"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The recording of .253 made on 3 Dec 2026: every queue and storm control
// drop count was 0, no SFP module was in, tcam0 held 122 of 938 entries.
// The drops and the modules below are put on top of it: one in te1/0/1
// with readings, and one in te1/0/2 with no cable, which the switch lists
// among its parts (as .253 did later that day) but gives no readings for.
// te1/0/3 holds a cabled module with the readings .253's SFP-10G-SR gave,
// in its units (milidbm for light).
func dropsAndModules() []testswitch.Varbind {
	sensor := func(port int, rows [][4]int) []testswitch.Varbind {
		var out []testswitch.Varbind
		for _, r := range rows {
			at := fmt.Sprintf(".%d.%d", port, r[0])
			out = append(out, v(vendor+".90.1.2.1.3"+at, tInt, r[1]), v(vendor+".90.1.2.1.4"+at, tInt, r[2]), v(vendor+".90.1.2.1.5"+at, tInt, r[3]))
		}
		return out
	}
	vb := []testswitch.Varbind{
		v(vendor+".233.2.1.6.1.7.1", tC64, 5000), // gi1/0/1, queue 7
		v(vendor+".77.13.1.2.5.1", tC64, 65536),  // gi1/0/5, broadcast
		v(vendor+".77.13.1.3.5.1", tStr, "03122026104512"),
	}
	for _, m := range []struct {
		port   int
		serial string
	}{{49, "AVA1727A59E     "}, {50, "AVA1727A59F     "}, {51, ""}} {
		at := fmt.Sprintf(".1.5.%d", m.port)
		vb = append(vb, v(vendor+".243.1.1.4"+at, tStr, "CISCO-AVAGO     "), v(vendor+".243.1.1.5"+at, tStr, "10G BASE-SR"))
		if m.serial != "" {
			vb = append(vb, v(vendor+".243.1.1.10"+at, tStr, m.serial))
		}
	}
	vb = append(vb, sensor(51, [][4]int{{5, 37, 7, 2}, {6, 3298500, 8, 2}, {7, 3326, 10, 2}, {8, -2315, 17, 2}, {9, -9868, 17, 2}})...)
	return append(vb, sensor(49, [][4]int{{5, 41, 7, 2}, {6, 3300000, 8, 2}, {7, 6200, 10, 2}, {8, 560, 11, 2}, {9, 12, 11, 5}})...)
}

func TestDropsAsRecorded(t *testing.T) {
	p := open(t)
	openSection(p, "Drops and hardware", "")
	p.GetByRole("heading", Name("Drops and hardware"), Level(2)).ToBeVisible()
	p.GetByText("Storm control has dropped nothing since the switch started.").ToBeVisible()
	p.GetByRole("row", Name(R(`Access lists, QoS and the rest.*122 of 938 \(13%\)`))).ToBeVisible()
	p.GetByRole("row", Name(R(`IPv4 routes.*8 of 896`))).ToBeVisible()
	// PoE is on Health now, under the front panel, and the SFP modules are
	// a section of Health and Power on Health.
	p.Locator("#card-b_poedetail").ToHaveCount(0)
	p.Locator("#card-b_sfp").ToHaveCount(0)
}

// With no module plugged in, Health and Power shows no Optical Module Status section at all.
func TestHardwareShowsNoModulesWhenNoneIsIn(t *testing.T) {
	p := open(t)
	hw := p.Locator("#card-b_hardware")
	hw.GetByText("Inventory", Exact()).ToBeVisible()
	hw.GetByText("Optical Module Status").ToHaveCount(0)
}

func TestDropsResetStormAsksOnceMore(t *testing.T) {
	p := open(t, dropsAndModules()...)
	openSection(p, "Drops and hardware", "")
	storm := p.Locator("#card-b_stormdrops")
	storm.GetByRole("button", Name("Reset to zero")).Click()
	storm.GetByRole("button", Name(R(`^Tap again to `))).Click()
	storm.GetByRole("button", Name("Reset to zero")).ToBeVisible()
	p.GetByText(R(`Reset storm control drops failed`)).ToHaveCount(0)
}

func TestDropsListsPorts(t *testing.T) {
	p := open(t, dropsAndModules()...)
	openSection(p, "Drops and hardware", "")
	queues := p.Locator("#card-b_qdrops")
	queues.GetByRole("row").Nth(1).ToContainText("gi1/0/1")
	queues.GetByRole("row").Nth(1).ToContainText("Q7 5,000")
	p.GetByRole("row", Name(R(`gi1\/0\/5.*Broadcast.*64 KB.*03-12-2026 10:45:12`))).ToBeVisible()
	p.GetByText("Optical Module Status").ToHaveCount(0)
}

// The SFP modules are a section of Health > Health and Power (Optical Module Status), not a card of their own.
func TestHardwareListsModules(t *testing.T) {
	p := open(t, dropsAndModules()...)
	hw := p.Locator("#card-b_hardware")
	hw.GetByText("Optical Module Status").ToBeVisible()
	hw.GetByText("3 modules plugged in").ToBeVisible()
	sfp := hw.GetByRole("row", Name(R(`te1\/0\/1`)))
	for _, s := range []string{"41 °C", "3.30 V", "-2.5 dBm", "too low", "10G BASE-SR, CISCO-AVAGO, serial AVA1727A59E"} {
		sfp.ToContainText(s)
	}
	dark := hw.GetByRole("row", Name(R(`te1\/0\/2`)))
	dark.ToContainText("10G BASE-SR, CISCO-AVAGO, serial AVA1727A59F")
	dark.ToContainText("—")
	cabled := hw.GetByRole("row", Name(R(`te1\/0\/3`)))
	for _, s := range []string{"37 °C", "3.30 V", "3.33 mA", "-2.3 dBm (0.59 mW)", "-9.9 dBm (0.10 mW)"} {
		cabled.ToContainText(s)
	}
}
