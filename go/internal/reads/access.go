package reads

import (
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// switch-access.js readAccess: the Sign-in and certificates card.

var (
	bannerText_ = V + ".133.1.1"
	bannerShow  = V + ".133.2.1"
	quietT      = V + ".79.85.1"
	certsT      = V + ".100.16.1"
	sshKeysT    = V + ".78.2.3.1"
	sshPrintsT  = V + ".78.2.5.1"
	sshHostFpT  = V + ".78.2.2.1"
	// rlSshServerSessionInetTable: the SSH Active User Table.
	sshSessionsT = V + ".78.2.7.1"
	delayNow     = V + ".79.80.0"
	methodLists  = V + ".79.15.1"
	aaaLines     = V + ".79.16.1"
	cmdLists     = V + ".79.93.1"
	cmdLines     = V + ".79.94.1"

	accessScalars = []KV{
		{"quietAcl", V + ".79.81.0"}, {"quietMode", V + ".79.82.0"}, {"quietRemain", V + ".79.83.0"},
		{"httpsPort", V + ".66.12.0"}, {"https", V + ".66.13.0"}, {"httpsCert", V + ".66.26.0"}, {"httpsLogging", V + ".66.33.0"},
		{"sshKeyAuth", V + ".78.2.103.0"}, {"sshKeyAlone", V + ".78.2.107.0"}, {"sshPort", V + ".78.2.101.0"},
		{"sshOn", V + ".78.2.102.0"}, {"sshDefaultKeys", V + ".78.2.105.0"}, {"sshPassword", V + ".78.2.108.0"},
		{"sshLogging", V + ".78.2.109.0"}, {"sshMac", V + ".78.2.110.0"}, {"sshEnc", V + ".78.2.111.0"},
		{"sshKex", V + ".78.2.112.0"}, {"sshHostkey", V + ".78.2.113.0"},
		// Command authorization also on the console, and in configuration
		// mode (rlAAACommandsAuthorizationConsoleEnable, ...ConfigContextEnable).
		{"cmdAuthConsole", V + ".79.91.0"}, {"cmdAuthConfig", V + ".79.92.0"},
	}
	sshAlgorithms = []struct {
		kind, scalar string
		names        map[int]string
	}{
		{"mac", "sshMac", map[int]string{1: "hmac-sha1", 2: "hmac-sha2-256", 3: "hmac-sha2-512"}},
		{"enc", "sshEnc", map[int]string{1: "aes128-ctr", 2: "aes192-ctr", 3: "aes256-ctr", 4: "chacha20-poly1305@openssh.com", 5: "aes128-gcm@openssh.com", 6: "aes256-gcm@openssh.com"}},
		{"kex", "sshKex", map[int]string{1: "diffie-hellman-group16-sha512", 2: "diffie-hellman-group14-sha1"}},
		{"hostkey", "sshHostkey", map[int]string{1: "ssh-dss", 2: "ssh-rsa", 3: "rsa-sha2-256", 4: "rsa-sha2-512"}},
	}
	sshOld          = L{"hmac-sha1", "diffie-hellman-group14-sha1", "ssh-rsa", "ssh-dss"}
	sshKeyAlgorithm = map[int]string{1: "rsa", 2: "dsa", 3: "rsa and dsa", 4: "ec", 99: "all", 100: "none"}
	bannerOf        = map[int]string{1: "motd", 2: "login", 3: "exec"}
	certInvalid     = map[int]string{1: "starts later", 2: "expired", 3: "revoked", 4: "clock not set", 5: "unknown"}
	keyName         = map[string]string{"ssh-rsa": "RSA", "ssh-dss": "DSA", "ssh-ed25519": "Ed25519", "ecdsa-sha2-nistp256": "ECDSA", "ecdsa-sha2-nistp384": "ECDSA", "ecdsa-sha2-nistp521": "ECDSA"}
	signIn          = []KV{{"consoleIdleSec", V + ".74.2.0"}, {"sshIdleSec", V + ".74.6.0"}, {"telnetIdleSec", V + ".74.7.0"},
		{"webIdleSec", V + ".66.7.0"}, {"webHttpsIdleSec", V + ".66.29.0"}, {"webMaxSec", V + ".66.31.0"},
		{"webHttpsMaxSec", V + ".66.32.0"}, {"passwordDays", V + ".79.67.0"}, {"delaySec", V + ".79.79.0"},
		{"passwordHistory", V + ".79.75.0"}}
	aaaMethod = map[int]string{0: "deny", 1: "line password", 2: "enable password", 3: "local users", 4: "RADIUS", 5: "TACACS+", 6: "none", 7: "already signed in"}
	lineWay   = map[string]string{"1.0.1": "telnet", "1.0.2": "http", "1.0.3": "ssh", "1.0.4": "https", "2.0.0": "console"}
	wayOrder  = []string{"console", "ssh", "telnet", "http", "https"}
)

func (r *R) readBanners() M {
	out := M{}
	for _, n := range []string{"motd", "login", "exec"} {
		out[n] = M{"text": "", "ssh": nil, "telnet": nil, "console": nil}
	}
	type part struct {
		n    int
		text string
	}
	parts := map[string][]part{}
	var order []string
	for _, vb := range r.WalkRawAll(bannerText_ + ".3") {
		if vb.IsErr() || !strings.HasPrefix(vb.OID, bannerText_+".3.") {
			continue
		}
		ix := Ints(vb.OID[len(bannerText_)+3:])
		name := bannerOf[ix[0]]
		if name == "" {
			continue
		}
		t := ""
		if b, ok := vb.Value.([]byte); ok {
			t = String(b)
		} else if Truthy(vb.Value) {
			t = String(vb.Value)
		}
		if _, ok := parts[name]; !ok {
			order = append(order, name)
		}
		parts[name] = append(parts[name], part{At(ix, 1), t})
	}
	for _, name := range order {
		list := parts[name]
		sort.SliceStable(list, func(i, j int) bool { return list[i].n < list[j].n })
		var b strings.Builder
		for _, p := range list {
			b.WriteString(p.text)
		}
		out[name].(M)["text"] = b.String()
	}
	for _, w := range noErr(r.WalkColumns(bannerShow, []int{1, 2, 3})) {
		name := bannerOf[w.Index[0]]
		if name == "" {
			continue
		}
		m := out[name].(M)
		m["ssh"], m["telnet"], m["console"] = eqOrNil(w.Cols[1], 1), eqOrNil(w.Cols[2], 1), eqOrNil(w.Cols[3], 1)
	}
	return out
}

func (r *R) readLockout(s M) (any, error) {
	var oids []string
	for _, c := range []int{2, 3, 4, 5, 6, 7} {
		oids = append(oids, quietT+"."+itoa(c)+".1")
	}
	vbs, err := r.GetChunk(oids)
	if err != nil {
		return nil, err
	}
	v := func(i int) any {
		if i >= len(vbs) || vbs[i].IsErr() {
			return nil
		}
		return vbs[i].Value
	}
	period, attempts, quiet, remain, current, enable := v(0), v(1), v(2), v(3), v(4), v(5)
	var on any
	if t := Truth(enable); t != nil {
		on = t.(bool) && Number(attempts) > 0 && Number(quiet) > 0
	}
	return M{
		"on": on, "attempts": Num(attempts), "withinSec": Num(period), "blockSec": Num(quiet),
		"windowLeftSec": Num(remain), "failuresNow": Num(current),
		"blocking": eqOrNil(s["quietMode"], 1), "blockLeftSec": Num(s["quietRemain"]), "accessList": textOrNil(s["quietAcl"]),
	}, nil
}

var certTimeRe = regexp.MustCompile(`^(\d{2})(\d{2})(\d{4})(\d{2})(\d{2})(\d{2})$`)

func certTime(t string) string {
	t = jsTrim(t)
	if m := certTimeRe.FindStringSubmatch(t); m != nil {
		return m[3] + "-" + m[2] + "-" + m[1] + " " + m[4] + ":" + m[5] + ":" + m[6]
	}
	return t
}

var certPartRe = regexp.MustCompile(`^([A-Za-z]+)=(.*)$`)
var commaSpaceRe = regexp.MustCompile(`,\s*`)

func certName(t string) M {
	out := M{}
	for _, part := range commaSpaceRe.Split(t, -1) {
		if m := certPartRe.FindStringSubmatch(jsTrim(part)); m != nil && jsTrim(m[2]) != "" {
			out[m[1]] = jsTrim(m[2])
		}
	}
	return out
}

var wsRe = regexp.MustCompile(`\s+`)

func colonHex(v any) string {
	if b, ok := v.([]byte); ok {
		parts := make([]string, len(b))
		for i, x := range b {
			parts[i] = strconv.FormatInt(int64(x)+0x100, 16)[1:]
		}
		return strings.Join(parts, ":")
	}
	if v == nil {
		return ""
	}
	return wsRe.ReplaceAllString(jsTrim(String(v)), ":")
}

// certificateRows is the two certificates a switch has, by GET: the switch
// works each value out from the certificate (37 ms a value on .253), and a
// walk also asks past the second one.
func (r *R) certificateRows() []Row {
	cols := []int{6, 7, 8, 9, 10, 11, 12, 13, 15, 16, 17}
	if rows, err := r.GetRows(certsT, cols, []string{"1.0", "2.0"}); err == nil && len(rows) > 0 {
		return rows
	}
	return noErr(r.WalkColumns(certsT, cols))
}

func (r *R) readCertificates() L {
	out := L{}
	for _, w := range r.certificateRows() {
		if !(At(w.Index, 1) == 0 || len(w.Index) == 1) {
			continue
		}
		fp := ""
		if t := Text(w.Cols[15]); t != "" {
			fp = t + " "
		}
		out = append(out, M{
			"id": w.Index[0], "subject": certName(Text(w.Cols[8])), "issuer": certName(Text(w.Cols[7])),
			"selfSigned": Text(w.Cols[7]) == Text(w.Cols[8]),
			"validFrom":  certTime(Text(w.Cols[9])), "validTo": certTime(Text(w.Cols[10])),
			"valid": Truth(w.Cols[11]), "whyNot": NamedOrNil(certInvalid, Num(w.Cols[12])),
			"signature": Text(w.Cols[13]), "keyBits": Num(w.Cols[17]), "serial": colonHex(w.Cols[6]),
			"fingerprint": fp + colonHex(w.Cols[16]),
		})
	}
	return out
}

func userIndex(a []int) (string, []int) {
	n := a[0]
	b := sliceInts(a, 1, 1+n)
	bs := make([]byte, len(b))
	for i, x := range b {
		bs[i] = byte(x)
	}
	return String(bs), sliceInts(a, 1+n, len(a))
}

var keyTypeRe = regexp.MustCompile(`^(ssh-[a-z0-9]+|ecdsa-sha2-[a-z0-9]+)\s`)

func (r *R) readSshKeys() (L, error) {
	base := sshKeysT + ".3"
	vbs, err := r.WalkRawNext(base, 600)
	if err != nil {
		return nil, err
	}
	type frag struct {
		id   int
		text string
	}
	frags := map[string][]frag{}
	var fragOrder []string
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
		if _, ok := frags[user]; !ok {
			fragOrder = append(fragOrder, user)
		}
		frags[user] = append(frags[user], frag{At(rest, 0), t})
	}
	prints := noErr(r.WalkColumns(sshPrintsT, []int{4}))
	users := map[string]M{}
	var order []string
	user := func(name string) M {
		if u, ok := users[name]; ok {
			return u
		}
		u := M{"user": name, "algorithm": nil, "fingerprint": "", "bubble": "", "fragments": 0, "type": nil}
		users[name] = u
		order = append(order, name)
		return u
	}
	for _, name := range fragOrder {
		list := frags[name]
		sort.SliceStable(list, func(i, j int) bool { return list[i].id < list[j].id })
		u := user(name)
		var b strings.Builder
		for _, f := range list {
			b.WriteString(f.text)
		}
		u["fragments"] = len(list)
		if m := keyTypeRe.FindStringSubmatch(b.String()); m != nil {
			u["type"] = m[1]
			if n, ok := keyName[m[1]]; ok {
				u["algorithm"] = n
			}
		}
	}
	for _, w := range prints {
		name, rest := userIndex(w.Index)
		u := user(name)
		if At(rest, 0) == 0 {
			u["fingerprint"] = Text(w.Cols[4])
		}
		if At(rest, 0) == 1 {
			u["bubble"] = Text(w.Cols[4])
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return LocaleCompare(order[i], order[j]) < 0 })
	out := L{}
	for _, n := range order {
		out = append(out, users[n])
	}
	return out, nil
}

