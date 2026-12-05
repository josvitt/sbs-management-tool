package reads

import (
	"sort"
	"strconv"
)

// switch-neighbours.js readNeighbours: the Neighbour checks card.

const lldpRoot = "1.0.8802.1.1.2.1"

var (
	nbRemDot3   = lldpRoot + ".5.4623.1.3.1.1"
	nbLocDot3   = lldpRoot + ".5.4623.1.2.1.1"
	nbRemFrame  = lldpRoot + ".5.4623.1.3.4.1"
	nbLocFrame  = lldpRoot + ".5.4623.1.2.4.1"
	nbRemDot1   = lldpRoot + ".5.32962.1.3.1.1"
	nbLocDot1   = lldpRoot + ".5.32962.1.2.1.1"
	nbRemPolicy = lldpRoot + ".5.1.1.3.2.1"
	nbRemPoePd  = lldpRoot + ".5.1.1.3.7.1"
	nbRemPower  = "1.3.111.2.802.3.1.5.1.3.2.1"
	nbLocPower  = "1.3.111.2.802.3.1.5.1.2.2.1"
	nbLocEee    = V + ".149.4.1"
	nbRemEee    = V + ".149.5.1"
	nbTx        = lldpRoot + ".2.6.1"
	nbRx        = lldpRoot + ".2.7.1"
	nbPause     = "1.3.6.1.2.1.10.7.10.1"
	lacpStats   = "1.2.840.10006.300.43.1.2.2.1"
	lacpDebug   = "1.2.840.10006.300.43.1.2.3.1"

	capBits     = map[int]string{1: "10 half", 2: "10 full", 3: "100 T4", 4: "100 half", 5: "100 full", 6: "100 T2 half", 7: "100 T2 full", 8: "pause", 9: "asymmetric pause", 10: "symmetric pause", 11: "both pause", 12: "1000 X half", 13: "1000 X full", 14: "1000 half", 15: "1000 full"}
	mauTypes    = map[int]string{10: "10 half", 11: "10 full", 15: "100 half", 16: "100 full", 29: "1000 half", 30: "1000 full"}
	pauseModes  = map[int]string{1: "off", 2: "send", 3: "receive", 4: "send and receive"}
	muxStates   = map[int]string{1: "detached", 2: "waiting", 3: "attached", 4: "collecting", 5: "distributing", 6: "in use"}
	medPriority = map[int]string{1: "unknown", 2: "critical", 3: "high", 4: "low"}
	policyApps  = map[int]string{0x40: "voice", 0x20: "voice signalling", 0x10: "guest voice", 0x08: "guest voice signalling", 0x04: "softphone voice", 0x02: "video conferencing", 0x01: "streaming video"}
)

func nbBytes(v any) []int {
	if b, ok := v.([]byte); ok {
		return bytesToInts(b)
	}
	s := ""
	if v != nil {
		s = String(v)
	}
	if spacedHexRe.MatchString(s) {
		return hexInts(s)
	}
	var out []int
	for _, c := range s {
		out = append(out, int(c)&0xff)
	}
	return out
}

func capWords(v any) any {
	if v == nil {
		return nil
	}
	b := nbBytes(v)
	out := L{}
	for bit := 0; bit < 16; bit++ {
		if bit>>3 < len(b) && b[bit>>3]&(0x80>>(bit&7)) != 0 && capBits[bit] != "" {
			out = append(out, capBits[bit])
		}
	}
	return out
}

func mauWords(v any) any {
	if v == nil || Number(v) == 0 {
		return nil
	}
	if n := NamedOrNil(mauTypes, v); n != nil {
		return n
	}
	return "type " + String(v)
}

func tenths(v any) any {
	if v == nil {
		return nil
	}
	return jnum(Number(v) / 10)
}

func nz(v any) any {
	if v == nil || Number(v) == 0 {
		return nil
	}
	return jnum(Number(v))
}

func merge(dst M, key string, add M) {
	cur, _ := dst[key].(M)
	if cur == nil {
		cur = M{}
	}
	for k, v := range add {
		cur[k] = v
	}
	dst[key] = cur
}

