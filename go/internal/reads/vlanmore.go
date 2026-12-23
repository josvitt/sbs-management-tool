package reads

import (
	"sort"
	"strconv"
)

// Private VLAN Settings, both Multicast TV VLAN folders and the two VLAN
// Translation pages (the switch's VLAN Management menu). Decoded from the
// rows vlan-more-probe made on .253 (4.1.9.92, 14 Dec 2026,
// docs/SWITCH-NOTES.md "Private VLAN, Multicast TV VLAN and VLAN
// Translation"):
//
//   - A private VLAN is vlanPrivateTable (V.48.59.1), indexed by the VLAN:
//     col 2 the type (1 primary, 2 isolated, 3 community), col 3 the primary
//     it belongs to (Gauge32, read-only), col 4 RowStatus. Each secondary's
//     association is vlanPrivateMapTable (V.48.60.1), indexed by primary and
//     secondary, col 7 RowStatus; col 3 is the promiscuous ports and col 4
//     the host ports of that pair, as port lists.
//   - A multicast TV group range is rlIgmpSnoopMulticastTvTable
//     (V.55.2.10.1), indexed by the TV VLAN and the first group's four
//     bytes: col 3 RowStatus, col 4 the number of groups. (The newer
//     rlIgmpMldSnoopMulticastTvTable answers "Set function was not bound".)
//   - An access port's multicast TV VLAN is vlanAccessPortModeMcstTvVlanId
//     (V.48.62.1.2, Gauge32, 0 for none), by ifIndex.
//   - A CPE VLAN's multicast TV VLAN is vlanTriplePlayTable (V.48.51.1),
//     indexed by the CPE VLAN: col 2 the TV VLAN (Gauge32), col 3 RowStatus.
//   - The customer ports of a TV VLAN are the port list
//     vlanTriplePlayMulticastTvMulticastTvPortList (V.48.52.1.2), by VLAN.
//     "switchport mode customer" reads 15 in vlanPortModeState.
//   - Protocol Handling's Default Tunneling CoS is vlanMappingCosValue
//     (V.48.79.0); VLAN Mapping needs TCAM room (rsMaxVlanMapping, 0 on .253).

const (
	pvlType      = V + ".48.59.1"
	pvlMap       = V + ".48.60.1"
	tvGroups     = V + ".55.2.10.1"
	tvAccess     = V + ".48.62.1.2"
	tvCpe        = V + ".48.51.1"
	tvPorts      = V + ".48.52.1.2"
	portModeOID  = V + ".48.22.1.1"
	mapCos       = V + ".48.79.0"
	mapMax       = V + ".29.8.15.3.0"
	mapMaxNext   = V + ".29.8.15.4.0"
	mapOneToOne  = V + ".48.78.1"
	mapTunnel    = V + ".48.77.1"
	modeAccess   = 11
	modeCustomer = 15

	modePrivatePromiscuous = 13
	modePrivateHost        = 14
)

