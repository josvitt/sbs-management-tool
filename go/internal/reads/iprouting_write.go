package reads

import (
	"net"
	"strconv"
	"strings"
)

// The IPv4 routing pages' writes (iprouting.go). Every write is read back
// before it counts; a row made in more than one step is removed again when
// a later step fails.

// ---- checks ----

// checkIPv4 is a dotted IPv4 address as its four bytes.
func checkIPv4(v any, what string) ([]byte, error) {
	ip := net.ParseIP(strings.TrimSpace(jsOrEmpty(v))).To4()
	if ip == nil || !isIPv4(strings.TrimSpace(jsOrEmpty(v))) {
		return nil, Fail(what + " must be an IPv4 address, like 192.168.1.1.")
	}
	return []byte(ip), nil
}

// checkRange is a whole number from lo to hi.
func checkRange(v any, lo, hi int, what string) (int, error) {
	n := Number(v)
	if v == nil || !isWhole(n) || n < float64(lo) || n > float64(hi) {
		return 0, Fail(what + " must be a whole number from " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi) + ".")
	}
	return int(n), nil
}

// checkListName is an access list or route map name: 1 to 32 printable
// characters without spaces.
func checkRouteName(v any, what string) (string, error) {
	s := strings.TrimSpace(jsOrEmpty(v))
	if s == "" || len(s) > 32 || strings.ContainsAny(s, " \t\"?") {
		return "", Fail(what + " must be 1 to 32 characters, with no spaces.")
	}
	for _, c := range s {
		if c < 0x21 || c > 0x7e {
			return "", Fail(what + " must be 1 to 32 characters, with no spaces.")
		}
	}
	return s, nil
}

// readOne is a fresh read of the routing data, for read-backs.
func (r *R) readOne() M {
	v, err := r.ReadIpRouting()
	if err != nil {
		return M{}
	}
	return v.(M)
}

// ---- RIPv2 Properties ----

// SetRipProperties sets RIP's global settings (RIPv2 Properties). Only the
// fields given change: state (enable, disable, shutdown), advertise,
// defaultRoute, defaultMetric (1 to 15), static and connected ({ on,
// metric }: default, transparent or 1 to 15).
func (r *R) SetRipProperties(b map[string]any) (M, error) {
	type step struct {
		name  string
		forms []Form
		undo  func()
		ok    func(M) bool
	}
	one := func(name string, ok func(M) bool, vbs ...SetVBAlias) step {
		return step{name, []Form{{name, [][]SetVBAlias{vbs}}}, nil, ok}
	}
	var steps []step
	rip := func(m M) M { x, _ := m["rip"].(M); return x }
	if v, ok := b["state"]; ok && v != nil {
		st := strings.ToLower(jsOrEmpty(v))
		code := 0
		for c, w := range RipStates {
			if w == st {
				code = c
			}
		}
		if code == 0 {
			return nil, Fail("The RIP state must be enable, disable or shutdown.")
		}
		steps = append(steps, one("RIP", func(m M) bool { return rip(m)["state"] == st }, I(ripEnable, code)))
	}
	if v, ok := b["advertise"]; ok && v != nil {
		on := Truthy(v)
		steps = append(steps, one("RIP advertisement", func(m M) bool { return rip(m)["advertise"] == on }, I(ripPassive, tv(!on))))
	}
	if v, ok := b["defaultRoute"]; ok && v != nil {
		on := Truthy(v)
		code, want := 1, "disabled"
		if on {
			code, want = 2, "enabled"
		}
		steps = append(steps, one("default route advertisement", func(m M) bool { return rip(m)["defaultRoute"] == want }, I(ripDefInf, code)))
	}
	if v, ok := b["defaultMetric"]; ok && v != nil {
		n, err := checkRange(v, 1, 15, "The default metric")
		if err != nil {
			return nil, err
		}
		steps = append(steps, one("default metric", func(m M) bool { return Number(rip(m)["defaultMetric"]) == float64(n) }, G(ripDefMet, n)))
	}
	for _, src := range ripSources {
		v, ok := b[src.key]
		if !ok || v == nil {
			continue
		}
		w, ok := v.(map[string]any)
		if !ok {
			return nil, Fail("Say whether to redistribute " + src.what + " (on) and with which metric.")
		}
		on, metric := Truthy(w["on"]), ""
		if on {
			var err error
			if metric, err = checkRedistMetric(w["metric"]); err != nil {
				return nil, err
			}
		}
		rows, err := r.readRedist()
		if err != nil {
			return nil, err
		}
		row, has := rows[src.proto]
		if !on && !has {
			continue
		}
		ix := row.key
		if !has {
			ix = "3." + strconv.Itoa(src.proto) + ".0.0.0.0"
		}
		st := step{name: "redistribution of " + src.what, ok: func(m M) bool {
			x, _ := rip(m)[src.key].(M)
			return x["on"] == on && (!on || x["metric"] == metric)
		}}
		status := redistTable + ".13." + ix
		set := []SetVBAlias{I(redistTable+".8."+ix, 1)}
		if metric != "transparent" {
			n, _ := strconv.Atoi(metric) // "default" is 0
			set = []SetVBAlias{I(redistTable+".8."+ix, 2), I(redistTable+".9."+ix, n)}
		}
		switch {
		case !on:
			st.forms = []Form{{"row destroyed", [][]SetVBAlias{{I(status, RowDestroy)}}}}
		case has:
			st.forms = []Form{{"metric on the row", [][]SetVBAlias{set}}}
		default:
			st.forms = []Form{{"createAndGo with its metric", [][]SetVBAlias{append(append([]SetVBAlias{}, set...), I(status, RowCreateAndGo))}},
				{"createAndGo, then its metric", [][]SetVBAlias{{I(status, RowCreateAndGo)}, set}}}
			st.undo = r.UndoPDU(I(status, RowDestroy))
		}
		steps = append(steps, st)
	}
	// Redistribution already as asked for has nothing to send.
	if len(steps) == 0 && (b["static"] != nil || b["connected"] != nil) {
		return M{"via": "unchanged", "refused": L{}, "rip": rip(r.readOne())}, nil
	}
	if len(steps) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	// RIP's own state goes last when it turns RIP off, and the default route
	// and default metric need RIP on: .253 refuses both while it is off, and
	// the metric while it is shut down too (15 and 21 Dec 2026).
	if b["state"] == nil && (b["defaultMetric"] != nil || b["defaultRoute"] != nil) {
		if st := rip(r.readOne())["state"]; st == "disable" || (st == "shutdown" && b["defaultMetric"] != nil) {
			return nil, Fail("Turn RIP on first: the switch takes this setting only while RIP is on.")
		}
	}
	if len(steps) > 1 && steps[0].name == "RIP" {
		if st := strings.ToLower(jsOrEmpty(b["state"])); st != "enable" {
			steps = append(steps[1:], steps[0])
		}
	}
	out := M{"refused": L{}}
	for _, s := range steps {
		s := s
		t, err := r.TryForms(s.forms, func() (bool, error) { return s.ok(r.readOne()), nil }, s.undo, false)
		if err != nil {
			return nil, Fail(s.name + ": " + err.Error())
		}
		out["via"] = t.Via
	}
	out["rip"] = rip(r.readOne())
	return out, nil
}