// hostKeyOwn is, for each default key flag (rlSshServerDefaultKeyFlag),
// which host keys are the switch's own (made automatically).
var hostKeyOwn = map[int]map[string]bool{1: {"RSA": true}, 2: {"DSA": true}, 3: {"RSA": true, "DSA": true}, 99: {"RSA": true, "DSA": true}, 100: {}}

// readSshSessions is the SSH Active User Table: who is signed in over SSH
// now, from where, with which client version, cipher and MAC. One row a
// request: the table after it is the export of the switch's own keys, which
// the switch makes when asked (0.1 s a value on .253).
func (r *R) readSshSessions() L {
	out := L{}
	for _, w := range noErr(r.walkRows(sshSessionsT, []int{3, 5, 6, 7, 8})) {
		var addr any = ipOf(w.Cols[3])
		if b, ok := w.Cols[3].([]byte); ok && len(b) == 16 {
			addr = net.IP(b).String()
		}
		out = append(out, M{"address": addr, "user": Text(w.Cols[6]), "version": Text(w.Cols[5]),
			"cipher": Text(w.Cols[7]), "mac": Text(w.Cols[8])})
	}
	return out
}

// readSshHostKeys is the SSH Server Authentication table: each host key the
// switch has (rlSshServerHostPublicKeyFingerprintTable, indexed by key
// algorithm and digest format: 0 the MD5 hex digest, 1 bubble babble), and
// whether it is the switch's own or one made on request.
func (r *R) readSshHostKeys(flag any) L {
	rows, _ := r.WalkColumns(sshHostFpT, []int{3})
	keys := map[string]M{}
	order := []string{}
	own := map[string]bool(nil)
	if f, ok := Num(flag).(float64); ok {
		own = hostKeyOwn[int(f)]
	}
	for _, w := range rows {
		if len(w.Index) != 2 {
			continue
		}
		name := map[int]string{0: "RSA1", 1: "RSA", 2: "DSA", 3: "EC"}[w.Index[0]]
		if name == "" {
			continue
		}
		k := keys[name]
		if k == nil {
			k = M{"type": name, "source": nil}
			if own != nil {
				k["source"] = map[bool]string{true: "Auto Generated", false: "User Defined"}[own[name]]
			}
			keys[name] = k
			order = append(order, name)
		}
		if w.Index[1] == 0 {
			k["fingerprint"] = Text(w.Cols[3])
		} else {
			k["bubble"] = Text(w.Cols[3])
		}
	}
	out := L{}
	for _, n := range order {
		out = append(out, keys[n])
	}
	return out
}

