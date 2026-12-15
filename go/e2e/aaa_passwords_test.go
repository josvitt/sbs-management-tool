package e2e

import "testing"

// The AAA and password settings of 2.105: the password date of each local
// user, password recovery, password history, and accounting.

func TestUsersPasswordDateAndRecovery(t *testing.T) {
	p := openUsers(t)
	usersTable(p).GetByRole("row", Name(R(`the only admin`))).ToContainText("2026-12-08")
	row := p.GetByRole("row", Name(R(`^Password recovery`)))
	row.ToContainText("keep its configuration")
	row.GetByRole("switch", Name("Password recovery")).Click()
	row.ToContainText("erases the whole configuration")
	row.GetByRole("switch", Name("Password recovery")).ToHaveText("Off")
}

func TestAccessPasswordHistory(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "User Accounts")
	c := accessCard(p)
	c.GetByRole("row", Name(R(`^Password history`))).ToContainText("Off")
	c.GetByRole("row", Name(R(`^Password history`))).GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name("Password history"))
	pop.GetByRole("spinbutton").Fill("5")
	pop.GetByRole("button", Name("Set"), Exact()).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^Password history`))).ToContainText("The last 5 passwords")
}

func TestAaaAccounting(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "802.1X Authentication", "Properties")
	p.GetByText("A record of each session, sent to the sign-in servers above.").ToBeVisible()
	row := p.GetByRole("row", Name(R(`^Management accounting`)))
	row.GetByRole("combobox", Name("Management accounting")).SelectOption("tacacs")
	row.GetByRole("button", Name("Set")).Click()
	row.GetByRole("button", Name("Set")).ToBeDisabled()
	row.GetByRole("combobox", Name("Management accounting")).ToHaveValue("tacacs")
	p.GetByRole("row", Name(R(`^Interim updates`))).GetByRole("spinbutton").Fill("30")
	p.GetByRole("row", Name(R(`^Interim updates`))).GetByRole("button", Name("Set")).Click()
	p.GetByRole("row", Name(R(`^Interim updates`))).GetByRole("spinbutton").ToHaveValue("30")
}
