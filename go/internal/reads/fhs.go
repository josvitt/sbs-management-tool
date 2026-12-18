package reads

import (
	"strconv"
)

// IPv6 First Hop Security (the switch's Security > IPv6 First Hop Security
// pages), CISCOSB-IPV6FHS-MIB, rlIpv6Fhs (vendor .215). Six features, each
// in a group of its own: first hop security (1), ND inspection (2), RA
// guard (3), neighbor binding (4), DHCPv6 guard (5) and IPv6 source guard
// (6). Each group has a policy table (.1), hand-made port (.2) and VLAN
// (.4) attachments, a one-row list of the VLANs the feature is on for (.6,
// four 1024-VLAN bitmaps at row 1) and its switch-wide settings as scalars.
// docs/SWITCH-NOTES.md, "IPv6 first hop security", says what was proven on
// which firmware.

const fhsBase = V + ".215"

// FhsFeature is one feature group: its sub-identifier, its key on the
// answer and in the routes, and the words the page uses.
type FhsFeature struct {
	N     int
	Key   string
	Words string
}

// FhsFeatures are the six, in the order of the switch's own menu.
var FhsFeatures = []FhsFeature{
	{1, "fhs", "First hop security"},
	{3, "raGuard", "RA guard"},
	{5, "dhcpGuard", "DHCPv6 guard"},
	{2, "ndInspection", "ND inspection"},
	{4, "binding", "Neighbor binding"},
	{6, "sourceGuard", "IPv6 source guard"},
}

// FhsFeatureOf is the feature for a key, or false.
func FhsFeatureOf(key any) (FhsFeature, bool) {
	k, _ := key.(string)
	for _, f := range FhsFeatures {
		if f.Key == k {
			return f, true
		}
	}
	return FhsFeature{}, false
}

func fhsOID(group int, rest string) string { return fhsBase + "." + strconv.Itoa(group) + "." + rest }

// fhsEnableOID is a feature's VLAN list column for VLANs part*1024+1 on.
func fhsEnableOID(group, part int) string { return fhsOID(group, "6.1."+strconv.Itoa(2+part)+".1") }

// The switch-wide settings, by name.
var fhsScalars = []KV{
	{"logDrop", fhsOID(1, "9.0")},
	{"ndValidateMac", fhsOID(2, "8.0")}, {"ndDropUnsecured", fhsOID(2, "9.0")}, {"ndSecLevelMin", fhsOID(2, "10.0")},
	{"raHopMin", fhsOID(3, "8.0")}, {"raHopMax", fhsOID(3, "9.0")}, {"raManaged", fhsOID(3, "10.0")},
	{"raOther", fhsOID(3, "11.0")}, {"raPrefMin", fhsOID(3, "12.0")}, {"raPrefMax", fhsOID(3, "13.0")},
	{"nbLifetime", fhsOID(4, "10.0")}, {"nbLog", fhsOID(4, "11.0")}, {"nbMaxVlan", fhsOID(4, "12.0")},
	{"nbMaxPort", fhsOID(4, "13.0")}, {"nbMaxMac", fhsOID(4, "14.0")}, {"nbEntries", fhsOID(4, "15.0")},
	{"nbPrefixCheck", fhsOID(4, "16.0")}, {"nbAddrConfig", fhsOID(4, "17.0")}, {"nbPrefixEntries", fhsOID(4, "21.0")},
	{"dhcpPrefMin", fhsOID(5, "8.0")}, {"dhcpPrefMax", fhsOID(5, "9.0")},
	{"errBindingFull", fhsOID(1, "11.1.2.1")}, {"errPrefixFull", fhsOID(1, "11.1.3.1")}, {"errTcamFull", fhsOID(1, "11.1.4.1")},
}

// FhsScalarOID is the OID of a switch-wide setting by its name.
func FhsScalarOID(name string) string {
	for _, kv := range fhsScalars {
		if kv.Name == name {
			return kv.OID
		}
	}
	panic(name)
}

// The flag checks of RA guard (rlRaGuardManagedConfigFlag and
// OtherConfigFlag): 0 not checked, 1 the flag must be off, 2 must be on.
var fhsFlagWords = map[int]string{0: "off", 1: "must-be-off", 2: "must-be-on"}

