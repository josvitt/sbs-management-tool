package reads

import (
	"sort"
	"strconv"
)

// switch-stp.js readStp.

const (
	dot1d     = "1.3.6.1.2.1.17.2"
	stpPort   = dot1d + ".15.1"
	stpExt    = dot1d + ".19.1"
	basePort  = "1.3.6.1.2.1.17.1.4.1"
	rlStp     = V + ".57.2"
	rlStpPort = rlStp + ".13.1"
	bpduGuard = rlStp + ".24.1"
	pvstVlan  = V + ".57.9.1.1"
	pvstPort  = V + ".57.9.3.1"
	mstpInst  = V + ".57.6.1.1"
	mstpPort  = V + ".57.6.2.1"
)

var stpScalars = []KV{
	{"enable", rlStp + ".3.0"}, {"version", dot1d + ".16.0"}, {"priority", dot1d + ".2.0"}, {"type", rlStp + ".2.0"},
	{"supportedType", rlStp + ".19.0"}, {"filterBpdu", rlStp + ".21.0"}, {"loopbackGuard", rlStp + ".25.0"},
	{"maxAge", dot1d + ".12.0"}, {"helloTime", dot1d + ".13.0"}, {"forwardDelay", dot1d + ".14.0"}, {"pathCostDefault", dot1d + ".18.0"},
}

var (
	stpMode = map[int]string{0: "stp", 2: "rstp", 3: "mstp", 6: "pvst", 8: "rapid-pvst"}
	stpRole = map[int]string{1: "disabled", 2: "alternate", 3: "backup", 4: "root", 5: "designated", 6: "master"}
	stpP2P  = map[int]string{0: "on", 1: "off", 2: "auto"}
)

func byKey(rows []Row) map[string]map[int]any {
	out := map[string]map[int]any{}
	for _, w := range rows {
		out[w.Key] = w.Cols
	}
	return out
}

func colsOr(m map[string]map[int]any, k string) map[int]any {
	if c, ok := m[k]; ok {
		return c
	}
	return map[int]any{}
}

func (r *R) presentBridgePorts() ([]int, error) {
	list, err := r.PresentTypes()
	if err != nil {
		return nil, err
	}
	out := []int{}
	for _, p := range list {
		if (p.Type == 6 && p.IfIndex < 1000) || p.Type == 161 {
			out = append(out, p.IfIndex)
		}
	}
	sort.Ints(out)
	return out, nil
}

