package e2e

import "testing"

func openMgmtAccess(t *testing.T) *Page {
	p := open(t)
	openSection(p, "Security", "Mgmt Access Method")
	p.GetByText("Management access rules", Exact()).ToBeVisible()
	return p
}

func TestMgmtRuleAddAndRemove(t *testing.T) {
	p := openMgmtAccess(t)
	p.GetByRole("textbox", Name("List"), Exact()).Fill("e2e-mgmt")
	p.GetByRole("textbox", Name("192.0.2.0/24 or blank for any")).Fill("192.0.2.0/24")
	p.GetByRole("button", Name("Add rule")).Click()
	row := p.GetByRole("row", Name(R(`^e2e-mgmt 1 Permit Any 192\.0\.2\.0\/24 Any`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Remove")).Click()
	row.GetByRole("button", Name(R(`Remove|Tap again|Confirm`))).Click()
	p.GetByRole("row", Name(R(`^e2e-mgmt `))).ToHaveCount(0)
}

func TestMgmtRuleBadAddress(t *testing.T) {
	p := openMgmtAccess(t)
	p.GetByRole("textbox", Name("List"), Exact()).Fill("e2e-mgmt")
	p.GetByRole("textbox", Name("192.0.2.0/24 or blank for any")).Fill("192.0.2.300")
	p.GetByRole("button", Name("Add rule")).Click()
	p.GetByText(R(`192\.0\.2\.300 is not a valid IPv4 or IPv6 address`)).ToBeVisible()
	p.GetByRole("row", Name(R(`^e2e-mgmt `))).ToHaveCount(0)
}

func TestSummerTimeEURule(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Time Settings")
	row := p.GetByRole("row", Name(R(`^Summer time`)))
	row.ToContainText("Off")
	row.GetByRole("button", Name("Change")).Click()
	popup := p.GetByRole("dialog").Filter(HasText("Set summer time"))
	popup.GetByRole("combobox").First().SelectOption("eu")
	popup.GetByRole("button", Name("Set summer time")).Click()
	popup.ToBeHidden()
	row.ToContainText("On, EU rule, 60 min")
}

// The recording of .253 made on 4 Dec 2026: synced to
// time-b.timefreq.bldrdoc.gov, stratum 1.
func TestTimeServerInUse(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Time Settings")
	p.GetByText("Following time-b.timefreq.bldrdoc.gov, stratum 1.").ToBeVisible()
}

// .253 as it left the factory: DHCP auto-config and auto-update on.
func TestAutoProvisioning(t *testing.T) {
	p := open(t)
	openSection(p, "File Management", "DHCP Auto Update")
	p.GetByRole("row", Name(R(`^Configuration from DHCP`))).ToBeVisible()
	sw := p.GetByRole("switch", Name("configuration from DHCP"))
	sw.ToHaveText("On")
	sw.Click()
	sw.ToHaveText("Off")
}

// .253 as it left the factory: Plug and Play on and looking for
// "pnpserver", every setting its default; a timer set and put back, the
// transport set by hand, then Plug and Play turned off.
func TestPlugAndPlaySettings(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "PNP Settings")
	p.GetByRole("row", Name(R(`^Cisco Plug and Play`))).ToContainText("Now looking for its server.")
	p.GetByRole("row", Name(R(`^Transport`))).ToContainText("From DHCP option 43")
	re := p.GetByRole("row", Name(R(`^Reconnection interval`)))
	re.ToContainText("30 seconds (default)")
	re.GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name("Reconnection interval"))
	pop.GetByRole("spinbutton", Name("Reconnection interval, in seconds")).Fill("45")
	pop.GetByRole("button", Name("Set"), Exact()).Click()
	re.ToContainText("45 seconds")
	re.GetByRole("button", Name("Change")).Click()
	p.GetByRole("dialog", Name("Reconnection interval")).GetByRole("button", Name(R(`^Use the default`))).Click()
	re.ToContainText("30 seconds (default)")
	p.GetByRole("row", Name(R(`^Transport`))).GetByRole("button", Name("Change")).Click()
	tp := p.GetByRole("dialog", Name("Transport"))
	tp.GetByRole("combobox", Name("Transport settings")).SelectOption("manual")
	tp.GetByRole("combobox", Name("Protocol")).SelectOption("https")
	tp.GetByRole("textbox", Name("Server address or name")).Fill("pnp.example.com")
	tp.GetByRole("button", Name("Set"), Exact()).Click()
	p.GetByRole("row", Name(R(`^Transport`))).ToContainText("HTTPS to pnp.example.com, port 443")
	pp := p.GetByRole("switch", Name("Cisco Plug and Play"))
	pp.ToHaveText("On")
	pp.Click()
	pp.ToHaveText("Off")
}
