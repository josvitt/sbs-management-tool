package reads

import (
	"encoding/hex"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// switch-security.js readSecurity.

const (
	igmp       = V + ".55.2"
	mld        = V + ".55.5"
	dhcpSnoop  = V + ".112.1"
	arpInsp    = V + ".112.3"
	querier    = igmp + ".12.1"
	snoopVlan  = mld + ".5.1"
	mcGroups   = mld + ".4.1"
	mldQuerier = mld + ".7.1"
	dhcpVlan   = dhcpSnoop + ".12.1"
	dhcpTrust  = dhcpSnoop + ".13.1"
	binding    = dhcpSnoop + ".11.1"
	arpList    = arpInsp + ".5.1"
	arpVlan    = arpInsp + ".6.1"
	arpTrust   = arpInsp + ".7.1"
	vlanStatic = "1.3.6.1.2.1.17.7.1.4.3.1"
	ipsg       = V + ".112.2"
	ipsgPort   = ipsg + ".5.1"
	ipsgBind   = ipsg + ".6.1"
	dos        = V + ".120"
	dosKnown   = dos + ".2.1"
	dosMartian = dos + ".6.1"
	dosSynrate = dos + ".7.1"
	dosDeny    = dos + ".8.1"
)

var securityScalars = []KV{
	{"igmpEnable", igmp + ".2.0"}, {"igmpHostAging", igmp + ".3.0"}, {"igmpRouterAging", igmp + ".4.0"},
	{"igmpQuerierEnable", igmp + ".13.0"}, {"mldEnable", mld + ".1.0"}, {"mldQuerierEnable", mld + ".8.0"}, {"bridgeFiltering", mcBridgeOID}, {"dhcpEnable", dhcpSnoop + ".2.0"},
	{"dhcpFile", dhcpSnoop + ".3.0"}, {"dhcpVerifyMac", dhcpSnoop + ".6.0"}, {"dhcpPassThrough", dhcpSnoop + ".9.0"}, {"dhcpEntries", dhcpSnoop + ".7.0"},
	{"arpEnable", arpInsp + ".2.0"}, {"arpLogInterval", arpInsp + ".3.0"}, {"arpValidation", arpInsp + ".4.0"},
	{"ipsgEnable", ipsg + ".2.0"}, {"ipsgRetry", ipsg + ".4.0"}, {"dosMode", dos + ".1.0"}, {"dosReservedMartian", dos + ".4.0"},
	{"dosSynFin", dos + ".9.0"}, {"dosSynMode", dos + ".10.0"}, {"dosSynThreshold", dos + ".11.0"}, {"dosSynRecovery", dos + ".12.0"},
}

var (
	dosModes     = map[int]string{3: "off", 1: "switch-wide", 4: "per-port", 2: "all"}
	synModes     = map[int]string{1: "off", 2: "report", 3: "block"}
	knownAttacks = map[int]string{1: "Stacheldraht", 2: "Invasor Trojan", 3: "Back Orifice Trojan"}
	denyTypes    = map[int]string{1: "syn", 2: "icmp", 3: "fragmented"}
	ipsgReason   = map[int]string{2: "no room in the rule table", 3: "DHCP snooping is off on the VLAN", 4: "trusted port"}
	bindingType  = map[int]string{1: "learned", 2: "expired", 3: "static"}
)

// ipOf is a 4-byte Buffer as an address, else String(v) (null for null).
func ipOf(v any) any {
	if b, ok := v.([]byte); ok && len(b) == 4 {
		return joinInts(bytesToInts(b), ".")
	}
	if v == nil {
		return nil
	}
	return String(v)
}

var hexBytesRe = regexp.MustCompile(`(?i)^[0-9a-f]{2}([ :-]?[0-9a-f]{2})*$`)

// BytesOf is the bytes of an octet string: a Buffer, or the hex text a walk
// gives for one that is not printable.
func BytesOf(v any) []byte {
	if b, ok := v.([]byte); ok {
		return b
	}
	s, ok := v.(string)
	if !ok || !hexBytesRe.MatchString(jsTrim(s)) {
		return nil
	}
	h := strings.NewReplacer(" ", "", ":", "", "-", "").Replace(jsTrim(s))
	b, _ := hex.DecodeString(h)
	return b
}

func macOfInts(b []int) any {
	if len(b) != 6 {
		return nil
	}
	parts := make([]string, 6)
	for i, x := range b {
		h := strconv.FormatInt(int64(x), 16)
		if len(h) < 2 {
			h = "0" + h
		}
		parts[i] = h
	}
	return strings.Join(parts, ":")
}

// MacOf is macOf: six bytes as aa:bb:cc:dd:ee:ff, else null.
func MacOf(v any) any {
	b := BytesOf(v)
	if b == nil {
		return nil
	}
	return macOfInts(bytesToInts(b))
}

// maxPortListBytes is the longest PortList read: 4096 ports, far more than
// any switch this app manages has. A longer value, from a broken or hostile
// agent, is read only that far, since each set bit costs far more as a
// port number than it did as a bit.
const maxPortListBytes = 512

// PortList is the ports in a PortList (bit 1 of byte 0 is port 1).
func PortList(v any) L {
	b := BytesOf(v)
	b = b[:min(len(b), maxPortListBytes)]
	out := L{}
	for i, x := range b {
		for k := 0; k < 8; k++ {
			if x&(0x80>>k) != 0 {
				out = append(out, i*8+k+1)
			}
		}
	}
	return out
}

// sliceInts is Array.slice with JavaScript's bounds.
func sliceInts(a []int, from, to int) []int {
	if from < 0 {
		from = 0
	}
	if to > len(a) {
		to = len(a)
	}
	if from >= to {
		return []int{}
	}
	return a[from:to]
}

// inetAt is an InetAddress as an index part; next is -1 for NaN.
func inetAt(arcs []int, at int) (string, int) {
	if at < 0 || at >= len(arcs) {
		return "", -1
	}
	n := arcs[at]
	bytes := sliceInts(arcs, at+1, at+1+n)
	if n == 16 {
		words := make([]string, 8)
		for i := 0; i < 16; i += 2 {
			x, y := 0, 0
			if i < len(bytes) {
				x = bytes[i]
			}
			if i+1 < len(bytes) {
				y = bytes[i+1]
			}
			words[i/2] = strconv.FormatInt(int64((x<<8)|y), 16)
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
			return strings.Join(words, ":"), at + 1 + n
		}
		return strings.Join(words[:best], ":") + "::" + strings.Join(words[best+bestLen:], ":"), at + 1 + n
	}
	return joinInts(bytes, "."), at + 1 + n
}

// strU is String(cols[k]), "undefined" when the column is missing.
func strU(c map[int]any, k int) string {
	v, ok := c[k]
	if !ok {
		return "undefined"
	}
	return String(v)
}

func indexes0(rows []Row) L {
	out := L{}
	for _, w := range rows {
		out = append(out, w.Index[0])
	}
	return out
}

func (r *R) switchVlans() ([]int, error) {
	rows, err := r.WalkColumns(vlanStatic, []int{5})
	if err != nil {
		return nil, err
	}
	out := []int{}
	for _, w := range rows {
		if w.Index[0] >= 1 && w.Index[0] <= 4094 {
			out = append(out, w.Index[0])
		}
	}
	sort.Ints(out)
	return out, nil
}

func noErr(rows []Row, err error) []Row {
	if err != nil {
		return nil
	}
	return rows
}

// ReadSecurity is readSecurity: everything the Switching security panel shows.
func (r *R) ReadSecurity() (any, error) {
	s, err := r.GetScalars(securityScalars, 0)
	if err != nil {
		return nil, err
	}
	vlanIds, err := r.switchVlans()
	if err != nil {
		vlanIds = []int{}
	}
	var keys []string
	for _, v := range vlanIds {
		keys = append(keys, "1."+strconv.Itoa(v), "2."+strconv.Itoa(v))
	}
	snoop := noErr(r.GetRows(snoopVlan, []int{3, 4, 9, 10, 18, 28, 34}, keys))
	igmpVlans, mldVlans := L{}, L{}
	for _, w := range snoop {
		row := M{"vlan": idx(w.Index, 1), "enabled": Truth(w.Cols[3]), "routerLearn": Truth(w.Cols[4]), "version": Num(w.Cols[9]),
			"routerPorts": PortList(w.Cols[10]), "immediateLeave": Truth(w.Cols[34]),
			// Last Member Query Counter: 0 follows the robustness.
			"lastMember": Num(w.Cols[28]), "lastMemberInUse": Num(w.Cols[18])}
		if w.Index[0] == 1 {
			igmpVlans = append(igmpVlans, row)
		} else if w.Index[0] == 2 {
			mldVlans = append(mldVlans, row)
		}
	}
	queriers := L{}
	for _, w := range noErr(r.GetRows(querier, []int{2, 3, 4, 5, 6, 7, 8}, Keys(vlanIds))) {
		queriers = append(queriers, M{"vlan": w.Index[0], "enabled": Truth(w.Cols[2]), "active": Truth(w.Cols[3]), "address": ipOf(w.Cols[4]),
			"activeAddress": ipOf(w.Cols[5]), "version": Num(w.Cols[6]), "activeVersion": Num(w.Cols[7]), "election": Truth(w.Cols[8])})
	}
	mldQueriers := L{}
	for _, w := range noErr(r.GetRows(mldQuerier, []int{2, 3, 8, 9, 10}, Keys(vlanIds))) {
		mldQueriers = append(mldQueriers, M{"vlan": w.Index[0], "enabled": Truth(w.Cols[2]), "active": Truth(w.Cols[3]),
			"version": Num(w.Cols[8]), "activeVersion": Num(w.Cols[9]), "election": Truth(w.Cols[10])})
	}
	groups4, groups6 := L{}, L{}
	for _, w := range noErr(r.WalkColumns(mcGroups, []int{6, 7, 8, 9})) {
		a := w.Index
		g, next := inetAt(a, 2)
		src := ""
		if next >= 0 {
			src, _ = inetAt(a, next+1)
		}
		family := "ipv4"
		if At(a, 1) == 2 {
			family = "ipv6"
		}
		row := M{"vlan": a[0], "family": family, "group": g, "source": src, "ports": PortList(w.Cols[6]), "excluded": PortList(w.Cols[7]),
			"expires": Num(w.Cols[8]), "mode": Num(w.Cols[9])}
		if family == "ipv4" {
			groups4 = append(groups4, row)
		} else {
			groups6 = append(groups6, row)
		}
	}
	dhcpVlans := indexes0(noErr(r.WalkColumns(dhcpVlan, []int{2})))
	dhcpTrusted := indexes0(noErr(r.WalkColumns(dhcpTrust, []int{2})))
	bindings := L{}
	for _, w := range noErr(r.WalkColumns(binding, []int{3, 4, 5, 6})) {
		t := NamedOrNil(bindingType, Num(w.Cols[3]))
		if t == nil {
			t = strU(w.Cols, 3)
		}
		bindings = append(bindings, M{"vlan": w.Index[0], "mac": macOfInts(sliceInts(w.Index, 1, 7)), "type": t,
			"lease": Num(w.Cols[4]), "ip": ipOf(w.Cols[5]), "ifIndex": Num(w.Cols[6])})
	}
	arpVlans := L{}
	for _, w := range noErr(r.WalkColumns(arpVlan, []int{2, 4, 5, 6})) {
		arpVlans = append(arpVlans, M{"vlan": w.Index[0], "list": Text(w.Cols[2]), "forwarded": Num(w.Cols[4]),
			"dropped": Num(w.Cols[5]), "mismatched": Num(w.Cols[6])})
	}
	arpTrusted := indexes0(noErr(r.WalkColumns(arpTrust, []int{2})))
	arpLists := L{}
	for _, w := range noErr(r.WalkColumns(arpList, []int{3})) {
		a := w.Index
		n := a[0]
		arpLists = append(arpLists, M{"name": String(intsToBytes(sliceInts(a, 1, 1+n))), "ip": joinInts(sliceInts(a, 1+n, 5+n), "."),
			"mac": MacOf(w.Cols[3])})
	}
	ipsgPorts := indexes0(noErr(r.WalkColumns(ipsgPort, []int{2})))
	// The hardware rules IP source guard has made, per port: static, learned.
	ipsgRules := 0.0
	for _, w := range noErr(r.WalkColumns(ipsg+".7.1", []int{2, 3})) {
		for _, c := range []int{2, 3} {
			if w.Cols[c] != nil {
				ipsgRules += Number(w.Cols[c])
			}
		}
	}
	ipsgBindings := L{}
	for _, w := range noErr(r.WalkColumns(ipsgBind, []int{3, 4, 5, 6})) {
		if len(w.Index) != 6 {
			continue
		}
		t := "dynamic"
		if Num(w.Cols[4]) == 2.0 {
			t = "static"
		}
		reason := NamedOrNil(ipsgReason, Num(w.Cols[6]))
		if reason == nil {
			reason = ""
		}
		ipsgBindings = append(ipsgBindings, M{"ifIndex": w.Index[0], "ip": joinInts(w.Index[1:5], "."), "vlan": w.Index[5],
			"mac": MacOf(w.Cols[3]), "type": t, "active": Num(w.Cols[5]) == 1.0, "reason": reason})
	}
	known := L{}
	for _, w := range noErr(r.WalkColumns(dosKnown, []int{2})) {
		name := knownAttacks[w.Index[0]]
		if name == "" {
			name = "Attack " + strconv.Itoa(w.Index[0])
		}
		known = append(known, M{"id": w.Index[0], "name": name, "on": Truth(w.Cols[2])})
	}
	martians := L{}
	for _, w := range noErr(r.WalkColumns(dosMartian, []int{1})) {
		if len(w.Index) == 8 {
			martians = append(martians, M{"ip": joinInts(w.Index[0:4], "."), "mask": joinInts(w.Index[4:8], ".")})
		}
	}
	synRates := L{}
	for _, w := range noErr(r.WalkColumns(dosSynrate, []int{4})) {
		if len(w.Index) == 9 {
			synRates = append(synRates, M{"ifIndex": w.Index[0], "ip": joinInts(w.Index[1:5], "."), "mask": joinInts(w.Index[5:9], "."), "rate": Num(w.Cols[4])})
		}
	}
	denyRules := L{}
	for _, w := range noErr(r.WalkColumns(dosDeny, []int{6})) {
		if len(w.Index) == 11 {
			t := denyTypes[w.Index[1]]
			if t == "" {
				t = strconv.Itoa(w.Index[1])
			}
			denyRules = append(denyRules, M{"ifIndex": w.Index[0], "type": t, "ip": joinInts(w.Index[2:6], "."),
				"mask": joinInts(w.Index[6:10], "."), "port": w.Index[10]})
		}
	}
	return M{
		"vlanIds": Ifs(vlanIds),
		"ipsg": M{"enabled": eqOrNil(s["ipsgEnable"], 1), "ports": ipsgPorts, "bindings": ipsgBindings,
			"retrySec": Num(s["ipsgRetry"]), "rules": jnum(ipsgRules)},
		"dos": M{
			"mode": Named(dosModes, s["dosMode"]), "reservedMartian": Truth(s["dosReservedMartian"]),
			"synFin": eqOrNil(s["dosSynFin"], 1), "synMode": Named(synModes, s["dosSynMode"]),
			"synThreshold": Num(s["dosSynThreshold"]), "synRecovery": Num(s["dosSynRecovery"]),
			"known": known, "martians": martians, "synRates": synRates, "denyRules": denyRules,
		},
		"igmp": M{"enabled": Truth(s["igmpEnable"]), "querier": Truth(s["igmpQuerierEnable"]), "hostAging": Num(s["igmpHostAging"]),
			"routerAging": Num(s["igmpRouterAging"]), "vlans": igmpVlans, "queriers": queriers, "groups": groups4},
		"bridgeFiltering": Truth(s["bridgeFiltering"]),
		"mld":             M{"enabled": Truth(s["mldEnable"]), "querier": Truth(s["mldQuerierEnable"]), "vlans": mldVlans, "queriers": mldQueriers, "groups": groups6},
		"dhcp": M{"enabled": Truth(s["dhcpEnable"]), "file": eqOrNil(s["dhcpFile"], 1), "verifyMac": eqOrNil(s["dhcpVerifyMac"], 1), "passThrough": eqOrNil(s["dhcpPassThrough"], 1),
			"entries": Num(s["dhcpEntries"]), "vlans": dhcpVlans, "trusted": dhcpTrusted, "bindings": bindings},
		"arp": M{"enabled": Truth(s["arpEnable"]), "logInterval": Num(s["arpLogInterval"]), "validation": eqOrNil(s["arpValidation"], 1),
			"vlans": arpVlans, "trusted": arpTrusted, "lists": arpLists},
	}, nil
}