// ReadStp is readStp: everything the Spanning tree panel shows.
func (r *R) ReadStp() (any, error) {
	s, err := r.GetScalars(append(append([]KV{}, stpScalars...), mstpScalars...), 0)
	if err != nil {
		return nil, err
	}
	present, err := r.presentBridgePorts()
	if err != nil {
		return nil, err
	}
	ifRows, err := r.GetRows(basePort, []int{2}, Keys(present))
	if err != nil {
		return nil, err
	}
	ifOf := byKey(ifRows)
	std, err := r.GetRows(stpPort, []int{2, 4, 5}, Keys(present))
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(std))
	for i, w := range std {
		keys[i] = w.Key
	}
	extRows, err := r.GetRows(stpExt, []int{2, 3, 4, 6}, keys)
	if err != nil {
		return nil, err
	}
	rlRows, err := r.GetRows(rlStpPort, []int{4, 7, 9, 10, 12, 13}, keys)
	if err != nil {
		return nil, err
	}
	gRows, err := r.GetRows(bpduGuard, []int{1}, keys)
	if err != nil {
		return nil, err
	}
	ext, rl, guard := byKey(extRows), byKey(rlRows), byKey(gRows)
	ports := L{}
	for _, w := range std {
		x, y, g := colsOr(ext, w.Key), colsOr(rl, w.Key), colsOr(guard, w.Key)
		ifx := colsOr(ifOf, w.Key)[2]
		var ifv any
		if ifx != nil {
			ifv = jnum(Number(ifx))
		}
		ports = append(ports, M{
			"port": w.Index[0], "ifIndex": ifv,
			"enabled": Truth(w.Cols[4]), "priority": Num(w.Cols[2]), "cost": Num(w.Cols[5]),
			"adminCost": Num(x[6]), "edge": Truth(x[2]), "autoEdge": Truth(y[10]), "operEdge": Truth(x[3]),
			"p2p": Named(stpP2P, x[4]), "bpduGuard": Truth(g[1]), "rootGuard": Truth(y[9]), "tcnGuard": Truth(y[13]),
			"filterBpdu": Num(y[4]), "bpduHandling": Named(stpPortBpdu, y[4]), "role": Named(stpRole, y[7]),
		})
	}
	pvstPorts, _ := r.WalkColumns(pvstPort, []int{3, 4, 5})
	vlanRows, _ := r.WalkColumns(pvstVlan, []int{2, 3, 4, 5, 6})
	for _, p := range pvstPorts {
		found := false
		for _, v := range vlanRows {
			if v.Index[0] == p.Index[0] {
				found = true
				break
			}
		}
		if !found {
			vlanRows = append(vlanRows, Row{Index: []int{p.Index[0]}, Key: strconv.Itoa(p.Index[0]), Cols: map[int]any{}})
		}
	}
	sort.SliceStable(vlanRows, func(i, j int) bool { return vlanRows[i].Index[0] < vlanRows[j].Index[0] })
	vlans := L{}
	for _, v := range vlanRows {
		vp := L{}
		for _, p := range pvstPorts {
			if p.Index[0] == v.Index[0] {
				vp = append(vp, M{"port": idx(p.Index, 1), "cost": Num(p.Cols[3]), "priority": Num(p.Cols[4]), "rowStatus": Num(p.Cols[5])})
			}
		}
		vlans = append(vlans, M{"vlan": v.Index[0], "priority": Num(v.Cols[5]), "helloTime": Num(v.Cols[2]),
			"forwardDelay": Num(v.Cols[3]), "maxAge": Num(v.Cols[4]), "rowStatus": Num(v.Cols[6]), "ports": vp})
	}
	mstpPorts, _ := r.WalkColumns(mstpPort, []int{3, 12})
	instRows, _ := r.WalkColumns(mstpInst, []int{12})
	instances := L{}
	for _, in := range instRows {
		ip := L{}
		for _, p := range mstpPorts {
			if p.Index[0] == in.Index[0] {
				ip = append(ip, M{"port": idx(p.Index, 1), "priority": Num(p.Cols[3]), "adminCost": Num(p.Cols[12])})
			}
		}
		instances = append(instances, M{"instance": in.Index[0], "priority": Num(in.Cols[12]), "ports": ip})
	}
	return M{
		"enabled": Truth(s["enable"]), "mode": Named(stpMode, s["version"]), "priority": Num(s["priority"]),
		"type": Num(s["type"]), "supportedType": Num(s["supportedType"]), "filterBpdu": Truth(s["filterBpdu"]),
		"loopbackGuard": Truth(s["loopbackGuard"]), "pathCostDefault": Num(s["pathCostDefault"]), "pathCost": Named(stpPathCost, s["pathCostDefault"]),
		// The Bridge Settings timers in seconds (the switch holds hundredths).
		"timers": M{"maxAge": centi(s["maxAge"]), "helloTime": centi(s["helloTime"]), "forwardDelay": centi(s["forwardDelay"])},
		"ports":  ports, "vlans": vlans, "instances": instances,
		"mstp": r.readMstp(s, len(instRows) > 0, keys, func(port int) any {
			if c := colsOr(ifOf, strconv.Itoa(port)); c[2] != nil {
				return jnum(Number(c[2]))
			}
			return nil
		}),
	}, nil
}

// centi is a Timeout (hundredths of a second) in whole seconds, or nil.
func centi(v any) any {
	if x := Num(v); x != nil {
		return jnum(float64(int(Number(x)) / 100))
	}
	return nil
}
