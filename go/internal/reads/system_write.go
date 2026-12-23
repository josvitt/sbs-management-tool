package reads

import (
	"encoding/hex"
	"math"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// switch-system.js writes: time zone, summer time, SNTP, the clock, local
// users, management services and auto-provisioning.

// strOr is String(v || ”).
func strOr(v any) string {
	if !Truthy(v) {
		return ""
	}
	return String(v)
}

// str is String(v), with undefined (a missing JSON key) as "undefined".
func str(v any) string {
	if v == nil {
		return "undefined"
	}
	return String(v)
}

// isIPv4 and isIPv6 are net.isIPv4 and net.isIPv6.
func isIPv4(s string) bool { return ipv4Re.MatchString(s) }
func isIPv6(s string) bool {
	if !strings.Contains(s, ":") {
		return false
	}
	a, err := netip.ParseAddr(s)
	return err == nil && a.Is6()
}

func sysOID(name string) string {
	for _, kv := range systemScalars {
		if kv.Name == name {
			return kv.OID
		}
	}
	panic("no system scalar " + name)
}

// stringIndex is length, '.', the bytes ("0."
// for an empty string).
func strIndex(s string) string {
	b := []byte(s)
	parts := make([]string, len(b))
	for i, c := range b {
		parts[i] = itoa(int(c))
	}
	return itoa(len(b)) + "." + strings.Join(parts, ".")
}

var offsetRe = regexp.MustCompile(`^([+-]?)(\d{1,2}):?(\d{2})$`)

func normaliseOffset(offset any) (string, error) {
	m := offsetRe.FindStringSubmatch(jsTrim(strOr(offset)))
	if m == nil {
		return "", Fail("The time zone offset must look like +01:00 or -07:00.")
	}
	h, _ := strconv.Atoi(m[2])
	min, _ := strconv.Atoi(m[3])
	if h > 14 || min > 59 || min%15 != 0 {
		return "", Fail("The time zone offset must be between -12:00 and +14:00, in steps of 15 minutes.")
	}
	sign := "+"
	if m[1] == "-" {
		sign = "-"
	}
	if sign == "-" && h > 12 {
		return "", Fail("The time zone offset must be between -12:00 and +14:00.")
	}
	return sign + pad2(h) + ":" + pad2(min), nil
}

func pad2(n int) string {
	s := itoa(n)
	if len(s) < 2 {
		return "0" + s
	}
	return s
}

var zoneCodeRe = regexp.MustCompile(`^[A-Za-z]{1,4}$`)

// SetTimeZone is setTimeZone.
func (r *R) SetTimeZone(offset, code any) (M, error) {
	off, err := normaliseOffset(offset)
	if err != nil {
		return nil, err
	}
	set := []string{off}
	out := M{"zoneOffset": off}
	if code != nil {
		c := jsTrim(String(code))
		if c != "" && !zoneCodeRe.MatchString(c) {
			return nil, Fail("The time zone name must be 1 to 4 letters, such as MST.")
		}
		set = append(set, c)
		out["zoneCode"] = c
	}
	pdu := []string{sysOID("zoneOffset"), sysOID("zoneCode")}
	list := make([]SetVBAlias, 0, 2)
	for i, v := range set {
		list = append(list, OCT(pdu[i], v))
	}
	if err := r.SetVarbinds(list...); err != nil {
		return nil, err
	}
	return out, nil
}

// ---- summer time ----

type dstRuleSet struct{ start, end dstPt }

var dstTimeRe = regexp.MustCompile(`^(\d{1,2}):(\d\d)$`)

func field(v any, k string) any {
	if m, ok := v.(map[string]any); ok {
		return m[k]
	}
	return nil
}

func checkDstPoint(p any, which string) (dstPt, error) {
	week, day, month := Number(field(p, "week")), Number(field(p, "day")), Number(field(p, "month"))
	if field(p, "week") == nil {
		week = math.NaN()
	}
	t := jsTrim(strOr(field(p, "time")))
	if !(week == 1 || week == 2 || week == 3 || week == 4 || week == 6) {
		return dstPt{}, Fail("The " + which + " week must be first, second, third, fourth or last.")
	}
	if !(day >= 1 && day <= 7) {
		return dstPt{}, Fail("The " + which + " day must be Sunday to Saturday.")
	}
	if !(month >= 1 && month <= 12) {
		return dstPt{}, Fail("The " + which + " month must be January to December.")
	}
	m := dstTimeRe.FindStringSubmatch(t)
	if m == nil {
		return dstPt{}, Fail("The " + which + " time must look like 02:00.")
	}
	hh, _ := strconv.Atoi(m[1])
	mm, _ := strconv.Atoi(m[2])
	if hh > 23 || mm > 59 {
		return dstPt{}, Fail("The " + which + " time must look like 02:00.")
	}
	h := m[1]
	if len(h) < 2 {
		h = "0" + h
	}
	return dstPt{int(week), int(day), int(month), h + ":" + m[2]}, nil
}

// bytesStr is String(buffer-or-null).
func bytesStr(b []byte) string {
	if b == nil {
		return "null"
	}
	return String(b)
}

// SetSummerTime is setSummerTime: { on, preset } or { on, start, end,
// offsetMin, code }.
func (r *R) SetSummerTime(b map[string]any) (M, error) {
	mode, start0, end0 := sysOID("dstMode"), sysOID("dstStart"), sysOID("dstEnd")
	offOID, codeOID := sysOID("dstOffset"), sysOID("dstCode")
	if !Truthy(b["on"]) {
		if err := r.SetVarbinds(I(mode, 3)); err != nil {
			return nil, err
		}
		if !IntIs(r.Int(mode), 3) {
			return nil, Fail("The switch still has summer time on.")
		}
		return M{"mode": "none"}, nil
	}
	if b["dates"] != nil {
		return r.setSummerDates(b)
	}
	var rule dstRuleSet
	if Truthy(b["preset"]) {
		found := false
		for _, p := range dstPresets {
			if p.name == String(b["preset"]) {
				rule, found = dstRuleSet{p.start, p.end}, true
			}
		}
		if !found {
			return nil, Fail("The summer time rule must be eu, usa or a start and end.")
		}
	} else {
		s, err := checkDstPoint(b["start"], "start")
		if err != nil {
			return nil, err
		}
		e, err := checkDstPoint(b["end"], "end")
		if err != nil {
			return nil, err
		}
		rule = dstRuleSet{s, e}
	}
	offset := 60.0
	if b["offsetMin"] != nil && b["offsetMin"] != "" {
		offset = Number(b["offsetMin"])
	}
	if !isWhole(offset) || offset < 1 || offset > 1440 {
		return nil, Fail("The summer time offset must be 1 to 1440 minutes.")
	}
	code := ""
	if b["code"] != nil {
		code = jsTrim(String(b["code"]))
	}
	if code != "" && !zoneCodeRe.MatchString(code) {
		return nil, Fail("The summer time name must be 1 to 4 letters, such as MDT.")
	}
	start, end := rule.start.text(), rule.end.text()
	wasMode, wasStart, wasEnd, wasOffset := r.Int(mode), r.GetBytes(start0), r.GetBytes(end0), r.Int(offOID)
	r.GetBytes(codeOID)
	steps := [][]SetVBAlias{{I(mode, 1)}, {OCT(start0, start)}, {OCT(end0, end)}, {I(offOID, int(offset))}, {OCT(codeOID, code)}}
	readsBack := func() (bool, error) {
		if !IntIs(r.Int(mode), 1) || bytesStr(r.GetBytes(start0)) != start || bytesStr(r.GetBytes(end0)) != end ||
			!IntIs(r.Int(offOID), offset) {
			return false, nil
		}
		c := r.GetBytes(codeOID)
		return String(c) == code, nil
	}
	undo := func() {
		if IntIs(wasMode, 1) && wasStart != nil && wasEnd != nil {
			off := 60
			if wasOffset != nil && *wasOffset != 0 {
				off = int(*wasOffset)
			}
			for _, pdu := range [][]SetVBAlias{{I(mode, 1)}, {OCT(start0, wasStart)}, {OCT(end0, wasEnd)}, {I(offOID, off)}} {
				_ = r.SetVarbinds(pdu...)
			}
		} else if wasMode != nil {
			_ = r.SetVarbinds(I(mode, int(*wasMode)))
		}
	}
	t, err := r.TryForms([]Form{{"one value per SET, mode first", steps}}, readsBack, undo, false)
	if err != nil {
		return nil, Fail("The switch did not take the summer time rule. " + err.Error())
	}
	return M{"mode": "recurring", "start": start, "end": end, "offsetMin": offset, "code": code, "via": t.Via}, nil
}

// SetSntp is setSntp.
func (r *R) SetSntp(on bool) (M, error) {
	v := 2
	if on {
		v = 1
	}
	if err := r.SetVarbinds(I(sysOID("sntpUnicast"), v)); err != nil {
		return nil, err
	}
	return M{"unicast": on}, nil
}

// ---- SNTP servers ----

// parseHexPrefix is parseInt(g, 16): the leading hex digits, NaN for none.
func parseHexPrefix(g string) float64 {
	g = jsTrim(g)
	neg := false
	if strings.HasPrefix(g, "-") || strings.HasPrefix(g, "+") {
		neg = g[0] == '-'
		g = g[1:]
	}
	if len(g) > 1 && (g[:2] == "0x" || g[:2] == "0X") {
		g = g[2:]
	}
	n, i := 0.0, 0
	for ; i < len(g); i++ {
		c := g[i]
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		default:
			goto done
		}
		n = n*16 + float64(d)
	}
done:
	if i == 0 {
		return math.NaN()
	}
	if neg {
		return -n
	}
	return n
}

