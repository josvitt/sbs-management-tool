package e2e

import "testing"

// The switch's own words and choices (GUI-PAGES.md): where its page offers
// a few choices as radio buttons, the app does too, in the same order.

func TestSTPModeIsTheSwitchsChoices(t *testing.T) {
	p := open(t)
	openSection(p, "Spanning Tree", "STP Status & Global Settings")
	mode := p.GetByRole("radiogroup", Name("STP operation mode"))
	for _, n := range []string{"Classic STP", "Rapid STP", "Multiple STP", "Per VLAN STP", "Rapid Per VLAN STP"} {
		mode.GetByRole("radio", Name(n), Exact()).ToHaveCount(1)
	}
	row := p.GetByRole("row", Name(R(`^STP operation mode`)))
	set := row.GetByRole("button", Name("Set"), Exact())
	set.ToBeDisabled()
	mode.GetByRole("radio", Name("Rapid STP"), Exact()).Check()
	set.ToBeEnabled()
	set.Click()
	row.GetByRole("button", Name("Tap again to change the mode")).ToBeVisible()
}

func TestTimeZoneOffsetIsAList(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Time Settings", "System Time")
	row := p.GetByRole("row", Name(R(`^Time zone offset`)))
	row.GetByRole("textbox").ToHaveCount(0)
	pick := row.GetByRole("combobox", Name("Time zone offset"))
	pick.SelectOption("+05:30")
	row.GetByRole("button", Name("Set"), Exact()).Click()
	row.GetByRole("button", Name("Set"), Exact()).ToBeDisabled()
	pick.ToHaveValue("+05:30")
}
