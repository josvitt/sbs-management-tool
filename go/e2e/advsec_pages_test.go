package e2e

import "testing"

// The advanced Security pages (49-advsec.js), against the recording of
// .253: the RADIUS server off with no groups, users or keys, the SSH
// client with its own RSA and DSA keys, six CA certificates.

func TestRadiusServerGroupThenUser(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "RADIUS Server", "RADIUS Server Users")
	p.Locator("#card-b_radsrvusers").GetByText(R(`^No group exists`)).ToBeVisible()
	openSection(p, "Security", "RADIUS Server", "RADIUS Server Groups")
	c := p.Locator("#card-b_radsrvgroups")
	c.GetByRole("button", Name("+ Add")).Click()
	pop := p.GetByRole("dialog", Name(R(`^Add group`)))
	pop.GetByRole("textbox", Name(R(`^Group Name`))).Fill("staff")
	pop.GetByRole("spinbutton", Name(R(`^Privilege Level`))).Fill("7")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^staff 7`))).ToBeVisible()

	openSection(p, "Security", "RADIUS Server", "RADIUS Server Users")
	u := p.Locator("#card-b_radsrvusers")
	u.GetByRole("button", Name("+ Add")).Click()
	pop = p.GetByRole("dialog", Name(R(`^Add user`)))
	pop.GetByRole("textbox", Name(R(`^User Name`))).Fill("alice")
	pop.Locator(`input[type=password]`).First().Fill("example-pw")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	u.GetByRole("row", Name(R(`^alice staff [0-9a-f]{32}`))).ToBeVisible()
}

func TestRadiusServerGlobalAndDynamicAuthorization(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "RADIUS Server", "RADIUS Server Global Settings")
	c := p.Locator("#card-b_radsrvglobal")
	c.GetByRole("switch", Name("RADIUS Server Status")).Click()
	c.GetByRole("switch", Name("RADIUS Server Status")).ToBeChecked()
	openSection(p, "Security", "Dynamic Authorization Server")
	d := p.Locator("#card-b_das")
	d.GetByRole("switch", Name(R(`^Enforce Server Key Match`))).ToBeChecked()
	d.GetByRole("button", Name("+ Add")).Click()
	pop := p.GetByRole("dialog", Name(R(`^Add client`)))
	pop.GetByRole("textbox", Name(R(`^IP Address`))).Fill("192.0.2.11")
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	d.GetByRole("row", Name(R(`^192\.0\.2\.11 `))).ToBeVisible()
}

func TestSshClientPagesAndCertificates(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "SSH Client", "SSH User Authentication")
	a := p.Locator("#card-b_sshcauth")
	a.GetByRole("row", Name(R(`^RSA Auto Generated MD5:`))).ToBeVisible()
	openSection(p, "Security", "SSH Client", "SSH Server Authentication")
	c := p.Locator("#card-b_sshcserver")
	c.GetByText(R(`^No trusted server yet`)).ToBeVisible()
	c.GetByText(R(`refuses changes to this table over SNMP`)).ToBeVisible()
	openSection(p, "Security", "Certificate Settings", "CA Certificate Settings")
	p.Locator("#card-b_cacert").GetByRole("row", Name(R(`^CiscoCoreDownloaded_0 `))).ToBeVisible()
	openSection(p, "Security", "General", "FIPS Properties")
	p.Locator("#card-b_fips").GetByText("Disabled").ToBeVisible()
}
