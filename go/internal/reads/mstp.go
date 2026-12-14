package reads

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// The MSTP pages the app added in 2.107 (Spanning Tree > MSTP: Properties,
// Instance Settings, Interface Settings, VLAN to MSTP Instance), from
// CISCOSB-bridgemibobjects rldot1sMstp (vendor .57.6), read as part of the
// spanning tree reader (ReadStp). docs/SWITCH-NOTES.md, "MSTP pages", says
// what was proven on which firmware.
//
// The switch keeps two MST configurations: the active one and a pending one.
// The region name, revision and each VLAN's instance are set in the pending
// one and take effect when it is copied to the active one (PendingAction 1).
// An instance exists as a row of rldot1sMstpSwInstanceTable (its number, 1 to
// 4094, as the switch's page names it), which points at a row of
// rldot1sMstpInstanceTable (1 to 16).

const (
	mstpBase      = V + ".57.6"
	mstpMaxHops   = mstpBase + ".3.0"
	mstpName      = mstpBase + ".4.0"
	mstpRevision  = mstpBase + ".5.0"
	mstpVlanTable = mstpBase + ".6.1"
	mstpRegRoot   = mstpBase + ".9.0"
	mstpPendName  = mstpBase + ".11.0"
	mstpPendRev   = mstpBase + ".12.0"
	mstpAction    = mstpBase + ".13.0"
	mstpRemHops   = mstpBase + ".14.0"
	mstpInstVlans = mstpBase + ".15.1"
	mstpSwInst    = mstpBase + ".18.1"
)

var mstpScalars = []KV{{"mstpName", mstpName}, {"mstpRevision", mstpRevision}, {"mstpMaxHops", mstpMaxHops},
	{"mstpRegionalRoot", mstpRegRoot}, {"mstpRemainingHops", mstpRemHops}}

var (
	mstpPortState = map[int]string{1: "disabled", 2: "blocking", 3: "listening", 4: "learning", 5: "forwarding", 6: "broken"}
	mstpPortRole  = map[int]string{0: "unknown", 1: "disabled", 2: "alternate", 3: "backup", 4: "root", 5: "designated", 6: "master"}
)

// BridgeIDText is a BridgeId (two bytes of priority, six of MAC address) as
// the switch's page shows it: "32768-e4:4e:2d:4a:c3:2c". Nil when it isn't one.
func BridgeIDText(v any) any {
	b := BytesOf(v)
	if len(b) != 8 {
		return nil
	}
	return strconv.Itoa(int(b[0])<<8|int(b[1])) + "-" + secMacOf(b[2:])
}

// nameText is a fixed-size name padded with zero bytes, without them.
func nameText(v any) string {
	return strings.TrimRight(Text(v), "\x00")
}

