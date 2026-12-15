package e2e

import "testing"

// RSPAN VLAN, LLDP Overloading and UDLD Neighbors (51-link-pages.js),
// against the recording of .253: no RSPAN VLAN, every port's LLDPDU fits,
// no UDLD neighbour.

func TestRspanVlanIsSetOnTheSpanPage(t *testing.T) {
	p := open(t)
	openSection(p, "Diagnostics", "SPAN & RSPAN")
	c := p.Locator("#card-b_rspan")
	sel := c.GetByRole("combobox", Name("RSPAN VLAN"))
	sel.ToHaveValue("0")
	sel.SelectOption("998")
	c.GetByRole("button", Name("Set")).Click()
	c.GetByRole("combobox", Name("RSPAN VLAN")).ToHaveValue("998")
	p.Locator("#card-b_mirror").GetByRole("row", Name(R(`^1 gi1/0/1`))).ToBeVisible()
}

func TestLldpOverloadingAndItsDetails(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - LLDP", "LLDP Overloading")
	c := p.Locator("#card-b_lldpovl")
	row := c.GetByRole("row", Name(R(`^gi1/0/1 83 1417 Not Overloading`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Details")).Click()
	pop := p.GetByRole("dialog", Name("LLDP Overloading: gi1/0/1"))
	pop.GetByRole("row", Name(R(`^Mandatory TLVs 25 Transmitted`))).ToBeVisible()
	pop.GetByRole("row", Name(R(`^802\.1 TLVs 8 Transmitted`))).ToBeVisible()
}

func TestUdldNeighborsSaysWhenThereIsNone(t *testing.T) {
	p := open(t)
	openSection(p, "Port Management", "UDLD", "UDLD Neighbors")
	c := p.Locator("#card-b_udldnbr")
	c.GetByRole("columnheader", Name("Neighbor Expiration Time (Sec.)")).ToBeVisible()
	c.GetByText(R(`^No UDLD neighbor`)).ToBeVisible()
}
