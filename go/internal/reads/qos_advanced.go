package reads

import "strconv"

// QoS advanced mode (CISCOSB-qosclimib): class maps, policers, policy maps
// and the classes in each, and the policy bound to each port. Decoded from
// the rows .253 made for `qos-acl-probe` (13 Dec 2026, firmware 4.1.9.92):
// `class-map sbs-probe-c` / `match access-group sbs-probe-ip` made class
// map row 5 with Match1 the ACL's index (rlQosAclTable); `set dscp 10` and
// `police 1000 4096 exceed-action drop` inside the policy's class went on
// that class map row (Action 3, MarkValue 10, Policer 3), the police line
// making a single policer "Policer-cm-5" (row 3); `qos aggregate-policer`
// made an aggregate policer row; the policy map got row 5 and the class
// joined it through rlQosPolicyClassPriorityRefTable (class .2, policy .3);
// `service-policy input` set the port's rlQosIfPolicyMapPointerIn (.3).
var (
	qosAclT         = V + ".88.7.1"
	qosClassMap     = V + ".88.9.1"
	qosPolicer      = V + ".88.10.1"
	qosPolicyMap    = V + ".88.11.1"
	qosPolicyClass  = V + ".88.39.1"
	qosFreeIndex    = V + ".88.25.1.2"
	qosClassAction  = map[int]string{1: "none", 2: "set-precedence", 3: "set-dscp", 4: "set-queue", 5: "set-cos", 6: "trust"}
	qosPolicerType  = map[int]string{1: "single", 2: "aggregate", 3: "cascade"}
	qosPolicerExcd  = map[int]string{1: "none", 2: "drop", 3: "remark", 4: "explicit-remark", 5: "cascade"}
	qosClassMatches = []int{7, 8, 14}
)

// readQosAdvanced is the advanced mode tables, ACLs by name.
func (r *R) readQosAdvanced(ports L) M {
	acls := map[int]string{}
	for _, w := range noErr(r.WalkColumns(qosAclT, []int{2})) {
		acls[w.Index[0]] = qtext(w.Cols[2])
	}
	policers := L{}
	polName := map[int]string{}
	for _, w := range noErr(r.WalkColumns(qosPolicer, []int{2, 3, 4, 5, 6, 7})) {
		c := w.Cols
		polName[w.Index[0]] = qtext(c[2])
		policers = append(policers, M{"index": w.Index[0], "name": qtext(c[2]), "type": enumOrNil(qosPolicerType, qnum(c[3])),
			"cir": qnum(c[4]), "cbs": qnum(c[5]), "exceed": enumOrNil(qosPolicerExcd, qnum(c[6])), "remark": qnum(c[7])})
	}
	classes := L{}
	for _, w := range noErr(r.WalkColumns(qosClassMap, []int{2, 3, 4, 5, 6, 7, 8, 14})) {
		c := w.Cols
		match := L{}
		for _, col := range qosClassMatches {
			if n, ok := qnum(c[col]).(float64); ok && n != 0 {
				name := acls[int(n)]
				if name == "" {
					name = "ACL " + NumStr(n)
				}
				match = append(match, name)
			}
		}
		var pol any
		if n, ok := qnum(c[6]).(float64); ok && n != 0 {
			pol = int(n)
		}
		classes = append(classes, M{"index": w.Index[0], "name": qtext(c[2]), "matchAll": qnumIs(c[3], 1), "acls": match,
			"action": enumOrNil(qosClassAction, qnum(c[4])), "value": qnum(c[5]), "policer": pol})
	}
	members := map[int]L{}
	for _, w := range noErr(r.WalkColumns(qosPolicyClass, []int{2, 3})) {
		cl, ok1 := qnum(w.Cols[2]).(float64)
		po, ok2 := qnum(w.Cols[3]).(float64)
		if ok1 && ok2 {
			members[int(po)] = append(members[int(po)], M{"priority": w.Index[0], "class": int(cl)})
		}
	}
	policies := L{}
	for _, w := range noErr(r.WalkColumns(qosPolicyMap, []int{2, 4})) {
		cls := members[w.Index[0]]
		if cls == nil {
			cls = L{}
		}
		policies = append(policies, M{"index": w.Index[0], "name": qtext(w.Cols[2]), "bound": qnumIs(w.Cols[4], 1), "classes": cls})
	}
	bound := L{}
	for _, p := range ports {
		if pm, ok := p.(M)["policyIn"].(int); ok && pm != 0 {
			bound = append(bound, M{"ifIndex": p.(M)["ifIndex"], "policy": pm})
		}
	}
	return M{"acls": r.qosAclList(), "classes": classes, "policers": policers, "policies": policies, "bindings": bound}
}

// qosFree is the switch's next free index for one of its QoS tables
// (rlQosFreeIndexesTable: 4 acl, 5 class, 6 policy, 7 policer); 0 means full.
func (r *R) qosFree(table int) (int, error) {
	n := r.Int(qosFreeIndex + "." + strconv.Itoa(table))
	if n == nil {
		return 0, Fail("The switch did not say which index is free.")
	}
	if *n <= 0 {
		return 0, Fail("The switch has no room for another one.")
	}
	return int(*n), nil
}
