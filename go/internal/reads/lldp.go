package reads

import (
	"net"
	"sort"
	"strconv"
	"strings"
)

// The LLDP pages (Administration > Discovery - LLDP: LLDP Port Status and
// LLDP Local Information), from LLDP-MIB lldpLocalSystemData, the 802.3 and
// LLDP-MED extensions and CISCOSB-LLDP-MIB (vendor .110). Both are read when
// the page asks (/api/lldp/status, /api/lldp/local), not in the collection.
// docs/SWITCH-NOTES.md, "LLDP pages", says what was proven on which firmware.

var (
	lldpLoc        = lldpRoot + ".3"
	lldpLocPort    = lldpLoc + ".7.1"
	lldpManAddrV2  = V + ".110.1.7.1.1.4"
	lldpRem        = lldpRoot + ".4.1.1"
	lldpMedLocRoot = lldpRoot + ".5.1.1.2"
	lldpMedPolicy  = lldpMedLocRoot + ".1.1"
	lldpMedPse     = lldpMedLocRoot + ".11.1"
	lldpMedRemType = lldpRoot + ".5.1.1.3.5.1"
	lldpMedRemPd   = lldpRoot + ".5.1.1.3.7.1"
	lldpLocAgg     = lldpRoot + ".5.4623.1.2.3.1"
	lldpLocMdi     = lldpRoot + ".5.4623.1.2.2.1"
	lldpLoc4Wire   = V + ".110.1.5.1.1"

	lldpChassisSub = map[int]string{1: "Chassis component", 2: "Interface alias", 3: "Port component", 4: "MAC address", 5: "Network address", 6: "Interface name", 7: "Local"}
	lldpPortSub    = map[int]string{1: "Interface alias", 2: "Port component", 3: "MAC address", 4: "Network address", 5: "Interface name", 6: "Agent circuit ID", 7: "Local"}
	lldpSysCaps    = []string{"Other", "Repeater", "Bridge", "WLAN access point", "Router", "Telephone", "DOCSIS cable device", "Station only"}
	lldpMedCaps    = []string{"Capabilities", "Network policy", "Location", "Extended PSE", "Extended PD", "Inventory"}
	lldpMedClass   = map[int]string{0: "Not defined", 1: "Endpoint class 1", 2: "Endpoint class 2", 3: "Endpoint class 3", 4: "Network connectivity"}
	lldpPoeType    = map[int]string{1: "Unknown", 2: "Power sourcing entity", 3: "Powered device", 4: "None"}
	lldpPseSource  = map[int]string{1: "Unknown", 2: "Primary", 3: "Backup"}
	lldpPdSource   = map[int]string{1: "Unknown", 2: "From PSE", 3: "Local", 4: "Local and PSE"}
	lldpPriority   = map[int]string{1: "Unknown", 2: "Critical", 3: "High", 4: "Low"}
	lldpMdiClass   = map[int]string{1: "PSE", 2: "PD"}
	lldpPowerPairs = map[int]string{1: "Signal", 2: "Spare"}
)

// lldpCapNames is the names of the bits set in an LLDP capability map, from
// the first byte only: .253 sends 0x2861 and its own page shows only the
// first byte's Bridge and Router.
func lldpCapNames(v any, names []string) L {
	b := BytesOf(v)
	out := L{}
	for i, n := range names {
		if i < len(b)*8 && b[i>>3]&(0x80>>(i&7)) != 0 {
			out = append(out, n)
		}
	}
	return out
}

// lldpGlobal is the switch's own LLDP identity, the top of both pages.
func (r *R) lldpGlobal() (M, error) {
	s, err := r.GetScalars([]KV{{"chassisSub", lldpLoc + ".1.0"}, {"chassisId", lldpLoc + ".2.0"}, {"sysName", lldpLoc + ".3.0"},
		{"sysDesc", lldpLoc + ".4.0"}, {"capSupported", lldpLoc + ".5.0"}, {"capEnabled", lldpLoc + ".6.0"}}, 0)
	if err != nil {
		return nil, err
	}
	id := any(Text(s["chassisId"]))
	if Number(s["chassisSub"]) == 4 {
		id = MacOf(s["chassisId"])
	}
	return M{"chassisIdSubtype": NamedOrNil(lldpChassisSub, s["chassisSub"]), "chassisId": id,
		"sysName": Text(s["sysName"]), "sysDesc": Text(s["sysDesc"]),
		"capSupported": lldpCapNames(s["capSupported"], lldpSysCaps), "capEnabled": lldpCapNames(s["capEnabled"], lldpSysCaps)}, nil
}

