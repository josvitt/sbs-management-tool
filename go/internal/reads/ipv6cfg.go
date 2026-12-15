package reads

import (
	"sort"
	"strconv"
)

// The IPv6 Configuration pages the app added from the switch's own web
// page: IPv6 Tunnel (ISATAP), Router Advertisement, IPv6 Prefixes, IPv6
// Default Router List, IPv6 Neighbors, IPv6 Prefix List, IPv6 Access List
// and DHCPv6 Relay (Global Destinations, Interface Settings). One reader
// for all of them, one walk of every table's columns and one GET of the
// ISATAP scalars. docs/SWITCH-NOTES.md, "IPv6 Configuration pages", says
// what was proven on .253.

var (
	// CISCOSB-TUNNEL-MIB: rlTunnelIfTable (by ifIndex; 3000 is tunnel 1),
	// rlTunnelIsatapConfTable (the router name, by ifIndex) and the ISATAP
	// solicitation interval and robustness, switch-wide.
	v6cTunnel     = V + ".122.11.1.1"
	v6cIsatap     = V + ".122.12.1.1.1"
	v6cIsaRS      = V + ".122.12.1.11.0"
	v6cIsaRob     = V + ".122.12.1.12.0"
	v6cTunnelStd  = "1.3.6.1.2.1.10.131.1.1.1.1" // tunnelIfTable: .8 address type, .9 local address
	v6cRA         = mib2IP + ".39.1"             // ipv6RouterAdvertTable, by ifIndex
	v6cRlRA       = V + ".129.7.1"               // rlIpv6RouterAdvertTable, by ifIndex
	v6cNbr        = mib2IP + ".35.1"             // ipNetToPhysicalTable
	v6cRlNbr      = V + ".26.22.1"               // rlipNetToPhysicalTable: .1 is a router
	v6cNbrClear   = V + ".129.10.1"              // rlIpNetToPhysicalTableClearTable
	v6cPrefList   = V + ".212.1.1"               // rlIpPrefListTable
	v6cPrefInfo   = V + ".212.2.1"               // rlIpPrefListInfoTable: .5 next free index
	v6cStdAcl     = V + ".207.1.1"               // rlIpStdAclTable
	v6cStdFree    = V + ".207.2.0"               // rlIpStdAclFreeAceIndex
	v6cRelayIf    = V + ".214.3.1.1"             // rlDhcpv6RelayInterfaceListTable
	v6cRelayGlob  = V + ".214.3.2.1"             // rlDhcpv6RelayDestinationsGlobalTable
	v6cRelayIfDst = V + ".214.3.3.1"             // rlDhcpv6RelayInterfaceDestinationsTable

	// The first tunnel's ifIndex: "interface tunnel 1" is 3000 on .253.
	v6cTunnelIfx = 3000

	v6cTunnelSource = map[int]string{1: "manual", 2: "auto", 3: "interface"}
	v6cPreference   = map[int]string{1: "low", 2: "medium", 3: "high"}
	v6cOnLink       = map[int]string{1: "onlink", 2: "no-onlink", 3: "offlink"}
	v6cNbrType      = map[int]string{1: "other", 2: "invalid", 3: "dynamic", 4: "static", 5: "local"}
	v6cNbrState     = map[int]string{1: "reachable", 2: "stale", 3: "delay", 4: "probe", 5: "invalid", 6: "unknown", 7: "incomplete"}
)

// V6Infinite is the lifetime the switch shows as Infinite (0xffffffff).
const V6Infinite = 4294967295

// v6cWalk is every table's columns in one raw walk.
type v6cWalk struct{ vbs []VB }

func (w v6cWalk) rows(table string, cols ...int) []Row {
	bs := make([]string, len(cols))
	for i, c := range cols {
		bs[i] = table + "." + strconv.Itoa(c)
	}
	return rowsOf(w.vbs, bs, cols)
}

// v6cInt is a raw column as a whole number, or -1 when it has none.
func v6cInt(v any) int {
	if v == nil {
		return -1
	}
	if _, ok := v.([]byte); ok {
		return -1
	}
	return int(Number(v))
}

// v6cWord is a number's word in m, or nil.
func v6cWord(m map[int]string, v any) any {
	if s, ok := m[v6cInt(v)]; ok {
		return s
	}
	return nil
}

func v6cBool(v any) any {
	switch v6cInt(v) {
	case 1:
		return true
	case 2:
		return false
	}
	return nil
}

// v6cAddr is an InetAddress column's value as text: IPv6 (16 bytes, or 20
// with a zone), IPv4 (4), or "" for none.
func v6cAddr(v any) string {
	b := BytesOf(v)
	switch len(b) {
	case 4:
		return joinInts(bytesToInts(b), ".")
	case 16:
		return v6Text(bytesToInts(b))
	case 20:
		a, _ := v6InetAt(append([]int{20}, bytesToInts(b)...), 0)
		return a
	}
	return ""
}

