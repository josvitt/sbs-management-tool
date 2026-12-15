package reads

import (
	"regexp"
	"strconv"
	"strings"
)

// The IPv6 Configuration pages' writes (ipv6cfg.go). Each is encoded from
// the rows .253 made (docs/SWITCH-NOTES.md, "IPv6 Configuration pages") and
// read back before it counts. Nothing here saves the configuration.

// v6cZoneIdx is a link-local address with its zone as an index part:
// type ipv6z (4), length 20, the 16 bytes, then the ifIndex in 4 bytes.
// .253 refuses a link-local address of type ipv6 (2) in the neighbor
// table ("Link local address must have an IPv6z type").
func v6cZoneIdx(b []int, ifx int) string {
	u := uint32(ifx)
	return "4.20." + joinInts(b, ".") + "." + joinInts([]int{int(u >> 24 & 255), int(u >> 16 & 255), int(u >> 8 & 255), int(u & 255)}, ".")
}

// v6cAddrIdx is an address as the switch indexes it: a link-local one
// with its zone, any other as type ipv6 (2).
func v6cAddrIdx(b []int, ifx int) string {
	if isLinkLocal(b) {
		return v6cZoneIdx(b, ifx)
	}
	return v6InetIdx(b)
}

func v6cWhole(v any, what string, lo, hi float64) (int, error) {
	n := Number(v)
	if !isWhole(n) || n < lo || n > hi {
		return 0, Fail("The " + what + " must be a whole number from " + NumStr(lo) + " to " + NumStr(hi) + ".")
	}
	return int(n), nil
}

func v6cTruth(on bool) int {
	if on {
		return 1
	}
	return 2
}

// v6cGiven is whether a field was sent (not nil, not "").
func v6cGiven(b map[string]any, k string) bool {
	v, ok := b[k]
	return ok && v != nil && !jsSame(v, "")
}

// ---- IPv6 Tunnel (ISATAP)

func (r *R) tunnelSourceVBs(b map[string]any, ifx string) ([]SetVBAlias, error) {
	// Leaving a manual source: .253 refuses the new source type unless the
	// manual local address goes back to 0.0.0.0 in the same PDU ("Tunnel
	// local address should be zero if it's not manually configured").
	// Leaving an interface source likewise needs the interface index back to
	// 0 ("Tunnel local interface index should be zero if address source is
	// not interface").
	var zero, noIf []SetVBAlias
	cur := r.Int(v6cTunnel + ".2." + ifx)
	if cur != nil && *cur == 1 {
		zero = []SetVBAlias{I(v6cTunnelStd+".8."+ifx, 1), OCT(v6cTunnelStd+".9."+ifx, []byte{0, 0, 0, 0})}
	}
	if cur != nil && *cur == 3 {
		noIf = []SetVBAlias{G(v6cTunnel+".3."+ifx, 0)}
	}
	switch strings.ToLower(jsOrEmpty(b["source"])) {
	case "", "auto":
		return append(append([]SetVBAlias{I(v6cTunnel+".2."+ifx, 2)}, zero...), noIf...), nil
	case "manual":
		a := strings.TrimSpace(jsOrEmpty(b["address"]))
		ip := ipv4Bytes(a)
		if ip == nil {
			return nil, Fail("The source IPv4 address must be an address like 192.168.1.1.")
		}
		return append([]SetVBAlias{I(v6cTunnel+".2."+ifx, 1), I(v6cTunnelStd+".8."+ifx, 1), OCT(v6cTunnelStd+".9."+ifx, ip)}, noIf...), nil
	case "interface":
		src, err := CheckIfIndex(b["sourceIfIndex"], false)
		if err != nil {
			return nil, Fail("Name the interface whose IPv4 address the tunnel uses.")
		}
		return append([]SetVBAlias{I(v6cTunnel+".2."+ifx, 3), G(v6cTunnel+".3."+ifx, src)}, zero...), nil
	}
	return nil, Fail("The source must be auto, manual or interface.")
}

func ipv4Bytes(s string) []byte {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return nil
	}
	out := make([]byte, 4)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 || p == "" {
			return nil
		}
		out[i] = byte(n)
	}
	return out
}

