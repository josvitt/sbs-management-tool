package reads

import (
	"strconv"
	"strings"
)

// ---- switch-qos.js writes ----
//
// Encoded from the rows .253 made for the CLI samples on gi1/0/4
// (docs/SWITCH-NOTES.md "QoS"). Nothing here saves the configuration.

const (
	qosOn       = 2 // BinaryStatus
	qosOff      = 1
	qosQueues   = 8
	qosDefCbs   = 128000 // what the switch writes for "traffic-shape <cir>"
	qosMaxQueue = qosQueues
)

func qosCheckInt(v any, lo, hi int, what string) (int, error) {
	n := Number(v)
	if !isWhole(n) || n < float64(lo) || n > float64(hi) {
		return 0, Fail(what + " must be " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi) + ".")
	}
	return int(n), nil
}

func qosCheckRate(v any, what string) (int, error) {
	if v == nil || Number(v) == 0 {
		return 0, nil
	}
	return qosCheckInt(v, 64, 10000000, what+" (kb/s, 0 = off)")
}

func qosCheckCbs(v any) (int, error) {
	if v == nil || jsSame(v, "") {
		return qosDefCbs, nil
	}
	return qosCheckInt(v, 4096, 16769020, "The burst size (bytes)")
}

func qosCheckQueue(v any) (int, error) { return qosCheckInt(v, 1, qosMaxQueue, "The queue") }

func qosPol(col, ifx int) string {
	return qosIfPolicy + "." + strconv.Itoa(col) + "." + strconv.Itoa(ifx) + ".2"
}
func qosCfg(col int) string { return qosModeCfg + "." + strconv.Itoa(col) + ".1" }

// qosWithActive adds the port's row made active (.13 = 1) to every PDU that
// writes that row.
func qosWithActive(ifx int, pdus [][]SetVBAlias) [][]SetVBAlias {
	out := make([][]SetVBAlias, len(pdus))
	for i, pdu := range pdus {
		touches := false
		for _, vb := range pdu {
			if strings.HasPrefix(vb.OID, qosIfPolicy+".") {
				touches = true
			}
		}
		out[i] = pdu
		if touches {
			out[i] = append(append([]SetVBAlias{}, pdu...), I(qosPol(13, ifx), RowActive))
		}
	}
	return out
}

// qosPortForms is portForms: each form, then the same with the row active.
func qosPortForms(ifx int, forms []Form) []Form {
	out := []Form{}
	for _, f := range forms {
		out = append(out, f, Form{f.Name + " with the row made active", qosWithActive(ifx, f.Steps)})
	}
	return out
}

// qosSetPortRow is setPortRow: one PDU to the port's row, made active in the
// same PDU if the plain one is refused.
func (r *R) qosSetPortRow(ifx int, vbs []SetVBAlias) error {
	if err := r.SetVarbinds(vbs...); err != nil {
		return r.SetVarbinds(qosWithActive(ifx, [][]SetVBAlias{vbs})[0]...)
	}
	return nil
}

