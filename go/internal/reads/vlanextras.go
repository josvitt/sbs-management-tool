package reads

import (
	"fmt"
	"strconv"
	"strings"
)

// GVRP Settings and the six VLAN Groups pages (the switch's VLAN Management
// menu). Decoded from the rows vlan-extras-probe made on .253 (4.1.9.92,
// 14 Dec 2026, docs/SWITCH-NOTES.md "GVRP and VLAN groups"):
//
//   - GVRP on the switch is dot1qGvrpStatus (1 on, 2 off). Per port, "GVRP
//     State" is dot1qPortGvrpStatus (col 4), "Dynamic VLAN Creation" is off
//     when dot1qPortRestrictedVlanRegistration (col 7) is true (1), and
//     "GVRP Registration" is off when rlPortGvrpRegistrationModeForbidden
//     is true (1). All three are indexed by the bridge port, which is the
//     ifIndex on these switches (as the spanning tree reader takes it).
//   - A MAC-based group is vlanMacBaseVlanGroupTable (V.48.45.1), indexed
//     by the MAC's six bytes and the mask length; col 3 the group, col 4
//     RowStatus. A subnet-based group is vlanSubnetRangeTable (V.48.49.1),
//     indexed by the address and the prefix length; same columns. A
//     protocol-based group is dot1vProtocolGroupTable (Q-BRIDGE .5.1.1),
//     indexed by the frame type and the protocol value as a length-prefixed
//     string (Ethernet II 0x0800 is 1.2.8.0); col 3 the group, col 4
//     RowStatus.
//   - A group mapped to a VLAN on a port is indexed by the bridge port and
//     the group, col 2 the VLAN, col 3 RowStatus: vlanMacBaseVlanPortTable
//     (V.48.46.1, the VLAN sent as Gauge32: .253 refuses an Integer with
//     WrongType), vlanSubnetPortTable (V.48.50.1) and dot1vProtocolPortTable
//     (Q-BRIDGE .5.2.1), both Integer.

const (
	gvrpGlobal    = "1.3.6.1.2.1.17.7.1.1.5.0" // dot1qGvrpStatus
	qPortVlan     = "1.3.6.1.2.1.17.7.1.4.5.1" // dot1qPortVlanEntry
	gvrpRegForbid = V + ".64.8.1"              // rlPortGvrpRegistrationModeEntry
	vgMac         = V + ".48.45.1"
	vgMacPort     = V + ".48.46.1"
	vgSubnet      = V + ".48.49.1"
	vgSubnetPort  = V + ".48.50.1"
	vgProto       = "1.3.6.1.2.1.17.7.1.5.1.1"
	vgProtoPort   = "1.3.6.1.2.1.17.7.1.5.2.1"
)

// VlanGroupKinds are the three kinds of VLAN group, in the menu's order.
var VlanGroupKinds = []string{"mac", "subnet", "protocol"}

// vgTables is each kind's group table and port mapping table.
var vgTables = map[string]struct{ group, port string }{
	"mac":      {vgMac, vgMacPort},
	"subnet":   {vgSubnet, vgSubnetPort},
	"protocol": {vgProto, vgProtoPort},
}

// The protocol template's frame types (dot1vProtocolTemplateFrameType)
// that the switch's page offers: Ethernet V2, LLC-SNAP (rfc1042) and LLC.
var vgFrames = map[int]string{1: "ethernet", 2: "rfc1042", 5: "llc"}

func vgFrameOf(name string) (int, bool) {
	for n, w := range vgFrames {
		if w == name {
			return n, true
		}
	}
	return 0, false
}

