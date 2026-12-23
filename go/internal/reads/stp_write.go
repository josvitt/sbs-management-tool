package reads

import "fmt"

// switch-stp.js writes. Each is encoded from the rows the switch made
// (docs/SWITCH-NOTES.md, "Spanning tree"). Nothing here saves the
// configuration.

func tv(on bool) int {
	if on {
		return 1
	}
	return 2
}

// whole is Number(v) as Number.isInteger would test it: NaN for undefined.
func whole(v any) (float64, bool) {
	if v == nil {
		return 0, false
	}
	n := Number(v)
	return n, isWhole(n)
}

func checkPort(port any) (int, error) {
	n, ok := whole(port)
	if !ok || n < 1 || n > 4096 {
		return 0, Fail("port must be a bridge port number.")
	}
	return int(n), nil
}

func checkBridgePriority(p any) (int, error) {
	n, ok := whole(p)
	if !ok || n < 0 || n > 61440 || int(n)%4096 != 0 {
		return 0, Fail("The bridge priority is 0 to 61440, in steps of 4096.")
	}
	return int(n), nil
}

func checkPortPriority(p any) (int, error) {
	n, ok := whole(p)
	if !ok || n < 0 || n > 240 || int(n)%16 != 0 {
		return 0, Fail("The port priority is 0 to 240, in steps of 16.")
	}
	return int(n), nil
}

func checkCost(c any) (int, error) {
	n, ok := whole(c)
	if !ok || n < 0 || n > 200000000 {
		return 0, Fail("The cost is 0 (automatic) to 200000000.")
	}
	return int(n), nil
}

func stpOID(name string) string {
	for _, kv := range stpScalars {
		if kv.Name == name {
			return kv.OID
		}
	}
	panic("no stp scalar " + name)
}

// scalar is num((await getScalars(session, { x: oid })).x): the number, or
// nil; the request's failure is an error.
func (r *R) scalar(oid string) (any, error) {
	s, err := r.GetScalars([]KV{{"x", oid}}, 0)
	if err != nil {
		return nil, err
	}
	return Num(s["x"]), nil
}

// SetStpEnabled is setEnabled.
func (r *R) SetStpEnabled(on bool) (M, error) {
	if err := r.SetVarbinds(I(stpOID("enable"), tv(on))); err != nil {
		return nil, err
	}
	return M{"enabled": on}, nil
}

// SetStpMode is setMode.
func (r *R) SetStpMode(mode any) (M, error) {
	m, _ := mode.(string)
	v := -1
	for k, name := range stpMode {
		if name == m && m != "" {
			v = k
		}
	}
	if v < 0 {
		return nil, Fail("mode must be stp, rstp, mstp, pvst or rapid-pvst.")
	}
	if err := r.SetVarbinds(I(stpOID("version"), v)); err != nil {
		return nil, err
	}
	return M{"mode": m}, nil
}

// SetBridgePriority is setBridgePriority.
func (r *R) SetBridgePriority(priority any) (M, error) {
	n, err := checkBridgePriority(priority)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(stpOID("priority"), n)); err != nil {
		return nil, err
	}
	return M{"priority": n}, nil
}

// SetVlanPriority is setVlanPriority: one VLAN's own bridge priority under
// PVST, or nil to go back to the switch's.
func (r *R) SetVlanPriority(vlan, priority any) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	var n *int
	if priority != nil {
		p, err := checkBridgePriority(priority)
		if err != nil {
			return nil, err
		}
		n = &p
	}
	if v == 1 {
		if n == nil {
			return nil, Fail("VLAN 1 uses the switch's bridge priority; set that instead.")
		}
		if _, err := r.SetBridgePriority(*n); err != nil {
			return nil, err
		}
		return M{"vlan": 1, "priority": *n, "viaSwitch": true}, nil
	}
	col := func(c int) string { return pvstVlan + "." + itoa(c) + "." + itoa(v) }
	st, err := r.scalar(col(6))
	if err != nil {
		return nil, err
	}
	has := st != nil
	if n == nil {
		if has {
			if err := r.SetVarbinds(I(col(6), RowDestroy)); err != nil {
				return nil, err
			}
		}
		st, err := r.scalar(col(6))
		if err != nil {
			return nil, err
		}
		if st != nil {
			return nil, Fail("The switch kept VLAN " + itoa(v) + "'s own priority.")
		}
		return M{"vlan": v, "priority": nil}, nil
	}
	if has {
		err = r.SetVarbinds(I(col(5), *n))
	} else {
		err = r.SetVarbinds(I(col(5), *n), I(col(6), RowCreateAndGo))
	}
	if err != nil {
		return nil, err
	}
	got, err := r.scalar(col(5))
	if err != nil {
		return nil, err
	}
	if got == nil || Number(got) != float64(*n) {
		return nil, Fail("The switch did not keep VLAN " + itoa(v) + "'s priority (it reads " + String(got) + ").")
	}
	return M{"vlan": v, "priority": *n}, nil
}

