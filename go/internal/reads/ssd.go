package reads

import (
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The Secure Sensitive Data Management pages (CISCOSB-secsd.mib). The switch
// shows them only to a connection its own SSD rules let read plaintext: with
// the rules a switch comes with, SNMPv3 with privacy. Otherwise every read
// answers "no such instance". docs/SWITCH-NOTES.md, "SSD over SNMP", says
// what was proven.
//
// Rules, .1.1, INDEX { user type, user name, channel }: .4 default read
// mode, .5 read permission, .6 one of the switch's own (1), .7 owner (1 as
// it came, 2 changed or added), .8 RowStatus. Left alone: .5.0, the local
// passphrase, and .3.0, this session's read mode (refused over SNMP).

const (
	ssdRules     = secSd + ".1.1"
	ssdPassOID   = secSd + ".6.0"
	ssdFileCheck = secSd + ".7.0"

	ssdSecureXML   = 1 // SNMPv3 with privacy
	ssdInsecureXML = 4 // SNMPv1, v2c, and v3 without privacy
	ssdPlaintext   = 3
)

// ssdDefaults are the keys of the switch's own six rules.
var ssdDefaults = []string{"3.0.1", "3.0.2", "3.0.3", "4.0.2", "4.0.3", "4.0.4"}

var (
	ssdPassWords    = map[int]string{1: "restricted", 2: "unrestricted"}
	ssdUserCodes    = map[string]int{"user": 1, "default": 2, "level15": 3, "all": 4}
	ssdChannelCodes = map[string]int{"secure": 2, "insecure": 3, "secure-xml-snmp": 1, "insecure-xml-snmp": 4}
	ssdPermitCodes  = map[string]int{"exclude": 1, "encrypted": 2, "plaintext": 3, "both": 4}
	ssdReadCodes    = map[string]int{"exclude": 1, "encrypted": 2, "plaintext": 3}
)

func ssdCode(m map[string]int, n int) any {
	for k, v := range m {
		if v == n {
			return k
		}
	}
	return nil
}

// ssdRuleOf is a rule row as the page shows it.
func ssdRuleOf(w Row) M {
	if len(w.Index) < 3 {
		return nil
	}
	name, at, ok := lenString(w.Index, 1)
	if !ok || at != len(w.Index)-1 {
		return nil
	}
	isDefault := Number(w.Cols[6]) == 1
	return M{"key": w.Key, "userType": ssdCode(ssdUserCodes, w.Index[0]), "name": name,
		"channel":    ssdCode(ssdChannelCodes, w.Index[at]),
		"permission": ssdCode(ssdPermitCodes, int(Number(w.Cols[5]))), "readMode": ssdCode(ssdReadCodes, int(Number(w.Cols[4]))),
		"isDefault": isDefault, "changed": isDefault && Number(w.Cols[7]) == 2}
}

var ssdCols = []int{4, 5, 6, 7}

// ssdKeys lists the rules. GETBULK passes over this table as if it were empty
// (.253, over SNMPv2c with a rule open and over SNMPv3), so its first column
// is walked with GETNEXT, a rule a request.
func (r *R) ssdKeys() (keys []string, err error) {
	for at := ssdRules; len(keys) < 200; {
		vbs, err := r.S.GetNext([]string{at})
		if err != nil {
			return keys, err
		}
		if len(vbs) == 0 || vbs[0].IsError() {
			return keys, nil
		}
		key, ok := strings.CutPrefix(vbs[0].OID, ssdRules+".1.")
		if !ok || snmpx.OIDCompare(vbs[0].OID, at) <= 0 {
			return keys, nil
		}
		keys, at = append(keys, key), vbs[0].OID
	}
	return keys, nil
}

// readSsd is the pages' reader. partial says the switch let its settings be
// read but not its rules listed: the six it comes with are then asked for by
// name.
func (r *R) readSsd() M {
	s, _ := r.GetScalars([]KV{{"pass", ssdPassOID}, {"integrity", ssdFileCheck}}, 0)
	open, partial := s["pass"] != nil || s["integrity"] != nil, false
	var rows []Row
	if open {
		keys, err := r.ssdKeys()
		if partial = err != nil || len(keys) == 0; len(keys) == 0 {
			keys = ssdDefaults
		}
		if rows, err = r.GetRows(ssdRules, ssdCols, keys); err != nil {
			partial = true
		}
	}
	rules := L{}
	for _, w := range rows {
		if m := ssdRuleOf(w); m != nil {
			rules = append(rules, m)
		}
	}
	out := M{"shared": open, "rules": rules}
	if open {
		out["passphraseControl"] = NamedOrNil(ssdPassWords, s["pass"])
		out["integrity"], out["partial"] = Truth(s["integrity"]), partial
	}
	return out
}

const ssdShut = "The switch keeps its SSD settings from this connection: it needs SNMPv3 with authentication and privacy."

// ssdOpen says whether the switch lets this connection read the settings.
func (r *R) ssdOpen() bool { return r.Int(ssdPassOID) != nil }

// SetSsdPassphraseControl is Configuration File Passphrase Control: whether
// a configuration file carries the passphrase another switch needs to read
// its secrets (unrestricted) or not (restricted).
func (r *R) SetSsdPassphraseControl(b map[string]any) (M, error) {
	want := 0
	for n, w := range ssdPassWords {
		if String(b["control"]) == w {
			want = n
		}
	}
	if want == 0 {
		return nil, Fail("The passphrase control must be restricted or unrestricted.")
	}
	if !r.ssdOpen() {
		return nil, Fail(ssdShut)
	}
	out, err := r.setScalars([]scalarSet{{"Configuration File Passphrase Control", ssdPassOID, want}})
	if err != nil {
		return nil, err
	}
	out["control"] = ssdPassWords[want]
	return out, nil
}

// ssdWays checks a permission and read mode against the channel, as the
// switch's page offers them.
func ssdWays(b map[string]any, channel int) (permit, mode int, err error) {
	permit, ok := ssdPermitCodes[String(b["permission"])]
	xml := channel == ssdSecureXML || channel == ssdInsecureXML
	if !ok || xml != (permit == 1 || permit == ssdPlaintext) {
		if xml {
			return 0, 0, Fail("The read permission must be exclude or plaintext on this channel.")
		}
		return 0, 0, Fail("The read permission must be encrypted or both on this channel.")
	}
	mode = permit
	if permit == 4 {
		if mode = ssdReadCodes[String(b["readMode"])]; mode < 2 {
			return 0, 0, Fail("The default read mode must be encrypted or plaintext.")
		}
	}
	return permit, mode, nil
}

// ssdRuleAt is a rule by its key, read by GET.
func (r *R) ssdRuleAt(key string) M {
	rows, err := r.GetRows(ssdRules, ssdCols, []string{key})
	if err != nil || len(rows) == 0 || rows[0].Cols[5] == nil {
		return nil
	}
	return ssdRuleOf(rows[0])
}

// ssdHolds checks a change: ok says the rule is as wanted. A rule can take
// this connection's own access away, and then nothing answers any more: that
// is the change taken, not refused.
func (r *R) ssdHolds(key string, ok func(M) bool, lost *bool) func() (bool, error) {
	return func() (bool, error) {
		if ok(r.ssdRuleAt(key)) && r.ssdOpen() {
			return true, nil
		}
		*lost = !r.ssdOpen()
		return *lost, nil
	}
}

func ssdKeyOf(b map[string]any) (string, int, error) {
	key := strings.TrimSpace(jsOrEmpty(b["rule"]))
	ix := strings.Split(key, ".")
	ch, err := strconv.Atoi(ix[len(ix)-1])
	if err != nil || len(ix) < 3 || !snmpOidRe.MatchString(key) {
		return "", 0, Fail("There is no such SSD rule.")
	}
	return key, ch, nil
}

func ssdIs(permit, mode int) func(M) bool {
	return func(m M) bool {
		return m != nil && m["permission"] == ssdCode(ssdPermitCodes, permit) && m["readMode"] == ssdCode(ssdReadCodes, mode)
	}
}

// AddSsdRule is the SSD Rules page's Add.
func (r *R) AddSsdRule(b map[string]any) (M, error) {
	user, ok := ssdUserCodes[String(b["userType"])]
	if !ok {
		return nil, Fail("The user must be user, default, level15 or all.")
	}
	name := ""
	if user == 1 {
		if name = strings.TrimSpace(jsOrEmpty(b["name"])); !snmpFilterNameRe.MatchString(name) || len(name) > 20 {
			return nil, Fail("The user name must be 1 to 20 characters with no spaces.")
		}
	}
	ch, ok := ssdChannelCodes[String(b["channel"])]
	if !ok {
		return nil, Fail("The channel must be secure, insecure, secure-xml-snmp or insecure-xml-snmp.")
	}
	permit, mode, err := ssdWays(b, ch)
	if err != nil {
		return nil, err
	}
	if !r.ssdOpen() {
		return nil, Fail(ssdShut)
	}
	key := strconv.Itoa(user) + "." + lenIdx(nil, []byte(name)) + "." + strconv.Itoa(ch)
	if r.ssdRuleAt(key) != nil {
		return nil, Fail("A rule for this user and channel is there already: it must be edited, not added.")
	}
	lost := false
	col := func(c int) string { return ssdRules + "." + strconv.Itoa(c) + "." + key }
	t, err := r.TryForms([]Form{{"permission, read mode and createAndGo", [][]SetVBAlias{{I(col(5), permit), I(col(4), mode), I(col(8), RowCreateAndGo)}}}},
		r.ssdHolds(key, ssdIs(permit, mode), &lost), nil, false)
	return ssdDone(t, err, key, lost)
}

// ssdOwnForms are the ways to change one of the switch's own rules while it is
// as it came. .4 and .5 alone are refused ("Default SSD Rule can not be
// changed"); after the switch's page changed one its owner (.7) reads user,
// and the switch asks for .4 beside an owner sent alone.
func ssdOwnForms(key string, permit, mode int) []Form {
	c := func(n, v int) SetVBAlias { return I(ssdRules+"."+strconv.Itoa(n)+"."+key, v) }
	one := func(name string, vbs ...SetVBAlias) Form { return Form{name, [][]SetVBAlias{vbs}} }
	return []Form{
		one("owner user, permission, read mode", c(7, 2), c(5, permit), c(4, mode)),
		one("permission, read mode, owner user", c(5, permit), c(4, mode), c(7, 2)),
		one("owner user, permission, read mode, active", c(7, 2), c(5, permit), c(4, mode), c(8, 1)),
		one("permission, read mode, createAndGo", c(5, permit), c(4, mode), c(8, RowCreateAndGo)),
		one("owner user, permission, read mode, createAndGo", c(7, 2), c(5, permit), c(4, mode), c(8, RowCreateAndGo)),
	}
}

// SetSsdRule is Edit: the rule's read permission and default read mode.
func (r *R) SetSsdRule(b map[string]any) (M, error) {
	key, ch, err := ssdKeyOf(b)
	if err != nil {
		return nil, err
	}
	permit, mode, err := ssdWays(b, ch)
	if err != nil {
		return nil, err
	}
	if err := r.ssdThere(key); err != nil {
		return nil, err
	}
	now := r.ssdRuleAt(key)
	if ssdIs(permit, mode)(now) {
		return ssdDone(Tried{Via: "as it is"}, nil, key, false)
	}
	forms := []Form{{"read mode and permission", [][]SetVBAlias{{I(ssdRules+".4."+key, mode), I(ssdRules+".5."+key, permit)}}}}
	if now["isDefault"] == true && now["changed"] == false {
		forms = ssdOwnForms(key, permit, mode)
	}
	lost := false
	t, err := r.TryForms(forms, r.ssdHolds(key, ssdIs(permit, mode), &lost), nil, false)
	return ssdDone(t, err, key, lost)
}

func (r *R) ssdThere(key string) error {
	if !r.ssdOpen() {
		return Fail(ssdShut)
	}
	if r.ssdRuleAt(key) == nil {
		return Fail("There is no such SSD rule.")
	}
	return nil
}

func ssdDone(t Tried, err error, key string, lost bool) (M, error) {
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["key"], out["accessLost"] = key, lost
	return out, nil
}

// DeleteSsdRule is Delete: a rule someone added. The switch's own are
// restored, not deleted.
func (r *R) DeleteSsdRule(b map[string]any) (M, error) {
	key, _, err := ssdKeyOf(b)
	if err != nil {
		return nil, err
	}
	if err := r.ssdThere(key); err != nil {
		return nil, err
	}
	if r.ssdRuleAt(key)["isDefault"] == true {
		return nil, Fail("This is one of the switch's own rules: it must be restored to default, not deleted.")
	}
	lost := false
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(ssdRules+".8."+key, RowDestroy)}}}},
		r.ssdHolds(key, func(m M) bool { return m == nil }, &lost), nil, false)
	return ssdDone(t, err, key, lost)
}

