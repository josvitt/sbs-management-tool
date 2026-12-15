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
	// The switch's own pair: No Limit, or User Defined, which opens the box.
	row := p.GetByRole("row", Name(R(`^Most entries per VLAN`)))
	box := row.GetByRole("spinbutton", Name("Most entries per VLAN"))
	row.GetByRole("button", Name("No Limit")).ToHaveAttribute("aria-pressed", "true")
	box.ToBeDisabled()
	row.GetByRole("button", Name("User Defined")).Click()
	box.Fill("100")
	row.GetByRole("button", Name("Set")).Click()
	// Once the switch reads back 100, No Limit takes it off again.
	p.Eventually(10*time.Second, func() {
		row.GetByRole("button", Name("User Defined")).Within(300*time.Millisecond).ToHaveAttribute("aria-pressed", "true")
		row.GetByRole("button", Name("No Limit")).Click()
		row.GetByRole("button", Name("Set")).Within(300 * time.Millisecond).ToBeEnabled()
	})
	row.GetByRole("button", Name("Set")).Click()
	p.Eventually(10*time.Second, func() {
		row.GetByRole("button", Name("No Limit")).Within(300*time.Millisecond).ToHaveAttribute("aria-pressed", "true")
		row.GetByRole("button", Name("Set")).Within(300 * time.Millisecond).ToBeDisabled()
	})
	box.ToBeDisabled()
}

func TestFHSSetsTheManagedFlagCheck(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "IPv6 First Hop Security", "FHS Settings")
	p.GetByRole("switch", Name("RA guard on VLAN 12"), Exact()).Click()
	p.GetByRole("combobox", Name("Managed address flag")).SelectOption("must-be-on")
	p.GetByRole("row", Name(R(`^Managed address flag`))).GetByRole("button", Name("Set")).Click()
	p.GetByRole("combobox", Name("Managed address flag")).ToHaveValue("must-be-on")
}

func TestFHSAddsAPolicyAndAttachesItToAVLAN(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "IPv6 First Hop Security", "FHS Settings")
	c := p.Locator("#card-b_fhspol")
	c.GetByRole("button", Name("+ Add")).Click()
	pop := p.GetByRole("dialog", Name("Add Policy"))
	pop.GetByRole("textbox", Name("Policy name")).Fill("sbsdoc")
	pop.GetByRole("button", Name("Add"), Exact()).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`sbsdoc`))).ToBeVisible()

	openSection(p, "Security", "IPv6 First Hop Security", "Policy Attachment (VLAN)")
	v := p.Locator("#card-b_fhsattvlan")
	v.GetByText(R(`^No policy is attached to a VLAN`)).ToBeVisible()
	v.GetByRole("button", Name("+ Add")).Click()
	pop = p.GetByRole("dialog", Name("Add Policy Attachment"))
	pop.GetByRole("textbox", Name("VLAN list")).Fill("12")
	pop.GetByRole("button", Name("Add"), Exact()).Click()
	pop.ToBeHidden()
	v.GetByRole("row", Name(R(`sbsdoc\s+12\b`))).ToBeVisible()
}

// Port attachments made over SNMP never reach .253's running config
// (fhs-attach-probe, 15 Dec 2026): the page warns, then attaches.
func TestFHSAttachesAPolicyToAPortWithAWarning(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "IPv6 First Hop Security", "FHS Settings")
	p.Locator("#card-b_fhspol").GetByRole("button", Name("+ Add")).Click()
	pop := p.GetByRole("dialog", Name("Add Policy"))
	pop.GetByRole("textbox", Name("Policy name")).Fill("sbsdoc")
	pop.GetByRole("button", Name("Add"), Exact()).Click()
	pop.ToBeHidden()

	openSection(p, "Security", "IPv6 First Hop Security", "Policy Attachment (Port)")
	c := p.Locator("#card-b_fhsattport")
	c.GetByText(R(`lost when the switch restarts, even after Save`)).ToBeVisible()
	c.GetByRole("button", Name("+ Add")).Click()
	pop = p.GetByRole("dialog", Name("Add Policy Attachment"))
	pop.GetByText(R(`lost when the switch restarts, even after Save`)).ToBeVisible()
	pop.GetByRole("button", Name("Add"), Exact()).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`sbsdoc\s+All VLANs`))).ToBeVisible()
}

// FHS Status: with no policy anywhere, each check of gi1/0/1 in VLAN 1
// comes from the default configuration.
func TestFHSStatusShowsWhereEachSettingComesFrom(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "IPv6 First Hop Security", "FHS Status")
	c := p.Locator("#card-b_fhsstatus")
	c.GetByRole("combobox", Name("Interface")).ToBeVisible()
	c.GetByText("RA Guard Status", Exact()).ToBeVisible()
	c.GetByText("Neighbor Binding Status", Exact()).ToBeVisible()
	c.GetByText(R(`\(From default configuration\)`)).First().ToBeVisible()
}