// v6cZoneless is an address without its %zone.
func v6cZoneless(a string) string {
	for i := 0; i < len(a); i++ {
		if a[i] == '%' {
			return a[:i]
		}
	}
	return a
}

// v6cNameAt is a length-prefixed name in an index, and where the index goes on.
func v6cNameAt(ix []int, at int) (string, int) {
	if at >= len(ix) {
		return "", -1
	}
	n := ix[at]
	if n < 0 || at+1+n > len(ix) {
		return "", -1
	}
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		b[i] = byte(ix[at+1+i])
	}
	return string(b), at + 1 + n
}

// ReadIpv6Config is the IPv6 Configuration pages' reader.
func (r *R) ReadIpv6Config() (any, error) {
	type tc struct {
		t    string
		cols []int
	}
	tables := []tc{
		{v6cTunnel, []int{1, 2, 3, 4, 5}}, {v6cTunnelStd, []int{8, 9}}, {v6cIsatap, []int{1, 2}},
		{v6cRA, []int{2, 3, 4, 5, 6, 8, 9, 10, 11}}, {v6cRlRA, []int{1, 2, 3}},
		{v6RaPrefix, []int{6, 7, 8, 9, 10, 11, 12}},
		{v6cNbr, []int{4, 6, 7}}, {v6cRlNbr, []int{1}},
		{v6RlStatic, []int{7, 10, 11}}, {v6DefRouter, []int{4, 5}},
		{v6cPrefList, []int{4, 6, 7, 8, 9, 10, 11, 13}},
		{v6cStdAcl, []int{3, 5, 6, 11, 12}},
		{v6cRelayIf, []int{2}}, {v6cRelayGlob, []int{4}}, {v6cRelayIfDst, []int{5}},
	}
	var bases []string
	for _, t := range tables {
		for _, c := range t.cols {
			bases = append(bases, t.t+"."+strconv.Itoa(c))
		}
	}
	vbs, err := r.boundedWalk(bases, 2000, true)
	if err != nil && len(vbs) == 0 {
		vbs = nil
	}
	w := v6cWalk{vbs}
	sc, _ := r.GetScalars([]KV{{"rs", v6cIsaRS}, {"rob", v6cIsaRob}}, 0)
	if sc == nil {
		sc = M{}
	}
	num := func(v any) any {
		if v == nil {
			return nil
		}
		if _, ok := v.([]byte); ok {
			return nil
		}
		return jnum(Number(v))
	}

	// ---- the ISATAP tunnel
	var tunnel any
	local := map[int]M{}
	for _, x := range w.rows(v6cTunnelStd, 8, 9) {
		local[At(x.Index, 0)] = M{"address": v6cAddr(x.Cols[9])}
	}
	names := map[int]any{}
	for _, x := range w.rows(v6cIsatap, 1, 2) {
		if b := BytesOf(x.Cols[1]); b != nil {
			names[At(x.Index, 0)] = string(b)
		} else if x.Cols[1] != nil {
			names[At(x.Index, 0)] = String(x.Cols[1])
		}
	}
	for _, x := range w.rows(v6cTunnel, 1, 2, 3, 4, 5) {
		ifx := At(x.Index, 0)
		t := M{"ifIndex": ifx, "number": ifx - v6cTunnelIfx + 1, "isatap": v6cInt(x.Cols[1]) == 13,
			"source": v6cWord(v6cTunnelSource, x.Cols[2]), "sourceIfIndex": nil, "manualAddress": nil,
			"localAddress": nil, "routerName": names[ifx]}
		if n := v6cInt(x.Cols[3]); n > 0 {
			t["sourceIfIndex"] = n
		}
		if a, ok := x.Cols[4].(string); ok && a != "" && a != "0.0.0.0" {
			t["localAddress"] = a
		} else if b := BytesOf(x.Cols[4]); len(b) == 4 {
			t["localAddress"] = joinInts(bytesToInts(b), ".")
		}
		if l, ok := local[ifx]; ok && t["source"] == "manual" && l["address"] != "" {
			t["manualAddress"] = l["address"]
		}
		if tunnel == nil {
			tunnel = t
		}
	}
	isatap := M{"solicitationInterval": num(sc["rs"]), "robustness": num(sc["rob"])}

	// ---- router advertisement, one row per IPv6 interface
	rl := map[int]Row{}
	for _, x := range w.rows(v6cRlRA, 1, 2, 3) {
		rl[At(x.Index, 0)] = x
	}
	ra := L{}
	for _, x := range w.rows(v6cRA, 2, 3, 4, 5, 6, 8, 9, 10, 11) {
		ifx := At(x.Index, 0)
		row := M{"ifIndex": ifx, "suppress": nil, "preference": nil, "intervalOption": nil, "hopLimit": num(x.Cols[10]),
			"managed": v6cBool(x.Cols[5]), "other": v6cBool(x.Cols[6]), "nsInterval": num(x.Cols[9]),
			"maxInterval": num(x.Cols[3]), "minInterval": num(x.Cols[4]), "lifetime": num(x.Cols[11]),
			"reachable": num(x.Cols[8]), "hopLimitSet": nil}
		if b := v6cBool(x.Cols[2]); b != nil {
			row["suppress"] = !b.(bool)
		}
		if y, ok := rl[ifx]; ok {
			row["intervalOption"] = v6cBool(y.Cols[1])
			row["preference"] = v6cWord(v6cPreference, y.Cols[2])
			row["hopLimitSet"] = v6cBool(y.Cols[3])
		}
		ra = append(ra, row)
	}

	// ---- the prefixes router advertisements carry: ifIndex, is default,
	// then the prefix (type, length, bytes) and its length.
	prefixes := L{}
	for _, x := range w.rows(v6RaPrefix, 6, 7, 8, 9, 10, 11, 12) {
		if len(x.Index) < 3 {
			continue
		}
		a, next := v6InetAt(x.Index, 3)
		isDefault := x.Index[1] == 1
		row := M{"key": x.Key, "ifIndex": x.Index[0], "isDefault": isDefault, "prefix": nil, "length": nil,
			"advertise": v6cBool(x.Cols[7]), "status": v6cWord(v6cOnLink, x.Cols[8]), "autoconfig": v6cBool(x.Cols[9]),
			"preferred": num(x.Cols[10]), "valid": num(x.Cols[11]), "enabled": v6cBool(x.Cols[6])}
		if !isDefault && next >= 0 {
			row["prefix"], row["length"] = a, At(x.Index, next)
		}
		prefixes = append(prefixes, row)
	}

	// ---- default routers: the static ::/0 routes, then those learned
	// from router advertisements (ipDefaultRouterTable).
	routers := L{}
	for _, x := range w.rows(v6RlStatic, 7, 10, 11) {
		if At(x.Index, 0) != 2 {
			continue
		}
		d, next := v6InetAt(x.Index, 1)
		if next < 0 || d != "::" || At(x.Index, next) != 0 {
			continue
		}
		nh, nnext := v6InetAt(x.Index, next+2)
		var ifx any
		if nnext >= 0 && nnext < len(x.Index) && x.Index[nnext] != 0 {
			ifx = x.Index[nnext]
		}
		routers = append(routers, M{"key": x.Key, "ifIndex": ifx, "address": v6cZoneless(nh), "type": "static",
			"linkLocal": At(x.Index, next+1) == 4, "metric": num(x.Cols[7]), "active": v6cInt(x.Cols[11]) == 1})
	}
	for _, x := range w.rows(v6DefRouter, 4, 5) {
		if !isV6Type(At(x.Index, 0)) {
			continue
		}
		a, next := v6InetAt(x.Index, 1)
		var ifx any
		if next >= 0 && next < len(x.Index) {
			ifx = x.Index[next]
		}
		routers = append(routers, M{"key": "d:" + x.Key, "ifIndex": ifx, "address": v6cZoneless(a), "type": "dynamic",
			"linkLocal": At(x.Index, 0) == 4, "metric": nil, "lifetime": num(x.Cols[4]), "active": true})
	}

	// ---- neighbors: ifIndex, then the address (type, length, bytes)
	isRouter := map[string]any{}
	for _, x := range w.rows(v6cRlNbr, 1) {
		isRouter[x.Key] = v6cBool(x.Cols[1])
	}
	neighbors := L{}
	for _, x := range w.rows(v6cNbr, 4, 6, 7) {
		if len(x.Index) < 2 || !isV6Type(x.Index[1]) {
			continue
		}
		a, _ := v6InetAt(x.Index, 2)
		neighbors = append(neighbors, M{"key": x.Key, "ifIndex": x.Index[0], "address": v6cZoneless(a), "mac": MacOf(x.Cols[4]),
			"type": v6cWord(v6cNbrType, x.Cols[6]), "state": v6cWord(v6cNbrState, x.Cols[7]), "router": isRouter[x.Key]})
	}

	// ---- IPv6 prefix lists: type 2, the name, then the entry index (the
	// sequence number). A list's description is an entry of type 2.
	type plist struct {
		name, desc string
		descSeq    int
		rules      L
	}
	lists := map[string]*plist{}
	var order []string
	for _, x := range w.rows(v6cPrefList, 4, 6, 7, 8, 9, 10, 11, 13) {
		if At(x.Index, 0) != 2 {
			continue
		}
		name, next := v6cNameAt(x.Index, 1)
		if next < 0 || next >= len(x.Index) {
			continue
		}
		seq := x.Index[next]
		pl := lists[name]
		if pl == nil {
			pl = &plist{name: name, rules: L{}}
			lists[name] = pl
			order = append(order, name)
		}
		if v6cInt(x.Cols[4]) == 2 {
			if b := BytesOf(x.Cols[11]); b != nil {
				pl.desc = string(b)
			} else {
				pl.desc = String(x.Cols[11])
			}
			pl.descSeq = seq
			continue
		}
		action := "deny"
		if v6cInt(x.Cols[8]) == 2 {
			action = "permit"
		}
		rule := M{"seq": seq, "action": action, "prefix": v6cAddr(x.Cols[6]), "length": num(x.Cols[7]), "ge": nil, "le": nil}
		if n := v6cInt(x.Cols[9]); n > 0 {
			rule["ge"] = n
		}
		if n := v6cInt(x.Cols[10]); n > 0 {
			rule["le"] = n
		}
		pl.rules = append(pl.rules, rule)
	}
	sort.Strings(order)
	prefixLists := L{}
	for _, n := range order {
		pl := lists[n]
		var desc any
		if pl.descSeq > 0 {
			desc = pl.desc
		}
		prefixLists = append(prefixLists, M{"name": n, "description": desc, "descriptionSeq": pl.descSeq, "rules": pl.rules})
	}

	// ---- IPv6 (standard) access lists: the name, then the ACE index. A
	// list is IPv6 when its source is classified ipv6any (3) or ipv6 (4).
	type alist struct {
		name string
		v6   bool
		aces L
	}
	acls := map[string]*alist{}
	var aorder []string
	for _, x := range w.rows(v6cStdAcl, 3, 5, 6, 11, 12) {
		name, next := v6cNameAt(x.Index, 0)
		if next < 0 || next >= len(x.Index) {
			continue
		}
		al := acls[name]
		if al == nil {
			al = &alist{name: name, aces: L{}}
			acls[name] = al
			aorder = append(aorder, name)
		}
		class := v6cInt(x.Cols[3])
		if class == 3 || class == 4 {
			al.v6 = true
		}
		action := "deny"
		if v6cInt(x.Cols[11]) == 2 {
			action = "permit"
		}
		any := class != 4 || (num(x.Cols[6]) == float64(0) && v6cAddr(x.Cols[5]) == "::")
		ace := M{"ace": x.Index[next], "action": action, "any": any, "prefix": nil, "length": nil}
		if !any {
			ace["prefix"], ace["length"] = v6cAddr(x.Cols[5]), num(x.Cols[6])
		}
		al.aces = append(al.aces, ace)
	}
	sort.Strings(aorder)
	accessLists := L{}
	for _, n := range aorder {
		if al := acls[n]; al.v6 {
			accessLists = append(accessLists, M{"name": n, "aces": al.aces})
		}
	}

	// ---- the DHCPv6 relay: global destinations (address, then the output
	// interface), the interfaces it is on, and each one's own destinations.
	dest := func(ix []int, at int) M {
		a, next := v6InetAt(ix, at)
		var out any
		if next >= 0 && next < len(ix) && ix[next] != 0 {
			out = ix[next]
		}
		return M{"address": v6cZoneless(a), "ifIndex": out}
	}
	global := L{}
	for _, x := range w.rows(v6cRelayGlob, 4) {
		d := dest(x.Index, 1)
		d["key"] = x.Key
		global = append(global, d)
	}
	relayIfs := map[int]M{}
	var rorder []int
	relayIf := func(ifx int) M {
		if m, ok := relayIfs[ifx]; ok {
			return m
		}
		m := M{"ifIndex": ifx, "listed": false, "destinations": L{}}
		relayIfs[ifx] = m
		rorder = append(rorder, ifx)
		return m
	}
	for _, x := range w.rows(v6cRelayIf, 2) {
		relayIf(At(x.Index, 0))["listed"] = true
	}
	for _, x := range w.rows(v6cRelayIfDst, 5) {
		m := relayIf(At(x.Index, 0))
		d := dest(x.Index, 2)
		d["key"] = x.Key
		m["destinations"] = append(m["destinations"].(L), d)
	}
	sort.Ints(rorder)
	relayInterfaces := L{}
	for _, ifx := range rorder {
		relayInterfaces = append(relayInterfaces, relayIfs[ifx])
	}

	return M{"tunnel": tunnel, "isatap": isatap, "routerAdvert": ra, "prefixes": prefixes, "defaultRouters": routers,
		"neighbors": neighbors, "prefixLists": prefixLists, "accessLists": accessLists,
		"relay": M{"global": global, "interfaces": relayInterfaces}}, nil
}
