package e2e

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The recording of .253 with what it answered on 3 Dec 2026: no banner
// text, every banner shown on SSH, Telnet and the console; the lockout off;
// two self-signed certificates, HTTPS on certificate 1. One card, shown a
// part at a time on the pages the switch's own web page has each part on.
func accessCard(p *Page) Locator { return p.Locator("#card-b_access") }

func TestAccessLoginSettingsAndSSLServer(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "Login Settings")
	c := accessCard(p)
	c.GetByText("Login Lockdown", Exact()).ToBeVisible()
	c.GetByText("SSL Server Authentication Settings", Exact()).ToBeHidden()
	c.GetByText("Off.", Exact()).ToBeVisible()
	c.GetByText("Custom Banner Settings", Exact()).ToBeHidden()
	openSection(p, "Administration", "System Settings")
	c.GetByRole("row", Name(R(`^Login banner`))).ToContainText("None")
	openSection(p, "Security", "SSL Server", "SSL Server Authentication Settings")
	c.GetByText("Certificate ID", Exact()).ToBeVisible()
	c.GetByText("Login Lockdown", Exact()).ToBeHidden()
	c.GetByRole("row", Name(R(`^1 \(in use\)`))).ToContainText("2162-10-23 (later)")
	c.GetByRole("row", Name(R(`^2 `))).ToContainText("2048-bit RSA")
}

func TestAccessLockoutOn(t *testing.T) {
	p := open(t)
	openSection(p, "Security", "Login Settings")
	c := accessCard(p)
	c.GetByRole("button", Name("Turn on"), Exact()).Click()
	pop := p.GetByRole("dialog", Name("Quiet period enforcement"))
	pop.GetByRole("spinbutton", Name("Triggering attempts")).Fill("4")
	pop.GetByRole("combobox", Name("Quiet period access profile")).ToHaveValue("console-only")
	pop.GetByRole("button", Name("Turn lockout on")).Click()
	pop.ToBeHidden()
	c.GetByText(R(`^On: 4 failures within 60 seconds blocks sign-ins for 5 minutes\. While it blocks, only the access profile “console-only” may sign in\.$`)).ToBeVisible()
}

func TestAccessTimeoutsAndMethods(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Idle Session Timeout")
	c := accessCard(p)
	c.GetByRole("combobox", Name("SSH session timeout")).ToHaveValue("600")
	c.GetByRole("combobox", Name("Console session timeout")).ToHaveValue("0")
	openSection(p, "Security", "Login Settings")
	c.GetByRole("row", Name(R(`^Password aging time`))).ToContainText("Never expire")
	openSection(p, "Security", "Management Access Authentication")
	c.GetByRole("row", Name(R(`^Console local users enable password$`))).ToBeVisible()
	c.GetByRole("row", Name(R(`^Secure Telnet \(SSH\) local users No password$`))).ToBeVisible()
	c.GetByText(R(`Command accounting: TACACS\+ \(Telnet, Secure Telnet \(SSH\), Console\)\.`)).ToBeVisible()
}

func TestAccessSSHIdleSignOut(t *testing.T) {
	p := open(t)
	openSection(p, "Administration", "Idle Session Timeout")
	c := accessCard(p)
	row := c.GetByRole("row", Name(R(`^SSH session timeout`)))
	pick := row.GetByRole("combobox", Name("SSH session timeout"))
	pick.ToHaveValue("600")
	pick.SelectOption("1800")
	row.GetByRole("button", Name("Set"), Exact()).Click()
	row.GetByRole("button", Name("Set"), Exact()).ToBeDisabled()
	pick.ToHaveValue("1800")
}

func TestAccessHidesABannerOnTelnet(t *testing.T) {
	p := open(t)
	// The banners sit under Custom Banner Settings on System Settings, as on the switch.
	openSection(p, "Administration", "System Settings")
	c := accessCard(p)
	c.GetByRole("switch", Name("Login banner on Telnet")).Click()
	c.GetByRole("switch", Name("Login banner on Telnet")).ToHaveText("Off")
}

func certificate2(p *Page) Locator {
	openSection(p, "Security", "SSL Server", "SSL Server Authentication Settings")
	accessCard(p).GetByRole("row", Name(R(`^2 `))).GetByRole("button", Name("New")).Click()
	return p.GetByRole("dialog", Name("Certificate 2"))
}

