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
