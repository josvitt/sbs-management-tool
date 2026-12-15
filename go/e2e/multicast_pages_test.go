package e2e

import "testing"

// The Multicast pages (49-multicast.js), against the recording of .253:
// bridge filtering off, every VLAN forwarding by MAC group, no router,
// Forward All or unregistered filtering ports, no IGMP or MLD router rows.

func TestMulticastRouterPortSetsAPortStatic(t *testing.T) {
	p := open(t)
	openSection(p, "Multicast", "Multicast Router Port")
	c := p.Locator("#card-b_mcrouter")
	c.GetByText(R(`^Bridge Multicast Filtering is off`)).ToBeVisible()
	c.GetByRole("combobox", Name("VLAN ID")).SelectOption("11")
	row := c.GetByRole("row", Name(R(`^gi1/0/4 `)))
	row.ToContainText("None")
	row.GetByRole("radio", Name("Static")).Check()
	row.GetByRole("button", Name("Set")).Click()
	c.GetByRole("row", Name(R(`^gi1/0/4 Static`))).ToBeVisible()
}

func TestMulticastIgmpInterfaceSettingsChangesAPort(t *testing.T) {
	p := open(t)
	openSection(p, "Multicast", "IPv4 Multicast Configuration", "IGMP Interface Settings")
	c := p.Locator("#card-b_igmpif")
	row := c.GetByRole("row", Name(R(`^gi1/0/4 `)))
	row.ToContainText("v3")
	row.GetByRole("button", Name("Edit")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/4 · IGMP"))
	pop.GetByRole("radio", Name("v2")).Click()
	pop.GetByRole("spinbutton", Name("Query Interval"), Exact()).Fill("200")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^gi1/0/4 v2 2 200 10 1000`))).ToBeVisible()
	c.GetByRole("row", Name(R(`^gi1/0/3 v3 2 125 10 1000`))).ToBeVisible()
}

func TestMulticastMldProxyAddsAndRemovesADownstreamInterface(t *testing.T) {
	p := open(t)
	openSection(p, "Multicast", "IPv6 Multicast Configuration", "MLD Proxy")
	c := p.Locator("#card-b_mldproxy")
	c.GetByText("0 results found.").ToBeVisible()
	c.GetByRole("button", Name("+ Add")).Click()
	pop := p.GetByRole("dialog", Name("Add MLD proxy"))
	pop.GetByRole("combobox", Name("Upstream Interface")).SelectOption("5")
	pop.GetByRole("combobox", Name("Downstream Interface")).SelectOption("4")
	pop.GetByRole("radio", Name("Enable")).Click()
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^gi1/0/5 gi1/0/4 Enable`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name(R(`Tap again|Delete`))).Click()
	c.GetByText("0 results found.").ToBeVisible()
}
