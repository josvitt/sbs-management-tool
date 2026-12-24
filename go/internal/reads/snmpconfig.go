package reads

import (
	"bytes"
	"encoding/hex"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// snmp-config.js: the SNMP configuration panel's reads (recipients,
// communities, groups, users, views, the access check, the target-row
// check), and readAll.

const (
	scTargetAddr = "1.3.6.1.6.3.12.1.2.1"
	// snmpNotifyFilterProfileEntry: INDEX { IMPLIED snmpTargetParamsName }
	scFilterProfile = "1.3.6.1.6.3.13.1.2.1"
	scTargetParams  = "1.3.6.1.6.3.12.1.3.1"
	scNotify        = "1.3.6.1.6.3.13.1.1.1"
	scCommunity     = "1.3.6.1.6.3.18.1.1.1"
	scRndCommInet   = "1.3.6.1.4.1.9.6.1.101.98.5.1"
	scAuthTraps     = "1.3.6.1.2.1.11.30.0"
	scVacmViews     = "1.3.6.1.6.3.16.1.5.2.1"
	scVacmS2G       = "1.3.6.1.6.3.16.1.2.1"
	scVacmAccess    = "1.3.6.1.6.3.16.1.4.1"
	scUsmUser       = "1.3.6.1.6.3.15.1.2.2.1"
)

var (
	authProtoFull = map[string]string{
		"1.3.6.1.6.3.10.1.1.1": "none", "1.3.6.1.6.3.10.1.1.2": "MD5", "1.3.6.1.6.3.10.1.1.3": "SHA",
		"1.3.6.1.6.3.10.1.1.4": "SHA-224", "1.3.6.1.6.3.10.1.1.5": "SHA-256",
		"1.3.6.1.6.3.10.1.1.6": "SHA-384", "1.3.6.1.6.3.10.1.1.7": "SHA-512",
	}
	privProtoFull = map[string]string{
		"1.3.6.1.6.3.10.1.2.1": "none", "1.3.6.1.6.3.10.1.2.2": "DES",
		"1.3.6.1.6.3.10.1.2.3": "AES-128", "1.3.6.1.6.3.10.1.2.4": "AES", "1.3.6.1.6.3.10.1.2.5": "AES-256",
	}
	mpModel    = map[int]string{0: "v1", 1: "v2c", 2: "v2u", 3: "v3"}
	secLevel   = map[int]string{1: "noAuthNoPriv", 2: "authNoPriv", 3: "authPriv"}
	notifyType = map[int]string{1: "trap", 2: "inform"}
	rndAccess  = map[int]string{1: "read-only", 2: "read-write", 3: "super"}
	rndTrapVer = map[int]string{1: "v1", 2: "v2c", 3: "v3", 4: "disabled"}
)

// SnmpMeta is the credential in use: { version, community, user }.
type SnmpMeta struct {
	Version, Community, User any
}

// scBundle is snmpConfigBundle's get and walk (walks kept for readAll).
type scBundle struct {
	r     *R
	walks map[string][]VB
}

func (b *scBundle) walk(base string) []VB {
	if b.walks != nil {
		if w, ok := b.walks[base]; ok {
			return w
		}
	}
	w := b.r.WalkRawAll(base)
	if b.walks != nil {
		b.walks[base] = w
	}
	return w
}

// get is one GET: values raw, nil for a varbind error.
func (b *scBundle) get(oids []string) ([]VB, error) {
	vbs, err := b.r.GetChunk(oids)
	if err != nil {
		return nil, err
	}
	for i := range vbs {
		if vbs[i].IsErr() {
			vbs[i].Value = nil
		}
	}
	return vbs, nil
}

// latin1Of is Buffer.from(s, 'latin1').
func latin1Of(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, len(u))
	for i, c := range u {
		out[i] = byte(c)
	}
	return out
}