// ReadNeighbours is readNeighbours.
func (r *R) ReadNeighbours() (any, error) {
	ports, err := r.PresentPorts()
	if err != nil {
		ports = []int{}
	}
	type nbr struct {
		port, rem int
		m         M
		remote    M
		policies  L
	}
	var nbs []*nbr
	by := map[string]*nbr{}
	at := func(port, rem int) *nbr {
		k := strconv.Itoa(port) + "." + strconv.Itoa(rem)
		if n, ok := by[k]; ok {
			return n
		}
		n := &nbr{port: port, rem: rem, remote: M{}, policies: L{}}
		n.m = M{"key": k, "port": port, "remIndex": rem, "remote": n.remote, "local": M{}}
		by[k] = n
		nbs = append(nbs, n)
		return n
	}
	remote := func(table string, cols []int, fn func(n *nbr, c map[int]any, rest []int)) {
		for _, w := range noErr(r.WalkColumns(table, cols)) {
			if len(w.Index) < 3 {
				continue
			}
			fn(at(w.Index[1], w.Index[2]), w.Cols, w.Index[3:])
		}
	}
	remote(nbRemDot3, []int{1, 2, 3, 4}, func(n *nbr, c map[int]any, _ []int) {
		n.remote["autoneg"] = M{"supported": Truth(c[1]), "enabled": Truth(c[2]), "advertised": capWords(c[3])}
		n.remote["mau"] = mauWords(c[4])
	})
	remote(nbRemFrame, []int{1}, func(n *nbr, c map[int]any, _ []int) { n.remote["maxFrame"] = nz(c[1]) })
	remote(nbRemDot1, []int{1}, func(n *nbr, c map[int]any, _ []int) { n.remote["pvid"] = nz(c[1]) })
	remote(nbRemPolicy, []int{2, 3, 4, 5, 6}, func(n *nbr, c map[int]any, rest []int) {
		app := "unknown"
		if len(rest) >= 2 {
			app = policyApps[rest[1]]
			if app == "" {
				app = "application " + joinInts(rest[1:], ".")
			}
		}
		n.policies = append(n.policies, M{"app": app, "vlan": Num(c[2]), "priority": Num(c[3]), "dscp": Num(c[4]),
			"unknown": Truth(c[5]), "tagged": Truth(c[6])})
	})
	remote(nbRemPoePd, []int{1, 3}, func(n *nbr, c map[int]any, _ []int) {
		n.remote["medPowerW"] = tenths(c[1])
		n.remote["medPriority"] = NamedOrNil(medPriority, c[3])
	})
	remote(nbRemEee, []int{1, 2}, func(n *nbr, c map[int]any, _ []int) { n.remote["eee"] = M{"tx": Num(c[1]), "rx": Num(c[2])} })
	for _, w := range noErr(r.WalkColumns(nbRemPower, []int{10, 11})) {
		if len(w.Index) < 4 {
			continue
		}
		n := at(w.Index[1], w.Index[3])
		n.remote["power"] = M{"requestedW": tenths(w.Cols[10]), "allocatedW": tenths(w.Cols[11])}
	}

	seen := map[int]bool{}
	var lp []int
	for _, n := range nbs {
		if !seen[n.port] {
			seen[n.port] = true
			lp = append(lp, n.port)
		}
	}
	sort.Ints(lp)
	local := map[int]M{}
	for _, p := range lp {
		local[p] = M{}
	}
	fill := func(table string, cols []int, fn func(l M, c map[int]any)) {
		for _, w := range noErr(r.GetRows(table, cols, Keys(lp))) {
			if l, ok := local[w.Index[0]]; ok {
				fn(l, w.Cols)
			}
		}
	}
	if len(lp) > 0 {
		fill(nbLocDot3, []int{1, 2, 3, 4}, func(l M, c map[int]any) {
			l["autoneg"] = M{"supported": Truth(c[1]), "enabled": Truth(c[2]), "advertised": capWords(c[3])}
			l["mau"] = mauWords(c[4])
		})
		fill(nbLocFrame, []int{1}, func(l M, c map[int]any) { l["maxFrame"] = nz(c[1]) })
		fill(nbLocDot1, []int{1}, func(l M, c map[int]any) { l["pvid"] = nz(c[1]) })
		fill(nbLocPower, []int{10, 11}, func(l M, c map[int]any) {
			l["power"] = M{"requestedW": tenths(c[10]), "allocatedW": tenths(c[11])}
		})
		fill(nbLocEee, []int{1, 4}, func(l M, c map[int]any) { l["eee"] = M{"tx": Num(c[1]), "rx": Num(c[4])} })
	}
	for _, n := range nbs {
		if l, ok := local[n.port]; ok {
			n.m["local"] = l
		}
		n.m["policies"] = n.policies
	}

	per := map[int]M{}
	for _, p := range ports {
		per[p] = M{"port": p}
	}
	each := func(table string, cols []int, fn func(p M, c map[int]any)) {
		for _, w := range noErr(r.GetRows(table, cols, Keys(ports))) {
			if p, ok := per[w.Index[0]]; ok {
				fn(p, w.Cols)
			}
		}
	}
	if len(ports) > 0 {
		each(nbTx, []int{2}, func(p M, c map[int]any) { merge(p, "lldp", M{"sent": Num(c[2])}) })
		each(nbRx, []int{2, 3, 4, 7}, func(p M, c map[int]any) {
			merge(p, "lldp", M{"received": Num(c[4]), "discarded": Num(c[2]), "errors": Num(c[3]), "agedOut": Num(c[7])})
		})
		each(nbPause, []int{2, 3, 4}, func(p M, c map[int]any) {
			p["pause"] = M{"mode": NamedOrNil(pauseModes, c[2]), "received": Num(c[3]), "sent": Num(c[4])}
		})
	}

	var lacpOrder []int
	lacp := map[int]M{}
	member := func(ix int) M {
		if m, ok := lacp[ix]; ok {
			return m
		}
		m := M{"port": ix}
		lacp[ix] = m
		lacpOrder = append(lacpOrder, ix)
		return m
	}
	for _, w := range noErr(r.WalkColumns(lacpStats, []int{1, 5, 6})) {
		m := member(w.Index[0])
		m["received"], m["illegal"], m["sent"] = Num(w.Cols[1]), Num(w.Cols[5]), Num(w.Cols[6])
	}
	for _, w := range noErr(r.WalkColumns(lacpDebug, []int{3, 11, 12})) {
		m := member(w.Index[0])
		m["state"], m["actorChanges"], m["partnerChanges"] = NamedOrNil(muxStates, w.Cols[3]), Num(w.Cols[11]), Num(w.Cols[12])
	}

	sort.SliceStable(nbs, func(i, j int) bool {
		if nbs[i].port != nbs[j].port {
			return nbs[i].port < nbs[j].port
		}
		return nbs[i].rem < nbs[j].rem
	})
	neighbours := L{}
	for _, n := range nbs {
		neighbours = append(neighbours, n.m)
	}
	portsL := L{}
	for _, p := range ports {
		m := per[p]
		if m["lldp"] != nil || m["pause"] != nil {
			portsL = append(portsL, m)
		}
	}
	sort.Ints(lacpOrder)
	lacpL := L{}
	for _, ix := range lacpOrder {
		lacpL = append(lacpL, lacp[ix])
	}
	return M{"neighbours": neighbours, "ports": portsL, "lacp": lacpL}, nil
}
