package reads

import (
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// switch-system.js readSystem, and switch-mgmt-acl.js readRules.

const (
	sysTime     = V + ".92.1"
	sntpNtp     = V + ".92.2.1"
	sntpSync    = sntpNtp + ".16.1"
	sntp        = V + ".92.2.2"
	sntpServers = sntp + ".17.1"
	users       = V + ".79.17.1"
	exclWords   = V + ".79.71.1"
	mngACL      = V + ".89"
	mngRules    = mngACL + ".6.1"
	pnp         = V + ".234.1.1"
	pnpStatic   = V + ".234.6.1"
)

var systemScalars = []KV{
	{"dateTime", sysTime + ".4.0"}, {"method", sysTime + ".5.0"}, {"zoneOffset", sysTime + ".6.0"}, {"zoneCode", sysTime + ".7.0"},
	{"dstMode", sysTime + ".8.0"}, {"dstStart", sysTime + ".9.0"}, {"dstEnd", sysTime + ".10.0"}, {"dstOffset", sysTime + ".11.0"},
	{"dstCode", sysTime + ".12.0"}, {"totalOffset", sysTime + ".13.0"}, {"zoneName", sysTime + ".14.0"}, {"clockStatus", sysTime + ".16.0"},
	{"sntpUnicast", sntp + ".2.0"}, {"sntpPoll", sntp + ".5.0"}, {"sntpAuth", sntp + ".8.0"}, {"sntpPort", sntp + ".14.0"},
	{"sntpSinceSync", sntp + ".20.0"}, {"ownStratum", sntpNtp + ".3.0"},
	{"localUsers", V + ".79.5.0"}, {"pwMinLength", V + ".79.42.0"}, {"pwComplexity", V + ".79.61.0"}, {"pwMinClasses", V + ".79.62.0"},
	{"pwRepeat", V + ".79.64.0"}, {"pwNotName", V + ".79.65.0"}, {"pwNotMaker", V + ".79.66.0"}, {"pwNotSequence", V + ".79.88.0"},
	// rlAAAPasswordComplexityNotOldPasswordEnabled, rlAAAPasswordRecoveryDisable.
	{"pwNotOld", V + ".79.63.0"}, {"pwRecoveryOff", V + ".79.70.0"},
	{"telnet", V + ".58.7.0"}, {"sshPort", V + ".78.2.101.0"}, {"ssh", V + ".78.2.102.0"}, {"sshPubkey", V + ".78.2.103.0"},
	{"sshPassword", V + ".78.2.108.0"}, {"httpPort", V + ".66.10.0"}, {"http", V + ".66.11.0"}, {"httpsPort", V + ".66.12.0"},
	{"https", V + ".66.13.0"}, {"mngAcl", mngACL + ".2.0"}, {"mngAclActive", mngACL + ".3.0"},
	{"autoConfig", V + ".76.9.0"}, {"autoConfigStatus", V + ".76.21.0"}, {"autoUpdate", V + ".76.17.0"}, {"autoUpdateStatus", V + ".76.18.0"},
	{"pnpNotReady", V + ".234.3.0"}, {"pnpState", V + ".234.4.0"}, {"pnpAdmin", pnp + ".28.2"}, {"pnpAdminNext", pnp + ".28.1"}, {"pnpServerType", pnp + ".2.2"},
	{"pnpServer", pnp + ".3.2"}, {"pnpTimer", V + ".234.5.0"},
	// The Plug and Play settings as made (rlPNPStaticParamsTable, row 1
	// "next"); column 13, the PnP password, is never read.
	{"pnpSType", pnpStatic + ".2.1"}, {"pnpSAddr", pnpStatic + ".3.1"}, {"pnpSProto", pnpStatic + ".5.1"},
	{"pnpSHttpPort", pnpStatic + ".7.1"}, {"pnpSHttpsPort", pnpStatic + ".9.1"},
	{"pnpSUser", pnpStatic + ".11.1"}, {"pnpSUserOwner", pnpStatic + ".12.1"}, {"pnpSPassOwner", pnpStatic + ".14.1"},
	{"pnpSDiscovery", pnpStatic + ".15.1"}, {"pnpSDiscoveryOwner", pnpStatic + ".16.1"},
	{"pnpSFactor", pnpStatic + ".17.1"}, {"pnpSFactorOwner", pnpStatic + ".18.1"},
	{"pnpSDiscoveryMax", pnpStatic + ".19.1"}, {"pnpSDiscoveryMaxOwner", pnpStatic + ".20.1"},
	{"pnpSReconnect", pnpStatic + ".21.1"}, {"pnpSReconnectOwner", pnpStatic + ".22.1"},
	{"pnpSWatchdog", pnpStatic + ".26.1"}, {"pnpSWatchdogOwner", pnpStatic + ".27.1"},
}

var (
	clockMethod  = map[int]string{1: "none", 2: "sntp", 3: "ntp"}
	syncType     = map[int]string{1: "none", 2: "unicast", 3: "anycast", 4: "broadcast"}
	dstMode      = map[int]string{1: "recurring", 2: "date", 3: "none"}
	clockStatus  = map[int]string{1: "invalid", 2: "manuallySet", 3: "synchronizedBySntp", 4: "setByRtc", 5: "setByPnP"}
	serverStatus = map[int]string{1: "unknown", 2: "inProcess", 3: "up", 4: "down"}
	aclService   = map[int]string{0: "any", 1: "telnet", 2: "snmp", 3: "http", 4: "https", 5: "ssh"}
)

var collator = collate.New(language.Und)

// LocaleCompare is String.prototype.localeCompare (ICU's root collation).
func LocaleCompare(a, b string) int { return collator.CompareString(a, b) }

var dateTimeRe = regexp.MustCompile(`^(\d\d)(\d\d)(\d\d)(\d\d)(\d\d)(\d\d)$`)

func switchDateTime(s string) string {
	m := dateTimeRe.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return "20" + m[3] + "-" + m[2] + "-" + m[1] + " " + m[4] + ":" + m[5] + ":" + m[6]
}

var v6Zeros = regexp.MustCompile(`(^|:)0(:0)+(:|$)`)

// replaceFirst is String.replace with a regular expression without g.
func replaceFirst(re *regexp.Regexp, s, with string) string {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return s
	}
	return s[:loc[0]] + with + s[loc[1]:]
}

