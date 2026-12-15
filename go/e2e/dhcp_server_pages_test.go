package e2e

import "testing"

// IPv4 Configuration's DHCP Server pages, UDP Relay/IP Helper and Option 82
// Settings (49-dhcp-server.js), against the recording of .253: no pools,
// hosts, options or relays, option 82 insertion off.

func TestNetworkPoolAddChangeDelete(t *testing.T) {
	p := open(t)
	openSection(p, "IPv4 Configuration", "DHCP Server", "Network Pools")
	c := p.Locator("#card-b_dhcpspools")
	c.GetByText(R(`^No network pool yet`)).ToBeVisible()
	c.GetByRole("button", Name("+ Add network pool")).Click()
	pop := p.GetByRole("dialog", Name("Add network pool"))
	pop.GetByRole("textbox", Name(R(`^Pool Name`))).Fill("office")
	pop.GetByRole("textbox", Name("Network mask")).Fill("255.255.255.0")
	pop.GetByRole("textbox", Name("Address Pool Start")).Fill("198.51.100.10")
	pop.GetByRole("textbox", Name("Address Pool End")).Fill("198.51.100.50")
	pop.GetByRole("button", Name("Add network pool")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^office`)))
	row.ToContainText("198.51.100.10")
	row.ToContainText("198.51.100.50")
	row.GetByRole("button", Name("Edit")).Click()
	edit := p.GetByRole("dialog", Name("Network pool office"))
	edit.GetByRole("textbox", Name("Address Pool End")).Fill("198.51.100.60")
	edit.GetByRole("button", Name("Change network pool")).Click()
	edit.ToBeHidden()
	row.ToContainText("198.51.100.60")
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name(R(`^Tap again to `))).Click()
	c.GetByText(R(`^No network pool yet`)).ToBeVisible()
}

func TestStaticHostAndExcludedRange(t *testing.T) {
	p := open(t)
	openSection(p, "IPv4 Configuration", "DHCP Server", "Excluded Addresses")
	ex := p.Locator("#card-b_dhcpsexcl")
	ex.GetByRole("button", Name("+ Add excluded range")).Click()
	pop := p.GetByRole("dialog", Name("Add excluded range"))
	pop.GetByRole("textbox", Name("Start IP Address")).Fill("198.51.100.20")
	pop.GetByRole("textbox", Name("End IP Address")).Fill("198.51.100.25")
	pop.GetByRole("button", Name("Add excluded range")).Click()
	pop.ToBeHidden()
	ex.GetByRole("row", Name(R(`^198\.51\.100\.20`))).ToContainText("198.51.100.25")

	openSection(p, "IPv4 Configuration", "DHCP Server", "Static Hosts")
	c := p.Locator("#card-b_dhcpshosts")
	c.GetByRole("button", Name("+ Add static host")).Click()
	h := p.GetByRole("dialog", Name("Add static host"))
	h.GetByRole("textbox", Name("IP Address"), Exact()).Fill("198.51.100.30")
	h.GetByRole("textbox", Name(R(`^Host Name`))).Fill("printer")
	h.GetByRole("textbox", Name("Network mask")).Fill("255.255.255.0")
	h.GetByRole("textbox", Name("MAC Address")).Fill("00:11:22:33:44:55")
	h.GetByRole("button", Name("Add static host")).Click()
	h.ToBeHidden()
	c.GetByRole("row", Name(R(`^198\.51\.100\.30`))).ToContainText("printer")
}

func TestUdpRelayAddDelete(t *testing.T) {
	p := open(t)
	openSection(p, "IPv4 Configuration", "UDP Relay/IP Helper")
	c := p.Locator("#card-b_udprelay")
	c.GetByText(R(`^No UDP relay yet`)).ToBeVisible()
	c.GetByRole("button", Name("+ Add UDP relay")).Click()
	pop := p.GetByRole("dialog", Name("Add UDP relay"))
	pop.GetByRole("textbox", Name(R(`^UDP Destination Port`))).Fill("67")
	pop.GetByRole("textbox", Name("Destination IP Address")).Fill("198.51.100.9")
	pop.GetByRole("button", Name("Add UDP relay")).Click()
	pop.GetByText(R(`DHCP Relay`)).ToBeVisible()
	pop.GetByRole("textbox", Name(R(`^UDP Destination Port`))).Fill("37")
	pop.GetByRole("button", Name("Add UDP relay")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^All`)))
	row.ToContainText("37")
	row.ToContainText("198.51.100.9")
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name(R(`^Tap again to `))).Click()
	c.GetByText(R(`^No UDP relay yet`)).ToBeVisible()
}
