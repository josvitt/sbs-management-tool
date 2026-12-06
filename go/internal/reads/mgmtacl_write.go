package reads

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// switch-mgmt-acl.js writes: the management access list's rules, lists and
// the list in use, with the lock-out guard (a change is refused when the
// list in use would then deny SNMP from this app's own address).

const (
	mngEnable = mngACL + ".2.0"
	mngActive = mngACL + ".3.0"
)

var serviceCode = map[string]int{"any": 0, "telnet": 1, "snmp": 2, "http": 3, "https": 4, "ssh": 5}

func ruleOID(col int, list string, priority int) string {
	return mngRules + "." + itoa(col) + "." + NameIndex(list) + "." + itoa(priority)
}

var listNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)

func checkListName(name any) (string, error) {
	n := ""
	if name != nil {
		n = jsTrim(String(name))
	}
	if !listNameRe.MatchString(n) {
		return "", Fail("A list name must be 1 to 32 letters, digits, dots, dashes or underscores.")
	}
	return n, nil
}

// aclRule is a rule in the switch's terms (checkRule's answer, or a rule
// read back).
type aclRule struct {
	priority             int
	action, service      string
	family, address      string
	prefix               *float64
	ifIndex, portIfIndex float64
}

var prefixRe = regexp.MustCompile(`^(.+)/(\d{1,3})$`)

func checkRule(r map[string]any) (aclRule, error) {
	var out aclRule
	switch r["action"] {
	case "deny", "permit":
		out.action = r["action"].(string)
	default:
		return out, Fail("The action must be permit or deny.")
	}
	service := "any"
	if Truthy(r["service"]) {
		service = String(r["service"])
	}
	if _, ok := serviceCode[service]; !ok {
		return out, Fail("The service must be any, telnet, snmp, http, https or ssh.")
	}
	out.service = service
	address := jsTrim(strOr(r["address"]))
	var prefix *float64
	if r["prefix"] != nil && r["prefix"] != "" {
		p := Number(r["prefix"])
		prefix = &p
	}
	if m := prefixRe.FindStringSubmatch(address); m != nil {
		address = m[1]
		p, _ := strconv.ParseFloat(m[2], 64)
		prefix = &p
	}
	family := "ipv4"
	if address != "" {
		if isIPv4(address) {
			family = "ipv4"
		} else if isIPv6(address) {
			family = "ipv6"
		} else {
			return out, Fail(address + " is not a valid IPv4 or IPv6 address.")
		}
		mx := 32.0
		if family == "ipv6" {
			mx = 128
		}
		if prefix == nil {
			prefix = &mx
		}
		if !isWhole(*prefix) || *prefix < 0 || *prefix > mx {
			return out, Fail("The prefix length must be 0 to " + NumStr(mx) + ".")
		}
	} else {
		prefix = nil
	}
	port := nanZero(Number(r["portIfIndex"]))
	if port < 0 || !isWhole(port) {
		return out, Fail("That port is not a valid interface.")
	}
	out.family, out.address, out.prefix, out.portIfIndex = family, address, prefix, port
	return out, nil
}

func ruleFrom(m M) aclRule {
	r := aclRule{priority: int(Number(m["priority"])), action: String(m["action"]), service: String(m["service"]),
		family: String(m["family"]), address: String(m["address"]), ifIndex: Number(m["ifIndex"]), portIfIndex: Number(m["portIfIndex"])}
	if m["prefix"] != nil {
		p := Number(m["prefix"])
		r.prefix = &p
	}
	return r
}

func (r *R) rulesOf(list string) ([]aclRule, error) {
	all, err := r.ReadMgmtRules()
	if err != nil {
		return nil, err
	}
	var out []aclRule
	for _, x := range all {
		if m := x.(M); m["list"] == list {
			out = append(out, ruleFrom(m))
		}
	}
	return out, nil
}

func addrBits(fam, a string) string {
	var bytes []int
	if fam == "ipv4" {
		for _, p := range strings.Split(a, ".") {
			n, _ := strconv.Atoi(p)
			bytes = append(bytes, n)
		}
	} else {
		bytes = ipv6Groups(a)
	}
	var sb strings.Builder
	for _, b := range bytes {
		s := strconv.FormatInt(int64(b), 2)
		sb.WriteString(strings.Repeat("0", max(0, 8-len(s))) + s)
	}
	return sb.String()
}

