package e2e

import "testing"

func unsavedBar(p *Page) Locator {
	return p.GetByRole("status").Filter(HasText("Unsaved changes."))
}

// A two-tap button: the first tap asks, the second saves.
func saveToStartup(bar Locator) {
	bar.GetByRole("button", Name("Save to startup")).Click()
	bar.GetByRole("button", Name("Tap again to overwrite startup")).Click()
	bar.ToBeHidden()
}

func TestUnsavedSaveToStartup(t *testing.T) {
	p := open(t)
	bar := unsavedBar(p)
	bar.ToBeVisible()
	// The bar is the one place that says so: not the section list, and not
	// the switch's state (unsaved is a step to take, not a warning).
	sections := p.GetByRole("navigation", Name("Sections"))
	sections.GetByRole("button", Name("Configuration"), Exact()).ToBeVisible()
	sections.GetByText("Unsaved").ToHaveCount(0)
	// The recording's one warning is its clock; unsaved adds none.
	p.Locator(".switch-pane.active").GetByText(R(`^\d+ warnings?$`)).ToHaveText("1 warning")
	saveToStartup(bar)
	readings := p.GetByRole("group", Name("Checked every 30 seconds"))
	readings.GetByRole("button", Name(R(`^Configuration Unsaved`))).ToHaveCount(0)
	p.GetByText(RI(`could not save|save failed`)).ToHaveCount(0)
}

func TestUnsavedAgainAfterAWrite(t *testing.T) {
	p := open(t)
	bar := unsavedBar(p)
	saveToStartup(bar)
	p.GetByRole("button", Name("gi1/0/3, Up")).Click()
	popup := p.GetByRole("dialog", Name("gi1/0/3"))
	popup.GetByRole("textbox", Name("port description")).Fill("e2e desk")
	popup.GetByRole("button", Name("Apply"), Exact()).Click()
	popup.GetByRole("button", Name("Confirm?")).Click()
	bar.ToBeVisible()
}

// A System setting is config too: turning Plug and Play off marks it unsaved.
func TestUnsavedAfterASystemSetting(t *testing.T) {
	p := open(t)
	bar := unsavedBar(p)
	saveToStartup(bar)
	openSection(p, "Administration", "PNP Settings")
	pp := p.GetByRole("switch", Name("Cisco Plug and Play"))
	pp.Click()
	pp.ToHaveText("Off")
	bar.ToBeVisible()
	p.GetByRole("navigation", Name("Sections")).GetByRole("button", Name("Configuration Unsaved")).ToBeVisible()
}
