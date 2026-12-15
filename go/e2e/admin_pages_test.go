package e2e

import "testing"

// Administration's System Settings, Console Settings, Time Range and
// Recurring Range pages (45-admin.js), against the recording of .253: the
// console on auto detection, the host name the switch's default (a static
// row holding it), no time ranges.

func TestSystemSettingsShowsAndSetsTheLocation(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "System Settings")
	c := p.Locator("#card-b_sysset")
	c.GetByRole("row", Name(R(`^System Description`))).ToContainText("C1300-24MGP-4X")
	c.GetByRole("row", Name(R(`^Host Name`))).ToBeVisible()
	c.GetByRole("row", Name(R(`^System Location`))).GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name("System Location"))
	pop.GetByRole("textbox").Fill("Rack 2, lab")
	pop.GetByRole("button", Name("Set")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^System Location`))).ToContainText("Rack 2, lab")
	// The login and welcome banners sit on the same page, as on the switch.
	p.GetByRole("heading", Name("Custom Banner Settings")).ToBeVisible()
}

func TestSystemSettingsHostNameBackToDefault(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "System Settings")
	c := p.Locator("#card-b_sysset")
	c.GetByRole("row", Name(R(`^Host Name`))).GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name("Host Name"))
	box := pop.GetByRole("textbox", Name(R(`^Host name`)))
	box.ToBeDisabled()
	pop.GetByRole("radio", Name("User Defined")).Check()
	box.ToBeEnabled()
	box.Fill("lab-host")
	pop.GetByRole("button", Name("Set host name")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^Host Name`)))
	row.ToContainText("lab-host")
	row.GetByRole("button", Name("Change")).Click()
	pop.GetByRole("radio", Name("User Defined")).ToBeChecked()
	pop.GetByRole("radio", Name(R(`^Use Default`))).Check()
	box.ToBeDisabled()
	pop.GetByRole("button", Name("Set host name")).Click()
	pop.ToBeHidden()
	row.ToContainText("(default)")
}

func TestConsoleSettingsSetsAStaticSpeed(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Console Settings")
	c := p.Locator("#card-b_consoleset")
	sel := c.GetByRole("combobox", Name("Console port baud rate"))
	sel.ToHaveValue("auto")
	sel.SelectOption("9600")
	c.GetByRole("button", Name("Set")).Click()
	c.GetByRole("combobox", Name("Console port baud rate")).ToHaveValue("9600")
}

func TestTimeRangeAndItsRecurringRange(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Time Settings", "Recurring Range")
	p.GetByText(R(`^No Time Range exists`)).ToBeVisible()
	openSection(p, "Administration", "Time Settings", "Time Range")
	c := p.Locator("#card-b_timerange")
	c.GetByText("No time range yet.", Exact()).ToBeVisible()
	c.GetByRole("button", Name("+ Add time range")).Click()
	pop := p.GetByRole("dialog", Name("Add time range"))
	pop.GetByRole("textbox", Name(R(`^Time Range Name`))).Fill("office")
	pop.GetByRole("button", Name("Add time range")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^office`)))
	row.ToContainText("Immediate")
	row.ToContainText("Infinite")

	openSection(p, "Administration", "Time Settings", "Recurring Range")
	rc := p.Locator("#card-b_recurring")
	rc.GetByRole("button", Name("+ Add recurring range")).Click()
	rp := p.GetByRole("dialog", Name("Add recurring range"))
	rp.GetByRole("button", Name("Add recurring range")).Click()
	rp.ToBeHidden()
	rr := rc.GetByRole("row", Name(R(`^office`)))
	rr.ToContainText("Monday 08:00")
	rr.ToContainText("Friday 17:00")
	rr.GetByRole("button", Name("Delete")).Click()
	rr.GetByRole("button", Name(R(`^Tap again to `))).Click()
	rc.GetByText(R(`^No recurring range yet`)).ToBeVisible()

	openSection(p, "Administration", "Time Settings", "Time Range")
	row.GetByRole("button", Name("Delete")).Click()
	row.GetByRole("button", Name(R(`^Tap again to `))).Click()
	c.GetByText("No time range yet.", Exact()).ToBeVisible()
}