// tenthsW is a power in tenths of a watt as watts.
func tenthsW(v any) any {
	if v == nil {
		return nil
	}
	return jnum(Number(v) / 10)
}

// ReadLldpStatus is LLDP Port Status: the switch's identity and, per port,
// LLDP and LLDP-MED on or off, the local and remote PoE LLDP-MED reports,
// the neighbours and the first one's capabilities.
func (r *R) ReadLldpStatus() (M, error) {
	g, err := r.lldpGlobal()
	if err != nil {
		return nil, err
	}
	ports, err := r.PresentPorts()
	if err != nil {
		return nil, err
	}
	sort.Ints(ports)
	keys := Keys(ports)
	sc, err := r.GetScalars([]KV{{"type", lldpMedLocRoot + ".10.0"}, {"source", lldpMedLocRoot + ".12.0"}}, 0)
	if err != nil {
		return nil, err
	}
	admin := byIndex(orEmpty(r.GetRows(lldpPorts, []int{2}, keys)))
	med := byIndex(orEmpty(r.GetRows(lldpMedPorts, []int{2}, keys)))
	pse := byIndex(orEmpty(r.GetRows(lldpMedPse, []int{1, 2}, keys)))
	portSub := orEmpty(r.GetRows(lldpLocPort, []int{2}, keys[:min(1, len(keys))]))
	if len(portSub) > 0 {
		g["portIdSubtype"] = NamedOrNil(lldpPortSub, portSub[0].Cols[2])
	}

	// Neighbours: lldpRemTable is indexed by time mark, local port, remote index.
	type nb struct {
		count int
		first L
		key   string
	}
	nbs := map[int]*nb{}
	for _, w := range noErr(r.WalkColumns(lldpRem, []int{12})) {
		if len(w.Index) < 3 {
			continue
		}
		n := nbs[w.Index[1]]
		if n == nil {
			n = &nb{first: lldpCapNames(w.Cols[12], lldpSysCaps), key: w.Key}
			nbs[w.Index[1]] = n
		}
		n.count++
	}
	remType := map[int]any{}
	for _, w := range noErr(r.WalkColumns(lldpMedRemType, []int{1})) {
		if len(w.Index) >= 3 {
			if _, ok := remType[w.Index[1]]; !ok {
				remType[w.Index[1]] = w.Cols[1]
			}
		}
	}
	remPd := map[int]map[int]any{}
	for _, w := range noErr(r.WalkColumns(lldpMedRemPd, []int{1, 2, 3})) {
		if len(w.Index) >= 3 {
			if _, ok := remPd[w.Index[1]]; !ok {
				remPd[w.Index[1]] = w.Cols
			}
		}
	}

	out := L{}
	for _, p := range ports {
		row := M{"ifIndex": p, "admin": Named(lldpAdmin, colOf(admin, p, 2)), "med": medOn(colOf(med, p, 2)), "neighbours": 0, "neighbourCaps": L{}}
		if c := pse[p]; c != nil {
			row["localPoe"] = M{"type": NamedOrNil(lldpPoeType, sc["type"]), "source": NamedOrNil(lldpPseSource, sc["source"]),
				"priority": NamedOrNil(lldpPriority, c[2]), "valueW": tenthsW(c[1])}
		}
		if t, ok := remType[p]; ok {
			rp := M{"type": NamedOrNil(lldpPoeType, t)}
			if c := remPd[p]; c != nil {
				rp["source"], rp["priority"], rp["valueW"] = NamedOrNil(lldpPdSource, c[2]), NamedOrNil(lldpPriority, c[3]), tenthsW(c[1])
			}
			row["remotePoe"] = rp
		}
		if n := nbs[p]; n != nil {
			row["neighbours"], row["neighbourCaps"] = n.count, n.first
		}
		out = append(out, row)
	}
	return M{"global": g, "ports": out}, nil
}

// byIndex is rows by their first index.
func byIndex(rows []Row) map[int]map[int]any {
	out := map[int]map[int]any{}
	for _, w := range rows {
		if len(w.Index) > 0 {
			out[w.Index[0]] = w.Cols
		}
	}
	return out
}

func colOf(m map[int]map[int]any, k, c int) any {
	if r := m[k]; r != nil {
		return r[c]
	}
	return nil
}

// medOn is whether LLDP-MED is on for a port: it sends the capabilities
// TLV, which every other LLDP-MED TLV needs.
func medOn(tx any) any {
	b, ok := tx.([]byte)
	if !ok {
		return nil
	}
	return len(b) > 0 && b[0]&0x80 != 0
}