// The router preference limits: 0 not checked.
var fhsPrefWords = map[int]string{0: "off", 1: "low", 2: "medium", 3: "high"}

// rlNbrBindingIntegrityAddressConfig: which ways of getting an address
// the binding table accepts.
var fhsAddrConfigWords = map[int]string{1: "autoconfig", 3: "autoconfig-manual", 4: "dhcp", 5: "autoconfig-dhcp", 7: "all"}

// The policy columns' "-1" is "not set in the policy: the switch-wide
// setting applies". RlIpv6FhsSettingStatusType is 1 on, 2 off.
var fhsStatusWords = map[int]string{-1: "inherit", 1: "on", 2: "off"}

// fhsPolicyCols are each feature's policy table columns: column number,
// key, and the words for its values (nil: the number as it is).
var fhsPolicyCols = map[int][]struct {
	c     int
	key   string
	words map[int]string
}{
	1: {{2, "logDrop", fhsStatusWords}},
	2: {{2, "role", map[int]string{-1: "inherit", 1: "host", 2: "router"}}, {3, "dropUnsecured", fhsStatusWords},
		{4, "secLevelMin", nil}, {5, "validateMac", fhsStatusWords}},
	3: {{2, "role", map[int]string{-1: "inherit", 1: "host", 2: "router"}}, {3, "hopLimitMin", nil}, {4, "hopLimitMax", nil},
		{5, "managedFlag", map[int]string{-1: "inherit", 0: "off", 1: "must-be-off", 2: "must-be-on"}},
		{10, "otherFlag", map[int]string{-1: "inherit", 0: "off", 1: "must-be-off", 2: "must-be-on"}},
		{11, "prefMin", map[int]string{-1: "inherit", 0: "off", 1: "low", 2: "medium", 3: "high"}},
		{12, "prefMax", map[int]string{-1: "inherit", 0: "off", 1: "low", 2: "medium", 3: "high"}}},
	4: {{2, "role", map[int]string{-1: "inherit", 1: "perimeter", 2: "internal"}}, {3, "logBinding", fhsStatusWords},
		{4, "maxPerVlan", nil}, {5, "maxPerPort", nil}, {6, "maxPerMac", nil}, {8, "prefixValidation", fhsStatusWords},
		{9, "addressConfig", map[int]string{-1: "inherit", 1: "autoconfig", 3: "autoconfig-manual", 4: "dhcp", 5: "autoconfig-dhcp", 7: "all"}}},
	5: {{2, "role", map[int]string{-1: "inherit", 1: "client", 2: "server"}}, {7, "prefMin", nil}, {8, "prefMax", nil}},
	6: {{2, "trusted", fhsStatusWords}},
}

// fhsBuiltinPolicies are the policies the switch makes itself and keeps.
var fhsBuiltinPolicies = map[string]bool{"port_default": true, "vlan_default": true}

// fhsCounterCols are rlFirstHopSecCountersTable's columns: received and
// dropped for each message, by the words the page uses. The drop reasons
// (columns 22 to 38) come under "why".
var fhsCounterCols = []struct {
	rx, drop int
	key      string
}{
	{2, 3, "ra"}, {4, 5, "rs"}, {6, 7, "na"}, {8, 9, "ns"}, {10, 11, "redirect"},
	{12, 13, "dhcpAdvertise"}, {14, 15, "dhcpReply"}, {16, 17, "dhcpReconfigure"}, {18, 19, "dhcpRelayReply"},
	{20, 21, "dhcpLeasequeryReply"}, {39, 40, "dhcpRelease"}, {41, 42, "dhcpDecline"},
}

var fhsDropReasons = []struct {
	c   int
	key string
}{
	{22, "raGuardMessage"}, {23, "raGuardHopLimit"}, {24, "raGuardManagedFlag"}, {25, "raGuardOtherFlag"},
	{26, "raGuardRouterPref"}, {27, "raGuardPrefix"}, {28, "raGuardSource"},
	{29, "ndSourceMac"}, {30, "ndUnsecure"}, {31, "ndSecLevel"},
	{32, "dhcpGuardMessage"}, {33, "dhcpGuardSource"}, {34, "dhcpGuardPref"}, {35, "dhcpGuardAddress"},
	{36, "sourceGuardNoBinding"}, {37, "bindingIcmpv6"}, {38, "bindingDhcpv6"},
}

