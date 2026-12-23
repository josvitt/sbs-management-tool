package reads

import (
	"regexp"
	"strconv"
	"strings"
)

// ---- switch-ipv6.js writes ----
//
// Each is encoded from the rows .253 made for VLAN 999 from the CLI
// (docs/SWITCH-NOTES.md, "IPv6 addressing"). Nothing here saves the
// configuration.

var (
	v6BadChar  = regexp.MustCompile(`[^0-9a-f:.]`)
	v6V4Tail   = regexp.MustCompile(`^(.*:)(\d+\.\d+\.\d+\.\d+)$`)
	v6Word     = regexp.MustCompile(`^[0-9a-f]{1,4}$`)
	v6RouteIdx = regexp.MustCompile(`^2\.16(\.\d+)+$`)
	v6DNSIdx   = regexp.MustCompile(`^(\d+\.){3}2\.16(\.\d+)+$`)
	// SBELT: DNS servers are added through the sbelt table (93.9, as the
	// IPv4 panel does, root subtree 0, class IN 1).
	v6Sbelt = V + ".93.9.1"
)

// v6Bytes is v6Bytes: IPv6 text into 16 bytes, or nil. Takes '::' and an
// IPv4 tail.
func v6Bytes(text any) []int {
	t := ""
	if Truthy(text) {
		t = String(text)
	}
	t = strings.ToLower(strings.TrimSpace(t))
	if t == "" || v6BadChar.MatchString(t) || strings.Count(t, "::") > 1 {
		return nil
	}
	tail := []string{}
	if m := v6V4Tail.FindStringSubmatch(t); m != nil {
		o := []int{}
		for _, x := range strings.Split(m[2], ".") {
			n := Number(x)
			if n > 255 {
				return nil
			}
			o = append(o, int(n))
		}
		tail = []string{strconv.FormatInt(int64((o[0]<<8)|o[1]), 16), strconv.FormatInt(int64((o[2]<<8)|o[3]), 16)}
		if strings.HasSuffix(m[1], "::") {
			t = m[1]
		} else {
			t = m[1][:len(m[1])-1]
		}
	}
	parts := strings.Split(t, "::")
	head := parts[0]
	hasRest := len(parts) > 1
	rest := ""
	if hasRest {
		rest = parts[1]
	}
	hw := []string{}
	if head != "" {
		hw = strings.Split(head, ":")
	}
	rw := []string{}
	if hasRest && rest != "" {
		rw = strings.Split(rest, ":")
	}
	rw = append(rw, tail...)
	if !hasRest && len(tail) > 0 {
		hw = append(hw, tail...)
	}
	fill := 8 - len(hw)
	if hasRest {
		fill -= len(rw)
	}
	if (!hasRest && len(hw) != 8) || (hasRest && fill < 1) {
		return nil
	}
	words := hw
	if hasRest {
		words = append(append([]string{}, hw...), make([]string, fill)...)
		for i := len(hw); i < len(hw)+fill; i++ {
			words[i] = "0"
		}
		words = append(words, rw...)
	}
	if len(words) != 8 {
		return nil
	}
	for _, w := range words {
		if !v6Word.MatchString(w) {
			return nil
		}
	}
	out := []int{}
	for _, w := range words {
		n, _ := strconv.ParseInt(w, 16, 32)
		out = append(out, int(n>>8), int(n&255))
	}
	return out
}

func checkV6(text any, what string) ([]int, error) {
	b := v6Bytes(text)
	if b == nil {
		return nil, Fail("The " + what + " must be an IPv6 address like 2001:db8::1.")
	}
	return b, nil
}

func checkV6Len(l any, what string) (int, error) {
	n := Number(l)
	if !isWhole(n) || n < 0 || n > 128 {
		return 0, Fail("The " + what + " prefix length must be 0 to 128.")
	}
	return int(n), nil
}

func isLinkLocal(b []int) bool { return b[0] == 0xfe && (b[1]&0xc0) == 0x80 }
func isMulticast(b []int) bool { return b[0] == 0xff }
func v6InetIdx(b []int) string { return "2.16." + joinInts(b, ".") }

// v6AddrIndex is addrIndex: the rlIpAddressTable row for a manual global
// address: type, address, origin manual(2), empty general-prefix name.
func v6AddrIndex(b []int) string { return v6InetIdx(b) + ".2.0" }

