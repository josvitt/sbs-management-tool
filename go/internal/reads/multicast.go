package reads

import "strconv"

// The Multicast pages the app added after the IGMP and MLD Snooping ones:
// Properties, Multicast Router Port, Forward All and Unregistered Multicast
// (the bridge's multicast tables), and IGMP and MLD Interface Settings and
// Proxy (the multicast router's). docs/SWITCH-NOTES.md, "Multicast pages",
// says what was proven on the switch.

const (
	mcBridgeOID = V + ".55.1.0"   // rlMacMulticastEnable
	mcUnregOID  = V + ".55.4.1.0" // rlMacMulticastUnregFilterEnable: a port's bit set filters
	// rlBrgMulticastInetManagerTable: INDEX { ip type (1 IPv4, 2 IPv6), VLAN };
	// 3 the forwarding method set. Its column 4 (in use) reads 3 on every
	// VLAN while filtering is off and is not shown (SWITCH-NOTES).
	mcForwardTable = V + ".117.2.1"
	// rlIgmpMldSnoopVlanTable (security.go snoopVlan): 10 learned router
	// ports, 11 static, 12 forbidden.
	mcSnoopTable = V + ".55.5.5.1"
	// dot1qForwardAllTable: INDEX { VLAN }; 1 every port, 2 static, 3 forbidden.
	mcFwdAllTable = "1.3.6.1.2.1.17.7.1.2.4.1"
)

// McForwarding are rlBrgMulticastInetManagerAdminVlanMode's values by the
// page's words.
var McForwarding = map[string]int{"mac-group": 1, "ip-group": 2, "ip-src-group": 3}

// McFamily is the address type of the tables indexed by one.
var McFamily = map[string]int{"ipv4": 1, "ipv6": 2}

func mcForwardingName(v any) any {
	n := int(Number(v))
	for k, x := range McForwarding {
		if x == n && v != nil {
			return k
		}
	}
	return nil
}

// mcListGet is how many port lists (126 or 128 bytes each) one GET asks
// for: 21 Forward All lists in one GET went unanswered on .253 (tooBig,
// 4.1.9.92, 15 Dec 2026), as FHS's 24 VLAN lists did.
const mcListGet = 8

// mcListRows is GetRows for columns of port lists, a few rows a request.
func (r *R) mcListRows(table string, cols []int, keys []string) []Row {
	per := max(1, mcListGet/len(cols))
	var out []Row
	for i := 0; i < len(keys); i += per {
		out = append(out, noErr(r.GetRows(table, cols, keys[i:min(len(keys), i+per)]))...)
	}
	return out
}

// ReadMulticast is the Multicast pages' reader: the bridge's multicast
// filtering, each VLAN's forwarding method, router ports and Forward All
// ports for IPv4 and IPv6, the ports that filter unregistered multicast,
// and the IGMP and MLD router and proxy settings (multicast_router.go).
func (r *R) ReadMulticast() (any, error) {
	s, err := r.GetScalars([]KV{{"bridge", mcBridgeOID}, {"unreg", mcUnregOID}}, 0)
	if err != nil {
		return nil, err
	}
	vlanIds, err := r.switchVlans()
	if err != nil {
		vlanIds = []int{}
	}
	var keys []string
	for _, v := range vlanIds {
		keys = append(keys, "1."+strconv.Itoa(v), "2."+strconv.Itoa(v))
	}
	fwd := map[string]Row{}
	for _, w := range noErr(r.GetRows(mcForwardTable, []int{3}, keys)) {
		fwd[w.Key] = w
	}
	snoop := map[string]Row{}
	for _, w := range r.mcListRows(mcSnoopTable, []int{10, 11, 12}, keys) {
		snoop[w.Key] = w
	}
	all := map[int]Row{}
	for _, w := range r.mcListRows(mcFwdAllTable, []int{2, 3}, Keys(vlanIds)) {
		all[w.Index[0]] = w
	}
	vlans := L{}
	for _, v := range vlanIds {
		row := M{"vlan": v}
		for fam, t := range McFamily {
			k := strconv.Itoa(t) + "." + strconv.Itoa(v)
			f, sn := fwd[k], snoop[k]
			row[fam] = M{"forwarding": mcForwardingName(f.Cols[3]), "routerLearned": PortList(sn.Cols[10]), "routerStatic": PortList(sn.Cols[11]), "routerForbidden": PortList(sn.Cols[12])}
		}
		if a, ok := all[v]; ok {
			row["forwardAll"] = M{"static": PortList(a.Cols[2]), "forbidden": PortList(a.Cols[3])}
		}
		vlans = append(vlans, row)
	}
	out := M{"bridgeFiltering": Truth(s["bridge"]), "vlans": vlans, "unregFiltering": PortList(s["unreg"])}
	for k, v := range r.readMcRouter(vlanIds) {
		out[k] = v
	}
	return out, nil
}
