package e2e

import "testing"

// Settings the app had somewhere the switch's own web page does not put
// them, each now on the page the switch has it on (docs/GUI-COVERAGE.md).
// The recording of .253: ARP inspection on, gi1/0/4 trusted; a RADIUS and
// a TACACS+ server, both at 198.51.100.3; failed SSH sign-ins; one 802.1X host on gi1/0/2;
// storm control off; Telephony OUI off on every port.

func TestTacacsAndRadiusClientPages(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "TACACS+ Client")
	p.GetByRole("row", Name(R(`^198\.51\.100\.3 `))).ToContainText("Admin login")
	p.GetByRole("button", Name("+ TACACS+ server")).ToBeVisible()
	p.GetByRole("button", Name("+ RADIUS server")).ToBeHidden()
	p.GetByRole("row", Name(R(`^802\.1X accounting`))).ToBeHidden()
	openSection(p, "Security", "RADIUS Client")
	p.GetByRole("button", Name("+ RADIUS server")).ToBeVisible()
	p.GetByRole("row", Name(R(`^198\.51\.100\.3 `))).ToContainText("802.1X, admin login")
	p.GetByRole("row", Name(R(`^802\.1X accounting`))).ToBeVisible()
	openSection(p, "Security", "802.1X Authentication", "Properties")
	p.GetByRole("row", Name(R(`^Port-based authentication`))).ToBeVisible()
	p.GetByRole("button", Name("+ TACACS+ server")).ToBeHidden()
}

func TestLoginProtectionStatusPage(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "Login Protection Status")
	p.GetByRole("heading", Name("Login Failure Table"), Level(3)).ToBeVisible()
	p.GetByRole("row", Name(R(`SSH.*21`))).ToBeVisible()
}

func TestAuthenticatedHostsAndSessionsPages(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "802.1X Authentication", "Authenticated Hosts")
	p.GetByRole("row", Name(R(`^gi1/0/2 `))).GetByRole("button", Name("Re-auth")).ToBeVisible()
	openSection(p, "Security", "802.1X Authentication", "Authenticated Sessions")
	row := p.GetByRole("row", Name(R(`^gi1/0/2 `)))
	row.ToContainText("001")
	row.GetByRole("button", Name("Re-auth")).ToHaveCount(0)
}

func TestArpInspectionAndIPSourceGuardPages(t *testing.T) {
	p := open(t)
	openSection(p, "IPv4 Configuration", "DHCP Snooping/Relay", "Properties")
	p.GetByRole("switch", Name("DHCP snooping")).ToBeVisible()
	p.GetByRole("switch", Name("ARP inspection")).ToBeHidden()
	openSection(p, "Security", "ARP Inspection", "Properties")
	p.GetByRole("switch", Name("ARP inspection")).ToHaveText("On")
	p.GetByRole("switch", Name("DHCP snooping")).ToBeHidden()
	p.GetByRole("switch", Name("IP source guard")).ToBeHidden()
	openSection(p, "Security", "IP Source Guard", "Properties")
	p.GetByRole("switch", Name("IP source guard")).ToBeVisible()
	p.GetByRole("switch", Name("ARP inspection")).ToBeHidden()
}

func TestStormControlSettingsChangesSeveralPorts(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "Storm Control", "Storm Control Settings")
	p.GetByRole("checkbox", Name("Pick gi1/0/7")).Check()
	p.GetByRole("checkbox", Name("Pick gi1/0/8")).Check()
	p.GetByRole("button", Name("Change storm control on 2 ports")).Click()
	pop := p.GetByRole("dialog", Name("Change storm control on 2 ports"))
	pop.GetByRole("textbox", Name("Broadcast (kb/s, 0 = off)")).Fill("5000")
	pop.GetByRole("button", Name("Apply to 2 ports")).Click()
	pop.ToBeHidden()
	p.GetByRole("row", Name(R(`^Pick gi1/0/7 `))).ToContainText("5,000 kb/s")
}

func TestPerPortPagesForLLDPUDLDGreenAndOUI(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Discovery - LLDP", "Port Settings")
	p.GetByRole("row", Name(R(`^Pick gi1/0/1 `))).ToContainText("Send and receive")
	openSection(p, "Port Management", "UDLD", "UDLD Interface Settings")
	p.GetByRole("row", Name(R(`^Pick gi1/0/1 `))).ToContainText("As the switch")
	openSection(p, "VLAN Management", "Voice VLAN", "Telephony OUI Interface")
	p.GetByRole("row", Name(R(`^Pick gi1/0/1 `))).ToContainText("Off")
	openSection(p, "Port Management", "Green Ethernet", "Port Settings")
	p.GetByRole("row", Name(R(`^Pick gi1/0/1 `))).ToContainText("Off")
}
