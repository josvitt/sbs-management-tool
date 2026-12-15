package reads

import "sort"

// switch-phonepower.js writes: the PoE settings, the voice policy mode and
// the LLDP-MED network policies.

var apps = []string{"voice", "voiceSignaling", "guestVoice", "guestVoiceSignaling", "softPhoneVoice", "videoconferencing", "streamingVideo", "videoSignaling"}

func appCode(name string) int {
	for i, a := range apps {
		if a == name {
			return i + 1
		}
	}
	return 0
}

// jsSame is === between two answer values (numbers compared as numbers).
func jsSame(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case int, int64, float64:
		switch b.(type) {
		case int, int64, float64:
			return Number(a) == Number(b)
		}
	}
	return false
}

func wholeIn(v any, lo, hi float64, what string) (int, error) { return wholeNumber(v, what, lo, hi) }

// SetPoeMain is setPoeMain: one group's mode ('port', 'class', 'max'),
// legacy detection and usage threshold (1..99); the read-back decides.
func (r *R) SetPoeMain(group any, p map[string]any) (M, error) {
	gv := group
	if gv == nil {
		gv = 1.0
	}
	g, err := wholeIn(gv, 1, 8, "The PoE group")
	if err != nil {
		return nil, err
	}
	var vbs []SetVBAlias
	type kv struct {
		k string
		v any
	}
	var want []kv
	if p["mode"] != nil {
		v := -1
		for k, name := range poeMode {
			if jsSame(name, p["mode"]) {
				v = k
			}
		}
		if v < 0 {
			return nil, Fail("mode must be port, class or max.")
		}
		vbs = append(vbs, I(rlPse+".6."+itoa(g), v))
		want = append(want, kv{"mode", p["mode"]})
	}
	if p["legacy"] != nil {
		v := 1
		if Truthy(p["legacy"]) {
			v = 0
		}
		vbs = append(vbs, I(rlPse+".10."+itoa(g), v))
		want = append(want, kv{"legacy", Truthy(p["legacy"])})
	}
	if p["traps"] != nil {
		vbs = append(vbs, I(pseNotify+".2."+itoa(g), tv(Truthy(p["traps"]))))
		want = append(want, kv{"traps", Truthy(p["traps"])})
	}
	if p["thresholdPct"] != nil {
		t, err := wholeIn(p["thresholdPct"], 1, 99, "The usage threshold")
		if err != nil {
			return nil, err
		}
		vbs = append(vbs, I(pseT+".5."+itoa(g), t))
		want = append(want, kv{"thresholdPct", Number(p["thresholdPct"])})
	}
	if len(vbs) == 0 {
		return nil, Fail("Nothing to change.")
	}
	each := make([][]SetVBAlias, len(vbs))
	for i, vb := range vbs {
		each[i] = []SetVBAlias{vb}
	}
	t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{vbs}}, {"one setting a SET", each}}, func() (bool, error) {
		list, err := r.readPoeMain()
		if err != nil {
			return false, err
		}
		now := M{}
		for _, x := range list {
			if Number(x.(M)["group"]) == float64(g) {
				now = x.(M)
				break
			}
		}
		for _, w := range want {
			if !jsSame(now[w.k], w.v) {
				return false, nil
			}
		}
		return true, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["group"] = g
	for _, w := range want {
		out[w.k] = w.v
	}
	return out, nil
}

// SetVoiceAuto is setVoiceAuto.
func (r *R) SetVoiceAuto(auto bool) (M, error) {
	v := 0
	if auto {
		v = 1
	}
	if err := r.SetVarbinds(I(medVoiceMode, v)); err != nil {
		return nil, err
	}
	s, err := r.GetScalars([]KV{{"voiceMode", medVoiceMode}}, 0)
	if err != nil {
		return nil, err
	}
	var now any
	if s["voiceMode"] != nil {
		now = Number(s["voiceMode"]) == 1
	}
	if now != auto {
		w := "manual"
		if now == true {
			w = "auto"
		}
		return nil, Fail("The switch took the change but reads back " + w + ".")
	}
	return M{"voiceAuto": now}, nil
}

type policy struct {
	number, vlan, priority, dscp int
	app                          string
	tagged                       bool
	ports                        []float64
}

func (x policy) m() M {
	ports := L{}
	for _, p := range x.ports {
		ports = append(ports, p)
	}
	return M{"number": x.number, "app": x.app, "vlan": x.vlan, "priority": x.priority, "dscp": x.dscp, "tagged": x.tagged, "ports": ports}
}

