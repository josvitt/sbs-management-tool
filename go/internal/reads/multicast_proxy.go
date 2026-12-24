package reads

import (
	"strconv"
	"strings"
)

// What the IGMP and MLD Proxy pages have besides the proxy itself
// (multicast_router.go): downstream protection and Source Specific
// Multicast (SSM) for the whole switch, the MRoute Table, and the
// Multicast TTL Threshold of the Interface Settings pages.
// docs/SWITCH-NOTES.md, "Multicast proxy globals, TTL threshold and IPv6
// groups", says what was proven on the switch.
//
// The four globals sit under CISCOSB-ipmulticast's rlIgmp, { rlIPmulticast
// 2 }: another file of the MIB set names a second rlIgmp (.225), where the
// switch answers noSuchObject for them.

const (
	mcDown4OID = V + ".46.2.2.0" // rlIgmpProxyDownOnly: 1 protected, 2 not
	mcDown6OID = V + ".46.2.3.0" // rlMldProxyDownOnly
	mcSsm4OID  = V + ".46.2.4.0" // rlIgmpProxySsmAcl: the access list of the SSM range, "" for no SSM
	mcSsm6OID  = V + ".46.2.5.0" // rlMldProxySsmAcl

	// IPMCAST-MIB (RFC 5132).
	mcIfTable   = "1.3.6.1.2.1.168.1.3.1" // INDEX { 1 IPv4 | 2 IPv6, ifIndex }; 3 the TTL threshold
	mcRoutes    = "1.3.6.1.2.1.168.1.5.1" // INDEX { group, prefix length, source, prefix length }
	mcNextHops  = "1.3.6.1.2.1.168.1.6.1" // the route's index, then { ifIndex, address }
	mcColTTL    = 3
	mcMaxTTL    = 256
	mcColInIf   = 9
	mcColSince  = 10 // sysUpTime when the route was learned
	mcColExpiry = 11 // TimeTicks left, 0 when it does not age
	mcColHopUp  = 10 // ipMcastRouteNextHopState: 1 pruned, 2 forwarding
)

// mcSsmDefault is the name of the switch's own built-in list, which stands
// for the page's "Default list": what the page wrote into the object on
// .253 (24 Dec 2026), and what running shows as "ssm default".
var mcSsmDefault = map[int]string{1: "SsmMulticastRangeIPv4_o$jE9Ksi", 2: "SsmMulticastRangeIPv6_VvIJ8725"}

// ssmOf is an SSM object as the page has it: off, the default list, or a
// list of the user's.
func ssmOf(v any) (any, string) {
	if v == nil {
		return nil, ""
	}
	name := string(BytesOf(v))
	switch {
	case name == "":
		return "off", ""
	case strings.HasPrefix(name, "SsmMulticastRangeIPv"):
		return "default", ""
	}
	return "list", name
}

// readMcProxyExtras is both families' globals, access lists to choose
// from, routes and TTL thresholds, by family (1 IGMP, 2 MLD). vlans are the
// switch's VLANs, whose interfaces are 99999 + the VLAN ID.
func (r *R) readMcProxyExtras(vlans []int) map[int]M {
	s, _ := r.GetScalars([]KV{{"down1", mcDown4OID}, {"down2", mcDown6OID}, {"ssm1", mcSsm4OID}, {"ssm2", mcSsm6OID}}, 0)
	ifs, _ := r.PortsAndLags()
	ifs = append([]int{}, ifs...)
	for _, v := range vlans {
		ifs = append(ifs, 99999+v)
	}
	acls := r.stdAclNames()
	routes := r.readMcRoutes()
	out := map[int]M{}
	for fam := 1; fam <= 2; fam++ {
		f := strconv.Itoa(fam)
		var keys []string
		for _, x := range ifs {
			keys = append(keys, f+"."+strconv.Itoa(x))
		}
		ttls := L{}
		for _, w := range noErr(r.GetRows(mcIfTable, []int{mcColTTL}, keys)) {
			if v := w.Cols[mcColTTL]; v != nil {
				ttls = append(ttls, M{"ifIndex": w.Index[1], "ttlThreshold": Num(v)})
			}
		}
		ssm, list := ssmOf(s["ssm"+f])
		out[fam] = M{"downstreamProtection": Truth(s["down"+f]), "ssm": ssm, "ssmAccessList": list,
			"accessLists": acls[fam], "routes": routes[fam], "ttlThresholds": ttls}
	}
	return out
}

// stdAclNames is the names of the standard access lists (rlIpStdAclTable)
// by address family. A rule's source class says which: 1 any and 2 an
// address are IPv4, 3 and 4 IPv6.
func (r *R) stdAclNames() map[int][]string {
	out := map[int][]string{1: {}, 2: {}}
	seen := map[string]bool{}
	for _, w := range noErr(r.WalkColumns(stdAclTable, []int{3})) {
		name, at, ok := lenString(w.Index, 0)
		if !ok || at != len(w.Index)-1 {
			continue
		}
		fam := 1
		if c := Number(w.Cols[3]); c == 3 || c == 4 {
			fam = 2
		}
		if k := strconv.Itoa(fam) + name; !seen[k] {
			seen[k] = true
			out[fam] = append(out[fam], name)
		}
	}
	return out
}

