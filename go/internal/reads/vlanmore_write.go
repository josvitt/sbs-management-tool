package reads

import (
	"sort"
	"strconv"
	"strings"
)

// The Private VLAN, Multicast TV VLAN and Protocol Handling writes
// (vlanmore.go says how each table is indexed, and docs/SWITCH-NOTES.md what
// .253 took).

// vmVlanList is a list of VLANs from a body: numbers, or one string such as
// "3003,3005-3007". Empty is no VLANs.
func vmVlanList(v any, what string) ([]int, error) {
	var parts []string
	switch x := v.(type) {
	case nil:
		return []int{}, nil
	case []any:
		for _, e := range x {
			parts = append(parts, jsOrEmpty(e))
		}
	case []int:
		for _, e := range x {
			parts = append(parts, strconv.Itoa(e))
		}
	default:
		parts = strings.Split(jsOrEmpty(v), ",")
	}
	seen := map[int]bool{}
	out := []int{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		lo, hi := p, p
		if a, b, ok := strings.Cut(p, "-"); ok {
			lo, hi = strings.TrimSpace(a), strings.TrimSpace(b)
		}
		a, err1 := strconv.Atoi(lo)
		b, err2 := strconv.Atoi(hi)
		if err1 != nil || err2 != nil || a < 1 || b > 4094 || a > b {
			return nil, Fail(what + " must be VLANs 1 to 4094, such as 3003,3005-3007.")
		}
		for n := a; n <= b; n++ {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Ints(out)
	return out, nil
}

// pvlState is the switch's private VLAN rows: each VLAN's type and each
// primary's secondaries.
type pvlState struct {
	types map[int]int
	sec   map[int][]int
}

func (r *R) readPvl() pvlState {
	st := pvlState{types: map[int]int{}, sec: map[int][]int{}}
	rows, _ := r.WalkColumns(pvlType, []int{2})
	for _, w := range rows {
		if len(w.Index) == 1 {
			st.types[w.Index[0]] = int(Number(w.Cols[2]))
		}
	}
	maps, _ := r.WalkColumns(pvlMap, []int{7})
	for _, w := range maps {
		if len(w.Index) == 2 {
			st.sec[w.Index[0]] = append(st.sec[w.Index[0]], w.Index[1])
		}
	}
	return st
}

// owner is the primary a secondary is associated with, or 0.
func (st pvlState) owner(v int) int {
	for p, s := range st.sec {
		for _, x := range s {
			if x == v {
				return p
			}
		}
	}
	return 0
}

// SetPrivateVlan makes a private VLAN, or changes one: primary, isolated (0
// or empty for none) and shared, the community VLANs (a list; named so
// because the API contract hides any field called community as a secret). Rows the change no longer
// wants are removed; rows it needs are made. A failure part way removes
// what this call made.
func (r *R) SetPrivateVlan(p M) (M, error) {
	primary, err := CheckVlan(p["primary"])
	if err != nil {
		return nil, Fail("The primary VLAN must be 2 to 4094.")
	}
	isolated := 0
	if s := jsOrEmpty(p["isolated"]); s != "" && s != "0" {
		if isolated, err = CheckVlan(p["isolated"]); err != nil {
			return nil, Fail("The isolated VLAN must be 2 to 4094, or none.")
		}
	}
	community, err := vmVlanList(p["shared"], "The community VLANs")
	if err != nil {
		return nil, err
	}
	want := map[int]int{primary: 1}
	if isolated == primary {
		return nil, Fail("VLAN " + strconv.Itoa(primary) + " can have only one role in a private VLAN.")
	}
	if isolated != 0 {
		want[isolated] = 2
	}
	for _, c := range community {
		if _, dup := want[c]; dup {
			return nil, Fail("VLAN " + strconv.Itoa(c) + " can have only one role in a private VLAN.")
		}
		want[c] = 3
	}
	for v := range want {
		if v == 1 {
			return nil, Fail("VLAN 1, the default VLAN, can't be a private VLAN.")
		}
	}
	vlans, err := r.switchVlans()
	if err != nil {
		return nil, err
	}
	have := map[int]bool{}
	for _, v := range vlans {
		have[v] = true
	}
	for v := range want {
		if !have[v] {
			return nil, Fail("There is no VLAN " + strconv.Itoa(v) + " on the switch: add it on the VLAN Settings page first.")
		}
	}
	st := r.readPvl()
	if t, ok := st.types[primary]; ok && t != 1 {
		return nil, Fail("VLAN " + strconv.Itoa(primary) + " is already a secondary VLAN of a private VLAN.")
	}
	for v, t := range want {
		if t == 1 {
			continue
		}
		if o := st.owner(v); o != 0 && o != primary {
			return nil, Fail("VLAN " + strconv.Itoa(v) + " already belongs to private VLAN " + strconv.Itoa(o) + ".")
		}
		if st.types[v] == 1 {
			return nil, Fail("VLAN " + strconv.Itoa(v) + " is already a primary VLAN.")
		}
	}

	// What goes: secondaries the change drops, or whose type changes.
	var drop []int
	for _, s := range st.sec[primary] {
		if want[s] != st.types[s] {
			drop = append(drop, s)
		}
	}
	for _, s := range drop {
		if err := r.SetVarbinds(I(pvlMap+".7."+strconv.Itoa(primary)+"."+strconv.Itoa(s), RowDestroy)); err != nil {
			return nil, err
		}
		if err := r.SetVarbinds(I(pvlType+".4."+strconv.Itoa(s), RowDestroy)); err != nil {
			return nil, err
		}
		delete(st.types, s)
	}

	// What comes: type rows (secondaries first, then the primary), then
	// each association.
	var made []string
	undo := func() {
		for i := len(made) - 1; i >= 0; i-- {
			_ = r.SetVarbinds(I(made[i], RowDestroy))
		}
	}
	order := []int{}
	for v, t := range want {
		if t != 1 {
			order = append(order, v)
		}
	}
	sort.Ints(order)
	for _, v := range append(order, primary) {
		if _, ok := st.types[v]; ok {
			continue
		}
		x := strconv.Itoa(v)
		if err := r.SetVarbinds(I(pvlType+".2."+x, want[v]), I(pvlType+".4."+x, RowCreateAndGo)); err != nil {
			undo()
			return nil, err
		}
		made = append(made, pvlType+".4."+x)
	}
	assoc := map[int]bool{}
	for _, s := range st.sec[primary] {
		assoc[s] = true
	}
	for _, v := range order {
		if assoc[v] && !contains(drop, v) {
			continue
		}
		o := pvlMap + ".7." + strconv.Itoa(primary) + "." + strconv.Itoa(v)
		if err := r.SetVarbinds(I(o, RowCreateAndGo)); err != nil {
			undo()
			return nil, err
		}
		made = append(made, o)
	}

	// Read it back.
	after := r.readPvl()
	ok := after.types[primary] == 1
	for v, t := range want {
		ok = ok && after.types[v] == t && (t == 1 || after.owner(v) == primary)
	}
	if !ok {
		undo()
		return nil, Fail("The switch did not take the private VLAN.")
	}
	var iso any
	if isolated != 0 {
		iso = isolated
	}
	return M{"primary": primary, "isolated": iso, "shared": community}, nil
}

func contains(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// RemovePrivateVlan removes a private VLAN: its associations, its
// secondaries' rows and the primary's row. The VLANs stay.
func (r *R) RemovePrivateVlan(p M) (M, error) {
	primary, err := CheckVlan(p["primary"])
	if err != nil {
		return nil, err
	}
	st := r.readPvl()
	if st.types[primary] != 1 {
		return nil, Fail("VLAN " + strconv.Itoa(primary) + " is not a primary private VLAN.")
	}
	x := strconv.Itoa(primary)
	for _, s := range st.sec[primary] {
		if err := r.SetVarbinds(I(pvlMap+".7."+x+"."+strconv.Itoa(s), RowDestroy)); err != nil {
			return nil, err
		}
		if err := r.SetVarbinds(I(pvlType+".4."+strconv.Itoa(s), RowDestroy)); err != nil {
			return nil, err
		}
	}
	if err := r.SetVarbinds(I(pvlType+".4."+x, RowDestroy)); err != nil {
		return nil, err
	}
	if after := r.readPvl(); after.types[primary] != 0 || len(after.sec[primary]) > 0 {
		return nil, Fail("The switch still has part of that private VLAN.")
	}
	return M{"primary": primary}, nil
}

// tvGroupOf is a multicast group range from a body: vlan, start (an IPv4
// multicast address) and size (1 to 268435456) or end.
func tvGroupOf(p M) (int, string, int64, error) {
	vlan, err := CheckVlan(p["vlan"])
	if err != nil {
		return 0, "", 0, Fail("The multicast TV VLAN must be 1 to 4094.")
	}
	start, err := secCheckIP(p["start"])
	if err != nil || ipNum(start)>>28 != 0xe {
		return 0, "", 0, Fail("The multicast group start must be a multicast address, 224.0.0.0 to 239.255.255.255.")
	}
	size := int64(1)
	if e := jsOrEmpty(p["end"]); e != "" {
		end, err := secCheckIP(p["end"])
		if err != nil || ipNum(end)>>28 != 0xe || ipNum(end) < ipNum(start) {
			return 0, "", 0, Fail("The group end must be a multicast address no lower than the start.")
		}
		size = int64(ipNum(end)-ipNum(start)) + 1
	} else if jsOrEmpty(p["size"]) != "" {
		n, err := intIn(p["size"], 1, 268435456, "The group size")
		if err != nil {
			return 0, "", 0, err
		}
		size = int64(n)
	}
	if uint64(ipNum(start))+uint64(size)-1 > uint64(ipNum("239.255.255.255")) {
		return 0, "", 0, Fail("The range must end by 239.255.255.255.")
	}
	return vlan, start, size, nil
}

// AddTvGroup maps a range of multicast groups to a multicast TV VLAN.
func (r *R) AddTvGroup(p M) (M, error) {
	vlan, start, size, err := tvGroupOf(p)
	if err != nil {
		return nil, err
	}
	x := strconv.Itoa(vlan) + "." + start
	st := tvGroups + ".3." + x
	if r.Int(st) != nil {
		return nil, Fail("That group range is already mapped to VLAN " + strconv.Itoa(vlan) + ".")
	}
	t, err := r.TryForms([]Form{{Name: "createAndGo", Steps: [][]SetVBAlias{{I(tvGroups+".4."+x, int(size)), I(st, RowCreateAndGo)}}}},
		func() (bool, error) {
			return r.RowStatusIs(st, RowActive) && IntIs(r.Int(tvGroups+".4."+x), float64(size)), nil
		},
		r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := M{"vlan": vlan, "start": start, "size": size, "end": uint32ToIP(ipNum(start) + uint32(size-1))}
	for k, v := range t.M() {
		out[k] = v
	}
	return out, nil
}

// RemoveTvGroup removes a group range from its multicast TV VLAN.
func (r *R) RemoveTvGroup(p M) (M, error) {
	vlan, err := CheckVlan(p["vlan"])
	if err != nil {
		return nil, err
	}
	start, err := secCheckIP(p["start"])
	if err != nil {
		return nil, err
	}
	st := tvGroups + ".3." + strconv.Itoa(vlan) + "." + start
	if r.Int(st) == nil {
		return nil, Fail("There is no such group range on the switch.")
	}
	if err := r.SetVarbinds(I(st, RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(st) != nil {
		return nil, Fail("The switch still has that group range.")
	}
	return M{"vlan": vlan, "start": start}, nil
}

// SetAccessTvVlan sets an access port's multicast TV VLAN (0 for none).
func (r *R) SetAccessTvVlan(p M) (M, error) {
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	vlan := 0
	if s := jsOrEmpty(p["vlan"]); s != "" && s != "0" {
		if vlan, err = CheckVlan(p["vlan"]); err != nil {
			return nil, err
		}
	}
	x := strconv.Itoa(ifx)
	mode := r.Int(portModeOID + "." + x)
	if mode == nil {
		return nil, Fail("There is no such port on the switch.")
	}
	if *mode != modeAccess {
		return nil, Fail("The port must be an access port: set its mode on the Interface Settings page first.")
	}
	o := tvAccess + "." + x
	was := r.Int(o)
	var undo func()
	if was != nil {
		undo = r.UndoPDU(G(o, int(*was)))
	}
	t, err := r.TryForms([]Form{{Name: "set", Steps: [][]SetVBAlias{{G(o, vlan)}}}},
		func() (bool, error) { return IntIs(r.Int(o), float64(vlan)), nil }, undo, false)
	if err != nil {
		return nil, err
	}
	out := M{"ifIndex": ifx, "vlan": vlan}
	for k, v := range t.M() {
		out[k] = v
	}
	return out, nil
}

// AddCpeVlan maps a CPE VLAN to a multicast TV VLAN.
func (r *R) AddCpeVlan(p M) (M, error) {
	cpe, err := CheckVlan(p["cpe"])
	if err != nil {
		return nil, Fail("The CPE VLAN must be 1 to 4094.")
	}
	vlan, err := CheckVlan(p["vlan"])
	if err != nil {
		return nil, Fail("The multicast TV VLAN must be 1 to 4094.")
	}
	x := strconv.Itoa(cpe)
	st := tvCpe + ".3." + x
	if r.Int(st) != nil {
		return nil, Fail("CPE VLAN " + x + " is already mapped: delete that mapping first.")
	}
	t, err := r.TryForms([]Form{{Name: "createAndGo", Steps: [][]SetVBAlias{{G(tvCpe+".2."+x, vlan), I(st, RowCreateAndGo)}}}},
		func() (bool, error) {
			return r.RowStatusIs(st, RowActive) && IntIs(r.Int(tvCpe+".2."+x), float64(vlan)), nil
		},
		r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := M{"cpe": cpe, "vlan": vlan}
	for k, v := range t.M() {
		out[k] = v
	}
	return out, nil
}

// RemoveCpeVlan removes a CPE VLAN's mapping.
func (r *R) RemoveCpeVlan(p M) (M, error) {
	cpe, err := CheckVlan(p["cpe"])
	if err != nil {
		return nil, err
	}
	st := tvCpe + ".3." + strconv.Itoa(cpe)
	if r.Int(st) == nil {
		return nil, Fail("There is no such CPE VLAN mapping on the switch.")
	}
	if err := r.SetVarbinds(I(st, RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(st) != nil {
		return nil, Fail("The switch still has that mapping.")
	}
	return M{"cpe": cpe}, nil
}

// withPortBit is a PortList with the port's bit set or cleared, at least
// long enough to hold the port.
func withPortBit(b []byte, port int, on bool) []byte {
	need := (port-1)/8 + 1
	out := make([]byte, max(len(b), need))
	copy(out, b)
	mask := byte(0x80 >> uint((port-1)%8))
	if on {
		out[(port-1)/8] |= mask
	} else {
		out[(port-1)/8] &^= mask
	}
	return out
}

// vlanModes is Interface VLAN Mode: vlanPortModeState's numbers.
var vlanModes = map[string]int{"general": 10, "access": modeAccess, "trunk": 12, "customer": modeCustomer, "privateHost": modePrivateHost, "privatePromiscuous": modePrivatePromiscuous,
	"mappingTunnel": 16, "mappingOneToOne": 17}

// SetVlanMode is Interface Settings' Interface VLAN Mode: { ifIndex, mode }
// and, for the two private modes, primary and secondaries (one VLAN for a
// host port). The port joins its private VLAN before it takes the mode, and
// leaves the pairs it was in before; a refused step puts all of it back.
func (r *R) SetVlanMode(p M) (M, error) {
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	name := String(p["mode"])
	mode, ok := vlanModes[name]
	if !ok {
		return nil, Fail("The interface VLAN mode must be access, trunk, general, customer, privateHost, privatePromiscuous, mappingTunnel or mappingOneToOne.")
	}
	primary, want := 0, map[int]bool{}
	if mode == modePrivateHost || mode == modePrivatePromiscuous {
		if primary, err = CheckVlan(p["primary"]); err != nil {
			return nil, Fail("Pick the primary VLAN.")
		}
		list, err := vmVlanList(p["secondaries"], "The secondary VLANs")
		if err != nil {
			return nil, err
		}
		if len(list) == 0 || mode == modePrivateHost && len(list) != 1 {
			return nil, Fail(map[bool]string{true: "Pick one secondary VLAN for a host port.", false: "Pick at least one secondary VLAN."}[mode == modePrivateHost])
		}
		have := map[int]bool{}
		for _, v := range r.readPvl().sec[primary] {
			have[v] = true
		}
		for _, v := range list {
			if !have[v] {
				return nil, Fail("VLAN " + strconv.Itoa(v) + " is not a secondary VLAN of private VLAN " + strconv.Itoa(primary) + ".")
			}
			want[v] = true
		}
	}
	var on, off, back []SetVBAlias
	rows, err := r.WalkColumns(pvlMap, []int{3, 4, 7})
	if err != nil {
		return nil, err
	}
	for _, w := range rows {
		if len(w.Index) != 2 {
			continue
		}
		for _, c := range []int{3, 4} {
			oid := pvlMap + "." + strconv.Itoa(c) + "." + strconv.Itoa(w.Index[0]) + "." + strconv.Itoa(w.Index[1])
			in := w.Index[0] == primary && want[w.Index[1]] && (c == 4) == (mode == modePrivateHost)
			was := BytesOf(w.Cols[c])
			if portBit(was, ifx) == in {
				continue
			}
			vb := OCT(oid, withPortBit(was, ifx, in))
			back = append(back, OCT(oid, was))
			if in {
				on = append(on, vb)
			} else {
				off = append(off, vb)
			}
		}
	}
	at := portModeOID + "." + strconv.Itoa(ifx)
	if now := r.Int(at); now != nil {
		back = append(back, I(at, int(*now)))
	}
	undo := func() {
		for _, vb := range back {
			_ = r.SetVarbinds(vb)
		}
	}
	// A pair is left before another is joined, and the mode comes last.
	for _, vb := range append(append(off, on...), I(at, mode)) {
		if err := r.SetVarbinds(vb); err != nil {
			undo()
			return nil, err
		}
	}
	if got := r.Int(at); got == nil || int(*got) != mode {
		undo()
		return nil, Fail("The switch did not take the interface VLAN mode.")
	}
	return M{"ifIndex": ifx, "mode": name}, nil
}

// SetCustomerTvVlans sets the multicast TV VLANs a customer port receives:
// the port's bit in each VLAN's customer port list.
func (r *R) SetCustomerTvVlans(p M) (M, error) {
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	want, err := vmVlanList(p["vlans"], "The multicast TV VLANs")
	if err != nil {
		return nil, err
	}
	mode := r.Int(portModeOID + "." + strconv.Itoa(ifx))
	if mode == nil {
		return nil, Fail("There is no such port on the switch.")
	}
	if *mode != modeCustomer {
		return nil, Fail("The port must be in customer mode: set its mode on the Interface Settings page first.")
	}
	vlans, err := r.switchVlans()
	if err != nil {
		return nil, err
	}
	have := map[int]bool{}
	for _, v := range vlans {
		have[v] = true
	}
	on := map[int]bool{}
	for _, v := range want {
		if !have[v] {
			return nil, Fail("There is no VLAN " + strconv.Itoa(v) + " on the switch.")
		}
		on[v] = true
	}
	changed := []int{}
	for _, v := range vlans {
		o := tvPorts + "." + strconv.Itoa(v)
		b := r.GetBytes(o)
		if portBit(b, ifx) == on[v] {
			continue
		}
		nb := withPortBit(b, ifx, on[v])
		undo := r.UndoPDU(OCT(o, b))
		if _, err := r.TryForms([]Form{{Name: "set", Steps: [][]SetVBAlias{{OCT(o, nb)}}}},
			func() (bool, error) { return portBit(r.GetBytes(o), ifx) == on[v], nil }, undo, false); err != nil {
			return nil, err
		}
		changed = append(changed, v)
	}
	return M{"ifIndex": ifx, "vlans": want, "changed": changed}, nil
}

// SetTunnelCos sets Protocol Handling's Default Tunneling CoS (0 to 7).
func (r *R) SetTunnelCos(p M) (M, error) {
	c, err := intIn(p["cos"], 0, 7, "The default tunneling CoS")
	if err != nil {
		return nil, err
	}
	if err := r.SetVarbinds(I(mapCos, c)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(mapCos), float64(c)) {
		return nil, Fail("The switch did not take the CoS change.")
	}
	return M{"cos": c}, nil
}
