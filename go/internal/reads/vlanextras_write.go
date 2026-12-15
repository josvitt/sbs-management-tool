package reads

import (
	"encoding/hex"
	"strconv"
	"strings"
)

// The GVRP Settings and VLAN Groups writes (vlanextras.go says how each
// table is indexed, and docs/SWITCH-NOTES.md what .253 took).

// SetGvrp turns GVRP on or off for the whole switch.
func (r *R) SetGvrp(on bool) (M, error) {
	v := 2
	if on {
		v = 1
	}
	if err := r.SetVarbinds(I(gvrpGlobal, v)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(gvrpGlobal), float64(v)) {
		return nil, Fail("The switch did not take the GVRP change.")
	}
	return M{"on": on}, nil
}

// SetGvrpPort sets a port's GVRP State, Dynamic VLAN Creation and GVRP
// Registration (each optional) in one PDU and reads them back.
func (r *R) SetGvrpPort(ifIndex any, set M) (M, error) {
	ifx, err := CheckIfIndex(ifIndex, false)
	if err != nil {
		return nil, err
	}
	x := strconv.Itoa(ifx)
	truth := func(on bool) int {
		if on {
			return 1
		}
		return 2
	}
	type obj struct {
		oid  string
		want int
	}
	var objs []obj
	if v, ok := set["gvrp"]; ok {
		objs = append(objs, obj{qPortVlan + ".4." + x, truth(Truthy(v))})
	}
	if v, ok := set["dynamicCreation"]; ok {
		objs = append(objs, obj{qPortVlan + ".7." + x, truth(!Truthy(v))})
	}
	if v, ok := set["registration"]; ok {
		objs = append(objs, obj{gvrpRegForbid + ".1." + x, truth(!Truthy(v))})
	}
	if len(objs) == 0 {
		return nil, Fail("Nothing to change: give gvrp, dynamicCreation or registration.")
	}
	if r.Int(qPortVlan+".4."+x) == nil {
		return nil, Fail("There is no such port on the switch.")
	}
	vbs := make([]SetVBAlias, len(objs))
	for i, o := range objs {
		vbs[i] = I(o.oid, o.want)
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	for _, o := range objs {
		if !IntIs(r.Int(o.oid), float64(o.want)) {
			return nil, Fail("The switch did not take the GVRP change on that port.")
		}
	}
	out := M{"ifIndex": ifx}
	for _, k := range []string{"gvrp", "dynamicCreation", "registration"} {
		if v, ok := set[k]; ok {
			out[k] = Truthy(v)
		}
	}
	return out, nil
}

// VlanGroup is one group row's kind and index, checked.
type VlanGroup struct {
	Kind  string
	index string
	shown M
}

func vgKind(v any) (string, error) {
	k := jsOrEmpty(v)
	if _, ok := vgTables[k]; !ok {
		return "", Fail("kind must be mac, subnet or protocol.")
	}
	return k, nil
}

// checkVlanGroup is a group row from a body: kind and, for mac, mac and
// mask (9 to 48, 48 a single address); for subnet, ip and prefix (1 to
// 32); for protocol, frame (ethernet, rfc1042 or llc) and value (four hex
// digits, 0600 to ffff for ethernet and rfc1042). The address is cut to
// its mask, the way the switch's CLI shows the range.
func checkVlanGroup(p M) (VlanGroup, error) {
	kind, err := vgKind(p["kind"])
	if err != nil {
		return VlanGroup{}, err
	}
	switch kind {
	case "mac":
		b, err := secCheckMac(p["mac"])
		if err != nil {
			return VlanGroup{}, err
		}
		mask := 48
		if p["mask"] != nil && jsOrEmpty(p["mask"]) != "" {
			if mask, err = intIn(p["mask"], 9, 48, "The prefix mask"); err != nil {
				return VlanGroup{}, err
			}
		}
		for i := range b {
			keep := mask - i*8
			switch {
			case keep <= 0:
				b[i] = 0
			case keep < 8:
				b[i] &= byte(0xff << (8 - keep))
			}
		}
		arcs := make([]int, len(b))
		for i, c := range b {
			arcs[i] = int(c)
		}
		mac := macOfArcs(arcs)
		return VlanGroup{kind, arcsText(arcs) + "." + strconv.Itoa(mask), M{"kind": kind, "mac": mac, "mask": mask}}, nil
	case "subnet":
		ip, err := secCheckIP(p["ip"])
		if err != nil {
			return VlanGroup{}, err
		}
		prefix, err := intIn(p["prefix"], 1, 32, "The prefix mask")
		if err != nil {
			return VlanGroup{}, err
		}
		n := ipNum(ip) & (^uint32(0) << (32 - prefix))
		net := strconv.Itoa(int(n>>24)) + "." + strconv.Itoa(int(n>>16&255)) + "." + strconv.Itoa(int(n>>8&255)) + "." + strconv.Itoa(int(n&255))
		return VlanGroup{kind, net + "." + strconv.Itoa(prefix), M{"kind": kind, "ip": net, "prefix": prefix}}, nil
	default:
		frame, ok := vgFrameOf(jsOrEmpty(p["frame"]))
		if !ok {
			return VlanGroup{}, Fail("frame must be ethernet, rfc1042 or llc.")
		}
		h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(jsOrEmpty(p["value"]))), "0x")
		b, err := hex.DecodeString(h)
		if err != nil || len(b) != 2 {
			return VlanGroup{}, Fail("The protocol value must be four hex digits, like 0800.")
		}
		if frame != 5 && int(b[0])<<8|int(b[1]) < 0x0600 {
			return VlanGroup{}, Fail("The protocol value must be 0600 to ffff.")
		}
		return VlanGroup{kind, strconv.Itoa(frame) + ".2." + strconv.Itoa(int(b[0])) + "." + strconv.Itoa(int(b[1])),
			M{"kind": kind, "frame": vgFrames[frame], "value": h}}, nil
	}
}