// SetQosMode is setMode: 'disable', 'basic' or 'advanced'.
func (r *R) SetQosMode(mode any) (M, error) {
	n := keyOfName(qosMode, mode)
	if n == 0 {
		return nil, Fail("mode must be disable, basic or advanced.")
	}
	before := r.Int(qosCfg(2))
	var undo func()
	if before != nil && *before != 0 {
		undo = r.UndoPDU(I(qosCfg(2), int(*before)))
	}
	t, err := r.TryForms([]Form{
		{"GlobalQoSMode", [][]SetVBAlias{{I(qosCfg(2), n)}}},
		{"GlobalQoSMode with the row active", [][]SetVBAlias{{I(qosCfg(2), n), I(qosCfg(7), RowActive)}}},
	}, func() (bool, error) { return IntIs(r.Int(qosCfg(2)), float64(n)), nil }, undo, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["mode"] = mode
	return out, nil
}

// SetQosTrust is setTrust: 'cos', 'dscp' or 'cos-dscp', for the mode in use.
func (r *R) SetQosTrust(trust any) (M, error) {
	n := keyOfName(qosTrust, trust)
	if n == 0 {
		return nil, Fail("trust must be cos, dscp or cos-dscp.")
	}
	col := 3
	if IntIs(r.Int(qosCfg(2)), 3) {
		col = 4
	}
	t, err := r.TryForms([]Form{
		{"trust mode", [][]SetVBAlias{{I(qosCfg(col), n)}}},
		{"trust mode with the row active", [][]SetVBAlias{{I(qosCfg(col), n), I(qosCfg(7), RowActive)}}},
	}, func() (bool, error) { return IntIs(r.Int(qosCfg(col)), float64(n)), nil }, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["trust"] = trust
	out["mode"] = "basic"
	if col == 4 {
		out["mode"] = "advanced"
	}
	return out, nil
}

// SetQosPortTrust is setPortTrust: trust on or off for one port or port
// channel.
func (r *R) SetQosPortTrust(ifIndex any, on bool) (M, error) {
	ifx, err := checkPortOrLag(ifIndex)
	if err != nil {
		return nil, err
	}
	want := qosOff
	if on {
		want = qosOn
	}
	reads := func() (bool, error) { return IntIs(r.Int(qosPol(5, ifx)), float64(want)), nil }
	if ok, _ := reads(); ok {
		return M{"ifIndex": ifx, "trust": on, "via": "already set", "refused": L{}}, nil
	}
	t, err := r.TryForms(qosPortForms(ifx, []Form{{"TrustActive", [][]SetVBAlias{{I(qosPol(5, ifx), want)}}}}), reads, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["trust"] = ifx, on
	return out, nil
}

// SetQosPortShaper is setPortShaper: CIR in kb/s (0 turns it off), burst in
// bytes, on a port or a port channel.
func (r *R) SetQosPortShaper(ifIndex, cir, cbs any) (M, error) {
	ifx, err := checkPortOrLag(ifIndex)
	if err != nil {
		return nil, err
	}
	rate, err := qosCheckRate(cir, "The shaper rate")
	if err != nil {
		return nil, err
	}
	if rate == 0 {
		off := func() (bool, error) { return IntIs(r.Int(qosPol(6, ifx)), qosOff), nil }
		if ok, _ := off(); ok {
			return M{"ifIndex": ifx, "cir": 0, "via": "already off", "refused": L{}}, nil
		}
		t, err := r.TryForms(qosPortForms(ifx, []Form{{"PortShaperStatus disable", [][]SetVBAlias{{I(qosPol(6, ifx), qosOff)}}}}), off, nil, false)
		if err != nil {
			return nil, err
		}
		out := t.M()
		out["ifIndex"], out["cir"] = ifx, 0
		return out, nil
	}
	burst, err := qosCheckCbs(cbs)
	if err != nil {
		return nil, err
	}
	wasOn := IntIs(r.Int(qosPol(6, ifx)), qosOn)
	cols := []SetVBAlias{I(qosPol(7, ifx), rate), I(qosPol(8, ifx), burst)}
	var undo func()
	if !wasOn {
		undo = r.UndoPDU(I(qosPol(6, ifx), qosOff))
	}
	t, err := r.TryForms(qosPortForms(ifx, []Form{
		{"status, rate and burst together", [][]SetVBAlias{append([]SetVBAlias{I(qosPol(6, ifx), qosOn)}, cols...)}},
		{"rate and burst, then status", [][]SetVBAlias{cols, {I(qosPol(6, ifx), qosOn)}}},
	}), func() (bool, error) {
		return IntIs(r.Int(qosPol(6, ifx)), qosOn) && IntIs(r.Int(qosPol(7, ifx)), float64(rate)), nil
	}, undo, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["cir"], out["cbs"] = ifx, rate, burst
	return out, nil
}

// SetQosRateLimit is setRateLimit: the ingress rate limit in kb/s (0 turns
// it off) and, when given, its committed burst in bytes (the Bandwidth
// page's Ingress Committed Burst Size, 3000 to 19173960). Both are the
// port's storm control row for traffic "all" (docs/SWITCH-NOTES.md "QoS").
func (r *R) SetQosRateLimit(ifIndex, rate, burst any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	n, err := qosCheckRate(rate, "The rate limit")
	if err != nil {
		return nil, err
	}
	rateOID := storm + ".2." + strconv.Itoa(ifx) + ".6"
	burstOID := storm + ".5." + strconv.Itoa(ifx) + ".6"
	b := -1
	if n != 0 && burst != nil && !jsSame(burst, "") {
		if b, err = qosCheckInt(burst, 3000, 19173960, "The burst size (bytes)"); err != nil {
			return nil, err
		}
	}
	if b < 0 {
		if _, err := r.SetStorm(ifx, "all", n, nil); err != nil {
			return nil, err
		}
	} else if err := r.SetVarbinds(G(rateOID, n), G(burstOID, b)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(rateOID), float64(n)) {
		return nil, Fail("The rate limit did not change.")
	}
	out := M{"ifIndex": ifx, "rate": n, "via": "rate"}
	if b >= 0 {
		out["via"] = "rate and burst together"
		if !IntIs(r.Int(burstOID), float64(b)) {
			return nil, Fail("The burst size did not change.")
		}
		out["burst"] = b
	}
	return out, nil
}

// SetQosQueueShaper is setQueueShaper: the shaper of one egress queue on one
// port, through the port's shape profile row (made when it has none, removed
// when its last shaped queue is turned off).
func (r *R) SetQosQueueShaper(ifIndex, queue, cir, cbs any) (M, error) {
	ifx, err := checkPortOrLag(ifIndex)
	if err != nil {
		return nil, err
	}
	q, err := qosCheckQueue(queue)
	if err != nil {
		return nil, err
	}
	rate, err := qosCheckRate(cir, "The queue shaper rate")
	if err != nil {
		return nil, err
	}
	burst, err := qosCheckCbs(cbs)
	if err != nil {
		return nil, err
	}
	sp := func(col, idx int) string {
		return qosShapeProfile + "." + strconv.Itoa(col) + "." + strconv.Itoa(idx)
	}
	cirCol, cbsCol := 2*q, 2*q+1
	ptr := 0
	if p := r.Int(qosPol(11, ifx)); p != nil && isWhole(*p) {
		ptr = int(*p)
	}

	if ptr != 0 {
		bCir, bCbs := r.Int(sp(cirCol, ptr)), r.Int(sp(cbsCol, ptr))
		var undo func()
		if bCir != nil {
			c := qosDefCbs
			if bCbs != nil {
				c = int(*bCbs)
			}
			undo = r.UndoPDU(I(sp(cirCol, ptr), int(*bCir)), I(sp(cbsCol, ptr), c))
		}
		t, err := r.TryForms([]Form{
			{"the queue columns", [][]SetVBAlias{{I(sp(cirCol, ptr), rate), I(sp(cbsCol, ptr), burst)}}},
			{"the queue rate only", [][]SetVBAlias{{I(sp(cirCol, ptr), rate)}}},
		}, func() (bool, error) { return IntIs(r.Int(sp(cirCol, ptr)), float64(rate)), nil }, undo, false)
		if err != nil {
			return nil, err
		}
		removed := false
		if rate == 0 {
			rows, err := r.GetRows(qosShapeProfile, []int{2, 4, 6, 8, 10, 12, 14, 16}, []string{strconv.Itoa(ptr)})
			if err != nil {
				return nil, err
			}
			empty := true
			if len(rows) > 0 {
				for _, v := range rows[0].Cols {
					if f, ok := qnum(v).(float64); ok && f != 0 {
						empty = false
					}
				}
			}
			if empty {
				_ = r.qosSetPortRow(ifx, []SetVBAlias{I(qosPol(11, ifx), 0)})
				removed = IntIs(r.Int(qosPol(11, ifx)), 0)
				if removed {
					_ = r.SetVarbinds(I(sp(18, ptr), RowDestroy))
				}
			}
		}
		out := t.M()
		out["ifIndex"], out["queue"], out["cir"], out["cbs"] = ifx, q, rate, burst
		out["profile"], out["profileRemoved"] = ptr, removed
		return out, nil
	}
	if rate == 0 {
		return M{"ifIndex": ifx, "queue": q, "cir": 0, "profile": 0, "via": "nothing to turn off", "refused": L{}}, nil
	}

	used, err := r.WalkColumns(qosShapeProfile, []int{18})
	if err != nil {
		return nil, err
	}
	idx := 1
	if len(used) > 0 {
		m := used[0].Index[0]
		for _, w := range used {
			if w.Index[0] > m {
				m = w.Index[0]
			}
		}
		idx = m + 1
	}
	all := []SetVBAlias{}
	for k := 1; k <= qosQueues; k++ {
		c, b := 0, qosDefCbs
		if k == q {
			c, b = rate, burst
		}
		all = append(all, I(sp(2*k, idx), c), I(sp(2*k+1, idx), b))
	}
	point := []SetVBAlias{I(qosPol(11, ifx), idx)}
	t, err := r.TryForms(qosPortForms(ifx, []Form{
		{"createAndGo with every queue, then the port pointer", [][]SetVBAlias{append([]SetVBAlias{I(sp(18, idx), RowCreateAndGo)}, all...), point}},
		{"createAndGo with the shaped queue, then the port pointer", [][]SetVBAlias{{I(sp(18, idx), RowCreateAndGo), all[2*q-2], all[2*q-1]}, point}},
		{"createAndWait, columns, active, then the port pointer", [][]SetVBAlias{{I(sp(18, idx), RowCreateAndWait)}, all, {I(sp(18, idx), RowActive)}, point}},
	}), func() (bool, error) {
		return IntIs(r.Int(qosPol(11, ifx)), float64(idx)) && IntIs(r.Int(sp(cirCol, idx)), float64(rate)), nil
	}, func() {
		_ = r.qosSetPortRow(ifx, []SetVBAlias{I(qosPol(11, ifx), 0)})
		_ = r.SetVarbinds(I(sp(18, idx), RowDestroy))
	}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["queue"], out["cir"], out["cbs"] = ifx, q, rate, burst
	out["profile"], out["profileRemoved"] = idx, false
	return out, nil
}

func (r *R) qosSetMap(table string, k, q int, what string) error {
	oid := table + ".2." + strconv.Itoa(k)
	if err := r.SetVarbinds(I(oid, q)); err != nil {
		return err
	}
	if !IntIs(r.Int(oid), float64(q)) {
		return Fail("The " + what + " map did not change.")
	}
	return nil
}

// SetCosQueue is setCosQueue: which egress queue a CoS value (0-7) goes to.
func (r *R) SetCosQueue(cos, queue any) (M, error) {
	c, err := qosCheckInt(cos, 0, 7, "The CoS")
	if err != nil {
		return nil, err
	}
	q, err := qosCheckQueue(queue)
	if err != nil {
		return nil, err
	}
	if err := r.qosSetMap(qosCosQueue, c, q, "CoS"); err != nil {
		return nil, err
	}
	return M{"cos": c, "queue": q}, nil
}

// SetDscpQueue is setDscpQueue: which egress queue a DSCP value (0-63) goes to.
func (r *R) SetDscpQueue(dscp, queue any) (M, error) {
	d, err := qosCheckInt(dscp, 0, 63, "The DSCP")
	if err != nil {
		return nil, err
	}
	q, err := qosCheckQueue(queue)
	if err != nil {
		return nil, err
	}
	if err := r.qosSetMap(qosDscpQueue, d, q, "DSCP"); err != nil {
		return nil, err
	}
	return M{"dscp": d, "queue": q}, nil
}

// SetQosDscpOverride turns "Override ingress DSCP" (basic mode) on or off:
// rlQosDscpMutationEnable. The MIB takes true only while the mode is basic
// and the trust is DSCP, so a refusal then is reported as that.
func (r *R) SetQosDscpOverride(on bool) (M, error) {
	want := 2
	if on {
		want = 1
	}
	reads := func() (bool, error) { return IntIs(r.Int(qosCfg(6)), float64(want)), nil }
	if ok, _ := reads(); ok {
		return M{"on": on, "via": "already set", "refused": L{}}, nil
	}
	if on && !(IntIs(r.Int(qosCfg(2)), 2) && IntIs(r.Int(qosCfg(3)), 2)) {
		return nil, Fail("Override ingress DSCP works only in basic mode with the trust set to DSCP.")
	}
	t, err := r.TryForms([]Form{
		{"DscpMutationEnable", [][]SetVBAlias{{I(qosCfg(6), want)}}},
		{"DscpMutationEnable with the row active", [][]SetVBAlias{{I(qosCfg(6), want), I(qosCfg(7), RowActive)}}},
	}, reads, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["on"] = on
	return out, nil
}

// SetQosDscpRemap sets one entry of a DSCP-to-DSCP table: which is
// "override" (the DSCP override table, basic mode: to) or "policed" (out
// of profile DSCP, advanced mode: to is the new DSCP when a policer's
// violate action remarks, exceed when its exceed action does; nil leaves
// that one as it is). One PDU, read back.
func (r *R) SetQosDscpRemap(which, dscp, to, exceed any) (M, error) {
	d, err := qosCheckInt(dscp, 0, 63, "The DSCP")
	if err != nil {
		return nil, err
	}
	table := qosDscpOverride
	switch {
	case jsSame(which, "override"):
	case jsSame(which, "policed"):
		table = qosPolicedDscp
	default:
		return nil, Fail("map must be override or policed.")
	}
	var vbs []SetVBAlias
	want := map[string]int{}
	add := func(v any, col int, what string) error {
		if v == nil {
			return nil
		}
		n, err := qosCheckInt(v, 0, 63, what)
		if err != nil {
			return err
		}
		oid := table + "." + strconv.Itoa(col) + "." + strconv.Itoa(d)
		vbs = append(vbs, I(oid, n))
		want[oid] = n
		return nil
	}
	if err := add(to, 2, "The new DSCP"); err != nil {
		return nil, err
	}
	if table == qosPolicedDscp {
		if err := add(exceed, 3, "The exceed DSCP"); err != nil {
			return nil, err
		}
	}
	if len(vbs) == 0 {
		return nil, Fail("Give the new DSCP.")
	}
	if table == qosPolicedDscp {
		// .253 refuses a remark into another queue: "The re-mapped dscp
		// must be mapped to the same queue as the mapped dscp"
		// (ResourceUnavailable, 13 Dec 2026). Say so before sending.
		q := r.Int(qosDscpQueue + ".2." + strconv.Itoa(d))
		for _, n := range want {
			if p := r.Int(qosDscpQueue + ".2." + strconv.Itoa(n)); q != nil && p != nil && *p != *q {
				return nil, Fail("DSCP " + strconv.Itoa(n) + " goes to queue " + NumStr(*p) + ", DSCP " + strconv.Itoa(d) + " to queue " + NumStr(*q) +
					". The switch remarks only to a DSCP value in the same queue.")
			}
		}
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	for oid, n := range want {
		if !IntIs(r.Int(oid), float64(n)) {
			return nil, Fail("The DSCP map did not change.")
		}
	}
	return M{"map": which, "dscp": d, "to": to, "exceed": exceed}, nil
}

// restoreDscpIdentity puts a DSCP-to-DSCP table's columns back to their
// default, every value to itself; only the entries that differ are written.
func (r *R) restoreDscpIdentity(table string, cols []int) (int, error) {
	cur, err := r.WalkColumns(table, cols)
	if err != nil {
		return 0, err
	}
	vbs := []SetVBAlias{}
	for _, w := range cur {
		if len(w.Index) != 1 {
			continue
		}
		for _, c := range cols {
			if v, ok := qnum(w.Cols[c]).(float64); ok && v != float64(w.Index[0]) {
				vbs = append(vbs, I(table+"."+strconv.Itoa(c)+"."+strconv.Itoa(w.Index[0]), w.Index[0]))
			}
		}
	}
	for i := 0; i < len(vbs); i += 16 {
		if err := r.SetVarbinds(vbs[i:min(len(vbs), i+16)]...); err != nil {
			return 0, err
		}
	}
	return len(vbs), nil
}

// RestoreQosMap is restoreMap: the CoS or DSCP queue map back to the
// switch's defaults, or the DSCP override or out of profile DSCP map back
// to every value mapping to itself; only the entries that differ are written.
func (r *R) RestoreQosMap(which any) (M, error) {
	if jsSame(which, "override") || jsSame(which, "policed") {
		table, cols := qosDscpOverride, []int{2}
		if jsSame(which, "policed") {
			table, cols = qosPolicedDscp, []int{2, 3}
		}
		n, err := r.restoreDscpIdentity(table, cols)
		if err != nil {
			return nil, err
		}
		return M{"map": which, "changed": n}, nil
	}
	if !jsSame(which, "cos") && !jsSame(which, "dscp") {
		return nil, Fail("map must be cos, dscp, override or policed.")
	}
	table, defT := qosCosQueue, qosCosDefault
	if jsSame(which, "dscp") {
		table, defT = qosDscpQueue, qosDscpDefault
	}
	defs, err := r.WalkColumns(defT, []int{1, 2})
	if err != nil {
		return nil, err
	}
	cur, err := r.WalkColumns(table, []int{2})
	if err != nil {
		return nil, err
	}
	now := map[float64]any{}
	for _, w := range cur {
		now[float64(w.Index[0])] = qnum(w.Cols[2])
	}
	vbs := []SetVBAlias{}
	for _, w := range defs {
		k, kok := qnum(w.Cols[1]).(float64)
		q, qok := qnum(w.Cols[2]).(float64)
		if !kok || !qok || q == 0 {
			continue
		}
		if v, ok := now[k]; ok {
			if f, isNum := v.(float64); isNum && f == q {
				continue
			}
		}
		vbs = append(vbs, I(table+".2."+NumStr(k), int(q)))
	}
	for i := 0; i < len(vbs); i += 16 {
		if err := r.SetVarbinds(vbs[i:min(len(vbs), i+16)]...); err != nil {
			return nil, err
		}
	}
	return M{"map": which, "changed": len(vbs)}, nil
}