// SetVlanPort is setVlanPort: one port's own cost and priority in one VLAN
// under PVST, or clear (p nil) to go back to the port's settings.
func (r *R) SetVlanPort(vlan, port any, p map[string]any) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	n, err := checkPort(port)
	if err != nil {
		return nil, err
	}
	if v == 1 {
		return nil, Fail("In VLAN 1 a port uses its own cost and priority; change those instead.")
	}
	col := func(c int) string { return pvstPort + "." + itoa(c) + "." + itoa(v) + "." + itoa(n) }
	read := func() (M, error) {
		return r.GetScalars([]KV{{"cost", col(3)}, {"priority", col(4)}, {"status", col(5)}}, 0)
	}
	was, err := read()
	if err != nil {
		return nil, err
	}
	has := Num(was["status"]) != nil
	if p == nil {
		if has {
			if pr := Num(was["priority"]); pr == nil || Number(pr) != 128 {
				if err := r.SetVarbinds(I(col(4), 128)); err != nil {
					return nil, err
				}
			}
			if err := r.SetVarbinds(I(col(5), RowDestroy)); err != nil {
				return nil, err
			}
		}
		now, err := read()
		if err != nil {
			return nil, err
		}
		if Num(now["status"]) != nil {
			return nil, Fail("The switch kept the port's own settings in VLAN " + itoa(v) + ".")
		}
		return M{"vlan": v, "port": n, "cleared": true}, nil
	}
	var cost, pri *int
	if p["cost"] != nil {
		c, err := checkCost(p["cost"])
		if err != nil {
			return nil, err
		}
		cost = &c
	}
	if p["priority"] != nil {
		x, err := checkPortPriority(p["priority"])
		if err != nil {
			return nil, err
		}
		pri = &x
	}
	if cost == nil && pri == nil {
		return nil, Fail("Nothing to change.")
	}
	differs := func(want *int, now any) bool { return now == nil || Number(now) != float64(*want) }
	if !has {
		if cost == nil || pri == nil {
			return nil, Fail("A port's first setting in a VLAN needs both the cost and the priority.")
		}
		if *cost == 0 {
			return nil, Fail("The cost in one VLAN is 1 to 200000000.")
		}
		if err := r.SetVarbinds(I(col(3), *cost), I(col(4), *pri), I(col(5), RowCreateAndGo)); err != nil {
			return nil, err
		}
	} else {
		if cost != nil && *cost == 0 {
			return nil, Fail("The cost in one VLAN is 1 to 200000000.")
		}
		if cost != nil && differs(cost, Num(was["cost"])) {
			if err := r.SetVarbinds(I(col(3), *cost)); err != nil {
				return nil, err
			}
		}
		if pri != nil && differs(pri, Num(was["priority"])) {
			if err := r.SetVarbinds(I(col(4), *pri)); err != nil {
				return nil, err
			}
		}
	}
	got, err := read()
	if err != nil {
		return nil, err
	}
	gc, gp := Num(got["cost"]), Num(got["priority"])
	if (cost != nil && differs(cost, gc)) || (pri != nil && differs(pri, gp)) {
		return nil, Fail("The switch did not keep the port's settings in VLAN " + itoa(v) + " (cost " + String(gc) + ", priority " + String(gp) + ").")
	}
	return M{"vlan": v, "port": n, "cost": gc, "priority": gp}, nil
}

// stpPortBpdu is rldot1dStpPortFilterBpdu: a port's BPDU Handling while
// spanning tree is off on it (the STP Interface Settings page), or the
// switch's global choice.
var stpPortBpdu = map[int]string{0: "flooding", 1: "filtering", 2: "global"}

