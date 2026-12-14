package e2e

import (
	"testing"
	"time"
)

func openPort3(p *Page) Locator {
	p.GetByRole("button", Name("gi1/0/3, Up")).Click()
	return p.GetByRole("dialog", Name("gi1/0/3"))
}

func TestPortPopupEveryTab(t *testing.T) {
	p := open(t)
	popup := openPort3(p)
	popup.ToBeVisible()
	popup.GetByRole("definition").Filter(HasText("1 Gb/s")).ToBeVisible()
	popup.GetByRole("button", Name("Apply interface settings")).ToBeVisible()

	// The tabs follow the switch web page's chapters.
	for _, tab := range [][2]string{
		{"Port", "Protected port"},
		{"PoE", "class 0, allowed 30 W"},
		{"Green Ethernet", "Energy saving (EEE)"},
		{"VLANs", "Access VLAN"},
		{"Discovery", "What LLDP sends"},
		{"Spanning tree", "Edge port"},
		{"Security", "Port control"},
		{"QoS", "Queue shapers"},
		{"ACL", "Input IPv4 or MAC ACL"},
		{"Diagnostics", "In octets"},
	} {
		popup.GetByRole("button", Name(tab[0]), Exact()).Click()
		popup.GetByText(tab[1]).First().ToBeVisible()
	}
	popup.GetByRole("button", Name("Close")).Click()
	popup.ToBeHidden()
}

// .253 sends power over 802.3 and LLDP-MED capabilities and network policy
// on every port; location is supported but not sent.
func TestPortPopupDiscoveryAddsLocation(t *testing.T) {
	p := open(t)
	popup := openPort3(p)
	popup.GetByRole("button", Name("Discovery"), Exact()).Click()
	popup.GetByRole("checkbox", Name("Power (PoE)")).ToBeChecked()
	popup.GetByRole("checkbox", Name("Network policy (voice VLAN)")).ToBeChecked()
	popup.GetByRole("checkbox", Name("Device power")).ToHaveCount(0)
	popup.GetByRole("checkbox", Name("Location")).Check()
	popup.GetByRole("button", Name("Apply what LLDP sends")).Click()
	popup.ToBeHidden()
	p.GetByText("Apply what LLDP sends failed").ToHaveCount(0)
}

// .253 has no phone location set. A street address and an ELIN go as
// one write each, and the popup opened again shows them.
func TestPortPopupPhoneLocation(t *testing.T) {
	p := open(t)
	popup := openPort3(p)
	popup.GetByRole("button", Name("Discovery"), Exact()).Click()
	popup.GetByText("tick Location under What LLDP sends").ToBeVisible()
	popup.GetByRole("textbox", Name("Country code")).Fill("us")
	popup.GetByRole("textbox", Name("City")).Fill("Austin")
	popup.GetByRole("textbox", Name("Floor")).Fill("2")
	popup.GetByRole("textbox", Name("Emergency number (ELIN)")).Fill("5125550100")
	popup.GetByRole("button", Name("Apply phone location")).Click()
	popup.ToBeHidden()
	p.GetByText("Apply phone location failed").ToHaveCount(0)

	// The page reads the port's settings again after the write.
	p.Eventually(10*time.Second, func() {
		openPort3(p)
		defer popup.GetByRole("button", Name("Close")).Click()
		popup.GetByRole("button", Name("Discovery"), Exact()).Click()
		popup.GetByRole("textbox", Name("Country code")).Within(500 * time.Millisecond).ToHaveValue("US")
		popup.GetByRole("textbox", Name("City")).Within(500 * time.Millisecond).ToHaveValue("Austin")
		popup.GetByRole("textbox", Name("Emergency number (ELIN)")).Within(500 * time.Millisecond).ToHaveValue("5125550100")
	})
}

func TestPortPopupShortELINRefused(t *testing.T) {
	p := open(t)
	popup := openPort3(p)
	popup.GetByRole("button", Name("Discovery"), Exact()).Click()
	popup.GetByRole("textbox", Name("Emergency number (ELIN)")).Fill("911")
	popup.GetByRole("button", Name("Apply phone location")).Click()
	p.GetByText(R(`10 to 25 digits`)).First().ToBeVisible()
	popup.ToBeVisible()
}

