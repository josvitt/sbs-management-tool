package reads

import (
	"regexp"
	"sort"
	"strconv"
)

// switch-watch.js readWatch: the Drops and hardware cards.

var (
	stormOper    = V + ".77.13.1"
	tcamT        = V + ".204.1.1.1"
	resourceT    = V + ".204.2.1.1"
	componentsT  = V + ".243.1.1"
	ifXEntry     = "1.3.6.1.2.1.31.1.1.1"
	aclDeny      = V + ".88.42.1"
	aclDenyOther = V + ".88.43.0"
	tcamPool     = map[int]string{1: "router", 2: "iscsi", 3: "voip", 4: "misc"}
	resRouteType = map[int]string{1: "ipv4", 2: "ipv6", 3: "ipmv4", 4: "ipmv6", 5: "nonIp", 6: "ipv4Policy", 7: "ipv6Policy", 8: "vlanMapping", 9: "totalCount"}
	sfpType      = map[int]string{5: "temperature", 6: "supply", 7: "txBias", 8: "txPower", 9: "rxPower"}
	sfpTypeOrder = []int{5, 6, 7, 8, 9}
	// Yes or no results of the module: 1 yes, 0 no (.253's cabled module
	// answered data ready 1, loss of signal 0, transmitter fault 0).
	sfpFlag      = map[int]string{10: "dataReady", 11: "los", 12: "txFault"}
	sfpFlagOrder = []int{10, 11, 12}
	phyUnits     = map[int]string{1: "integer", 6: "meter", 7: "degree", 8: "microVolt", 10: "microAmper", 11: "microWatt", 15: "dbm", 16: "decidbm", 17: "milidbm"}
	phyAlarm     = map[int]string{3: "lowWarning", 4: "highWarning", 5: "lowAlarm", 6: "highAlarm"}
	dropTimeRe   = regexp.MustCompile(`^(\d{2})(\d{2})(\d{4})(\d{2})(\d{2})(\d{2})$`)
	printableRe  = regexp.MustCompile(`^[\x20-\x7e]+$`)
	hexWordsRe   = regexp.MustCompile(`(?i)^[0-9a-f]{2}( [0-9a-f]{2})+$`)
)

func dropTime(v any) any {
	t := ""
	if v != nil {
		t = jsTrim(Text(v))
	}
	if m := dropTimeRe.FindStringSubmatch(t); m != nil {
		return m[1] + "-" + m[2] + "-" + m[3] + " " + m[4] + ":" + m[5] + ":" + m[6]
	}
	if t == "" {
		return nil
	}
	return t
}

func (r *R) readQueues() (L, error) {
	rows, err := r.WalkColumns(queueStats, []int{4, 6})
	if err != nil {
		return nil, err
	}
	out := L{}
	by := map[int]M{}
	for _, w := range rows {
		ifIndex := w.Index[0]
		p, ok := by[ifIndex]
		if !ok {
			p = M{"ifIndex": ifIndex, "queues": L{}}
			by[ifIndex] = p
			out = append(out, p)
		}
		p["queues"] = append(p["queues"].(L), M{"queue": idx(w.Index, 1), "txPackets": CounterValue(w.Cols[4]), "droppedPackets": CounterValue(w.Cols[6])})
	}
	return out, nil
}

func (r *R) readStormDrops(ifs []int) (L, error) {
	var keys []string
	for _, i := range ifs {
		for t := 1; t <= 6; t++ {
			keys = append(keys, strconv.Itoa(i)+"."+strconv.Itoa(t))
		}
	}
	rows, err := r.GetRows(stormOper, []int{1, 2}, keys)
	if err != nil {
		return nil, err
	}
	out := make([]M, len(rows))
	var dropped []int
	for i, w := range rows {
		t := traffic[At(w.Index, 1)]
		if t == "" {
			t = arcStr(w.Index, 1)
		}
		out[i] = M{"ifIndex": w.Index[0], "traffic": t, "droppedBytes": CounterValue(w.Cols[2]), "passedBytes": CounterValue(w.Cols[1]), "lastDrop": nil}
		if f, ok := out[i]["droppedBytes"].(float64); ok && f > 0 {
			dropped = append(dropped, i)
		}
	}
	for i := 0; i < len(dropped); i += 30 {
		part := dropped[i:min(len(dropped), i+30)]
		oids := make([]string, len(part))
		for k, j := range part {
			oids[k] = stormOper + ".3." + rows[j].Key
		}
		vbs, err := r.GetChunk(oids)
		if err != nil {
			continue
		}
		for n, vb := range vbs {
			if !vb.IsErr() && n < len(part) {
				out[part[n]]["lastDrop"] = dropTime(vb.Value)
			}
		}
	}
	l := L{}
	for _, m := range out {
		l = append(l, m)
	}
	return l, nil
}