// ReadVlanMore is everything the Private VLAN, Multicast TV VLAN and VLAN
// Translation pages show.
func (r *R) ReadVlanMore() (any, error) {
	present, err := r.presentBridgePorts()
	if err != nil {
		return nil, err
	}
	// The scalars, then each port's mode and multicast TV VLAN, in one run
	// of GETs (30 varbinds each).
	oids := []string{mapCos, mapMax, mapMaxNext}
	for _, p := range present {
		x := strconv.Itoa(p)
		oids = append(oids, portModeOID+"."+x, tvAccess+"."+x)
	}
	got, err := r.getAll(oids)
	if err != nil {
		return nil, err
	}
	ports := L{}
	customer := false
	for _, p := range present {
		x := strconv.Itoa(p)
		m, ok := got[portModeOID+"."+x]
		if !ok {
			continue
		}
		row := M{"ifIndex": p, "mode": Num(m)}
		if Number(m) == modeAccess {
			row["tvVlan"] = Num(got[tvAccess+"."+x])
		}
		if Number(m) == modeCustomer {
			customer = true
			row["tvVlans"] = L{}
		}
		ports = append(ports, row)
	}

	// The four tables in one walk.
	var bases []string
	var cols []int
	add := func(t string, cs ...int) {
		for _, c := range cs {
			bases = append(bases, t+"."+strconv.Itoa(c))
			cols = append(cols, c)
		}
	}
	add(pvlType, 2, 4)
	add(pvlMap, 3, 4, 7)
	add(tvGroups, 3, 4)
	add(tvCpe, 2, 3)
	add(vlanStatic, 5)
	vbs, _ := r.boundedWalk(bases, 2000, true)
	in := func(t string, cs ...int) []Row {
		var bs []string
		for _, c := range cs {
			bs = append(bs, t+"."+strconv.Itoa(c))
		}
		return rowsOf(vbs, bs, cs)
	}

	vlans := []int{}
	for _, w := range in(vlanStatic, 5) {
		if len(w.Index) == 1 && w.Index[0] >= 1 && w.Index[0] <= 4094 {
			vlans = append(vlans, w.Index[0])
		}
	}
	sort.Ints(vlans)

	// Private VLANs: each primary with its isolated VLAN and communities.
	types := map[int]int{}
	for _, w := range in(pvlType, 2, 4) {
		if len(w.Index) == 1 {
			types[w.Index[0]] = int(Number(w.Cols[2]))
		}
	}
	assoc := map[int][]int{}
	joined := map[int]M{}
	for _, w := range in(pvlMap, 3, 4, 7) {
		if len(w.Index) == 2 {
			for _, p := range present {
				host, prom := portBit(w.Cols[4], p), portBit(w.Cols[3], p)
				if !host && !prom {
					continue
				}
				j := joined[p]
				if j == nil {
					j = M{"ifIndex": p, "primary": w.Index[0], "host": host, "secondaries": []int{}}
					joined[p] = j
				}
				j["secondaries"] = append(j["secondaries"].([]int), w.Index[1])
			}
			assoc[w.Index[0]] = append(assoc[w.Index[0]], w.Index[1])
		}
	}
	pvPorts := L{}
	for _, p := range present {
		if j := joined[p]; j != nil {
			pvPorts = append(pvPorts, j)
		}
	}
	private := L{}
	var primaries []int
	for v, t := range types {
		if t == 1 {
			primaries = append(primaries, v)
		}
	}
	sort.Ints(primaries)
	for _, p := range primaries {
		var isolated any
		community := []int{}
		sec := assoc[p]
		sort.Ints(sec)
		for _, s := range sec {
			switch types[s] {
			case 2:
				isolated = s
			case 3:
				community = append(community, s)
			}
		}
		private = append(private, M{"primary": p, "isolated": isolated, "shared": community})
	}
	// Secondary VLANs with no primary yet (the switch keeps them).
	loose := L{}
	for v, t := range types {
		if t == 2 || t == 3 {
			found := false
			for _, s := range assoc {
				for _, x := range s {
					found = found || x == v
				}
			}
			if !found {
				loose = append(loose, M{"vlan": v, "type": map[int]string{2: "isolated", 3: "community"}[t]})
			}
		}
	}

	groups := L{}
	for _, w := range in(tvGroups, 3, 4) {
		if len(w.Index) != 5 {
			continue
		}
		start := arcsText(w.Index[1:])
		size := int64(Number(w.Cols[4]))
		if size < 1 {
			size = 1
		}
		end := uint32ToIP(ipNum(start) + uint32(size-1))
		groups = append(groups, M{"vlan": w.Index[0], "start": start, "end": end, "size": size})
	}
	cpe := L{}
	for _, w := range in(tvCpe, 2, 3) {
		if len(w.Index) == 1 {
			cpe = append(cpe, M{"cpe": w.Index[0], "vlan": Num(w.Cols[2])})
		}
	}

	// The customer ports of each VLAN, only when a port is in customer mode.
	if customer {
		var lists []string
		for _, v := range vlans {
			lists = append(lists, tvPorts+"."+strconv.Itoa(v))
		}
		pl, err := r.getAll(lists)
		if err == nil {
			for _, row := range ports {
				pr := row.(M)
				if Number(pr["mode"]) != modeCustomer {
					continue
				}
				ifx := pr["ifIndex"].(int)
				mine := L{}
				for _, v := range vlans {
					if b, ok := pl[tvPorts+"."+strconv.Itoa(v)].([]byte); ok && portBit(b, ifx) {
						mine = append(mine, v)
					}
				}
				pr["tvVlans"] = mine
			}
		}
	}

	// VLAN Translation: the mappings only when the TCAM has room for them.
	mapping := M{"cos": Num(got[mapCos]), "max": Num(got[mapMax]), "maxAfterReset": Num(got[mapMaxNext]), "oneToOne": L{}, "tunnel": L{}}
	if Number(got[mapMax]) > 0 {
		one, _ := r.WalkColumns(mapOneToOne, []int{1, 2, 4})
		rows := L{}
		for _, w := range one {
			if len(w.Index) >= 1 {
				rows = append(rows, M{"ifIndex": w.Index[0], "source": Num(w.Cols[1]), "translated": Num(w.Cols[2])})
			}
		}
		mapping["oneToOne"] = rows
		tun, _ := r.WalkColumns(mapTunnel, []int{1, 2, 7})
		rows = L{}
		for _, w := range tun {
			if len(w.Index) >= 1 {
				rows = append(rows, M{"ifIndex": w.Index[0], "source": Num(w.Cols[1]), "translated": Num(w.Cols[2])})
			}
		}
		mapping["tunnel"] = rows
	}

	vl := L{}
	for _, v := range vlans {
		vl = append(vl, v)
	}
	return M{
		"vlans":   vl,
		"private": M{"vlans": private, "unassociated": loose, "ports": pvPorts},
		"tv":      M{"groups": groups, "cpe": cpe, "ports": ports},
		"mapping": mapping,
	}, nil
}

// getAll GETs objects 30 to a PDU and keeps the ones the switch has.
func (r *R) getAll(oids []string) (map[string]any, error) {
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
	return got, nil
}

func uint32ToIP(n uint32) string {
	return strconv.Itoa(int(n>>24)) + "." + strconv.Itoa(int(n>>16&255)) + "." + strconv.Itoa(int(n>>8&255)) + "." + strconv.Itoa(int(n&255))
}
