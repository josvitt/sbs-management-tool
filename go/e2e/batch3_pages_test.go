package e2e

import (
	"testing"
)

// PVST Interface Settings, PVST Inconsistent Ports, Multicast > MAC Group
// Address and IP Multicast Group Address, and Access Control > IPv4 per
// Interface ACL, against the recording (.253 runs Rapid PVST+; no static
// multicast groups; Bridge Multicast Filtering off; no ACL on a port).

func TestMacGroupAddressAddEditDelete(t *testing.T) {
	p := open(t)
	openSection(p, "Multicast", "MAC Group Address")
	p.GetByText(R(`^No MAC group addresses yet\.`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add MAC Group Address"))
	dlg.GetByRole("combobox", Name("VLAN ID")).SelectOption("1")
	dlg.GetByRole("textbox", Name("MAC Group Address")).Fill("00:11:22:33:44:55")
	dlg.GetByRole("button", Name("Add"), Exact()).Click()
	p.GetByText(R(`its first octet must be odd`)).ToBeVisible()
	dlg.GetByRole("textbox", Name("MAC Group Address")).Fill("01:00:5e:7f:00:fa")
	dlg.GetByRole("combobox", Name("gi1/0/4 membership")).SelectOption("static")
	dlg.GetByRole("button", Name("Add"), Exact()).Click()
	row := p.GetByRole("row", Name(R(`^1\s+01:00:5e:7f:00:fa\s+gi1/0/4\s+None`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Edit")).Click()
	ed := p.GetByRole("dialog", Name("MAC group 01:00:5e:7f:00:fa in VLAN 1"))
	ed.GetByRole("combobox", Name("gi1/0/4 membership")).SelectOption("forbidden")
	ed.GetByRole("button", Name("Apply")).Click()
	row = p.GetByRole("row", Name(R(`^1\s+01:00:5e:7f:00:fa\s+None\s+gi1/0/4`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	p.GetByText(R(`^No MAC group addresses yet\.`)).ToBeVisible()
}

func TestIpMulticastGroupAddressWithASource(t *testing.T) {
	p := open(t)
	openSection(p, "Multicast", "IP Multicast Group Address")
	p.GetByText(R(`Bridge Multicast Filtering is off`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add IP Multicast Group Address"))
	dlg.GetByRole("combobox", Name("VLAN ID")).SelectOption("10")
	dlg.GetByRole("textbox", Name("IP Multicast Group Address")).Fill("239.255.0.251")
	dlg.GetByRole("textbox", Name("Source IP Address")).Fill("192.0.2.10")
	dlg.GetByRole("combobox", Name("gi1/0/4 membership")).SelectOption("static")
	dlg.GetByRole("button", Name("Add"), Exact()).Click()
	row := p.GetByRole("row", Name(R(`^10\s+239\.255\.0\.251\s+192\.0\.2\.10\s+gi1/0/4\s+None\s+MAC Group Address`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	row.ToHaveCount(0)
}

func TestPvstInterfaceSettingsSetsACostInOneVlan(t *testing.T) {
	p := open(t)
	openSection(p, "Spanning Tree", "PVST", "PVST Interface Settings")
	p.GetByRole("row", Name(R(`^gi1/0/1\s+128\s+20000\s+Forwarding\s+Designated`))).ToBeVisible()
	p.GetByRole("combobox", Name("VLAN ID")).SelectOption("10")
	row := p.GetByRole("row", Name(R(`^gi1/0/4\s`)))
	row.GetByRole("button", Name("Edit")).Click()
	dlg := p.GetByRole("dialog", Name("gi1/0/4 · VLAN 10"))
	dlg.GetByRole("textbox", Name("Port cost")).Fill("8")
	dlg.GetByRole("button", Name("Apply")).Click()
	dlg.ToHaveCount(0)
	row.GetByRole("button", Name("Edit")).Click()
	dlg.GetByText(R(`The port has its own cost and priority in this VLAN`)).ToBeVisible()
}

func TestPvstInconsistentPortsSaysNone(t *testing.T) {
	p := open(t)
	openSection(p, "Spanning Tree", "PVST", "PVST Inconsistent Ports")
	p.GetByText(R(`^No port is inconsistent`)).ToBeVisible()
}

func TestIpv4PerInterfaceAclShowsTheBoundRules(t *testing.T) {
	p := open(t, v(vendor+".88.13.1.14.4.2", tInt, 99))
	openSection(p, "Access Control", "IPv4 per Interface ACL")
	p.GetByText(R(`^No IPv4 access list filters gi1/0/1\.`)).ToBeVisible()
	p.GetByRole("combobox", Name("Interface")).SelectOption("4")
	p.GetByRole("row", Name(R(`^sbs-ref-ip\s+Ingress\s+\d+`))).First().ToBeVisible()
}
