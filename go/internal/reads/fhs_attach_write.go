package reads

import (
	"bytes"
	"sort"
	"strconv"
	"strings"
)

// The IPv6 First Hop Security policy writes: a policy made, changed or
// deleted (rl*PolicyTable, .N.1), a policy attached to VLANs (its VLAN
// list, rl*PolicyVlanTable .N.5) and to a port or LAG (rl*PortPolicyTable,
// .N.2, by ifIndex and the policy's name). Policy names are IMPLIED
// DisplayString indexes, as the switch's own built-in rows are.
// docs/SWITCH-NOTES.md, "IPv6 first hop security", says what .253 took.

// fhsPolicyStatusCol is each policy table's RowStatus column.
var fhsPolicyStatusCol = map[int]int{1: 3, 2: 6, 3: 13, 4: 7, 5: 9, 6: 3}

// fhsPolicyRange is a number column of a policy table: its range, and the
// value that means "not checked" (No Limit, No Verification, Unlimited).
var fhsPolicyRange = map[[2]int]struct{ lo, hi, none int }{
	{2, 4}: {0, 7, -2},
	{3, 3}: {1, 255, 0}, {3, 4}: {1, 255, 0},
	{4, 4}: {0, 65535, -2}, {4, 5}: {0, 65535, -2}, {4, 6}: {0, 65535, -2},
	{5, 7}: {0, 255, -2}, {5, 8}: {0, 255, -2},
}

// fhsPolicyAttachable is whether a feature's policies attach to VLANs (the
// switch's Policy Attachment (VLAN) page leaves IPv6 source guard out).
func fhsPolicyAttachable(f FhsFeature) bool { return f.N != 6 }

// fhsPolicyNameOf is a policy name from a body: 1 to 32 letters, digits,
// "-", "_" or ".", and not one of the switch's built-in policies unless
// builtinOK.
func fhsPolicyNameOf(v any, builtinOK bool) (string, error) {
	s, _ := v.(string)
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 32 {
		return "", Fail("A policy name must be 1 to 32 characters.")
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return "", Fail("A policy name must be letters, digits, - _ or . only.")
		}
	}
	if !builtinOK && fhsBuiltinPolicies[s] {
		return "", Fail(s + " is a built-in policy: the switch keeps it as it is.")
	}
	return s, nil
}

// impliedIx is a name as an IMPLIED index: its bytes, no length first.
func impliedIx(s string) string {
	p := make([]string, len(s))
	for i := 0; i < len(s); i++ {
		p[i] = strconv.Itoa(int(s[i]))
	}
	return strings.Join(p, ".")
}

// fhsPolicyEncode is one policy setting from the page as the number the
// column takes: "inherit" is -1, "none" the column's not-checked value.
func fhsPolicyEncode(group int, col struct {
	c     int
	key   string
	words map[int]string
}, v any) (int, error) {
	if v == "inherit" || v == nil {
		return -1, nil
	}
	if col.words != nil {
		for n, w := range col.words {
			if w == v && n != -1 {
				return n, nil
			}
		}
		var all []string
		for _, w := range col.words {
			all = append(all, w)
		}
		sort.Strings(all)
		return 0, Fail("must be one of " + strings.Join(all, ", "))
	}
	rg, ok := fhsPolicyRange[[2]int{group, col.c}]
	if !ok {
		return 0, Fail("cannot be set")
	}
	if v == "none" {
		return rg.none, nil
	}
	n := Number(v)
	if !isWhole(n) || n < float64(rg.lo) || n > float64(rg.hi) {
		return 0, Fail("must be a whole number from " + strconv.Itoa(rg.lo) + " to " + strconv.Itoa(rg.hi))
	}
	return int(n), nil
}

// fhsPolicyExists is whether a policy row is there (its RowStatus reads).
func (r *R) fhsPolicyExists(f FhsFeature, name string) bool {
	return r.Int(fhsOID(f.N, "1.1."+strconv.Itoa(fhsPolicyStatusCol[f.N])+"."+impliedIx(name))) != nil
}