// vlansOfLists is the VLANs set in a feature's four lists (nil parts skip).
func vlansOfLists(lists [][]byte) L { return vlansOf(lists) }

// fhsName is an IMPLIED DisplayString index as text.
func fhsName(ix []int) string {
	b := make([]byte, 0, len(ix))
	for _, n := range ix {
		if n < 0 || n > 255 {
			return ""
		}
		b = append(b, byte(n))
	}
	return string(b)
}

// fhsInet is an InetAddress index part (type, length, bytes) as text, and
// how many arcs it took; ok false when it is not one.
func fhsInet(ix []int) (string, int, bool) {
	if len(ix) < 2 || ix[1] < 0 || len(ix) < 2+ix[1] {
		return "", 0, false
	}
	n := ix[1]
	return inetText(float64(ix[0]), ix[2:2+n]), 2 + n, true
}

func fhsInt(v any) (int, bool) {
	if v == nil {
		return 0, false
	}
	n := Number(v)
	if !isWhole(n) {
		return 0, false
	}
	return int(n), true
}

// fhsWords is a value by its words, or the number when it has none.
func fhsWords(m map[int]string, v any) any {
	n, ok := fhsInt(v)
	if !ok {
		return nil
	}
	if m == nil {
		return n
	}
	if w, ok := m[n]; ok {
		return w
	}
	return n
}

// fhsLimit is a limit where -2 means none: nil for none, else the number.
func fhsLimit(v any) any {
	n, ok := fhsInt(v)
	if !ok || n == -2 {
		return nil
	}
	return n
}

// FhsEnabled is each feature's VLAN list, read by GET: one request per
// feature (its four 128-byte columns of row 1). All 24 in one GET is too big
// for the switch's answer (tooBig on .253, 4.1.9.92). The second answer is
// false when the switch answered none of them.
func (r *R) FhsEnabled() (map[string]L, bool, error) {
	out := map[string]L{}
	any := false
	for _, f := range FhsFeatures {
		oids := make([]string, 4)
		for p := range oids {
			oids[p] = fhsEnableOID(f.N, p)
		}
		vbs, err := r.GetChunk(oids)
		if err != nil {
			return nil, false, err
		}
		lists := make([][]byte, 4)
		for p := range lists {
			if p < len(vbs) && !vbs[p].IsErr() {
				if b, ok := vbs[p].Value.([]byte); ok {
					lists[p] = b
					any = true
				}
			}
		}
		out[f.Key] = vlansOfLists(lists)
	}
	return out, any, nil
}

