package e2e

import "testing"

func TestHealthShowsTheSwitch(t *testing.T) {
	p := open(t)
	p.GetByRole("heading", Name("Health"), Level(2)).ToBeVisible()
	readings := p.GetByRole("group", Name("Checked every 30 seconds"))
	// A switch that answers and has not restarted today gets no tile saying so.
	readings.GetByText("Answering").ToHaveCount(0)
	readings.GetByText("Uptime").ToHaveCount(0)
	readings.GetByRole("button", Name(R(`^CPU \d+ %`))).ToBeVisible()
	readings.GetByRole("button", Name(R(`^PoE power \d+ W of 375 W`))).ToBeVisible()
	readings.GetByRole("button", Name(R(`^Configuration Unsaved`))).ToBeVisible()

	p.GetByRole("heading", Name("Front panel"), Level(3)).ToBeVisible()
	p.GetByText("4 of 28 ports up").ToBeVisible()

	p.GetByRole("heading", Name("Checks"), Level(3)).ToBeVisible()
	p.GetByText("1 needs a look").ToBeVisible()
	p.GetByText("Expected: time synchronized").ToBeVisible()
}

// PoE sits right under the front panel, titled after the switch's PoE > Statistics page.
func TestHealthShowsPoEUnderTheFrontPanel(t *testing.T) {
	p := open(t)
	p.GetByRole("heading", Name(R(`^PoE Statistics$`)), Level(3)).ToBeVisible()
	p.Locator("#card-b_frontpanel + #card-b_poedetail").ToBeVisible()
	p.Locator("#card-b_poedetail").GetByRole("row", Name(RI(`^gi1\/0\/1 .*Delivering power`))).ToBeVisible()
	p.GetByText("PoE on every port").ToHaveCount(0)
}

func TestHealthDrawsEveryPortInsideThePanel(t *testing.T) {
	p := open(t)
	ports := p.GetByRole("button", Name(R(`^(gi|tw|te)1/0/\d+, `)))
	ports.ToHaveCount(28)
	box := p.Locator("#card-b_frontpanel").BoundingBox()
	for _, port := range ports.All() {
		b := port.BoundingBox()
		name := port.Attr("aria-label")
		if b.X < box.X || b.Y < box.Y || b.X+b.Width > box.X+box.Width || b.Y+b.Height > box.Y+box.Height {
			t.Errorf("%s at %+v is not inside the panel %+v", name, b, box)
		}
	}
}

func TestHealthEditChecks(t *testing.T) {
	p := open(t)
	p.GetByRole("button", Name("Edit checks")).Click()
	dialog := p.GetByRole("dialog", Name("Edit checks"))
	dialog.ToBeVisible()
	dialog.GetByText("6 checks").ToBeVisible()
	dialog.GetByText("12 checks").ToBeVisible()

	// The CPU row: its name and its buttons share one parent.
	dialog.GetByText("CPU", Exact()).Locator("..").GetByRole("button", Name("Move to full read")).Click()
	dialog.GetByText("5 checks").ToBeVisible()
	dialog.GetByText("13 checks").ToBeVisible()

	p.Reload()
	p.GetByRole("button", Name("Edit checks")).Click()
	dialog.GetByText("5 checks").ToBeVisible()
	dialog.GetByText("13 checks").ToBeVisible()

	// A two-tap button: the first tap asks, the second does it.
	dialog.GetByRole("button", Name("Put back the usual checks")).Click()
	dialog.GetByRole("button", Name("Tap again to put them back")).Click()
	dialog.GetByText("6 checks").ToBeVisible()
	dialog.GetByText("12 checks").ToBeVisible()
}
