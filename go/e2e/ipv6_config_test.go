package e2e

import (
	"testing"
)

// The IPv6 Configuration pages (49-ipv6-config.js), against the recording:
// IPv6 on VLAN 1 and VLAN 999, no tunnel, no lists, no relay.

func TestIsatapTunnelCreateAndDelete(t *testing.T) {
	p := open(t)
	openSection(p, "IPv6 Configuration", "IPv6 Tunnel")
	p.GetByRole("button", Name("Create ISATAP Tunnel")).Click()
	dlg := p.GetByRole("dialog", Name("Create ISATAP Tunnel"))
	dlg.GetByRole("radio", Name("User Defined")).Click()
	dlg.GetByRole("textbox", Name("ISATAP router name")).Fill("ISATAP-LAB")
	dlg.GetByRole("button", Name("Apply")).Click()
	p.GetByText("ISATAP-LAB", Exact()).ToBeVisible()
	p.GetByRole("button", Name("Delete")).Click()
	p.GetByRole("button", Name("Delete")).Click()
	p.GetByRole("button", Name("Create ISATAP Tunnel")).ToBeVisible()
}

func TestRouterAdvertisementEdit(t *testing.T) {
	p := open(t)
	openSection(p, "IPv6 Configuration", "IPv6 Router Configuration", "Router Advertisement")
	row := p.GetByRole("row", Name(R(`^VLAN 1\s+No\s+Medium`)))
	row.GetByRole("button", Name("Edit")).Click()
	dlg := p.GetByRole("dialog", Name("Router advertisement on VLAN 1"))
	dlg.GetByRole("radio", Name("High")).Click()
	dlg.GetByRole("spinbutton", Name("Maximum Router Advertisement Interval")).Fill("700")
	dlg.GetByRole("button", Name("Apply")).Click()
	p.GetByRole("row", Name(R(`^VLAN 1\s+No\s+High.*\s700\s`))).ToBeVisible()
}

func TestIpv6PrefixAddChangeDelete(t *testing.T) {
	p := open(t)
	openSection(p, "IPv6 Configuration", "IPv6 Router Configuration", "IPv6 Prefixes")
	p.GetByRole("row", Name(R(`^VLAN 1\s+Default\s+N/A`))).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add IPv6 prefix"))
	dlg.GetByRole("textbox", Name("Prefix Address")).Fill("2001:db8:6::")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`2001:db8:6::\s+64\s+Enabled\s+2592000\s+604800\s+Enable\s+Onlink`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Edit")).Click()
	ed := p.GetByRole("dialog", Name("IPv6 prefix on VLAN 1"))
	ed.GetByRole("radio", Name("Infinite")).First().Click()
	ed.GetByRole("radio", Name("Infinite")).Nth(1).Click()
	ed.GetByRole("radio", Name("Offlink")).Click()
	ed.GetByRole("button", Name("Apply")).Click()
	row = p.GetByRole("row", Name(R(`2001:db8:6::\s+64\s+Enabled\s+Infinite\s+Infinite\s+Enable\s+Offlink`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	row.ToHaveCount(0)
}

func TestIpv6DefaultRouterLinkLocal(t *testing.T) {
	p := open(t)
	openSection(p, "IPv6 Configuration", "IPv6 Default Router List")
	p.GetByText(R(`^No default router yet\.`)).ToBeVisible()
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add default router"))
	dlg.GetByRole("radio", Name("Link Local")).Click()
	dlg.GetByRole("textbox", Name("Default Router IPv6 Address")).Fill("fe80::1")
	dlg.GetByRole("spinbutton", Name("Metric")).Fill("300")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`^VLAN 1\s+fe80::1\s+Static\s+300`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	p.GetByText(R(`^No default router yet\.`)).ToBeVisible()
}

func TestIpv6NeighborAdd(t *testing.T) {
	p := open(t)
	openSection(p, "IPv6 Configuration", "IPv6 Neighbors")
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add IPv6 neighbor"))
	dlg.GetByRole("textbox", Name("IPv6 Address")).Fill("fe80::98")
	dlg.GetByRole("textbox", Name("MAC Address")).Fill("00:11:22:33:44:98")
	dlg.GetByRole("button", Name("Apply")).Click()
	p.GetByRole("row", Name(R(`^VLAN 1\s+fe80::98\s+00:11:22:33:44:98\s+Static`))).ToBeVisible()
}

func TestIpv6PrefixAndAccessLists(t *testing.T) {
	p := open(t)
	openSection(p, "IPv6 Configuration", "IPv6 Prefix List")
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add to an IPv6 prefix list"))
	dlg.GetByRole("textbox", Name("New list name")).Fill("sbs-lab")
	dlg.GetByRole("textbox", Name("IPv6 Prefix")).Fill("2001:db8::")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`^sbs-lab\s+5\s+Permit\s+2001:db8::\s+32\s+No Limit\s+No Limit`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	row.ToHaveCount(0)

	openSection(p, "IPv6 Configuration", "IPv6 Access List")
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	acl := p.GetByRole("dialog", Name("Add to an IPv6 access list"))
	acl.GetByRole("textbox", Name("New list name")).Fill("sbs-lab-acl")
	acl.GetByRole("radio", Name("User Defined")).Click()
	acl.GetByRole("textbox", Name("Source IPv6 address")).Fill("2001:db8::")
	acl.GetByRole("spinbutton", Name("Prefix length")).Fill("48")
	acl.GetByRole("radio", Name("Deny")).Click()
	acl.GetByRole("button", Name("Apply")).Click()
	p.GetByRole("row", Name(R(`^sbs-lab-acl\s+2001:db8::\s+48\s+Deny`))).ToBeVisible()
}

func TestDhcpv6RelayDestinations(t *testing.T) {
	p := open(t)
	openSection(p, "IPv6 Configuration", "DHCPv6 Relay", "Global Destinations")
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	dlg := p.GetByRole("dialog", Name("Add DHCPv6 relay destination"))
	dlg.GetByRole("textbox", Name("DHCPv6 Server IP Address")).Fill("2001:db8::547")
	dlg.GetByRole("button", Name("Apply")).Click()
	row := p.GetByRole("row", Name(R(`^2001:db8::547`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name("Delete")).Click()
	row.ToHaveCount(0)

	openSection(p, "IPv6 Configuration", "DHCPv6 Relay", "Interface Settings")
	p.GetByRole("button", Name("+ Add"), Exact()).Click()
	ifd := p.GetByRole("dialog", Name("Relay DHCPv6 on an interface"))
	ifd.GetByRole("combobox", Name("Source Interface")).SelectOption("100998")
	ifd.GetByRole("checkbox", Name("Enable")).Click()
	ifd.GetByRole("button", Name("Apply")).Click()
	p.GetByRole("row", Name(R(`^VLAN 999\s+Global destinations only`))).ToBeVisible()
}