func ipv6Of(bytes []int) string {
	parts := make([]string, 8)
	for i := 0; i < 16; i += 2 {
		parts[i/2] = strconv.FormatInt(int64((bytes[i]<<8)|bytes[i+1]), 16)
	}
	return replaceFirst(v6Zeros, strings.Join(parts, ":"), "::")
}

func joinInts(b []int, sep string) string {
	s := make([]string, len(b))
	for i, x := range b {
		s[i] = strconv.Itoa(x)
	}
	return strings.Join(s, sep)
}

func intsToBytes(b []int) []byte {
	out := make([]byte, len(b))
	for i, x := range b {
		out[i] = byte(x)
	}
	return out
}

func bytesToInts(b []byte) []int {
	out := make([]int, len(b))
	for i, x := range b {
		out[i] = int(x)
	}
	return out
}

func inetText(t float64, bytes []int) string {
	if t == 1 && len(bytes) == 4 {
		return joinInts(bytes, ".")
	}
	if t == 2 && len(bytes) == 16 {
		return ipv6Of(bytes)
	}
	return String(intsToBytes(bytes))
}

var spacedHexRe = regexp.MustCompile(`(?i)^([0-9a-f]{2})( [0-9a-f]{2})*$`)
var dottedQuadRe = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)

func hexInts(s string) []int {
	parts := strings.Split(s, " ")
	out := make([]int, len(parts))
	for i, h := range parts {
		n, _ := strconv.ParseInt(h, 16, 32)
		out[i] = int(n)
	}
	return out
}