// SetStpPort is setPort: any of enabled, priority, cost (0 automatic),
// edge, autoEdge, bpduGuard, rootGuard and bpduHandling ("global",
// "filtering" or "flooding"), one SET each.
func (r *R) SetStpPort(port any, p map[string]any) (M, error) {
	n, err := checkPort(port)
	if err != nil {
		return nil, err
	}
	var vbs []SetVBAlias
	ix := "." + itoa(n)
	if p["enabled"] != nil {
		vbs = append(vbs, I(stpPort+".4"+ix, tv(Truthy(p["enabled"]))))
	}
	if p["priority"] != nil {
		x, err := checkPortPriority(p["priority"])
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(stpPort+".2"+ix, x))
	}
	if p["cost"] != nil {
		x, err := checkCost(p["cost"])
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(stpExt+".6"+ix, x))
	}
	if p["edge"] != nil {
		vbs = append(vbs, I(stpExt+".2"+ix, tv(Truthy(p["edge"]))))
	}
	if p["p2p"] != nil {
		// dot1dStpPortAdminPointToPoint: 0 forceTrue, 1 forceFalse, 2 auto.
		v := -1
		for k, name := range stpP2P {
			if p["p2p"] == name {
				v = k
			}
		}
		if v < 0 {
			return nil, Fail("p2p must be on, off or auto.")
		}
		vbs = append(vbs, I(stpExt+".4"+ix, v))
	}
	if p["autoEdge"] != nil {
		vbs = append(vbs, I(rlStpPort+".10"+ix, tv(Truthy(p["autoEdge"]))))
	}
	if p["bpduGuard"] != nil {
		vbs = append(vbs, I(bpduGuard+".1"+ix, tv(Truthy(p["bpduGuard"]))))
	}
	if p["rootGuard"] != nil {
		vbs = append(vbs, I(rlStpPort+".9"+ix, tv(Truthy(p["rootGuard"]))))
	}
	if p["bpduHandling"] != nil {
		v := -1
		for k, name := range stpPortBpdu {
			if p["bpduHandling"] == name {
				v = k
			}
		}
		if v < 0 {
			return nil, Fail("bpduHandling must be global, filtering or flooding.")
		}
		vbs = append(vbs, I(rlStpPort+".4"+ix, v))
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	var done []string
	for _, vb := range vbs {
		if err := r.SetVarbinds(vb); err != nil {
			extra := ""
			if len(done) > 0 {
				extra = "; already set: " + joinStrs(done, ", ")
			}
			return nil, fmt.Errorf("%s (%s%s)", err.Error(), vb.OID, extra)
		}
		done = append(done, vb.OID)
	}
	set := M{}
	for k, v := range p {
		if v != nil {
			set[k] = v
		}
	}
	return M{"port": n, "set": set}, nil
}

func joinStrs(s []string, sep string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += sep
		}
		out += x
	}
	return out
}

// The STP Status & Global Settings page's settings beyond on, mode and
// priority (docs/GUI-PAGES.md): STP Loopback Guard, BPDU Handling (what
// the switch does with BPDUs while spanning tree is off), Path Cost
// Default Values and the Bridge Settings timers. The timers go to the
// switch in hundredths of a second (Timeout), as dot1dStpBridge* hold them.
var stpPathCost = map[int]string{1: "short", 2: "long"}

// stpTimerLimits are the Bridge Settings ranges the switch's page gives:
// Hello Time 1-10, Max Age 6-40, Forward Delay 4-30 seconds.
var stpTimerLimits = map[string][2]int{"helloTime": {1, 10}, "maxAge": {6, 40}, "forwardDelay": {4, 30}}

// StpTimersFit is 802.1D's rule for the three timers, which the switch
// also holds them to: 2 x (Forward Delay - 1) >= Max Age >= 2 x (Hello
// Time + 1). "" when they fit, else why not, in words.
func StpTimersFit(hello, maxAge, fwd int) string {
	if maxAge > 2*(fwd-1) {
		return "Max Age must be at most 2 x (Forward Delay - 1): with Forward Delay " + itoa(fwd) + " s, at most " + itoa(2*(fwd-1)) + " s."
	}
	if maxAge < 2*(hello+1) {
		return "Max Age must be at least 2 x (Hello Time + 1): with Hello Time " + itoa(hello) + " s, at least " + itoa(2*(hello+1)) + " s."
	}
	return ""
}

