package e2e

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

const vendor = "1.3.6.1.4.1.9.6.1.101"

// vlanList is a 1024-VLAN bit list with these VLANs set.
func vlanList(vlans ...int) []byte {
	b := make([]byte, 128)
	for _, n := range vlans {
		b[(n-1)/8] |= 0x80 >> ((n - 1) % 8)
	}
	return b
}

// DHCP relay as .253 had it in probe run 1 (addresses changed to
// TEST-NET): relay on, one server, relaying on VLAN 11.
func relay() []testswitch.Varbind {
	d := vendor + ".38"
	return []testswitch.Varbind{
		v(d+".23.0", tGauge, 256), v(d+".24.0", tGauge, 1), v(d+".25.0", tInt, 1), v(d+".26.0", tInt, 1), v(d+".30.0", tInt, 2), v(d+".31.0", tInt, 1),
		v(d+".27.1.2.192.0.2.3", tGauge, 0), v(d+".27.1.3.192.0.2.3", tInt, 1),
		v(d+".28.1.2.100010", tInt, 2), v(d+".28.1.3.100010", tInt, 1),
		v(d+".29.1.3.1", tStr, vlanList(11)), v(d+".29.1.4.1", tStr, vlanList()), v(d+".29.1.5.1", tStr, vlanList()), v(d+".29.1.6.1", tStr, vlanList()),
	}
}

// DoS prevention at .253's defaults.
func dos() []testswitch.Varbind {
	d := vendor + ".120"
	return []testswitch.Varbind{
		v(d+".1.0", tInt, 3), v(d+".4.0", tInt, 2), v(d+".9.0", tInt, 1), v(d+".10.0", tInt, 3), v(d+".11.0", tGauge, 80), v(d+".12.0", tGauge, 60),
		v(d+".2.1.2.1", tInt, 2), v(d+".2.1.2.2", tInt, 2), v(d+".2.1.2.3", tInt, 2),
	}
}

func TestDHCPRelayAddsAServerAndAVLAN(t *testing.T) {
	p := open(t, relay()...)
	openSection(p, "IPv4 Configuration", "DHCP Snooping/Relay", "Properties")
	p.GetByRole("row", Name(R(`^192\.0\.2\.3`))).ToBeVisible()
	p.GetByRole("textbox", Name("DHCP server IP address")).Fill("192.0.2.67")
	p.GetByRole("button", Name("Add server")).Click()
	p.GetByRole("row", Name(R(`^192\.0\.2\.67`))).ToBeVisible()

	vlan12 := p.GetByRole("row", Name(R(`^12\b`)))
	vlan12.GetByRole("switch").Click()
	vlan12.GetByRole("switch").ToHaveAttribute("aria-checked", "true")
}

func TestDHCPRelayRefusesABadServer(t *testing.T) {
	p := open(t, relay()...)
	openSection(p, "IPv4 Configuration", "DHCP Snooping/Relay", "Properties")
	p.GetByRole("textbox", Name("DHCP server IP address")).Fill("192.0.2.300")
	p.GetByRole("button", Name("Add server")).Click()
	p.GetByText("Enter the server as an IPv4 address like 192.0.2.67.").ToBeVisible()
}

func TestDoSProtectionModeAndRange(t *testing.T) {
	p := open(t, dos()...)
	openSection(p, "Security", "Denial of Service Prevention", "Security Suite Settings")
	// Hidden until on (MODULE-STANDARD A5): with DoS prevention off, only its mode shows.
	p.GetByText("Choose which rules DoS prevention applies to see and change them.").ToBeVisible()
	p.GetByRole("switch", Name("Block SYN-FIN packets")).ToHaveCount(0)
	p.GetByRole("textbox", Name("Mask")).ToHaveCount(0)
	p.GetByRole("radio", Name("System-level prevention"), Exact()).Check()
	p.GetByRole("row", Name(R(`^DoS prevention`))).GetByRole("button", Name("Set")).Click()
	p.GetByText("Choose which rules DoS prevention applies to see and change them.").ToBeHidden()
	p.GetByRole("switch", Name("Block SYN-FIN packets")).ToBeVisible()

	// The dropped source ranges are the switch's Martian Addresses page.
	openSection(p, "Security", "Denial of Service Prevention", "Martian Addresses")
	p.GetByRole("textbox", Name("IP address"), Exact()).Fill("203.0.113.0")
	p.GetByRole("textbox", Name("Mask")).Fill("255.255.255.0")
	p.GetByRole("button", Name("Add range")).Click()
	p.GetByRole("row", Name(R(`^203\.0\.113\.0 255\.255\.255\.0`))).ToBeVisible()
}

// A rule the switch keeps while DoS prevention is off is named, not hidden away.
func TestDoSOffNamesWhatItKeeps(t *testing.T) {
	p := open(t, over(dos(), v(vendor+".120.10.0", tInt, 2), v(vendor+".120.2.1.2.1", tInt, 1))...)
	openSection(p, "Security", "Denial of Service Prevention", "Security Suite Settings")
	p.GetByText(R(`Kept for when it is on: SYN protection mode report; Stacheldraht blocked\.`)).ToBeVisible()
	p.GetByRole("radiogroup", Name("SYN protection mode")).ToHaveCount(0)
}

// With DHCP relay off, its servers and VLANs are hidden and counted.
func TestDHCPRelayOffHidesItsServers(t *testing.T) {
	p := open(t, over(relay(), v(vendor+".38.25.0", tInt, 2))...)
	openSection(p, "IPv4 Configuration", "DHCP Snooping/Relay", "Properties")
	p.GetByText(R(`Turn on DHCP relay to choose its servers .* Kept for when it is on: 1 server; 1 VLAN set to relay\.`)).ToBeVisible()
	p.GetByRole("textbox", Name("DHCP server IP address")).ToHaveCount(0)
	p.GetByRole("switch", Name("DHCP relay")).Click()
	p.GetByRole("textbox", Name("DHCP server IP address")).ToBeVisible()
}

// over is base with the values in top put in place of any it already holds.
func over(base []testswitch.Varbind, top ...testswitch.Varbind) []testswitch.Varbind {
	out := []testswitch.Varbind{}
	for _, b := range base {
		keep := true
		for _, t := range top {
			if t.OID == b.OID {
				keep = false
			}
		}
		if keep {
			out = append(out, b)
		}
	}
	return append(out, top...)
}