func moduleText(v any) any {
	if v == nil {
		return nil
	}
	var t string
	if b, ok := v.([]byte); ok {
		t = latin1Ints(bytesToInts(b))
	} else {
		t = Text(v)
	}
	t = jsTrim(t)
	if t != "" && printableRe.MatchString(t) && !hexWordsRe.MatchString(t) {
		return t
	}
	return nil
}

type sfpModule struct {
	ifIndex              int
	vendor, kind, serial any
}

// readModules is the optical modules in rlComponentMapperTable (index unit,
// type, n; type 5 is a module, n its ifIndex). The table also lists the
// switch's chips, flash and software, whose model and serial columns are
// mostly empty, so only the vendor column is walked; the model (5) and
// serial (10) are then read for the module rows alone.
func (r *R) readModules() ([]sfpModule, error) {
	rows, err := r.WalkColumns(componentsT, []int{4})
	if err != nil {
		return nil, err
	}
	var keys []string
	vendor := map[string]any{}
	for _, w := range rows {
		if At(w.Index, 1) == 5 && At(w.Index, 2) > 0 {
			keys = append(keys, w.Key)
			vendor[w.Key] = w.Cols[4]
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	got, err := r.GetRows(componentsT, []int{5, 10}, keys)
	if err != nil {
		return nil, err
	}
	cols := map[string]map[int]any{}
	for _, g := range got {
		cols[g.Key] = g.Cols
	}
	out := make([]sfpModule, 0, len(keys))
	for _, k := range keys {
		c := cols[k]
		out = append(out, sfpModule{At(Ints(k), 2), moduleText(vendor[k]), moduleText(c[5]), moduleText(c[10])})
	}
	return out, nil
}

func (r *R) readSfp() (L, error) {
	type entry struct {
		ifIndex int
		m       M
	}
	var order []*entry
	by := map[int]*entry{}
	blank := func(ifIndex int) M {
		return M{"ifIndex": ifIndex, "module": nil, "temperature": nil, "supply": nil, "txBias": nil, "txPower": nil, "rxPower": nil,
			"dataReady": nil, "los": nil, "txFault": nil}
	}
	set := func(ifIndex int, m M) {
		if e, ok := by[ifIndex]; ok {
			e.m = m
			return
		}
		e := &entry{ifIndex, m}
		by[ifIndex] = e
		order = append(order, e)
	}
	put := func(ifIndex, t int, cols map[int]any) {
		what, flag := sfpType[t], sfpFlag[t]
		if (what == "" && flag == "") || cols[3] == nil {
			return
		}
		if _, ok := by[ifIndex]; !ok {
			set(ifIndex, blank(ifIndex))
		}
		if flag != "" {
			by[ifIndex].m[flag] = Number(cols[3]) == 1
			return
		}
		by[ifIndex].m[what] = M{"value": Num(cols[3]), "unit": Named(phyUnits, cols[4]), "alarm": NamedOrNil(phyAlarm, cols[5])}
	}
	modules, err := r.readModules()
	if err != nil {
		modules = nil
	}
	for _, m := range modules {
		b := blank(m.ifIndex)
		b["module"] = M{"vendor": m.vendor, "kind": m.kind, "serial": m.serial}
		set(m.ifIndex, b)
	}
	// Each module's port by its ifName (te1/0/1). The page cannot always name
	// it: a port in use for stacking is not in rlifPresentTable, so not in
	// the page's port list (SWITCH-NOTES, Stacks), yet takes a module.
	if len(modules) > 0 {
		var ks []string
		for _, m := range modules {
			ks = append(ks, strconv.Itoa(m.ifIndex))
		}
		for _, w := range noErr(r.GetRows(ifXEntry, []int{1}, ks)) {
			if e := by[At(w.Index, 0)]; e != nil {
				if t := moduleText(w.Cols[1]); t != nil {
					e.m["port"] = t
				}
			}
		}
	}
	for _, w := range noErr(r.WalkColumns(phyGet, []int{3, 4, 5})) {
		put(w.Index[0], At(w.Index, 1), w.Cols)
	}
	var keys []string
	for _, m := range modules {
		has := false
		for _, t := range sfpTypeOrder {
			if by[m.ifIndex].m[sfpType[t]] != nil {
				has = true
			}
		}
		if has {
			continue
		}
		for _, t := range append(append([]int{}, sfpTypeOrder...), sfpFlagOrder...) {
			keys = append(keys, strconv.Itoa(m.ifIndex)+"."+strconv.Itoa(t))
		}
	}
	if len(keys) > 0 {
		for _, w := range noErr(r.GetRows(phyGet, []int{3, 4, 5}, keys)) {
			put(w.Index[0], At(w.Index, 1), w.Cols)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].ifIndex < order[j].ifIndex })
	out := L{}
	for _, e := range order {
		out = append(out, e.m)
	}
	return out, nil
}

func stringIndex(arcs []int) (string, []int) {
	n := At(arcs, 0)
	if n < 0 {
		n = 0
	}
	return nameOfIndex(append([]int{0}, sliceInts(arcs, 1, 1+n)...)), sliceInts(arcs, 1+n, len(arcs))
}

func (r *R) readTcam() (L, error) {
	rows, err := r.WalkColumns(tcamT, []int{3, 4, 5, 6})
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, w := range rows {
		profile, rest := stringIndex(w.Index)
		var pool any
		if len(rest) > 0 {
			pool = Named(tcamPool, rest[0])
		}
		out = append(out, M{"profile": profile, "pool": pool, "minimum": Num(w.Cols[3]), "fixed": Num(w.Cols[4]), "inUse": Num(w.Cols[5]), "size": Num(w.Cols[6])})
	}
	return out, nil
}

func (r *R) readResRoutes() (L, error) {
	rows, err := r.WalkColumns(resourceT, []int{2, 3, 4, 5})
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, w := range rows {
		out = append(out, M{"type": Named(resRouteType, w.Index[0]), "inUse": Num(w.Cols[2]), "inUseHw": Num(w.Cols[3]), "max": Num(w.Cols[4]), "maxHw": Num(w.Cols[5])})
	}
	return out, nil
}

// ReadAclDenies is the packets access lists denied: per port and port
// channel, per VLAN, and on no particular interface.
func (r *R) ReadAclDenies(ifs []int) (any, error) {
	rows, err := r.GetRows(aclDeny, []int{2}, Keys(ifs))
	if err != nil {
		return nil, err
	}
	ports := L{}
	for _, w := range rows {
		ports = append(ports, M{"ifIndex": w.Index[0], "denied": Num(w.Cols[2])})
	}
	var other any
	if vbs, err := r.GetChunk([]string{aclDenyOther}); err == nil && len(vbs) > 0 && !vbs[0].IsErr() {
		other = Num(vbs[0].Value)
	}
	if len(ports) > 0 || other != nil {
		return M{"ports": ports, "vlans": r.readVlanDenies(), "other": other}, nil
	}
	return nil, nil
}

// ReadWatch is readWatch.
func (r *R) ReadWatch() (any, error) {
	ifs, err := r.PresentPorts()
	if err != nil {
		ifs = []int{}
	}
	orL := func(l L, err error) L {
		if err != nil {
			return L{}
		}
		return l
	}
	q := orL(r.readQueues())
	st := orL(r.readStormDrops(ifs))
	sfp := orL(r.readSfp())
	tcam := orL(r.readTcam())
	routes := orL(r.readResRoutes())
	aclIfs, err := r.PortsAndLags()
	if err != nil {
		aclIfs = ifs
	}
	acl, err := r.ReadAclDenies(aclIfs)
	if err != nil {
		acl = nil
	}
	return M{"queues": q, "storm": st, "sfp": sfp, "tcam": tcam, "routes": routes, "aclDenies": acl}, nil
}
