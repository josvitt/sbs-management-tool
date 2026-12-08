package labtests

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The login banners, the sign-in lockout, the HTTPS certificate and SSH
// user keys, through the app's own routes. Banners and lockout are put back
// exactly as they were read. Nothing is saved to startup and nothing restarts.
//
//  1. Read banners, lockout and certificates.
//  2. The sign-in banner: a two-line text over two sections, read back;
//     hidden on Telnet and shown again; then put back as it was.
//  3. The lockout: on (50 failures within 10 s block sign-ins for 10 s,
//     so a stray failure cannot block anyone), read back, then put back.
//  4. A refusal: a new certificate in the slot HTTPS uses, unconfirmed,
//     is refused with 400 before any SET.
//  5. A new certificate in slot 2, the spare (Joe's go-ahead, 3 Dec 2026):
//     its serial changes, and HTTPS still uses the certificate it used.
//     Slot 2's old key cannot come back; that slot is left out of the
//     before/after compare.
//  6. SSH keys (--only=ssh runs steps 1 and 6 alone): a throwaway RSA key
//     made here for the user "sbs-keytest" is added; the fragment rows the
//     switch holds are printed (public key text only) and its MD5
//     fingerprint compared with the key's own; adding it again is refused
//     with 400; it is deleted and reads back gone. Then an ECDSA P-256 and
//     an Ed25519 key the same way. ECDSA is refused by the app before
//     anything is sent (reading its fingerprint algorithm crashed .253 on
//     3 Dec 2026), and that refusal is checked. Nothing here reads the
//     fingerprint table's algorithm column (.2). Key sign-in and "no
//     password after a key" are turned the other way and put back. No
//     private key leaves this process.
func init() {
	register(Test{Name: "access", Usage: "<address> [--only=ssh] [results folder]", SNMP: &labkit.Options{Timeout: 30 * time.Second}, Run: runAccess})
}

const (
	accessBannerText = vendor + ".133.1.1"
	accessQuiet      = vendor + ".79.85.1"
	accessCerts      = vendor + ".100.16.1"
	accessSSHKeys    = vendor + ".78.2.3.1"
	accessSSHPrints  = vendor + ".78.2.5.1"
)

// latin1 is bytes as JavaScript's latin1 reads them.
func latin1(v any) string {
	b, ok := v.([]byte)
	if !ok {
		return fmt.Sprint(v)
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// sshPublicLine is a throwaway public key as an OpenSSH line and its MD5
// fingerprint as OpenSSH prints it ("aa:bb:..."). The private half is never kept.
func sshPublicLine(kind string) (line, md5 string, err error) {
	var pub any
	switch kind {
	case "rsa":
		k, e := rsa.GenerateKey(rand.Reader, 2048)
		if e != nil {
			return "", "", e
		}
		pub = &k.PublicKey
	case "ecdsa":
		k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			return "", "", e
		}
		pub = &k.PublicKey
	default:
		p, _, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return "", "", e
		}
		pub = p
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", "", err
	}
	line = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " sbs-switch-test"
	return line, ssh.FingerprintLegacyMD5(sp), nil
}

