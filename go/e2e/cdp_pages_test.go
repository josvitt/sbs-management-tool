package e2e

import "testing"

// The CDP pages (48-cdp.js), against the recording of .253: CDP off for the
// whole switch, every port with CDP and every mismatch log on.

func TestCdpInterfaceSettingsChangesAPort(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - CDP", "Interface Settings")
	c := p.Locator("#card-b_cdpif")
	c.GetByText(R(`^CDP is off for the whole switch`)).ToBeVisible()
	row := c.GetByRole("row", Name(R(`^gi1/0/4 `)))
	row.ToContainText("Enabled")
	row.GetByRole("button", Name("Edit")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/4 · CDP"))
	pop.GetByRole("group", Name("Syslog Voice VLAN Mismatch")).GetByRole("checkbox").Uncheck()
	pop.GetByRole("group", Name("CDP Status")).GetByRole("checkbox").Uncheck()
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^gi1/0/4 Disabled Disabled Enabled Enabled`))).ToBeVisible()
	c.GetByRole("row", Name(R(`^gi1/0/3 Enabled Enabled Enabled Enabled`))).ToBeVisible()
}

func TestCdpLocalInformationAndStatistics(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - CDP", "CDP Local Information")
	c := p.Locator("#card-b_cdplocal")
	c.GetByRole("row", Name(R(`^Capabilities`))).ToContainText("Router, Switch, IGMP")
	c.GetByRole("combobox", Name("Interface")).SelectOption("2")
	c.GetByRole("row", Name(R(`^Port ID`))).ToContainText("gi1/0/2")
	openSection(p, "Administration", "Discovery - CDP", "CDP Statistics")
	s := p.Locator("#card-b_cdpstats")
	s.GetByRole("row", Name(R(`^gi1/0/1 `))).ToBeVisible()
	s.GetByRole("button", Name("Clear all counters")).Click()
	p.GetByText(R(`Clear the CDP counters|cleared`)).First().ToBeVisible()
}
