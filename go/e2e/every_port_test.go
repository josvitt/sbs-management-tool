package e2e

import (
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// Every port shows one view on each page that has it: the port status on
// Port Settings, the PoE settings on PoE, and so on. There are no view chips.
func openPortSettings(t *testing.T) *Page {
	p := open(t)
	openSection(p, "Port Management", "Port Settings")
	p.GetByRole("heading", Name("Port Settings"), Level(2)).ToBeVisible()
	return p
}

func TestEveryPortOneViewNoChips(t *testing.T) {
	p := openPortSettings(t)
	p.GetByRole("tab", Name("PoE")).ToHaveCount(0)
	p.GetByRole("heading", Name("Ports"), Level(3)).ToBeVisible()
}

func TestEveryPortPanelAndTablePickAreOne(t *testing.T) {
	p := openPortSettings(t)
	p.GetByRole("checkbox", Name("Pick gi1/0/6")).Check()
	p.GetByRole("button", Name("Pick gi1/0/7")).Click()
	p.GetByText("2 ports picked").ToBeVisible()
	p.GetByRole("checkbox", Name("Pick gi1/0/7")).ToBeChecked()

	p.GetByRole("button", Name("Clear"), Exact()).Click()
	p.GetByText("2 ports picked").ToBeHidden()
	p.GetByRole("checkbox", Name("Pick gi1/0/6")).NotToBeChecked()
}

func TestEveryPortPoEPriorityOnTwo(t *testing.T) {
	p := openPortSettings(t)
	openSection(p, "Port Management", "PoE", "Settings")
	p.GetByRole("heading", Name("Settings"), Level(3)).ToBeVisible()
	p.GetByRole("checkbox", Name("Pick gi1/0/6")).Check()
	p.GetByRole("checkbox", Name("Pick gi1/0/7")).Check()
	row := func(port string) Locator { return p.GetByRole("row", Name(R(`^Pick `+port+` `))) }
	row(`gi1\/0\/6`).GetByRole("cell", Name("Low"), Exact()).ToBeVisible()

	p.GetByRole("button", Name("Change PoE on 2 ports")).Click()
	editor := p.GetByRole("dialog", Name("Change PoE on 2 ports"))
	editor.GetByText("gi1/0/6, gi1/0/7").ToBeVisible()
	// The editor's second box is Priority (its first is Power).
	editor.GetByRole("combobox").Nth(1).SelectOption("High")
	editor.GetByRole("button", Name("Apply to 2 ports")).Click()
	editor.ToBeHidden()

	row(`gi1\/0\/6`).GetByRole("cell", Name("High"), Exact()).ToBeVisible()
	row(`gi1\/0\/7`).GetByRole("cell", Name("High"), Exact()).ToBeVisible()
	// A port that was not picked is left as it was.
	row(`gi1\/0\/8`).GetByRole("cell", Name("Low"), Exact()).ToBeVisible()
}

// The form a picked port opens on Port Settings lists the switch's own Edit
// dialog: its fields, in its order, with its labels, and with one port the
// Operational lines under their settings.
func TestPortSettingsEditFollowsTheSwitchDialog(t *testing.T) {
	// The recording holds no swIfTable: gi1/0/3's settings as the lab switch
	// has them (auto negotiation on, full duplex, flow control off, MDI/MDIX
	// auto, back pressure off).
	sw := "1.3.6.1.4.1.9.6.1.101.43.1.1."
	p := open(t, v(sw+"16.3", testswitch.Integer, 1), v(sw+"15.3", testswitch.Integer, 0), v(sw+"3.3", testswitch.Integer, 3),
		v(sw+"14.3", testswitch.Integer, 2), v(sw+"28.3", testswitch.Integer, 3), v(sw+"5.3", testswitch.Integer, 2))
	openSection(p, "Port Management", "Port Settings")
	p.GetByRole("checkbox", Name("Pick gi1/0/3")).Check()
	p.GetByRole("button", Name("Change settings on 1 port")).Click()
	editor := p.GetByRole("dialog", Name("Change settings on 1 port"))
	var labels []string
	editor.ToBeVisible()
	if err := p.eval(`[...document.querySelectorAll('[role="dialog"] .snmp-field > label')].map((l) => l.textContent)`, &labels); err != nil {
		t.Fatal(err)
	}
	want := []string{"Port Description", "Administrative Status", "Operational Status", "Link Status SNMP Traps", "Auto Negotiation",
		"Administrative Port Speed", "Operational Port Speed", "Administrative Duplex Mode", "Preference Mode", "Back Pressure",
		"Flow Control", "MDI/MDIX", "Protected Port"}
	if strings.Join(labels, "|") != strings.Join(want, "|") {
		t.Fatalf("the form's fields are %q, want the switch's order %q", labels, want)
	}
	// One port: each choice says what the port has now, and with auto
	// negotiation on the fixed speed and duplex are greyed, as on the switch.
	editor.GetByRole("combobox", Name("Flow Control")).Locator("option").First().ToHaveText("Leave as it is: Disable")
	editor.GetByRole("combobox", Name("MDI/MDIX")).Locator("option").First().ToHaveText("Leave as it is: Auto")
	editor.GetByRole("combobox", Name("Back Pressure")).Locator("option").First().ToHaveText("Leave as it is: Disable")
	editor.GetByRole("combobox", Name("Administrative Duplex Mode")).ToBeDisabled()
	editor.GetByRole("combobox", Name("Auto Negotiation")).SelectOption("2")
	editor.GetByRole("combobox", Name("Administrative Duplex Mode")).ToBeEnabled()
	editor.GetByRole("combobox", Name("Auto Negotiation")).SelectOption("1")
	editor.GetByRole("combobox", Name("Administrative Port Speed")).ToBeDisabled()
	// A change that drops the link asks twice.
	apply := editor.GetByRole("button", Name("Apply to 1 port"))
	apply.Click()
	editor.GetByRole("button", Name("Tap again to apply")).ToBeVisible()
	editor.GetByRole("combobox", Name("Auto Negotiation")).SelectOption("")
	editor.GetByRole("combobox", Name("Flow Control")).SelectOption("1")
	p.WaitForResponse("/api/snmp/set", func() { editor.GetByRole("button", Name(R(`^(Apply to 1 port|Tap again to apply)$`))).Click() })
	editor.ToBeHidden()
}
