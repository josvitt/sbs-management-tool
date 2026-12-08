package e2e

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// ARP rows in the shape .253 answered (index ifIndex.a.b.c.d), on VLAN
// 998's interface. 00:00:5E:00:53:00 is in the recording's MAC table on
// VLAN 998.
func arp(ip string, mac []byte, typ int) []testswitch.Varbind {
	a := "1.3.6.1.2.1.4.22.1"
	return []testswitch.Varbind{v(a+".1.100997."+ip, tInt, 100997), v(a+".2.100997."+ip, tStr, mac),
		v(a+".3.100997."+ip, tIP, ip), v(a+".4.100997."+ip, tInt, typ)}
}

func TestARPTable(t *testing.T) {
	p := open(t, append(arp("192.0.2.254", []byte{0, 0, 0x5e, 0, 0x53, 0}, 3), arp("192.0.2.77", []byte{0, 0, 0x5e, 0, 0x53, 0x99}, 4)...)...)
	openSection(p, "IPv4 Configuration", "ARP")
	p.GetByText(R(`^2 addresses the switch has talked to`)).ToBeVisible()
	p.GetByRole("row", Name(R(`^192\.0\.2\.77 00:00:5E:00:53:99 998.* — Static$`))).ToBeVisible()
	learned := p.GetByRole("row", Name(R(`^192\.0\.2\.254 00:00:5E:00:53:00 998`)))
	learned.ToContainText("Learned")
	learned.NotToContainText("—")
}

func diagCard(p *Page, heading string) Locator {
	return p.Locator("section").Filter(Has(p.GetByRole("heading", Name(heading))))
}

func TestPingFromTheSwitch(t *testing.T) {
	p := open(t)
	openSection(p, "Diagnostics", "Ping")
	card := diagCard(p, "Ping from the switch")
	card.GetByRole("textbox", Name("Address")).Fill("192.0.2.20")
	card.GetByRole("button", Name("Ping"), Exact()).Click()
	card.GetByText("4 of 4 pings").ToBeVisible()
	card.GetByText("1 ms fastest, 2 ms on average, 3 ms slowest").ToBeVisible()
	card.GetByText(R(`^Every ping was answered\.`)).ToBeVisible()
}

func TestPingRefusesAHostName(t *testing.T) {
	p := open(t)
	openSection(p, "Diagnostics", "Ping")
	card := diagCard(p, "Ping from the switch")
	card.GetByRole("textbox", Name("Address")).Fill("gateway.example")
	card.GetByRole("button", Name("Ping"), Exact()).Click()
	p.GetByText(R(`must be an IPv4 address`)).ToBeVisible()
}

func TestTracerouteFromTheSwitch(t *testing.T) {
	p := open(t)
	openSection(p, "Diagnostics", "Traceroute")
	card := diagCard(p, "Traceroute from the switch")
	card.GetByRole("textbox", Name("Address")).Fill("192.0.2.254")
	card.GetByRole("button", Name("Trace"), Exact()).Click()
	card.GetByRole("row", Name(R(`^1 192\.0\.2\.254 10 ms\s+90 ms\s+30 ms$`))).ToBeVisible()
	card.GetByText(R(`^Reached 192\.0\.2\.254 in 1 hop\.`)).ToBeVisible()
}
