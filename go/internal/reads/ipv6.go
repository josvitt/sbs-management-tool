package reads

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// switch-ipv6.js readIpv6.

const mib2IP = "1.3.6.1.2.1.4"

var (
	v6Iface     = mib2IP + ".30.1"
	v6RlIface   = V + ".26.20.1"
	v6Addr      = mib2IP + ".34.1"
	v6RlAddr    = V + ".26.36.1"
	v6Prefix    = mib2IP + ".32.1"
	v6Route     = mib2IP + ".24.7.1"
	v6RlStatic  = V + ".26.28.1"
	v6DefRouter = mib2IP + ".37.1"
	v6RaPrefix  = V + ".129.6.1"
	v6Dhcp6     = V + ".214.2.3.1"
	v6DNS       = V + ".93.15.1"
	v6DuidEn    = V + ".214.1.1.0" // rlDhcpv6DuidEn
	v6LLZone    = V + ".129.3.0"   // rlipv6LLDefaultZone

	v6Origin     = map[int]string{1: "other", 2: "manual", 4: "dhcp", 5: "linklayer", 6: "random"}
	v6AddrType   = map[int]string{1: "unicast", 2: "anycast", 3: "broadcast"}
	v6AddrStatus = map[int]string{1: "preferred", 2: "deprecated", 3: "invalid", 4: "inaccessible", 5: "unknown", 6: "tentative", 7: "duplicate", 8: "optimistic"}
	v6RouteProto = map[int]string{1: "other", 2: "local", 3: "static", 8: "rip", 13: "ospf"}
	v6RouteType  = map[int]string{1: "other", 2: "reject", 3: "local", 4: "remote", 5: "blackhole"}
	v6DNSSource  = map[int]string{1: "static", 3: "dhcpv6", 4: "dhcpv4"}
	v6Dhcp6Mode  = map[int]string{1: "dhcp", 2: "off", 3: "autoconfig", 4: "both"}
)

var displayNumRe = regexp.MustCompile(`\((-?\d+)\)\s*$`)

// dnum is a walked value may be display text ("down
// (2)", "1,500"). NaN stays NaN (math.NaN) here; jnum makes it null.
func dnum(v any) (float64, bool) {
	if v == nil {
		return 0, false
	}
	if s, ok := v.(string); ok && s == "" {
		return 0, false
	}
	s := String(v)
	if m := displayNumRe.FindStringSubmatch(s); m != nil {
		return strNumber(m[1]), true
	}
	if _, ok := v.([]byte); ok {
		return strNumber(strings.ReplaceAll(s, ",", "")), true
	}
	switch v.(type) {
	case string:
		return strNumber(strings.ReplaceAll(s, ",", "")), true
	}
	return Number(v), true
}

func dnumA(v any) any {
	f, ok := dnum(v)
	if !ok {
		return nil
	}
	return jnum(f)
}

func dnumIs(v any, n float64) bool {
	f, ok := dnum(v)
	return ok && f == n
}

func word(m map[int]string, v any) any {
	if v == nil {
		return nil
	}
	f, ok := dnum(v)
	if ok && f == math.Trunc(f) {
		if s, ok := m[int(f)]; ok && s != "" {
			return s
		}
	}
	return String(v)
}

func v6Text(bytes []int) string {
	at := func(i int) int {
		if i < len(bytes) {
			return bytes[i]
		}
		return 0
	}
	words := make([]string, 8)
	for i := 0; i < 16; i += 2 {
		words[i/2] = strconv.FormatInt(int64(int32((at(i)<<8)|at(i+1))), 16)
	}
	best, bestLen := -1, 1
	for i := 0; i < 8; {
		if words[i] != "0" {
			i++
			continue
		}
		j := i
		for j < 8 && words[j] == "0" {
			j++
		}
		if j-i > bestLen {
			best, bestLen = i, j-i
		}
		i = j
	}
	if best < 0 {
		return strings.Join(words, ":")
	}
	return strings.Join(words[:best], ":") + "::" + strings.Join(words[best+bestLen:], ":")
}

// v6InetAt is switch-ipv6.js inetAt; next is -1 for NaN.
func v6InetAt(arcs []int, at int) (string, int) {
	if at < 0 || at >= len(arcs) {
		return "", -1
	}
	n := arcs[at]
	bytes := sliceInts(arcs, at+1, at+1+n)
	if n == 16 || n == 20 {
		addr := v6Text(sliceInts(bytes, 0, 16))
		if n == 20 {
			b := func(i int) int32 {
				if i < len(bytes) {
					return int32(bytes[i])
				}
				return 0
			}
			addr += "%" + strconv.Itoa(int(b(16)<<24|b(17)<<16|b(18)<<8|b(19)))
		}
		return addr, at + 1 + n
	}
	return joinInts(bytes, "."), at + 1 + n
}