func TestPortPopupConfigurePageOwnSettings(t *testing.T) {
	p := open(t)
	openSection(p, "Port Management", "PoE", "Settings")
	p.GetByRole("row", Name(R(`^Pick gi1\/0\/3 `))).GetByText("gi1/0/3", Exact()).Click()
	popup := p.GetByRole("dialog", Name("gi1/0/3"))
	popup.GetByText("Power over Ethernet", Exact()).ToBeVisible()
	popup.GetByRole("button", Name("Discovery"), Exact()).ToHaveCount(0)
	popup.GetByText("Port security", Exact()).ToHaveCount(0)
	popup.GetByRole("button", Name("Close")).Click()

	openSection(p, "Security", "Port Security")
	p.GetByRole("row", Name(R(`^Pick gi1\/0\/3 `))).GetByText("gi1/0/3", Exact()).Click()
	popup.GetByText("Port security", Exact()).ToBeVisible()
	popup.GetByText("Storm control", Exact()).ToHaveCount(0)
	popup.GetByText("Power over Ethernet", Exact()).ToHaveCount(0)
	popup.GetByText("Trusted port", Exact()).ToHaveCount(0)
	popup.GetByRole("button", Name("Close")).Click()

	// Storm control is on the switch's own Storm Control Settings page.
	openSection(p, "Security", "Storm Control", "Storm Control Settings")
	p.GetByRole("row", Name(R(`^Pick gi1\/0\/3 `))).GetByText("gi1/0/3", Exact()).Click()
	popup.GetByText("Storm control", Exact()).ToBeVisible()
	popup.GetByText("Port security", Exact()).ToHaveCount(0)
}

// The PoE tab's Priority box: the one that offers "critical".
func priorityOf(p *Page, popup Locator) Locator {
	return popup.GetByRole("combobox").Filter(Has(p.GetByRole("option", Name("critical"))))
}

func setPriority(p *Page, value string) Locator {
	popup := openPort3(p)
	popup.GetByRole("button", Name("PoE"), Exact()).Click()
	priorityOf(p, popup).ToHaveValue("low")
	priorityOf(p, popup).SelectOption(value)
	popup.GetByRole("button", Name("Apply PoE")).Click()
	// A write that took closes the popup; one that failed says so and stays.
	popup.ToBeHidden()
	p.GetByText("Apply PoE failed").ToHaveCount(0)
	return popup
}

func TestPortPopupPoEPriority(t *testing.T) {
	p := open(t)
	popup := setPriority(p, "high")
	// The page reads the port's settings again after the write; the popup
	// is drawn from that read when it opens.
	p.Eventually(10*time.Second, func() {
		openPort3(p)
		defer popup.GetByRole("button", Name("Close")).Click()
		popup.GetByRole("button", Name("PoE"), Exact()).Click()
		priorityOf(p, popup).Within(500 * time.Millisecond).ToHaveValue("high")
	})
}

// The server reads back what a write changed (collector.afterWrite), so a
// page opened after it, a reload or another window, shows the new value
// too, not the last full read from before the write.
func TestPortPopupNewPageShowsTheWrite(t *testing.T) {
	p := open(t)
	popup := setPriority(p, "high")
	p.Eventually(10*time.Second, func() {
		p.Reload()
		openPort3(p)
		popup.GetByRole("button", Name("PoE"), Exact()).Click()
		priorityOf(p, popup).Within(time.Second).ToHaveValue("high")
	})
}

func TestPortPopupNewPageShowsTheWriteInTheTable(t *testing.T) {
	p := open(t)
	setPriority(p, "critical")
	p.Eventually(10*time.Second, func() {
		p.Reload()
		openSection(p, "Port Management", "PoE", "Settings")
		p.GetByRole("row", Name(R(`^Pick gi1\/0\/3 `))).GetByRole("cell", Name("Critical"), Exact()).Within(time.Second).ToBeVisible()
	})
}