// SetFhsPolicy makes a policy (create true) or changes one of the lab's
// own, with the settings named in set (the reader's keys; "inherit" for the
// switch-wide setting). Made: the settings and createAndGo in one PDU, else
// createAndGo alone and then the settings. Every value is read back.
func (r *R) SetFhsPolicy(feature any, name any, set map[string]any, create bool) (M, error) {
	f, ok := FhsFeatureOf(feature)
	if !ok {
		return nil, Fail("Name a first hop security feature.")
	}
	n, err := fhsPolicyNameOf(name, false)
	if err != nil {
		return nil, err
	}
	ix := impliedIx(n)
	var vbs []SetVBAlias
	want := map[string]int{}
	for _, col := range fhsPolicyCols[f.N] {
		v, given := set[col.key]
		if !given {
			if !create {
				continue
			}
			v = "inherit"
		}
		num, err := fhsPolicyEncode(f.N, col, v)
		if err != nil {
			return nil, Fail(sentence(col.key) + " " + err.Error() + ".")
		}
		oid := fhsOID(f.N, "1.1."+strconv.Itoa(col.c)+"."+ix)
		vbs = append(vbs, I(oid, num))
		want[oid] = num
	}
	for k := range set {
		found := false
		for _, col := range fhsPolicyCols[f.N] {
			found = found || col.key == k
		}
		if !found {
			return nil, Fail("There is no " + f.Words + " policy setting called " + k + ".")
		}
	}
	status := fhsOID(f.N, "1.1."+strconv.Itoa(fhsPolicyStatusCol[f.N])+"."+ix)
	exists := r.fhsPolicyExists(f, n)
	if create && exists {
		return nil, Fail("There is already a " + f.Words + " policy called " + n + ".")
	}
	if !create && !exists {
		return nil, Fail("There is no " + f.Words + " policy called " + n + ".")
	}
	readsBack := func() (bool, error) {
		if r.Int(status) == nil {
			return false, nil
		}
		for oid, num := range want {
			got := r.Int(oid)
			if got == nil || int(*got) != num {
				return false, nil
			}
		}
		return true, nil
	}
	var forms []Form
	var undo func()
	if create {
		one := append(append([]SetVBAlias{}, vbs...), I(status, RowCreateAndGo))
		steps := [][]SetVBAlias{{I(status, RowCreateAndGo)}}
		for _, vb := range vbs {
			steps = append(steps, []SetVBAlias{vb})
		}
		forms = []Form{{"the settings and createAndGo in one PDU", [][]SetVBAlias{one}}, {"createAndGo, then each setting", steps}}
		undo = r.UndoPDU(I(status, RowDestroy))
	} else {
		if len(vbs) == 0 {
			return nil, Fail("Name a setting to change.")
		}
		var back []SetVBAlias
		for _, vb := range vbs {
			if cur := r.Int(vb.OID); cur != nil {
				back = append(back, I(vb.OID, int(*cur)))
			}
		}
		steps := [][]SetVBAlias{}
		for _, vb := range vbs {
			steps = append(steps, []SetVBAlias{vb})
		}
		forms = []Form{{"the settings in one PDU", [][]SetVBAlias{vbs}}, {"each setting in its own PDU", steps}}
		undo = func() {
			for _, vb := range back {
				_ = r.SetVarbinds(vb)
			}
		}
	}
	t, err := r.TryForms(forms, readsBack, undo, false)
	if err != nil {
		return nil, err
	}
	return M{"feature": f.Key, "name": n, "via": t.Via, "refused": t.Refused}, nil
}

// sentence is a reader key in words for an error ("hopLimitMin" ->
// "Hop limit min").
func sentence(key string) string {
	var b strings.Builder
	for i, c := range key {
		if c >= 'A' && c <= 'Z' {
			b.WriteByte(' ')
			c += 'a' - 'A'
		}
		if i == 0 && c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		b.WriteRune(c)
	}
	return b.String()
}

