package reads

import (
	"strconv"
	"strings"
)

// The multicast router pages' writes (multicast_router.go): an interface's
// IGMP or MLD settings, the proxy on or off, and proxy downstream rows.
// Each is read back before it counts.

// mcFamilyOf is a body's family: igmp (1) or mld (2).
func mcFamilyOf(b map[string]any) (int, string, error) {
	switch f := strings.ToLower(jsOrEmpty(b["family"])); f {
	case "igmp":
		return 1, f, nil
	case "mld":
		return 2, f, nil
	}
	return 0, "", Fail("The protocol must be igmp or mld.")
}

func (r *R) mcRowActive(key string) bool {
	return r.RowStatusIs(mcRouterTable+"."+strconv.Itoa(mcColStatus)+"."+key, RowActive)
}

// mcRange checks a whole number in lo..hi.
func mcRange(v any, what string, lo, hi int) (int, error) {
	n := Number(v)
	if !isWhole(n) || n < float64(lo) || n > float64(hi) {
		return 0, Fail(what + " must be a whole number from " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi) + ".")
	}
	return int(n), nil
}

// SetMcInterface sets an interface's IGMP or MLD router settings (any of
// version, robustness, queryInterval in seconds, maxResponse in seconds,
// lastMemberInterval in milliseconds, ttlThreshold in hops), making the
// interface's row first when the switch has none (it then holds the
// defaults). The TTL threshold is another table's and needs no such row.
func (r *R) SetMcInterface(b map[string]any) (M, error) {
	fam, fname, err := mcFamilyOf(b)
	if err != nil {
		return nil, err
	}
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	key := mcRouterKey(ifx, fam)
	col := func(c int) string { return mcRouterTable + "." + strconv.Itoa(c) + "." + key }
	type want struct {
		c int
		v int
	}
	var ws []want
	if v, ok := b["version"]; ok && v != nil {
		hi := 3
		if fam == 2 {
			hi = 2
		}
		n, err := mcRange(v, "The version", 1, hi)
		if err != nil {
			return nil, err
		}
		if fam == 2 {
			n++ // RFC 5519: MLDv1 is 2, MLDv2 3
		}
		ws = append(ws, want{mcColVersion, n})
	}
	// Each setting in the page's unit, and the switch's: seconds stay
	// seconds, max response goes to tenths, last member (ms, multiples of
	// 100) goes to tenths too.
	for _, f := range []struct {
		k, what   string
		c, lo, hi int
		unit      func(int) (int, error)
	}{
		{"robustness", "The query robustness", mcColRobust, 1, 7, nil},
		{"queryInterval", "The query interval", mcColQuery, 30, 18000, nil},
		{"maxResponse", "The query max response interval", mcColMaxResp, 5, 20, func(n int) (int, error) { return n * 10, nil }},
		{"lastMemberInterval", "The last member query interval", mcColLastMbr, 100, 25500, func(n int) (int, error) {
			if n%100 != 0 {
				return 0, Fail("The last member query interval must be a multiple of 100 ms.")
			}
			return n / 100, nil
		}},
	} {
		v, ok := b[f.k]
		if !ok || v == nil {
			continue
		}
		n, err := mcRange(v, f.what, f.lo, f.hi)
		if err == nil && f.unit != nil {
			n, err = f.unit(n)
		}
		if err != nil {
			return nil, err
		}
		ws = append(ws, want{f.c, n})
	}
	ttl := -1
	if v, ok := b["ttlThreshold"]; ok && v != nil {
		if ttl, err = mcRange(v, "The multicast TTL threshold", 0, mcMaxTTL); err != nil {
			return nil, err
		}
	}
	if len(ws) == 0 && ttl < 0 {
		return nil, Fail("Name a setting to change.")
	}
	if len(ws) == 0 {
		t, err := r.setMcTTL(fam, ifx, ttl)
		if err != nil {
			return nil, err
		}
		out := t.M()
		out["family"], out["ifIndex"], out["made"] = fname, ifx, false
		return out, nil
	}
	made := false
	if !r.mcRowActive(key) {
		if _, err := r.TryForms([]Form{{"createAndGo", [][]SetVBAlias{{I(col(mcColStatus), RowCreateAndGo)}}}}, func() (bool, error) {
			return r.mcRowActive(key), nil
		}, nil, false); err != nil {
			return nil, Fail("The switch would not make the interface's " + strings.ToUpper(fname) + " row: " + err.Error())
		}
		made = true
	}
	var one []SetVBAlias
	var each [][]SetVBAlias
	for _, w := range ws {
		vb := G(col(w.c), w.v)
		one = append(one, vb)
		each = append(each, []SetVBAlias{vb})
	}
	forms := []Form{{"one PDU", [][]SetVBAlias{one}}}
	if len(ws) > 1 {
		forms = append(forms, Form{"a column at a time", each})
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		for _, w := range ws {
			if !IntIs(r.Int(col(w.c)), float64(w.v)) {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		if made {
			_ = r.SetVarbinds(I(col(mcColStatus), RowDestroy))
		}
		return nil, err
	}
	if ttl >= 0 {
		if _, err := r.setMcTTL(fam, ifx, ttl); err != nil {
			return nil, Fail("The switch took the other settings, but not the multicast TTL threshold: " + err.Error())
		}
	}
	out := t.M()
	out["family"], out["ifIndex"], out["made"] = fname, ifx, made
	return out, nil
}

// SetMcProxyRouting turns IGMP (or MLD) proxy multicast routing on or off.
func (r *R) SetMcProxyRouting(b map[string]any) (M, error) {
	fam, fname, err := mcFamilyOf(b)
	if err != nil {
		return nil, err
	}
	if b["enabled"] == nil {
		return nil, Fail("Say whether multicast routing is on.")
	}
	oid := mcIpm4OID
	if fam == 2 {
		oid = mcIpm6OID
	}
	want := 1
	if Truthy(b["enabled"]) {
		want = mcProxyMode
	}
	t, err := r.TryForms([]Form{{"multicast routing", [][]SetVBAlias{{I(oid, want)}}}}, func() (bool, error) {
		return IntIs(r.Int(oid), float64(want)), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["family"], out["enabled"] = fname, want == mcProxyMode
	return out, nil
}

// AddMcProxy makes downstream a proxy downstream interface of upstream,
// with its downstream protection (global, enabled or disabled).
func (r *R) AddMcProxy(b map[string]any) (M, error) {
	fam, fname, err := mcFamilyOf(b)
	if err != nil {
		return nil, err
	}
	up, err := CheckIfIndex(b["upstream"], false)
	if err != nil {
		return nil, Fail("The upstream interface must be an interface number.")
	}
	down, err := CheckIfIndex(b["downstream"], false)
	if err != nil {
		return nil, Fail("The downstream interface must be an interface number.")
	}
	if up == down {
		return nil, Fail("The upstream and downstream interfaces must differ.")
	}
	pname := strings.ToLower(jsOrEmpty(b["protection"]))
	if pname == "" {
		pname = "global"
	}
	prot, ok := McProtection[pname]
	if !ok {
		return nil, Fail("The downstream protection must be global, enabled or disabled.")
	}
	key := mcRouterKey(down, fam)
	status := mcRouterTable + "." + strconv.Itoa(mcColStatus) + "." + key
	proxy := mcRouterTable + "." + strconv.Itoa(mcColProxy) + "." + key
	ext := mcRouterExt + "." + strconv.Itoa(mcExtProtected) + "." + key
	had := r.mcRowActive(key)
	if had {
		if p := r.Int(proxy); p != nil && *p > 0 {
			return nil, Fail("That downstream interface already has an upstream interface.")
		}
	}
	var forms []Form
	if had {
		forms = []Form{{"the upstream interface", [][]SetVBAlias{{I(proxy, up)}}}}
	} else {
		forms = []Form{{"createAndGo with the upstream interface", [][]SetVBAlias{{I(proxy, up), I(status, RowCreateAndGo)}}},
			{"createAndGo, then the upstream interface", [][]SetVBAlias{{I(status, RowCreateAndGo)}, {I(proxy, up)}}}}
	}
	undo := func() {
		if had {
			_ = r.SetVarbinds(I(proxy, 0))
		} else {
			_ = r.SetVarbinds(I(status, RowDestroy))
		}
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		return r.mcRowActive(key) && IntIs(r.Int(proxy), float64(up)), nil
	}, undo, false)
	if err != nil {
		return nil, err
	}
	if prot != -1 {
		if _, err := r.TryForms([]Form{{"downstream protection", [][]SetVBAlias{{I(ext, prot)}}}}, func() (bool, error) {
			return IntIs(r.Int(ext), float64(prot)), nil
		}, nil, false); err != nil {
			undo()
			return nil, Fail("Downstream protection: " + err.Error())
		}
	}
	out := t.M()
	out["family"], out["upstream"], out["downstream"], out["protection"] = fname, up, down, pname
	return out, nil
}

// DeleteMcProxy takes a downstream interface out of the proxy: its
// upstream interface is cleared, its other settings stay.
func (r *R) DeleteMcProxy(b map[string]any) (M, error) {
	fam, fname, err := mcFamilyOf(b)
	if err != nil {
		return nil, err
	}
	down, err := CheckIfIndex(b["downstream"], false)
	if err != nil {
		return nil, Fail("The downstream interface must be an interface number.")
	}
	key := mcRouterKey(down, fam)
	proxy := mcRouterTable + "." + strconv.Itoa(mcColProxy) + "." + key
	if p := r.Int(proxy); p == nil || *p == 0 {
		return M{"deleted": true, "via": "not there", "refused": L{}}, nil
	}
	ext := mcRouterExt + "." + strconv.Itoa(mcExtProtected) + "." + key
	t, err := r.TryForms([]Form{{"upstream interface cleared", [][]SetVBAlias{{I(proxy, 0)}}}}, func() (bool, error) {
		return IntIs(r.Int(proxy), 0), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	if p := r.Int(ext); p != nil && *p != -1 {
		_ = r.SetVarbinds(I(ext, -1)) // back to the global setting, as the switch did after the upstream went
	}
	out := t.M()
	out["family"], out["downstream"], out["deleted"] = fname, down, true
	return out, nil
}
