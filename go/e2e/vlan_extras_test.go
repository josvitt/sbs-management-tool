package e2e

import (
	"testing"
)

// GVRP Settings and the VLAN Groups pages (VLAN Management), against the
// recording (GVRP off, no groups) and with rows .253 made itself on top
// (vlan-extras-probe, 14 Dec 2026).

const (
	gvrpGlobalOID = "1.3.6.1.2.1.17.7.1.1.5.0"
	vgSubnetOID   = vendor + ".48.49.1"
	vgProtoOID    = "1.3.6.1.2.1.17.7.1.5.1.1"
)

// Hidden until on (MODULE-STANDARD A5): with GVRP off the port table is
// not drawn, and the line under the switch names a port that keeps GVRP on.
func TestGvrpPortsWaitForGvrp(t *testing.T) {
	p := open(t, v("1.3.6.1.2.1.17.7.1.4.5.1.4.4", tInt, 1))
	openSection(p, "VLAN Management", "GVRP Settings")
	p.GetByRole("switch", Name("GVRP Global Status")).ToHaveAttribute("aria-checked", "false")
	p.GetByText(R(`Turn on GVRP Global Status to set GVRP on each port\. Kept for when it is on: 1 port with GVRP on\.`)).ToBeVisible()
	p.GetByText("GVRP Setting Table").ToHaveCount(0)
}

func TestGvrpTurnsOnAndSetsAPort(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "GVRP Settings")
	p.GetByRole("switch", Name("GVRP Global Status")).Click()
	p.GetByRole("switch", Name("GVRP Global Status")).ToHaveAttribute("aria-checked", "true")
	sw := p.GetByRole("switch", Name("GVRP State on gi1/0/4"))
	sw.ToHaveAttribute("aria-checked", "false")
	sw.Click()
	sw.ToHaveAttribute("aria-checked", "true")
	reg := p.GetByRole("switch", Name("GVRP Registration on gi1/0/4"))
	reg.ToHaveAttribute("aria-checked", "true")
	reg.Click()
	reg.ToHaveAttribute("aria-checked", "false")
}

func TestSubnetGroupsAddAndDelete(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "VLAN Groups", "Subnet-Based Groups")
	p.GetByText(R(`^No groups yet\.`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add subnet-based group"))
	dlg.GetByRole("textbox", Name("IP address")).Fill("192.0.2.0")
	dlg.GetByRole("spinbutton", Name("Prefix mask")).Fill("40")
	dlg.GetByRole("spinbutton", Name("Group ID")).Fill("8")
	dlg.GetByRole("button", Name("Apply")).Click()
	p.GetByText("The prefix mask is 1 to 32.").ToBeVisible()
	dlg.GetByRole("spinbutton", Name("Prefix mask")).Fill("24")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`192\.0\.2\.0\s+24\s+8`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	row.ToHaveCount(0)
}

// A protocol group the switch holds reads as the switch's page shows it.
func TestProtocolGroupsShowTheSwitchRows(t *testing.T) {
	p := open(t, v(vgProtoOID+".3.1.2.8.0", tInt, 9), v(vgProtoOID+".4.1.2.8.0", tInt, 1))
	openSection(p, "VLAN Management", "VLAN Groups", "Protocol-Based Groups")
	p.GetByRole("row", Name(R(`Ethernet V2\s+0x0800\s+9`))).ToBeVisible()
}

// Mapping a group to a VLAN, changing the VLAN, and the group that stays
// while it is mapped.
func TestSubnetGroupMapsToAVlan(t *testing.T) {
	p := open(t, v(vgSubnetOID+".3.192.0.2.0.24", tInt, 8), v(vgSubnetOID+".4.192.0.2.0.24", tInt, 1))
	openSection(p, "VLAN Management", "VLAN Groups", "Subnet-Based Groups to VLAN")
	p.GetByText(R(`^No group is mapped to a VLAN yet\.`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Map a subnet-based group to a VLAN"))
	dlg.GetByRole("combobox", Name("Interface")).SelectOption("4")
	dlg.GetByRole("spinbutton", Name("VLAN ID")).Fill("1")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`gi1/0/4\s+8\s+1`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Edit")).Click()
	ed := p.GetByRole("dialog", Name("Change the VLAN of group 8 on gi1/0/4"))
	ed.GetByRole("spinbutton", Name("VLAN ID")).Fill("2")
	ed.GetByRole("button", Name("Apply")).Click()
	p.GetByRole("row", Name(R(`gi1/0/4\s+8\s+2`))).ToBeVisible()

	openSection(p, "VLAN Management", "VLAN Groups", "Subnet-Based Groups")
	g := p.GetByRole("row", Name(R(`192\.0\.2\.0\s+24\s+8`)))
	g.GetByRole("button", Name("Delete")).Click()
	g.GetByRole("button", Name("Delete")).Click()
	p.GetByText(R(`Group 8 is mapped to a VLAN on a port: remove that mapping first\.`)).ToBeVisible()
	g.ToBeVisible()
}

// With no groups of its kind, the mapping page says where to add one.
func TestMacGroupMapsNeedAGroup(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "VLAN Groups", "MAC-Based Groups to VLAN")
	p.GetByText(R(`There are no groups to map yet\. Add one on the MAC-Based Groups page first\.`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).ToHaveCount(0)
}