// lldpManAddrs is the management addresses LLDP sends on a port: the IPv4
// one, and IPv6 global and link-local. LLDP-MIB's lldpLocManAddrTable is
// empty on .253; CISCOSB-LLDP-MIB's rlLldpV2 table (.110.1.7.1.1, indexed by
// the port, the address subtype, its length and its bytes) has a row for
// each port's address.
func (r *R) lldpManAddrs(ifx int) M {
	out := M{"ipv4": nil, "ipv6Global": nil, "ipv6LinkLocal": nil}
	base := lldpManAddrV2 + "." + strconv.Itoa(ifx)
	vbs, _ := r.WalkRaw(base, 8)
	for _, vb := range vbs {
		if vb.IsErr() || !strings.HasPrefix(vb.OID, base+".") {
			continue
		}
		ix := Ints(strings.TrimPrefix(vb.OID, base+"."))
		if len(ix) < 2 || len(ix) != 2+ix[1] {
			continue
		}
		b := make([]byte, ix[1])
		for i := range b {
			b[i] = byte(ix[2+i])
		}
		switch {
		case ix[0] == 1 && len(b) == 4 && out["ipv4"] == nil:
			out["ipv4"] = net.IP(b).String()
		case ix[0] == 2 && len(b) == 16:
			ip := net.IP(b)
			if ip.IsLinkLocalUnicast() {
				if out["ipv6LinkLocal"] == nil {
					out["ipv6LinkLocal"] = ip.String()
				}
			} else if out["ipv6Global"] == nil {
				out["ipv6Global"] = ip.String()
			}
		}
	}
	return out
}

// ReadLldpLocal is LLDP Local Information: what the switch advertises by
// LLDP on one port.
func (r *R) ReadLldpLocal(ifIndex any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	k := []string{strconv.Itoa(ifx)}
	g, err := r.lldpGlobal()
	if err != nil {
		return nil, err
	}
	out := M{"ifIndex": ifx, "global": g}
	one := func(table string, cols []int) map[int]any {
		rows := orEmpty(r.GetRows(table, cols, k))
		if len(rows) == 0 {
			return map[int]any{}
		}
		return rows[0].Cols
	}
	lp := one(lldpLocPort, []int{2, 3, 4})
	g["portIdSubtype"] = NamedOrNil(lldpPortSub, lp[2])
	out["portId"], out["portDesc"] = Text(lp[3]), Text(lp[4])
	out["management"] = r.lldpManAddrs(ifx)

	d3 := one(nbLocDot3, []int{1, 2, 3, 4})
	out["macPhy"] = M{"autonegSupported": Truth(d3[1]), "autonegEnabled": Truth(d3[2]), "advertised": capWords(d3[3]), "mau": Num(d3[4]), "mauWords": mauWords(d3[4])}
	fr := one(nbLocFrame, []int{1})
	out["maxFrame"] = nz(fr[1])
	ag := one(lldpLocAgg, []int{1, 2})
	agb := BytesOf(ag[1])
	out["aggregation"] = M{"capable": len(agb) > 0 && agb[0]&0x80 != 0, "enabled": len(agb) > 0 && agb[0]&0x40 != 0, "portId": Num(ag[2])}
	// EEE: the wake times LLDP sends, while EEE runs on the port (its
	// own page shows N/A otherwise).
	ee := one(nbLocEee, []int{2, 3, 5, 6})
	eon := one(eeePorts, []int{4})
	out["eee"] = M{"tx": nil, "rx": nil, "remoteTxEcho": nil, "remoteRxEcho": nil}
	if Truth(eon[4]) == true {
		out["eee"] = M{"tx": Num(ee[2]), "rx": Num(ee[5]), "remoteTxEcho": Num(ee[3]), "remoteRxEcho": Num(ee[6])}
	}
	md := one(lldpLocMdi, []int{1, 2, 3, 4, 5, 6})
	out["mdiPower"] = M{"portClass": NamedOrNil(lldpMdiClass, md[1]), "supported": Truth(md[2]), "enabled": Truth(md[3]),
		"pairControl": Truth(md[4]), "pairs": NamedOrNil(lldpPowerPairs, md[5]), "class": Num(md[6])}
	fw := one(lldpLoc4Wire, []int{1, 2, 3, 4})
	out["fourWire"] = M{"supported": Truth(fw[1]), "detectionRequired": Truth(fw[2]), "pdDesired": Truth(fw[3]), "pdOperational": Truth(fw[4])}

	mp := one(lldpMedPorts, []int{1, 2})
	sc, err := r.GetScalars([]KV{{"class", lldpRoot + ".5.1.1.1.1.0"}, {"type", lldpMedLocRoot + ".10.0"}, {"source", lldpMedLocRoot + ".12.0"},
		{"hw", lldpMedLocRoot + ".2.0"}, {"fw", lldpMedLocRoot + ".3.0"}, {"sw", lldpMedLocRoot + ".4.0"}, {"serial", lldpMedLocRoot + ".5.0"},
		{"mfg", lldpMedLocRoot + ".6.0"}, {"model", lldpMedLocRoot + ".7.0"}, {"asset", lldpMedLocRoot + ".8.0"}}, 0)
	if err != nil {
		return nil, err
	}
	out["med"] = M{"supported": lldpCapNames(mp[1], lldpMedCaps), "current": lldpCapNames(mp[2], lldpMedCaps), "deviceClass": NamedOrNil(lldpMedClass, sc["class"])}
	ps := one(lldpMedPse, []int{1, 2})
	out["pse"] = M{"type": NamedOrNil(lldpPoeType, sc["type"]), "source": NamedOrNil(lldpPseSource, sc["source"]),
		"priority": NamedOrNil(lldpPriority, ps[2]), "valueW": tenthsW(ps[1])}
	out["inventory"] = M{"hardware": Text(sc["hw"]), "firmware": Text(sc["fw"]), "software": Text(sc["sw"]), "serial": Text(sc["serial"]),
		"manufacturer": Text(sc["mfg"]), "model": Text(sc["model"]), "asset": Text(sc["asset"])}

	loc := M{"civic": nil, "coordinate": nil, "elin": nil}
	for sub, kind := range map[int]string{2: "coordinate", 3: "civic", 4: "elin"} {
		if b := r.GetBytes(lldpMedLoc + ".2." + k[0] + "." + strconv.Itoa(sub)); len(b) > 0 {
			loc[kind] = locationOf(kind, b)
		}
	}
	out["location"] = loc

	// The network policies LLDP-MED sends on the port, by application.
	pol := L{}
	for _, w := range noErr(r.WalkColumns(lldpMedPolicy, []int{2, 3, 4, 5, 6})) {
		if len(w.Index) < 2 || w.Index[0] != ifx {
			continue
		}
		app := "unknown"
		if len(w.Index) >= 3 {
			if a := policyApps[w.Index[2]]; a != "" {
				app = a
			}
		}
		vt := "Untagged"
		if Truth(w.Cols[6]) == true {
			vt = "Tagged"
		}
		pol = append(pol, M{"app": app, "vlan": Num(w.Cols[2]), "vlanType": vt, "priority": Num(w.Cols[3]), "dscp": Num(w.Cols[4]), "unknown": Truth(w.Cols[5])})
	}
	out["policies"] = pol
	return out, nil
}