func inetValue(t float64, v any) string {
	if v == nil {
		return ""
	}
	if b, ok := v.([]byte); ok {
		return inetText(t, bytesToInts(b))
	}
	s := String(v)
	if spacedHexRe.MatchString(s) && t != 16 {
		return inetText(t, hexInts(s))
	}
	if t == 1 && dottedQuadRe.MatchString(s) {
		return s
	}
	if t == 16 {
		return s
	}
	return inetText(t, bytesToInts([]byte(s)))
}

type inetIdx struct {
	t       int
	address string
	rest    []int
}

func takeInet(tail []int) *inetIdx {
	if len(tail) < 2 {
		return nil
	}
	t, n := tail[0], tail[1]
	if n < 0 || len(tail) < 2+n {
		return nil
	}
	return &inetIdx{t, inetText(float64(t), tail[2:2+n]), tail[2+n:]}
}

func takeString(tail []int) (string, []int, bool) {
	if len(tail) < 1 {
		return "", nil, false
	}
	n := tail[0]
	if n < 0 || len(tail) < 1+n {
		return "", nil, false
	}
	return String(intsToBytes(tail[1 : 1+n])), tail[1+n:], true
}

type tailRow struct {
	index []int
	cols  map[int]any
}

// columns groups walked rows by index (column first in the OID tail).
func columns(vbs []VB, base string) []*tailRow {
	var out []*tailRow
	by := map[string]*tailRow{}
	for _, vb := range vbs {
		tail := Ints(vb.OID[len(base)+1:])
		col, rest := tail[0], tail[1:]
		key := joinInts(rest, ".")
		r, ok := by[key]
		if !ok {
			r = &tailRow{index: rest, cols: map[int]any{}}
			by[key] = r
			out = append(out, r)
		}
		r.cols[col] = vb.Value
	}
	return out
}

func (r *R) readSynced() (any, error) {
	rows, err := r.WalkColumns(sntpSync, []int{2, 3, 6, 7})
	if err != nil {
		return nil, err
	}
	var row *Row
	for i := range rows {
		if rows[i].Index[0] == 2 {
			row = &rows[i]
			break
		}
	}
	if row == nil || Number(row.Cols[6]) == 1 || row.Cols[3] == nil {
		return nil, nil
	}
	t := Num(row.Cols[2])
	tf := 0.0
	if f, ok := t.(float64); ok {
		tf = f
	}
	address := inetValue(tf, row.Cols[3])
	if address == "" {
		return nil, nil
	}
	return M{"address": address, "type": NamedOrNil(syncType, row.Cols[6]), "stratum": Num(row.Cols[7])}, nil
}

func (r *R) readServers() (L, error) {
	vbs, err := r.WalkSubtree(sntpServers, 0)
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, row := range columns(vbs, sntpServers) {
		a := takeInet(row.index)
		if a == nil {
			continue
		}
		kind := "ipv4"
		if a.t == 16 {
			kind = "name"
		} else if a.t == 2 {
			kind = "ipv6"
		}
		status := NamedOrNil(serverStatus, row.cols[6])
		if status == nil {
			if row.cols[6] == nil {
				status = ""
			} else {
				status = String(row.cols[6])
			}
		}
		out = append(out, M{"address": a.address, "kind": kind, "polled": Truth(row.cols[3]), "stratum": Num(row.cols[4]), "status": status})
	}
	return out, nil
}

