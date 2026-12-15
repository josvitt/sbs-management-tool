package e2e

import "testing"

// The recording of .253 with what it answered on 2 Dec 2026: no port
// protected, UDLD off switch-wide and every port on the default, Green
// Ethernet off switch-wide with short reach set on ports 17 to 24.
func TestPortTabsProtectThePort(t *testing.T) {
	p := open(t)
	p.GetByRole("button", Name("gi1/0/3, Up")).Click()
	popup := p.GetByRole("dialog", Name("gi1/0/3"))
	popup.GetByRole("button", Name("Green Ethernet"), Exact()).Click()
	popup.GetByText(R(`Off for the whole switch, so this waits`)).First().ToBeVisible()
	popup.GetByRole("button", Name("Port"), Exact()).Click()
	popup.GetByText("Protected port", Exact()).ToBeVisible()
	popup.GetByText("UDLD", Exact()).ToBeVisible()
	sel := popup.GetByRole("combobox").Filter(Has(p.GetByRole("option", Name("protected"), Exact())))
	sel.SelectOption("1")
	popup.GetByRole("button", Name("Apply protected port")).Click()
	popup.ToBeHidden()
	p.GetByText("Apply protected port failed").ToHaveCount(0)
}

func TestUDLDAndGreenEthernetPages(t *testing.T) {
	p := open(t)
	openSection(p, "Port Management", "UDLD", "UDLD Global Settings")
	p.GetByRole("heading", Name("UDLD Global Settings"), Level(2)).ToBeVisible()
	p.Locator("#card-b_portfeatures").GetByText("Green Ethernet Properties", Exact()).ToBeHidden()
	row := p.GetByRole("row", Name(R(`^Fiber port UDLD default state`)))
	row.GetByRole("radio", Name("Disabled")).ToBeChecked()
	row.GetByRole("radio", Name("Normal")).Check()
	row.GetByRole("button", Name("Set")).Click()
	row.GetByRole("button", Name("Set")).ToBeDisabled()
	row.GetByRole("radio", Name("Normal")).ToBeChecked()
	openSection(p, "Port Management", "Green Ethernet", "Properties")
	p.GetByText("802.3 Energy Efficient Ethernet (EEE)", Exact()).ToBeVisible()
	p.GetByText(R(`The ports use 12\.4 W now; the switch puts the most they could use without Green Ethernet at 32 W\. Saved by Green Ethernet so far: 0 Wh\.`)).ToBeVisible()
}