// The LLDP Statistics page (LLDP-MIB lldpStatsTxPortTable and
// lldpStatsRxPortTable, indexed by the port's ifIndex on these switches).
const (
	lldpStatsTx = "1.0.8802.1.1.2.1.2.6.1"
	lldpStatsRx = "1.0.8802.1.1.2.1.2.7.1"
)

// ReadLldpStatistics is the LLDP Statistics table: for each front port the
// frames sent, the frames received (total, discarded, with errors), the
// TLVs received that were discarded or not recognised, and how many
// neighbours aged out.
func (r *R) ReadLldpStatistics() (M, error) {
	ports, err := r.PresentPorts()
	if err != nil {
		return nil, err
	}
	sort.Ints(ports)
	var front []int
	for _, p := range ports {
		if p < 1000 {
			front = append(front, p)
		}
	}
	keys := Keys(front)
	tx := byIndex(orEmpty(r.GetRows(lldpStatsTx, []int{2}, keys)))
	rx := byIndex(orEmpty(r.GetRows(lldpStatsRx, []int{2, 3, 4, 5, 6, 7}, keys)))
	out := L{}
	for _, p := range front {
		out = append(out, M{"ifIndex": p, "txTotal": CounterValue(colOf(tx, p, 2)),
			"rxTotal": CounterValue(colOf(rx, p, 4)), "rxDiscarded": CounterValue(colOf(rx, p, 2)), "rxErrors": CounterValue(colOf(rx, p, 3)),
			"tlvsDiscarded": CounterValue(colOf(rx, p, 5)), "tlvsUnrecognized": CounterValue(colOf(rx, p, 6)),
			"deletions": CounterValue(colOf(rx, p, 7))})
	}
	return M{"ports": out}, nil
}