func sshServerOf(s M) M {
	algs := M{}
	for _, a := range sshAlgorithms {
		if b, ok := s[a.scalar].([]byte); ok {
			list := L{}
			for _, n := range b {
				if name, ok := a.names[int(n)]; ok {
					list = append(list, name)
				} else {
					list = append(list, strconv.Itoa(int(n)))
				}
			}
			algs[a.kind] = list
		} else {
			algs[a.kind] = nil
		}
	}
	var def any
	if s["sshDefaultKeys"] != nil {
		def = NamedOrNil(sshKeyAlgorithm, Num(s["sshDefaultKeys"]))
		if def == nil {
			def = String(s["sshDefaultKeys"])
		}
	}
	return M{"on": Truth(s["sshOn"]), "port": Num(s["sshPort"]), "passwordAuth": Truth(s["sshPassword"]),
		"logging": Truth(s["sshLogging"]), "defaultKeys": def, "algorithms": algs, "old": sshOld}
}

func (r *R) readSignInSettings() (any, error) {
	m := append(append([]KV{}, signIn...), KV{"delayNow", delayNow})
	s, err := r.GetScalars(m, 0)
	if err != nil {
		return nil, err
	}
	out := M{}
	for _, kv := range signIn {
		out[kv.Name] = Num(s[kv.Name])
	}
	out["delayNowSec"] = Num(s["delayNow"])
	return out, nil
}

