package e2e

import (
	"testing"
	"time"
)

func openMgmtAccess(t *testing.T) *Page {
	p := open(t)
	openSection(p, "Security", "Mgmt Access Method", "Profile Rules")
	p.GetByRole("columnheader", Name("Access profile name")).ToBeVisible()
	return p
}

func TestMgmtRuleAddAndRemove(t *testing.T) {
	p := openMgmtAccess(t)
	p.GetByRole("textbox", Name("Access profile name"), Exact()).Fill("e2e-mgmt")
	p.GetByRole("textbox", Name("Source IP address")).Fill("192.0.2.0/24")
	p.GetByRole("button", Name("Add rule")).Click()
	row := p.GetByRole("row", Name(R(`^e2e-mgmt 1 Any Permit Any 192\.0\.2\.0\/24`)))
	row.ToBeVisible()
	row.GetByRole("button", Name("Remove")).Click()
	row.GetByRole("button", Name(R(`Remove|Tap again|Confirm`))).Click()
	p.GetByRole("row", Name(R(`^e2e-mgmt `))).ToHaveCount(0)
}

func TestMgmtRuleBadAddress(t *testing.T) {
	p := openMgmtAccess(t)
	p.GetByRole("textbox", Name("Access profile name"), Exact()).Fill("e2e-mgmt")
	p.GetByRole("textbox", Name("Source IP address")).Fill("192.0.2.300")
	p.GetByRole("button", Name("Add rule")).Click()
	p.GetByText(R(`192\.0\.2\.300 is not a valid IPv4 or IPv6 address`)).ToBeVisible()
	p.GetByRole("row", Name(R(`^e2e-mgmt `))).ToHaveCount(0)
}

func TestDaylightSavingsEURule(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Time Settings", "System Time")
	row := p.GetByRole("row", Name(R(`^Daylight savings`)))
	row.ToContainText("Off")
	row.GetByRole("button", Name("Change")).Click()
	popup := p.GetByRole("dialog").Filter(HasText("Set daylight savings"))
	popup.GetByRole("combobox").First().SelectOption("eu")
	popup.GetByRole("button", Name("Set daylight savings")).Click()
	popup.ToBeHidden()
	row.ToContainText("On, EU rule, 60 min")
}

// The recording of .253 made on 4 Dec 2026: synced to
// time-b.timefreq.bldrdoc.gov, stratum 1.
func TestTimeServerInUse(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Time Settings", "SNTP Unicast")
	p.GetByText("Following time-b.timefreq.bldrdoc.gov, stratum 1.").ToBeVisible()
}

// .253 as it left the factory: DHCP auto-config and auto-update on.
func TestAutoProvisioning(t *testing.T) {
	p := open(t)
	openSection(p, "File Management", "DHCP Auto Update")
	p.GetByRole("row", Name(R(`^Auto configuration via DHCP`))).ToBeVisible()
	sw := p.GetByRole("switch", Name("Auto configuration via DHCP"))
	sw.ToHaveText("On")
	sw.Click()
	sw.ToHaveText("Off")
}

