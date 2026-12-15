package e2e

import "testing"

// The recording of .253 with what it answered on 3 Dec 2026: PoE group 1 on
// class limit, older devices powered, warning at 95 %; the voice policy
// from the voice VLAN, no policies made, ports 23 and 24 telling phones
// voice VLAN 11, priority 5, DSCP 46.
func cardTitled(p *Page, title string) Locator {
	return p.Locator(".panel").Filter(Has(p.GetByText(title, Exact())))
}

func openPoE(t *testing.T) (*Page, Locator) {
	p := open(t)
	openSection(p, "Port Management", "PoE", "Properties")
	c := p.Locator("#card-b_poemain")
	c.GetByText("Power limit", Exact()).ToBeVisible()
	return p, c
}

func TestPoEBudgetAndSettings(t *testing.T) {
	_, c := openPoE(t)
	c.GetByText("13 W of 375 W in use, 49 °C").ToBeVisible()
	c.GetByRole("combobox", Name("PoE power limit")).ToHaveValue("class")
	c.GetByRole("switch", Name("Older devices")).ToHaveText("On")
}

func TestPoEChangesThePowerLimit(t *testing.T) {
	_, c := openPoE(t)
	c.GetByRole("combobox", Name("PoE power limit")).SelectOption("port")
	c.GetByRole("row", Name(R(`^Power limit`))).GetByRole("button", Name("Set")).Click()
	c.GetByText("Each port may draw up to its own limit.").ToBeVisible()
}

func openPolicies(t *testing.T) (*Page, Locator) {
	p := open(t)
	openSection(p, "Administration", "Discovery - LLDP", "LLDP MED Network Policy")
	c := p.Locator("#card-b_medpolicy")
	c.GetByText("What ports tell phones now", Exact()).ToBeVisible()
	return p, c
}

func TestPoliciesShowTheVoicePolicy(t *testing.T) {
	_, c := openPolicies(t)
	c.GetByRole("switch", Name("Voice policy from the voice VLAN")).ToHaveText("On")
	c.GetByRole("row", Name(R(`23`))).ToContainText("11")
	c.GetByRole("row", Name(R(`23`))).ToContainText("46")
}

// Voice itself is not offered while it comes from the voice VLAN.
func TestPoliciesMakeAndDelete(t *testing.T) {
	p, c := openPolicies(t)
	c.GetByRole("button", Name("+ Add policy")).Click()
	pop := p.GetByRole("dialog", Name("Network policy"))
	pop.GetByRole("spinbutton", Name("VLAN")).Fill("11")
	pop.GetByRole("checkbox", Name("gi1/0/4")).Check()
	pop.GetByRole("button", Name("Make policy")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^1 Voice signaling`)))
	row.ToContainText("gi1/0/4")
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name(R(`^Tap again to `))).Click()
	c.GetByText("None. The voice policy comes from the voice VLAN.").ToBeVisible()
}