func nameOf(index []int) (string, bool) {
	if len(index) == 0 || index[0] != len(index)-1 {
		return "", false
	}
	r := make([]rune, len(index)-1)
	for i, x := range index[1:] {
		r[i] = rune(x & 0xff)
	}
	return string(r), true
}

func methodsOf(cols map[int]any, from, to int) L {
	out := L{}
	for c := from; c <= to; c++ {
		if cols[c] == nil {
			break
		}
		m := Number(cols[c])
		if m == 0 && len(out) > 0 {
			break
		}
		name := NamedOrNil(aaaMethod, m)
		if name == nil {
			name = "method " + NumStr(m)
		}
		out = append(out, name)
		if m == 0 {
			break
		}
	}
	return out
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

func (r *R) readSignInMethods() (any, error) {
	lists, authz := map[string]L{}, map[string]any{}
	for _, w := range noErr(r.WalkColumns(methodLists, []int{2, 3, 4, 5, 6, 7, 8, 10})) {
		if name, ok := nameOf(w.Index); ok {
			lists[name] = methodsOf(w.Cols, 2, 8)
			if w.Cols[10] != nil {
				authz[name] = Number(w.Cols[10]) == 1
			}
		}
	}
	level1 := noErr(r.WalkColumns(aaaLines, []int{4}))
	var keys []string
	for _, w := range level1 {
		if lineWay[w.Key] != "" {
			keys = append(keys, w.Key)
		}
	}
	l15, err := r.GetRows(aaaLines, []int{18}, keys)
	if err != nil {
		return nil, err
	}
	level15 := map[string]any{}
	for _, w := range l15 {
		level15[w.Key] = w.Cols[18]
	}
	entry := func(v any) any {
		if v == nil {
			return nil
		}
		list := Text(v)
		var l, methods any
		if list != "" {
			l = list
			if m, ok := lists[list]; ok {
				methods = m
			}
		}
		// Whether the server also decides what the user may do.
		return M{"list": l, "methods": methods, "authorization": authz[list]}
	}
	type way struct {
		name string
		m    M
	}
	var ways []way
	for _, w := range level1 {
		n := lineWay[w.Key]
		if n == "" {
			continue
		}
		ways = append(ways, way{n, M{"way": n, "signIn": entry(w.Cols[4]), "enable": entry(level15[w.Key])}})
	}
	sort.SliceStable(ways, func(i, j int) bool { return indexOf(wayOrder, ways[i].name) < indexOf(wayOrder, ways[j].name) })
	waysL := L{}
	for _, w := range ways {
		waysL = append(waysL, w.m)
	}
	cmdL := map[string]L{}
	for _, w := range noErr(r.WalkColumns(cmdLists, []int{4, 5, 6, 7, 8, 9, 10})) {
		if name, ok := nameOf(sliceInts(w.Index, 2, len(w.Index))); ok {
			cmdL[arcStr(w.Index, 0)+"."+arcStr(w.Index, 1)+"."+name] = methodsOf(w.Cols, 4, 10)
		}
	}
	commands := L{}
	for _, w := range noErr(r.WalkColumns(cmdLines, []int{6})) {
		a := w.Index
		wy := lineWay[arcStr(a, 2)+"."+arcStr(a, 3)+"."+arcStr(a, 4)]
		action := At(a, 0)
		if wy == "" || (action != 1 && action != 2) {
			continue
		}
		var list, methods any
		if t := Text(w.Cols[6]); t != "" {
			list = t
			if m, ok := cmdL[itoa(action)+"."+arcStr(a, 1)+"."+t]; ok {
				methods = m
			}
		}
		act := "accounting"
		if action == 1 {
			act = "authorization"
		}
		commands = append(commands, M{"action": act, "level": idx(a, 1), "way": wy, "list": list, "methods": methods})
	}
	return M{"ways": waysL, "commands": commands}, nil
}

// ReadAccess is readAccess: everything the Sign-in and certificates card
// shows. A part the switch does not answer is null or empty.
func (r *R) ReadAccess() (any, error) {
	s, err := r.GetScalars(accessScalars, 0)
	if err != nil {
		s = M{}
	}
	banners := r.readBanners()
	lockout, err := r.readLockout(s)
	if err != nil {
		lockout = nil
	}
	certs := r.readCertificates()
	keys, err := r.readSshKeys()
	if err != nil {
		keys = L{}
	}
	signInS, err := r.readSignInSettings()
	if err != nil {
		signInS = nil
	}
	methods, err := r.readSignInMethods()
	if err != nil {
		methods = nil
	}
	if m, ok := methods.(M); ok {
		m["authorizeConsole"], m["authorizeConfig"] = Truth(s["cmdAuthConsole"]), Truth(s["cmdAuthConfig"])
	}
	return M{
		"banners":      banners,
		"lockout":      lockout,
		"https":        M{"on": Truth(s["https"]), "port": Num(s["httpsPort"]), "certificate": Num(s["httpsCert"]), "logging": Truth(s["httpsLogging"])},
		"certificates": certs,
		"ssh":          M{"keyAuth": Truth(s["sshKeyAuth"]), "keyAlone": Truth(s["sshKeyAlone"]), "keys": keys, "server": sshServerOf(s), "hostKeys": r.readSshHostKeys(s["sshDefaultKeys"]), "sessions": r.readSshSessions()},
		"signIn":       signInS,
		"methods":      methods,
	}, nil
}
