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

// SetStpPort is setPort: any of enabled, priority, cost (0 automatic),
// edge, autoEdge and bpduGuard, one SET each.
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
	if p["autoEdge"] != nil {
		vbs = append(vbs, I(rlStpPort+".10"+ix, tv(Truthy(p["autoEdge"]))))
	}
	if p["bpduGuard"] != nil {
		vbs = append(vbs, I(bpduGuard+".1"+ix, tv(Truthy(p["bpduGuard"]))))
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