func TestAccessAsksTwiceBeforeMakingACertificate(t *testing.T) {
	p := open(t)
	pop := certificate2(p)
	pop.GetByRole("button", Name("Make certificate")).Click()
	pop.GetByText(R(`A new key replaces certificate 2.s for good\.`)).ToBeVisible()
}

func TestAccessMakesASigningRequest(t *testing.T) {
	p := open(t)
	pop := certificate2(p)
	pop.GetByRole("button", Name("Signing request"), Exact()).Click()
	pop.GetByRole("textbox", Name("Common name")).Fill("sw253.lab")
	pop.GetByRole("button", Name("Make signing request")).Click()
	pop.GetByRole("textbox", Name("Signing request")).ToHaveValue(R(`^-----BEGIN CERTIFICATE REQUEST-----`))
	pop.GetByRole("button", Name("Save as file")).ToBeVisible()
}

func TestAccessInstallsASignedCertificate(t *testing.T) {
	p := open(t)
	pop := certificate2(p)
	pop.GetByRole("button", Name("Install signed"), Exact()).Click()
	pop.GetByRole("textbox", Name("Signed certificate")).Fill("not a certificate")
	pop.GetByRole("button", Name("Install certificate")).Click()
	p.GetByText(R(`Paste the certificate in PEM form`)).First().ToBeVisible()
	pem, err := os.ReadFile(filepath.Join(app.Dir, "test", "fixtures", "certs", "signed.pem"))
	if err != nil {
		t.Fatal(err)
	}
	pop.GetByRole("textbox", Name("Signed certificate")).Fill(string(pem))
	pop.GetByRole("button", Name("Install certificate")).Click()
	pop.ToBeHidden()
	p.GetByText("Install the certificate failed").ToHaveCount(0)
}

// SSH keys: .253 had none on 2 Dec 2026. The recorded switch lists a
// fingerprint once the fragments the app writes join into a key
// (internal/testswitch), as the MIB says the switch does.
func rsaLine(t *testing.T) (line, fingerprint string) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	part := func(b []byte) []byte {
		l := make([]byte, 4)
		binary.BigEndian.PutUint32(l, uint32(len(b)))
		return append(l, b...)
	}
	mp := func(n *big.Int) []byte {
		b := n.Bytes()
		if b[0]&0x80 != 0 {
			b = append([]byte{0}, b...)
		}
		return b
	}
	blob := append(append(part([]byte("ssh-rsa")), part(mp(big.NewInt(int64(k.E))))...), part(mp(k.N))...)
	sum := md5.Sum(blob)
	h := hex.EncodeToString(sum[:])
	var pairs []string
	for i := 0; i < len(h); i += 2 {
		pairs = append(pairs, h[i:i+2])
	}
	return "ssh-rsa " + base64.StdEncoding.EncodeToString(blob) + " joe@pc", strings.Join(pairs, ":")
}

func sshServer(t *testing.T, what string) *Page {
	p := open(t)
	openSection(p, "Security", "SSH Server", what)
	p.GetByRole("heading", Name(what), Exact()).First().ToBeVisible()
	return p
}

func TestSSHKeysNone(t *testing.T) {
	p := sshServer(t, "SSH User Authentication")
	accessCard(p).GetByText("No user has a key on the switch.").ToBeVisible()
}

func TestSSHKeysAddShowDelete(t *testing.T) {
	p := sshServer(t, "SSH User Authentication")
	c := accessCard(p)
	line, md5sum := rsaLine(t)
	c.GetByRole("button", Name("+ Add key")).Click()
	pop := p.GetByRole("dialog", Name("SSH key"))
	pop.GetByRole("textbox", Name("user name")).Fill("joe")
	pop.GetByRole("textbox", Name("Public key")).Fill(line)
	pop.GetByRole("button", Name("Add key")).Click()
	pop.ToBeHidden()
	row := c.GetByRole("row", Name(R(`^joe`)))
	row.ToContainText(md5sum)
	row.ToContainText("RSA")
	row.GetByRole("button", Name("Delete")).Click()
	c.GetByText("joe will need a password to sign in over SSH.").ToBeVisible()
	row.GetByRole("button", Name(R(`^Tap again to `))).Click()
	c.GetByText("No user has a key on the switch.").ToBeVisible()
}

