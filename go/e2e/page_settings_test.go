package e2e

import "testing"

// The settings the switch's own pages show that 2.107 added: STP Bridge
// Settings, LLDP Properties and the Port Settings link fields.

func TestSTPBridgeSettingsTimers(t *testing.T) {
	p := open(t)
	openSection(p, "Spanning Tree", "STP Status & Global Settings")
	p.GetByText("Bridge Settings", Exact()).ToBeVisible()
	box := p.GetByRole("spinbutton", Name("Forward delay"))
	box.ToHaveValue("15")
	box.Fill("16")
	row := p.GetByRole("row", Name(R(`^Forward delay`)))
	setAndReread(p, row.GetByRole("button", Name("Set")))
	p.GetByRole("spinbutton", Name("Forward delay")).ToHaveValue("16")
	p.GetByRole("switch", Name("STP loopback guard")).ToHaveAttribute("aria-checked", "false")
	p.GetByRole("radiogroup", Name("Path cost default values")).GetByRole("radio", Name("Long")).ToBeChecked()
}

func TestLLDPPropertiesHoldMultiplier(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - LLDP", "Properties")
	box := p.GetByRole("spinbutton", Name("Hold multiplier"))
	box.ToHaveValue("4")
	box.Fill("5")
	row := p.GetByRole("row", Name(R(`^Hold multiplier`)))
	p.WaitForResponse("/api/ports/status", row.GetByRole("button", Name("Set")).Click)
	p.GetByRole("spinbutton", Name("Hold multiplier")).ToHaveValue("5")
	p.GetByRole("radiogroup", Name("Chassis ID advertisement")).GetByRole("radio", Name("MAC address")).ToBeChecked()
}

func TestPortSettingsLinkFields(t *testing.T) {
	p := open(t)
	p.GetByRole("button", Name(R(`^gi1\/0\/4, `))).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/4"))
	pop.GetByRole("button", Name("Port"), Exact()).Click()
	pop.GetByRole("checkbox", Name("Max Capability")).ToBeChecked()
	pop.GetByRole("checkbox", Name("100 Full")).ToBeDisabled()
	pop.GetByRole("combobox", Name("Preference Mode")).ToHaveValue("2")
	pop.GetByRole("combobox", Name("Back Pressure")).ToHaveValue("2")
	trap := pop.GetByRole("combobox", Name("Link Status SNMP Traps"))
	trap.ToHaveValue("1")
	trap.SelectOption("2")
	p.WaitForResponse("/api/snmp/set", pop.GetByRole("button", Name("Apply interface settings")).Click)
	pop.GetByRole("combobox", Name("Link Status SNMP Traps")).ToHaveValue("2")
}