func checkPolicy(o map[string]any) (policy, error) {
	var x policy
	var err error
	if x.number, err = wholeIn(o["number"], 1, 32, "The policy number"); err != nil {
		return x, err
	}
	app, _ := o["app"].(string)
	if appCode(app) == 0 {
		return x, Fail("app must be one of voice, voiceSignaling, guestVoice, guestVoiceSignaling, softPhoneVoice, videoconferencing, streamingVideo, videoSignaling.")
	}
	x.app = app
	or0 := func(v any) any {
		if v == nil {
			return 0.0
		}
		return v
	}
	if x.vlan, err = wholeIn(or0(o["vlan"]), 0, 4094, "The VLAN"); err != nil {
		return x, err
	}
	if x.priority, err = wholeIn(or0(o["priority"]), 0, 7, "The priority"); err != nil {
		return x, err
	}
	if x.dscp, err = wholeIn(or0(o["dscp"]), 0, 63, "The DSCP value"); err != nil {
		return x, err
	}
	x.tagged = Truthy(o["tagged"])
	seen := map[float64]bool{}
	list, _ := o["ports"].([]any)
	for _, p := range list {
		n := Number(p)
		if p == nil {
			n = 0
		}
		if !seen[n] {
			seen[n] = true
			x.ports = append(x.ports, n)
		}
	}
	sort.Float64s(x.ports)
	return x, nil
}

func (r *R) checkVoiceManual(x policy) error {
	if x.app != "voice" {
		return nil
	}
	s, err := r.GetScalars([]KV{{"voiceMode", medVoiceMode}}, 0)
	if err == nil && s["voiceMode"] != nil && Number(s["voiceMode"]) == 1 {
		return Fail("A voice policy must be made with the voice policy from the voice VLAN turned off.")
	}
	return nil
}

func portsAny(ps []float64) []any {
	out := make([]any, len(ps))
	for i, p := range ps {
		out[i] = p
	}
	return out
}

func (x policy) columns() ([]SetVBAlias, error) {
	c := func(n, v int) SetVBAlias { return I(medPolicy+"."+itoa(n)+"."+itoa(x.number), v) }
	buf, err := EncodePortList(portsAny(x.ports))
	if err != nil {
		return nil, err
	}
	return []SetVBAlias{c(2, appCode(x.app)), c(3, x.vlan), c(4, x.priority), c(5, x.dscp), c(7, tv(x.tagged)), OCT(medPolicy+".8."+itoa(x.number), buf)}, nil
}

func samePolicy(now M, x policy) bool {
	if now == nil || now["app"] != x.app || !jsSame(now["vlan"], x.vlan) || !jsSame(now["priority"], x.priority) ||
		!jsSame(now["dscp"], x.dscp) || now["tagged"] != x.tagged || now["active"] == false {
		return false
	}
	ports, _ := now["ports"].(L)
	if len(ports) != len(x.ports) {
		return false
	}
	for i, p := range ports {
		if Number(p) != x.ports[i] {
			return false
		}
	}
	return true
}

func (r *R) policyNumbered(n int) (M, error) {
	list, err := r.readPolicies()
	if err != nil {
		return nil, err
	}
	for _, q := range list {
		if Number(q.(M)["number"]) == float64(n) {
			return q.(M), nil
		}
	}
	return nil, nil
}