func TestSSHKeysRefusesAPrivateKey(t *testing.T) {
	p := sshServer(t, "SSH User Authentication")
	accessCard(p).GetByRole("button", Name("+ Add key")).Click()
	pop := p.GetByRole("dialog", Name("SSH key"))
	pop.GetByRole("textbox", Name("user name")).Fill("joe")
	pop.GetByRole("textbox", Name("Public key")).Fill("-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaA==\n-----END OPENSSH PRIVATE KEY-----")
	pop.GetByRole("button", Name("Add key")).Click()
	p.GetByText(R(`That is a private key`)).ToBeVisible()
}

// SSH server algorithms: .253 offered every one the switch knows on 4 Dec
// 2026, the old SHA-1 and DSA ones among them.
func TestSSHServerTurnsOldAlgorithmsOff(t *testing.T) {
	p := sshServer(t, "SSH Server Algorithm")
	c := accessCard(p)
	kex := c.GetByRole("row", Name(R(`^Key exchange `)))
	kex.ToContainText("diffie-hellman-group14-sha1 (old)")
	c.GetByRole("button", Name("Turn off old algorithms")).Click()
	p.GetByText(R(`SSH clients too old for SHA-2`)).ToBeVisible()
	c.GetByRole("button", Name("Tap again to turn them off")).Click()
	kex.NotToContainText("(old)")
	c.GetByRole("row", Name(R(`^Host key signature `))).ToHaveText(R(`rsa-sha2-512, rsa-sha2-256\s*Change`))
}

func TestSSHServerChangesOneKind(t *testing.T) {
	p := sshServer(t, "SSH Server Algorithm")
	c := accessCard(p)
	c.GetByRole("row", Name(R(`^Integrity`))).GetByRole("button", Name("Change")).Click()
	pop := p.GetByRole("dialog", Name(R(`SSH integrity`)))
	for _, n := range []string{"hmac-sha2-256", "hmac-sha2-512", "hmac-sha1"} {
		pop.GetByRole("checkbox", Name(n)).Uncheck()
	}
	pop.GetByRole("button", Name("Apply")).Click()
	p.GetByText(R(`Keep at least one algorithm`)).First().ToBeVisible()
	pop.GetByRole("checkbox", Name("hmac-sha2-512")).Check()
	pop.GetByRole("button", Name("Apply")).Click()
	pop.ToBeHidden()
	c.GetByRole("row", Name(R(`^Integrity`))).ToContainText("hmac-sha2-512")
	c.GetByRole("row", Name(R(`^Integrity`))).NotToContainText("hmac-sha1")
}

// SSH Server Authentication: the recording's RSA and DSA host keys, both the
// switch's own. The keys themselves are changed only on the switch (the lab
// tests): here, the rows and the two-tap warning before anything is sent.
func TestSSHServerAuthenticationListsTheHostKeys(t *testing.T) {
	p := sshServer(t, "SSH Server Authentication")
	c := accessCard(p)
	rsa := c.GetByRole("row", Name(R(`^RSA Auto Generated `)))
	rsa.ToContainText("MD5:50:63:8a:cc")
	c.GetByRole("row", Name(R(`^DSA Auto Generated `))).ToContainText("MD5:bc:9f:a5:1a")
	rsa.GetByRole("button", Name("Delete")).ToHaveCount(0)
	rsa.GetByRole("button", Name("Generate")).Click()
	p.GetByText(R(`The old key cannot be brought back`)).ToBeVisible()
	rsa.GetByRole("button", Name("Tap again to replace the key")).ToBeVisible()
}

// The host keys moved from SSH Server Algorithm to their own page.
func TestSSHServerAlgorithmHasNoHostKeyRow(t *testing.T) {
	p := sshServer(t, "SSH Server Algorithm")
	c := accessCard(p)
	c.GetByRole("row", Name(R(`^Key exchange `))).ToBeVisible()
	c.GetByRole("button", Name("Generate")).ToHaveCount(0)
}
