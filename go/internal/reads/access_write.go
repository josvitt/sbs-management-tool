package reads

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// switch-access.js: the writes of the Sign-in and certificates card,
// replacing the SSH host key included (the key read and trusted through
// internal/sshhost).

var (
	bannerClear    = V + ".133.3.0"
	quietEnd       = V + ".79.84.0"
	quietAclName   = V + ".79.81.0" // rlAAALoginFailedAttemptsQuietActiveAccessClassName
	certGen        = V + ".100.1.1"
	certExportText = V + ".100.2.1.4"
	certImport     = V + ".100.6.1"
	certSave       = V + ".100.3.0"
	certSaveFormat = V + ".100.4.0"
	certSave2      = V + ".100.9.0"
	httpsCertOID   = V + ".66.26.0"
	sshKeyAuthOID  = V + ".78.2.103.0"
	sshKeyAloneOID = V + ".78.2.107.0"
	// SSH User Authentication by Password, SSH and HTTPS Session Logging.
	sshPasswordOID  = V + ".78.2.108.0"
	sshLoggingOID   = V + ".78.2.109.0"
	httpsLoggingOID = V + ".66.33.0"
	httpsActiveCert = V + ".66.26.0" // rlEmWebHttpsActiveCertificateId
)

const (
	certFragment = 160
	keyFragment  = 160
	userMax      = 48
	bannerSect   = 160
	bannerSects  = 13
	bannerMax    = 2000
)

// jsLen is a string's .length: its UTF-16 code units.
func jsLen(s string) int { return len(utf16.Encode([]rune(s))) }

// own is Object.hasOwn(obj, key) for a plain object of names: the key as
// JavaScript turns it into a property name.
func own(names []string, key any) (string, bool) {
	k := String(key)
	for _, n := range names {
		if n == k {
			return k, true
		}
	}
	return k, false
}

func lat1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func numIs(v any, n int) bool { return v != nil && Number(v) == float64(n) }

// enabled is null, or the value is 1.
func enabled(v any) any {
	if v == nil {
		return nil
	}
	return Number(v) == 1
}

// ---- SSH keys ----

type keyFrag struct {
	id   int
	text string
}

// readKeyFragments is readKeyFragments: the fragment rows by user.
func (r *R) readKeyFragments() (map[string][]keyFrag, error) {
	base := sshKeysT + ".3"
	vbs, err := r.WalkRawNext(base, 600)
	if err != nil {
		return nil, err
	}
	out := map[string][]keyFrag{}
	for _, vb := range vbs {
		if vb.IsErr() || !strings.HasPrefix(vb.OID, base+".") {
			continue
		}
		user, rest := userIndex(Ints(vb.OID[len(base)+1:]))
		t := ""
		if b, ok := vb.Value.([]byte); ok {
			t = String(b)
		} else if vb.Value != nil {
			t = String(vb.Value)
		}
		out[user] = append(out[user], keyFrag{At(rest, 0), t})
	}
	for _, list := range out {
		sortKeyFrags(list)
	}
	return out, nil
}

func sortKeyFrags(list []keyFrag) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].id < list[j-1].id; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

var ctlOrSpace = regexp.MustCompile(`[\s\x00-\x1f\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`)

func checkKeyUser(name any) (string, error) {
	u := ""
	if name != nil {
		u = jsTrim(String(name))
	}
	if u == "" || jsLen(u) > userMax || ctlOrSpace.MatchString(u) {
		return "", Fail("Enter a user name of 1 to " + strconv.Itoa(userMax) + " characters, no spaces.")
	}
	return u, nil
}

