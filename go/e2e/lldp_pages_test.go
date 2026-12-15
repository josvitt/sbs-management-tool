package e2e

import "testing"

// The LLDP pages (49-lldp.js), against the recording of .253: LLDP MED on
// for every port, SNMP notification off, one neighbour on gi1/0/1.

func TestLldpMedPortSettingsChangesAPort(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - LLDP", "LLDP MED Port Settings")
	c := p.Locator("#card-b_lldpmedport")
	row := c.GetByRole("row", Name(R(`^gi1/0/4 `)))
	row.ToContainText("Disabled")
	row.GetByRole("button", Name("Edit")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/4 · LLDP MED"))
	pop.GetByRole("group", Name("SNMP Notification")).GetByRole("checkbox").Check()
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^gi1/0/4 Enabled Enabled`))).ToBeVisible()
	c.GetByRole("row", Name(R(`^gi1/0/3 Enabled Disabled`))).ToBeVisible()
}

func TestLldpPortStatusAndLocalInformation(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - LLDP", "LLDP Port Status")
	s := p.Locator("#card-b_lldpstatus")
	s.GetByRole("row", Name(R(`^Chassis ID 0`))).ToContainText("00:00:5e:00:53:01")
	s.GetByRole("row", Name(R(`^gi1/0/1 `))).ToContainText("1")
	openSection(p, "Administration", "Discovery - LLDP", "LLDP Local Information")
	l := p.Locator("#card-b_lldplocal")
	l.GetByRole("combobox", Name("Interface")).SelectOption("2")
	l.GetByRole("row", Name(R(`^Port ID gi`))).ToContainText("gi1/0/2")
	l.GetByRole("row", Name(R(`^Model Name`))).ToContainText("C1300-24MGP-4X")
}
