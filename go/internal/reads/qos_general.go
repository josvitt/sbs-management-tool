package reads

import "strconv"

// QoS > General pages that are one object or one small table: TCP
// congestion avoidance (CISCOSB-wrandomtaildrop) and the VLAN ingress rate
// limit (rlPolicyVlanConfigurationTable).
var (
	wrtdNow   = V + ".146.1.0"
	wrtdReset = V + ".146.2.0"
	vlanRate  = V + ".59.6.8.1"
)

// readTcpCongestion: .253 answers 0 for enabled and 1 for disabled, as the
// MIB's enumeration says; `qos wrr-queue wrtd` set the after-reset object
// from 1 to 0 (qos-acl-probe, 13 Dec 2026). The change takes effect at the
// next reboot.
func (r *R) readTcpCongestion() any {
	vbs, err := r.GetChunk([]string{wrtdNow, wrtdReset})
	if err != nil || len(vbs) != 2 || vbs[0].IsErr() || vbs[1].IsErr() {
		return nil
	}
	now, after := qnum(vbs[0].Value), qnum(vbs[1].Value)
	if now == nil || after == nil {
		return nil
	}
	return M{"on": now == 0.0, "afterReboot": after == 0.0}
}

// SetTcpCongestion sets TCP congestion avoidance from the next reboot.
func (r *R) SetTcpCongestion(on bool) (M, error) {
	v := 1
	if on {
		v = 0
	}
	if err := r.SetVarbinds(I(wrtdReset, v)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(wrtdReset), float64(v)) {
		return nil, Fail("The switch took the change but it does not read back.")
	}
	return M{"afterReboot": on}, nil
}

// readVlanRates is each VLAN with an ingress rate limit.
func (r *R) readVlanRates() L {
	out := L{}
	for _, w := range noErr(r.WalkColumns(vlanRate, []int{2, 3, 4})) {
		c := w.Cols
		out = append(out, M{"vlan": w.Index[0], "on": qnumIs(c[2], 1), "cir": qnum(c[3]), "cbs": qnum(c[4])})
	}
	return out
}

// SetVlanRate sets the ingress rate limit (kb/s, 0 for none) and burst
// (bytes) of a VLAN. The row is made with createAndGo, changed in place, or
// destroyed for none.
func (r *R) SetVlanRate(vlan, cir, cbs any) (M, error) {
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	c, err := qosCheckRate(cir, "The rate limit")
	if err != nil {
		return nil, err
	}
	col := func(n int) string { return vlanRate + "." + strconv.Itoa(n) + "." + strconv.Itoa(v) }
	have := r.GetOne(col(5)) != nil && Number(r.GetOne(col(5)).Value) != 0
	if c == 0 {
		if have {
			if err := r.SetVarbinds(I(col(5), RowDestroy)); err != nil {
				return nil, err
			}
		}
		if vb := r.GetOne(col(5)); vb != nil && Number(vb.Value) != 0 {
			return nil, Fail("The switch still has the rate limit.")
		}
		return M{"vlan": v, "cir": 0}, nil
	}
	b, err := qosCheckInt(cbs, 3000, 19173960, "The burst size (bytes)")
	if err != nil {
		return nil, err
	}
	set := []SetVBAlias{I(col(2), 1), I(col(3), c), I(col(4), b)}
	forms := []Form{{Name: "createAndGo", Steps: [][]SetVBAlias{append(set, I(col(5), RowCreateAndGo))}},
		{Name: "createAndWait then active", Steps: [][]SetVBAlias{{I(col(5), RowCreateAndWait)}, set, {I(col(5), RowActive)}}}}
	if have {
		forms = []Form{{Name: "set", Steps: [][]SetVBAlias{set}}}
	}
	tried, err := r.TryForms(forms, func() (bool, error) {
		return IntIs(r.Int(col(3)), float64(c)) && IntIs(r.Int(col(4)), float64(b)), nil
	}, func() {
		if !have {
			_ = r.SetVarbinds(I(col(5), RowDestroy))
		}
	}, false)
	if err != nil {
		return nil, err
	}
	return mergeM(M{"vlan": v, "cir": c, "cbs": b}, tried.M()), nil
}