// checkRedistMetric is a redistribution's metric: default, transparent or a
// whole number from 1 to 15, as text.
func checkRedistMetric(v any) (string, error) {
	if v == nil {
		return "default", nil
	}
	if s := strings.ToLower(strings.TrimSpace(String(v))); s == "default" || s == "transparent" {
		return s, nil
	}
	n, err := checkRange(v, 1, 15, "The metric")
	return strconv.Itoa(n), err
}

// ---- RIPv2 Settings ----

// ripIf is the RIP interface row for ip, or nil.
func ripIf(m M, ip string) M {
	rip, _ := m["rip"].(M)
	for _, x := range asL(rip["interfaces"]) {
		if row := x.(M); row["ip"] == ip {
			return row
		}
	}
	return nil
}

func asL(v any) L { l, _ := v.(L); return l }

// AddRipInterface turns RIP on for the IP interface with address ip (the
// command line's "network ip"), then sets the rest as SetRipInterface does.
func (r *R) AddRipInterface(b map[string]any) (M, error) {
	ipb, err := checkIPv4(b["ip"], "The IP address")
	if err != nil {
		return nil, err
	}
	ip := net.IP(ipb).String()
	if ripIf(r.readOne(), ip) != nil {
		return nil, Fail("RIP is already on for " + ip + ".")
	}
	col := func(c int) string { return rip2Conf + "." + strconv.Itoa(c) + "." + ip }
	t, err := r.TryForms([]Form{
		{"createAndGo", [][]SetVBAlias{{I(col(8), RowCreateAndGo)}}},
		{"createAndGo with RIPv2 send and receive", [][]SetVBAlias{{I(col(5), 4), I(col(6), 2), I(col(8), RowCreateAndGo)}}},
		{"createAndWait, then active", [][]SetVBAlias{{I(col(8), RowCreateAndWait)}, {I(col(8), RowActive)}}},
	}, func() (bool, error) { return ripIf(r.readOne(), ip) != nil, nil }, func() { _ = r.SetVarbinds(I(col(8), RowDestroy)) }, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ip"] = ip
	rest := map[string]any{}
	for k, v := range b {
		if k != "ip" && v != nil {
			rest[k] = v
		}
	}
	if len(rest) > 0 {
		rest["ip"] = ip
		if _, err := r.SetRipInterface(rest); err != nil {
			_ = r.SetVarbinds(I(col(8), RowDestroy))
			return nil, err
		}
	}
	return out, nil
}

// SetRipInterface changes a RIP interface's settings (RIPv2 Settings, Edit).
// Only the fields given change: shutdown, passive, offset (1 to 15),
// defaultRoute ({ state: global, disabled, enabled, passive-only; metric 0
// to 15 }), auth ({ mode: none, text, md5; keyChain for md5; key for
// text }), in and out ({ list: a standard access list's name, or "" for
// none }).
func (r *R) SetRipInterface(b map[string]any) (M, error) {
	ipb, err := checkIPv4(b["ip"], "The IP address")
	if err != nil {
		return nil, err
	}
	ip := net.IP(ipb).String()
	if ripIf(r.readOne(), ip) == nil {
		return nil, Fail("RIP is not on for " + ip + ".")
	}
	conf := func(c int) string { return rip2Conf + "." + strconv.Itoa(c) + "." + ip }
	ext := func(c int) string { return rsRip2Conf + "." + strconv.Itoa(c) + "." + ip }
	type step struct {
		name string
		vbs  []SetVBAlias
		ok   func(M) bool
	}
	var steps []step
	if v, ok := b["shutdown"]; ok && v != nil {
		on := Truthy(v)
		code := 1
		if on {
			code = 2
		}
		steps = append(steps, step{"shutdown", []SetVBAlias{I(ext(4), code)}, func(m M) bool { return m["shutdown"] == on }})
	}
	if v, ok := b["passive"]; ok && v != nil {
		on := Truthy(v)
		code := 4
		if on {
			code = 1
		}
		steps = append(steps, step{"passive", []SetVBAlias{I(conf(5), code)}, func(m M) bool { return m["passive"] == on }})
	}
	if v, ok := b["offset"]; ok && v != nil {
		n, err := checkRange(v, 1, 15, "The offset")
		if err != nil {
			return nil, err
		}
		steps = append(steps, step{"offset", []SetVBAlias{I(ext(2), n)}, func(m M) bool { return Number(m["offset"]) == float64(n) }})
	}
	if x, ok := b["defaultRoute"].(map[string]any); ok {
		st := strings.ToLower(jsOrEmpty(x["state"]))
		code := 0
		for c, w := range ripIfDefInf {
			if w == st {
				code = c
			}
		}
		if code == 0 {
			return nil, Fail("The default route advertisement must be global, disabled, enabled or passive-only.")
		}
		vbs := []SetVBAlias{I(ext(9), code)}
		metric := -1
		if (code == 3 || code == 4) && x["metric"] != nil {
			if metric, err = checkRange(x["metric"], 1, 15, "The default route metric"); err != nil {
				return nil, err
			}
			vbs = append(vbs, I(conf(7), metric))
		}
		steps = append(steps, step{"default route advertisement", vbs, func(m M) bool {
			d, _ := m["defaultRoute"].(M)
			return d != nil && d["state"] == st && (metric < 0 || Number(d["metric"]) == float64(metric))
		}})
	}
	if x, ok := b["auth"].(map[string]any); ok {
		mode := strings.ToLower(jsOrEmpty(x["mode"]))
		var vbs []SetVBAlias
		chain := ""
		switch mode {
		case "none":
			vbs = []SetVBAlias{I(conf(3), 1)}
		case "text":
			key, err := secretText(x["key"], "A text password", 16)
			if err != nil {
				return nil, err
			}
			if key == "" {
				return nil, Fail("A text password must be 1 to 16 characters.")
			}
			vbs = []SetVBAlias{I(conf(3), 2), OCT(conf(4), key)}
		case "md5":
			if chain, err = checkRouteName(x["keyChain"], "The key chain"); err != nil {
				return nil, err
			}
			vbs = []SetVBAlias{I(conf(3), 3), OCT(ext(3), chain)}
		default:
			return nil, Fail("The authentication must be none, text or md5.")
		}
		steps = append(steps, step{"authentication", vbs, func(m M) bool {
			a, _ := m["auth"].(M)
			return a != nil && a["mode"] == mode && (mode != "md5" || a["keyChain"] == chain)
		}})
	}
	for _, dir := range []struct {
		key        string
		typ, named int
	}{{"in", 5, 7}, {"out", 6, 8}} {
		x, ok := b[dir.key].(map[string]any)
		if !ok {
			continue
		}
		key := dir.key
		list := strings.TrimSpace(jsOrEmpty(x["list"]))
		var vbs []SetVBAlias
		if list == "" {
			vbs = []SetVBAlias{I(ext(dir.typ), 1)}
		} else {
			if list, err = checkRouteName(list, "The access list"); err != nil {
				return nil, err
			}
			vbs = []SetVBAlias{I(ext(dir.typ), 2), OCT(ext(dir.named), list)}
		}
		steps = append(steps, step{"distribute-list " + key, vbs, func(m M) bool {
			f, _ := m[key].(M)
			if list == "" {
				return f != nil && f["type"] == "none"
			}
			return f != nil && f["type"] == "access-list" && f["list"] == list
		}})
	}
	if len(steps) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	out := M{"ip": ip, "refused": L{}}
	for _, s := range steps {
		s := s
		t, err := r.TryForms([]Form{{s.name, [][]SetVBAlias{s.vbs}}}, func() (bool, error) {
			row := ripIf(r.readOne(), ip)
			return row != nil && s.ok(row), nil
		}, nil, false)
		if err != nil {
			return nil, Fail(s.name + ": " + err.Error())
		}
		out["via"] = t.Via
	}
	return out, nil
}

// DeleteRipInterface turns RIP off for the IP interface with address ip.
func (r *R) DeleteRipInterface(v any) (M, error) {
	ipb, err := checkIPv4(v, "The IP address")
	if err != nil {
		return nil, err
	}
	ip := net.IP(ipb).String()
	if ripIf(r.readOne(), ip) == nil {
		return M{"ip": ip, "deleted": true, "via": "not there", "refused": L{}}, nil
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(rip2Conf+".8."+ip, RowDestroy)}}}}, func() (bool, error) {
		return ripIf(r.readOne(), ip) == nil, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ip"], out["deleted"] = ip, true
	return out, nil
}

