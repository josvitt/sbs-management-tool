package e2e

import "testing"

// The Auto Voice VLAN, Auto-Surveillance VLAN, Bandwidth, Egress Shaping Per
// Queue and Notification Filter pages, against the recording of .253: voice
// VLAN in auto mode, no surveillance VLAN or sources, no notification filters,
// gi1/0/4 with a 64000 kbps ingress limit and a 128000 byte burst.

func TestAutoVoiceVlanShowsItsStatus(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "Voice VLAN", "Auto Voice VLAN")
	c := p.Locator("#card-b_autovoice")
	c.GetByRole("row", Name(R(`^Auto Voice VLAN Status`))).ToContainText("Enabled")
	c.GetByRole("row", Name(R(`^Voice VLAN ID Change Time`))).ToContainText("N/A")
	c.GetByText("Voice VLAN Local Source Table").ToBeVisible()
}

func TestAsvGeneralSettingsAddsASource(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "Auto-Surveillance VLAN", "ASV General Settings")
	c := p.Locator("#card-b_asvgen")
	c.GetByText("No surveillance traffic source yet.").ToBeVisible()
	c.GetByRole("button", Name("+ Add source")).Click()
	pop := p.GetByRole("dialog", Name("Add surveillance traffic source"))
	pop.GetByRole("textbox", Name("Source")).Fill("00-11-AA")
	pop.GetByRole("textbox", Name("Description")).Fill("cameras")
	pop.GetByRole("button", Name("Add source")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^00:11:aa cameras`))).ToBeVisible()
}

func TestAsvInterfaceSettingsEnablesAPort(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "Auto-Surveillance VLAN", "ASV Interface Settings")
	c := p.Locator("#card-b_asvif")
	row := c.GetByRole("row", Name(R(`^gi1/0/4 `)))
	row.ToContainText("Disabled")
	row.GetByRole("button", Name("Edit")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/4 · ASV"))
	pop.GetByRole("group", Name("Auto Surveillance VLAN Membership")).GetByRole("checkbox").Check()
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^gi1/0/4 Enabled Disabled`))).ToBeVisible()
}

func TestBandwidthChangesTheBurst(t *testing.T) {
	p := open(t)
	openSection(p, "Quality of Service", "General", "Bandwidth")
	c := p.Locator("#card-b_qosbw")
	row := c.GetByRole("row", Name(R(`^gi1/0/4 `)))
	row.ToContainText("128,000")
	row.GetByRole("button", Name("Edit")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/4 · Bandwidth"))
	pop.GetByRole("spinbutton", Name("Ingress Committed Burst Size, bytes")).Fill("5000")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^gi1/0/4 `))).ToContainText("5,000")
}

func TestNotificationFilterAddsARow(t *testing.T) {
	p := open(t)
	openSection(p, "SNMP", "Notification Filter")
	c := p.Locator("#card-b_snmpfilter")
	c.GetByRole("button", Name("+ Add filter row")).Click()
	pop := p.GetByRole("dialog", Name("Add notification filter row"))
	pop.GetByRole("textbox", Name("Filter Name")).Fill("sbslab")
	pop.GetByRole("button", Name("Add filter row")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^sbslab `))).ToContainText("Included")
}
