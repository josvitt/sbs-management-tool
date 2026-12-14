package e2e

import (
	"testing"
)

// VLAN Translation, Private VLAN Settings and both Multicast TV VLAN folders
// (VLAN Management), against the recording (no private VLANs, groups or CPE
// maps; VLAN mapping has no TCAM room) and with a customer port on top.

func TestPrivateVlanAddEditDelete(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "Private VLAN Settings")
	p.GetByText(R(`^No private VLANs yet\.`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add private VLAN"))
	dlg.GetByRole("combobox", Name("Primary VLAN ID")).SelectOption("10")
	dlg.GetByRole("combobox", Name("Isolated VLAN ID")).SelectOption("11")
	dlg.GetByRole("textbox", Name("Community VLANs")).Fill("12,123")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`^10\s+11\s+12,123`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Edit")).Click()
	ed := p.GetByRole("dialog", Name("Change private VLAN 10"))
	ed.GetByRole("combobox", Name("Isolated VLAN ID")).SelectOption("")
	ed.GetByRole("textbox", Name("Community VLANs")).Fill("12")
	ed.GetByRole("button", Name("Apply")).Click()
	row = p.GetByRole("row", Name(R(`^10\s+None\s+12`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	p.GetByText(R(`^No private VLANs yet\.`)).ToBeVisible()
}

func TestMulticastGroupsMapToAVlan(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "Multicast Group to VLAN")
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Map multicast groups to a VLAN"))
	dlg.GetByRole("combobox", Name("Multicast TV VLAN")).SelectOption("10")
	dlg.GetByRole("textbox", Name("Multicast group start")).Fill("192.0.2.1")
	dlg.GetByRole("button", Name("Apply")).Click()
	p.GetByText(R(`The group start is a multicast address`)).ToBeVisible()
	dlg.GetByRole("textbox", Name("Multicast group start")).Fill("239.255.0.1")
	dlg.GetByRole("spinbutton", Name("Group size")).Fill("4")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`10\s+239\.255\.0\.1\s+239\.255\.0\.4\s+4`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	row.ToHaveCount(0)
}

func TestAccessPortJoinsAMulticastTvVlan(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "VLAN Settings")
	// The access ports' page comes first; the customer ports' page has the same name.
	p.GetByRole("navigation", Name("Sections")).GetByRole("button", Name("Port Multicast VLAN Membership"), Exact()).Nth(0).Click()
	row := p.GetByRole("row", Name(R(`^gi1/0/4\s+None`)))
	row.GetByRole("button", Name("Edit")).Click()
	dlg := p.GetByRole("dialog", Name("Multicast TV VLAN of gi1/0/4"))
	dlg.GetByRole("combobox", Name("Multicast TV VLAN")).SelectOption("10")
	dlg.GetByRole("button", Name("Apply")).Click()
	p.GetByRole("row", Name(R(`^gi1/0/4\s+10`))).ToBeVisible()
}

func TestCpeVlanMapsAndCustomerPortJoins(t *testing.T) {
	p := open(t, v(vendor+".48.22.1.1.4", tInt, 15))
	openSection(p, "VLAN Management", "CPE VLAN to VLAN")
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Map a CPE VLAN to a VLAN"))
	dlg.GetByRole("spinbutton", Name("CPE VLAN")).Fill("300")
	dlg.GetByRole("combobox", Name("Multicast TV VLAN")).SelectOption("10")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`^300\s+10`)))
	row.ToBeVisible()

	nav := p.GetByRole("navigation", Name("Sections"))
	nav.GetByRole("button", Name("Port Multicast VLAN Membership"), Exact()).Nth(1).Click()
	port := p.GetByRole("row", Name(R(`^gi1/0/4\s+None`)))
	port.GetByRole("button", Name("Edit")).Click()
	ed := p.GetByRole("dialog", Name("Multicast TV VLANs of gi1/0/4"))
	ed.GetByRole("textbox", Name("Multicast TV VLANs")).Fill("10")
	ed.GetByRole("button", Name("Apply")).Click()
	p.GetByRole("row", Name(R(`^gi1/0/4\s+10`))).ToBeVisible()
}

func TestVlanTranslationPages(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "VLAN Mapping")
	p.GetByText(R(`no hardware room for VLAN mapping: Maximum VLAN Mapping Entries is 0`)).ToBeVisible()
	openSection(p, "VLAN Management", "Protocol Handling")
	p.GetByRole("row", Name(R(`^Default Tunneling CoS`))).GetByRole("button", Name("Change")).Click()
	dlg := p.GetByRole("dialog", Name("Default Tunneling CoS"))
	dlg.GetByRole("spinbutton", Name("Default Tunneling CoS")).Fill("3")
	dlg.GetByRole("button", Name("Set")).Click()
	p.GetByRole("row", Name(R(`Default Tunneling CoS.*\b3\b`))).ToBeVisible()
}
