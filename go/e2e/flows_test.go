package e2e

import "testing"

// The fixes from the flow audit: each test is one thing a person tripped on.

func TestFindKnowsEverydayWords(t *testing.T) {
	p := open(t)
	p.Press("Control+k")
	find := p.GetByRole("dialog", Name("Find"))
	box := find.GetByRole("textbox", Name("Find"))
	for word, first := range map[string]string{
		"ping": `^Ping`, "rename": `^Name, location and contact`, "hostname": `^Name, location and contact`,
		"firmware": `^Firmware Operations`, "mirror": `^SPAN & RSPAN`, "trunk": `^Port VLAN Membership`,
	} {
		box.Fill(word)
		find.GetByRole("option").First().ToHaveAccessibleName(R(first))
	}
}

func TestRenameShowsInTheHeaderAtOnce(t *testing.T) {
	p := open(t)
	p.GetByRole("button", Name("Edit name, location and contact")).Click()
	pop := p.GetByRole("dialog", Name("Switch identity"))
	pop.GetByRole("textbox", Name("System name")).Fill("e2e-core-1")
	pop.GetByRole("button", Name("Save")).Click()
	p.GetByRole("heading", Level(1)).ToHaveText("e2e-core-1")
}

func TestWarningTagOpensTheChecks(t *testing.T) {
	p := open(t)
	openSection(p, "Spanning Tree", "STP Status & Global Settings")
	p.GetByRole("button", Name(R(`^\d+ (warning|problem)`))).Click()
	p.GetByRole("heading", Name("Health"), Level(2)).ToBeVisible()
	p.GetByRole("button", Name("Show every check")).ToBeFocused()
}

func TestArmedButtonSaysWhatItDoes(t *testing.T) {
	p := open(t, dropsAndModules()...)
	openSection(p, "Drops and hardware", "")
	storm := p.Locator("#card-b_stormdrops")
	storm.GetByRole("button", Name("Reset to zero")).Click()
	storm.GetByRole("button", Name("Tap again to reset to zero")).ToBeVisible()
}

func TestAnErrorStaysUnderItsButton(t *testing.T) {
	p := open(t, relay()...)
	openSection(p, "IPv4 Configuration", "DHCP Snooping/Relay", "Properties")
	p.GetByRole("textbox", Name("DHCP server IP address")).Fill("192.0.2.300")
	p.GetByRole("button", Name("Add server")).Click()
	said := p.GetByRole("alert").Filter(HasText("Enter the server as an IPv4 address like 192.0.2.67."))
	said.ToBeVisible()
	said.ToHaveClass(R(`sw-err`))
	// It goes when the next button is pressed, not on a timer.
	p.GetByRole("textbox", Name("DHCP server IP address")).Fill("192.0.2.67")
	p.GetByRole("button", Name("Add server")).Click()
	said.ToHaveCount(0)
}

func TestNewVLANLeadsToItsPorts(t *testing.T) {
	p := open(t)
	openSection(p, "VLAN Management", "VLAN Settings")
	p.GetByRole("button", Name("+ New VLAN")).Click()
	pop := p.GetByRole("dialog", Name("New VLAN"))
	pop.GetByRole("spinbutton", Name("VLAN id")).Fill("77")
	pop.GetByRole("button", Name("Create VLAN")).Click()
	ed := p.GetByRole("dialog", Name(R(`^VLAN 77`)))
	ed.GetByText("Untagged ports").ToBeVisible()
	ed.GetByRole("button", Name("Open Port VLAN Membership")).Click()
	ed.ToBeHidden()
	p.GetByRole("heading", Name("Port VLAN Membership"), Level(2)).ToBeVisible()
}