func (g VlanGroup) statusOID() string { return vgTables[g.Kind].group + ".4." + g.index }

// vgCheckGroupID is a group number, 1 to 2147483647.
func vgCheckGroupID(v any) (int, error) {
	return intIn(v, 1, 2147483647, "The group ID")
}

// AddVlanGroup makes one MAC, subnet or protocol group row: its group
// number and createAndGo in one PDU, as .253 took them.
func (r *R) AddVlanGroup(p M) (M, error) {
	g, err := checkVlanGroup(p)
	if err != nil {
		return nil, err
	}
	id, err := vgCheckGroupID(p["group"])
	if err != nil {
		return nil, err
	}
	st := g.statusOID()
	if r.Int(st) != nil {
		return nil, Fail("That range is already in a group on the switch.")
	}
	t, err := r.TryForms([]Form{{Name: "createAndGo", Steps: [][]SetVBAlias{{I(vgTables[g.Kind].group+".3."+g.index, id), I(st, RowCreateAndGo)}}}},
		func() (bool, error) { return r.RowStatusIs(st, RowActive), nil }, r.UndoPDU(I(st, RowDestroy)), false)
	if err != nil {
		return nil, err
	}
	out := M{"group": id}
	for k, v := range g.shown {
		out[k] = v
	}
	for k, v := range t.M() {
		out[k] = v
	}
	return out, nil
}

