package e2e

import (
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The switch's password rules (CISCOSB rlPassword*). The recording has a
// minimum length of 8 and no complexity rules; these turn them on: 3 kinds
// of character, no character more than 3 times in a row, not the user
// name, no "cisco", no runs.
func passwordRules() []testswitch.Varbind {
	pw := vendor + ".79."
	return []testswitch.Varbind{v(pw+"61.0", tInt, 1), v(pw+"62.0", tInt, 3), v(pw+"64.0", tInt, 3), v(pw+"65.0", tInt, 1), v(pw+"66.0", tInt, 1), v(pw+"88.0", tInt, 1)}
}

func addUser(p *Page, name, password, again string) {
	p.GetByRole("textbox", Name("user name")).Fill(name)
	p.GetByRole("textbox", Name("Password"), Exact()).Fill(password)
	p.GetByRole("textbox", Name("Password again")).Fill(again)
	p.GetByRole("button", Name("Add user")).Click()
}

func usersTable(p *Page) Locator {
	return p.GetByRole("table").Filter(Has(p.GetByRole("columnheader", Name("Failed sign-ins"))))
}

func openUsers(t *testing.T, vb ...testswitch.Varbind) *Page {
	p := open(t, vb...)
	openSection(p, "Administration", "User Accounts")
	p.GetByText("Passwords need at least 8 characters").ToBeVisible()
	return p
}

func TestUsersAdd(t *testing.T) {
	p := openUsers(t)
	addUser(p, "e2e-tech", "Fine-pass7", "Fine-pass7")
	usersTable(p).GetByRole("row", Name(R(`^e2e-tech Read-Only CLI Access \(1\)`))).ToBeVisible()
	p.GetByRole("textbox", Name("user name")).ToHaveValue("")
}

func TestUsersRefusedPassword(t *testing.T) {
	p := openUsers(t)
	addUser(p, "e2e-tech", "short", "short")
	p.GetByText("Add user failed: A password must be at least 8 characters on this switch.").ToBeVisible()
	addUser(p, "e2e-tech", "Fine-pass7", "Fine-pass8")
	p.GetByText("The two passwords are not the same.").ToBeVisible()
	usersTable(p).GetByRole("row", Name(R(`^e2e-tech `))).ToHaveCount(0)
}

func TestUsersComplexityRulesNamed(t *testing.T) {
	p := openUsers(t, passwordRules()...)
	p.GetByText("from 3 of: lowercase, capitals, digits and symbols").ToBeVisible()
	for _, c := range [][2]string{
		{"alllowercase", "A password must mix at least 3 of: lowercase letters, capitals, digits and symbols."},
		{"Abcd-xyz-1", "A password cannot have 4 characters in a row in counting or keyboard order, such as Abcd."},
		{"C!sc0-Wins7", "A password cannot contain cisco, even written with look-alike characters such as C!sc0."},
		{"Zaaaa-Good-7", "A password cannot have the same character more than 3 times in a row."},
	} {
		addUser(p, "e2e-tech", c[0], c[0])
		p.GetByText("Add user failed: " + c[1]).ToBeVisible()
	}
}

func TestUsersChangePasswordRules(t *testing.T) {
	p := openUsers(t, passwordRules()...)
	admin := usersTable(p).GetByRole("row", Name(R(`the only admin`)))
	admin.GetByRole("button", Name("Password")).Click()
	popup := p.GetByRole("dialog").Filter(HasText(R(`New password for`)))
	popup.ToBeVisible()
	boxes := popup.Locator("input[type=password]").All()
	pw, again := boxes[0], boxes[1]

	pw.Fill("qwer-Tyui-5")
	again.Fill("qwer-Tyui-5")
	popup.GetByRole("button", Name("Change password")).Click()
	p.GetByText(R(`Change password failed: A password cannot have 4 characters in a row in counting or keyboard order, such as qwer`)).ToBeVisible()
	popup.ToBeVisible()

	pw.Fill("Plain-Tea-58")
	again.Fill("Plain-Tea-58")
	popup.GetByRole("button", Name("Change password")).Click()
	popup.ToBeHidden()
	p.GetByText(R(`Change password failed`)).ToBeHidden()
}