func (r *R) readUsers() (L, error) {
	privs, err := snmpWalkNext(r, users+".3")
	if err != nil {
		return nil, err
	}
	type user struct {
		name string
		m    M
	}
	var list []user
	for _, vb := range privs {
		idx := vb.OID[len(users)+3:]
		// Columns 8 and 9: when the password expires (only with password
		// expiry on) and when it was set (rlAAALocalPasswordExpieryDate,
		// ...CreationDate); the password, salt and hash are never read.
		vbs, err := r.GetChunk([]string{users + ".1." + idx, users + ".5." + idx, users + ".6." + idx, users + ".8." + idx, users + ".9." + idx})
		if err != nil {
			return nil, err
		}
		ok := func(i int) bool { return i < len(vbs) && !vbs[i].IsErr() }
		var name string
		if ok(0) {
			name = Text(vbs[0].Value)
		} else if s, _, good := takeString(Ints(idx)); good && s != "" {
			name = s
		} else {
			name = idx
		}
		var locked, failed any
		if ok(1) {
			locked = Number(vbs[1].Value) == 0
		}
		if ok(2) {
			failed = Num(vbs[2].Value)
		}
		var expires, set any
		if ok(3) {
			expires = passwordDate(vbs[3].Value)
		}
		if ok(4) {
			set = passwordDate(vbs[4].Value)
		}
		list = append(list, user{name, M{"name": name, "privilege": Num(vb.Value), "locked": locked, "failedLogins": failed,
			"passwordSet": set, "passwordExpires": expires}})
	}
	sort.SliceStable(list, func(i, j int) bool { return LocaleCompare(list[i].name, list[j].name) < 0 })
	out := L{}
	for _, u := range list {
		out = append(out, u.m)
	}
	return out, nil
}

// passwordRecovery is whether the switch's password recovery works, from
// rlAAAPasswordRecoveryDisable: false (2) keeps it, true (1) makes a
// recovery erase the configuration instead.
func passwordRecovery(v any) any {
	if v == nil {
		return nil
	}
	return Number(v) == 2
}

// passwordDate is a password date, which the switch writes "08-Dec-2026"
// (4.1.9.92, 13 Dec 2026), as "2026-12-08"; nil when it holds none (an
// empty string). A form it does not know is passed on as it came.
func passwordDate(v any) any {
	t := Text(v)
	if t == "" {
		return nil
	}
	if d, err := time.Parse("02-Jan-2006", t); err == nil {
		return d.Format("2006-01-02")
	}
	return t
}

// snmpWalkNext is walkSubtree in mode next (400 rows).
func snmpWalkNext(r *R, base string) ([]VB, error) {
	rows, err := r.walkMode(base, 400, "next")
	if err != nil {
		return nil, err
	}
	out := rows[:0:0]
	for _, vb := range rows {
		if !vb.IsErr() && strings.HasPrefix(vb.OID, base+".") {
			out = append(out, vb)
		}
	}
	return out, nil
}

var dstPointRe = regexp.MustCompile(`^(\d\d) (\d\d) (\d\d) (\d\d:\d\d)$`)

type dstPt struct {
	week, day, month int
	time             string
}

func dstPoint(s string) *dstPt {
	m := dstPointRe.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	w, _ := strconv.Atoi(m[1])
	d, _ := strconv.Atoi(m[2])
	mo, _ := strconv.Atoi(m[3])
	if mo >= 1 && mo <= 12 && d >= 1 && d <= 7 {
		return &dstPt{w, d, mo, m[4]}
	}
	return nil
}

func (p dstPt) text() string {
	two := func(n int) string { return strings.Repeat("0", max(0, 2-len(strconv.Itoa(n)))) + strconv.Itoa(n) }
	return two(p.week) + " " + two(p.day) + " " + two(p.month) + " " + p.time
}

func (p dstPt) m() M { return M{"week": p.week, "day": p.day, "month": p.month, "time": p.time} }

var dstPresets = []struct {
	name       string
	start, end dstPt
}{
	{"eu", dstPt{6, 1, 3, "01:00"}, dstPt{6, 1, 10, "01:00"}},
	{"usa", dstPt{2, 1, 3, "02:00"}, dstPt{1, 1, 11, "02:00"}},
}

