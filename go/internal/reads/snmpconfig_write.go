package reads

import (
	"bytes"
	"math"
	"regexp"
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
		return nonPlain(cfg, "community") || badKey(or(prop(cfg, "access"), "read-only")) || str(cfg, "view")
	case "group-add-apply":
		return str(cfg, "group") || levelsNeed()
	case "group-modify-apply":
		return nonPlain(cfg, "group") || levelsNeed()
	case "recipient-delete-apply", "community-delete-apply", "user-delete-apply":
		return nonPlain(key, "index")
	case "recipient-add-apply":
		if nonPlain(cfg, "ip", "port", "timeout", "retries") || str(cfg, "community", "user") ||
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

// applyPlan runs each step's varbinds as one SET: { ok, log }.
func (b *scBundle) applyPlan(steps []scStep) M {
	log := L{}
	for _, st := range steps {
		err := b.r.SetVarbinds(st.vbs...)
		if err == nil {
			log = append(log, M{"title": st.title, "ok": true, "detail": "SET accepted"})
			continue
		}
		e := err.Error()
		if !st.required {
			log = append(log, M{"title": st.title, "ok": true, "detail": "Skipped (" + e + "). Not required; continuing."})
			continue
		}
		if noWriteView.MatchString(e) {
			log = append(log, M{"title": st.title, "ok": false,
				"detail": "The switch refused it (" + e + "): this SNMP credential may only read. Connect with a read-write credential, one whose group has a write view such as DefaultSuper."})
			return M{"ok": false, "log": log}
		}
		log = append(log, M{"title": st.title, "ok": false, "detail": "SET failed: " + e})
		return M{"ok": false, "log": log}
	}
	return M{"ok": true, "log": log}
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

// ---- community add ----
func (b *scBundle) planAddCommunity(r map[string]any) ([]scStep, error) {
	name, err := communityName(r)
	if err != nil {
		return nil, err
	}
	engine := b.engineID()
	cb := latin1Of(name)
	z4 := make([]byte, 4)
	sec := cat([]byte("SNR-"), cb, z4)
	vGroup := cat([]byte("V_SNR-"), cb, z4)
	ci := idxStr(cat([]byte("SSNR-"), cb, z4))
	tag := padTo(cat([]byte("InR-"), cb), 48)

	cvb := []snmpx.SetVB{vbOctet(scCommunity+".2."+ci, cb), vbOctet(scCommunity+".3."+ci, sec)}
	if len(engine) > 0 {
		cvb = append(cvb, vbOctet(scCommunity+".4."+ci, engine))
	}
	cvb = append(cvb, vbOctet(scCommunity+".6."+ci, tag), vbInt(scCommunity+".7."+ci, 3), vbInt(scCommunity+".8."+ci, 4))
	steps := []scStep{{title: "Create the community row (snmpCommunityTable)", required: true, vbs: cvb}}

	for _, model := range []int{1, 2} {
		gi := lenIdx([]int{model}, sec)
		v := "v1"
		if model == 2 {
			v = "v2c"
		}
		steps = append(steps, scStep{title: "Map security name to group, SNMP " + v + " (vacmSecurityToGroupTable)", required: true,
			vbs: []snmpx.SetVB{vbOctet(scVacmS2G+".3."+gi, vGroup), vbInt(scVacmS2G+".4."+gi, 3), vbInt(scVacmS2G+".5."+gi, 4)}})
	}

	readV, writeV := communityViews(r)
	ag := idxStr(cat([]byte{byte(len(vGroup))}, vGroup, []byte{0, 2, 1}))
	acc := []snmpx.SetVB{vbInt(scVacmAccess+".4."+ag, 1), vbOctet(scVacmAccess+".5."+ag, latin1Of(readV))}
	if writeV != "" {
		acc = append(acc, vbOctet(scVacmAccess+".6."+ag, latin1Of(writeV)))
	}
	acc = append(acc, vbOctet(scVacmAccess+".7."+ag, latin1Of(readV)), vbInt(scVacmAccess+".8."+ag, 3), vbInt(scVacmAccess+".9."+ag, 4))
	steps = append(steps, scStep{title: "Grant the group its views (vacmAccessTable) — may be read-only on this switch", vbs: acc})

	link := cat([]byte("InR-"), z4, cb)
	ai := idxStr(link)
	steps = append(steps, scStep{title: "Allow management stations to poll with this community (snmpTargetAddrTable InR- + mask)", required: true,
		vbs: []snmpx.SetVB{
			vbOid(scTargetAddr+".2."+ai, scUDPDomain),
			vbOctet(scTargetAddr+".3."+ai, []byte{0, 0, 0, 0, 0, 161}),
			vbInt(scTargetAddr+".4."+ai, 1500),
			vbInt(scTargetAddr+".5."+ai, 3),
			vbOctet(scTargetAddr+".6."+ai, padTo(tag, 48)),
			vbOctet(scTargetAddr+".7."+ai, link),
			vbInt(scTargetAddr+".8."+ai, 3),
			vbOctet(scTargetAddrExt+".1."+ai, []byte{0, 0, 0, 0, 0xFF, 0xFF}),
			vbInt(scTargetAddrExt+".2."+ai, 484),
			vbInt(scTargetAddr+".9."+ai, 4),
		}})
	return steps, nil
}

// ---- community modify: its access row only ----
func planModifyCommunity(r map[string]any) ([]scStep, error) {
	name, err := communityName(r)
	if err != nil {
		return nil, err
	}
	vGroup := cat([]byte("V_SNR-"), latin1Of(name), make([]byte, 4))
	readV, writeV := communityViews(r)
	ag := idxStr(cat([]byte{byte(len(vGroup))}, vGroup, []byte{0, 2, 1}))
	return []scStep{{title: "Update community access mode and view (vacmAccessTable)", vbs: []snmpx.SetVB{
		vbInt(scVacmAccess+".4."+ag, 1),
		vbOctet(scVacmAccess+".5."+ag, latin1Of(readV)),
		vbOctet(scVacmAccess+".6."+ag, latin1Of(writeV)),
		vbOctet(scVacmAccess+".7."+ag, latin1Of(readV)),
		vbInt(scVacmAccess+".8."+ag, 3),
	}}}, nil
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

// nativeTag: "TR-" + 8 zero bytes + each IP octet as 8 big-endian bytes + the security name.
func nativeTag(ip, secName []byte) []byte {
	out := cat([]byte("TR-"), make([]byte, 8))
	for _, o := range ip {
		out = append(out, 0, 0, 0, 0, 0, 0, 0, o)
	}
	return append(out, secName...)
}

func (b *scBundle) planAddRecipient(r map[string]any) ([]scStep, error) {
	ipBuf, err := ipv4Packed(prop(r, "ip"))
	if err != nil {
		return nil, err
	}
	ip := idxStr(ipBuf)
	port := jsParseInt(String(or(prop(r, "port"), 162.0)))
	if !(port >= 1 && port <= 65535) {
		return nil, Fail("UDP port must be 1-65535.")
	}
	ntype := or(prop(r, "ntype"), "trap")
	ver := or(prop(r, "version"), "2c")
	vk, _ := scKeyOf(ver)
	mpsm, known := addVersions[vk]
	if !known {
		return nil, Fail("Unknown SNMP version.")
	}
	v1or2 := ver == "1" || ver == "2c"
	if ntype == "inform" && ver == "1" {
		return nil, Fail("SNMPv1 cannot send informs. Choose traps or SNMPv2c/v3.")
	}
	var secName []byte
	level := 1
	if v1or2 {
		c, _ := textOr(prop(r, "community"))
		secName = latin1Of(c)
		if len(secName) == 0 {
			return nil, Fail("Enter the community string the switch should use in notifications.")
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
			return nil, Fail("Enter the SNMPv3 user the switch should use (it must already exist on the switch).")
		}
	}
	timeout, retries := 0, 0
	if ntype == "inform" {
		timeout = int(jsRound(jsParseFloat(String(or(prop(r, "timeout"), 15.0))) * 100))
		retries = int(jsParseInt(String(or(prop(r, "retries"), 3.0))))
	}

	name := cat([]byte("TR-"), ipBuf)
	idx := idxStr(name)
	tag := nativeTag(ipBuf, secName)
	mp, sm := mpsm[0], mpsm[1]

	for _, t := range []struct {
		base string
		col  string
	}{{scTargetAddr, ".9."}, {scTargetParams, ".7."}, {scNotify, ".5."}} {
		vbs, err := b.get([]string{t.base + t.col + idx})
		if err == nil && len(vbs) > 0 && vbs[0].Value != nil && !valInt(vbs[0].Value).null {
			return nil, Fail("A recipient row for " + ip + " already exists. Remove it first.")
		}
	}
	for _, row := range tableRows(b.walk(scTargetAddr), scTargetAddr) {
		if !row.has(3) {
			continue
		}
		ta := valBytes(row.cols[3])
		if bytes.Equal(sliceBytes(ta, 0, 4), ipBuf) {
			at := func(i int) int {
				if i < len(ta) {
					return int(ta[i])
				}
				return 0
			}
			return nil, Fail("The switch already has a target row for " + ip + " (port " + itoa(at(4)<<8|at(5)) + "). Remove it first.")
		}
	}

	p := int(port)
	taddr := cat(ipBuf, []byte{byte(p >> 8), byte(p)})
	pSec := secName
	if v1or2 {
		pSec = name
	}
	nt := 2
	if ntype == "trap" {
		nt = 1
	}
	var steps []scStep
	if v1or2 {
		// "snmp-server host" maps the recipient's security name to
		// v1v2SuperGroup, and .253 (4.1.9.92) sends traps only to a target
		// made after that mapping exists (lab, 17 Dec 2026).
		gi := lenIdx([]int{sm}, pSec)
		if vbs, err := b.get([]string{scVacmS2G + ".5." + gi}); err != nil || len(vbs) == 0 || vbs[0].Value == nil || valInt(vbs[0].Value).null {
			steps = append(steps, scStep{title: "Map the recipient to the notification group (vacmSecurityToGroupTable)", required: true,
				vbs: []snmpx.SetVB{vbOctet(scVacmS2G+".3."+gi, []byte(trapGroup)), vbInt(scVacmS2G+".4."+gi, 3), vbInt(scVacmS2G+".5."+gi, 4)}})
		}
	}
	steps = append(steps, []scStep{
		{title: "Create the security parameters row (snmpTargetParamsTable)", required: true, vbs: []snmpx.SetVB{
			vbInt(scTargetParams+".2."+idx, mp), vbInt(scTargetParams+".3."+idx, sm),
			vbOctet(scTargetParams+".4."+idx, pSec), vbInt(scTargetParams+".5."+idx, level),
			vbInt(scTargetParams+".6."+idx, 3), vbInt(scTargetParams+".7."+idx, 4)}},
		{title: "Create the target address row (snmpTargetAddrTable)", required: true, vbs: []snmpx.SetVB{
			vbOid(scTargetAddr+".2."+idx, scUDPDomain), vbOctet(scTargetAddr+".3."+idx, taddr),
			vbInt(scTargetAddr+".4."+idx, timeout), vbInt(scTargetAddr+".5."+idx, retries),
			vbOctet(scTargetAddr+".6."+idx, tag), vbOctet(scTargetAddr+".7."+idx, name),
			vbInt(scTargetAddr+".8."+idx, 3),
			// The two extension rows "snmp-server host" makes beside the
			// target row: no address mapping, no mask, MMS 484. Without
			// them the row differs from the one the CLI makes.
			vbOctet(scRlTargetAddrExt+".1."+idx, []byte{}),
			vbOctet(scTargetAddrExt+".1."+idx, []byte{}), vbInt(scTargetAddrExt+".2."+idx, 484),
			vbInt(scTargetAddr+".9."+idx, 4)}},
		{title: "Create the notification row (snmpNotifyTable)", required: true, vbs: []snmpx.SetVB{
			vbOctet(scNotify+".2."+idx, tag), vbInt(scNotify+".3."+idx, nt),
			vbInt(scNotify+".4."+idx, 3), vbInt(scNotify+".5."+idx, 4)}},
	}...)
	if v1or2 {
		engine := b.engineID()
		cvb := []snmpx.SetVB{vbOctet(scCommunity+".2."+idx, secName), vbOctet(scCommunity+".3."+idx, pSec)}
		if len(engine) > 0 {
			cvb = append(cvb, vbOctet(scCommunity+".4."+idx, engine))
		}
		cvb = append(cvb, vbOctet(scCommunity+".5."+idx, []byte{}), vbOctet(scCommunity+".6."+idx, tag),
			vbInt(scCommunity+".7."+idx, 3), vbInt(scCommunity+".8."+idx, 4))
		steps = append(steps, scStep{title: "Create the community mapping row (snmpCommunityTable)", required: true, vbs: cvb})
	}
	return steps, nil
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
			steps = append(steps, scStep{title: "Remove the security parameters row (snmpTargetParamsTable)",
				required: rowAt(paramRows, pIdx) != nil, vbs: destroy(scTargetParams + ".7." + pIdx)})
			// The group mapping planAddRecipient (or "snmp-server host")
			// made for a v1/v2c recipient goes last.
			if p := rowAt(paramRows, pIdx); p != nil && p.has(3) && p.has(4) {
				sm, sec := valInt(p.cols[3]), valBytes(p.cols[4])
				if k, ok := sm.key(); ok && (k == 1 || k == 2) && bytes.HasPrefix(sec, []byte("TR-")) {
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
func (b *scBundle) planDeleteCommunity(key map[string]any) ([]scStep, error) {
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
			gb := bufOf(gc.idx)
			for _, sn := range secs {
				if bytes.Contains(gb, sn) {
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
			if groups[g] && !shared[g] {
				steps = append(steps, scStep{title: "Remove group access (vacmAccessTable, " + g + ")",
					vbs: destroy(scVacmAccess + ".9." + joinIdx(ac.idx))})
			}
		}
		for _, gc := range s2gToDel {
			steps = append(steps, scStep{title: "Remove security-to-group mapping (vacmSecurityToGroupTable)",
				vbs: destroy(scVacmS2G + ".5." + joinIdx(gc.idx))})
		}
		for _, ar := range tableRows(b.walk(scTargetAddr), scTargetAddr) {
			nm := bufOf(ar.idx)
			pfx := -1
			if latin1Str(sliceBytes(nm, 0, 4)) == "InR-" {
				pfx = 4
			} else if latin1Str(sliceBytes(nm, 0, 6)) == "InV6R-" {
				pfx = 6
			}
			if pfx >= 0 && bytes.Equal(sliceBytes(nm, pfx+4, len(nm)), name) {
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
func (r *R) SnmpConfigApply(action string, body map[string]any) (out M, known bool, err error) {
	b := &scBundle{r: r}
	cfg, key := obj(body["cfg"]), obj(body["key"])
	var steps []scStep
	switch action {
	case "target-row-delete-apply":
		oid := String(or(prop(key, "destroyOid"), ""))
		if !strings.HasPrefix(oid, "1.3.6.1.6.3.12.1.2.1.9.") {
			return nil, true, Fail("Invalid target-row reference.")
		}
		e := r.SetVarbinds(vbInt(oid, 6))
		entry := M{"title": "Remove malformed target row", "ok": e == nil, "detail": "destroyed"}
		if e != nil {
			entry["detail"] = e.Error()
		}
		return M{"applied": M{"ok": e == nil, "log": L{entry}}}, true, nil
	case "status-set-apply":
		steps, err = planSetSystem(cfg)
	case "recipient-add-apply":
		steps, err = b.planAddRecipient(cfg)
	case "recipient-delete-apply":
		steps, err = b.planDeleteRecipient(key)
	case "community-modify-apply":
		steps, err = planModifyCommunity(cfg)
	case "community-add-apply":
		steps, err = b.planAddCommunity(cfg)
	case "community-delete-apply":
		steps, err = b.planDeleteCommunity(key)
	case "group-add-apply":
		steps, err = b.planAddGroup(cfg)
	case "group-modify-apply":
		steps, err = b.planModifyGroup(cfg)
	case "user-delete-apply":
		steps, err = b.planDeleteUser(key)
	default:
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	return M{"applied": b.applyPlan(steps)}, true, nil
}
