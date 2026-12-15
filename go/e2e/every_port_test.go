package e2e

import "testing"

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