func dstRule(mode float64, start, end string) any {
	if mode != 1 {
		return nil
	}
	a, b := dstPoint(start), dstPoint(end)
	if a == nil || b == nil {
		return nil
	}
	preset := "custom"
	for _, p := range dstPresets {
		if p.start.text() == a.text() && p.end.text() == b.text() {
			preset = p.name
			break
		}
	}
	return M{"preset": preset, "start": a.m(), "end": b.m()}
}

func textOrNil(v any) any {
	if v == nil {
		return nil
	}
	return Text(v)
}

func textOrEmpty(v any) string {
	if v == nil {
		return ""
	}
	return Text(v)
}

func timeFrom(s M, servers L, synced any, haveSynced bool) M {
	sn := M{
		"unicast":      Truth(s["sntpUnicast"]),
		"poll":         Truth(s["sntpPoll"]),
		"auth":         Truth(s["sntpAuth"]),
		"port":         Num(s["sntpPort"]),
		"sinceSyncSec": Num(s["sntpSinceSync"]),
		"ownStratum":   Num(s["ownStratum"]),
	}
	if haveSynced {
		sn["synced"] = synced
	}
	return M{
		"now":            switchDateTime(Text(s["dateTime"])),
		"method":         NamedOrNil(clockMethod, s["method"]),
		"clock":          NamedOrNil(clockStatus, s["clockStatus"]),
		"zoneOffset":     textOrNil(s["zoneOffset"]),
		"zoneCode":       textOrNil(s["zoneCode"]),
		"zoneName":       textOrNil(s["zoneName"]),
		"totalOffsetSec": Num(s["totalOffset"]),
		"dst": M{
			"mode":      NamedOrNil(dstMode, s["dstMode"]),
			"start":     textOrNil(s["dstStart"]),
			"end":       textOrNil(s["dstEnd"]),
			"rule":      dstRule(Number(s["dstMode"]), textOrEmpty(s["dstStart"]), textOrEmpty(s["dstEnd"])),
			"offsetMin": Num(s["dstOffset"]),
			"code":      textOrNil(s["dstCode"]),
		},
		"sntp":    sn,
		"servers": servers,
	}
}

func passwordRules(s M, excluded L) M {
	var complexity any
	if s["pwComplexity"] != nil {
		complexity = Truth(s["pwComplexity"])
	}
	on := complexity == true
	pick := func(v any) any {
		if on {
			return v
		}
		return nil
	}
	ex := L{}
	if on && excluded != nil {
		ex = excluded
	}
	return M{
		"minLength":   Num(s["pwMinLength"]),
		"complexity":  complexity,
		"minClasses":  pick(Num(s["pwMinClasses"])),
		"maxRepeat":   pick(Num(s["pwRepeat"])),
		"notUserName": pick(Truth(s["pwNotName"])),
		"notMaker":    pick(Truth(s["pwNotMaker"])),
		"notSequence": pick(Truth(s["pwNotSequence"])),
		"notOld":      pick(Truth(s["pwNotOld"])),
		"excluded":    ex,
	}
}

func (r *R) readExcludedWords() (L, error) {
	vbs, err := r.WalkSubtree(exclWords+".2", 0)
	if err != nil {
		return nil, err
	}
	var words []string
	for _, vb := range vbs {
		if w, _, ok := takeString(Ints(vb.OID[len(exclWords)+3:])); ok && w != "" {
			words = append(words, w)
		}
	}
	sortUTF16(words)
	out := L{}
	for _, w := range words {
		out = append(out, w)
	}
	return out, nil
}

// sortUTF16 is Array.prototype.sort on strings (UTF-16 code unit order).
func sortUTF16(s []string) {
	sort.SliceStable(s, func(i, j int) bool { return utf16Less(s[i], s[j]) })
}

