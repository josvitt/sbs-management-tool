package e2e

import "testing"

// A write, then the settings read again after it (panelWrite settles with a fresh read).
func setAndReread(p *Page, button Locator) {
	p.WaitForResponse("/api/stp/status", button.Click)
}

func openSTP(t *testing.T) *Page {
	p := open(t)
	openSection(p, "Spanning Tree", "PVST", "PVST VLAN Settings")
	p.GetByRole("columnheader", Name("VLAN ID")).ToBeVisible()
	return p
}

func TestSTPVLANPriorityAndBack(t *testing.T) {
	p := openSTP(t)
	row := p.GetByRole("row", Name(R(`^VLAN 10\b`)))
	row.GetByRole("combobox").SelectOption("36864")
	setAndReread(p, row.GetByRole("button", Name("Set")))
	row.GetByRole("button", Name("Set")).ToBeDisabled()
	row.GetByRole("combobox").ToHaveValue("36864")
	row.GetByRole("combobox").SelectOption("")
	setAndReread(p, row.GetByRole("button", Name("Set")))
	row.GetByRole("combobox").ToHaveValue("")
}

func TestSTPVLAN1FollowsTheSwitch(t *testing.T) {
	p := openSTP(t)
	row := p.GetByRole("row", Name(R(`^VLAN 1 `)))
	row.ToContainText("Same as the switch")
	row.GetByRole("combobox").ToHaveCount(0)
}

func TestSTPPortCostInOneVLAN(t *testing.T) {
	p := openSTP(t)
	openPop := func() Locator {
		p.GetByRole("navigation", Name("Sections")).GetByRole("button", Name(R(`^Health`))).Click()
		p.GetByRole("button", Name(R(`^gi1\/0\/4, `))).Click()
		pop := p.GetByRole("dialog", Name("gi1/0/4"))
		pop.GetByRole("button", Name("Spanning tree"), Exact()).Click()
		pop.GetByText("In one VLAN").ToBeVisible()
		return pop
	}
	pop := openPop()
	pop.GetByRole("combobox", Name("VLAN"), Exact()).SelectOption("10")
	pop.GetByRole("textbox", Name("Cost in this VLAN")).Fill("8")
	pop.GetByRole("combobox", Name("Port priority in this VLAN")).SelectOption("64")
	setAndReread(p, pop.GetByRole("button", Name("Set for this VLAN")))
	pop.ToBeHidden()
	pop = openPop()
	own := pop.GetByRole("row", Name(R(`^VLAN 10 8 64`)))
	own.ToBeVisible()
	own.GetByRole("button", Name("Remove")).Click()
	setAndReread(p, own.GetByRole("button", Name(R(`Remove|Tap again|Confirm`))))
	pop.ToBeHidden()
	pop = openPop()
	pop.GetByRole("row", Name(R(`^VLAN 10 `))).ToHaveCount(0)
}