// readMcRoutes is the IPv4 and IPv6 MRoute Tables: ipMcastRouteTable, each
// route with the interfaces it goes out of.
func (r *R) readMcRoutes() map[int]L {
	out := map[int]L{1: {}, 2: {}}
	rows := noErr(r.WalkColumns(mcRoutes, []int{mcColInIf, mcColSince, mcColExpiry}))
	if len(rows) == 0 {
		return out
	}
	outs := map[string][]int{}
	for _, w := range noErr(r.WalkColumns(mcNextHops, []int{mcColHopUp})) {
		_, _, at, ok := mcRouteIndex(w.Index)
		if ok && at < len(w.Index) && Number(w.Cols[mcColHopUp]) == 2 {
			k := joinInts(w.Index[:at], ".")
			if !contains(outs[k], w.Index[at]) {
				outs[k] = append(outs[k], w.Index[at])
			}
		}
	}
	for _, w := range rows {
		group, source, at, ok := mcRouteIndex(w.Index)
		if !ok || at != len(w.Index) || out[w.Index[0]] == nil {
			continue
		}
		var expiry any
		if n := Number(w.Cols[mcColExpiry]); w.Cols[mcColExpiry] != nil && n > 0 {
			expiry = jnum(n / 100)
		}
		via := outs[w.Key]
		if via == nil {
			via = []int{}
		}
		out[w.Index[0]] = append(out[w.Index[0]], M{"group": group, "source": source, "incoming": Num(w.Cols[mcColInIf]),
			"outgoing": via, "since": Num(w.Cols[mcColSince]), "expirySec": expiry})
	}
	return out
}

// mcRouteIndex reads group, prefix length, source and prefix length from a
// route's index: the addresses as text (a source of any is "") and the
// next arc.
func mcRouteIndex(ix []int) (string, string, int, bool) {
	group, _, at, ok := inetOfIndex(ix, 0)
	if !ok || at >= len(ix) {
		return "", "", 0, false
	}
	source, _, at, ok := inetOfIndex(ix, at+1)
	if !ok || at >= len(ix) {
		return "", "", 0, false
	}
	if ix[at] == 0 {
		source = ""
	}
	return group, source, at + 1, true
}

// SetMcProxyGlobal sets the IGMP or MLD proxy's settings for the whole
// switch: downstreamProtection (on or off) and ssm (off, default, or list
// with accessList, one of the switch's standard access lists).
func (r *R) SetMcProxyGlobal(b map[string]any) (M, error) {
	fam, fname, err := mcFamilyOf(b)
	if err != nil {
		return nil, err
	}
	down, ssm := mcDown4OID, mcSsm4OID
	if fam == 2 {
		down, ssm = mcDown6OID, mcSsm6OID
	}
	var vbs []SetVBAlias
	out := M{}
	wantDown, wantSsm, setSsm := 0, "", false
	if v := b["downstreamProtection"]; v != nil {
		wantDown = 2
		if Truthy(v) {
			wantDown = 1
		}
		vbs = append(vbs, I(down, wantDown))
		out["downstreamProtection"] = wantDown == 1
	}
	if v := strings.ToLower(jsOrEmpty(b["ssm"])); v != "" {
		setSsm = true
		switch v {
		case "off":
		case "default":
			wantSsm = mcSsmDefault[fam]
		case "list":
			wantSsm = strings.TrimSpace(jsOrEmpty(b["accessList"]))
			if wantSsm == "" {
				return nil, Fail("Name an access list for Source Specific Multicast.")
			}
			// The switch takes a name no list has, and then allows nothing.
			if !containsStr(r.stdAclNames()[fam], wantSsm) {
				return nil, Fail("There is no " + map[int]string{1: "IPv4", 2: "IPv6"}[fam] + " access list named " + wantSsm + " on the switch.")
			}
			out["accessList"] = wantSsm
		default:
			return nil, Fail("Source Specific Multicast must be off, default or list.")
		}
		vbs = append(vbs, OCT(ssm, []byte(wantSsm)))
		out["ssm"] = v
	}
	if len(vbs) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	was, err := r.getAll([]string{down, ssm})
	if err != nil {
		return nil, err
	}
	undo := func() {
		if v := was[down]; v != nil && wantDown != 0 {
			_ = r.SetVarbinds(I(down, int(Number(v))))
		}
		if v := was[ssm]; v != nil && setSsm {
			_ = r.SetVarbinds(OCT(ssm, BytesOf(v)))
		}
	}
	// Each in a PDU of its own, as they were proven.
	var steps [][]SetVBAlias
	for _, vb := range vbs {
		steps = append(steps, []SetVBAlias{vb})
	}
	t, err := r.TryForms([]Form{{"a setting at a time", steps}}, func() (bool, error) {
		return (wantDown == 0 || IntIs(r.Int(down), float64(wantDown))) && (!setSsm || string(r.GetBytes(ssm)) == wantSsm), nil
	}, undo, false)
	if err != nil {
		return nil, err
	}
	for k, v := range t.M() {
		out[k] = v
	}
	out["family"] = fname
	return out, nil
}

// setMcTTL sets an interface's Multicast TTL Threshold: multicast with a
// lower TTL stays off the interface (0 lets all through, 256 none). Every
// interface has its row, in the router table or not.
func (r *R) setMcTTL(fam, ifx, ttl int) (Tried, error) {
	oid := mcIfTable + "." + strconv.Itoa(mcColTTL) + "." + strconv.Itoa(fam) + "." + strconv.Itoa(ifx)
	return r.TryForms([]Form{{"the TTL threshold", [][]SetVBAlias{{G(oid, ttl)}}}}, func() (bool, error) {
		return IntIs(r.Int(oid), float64(ttl)), nil
	}, nil, false)
}