// AddIpv6Address is addAddress: rlIpAddressTable createAndGo with the
// interface, the prefix length and unicast(1).
func (r *R) AddIpv6Address(ifIndex, address, prefixLength any, eui64 ...bool) (M, error) {
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	b, err := checkV6(address, "address")
	if err != nil {
		return nil, err
	}
	if isLinkLocal(b) || isMulticast(b) {
		return nil, Fail("The address must be a global address, not link-local or multicast.")
	}
	var pl any = prefixLength
	if pl == nil {
		pl = 64
	}
	l, err := checkV6Len(pl, "address")
	if err != nil {
		return nil, err
	}
	if l < 1 {
		return nil, Fail("The address prefix length must be 1 to 128.")
	}
	k := v6AddrIndex(b)
	if len(eui64) > 0 && eui64[0] {
		// EUI-64: the prefix with origin eui64(8); the switch fills in the
		// interface identifier from the MAC address.
		if l > 64 {
			return nil, Fail("An EUI-64 address needs a prefix length of 64 or less.")
		}
		b = v6Masked(b, l)
		k = v6InetIdx(b) + ".8.0"
	}
	st := v6RlAddr + ".11." + k
	cols := []SetVBAlias{I(v6RlAddr+".5."+k, ifx), G(v6RlAddr+".13."+k, l)}
	t, err := r.TryForms([]Form{
		{"createAndGo with ifIndex, prefix length and unicast", [][]SetVBAlias{append(append([]SetVBAlias{I(st, RowCreateAndGo)}, cols...), I(v6RlAddr+".6."+k, 1))}},
		{"createAndGo with ifIndex and prefix length", [][]SetVBAlias{append([]SetVBAlias{I(st, RowCreateAndGo)}, cols...)}},
		{"createAndWait, columns, then active", [][]SetVBAlias{{I(st, RowCreateAndWait)}, cols, {I(st, RowActive)}}},
	}, func() (bool, error) { return r.RowStatusIs(st, RowActive), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["address"], out["prefixLength"] = ifx, v6Text(b), l
	if len(eui64) > 0 && eui64[0] {
		out["eui64"] = true
	}
	return out, nil
}

// v6Masked keeps the first l bits of an address (16 numbers, one a byte).
func v6Masked(b []int, l int) []int {
	out := make([]int, len(b))
	for i := range b {
		switch bits := l - 8*i; {
		case bits >= 8:
			out[i] = b[i]
		case bits > 0:
			out[i] = b[i] & (0xff << (8 - bits)) & 0xff
		}
	}
	return out
}

// RemoveIpv6Address is removeAddress; an EUI-64 address goes by its prefix.
func (r *R) RemoveIpv6Address(address any, eui64 ...bool) (M, error) {
	b, err := checkV6(address, "address")
	if err != nil {
		return nil, err
	}
	k := v6AddrIndex(b)
	if len(eui64) > 0 && eui64[0] {
		k = v6InetIdx(b) + ".8.0"
	}
	if err := r.SetVarbinds(I(v6RlAddr+".11."+k, RowDestroy)); err != nil {
		return nil, err
	}
	return M{"address": v6Text(b)}, nil
}

// v6LinkLocalIndex is linkLocalIndex: type 4, length 20, fe80:: and the
// 8-byte interface identifier, the zone (the ifIndex, 4 bytes), then
// origin link-layer(5) and an empty prefix name.
func v6LinkLocalIndex(id []byte, ifx int) string {
	a := []int{254, 128, 0, 0, 0, 0, 0, 0}
	for _, x := range id {
		a = append(a, int(x))
	}
	u := uint32(ifx)
	a = append(a, int(u>>24&255), int(u>>16&255), int(u>>8&255), int(u&255))
	return "4.20." + joinInts(a, ".") + ".5.0"
}

// SetIpv6Enabled is setEnabled: ipv6InterfaceEnableStatus reads down(2) on
// .253 even where "ipv6 enable" is set, and refuses down, so a change is
// checked by the link-local address coming or going, and the link-local
// row itself is the next form.
func (r *R) SetIpv6Enabled(ifIndex any, on bool) (M, error) {
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	lls := func() ([]Row, error) {
		rows, err := r.WalkColumns(v6RlAddr, []int{5})
		if err != nil {
			return nil, err
		}
		out := []Row{}
		for _, w := range rows {
			if len(w.Index) > 0 && w.Index[0] == 4 && dnumIs(w.Cols[5], float64(ifx)) {
				out = append(out, w)
			}
		}
		return out, nil
	}
	upDown := func(up bool) int {
		if up {
			return 1
		}
		return 2
	}
	name := "ipv6InterfaceEnableStatus down"
	if on {
		name = "ipv6InterfaceEnableStatus up"
	}
	forms := []Form{{name, [][]SetVBAlias{{I(v6Iface+".5."+strconv.Itoa(ifx), upDown(on))}}}}
	undo := []SetVBAlias{I(v6Iface+".5."+strconv.Itoa(ifx), upDown(!on))}
	if on {
		id := r.GetBytes(v6Iface + ".3." + strconv.Itoa(ifx))
		if id != nil && len(id) == 8 {
			k := v6LinkLocalIndex(id, ifx)
			forms = append(forms, Form{"a link-local row from the interface identifier", [][]SetVBAlias{{I(v6RlAddr+".11."+k, RowCreateAndGo), I(v6RlAddr+".5."+k, ifx), G(v6RlAddr+".13."+k, 64)}}})
			undo = []SetVBAlias{I(v6RlAddr+".11."+k, RowDestroy)}
		}
		// Autoconfig turns IPv6 on by itself, as "ipv6 address autoconfig" does.
		forms = append(forms, Form{"autoconfig on", [][]SetVBAlias{{I(v6RlIface+".2."+strconv.Itoa(ifx), 1)}}})
	} else {
		rows, err := lls()
		if err != nil {
			return nil, err
		}
		destroyLl := []SetVBAlias{}
		for _, w := range rows {
			destroyLl = append(destroyLl, I(v6RlAddr+".11."+w.Key, RowDestroy))
		}
		if len(rows) > 0 {
			forms = append(forms, Form{"destroy the link-local row", [][]SetVBAlias{destroyLl}})
		}
		// With autoconfig on, the switch keeps IPv6 on: autoconfig goes off
		// first, and is put back if IPv6 still will not go off.
		if jsSame(r.GetInt(v6RlIface+".2."+strconv.Itoa(ifx)), 1.0) {
			off := []SetVBAlias{I(v6RlIface+".2."+strconv.Itoa(ifx), 2)}
			forms = append(forms, Form{"autoconfig off, then ipv6InterfaceEnableStatus down", [][]SetVBAlias{off, {I(v6Iface+".5."+strconv.Itoa(ifx), 2)}}})
			if len(rows) > 0 {
				forms = append(forms, Form{"autoconfig off, then destroy the link-local row", [][]SetVBAlias{off, destroyLl}})
			}
			undo = []SetVBAlias{I(v6RlIface+".2."+strconv.Itoa(ifx), 1)}
		} else {
			undo = nil
		}
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		rows, err := lls()
		if err != nil {
			return false, err
		}
		return (len(rows) > 0) == on, nil
	}, r.UndoPDU(undo...), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["on"] = ifx, on
	return out, nil
}

// SetIpv6Autoconfig is setAutoconfig (rlipv6InterfaceAutoconfigEnable 1 / 2).
func (r *R) SetIpv6Autoconfig(ifIndex any, on bool) (M, error) {
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	v := 2
	if on {
		v = 1
	}
	if err := r.SetVarbinds(I(v6RlIface+".2."+strconv.Itoa(ifx), v)); err != nil {
		return nil, err
	}
	return M{"ifIndex": ifx, "on": on}, nil
}

// v6RouteIndex is routeIndex: destination type and address, prefix length,
// next-hop type and address, then the interface.
func v6RouteIndex(dest []int, l int, nh []int, ifx int) string {
	return v6InetIdx(dest) + "." + strconv.Itoa(l) + "." + v6InetIdx(nh) + "." + strconv.Itoa(ifx)
}

// AddIpv6Route is addRoute: a static IPv6 route (::/0 is the default route).
func (r *R) AddIpv6Route(dest, prefixLength, nextHop, ifIndex, cost any) (M, error) {
	d, err := checkV6(dest, "destination")
	if err != nil {
		return nil, err
	}
	l, err := checkV6Len(prefixLength, "destination")
	if err != nil {
		return nil, err
	}
	nh, err := checkV6(nextHop, "next hop")
	if err != nil {
		return nil, err
	}
	// A global next hop may leave the interface to the switch (Auto, 0); a
	// link-local one is reached through a named interface, and is indexed
	// with its zone (type ipv6z), as .253 lists one it made.
	ifx := 0
	if isLinkLocal(nh) || (ifIndex != nil && !jsSame(ifIndex, "") && Number(ifIndex) != 0) {
		if ifx, err = CheckIfIndex(ifIndex, false); err != nil {
			if isLinkLocal(nh) {
				return nil, Fail("A link-local next hop needs the interface it is reached through.")
			}
			return nil, err
		}
	}
	c := 1.0
	if cost != nil && !jsSame(cost, "") {
		c = Number(cost)
	}
	if !isWhole(c) || c < 1 || c > 65535 {
		return nil, Fail("The metric is 1 to 65535.")
	}
	k := v6RouteIndex(d, l, nh, ifx)
	if isLinkLocal(nh) {
		k = v6InetIdx(d) + "." + strconv.Itoa(l) + "." + v6cZoneIdx(nh, ifx) + "." + strconv.Itoa(ifx)
	}
	st := v6RlStatic + ".10." + k
	cols := []SetVBAlias{I(v6RlStatic+".8."+k, 4), G(v6RlStatic+".7."+k, int(c))} // remote, the metric
	t, err := r.TryForms([]Form{
		{"createAndGo with type remote and the metric", [][]SetVBAlias{append([]SetVBAlias{I(st, RowCreateAndGo)}, cols...)}},
		{"createAndGo alone", [][]SetVBAlias{{I(st, RowCreateAndGo)}}},
		{"createAndWait, columns, then active", [][]SetVBAlias{{I(st, RowCreateAndWait)}, cols, {I(st, RowActive)}}},
	}, func() (bool, error) { return r.RowStatusIs(st, RowActive), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["dest"] = v6Text(d) + "/" + strconv.Itoa(l)
	out["nextHop"], out["ifIndex"], out["cost"] = v6Text(nh), ifx, jnum(c)
	out["index"] = k
	return out, nil
}

func v6IndexText(index any) string {
	if Truthy(index) {
		return String(index)
	}
	return ""
}

// RemoveIpv6Route is removeRoute: by its row index, as the reader gives it.
func (r *R) RemoveIpv6Route(index any) (M, error) {
	if !v6RouteIdx.MatchString(v6IndexText(index)) {
		return nil, Fail("index must be an IPv6 static route index.")
	}
	if err := r.SetVarbinds(I(v6RlStatic+".10."+String(index), RowDestroy)); err != nil {
		return nil, err
	}
	return M{"index": index}, nil
}

// AddIpv6DnsServer is addDnsServer: added through the sbelt table, checked
// in rlDnsClv2ServersTable.
// preference (0 to 7, the lowest asked first) is 0 when not given.
func (r *R) AddIpv6DnsServer(address, preference any) (M, error) {
	pref, _, err := numberIn(M{"p": preference}, "p", 0, 7, "The preference")
	if err != nil {
		return nil, err
	}
	b, err := checkV6(address, "DNS server")
	if err != nil {
		return nil, err
	}
	if isMulticast(b) {
		return nil, Fail("The DNS server must be a unicast address.")
	}
	k := v6InetIdx(b) + ".0.1"
	want := v6Text(b)
	listed := func() (bool, error) {
		rows, err := r.WalkColumns(v6DNS, []int{8})
		if err != nil {
			return false, err
		}
		for _, x := range rows {
			if len(x.Index) > 3 && x.Index[3] == 2 {
				if a, _ := v6InetAt(x.Index, 4); a == want {
					return true, nil
				}
			}
		}
		return false, nil
	}
	s := func(c string) string { return v6Sbelt + "." + c + "." + k }
	t, err := r.TryForms([]Form{
		{"name, preference and createAndGo, as the IPv4 panel adds one", [][]SetVBAlias{{OCT(s("3"), "."), I(s("5"), pref), I(s("8"), RowCreateAndGo)}}},
		{"createAndGo first, then name and preference", [][]SetVBAlias{{I(s("8"), RowCreateAndGo), OCT(s("3"), "."), I(s("5"), pref)}}},
		{"createAndGo alone", [][]SetVBAlias{{I(s("8"), RowCreateAndGo)}}},
	}, listed, r.UndoPDU(I(s("8"), RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["address"] = want
	return out, nil
}

// RemoveIpv6DnsServer is removeDnsServer.
func (r *R) RemoveIpv6DnsServer(index any) (M, error) {
	if !v6DNSIdx.MatchString(v6IndexText(index)) {
		return nil, Fail("index must be an IPv6 DNS server index.")
	}
	if err := r.SetVarbinds(I(v6DNS+".8."+String(index), RowDestroy)); err != nil {
		return nil, err
	}
	return M{"index": index}, nil
}

// SetIpv6Interface is IPv6 Interfaces' Edit: DAD attempts (0-600), send
// ICMPv6 unreachable messages, ICMPv6 redirects and the MLD version (1 or
// 2), in rlipv6InterfaceTable. The read-back decides.
func (r *R) SetIpv6Interface(p M) (M, error) {
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	ix := "." + strconv.Itoa(ifx)
	var vbs []SetVBAlias
	var kv []KV
	want := M{}
	if is(p, "dad") {
		n, ok := whole(p["dad"])
		if !ok || n < 0 || n > 600 {
			return nil, Fail("DAD attempts are 0 to 600.")
		}
		vbs, kv, want["dad"] = append(vbs, I(v6RlIface+".1"+ix, int(n))), append(kv, KV{"dad", v6RlIface + ".1" + ix}), float64(n)
	}
	for _, f := range []struct{ key, col string }{{"unreachables", ".3"}, {"redirects", ".7"}} {
		if is(p, f.key) {
			on := Truthy(p[f.key])
			vbs, kv, want[f.key] = append(vbs, I(v6RlIface+f.col+ix, map[bool]int{true: 1, false: 2}[on])), append(kv, KV{f.key, v6RlIface + f.col + ix}), on
		}
	}
	if is(p, "mldVersion") {
		n, ok := whole(p["mldVersion"])
		if !ok || (n != 1 && n != 2) {
			return nil, Fail("The MLD version must be 1 or 2.")
		}
		vbs, kv, want["mldVersion"] = append(vbs, G(v6RlIface+".5"+ix, int(n))), append(kv, KV{"mldVersion", v6RlIface + ".5" + ix}), float64(n)
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{vbs}}}, func() (bool, error) {
		back, err := r.GetScalars(kv, 0)
		if err != nil {
			return false, err
		}
		for k, v := range want {
			if b, isBool := v.(bool); isBool {
				if dnumIs(back[k], 1) != b {
					return false, nil
				}
			} else if Number(back[k]) != v.(float64) {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"] = ifx
	for k, v := range want {
		out[k] = v
	}
	return out, nil
}

// SetIpv6LLZone is IPv6 Global Configuration's Link Local Default Zone: an
// interface's ifIndex, or 0 for none (rlipv6LLDefaultZone).
func (r *R) SetIpv6LLZone(ifIndex any) (M, error) {
	n, ok := whole(ifIndex)
	if !ok || n < 0 {
		return nil, Fail("The default zone must be an interface, or 0 for none.")
	}
	t, err := r.TryForms([]Form{{"default zone", [][]SetVBAlias{{I(v6LLZone, int(n))}}}}, func() (bool, error) {
		return IntIs(r.Int(v6LLZone), n), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["llZone"] = n
	return out, nil
}

// SetDhcpv6Refresh is DHCPv6 Client's Information Refresh Time: the minimum
// (600 s or more) and the time to use when the server sends none (86400 s
// or more), for one interface's client.
func (r *R) SetDhcpv6Refresh(p M) (M, error) {
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	ix := "." + strconv.Itoa(ifx)
	var vbs []SetVBAlias
	var kv []KV
	want := map[string]float64{}
	for _, f := range []struct {
		key, col string
		lo       float64
	}{{"refreshMinSec", ".5", 600}, {"refreshSec", ".6", 86400}} {
		if !is(p, f.key) {
			continue
		}
		n, ok := whole(p[f.key])
		if !ok || float64(n) < f.lo || n > 4294967295 {
			return nil, Fail(f.key + " must be at least " + strconv.Itoa(int(f.lo)) + " seconds.")
		}
		vbs, kv, want[f.key] = append(vbs, G(v6Dhcp6+f.col+ix, int(n))), append(kv, KV{f.key, v6Dhcp6 + f.col + ix}), float64(n)
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{vbs}}}, func() (bool, error) {
		back, err := r.GetScalars(kv, 0)
		if err != nil {
			return false, err
		}
		for k, v := range want {
			if Number(back[k]) != v {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"] = ifx
	for k, v := range want {
		out[k] = v
	}
	return out, nil
}
