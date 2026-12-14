package e2e

import "testing"

func TestFindCtrlKOpensAPage(t *testing.T) {
	p := open(t)
	p.Press("Control+k")
	find := p.GetByRole("dialog", Name("Find"))
	box := find.GetByRole("textbox", Name("Find"))
	box.ToBeFocused()
	box.Fill("accounts")
	find.GetByRole("option").First().ToHaveAccessibleName(R(`^User Accounts`))
	box.Press("Enter")
	find.ToBeHidden()
	p.GetByRole("heading", Name("User Accounts"), Level(2)).ToBeVisible()
}

func TestFindAPortOpensIt(t *testing.T) {
	p := open(t)
	p.GetByRole("button", Name("Find a setting or port")).Click()
	find := p.GetByRole("dialog", Name("Find"))
	find.GetByRole("textbox", Name("Find")).Fill("gi1/0/3")
	find.GetByRole("option", Name("gi1/0/3 Port, Up")).ToBeVisible()
	find.GetByRole("option", Name("gi1/0/3 Port, Up")).Click()
	p.GetByRole("dialog", Name("gi1/0/3")).ToBeVisible()
}

func TestFindEscapeCloses(t *testing.T) {
	p := open(t)
	p.Press("Control+k")
	find := p.GetByRole("dialog", Name("Find"))
	find.ToBeVisible()
	p.Press("Escape")
	find.ToBeHidden()
}

// A Watch card carries the name of the switch's own page it shows, so Find
// takes someone who knows the switch's web page to it, and its older name
// still finds it.
func TestFindAWatchCardByTheSwitchsPageName(t *testing.T) {
	for _, c := range []struct{ typed, option, heading string }{
		{"Queue Statistics", `^Queue Statistics Drops and hardware`, "Queue Statistics"},
		{"queue drops", `^Queue Statistics Drops and hardware`, "Queue Statistics"},
		{"Hardware Resource Utilization", `^Hardware Resource Utilization Drops and hardware`, "Hardware Resource Utilization"},
		{"Health and Power", `^Health and Power Health`, "Health and Power"},
		{"Optical Module Status", `^Optical Module Status Health`, "Health and Power"},
		{"RAM Memory", `^RAM Memory Events and logs`, "View Log"},
		{"CPU Utilization", `^CPU Utilization Health`, "Health"},
	} {
		t.Run(c.typed, func(t *testing.T) {
			p := open(t)
			p.Press("Control+k")
			find := p.GetByRole("dialog", Name("Find"))
			box := find.GetByRole("textbox", Name("Find"))
			box.Fill(c.typed)
			find.GetByRole("option").First().ToHaveAccessibleName(R(c.option))
			box.Press("Enter")
			find.ToBeHidden()
			p.GetByRole("heading", Name(c.heading), Exact()).First().ToBeVisible()
		})
	}
}