// ipv6Groups is the JavaScript ipv6 expansion (sntpServerIndex, ipv6Bytes):
// the groups' bytes, n >> 8 and n & 255 of each parseInt(g, 16).
func ipv6Groups(a string) []int {
	var head, tail string
	hasTail := strings.Contains(a, "::")
	if hasTail {
		parts := strings.Split(a, "::")
		head, tail = parts[0], parts[1]
	} else {
		head = a
	}
	parts := func(x string) []string {
		if x == "" {
			return nil
		}
		return strings.Split(x, ":")
	}
	h, t := parts(head), parts(tail)
	groups := h
	if hasTail {
		groups = append(append(append([]string{}, h...), repeatStr("0", 8-len(h)-len(t))...), t...)
	}
	var out []int
	for _, g := range groups {
		n := parseHexPrefix(g)
		var v int32
		if !math.IsNaN(n) {
			v = int32(int64(n))
		}
		out = append(out, int(v>>8), int(v&255))
	}
	return out
}

func repeatStr(s string, n int) []string {
	if n < 0 {
		n = 0
	}
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func sntpServerIndex(address string) string {
	a := jsTrim(address)
	if isIPv4(a) {
		return "1.4." + a
	}
	if isIPv6(a) {
		return "2.16." + joinInts(ipv6Groups(a), ".")
	}
	return "16." + strIndex(a)
}

var (
	digitsDotsRe = regexp.MustCompile(`^[\d.]+$`)
	hostNameRe   = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*\.?$`)
)

func checkSntpServer(address any) (string, error) {
	a := jsTrim(strOr(address))
	if a == "" {
		return "", Fail("Enter a time server address or host name.")
	}
	if isIPv6(a) {
		return "", Fail("IPv6 time servers are not supported here yet. Use an IPv4 address or a host name.")
	}
	if isIPv4(a) {
		first, _ := strconv.Atoi(strings.Split(a, ".")[0])
		if first == 0 || first >= 224 || a == "255.255.255.255" {
			return "", Fail(a + " is not a valid time server address.")
		}
		return a, nil
	}
	if digitsDotsRe.MatchString(a) {
		return "", Fail(a + " is not a valid IPv4 address.")
	}
	if utf16Len(a) > 158 || !hostNameRe.MatchString(a) {
		return "", Fail(a + " is not a valid host name.")
	}
	return strings.TrimSuffix(a, "."), nil
}

func utf16Len(s string) int {
	n := 0
	for _, c := range s {
		if c >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func sntpOID(col int, address string) string {
	return sntpServers + "." + itoa(col) + "." + sntpServerIndex(address)
}

// AddSntpServer is addSntpServer.
// keyID, when given, is the authentication key the server signs with (0 for none).
func (r *R) AddSntpServer(address, keyID any) (M, error) {
	a, err := checkSntpServer(address)
	if err != nil {
		return nil, err
	}
	key := 0
	if keyID != nil {
		if key, err = checkKeyID(keyID, true); err != nil {
			return nil, err
		}
	}
	if r.Int(sntpOID(10, a)) != nil {
		return nil, Fail(a + " is already a time server.")
	}
	t, err := r.TryForms([]Form{{"polled, key 0 and createAndGo", [][]SetVBAlias{{I(sntpOID(3, a), 1), G(sntpOID(9, a), key), I(sntpOID(10, a), RowCreateAndGo)}}}},
		func() (bool, error) { return IntIs(r.Int(sntpOID(10, a)), RowActive), nil },
		func() {
			if r.Int(sntpOID(10, a)) != nil {
				_ = r.SetVarbinds(I(sntpOID(10, a), RowDestroy))
			}
		}, false)
	if err != nil {
		return nil, Fail("The switch did not add " + a + ". " + err.Error())
	}
	return M{"server": a, "via": t.Via}, nil
}

// RemoveSntpServer is removeSntpServer.
func (r *R) RemoveSntpServer(address any) (M, error) {
	a := jsTrim(strOr(address))
	if a == "" {
		return nil, Fail("Enter a time server address or host name.")
	}
	if r.Int(sntpOID(10, a)) == nil {
		return nil, Fail(a + " is not a time server on this switch.")
	}
	if err := r.SetVarbinds(I(sntpOID(10, a), RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(sntpOID(10, a)) != nil {
		return nil, Fail("The switch still lists " + a + " after removing it.")
	}
	return M{"removed": a}, nil
}

var clockRe = regexp.MustCompile(`^20(\d\d)-(\d\d)-(\d\d)[ T](\d\d):(\d\d)(?::(\d\d))?$`)

// SetClock is setClock: local is the switch's local time, "YYYY-MM-DD hh:mm:ss".
func (r *R) SetClock(local any) (M, error) {
	m := clockRe.FindStringSubmatch(jsTrim(strOr(local)))
	if m == nil {
		return nil, Fail("The time must look like 2026-11-25 15:30:00.")
	}
	sec := m[6]
	if sec == "" {
		sec = "00"
	}
	v := m[3] + m[2] + m[1] + m[4] + m[5] + sec
	if err := r.SetVarbinds(OCT(sysOID("dateTime"), v)); err != nil {
		return nil, err
	}
	return M{"set": switchDateTime(v)}, nil
}

// ---- local users ----

var userNameRe = regexp.MustCompile(`^[A-Za-z0-9._@-]{1,20}$`)

func checkUserName(name any) (string, error) {
	n := strOr(name)
	if !userNameRe.MatchString(n) {
		return "", Fail("A user name is 1 to 20 letters, digits, dots, dashes, underscores or @.")
	}
	return n, nil
}

func checkPrivilege(priv any) (int, error) {
	n := Number(priv)
	if priv == nil {
		n = math.NaN()
	}
	if !(n == 1 || n == 7 || n == 15) {
		return 0, Fail("The privilege must be 1 (read-only), 7 (limited) or 15 (admin).")
	}
	return int(n), nil
}

func userOID(col int, name string) string { return users + "." + itoa(col) + "." + strIndex(name) }

func (r *R) guardLastAdmin(name string) error {
	list, err := r.readUsers()
	if err != nil {
		return err
	}
	var admins []M
	for _, u := range list {
		if m := u.(M); m["privilege"] != nil && Number(m["privilege"]) == 15 {
			admins = append(admins, m)
		}
	}
	if len(admins) == 1 && admins[0]["name"] == name {
		return Fail(name + " is the only admin (privilege 15). Add another admin first.")
	}
	return nil
}

// SetUserPrivilege is setUserPrivilege.
func (r *R) SetUserPrivilege(name, privilege any) (M, error) {
	n, err := checkUserName(name)
	if err != nil {
		return nil, err
	}
	pr, err := checkPrivilege(privilege)
	if err != nil {
		return nil, err
	}
	if pr != 15 {
		if err := r.guardLastAdmin(n); err != nil {
			return nil, err
		}
	}
	if err := r.SetVarbinds(I(userOID(3, n), pr)); err != nil {
		return nil, err
	}
	return M{"user": n, "privilege": pr}, nil
}

var passwordScalarNames = []string{"pwMinLength", "pwComplexity", "pwMinClasses", "pwRepeat", "pwNotName", "pwNotMaker", "pwNotSequence"}

var unswapI = regexp.MustCompile(`[1|!]`)

func unswap(t string) string {
	t = strings.ToLower(t)
	t = unswapI.ReplaceAllString(t, "i")
	t = strings.ReplaceAll(t, "0", "o")
	return strings.ReplaceAll(t, "$", "s")
}

var sequences = []string{"abcdefghijklmnopqrstuvwxyz", "01234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm"}

func reverse(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

func sequenceIn(pw string) string {
	low := strings.ToLower(pw)
	for i := 0; i+4 <= len(low); i++ {
		four := low[i : i+4]
		rev := reverse(four)
		for _, q := range sequences {
			if strings.Contains(q, four) || strings.Contains(q, rev) {
				return four
			}
		}
	}
	return ""
}

var (
	pwPrintableRe = regexp.MustCompile(`^[\x21-\x7e]+$`)
	classRes      = []*regexp.Regexp{regexp.MustCompile(`[a-z]`), regexp.MustCompile(`[A-Z]`), regexp.MustCompile(`[0-9]`), regexp.MustCompile(`[^A-Za-z0-9]`)}
	makerRe       = regexp.MustCompile(`cisco|ocsic`)
)

// longestRun is the longest run of one character.
func longestRun(s string) int {
	best, run := 0, 0
	for i := 0; i < len(s); i++ {
		if i > 0 && s[i] == s[i-1] {
			run++
		} else {
			run = 1
		}
		best = max(best, run)
	}
	return best
}

// checkPassword is checkPassword: the switch's own rules, so a password it
// would not take is refused with the reason.
func checkPassword(password any, name string, rules M) (string, error) {
	pw := ""
	if password != nil {
		pw = String(password)
	}
	if pw == "" {
		return "", Fail("Enter a password.")
	}
	if !pwPrintableRe.MatchString(pw) {
		return "", Fail("A password must be letters, digits and symbols, without spaces.")
	}
	if len(pw) > 64 {
		return "", Fail("A password must be at most 64 characters.")
	}
	min := math.Max(1, nanZero(Number(rules["minLength"])))
	if float64(len(pw)) < min {
		return "", Fail("A password must be at least " + NumStr(min) + " characters on this switch.")
	}
	if !Truthy(rules["complexity"]) {
		return pw, nil
	}
	classes := 0
	for _, re := range classRes {
		if re.MatchString(pw) {
			classes++
		}
	}
	if Truthy(rules["minClasses"]) && float64(classes) < Number(rules["minClasses"]) {
		return "", Fail("A password must mix at least " + String(rules["minClasses"]) + " of: lowercase letters, capitals, digits and symbols.")
	}
	if Truthy(rules["maxRepeat"]) {
		if float64(longestRun(pw)) >= Number(rules["maxRepeat"])+1 {
			return "", Fail("A password cannot have the same character more than " + String(rules["maxRepeat"]) + " times in a row.")
		}
	}
	low := strings.ToLower(pw)
	same := func(word string) bool { return low == word || low == reverse(word) }
	if Truthy(rules["notUserName"]) && name != "" && same(strings.ToLower(name)) {
		return "", Fail("A password cannot be the user name.")
	}
	if Truthy(rules["notMaker"]) && makerRe.MatchString(unswap(pw)) {
		return "", Fail("A password cannot contain cisco, even written with look-alike characters such as C!sc0.")
	}
	if Truthy(rules["notSequence"]) {
		if run := sequenceIn(pw); run != "" {
			i := strings.Index(low, run)
			return "", Fail("A password cannot have 4 characters in a row in counting or keyboard order, such as " + pw[i:i+4] + ".")
		}
	}
	if ex, ok := rules["excluded"].(L); ok {
		for _, w := range ex {
			if strings.Contains(low, strings.ToLower(String(w))) {
				return "", Fail("A password cannot contain " + String(w) + ", a word excluded on this switch.")
			}
		}
	}
	return pw, nil
}

func nanZero(f float64) float64 {
	if math.IsNaN(f) {
		return 0
	}
	return f
}

func (r *R) readPasswordRules() (M, error) {
	var kv []KV
	for _, n := range passwordScalarNames {
		kv = append(kv, KV{n, sysOID(n)})
	}
	s, err := r.GetScalars(kv, 15)
	if err != nil {
		return nil, err
	}
	ex, err := r.readExcludedWords()
	if err != nil {
		ex = L{}
	}
	return passwordRules(s, ex), nil
}

var errPasswordRefused = "The switch turned down this password: it breaks one of the switch’s password rules. Try another."

// storedPassword is one user's stored password hash as hex, "" when it has
// none, nil when the user is not there. Only ever compared.
func (r *R) storedPassword(name string) *string {
	if b := r.GetBytes(userOID(2, name)); b != nil {
		h := hex.EncodeToString(b)
		return &h
	}
	if r.Int(userOID(3, name)) == nil {
		return nil
	}
	e := ""
	return &e
}

var wrongValueRe = regexp.MustCompile(`WrongValue`)

// AddUser is addUser.
func (r *R) AddUser(name, password, privilege any) (M, error) {
	n, err := checkUserName(name)
	if err != nil {
		return nil, err
	}
	pr, err := checkPrivilege(privilege)
	if err != nil {
		return nil, err
	}
	if r.Int(userOID(3, n)) != nil {
		return nil, Fail("A user called " + n + " already exists.")
	}
	rules, err := r.readPasswordRules()
	if err != nil {
		return nil, err
	}
	pw, err := checkPassword(password, n, rules)
	if err != nil {
		return nil, err
	}
	t, err := r.TryForms([]Form{{"createAndGo with the password", [][]SetVBAlias{{OCT(userOID(2, n), "$"+pw), I(userOID(3, n), pr), I(userOID(4, n), RowCreateAndGo)}}}},
		func() (bool, error) {
			if !IntIs(r.Int(userOID(3, n)), float64(pr)) {
				return false, nil
			}
			p := r.storedPassword(n)
			return p != nil && *p != "", nil
		},
		func() {
			if r.Int(userOID(3, n)) != nil {
				_ = r.SetVarbinds(I(userOID(4, n), RowDestroy))
			}
		}, true)
	if err != nil {
		if wrongValueRe.MatchString(err.Error()) {
			return nil, Fail(errPasswordRefused)
		}
		return nil, Fail("The switch did not add " + n + ". " + err.Error())
	}
	return M{"user": n, "privilege": pr, "via": t.Via}, nil
}

// SetUserPassword is setUserPassword.
func (r *R) SetUserPassword(name, password any) (M, error) {
	n, err := checkUserName(name)
	if err != nil {
		return nil, err
	}
	before := r.storedPassword(n)
	if before == nil {
		return nil, Fail("There is no user called " + n + ".")
	}
	rules, err := r.readPasswordRules()
	if err != nil {
		return nil, err
	}
	pw, err := checkPassword(password, n, rules)
	if err != nil {
		return nil, err
	}
	pwOID := func(col int) string { return passwordsTable + "." + itoa(col) + "." + strIndex(n) }
	t, err := r.TryForms([]Form{
		{"the password table", [][]SetVBAlias{{OCT(pwOID(1), n), OCT(pwOID(3), pw), OCT(pwOID(4), pw)}}},
		{"the user table", [][]SetVBAlias{{OCT(userOID(2, n), "$"+pw)}}},
	}, func() (bool, error) {
		now := r.storedPassword(n)
		return now != nil && *now != "" && *now != *before, nil
	}, nil, true)
	if err != nil {
		if wrongValueRe.MatchString(err.Error()) {
			return nil, Fail(errPasswordRefused)
		}
		return nil, Fail("The switch did not change the password of " + n + ". " + err.Error())
	}
	return M{"user": n, "via": t.Via}, nil
}

const passwordsTable = V + ".79.68.1"

// DeleteUser is deleteUser.
func (r *R) DeleteUser(name any) (M, error) {
	n, err := checkUserName(name)
	if err != nil {
		return nil, err
	}
	if err := r.guardLastAdmin(n); err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(userOID(4, n), RowDestroy)); err != nil {
		return nil, err
	}
	return M{"deleted": n}, nil
}

// ---- management services ----

var services = []struct{ key, oid, label string }{
	{"ssh", V + ".78.2.102.0", "SSH"}, {"telnet", V + ".58.7.0", "Telnet"},
	{"https", V + ".66.13.0", "HTTPS"}, {"http", V + ".66.11.0", "HTTP"},
}

// SetService is setService: turning off the last way to sign in is refused.
func (r *R) SetService(service any, on bool) (M, error) {
	key, _ := service.(string)
	idx := -1
	for i, s := range services {
		if s.key == key {
			idx = i
		}
	}
	if idx < 0 {
		return nil, Fail("service must be ssh, telnet, https or http.")
	}
	svc := services[idx]
	if !on {
		now, err := r.GetScalars(systemScalars, 15)
		if err != nil {
			return nil, err
		}
		still := 0
		for _, s := range services {
			if s.key != key && Number(now[s.key]) == 1 {
				still++
			}
		}
		if still == 0 {
			return nil, Fail("Turning off " + svc.label + " would leave no way to sign in except the console port. Turn on another service first.")
		}
	}
	v := 2
	if on {
		v = 1
	}
	if err := r.SetVarbinds(I(svc.oid, v)); err != nil {
		return nil, err
	}
	return M{"service": key, "on": on}, nil
}

// SetPasswordRecovery turns the switch's password recovery on or off
// (rlAAAPasswordRecoveryDisable, CLI "service password-recovery"). Off, a
// password recovery from the console at boot erases the configuration.
func (r *R) SetPasswordRecovery(on bool) (M, error) {
	v := 1
	if on {
		v = 2
	}
	oid := V + ".79.70.0"
	t, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{{I(oid, v)}}}}, func() (bool, error) {
		s, err := r.GetScalars([]KV{{"off", oid}}, 0)
		if err != nil {
			return false, err
		}
		return numIs(s["off"], v), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["on"] = on
	return out, nil
}

// SetPasswordRules changes Login Settings' password strength rules: the
// fewest characters (rlAAAMinPasswordLength), how often a character may come
// in a row (rlAAAPasswordComplexityCharRepeat), no keyboard or counting order
// (rlAAAPasswordComplexityNotSequentialQwerty) and how many classes of
// character (rlAAAPasswordComplexityMinClasses). The limits are the ones on
// the switch's own page.
func (r *R) SetPasswordRules(p M) (M, error) {
	var vbs []SetVBAlias
	var kv []KV
	want, out := map[string]int{}, M{}
	add := func(name string, v int) {
		vbs, kv = append(vbs, I(sysOID(name), v)), append(kv, KV{name, sysOID(name)})
		want[name] = v
	}
	for _, x := range []struct {
		key, name, label string
		min, max         float64
	}{{"minLength", "pwMinLength", "The minimal password length", 8, 64}, {"maxRepeat", "pwRepeat", "The allowed character repetition", 1, 16},
		{"minClasses", "pwMinClasses", "The number of character classes", 1, 4}} {
		if !is(p, x.key) {
			continue
		}
		n := Number(p[x.key])
		if !isWhole(n) || n < x.min || n > x.max {
			return nil, Fail(x.label + " must be a whole number from " + NumStr(x.min) + " to " + NumStr(x.max) + ".")
		}
		add(x.name, int(n))
		out[x.key] = n
	}
	if is(p, "notSequence") {
		on, v := Truthy(p["notSequence"]), 2
		if on {
			v = 1
		}
		add("pwNotSequence", v)
		out["notSequence"] = on
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	t, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{vbs}}}, func() (bool, error) {
		back, err := r.GetScalars(kv, 0)
		if err != nil {
			return false, err
		}
		for k, v := range want {
			if !numIs(back[k], v) {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	for k, v := range t.M() {
		out[k] = v
	}
	return out, nil
}

// SetAutoProvision is setAutoProvision: 'config', 'firmware' or 'pnp'.
// Plug and Play is written on the static table's "next" row (row 1): off
// is admin disable (1) with its owner static (2) in one PDU, as the
// switch's own "no pnp enable" leaves the row; disable alone is taken and
// ignored, and the "current" row (2) refuses the write (SWITCH-NOTES).
// SetAutoUpdateProtocol is DHCP Auto Update's Download Protocol (auto by
// file extension, TFTP only or SCP only) and the SCP file extension.
func (r *R) SetAutoUpdateProtocol(p M) (M, error) {
	var vbs []SetVBAlias
	var kv []KV
	want := M{}
	clearBackup := false
	if is(p, "protocol") {
		v := keyOfName(autoProtocols, p["protocol"])
		if v == 0 {
			return nil, Fail("protocol must be auto, tftp or scp.")
		}
		vbs, kv, want["protocol"] = append(vbs, I(sysOID("autoProtocol"), v)), append(kv, KV{"protocol", sysOID("autoProtocol")}), autoProtocols[v]
	}
	if is(p, "scpExtension") {
		x := strings.TrimSpace(Text(p["scpExtension"]))
		if len(x) > 128 || strings.ContainsAny(x, " ./\\") {
			return nil, Fail("The SCP file extension must be up to 128 characters, with no dot, slash or space.")
		}
		vbs, kv, want["scpExtension"] = append(vbs, OCT(sysOID("autoScpExt"), x)), append(kv, KV{"scpExtension", sysOID("autoScpExt")}), x
	}
	if is(p, "backupServer") {
		x := strings.TrimSpace(Text(p["backupServer"]))
		t, b := 0, []byte{}
		if ip := net.ParseIP(x); ip != nil && ip.To4() != nil {
			t, b = 1, ip.To4()
		} else if ip != nil {
			t, b = 2, ip.To16()
		} else if x != "" {
			if len(x) > 158 || strings.ContainsAny(x, " /\\") {
				return nil, Fail("The backup server must be an IP address or a host name.")
			}
			t, b = 16, []byte(x)
		}
		if x == "" {
			clearBackup = true
		} else {
			vbs = append(vbs, I(sysOID("autoBackupType"), t), OCT(sysOID("autoBackupServer"), b))
		}
		kv = append(kv, KV{"bt", sysOID("autoBackupType")}, KV{"bs", sysOID("autoBackupServer")})
		want["backupServer"] = x
	}
	for _, f := range []struct{ key, oid string }{{"backupConfigFile", "autoCfgFile"}, {"backupImageFile", "autoBackupImage"}} {
		if !is(p, f.key) {
			continue
		}
		x := strings.TrimSpace(Text(p[f.key]))
		if len(x) > 160 || strings.ContainsAny(x, " ") {
			return nil, Fail("A file name must be up to 160 characters, with no spaces.")
		}
		vbs = append(vbs, OCT(sysOID(f.oid), x))
		kv = append(kv, KV{f.key, sysOID(f.oid)})
		want[f.key] = x
	}
	if len(vbs) == 0 && !clearBackup {
		return nil, Fail("Nothing to change.")
	}
	forms := []Form{{"one PDU", [][]SetVBAlias{vbs}}}
	if clearBackup {
		// Clearing the backup server: the switch refuses type none with an
		// empty address in one PDU ("out of range or of unsupported IP
		// address type", 4.1.9.92, 16 Dec 2026), so other forms follow.
		bt, bs := sysOID("autoBackupType"), sysOID("autoBackupServer")
		with := func(extra ...SetVBAlias) []SetVBAlias { return append(append([]SetVBAlias{}, vbs...), extra...) }
		forms = []Form{
			{"type none and an empty address", [][]SetVBAlias{with(I(bt, 0), OCT(bs, []byte{}))}},
			{"an empty address, then type none", [][]SetVBAlias{with(OCT(bs, []byte{})), {I(bt, 0)}}},
			{"type none alone", [][]SetVBAlias{with(I(bt, 0))}},
			{"IPv4 0.0.0.0", [][]SetVBAlias{with(I(bt, 1), OCT(bs, []byte{0, 0, 0, 0}))}},
		}
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		back, err := r.GetScalars(kv, 0)
		if err != nil {
			return false, err
		}
		if w, ok := want["protocol"]; ok && NamedOrNil(autoProtocols, back["protocol"]) != w {
			return false, nil
		}
		if w, ok := want["scpExtension"]; ok && Text(back["scpExtension"]) != w {
			return false, nil
		}
		if w, ok := want["backupServer"]; ok {
			got := Text(inetAddrText(back["bt"], back["bs"]))
			if got != w && !(w == "" && got == "0.0.0.0") {
				return false, nil
			}
		}
		for _, k := range []string{"backupConfigFile", "backupImageFile"} {
			if w, ok := want[k]; ok && Text(back[k]) != w {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	for k, v := range want {
		out[k] = v
	}
	return out, nil
}

func (r *R) SetAutoProvision(what any, on bool) (M, error) {
	w, _ := what.(string)
	v := 2
	if on {
		v = 1
	}
	var forms []Form
	switch w {
	case "config":
		forms = []Form{{"one SET", [][]SetVBAlias{{I(sysOID("autoConfig"), v)}}}}
	case "firmware":
		forms = []Form{{"one SET", [][]SetVBAlias{{I(sysOID("autoUpdate"), v)}}}}
	case "pnp":
		if on {
			forms = []Form{{"next row enable", [][]SetVBAlias{{I(pnpStaticNext(28), 0)}}}}
		} else {
			forms = []Form{{"next row disable, owner static", [][]SetVBAlias{{I(pnpStaticNext(28), 1), I(pnpStaticNext(29), 2)}}}}
		}
	default:
		return nil, Fail("what must be config, firmware or pnp.")
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		s, err := r.GetScalars(systemScalars, 15)
		if err != nil {
			return false, err
		}
		return autoProvisionFrom(s)[w].(M)["on"] == on, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["what"], out["on"] = w, on
	return out, nil
}

// pnpStaticNext is column col of rlPNPStaticParamsTable's "next" row.
func pnpStaticNext(col int) string { return V + ".234.6.1." + strconv.Itoa(col) + ".1" }

var dstDateIn = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2}) (\d{2}:\d{2})$`)

// setSummerDates is Daylight Savings Type "By dates": summer time from one
// date and time to another (rlDaylightSavingTimeMode date(2)). The MIB
// gives the date form as "month day year hh:mm" in 14 bytes; the switch's
// own row decides between a 4-digit and a 2-digit year, so both are tried
// and the read-back decides (docs/SWITCH-NOTES.md).
func (r *R) setSummerDates(b map[string]any) (M, error) {
	mode, start0, end0 := sysOID("dstMode"), sysOID("dstStart"), sysOID("dstEnd")
	offOID, codeOID := sysOID("dstOffset"), sysOID("dstCode")
	d, _ := b["dates"].(map[string]any)
	parse := func(k string) ([]string, error) {
		m := dstDateIn.FindStringSubmatch(jsTrim(String(d[k])))
		if m == nil {
			return nil, Fail("The " + k + " must be a date and time such as 2027-03-28 02:00.")
		}
		return m[1:], nil
	}
	a, err := parse("start")
	if err != nil {
		return nil, err
	}
	z, err := parse("end")
	if err != nil {
		return nil, err
	}
	if a[0]+a[1]+a[2]+a[3] >= z[0]+z[1]+z[2]+z[3] {
		return nil, Fail("The end must come after the start.")
	}
	offset := 60.0
	if b["offsetMin"] != nil && b["offsetMin"] != "" {
		offset = Number(b["offsetMin"])
	}
	if !isWhole(offset) || offset < 1 || offset > 1440 {
		return nil, Fail("The summer time offset must be 1 to 1440 minutes.")
	}
	code := ""
	if b["code"] != nil {
		code = jsTrim(String(b["code"]))
	}
	if code != "" && !zoneCodeRe.MatchString(code) {
		return nil, Fail("The summer time name must be 1 to 4 letters, such as MDT.")
	}
	long := func(p []string) string { return p[1] + " " + p[2] + " " + p[0] + " " + p[3] }
	short := func(p []string) string { return p[1] + " " + p[2] + " " + p[0][2:] + " " + p[3] }
	wasMode, wasStart, wasEnd, wasOffset := r.Int(mode), r.GetBytes(start0), r.GetBytes(end0), r.Int(offOID)
	form := func(name string, st, en string) Form {
		return Form{name, [][]SetVBAlias{{I(mode, 2)}, {OCT(start0, st)}, {OCT(end0, en)}, {I(offOID, int(offset))}, {OCT(codeOID, code)}}}
	}
	var took string
	readsBack := func() (bool, error) {
		if !IntIs(r.Int(mode), 2) || !IntIs(r.Int(offOID), offset) || String(r.GetBytes(codeOID)) != code {
			return false, nil
		}
		st, en := bytesStr(r.GetBytes(start0)), bytesStr(r.GetBytes(end0))
		for _, f := range [][2]string{{long(a), long(z)}, {short(a), short(z)}} {
			if st == f[0] && en == f[1] {
				took = st
				return true, nil
			}
		}
		return false, nil
	}
	undo := func() {
		if wasMode == nil {
			return
		}
		if IntIs(wasMode, 3) {
			_ = r.SetVarbinds(I(mode, 3))
			return
		}
		pdus := [][]SetVBAlias{{I(mode, int(*wasMode))}}
		if wasStart != nil && wasEnd != nil {
			pdus = append(pdus, []SetVBAlias{OCT(start0, wasStart)}, []SetVBAlias{OCT(end0, wasEnd)})
		}
		if wasOffset != nil && *wasOffset != 0 {
			pdus = append(pdus, []SetVBAlias{I(offOID, int(*wasOffset))})
		}
		for _, pdu := range pdus {
			_ = r.SetVarbinds(pdu...)
		}
	}
	t, err := r.TryForms([]Form{form("month day year (4 digits)", long(a), long(z)), form("month day year (2 digits)", short(a), short(z))}, readsBack, undo, false)
	if err != nil {
		return nil, Fail("The switch did not take the summer time dates. " + err.Error())
	}
	_ = took
	return M{"mode": "date", "start": bytesStr(r.GetBytes(start0)), "end": bytesStr(r.GetBytes(end0)), "offsetMin": offset, "code": code, "via": t.Via, "refused": t.Refused}, nil
}
