package reads

import (
	"bytes"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// snmp-config.js, the write side: each change is a plan of SET steps
// (planSetSystem, planAddCommunity, ...) that applyPlan runs in order,
// stopping at the first required step the switch refuses.

const (
	scTargetAddrExt = "1.3.6.1.6.3.18.1.2.1"
	// rlTargetAddrExtTable (CISCOSB-snmp.mib), a row "snmp-server host"
	// makes beside each target row.
	scRlTargetAddrExt = "1.3.6.1.4.1.9.6.1.101.98.1.5.1"
	scRndCommV4       = "1.3.6.1.4.1.9.6.1.101.2.7.2.1"
	scEngineID        = "1.3.6.1.6.3.10.2.1.1.0"
	scUDPDomain       = "1.3.6.1.6.1.1"
	// trapGroup is the group "snmp-server host" puts a v1/v2c recipient in.
	trapGroup = "v1v2SuperGroup"
)

var (
	sysWritable = map[string]string{"1.3.6.1.2.1.1.5.0": "System name", "1.3.6.1.2.1.1.6.0": "Location", "1.3.6.1.2.1.1.4.0": "Contact"}
	secLevelSet = map[string]int{"noAuthNoPriv": 1, "authNoPriv": 2, "authPriv": 3}
	addVersions = map[string][2]int{"1": {0, 1}, "2c": {1, 2}, "3": {3, 3}}
	levelNames  = []string{"noAuthNoPriv", "authNoPriv", "authPriv"}
	// The status names come capitalised (snmpx errorStatus: "NotWritable"),
	// so the match ignores case; matching only lower case it never fired.
	noWriteView = regexp.MustCompile(`(?i)authorizationError|notWritable|noAccess`)
	// objKeys are the names every JavaScript object answers.
	objKeys = regexp.MustCompile(`^(__[a-zA-Z]+__|constructor|toString|toLocaleString|valueOf|hasOwnProperty|isPrototypeOf|propertyIsEnumerable)$`)
	// destroyRef is a target-row reference Go sends as it is.
	destroyRef = regexp.MustCompile(`^1\.3\.6\.1\.6\.3\.12\.1\.2\.1\.9(\.(0|[1-9]\d{0,8}))+$`)
)

type scStep struct {
	title    string
	required bool
	vbs      []snmpx.SetVB
	// undo takes the step back when a later one is refused; none for a step
	// that has nothing to put back.
	undo []snmpx.SetVB
	// late and lateUndo, when set, see the step's or the undo's varbinds as
	// they are about to be sent: some name a number only known then.
	late, lateUndo func([]snmpx.SetVB) []snmpx.SetVB
}

func vbOctet(oid string, b []byte) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 4, Value: b} }
func vbInt(oid string, n int) snmpx.SetVB      { return snmpx.SetVB{OID: oid, Type: 2, Value: int64(n)} }
func vbOid(oid, v string) snmpx.SetVB          { return snmpx.SetVB{OID: oid, Type: 6, Value: v} }

func idxStr(b []byte) string {
	s := make([]string, len(b))
	for i, c := range b {
		s[i] = itoa(int(c))
	}
	return strings.Join(s, ".")
}

// lenIdx is [b.length, ...b].join('.').
func lenIdx(lead []int, b []byte) string {
	ints := append([]int{}, lead...)
	ints = append(ints, len(b))
	for _, c := range b {
		ints = append(ints, int(c))
	}
	return joinIdx(ints)
}