// latin1Str is buf.toString('latin1').
func latin1Str(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// valBytes normalises a value to bytes.
func valBytes(v any) []byte {
	switch x := v.(type) {
	case []byte:
		return x
	case int64, uint64, int, float64:
		return []byte(String(x))
	case nil:
		return []byte{}
	}
	return latin1Of(String(v))
}

// jint is valInt's answer: null, NaN, or a number.
type jint struct {
	n    float64
	null bool
}

func (j jint) is(n float64) bool { return !j.null && j.n == n }

// truthy is `valInt(x) || ...` taking the left side.
func (j jint) truthy() bool { return !j.null && j.n != 0 && !math.IsNaN(j.n) }

// json is the number as an answer carries it (null for null and NaN).
func (j jint) json() any {
	if j.null || math.IsNaN(j.n) {
		return nil
	}
	return j.n
}

func (j jint) key() (int, bool) {
	if j.null || math.IsNaN(j.n) || j.n != math.Trunc(j.n) {
		return 0, false
	}
	return int(j.n), true
}

// orEmpty is `valInt(x) || ”`.
func (j jint) orEmpty() any {
	if j.truthy() {
		return j.n
	}
	return ""
}

func jsParseInt(s string) float64 {
	s = strings.TrimLeftFunc(s, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\v' || r == '\f' || r == 0xA0 || r == 0xFEFF
	})
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return math.NaN()
	}
	f, _ := strconv.ParseFloat(s[:i], 64)
	if neg {
		f = -f
	}
	return f
}

// valInt is a value as an integer.
func valInt(v any) jint {
	switch x := v.(type) {
	case int64:
		return jint{n: float64(x)}
	case uint64:
		return jint{n: float64(x)}
	case []byte:
		return jint{n: jsParseInt(latin1Str(x))}
	}
	n := jsParseInt(String(v))
	if math.IsNaN(n) {
		return jint{null: true}
	}
	return jint{n: n}
}

func valOidStr(v any) string {
	if v == nil {
		return ""
	}
	return String(v)
}

func bytesToStr(v any) string { return snmpx.JSUTF8(valBytes(v)) }

func isPrintable(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c < 32 || c >= 127 {
			return false
		}
	}
	return true
}

var trailingNULs = regexp.MustCompile(`\x00+$`)

// showName decodes a switch-internal name with an embedded IPv4 address.
// A community's own group (V_SNR-, or V_SNV6R- by IPv6) shows as its prefix
// and the community, since that name has its address at the end.
func showName(b []byte) string {
	if c := ownGroupCommunity(b); c != nil && isPrintable(c) {
		return string(b[:bytes.IndexByte(b, '-')+1]) + string(c)
	}
	for _, p := range []string{"TR-", "IR-", "T3R-", "I3R-", "InR-", "SNR-", "InV6R-", "SSNR-"} {
		pb := []byte(p)
		if len(b) >= len(pb)+4 && bytes.Equal(b[:len(pb)], pb) {
			a := b[len(pb) : len(pb)+4]
			ip := itoa(int(a[0])) + "." + itoa(int(a[1])) + "." + itoa(int(a[2])) + "." + itoa(int(a[3]))
			rest := trailingNULs.ReplaceAllString(latin1Str(b[len(pb)+4:]), "")
			if rest != "" {
				return p + ip + " " + rest
			}
			return p + ip
		}
	}
	if isPrintable(b) {
		return trailingNULs.ReplaceAllString(latin1Str(b), "")
	}
	return "0x" + hex.EncodeToString(b)
}

type scRow struct {
	idx  []int
	cols map[int]any
}