func addressMatches(rule aclRule, ip string) bool {
	if rule.address == "" {
		return true
	}
	fam := ""
	if isIPv4(ip) {
		fam = "ipv4"
	} else if isIPv6(ip) {
		fam = "ipv6"
	}
	if fam != rule.family {
		return false
	}
	p := 32.0
	if fam == "ipv6" {
		p = 128
	}
	if rule.prefix != nil {
		p = *rule.prefix
	}
	cut := func(s string) string {
		if int(p) < len(s) {
			return s[:max(0, int(p))]
		}
		return s
	}
	return cut(addrBits(fam, ip)) == cut(addrBits(fam, rule.address))
}

func permitsApp(rules []aclRule, ip string) bool {
	sorted := append([]aclRule{}, rules...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].priority < sorted[j].priority })
	for _, r := range sorted {
		if r.service != "any" && r.service != "snmp" {
			continue
		}
		if !addressMatches(r, ip) {
			continue
		}
		if r.action == "deny" {
			return false
		}
		if r.ifIndex != 0 || r.portIfIndex != 0 {
			continue
		}
		return true
	}
	return false
}

// getString is switch-mgmt-acl.js getString: the value as text, or nil.
func (r *R) getString(oid string) *string {
	vb := r.GetOne(oid)
	if vb == nil {
		return nil
	}
	s := String(vb.Value)
	return &s
}

func strIs(p *string, s string) bool { return p != nil && *p == s }

func (r *R) aclGuard(app *string, list string, after []aclRule) error {
	enabled := r.Int(mngEnable)
	active := r.getString(mngActive)
	if !IntIs(enabled, 1) || !strIs(active, list) {
		return nil
	}
	if app == nil {
		return Fail("The list " + list + " is in use and this app could not work out its own address, so it will not change it.")
	}
	if !permitsApp(after, *app) {
		return Fail("That would stop this app reaching the switch: " + list + " is the list in use and would then deny SNMP from " + *app + ".")
	}
	return nil
}

func prefixToMask(p int) string {
	bits := strings.Repeat("1", p) + strings.Repeat("0", 32-p)
	parts := make([]string, 4)
	for i := 0; i < 4; i++ {
		n, _ := strconv.ParseInt(bits[i*8:i*8+8], 2, 32)
		parts[i] = itoa(int(n))
	}
	return strings.Join(parts, ".")
}

// AddMgmtRule is addRule.
func (r *R) AddMgmtRule(list any, rule any, app *string) (M, error) {
	name, err := checkListName(list)
	if err != nil {
		return nil, err
	}
	rm, _ := rule.(map[string]any)
	if rm == nil {
		rm = map[string]any{}
	}
	ru, err := checkRule(rm)
	if err != nil {
		return nil, err
	}
	mine, err := r.rulesOf(name)
	if err != nil {
		return nil, err
	}
	var priority float64
	if rm["priority"] != nil && rm["priority"] != "" {
		priority = Number(rm["priority"])
	} else if len(mine) > 0 {
		hi := math.Inf(-1)
		for _, x := range mine {
			hi = math.Max(hi, float64(x.priority))
		}
		priority = hi + 1
	} else {
		priority = 1
	}
	if !isWhole(priority) || priority < 1 || priority > 65535 {
		return nil, Fail("The priority must be 1 to 65535.")
	}
	pr := int(priority)
	for _, x := range mine {
		if x.priority == pr {
			return nil, Fail(name + " already has a rule with priority " + itoa(pr) + ".")
		}
	}
	ru.priority = pr
	if err := r.aclGuard(app, name, append(append([]aclRule{}, mine...), ru)); err != nil {
		return nil, err
	}
	v4 := ru.family == "ipv4"
	var bytes []int
	switch {
	case ru.address == "" && v4:
		bytes = []int{0, 0, 0, 0}
	case ru.address == "":
		bytes = make([]int, 16)
	case v4:
		for _, p := range strings.Split(ru.address, ".") {
			n, _ := strconv.Atoi(p)
			bytes = append(bytes, n)
		}
	default:
		bytes = ipv6Groups(ru.address)
	}
	mask := "255.255.255.255"
	if v4 && ru.address != "" {
		mask = prefixToMask(int(*ru.prefix))
	}
	o := func(c int) string { return ruleOID(c, name, pr) }
	fam, act, pl := 1, 0, 32
	if !v4 {
		fam = 2
	}
	if ru.action == "deny" {
		act = 1
	}
	if ru.address != "" {
		pl = int(*ru.prefix)
	}
	pdu := []SetVBAlias{
		G(o(3), 0), I(o(4), fam), OCT(o(5), intsToBytes(bytes)), {OID: o(6), Type: 64, Value: mask},
		I(o(7), serviceCode[ru.service]), I(o(8), act), I(o(10), pl), G(o(11), int(ru.portIfIndex)), I(o(9), RowCreateAndGo),
	}
	t, err := r.TryForms([]Form{{"all columns and createAndGo", [][]SetVBAlias{pdu}}},
		func() (bool, error) { return IntIs(r.Int(o(9)), RowActive), nil },
		func() {
			if r.Int(o(9)) != nil {
				_ = r.SetVarbinds(I(o(9), RowDestroy))
			}
		}, false)
	if err != nil {
		return nil, Fail("The switch did not add the rule. " + err.Error())
	}
	return M{"list": name, "priority": pr, "via": t.Via}, nil
}

