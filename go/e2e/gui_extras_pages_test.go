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

// SNMP > Engine ID: the recording's local engine ID is the switch's default,
// with no remote engine IDs.
func TestEngineIDAddsARemoteEngine(t *testing.T) {
	p := open(t)
	openSection(p, "SNMP", "Engine ID")
	c := p.Locator("#card-b_snmpengine")
	c.GetByRole("row", Name(R(`^Local Engine ID`))).ToContainText("Use Default: 800000090300005E005301")
	c.GetByText("No remote engine ID yet.").ToBeVisible()
	c.GetByRole("button", Name("+ Add")).Click()
	pop := p.GetByRole("dialog", Name("Add remote engine ID"))
	pop.GetByRole("textbox", Name("Server IP Address")).Fill("192.0.2.50")
	pop.GetByRole("textbox", Name("Engine ID")).Fill("80000009047362736c616231")
	pop.GetByRole("button", Name("Add")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^192\.0\.2\.50 `))).ToContainText("80000009047362736C616231")
	c.GetByText("No remote engine ID yet.").ToBeHidden()
}

func TestEngineIDRefusesAnAllZeroID(t *testing.T) {
	p := open(t)
	openSection(p, "SNMP", "Engine ID")
	c := p.Locator("#card-b_snmpengine")
	c.GetByRole("row", Name(R(`^Local Engine ID`))).GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name("Local Engine ID"))
	pop.GetByRole("radio", Name("User Defined")).Check()
	pop.GetByRole("textbox", Name("User Defined engine ID")).Fill("0000000000")
	pop.GetByRole("button", Name("Apply")).Click()
	p.GetByText(R(`cannot be all zeros`)).First().ToBeVisible()
}
