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
	openSection(p, "IPv4 Configuration", "DHCP Snooping/Relay")
	p.GetByRole("row", Name(R(`^192\.0\.2\.3`))).ToBeVisible()
	p.GetByRole("textbox", Name("Server address")).Fill("192.0.2.67")
	p.GetByRole("button", Name("Add server")).Click()
	p.GetByRole("row", Name(R(`^192\.0\.2\.67`))).ToBeVisible()

	vlan12 := p.GetByRole("row", Name(R(`^12\b`)))
	vlan12.GetByRole("switch").Click()
	vlan12.GetByRole("switch").ToHaveAttribute("aria-checked", "true")
}

func TestDHCPRelayRefusesABadServer(t *testing.T) {
	p := open(t, relay()...)
	openSection(p, "IPv4 Configuration", "DHCP Snooping/Relay")
	p.GetByRole("textbox", Name("Server address")).Fill("192.0.2.300")
	p.GetByRole("button", Name("Add server")).Click()
	p.GetByText("Give the server as an IPv4 address like 192.0.2.67.").ToBeVisible()
}

func TestDoSProtectionModeAndRange(t *testing.T) {
	p := open(t, dos()...)
	openSection(p, "Security", "Denial of Service Prevention")
	p.GetByText("DoS prevention is off, so none of these rules are applied now.").ToBeVisible()
	p.GetByRole("combobox", Name("DoS prevention")).SelectOption("switch-wide")
	p.GetByRole("row", Name(R(`^DoS prevention`))).GetByRole("button", Name("Set")).Click()
	p.GetByText("DoS prevention is off, so none of these rules are applied now.").ToBeHidden()

	p.GetByRole("textbox", Name("Address"), Exact()).Fill("203.0.113.0")
	p.GetByRole("textbox", Name("Mask")).Fill("255.255.255.0")
	p.GetByRole("button", Name("Add range")).Click()
	p.GetByRole("row", Name(R(`^203\.0\.113\.0 255\.255\.255\.0`))).ToBeVisible()
}