// ReadVlanExtras is everything the GVRP Settings and VLAN Groups pages show.
func (r *R) ReadVlanExtras() (any, error) {
	present, err := r.presentBridgePorts()
	if err != nil {
		return nil, err
	}
	// GVRP on the switch and the three per-port settings, in one run of
	// GETs (30 varbinds each).
	oids := []string{gvrpGlobal}
	for _, p := range present {
		x := strconv.Itoa(p)
		oids = append(oids, qPortVlan+".4."+x, qPortVlan+".7."+x, gvrpRegForbid+".1."+x)
	}
	got := map[string]any{}
	for i := 0; i < len(oids); i += 30 {
		vbs, err := r.GetChunk(oids[i:min(len(oids), i+30)])
		if err != nil {
			return nil, err
		}
		for _, vb := range vbs {
			if !vb.IsErr() && vb.Value != nil {
				got[vb.OID] = vb.Value
			}
		}
	}
	var gvrpOn any
	if v, ok := got[gvrpGlobal]; ok {
		gvrpOn = Number(v) == 1
	}
	ports := L{}
	for _, p := range present {
		x := strconv.Itoa(p)
		st, ok := got[qPortVlan+".4."+x]
		if !ok {
			continue
		}
		restricted := got[qPortVlan+".7."+x]
		row := M{"ifIndex": p, "gvrp": Number(st) == 1, "dynamicCreation": restricted == nil || Number(restricted) != 1}
		if f, ok := got[gvrpRegForbid+".1."+x]; ok {
			row["registration"] = Number(f) != 1
		}
		ports = append(ports, row)
	}

	// The six group tables, walked together in one stream.
	var bases []string
	var cols []int
	add := func(t string, cs ...int) {
		for _, c := range cs {
			bases = append(bases, t+"."+strconv.Itoa(c))
			cols = append(cols, c)
		}
	}
	add(vgMac, 3, 4)
	add(vgSubnet, 3, 4)
	add(vgProto, 3, 4)
	add(vgMacPort, 2, 3)
	add(vgSubnetPort, 2, 3)
	add(vgProtoPort, 2, 3)
	vbs, _ := r.boundedWalk(bases, 1000, true)
	in := func(t string, cs ...int) []Row {
		var bs []string
		for _, c := range cs {
			bs = append(bs, t+"."+strconv.Itoa(c))
		}
		return rowsOf(vbs, bs, cs)
	}

	macs := L{}
	for _, w := range in(vgMac, 3, 4) {
		if len(w.Index) != 7 {
			continue
		}
		macs = append(macs, M{"mac": macOfArcs(w.Index[:6]), "mask": w.Index[6], "group": Num(w.Cols[3])})
	}
	subnets := L{}
	for _, w := range in(vgSubnet, 3, 4) {
		if len(w.Index) != 5 {
			continue
		}
		subnets = append(subnets, M{"ip": arcsText(w.Index[:4]), "prefix": w.Index[4], "group": Num(w.Cols[3])})
	}
	protos := L{}
	for _, w := range in(vgProto, 3, 4) {
		x := w.Index
		if len(x) < 2 || len(x) != 2+x[1] {
			continue
		}
		frame := vgFrames[x[0]]
		if frame == "" {
			frame = "type " + strconv.Itoa(x[0])
		}
		var hex strings.Builder
		for _, b := range x[2:] {
			fmt.Fprintf(&hex, "%02x", b)
		}
		protos = append(protos, M{"frame": frame, "value": hex.String(), "group": Num(w.Cols[3])})
	}
	maps := func(t string) L {
		out := L{}
		for _, w := range in(t, 2, 3) {
			if len(w.Index) != 2 {
				continue
			}
			out = append(out, M{"ifIndex": w.Index[0], "group": w.Index[1], "vlan": Num(w.Cols[2])})
		}
		return out
	}
	return M{
		"gvrp":     M{"on": gvrpOn, "ports": ports},
		"groups":   M{"mac": macs, "subnet": subnets, "protocol": protos},
		"mappings": M{"mac": maps(vgMacPort), "subnet": maps(vgSubnetPort), "protocol": maps(vgProtoPort)},
	}, nil
}

func macOfArcs(x []int) string {
	parts := make([]string, len(x))
	for i, b := range x {
		parts[i] = fmt.Sprintf("%02x", b)
	}
	return strings.Join(parts, ":")
}

func arcsText(x []int) string {
	parts := make([]string, len(x))
	for i, b := range x {
		parts[i] = strconv.Itoa(b)
	}
	return strings.Join(parts, ".")
}