// VlanRanges is a sorted list of VLAN IDs as "1,3,5-10".
func VlanRanges(v []int) string {
	sort.Ints(v)
	var parts []string
	for i := 0; i < len(v); {
		j := i
		for j+1 < len(v) && v[j+1] == v[j]+1 {
			j++
		}
		if j == i {
			parts = append(parts, strconv.Itoa(v[i]))
		} else {
			parts = append(parts, strconv.Itoa(v[i])+"-"+strconv.Itoa(v[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ",")
}

// ParseVlanRanges reads "1,3,5-10" (spaces allowed) as VLAN IDs 1 to 4094.
func ParseVlanRanges(s string) ([]int, error) {
	seen := map[int]bool{}
	var out []int
	bad := Fail("The VLANs must be a list like 1,3,5-10, each from 1 to 4094.")
	for _, part := range strings.Split(strings.ReplaceAll(s, " ", ""), ",") {
		if part == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(lo)
		if err != nil {
			return nil, bad
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(hi); err != nil {
				return nil, bad
			}
		}
		if a < 1 || b > 4094 || a > b {
			return nil, bad
		}
		for x := a; x <= b; x++ {
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		}
	}
	if len(out) == 0 {
		return nil, Fail("Name at least one VLAN.")
	}
	sort.Ints(out)
	return out, nil
}

// mstpVlans is the VLANs set in rldot1sMstpInstanceVlanTable's four
// 128-byte lists (VLANs 1-1024, 1025-2048, 2049-3072, 3073-4094).
func mstpVlans(cols map[int]any) []int {
	var out []int
	for _, v := range vlansOf([][]byte{BytesOf(cols[3]), BytesOf(cols[4]), BytesOf(cols[5]), BytesOf(cols[6])}) {
		out = append(out, v.(int))
	}
	return out
}

// readMstp is the MSTP part of ReadStp: the region, and each instance with
// its VLANs, bridge values and ports. Instances are read only when ReadStp's
// walk of rldot1sMstpInstanceTable found one (the table is empty until an
// instance is made, 4.1.9.92), so a switch without one costs nothing more.
func (r *R) readMstp(s M, haveInstances bool, portKeys []string, ifOf func(port int) any) M {
	out := M{"name": nameText(s["mstpName"]), "revision": Num(s["mstpRevision"]), "maxHops": Num(s["mstpMaxHops"]),
		"istMaster": BridgeIDText(s["mstpRegionalRoot"]), "remainingHops": Num(s["mstpRemainingHops"]), "instances": L{}}
	if !haveInstances {
		return out
	}
	sw, _ := r.WalkColumns(mstpSwInst, []int{2})
	inst, _ := r.WalkColumns(mstpInst, []int{5, 6, 7, 12, 13})
	instOf := map[int]map[int]any{}
	for _, w := range inst {
		instOf[w.Index[0]] = w.Cols
	}
	lists, _ := r.WalkColumns(mstpInstVlans, []int{3, 4, 5, 6})
	vlansIn := map[int][]int{}
	for _, w := range lists {
		if len(w.Index) == 2 && w.Index[0] == 1 { // 1: the active configuration
			vlansIn[w.Index[1]] = mstpVlans(w.Cols)
		}
	}
	list := L{}
	for _, w := range sw {
		id := w.Index[0]
		internal := int(Number(w.Cols[2]))
		// The instance's rows are under its number on .253 (4.1.9.92: the
		// row under the internal one was empty while instance 5 pointed at
		// 1), under the internal one where the two are the same; take
		// whichever has a row.
		key := id
		if instOf[id] == nil && instOf[internal] != nil {
			key = internal
		}
		c := instOf[key]
		if c == nil {
			c = map[int]any{}
		}
		// Only the ports the switch has: the table holds a row for every
		// bridge port number (424 on .253), most of them for no interface.
		keys := make([]string, len(portKeys))
		for i, k := range portKeys {
			keys[i] = strconv.Itoa(key) + "." + k
		}
		ports, _ := r.GetRows(mstpPort, []int{3, 4, 6, 8, 9, 10, 11, 12, 13}, keys)
		ip := L{}
		for _, p := range ports {
			if len(p.Index) != 2 || p.Index[0] != key {
				continue
			}
			var dport any
			if b := BytesOf(p.Cols[10]); len(b) == 2 {
				dport = fmt.Sprintf("%d-%d", b[0], b[1])
			}
			ip = append(ip, M{"port": p.Index[1], "ifIndex": ifOf(p.Index[1]), "priority": Num(p.Cols[3]),
				"state": NamedOrNil(mstpPortState, p.Cols[4]), "pathCost": Num(p.Cols[6]), "adminCost": Num(p.Cols[12]),
				"role": NamedOrNil(mstpPortRole, p.Cols[13]), "designatedBridge": BridgeIDText(p.Cols[9]),
				"designatedPort": dport, "designatedCost": Num(p.Cols[8]), "forwardTransitions": Num(p.Cols[11])})
		}
		list = append(list, M{"id": id, "internal": internal, "vlans": VlanRanges(vlansIn[key]),
			"priority": Num(c[12]), "designatedRoot": BridgeIDText(c[5]), "rootCost": Num(c[6]), "rootPort": Num(c[7]),
			"remainingHops": Num(c[13]), "ports": ip})
	}
	out["instances"] = list
	return out
}
