package e2e

import "testing"

// The Bluetooth Settings, Cisco Business Dashboard Settings and Discovery -
// Bonjour pages (49-admin-extras.js), against the recording of .253:
// Bluetooth on with no dongle, the probe off with every log module on,
// Bonjour on for VLAN 1.

func TestBluetoothSettingsSetsTheDeviceName(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Bluetooth Settings")
	c := p.Locator("#card-b_bluetooth")
	c.GetByRole("row", Name(R(`^Bluetooth device name`))).ToContainText("Switch host name")
	c.GetByRole("row", Name(R(`^Dongle present`))).ToContainText("No")
	c.GetByRole("row", Name(R(`^Bluetooth device name`))).GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name("Bluetooth device name"))
	pop.GetByRole("radio", Name("User Defined")).Check()
	pop.GetByRole("textbox", Name("User defined name, up to 20 characters")).Fill("lab-bt")
	pop.GetByRole("button", Name("Set name")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^Bluetooth device name`))).ToContainText("lab-bt")
}

func TestDashboardSettingsTurnsOffAModule(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Cisco Business Dashboard Settings")
	c := p.Locator("#card-b_cbd")
	c.GetByRole("row", Name(R(`^Probe version`))).ToContainText("2.10.1.20250619")
	c.GetByRole("switch", Name("Call Home logging")).Click()
	c.GetByRole("switch", Name("Call Home logging")).ToHaveText("Off")
	c.GetByRole("switch", Name("All module logging")).ToHaveText("Off")
}

func TestBonjourAddsAnInterface(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - Bonjour")
	c := p.Locator("#card-b_bonjour")
	c.GetByRole("row", Name(R(`^VLAN 1 `))).ToBeVisible()
	c.GetByRole("button", Name("+ Add interface")).Click()
	pop := p.GetByRole("dialog", Name("Add a Bonjour interface"))
	pop.GetByRole("button", Name("Add")).Click()
	pop.ToBeHidden()
	c.GetByRole("row").Nth(2).ToBeVisible()
}
