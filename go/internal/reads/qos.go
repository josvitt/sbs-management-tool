package reads

import (
	"math"
	"strconv"
	"unicode/utf16"
)

// switch-qos.js readQos.

var (
	qosModeCfg      = V + ".88.46.1"
	qosIfPolicy     = V + ".88.13.1"
	qosQueueProfile = V + ".88.22.1"
	qosShapeProfile = V + ".88.23.1"
	qosCosQueue     = V + ".88.17.1"
	qosDscpQueue    = V + ".88.18.1"
	qosCosDefault   = V + ".88.29.1"
	qosDscpDefault  = V + ".88.33.1"
	qosDscpOverride = V + ".88.15.1" // rlQosDscpMutationTable: in DSCP -> new DSCP
	qosPolicedDscp  = V + ".88.16.1" // rlQosDscpRemarkTable: in DSCP -> violate (.2), exceed (.3)

	qosMode  = map[int]string{1: "disable", 2: "basic", 3: "advanced"}
	qosTrust = map[int]string{1: "cos", 2: "dscp", 3: "cos-dscp"}
)

// qnum is null for bytes and for what is not a finite number.
func qnum(v any) any {
	if v == nil {
		return nil
	}
	if s, ok := v.(string); ok && s == "" {
		return nil
	}
	if _, ok := v.([]byte); ok {
		return nil
	}
	f, _ := dnum(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return f
}

func qnumIs(v any, n float64) bool { f, ok := qnum(v).(float64); return ok && f == n }

func orZero(v any) any {
	if f, ok := v.(float64); ok && f != 0 {
		return f
	}
	return 0.0
}

func qtext(v any) string {
	if v == nil {
		return ""
	}
	return String(v)
}

func seq(from, n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = from + i
	}
	return out
}

func shapeQueues(cols map[int]any) L {
	out := L{}
	for k := 0; k < 8; k++ {
		out = append(out, M{"queue": k + 1, "cir": orZero(qnum(cols[2+2*k])), "cbs": orZero(qnum(cols[3+2*k]))})
	}
	return out
}

func nameOfIndex(index []int) string {
	if len(index) < 2 {
		return ""
	}
	u := make([]uint16, len(index)-1)
	for i, x := range index[1:] {
		u[i] = uint16(x)
	}
	return string(utf16.Decode(u))
}

func enumOrNil(m map[int]string, v any) any {
	f, ok := v.(float64)
	if !ok || f != math.Trunc(f) {
		return nil
	}
	if s, ok := m[int(f)]; ok {
		return s
	}
	return nil
}

