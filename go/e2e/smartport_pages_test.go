package e2e

import "testing"

// The Smartport pages (50-smartport.js), against the recording of .253:
// Auto Smartport off, CDP and LLDP detection on, every port of type Default.

func TestSmartportPropertiesShowsTheSwitchSettings(t *testing.T) {
	p := open(t)
	openSection(p, "Smartport", "Properties")
	c := p.Locator("#card-b_sptprops")
	c.GetByText(R(`^Telephony OUI is currently disabled`)).ToBeVisible()
	c.GetByRole("radio", Name("Disable")).ToBeChecked()
	det := c.GetByRole("group", Name("Auto Smartport Device Detection"))
	det.GetByRole("checkbox", Name("Host")).NotToBeChecked()
	det.GetByRole("checkbox", Name("IP Phone"), Exact()).ToBeChecked()
	det.GetByRole("checkbox", Name("Host")).Check()
	row := c.GetByRole("row", Name(R(`^Auto Smartport Device Detection The kinds`)))
	set := row.GetByRole("button", Name("Set"))
	set.ToBeEnabled()
	set.Click()
	// Set asks twice: a detected Switch or Router type could change an uplink.
	row.GetByRole("button", Name("Tap again to set it")).Click()
	// Read back: the row is drawn again from the switch, Host ticked and Set off.
	det.GetByRole("checkbox", Name("Host")).ToBeChecked()
	set.ToBeDisabled()
}

func TestSmartportTypeSettingsChangesAParameter(t *testing.T) {
	p := open(t)
	openSection(p, "Smartport", "Smartport Type Settings")
	c := p.Locator("#card-b_spttypes")
	row := c.GetByRole("row", Name(R(`^Printer printer Built-in Macro \$native_vlan 1`)))
	row.GetByRole("button", Name("Edit")).Click()
	pop := p.GetByRole("dialog", Name("Printer · Smartport type"))
	pop.GetByRole("textbox", Name("Parameter 1 Value")).Fill("11")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^Printer printer Built-in Macro \$native_vlan 11`))).ToBeVisible()
}

func TestSmartportInterfaceSettingsSetsAType(t *testing.T) {
	p := open(t)
	openSection(p, "Smartport", "Interface Settings")
	c := p.Locator("#card-b_sptif")
	c.GetByText("The operational Auto Smartport status is disabled.").ToBeVisible()
	row := c.GetByRole("row", Name(R(`^gi1/0/4 Enabled Default Auto Smartport`)))
	row.GetByRole("button", Name("Edit")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/4 · Smartport"))
	pop.GetByRole("combobox", Name("Smartport Application")).SelectOption("printer")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^gi1/0/4 Enabled Printer Static`))).ToBeVisible()
	c.GetByRole("row", Name(R(`^gi1/0/4 `))).GetByRole("button", Name("Edit")).Click()
	pop.GetByRole("combobox", Name("Smartport Application")).SelectOption("auto")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^gi1/0/4 Enabled Default Auto Smartport`))).ToBeVisible()
}