// .253 as it left the factory: Plug and Play on and looking for
// "pnpserver", every setting its default; a timer set and put back, the
// transport set by hand, then Plug and Play turned off.
func TestPlugAndPlaySettings(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "PNP", "PNP Settings")
	p.GetByRole("row", Name(R(`^PNP state`))).ToContainText("Now looking for its server.")
	p.GetByRole("row", Name(R(`^PNP transport`))).ToContainText("From DHCP option 43")
	// The switch's own pair: Use Default, or User Defined, which opens the box.
	re := p.GetByRole("row", Name(R(`^Reconnection interval`)))
	re.ToContainText("(Range: 1 - 2000000, Default: 30)")
	re.GetByRole("button", Name("Use Default")).ToHaveAttribute("aria-pressed", "true")
	box := re.GetByRole("spinbutton", Name("Reconnection interval, in seconds"))
	box.ToBeDisabled()
	re.GetByRole("button", Name("User Defined")).Click()
	box.Fill("45")
	re.GetByRole("button", Name("Set"), Exact()).Click()
	// Once the switch reads back 45, Use Default puts it back.
	p.Eventually(10*time.Second, func() {
		re.GetByRole("button", Name("User Defined")).Within(300*time.Millisecond).ToHaveAttribute("aria-pressed", "true")
		box.Within(300 * time.Millisecond).ToHaveValue("45")
		re.GetByRole("button", Name("Use Default")).Click()
		re.GetByRole("button", Name("Set"), Exact()).Within(300 * time.Millisecond).ToBeEnabled()
	})
	re.GetByRole("button", Name("Set"), Exact()).Click()
	p.Eventually(10*time.Second, func() {
		re.GetByRole("button", Name("Use Default")).Within(300*time.Millisecond).ToHaveAttribute("aria-pressed", "true")
		re.GetByRole("button", Name("Set"), Exact()).Within(300 * time.Millisecond).ToBeDisabled()
	})
	box.ToHaveValue("30")
	// A plain timer: its box, with the range and default beside it.
	p.GetByRole("row", Name(R(`^Watchdog timeout`))).ToContainText("(Range: 1 - 180, Default: 60)")
	p.GetByRole("row", Name(R(`^PNP transport`))).GetByRole("button", Name("Change")).Click()
	tp := p.GetByRole("dialog", Name("Transport"))
	tp.GetByRole("combobox", Name("Transport settings")).SelectOption("manual")
	tp.GetByRole("combobox", Name("Protocol")).SelectOption("https")
	tp.GetByRole("textbox", Name("Server address or name")).Fill("pnp.example.com")
	tp.GetByRole("button", Name("Set"), Exact()).Click()
	p.GetByRole("row", Name(R(`^PNP transport`))).ToContainText("HTTPS to pnp.example.com, port 443")
	pp := p.GetByRole("switch", Name("PNP state"))
	pp.ToHaveText("On")
	pp.Click()
	pp.ToHaveText("Off")
}

// The SNTP settings beyond the server list, on the recording of .253: the
// IPv4 multicast client turned on, the poll interval set, an authentication
// key added and given to a server.
func TestSntpMulticastIntervalAndKey(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Time Settings", "SNTP Multicast/Anycast")
	sw := p.GetByRole("switch", Name("IPv4 multicast client"))
	sw.ToHaveText("Off")
	sw.Click()
	sw.ToHaveText("On")
	p.GetByRole("switch", Name("IPv6 multicast client")).ToHaveText("Off")

	openSection(p, "Administration", "Time Settings", "SNTP Unicast")
	p.GetByRole("spinbutton", Name("Poll interval, seconds")).Fill("600")
	p.GetByRole("row", Name(R(`^Poll interval`))).GetByRole("button", Name("Set"), Exact()).Click()
	p.GetByRole("spinbutton", Name("Poll interval, seconds")).ToHaveValue("600")

	openSection(p, "Administration", "Time Settings", "SNTP Authentication")
	p.GetByRole("spinbutton", Name("Key number")).Fill("7")
	p.Locator(`input[aria-label="Authentication key"]`).Fill("Lab-Only-Key")
	p.GetByRole("button", Name("Add key")).Click()
	// Not SNMPv3 with privacy: a second tap sends the key.
	p.GetByRole("button", Name("Tap again to send it as plain text")).Click()
	p.GetByRole("row", Name(R(`^7 .*MD5`))).ToBeVisible()
	p.GetByText("Lab-Only-Key").ToHaveCount(0)

	openSection(p, "Administration", "Time Settings", "SNTP Unicast")
	row := p.GetByRole("row", Name(R(`^pool\.ntp\.org`)))
	row.GetByRole("combobox", Name("Key for pool.ntp.org")).SelectOption("7")
	row.GetByRole("button", Name("Set"), Exact()).Click()
	row.GetByRole("combobox", Name("Key for pool.ntp.org")).ToHaveValue("7")
}