// ReadFhs is everything the IPv6 First Hop Security page shows.
func (r *R) ReadFhs() (any, error) {
	on, supported, err := r.FhsEnabled()
	if err != nil {
		return nil, err
	}
	if !supported {
		return M{"supported": false}, nil
	}
	s, err := r.GetScalars(fhsScalars, 0)
	if err != nil {
		return nil, err
	}
	n := func(k string) any { return fhsWords(nil, s[k]) }
	tv := func(k string) any {
		if s[k] == nil {
			return nil
		}
		return Number(s[k]) == 1
	}
	secLevel := fhsLimit(s["ndSecLevelMin"])
	settings := M{
		"logDrop": tv("logDrop"),
		"ndInspection": M{"validateMac": tv("ndValidateMac"), "dropUnsecured": tv("ndDropUnsecured"),
			"secLevelMin": secLevel},
		"raGuard": M{"hopLimitMin": n("raHopMin"), "hopLimitMax": n("raHopMax"),
			"managedFlag": fhsWords(fhsFlagWords, s["raManaged"]), "otherFlag": fhsWords(fhsFlagWords, s["raOther"]),
			"prefMin": fhsWords(fhsPrefWords, s["raPrefMin"]), "prefMax": fhsWords(fhsPrefWords, s["raPrefMax"])},
		"binding": M{"lifetime": n("nbLifetime"), "logBinding": tv("nbLog"),
			"maxPerVlan": fhsLimit(s["nbMaxVlan"]), "maxPerPort": fhsLimit(s["nbMaxPort"]), "maxPerMac": fhsLimit(s["nbMaxMac"]),
			"prefixValidation": tv("nbPrefixCheck"), "addressConfig": fhsWords(fhsAddrConfigWords, s["nbAddrConfig"])},
		"dhcpGuard": M{"prefMin": fhsLimit(s["dhcpPrefMin"]), "prefMax": fhsLimit(s["dhcpPrefMax"])},
	}

	features := L{}
	anyOn := false
	for _, f := range FhsFeatures {
		vl := on[f.Key]
		if len(vl) > 0 {
			anyOn = true
		}
		features = append(features, M{"key": f.Key, "vlans": vl})
	}

	// Every table the page shows, walked together in one stream: the
	// policies, the attachments made by hand, the neighbor binding and
	// prefix tables. Empty tables end at once.
	type tbl struct {
		oid  string
		cols []int
	}
	var tables []tbl
	for _, f := range FhsFeatures {
		pc := fhsPolicyCols[f.N]
		cols := make([]int, 0, len(pc))
		for _, c := range pc {
			cols = append(cols, c.c)
		}
		tables = append(tables, tbl{fhsOID(f.N, "1.1"), cols}, tbl{fhsOID(f.N, "2.1"), []int{3, 4, 5, 6}}, tbl{fhsOID(f.N, "4.1"), []int{2}})
	}
	bindT, prefT := tbl{fhsOID(4, "7.1"), []int{4, 5, 6, 7, 8, 10}}, tbl{fhsOID(4, "18.1"), []int{5, 6, 7}}
	tables = append(tables, bindT, prefT)
	var bases []string
	for _, t := range tables {
		for _, c := range t.cols {
			bases = append(bases, t.oid+"."+strconv.Itoa(c))
		}
	}
	vbs, _ := r.boundedWalk(bases, 1000, true)
	rowsIn := func(t tbl) []Row {
		bs := make([]string, len(t.cols))
		for i, c := range t.cols {
			bs[i] = t.oid + "." + strconv.Itoa(c)
		}
		return rowsOf(vbs, bs, t.cols)
	}

	policies := L{}
	portAtt := L{}
	vlanAtt := L{}
	for _, f := range FhsFeatures {
		pc := fhsPolicyCols[f.N]
		cols := make([]int, 0, len(pc))
		for _, c := range pc {
			cols = append(cols, c.c)
		}
		for _, w := range rowsIn(tbl{fhsOID(f.N, "1.1"), cols}) {
			name := fhsName(w.Index)
			if name == "" {
				continue
			}
			set := M{}
			for _, c := range pc {
				set[c.key] = fhsWords(c.words, w.Cols[c.c])
			}
			pol := M{"feature": f.Key, "name": name, "builtin": fhsBuiltinPolicies[name], "settings": set}
			// A policy of the lab's own: the VLANs it is attached to (its
			// four lists, one GET; the built-ins' lists are the switch's).
			if !fhsBuiltinPolicies[name] && fhsPolicyAttachable(f) {
				oids := make([]string, 4)
				for p := range oids {
					oids[p] = fhsOID(f.N, "5.1."+strconv.Itoa(2+p)+"."+impliedIx(name))
				}
				if got, err := r.GetChunk(oids); err == nil {
					lists := make([][]byte, 4)
					for p := range lists {
						if p < len(got) && !got[p].IsErr() {
							lists[p], _ = got[p].Value.([]byte)
						}
					}
					pol["vlans"] = vlansOfLists(lists)
				}
			}
			policies = append(policies, pol)
		}
		for _, w := range rowsIn(tbl{fhsOID(f.N, "2.1"), []int{3, 4, 5, 6}}) {
			if len(w.Index) < 2 {
				continue
			}
			var lists [][]byte
			for c := 3; c <= 6; c++ {
				b, _ := w.Cols[c].([]byte)
				lists = append(lists, b)
			}
			portAtt = append(portAtt, M{"feature": f.Key, "ifIndex": w.Index[0], "policy": fhsName(w.Index[1:]), "vlans": vlansOfLists(lists)})
		}
		for _, w := range rowsIn(tbl{fhsOID(f.N, "4.1"), []int{2}}) {
			if len(w.Index) != 1 {
				continue
			}
			vlanAtt = append(vlanAtt, M{"feature": f.Key, "vlan": w.Index[0], "policy": Text(w.Cols[2])})
		}
	}

	// The neighbor binding table: index vlan, address type, address.
	bindings := L{}
	for _, w := range rowsIn(bindT) {
		if len(w.Index) < 3 {
			continue
		}
		addr, _, ok := fhsInet(w.Index[1:])
		if !ok {
			continue
		}
		b := M{"vlan": w.Index[0], "address": addr, "ifIndex": fhsWords(nil, w.Cols[4]),
			"mac": MacOf(w.Cols[5]), "origin": fhsWords(map[int]string{1: "static", 2: "ndp", 3: "dhcp"}, w.Cols[6]),
			"state": fhsWords(map[int]string{0: "valid", 1: "tentative"}, w.Cols[7]), "expiresSec": fhsExpiry(w.Cols[8])}
		if w.Cols[10] != nil {
			b["tcamFull"] = Number(w.Cols[10]) == 1
		}
		bindings = append(bindings, b)
	}
	// The neighbor prefix table: index vlan, address type, address, length.
	prefixes := L{}
	for _, w := range rowsIn(prefT) {
		if len(w.Index) < 3 {
			continue
		}
		addr, used, ok := fhsInet(w.Index[1:])
		if !ok || len(w.Index) < 2+used {
			continue
		}
		prefixes = append(prefixes, M{"vlan": w.Index[0], "prefix": addr, "length": w.Index[1+used],
			"origin": fhsWords(map[int]string{1: "static", 2: "dynamic"}, w.Cols[5]), "autoconfig": Number(w.Cols[6]) == 1,
			"expiresSec": fhsExpiry(w.Cols[7])})
	}

	out := M{"supported": true, "features": features, "settings": settings, "policies": policies,
		"portAttachments": portAtt, "vlanAttachments": vlanAtt, "bindings": bindings, "prefixes": prefixes,
		"bindingCount": n("nbEntries"), "prefixCount": n("nbPrefixEntries"),
		"errors": M{"bindingTableFull": n("errBindingFull"), "prefixTableFull": n("errPrefixFull"), "tcamFull": n("errTcamFull")}}
	// The per-port counters only move while a feature is on for a VLAN, so
	// they are read only then, and only for the ports that exist.
	if anyOn {
		out["counters"] = r.fhsCounters()
	}
	return out, nil
}