// tableRows is a walk as rows by index, in the order met.
func tableRows(walk []VB, base string) []*scRow {
	baseParts := strings.Split(base, ".")
	var out []*scRow
	at := map[string]*scRow{}
	for _, vb := range walk {
		parts := strings.Split(vb.OID, ".")
		if len(parts) <= len(baseParts) {
			continue
		}
		match := true
		for i := range baseParts {
			if jsNumStr(parts[i]) != jsNumStr(baseParts[i]) {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		col, _ := strconv.Atoi(parts[len(baseParts)])
		idxParts := parts[len(baseParts)+1:]
		idx := make([]int, len(idxParts))
		for i, p := range idxParts {
			idx[i], _ = strconv.Atoi(p)
		}
		key := strings.Join(idxParts, ".")
		row, ok := at[key]
		if !ok {
			row = &scRow{idx: idx, cols: map[int]any{}}
			at[key] = row
			out = append(out, row)
		}
		row.cols[col] = vb.Value
	}
	return out
}

func jsNumStr(s string) string { return NumStr(strNumber(s)) }

// bufOf is Buffer.from(array of numbers).
func bufOf(idx []int) []byte {
	out := make([]byte, len(idx))
	for i, n := range idx {
		out[i] = byte(n)
	}
	return out
}

func joinIdx(idx []int) string {
	s := make([]string, len(idx))
	for i, n := range idx {
		s[i] = itoa(n)
	}
	return strings.Join(s, ".")
}

func ipPort6(b []byte) string {
	if len(b) == 6 {
		return itoa(int(b[0])) + "." + itoa(int(b[1])) + "." + itoa(int(b[2])) + "." + itoa(int(b[3])) + ":" + itoa(int(b[4])<<8|int(b[5]))
	}
	return "0x" + hex.EncodeToString(b)
}

func (c *scRow) has(col int) bool { v, ok := c.cols[col]; return ok && v != nil }

func (c *scRow) latin1(col int) string {
	if !c.has(col) {
		return ""
	}
	return latin1Str(valBytes(c.cols[col]))
}

func (c *scRow) utf8(col int) string {
	if !c.has(col) {
		return ""
	}
	return bytesToStr(c.cols[col])
}

func namedJ(m map[int]string, j jint) string {
	if k, ok := j.key(); ok {
		return m[k]
	}
	return ""
}

// listRecipients is the notification recipients.
func (b *scBundle) listRecipients(all bool) M {
	addrW := b.walk(scTargetAddr)
	paramW := b.walk(scTargetParams)
	notifyW := b.walk(scNotify)
	commW := b.walk(scCommunity)
	authRaw := jint{null: true}
	if r, err := b.get([]string{scAuthTraps}); err == nil && len(r) > 0 {
		authRaw = valInt(r[0].Value)
	}
	notifyReadable := len(notifyW) > 0
	params := map[string]*scRow{}
	for _, row := range tableRows(paramW, scTargetParams) {
		params[latin1Str(bufOf(row.idx))] = row
	}
	tagRows := map[string][]*scRow{}
	for _, row := range tableRows(notifyW, scNotify) {
		st := valInt(row.cols[5])
		if !st.null && !st.is(1) {
			continue
		}
		tag := row.latin1(2)
		tagRows[tag] = append(tagRows[tag], row)
	}
	comm := tableRows(commW, scCommunity)
	// Filter Name: the profile a recipient's parameters row points at.
	filterOf := map[string]any{}
	if len(tableRows(addrW, scTargetAddr)) > 0 {
		for _, row := range tableRows(b.walk(scFilterProfile), scFilterProfile) {
			filterOf[latin1Str(bufOf(row.idx))] = row.utf8(1)
		}
	}
	recipients := L{}
	for _, row := range tableRows(addrW, scTargetAddr) {
		nameB := bufOf(row.idx)
		taddr := []byte{}
		if row.has(3) {
			taddr = valBytes(row.cols[3])
		}
		ip, port, ifIndex := readDest(valOidStr(row.cols[2]), taddr)
		tagList := row.latin1(6)
		var tags []string
		if tagList != "" {
			tags = append(tags, tagList)
		}
		for _, t := range jsSpaces.Split(tagList, -1) {
			if t != "" && !containsStr(tags, t) {
				tags = append(tags, t)
			}
		}
		var types []string
		for _, t := range tags {
			for _, nr := range tagRows[t] {
				n := namedJ(notifyType, valInt(nr.cols[3]))
				if n == "" {
					n = "trap"
				}
				if !containsStr(types, n) {
					types = append(types, n)
				}
			}
		}
		sort.Strings(types)
		if len(types) == 0 && notifyReadable && !all {
			continue
		}
		pName := row.latin1(7)
		p := params[pName]
		if p == nil && pName != "" {
			p = params[string(rune(len(utf16.Encode([]rune(pName)))))+pName]
		}
		pCols := map[int]any{}
		if p != nil {
			pCols = p.cols
		}
		pr := &scRow{cols: pCols}
		model := valInt(pCols[2])
		isCommunity := model.is(0) || model.is(1)
		community := ""
		var pSec *string
		if pr.has(4) {
			s := pr.latin1(4)
			pSec = &s
		}
		for _, cc := range comm {
			ttag := cc.latin1(6)
			csec := cc.latin1(3)
			if (ttag != "" && containsStr(tags, ttag)) || (ttag == "" && pSec != nil && csec == *pSec) {
				community = cc.utf8(2)
				break
			}
		}
		var secName string
		if isCommunity {
			secName = community
			if secName == "" {
				var v any = []byte{}
				if Truthy(pCols[4]) || isBytesNonNil(pCols[4]) {
					v = pCols[4]
				}
				secName = showName(valBytes(v))
			}
		} else {
			secName = pr.utf8(4)
		}
		typ := "?"
		if len(types) > 0 {
			typ = strings.Join(types, "/")
		} else if notifyReadable {
			typ = "not a recipient"
		}
		version, level := "?", "?"
		if p != nil {
			version = namedJ(mpModel, model)
			if version == "" {
				version = "?"
			}
			level = namedJ(secLevel, valInt(pCols[5]))
			if level == "" {
				level = "?"
			}
		}
		var timeout any
		if row.has(4) {
			t := valInt(row.cols[4])
			n := 0.0
			if t.truthy() {
				n = t.n
			}
			timeout = n / 100
		}
		status := valInt(row.cols[9])
		var st any = status.orEmpty()
		if status.is(1) {
			st = "active"
		}
		recipient := M{
			"key":    M{"source": "target", "index": joinIdx(row.idx)},
			"source": "SNMP-TARGET-MIB", "name": showName(nameB),
			"address": ip, "port": port, "type": typ, "version": version,
			"security_name": secName, "security_level": level,
			"filter": filterOf[pName], "timeout_s": timeout, "retries": valInt(row.cols[5]).json(), "status": st,
		}
		if ifIndex != nil {
			recipient["ifIndex"] = ifIndex
		}
		recipients = append(recipients, recipient)
	}
	auth := "unknown"
	if authRaw.is(1) {
		auth = "enabled"
	} else if authRaw.is(2) {
		auth = "disabled"
	}
	return M{"recipients": recipients, "auth_failure_traps": auth, "sources": b.r.readSourceIfs("informs", "traps")}
}

// isBytesNonNil: a Buffer is truthy even when empty.
func isBytesNonNil(v any) bool { _, ok := v.([]byte); return ok }

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func decodeInetAddr(atype int, b []byte) string {
	if atype == 1 && len(b) >= 4 {
		return itoa(int(b[0])) + "." + itoa(int(b[1])) + "." + itoa(int(b[2])) + "." + itoa(int(b[3]))
	}
	if atype == 2 && len(b) >= 16 {
		parts := make([]string, 16)
		for i := 0; i < 16; i++ {
			parts[i] = strconv.FormatInt(int64(b[i]), 16)
		}
		return strings.Join(parts, ":")
	}
	if len(b) > 0 {
		return "0x" + hex.EncodeToString(b)
	}
	return "0.0.0.0"
}

func sliceTo(a []int, from, to int) []int {
	if from > len(a) {
		from = len(a)
	}
	if to > len(a) || to < 0 {
		to = len(a)
	}
	if to < from {
		return []int{}
	}
	return a[from:to]
}

func sliceBytes(a []byte, from, to int) []byte {
	if from > len(a) {
		from = len(a)
	}
	if to > len(a) || to < 0 {
		to = len(a)
	}
	if to < from {
		return []byte{}
	}
	return a[from:to]
}

// listCommunities is the communities.
func (b *scBundle) listCommunities() M {
	rows := L{}
	seen := map[string]bool{}
	for _, row := range tableRows(b.walk(scRndCommInet), scRndCommInet) {
		idx := row.idx
		atype, alen := At(idx, 0), At(idx, 1)
		rest := sliceTo(idx, 2, -1)
		addr := decodeInetAddr(atype, bufOf(sliceTo(rest, 0, max(alen, 0))))
		community := snmpx.JSUTF8(bufOf(sliceTo(rest, max(alen, 0), -1)))
		station := addr
		if addr == "0.0.0.0" || addr == "::" {
			station = "any"
		}
		acc := valInt(row.cols[4])
		access := namedJ(rndAccess, acc)
		if access == "" {
			if acc.null {
				access = ""
			} else {
				access = NumStr(acc.n)
			}
		}
		status := valInt(row.cols[6])
		var st any = status.orEmpty()
		if status.is(1) {
			st = "enable"
		}
		rows = append(rows, M{"source": "rndCommunityInet", "community": community, "station": station,
			"access": access, "traps": namedJ(rndTrapVer, valInt(row.cols[5])), "status": st,
			"key": M{"source": "rndInet", "index": joinIdx(idx)}})
		seen[community] = true
	}
	commW := b.walk(scCommunity)
	s2g := tableRows(b.walk(scVacmS2G), scVacmS2G)
	acc := tableRows(b.walk(scVacmAccess), scVacmAccess)
	groupOf := func(sec []byte) []byte {
		for _, g := range s2g {
			raw := bufOf(g.idx)
			if len(raw) >= 2 && raw[0] == 2 && bytes.Equal(raw[2:], sec) && g.has(3) {
				return valBytes(g.cols[3])
			}
		}
		return nil
	}
	accessModeFor := func(group []byte) (string, string) {
		if group == nil {
			return "unknown", ""
		}
		for _, a := range acc {
			raw := bufOf(a.idx)
			glen := 0
			if len(raw) > 0 {
				glen = int(raw[0])
			}
			if bytes.Equal(sliceBytes(raw, 1, 1+glen), group) {
				read, write := a.utf8(5), a.utf8(6)
				access := "unknown"
				if write != "" {
					access = "read-write"
					if read == "DefaultSuper" {
						access = "SNMP Admin"
					}
				} else if read != "" {
					access = "read-only"
				}
				return access, read
			}
		}
		return "unknown", ""
	}
	// The station a community is for: the address of the target rows its tag
	// names, any where one of them is for every address.
	targets := tableRows(b.walk(scTargetAddr), scTargetAddr)
	stationOf := func(tag string) (string, any) {
		station, zone := "any", any(nil)
		for _, t := range targets {
			nm := bufOf(t.idx)
			if tag == "" || !(bytes.HasPrefix(nm, []byte("InR-")) || bytes.HasPrefix(nm, []byte("InV6R-"))) || !containsStr(tagsOf(t.latin1(6)), tag) {
				continue
			}
			addr, _, ifx := readDest(valOidStr(t.cols[2]), valBytes(t.cols[3]))
			if addr == "0.0.0.0" || addr == "::" {
				return "any", nil
			}
			station, zone = addr, ifx
		}
		return station, zone
	}
	for _, cc := range tableRows(commW, scCommunity) {
		iname := bufOf(cc.idx)
		name := cc.utf8(2)
		sec := []byte{}
		if cc.has(3) {
			sec = valBytes(cc.cols[3])
		}
		// The row of a community for every station is named SSNR-, for one
		// station SNR- or, by IPv6, SNV6R- (an earlier form of the app: SSNR-
		// for all). The one for the address inside the switch is not listed,
		// as its own pages do not.
		station6 := bytes.HasPrefix(iname, []byte("SNV6R-")) && bytes.HasPrefix(sec, []byte("SNV6R-"))
		own := bytes.HasPrefix(iname, []byte("SSNR-")) || bytes.HasPrefix(iname, []byte("SNR-"))
		if !station6 && !(own && bytes.HasPrefix(sec, []byte("SNR-"))) || bytes.HasSuffix(sec, []byte(ownStation)) {
			continue
		}
		if seen[name] {
			continue
		}
		vGroup := groupOf(sec)
		access, view := accessModeFor(vGroup)
		// A Basic community has a group of its own, V_ and its security
		// name; an Advanced one is in a group from the Groups page.
		group := ""
		if len(vGroup) > 0 && !bytes.HasPrefix(vGroup, []byte("V_")) {
			group = snmpx.JSUTF8(vGroup)
		}
		status := valInt(cc.cols[8])
		var st any = status.orEmpty()
		if status.is(1) {
			st = "enable"
		}
		station, ifIndex := stationOf(cc.latin1(6))
		entry := M{"source": "snmpCommunity", "community": name, "station": station, "access": access,
			"view": view, "traps": "", "status": st, "group": group,
			"key": M{"source": "snmpComm", "index": joinIdx(cc.idx), "community": name}}
		if ifIndex != nil {
			entry["ifIndex"] = ifIndex
		}
		rows = append(rows, entry)
	}
	groups := L{}
	for _, g := range b.communityGroups() {
		groups = append(groups, strings.TrimPrefix(g, "G_"))
	}
	return M{"communities": rows, "groups": groups}
}

// listGroups is the SNMPv3 groups.
func (b *scBundle) listGroups() M {
	s2g := tableRows(b.walk(scVacmS2G), scVacmS2G)
	acc := tableRows(b.walk(scVacmAccess), scVacmAccess)
	usmNames := map[string]bool{}
	for _, u := range tableRows(b.walk(scUsmUser), scUsmUser) {
		elen := At(u.idx, 0)
		rest := sliceTo(u.idx, 1+max(elen, 0), -1)
		if len(rest) > 0 {
			nlen := rest[0]
			nm := bufOf(sliceTo(rest, 1, 1+nlen))
			if len(nm) == 0 {
				nm = bufOf(sliceTo(rest, 1, -1))
			}
			if len(nm) > 0 {
				usmNames[latin1Str(nm)] = true
			}
		}
	}
	communityNames := map[string]bool{}
	for _, c := range tableRows(b.walk(scCommunity), scCommunity) {
		if c.has(2) {
			communityNames[c.utf8(2)] = true
		}
	}
	type grp struct {
		group   string
		members []string
	}
	var order []string
	groups := map[string]*grp{}
	for _, g := range s2g {
		if len(g.idx) == 0 || g.idx[0] != 3 {
			continue
		}
		sec := latin1Str(bufOf(sliceTo(g.idx, 2, -1)))
		group := g.latin1(3)
		if group == "" || ownGroupRe.MatchString(group) || !usmNames[sec] {
			continue
		}
		if groups[group] == nil {
			groups[group] = &grp{group: group}
			order = append(order, group)
		}
		groups[group].members = append(groups[group].members, sec)
	}
	groupOf := func(a *scRow) string {
		raw := bufOf(a.idx)
		glen := 0
		if len(raw) > 0 {
			glen = int(raw[0])
		}
		return latin1Str(sliceBytes(raw, 1, 1+glen))
	}
	for _, a := range acc {
		group := groupOf(a)
		if At(a.idx, len(a.idx)-2) != 3 || groups[group] != nil || ownGroupRe.MatchString(group) {
			continue
		}
		if strings.HasPrefix(group, "G_") && communityNames[group[2:]] {
			continue
		}
		groups[group] = &grp{group: group}
		order = append(order, group)
	}
	lvlName := map[int]string{1: "noAuthNoPriv", 2: "authNoPriv", 3: "authPriv"}
	lvl := func(l int) any {
		if n, ok := lvlName[l]; ok {
			return n
		}
		return l
	}
	out := L{}
	for _, group := range order {
		g := groups[group]
		display := strings.TrimPrefix(group, "G_")
		if !strings.HasPrefix(group, "G_") {
			display = group
		}
		perLevel := M{}
		var levels []int
		for _, a := range acc {
			if groupOf(a) != group {
				continue
			}
			level := At(a.idx, len(a.idx)-1)
			perLevel[String(lvl(level))] = M{"read": a.utf8(5), "write": a.utf8(6), "notify": a.utf8(7)}
			found := false
			for _, l := range levels {
				found = found || l == level
			}
			if !found {
				levels = append(levels, level)
			}
		}
		sort.SliceStable(levels, func(i, j int) bool { return itoa(levels[i]) < itoa(levels[j]) })
		names := make([]string, len(levels))
		lv := L{}
		for i, l := range levels {
			names[i] = String(lvl(l))
			lv = append(lv, l)
		}
		level := strings.Join(names, ", ")
		if level == "" {
			level = "—"
		}
		members := strings.Join(g.members, ", ")
		out = append(out, M{"group": display, "members": members, "level": level, "views": perLevel,
			"key": M{"group": group, "display": display, "levels": lv}})
	}
	return M{"groups": out}
}

// listViewNames is the distinct VACM view names, and the View Table: each
// view's subtrees, included or excluded, with who uses the view and whether
// the row is the switch's own (snmpviews.go).
func (b *scBundle) listViewNames(meta SnmpMeta) M {
	set := map[string]bool{}
	table := L{}
	var names []string
	users, own := b.viewUsers(meta)
	for _, v := range b.viewRows() {
		nm := latin1Str(v.name)
		if !set[nm] {
			set[nm] = true
			names = append(names, nm)
		}
		usedBy := L{}
		for _, u := range users[nm] {
			usedBy = append(usedBy, u)
		}
		table = append(table, M{"view": nm, "subtree": v.subtree(), "included": v.included, "readOnly": v.readOnly,
			"usedBy": usedBy, "inUse": own[nm], "key": M{"index": v.index}})
	}
	sort.SliceStable(names, func(i, j int) bool { return utf16Less(names[i], names[j]) })
	out := L{}
	for _, n := range names {
		out = append(out, n)
	}
	return M{"views": out, "table": table}
}

// ownGroupRe is a Basic community's own group.
var ownGroupRe = regexp.MustCompile(`^V_SN(V6)?R-`)

// listUsers is the SNMPv3 users.
func (b *scBundle) listUsers() M {
	usm := tableRows(b.walk(scUsmUser), scUsmUser)
	groupFor := map[string]string{}
	for _, g := range tableRows(b.walk(scVacmS2G), scVacmS2G) {
		if At(g.idx, 0) != 3 {
			continue
		}
		sec := latin1Str(bufOf(sliceTo(g.idx, 2, -1)))
		grp := g.latin1(3)
		groupFor[sec] = strings.TrimPrefix(grp, "G_")
		if !strings.HasPrefix(grp, "G_") {
			groupFor[sec] = grp
		}
	}
	out := L{}
	for _, u := range usm {
		elen := At(u.idx, 0)
		rest := sliceTo(u.idx, 1+max(elen, 0), -1)
		nlen := At(rest, 0)
		name := snmpx.JSUTF8(bufOf(sliceTo(rest, 1, 1+max(nlen, 0))))
		if nlen < 0 {
			name = ""
		}
		if ownGroupRe.MatchString(name) {
			continue
		}
		auth := authProtoFull[valOidStr(u.cols[5])]
		if auth == "" {
			auth = "none"
		}
		priv := privProtoFull[valOidStr(u.cols[8])]
		if priv == "" {
			priv = "none"
		}
		status := valInt(u.cols[13])
		var st any = status.orEmpty()
		if status.is(1) {
			st = "active"
		}
		out = append(out, M{"name": name, "auth": auth, "priv": priv, "group": groupFor[name],
			"status": st, "engineId": hexOrNil(bufOf(sliceTo(u.idx, 1, 1+max(elen, 0)))), "key": M{"index": joinIdx(u.idx)}})
	}
	return M{"users": out}
}

func metaStr(v any) string {
	if v == nil {
		return ""
	}
	return String(v)
}

// writeViewFor says whether the credential's group has a write view.
func (b *scBundle) writeViewFor(meta SnmpMeta) (any, string) {
	s2g := tableRows(b.walk(scVacmS2G), scVacmS2G)
	acc := tableRows(b.walk(scVacmAccess), scVacmAccess)
	var cands [][]byte
	if Truthy(meta.Version) && metaStr(meta.Version) != "3" {
		want, want6 := latin1Of("SNR-"+orStr(meta.Community)), latin1Of("SNV6R-"+orStr(meta.Community))
		for _, g := range s2g {
			raw := bufOf(g.idx)
			if len(raw) >= 2 && (bytes.HasPrefix(raw[2:], want) || bytes.HasPrefix(raw[2:], want6)) && g.has(3) {
				cands = append(cands, valBytes(g.cols[3]))
			}
		}
	} else {
		uname := latin1Of(orStr(meta.User))
		for _, g := range s2g {
			raw := bufOf(g.idx)
			if len(raw) >= 2 && raw[0] == 3 && bytes.Equal(raw[2:], uname) && g.has(3) {
				cands = append(cands, valBytes(g.cols[3]))
			}
		}
	}
	if len(cands) == 0 {
		return nil, "could not resolve this credential’s group"
	}
	for _, grp := range cands {
		for _, a := range acc {
			raw := bufOf(a.idx)
			glen := 0
			if len(raw) > 0 {
				glen = int(raw[0])
			}
			if bytes.Equal(sliceBytes(raw, 1, 1+glen), grp) {
				wv := []byte{}
				if a.has(6) {
					wv = valBytes(a.cols[6])
				}
				if len(wv) > 0 {
					return true, "group '" + showName(grp) + "' has write view '" + latin1Str(wv) + "'"
				}
			}
		}
	}
	return false, "group '" + showName(cands[0]) + "' has an empty write view — reads work but writes fail"
}

// orStr is `x || ”` for a string.
func orStr(v any) string {
	if !Truthy(v) {
		return ""
	}
	return String(v)
}

var groupRe = regexp.MustCompile(`group '([^']+)'`)

// accessCheck says what the credential in use can do with SNMP configuration.
func (b *scBundle) accessCheck(meta SnmpMeta) M {
	readable := len(tableRows(b.walk(scCommunity), scCommunity)) > 0
	var writable, group any
	detail := ""
	if readable {
		writable, detail = b.writeViewFor(meta)
		if m := groupRe.FindStringSubmatch(detail); m != nil {
			group = m[1]
		}
	}
	who := "user"
	if Truthy(meta.Version) && metaStr(meta.Version) != "3" {
		who = "community"
	}
	var level, summary string
	switch {
	case !readable:
		level = "limited"
		summary = "This " + who + " is not an SNMP Admin (DefaultSuper): the SNMP configuration tables are hidden from it, so recipients, communities, groups and users cannot be shown. Connect with a DefaultSuper " + who + " to use these features."
	case writable == false:
		level = "readonly"
		summary = "This " + who + " can view SNMP configuration but is not an SNMP Admin (no DefaultSuper write view), so adding, editing and deleting are unavailable. Connect with a DefaultSuper " + who + " to make changes."
	default:
		level = "full"
		if writable == true {
			summary = "This " + who + " has SNMP Admin (DefaultSuper) access — all configuration features are available."
		} else {
			summary = "This " + who + " can view SNMP configuration; making changes needs a DefaultSuper write view."
		}
	}
	return M{"level": level, "readable": readable, "writable": writable, "group": group, "detail": detail, "summary": summary}
}

// checkTargetRows lists malformed snmpTargetAddrTable rows.
func (b *scBundle) checkTargetRows() M {
	bad := L{}
	const udp4, udp4b, udp6, udp6z = "1.3.6.1.6.1.1", "1.3.6.1.2.1.100.1.1", "1.3.6.1.2.1.100.1.2", "1.3.6.1.2.1.100.1.4"
	for _, row := range tableRows(b.walk(scTargetAddr), scTargetAddr) {
		name := showName(bufOf(row.idx))
		domain := ""
		if row.has(2) {
			domain = valOidStr(row.cols[2])
		}
		taddr := []byte{}
		if row.has(3) {
			taddr = valBytes(row.cols[3])
		}
		var status any
		if row.has(9) {
			status = valInt(row.cols[9]).json()
		}
		reason := ""
		switch {
		case domain != "" && (domain == udp4 || domain == udp4b):
			if len(taddr) != 6 {
				reason = "IPv4 transport domain but TAddress is " + itoa(len(taddr)) + " byte(s), not 6"
			}
		case domain != "" && (domain == udp6 || domain == udp6z):
			// The address and its port, with the zone of a link-local one between.
			if len(taddr) != 18 && len(taddr) != 20 && len(taddr) != 22 && len(taddr) != 24 {
				reason = "IPv6 transport domain but TAddress is " + itoa(len(taddr)) + " byte(s)"
			}
		case domain != "":
			reason = "unrecognised transport domain " + domain
		case len(taddr) > 0:
			reason = "TAddress set but transport domain missing"
		}
		if reason != "" {
			bad = append(bad, M{"name": name, "index": joinIdx(row.idx), "domain": domain, "taddrLen": len(taddr),
				"status": status, "reason": reason, "destroyOid": scTargetAddr + ".9." + joinIdx(row.idx)})
		}
	}
	return M{"bad": bad}
}

// markInUse flags the community or user this app is connected with.
func markInUse(result M, listKey, field string, current any) M {
	if !Truthy(current) {
		return result
	}
	if list, ok := result[listKey].(L); ok {
		for _, x := range list {
			if row, ok := x.(M); ok && row[field] == String(current) {
				row["inUse"] = true
			}
		}
	}
	return result
}

func withOK(m M) M {
	out := M{"ok": true}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// SnmpConfigAction is one read action of POST /api/snmp-config/:action;
// ok false when the action is not a read.
func (r *R) SnmpConfigAction(action string, meta SnmpMeta, all any) (M, bool) {
	b := &scBundle{r: r}
	v3 := metaStr(meta.Version) == "3"
	switch action {
	case "access":
		return b.accessCheck(meta), true
	case "recipients":
		return b.listRecipients(Truthy(all)), true
	case "communities":
		var cur any = false
		if !v3 {
			cur = meta.Community
		}
		return markInUse(b.listCommunities(), "communities", "community", cur), true
	case "groups":
		return b.listGroups(), true
	case "users":
		var cur any = false
		if v3 {
			cur = meta.User
		}
		return markInUse(b.listUsers(), "users", "name", cur), true
	case "views":
		b.walks = map[string][]VB{}
		return b.listViewNames(meta), true
	case "target-check":
		return b.checkTargetRows(), true
	}
	return nil, false
}

// ReadSnmpConfig is readAll: the access check and the six lists, each table
// walked once.
func (r *R) ReadSnmpConfig(meta SnmpMeta) M {
	b := &scBundle{r: r, walks: map[string][]VB{}}
	v3 := metaStr(meta.Version) == "3"
	d := M{"access": withOK(b.accessCheck(meta))}
	if d["access"].(M)["level"] == "limited" {
		return d
	}
	d["recips"] = withOK(b.listRecipients(false))
	var cc any = false
	if !v3 && Truthy(meta.Community) {
		cc = meta.Community
	}
	d["comms"] = withOK(markInUse(b.listCommunities(), "communities", "community", cc))
	d["groups"] = withOK(b.listGroups())
	var cu any = false
	if v3 && Truthy(meta.User) {
		cu = meta.User
	}
	d["users"] = withOK(markInUse(b.listUsers(), "users", "name", cu))
	d["tcheck"] = withOK(b.checkTargetRows())
	d["views"] = withOK(b.listViewNames(meta))
	return d
}