// DeleteFhsPolicy deletes one of the lab's own policies (destroy), and
// reads that it is gone.
func (r *R) DeleteFhsPolicy(feature any, name any) (M, error) {
	f, ok := FhsFeatureOf(feature)
	if !ok {
		return nil, Fail("Name a first hop security feature.")
	}
	n, err := fhsPolicyNameOf(name, false)
	if err != nil {
		return nil, err
	}
	if !r.fhsPolicyExists(f, n) {
		return nil, Fail("There is no " + f.Words + " policy called " + n + ".")
	}
	status := fhsOID(f.N, "1.1."+strconv.Itoa(fhsPolicyStatusCol[f.N])+"."+impliedIx(n))
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(status, RowDestroy)}}}},
		func() (bool, error) { return !r.fhsPolicyExists(f, n), nil }, func() {}, false)
	if err != nil {
		return nil, err
	}
	return M{"feature": f.Key, "name": n, "via": t.Via}, nil
}

// fhsVlanLists is VLANs as a feature's four 128-byte lists (1-1024,
// 1025-2048, 2049-3072, 3073-4094).
func fhsVlanLists(vlans []int) [4][]byte {
	var out [4][]byte
	for p := range out {
		out[p] = make([]byte, 128)
	}
	for _, v := range vlans {
		part, off := (v-1)/1024, (v-1)%1024
		out[part][off/8] |= 0x80 >> (off % 8)
	}
	return out
}

// SetFhsPolicyVlans attaches a policy to exactly these VLANs (none: it is
// on no VLAN): the policy's VLAN lists (.N.5), the parts that change in one
// PDU, read back. A refused form puts the lists back.
func (r *R) SetFhsPolicyVlans(feature any, name any, vlans any) (M, error) {
	f, ok := FhsFeatureOf(feature)
	if !ok || !fhsPolicyAttachable(f) {
		return nil, Fail("Name a first hop security feature that attaches to VLANs.")
	}
	n, err := fhsPolicyNameOf(name, false)
	if err != nil {
		return nil, err
	}
	list, err := vmVlanList(vlans, "The VLAN list")
	if err != nil {
		return nil, err
	}
	if !r.fhsPolicyExists(f, n) {
		return nil, Fail("There is no " + f.Words + " policy called " + n + ".")
	}
	ix := impliedIx(n)
	oid := func(p int) string { return fhsOID(f.N, "5.1."+strconv.Itoa(2+p)+"."+ix) }
	next := fhsVlanLists(list)
	var change, back []SetVBAlias
	for p := 0; p < 4; p++ {
		cur := r.GetBytes(oid(p))
		if cur == nil {
			return nil, Fail("The switch did not report the VLANs " + n + " is attached to.")
		}
		if !bytes.Equal(padTo(cur, 128), next[p]) {
			change = append(change, OCT(oid(p), next[p]))
			back = append(back, OCT(oid(p), padTo(cur, 128)))
		}
	}
	if len(change) == 0 {
		return M{"feature": f.Key, "name": n, "vlans": list, "via": "already so"}, nil
	}
	readsBack := func() (bool, error) {
		for p := 0; p < 4; p++ {
			if !r.fhsListIs(oid(p), next[p]) {
				return false, nil
			}
		}
		return true, nil
	}
	t, err := r.TryForms([]Form{{"the policy's VLAN lists", [][]SetVBAlias{change}}}, readsBack, r.UndoPDU(back...), false)
	if err != nil {
		return nil, err
	}
	return M{"feature": f.Key, "name": n, "vlans": list, "via": t.Via}, nil
}

// fhsListIs is whether a VLAN list reads as want (a short answer is
// padded with zeros; no answer is not).
func (r *R) fhsListIs(oid string, want []byte) bool {
	b := r.GetBytes(oid)
	return b != nil && bytes.Equal(padTo(b, 128), want)
}