// AddPolicy is addPolicy: the MIB's way first (every column and
// createAndGo), then createAndWait, the columns and active. The read-back
// decides; a form that fails is destroyed before the next.
func (r *R) AddPolicy(p map[string]any) (M, error) {
	x, err := checkPolicy(p)
	if err != nil {
		return nil, err
	}
	if err := r.checkVoiceManual(x); err != nil {
		return nil, err
	}
	rs := func(v int) SetVBAlias { return I(medPolicy+".9."+itoa(x.number), v) }
	existing, err := r.policyNumbered(x.number)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, Fail("Policy " + itoa(x.number) + " already exists.")
	}
	cols, err := x.columns()
	if err != nil {
		return nil, err
	}
	t, err := r.TryForms([]Form{
		{"createAndGo with every column", [][]SetVBAlias{append(append([]SetVBAlias{}, cols...), rs(RowCreateAndGo))}},
		{"createAndWait, the columns, then active", [][]SetVBAlias{{rs(RowCreateAndWait)}, cols, {rs(RowActive)}}},
		{"createAndGo, then the columns", [][]SetVBAlias{{rs(RowCreateAndGo)}, cols}},
	}, func() (bool, error) {
		now, err := r.policyNumbered(x.number)
		return err == nil && samePolicy(now, x), err
	}, r.UndoPDU(rs(RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["policy"] = x.m()
	return out, nil
}

// ChangePolicy is changePolicy: for a policy on a port, its ports off
// first (the form .253 took). The read-back decides.
func (r *R) ChangePolicy(p map[string]any) (M, error) {
	x, err := checkPolicy(p)
	if err != nil {
		return nil, err
	}
	if err := r.checkVoiceManual(x); err != nil {
		return nil, err
	}
	before, err := r.policyNumbered(x.number)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return nil, Fail("Policy " + itoa(x.number) + " does not exist.")
	}
	rs := func(v int) SetVBAlias { return I(medPolicy+".9."+itoa(x.number), v) }
	noPorts := OCT(medPolicy+".8."+itoa(x.number), []byte{})
	cols, err := x.columns()
	if err != nil {
		return nil, err
	}
	values, ports := cols[:len(cols)-1], cols[len(cols)-1]
	// The undo: the columns as they were, one SET each; one whose value the
	// switch did not report is not sent (net-snmp cannot encode it).
	c := func(n int, v any) *SetVBAlias {
		if v == nil {
			return nil
		}
		vb := I(medPolicy+"."+itoa(n)+"."+itoa(x.number), int(Number(v)))
		return &vb
	}
	var undo []*SetVBAlias
	var app any
	if a, ok := before["app"].(string); ok {
		app = float64(appCode(a))
	}
	undo = append(undo, c(2, app), c(3, before["vlan"]), c(4, before["priority"]), c(5, before["dscp"]), c(7, float64(tv(Truthy(before["tagged"])))))
	var bp []any
	if l, ok := before["ports"].(L); ok {
		bp = l
	}
	if buf, err := EncodePortList(bp); err == nil {
		vb := OCT(medPolicy+".8."+itoa(x.number), buf)
		undo = append(undo, &vb)
	}
	forms := []Form{
		{"one PDU", [][]SetVBAlias{cols}},
		{"notInService, the columns, then active", [][]SetVBAlias{{rs(RowNotInService)}, cols, {rs(RowActive)}}},
		{"ports off, the values, then the ports", [][]SetVBAlias{{noPorts}, values, {ports}}},
		{"ports off and notInService, the values, active, then the ports", [][]SetVBAlias{{noPorts}, {rs(RowNotInService)}, values, {rs(RowActive)}, {ports}}},
	}
	if len(bp) > 0 {
		forms = append([]Form{forms[2]}, append(forms[:2:2], forms[3])...)
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		now, err := r.policyNumbered(x.number)
		return err == nil && samePolicy(now, x), err
	}, func() {
		for _, vb := range undo {
			if vb != nil {
				_ = r.SetVarbinds(*vb)
			}
		}
		_ = r.SetVarbinds(rs(RowActive))
	}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["policy"] = x.m()
	return out, nil
}

// DeletePolicy is deletePolicy: for a policy on a port, its ports off
// first. The read-back decides.
func (r *R) DeletePolicy(number any) (M, error) {
	n, err := wholeIn(number, 1, 32, "The policy number")
	if err != nil {
		return nil, err
	}
	rs := func(v int) SetVBAlias { return I(medPolicy+".9."+itoa(n), v) }
	noPorts := OCT(medPolicy+".8."+itoa(n), []byte{})
	before, err := r.policyNumbered(n)
	if err != nil {
		return nil, err
	}
	if before == nil {
		return M{"number": n, "deleted": true, "via": "not there", "refused": L{}}, nil
	}
	forms := []Form{
		{"destroy", [][]SetVBAlias{{rs(RowDestroy)}}},
		{"ports off, then destroy", [][]SetVBAlias{{noPorts}, {rs(RowDestroy)}}},
		{"notInService, then destroy", [][]SetVBAlias{{rs(RowNotInService)}, {rs(RowDestroy)}}},
		{"ports off, notInService, then destroy", [][]SetVBAlias{{noPorts}, {rs(RowNotInService)}, {rs(RowDestroy)}}},
	}
	bp, _ := before["ports"].(L)
	if len(bp) > 0 {
		forms = []Form{forms[1], forms[0], forms[2], forms[3]}
	}
	t, err := r.TryForms(forms, func() (bool, error) {
		now, err := r.policyNumbered(n)
		return err == nil && now == nil, err
	}, func() {
		_ = r.SetVarbinds(rs(RowActive))
		if buf, err := EncodePortList(bp); err == nil {
			_ = r.SetVarbinds(OCT(medPolicy+".8."+itoa(n), buf))
		}
	}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["number"], out["deleted"] = n, true
	return out, nil
}