// DeleteMgmtRule is deleteRule.
func (r *R) DeleteMgmtRule(list, priority any, app *string) (M, error) {
	name, err := checkListName(list)
	if err != nil {
		return nil, err
	}
	p := Number(priority)
	if priority == nil {
		p = math.NaN()
	}
	mine, err := r.rulesOf(name)
	if err != nil {
		return nil, err
	}
	found := false
	var after []aclRule
	for _, x := range mine {
		if float64(x.priority) == p {
			found = true
		} else {
			after = append(after, x)
		}
	}
	if !found {
		return nil, Fail(name + " has no rule with priority " + str(priority) + ".")
	}
	if err := r.aclGuard(app, name, after); err != nil {
		return nil, err
	}
	o := ruleOID(9, name, int(p))
	if err := r.SetVarbinds(I(o, RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(o) != nil {
		return nil, Fail("The switch still lists that rule after removing it.")
	}
	return M{"list": name, "removed": p}, nil
}

// DeleteMgmtList is deleteList.
func (r *R) DeleteMgmtList(list any) (M, error) {
	name, err := checkListName(list)
	if err != nil {
		return nil, err
	}
	enabled := r.Int(mngEnable)
	active := r.getString(mngActive)
	if strIs(active, name) && IntIs(enabled, 1) {
		return nil, Fail(name + " is the list in use. Turn it off first.")
	}
	mine, err := r.rulesOf(name)
	if err != nil {
		return nil, err
	}
	if len(mine) == 0 {
		return nil, Fail("There is no list called " + name + ".")
	}
	for _, x := range mine {
		if err := r.SetVarbinds(I(ruleOID(9, name, x.priority), RowDestroy)); err != nil {
			return nil, err
		}
	}
	left, err := r.rulesOf(name)
	if err != nil {
		return nil, err
	}
	if len(left) > 0 {
		return nil, Fail("The switch still lists " + itoa(len(left)) + " rule(s) of " + name + " after deleting it.")
	}
	return M{"deleted": name, "rules": len(mine)}, nil
}

// SetActiveMgmtList is setActiveList: a list in use, or none (”).
func (r *R) SetActiveMgmtList(list any, app *string) (M, error) {
	name := ""
	if Truthy(list) {
		n, err := checkListName(list)
		if err != nil {
			return nil, err
		}
		name = n
	}
	if name != "" {
		mine, err := r.rulesOf(name)
		if err != nil {
			return nil, err
		}
		if len(mine) == 0 {
			return nil, Fail("There is no list called " + name + ".")
		}
		if app == nil {
			return nil, Fail("This app could not work out its own address, so it will not put a list in use.")
		}
		if !permitsApp(mine, *app) {
			return nil, Fail("That would stop this app reaching the switch: " + name + " does not permit SNMP from " + *app + ". Add a rule that does first.")
		}
		beforeActive := r.getString(mngActive)
		beforeEnabled := r.Int(mngEnable)
		_, err = r.TryForms([]Form{{"active name, then enable", [][]SetVBAlias{{OCT(mngActive, name)}, {I(mngEnable, 1)}}}},
			func() (bool, error) { return strIs(r.getString(mngActive), name) && IntIs(r.Int(mngEnable), 1), nil },
			func() {
				was := ""
				if beforeActive != nil {
					was = *beforeActive
				}
				_ = r.SetVarbinds(OCT(mngActive, was))
				if beforeEnabled != nil {
					_ = r.SetVarbinds(I(mngEnable, int(*beforeEnabled)))
				}
			}, false)
		if err != nil {
			return nil, Fail("The switch did not put " + name + " in use. " + err.Error())
		}
		return M{"active": name, "enabled": true}, nil
	}
	if err := r.SetVarbinds(OCT(mngActive, "")); err != nil {
		return nil, err
	}
	_ = r.SetVarbinds(I(mngEnable, 2))
	if now := r.getString(mngActive); now != nil && *now != "" {
		return nil, Fail("The switch still has " + *now + " in use.")
	}
	return M{"active": "", "enabled": IntIs(r.Int(mngEnable), 1)}, nil
}
