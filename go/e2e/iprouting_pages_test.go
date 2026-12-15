package e2e

import "testing"

// The IPv4 routing pages (49-iprouting.js), against the recording of .253:
// ARP proxy off, IP device tracking on with probe count 3 and interval 30,
// off on every port, RIP off and no access lists or route maps.

func TestArpProxyTurnsOn(t *testing.T) {
	p := open(t)
	openSection(p, "IPv4 Configuration", "ARP Proxy")
	c := p.Locator("#card-b_arpproxy")
	sw := c.GetByRole("switch", Name("ARP Proxy"))
	sw.ToHaveText("Off")
	sw.Click()
	c.GetByRole("switch", Name("ARP Proxy")).ToHaveText("On")
}

func TestIpdtSettingsChangeAPortAndTheGlobals(t *testing.T) {
	p := open(t)
	openSection(p, "General IP Configuration", "IPDT", "IP Device Tracking Settings")
	c := p.Locator("#card-b_ipdtset")
	c.GetByRole("row", Name(R(`^Default Probe Count`))).GetByRole("spinbutton").Fill("5")
	c.GetByRole("row", Name(R(`^Default Probe Count`))).GetByRole("button", Name("Set")).Click()
	c.GetByRole("row", Name(R(`^Default Probe Count`))).GetByRole("spinbutton").ToHaveValue("5")
	row := c.GetByRole("row", Name(R(`^gi1/0/4 `)))
	row.ToContainText("5 (global)")
	row.GetByRole("button", Name("Edit")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/4 · IP Device Tracking"))
	pop.GetByRole("group", Name("Administrative Status")).GetByRole("checkbox").Check()
	pop.GetByRole("spinbutton", Name(R(`^Maximum Hosts`))).Fill("10")
	pop.GetByRole("radiogroup", Name("Probe Count")).GetByRole("radio", Name("User Defined")).Check()
	pop.GetByRole("spinbutton", Name("Probe count, 1 to 255")).Fill("6")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^gi1/0/4 Enabled Enabled 10 +6 30 sec \(global\)`))).ToBeVisible()
	c.GetByRole("row", Name(R(`^Total number of interfaces enabled`))).ToContainText("1")
}

func TestIpdtAutoSourceRefusesAWildcardMask(t *testing.T) {
	p := open(t)
	openSection(p, "General IP Configuration", "IPDT", "IP Device Tracking Settings")
	c := p.Locator("#card-b_ipdtset")
	c.GetByRole("row", Name(R(`^Auto Source IP Address`))).GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name("Auto Source IP Address"))
	pop.GetByRole("textbox", Name("Auto Source IP Address Value")).Fill("198.18.99.5")
	pop.GetByRole("textbox", Name("Auto Source IP Wildcard Mask")).Fill("0.0.0.255")
	pop.GetByRole("button", Name("Apply")).Click()
	p.GetByText(R(`network mask that starts with ones`)).First().ToBeVisible()
	pop.GetByRole("textbox", Name("Auto Source IP Wildcard Mask")).Fill("255.255.255.0")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^Auto Source IP Address`))).ToContainText("198.18.99.5 / 255.255.255.0")
}