// ClearRipStatistics clears every RIP interface's counters.
func (r *R) ClearRipStatistics() (M, error) {
	if err := r.SetVarbinds(I(ripClear, 1)); err != nil {
		return nil, err
	}
	return M{"cleared": true}, nil
}

// ---- ARP Proxy ----

// SetArpProxy turns ARP proxy on or off.
func (r *R) SetArpProxy(v any) (M, error) {
	on := Truthy(v)
	code := 2
	if on {
		code = 1
	}
	t, err := r.TryForms([]Form{{"ARP proxy", [][]SetVBAlias{{I(arpProxyOID, code)}}}}, func() (bool, error) {
		return IntIs(r.Int(arpProxyOID), float64(code)), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["on"] = on
	return out, nil
}

// SetArpAge is ARP Entry Age Out: how long, in seconds (1 to 40000000), an
// ARP entry stays without a new ARP request.
func (r *R) SetArpAge(v any) (M, error) {
	n, ok := whole(v)
	if !ok || n < 1 || n > 40000000 {
		return nil, Fail("The ARP entry age out is 1 to 40000000 seconds.")
	}
	t, err := r.TryForms([]Form{{"ARP entry age out", [][]SetVBAlias{{G(arpAgeOID, int(n))}}}}, func() (bool, error) {
		return IntIs(r.Int(arpAgeOID), n), nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["arpAgeSec"] = n
	return out, nil
}

// arpClear is Clear ARP Table Entries in rsArpDeleteTable's values.
var arpClear = map[int]string{1: "all", 2: "dynamic", 3: "static"}

// ClearArp is Clear ARP Table Entries: all, dynamic or static. The object
// is an action, so it reads back as noAction(0) and nothing is read back.
func (r *R) ClearArp(kind any) (M, error) {
	code := keyOfName(arpClear, kind)
	if code == 0 {
		return nil, Fail("What to clear must be all, dynamic or static.")
	}
	if err := r.SetVarbinds(I(arpClearOID, code)); err != nil {
		return nil, err
	}
	return M{"cleared": arpClear[code]}, nil
}

// ---- Access List ----

// stdAcl is the named standard access list's rules, or nil.
func stdAcl(m M, name string) M {
	for _, x := range asL(m["accessLists"]) {
		if l := x.(M); l["name"] == name {
			return l
		}
	}
	return nil
}

// AddAccessRule adds a rule to a standard IPv4 access list, making the list
// when it is new (Access List Settings, Add; Source IPv4 Address List,
// Add): its name, action (permit or deny) and source ("any", or an
// address with prefix, given as "a.b.c.d/len" or address and mask).
func (r *R) AddAccessRule(b map[string]any) (M, error) {
	name, err := checkRouteName(b["name"], "The access list name")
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
	src := strings.TrimSpace(jsOrEmpty(b["source"]))
	var addr []byte
	plen := 0
	if src != "" && strings.ToLower(src) != "any" {
		a, l, ok := strings.Cut(src, "/")
		if addr, err = checkIPv4(a, "The source address"); err != nil {
			return nil, err
		}
		if !ok {
			return nil, Fail("Give the source as an address and prefix length, like 192.168.1.0/24.")
		}
		if mb := net.ParseIP(l).To4(); mb != nil && strings.Contains(l, ".") {
			ones, bits := net.IPMask(mb).Size()
			if bits == 0 {
				return nil, Fail("The network mask must be a run of ones, like 255.255.255.0.")
			}
			plen = ones
		} else if plen, err = checkRange(l, 0, 32, "The prefix length"); err != nil {
			return nil, err
		}
		addr = []byte(net.IP(addr).Mask(net.CIDRMask(plen, 32)).To4())
	}
	free := r.Int(stdAclFree)
	if free == nil || *free < 1 {
		return nil, Fail("The switch did not give a free rule number.")
	}
	ace := int(*free)
	ix := NameIndex(name) + "." + strconv.Itoa(ace)
	col := func(c int) string { return stdAclTable + "." + strconv.Itoa(c) + "." + ix }
	var cols []SetVBAlias
	want := "any"
	if addr == nil {
		// As the switch made "deny any" (15 Dec 2026): class any, an IPv4
		// zero address with length 0, any destination.
		cols = []SetVBAlias{I(col(3), 1), I(col(4), 1), OCT(col(5), []byte{0, 0, 0, 0}), G(col(6), 0), I(col(7), 1), I(col(11), action)}
	} else {
		cols = []SetVBAlias{I(col(3), 2), I(col(4), 1), OCT(col(5), addr), G(col(6), plen), I(col(7), 1), I(col(11), action)}
		want = net.IP(addr).String() + "/" + strconv.Itoa(plen)
	}
	t, err := r.TryForms([]Form{
		{"createAndGo with the rule", [][]SetVBAlias{append(append([]SetVBAlias{}, cols...), I(col(12), RowCreateAndGo))}},
		{"createAndWait, the rule, then active", [][]SetVBAlias{{I(col(12), RowCreateAndWait)}, cols, {I(col(12), RowActive)}}},
	}, func() (bool, error) {
		l := stdAcl(r.readOne(), name)
		for _, x := range asL(l["rules"]) {
			if rule := x.(M); rule["index"] == ace {
				return rule["source"] == want, nil
			}
		}
		return false, nil
	}, func() { _ = r.SetVarbinds(I(col(12), RowDestroy)) }, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["index"], out["source"] = name, ace, want
	return out, nil
}

// DeleteAccessRule deletes one rule of a standard access list, or every
// rule (the whole list) when index is 0 or missing.
func (r *R) DeleteAccessRule(b map[string]any) (M, error) {
	name, err := checkRouteName(b["name"], "The access list name")
	if err != nil {
		return nil, err
	}
	l := stdAcl(r.readOne(), name)
	if l == nil {
		return M{"name": name, "deleted": true, "via": "not there", "refused": L{}}, nil
	}
	only := int(Number(b["index"]))
	var vbs []SetVBAlias
	for _, x := range asL(l["rules"]) {
		ix := x.(M)["index"].(int)
		if only == 0 || ix == only {
			vbs = append(vbs, I(stdAclTable+".12."+NameIndex(name)+"."+strconv.Itoa(ix), RowDestroy))
		}
	}
	if len(vbs) == 0 {
		return nil, Fail("There is no such rule in " + name + ".")
	}
	var steps [][]SetVBAlias
	for _, v := range vbs {
		steps = append(steps, []SetVBAlias{v})
	}
	t, err := r.TryForms([]Form{{"destroy", steps}}, func() (bool, error) {
		now := stdAcl(r.readOne(), name)
		if now == nil {
			return true, nil
		}
		if only == 0 {
			return false, nil
		}
		for _, x := range asL(now["rules"]) {
			if x.(M)["index"] == only {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["deleted"] = name, true
	return out, nil
}

// ---- Policy Based Routing ----

func pbrOf(m M) M { x, _ := m["pbr"].(M); return x }

// routeMapRow is the route map section name/seq (IPv4), or nil.
func routeMapRow(m M, name string, seq int) M {
	for _, x := range asL(pbrOf(m)["routeMaps"]) {
		if row := x.(M); row["name"] == name && row["seq"] == seq {
			return row
		}
	}
	return nil
}

// AddRouteMap adds an IPv4 route map section (Route Maps, Add): its name,
// sequence number, the extended IPv4 access list it matches and the next
// hop it sends that traffic to.
func (r *R) AddRouteMap(b map[string]any) (M, error) {
	name, err := checkRouteName(b["name"], "The route map name")
	if err != nil {
		return nil, err
	}
	n := Number(b["seq"])
	if b["seq"] == nil || !isWhole(n) || n < 1 || n > 4294967295 {
		return nil, Fail("The sequence number must be a whole number from 1 to 4294967295.")
	}
	seq := int(n)
	acl, err := checkRouteName(b["acl"], "The access list")
	if err != nil {
		return nil, err
	}
	nh, err := checkIPv4(b["nextHop"], "The next hop")
	if err != nil {
		return nil, err
	}
	if routeMapRow(r.readOne(), name, seq) != nil {
		return nil, Fail("Route map " + name + " already has sequence " + strconv.Itoa(seq) + ".")
	}
	ix := NameIndex(name) + "." + strconv.Itoa(seq) + ".1"
	col := func(c int) string { return routeMapTbl + "." + strconv.Itoa(c) + "." + ix }
	cols := []SetVBAlias{I(col(3), 1), OCT(col(4), acl), I(col(5), 1), OCT(col(6), nh)}
	t, err := r.TryForms([]Form{
		{"createAndGo with the match and next hop", [][]SetVBAlias{append(append([]SetVBAlias{}, cols...), I(col(8), RowCreateAndGo))}},
		{"createAndWait, the match and next hop, then active", [][]SetVBAlias{{I(col(8), RowCreateAndWait)}, cols, {I(col(8), RowActive)}}},
	}, func() (bool, error) {
		row := routeMapRow(r.readOne(), name, seq)
		return row != nil && row["acl"] == acl && row["nextHop"] == net.IP(nh).String(), nil
	}, func() { _ = r.SetVarbinds(I(col(8), RowDestroy)) }, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["seq"] = name, seq
	return out, nil
}

// DeleteRouteMap deletes a route map section.
func (r *R) DeleteRouteMap(b map[string]any) (M, error) {
	name, err := checkRouteName(b["name"], "The route map name")
	if err != nil {
		return nil, err
	}
	seq := int(Number(b["seq"]))
	row := routeMapRow(r.readOne(), name, seq)
	if row == nil {
		return M{"name": name, "seq": seq, "deleted": true, "via": "not there", "refused": L{}}, nil
	}
	typ := 1
	if row["type"] == "ipv6" {
		typ = 2
	}
	ix := NameIndex(name) + "." + strconv.Itoa(seq) + "." + strconv.Itoa(typ)
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(routeMapTbl+".8."+ix, RowDestroy)}}}}, func() (bool, error) {
		return routeMapRow(r.readOne(), name, seq) == nil, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["seq"], out["deleted"] = name, seq, true
	return out, nil
}

// pbrBinding is the binding of ifIndex for type (1 IPv4, 2 IPv6), or nil.
func pbrBinding(m M, ifx, typ int) M {
	want := map[int]string{1: "ipv4", 2: "ipv6"}[typ]
	for _, x := range asL(pbrOf(m)["bindings"]) {
		if row := x.(M); row["ifIndex"] == ifx && row["type"] == want {
			return row
		}
	}
	return nil
}

// SetRouteMapBinding binds route maps to an IP interface (Route Map
// Binding, Add or Edit): ipv4 and ipv6 name the route maps, "" for none.
// Only the families given change.
func (r *R) SetRouteMapBinding(b map[string]any) (M, error) {
	n := Number(b["ifIndex"])
	if b["ifIndex"] == nil || !isWhole(n) || n < 1 {
		return nil, Fail("Name the interface to bind to.")
	}
	ifx := int(n)
	out := M{"ifIndex": ifx, "refused": L{}}
	changed := false
	for _, fam := range []struct {
		key string
		typ int
	}{{"ipv4", 1}, {"ipv6", 2}} {
		v, ok := b[fam.key]
		if !ok || v == nil {
			continue
		}
		changed = true
		want := strings.TrimSpace(jsOrEmpty(v))
		typ := fam.typ
		ix := strconv.Itoa(ifx) + "." + strconv.Itoa(typ)
		nameOID, statusOID := pbrTable+".3."+ix, pbrTable+".5."+ix
		have := pbrBinding(r.readOne(), ifx, typ)
		readsBack := func() (bool, error) {
			now := pbrBinding(r.readOne(), ifx, typ)
			if want == "" {
				return now == nil, nil
			}
			return now != nil && now["routeMap"] == want, nil
		}
		var forms []Form
		var undo func()
		switch {
		case want == "" && have == nil:
			continue
		case want == "":
			forms = []Form{{"destroy", [][]SetVBAlias{{I(statusOID, RowDestroy)}}}}
		default:
			if _, err := checkRouteName(want, "The route map"); err != nil {
				return nil, err
			}
			if have != nil {
				forms = []Form{{"the route map", [][]SetVBAlias{{OCT(nameOID, want)}}},
					{"destroy, then createAndGo", [][]SetVBAlias{{I(statusOID, RowDestroy)}, {OCT(nameOID, want), I(statusOID, RowCreateAndGo)}}}}
				// A replace keeps what was bound (MODULE-STANDARD §B6): when
				// the new binding is refused after the old row went, the old
				// route map is bound again.
				old := Text(have["routeMap"])
				undo = func() {
					if pbrBinding(r.readOne(), ifx, typ) == nil {
						_ = r.SetVarbinds(OCT(nameOID, old), I(statusOID, RowCreateAndGo))
					}
				}
			} else {
				forms = []Form{{"createAndGo with the route map", [][]SetVBAlias{{OCT(nameOID, want), I(statusOID, RowCreateAndGo)}}},
					{"createAndWait, the route map, then active", [][]SetVBAlias{{I(statusOID, RowCreateAndWait)}, {OCT(nameOID, want)}, {I(statusOID, RowActive)}}}}
				undo = func() { _ = r.SetVarbinds(I(statusOID, RowDestroy)) }
			}
		}
		t, err := r.TryForms(forms, readsBack, undo, false)
		if err != nil {
			return nil, Fail(fam.key + " route map: " + err.Error())
		}
		out[fam.key], out["via"] = want, t.Via
	}
	if !changed {
		return nil, Fail("Name a route map to bind, or none.")
	}
	return out, nil
}

// ---- IPDT ----

func ipdtOf(m M) M { x, _ := m["ipdt"].(M); return x }

// SetIpdt sets IP device tracking's globals (IP Device Tracking Settings):
// probeCount (1 to 255), probeInterval (30 to 1814400 seconds), probeDelay
// (0 to 120 seconds) and autoSource ({ ip, mask }, or null for none). Only
// the fields given change.
func (r *R) SetIpdt(b map[string]any) (M, error) {
	type step struct {
		name  string
		forms []Form
		undo  func()
		ok    func(M) bool
	}
	var steps []step
	for _, x := range []struct {
		key, oid, what string
		lo, hi         int
	}{{"probeCount", ipdtRoot + ".2.0", "The default probe count", 1, 255},
		{"probeInterval", ipdtRoot + ".3.0", "The default probe interval", 30, 1814400},
		{"probeDelay", ipdtRoot + ".4.0", "The probe delay interval", 0, 120}} {
		v, ok := b[x.key]
		if !ok || v == nil {
			continue
		}
		n, err := checkRange(v, x.lo, x.hi, x.what)
		if err != nil {
			return nil, err
		}
		key := x.key
		steps = append(steps, step{key, []Form{{key, [][]SetVBAlias{{I(x.oid, n)}}}}, nil,
			func(m M) bool { return Number(m[key]) == float64(n) }})
	}
	if v, ok := b["autoSource"]; ok {
		col := func(c int) string { return ipdtAuto + "." + strconv.Itoa(c) + ".1" }
		x, isMap := v.(map[string]any)
		if v == nil || !isMap || (jsOrEmpty(x["ip"]) == "" && jsOrEmpty(x["mask"]) == "") {
			steps = append(steps, step{"auto source", []Form{{"destroy", [][]SetVBAlias{{I(col(6), RowDestroy)}}}}, nil,
				func(m M) bool { return m["autoSource"] == nil }})
		} else {
			ip, err := checkIPv4(x["ip"], "The auto source IP address")
			if err != nil {
				return nil, err
			}
			mask, err := checkIPv4(x["mask"], "The auto source wildcard mask")
			if err != nil {
				return nil, err
			}
			// .253 (4.1.9.92) refuses a wildcard such as 0.0.0.255 with
			// "The mask must be contiguous from the high order bit".
			if ones, bits := net.IPMask(mask).Size(); bits == 0 && ones == 0 {
				return nil, Fail("The auto source mask must be a network mask that starts with ones, like 255.255.255.0.")
			}
			// The address is a fallback host part: the switch keeps only the
			// bits outside the mask (198.18.99.5 / 255.255.255.0 reads back as
			// 0.0.0.5, "probe auto-source fallback 0.0.0.5 255.255.255.0
			// override", .253 15 Dec 2026), so the app sends that part.
			for i := range ip {
				ip[i] &^= mask[i]
			}
			cols := []SetVBAlias{I(col(2), 1), OCT(col(3), ip), I(col(4), 1), OCT(col(5), mask)}
			ipT, maskT := net.IP(ip).String(), net.IP(mask).String()
			forms := []Form{{"createAndGo", [][]SetVBAlias{append(append([]SetVBAlias{}, cols...), I(col(6), RowCreateAndGo))}}}
			var undo func()
			if was, _ := ipdtOf(r.readOne())["autoSource"].(M); was != nil {
				forms = []Form{{"the address and mask", [][]SetVBAlias{cols}},
					{"destroy, then createAndGo", [][]SetVBAlias{{I(col(6), RowDestroy)}, append(append([]SetVBAlias{}, cols...), I(col(6), RowCreateAndGo))}}}
				// A replace keeps the old auto source (MODULE-STANDARD §B6):
				// when the new one is refused after the old row went, the old
				// one is made again.
				oldIP, oldMask := net.ParseIP(Text(was["ip"])).To4(), net.ParseIP(Text(was["mask"])).To4()
				if oldIP != nil && oldMask != nil {
					undo = func() {
						if ipdtOf(r.readOne())["autoSource"] == nil {
							_ = r.SetVarbinds(I(col(2), 1), OCT(col(3), []byte(oldIP)), I(col(4), 1), OCT(col(5), []byte(oldMask)), I(col(6), RowCreateAndGo))
						}
					}
				}
			} else {
				undo = func() { _ = r.SetVarbinds(I(col(6), RowDestroy)) }
			}
			steps = append(steps, step{"auto source", forms, undo, func(m M) bool {
				a, _ := m["autoSource"].(M)
				return a != nil && a["ip"] == ipT && a["mask"] == maskT
			}})
		}
	}
	if len(steps) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	out := M{"refused": L{}}
	for _, s := range steps {
		s := s
		t, err := r.TryForms(s.forms, func() (bool, error) { return s.ok(ipdtOf(r.readOne())), nil }, s.undo, false)
		if err != nil {
			return nil, Fail(s.name + ": " + err.Error())
		}
		out["via"] = t.Via
	}
	return out, nil
}

// ipdtPort is the IPDT row of ifIndex, or nil.
func ipdtPort(m M, ifx int) M {
	for _, x := range asL(m["ports"]) {
		if row := x.(M); row["ifIndex"] == ifx {
			return row
		}
	}
	return nil
}

// SetIpdtPort sets IP device tracking on a port or LAG (IP Device Tracking
// Settings, Edit): enabled, maxHosts (0 to 65535), probeCount (1 to 255,
// or null for the global value) and probeInterval (30 to 1814400 seconds,
// or null for the global value). Only the fields given change; send
// "global" for a count or interval to go back to the global value.
func (r *R) SetIpdtPort(b map[string]any) (M, error) {
	n := Number(b["ifIndex"])
	if b["ifIndex"] == nil || !isWhole(n) || n < 1 {
		return nil, Fail("Name the port.")
	}
	ifx := int(n)
	if ipdtPort(ipdtOf(r.readOne()), ifx) == nil {
		return nil, Fail("There is no such port or LAG.")
	}
	col := func(c int) string { return ipdtIf + "." + strconv.Itoa(c) + "." + strconv.Itoa(ifx) }
	var vbs []SetVBAlias
	var checks []func(M) bool
	if v, ok := b["enabled"]; ok && v != nil {
		on := Truthy(v)
		vbs = append(vbs, I(col(2), tv(on)))
		checks = append(checks, func(p M) bool { return p["enabled"] == on })
	}
	if v, ok := b["maxHosts"]; ok && v != nil {
		m, err := checkRange(v, 0, 65535, "The maximum hosts")
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(col(3), m))
		checks = append(checks, func(p M) bool { return Number(p["maxHosts"]) == float64(m) })
	}
	for _, x := range []struct {
		key, set, what string
		c, lo, hi      int
	}{{"probeCount", "countSet", "The probe count", 4, 1, 255}, {"probeInterval", "intervalSet", "The probe interval", 6, 30, 1814400}} {
		v, ok := b[x.key]
		if !ok || v == nil {
			continue
		}
		key, set := x.key, x.set
		if strings.EqualFold(jsOrEmpty(v), "global") {
			vbs = append(vbs, I(col(x.c), -1))
			checks = append(checks, func(p M) bool { return p[set] == false })
			continue
		}
		m, err := checkRange(v, x.lo, x.hi, x.what)
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(col(x.c), m))
		checks = append(checks, func(p M) bool { return p[set] == true && Number(p[key]) == float64(m) })
	}
	if len(vbs) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	t, err := r.TryForms([]Form{{"the port's settings", [][]SetVBAlias{vbs}}}, func() (bool, error) {
		p := ipdtPort(ipdtOf(r.readOne()), ifx)
		if p == nil {
			return false, nil
		}
		for _, c := range checks {
			if !c(p) {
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
	return out, nil
}

// ClearIpdt clears the IP device tracking table: every host, or those on
// one port when ifIndex is given.
func (r *R) ClearIpdt(ifIndex any) (M, error) {
	ifx := 0
	if ifIndex != nil && Number(ifIndex) != 0 {
		n := Number(ifIndex)
		if !isWhole(n) || n < 1 {
			return nil, Fail("Name the port, or none for every port.")
		}
		ifx = int(n)
	}
	col := func(c int) string { return ipdtClear + "." + strconv.Itoa(c) + ".1" }
	// .253 (4.1.9.92, 16 Dec 2026) refuses an empty address of type unknown
	// ("out of range or of unsupported IP address type"); IPv4 0.0.0.0 is
	// "any address". The unknown form is kept for switches that want it.
	t, err := r.TryForms([]Form{
		{"IPv4 any address", [][]SetVBAlias{{I(col(2), ifx), OCT(col(3), make([]byte, 6)), I(col(4), 1), OCT(col(5), make([]byte, 4))}}},
		{"no address", [][]SetVBAlias{{I(col(2), ifx), OCT(col(3), make([]byte, 6)), I(col(4), 0), OCT(col(5), []byte{})}}},
	}, func() (bool, error) { return true, nil }, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["cleared"] = ifx, true
	return out, nil
}
