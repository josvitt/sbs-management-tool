package e2e

import (
	"testing"
	"time"
)

// IPv6 First Hop Security against the recording of .253 (every feature
// off, the switch-wide settings at their defaults).

func TestFHSTurnsRAGuardOnForAVLAN(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "IPv6 First Hop Security", "FHS Settings")
	sw := p.GetByRole("switch", Name("RA guard on VLAN 12"), Exact())
	sw.ToHaveAttribute("aria-checked", "false")
	sw.Click()
	sw.ToHaveAttribute("aria-checked", "true")
	// The other features on that VLAN, and RA guard on the others, stay off.
	p.GetByRole("switch", Name("DHCPv6 guard on VLAN 12"), Exact()).ToHaveAttribute("aria-checked", "false")
	p.GetByRole("switch", Name("RA guard on VLAN 10"), Exact()).ToHaveAttribute("aria-checked", "false")
}

// Hidden until on (MODULE-STANDARD A5): a check's settings show once it is
// on for a VLAN.
func TestFHSShowsACheckSettingsOnceItIsOn(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "IPv6 First Hop Security", "FHS Settings")
	p.GetByText("Turn a check on for a VLAN to see its settings.").ToBeVisible()
	p.GetByRole("combobox", Name("Managed address flag")).ToHaveCount(0)
	p.GetByRole("switch", Name("RA guard on VLAN 12"), Exact()).Click()
	p.GetByRole("combobox", Name("Managed address flag")).ToBeVisible()
	p.GetByRole("spinbutton", Name("Most entries per VLAN")).ToHaveCount(0)
}

func TestFHSSetsALimitAndTakesItOff(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "IPv6 First Hop Security", "FHS Settings")
	p.GetByRole("switch", Name("Neighbor binding on VLAN 12"), Exact()).Click()
	box := p.GetByRole("spinbutton", Name("Most entries per VLAN"))
	box.ToHaveValue("")
	box.Fill("100")
	row := p.GetByRole("row", Name(R(`^Most entries per VLAN`)))
	row.GetByRole("button", Name("Set")).Click()
	// Once the switch reads back 100, an empty box is "No limit" again.
	p.Eventually(10*time.Second, func() {
		box.Fill("")
		row.GetByRole("button", Name("Set")).Within(300 * time.Millisecond).ToBeEnabled()
	})
	row.GetByRole("button", Name("Set")).Click()
	row.GetByRole("button", Name("Set")).ToBeDisabled()
	box.ToHaveValue("")
}

func TestFHSSetsTheManagedFlagCheck(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "IPv6 First Hop Security", "FHS Settings")
	p.GetByRole("switch", Name("RA guard on VLAN 12"), Exact()).Click()
	p.GetByRole("combobox", Name("Managed address flag")).SelectOption("must-be-on")
	p.GetByRole("row", Name(R(`^Managed address flag`))).GetByRole("button", Name("Set")).Click()
	p.GetByRole("combobox", Name("Managed address flag")).ToHaveValue("must-be-on")
}