func TestTrunkVLANsAreTickBoxes(t *testing.T) {
	p := open(t)
	p.GetByRole("button", Name("gi1/0/3, Up")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/3"))
	pop.GetByRole("button", Name("VLANs"), Exact()).Click()
	pop.GetByRole("combobox", Name("Mode")).SelectOption("trunk")
	group := pop.GetByRole("group", Name("Tagged VLANs"))
	group.GetByRole("checkbox", Name("10"), Exact()).Check()
	group.GetByRole("checkbox", Name("12"), Exact()).Check()
	group.GetByRole("checkbox", Name("10"), Exact()).ToBeChecked()
	pop.Locator("select[multiple]").ToHaveCount(0)
}

func TestPortActionsComeBeforeItsSettings(t *testing.T) {
	p := open(t)
	p.GetByRole("button", Name("gi1/0/3, Up")).Click()
	pop := p.GetByRole("dialog", Name("gi1/0/3"))
	shut := pop.GetByRole("button", Name("Shut down"))
	apply := pop.GetByRole("button", Name("Apply interface settings"))
	apply.ToBeVisible()
	if shut.BoundingBox().Y >= apply.BoundingBox().Y {
		t.Fatal("Shut down sits below Apply interface settings")
	}
}

func TestMenuGroupOpensWithoutLeavingThePage(t *testing.T) {
	p := open(t)
	nav := p.GetByRole("navigation", Name("Sections"))
	group := nav.GetByRole("button", Name("Administration"), Exact())
	group.Click()
	group.ToHaveAttribute("aria-expanded", "true")
	nav.GetByRole("button", Name("User Accounts"), Exact()).ToBeVisible()
	p.GetByRole("heading", Name("Health"), Level(2)).ToBeVisible()
	group.Click()
	group.ToHaveAttribute("aria-expanded", "false")
	nav.GetByRole("button", Name("User Accounts"), Exact()).ToHaveCount(0)
}

func TestReviewChangesOffersSaveWhenTheFetchFails(t *testing.T) {
	p := open(t)
	unsavedBar(p).GetByRole("button", Name("Review changes")).Click()
	p.GetByRole("alert").Filter(HasText("could not fetch the configurations")).ToBeVisible()
	p.GetByText("What the switch said").ToBeVisible()
	p.GetByRole("button", Name("Save running to startup")).ToBeVisible()
}

func TestAccessListSaysWhatAPermitAllRuleDoes(t *testing.T) {
	p := open(t)
	openSection(p, "Access Control", "IPv4-Based ACL")
	p.GetByRole("button", Name("+ New access list")).Click()
	pop := p.GetByRole("dialog")
	pop.GetByText("As written, this rule permits all traffic.").ToBeVisible()
	pop.GetByRole("combobox", Name("Action")).SelectOption("2")
	pop.GetByText("As written, this rule denies all traffic wherever the list is used.").ToBeVisible()
	pop.GetByRole("button", Name("Close")).Click()
	p.GetByRole("row", Name(R(`^sbs-ref-ip`))).GetByRole("button", Name("Open")).Click()
	p.GetByRole("button", Name("Use on a port or VLAN")).Click()
	use := p.GetByRole("dialog", Name("Use sbs-ref-ip"))
	use.GetByRole("combobox", Name("Port or VLAN")).SelectOption("gi1/0/4")
	use.GetByRole("button", Name("Open its ACL settings")).Click()
	p.GetByRole("dialog", Name("gi1/0/4")).GetByRole("button", Name("Apply binding")).ToBeVisible()
}

func TestSkipLinkIsTheFirstStop(t *testing.T) {
	p := open(t)
	p.Press("Tab")
	p.GetByRole("link", Name("Skip to the page")).ToBeFocused()
}

func TestBackupButtonsAreReadyOnFirstVisit(t *testing.T) {
	p := open(t)
	openSection(p, "Configuration", "Backup and tech-support")
	p.GetByRole("heading", Name("Backup and tech-support"), Level(2)).ToBeVisible()
	p.GetByText("Download and tech-support").ToHaveCount(0)
	p.GetByRole("button", Name("Download running-config")).ToBeEnabled()
}

// Saving from the Unsaved changes page, when the comparison cannot be
// fetched, ends with the page saying so (it used to read "Saving..." until
// you left it).
func TestSaveFromUnsavedChangesSaysSaved(t *testing.T) {
	p := open(t)
	openSection(p, "Configuration", "Unsaved changes")
	main := p.Locator(".main-col")
	main.GetByText("The app could not fetch the configurations, so it cannot show which lines changed.").ToBeVisible()
	main.GetByRole("button", Name("Save running to startup")).Click()
	main.GetByRole("button", Name("Tap again to overwrite startup")).Click()
	main.GetByRole("status").Filter(HasText("Saved. Startup now matches running.")).ToBeVisible()
	main.GetByText("Saving the running configuration to startup").ToHaveCount(0)
}

// A version the switch could not send says why in plain words and offers
// the button again (it used to show only the switch's refusal, and no button).
func TestStoreAVersionFailedOffersTryAgain(t *testing.T) {
	p := open(t)
	openSection(p, "Configuration", "Versions")
	main := p.Locator(".main-col")
	main.GetByRole("button", Name("Store a version now")).Click()
	main.GetByRole("alert").Filter(HasText("The switch did not send its configuration, so no version was stored.")).ToBeVisible()
	main.GetByText(R(`UDP port 69`)).ToBeVisible()
	main.GetByText("What the switch said").ToBeVisible()
	main.GetByRole("button", Name("Try again")).ToBeVisible()
}

// A table wider than the page can be scrolled from the keyboard: its box is
// a named region in the Tab order. A table that fits stays out of it.
func TestWideTableScrollsFromTheKeyboard(t *testing.T) {
	p := open(t)
	openSection(p, "Statistics", "Etherlike")
	box := p.GetByRole("region", Name("Etherlike table"))
	box.ToHaveAttribute("tabindex", "0")
	box.Press("ArrowRight")
	box.ToBeFocused()
	openSection(p, "Administration", "User Accounts")
	p.Locator(".main-col .table-scroll[tabindex]").ToHaveCount(0)
}

func TestAccessListNamesWhereASignInUsesIt(t *testing.T) {
	p := open(t)
	openSection(p, "Access Control", "IPv4-Based ACL")
	p.GetByRole("row", Name(R(`^xACSACLx`))).GetByText("gi1/0/2 by sign-in").ToBeVisible()
	p.GetByRole("row", Name(R(`^Auth-Default-ACL`))).GetByText("The switch, for sign-in").ToBeVisible()
	p.GetByText("A port or VLAN", Exact()).ToHaveCount(0)
}

func TestPortChannelMembersArePickedOnTheFrontPanel(t *testing.T) {
	p := open(t)
	openSection(p, "Port Management", "Link Aggregation", "LAG Management")
	p.GetByRole("button", Name("+ New port channel")).Click()
	pop := p.GetByRole("dialog")
	pop.GetByText("No member ports picked.").ToBeVisible()
	pop.GetByRole("checkbox").ToHaveCount(0)
	nine := pop.GetByRole("button", Name("Pick gi1/0/9"))
	nine.ToHaveAttribute("aria-pressed", "false")
	nine.Click()
	nine.ToHaveAttribute("aria-pressed", "true")
	pop.GetByRole("button", Name("Pick gi1/0/10")).Click()
	pop.GetByText("Members: gi1/0/9, gi1/0/10").ToBeVisible()
	nine.Click()
	pop.GetByText("Members: gi1/0/10").ToBeVisible()
}