// SetStpGlobal changes any of loopbackGuard, filterBpdu (true: filtering,
// false: flooding), pathCost ("short" or "long") and the timers helloTime,
// maxAge and forwardDelay (seconds). The timers go in one PDU, checked
// against each other with the ones not given as the switch has them.
// Everything given is read back.
func (r *R) SetStpGlobal(p M) (M, error) {
	var vbs []SetVBAlias
	if is(p, "loopbackGuard") {
		vbs = append(vbs, I(stpOID("loopbackGuard"), tvOf(p["loopbackGuard"])))
	}
	if is(p, "filterBpdu") {
		vbs = append(vbs, I(stpOID("filterBpdu"), tvOf(p["filterBpdu"])))
	}
	if is(p, "pathCost") {
		v := 0
		for k, name := range stpPathCost {
			if p["pathCost"] == name {
				v = k
			}
		}
		if v == 0 {
			return nil, Fail("pathCost must be short or long.")
		}
		vbs = append(vbs, I(stpOID("pathCostDefault"), v))
	}
	timers := map[string]int{}
	for _, k := range []string{"helloTime", "maxAge", "forwardDelay"} {
		if !is(p, k) {
			continue
		}
		n, ok := whole(p[k])
		lim := stpTimerLimits[k]
		if !ok || int(n) < lim[0] || int(n) > lim[1] {
			return nil, Fail(map[string]string{"helloTime": "Hello Time", "maxAge": "Max Age", "forwardDelay": "Forward Delay"}[k] +
				" is " + itoa(lim[0]) + " to " + itoa(lim[1]) + " seconds.")
		}
		timers[k] = int(n)
	}
	if len(timers) > 0 {
		now, err := r.GetScalars([]KV{{"helloTime", stpOID("helloTime")}, {"maxAge", stpOID("maxAge")}, {"forwardDelay", stpOID("forwardDelay")}}, 0)
		if err != nil {
			return nil, err
		}
		all := map[string]int{}
		for k := range stpTimerLimits {
			if v, ok := timers[k]; ok {
				all[k] = v
			} else if x := Num(now[k]); x != nil {
				all[k] = int(Number(x)) / 100
			} else {
				return nil, Fail("The switch did not report its " + k + ".")
			}
		}
		if why := StpTimersFit(all["helloTime"], all["maxAge"], all["forwardDelay"]); why != "" {
			return nil, Fail(why)
		}
		for _, k := range []string{"helloTime", "maxAge", "forwardDelay"} {
			if v, ok := timers[k]; ok {
				vbs = append(vbs, I(stpOID(k), v*100))
			}
		}
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	back, err := r.GetScalars(stpScalars, 0)
	if err != nil {
		return nil, err
	}
	out := M{"loopbackGuard": Truth(back["loopbackGuard"]), "filterBpdu": Truth(back["filterBpdu"]), "pathCost": Named(stpPathCost, back["pathCostDefault"])}
	for k := range stpTimerLimits {
		if x := Num(back[k]); x != nil {
			out[k] = int(Number(x)) / 100
		}
	}
	for _, k := range []string{"loopbackGuard", "filterBpdu"} {
		if is(p, k) && !jsSame(out[k], Truthy(p[k])) {
			return nil, Fail("The switch took the change but " + k + " reads " + String(out[k]) + ".")
		}
	}
	if is(p, "pathCost") && !jsSame(out["pathCost"], p["pathCost"]) {
		return nil, Fail("The switch took the change but the path cost default reads " + String(out["pathCost"]) + ".")
	}
	for k, v := range timers {
		if out[k] != v {
			return nil, Fail("The switch took the change but " + k + " reads " + String(out[k]) + " s.")
		}
	}
	return out, nil
}

// SetVlanStp is PVST VLAN Settings' Edit: one VLAN's bridge priority (0 to
// 61440 in steps of 4096), hello time, max age and forward delay in seconds;
// only the keys given. VLAN 1 follows the switch's own settings.
func (r *R) SetVlanStp(vlan any, p M) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	if v == 1 {
		return nil, Fail("VLAN 1 uses the switch's general spanning tree settings.")
	}
	col := func(c int) string { return pvstVlan + "." + itoa(c) + "." + itoa(v) }
	var vbs []SetVBAlias
	if set(p, "priority") {
		n, err := checkBridgePriority(p["priority"])
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(col(5), n))
	}
	for _, f := range []scalarField{{"helloTime", col(2), 1, 10, "The hello time (seconds)"}, {"maxAge", col(4), 6, 40, "The max age (seconds)"},
		{"forwardDelay", col(3), 4, 30, "The forward delay (seconds)"}} {
		n, has, err := numberIn(p, f.key, f.lo, f.hi, f.what)
		if err != nil {
			return nil, err
		}
		if has {
			vbs = append(vbs, I(f.oid, n))
		}
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	st, err := r.scalar(col(6))
	if err != nil {
		return nil, err
	}
	set := vbs
	if st == nil {
		set = append(append([]SetVBAlias{}, vbs...), I(col(6), RowCreateAndGo))
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{set}}}, func() (bool, error) {
		for _, vb := range vbs {
			if n, ok := vb.Value.(int64); !ok || !IntIs(r.Int(vb.OID), float64(n)) {
				return false, nil
			}
		}
		return true, nil
	}, func() {
		if st == nil {
			_ = r.SetVarbinds(I(col(6), RowDestroy))
		}
	}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["vlan"] = v
	return out, nil
}