// arcStr is String(index[i]): "undefined" when there is no such arc.
func arcStr(a []int, i int) string {
	if i < 0 || i >= len(a) {
		return "undefined"
	}
	return strconv.Itoa(a[i])
}

func isV6Type(t int) bool { return t == 2 || t == 4 }

func strOrNil(v any) any {
	if v == nil {
		return nil
	}
	return String(v)
}

func walkSafe(r *R, table string, cols []int) []Row {
	rows, err := r.WalkColumns(table, cols)
	if err != nil {
		return nil
	}
	return rows
}

// ReadIpv6 is readIpv6: everything the IPv6 Addressing panel shows.
func (r *R) ReadIpv6() (any, error) {
	s, err := r.GetScalars([]KV{{"forwarding", mib2IP + ".25.0"}, {"hopLimit", mib2IP + ".26.0"},
		{"duid", v6DuidEn}, {"llZone", v6LLZone}, {"icmpInterval", icmp6Interval}, {"icmpBucket", icmp6Bucket},
		{"dnsRetries", dnsRetries}, {"dnsTimeout", dnsTimeout}, {"dnsPoll", dnsPoll}}, 0)
	if err != nil {
		s = M{}
	}
	eq1OrNil := func(v any) any {
		if v == nil {
			return nil
		}
		return dnumIs(v, 1)
	}
	interfaces := L{}
	for _, w := range walkSafe(r, v6Iface, []int{3, 5, 8}) {
		interfaces = append(interfaces, M{"ifIndex": w.Index[0], "identifier": strOrNil(w.Cols[3]),
			"enabled": dnumIs(w.Cols[5], 1), "forwarding": dnumIs(w.Cols[8], 1)})
	}
	type rlIf struct {
		ifIndex    int
		autoconfig any
		mtu        any
	}
	var rlIfs []rlIf
	rlInterfaces := L{}
	for _, w := range walkSafe(r, v6RlIface, []int{1, 2, 3, 4, 5, 6, 7}) {
		ac := eq1OrNil(w.Cols[2])
		mtu := dnumA(w.Cols[4])
		rlIfs = append(rlIfs, rlIf{w.Index[0], ac, mtu})
		rlInterfaces = append(rlInterfaces, M{"ifIndex": w.Index[0], "dad": dnumA(w.Cols[1]), "autoconfig": ac,
			"unreachables": eq1OrNil(w.Cols[3]), "mtu": mtu, "mld": dnumA(w.Cols[5]), "retransmit": dnumA(w.Cols[6]),
			"redirects": eq1OrNil(w.Cols[7])})
	}
	addresses := L{}
	for _, w := range walkSafe(r, v6Addr, []int{3, 4, 5, 6, 7, 10}) {
		if !isV6Type(w.Index[0]) {
			continue
		}
		a, _ := v6InetAt(w.Index, 1)
		addresses = append(addresses, M{"address": a, "ifIndex": dnumA(w.Cols[3]), "type": word(v6AddrType, w.Cols[4]),
			"prefix": strOrNil(w.Cols[5]), "origin": word(v6Origin, w.Cols[6]), "status": word(v6AddrStatus, w.Cols[7]),
			"rowStatus": dnumA(w.Cols[10])})
	}
	type rlAddr struct {
		ifIndex      any
		address      string
		rest         string
		prefixLength any
		complete     any
	}
	var rlAddrs []rlAddr
	rlAddresses := L{}
	for _, w := range walkSafe(r, v6RlAddr, []int{5, 6, 8, 11, 13, 14, 15}) {
		if !isV6Type(w.Index[0]) {
			continue
		}
		a, next := v6InetAt(w.Index, 1)
		rest := ""
		if next >= 0 {
			rest = joinInts(sliceInts(w.Index, next, len(w.Index)), ".")
		} else {
			rest = joinInts(w.Index, ".")
		}
		ifx := dnumA(w.Cols[5])
		pl := dnumA(w.Cols[13])
		var full any
		// rlIpAddressCompleteAddr: the 16 address bytes, then (on .253,
		// 4.1.9.92) the 4-byte ifIndex.
		// A walk hands binary octets over as spaced hex ("20 01 0d b8 ...").
		if b := octetsOf(w.Cols[14]); len(b) >= 16 {
			full = v6Text(bytesToInts(b[:16]))
		}
		rlAddrs = append(rlAddrs, rlAddr{ifx, a, rest, pl, full})
		rlAddresses = append(rlAddresses, M{"index": w.Key, "address": a, "rest": rest, "ifIndex": ifx, "extdType": dnumA(w.Cols[6]),
			"status": dnumA(w.Cols[8]), "rowStatus": dnumA(w.Cols[11]), "prefixLength": pl, "complete": strOrNil(w.Cols[14]),
			"oper": dnumA(w.Cols[15])})
	}
	prefixes := L{}
	for _, w := range walkSafe(r, v6Prefix, []int{5, 6, 7, 8, 9}) {
		if !isV6Type(At(w.Index, 1)) {
			continue
		}
		a, next := v6InetAt(w.Index, 2)
		prefixes = append(prefixes, M{"ifIndex": w.Index[0], "prefix": a + "/" + arcStr(w.Index, next), "origin": dnumA(w.Cols[5]),
			"onLink": dnumIs(w.Cols[6], 1), "autonomous": dnumIs(w.Cols[7], 1),
			"preferredSec": dnumA(w.Cols[8]), "validSec": dnumA(w.Cols[9])})
	}
	routes := L{}
	for _, w := range walkSafe(r, v6Route, []int{7, 8, 9, 12, 17}) {
		if !isV6Type(w.Index[0]) {
			continue
		}
		d, next := v6InetAt(w.Index, 1)
		nhAddr := ""
		ln := arcStr(w.Index, next)
		if next >= 0 && next+1 < len(w.Index) {
			nhAt := next + 2 + w.Index[next+1]
			nhAddr, _ = v6InetAt(w.Index, nhAt+1)
		}
		routes = append(routes, M{"dest": d + "/" + ln, "nextHop": nhAddr, "ifIndex": dnumA(w.Cols[7]), "type": word(v6RouteType, w.Cols[8]),
			"proto": word(v6RouteProto, w.Cols[9]), "metric": dnumA(w.Cols[12]), "rowStatus": dnumA(w.Cols[17]), "index": w.Key})
	}
	staticRoutes := L{}
	for _, w := range walkSafe(r, v6RlStatic, []int{7, 8, 10, 11}) {
		if w.Index[0] != 2 {
			continue
		}
		d, next := v6InetAt(w.Index, 1)
		ln := arcStr(w.Index, next)
		nh, nnext := "", -1
		if next >= 0 {
			nh, nnext = v6InetAt(w.Index, next+2)
		}
		var ifx any
		if nnext >= 0 && nnext < len(w.Index) && w.Index[nnext] != 0 {
			ifx = w.Index[nnext]
		}
		staticRoutes = append(staticRoutes, M{"index": w.Key, "dest": d + "/" + ln, "nextHop": nh, "ifIndex": ifx,
			"cost": dnumA(w.Cols[7]), "type": word(v6RouteType, w.Cols[8]), "rowStatus": dnumA(w.Cols[10]), "active": dnumIs(w.Cols[11], 1)})
	}
	defaultRouters := L{}
	for _, w := range walkSafe(r, v6DefRouter, []int{4, 5}) {
		if !isV6Type(w.Index[0]) {
			continue
		}
		a, next := v6InetAt(w.Index, 1)
		row := M{"address": a, "lifetime": dnumA(w.Cols[4]), "preference": dnumA(w.Cols[5])}
		if next >= 0 && next < len(w.Index) {
			row["ifIndex"] = w.Index[next]
		}
		defaultRouters = append(defaultRouters, row)
	}
	raPrefixes := L{}
	for _, w := range walkSafe(r, v6RaPrefix, []int{6, 7, 8, 9, 10, 11, 12}) {
		cols := M{}
		for k, v := range w.Cols {
			cols[strconv.Itoa(k)] = v
		}
		raPrefixes = append(raPrefixes, M{"index": w.Key, "cols": cols})
	}
	type dh struct {
		ifIndex   int
		stateless any
	}
	var dhs []dh
	dhcpClients := L{}
	for _, w := range walkSafe(r, v6Dhcp6, []int{2, 3, 4, 5, 6, 21}) {
		st := dnumA(w.Cols[3])
		dhs = append(dhs, dh{w.Index[0], st})
		dhcpClients = append(dhcpClients, M{"ifIndex": w.Index[0], "pd": dnumA(w.Cols[2]), "stateless": st, "reconfigure": dnumA(w.Cols[4]),
			"refreshMinSec": dnumA(w.Cols[5]), "refreshSec": dnumA(w.Cols[6]),
			"rapid": dnumIs(w.Cols[21], 3)})
	}
	dnsServers := L{}
	for _, w := range walkSafe(r, v6DNS, []int{8}) {
		if At(w.Index, 3) != 2 {
			continue
		}
		a, _ := v6InetAt(w.Index, 4)
		var ifx any
		if At(w.Index, 1) > 0 {
			ifx = w.Index[1]
		}
		dnsServers = append(dnsServers, M{"index": w.Key, "address": a, "source": word(v6DNSSource, float64(w.Index[0])), "ifIndex": ifx,
			"preference": idx(w.Index, 2), "rowStatus": dnumA(w.Cols[8])})
	}

	// The summary: one line per interface.
	seen := map[int]bool{}
	var ifs []int
	add := func(v any) {
		var n int
		switch x := v.(type) {
		case int:
			n = x
		case float64:
			if x != math.Trunc(x) {
				return
			}
			n = int(x)
		default:
			return
		}
		if n != 0 && !seen[n] {
			seen[n] = true
			ifs = append(ifs, n)
		}
	}
	for _, x := range rlIfs {
		add(x.ifIndex)
	}
	for _, x := range rlAddrs {
		add(x.ifIndex)
	}
	sort.Ints(ifs)
	fe80 := regexp.MustCompile(`(?i)^fe80`)
	summary := L{}
	for _, ifIndex := range ifs {
		var rl *rlIf
		for i := range rlIfs {
			if rlIfs[i].ifIndex == ifIndex {
				rl = &rlIfs[i]
				break
			}
		}
		var mine []rlAddr
		for _, x := range rlAddrs {
			if f, ok := x.ifIndex.(float64); ok && f == float64(ifIndex) {
				mine = append(mine, x)
			}
		}
		var d *dh
		for i := range dhs {
			if dhs[i].ifIndex == ifIndex {
				d = &dhs[i]
				break
			}
		}
		on := false
		var linkLocal any
		global := L{}
		for _, x := range mine {
			if fe80.MatchString(x.address) {
				on = true
				if linkLocal == nil && x.address != "" {
					linkLocal = x.address
				}
			} else {
				origin := "auto"
				switch strings.Split(x.rest, ".")[0] {
				case "2":
					origin = "manual"
				case "8":
					origin = "eui64"
				}
				g := M{"address": x.address, "prefixLength": x.prefixLength, "origin": origin}
				if origin == "eui64" && x.complete != nil {
					g["complete"] = x.complete // the address with the switch's interface ID
				}
				global = append(global, g)
			}
		}
		var ac, mtu, dhcp any
		if rl != nil {
			ac, mtu = rl.autoconfig, rl.mtu
		}
		if d != nil && d.stateless != nil {
			f := d.stateless.(float64)
			if name, ok := v6Dhcp6Mode[int(f)]; ok && f == math.Trunc(f) {
				dhcp = name
			} else {
				dhcp = NumStr(f)
			}
		}
		summary = append(summary, M{"ifIndex": ifIndex, "on": on, "linkLocal": linkLocal, "global": global,
			"autoconfig": ac, "dhcp": dhcp, "mtu": mtu})
	}

	var fwd, hop any
	if s["forwarding"] != nil {
		fwd = dnumIs(s["forwarding"], 1)
	}
	if s["hopLimit"] != nil {
		hop = dnumA(s["hopLimit"])
	}
	return M{
		"forwarding": fwd, "hopLimit": hop,
		"icmpIntervalMs": dnumA(s["icmpInterval"]), "icmpBucket": dnumA(s["icmpBucket"]),
		"dns":     M{"retries": dnumA(s["dnsRetries"]), "timeoutSec": dnumA(s["dnsTimeout"]), "pollIntervalSec": dnumA(s["dnsPoll"])},
		"summary": summary, "interfaces": interfaces, "rlInterfaces": rlInterfaces, "addresses": addresses, "rlAddresses": rlAddresses,
		"prefixes": prefixes, "routes": routes, "staticRoutes": staticRoutes, "defaultRouters": defaultRouters, "raPrefixes": raPrefixes,
		"dhcpClients": dhcpClients, "dnsServers": dnsServers,
		// IPv6 Global Configuration: the DUID (read only) and the
		// link-local default zone (an interface's ifIndex, 0 for none).
		"duid": hexOrNil(s["duid"]), "llZone": dnumA(s["llZone"]),
	}, nil
}

// hexOrNil is an octet string as lowercase hex with colons, or nil.
func hexOrNil(v any) any {
	b, ok := v.([]byte)
	if !ok || len(b) == 0 {
		return nil
	}
	parts := make([]string, len(b))
	for i, x := range b {
		parts[i] = strconv.FormatUint(uint64(x), 16)
		if x < 16 {
			parts[i] = "0" + parts[i]
		}
	}
	return strings.Join(parts, ":")
}

// octetsOf is an OCTET STRING value as bytes, whether it came as bytes or
// as the spaced hex a walk gives for binary octets.
func octetsOf(v any) []byte {
	switch x := v.(type) {
	case []byte:
		return x
	case string:
		var out []byte
		for _, f := range strings.Fields(x) {
			n, err := strconv.ParseUint(f, 16, 8)
			if err != nil || len(f) != 2 {
				return nil
			}
			out = append(out, byte(n))
		}
		return out
	}
	return nil
}
