package reads

import (
	"regexp"
	"sort"
	"strconv"
)

// The QoS advanced mode writes: aggregate policers, class maps, policy maps,
// the classes in a policy (with what each does to its traffic) and the
// policy bound to a port. Every row is made in one PDU with createAndGo, at
// the index the switch names free (rlQosFreeIndexesTable), and read back.
// Encoded as .253 made the same rows from the CLI (qos-acl-probe, 13 Dec
// 2026, 4.1.9.92); see qos_advanced.go and docs/SWITCH-NOTES.md.

var qosAdvName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$`)

func qosName(v any, what string) (string, error) {
	s := Text(v)
	if !qosAdvName.MatchString(s) {
		return "", Fail(what + " must be 1 to 32 letters, digits, '.', '_' or '-', starting with a letter or digit.")
	}
	return s, nil
}

func qcol(table string, col, ix int) string {
	return table + "." + strconv.Itoa(col) + "." + strconv.Itoa(ix)
}

// qosNames is the name of each row of a table, by index.
func (r *R) qosNames(table string) map[int]string {
	out := map[int]string{}
	for _, w := range noErr(r.WalkColumns(table, []int{2})) {
		out[w.Index[0]] = qtext(w.Cols[2])
	}
	return out
}

func qosNameUsed(names map[int]string, name, what string) error {
	for _, n := range names {
		if n == name {
			return Fail("There is already " + what + " named " + name + ".")
		}
	}
	return nil
}

// qosMade reads a new row back: active, with its name. A row that is there
// but wrong is destroyed, so nothing is left half-made.
func (r *R) qosMade(table string, statusCol, ix int, name string) error {
	if vb := r.GetOne(qcol(table, 2, ix)); vb != nil && r.RowStatusIs(qcol(table, statusCol, ix), RowActive) && qtext(vb.Value) == name {
		return nil
	}
	_ = r.SetVarbinds(I(qcol(table, statusCol, ix), RowDestroy))
	return Fail("The switch took the change but it does not read back.")
}

func (r *R) qosGone(table string, statusCol, ix int, what string) (M, error) {
	if err := r.SetVarbinds(I(qcol(table, statusCol, ix), RowDestroy)); err != nil {
		return nil, err
	}
	if vb := r.GetOne(qcol(table, statusCol, ix)); vb != nil && Number(vb.Value) != 0 {
		return nil, Fail("The switch still has the " + what + ".")
	}
	return M{"index": ix}, nil
}

// qosNeedAdvanced: .253 refuses every write to the policer, class map and
// policy map tables, and turning on the trust of ports with no policy map,
// unless QoS is in advanced mode ("Cannot access policer table while system
// is not in QoS advance mode", qos-advanced, 13 Dec 2026, 4.1.9.92). The app
// does not change the mode for the user: it says so first.
func (r *R) qosNeedAdvanced() error {
	if !IntIs(r.Int(qosCfg(2)), 3) {
		return Fail("Set the QoS mode to Advanced first. The switch changes class maps, policers and policy maps only in advanced mode.")
	}
	return nil
}

func qosIndex(v any, what string) (int, error) { return qosCheckInt(v, 1, 1<<30, what) }

// ---- aggregate policers ----

var qosExceedCode = map[string]int{"none": 1, "drop": 2, "remark": 3}

// AddQosPolicer makes an aggregate policer: a rate (kb/s) and burst (bytes)
// shared by every class that uses it, and what happens to traffic over it
// (send anyway, drop, or remark its DSCP by the out of profile DSCP map).
func (r *R) AddQosPolicer(name, cir, cbs, exceed any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	n, err := qosName(name, "The policer name")
	if err != nil {
		return nil, err
	}
	c, err := qosCheckInt(cir, 3, 57982058, "The rate (kb/s)")
	if err != nil {
		return nil, err
	}
	b, err := qosCheckInt(cbs, 3000, 19173960, "The burst size (bytes)")
	if err != nil {
		return nil, err
	}
	act, ok := qosExceedCode[Text(exceed)]
	if !ok {
		return nil, Fail("Over the rate must be none, drop or remark.")
	}
	if err := qosNameUsed(r.qosNames(qosPolicer), n, "a policer"); err != nil {
		return nil, err
	}
	ix, err := r.qosFree(7)
	if err != nil {
		return nil, err
	}
	col := func(c int) string { return qcol(qosPolicer, c, ix) }
	if err := r.SetVarbinds(OCT(col(2), n), I(col(3), 2), G(col(4), c), G(col(5), b), I(col(6), act), I(col(8), RowCreateAndGo)); err != nil {
		return nil, err
	}
	if err := r.qosMade(qosPolicer, 8, ix, n); err != nil {
		return nil, err
	}
	return M{"index": ix, "name": n}, nil
}

// DeleteQosPolicer removes a policer no class uses.
func (r *R) DeleteQosPolicer(index any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	ix, err := qosIndex(index, "The policer")
	if err != nil {
		return nil, err
	}
	for _, w := range noErr(r.WalkColumns(qosClassMap, []int{2, 6})) {
		if p, ok := qnum(w.Cols[6]).(float64); ok && int(p) == ix {
			return nil, Fail("The class map " + qtext(w.Cols[2]) + " uses this policer. Take it out of that class first.")
		}
	}
	return r.qosGone(qosPolicer, 8, ix, "policer")
}

// ---- class maps ----

var qosMatchCols = []int{7, 8, 14}

// AddQosClass makes a class map: the traffic one to three ACLs match, all of
// them (match all) or any one.
func (r *R) AddQosClass(name any, acls any, matchAll any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	n, err := qosName(name, "The class map name")
	if err != nil {
		return nil, err
	}
	list, _ := acls.([]any)
	if len(list) < 1 || len(list) > len(qosMatchCols) {
		return nil, Fail("A class map matches 1 to 3 ACLs.")
	}
	byName := map[string]int{}
	for ix, nm := range r.qosNames(qosAclT) {
		byName[nm] = ix
	}
	var match []int
	for _, a := range list {
		ix, ok := byName[Text(a)]
		if !ok {
			return nil, Fail("The switch has no ACL named " + Text(a) + ".")
		}
		match = append(match, ix)
	}
	if err := qosNameUsed(r.qosNames(qosClassMap), n, "a class map"); err != nil {
		return nil, err
	}
	ix, err := r.qosFree(5)
	if err != nil {
		return nil, err
	}
	col := func(c int) string { return qcol(qosClassMap, c, ix) }
	typ := 2
	if Truthy(matchAll) {
		typ = 1
	}
	vbs := []SetVBAlias{OCT(col(2), n), I(col(3), typ), I(col(4), 1)}
	for i, m := range match {
		vbs = append(vbs, I(col(qosMatchCols[i]), m))
	}
	vbs = append(vbs, I(col(13), RowCreateAndGo))
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	if err := r.qosMade(qosClassMap, 13, ix, n); err != nil {
		return nil, err
	}
	return M{"index": ix, "name": n}, nil
}

// qosMembers is every class-in-policy row: its index, class and policy.
type qosMember struct {
	index         string
	prio          int
	class, policy int
}

func (r *R) qosMembers() []qosMember {
	var out []qosMember
	for _, w := range noErr(r.WalkColumns(qosPolicyClass, []int{2, 3})) {
		cl, ok1 := qnum(w.Cols[2]).(float64)
		po, ok2 := qnum(w.Cols[3]).(float64)
		if ok1 && ok2 && len(w.Index) > 0 {
			out = append(out, qosMember{joinInts(w.Index, "."), w.Index[0], int(cl), int(po)})
		}
	}
	return out
}

// DeleteQosClass removes a class map that no policy map holds.
func (r *R) DeleteQosClass(index any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	ix, err := qosIndex(index, "The class map")
	if err != nil {
		return nil, err
	}
	for _, m := range r.qosMembers() {
		if m.class == ix {
			return nil, Fail("A policy map holds this class map. Take it out of the policy map first.")
		}
	}
	return r.qosGone(qosClassMap, 13, ix, "class map")
}

// ---- policy maps ----

// AddQosPolicy makes an empty policy map.
func (r *R) AddQosPolicy(name any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	n, err := qosName(name, "The policy map name")
	if err != nil {
		return nil, err
	}
	if err := qosNameUsed(r.qosNames(qosPolicyMap), n, "a policy map"); err != nil {
		return nil, err
	}
	ix, err := r.qosFree(6)
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(OCT(qcol(qosPolicyMap, 2, ix), n), I(qcol(qosPolicyMap, 3, ix), RowCreateAndGo)); err != nil {
		return nil, err
	}
	if err := r.qosMade(qosPolicyMap, 3, ix, n); err != nil {
		return nil, err
	}
	return M{"index": ix, "name": n}, nil
}

// DeleteQosPolicy removes a policy map bound to no port, with the class
// maps it holds taken out of it first (the class maps stay).
func (r *R) DeleteQosPolicy(index any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	ix, err := qosIndex(index, "The policy map")
	if err != nil {
		return nil, err
	}
	if r.RowStatusIs(qcol(qosPolicyMap, 4, ix), 1) {
		return nil, Fail("A port uses this policy map. Unbind it from the port first.")
	}
	for _, m := range r.qosMembers() {
		if m.policy == ix {
			if _, err := r.RemoveQosPolicyClass(ix, m.class); err != nil {
				return nil, err
			}
		}
	}
	return r.qosGone(qosPolicyMap, 3, ix, "policy map")
}

// ---- the classes in a policy map ----

var qosActionCode = map[string]int{"none": 1, "set-dscp": 3, "set-queue": 4, "set-cos": 5, "trust": 6}

// qosActionValue checks the value an action sets.
func qosActionValue(action string, v any) (int, error) {
	switch action {
	case "set-dscp":
		return qosCheckInt(v, 0, 63, "The DSCP value")
	case "set-queue":
		return qosCheckQueue(v)
	case "set-cos":
		return qosCheckInt(v, 0, 7, "The CoS value")
	}
	return 0, nil
}

// SetQosPolicyClass puts a class map in a policy map (last, after the ones
// it holds), or changes what it does there: its action and value, and the
// aggregate policer it goes through (0 for none). .253 keeps the action on
// the class map row itself, so a class map is in one policy map at most.
func (r *R) SetQosPolicyClass(policy, class, action, value, policer any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	po, err := qosIndex(policy, "The policy map")
	if err != nil {
		return nil, err
	}
	cl, err := qosIndex(class, "The class map")
	if err != nil {
		return nil, err
	}
	act, ok := qosActionCode[Text(action)]
	if !ok {
		return nil, Fail("The action must be none, set-dscp, set-queue, set-cos or trust.")
	}
	val, err := qosActionValue(Text(action), value)
	if err != nil {
		return nil, err
	}
	pol := 0
	if policer != nil && !jsSame(policer, "") && Number(policer) != 0 {
		if pol, err = qosIndex(policer, "The policer"); err != nil {
			return nil, err
		}
		if !IntIs(r.Int(qcol(qosPolicer, 3, pol)), 2) {
			return nil, Fail("There is no aggregate policer " + strconv.Itoa(pol) + ".")
		}
	}
	if !r.RowStatusIs(qcol(qosPolicyMap, 3, po), RowActive) {
		return nil, Fail("There is no policy map " + strconv.Itoa(po) + ".")
	}
	if !r.RowStatusIs(qcol(qosClassMap, 13, cl), RowActive) {
		return nil, Fail("There is no class map " + strconv.Itoa(cl) + ".")
	}
	member, last := false, 0
	for _, m := range r.qosMembers() {
		if m.class == cl && m.policy != po {
			return nil, Fail("Another policy map holds this class map. A class map can be in one policy map only.")
		}
		if m.class == cl {
			member = true
		}
		if m.policy == po && m.prio > last {
			last = m.prio
		}
	}
	col := func(c int) string { return qcol(qosClassMap, c, cl) }
	old := []SetVBAlias{I(col(4), orInt(r.Int(col(4)), 1)), I(col(5), orInt(r.Int(col(5)), 0)), I(col(6), orInt(r.Int(col(6)), 0))}
	if err := r.SetVarbinds(I(col(4), act), I(col(5), val), I(col(6), pol)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(col(4)), float64(act)) || !IntIs(r.Int(col(6)), float64(pol)) {
		_ = r.SetVarbinds(old...)
		return nil, Fail("The switch took the change but it does not read back.")
	}
	out := M{"policy": po, "class": cl, "action": Text(action), "value": val, "policer": pol}
	if member {
		return out, nil
	}
	// The row's index is the class's priority in the policy, then the class
	// map (as the MIB describes it); .253's own rows had the class and the
	// policy map at the same index, so the policy map form is tried second.
	prio := strconv.Itoa(last + 1)
	row := func(ix string) [][]SetVBAlias {
		c := func(n int) string { return qosPolicyClass + "." + strconv.Itoa(n) + "." + ix }
		return [][]SetVBAlias{{I(c(2), cl), I(c(3), po), I(c(4), RowCreateAndGo)}}
	}
	tried, err := r.TryForms([]Form{
		{Name: "priority.class", Steps: row(prio + "." + strconv.Itoa(cl))},
		{Name: "priority.policy", Steps: row(prio + "." + strconv.Itoa(po))},
	}, func() (bool, error) {
		for _, m := range r.qosMembers() {
			if m.class == cl && m.policy == po {
				return true, nil
			}
		}
		return false, nil
	}, func() {
		for _, ix := range []string{prio + "." + strconv.Itoa(cl), prio + "." + strconv.Itoa(po)} {
			if vb := r.GetOne(qosPolicyClass + ".4." + ix); vb != nil && Number(vb.Value) != 0 {
				_ = r.SetVarbinds(I(qosPolicyClass+".4."+ix, RowDestroy))
			}
		}
	}, false)
	if err != nil {
		_ = r.SetVarbinds(old...)
		return nil, err
	}
	for k, v := range tried.M() {
		out[k] = v
	}
	return out, nil
}

func orInt(p *float64, def int) int {
	if p == nil {
		return def
	}
	return int(*p)
}

// RemoveQosPolicyClass takes a class map out of a policy map and clears what
// it did there (no action, no policer); the class map stays.
func (r *R) RemoveQosPolicyClass(policy, class any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	po, err := qosIndex(policy, "The policy map")
	if err != nil {
		return nil, err
	}
	cl, err := qosIndex(class, "The class map")
	if err != nil {
		return nil, err
	}
	for _, m := range r.qosMembers() {
		if m.class != cl || m.policy != po {
			continue
		}
		if err := r.SetVarbinds(I(qosPolicyClass+".4."+m.index, RowDestroy)); err != nil {
			return nil, err
		}
		_ = r.SetVarbinds(I(qcol(qosClassMap, 4, cl), 1), I(qcol(qosClassMap, 6, cl), 0))
		for _, x := range r.qosMembers() {
			if x.class == cl && x.policy == po {
				return nil, Fail("The switch still has the class map in the policy map.")
			}
		}
		return M{"policy": po, "class": cl}, nil
	}
	return nil, Fail("The policy map does not hold this class map.")
}

// ---- binding ----

// BindQosPolicy sets the policy map a port applies to traffic coming in
// (rlQosIfPolicyMapPointerIn), or none with policy 0.
func (r *R) BindQosPolicy(port, policy any) (M, error) {
	if err := r.qosNeedAdvanced(); err != nil {
		return nil, err
	}
	ifx, err := qosCheckInt(port, 1, 1<<20, "The port")
	if err != nil {
		return nil, err
	}
	po := 0
	if Number(policy) != 0 {
		if po, err = qosIndex(policy, "The policy map"); err != nil {
			return nil, err
		}
		if !r.RowStatusIs(qcol(qosPolicyMap, 3, po), RowActive) {
			return nil, Fail("There is no policy map " + strconv.Itoa(po) + ".")
		}
	}
	tried, err := r.TryForms([]Form{
		{Name: "PolicyMapPointerIn", Steps: [][]SetVBAlias{{I(qosPol(3, ifx), po)}}},
		{Name: "PolicyMapPointerIn with the row active", Steps: qosWithActive(ifx, [][]SetVBAlias{{I(qosPol(3, ifx), po)}})},
	}, func() (bool, error) { return IntIs(r.Int(qosPol(3, ifx)), float64(po)), nil }, nil, false)
	if err != nil {
		return nil, err
	}
	return mergeM(M{"port": ifx, "policy": po}, tried.M()), nil
}

func mergeM(a, b M) M {
	for k, v := range b {
		a[k] = v
	}
	return a
}

// SetQosPortsTrusted is the advanced mode default for ports with no policy
// map: trusted (they keep the marks frames carry) or not.
func (r *R) SetQosPortsTrusted(on bool) (M, error) {
	v := 2
	if on {
		v = 1
		if err := r.qosNeedAdvanced(); err != nil {
			return nil, err
		}
	}
	if err := r.SetVarbinds(I(qosCfg(5), v)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(qosCfg(5)), float64(v)) {
		return nil, Fail("The switch took the change but it does not read back.")
	}
	return M{"on": on}, nil
}

// qosAclList is the ACLs a class map can match, sorted by name, and each
// ACL's name by index.
func (r *R) qosAclList() (L, map[int]string) {
	type acl struct {
		ix   int
		name string
		kind any
	}
	var list []acl
	names := map[int]string{}
	kinds := map[int]string{1: "mac", 2: "ip", 3: "ipv6"}
	for _, w := range noErr(r.WalkColumns(qosAclT, []int{2, 3})) {
		list = append(list, acl{w.Index[0], qtext(w.Cols[2]), enumOrNil(kinds, qnum(w.Cols[3]))})
		names[w.Index[0]] = qtext(w.Cols[2])
	}
	sort.Slice(list, func(i, j int) bool { return list[i].name < list[j].name })
	out := L{}
	for _, a := range list {
		out = append(out, M{"index": a.ix, "name": a.name, "type": a.kind})
	}
	return out, names
}