func utf16Less(a, b string) bool {
	ua, ub := []rune(a), []rune(b)
	unit := func(r rune) []uint16 {
		if r >= 0x10000 {
			r -= 0x10000
			return []uint16{uint16(0xD800 + (r >> 10)), uint16(0xDC00 + (r & 0x3FF))}
		}
		return []uint16{uint16(r)}
	}
	var xa, xb []uint16
	for _, r := range ua {
		xa = append(xa, unit(r)...)
	}
	for _, r := range ub {
		xb = append(xb, unit(r)...)
	}
	for i := 0; i < len(xa) && i < len(xb); i++ {
		if xa[i] != xb[i] {
			return xa[i] < xb[i]
		}
	}
	return len(xa) < len(xb)
}

var (
	autoConfigStatus = map[int]any{1: nil, 8: "downloading", 21: "finished", 10: "no file given", 11: "no file found", 13: "download failed", 19: "save failed", 20: "no route to the server"}
	autoUpdateStatus = map[int]any{1: nil, 4: "downloading", 5: "download failed", 8: "already up to date", 9: "no file found", 10: "no image found", 11: "image not supported", 12: "no route to the server"}
	pnpStateNames    = map[int]string{0: "starting", 1: "looking for its server", 2: "waiting to look again", 3: "talking to its server", 4: "waiting between sessions", 5: "off", 6: "not ready"}
)

func autoProvisionFrom(s M) M {
	status := func(m map[int]any, v any) any {
		if v == nil {
			return nil
		}
		n := Number(v)
		if n == float64(int(n)) {
			if x, ok := m[int(n)]; ok {
				return x
			}
		}
		return "status " + String(v)
	}
	// On or off is the "next" row (1): while Plug and Play is looking for
	// its server, a change waits there until the look ends, and the
	// "current" row (2) and rlPNPState follow then (SWITCH-NOTES).
	var pnpOn any
	if s["pnpAdminNext"] != nil {
		pnpOn = Number(s["pnpAdminNext"]) == 0
	} else if s["pnpAdmin"] == nil {
		if s["pnpState"] != nil {
			pnpOn = Number(s["pnpState"]) != 5
		}
	} else {
		pnpOn = Number(s["pnpAdmin"]) == 0
	}
	var state any
	if s["pnpState"] != nil {
		state = NamedOrNil(pnpStateNames, s["pnpState"])
		if state == nil {
			state = "state " + String(s["pnpState"])
		}
	}
	var server any
	if s["pnpServer"] != nil {
		b, ok := s["pnpServer"].([]byte)
		if !ok {
			b = []byte(String(s["pnpServer"]))
		}
		server = inetText(Number(s["pnpServerType"]), bytesToInts(b))
	}
	return M{
		"config":   M{"on": Truth(s["autoConfig"]), "last": status(autoConfigStatus, s["autoConfigStatus"])},
		"firmware": M{"on": Truth(s["autoUpdate"]), "last": status(autoUpdateStatus, s["autoUpdateStatus"])},
		"pnp":      pnpFrom(s, pnpOn, state, server),
	}
}

func aclAddressText(t float64, v any) string {
	var bytes []int
	if b, ok := v.([]byte); ok {
		bytes = bytesToInts(b)
	} else if s, ok := v.(string); ok && spacedHexRe.MatchString(s) {
		bytes = hexInts(s)
	} else if s, ok := v.(string); ok && net.ParseIP(s) != nil && !strings.Contains(s, "%") {
		return s
	}
	if bytes == nil {
		return ""
	}
	zero := true
	for _, x := range bytes {
		if x != 0 {
			zero = false
		}
	}
	if zero {
		return ""
	}
	if t == 1 && len(bytes) == 4 {
		return joinInts(bytes, ".")
	}
	if t == 2 && len(bytes) == 16 {
		return ipv6Of(bytes)
	}
	return ""
}

var ipv4Re = regexp.MustCompile(`^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$`)