// fhsExpiry is seconds to expiry, nil when it never expires.
func fhsExpiry(v any) any {
	if v == nil {
		return nil
	}
	n := Number(v)
	if n >= 4294967295 {
		return nil
	}
	return jnum(n)
}

// fhsCounters is each present port's and port channel's counters that are
// not all zero.
func (r *R) fhsCounters() L {
	ports, err := r.PresentPortsAndLags()
	if err != nil {
		return L{}
	}
	var cols []int
	for c := 2; c <= 42; c++ {
		cols = append(cols, c)
	}
	rows, err := r.GetRows(fhsOID(1, "8.1"), cols, Keys(ports))
	if err != nil {
		return L{}
	}
	out := L{}
	for _, w := range rows {
		got := M{}
		total := 0.0
		for _, c := range fhsCounterCols {
			rx, drop := Number(w.Cols[c.rx]), Number(w.Cols[c.drop])
			if rx > 0 || drop > 0 {
				got[c.key] = M{"received": jnum(rx), "dropped": jnum(drop)}
				total += rx + drop
			}
		}
		why := M{}
		for _, d := range fhsDropReasons {
			if v := Number(w.Cols[d.c]); v > 0 {
				why[d.key] = jnum(v)
				total += v
			}
		}
		if total == 0 {
			continue
		}
		out = append(out, M{"ifIndex": w.Index[0], "messages": got, "why": why})
	}
	return out
}