// ReadQos is readQos: everything the QoS panel shows.
func (r *R) ReadQos() (any, error) {
	cfgRows := noErr(r.WalkColumns(qosModeCfg, []int{2, 3, 4, 5, 6, 7}))
	// Trust and the shapers are set on a port or a port channel, as the
	// switch's web page offers them; the rate limit is the storm control
	// row, which only a front-panel port has.
	ifs, err := r.PortsAndLags()
	if err != nil {
		ifs = []int{}
	}
	var pk, rk, ck []string
	for _, i := range ifs {
		pk, ck = append(pk, strconv.Itoa(i)+".2"), append(ck, strconv.Itoa(i))
		if i < 1000 {
			rk = append(rk, strconv.Itoa(i)+".6")
		}
	}
	policy := noErr(r.GetRows(qosIfPolicy, []int{3, 5, 6, 7, 8, 10, 11}, pk))
	coses := noErr(r.GetRows(portDefaultCos[:len(portDefaultCos)-2], []int{1}, ck))
	rates := noErr(r.GetRows(storm, []int{2, 5}, rk))
	shapes := noErr(r.WalkColumns(qosShapeProfile, seq(2, 17)))
	profiles := noErr(r.WalkColumns(qosQueueProfile, seq(2, 16)))
	cos := noErr(r.WalkColumns(qosCosQueue, []int{2}))
	dscp := noErr(r.WalkColumns(qosDscpQueue, []int{2}))
	cosDef := noErr(r.WalkColumns(qosCosDefault, []int{1, 2}))
	dscpDef := noErr(r.WalkColumns(qosDscpDefault, []int{1, 2}))
	override := noErr(r.WalkColumns(qosDscpOverride, []int{2}))
	policed := noErr(r.WalkColumns(qosPolicedDscp, []int{2, 3}))

	shapeBy := map[int]L{}
	for _, w := range shapes {
		shapeBy[w.Index[0]] = shapeQueues(w.Cols)
	}
	rateBy, burstBy := map[int]any{}, map[int]any{}
	for _, w := range rates {
		rateBy[w.Index[0]], burstBy[w.Index[0]] = qnum(w.Cols[2]), qnum(w.Cols[5])
	}
	cosBy := map[int]any{}
	for _, w := range coses {
		cosBy[w.Index[0]] = qnum(w.Cols[1])
	}
	ports := L{}
	for _, w := range policy {
		c, ifIndex := w.Cols, w.Index[0]
		ptr := orZero(qnum(c[11])).(float64)
		var rate, qs, prof any
		if v, ok := rateBy[ifIndex]; ok {
			rate = v
		}
		if t := qtext(c[10]); t != "" {
			prof = t
		}
		if ptr != 0 {
			list := L{}
			if ptr == math.Trunc(ptr) {
				for _, q := range shapeBy[int(ptr)] {
					if cir, _ := q.(M)["cir"].(float64); cir > 0 {
						list = append(list, q)
					}
				}
			}
			qs = M{"profile": ptr, "queues": list}
		}
		ports = append(ports, M{
			"ifIndex": ifIndex, "defaultCos": cosBy[ifIndex], "trust": qnumIs(c[5], 2),
			"shaper":       M{"on": qnumIs(c[6], 2), "cir": orZero(qnum(c[7])), "cbs": orZero(qnum(c[8]))},
			"rateLimit":    rate,
			"rateBurst":    burstBy[ifIndex],
			"queueProfile": prof,
			"queueShaper":  qs,
			"policyIn":     int(orZero(qnum(c[3])).(float64)),
		})
	}
	mapOf := func(rows, defs []Row, field string) L {
		d := map[float64]any{}
		for _, w := range defs {
			if k, ok := qnum(w.Cols[1]).(float64); ok {
				d[k] = qnum(w.Cols[2])
			}
		}
		out := L{}
		for _, w := range rows {
			var def any
			if v, ok := d[float64(w.Index[0])]; ok {
				def = v
			}
			out = append(out, M{field: w.Index[0], "queue": qnum(w.Cols[2]), "default": def})
		}
		return out
	}
	sched := L{}
	for _, w := range profiles {
		qs := L{}
		for k := 0; k < 8; k++ {
			t := "ef"
			if qnumIs(w.Cols[2+2*k], 2) {
				t = "wrr"
			}
			qs = append(qs, M{"queue": k + 1, "type": t, "weight": qnum(w.Cols[3+2*k])})
		}
		sched = append(sched, M{"name": nameOfIndex(w.Index), "queues": qs})
	}
	shapeProfiles := L{}
	for _, w := range shapes {
		shapeProfiles = append(shapeProfiles, M{"index": w.Index[0], "queues": shapeBy[w.Index[0]]})
	}
	var mode, basic, adv, overrideOn, advTrusted any
	if len(cfgRows) > 0 {
		c := cfgRows[0].Cols
		mode, basic, adv = enumOrNil(qosMode, qnum(c[2])), enumOrNil(qosTrust, qnum(c[3])), enumOrNil(qosTrust, qnum(c[4]))
		overrideOn, advTrusted = truthOrNil(c[6]), truthOrNil(c[5])
	}
	return M{
		"mode": mode, "basicTrust": basic, "advancedTrust": adv,
		"dscpOverride": overrideOn, "advancedPortsTrusted": advTrusted,
		"ports": ports, "shapeProfiles": shapeProfiles, "scheduling": sched,
		"cosMap": mapOf(cos, cosDef, "cos"), "dscpMap": mapOf(dscp, dscpDef, "dscp"),
		"dscpOverrideMap": dscpRemaps(override, 2, "to"),
		"policedDscpMap":  dscpRemaps(policed, 2, "violate", 3, "exceed"),
		"iscsi":           r.readIscsi(),
		"advanced":        r.readQosAdvanced(ports),
		"tcpCongestion":   r.readTcpCongestion(),
		"vlanRates":       r.readVlanRates(),
	}, nil
}

// truthOrNil is a TruthValue (1 true, 2 false) as a bool, or nil.
func truthOrNil(v any) any {
	switch {
	case qnumIs(v, 1):
		return true
	case qnumIs(v, 2):
		return false
	}
	return nil
}

// dscpRemaps is a DSCP-indexed map table (the override and the out of
// profile tables) as one entry a DSCP value: {dscp, <name>: new DSCP, ...}
// for each column/name pair. Every value maps to itself by default.
func dscpRemaps(rows []Row, colNames ...any) L {
	out := L{}
	for _, w := range rows {
		if len(w.Index) != 1 {
			continue
		}
		m := M{"dscp": w.Index[0]}
		for i := 0; i+1 < len(colNames); i += 2 {
			m[colNames[i+1].(string)] = qnum(w.Cols[colNames[i].(int)])
		}
		out = append(out, m)
	}
	return out
}