// CreateIsatapTunnel is the IPv6 Tunnel page's Create ISATAP Tunnel:
// tunnel 1 (ifIndex 3000) as ISATAP (13), its source as asked.
func (r *R) CreateIsatapTunnel(b map[string]any) (M, error) {
	ifx := strconv.Itoa(v6cTunnelIfx)
	src, err := r.tunnelSourceVBs(b, ifx)
	if err != nil {
		return nil, err
	}
	st := v6cTunnel + ".5." + ifx
	auto := []SetVBAlias{I(st, RowCreateAndGo), I(v6cTunnel+".1."+ifx, 13), I(v6cTunnel+".2."+ifx, 2)}
	forms := []Form{{"createAndGo as ISATAP with the source", [][]SetVBAlias{append([]SetVBAlias{I(st, RowCreateAndGo), I(v6cTunnel+".1."+ifx, 13)}, src...)}}}
	if len(src) > 1 {
		forms = append(forms, Form{"createAndGo as ISATAP with an automatic source, then the source", [][]SetVBAlias{auto, src}})
	}
	t, err := r.TryForms(forms, func() (bool, error) { return r.RowStatusIs(st, RowActive), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"] = v6cTunnelIfx
	return out, nil
}

// SetIsatapTunnel changes the tunnel's source and ISATAP router name, and
// the switch-wide solicitation interval and robustness (each only when
// sent; "" or "default" puts the default back: ISATAP, 10 s, 3).
func (r *R) SetIsatapTunnel(b map[string]any) (M, error) {
	ifx := strconv.Itoa(v6cTunnelIfx)
	var steps [][]SetVBAlias
	var checks []func() bool
	if v6cGiven(b, "source") {
		src, err := r.tunnelSourceVBs(b, ifx)
		if err != nil {
			return nil, err
		}
		steps = append(steps, src)
	}
	if _, ok := b["routerName"]; ok {
		name := strings.TrimSpace(jsOrEmpty(b["routerName"]))
		if name == "" {
			name = "ISATAP"
		}
		if len(name) > 160 {
			return nil, Fail("The ISATAP router name must be at most 160 characters.")
		}
		o := v6cIsatap + ".1." + ifx
		steps = append(steps, []SetVBAlias{OCT(o, name)})
		checks = append(checks, func() bool { return string(r.GetBytes(o)) == name })
	}
	for _, f := range []struct {
		key, oid, what string
		lo, hi, def    float64
	}{{"solicitationInterval", v6cIsaRS, "solicitation interval", 10, 3600, 10}, {"robustness", v6cIsaRob, "robustness", 1, 20, 3}} {
		v, ok := b[f.key]
		if !ok {
			continue
		}
		n := f.def
		if v != nil && !jsSame(v, "") && !jsSame(v, "default") {
			x, err := v6cWhole(v, f.what, f.lo, f.hi)
			if err != nil {
				return nil, err
			}
			n = float64(x)
		}
		oid := f.oid
		steps = append(steps, []SetVBAlias{G(oid, int(n))})
		checks = append(checks, func() bool { return IntIs(r.Int(oid), n) })
	}
	if len(steps) == 0 {
		return nil, Fail("Nothing to change was sent.")
	}
	t, err := r.TryForms([]Form{{"the tunnel's settings", steps}}, func() (bool, error) {
		for _, c := range checks {
			if !c() {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	return t.M(), nil
}

// DeleteIsatapTunnel removes tunnel 1: its ISATAP row, then the tunnel.
func (r *R) DeleteIsatapTunnel() (M, error) {
	ifx := strconv.Itoa(v6cTunnelIfx)
	st := v6cTunnel + ".5." + ifx
	_ = r.SetVarbinds(I(v6cIsatap+".2."+ifx, RowDestroy))
	if err := r.SetVarbinds(I(st, RowDestroy)); err != nil {
		return nil, err
	}
	return M{"ifIndex": v6cTunnelIfx}, nil
}

// ---- Router Advertisement

var v6cPrefCode = map[string]int{"low": 1, "medium": 2, "high": 3}

// SetRouterAdvert changes an interface's router advertisement settings,
// each only when sent. nsInterval and reachable of 0 (or "default") are
// the switch's defaults; minInterval "default" is a third of the maximum.
func (r *R) SetRouterAdvert(b map[string]any) (M, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	x := strconv.Itoa(ifx)
	std := func(c int) string { return v6cRA + "." + strconv.Itoa(c) + "." + x }
	rl := func(c int) string { return v6cRlRA + "." + strconv.Itoa(c) + "." + x }
	if r.Int(std(3)) == nil {
		return nil, Fail("There is no router advertisement row for this interface: turn IPv6 on for it first.")
	}
	type want struct {
		oid string
		v   float64
	}
	var steps [][]SetVBAlias
	var wants []want
	add := func(vb SetVBAlias, v float64) {
		steps = append(steps, []SetVBAlias{vb})
		wants = append(wants, want{vb.OID, v})
	}
	// The maximum and minimum intervals go last, together in one PDU: on
	// .253 a minimum set in its own PDU after the maximum read back as a
	// third of the maximum once the other settings were sent.
	var interval []SetVBAlias
	addInterval := func(vb SetVBAlias, v float64) {
		interval = append(interval, vb)
		wants = append(wants, want{vb.OID, v})
	}
	boolean := func(k string, oid string, invert bool) error {
		if !v6cGiven(b, k) {
			return nil
		}
		on := Truthy(b[k])
		if invert {
			on = !on
		}
		add(I(oid, v6cTruth(on)), float64(v6cTruth(on)))
		return nil
	}
	_ = boolean("suppress", std(2), true)
	if v6cGiven(b, "preference") {
		c := v6cPrefCode[strings.ToLower(jsOrEmpty(b["preference"]))]
		if c == 0 {
			return nil, Fail("The router preference must be low, medium or high.")
		}
		add(I(rl(2), c), float64(c))
	}
	_ = boolean("intervalOption", rl(1), false)
	_ = boolean("managed", std(5), false)
	_ = boolean("other", std(6), false)
	var numTo func(put func(SetVBAlias, float64), k, what string, c int, lo, hi float64, def float64, zeroOK bool) error
	num := func(k, what string, c int, lo, hi float64, def float64, zeroOK bool) error {
		return numTo(add, k, what, c, lo, hi, def, zeroOK)
	}
	numTo = func(put func(SetVBAlias, float64), k, what string, c int, lo, hi float64, def float64, zeroOK bool) error {
		if _, ok := b[k]; !ok {
			return nil
		}
		v := b[k]
		n := def
		if v != nil && !jsSame(v, "") && !jsSame(v, "default") {
			if zeroOK && Number(v) == 0 {
				n = 0
			} else {
				m, err := v6cWhole(v, what, lo, hi)
				if err != nil {
					if zeroOK {
						return Fail("The " + what + " must be 0 or a whole number from " + NumStr(lo) + " to " + NumStr(hi) + ".")
					}
					return err
				}
				n = float64(m)
			}
		}
		put(G(std(c), int(n)), n)
		return nil
	}
	maxI := Number(b["maxInterval"])
	if v6cGiven(b, "maxInterval") {
		if err := numTo(addInterval, "maxInterval", "maximum interval", 3, 4, 1800, 600, false); err != nil {
			return nil, err
		}
	} else if p := r.Int(std(3)); p != nil {
		maxI = *p
	}
	if _, ok := b["minInterval"]; ok {
		if v6cGiven(b, "minInterval") && !jsSame(b["minInterval"], "default") {
			hi := min(1350, 0.75*maxI)
			if err := numTo(addInterval, "minInterval", "minimum interval", 4, 3, float64(int(hi)), 0, false); err != nil {
				return nil, err
			}
		} else {
			// Its default, a third of the maximum (as the switch sets it).
			n := float64(int(maxI * 0.33))
			addInterval(G(std(4), int(n)), n)
		}
	}
	if err := num("lifetime", "router advertisement lifetime", 11, 4, 9000, 1800, true); err != nil {
		return nil, err
	}
	if err := num("nsInterval", "neighbor solicitation retransmissions interval", 9, 1000, 3600000, 0, true); err != nil {
		return nil, err
	}
	if err := num("reachable", "reachable time", 8, 0, 3600000, 0, true); err != nil {
		return nil, err
	}
	// The hop limit counts only with rlIpv6RouterAdvertIsCurHopLimitUserConfigured
	// true: alone, .253 took 60 and still read 64.
	var hopForms []Form
	if _, ok := b["hopLimit"]; ok {
		n := 64.0
		user := v6cGiven(b, "hopLimit") && !jsSame(b["hopLimit"], "default")
		if user {
			m, err := v6cWhole(b["hopLimit"], "hop limit", 1, 255)
			if err != nil {
				return nil, err
			}
			n = float64(m)
		}
		hopForms = []Form{
			{"hop limit with user-configured set", [][]SetVBAlias{{I(rl(3), v6cTruth(user)), G(std(10), int(n))}}},
			{"user-configured set, then the hop limit", [][]SetVBAlias{{I(rl(3), v6cTruth(user))}, {G(std(10), int(n))}}},
			{"hop limit alone", [][]SetVBAlias{{G(std(10), int(n))}}},
		}
		hn := n
		wants = append(wants, want{std(10), hn})
	}
	if len(steps) == 0 && hopForms == nil && interval == nil {
		return nil, Fail("Nothing to change was sent.")
	}
	readsBack := func() (bool, error) {
		for _, w := range wants {
			if !IntIs(r.Int(w.oid), w.v) {
				return false, nil
			}
		}
		return true, nil
	}
	var forms []Form
	if hopForms == nil {
		hopForms = []Form{{"", nil}}
	}
	for _, h := range hopForms {
		f := append(append([][]SetVBAlias{}, steps...), h.Steps...)
		name := "the settings"
		if h.Name != "" {
			name += ", then the " + h.Name
		}
		if interval != nil {
			f = append(f, interval)
			name += ", then the intervals together"
		}
		forms = append(forms, Form{name, f})
	}
	if len(interval) > 1 {
		f := append([][]SetVBAlias{}, steps...)
		f = append(f, hopForms[0].Steps...)
		for _, vb := range interval {
			f = append(f, []SetVBAlias{vb})
		}
		forms = append(forms, Form{"the settings, then the intervals one at a time", f})
	}
	t, err := r.TryForms(forms, readsBack, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"] = ifx
	return out, nil
}

// ---- IPv6 Prefixes

var v6cOnLinkCode = map[string]int{"onlink": 1, "no-onlink": 2, "offlink": 3}

// raPrefixKey is a prefix row's index: ifIndex, not default (2), the
// prefix and its length; or the interface's default row.
func raPrefixKey(b map[string]any) (string, []int, int, int, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return "", nil, 0, 0, err
	}
	if Truthy(b["isDefault"]) {
		return strconv.Itoa(ifx) + ".1.2.16." + joinInts(make([]int, 16), ".") + ".0", make([]int, 16), 0, ifx, nil
	}
	p, err := checkV6(b["prefix"], "prefix")
	if err != nil {
		return "", nil, 0, 0, err
	}
	l, err := checkV6Len(b["length"], "prefix")
	if err != nil {
		return "", nil, 0, 0, err
	}
	return strconv.Itoa(ifx) + ".2." + v6InetIdx(p) + "." + strconv.Itoa(l), p, l, ifx, nil
}

// raPrefixCols are the settings sent: advertise, status, autoconfig and
// the two lifetimes (V6Infinite for Infinite).
func raPrefixCols(b map[string]any, k string) ([]SetVBAlias, map[string]float64, error) {
	c := func(n int) string { return v6RaPrefix + "." + strconv.Itoa(n) + "." + k }
	var vbs []SetVBAlias
	want := map[string]float64{}
	add := func(vb SetVBAlias, v float64) { vbs = append(vbs, vb); want[vb.OID] = v }
	if v6cGiven(b, "advertise") {
		v := v6cTruth(Truthy(b["advertise"]))
		add(I(c(7), v), float64(v))
	}
	if v6cGiven(b, "status") {
		s := v6cOnLinkCode[strings.ToLower(jsOrEmpty(b["status"]))]
		if s == 0 {
			return nil, nil, Fail("The prefix status must be onlink, no-onlink or offlink.")
		}
		add(I(c(8), s), float64(s))
	}
	if v6cGiven(b, "autoconfig") {
		v := v6cTruth(Truthy(b["autoconfig"]))
		add(I(c(9), v), float64(v))
	}
	life := func(key string) (float64, bool, error) {
		if !v6cGiven(b, key) {
			return 0, false, nil
		}
		if jsSame(b[key], "infinite") || Number(b[key]) == V6Infinite {
			return V6Infinite, true, nil
		}
		n, err := v6cWhole(b[key], key+" lifetime", 1, 4294967294)
		return float64(n), true, err
	}
	valid, hasV, err := life("valid")
	if err != nil {
		return nil, nil, err
	}
	pref, hasP, err := life("preferred")
	if err != nil {
		return nil, nil, err
	}
	if hasV && hasP && pref > valid {
		return nil, nil, Fail("The preferred lifetime must be no longer than the valid lifetime.")
	}
	if hasP {
		add(SetVBAlias{OID: c(10), Type: 66, Value: int64(pref)}, pref)
	}
	if hasV {
		add(SetVBAlias{OID: c(11), Type: 66, Value: int64(valid)}, valid)
	}
	return vbs, want, nil
}

func (r *R) wantAll(want map[string]float64) func() (bool, error) {
	return func() (bool, error) {
		for o, v := range want {
			if !IntIs(r.Int(o), v) {
				return false, nil
			}
		}
		return true, nil
	}
}

// AddRaPrefix adds a prefix to an interface's router advertisements.
func (r *R) AddRaPrefix(b map[string]any) (M, error) {
	if Truthy(b["isDefault"]) {
		return nil, Fail("The default prefix row is always there; change it instead.")
	}
	k, p, l, ifx, err := raPrefixKey(b)
	if err != nil {
		return nil, err
	}
	if isLinkLocal(p) || isMulticast(p) {
		return nil, Fail("The prefix must be a global prefix, not link-local or multicast.")
	}
	cols, want, err := raPrefixCols(b, k)
	if err != nil {
		return nil, err
	}
	st := v6RaPrefix + ".12." + k
	want[st] = RowActive
	t, err := r.TryForms([]Form{
		{"createAndGo with the settings", [][]SetVBAlias{append([]SetVBAlias{I(st, RowCreateAndGo)}, cols...)}},
		{"createAndGo, then the settings", [][]SetVBAlias{{I(st, RowCreateAndGo)}, cols}},
	}, r.wantAll(want), r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["prefix"], out["length"] = ifx, v6Text(p), l
	return out, nil
}

// ChangeRaPrefix changes a prefix row's settings (the default row too).
func (r *R) ChangeRaPrefix(b map[string]any) (M, error) {
	k, _, _, _, err := raPrefixKey(b)
	if err != nil {
		return nil, err
	}
	if r.Int(v6RaPrefix+".12."+k) == nil {
		return nil, Fail("There is no such prefix on this interface.")
	}
	cols, want, err := raPrefixCols(b, k)
	if err != nil {
		return nil, err
	}
	if len(cols) == 0 {
		return nil, Fail("Nothing to change was sent.")
	}
	t, err := r.TryForms([]Form{{"the settings in one PDU", [][]SetVBAlias{cols}}}, r.wantAll(want), nil, false)
	if err != nil {
		return nil, err
	}
	return t.M(), nil
}

// DeleteRaPrefix removes a prefix (not the default row).
func (r *R) DeleteRaPrefix(b map[string]any) (M, error) {
	if Truthy(b["isDefault"]) {
		return nil, Fail("The default prefix row cannot be deleted.")
	}
	k, _, _, _, err := raPrefixKey(b)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(v6RaPrefix+".12."+k, RowDestroy)); err != nil {
		return nil, err
	}
	return M{"key": k}, nil
}

// ---- IPv6 Default Router List

// AddIpv6DefaultRouter is a static ::/0 route through the router: a
// link-local router needs its interface; a global one may leave it to the
// switch (Auto, 0).
func (r *R) AddIpv6DefaultRouter(b map[string]any) (M, error) {
	return r.AddIpv6Route("::", 0, b["address"], b["ifIndex"], b["metric"])
}

// ---- IPv6 Neighbors

// AddIpv6Neighbor adds a static neighbor: its address on the interface,
// and its MAC address.
func (r *R) AddIpv6Neighbor(b map[string]any) (M, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	a, err := checkV6(b["address"], "neighbor's address")
	if err != nil {
		return nil, err
	}
	if isMulticast(a) {
		return nil, Fail("The neighbor's address must be a unicast address.")
	}
	mac, err := secCheckMac(b["mac"])
	if err != nil {
		return nil, err
	}
	x := strconv.Itoa(ifx)
	k := x + "." + v6cAddrIdx(a, ifx)
	st := v6cNbr + ".8." + k
	cols := []SetVBAlias{OCT(v6cNbr+".4."+k, mac), I(v6cNbr+".6."+k, 4)}
	forms := []Form{{"createAndGo with the MAC address and type static", [][]SetVBAlias{append([]SetVBAlias{I(st, RowCreateAndGo)}, cols...)}}}
	if isLinkLocal(a) {
		k2 := x + "." + v6InetIdx(a)
		st2 := v6cNbr + ".8." + k2
		forms = append(forms, Form{"createAndGo as type ipv6, without the zone", [][]SetVBAlias{{I(st2, RowCreateAndGo), OCT(v6cNbr+".4."+k2, mac), I(v6cNbr+".6."+k2, 4)}}})
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		for _, row := range r.ipv6Neighbors(ifx) {
			if row["address"] == v6Text(a) && row["type"] == "static" {
				return true, nil
			}
		}
		return false, nil
	}, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["address"], out["mac"], out["key"] = ifx, v6Text(a), secMacOf(mac), k
	return out, nil
}

func (r *R) ipv6Neighbors(ifx int) []M {
	rows, _ := r.WalkColumns(v6cNbr, []int{6})
	var out []M
	for _, w := range rows {
		if At(w.Index, 0) != ifx || !isV6Type(At(w.Index, 1)) {
			continue
		}
		a, _ := v6InetAt(w.Index, 2)
		out = append(out, M{"address": v6cZoneless(a), "type": v6cWord(v6cNbrType, dnumA(w.Cols[6])), "key": w.Key})
	}
	return out
}

var v6cNbrKey = regexp.MustCompile(`^\d+\.(2\.16|4\.20)(\.\d+)+$`)

// DeleteIpv6Neighbor removes a static neighbor by its row key.
func (r *R) DeleteIpv6Neighbor(key any) (M, error) {
	k := v6IndexText(key)
	if !v6cNbrKey.MatchString(k) {
		return nil, Fail("key must be an IPv6 neighbor's index.")
	}
	if err := r.SetVarbinds(I(v6cNbr+".8."+k, RowDestroy)); err != nil {
		return nil, err
	}
	return M{"key": k}, nil
}

var v6cClearScope = map[string]int{"all": 1, "dynamic": 2, "static": 3}

// ClearIpv6Neighbors clears the neighbor table: static only, dynamic only
// or all (rlIpNetToPhysicalTableClearScope, every interface: index 0).
func (r *R) ClearIpv6Neighbors(scope any) (M, error) {
	sc := v6cClearScope[strings.ToLower(jsOrEmpty(scope))]
	if sc == 0 {
		return nil, Fail("The scope must be static, dynamic or all.")
	}
	if err := r.SetVarbinds(I(v6cNbrClear+".2.0", sc)); err != nil {
		return nil, err
	}
	return M{"scope": scope}, nil
}

// ---- IPv6 Prefix List

func v6cListName(v any, what string) (string, error) {
	n := strings.TrimSpace(jsOrEmpty(v))
	if n == "" || len(n) > 32 || strings.ContainsAny(n, " \t") {
		return "", Fail("The " + what + " name must be 1 to 32 characters, without spaces.")
	}
	return n, nil
}

func prefListKey(name string, seq int) string {
	return "2." + NameIndex(name) + "." + strconv.Itoa(seq)
}

// nextPrefListSeq is the switch's next free sequence number for the list
// (rlIpPrefListInfoNextFreeIndex: 14 after entries 5 and 9 on .253), or,
// when it gives none, 5 past the list's highest (5 for a new list).
func (r *R) nextPrefListSeq(name string) int {
	if p := r.Int(v6cPrefInfo + ".5.2." + NameIndex(name)); p != nil && *p > 0 {
		return int(*p)
	}
	top := 0
	rows, _ := r.WalkColumns(v6cPrefList, []int{13})
	for _, w := range rows {
		if n, next := v6cNameAt(w.Index, 1); At(w.Index, 0) == 2 && n == name && next >= 0 && next < len(w.Index) {
			top = max(top, w.Index[next])
		}
	}
	return top + 5
}

// SetPrefixListRule adds a rule to an IPv6 prefix list (or changes one, by
// its sequence number): permit or deny a prefix, with an optional range of
// lengths (ge, le). A seq of 0 or none takes the next free number.
func (r *R) SetPrefixListRule(b map[string]any, change bool) (M, error) {
	name, err := v6cListName(b["name"], "list")
	if err != nil {
		return nil, err
	}
	seq := 0
	if v6cGiven(b, "seq") && Number(b["seq"]) != 0 {
		if seq, err = v6cWhole(b["seq"], "sequence number", 1, 4294967294); err != nil {
			return nil, err
		}
	} else if change {
		return nil, Fail("Name the rule's sequence number.")
	} else {
		seq = r.nextPrefListSeq(name)
	}
	action := 0
	switch strings.ToLower(jsOrEmpty(b["action"])) {
	case "permit":
		action = 2
	case "deny":
		action = 1
	default:
		return nil, Fail("The rule type must be permit or deny.")
	}
	p, err := checkV6(b["prefix"], "prefix")
	if err != nil {
		return nil, err
	}
	l, err := checkV6Len(b["length"], "IPv6")
	if err != nil {
		return nil, err
	}
	ge, le := 0, 0
	if v6cGiven(b, "ge") {
		if ge, err = v6cWhole(b["ge"], "greater than length (0 for no limit)", 0, 128); err != nil {
			return nil, err
		}
	}
	if v6cGiven(b, "le") {
		if le, err = v6cWhole(b["le"], "lower than length (0 for no limit)", 0, 128); err != nil {
			return nil, err
		}
	}
	if (ge > 0 && ge <= l) || (le > 0 && le < l) || (ge > 0 && le > 0 && ge > le) {
		return nil, Fail("The lengths must hold prefix length < greater than <= lower than.")
	}
	k := prefListKey(name, seq)
	c := func(n int) string { return v6cPrefList + "." + strconv.Itoa(n) + "." + k }
	st := c(13)
	exists := r.Int(st) != nil
	if change && !exists {
		return nil, Fail("There is no rule " + strconv.Itoa(seq) + " in " + name + ".")
	}
	if !change && exists {
		return nil, Fail("Rule " + strconv.Itoa(seq) + " is already in " + name + ".")
	}
	cols := []SetVBAlias{I(c(4), 1), I(c(5), 2), OCT(c(6), intsToBytes(p)), I(c(7), l), I(c(8), action), I(c(9), ge), I(c(10), le)}
	want := map[string]float64{c(7): float64(l), c(8): float64(action), c(9): float64(ge), c(10): float64(le)}
	var forms []Form
	if change {
		forms = []Form{{"the rule's columns", [][]SetVBAlias{cols[2:]}}, {"destroy and createAndGo again", [][]SetVBAlias{{I(st, RowDestroy)}, append([]SetVBAlias{I(st, RowCreateAndGo)}, cols...)}}}
	} else {
		forms = []Form{{"createAndGo with the rule", [][]SetVBAlias{append([]SetVBAlias{I(st, RowCreateAndGo)}, cols...)}}}
	}
	var undo func()
	if !change {
		undo = r.UndoPDU(I(st, RowDestroy))
	}
	t, err := r.TryForms(forms, r.wantAll(want), undo, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["seq"] = name, seq
	return out, nil
}

// SetPrefixListDescription sets (or, with "", removes) a list's
// description: an entry of type description (2) at its own sequence number.
func (r *R) SetPrefixListDescription(b map[string]any) (M, error) {
	name, err := v6cListName(b["name"], "list")
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(jsOrEmpty(b["description"]))
	if len(text) > 80 {
		return nil, Fail("The description must be at most 80 characters.")
	}
	// The existing description entry, if any.
	seq := 0
	rows, _ := r.WalkColumns(v6cPrefList, []int{4})
	for _, w := range rows {
		if At(w.Index, 0) != 2 {
			continue
		}
		n, next := v6cNameAt(w.Index, 1)
		if n == name && next >= 0 && next < len(w.Index) && dnumIs(w.Cols[4], 2) {
			seq = w.Index[next]
		}
	}
	if text == "" {
		if seq == 0 {
			return M{"name": name}, nil
		}
		if err := r.SetVarbinds(I(v6cPrefList+".13."+prefListKey(name, seq), RowDestroy)); err != nil {
			return nil, err
		}
		return M{"name": name}, nil
	}
	if seq > 0 {
		o := v6cPrefList + ".11." + prefListKey(name, seq)
		t, err := r.TryForms([]Form{{"the description", [][]SetVBAlias{{OCT(o, text)}}}}, func() (bool, error) { return string(r.GetBytes(o)) == text, nil }, nil, false)
		if err != nil {
			return nil, err
		}
		return t.M(), nil
	}
	seq = r.nextPrefListSeq(name)
	k := prefListKey(name, seq)
	st := v6cPrefList + ".13." + k
	t, err := r.TryForms([]Form{{"createAndGo as a description", [][]SetVBAlias{{I(st, RowCreateAndGo), I(v6cPrefList+".4."+k, 2), OCT(v6cPrefList+".11."+k, text)}}}},
		func() (bool, error) { return r.RowStatusIs(st, RowActive), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["seq"] = name, seq
	return out, nil
}

// DeletePrefixListEntries removes one entry (seq given) or the whole list.
func (r *R) DeletePrefixListEntries(b map[string]any) (M, error) {
	name, err := v6cListName(b["name"], "list")
	if err != nil {
		return nil, err
	}
	var keys []string
	if v6cGiven(b, "seq") {
		seq, err := v6cWhole(b["seq"], "sequence number", 1, 4294967294)
		if err != nil {
			return nil, err
		}
		keys = []string{prefListKey(name, seq)}
	} else {
		rows, _ := r.WalkColumns(v6cPrefList, []int{13})
		for _, w := range rows {
			if n, next := v6cNameAt(w.Index, 1); At(w.Index, 0) == 2 && n == name && next >= 0 {
				keys = append(keys, w.Key)
			}
		}
	}
	if len(keys) == 0 {
		return nil, Fail("There is no prefix list " + name + ".")
	}
	for _, k := range keys {
		if err := r.SetVarbinds(I(v6cPrefList+".13."+k, RowDestroy)); err != nil {
			return nil, err
		}
	}
	return M{"name": name, "removed": len(keys)}, nil
}

// ---- IPv6 Access List

// AddIpv6AccessRule adds a rule to an IPv6 access list: permit or deny a
// source (Any, or a prefix), at the switch's next free ACE index.
func (r *R) AddIpv6AccessRule(b map[string]any) (M, error) {
	name, err := v6cListName(b["name"], "access list")
	if err != nil {
		return nil, err
	}
	action := 0
	switch strings.ToLower(jsOrEmpty(b["action"])) {
	case "permit":
		action = 2
	case "deny":
		action = 1
	default:
		return nil, Fail("The action must be permit or deny.")
	}
	free := r.Int(v6cStdFree)
	if free == nil || *free < 1 {
		return nil, Fail("The switch gave no free rule index.")
	}
	k := NameIndex(name) + "." + strconv.Itoa(int(*free))
	c := func(n int) string { return v6cStdAcl + "." + strconv.Itoa(n) + "." + k }
	st := c(12)
	var forms []Form
	if Truthy(b["any"]) {
		// .253 takes Any as the prefix ::/0. Class any (3) was refused alone
		// ("Incompatible combination of class type and inet address type")
		// and with the IPv6 type ("out of range or of unsupported IP address
		// type"); they stay as fallbacks.
		forms = []Form{
			{"createAndGo with the prefix ::/0", [][]SetVBAlias{{I(st, RowCreateAndGo), I(c(3), 4), I(c(4), 2), OCT(c(5), make([]byte, 16)), G(c(6), 0), I(c(7), 3), I(c(11), action)}}},
			{"createAndGo with class any and type IPv6", [][]SetVBAlias{{I(st, RowCreateAndGo), I(c(3), 3), I(c(4), 2), I(c(7), 3), I(c(11), action)}}},
			{"createAndGo with class any alone", [][]SetVBAlias{{I(st, RowCreateAndGo), I(c(3), 3), I(c(7), 3), I(c(11), action)}}},
		}
	} else {
		p, err := checkV6(b["prefix"], "source")
		if err != nil {
			return nil, err
		}
		l, err := v6cWhole(b["length"], "prefix length", 1, 128)
		if err != nil {
			return nil, err
		}
		forms = []Form{{"createAndGo with the rule", [][]SetVBAlias{{I(st, RowCreateAndGo), I(c(3), 4), I(c(4), 2), OCT(c(5), intsToBytes(p)), G(c(6), l), I(c(7), 3), I(c(11), action)}}}}
	}
	t, err := r.TryForms(forms,
		func() (bool, error) { return r.RowStatusIs(st, RowActive), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["ace"] = name, int(*free)
	return out, nil
}

// DeleteIpv6AccessRules removes one rule (ace given) or the whole list.
func (r *R) DeleteIpv6AccessRules(b map[string]any) (M, error) {
	name, err := v6cListName(b["name"], "access list")
	if err != nil {
		return nil, err
	}
	var keys []string
	if v6cGiven(b, "ace") {
		ace, err := v6cWhole(b["ace"], "rule index", 1, 2147483647)
		if err != nil {
			return nil, err
		}
		keys = []string{NameIndex(name) + "." + strconv.Itoa(ace)}
	} else {
		rows, _ := r.WalkColumns(v6cStdAcl, []int{12})
		for _, w := range rows {
			if n, next := v6cNameAt(w.Index, 0); n == name && next >= 0 {
				keys = append(keys, w.Key)
			}
		}
	}
	if len(keys) == 0 {
		return nil, Fail("There is no access list " + name + ".")
	}
	for _, k := range keys {
		if err := r.SetVarbinds(I(v6cStdAcl+".12."+k, RowDestroy)); err != nil {
			return nil, err
		}
	}
	return M{"name": name, "removed": len(keys)}, nil
}

// ---- DHCPv6 Relay

// relayDest is a destination's index part: the address (type ipv6, 16
// bytes), then the output interface, which a link-local or multicast
// server needs (0 for a global one).
func relayDest(b map[string]any) (string, []int, int, error) {
	a, err := checkV6(b["address"], "DHCPv6 server")
	if err != nil {
		return "", nil, 0, err
	}
	out := 0
	if isLinkLocal(a) || isMulticast(a) {
		if out, err = CheckIfIndex(b["outIfIndex"], false); err != nil {
			return "", nil, 0, Fail("A link-local or multicast server needs the interface it is reached through.")
		}
	}
	return v6InetIdx(a) + "." + strconv.Itoa(out), a, out, nil
}

// AddRelayGlobal adds a global DHCPv6 relay destination.
func (r *R) AddRelayGlobal(b map[string]any) (M, error) {
	k, a, out, err := relayDest(b)
	if err != nil {
		return nil, err
	}
	st := v6cRelayGlob + ".4." + k
	t, err := r.TryForms([]Form{{"createAndGo", [][]SetVBAlias{{I(st, RowCreateAndGo)}}}},
		func() (bool, error) { return r.v6cRelayRowThere(v6cRelayGlob, 4, k), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	res := t.M()
	res["address"], res["outIfIndex"], res["key"] = v6Text(a), out, k
	return res, nil
}

var v6cRelayKey = regexp.MustCompile(`^2\.16(\.\d+){17}$`)
var v6cRelayIfKey = regexp.MustCompile(`^\d+\.2\.16(\.\d+){17}$`)

// v6cRelayRowThere: a DHCPv6 relay row the switch has taken. On .253 these
// rows did not read back active by a GET of their status after the
// createAndGo, so a walk of the status column also counts, with any status
// but notInService, notReady or destroy.
func (r *R) v6cRelayRowThere(table string, col int, key string) bool {
	if v := r.Int(table + "." + strconv.Itoa(col) + "." + key); v != nil && *v != 2 && *v != 3 && *v != 6 {
		return true
	}
	rows, _ := r.WalkColumns(table, []int{col})
	for _, w := range rows {
		if w.Key == key {
			v := dnumA(w.Cols[col])
			return v != 2 && v != 3 && v != 6
		}
	}
	return false
}

// DeleteRelayGlobal removes a global destination by its key.
func (r *R) DeleteRelayGlobal(key any) (M, error) {
	k := v6IndexText(key)
	if !v6cRelayKey.MatchString(k) {
		return nil, Fail("key must be a DHCPv6 relay destination's index.")
	}
	if err := r.SetVarbinds(I(v6cRelayGlob+".4."+k, RowDestroy)); err != nil {
		return nil, err
	}
	return M{"key": k}, nil
}

// AddRelayInterface turns the DHCPv6 relay on for an interface, and adds
// its own destination unless it uses the global destinations only.
func (r *R) AddRelayInterface(b map[string]any) (M, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	x := strconv.Itoa(ifx)
	listSt := v6cRelayIf + ".2." + x
	var made []SetVBAlias
	if r.Int(listSt) == nil {
		t, err := r.TryForms([]Form{{"the interface createAndGo", [][]SetVBAlias{{I(listSt, RowCreateAndGo)}}}},
			func() (bool, error) { return r.v6cRelayRowThere(v6cRelayIf, 2, x), nil }, r.UndoPDU(I(listSt, RowDestroy)), false)
		if err != nil {
			return nil, err
		}
		_ = t
		made = append(made, I(listSt, RowDestroy))
	}
	out := M{"ifIndex": ifx}
	if Truthy(b["globalOnly"]) {
		out["via"] = "the interface createAndGo"
		return out, nil
	}
	k, a, o, err := relayDest(b)
	if err != nil {
		if len(made) > 0 {
			_ = r.SetVarbinds(made...)
		}
		return nil, err
	}
	st := v6cRelayIfDst + ".5." + x + "." + k
	t, err := r.TryForms([]Form{{"the destination createAndGo", [][]SetVBAlias{{I(st, RowCreateAndGo)}}}},
		func() (bool, error) { return r.v6cRelayRowThere(v6cRelayIfDst, 5, x+"."+k), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		if len(made) > 0 {
			_ = r.SetVarbinds(made...)
		}
		return nil, err
	}
	res := t.M()
	res["ifIndex"], res["address"], res["outIfIndex"], res["key"] = ifx, v6Text(a), o, x+"."+k
	return res, nil
}

// DeleteRelayInterface removes one of an interface's destinations (key
// given), or the relay from the interface with all its destinations.
func (r *R) DeleteRelayInterface(b map[string]any) (M, error) {
	if v6cGiven(b, "key") {
		k := v6IndexText(b["key"])
		if !v6cRelayIfKey.MatchString(k) {
			return nil, Fail("key must be a DHCPv6 relay interface destination's index.")
		}
		if err := r.SetVarbinds(I(v6cRelayIfDst+".5."+k, RowDestroy)); err != nil {
			return nil, err
		}
		return M{"key": k}, nil
	}
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	rows, _ := r.WalkColumns(v6cRelayIfDst, []int{5})
	for _, w := range rows {
		if At(w.Index, 0) == ifx {
			if err := r.SetVarbinds(I(v6cRelayIfDst+".5."+w.Key, RowDestroy)); err != nil {
				return nil, err
			}
		}
	}
	if st := v6cRelayIf + ".2." + strconv.Itoa(ifx); r.Int(st) != nil {
		if err := r.SetVarbinds(I(st, RowDestroy)); err != nil {
			return nil, err
		}
	}
	return M{"ifIndex": ifx}, nil
}