func runAccess(k *labkit.Kit, a Args) int {
	only := a.Flags["only"]
	const spare = 2
	const keyUser = "sbs-keytest"
	objects := []string{vendor + ".79.81.0", vendor + ".66.26.0", vendor + ".66.13.0", vendor + ".66.12.0", vendor + ".78.2.103.0", vendor + ".78.2.107.0"}
	for _, c := range []int{2, 3, 4, 7} {
		objects = append(objects, accessQuiet+"."+strconv.Itoa(c)+".1")
	}
	for _, c := range []int{6, 7, 8, 9, 10, 11, 16, 17} {
		objects = append(objects, accessCerts+"."+strconv.Itoa(c)+".1.0")
	}
	spec := labkit.Spec{Objects: objects, Tables: []string{vendor + ".133.1", vendor + ".133.2", accessSSHKeys, accessSSHPrints + ".4"}}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}

	// ---- 1. read
	r0 := k.Post("/api/access/status", nil)
	if !k.Check("read banners, lockout and certificates", r0.HTTPOK && r0.J("banners").B() && r0.J("lockout").B() && r0.J("certificates").IsArr(), r0.Error()) {
		return k.Finish("", true, "")
	}
	var bs []string
	for _, name := range r0.J("banners").Keys() {
		b := r0.J("banners", name)
		t := "empty"
		if b.G("text").B() {
			t = strconv.Itoa(b.G("text").Len()) + " chars"
		}
		bs = append(bs, name+" "+t+" ssh/telnet/console "+b.G("ssh").S()+"/"+b.G("telnet").S()+"/"+b.G("console").S())
	}
	k.Say("  banners: " + strings.Join(bs, "; "))
	k.Say("  lockout: " + r0.J("lockout").String())
	var cs []string
	for _, c := range r0.J("certificates").L() {
		cs = append(cs, c.G("id").S()+" "+c.G("keyBits").S()+"-bit "+c.G("validFrom").S()+" to "+c.G("validTo").S()+" serial "+c.G("serial").S())
	}
	k.Say("  https: " + r0.J("https").String() + "; certificates: " + strings.Join(cs, "; "))
	k.Say("  ssh: key sign-in " + r0.J("ssh", "keyAuth").S() + ", no password after a key " + r0.J("ssh", "keyAlone").S() + ", " + strconv.Itoa(r0.J("ssh", "keys").Len()) + " user key(s)")
	login0 := r0.J("banners", "login")
	lo0 := r0.J("lockout")

	// ---- 2. a banner
	if only == "" {
		k.Section("sign-in banner", func() error {
			text := "SBS Management Tool switch test, " + today() + ".\n" +
				"Authorised use only. This text spans two sections of 160 characters: " + strings.Repeat("x", 120)
			r := k.Post("/api/access/banner", labkit.M{"banner": "login", "text": text})
			k.Check("banner written", r.HTTPOK, detail(r))
			k.Say("  taken as: " + via(r))
			st := k.Post("/api/access/status", nil)
			got := st.J("banners", "login", "text")
			gotS := strings.TrimRight(strings.ReplaceAll(got.S(), "\r\n", "\n"), " \t\r\n")
			short := got.S()
			if len(short) > 80 {
				short = short[:80]
			}
			k.Check("banner reads back the same", !got.Nil() && gotS == text, labkit.JSON(short))
			end := regexp.MustCompile(`\r?\n`).FindString(got.S())
			k.Say("  line ends as read: " + labkit.JSON(end))
			shownWays := func(r labkit.Reply) string {
				l := r.J("banners", "login")
				return labkit.JSON(labkit.M{"ssh": l.G("ssh").V, "telnet": l.G("telnet").V, "console": l.G("console").V})
			}
			k.Say("  shown after the write: " + shownWays(st))
			was := login0.G("telnet").IsTrue()
			b := k.Post("/api/access/banner/show", labkit.M{"banner": "login", "way": "telnet", "on": !was})
			k.Check("banner on Telnet set to "+strconv.FormatBool(!was), b.HTTPOK && b.J("on").Eq(!was), detail(b))
			c := k.Post("/api/access/banner/show", labkit.M{"banner": "login", "way": "telnet", "on": login0.G("telnet").V})
			k.Check("banner on Telnet put back to "+login0.G("telnet").S(), c.HTTPOK, detail(c))
			d := k.Post("/api/access/banner", labkit.M{"banner": "login", "text": login0.G("text").V})
			t := "empty"
			if login0.G("text").B() {
				t = strconv.Itoa(login0.G("text").Len()) + " chars"
			}
			k.Check("banner put back ("+t+")", d.HTTPOK, detail(d))
			st2 := k.Post("/api/access/status", nil)
			k.Say("  shown after the put-back: " + shownWays(st2))
			return nil
		})
	}

	// ---- 3. the lockout
	if only == "" {
		k.Section("sign-in lockout", func() error {
			r := k.Post("/api/access/lockout", labkit.M{"on": true, "attempts": 50, "withinSec": 10, "blockSec": 10})
			k.Check("lockout on: 50 failures within 10 s block for 10 s", r.HTTPOK && r.J("on").IsTrue(), detail(r))
			k.Say("  taken as: " + via(r))
			st := k.Post("/api/access/status", nil)
			k.Say("  read back: " + st.J("lockout").String())
			k.Check("the status read shows it on", st.J("lockout", "on").IsTrue() && st.J("lockout", "attempts").Eq(50))
			var b labkit.Reply
			if lo0.G("on").B() {
				b = k.Post("/api/access/lockout", labkit.M{"on": true, "attempts": lo0.G("attempts").V, "withinSec": lo0.G("withinSec").V, "blockSec": lo0.G("blockSec").V})
			} else {
				b = k.Post("/api/access/lockout", labkit.M{"on": false})
			}
			k.Check("lockout put back ("+onOff(lo0.G("on").B())+")", b.HTTPOK, detail(b))
			k.Say("  taken as: " + via(b))
			return nil
		})
	}

	// ---- 4. refusal
	inUse := r0.J("https", "certificate")
	if only == "" {
		bad := k.Post("/api/access/certificate", labkit.M{"id": inUse.V, "commonName": "test", "days": 730, "keyBits": 2048})
		k.Check("a new certificate in the slot HTTPS uses, unconfirmed, is refused with 400", bad.Status == 400, bad.Error())
	}

	// ---- 5. a new certificate in the spare slot
	switch {
	case only != "":
	case inUse.Eq(spare):
		k.Sayf("  HTTPS uses certificate %d: the new-certificate step is skipped.", spare)
	default:
		k.Section("new certificate in slot "+strconv.Itoa(spare), func() error {
			old, _ := r0.J("certificates").Find(func(c labkit.J) bool { return c.G("id").Eq(spare) })
			cn := old.G("subject", "CN").S()
			if cn == "" {
				cn = a.Host
			}
			t0 := time.Now()
			r := k.Post("/api/access/certificate", labkit.M{"id": spare, "commonName": cn, "days": 730, "keyBits": 2048})
			k.Check("certificate "+strconv.Itoa(spare)+" made", r.HTTPOK && r.J("certificate").B() && !r.J("certificate", "serial").Eq(old.G("serial").V), detail(r))
			k.Sayf("  took %d s, taken as: %s", int(time.Since(t0).Seconds()), via(r))
			if c := r.J("certificate"); c.B() {
				k.Say("  now: " + c.G("validFrom").S() + " to " + c.G("validTo").S() + ", " + c.G("keyBits").S() + "-bit, serial " + c.G("serial").S())
			}
			st := k.Post("/api/access/status", nil)
			k.Check("HTTPS still uses certificate "+inUse.S(), st.J("https", "certificate").Eq(inUse.V), st.J("https").String())
			return nil
		})
	}

	// ---- 6. SSH keys
	if only == "" || only == "ssh" {
		if r0.J("ssh", "keys").Some(func(x labkit.J) bool { return x.G("user").S() == keyUser }) {
			k.Check("no key for "+keyUser+" before the test", false, "one is there from an earlier run; delete it on Users and access first")
		} else {
			for _, kind := range []string{"rsa", "ecdsa", "ed25519"} {
				k.Section("SSH key, "+kind, func() error {
					line, md5, err := sshPublicLine(kind)
					if err != nil {
						return err
					}
					r := k.Post("/api/access/ssh-key", labkit.M{"user": keyUser, "key": line})
					if r.HTTPOK {
						k.Say("  taken as: " + via(r))
					} else {
						e := r.Error()
						if e == "" {
							e = strconv.Itoa(r.Status)
						}
						k.Say("  not taken: " + e)
					}
					switch kind {
					case "rsa":
						k.Check("an RSA key is added", r.HTTPOK && r.J("key").B(), detail(r))
					case "ecdsa":
						k.Check("an ECDSA key is refused with 400 before any SET", r.Status == 400, detail(r))
						return nil
					default:
						k.Check(kind+" key is added", r.HTTPOK && r.J("key").B(), detail(r))
					}
					rows, _ := k.Walk(accessSSHKeys)
					for _, row := range rows {
						v := latin1(row.Value)
						cut := v
						if len([]rune(v)) > 80 {
							cut = string([]rune(v)[:80]) + "…"
						}
						k.Say("  fragment row " + row.OID[len(accessSSHKeys)+1:] + " = " + cut)
					}
					prints, _ := k.Walk(accessSSHPrints + ".4")
					for _, row := range prints {
						k.Say("  fingerprint row " + row.OID[len(accessSSHPrints)+1:] + " = " + latin1(row.Value))
					}
					if !r.HTTPOK {
						return nil
					}
					k.Say("  switch: " + r.J("key").String() + "; key’s own MD5 " + md5)
					fp := strings.TrimPrefix(strings.ToLower(r.J("key", "fingerprint").S()), "md5:")
					fp = regexp.MustCompile(`[^0-9a-f]`).ReplaceAllString(fp, "")
					k.Check(kind+": the switch’s fingerprint is the key’s MD5", fp == strings.ReplaceAll(md5, ":", ""), r.J("key", "fingerprint").S())
					if kind == "rsa" {
						again := k.Post("/api/access/ssh-key", labkit.M{"user": keyUser, "key": line})
						k.Check("adding a second key for the user is refused with 400", again.Status == 400, again.Error())
					}
					d := k.Post("/api/access/ssh-key/delete", labkit.M{"user": keyUser})
					k.Check(kind+" key deleted", d.HTTPOK, detail(d))
					k.Say("  delete taken as: " + via(d))
					st := k.Post("/api/access/status", nil)
					gone := st.J("ssh").B() && !st.J("ssh", "keys").Some(func(x labkit.J) bool { return x.G("user").S() == keyUser })
					k.Check(kind+" key reads back gone", gone, st.J("ssh", "keys").String())
					return nil
				})
			}
		}
		k.Section("SSH key options", func() error {
			for _, option := range []string{"keyAlone", "keyAuth"} {
				was := r0.J("ssh", option)
				if was.Nil() {
					k.Say("  " + option + " not reported; skipped")
					continue
				}
				w := was.B()
				r := k.Post("/api/access/ssh-key/option", labkit.M{"option": option, "on": !w})
				k.Check(option+" turned "+onOff(!w), r.HTTPOK && r.J("on").Eq(!w), detail(r))
				b := k.Post("/api/access/ssh-key/option", labkit.M{"option": option, "on": w})
				k.Check(option+" put back "+onOff(w), b.HTTPOK && b.J("on").Eq(w), detail(b))
			}
			return nil
		})
	}

	// ---- put back (banner text and SSH keys go back through the routes above)
	now, _ := k.Snapshot(spec)
	if diffs := labkit.Differences(before, now); len(diffs) > 0 {
		k.Say("  differences before put-back: " + strings.Join(diffs, " | "))
		var oids []string
		for _, d := range diffs {
			o, _, _ := strings.Cut(d, ":")
			if _, had := before[o]; had && !strings.HasPrefix(o, accessBannerText) && !strings.HasPrefix(o, accessSSHKeys) && !strings.HasPrefix(o, accessSSHPrints) {
				oids = append(oids, o)
			}
		}
		if refused := k.PutBack(before, oids...); len(refused) > 0 {
			k.Say("  put-back refused: " + strings.Join(refused, "; "))
		}
	}
	after, _ := k.Snapshot(spec)
	final := labkit.Differences(before, after)
	k.Check("every value read as it did before", len(final) == 0, strings.Join(final, " | "))
	closing := "NOT RESTORED"
	if len(final) == 0 {
		closing = "RESTORED OK"
	}
	return k.Finish(closing, true, "")
}