// RemoveVlanGroup destroys one group row. A group still mapped to a VLAN
// on a port keeps its last row: the mapping goes first.
func (r *R) RemoveVlanGroup(p M) (M, error) {
	g, err := checkVlanGroup(p)
	if err != nil {
		return nil, err
	}
	st := g.statusOID()
	idp := r.Int(vgTables[g.Kind].group + ".3." + g.index)
	if idp == nil {
		return nil, Fail("There is no such group row on the switch.")
	}
	id := int(*idp)
	rows, _ := r.WalkColumns(vgTables[g.Kind].group, []int{3})
	same := 0
	for _, w := range rows {
		if Number(w.Cols[3]) == float64(id) {
			same++
		}
	}
	if same <= 1 {
		maps, _ := r.WalkColumns(vgTables[g.Kind].port, []int{3})
		for _, w := range maps {
			if len(w.Index) == 2 && w.Index[1] == id {
				return nil, Fail("Group " + strconv.Itoa(id) + " is mapped to a VLAN on a port: remove that mapping first.")
			}
		}
	}
	if err := r.SetVarbinds(I(st, RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(st) != nil {
		return nil, Fail("The switch still has that group row.")
	}
	out := M{"group": id}
	for k, v := range g.shown {
		out[k] = v
	}
	return out, nil
}

// vgMapVid is the VLAN varbind of a mapping: Gauge32 for MAC groups (an
// Integer is refused with WrongType on .253), Integer for the others.
func vgMapVid(kind, oid string, vlan int) SetVBAlias {
	if kind == "mac" {
		return G(oid, vlan)
	}
	return I(oid, vlan)
}

// SetVlanGroupMap maps a group to a VLAN on a port, or changes the VLAN
// of a mapping that is there. The group must be on the switch.
func (r *R) SetVlanGroupMap(p M) (M, error) {
	kind, err := vgKind(p["kind"])
	if err != nil {
		return nil, err
	}
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	id, err := vgCheckGroupID(p["group"])
	if err != nil {
		return nil, err
	}
	vlan, err := CheckVlan(p["vlan"])
	if err != nil {
		return nil, err
	}
	t := vgTables[kind]
	rows, _ := r.WalkColumns(t.group, []int{3})
	found := false
	for _, w := range rows {
		if Number(w.Cols[3]) == float64(id) {
			found = true
			break
		}
	}
	if !found {
		return nil, Fail("There is no group " + strconv.Itoa(id) + " of that kind: add it first.")
	}
	x := strconv.Itoa(ifx) + "." + strconv.Itoa(id)
	st, vid := t.port+".3."+x, t.port+".2."+x
	readsBack := func() (bool, error) { return r.RowStatusIs(st, RowActive) && IntIs(r.Int(vid), float64(vlan)), nil }
	var tr Tried
	if r.Int(st) != nil {
		was := r.Int(vid)
		var undo func()
		if was != nil {
			undo = r.UndoPDU(vgMapVid(kind, vid, int(*was)))
		}
		tr, err = r.TryForms([]Form{{Name: "set", Steps: [][]SetVBAlias{{vgMapVid(kind, vid, vlan)}}}}, readsBack, undo, false)
	} else {
		tr, err = r.TryForms([]Form{{Name: "createAndGo", Steps: [][]SetVBAlias{{vgMapVid(kind, vid, vlan), I(st, RowCreateAndGo)}}}},
			readsBack, r.UndoPDU(I(st, RowDestroy)), false)
	}
	if err != nil {
		return nil, err
	}
	out := M{"kind": kind, "ifIndex": ifx, "group": id, "vlan": vlan}
	for k, v := range tr.M() {
		out[k] = v
	}
	return out, nil
}

// RemoveVlanGroupMap removes a group's mapping on a port.
func (r *R) RemoveVlanGroupMap(p M) (M, error) {
	kind, err := vgKind(p["kind"])
	if err != nil {
		return nil, err
	}
	ifx, err := CheckIfIndex(p["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	id, err := vgCheckGroupID(p["group"])
	if err != nil {
		return nil, err
	}
	st := vgTables[kind].port + ".3." + strconv.Itoa(ifx) + "." + strconv.Itoa(id)
	if r.Int(st) == nil {
		return nil, Fail("There is no such mapping on the switch.")
	}
	if err := r.SetVarbinds(I(st, RowDestroy)); err != nil {
		return nil, err
	}
	if r.Int(st) != nil {
		return nil, Fail("The switch still has that mapping.")
	}
	return M{"kind": kind, "ifIndex": ifx, "group": id}, nil
}