// RestoreSsdRules is Restore To Default (a key) and Restore All Rules to
// Default (all): each changed rule of the switch's own is handed back to it
// (owner 1), which puts its values back; the switch refuses that for a rule
// that is as it came, so there is nothing to send then. The insecure SNMP rule
// goes last, as it may be the one that lets this app in.
func (r *R) RestoreSsdRules(b map[string]any) (M, error) {
	var keys []string
	if Truthy(b["all"]) {
		if !r.ssdOpen() {
			return nil, Fail(ssdShut)
		}
		for _, k := range ssdDefaults {
			if m := r.ssdRuleAt(k); m != nil && m["changed"] == true {
				keys = append(keys, k)
			}
		}
	} else {
		key, _, err := ssdKeyOf(b)
		if err != nil {
			return nil, err
		}
		if err := r.ssdThere(key); err != nil {
			return nil, err
		}
		m := r.ssdRuleAt(key)
		if m["isDefault"] != true {
			return nil, Fail("Only one of the switch's own rules can be restored: this one must be deleted.")
		}
		if m["changed"] == true {
			keys = []string{key}
		}
	}
	out := M{"via": "owner default", "refused": L{}, "restored": len(keys), "accessLost": false}
	for _, k := range keys {
		lost := false
		_, err := r.TryForms([]Form{{"owner default", [][]SetVBAlias{{I(ssdRules+".7."+k, 1)}}}},
			r.ssdHolds(k, func(m M) bool { return m != nil && m["changed"] == false }, &lost), nil, false)
		if err != nil {
			return nil, err
		}
		if lost {
			out["accessLost"] = true
		}
	}
	return out, nil
}
