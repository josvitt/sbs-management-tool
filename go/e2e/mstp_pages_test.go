package e2e

import "testing"

// Spanning Tree's MSTP pages (47-mstp.js), against the recording of .253:
// Rapid PVST+ mode, the region named after the switch's MAC address, no instance.
// The recorded switch makes instances and copies the pending configuration
// as .253 did (testswitch/mstp.go).

func TestMstpPropertiesSetsTheRegion(t *testing.T) {
	p := open(t)
	openSection(p, "Spanning Tree", "MSTP", "MSTP Properties")
	c := p.Locator("#card-b_mstpprops")
	c.GetByText(R(`^The switch runs Rapid Per VLAN STP`)).ToBeVisible()
	c.GetByRole("row", Name(R(`^IST Master`))).ToContainText("32768-00:00:5e:00:53:01")
	c.GetByRole("row", Name(R(`^Region Name`))).GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name("Region Name"))
	pop.GetByRole("textbox").Fill("lab-region")
	pop.GetByRole("button", Name("Set")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^Region Name`))).ToContainText("lab-region")
	rev := c.GetByRole("spinbutton", Name("Revision"))
	rev.Fill("3")
	c.GetByRole("row", Name(R(`^Revision`))).GetByRole("button", Name("Set")).Click()
	c.GetByRole("spinbutton", Name("Revision")).ToHaveValue("3")
}

func TestMstpInstanceFromMappingToPortAndBack(t *testing.T) {
	p := open(t)
	openSection(p, "Spanning Tree", "MSTP", "VLAN to MSTP Instance")
	c := p.Locator("#card-b_mstpvlan")
	c.GetByText(R(`^No VLAN is mapped`)).ToBeVisible()
	c.GetByRole("button", Name("+ Add mapping")).Click()
	pop := p.GetByRole("dialog", Name("Add VLANs to an MSTP instance"))
	pop.GetByRole("spinbutton", Name(R(`^MSTP Instance ID`))).Fill("5")
	pop.GetByRole("textbox", Name(R(`^VLANs`))).Fill("10-11")
	pop.GetByRole("button", Name("Add")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^5 `)))
	row.ToContainText("10-11")

	openSection(p, "Spanning Tree", "MSTP", "MSTP Instance Settings")
	ic := p.Locator("#card-b_mstpinst")
	ir := ic.GetByRole("row", Name(R(`^5 `)))
	ir.ToContainText("32768")
	ir.GetByRole("button", Name("Edit")).Click()
	ip := p.GetByRole("dialog", Name("MSTP instance 5"))
	ip.GetByRole("combobox", Name("Bridge priority")).SelectOption("4096")
	ip.GetByRole("button", Name("Set")).Click()
	ip.ToBeHidden()
	ir.ToContainText("4096")

	openSection(p, "Spanning Tree", "MSTP", "MSTP Interface Settings")
	fc := p.Locator("#card-b_mstpif")
	fc.GetByRole("combobox", Name("MSTP instance")).ToHaveValue("5")
	pr := fc.GetByRole("row").Nth(1)
	pr.GetByRole("button", Name("Edit")).Click()
	fp := p.GetByRole("dialog", Name(R(`MSTP instance 5$`)))
	fp.GetByRole("combobox", Name("Interface priority")).SelectOption("32")
	fp.GetByRole("button", Name("Apply")).Click()
	fp.ToBeHidden()
	fc.GetByRole("row").Nth(1).ToContainText("32")

	openSection(p, "Spanning Tree", "MSTP", "VLAN to MSTP Instance")
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name(R(`^Tap again to `))).Click()
	c.GetByText(R(`^No VLAN is mapped`)).ToBeVisible()
}