// SetFhsPortPolicy attaches a policy to a port or LAG for some VLANs ("all"
// or a list), or changes the VLANs of one attached (create false):
// rl*PortPolicyTable (.N.2), indexed by ifIndex and the policy's name.
// Made: the VLAN lists and createAndGo in one PDU, else createAndGo and
// then the lists. Read back; a refused form takes the row out again.
func (r *R) SetFhsPortPolicy(feature, ifIndex, name, vlans any, create bool) (M, error) {
	f, ok := FhsFeatureOf(feature)
	if !ok {
		return nil, Fail("Name a first hop security feature.")
	}
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	n, err := fhsPolicyNameOf(name, true)
	if err != nil {
		return nil, err
	}
	all := vlans == "all" || vlans == nil
	var list []int
	if !all {
		if list, err = vmVlanList(vlans, "The VLAN list"); err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, Fail("Name the VLANs, or attach it for all VLANs.")
		}
	}
	if !r.fhsPolicyExists(f, n) {
		return nil, Fail("There is no " + f.Words + " policy called " + n + ".")
	}
	ix := strconv.Itoa(ifx) + "." + impliedIx(n)
	col := func(c int) string { return fhsOID(f.N, "2.1."+strconv.Itoa(c)+"."+ix) }
	status := col(7)
	exists := r.Int(status) != nil
	if create && exists {
		return nil, Fail(n + " is already attached to that port.")
	}
	if !create && !exists {
		return nil, Fail(n + " is not attached to that port.")
	}
	next := fhsPortVlanLists(all, list)
	var lists []SetVBAlias
	for p := 0; p < 4; p++ {
		lists = append(lists, OCT(col(3+p), next[p]))
	}
	readsBack := func() (bool, error) {
		if r.Int(status) == nil {
			return false, nil
		}
		for p := 0; p < 4; p++ {
			if !r.fhsListIs(col(3+p), next[p]) {
				return false, nil
			}
		}
		return true, nil
	}
	var t Tried
	if create {
		one := append(append([]SetVBAlias{}, lists...), I(status, RowCreateAndGo))
		t, err = r.TryForms([]Form{{"the VLAN lists and createAndGo in one PDU", [][]SetVBAlias{one}},
			{"createAndGo, then the VLAN lists", [][]SetVBAlias{{I(status, RowCreateAndGo)}, lists}}},
			readsBack, r.UndoPDU(I(status, RowDestroy)), false)
	} else {
		var back []SetVBAlias
		for p := 0; p < 4; p++ {
			back = append(back, OCT(col(3+p), padTo(r.GetBytes(col(3+p)), 128)))
		}
		t, err = r.TryForms([]Form{{"the VLAN lists", [][]SetVBAlias{lists}}}, readsBack, r.UndoPDU(back...), false)
	}
	if err != nil {
		return nil, err
	}
	out := M{"feature": f.Key, "ifIndex": ifx, "name": n, "via": t.Via}
	if all {
		out["vlans"] = "all"
	} else {
		out["vlans"] = list
	}
	return out, nil
}

// fhsPortVlanLists is a port attachment's VLAN lists: every VLAN for all
// (as a row made with createAndGo alone reads), else the VLANs named.
func fhsPortVlanLists(all bool, list []int) [4][]byte {
	if !all {
		return fhsVlanLists(list)
	}
	var out [4][]byte
	for p := range out {
		out[p] = bytes.Repeat([]byte{0xff}, 128)
	}
	// VLANs 4095 and 4096 are no VLANs: the switch's own all-VLANs row
	// ends ...fffc (.253, 15 Dec 2026).
	out[3][127] = 0xfc
	return out
}

// RemoveFhsPortPolicy detaches a policy from a port (destroy), and reads
// that the row is gone.
func (r *R) RemoveFhsPortPolicy(feature, ifIndex, name any) (M, error) {
	f, ok := FhsFeatureOf(feature)
	if !ok {
		return nil, Fail("Name a first hop security feature.")
	}
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	n, err := fhsPolicyNameOf(name, true)
	if err != nil {
		return nil, err
	}
	status := fhsOID(f.N, "2.1.7."+strconv.Itoa(ifx)+"."+impliedIx(n))
	if r.Int(status) == nil {
		return nil, Fail(n + " is not attached to that port.")
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(status, RowDestroy)}}}},
		func() (bool, error) { return r.Int(status) == nil, nil }, func() {}, false)
	if err != nil {
		return nil, err
	}
	return M{"feature": f.Key, "ifIndex": ifx, "name": n, "via": t.Via}, nil
}