var (
	keyTypes   = regexp.MustCompile(`^(ssh-rsa|ssh-dss|ecdsa-sha2-nistp256|ecdsa-sha2-nistp384|ecdsa-sha2-nistp521|ssh-ed25519)$`)
	keyLine    = regexp.MustCompile(`^(\S+) ([A-Za-z0-9+/]+={0,2})(?: .*)?$`)
	jsSpaces   = regexp.MustCompile(`[\s\x0b\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)
	privateKey = regexp.MustCompile(`PRIVATE KEY`)
)

// nodeBase64 is Buffer.from(s, 'base64') for base64 characters: padding
// optional, a lone last character dropped.
func nodeBase64(s string) []byte {
	s = strings.TrimRight(s, "=")
	if len(s)%4 == 1 {
		s = s[:len(s)-1]
	}
	b, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	return b
}

// ParsePublicKey is parsePublicKey: an OpenSSH public key line's type and base64.
func ParsePublicKey(str any) (string, string, error) {
	t := ""
	if str != nil {
		t = jsSpaces.ReplaceAllString(jsTrim(String(str)), " ")
	}
	if privateKey.MatchString(t) {
		return "", "", Fail("That is a private key. Paste the public key: the one line in the .pub file.")
	}
	m := keyLine.FindStringSubmatch(t)
	if m == nil || !keyTypes.MatchString(m[1]) {
		return "", "", Fail("Paste the public key: one line that starts with ssh-rsa or ssh-ed25519.")
	}
	blob := nodeBase64(m[2])
	n := -1
	if len(blob) >= 4 {
		n = int(uint32(blob[0])<<24 | uint32(blob[1])<<16 | uint32(blob[2])<<8 | uint32(blob[3]))
	}
	if n < 1 || len(blob) < 4+n || lat1(blob[4:4+n]) != m[1] {
		return "", "", Fail("The key looks cut off or changed: its contents do not match its type.")
	}
	return m[1], m[2], nil
}

func chunksOf(s string, size int) []string {
	out := []string{}
	for i := 0; i < len(s); i += size {
		out = append(out, s[i:min(len(s), i+size)])
	}
	return out
}

func (r *R) removeKeyFragments(user string) {
	all, err := r.readKeyFragments()
	if err != nil {
		return
	}
	for _, f := range all[user] {
		_ = r.SetVarbinds(I(sshKeysT+".4."+NameIndex(user)+"."+strconv.Itoa(f.id), RowDestroy))
	}
}

func findUser(keys L, user string) any {
	for _, k := range keys {
		if m, ok := k.(M); ok && m["user"] == user {
			return m
		}
	}
	return nil
}

// AddSshKey is addSshKey.
func (r *R) AddSshKey(name, keyText any) (M, error) {
	user, err := checkKeyUser(name)
	if err != nil {
		return nil, err
	}
	typ, b64, err := ParsePublicKey(keyText)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(typ, "ecdsa-") {
		return nil, Fail("An ECDSA key crashed the lab switch, so the app does not send them yet. Use an RSA or Ed25519 key.")
	}
	had, err := r.readSshKeys()
	if err != nil {
		return nil, err
	}
	if findUser(had, user) != nil {
		return nil, Fail(user + " already has a key. Delete it first.")
	}
	ix := NameIndex(user)
	var rows [][]SetVBAlias
	var all []SetVBAlias
	for i, t := range chunksOf(typ+" "+b64, keyFragment) {
		row := []SetVBAlias{OCT(sshKeysT+".3."+ix+"."+strconv.Itoa(i), []byte(t)), I(sshKeysT+".4."+ix+"."+strconv.Itoa(i), RowCreateAndGo)}
		rows = append(rows, row)
		all = append(all, row...)
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{all}}, {"a fragment per SET", rows}}, func() (bool, error) {
		keys, err := r.readSshKeys()
		if err != nil {
			return false, err
		}
		for _, k := range keys {
			m := k.(M)
			if m["user"] == user && (Truthy(m["fingerprint"]) || Truthy(m["bubble"])) {
				return true, nil
			}
		}
		return false, nil
	}, func() { r.removeKeyFragments(user) }, false)
	if err != nil {
		return nil, err
	}
	keys, err := r.readSshKeys()
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["user"], out["type"], out["key"] = user, typ, findUser(keys, user)
	return out, nil
}

// DeleteSshKey is deleteSshKey.
func (r *R) DeleteSshKey(name any) (M, error) {
	user, err := checkKeyUser(name)
	if err != nil {
		return nil, err
	}
	all, err := r.readKeyFragments()
	if err != nil {
		return nil, err
	}
	list := all[user]
	if len(list) == 0 {
		return nil, Fail(user + " has no key on the switch.")
	}
	ix := NameIndex(user)
	var destroy []SetVBAlias
	var each [][]SetVBAlias
	for _, f := range list {
		vb := I(sshKeysT+".4."+ix+"."+strconv.Itoa(f.id), RowDestroy)
		destroy = append(destroy, vb)
		each = append(each, []SetVBAlias{vb})
	}
	t, err := r.TryForms([]Form{{"every fragment in one PDU", [][]SetVBAlias{destroy}}, {"a fragment per SET", each}}, func() (bool, error) {
		keys, err := r.readSshKeys()
		if err != nil {
			return false, err
		}
		return findUser(keys, user) == nil, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["user"] = user
	return out, nil
}

// SetSshKeyOption is setSshKeyOption.
func (r *R) SetSshKeyOption(option any, on bool) (M, error) {
	k, ok := own([]string{"keyAuth", "keyAlone", "passwordAuth", "sshLogging", "httpsLogging"}, option)
	if !ok {
		return nil, Fail("option must be one of keyAuth, keyAlone, passwordAuth, sshLogging, httpsLogging.")
	}
	oid := map[string]string{"keyAuth": sshKeyAuthOID, "keyAlone": sshKeyAloneOID, "passwordAuth": sshPasswordOID,
		"sshLogging": sshLoggingOID, "httpsLogging": httpsLoggingOID}[k]
	if err := r.SetVarbinds(I(oid, map[bool]int{true: 1, false: 2}[on])); err != nil {
		return nil, err
	}
	back, err := r.GetScalars([]KV{{"v", oid}}, 0)
	if err != nil {
		return nil, err
	}
	now := enabled(back["v"])
	if !jsSame(now, on) {
		return nil, Fail("The switch took the change but it reads back as " + onOff(Truthy(now)) + ".")
	}
	return M{"option": option, "on": on}, nil
}

// SetHttpsCertificate is SSL Server Authentication Settings' active
// certificate number: which certificate (1 or 2) the web server uses.
func (r *R) SetHttpsCertificate(id any) (M, error) {
	n, ok := whole(id)
	if !ok || n < 1 || n > 2 {
		return nil, Fail("The certificate must be 1 or 2.")
	}
	// The switch takes the new number some seconds after the SET answers
	// (.253, 15 Dec 2026), so the read-back waits for it.
	t, err := r.TryForms([]Form{{"active certificate", [][]SetVBAlias{{I(httpsActiveCert, int(n))}}}}, func() (bool, error) {
		for i := 0; ; i++ {
			if IntIs(r.Int(httpsActiveCert), n) {
				return true, nil
			}
			if i == 15 {
				return false, nil
			}
			time.Sleep(2 * time.Second)
		}
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["certificate"] = n
	return out, nil
}

// ---- Banners ----

var bannerTypes = map[string]int{"motd": 1, "login": 2, "exec": 3}
var wayTypes = map[string]int{"ssh": 1, "telnet": 2, "console": 3}

func checkBanner(name any) (int, error) {
	k, ok := own([]string{"motd", "login", "exec"}, name)
	if !ok {
		return 0, Fail("banner must be one of motd, login, exec.")
	}
	return bannerTypes[k], nil
}

var crlf = regexp.MustCompile(`\r\n?`)

// BannerSections is bannerSections.
func BannerSections(str any) ([]string, error) {
	t := ""
	if str != nil {
		t = String(str)
	}
	t = strings.ReplaceAll(crlf.ReplaceAllString(t, "\n"), "\n", "\r\n")
	tooLong := Fail("A banner must be at most " + strconv.Itoa(bannerMax) + " characters.")
	if len(t) > bannerMax {
		return nil, tooLong
	}
	out := []string{}
	cur := ""
	for _, ch := range t {
		if len(cur)+utf8.RuneLen(ch) > bannerSect {
			out = append(out, cur)
			cur = ""
		}
		cur += string(ch)
	}
	if cur != "" {
		out = append(out, cur)
	}
	if len(out) > bannerSects {
		return nil, tooLong
	}
	return out, nil
}

var trailingSpace = regexp.MustCompile(`[\s\x0b\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+$`)

func sameText(a, b string) bool {
	n := func(s string) string { return trailingSpace.ReplaceAllString(crlf.ReplaceAllString(s, "\n"), "") }
	return n(a) == n(b)
}

// SetBannerText is setBannerText.
func (r *R) SetBannerText(name, str any) (M, error) {
	typ, err := checkBanner(name)
	if err != nil {
		return nil, err
	}
	sections, err := BannerSections(str)
	if err != nil {
		return nil, err
	}
	joined := strings.Join(sections, "")
	key := String(name)
	readsBack := func() (bool, error) {
		b, _ := r.readBanners()[key].(M)
		return sameText(String(Or(b["text"], "")), joined), nil
	}
	clear := I(bannerClear, typ)
	if err := r.SetVarbinds(clear); err != nil {
		return nil, err
	}
	if len(sections) == 0 {
		if ok, _ := readsBack(); !ok {
			return nil, Fail("The banner still reads back after clearing it.")
		}
		return M{"banner": name, "chars": 0, "via": "clear"}, nil
	}
	vb := func(n int, t string) SetVBAlias {
		return OCT(bannerText_+".3."+strconv.Itoa(typ)+"."+strconv.Itoa(n), []byte(t))
	}
	var one []SetVBAlias
	var each [][]SetVBAlias
	for i, t := range sections {
		one = append(one, vb(i+1, t))
		each = append(each, []SetVBAlias{vb(i+1, t)})
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{one}}, {"a section per SET", each}}, readsBack, r.UndoPDU(clear), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["banner"], out["chars"] = name, jsLen(joined)
	return out, nil
}

// SetBannerShown is setBannerShown.
func (r *R) SetBannerShown(name, way any, on bool) (M, error) {
	typ, err := checkBanner(name)
	if err != nil {
		return nil, err
	}
	w, ok := own([]string{"ssh", "telnet", "console"}, way)
	if !ok {
		return nil, Fail("way must be one of ssh, telnet, console.")
	}
	if err := r.SetVarbinds(I(bannerShow+"."+strconv.Itoa(wayTypes[w])+"."+strconv.Itoa(typ), map[bool]int{true: 1, false: 2}[on])); err != nil {
		return nil, err
	}
	return M{"banner": name, "way": way, "on": on}, nil
}

// ---- Sign-in lockout ----

// SetLockout is setLockout: p has on, attempts, withinSec and blockSec, and
// optionally accessList, the management access profile that still lets
// people in while the quiet period blocks (the GUI's Quiet Period Access
// Profile).
func (r *R) SetLockout(p M) (M, error) {
	col := func(c, v int) SetVBAlias { return I(quietT+"."+strconv.Itoa(c)+".1", v) }
	now := func() (M, error) {
		x, err := r.readLockout(M{})
		if err != nil {
			return nil, err
		}
		return x.(M), nil
	}
	if !Truthy(p["on"]) {
		t, err := r.TryForms([]Form{
			{"all off in one PDU", [][]SetVBAlias{{col(7, 2), col(2, 0), col(3, 0), col(4, 0)}}},
			{"values, then the switch", [][]SetVBAlias{{col(2, 0), col(3, 0), col(4, 0)}, {col(7, 2)}}},
			{"the switch only", [][]SetVBAlias{{col(7, 2)}}},
		}, func() (bool, error) {
			x, err := now()
			if err != nil {
				return false, err
			}
			return x["on"] == false, nil
		}, nil, false)
		if err != nil {
			return nil, err
		}
		out := t.M()
		out["on"] = false
		return out, nil
	}
	attempts, err := wholeIn(p["attempts"], 1, 100, "Failed sign-ins")
	if err != nil {
		return nil, err
	}
	withinSec, err := wholeIn(p["withinSec"], 1, 3600, "The window")
	if err != nil {
		return nil, err
	}
	blockSec, err := wholeIn(p["blockSec"], 1, 65535, "The block")
	if err != nil {
		return nil, err
	}
	list, setList := "", false
	if v, ok := p["accessList"]; ok && v != nil {
		list, setList = strings.TrimSpace(Text(v)), true
		if list == "" || len(list) > 32 {
			return nil, Fail("The access profile must be a name of 1 to 32 characters.")
		}
	}
	if setList {
		if err := r.SetVarbinds(OCT(quietAclName, list)); err != nil {
			return nil, err
		}
	}
	values := []SetVBAlias{col(2, withinSec), col(3, attempts), col(4, blockSec)}
	t, err := r.TryForms([]Form{
		{"one PDU", [][]SetVBAlias{append(append([]SetVBAlias{}, values...), col(7, 1))}},
		{"values, then the switch", [][]SetVBAlias{values, {col(7, 1)}}},
	}, func() (bool, error) {
		x, err := now()
		if err != nil {
			return false, err
		}
		return x["on"] == true && numIs(x["attempts"], attempts) && numIs(x["withinSec"], withinSec) && numIs(x["blockSec"], blockSec) &&
			(!setList || r.quietListIs(list)), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["on"], out["attempts"], out["withinSec"], out["blockSec"] = true, attempts, withinSec, blockSec
	if setList {
		out["accessList"] = list
	}
	return out, nil
}

// quietListIs reads back the quiet period's access profile.
func (r *R) quietListIs(list string) bool {
	s, err := r.GetScalars([]KV{{"quietAcl", quietAclName}}, 0)
	return err == nil && Text(s["quietAcl"]) == list
}

// EndBlock is endBlock.
func (r *R) EndBlock() (M, error) {
	if err := r.SetVarbinds(I(quietEnd, 1)); err != nil {
		return nil, err
	}
	s, err := r.GetScalars([]KV{{"quietMode", V + ".79.82.0"}}, 0)
	if err != nil {
		return nil, err
	}
	return M{"blocking": eqOrNil(s["quietMode"], 1)}, nil
}

// ---- Sign-in settings ----

type signInSpec struct {
	oid     string
	gauge   bool
	lo, hi  int
	refused bool
	words   string
}

var signInKeys = []string{"consoleIdleSec", "sshIdleSec", "telnetIdleSec", "webIdleSec", "webHttpsIdleSec", "webMaxSec", "webHttpsMaxSec", "passwordDays", "delaySec", "passwordHistory"}
var signInSpecs = map[string]signInSpec{
	"consoleIdleSec":  {V + ".74.2.0", true, 60, 3932159, false, "The console idle time"},
	"sshIdleSec":      {V + ".74.6.0", true, 60, 3932159, false, "The SSH idle time"},
	"telnetIdleSec":   {V + ".74.7.0", true, 60, 3932159, false, "The Telnet idle time"},
	"webIdleSec":      {V + ".66.7.0", false, 60, 3932159, false, "The web idle time"},
	"webHttpsIdleSec": {V + ".66.29.0", false, 60, 3932159, false, "The HTTPS idle time"},
	"webMaxSec":       {V + ".66.31.0", false, 300, 604800, true, "The web session limit"},
	"webHttpsMaxSec":  {V + ".66.32.0", false, 300, 604800, true, "The HTTPS session limit"},
	"passwordDays":    {V + ".79.67.0", false, 1, 365, false, "Password expiry"},
	"delaySec":        {V + ".79.79.0", false, 1, 10, false, "The sign-in delay"},
	// rlAAAPasswordHistory: how many earlier passwords a new one may not repeat.
	"passwordHistory": {V + ".79.75.0", false, 1, 24, false, "Password history"},
}

// SetSignInSetting is setSignInSetting.
func (r *R) SetSignInSetting(key, value any) (M, error) {
	k, ok := own(signInKeys, key)
	if !ok {
		return nil, Fail("setting must be one of " + strings.Join(signInKeys, ", ") + ".")
	}
	spec := signInSpecs[k]
	if spec.refused {
		return nil, Fail(spec.words + " is shown only: the switch refuses every value the app tried.")
	}
	n := Number(value)
	if !isWhole(n) || (n != 0 && (n < float64(spec.lo) || n > float64(spec.hi))) {
		return nil, Fail(spec.words + " is 0 (off) or " + strconv.Itoa(spec.lo) + " to " + strconv.Itoa(spec.hi) + ".")
	}
	vb := I(spec.oid, int(n))
	if spec.gauge {
		vb = G(spec.oid, int(n))
	}
	t, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{{vb}}}}, func() (bool, error) {
		s, err := r.readSignInSettings()
		if err != nil {
			return false, err
		}
		return numIs(s.(M)[k], int(n)), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["setting"], out["value"] = key, int(n)
	return out, nil
}

// ---- HTTPS certificates ----

var certFields = []struct {
	key       string
	c, lo, hi int
}{{"country", 3, 2, 2}, {"state", 4, 1, 64}, {"locality", 5, 1, 64}, {"organization", 6, 1, 64}, {"unit", 7, 1, 64}, {"commonName", 8, 1, 64}}

func genI(c, v int) SetVBAlias        { return I(certGen+"."+strconv.Itoa(c)+".1", v) }
func genS(c int, v string) SetVBAlias { return OCT(certGen+"."+strconv.Itoa(c)+".1", []byte(v)) }

func subjectFields(o M) ([]SetVBAlias, error) {
	out := []SetVBAlias{}
	for _, f := range certFields {
		v := ""
		if o[f.key] != nil {
			v = jsTrim(String(o[f.key]))
		}
		if v == "" {
			continue
		}
		if n := jsLen(v); n < f.lo || n > f.hi {
			if f.key == "country" {
				return nil, Fail("The country is two letters, such as US.")
			}
			return nil, Fail("Each name field is at most 64 characters.")
		}
		if f.key == "country" {
			v = strings.ToUpper(v)
		}
		out = append(out, genS(f.c, v))
	}
	return out, nil
}

func needCommonName(o M) error {
	if !Truthy(o["commonName"]) || jsTrim(String(o["commonName"])) == "" {
		return Fail("Enter a common name: the switch’s address or host name.")
	}
	return nil
}

func (r *R) refuseInUse(id int, o M) error {
	s, err := r.GetScalars([]KV{{"httpsCert", httpsCertOID}}, 0)
	if err != nil {
		return err
	}
	if Number(s["httpsCert"]) == float64(id) && !Truthy(o["inUse"]) {
		return Fail("Certificate " + strconv.Itoa(id) + " is the one HTTPS uses. Confirm to replace it.")
	}
	return nil
}

func certOf(list L, id int) M {
	for _, c := range list {
		if m, ok := c.(M); ok && m["id"] == id {
			return m
		}
	}
	return nil
}

// GenerateCertificate is generateCertificate.
func (r *R) GenerateCertificate(o M) (M, error) {
	id, err := wholeIn(o["id"], 1, 2, "The certificate")
	if err != nil {
		return nil, err
	}
	days, err := wholeIn(o["days"], 30, 3650, "Days valid")
	if err != nil {
		return nil, err
	}
	keyBits := Number(o["keyBits"])
	if keyBits != 2048 && keyBits != 3072 {
		return nil, Fail("The key must be 2048 or 3072 bits.")
	}
	if err := needCommonName(o); err != nil {
		return nil, err
	}
	if err := r.refuseInUse(id, o); err != nil {
		return nil, err
	}
	before := certOf(r.readCertificates(), id)
	subject, err := subjectFields(o)
	if err != nil {
		return nil, err
	}
	fields := append([]SetVBAlias{genI(2, id), genI(9, days), genI(10, int(keyBits))}, subject...)
	action := genI(12, 1)
	t, err := r.TryForms([]Form{
		{"one PDU", [][]SetVBAlias{append(append([]SetVBAlias{}, fields...), action)}},
		{"fields, then the action", [][]SetVBAlias{fields, {action}}},
	}, func() (bool, error) {
		now := certOf(r.readCertificates(), id)
		return now != nil && (before == nil || now["serial"] != before["serial"]), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	var now any
	if c := certOf(r.readCertificates(), id); c != nil {
		now = c
	}
	out["id"], out["certificate"] = id, now
	return out, nil
}

// readCertificatePem is readCertificatePem: a slot's request (1) or
// certificate (2) PEM from its fragments, or "" when there is none.
func (r *R) readCertificatePem(id, t int) (string, bool, error) {
	var parts []string
	for f := 0; f < 40; f++ {
		vbs, err := r.GetChunk([]string{certExportText + "." + strconv.Itoa(id) + "." + strconv.Itoa(t) + "." + strconv.Itoa(f)})
		if err != nil {
			return "", false, err
		}
		if len(vbs) == 0 || vbs[0].IsErr() || vbs[0].Value == nil {
			break
		}
		if b, ok := vbs[0].Value.([]byte); ok {
			parts = append(parts, lat1(b))
		} else {
			parts = append(parts, String(vbs[0].Value))
		}
	}
	if len(parts) == 0 {
		return "", false, nil
	}
	return strings.Join(parts, ""), true, nil
}

var (
	certBlock = regexp.MustCompile(`-----BEGIN CERTIFICATE-----([A-Za-z0-9+/=\s\x0b\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+?)-----END CERTIFICATE-----`)
	allSpace  = regexp.MustCompile(`[\s\x0b\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)
)

// certificatePem is certificatePem: one certificate from pasted text,
// rewrapped at 64 characters. The reason a certificate cannot be read is
// Go's words, not OpenSSL's.
func certificatePem(textIn any) (string, *x509.Certificate, error) {
	s := ""
	if Truthy(textIn) {
		s = String(textIn)
	}
	m := certBlock.FindStringSubmatch(s)
	if m == nil {
		return "", nil, Fail("Paste the certificate in PEM form: the text from -----BEGIN CERTIFICATE----- to -----END CERTIFICATE-----.")
	}
	b64 := allSpace.ReplaceAllString(m[1], "")
	if b64 == "" {
		return "", nil, Fail("Cannot read properties of null (reading 'join')")
	}
	p := "-----BEGIN CERTIFICATE-----\n" + strings.Join(chunksOf(b64, 64), "\n") + "\n-----END CERTIFICATE-----\n"
	c, err := parsePem(p)
	if err != nil {
		return "", nil, Fail("That is not a certificate the app can read (" + err.Error() + ").")
	}
	return p, c, nil
}

func parsePem(s string) (*x509.Certificate, error) {
	b, _ := pem.Decode([]byte(s))
	if b == nil {
		return nil, Fail("no PEM block")
	}
	return x509.ParseCertificate(b.Bytes)
}

func samePem(a, b string) bool {
	return a != "" && b != "" && allSpace.ReplaceAllString(a, "") == allSpace.ReplaceAllString(b, "")
}

// MakeCertificateRequest is makeCertificateRequest.
func (r *R) MakeCertificateRequest(o M) (M, error) {
	id, err := wholeIn(o["id"], 1, 2, "The certificate")
	if err != nil {
		return nil, err
	}
	if err := needCommonName(o); err != nil {
		return nil, err
	}
	subject, err := subjectFields(o)
	if err != nil {
		return nil, err
	}
	fields := append([]SetVBAlias{genI(2, id)}, subject...)
	action := genI(12, 4)
	before, _, err := r.readCertificatePem(id, 1)
	if err != nil {
		return nil, err
	}
	t, err := r.TryForms([]Form{
		{"one PDU", [][]SetVBAlias{append(append([]SetVBAlias{}, fields...), action)}},
		{"fields, then the action", [][]SetVBAlias{fields, {action}}},
	}, func() (bool, error) {
		now, ok, err := r.readCertificatePem(id, 1)
		if err != nil {
			return false, err
		}
		return ok && now != before, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	req, ok, err := r.readCertificatePem(id, 1)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["id"], out["request"] = id, nil
	if ok {
		out["request"] = req
	}
	return out, nil
}

func (r *R) importRows(id int) []int {
	rows, err := r.WalkColumns(certImport, []int{5})
	if err != nil {
		return nil
	}
	var out []int
	for _, w := range rows {
		if At(w.Index, 0) == id && At(w.Index, 1) == 1 {
			out = append(out, At(w.Index, 2))
		}
	}
	return out
}

func (r *R) clearImportRows(id int) error {
	frags := r.importRows(id)
	if len(frags) == 0 {
		return nil
	}
	var vbs []SetVBAlias
	for _, f := range frags {
		vbs = append(vbs, I(certImport+".5."+strconv.Itoa(id)+".1."+strconv.Itoa(f), RowDestroy))
	}
	return r.SetVarbinds(vbs...)
}

// ImportCertificate is importCertificate.
func (r *R) ImportCertificate(o M) (M, error) {
	id, err := wholeIn(o["id"], 1, 2, "The certificate")
	if err != nil {
		return nil, err
	}
	p, c, err := certificatePem(o["certificate"])
	if err != nil {
		return nil, err
	}
	if err := r.refuseInUse(id, o); err != nil {
		return nil, err
	}
	current, has, err := r.readCertificatePem(id, 2)
	if err != nil {
		return nil, err
	}
	if has {
		if cur, err := parsePem(current); err == nil && !bytes.Equal(cur.RawSubjectPublicKeyInfo, c.RawSubjectPublicKeyInfo) {
			n := strconv.Itoa(id)
			return nil, Fail("This certificate is for a different key than certificate " + n + " holds. Make the signing request on certificate " + n + " and have that signed.")
		}
	}
	if samePem(current, p) {
		return nil, Fail("Certificate " + strconv.Itoa(id) + " is already this one. Nothing to change.")
	}
	if err := r.clearImportRows(id); err != nil {
		return nil, err
	}
	var rows [][]SetVBAlias
	for f, t := range chunksOf(p, certFragment) {
		ix := strconv.Itoa(id) + ".1." + strconv.Itoa(f)
		rows = append(rows, []SetVBAlias{OCT(certImport+".4."+ix, latin1Of(t)), I(certImport+".5."+ix, RowCreateAndGo)})
	}
	ownSave, other, ownName, otherName := certSave, certSave2, "Save", "Save2"
	if id == 2 {
		ownSave, other, ownName, otherName = certSave2, certSave, "Save2", "Save"
	}
	steps := func(save string) [][]SetVBAlias {
		return append(append([][]SetVBAlias{}, rows...), []SetVBAlias{I(certSaveFormat, 1)}, []SetVBAlias{I(save, id)})
	}
	t, err := r.TryForms([]Form{
		{"a fragment per SET, then format and " + ownName, steps(ownSave)},
		{"a fragment per SET, then format and " + otherName, steps(other)},
	}, func() (bool, error) {
		for i := 0; i < 5; i++ {
			now, _, err := r.readCertificatePem(id, 2)
			if err != nil {
				return false, err
			}
			if samePem(now, p) {
				return true, nil
			}
			if i > 0 {
				time.Sleep(time.Second)
			}
		}
		return false, nil
	}, func() { _ = r.clearImportRows(id) }, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	var now any
	if c := certOf(r.readCertificates(), id); c != nil {
		now = c
	}
	out["id"], out["certificate"] = id, now
	return out, nil
}

// ---- SSH server algorithms ----

var appSshAlgorithms = map[string][]string{
	"kex": {"curve25519-sha256", "curve25519-sha256@libssh.org", "ecdh-sha2-nistp256", "ecdh-sha2-nistp384", "ecdh-sha2-nistp521",
		"diffie-hellman-group-exchange-sha256", "diffie-hellman-group14-sha256", "diffie-hellman-group16-sha512",
		"diffie-hellman-group14-sha1", "diffie-hellman-group-exchange-sha1", "diffie-hellman-group1-sha1"},
	"enc": {"aes128-gcm@openssh.com", "aes256-gcm@openssh.com", "chacha20-poly1305@openssh.com", "aes128-ctr", "aes192-ctr", "aes256-ctr",
		"aes128-cbc", "aes192-cbc", "aes256-cbc", "3des-cbc"},
	"hostkey": {"ssh-ed25519", "ecdsa-sha2-nistp256", "rsa-sha2-512", "rsa-sha2-256", "ssh-rsa", "ssh-dss"},
	"mac":     {"hmac-sha2-256-etm@openssh.com", "hmac-sha2-512-etm@openssh.com", "hmac-sha2-256", "hmac-sha2-512", "hmac-sha1", "hmac-md5"},
}

// SetSshAlgorithms is setSshAlgorithms.
func (r *R) SetSshAlgorithms(kind, list any) (M, error) {
	for _, a := range sshAlgorithms {
		if a.kind == jsOrEmpty(kind) {
			for _, kv := range accessScalars {
				if kv.Name == a.scalar {
					return r.setSshAlgorithmsAt(kind, list, kv.OID, true)
				}
			}
		}
	}
	return nil, Fail("kind must be one of mac, enc, kex, hostkey.")
}

// setSshAlgorithmsAt writes one kind of SSH algorithm list to oid (the SSH
// server's or the SSH client's). For the server, at least one must be one
// the app itself speaks, so it can still sign in.
func (r *R) setSshAlgorithmsAt(kind, list any, oid string, appMustSpeak bool) (M, error) {
	k, ok := own([]string{"mac", "enc", "kex", "hostkey"}, kind)
	if !ok {
		return nil, Fail("kind must be one of mac, enc, kex, hostkey.")
	}
	var def struct {
		kind, scalar string
		names        map[int]string
	}
	for _, a := range sshAlgorithms {
		if a.kind == k {
			def = a
		}
	}
	codesInOrder := []int{}
	for c := range def.names {
		codesInOrder = append(codesInOrder, c)
	}
	sortInts(codesInOrder)
	l, isList := list.([]any)
	if !isList || len(l) == 0 {
		return nil, Fail("Keep at least one algorithm of each kind.")
	}
	codes := []byte{}
	seen := map[int]bool{}
	dup := false
	for _, n := range l {
		code := 0
		for _, c := range codesInOrder {
			if s, ok := n.(string); ok && def.names[c] == s {
				code = c
				break
			}
		}
		if code == 0 {
			return nil, Fail("Unknown SSH algorithm: " + String(n) + ".")
		}
		if seen[code] {
			dup = true
		}
		seen[code] = true
		codes = append(codes, byte(code))
	}
	if dup {
		return nil, Fail("Each algorithm can be listed once.")
	}
	speaks := func(n string) bool { return indexOf(appSshAlgorithms[k], n) >= 0 }
	any_ := false
	for _, n := range l {
		if speaks(n.(string)) {
			any_ = true
		}
	}
	if !any_ && appMustSpeak {
		var can []string
		for _, c := range codesInOrder {
			if speaks(def.names[c]) {
				can = append(can, def.names[c])
			}
		}
		return nil, Fail("Keep at least one the app can use too: " + strings.Join(can, ", ") + ".")
	}
	t, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{{OCT(oid, codes)}}}}, func() (bool, error) {
		s, err := r.GetScalars([]KV{{"v", oid}}, 0)
		if err != nil {
			return false, err
		}
		b, ok := s["v"].([]byte)
		return ok && bytes.Equal(b, codes), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["kind"], out["algorithms"] = kind, list
	return out, nil
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// ---- the SSH host key ----

var (
	sshRegenerate = V + ".78.2.104.0"
	sshDeleteSelf = V + ".78.2.106.0"
)

// HostKeys is what replaceSshHostKey uses beyond the switch: the key it
// presents over SSH and the keys the app trusts;
// EveryMs and ForMs are its wait for the new key.
type HostKeys struct {
	Presented  func(host string, port int) (string, error)
	Remembered func(host string, port int) string
	Trust      func(host string, port int, fp string) error
	Sleep      func(time.Duration)
	EveryMs    int
	ForMs      int
}

// ReplaceSshHostKey is replaceSshHostKey: a new RSA host key ('new') or the
// switch's own ('default'), one SET never retried or undone; then the key
// the switch presents, read until it changes, is trusted.
func (r *R) ReplaceSshHostKey(action, hostIn any, k HostKeys) (M, error) {
	if action != "new" && action != "default" {
		return nil, Fail("action must be new or default.")
	}
	host := jsTrim(strOr(hostIn))
	if host == "" {
		return nil, Fail("Enter the switch address.")
	}
	s, err := r.GetScalars([]KV{{"on", V + ".78.2.102.0"}, {"port", V + ".78.2.101.0"}, {"defaults", V + ".78.2.105.0"}}, 0)
	if err != nil {
		return nil, err
	}
	if enabled(s["on"]) != true {
		return nil, Fail("Turn SSH on first: the app checks the new key over SSH.")
	}
	port := 22
	if p, ok := Num(s["port"]).(float64); ok && p != 0 {
		port = int(p)
	}
	if f, ok := Num(s["defaults"]).(float64); ok && action == "default" && (f == 1 || f == 3 || f == 99) {
		return nil, Fail("Nothing to change: the RSA host key is already the switch's own.")
	}
	before, err := k.Presented(host, port)
	if err != nil {
		return nil, err
	}
	if stored := k.Remembered(host, port); stored != "" && stored != before {
		return nil, Fail("The switch already presents a different key from the one the app trusts (" + before + ", trusted " + stored + "). Review it first.")
	}
	oid := sshRegenerate
	if action == "default" {
		oid = sshDeleteSelf
	}
	if err := r.SetVarbinds(I(oid, 1)); err != nil {
		return nil, err
	}
	after := before
	until := time.Now().Add(time.Duration(k.ForMs) * time.Millisecond)
	for after == before && time.Now().Before(until) {
		k.Sleep(time.Duration(k.EveryMs) * time.Millisecond)
		if fp, err := k.Presented(host, port); err == nil {
			after = fp
		}
	}
	if after == before {
		return nil, Fail("The switch took the change but still presented the old key after " + strconv.Itoa(int(math.Round(float64(k.ForMs)/1000))) + " seconds.")
	}
	if err := k.Trust(host, port, after); err != nil {
		return nil, err
	}
	var def any
	if d, err := r.GetScalars([]KV{{"d", V + ".78.2.105.0"}}, 0); err == nil && d["d"] != nil {
		def = NamedOrNil(sshKeyAlgorithm, d["d"])
		if def == nil {
			def = NumStr(Number(d["d"]))
		}
	}
	return M{"action": action, "before": before, "after": after, "trusted": true, "defaultKeys": def}, nil
}

// ReplaceSshDsaKey is the DSA host key's Generate ('new', rlSshServerRegenerateHostKey
// = dsa) and Delete ('default', rlSshServerDeleteSelfKey = dsa, after which the
// switch makes one of its own): one SET never retried or undone; then the
// key's MD5 fingerprint is read until it changes, which decides. The app's
// own terminal never uses the DSA key, so nothing is trusted here.
func (r *R) ReplaceSshDsaKey(action any, sleep func(time.Duration), everyMs, forMs int) (M, error) {
	if action != "new" && action != "default" {
		return nil, Fail("action must be new or default.")
	}
	fp := func() string {
		v, err := r.GetScalars([]KV{{"fp", sshHostFpT + ".3.2.0"}}, 0)
		if err != nil || v["fp"] == nil {
			return ""
		}
		return jsTrim(Text(v["fp"]))
	}
	s, err := r.GetScalars([]KV{{"defaults", V + ".78.2.105.0"}}, 0)
	if err != nil {
		return nil, err
	}
	before := fp()
	if before == "" {
		return nil, Fail("The switch has no DSA host key to replace.")
	}
	if f, ok := Num(s["defaults"]).(float64); ok && action == "default" && hostKeyOwn[int(f)]["DSA"] {
		return nil, Fail("Nothing to change: the DSA host key is already the switch's own.")
	}
	oid := sshRegenerate
	if action == "default" {
		oid = sshDeleteSelf
	}
	if err := r.SetVarbinds(I(oid, 2)); err != nil {
		return nil, err
	}
	after := fp()
	until := time.Now().Add(time.Duration(forMs) * time.Millisecond)
	for (after == before || after == "") && time.Now().Before(until) {
		sleep(time.Duration(everyMs) * time.Millisecond)
		after = fp()
	}
	if after == before || after == "" {
		return nil, Fail("The switch took the change but still lists the old DSA key after " + strconv.Itoa(int(math.Round(float64(forMs)/1000))) + " seconds.")
	}
	return M{"action": action, "before": before, "after": after}, nil
}