func cat(parts ...[]byte) []byte {
	out := []byte{}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// padTo is the bytes NUL-padded to n, then cut to n.
func padTo(b []byte, n int) []byte {
	out := cat(b, make([]byte, max(0, n-len(b))))
	return out[:n]
}

// rowAt is tableRows(...).get(key).
func rowAt(rows []*scRow, key string) *scRow {
	for _, r := range rows {
		if joinIdx(r.idx) == key {
			return r
		}
	}
	return nil
}

func tagsOf(tagList string) []string {
	var tags []string
	if tagList != "" {
		tags = append(tags, tagList)
	}
	for _, t := range jsSpaces.Split(tagList, -1) {
		if t != "" && !containsStr(tags, t) {
			tags = append(tags, t)
		}
	}
	return tags
}

// prefixName is raw.slice(1, 1 + raw[0]): a length-prefixed name in an index.
func prefixName(idx []int) []byte {
	raw := bufOf(idx)
	if len(raw) == 0 {
		return []byte{}
	}
	return sliceBytes(raw, 1, 1+int(raw[0]))
}

func u16len(s string) int { return len(utf16.Encode([]rune(s))) }

// obj is `x || {}` read for its properties: a non-object has none.
func obj(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// prop is obj[k], undefined when absent.
func prop(m map[string]any, k string) any {
	if v, ok := m[k]; ok {
		return v
	}
	return Undefined
}

// or is `v || fallback`.
func or(v, fallback any) any {
	if Truthy(v) {
		return v
	}
	return fallback
}

// strOr is `(v || ”)` where JavaScript then calls .trim(): ok false for
// a value that is not text (refused).
func textOr(v any) (string, bool) {
	if !Truthy(v) {
		return "", true
	}
	s, ok := v.(string)
	return s, ok
}

// plain says String(v) here is JavaScript's: not an object or an array.
func plain(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return false
	}
	return true
}

// keyOf is v as a property name, ok false when Node must answer.
func scKeyOf(v any) (string, bool) {
	if !plain(v) {
		return "", false
	}
	k := String(v)
	return k, !objKeys.MatchString(k)
}

// jsParseFloat is parseFloat(s).
var floatPrefix = regexp.MustCompile(`^[+-]?(Infinity|(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?)`)

func jsParseFloat(s string) float64 {
	s = strings.TrimLeftFunc(s, func(r rune) bool { return jsSpaces.MatchString(string(r)) })
	m := floatPrefix.FindString(s)
	if m == "" {
		return math.NaN()
	}
	switch strings.TrimLeft(m, "+") {
	case "Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	return strNumber(m)
}

func int32ish(f float64) bool {
	return !math.IsNaN(f) && !math.IsInf(f, 0) && f == math.Trunc(f) && f >= -2147483648 && f <= 2147483647
}

// accessMode is the MODE table of the community add and modify.
func accessMode(access any) (def string, write bool) {
	switch String(access) {
	case "read-write":
		return "Default", true
	case "snmp-admin":
		return "DefaultSuper", true
	}
	return "Default", false
}

// SnmpConfigUnsupported says the request holds a value the app does not
// write (a value JavaScript reads as an object's property, or calls a
// string method on, or a number too big to write): it is refused with a 400.
func SnmpConfigUnsupported(action string, body map[string]any) bool {
	cfg, key := obj(body["cfg"]), obj(body["key"])
	str := func(m map[string]any, ks ...string) bool {
		for _, k := range ks {
			if _, ok := textOr(prop(m, k)); !ok {
				return true
			}
		}
		return false
	}
	nonPlain := func(m map[string]any, ks ...string) bool {
		for _, k := range ks {
			if !plain(prop(m, k)) {
				return true
			}
		}
		return false
	}
	badKey := func(v any) bool { _, ok := scKeyOf(v); return !ok }
	levelsNeed := func() bool {
		levels, ok := cfg["levels"].(map[string]any)
		if !ok {
			return false
		}
		for _, n := range levelNames {
			if spec, ok := levels[n].(map[string]any); ok && str(spec, "read", "write", "notify") {
				return true
			}
		}
		return false
	}
	switch action {
	case "target-row-delete-apply":
		return nonPlain(key, "destroyOid") || (Truthy(prop(key, "destroyOid")) && !destroyRef.MatchString(String(key["destroyOid"])) &&
			strings.HasPrefix(String(key["destroyOid"]), "1.3.6.1.6.3.12.1.2.1.9."))
	case "status-set-apply":
		return nonPlain(cfg, "oid", "value") || objKeys.MatchString(String(cfg["oid"]))
	case "community-add-apply", "community-modify-apply":
		return nonPlain(cfg, "community", "ip", "ipVersion", "ifIndex") || badKey(or(prop(cfg, "access"), "read-only")) ||
			str(cfg, "view", "group", "station", "type", "by") || nonPlain(key, "index")
	case "recipient-modify-apply":
		if nonPlain(key, "index") || nonPlain(cfg, "port", "timeout", "retries") || str(cfg, "filter", "community", "user") ||
			badKey(or(prop(cfg, "version"), "2c")) || badKey(or(prop(cfg, "level"), "authPriv")) {
			return true
		}
		// What is not sent stays; a number must fit.
		for _, k := range []string{"timeout", "retries"} {
			if v := prop(cfg, k); v != Undefined && Truthy(v) && !int32ish(jsRound(jsParseFloat(String(v))*100)) {
				return true
			}
		}
	case "group-add-apply":
		return str(cfg, "group") || levelsNeed()
	case "group-modify-apply":
		return nonPlain(cfg, "group") || levelsNeed()
	case "view-add-apply":
		return str(cfg, "view", "subtree")
	case "recipient-delete-apply", "community-delete-apply", "user-delete-apply", "view-delete-apply":
		return nonPlain(key, "index")
	case "recipient-add-apply":
		if nonPlain(cfg, "ip", "port", "timeout", "retries", "ipVersion", "ifIndex") || str(cfg, "community", "user", "filter", "by") ||
			badKey(or(prop(cfg, "version"), "2c")) || badKey(or(prop(cfg, "level"), "authPriv")) {
			return true
		}
		if cfg["ntype"] == "inform" {
			t := jsRound(jsParseFloat(String(or(prop(cfg, "timeout"), 15.0))) * 100)
			n := jsParseInt(String(or(prop(cfg, "retries"), 3.0)))
			return !int32ish(t) || !int32ish(n)
		}
	}
	return false
}

// applyPlan runs each step's varbinds as one SET: { ok, log }. When the
// switch refuses a step the change cannot do without, what the steps before
// it made is taken out again.
func (b *scBundle) applyPlan(steps []scStep) M {
	log := L{}
	var done []scStep
	for _, st := range steps {
		vbs := st.vbs
		if st.late != nil {
			vbs = st.late(vbs)
		}
		err, known := b.set(vbs)
		if err == nil {
			done = append(done, st)
			log = append(log, M{"title": st.title, "ok": true, "detail": "SET accepted"})
			continue
		}
		e := err.Error()
		if !known { // it may be done: undone with the others
			done = append(done, st)
		}
		if !st.required {
			log = append(log, M{"title": st.title, "ok": true, "detail": "Skipped (" + e + "). Not required; continuing."})
			continue
		}
		if noWriteView.MatchString(e) {
			log = append(log, M{"title": st.title, "ok": false,
				"detail": "The switch refused it (" + e + "): this SNMP credential may only read. Connect with a read-write credential, one whose group has a write view such as DefaultSuper."})
			return M{"ok": false, "log": append(log, b.undoSteps(done)...)}
		}
		log = append(log, M{"title": st.title, "ok": false, "detail": "SET failed: " + e})
		return M{"ok": false, "log": append(log, b.undoSteps(done)...)}
	}
	return M{"ok": true, "log": log}
}

// set sends vbs and goes by what the switch then has where it answers with
// an error: an answer can be lost with the change made. known is false when
// the switch does not say.
func (b *scBundle) set(vbs []snmpx.SetVB) (err error, known bool) {
	if err = b.r.SetVarbinds(vbs...); err == nil {
		return nil, true
	}
	has, readErr := b.holds(vbs)
	if readErr != nil {
		return Fail(err.Error() + " The switch did not say whether it was done"), false
	}
	if has {
		return nil, true
	}
	return err, true
}

// scStatus is the RowStatus column of each table the plans write.
var scStatus = []string{scTargetAddr + ".9.", scTargetParams + ".7.", scNotify + ".5.", scFilterProfile + ".3.",
	scCommunity + ".8.", scVacmS2G + ".5.", scVacmAccess + ".9.", scUsmUser + ".13."}

// holds says whether the switch has what vbs would set: each value, a row
// in use, or a row that is gone.
func (b *scBundle) holds(vbs []snmpx.SetVB) (bool, error) {
	oids := make([]string, len(vbs))
	for i, vb := range vbs {
		oids[i] = vb.OID
	}
	got, err := b.get(oids)
	if err != nil {
		return false, err
	}
	if len(got) != len(vbs) {
		return false, nil
	}
	for i, vb := range vbs {
		now := got[i].Value
		status := slices.ContainsFunc(scStatus, func(p string) bool { return strings.HasPrefix(vb.OID, p) })
		invalid := strings.HasPrefix(vb.OID, scRndCommV4+".5.") || strings.HasPrefix(vb.OID, scRndCommInet+".6.")
		switch {
		case status && String(vb.Value) == "6" || invalid && String(vb.Value) == "2":
			if now != nil {
				return false, nil
			}
		case now == nil:
			return false, nil
		case status:
			if !valInt(now).is(1) {
				return false, nil
			}
		case vb.Type == 4:
			if want, ok := vb.Value.([]byte); !ok || !bytes.Equal(valBytes(now), want) {
				return false, nil
			}
		case vb.Type == 6:
			if valOidStr(now) != String(vb.Value) {
				return false, nil
			}
		case String(now) != String(vb.Value):
			return false, nil
		}
	}
	return true, nil
}

// engineID is the local snmpEngineID, or no bytes.
func (b *scBundle) engineID() []byte {
	vbs, err := b.get([]string{scEngineID})
	if err != nil || len(vbs) == 0 || vbs[0].Value == nil {
		return []byte{}
	}
	return valBytes(vbs[0].Value)
}

// viewNames is the view names the switch has.
func (b *scBundle) viewNames() map[string]bool {
	names := map[string]bool{}
	for _, v := range tableRows(b.walk(scVacmViews), scVacmViews) {
		names[latin1Str(prefixName(v.idx))] = true
	}
	return names
}

func checkView(names map[string]bool) func(string) error {
	return func(v string) error {
		if v != "" && len(names) > 0 && !names[v] {
			return Fail("View '" + v + "' does not exist on the switch.")
		}
		return nil
	}
}

// ---- status (sysName / sysLocation / sysContact) ----
func planSetSystem(r map[string]any) ([]scStep, error) {
	oid := String(or(prop(r, "oid"), ""))
	value := String(or(prop(r, "value"), ""))
	label, ok := sysWritable[oid]
	if !ok {
		return nil, Fail("That system value cannot be changed over SNMP.")
	}
	if len(value) > 255 {
		return nil, Fail("Value is too long (max 255 bytes).")
	}
	return []scStep{{title: "Set " + label, required: true, vbs: []snmpx.SetVB{vbOctet(oid, []byte(value))}}}, nil
}

// communityName is the trimmed community, 1 to 32 characters.
func communityName(r map[string]any) (string, error) {
	name := jsTrim(String(or(prop(r, "community"), "")))
	if name == "" || u16len(name) > 32 {
		return "", Fail("Community string must be 1 to 32 characters.")
	}
	return name, nil
}

// communityViews is the read and write view of a community's access mode.
func communityViews(r map[string]any) (readV, writeV string) {
	def, write := accessMode(or(prop(r, "access"), "read-only"))
	view, _ := textOr(prop(r, "view"))
	chosen := jsTrim(view)
	if chosen == "" {
		chosen = def
	}
	if write {
		return chosen, chosen
	}
	return chosen, ""
}

// levelCount is Object.keys(levels).length.
func levelCount(levels any) int {
	switch x := levels.(type) {
	case map[string]any:
		return len(x)
	case string:
		return u16len(x)
	case []any:
		return len(x)
	}
	return 0
}

// levelViews is a level's read, write and notify views, trimmed; ok false
// when the level is absent (spec == null).
func levelViews(levels any, name string) (views [3]string, spec any) {
	m, ok := levels.(map[string]any)
	if !ok {
		return views, Undefined
	}
	spec = prop(m, name)
	sm := obj(spec)
	for i, k := range []string{"read", "write", "notify"} {
		s, _ := textOr(prop(sm, k))
		views[i] = jsTrim(s)
	}
	return views, spec
}

func accessRow(ai, lvl string, v [3]string, create bool) scStep {
	vbs := []snmpx.SetVB{}
	if create {
		vbs = append(vbs, vbInt(scVacmAccess+".4."+ai, 1))
	}
	for i, c := range []string{".5.", ".6.", ".7."} {
		vbs = append(vbs, vbOctet(scVacmAccess+c+ai, latin1Of(v[i])))
	}
	if create {
		vbs = append(vbs, vbInt(scVacmAccess+".8."+ai, 3), vbInt(scVacmAccess+".9."+ai, 4))
		return scStep{title: "Create the " + lvl + " access row (vacmAccessTable)", vbs: vbs}
	}
	return scStep{title: "Update the " + lvl + " views (vacmAccessTable)", vbs: vbs}
}

// ---- group view modify ----
func (b *scBundle) planModifyGroup(r map[string]any) ([]scStep, error) {
	group := latin1Of(jsTrim(String(or(prop(r, "group"), ""))))
	if len(group) == 0 || len(group) > 32 {
		return nil, Fail("Group name must be 1 to 32 characters.")
	}
	levels := or(prop(r, "levels"), map[string]any{})
	if levelCount(levels) == 0 {
		return nil, Fail("No view changes were provided.")
	}
	check := checkView(b.viewNames())
	ig := cat([]byte("G_"), group)
	existing := map[int]bool{}
	for _, a := range tableRows(b.walk(scVacmAccess), scVacmAccess) {
		if bytes.Equal(prefixName(a.idx), ig) && len(a.idx) > 0 {
			existing[a.idx[len(a.idx)-1]] = true
		}
	}
	var steps []scStep
	for _, lvlName := range levelNames {
		v, spec := levelViews(levels, lvlName)
		if spec == nil || spec == Undefined {
			continue
		}
		for _, x := range v {
			if err := check(x); err != nil {
				return nil, err
			}
		}
		lvl := secLevelSet[lvlName]
		ai := idxStr(cat([]byte{byte(len(ig))}, ig, []byte{0, 3, byte(lvl)}))
		hasRow := existing[lvl]
		anyView := v[0] != "" || v[1] != "" || v[2] != ""
		switch {
		case hasRow && anyView:
			steps = append(steps, accessRow(ai, lvlName, v, false))
		case !hasRow && anyView:
			steps = append(steps, accessRow(ai, lvlName, v, true))
		case hasRow && !anyView:
			steps = append(steps, scStep{title: "Remove the " + lvlName + " access row (all views cleared)",
				vbs: []snmpx.SetVB{vbInt(scVacmAccess+".9."+ai, 6)}})
		}
	}
	if len(steps) == 0 {
		return nil, Fail("No changes to apply — the views are unchanged.")
	}
	return steps, nil
}

// ---- v3 group add ----
func (b *scBundle) planAddGroup(r map[string]any) ([]scStep, error) {
	g, _ := textOr(prop(r, "group"))
	group := latin1Of(jsTrim(g))
	if !(len(group) >= 1 && len(group) <= 32) {
		return nil, Fail("Group name must be 1 to 32 characters.")
	}
	levels := or(prop(r, "levels"), map[string]any{})
	if levelCount(levels) == 0 {
		return nil, Fail("Enter at least one view for at least one security level.")
	}
	check := checkView(b.viewNames())
	ig := cat([]byte("G_"), group)
	var steps []scStep
	for _, lvlName := range levelNames {
		v, spec := levelViews(levels, lvlName)
		if !Truthy(spec) {
			continue
		}
		if v[0] == "" && v[1] == "" && v[2] == "" {
			continue
		}
		for _, x := range v {
			if err := check(x); err != nil {
				return nil, err
			}
		}
		ai := idxStr(cat([]byte{byte(len(ig))}, ig, []byte{0, 3, byte(secLevelSet[lvlName])}))
		steps = append(steps, accessRow(ai, lvlName, v, true))
	}
	if len(steps) == 0 {
		return nil, Fail("Enter at least one view (Read, Write or Notify) for at least one security level.")
	}
	return steps, nil
}

// ---- recipient add ----
func ipv4Packed(ip any) ([]byte, error) {
	parts := strings.Split(jsTrim(String(ip)), ".")
	out := []byte{}
	for _, p := range parts {
		n := jsParseInt(p)
		if math.IsNaN(n) || n < 0 || n > 255 {
			return nil, Fail("Enter a valid IPv4 address for the recipient.")
		}
		out = append(out, byte(n))
	}
	if len(parts) != 4 {
		return nil, Fail("Enter a valid IPv4 address for the recipient.")
	}
	return out, nil
}

// recipientSet is a recipient's settings, but for its address.
type recipientSet struct {
	port, mp, sm, level, nt int
	timeout, retries        int // hundredths of a second, tries; 0 for traps
	sec, filter             string
}

// community says an SNMPv1 or v2c recipient, whose sec is a community.
func (r recipientSet) community() bool { return r.mp != 3 }

// recipientSetOf reads the settings of a request, but for the filter.
func recipientSetOf(r map[string]any) (set recipientSet, err error) {
	port := jsParseInt(String(or(prop(r, "port"), 162.0)))
	if !(port >= 1 && port <= 65535) {
		return set, Fail("UDP port must be 1-65535.")
	}
	ntype := or(prop(r, "ntype"), "trap")
	ver := or(prop(r, "version"), "2c")
	vk, _ := scKeyOf(ver)
	mpsm, known := addVersions[vk]
	if !known {
		return set, Fail("Unknown SNMP version.")
	}
	v1or2 := ver == "1" || ver == "2c"
	if ntype == "inform" && ver == "1" {
		return set, Fail("SNMPv1 cannot send informs. Choose traps or SNMPv2c/v3.")
	}
	var secName []byte
	level := 1
	if v1or2 {
		c, _ := textOr(prop(r, "community"))
		secName = latin1Of(c)
		if len(secName) == 0 {
			return set, Fail("Enter the community string the switch should use in notifications.")
		}
	} else {
		u, _ := textOr(prop(r, "user"))
		secName = latin1Of(jsTrim(u))
		lk, _ := scKeyOf(or(prop(r, "level"), "authPriv"))
		level = 3
		if n, ok := secLevelSet[lk]; ok {
			level = n
		}
		if len(secName) == 0 {
			return set, Fail("Enter the SNMPv3 user the switch should use (it must already exist on the switch).")
		}
	}
	timeout, retries := 0, 0
	if ntype == "inform" {
		timeout = int(jsRound(jsParseFloat(String(or(prop(r, "timeout"), 15.0))) * 100))
		retries = int(jsParseInt(String(or(prop(r, "retries"), 3.0))))
		if !(timeout >= 100 && timeout <= 30000) {
			return set, Fail("The timeout must be 1 to 300 seconds.")
		}
		if !(retries >= 0 && retries <= 255) {
			return set, Fail("The number of retries must be 0 to 255.")
		}
	}

	nt := 2
	if ntype == "trap" {
		nt = 1
	}
	return recipientSet{port: int(port), mp: mpsm[0], sm: mpsm[1], level: level, nt: nt, timeout: timeout, retries: retries, sec: string(secName)}, nil
}

func (b *scBundle) planAddRecipient(r map[string]any) ([]scPlan, error) {
	dest, err := b.destOf(r)
	if err != nil {
		return nil, err
	}
	filter, err := b.filterName(prop(r, "filter"))
	if err != nil {
		return nil, err
	}
	set, err := recipientSetOf(r)
	if err != nil {
		return nil, err
	}
	set.filter = filter
	if err := b.noSuchRecipient(dest, set, ""); err != nil {
		return nil, err
	}
	var plans []scPlan
	for _, w := range recipientWays(dest, set) {
		pl, err := b.recipientPlan(w)
		if err != nil {
			if len(plans) > 0 {
				break // the second name is another recipient's
			}
			return nil, err
		}
		plans = append(plans, pl)
	}
	return plans, nil
}

// noSuchRecipient refuses a second recipient of one kind at one address: the
// switch's page takes an address once for traps and once for informs, on
// each of its two pages (SNMPv1 and v2, SNMPv3). but is the row a change is
// made to.
func (b *scBundle) noSuchRecipient(dest scDest, set recipientSet, but string) error {
	for _, row := range tableRows(b.walk(scTargetAddr), scTargetAddr) {
		ta := valBytes(row.cols[3])
		if idx := joinIdx(row.idx); idx == but || len(ta) != len(dest.bytes)+2 || !bytes.Equal(ta[:len(dest.bytes)], dest.bytes) {
			continue
		}
		params := rowAt(tableRows(b.walk(scTargetParams), scTargetParams), idxStr(valBytes(row.cols[7])))
		for _, n := range tableRows(b.walk(scNotify), scNotify) {
			if !n.has(2) || !containsStr(tagsOf(row.latin1(6)), n.latin1(2)) || !valInt(n.cols[3]).is(float64(set.nt)) ||
				params != nil && valInt(params.cols[2]).is(3) == set.community() {
				continue
			}
			_, at, _ := readDest(valOidStr(row.cols[2]), ta)
			what := map[bool]string{true: "SNMPv1/v2 ", false: "SNMPv3 "}[set.community()] + map[int]string{1: "traps", 2: "informs"}[set.nt]
			return Fail("The switch already sends " + what + " to " + dest.text + " (port " + at + "). Edit or delete that recipient.")
		}
	}
	return nil
}

// recipientWays is the rows to try for a recipient, named and tagged as the
// switch's own page and configuration lines do (lab, 24 Dec 2026): I for an
// inform or T for a trap, 3 for SNMPv3, V6 for an address that is not IPv4,
// "R-" and the address. An SNMPv3 one ends in its user. Two are not plain:
// SNMPv1 and v2c traps by IPv6 are TV6R-, and how the switch names SNMPv2
// informs by IPv6 is not proven, so TV6R-, which it takes, is tried after.
func recipientWays(dest scDest, set recipientSet) []recipientRows {
	named := func(way, prefix string) recipientRows {
		name, sec := cat([]byte(prefix), dest.id), []byte(set.sec)
		w := recipientRows{recipientSet: set, dest: dest, way: way, name: name, taddr: dest.taddress(set.port), tag: cat(name, sec)}
		if dest.v4() {
			w.tag = cat([]byte(prefix), octetTag(dest.id), sec)
		}
		if !set.community() {
			w.name = cat(name, sec)
		}
		return w
	}
	prefix := map[int]string{1: "T", 2: "I"}[set.nt]
	if !set.community() {
		prefix += "3"
	}
	if !dest.v4() {
		prefix += "V6"
	}
	if prefix == "IV6" {
		return []recipientRows{named("named IV6R-", "IV6R-"), named("named TV6R-", "TV6R-")}
	}
	return []recipientRows{named("", prefix+"R-")}
}

// recipientRows is what a recipient's rows hold.
type recipientRows struct {
	recipientSet
	dest             scDest
	way              string
	name, taddr, tag []byte
}

// recipientPlan is the rows of one recipient under one row name.
func (b *scBundle) recipientPlan(r recipientRows) (scPlan, error) {
	idx := idxStr(r.name)
	for _, t := range []struct {
		base string
		col  string
	}{{scTargetAddr, ".9."}, {scTargetParams, ".7."}, {scNotify, ".5."}} {
		vbs, err := b.get([]string{t.base + t.col + idx})
		if err == nil && len(vbs) > 0 && vbs[0].Value != nil && !valInt(vbs[0].Value).null {
			return scPlan{}, Fail("A recipient row for " + r.dest.text + " already exists. Remove it first.")
		}
	}
	pl := scPlan{name: r.way, steps: b.recipientSteps(r, nil), check: func() error {
		if err := b.rowActive(scTargetAddr+".9."+idx, "the recipient"); err != nil {
			return err
		}
		if r.filter != "" {
			return b.octetsAre(scFilterProfile+".1."+idx, []byte(r.filter), "the filter")
		}
		return nil
	}}
	return pl, nil
}

// recipientSteps makes a recipient's rows. gone is the varbinds of a change
// that takes rows away first: a mapping it removes is made again.
func (b *scBundle) recipientSteps(r recipientRows, gone []scStep) []scStep {
	idx, tag := idxStr(r.name), r.tag
	pSec := []byte(r.sec)
	if r.community() {
		pSec = r.name
	}
	var steps []scStep
	if r.community() {
		// "snmp-server host" maps the recipient's security name to
		// v1v2SuperGroup, and .253 (4.1.9.92) sends traps only to a target
		// made after that mapping exists (lab, 17 Dec 2026).
		gi := lenIdx([]int{r.sm}, pSec)
		if vbs, err := b.get([]string{scVacmS2G + ".5." + gi}); err != nil || len(vbs) == 0 || vbs[0].Value == nil || valInt(vbs[0].Value).null || removes(gone, scVacmS2G+".5."+gi) {
			steps = append(steps, scStep{title: "Map the recipient to the notification group (vacmSecurityToGroupTable)", required: true,
				vbs:  []snmpx.SetVB{vbOctet(scVacmS2G+".3."+gi, []byte(trapGroup)), vbInt(scVacmS2G+".4."+gi, 3), vbInt(scVacmS2G+".5."+gi, 4)},
				undo: destroy(scVacmS2G + ".5." + gi)})
		}
	}
	steps = append(steps, []scStep{
		{title: "Create the security parameters row (snmpTargetParamsTable)", required: true, vbs: []snmpx.SetVB{
			vbInt(scTargetParams+".2."+idx, r.mp), vbInt(scTargetParams+".3."+idx, r.sm),
			vbOctet(scTargetParams+".4."+idx, pSec), vbInt(scTargetParams+".5."+idx, r.level),
			vbInt(scTargetParams+".6."+idx, 3), vbInt(scTargetParams+".7."+idx, 4)}, undo: destroy(scTargetParams + ".7." + idx)},
		{title: "Create the target address row (snmpTargetAddrTable)", required: true, vbs: []snmpx.SetVB{
			vbOid(scTargetAddr+".2."+idx, r.dest.domain()), vbOctet(scTargetAddr+".3."+idx, r.taddr),
			vbInt(scTargetAddr+".4."+idx, r.timeout), vbInt(scTargetAddr+".5."+idx, r.retries),
			vbOctet(scTargetAddr+".6."+idx, tag), vbOctet(scTargetAddr+".7."+idx, r.name),
			vbInt(scTargetAddr+".8."+idx, 3),
			// The two extension rows "snmp-server host" makes beside the
			// target row: the number of an address that is not IPv4, no mask,
			// MMS 484. Without
			// them the row differs from the one the CLI makes.
			vbOctet(scRlTargetAddrExt+".1."+idx, cat(r.dest.magic)),
			vbOctet(scTargetAddrExt+".1."+idx, []byte{}), vbInt(scTargetAddrExt+".2."+idx, 484),
			vbInt(scTargetAddr+".9."+idx, 4)}, undo: destroy(scTargetAddr + ".9." + idx)},
		{title: "Create the notification row (snmpNotifyTable)", required: true, vbs: []snmpx.SetVB{
			vbOctet(scNotify+".2."+idx, tag), vbInt(scNotify+".3."+idx, r.nt),
			vbInt(scNotify+".4."+idx, 3), vbInt(scNotify+".5."+idx, 4)}, undo: destroy(scNotify + ".5." + idx)},
	}...)
	if r.community() {
		engine := b.engineID()
		cvb := []snmpx.SetVB{vbOctet(scCommunity+".2."+idx, []byte(r.sec)), vbOctet(scCommunity+".3."+idx, pSec)}
		if len(engine) > 0 {
			cvb = append(cvb, vbOctet(scCommunity+".4."+idx, engine))
		}
		cvb = append(cvb, vbOctet(scCommunity+".5."+idx, []byte{}), vbOctet(scCommunity+".6."+idx, tag),
			vbInt(scCommunity+".7."+idx, 3), vbInt(scCommunity+".8."+idx, 4))
		steps = append(steps, scStep{title: "Create the community mapping row (snmpCommunityTable)", required: true, vbs: cvb,
			undo: destroy(scCommunity + ".8." + idx)})
	}
	if r.filter != "" {
		steps = append(steps, filterStep(idx, r.filter))
	}
	return steps
}

func destroy(oid string) []snmpx.SetVB { return []snmpx.SetVB{vbInt(oid, 6)} }

// keyIndex is String((key || {}).index || ”).
func keyIndex(key map[string]any) string { return String(or(prop(key, "index"), "")) }

// ---- recipient delete ----
func (b *scBundle) planDeleteRecipient(key map[string]any) ([]scStep, error) {
	idx := keyIndex(key)
	if idx == "" {
		return nil, Fail("Invalid recipient reference.")
	}
	addr := tableRows(b.walk(scTargetAddr), scTargetAddr)
	row := rowAt(addr, idx)
	if row == nil {
		return nil, Fail("This recipient no longer exists on the switch. List the recipients again.")
	}
	wholeTag := row.latin1(6)
	tags := tagsOf(wholeTag)
	var others []*scRow
	for _, cc := range addr {
		if joinIdx(cc.idx) != idx {
			others = append(others, cc)
		}
	}
	otherUsesTag := func(tag string) bool {
		for _, cc := range others {
			if cc.has(6) && containsStr(tagsOf(cc.latin1(6)), tag) {
				return true
			}
		}
		return false
	}
	paramRows := tableRows(b.walk(scTargetParams), scTargetParams)
	notifyRows := tableRows(b.walk(scNotify), scNotify)
	commRows := tableRows(b.walk(scCommunity), scCommunity)

	var steps []scStep
	for _, nc := range notifyRows {
		ntag := nc.latin1(2)
		if !containsStr(tags, ntag) || otherUsesTag(ntag) {
			continue
		}
		steps = append(steps, scStep{title: "Remove the notification row (snmpNotifyTable)", required: true,
			vbs: destroy(scNotify + ".5." + joinIdx(nc.idx))})
	}
	if len(notifyRows) == 0 {
		steps = append(steps, scStep{title: "Remove the notification row with the same name (snmpNotifyTable)",
			vbs: destroy(scNotify + ".5." + idx)})
	}
	for _, cc := range commRows {
		ttag := cc.latin1(6)
		if ttag == "" || ttag != wholeTag || otherUsesTag(ttag) {
			continue
		}
		steps = append(steps, scStep{title: "Remove the community mapping row (snmpCommunityTable)", required: true,
			vbs: destroy(scCommunity + ".8." + joinIdx(cc.idx))})
	}
	steps = append(steps, scStep{title: "Remove the target address row (snmpTargetAddrTable)", required: true,
		vbs: destroy(scTargetAddr + ".9." + idx)})

	pName := []byte{}
	if row.has(7) {
		pName = valBytes(row.cols[7])
	}
	if len(pName) > 0 {
		pIdx := idxStr(pName)
		if long := lenIdx(nil, pName); rowAt(paramRows, pIdx) == nil && rowAt(paramRows, long) != nil {
			pIdx = long
		}
		shared := false
		for _, cc := range others {
			if cc.has(7) && bytes.Equal(valBytes(cc.cols[7]), pName) {
				shared = true
			}
		}
		if !shared {
			if rowAt(tableRows(b.walk(scFilterProfile), scFilterProfile), pIdx) != nil {
				steps = append(steps, scStep{title: "Stop using the filter (snmpNotifyFilterProfileTable)", vbs: destroy(scFilterProfile + ".3." + pIdx)})
			}
			steps = append(steps, scStep{title: "Remove the security parameters row (snmpTargetParamsTable)",
				required: rowAt(paramRows, pIdx) != nil, vbs: destroy(scTargetParams + ".7." + pIdx)})
			// The group mapping planAddRecipient (or "snmp-server host")
			// made for a v1/v2c recipient goes last.
			if p := rowAt(paramRows, pIdx); p != nil && p.has(3) && p.has(4) {
				sm, sec := valInt(p.cols[3]), valBytes(p.cols[4])
				if k, ok := sm.key(); ok && (k == 1 || k == 2) && bytes.Equal(sec, pName) {
					gi := lenIdx([]int{k}, sec)
					if vbs, err := b.get([]string{scVacmS2G + ".3." + gi}); err == nil && len(vbs) > 0 && vbs[0].Value != nil &&
						string(valBytes(vbs[0].Value)) == trapGroup {
						steps = append(steps, scStep{title: "Remove the recipient's group mapping (vacmSecurityToGroupTable)",
							vbs: destroy(scVacmS2G + ".5." + gi)})
					}
				}
			}
		}
	}
	return steps, nil
}

// ---- community delete ----
func (b *scBundle) planDeleteCommunity(key map[string]any, self SnmpSelf) ([]scStep, error) {
	src := prop(key, "source")
	idx := keyIndex(key)
	if idx == "" {
		return nil, Fail("Invalid row reference.")
	}
	gone := Fail("This community no longer exists on the switch. List the communities again.")
	if src == "snmpComm" {
		row := rowAt(tableRows(b.walk(scCommunity), scCommunity), idx)
		if row == nil {
			return nil, gone
		}
		name, sec := []byte{}, []byte{}
		if row.has(2) {
			name = valBytes(row.cols[2])
		}
		if row.has(3) {
			sec = valBytes(row.cols[3])
		}
		if self.Community != "" && snmpx.JSUTF8(name) == self.Community {
			return nil, Fail("This app is connected with this community, so it cannot be deleted here." + stopFirst)
		}
		var secs [][]byte
		for _, s := range [][]byte{sec, name} {
			if len(s) > 0 {
				secs = append(secs, s)
			}
		}
		s2g := tableRows(b.walk(scVacmS2G), scVacmS2G)
		access := tableRows(b.walk(scVacmAccess), scVacmAccess)

		groups := map[string]bool{}
		del := map[string]bool{}
		var s2gToDel []*scRow
		for _, gc := range s2g {
			// Index: model, the name's length, the name. Only this community's
			// own name, for SNMPv1 and v2c: another community's name can hold
			// it, and an SNMPv3 user can have the same one.
			if m := At(gc.idx, 0); m != 1 && m != 2 {
				continue
			}
			for _, sn := range secs {
				if bytes.Equal(bufOf(sliceTo(gc.idx, 2, -1)), sn) {
					s2gToDel = append(s2gToDel, gc)
					del[joinIdx(gc.idx)] = true
					if gc.has(3) {
						groups[gc.latin1(3)] = true
					}
					break
				}
			}
		}
		shared := map[string]bool{}
		for _, gc := range s2g {
			if del[joinIdx(gc.idx)] {
				continue
			}
			if gc.has(3) && groups[gc.latin1(3)] {
				shared[gc.latin1(3)] = true
			}
		}
		var steps []scStep
		for _, ac := range access {
			g := latin1Str(prefixName(ac.idx))
			// An Advanced community's group is a group of its own page's.
			if groups[g] && !shared[g] && strings.HasPrefix(g, "V_") {
				steps = append(steps, scStep{title: "Remove group access (vacmAccessTable, " + g + ")",
					vbs: destroy(scVacmAccess + ".9." + joinIdx(ac.idx))})
			}
		}
		for _, gc := range s2gToDel {
			steps = append(steps, scStep{title: "Remove security-to-group mapping (vacmSecurityToGroupTable)",
				vbs: destroy(scVacmS2G + ".5." + joinIdx(gc.idx))})
		}
		tag := row.latin1(6)
		for _, ar := range tableRows(b.walk(scTargetAddr), scTargetAddr) {
			nm := bufOf(ar.idx)
			pfx := -1
			if latin1Str(sliceBytes(nm, 0, 4)) == "InR-" {
				pfx = 4
			} else if latin1Str(sliceBytes(nm, 0, 6)) == "InV6R-" {
				pfx = 6
			}
			if pfx < 0 {
				continue
			}
			// The same community can be there for other stations: its own rows
			// carry its tag, or its name and its security name's address.
			ownName := bytes.Equal(sliceBytes(nm, pfx+4, len(nm)), name) && bytes.HasSuffix(sec, sliceBytes(nm, pfx, pfx+4))
			if ownName || tag != "" && containsStr(tagsOf(ar.latin1(6)), tag) {
				steps = append(steps, scStep{title: "Remove the manager binding (snmpTargetAddrTable, " + showName(nm) + ")",
					vbs: destroy(scTargetAddr + ".9." + joinIdx(ar.idx))})
			}
		}
		steps = append(steps, scStep{title: "Remove the community row (snmpCommunityTable)", required: true,
			vbs: destroy(scCommunity + ".8." + idx)})
		return steps, nil
	}

	base, col := scRndCommV4, "5"
	if src == "rndInet" {
		base, col = scRndCommInet, "6"
	}
	if rowAt(tableRows(b.walk(base), base), idx) == nil {
		return nil, gone
	}
	return []scStep{{title: "Invalidate the community row", required: true,
		vbs: []snmpx.SetVB{vbInt(base+"."+col+"."+idx, 2)}}}, nil
}

// ---- v3 user delete ----
func (b *scBundle) planDeleteUser(key map[string]any) ([]scStep, error) {
	idx := keyIndex(key)
	if idx == "" {
		return nil, Fail("Invalid user reference.")
	}
	row := rowAt(tableRows(b.walk(scUsmUser), scUsmUser), idx)
	if row == nil {
		return nil, Fail("This user no longer exists on the switch.")
	}
	name := []byte{}
	if len(row.idx) > 0 {
		name = bufOf(sliceTo(row.idx, 1+row.idx[0]+1, len(row.idx)))
	}
	steps := []scStep{{title: "Remove the user row (usmUserTable)", required: true, vbs: destroy(scUsmUser + ".13." + idx)}}
	gi := lenIdx([]int{3}, name)
	if rowAt(tableRows(b.walk(scVacmS2G), scVacmS2G), gi) != nil {
		steps = append([]scStep{{title: "Remove the user's group mapping (vacmSecurityToGroupTable)",
			vbs: destroy(scVacmS2G + ".5." + gi)}}, steps...)
	}
	return steps, nil
}

// SnmpConfigApply is one *-apply action of POST /api/snmp-config/:action:
// { applied: { ok, log } }, or the error Node throws (a 400); known false
// for an action that is not one.
func (r *R) SnmpConfigApply(action string, body map[string]any, meta ...SnmpMeta) (out M, known bool, err error) {
	return r.SnmpConfigApplyAs(action, body, SnmpSelf{}, meta...)
}

// SnmpConfigApplyAs is SnmpConfigApply with what this app signs in with, so
// that a change that would shut it out is refused.
func (r *R) SnmpConfigApplyAs(action string, body map[string]any, self SnmpSelf, meta ...SnmpMeta) (out M, known bool, err error) {
	b := &scBundle{r: r}
	cfg, key := obj(body["cfg"]), obj(body["key"])
	var steps []scStep
	var plans []scPlan
	var found M // the address of a name
	// after checks what the switch then holds, once every step is taken.
	var after func() error
	var who SnmpMeta
	if len(meta) > 0 {
		who = meta[0]
	}
	switch action {
	case "target-row-delete-apply":
		oid := String(or(prop(key, "destroyOid"), ""))
		if !strings.HasPrefix(oid, "1.3.6.1.6.3.12.1.2.1.9.") {
			return nil, true, Fail("Invalid target-row reference.")
		}
		e, _ := b.set([]snmpx.SetVB{vbInt(oid, 6)})
		entry := M{"title": "Remove malformed target row", "ok": e == nil, "detail": "destroyed"}
		if e != nil {
			entry["detail"] = e.Error()
		}
		return M{"applied": M{"ok": e == nil, "log": L{entry}}}, true, nil
	case "status-set-apply":
		steps, err = planSetSystem(cfg)
	case "recipient-add-apply":
		if cfg["by"] == "name" {
			cfg, found, err = b.recipientByName(cfg)
		}
		if err == nil {
			plans, err = b.planAddRecipient(cfg)
		}
	case "recipient-modify-apply":
		plans, err = b.planModifyRecipient(key, cfg)
	case "recipient-delete-apply":
		steps, err = b.planDeleteRecipient(key)
	case "community-modify-apply":
		plans, err = b.planModifyCommunity(key, cfg, self)
	case "community-add-apply":
		plans, err = b.planAddCommunity(cfg, self)
	case "community-delete-apply":
		steps, err = b.planDeleteCommunity(key, self)
	case "group-add-apply":
		steps, err = b.planAddGroup(cfg)
	case "group-modify-apply":
		steps, err = b.planModifyGroup(cfg)
	case "user-delete-apply":
		steps, err = b.planDeleteUser(key)
	case "view-add-apply":
		b.walks = map[string][]VB{}
		steps, after, err = b.planAddView(cfg, who)
	case "view-delete-apply":
		b.walks = map[string][]VB{}
		steps, after, err = b.planDeleteView(key, who)
	default:
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	switch {
	case len(plans) > 0:
		out := M{"applied": b.runPlans(plans)}
		if found != nil {
			out["found"] = found
		}
		return out, true, nil
	case len(steps) == 0:
		return M{"applied": M{"ok": true, "log": L{}}}, true, nil
	}
	applied := b.applyPlan(steps)
	if after != nil && applied["ok"] == true {
		if err := after(); err != nil {
			applied = M{"ok": false, "log": append(applied["log"].(L), M{"title": "Read it back", "ok": false, "detail": err.Error()})}
		}
	}
	return M{"applied": applied}, true, nil
}