func maskToPrefix(mask string) any {
	if !ipv4Re.MatchString(mask) {
		return nil
	}
	var bits strings.Builder
	for _, p := range strings.Split(mask, ".") {
		n, _ := strconv.Atoi(p)
		s := strconv.FormatInt(int64(n), 2)
		bits.WriteString(strings.Repeat("0", 8-len(s)) + s)
	}
	b := bits.String()
	if !regexp.MustCompile(`^1*0*$`).MatchString(b) {
		return nil
	}
	if i := strings.Index(b, "0"); i >= 0 {
		return i
	}
	return 32
}

func (r *R) ReadMgmtRules() (L, error) {
	vbs, err := r.WalkSubtree(mngRules, 0)
	if err != nil {
		return nil, err
	}
	type rule struct {
		list     string
		priority int
		m        M
	}
	var list []rule
	for _, row := range columns(vbs, mngRules) {
		index, c := row.index, row.cols
		if len(index) == 0 {
			continue
		}
		n := index[0]
		if len(index) != n+2 {
			continue
		}
		t := Number(c[4])
		address := aclAddressText(t, c[5])
		prefix := Num(c[10])
		var pf any
		if address != "" {
			if t == 1 {
				if p := maskToPrefix(Text(c[6])); p != nil {
					pf = p
				} else {
					pf = prefix
				}
			} else {
				pf = prefix
			}
		}
		mask := ""
		if t == 1 && address != "" {
			mask = Text(c[6])
		}
		service := NamedOrNil(aclService, c[7])
		if service == nil {
			if c[7] == nil {
				service = ""
			} else {
				service = String(c[7])
			}
		}
		action := "permit"
		if Number(c[8]) == 1 {
			action = "deny"
		}
		family := "ipv4"
		if t == 2 {
			family = "ipv6"
		}
		name := String(intsToBytes(index[1 : 1+n]))
		pri := index[1+n]
		list = append(list, rule{name, pri, M{
			"list": name, "priority": pri, "action": action, "service": service, "family": family,
			"address": address, "prefix": pf, "mask": mask,
			"ifIndex": Or(Num(c[3]), 0.0), "portIfIndex": Or(Num(c[11]), 0.0),
		}})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if c := LocaleCompare(list[i].list, list[j].list); c != 0 {
			return c < 0
		}
		return list[i].priority < list[j].priority
	})
	out := L{}
	for _, x := range list {
		out = append(out, x.m)
	}
	return out, nil
}

// ReadSystem is readSystem: everything the System panel shows.
func (r *R) ReadSystem() (any, error) {
	s, err := r.GetScalars(systemScalars, 15)
	if err != nil {
		return nil, err
	}
	servers, err := r.readServers()
	if err != nil {
		servers = L{}
	}
	synced, err := r.readSynced()
	haveSynced := err == nil
	ul, err := r.readUsers()
	if err != nil {
		ul = L{}
	}
	rules, err := r.ReadMgmtRules()
	if err != nil {
		rules = L{}
	}
	excluded, err := r.readExcludedWords()
	if err != nil {
		excluded = L{}
	}
	return M{
		"time": timeFrom(s, servers, synced, haveSynced),
		"users": M{"localEnabled": Truth(s["localUsers"]), "list": ul, "rules": passwordRules(s, excluded),
			"passwordRecovery": passwordRecovery(s["pwRecoveryOff"])},
		"access": M{
			"telnet": Truth(s["telnet"]),
			"ssh":    Truth(s["ssh"]), "sshPort": Num(s["sshPort"]),
			"sshPassword": Truth(s["sshPassword"]), "sshPubkey": Truth(s["sshPubkey"]),
			"http": Truth(s["http"]), "httpPort": Num(s["httpPort"]),
			"https": Truth(s["https"]), "httpsPort": Num(s["httpsPort"]),
			"mgmtAcl": M{"enabled": Truth(s["mngAcl"]), "active": textOrNil(s["mngAclActive"]), "rules": rules},
		},
		"autoProvision": autoProvisionFrom(s),
	}, nil
}
