package e2e

import "testing"

// MAC Address Tables' Dynamic Address Settings and Reserved MAC Addresses
// pages (46-mactables.js), against the recording of .253: aging time 300
// seconds (10 to 375), no reserved MAC address rows.

func TestDynamicAddressSettingsSetsTheAgingTime(t *testing.T) {
	p := open(t)
	openSection(p, "MAC Address Tables", "Dynamic Address Settings")
	c := p.Locator("#card-b_macaging")
	box := c.GetByRole("spinbutton", Name("Aging time"))
	box.ToHaveValue("300")
	box.Fill("120")
	c.GetByRole("button", Name("Set")).Click()
	c.GetByRole("spinbutton", Name("Aging time")).ToHaveValue("120")
}

func TestReservedMacAddressAddChangeDelete(t *testing.T) {
	p := open(t)
	openSection(p, "MAC Address Tables", "Reserved MAC Addresses")
	c := p.Locator("#card-b_macreserved")
	c.GetByText(R(`^No reserved MAC address rule yet`)).ToBeVisible()
	c.GetByRole("button", Name("+ Add reserved MAC address")).Click()
	pop := p.GetByRole("dialog", Name("Add reserved MAC address"))
	pop.GetByRole("combobox", Name("MAC Address")).SelectOption("01:80:c2:00:00:0f")
	proto := pop.GetByRole("textbox", Name(R(`^Protocol`)))
	proto.ToBeHidden()
	pop.GetByRole("radio", Name("Ethernet V2")).Check()
	proto.Fill("0x88b5")
	pop.GetByRole("radio", Name("Discard")).Check()
	pop.GetByRole("button", Name("Add reserved MAC address")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^01:80:c2:00:00:0f`)))
	row.ToContainText("Ethernet V2")
	row.ToContainText("0x88b5")
	row.ToContainText("Discard")
	row.GetByRole("button", Name("Edit")).Click()
	edit := p.GetByRole("dialog", Name(R(`^Reserved MAC address 01:80:c2:00:00:0f`)))
	edit.GetByRole("radio", Name("Bridge")).Check()
	edit.GetByRole("button", Name("Set action")).Click()
	edit.ToBeHidden()
	row.ToContainText("Bridge")
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name(R(`^Tap again to `))).Click()
	c.GetByText(R(`^No reserved MAC address rule yet`)).ToBeVisible()
}
