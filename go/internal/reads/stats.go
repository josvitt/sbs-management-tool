package reads

// The Statistics pages under Watch: the counters the switch's own web page
// shows under Status and Statistics (Interface, Etherlike, GVRP, 802.1x
// EAP, RMON > Statistics, sFlow > sFlow Statistics) and Quality of Service
// > QoS Statistics (Single and Aggregate Policer Statistics). All of them
// move, so they are read with every full collection (SERVER-STANDARD §3c).
//
// Per-port tables are read by GET for the interfaces that exist (the
// ports, and the port channels where the switch's page offers a LAG): each
// table answers for the whole ifIndex space (424 rows on .253), so a walk
// would cost ten times as much. 802.1x EAP and GVRP are read only while
// the feature is on: off, the switch's page says so instead, and the
// counters do not move.

var (
	ifXEntryHC   = "1.3.6.1.2.1.31.1.1.1"         // ifHCIn/OutOctets, Ucast, Multicast, Broadcast: 6 to 13
	dot3Pause    = "1.3.6.1.2.1.10.7.10.1"        // dot3PauseEntry: 3 in, 4 out
	etherStats   = "1.3.6.1.2.1.16.1.1.1"         // RMON-MIB etherStatsEntry
	eapolStats   = "1.3.111.2.802.1.1.15.1.5.1.1" // IEEE8021X-PAE-MIB ieee8021XEapolStatsEntry
	gvrpStats    = V + ".64.4.1"                  // rlPortGvrpStatisticsEntry, by bridge port
	gvrpErrors   = V + ".64.5.1"                  // rlPortGvrpErrorStatisticsEntry
	singlePolice = V + ".88.35.2.1"               // rlQosSinglePolicerStatisticsEntry: ifIndex, policer
	aggPolice    = V + ".88.35.3.1"               // rlQosAggregatePolicerStatisticsEntry: policer
	dot1xAuthOn  = "1.0.8802.1.1.1.1.1.1.0"       // dot1xPaeSystemAuthControl: 1 enabled
	sysUpTimeOID = "1.3.6.1.2.1.1.3.0"
	gvrpOn       = "1.3.6.1.2.1.17.7.1.1.5.0" // dot1qGvrpStatus: 1 enabled
)

// A column and the name it has in the answer.
type statCol struct {
	col  int
	name string
}

var (
	ifStatCols = []statCol{{6, "rxOctets"}, {7, "rxUnicast"}, {8, "rxMulticast"}, {9, "rxBroadcast"},
		{10, "txOctets"}, {11, "txUnicast"}, {12, "txMulticast"}, {13, "txBroadcast"}}
	etherlikeCols = []statCol{{3, "fcsErrors"}, {4, "singleCollisions"}, {8, "lateCollisions"},
		{9, "excessiveCollisions"}, {13, "oversize"}, {16, "macRxErrors"}}
	rmonCols = []statCol{{4, "octets"}, {3, "dropEvents"}, {5, "packets"}, {6, "broadcast"}, {7, "multicast"},
		{8, "crcAlign"}, {9, "undersize"}, {10, "oversize"}, {11, "fragments"}, {12, "jabbers"}, {13, "collisions"},
		{14, "pkts64"}, {15, "pkts65to127"}, {16, "pkts128to255"}, {17, "pkts256to511"}, {18, "pkts512to1023"},
		{19, "pkts1024up"}}
	// In the order the switch's 802.1x EAP page lists them; 11 and 12 (the
	// last frame's version and source) are not counters.
	eapolCols = []statCol{{7, "eapRx"}, {6, "startRx"}, {8, "logoffRx"}, {3, "announcementRx"},
		{4, "announcementReqRx"}, {1, "invalidRx"}, {2, "lengthErrorRx"}, {9, "mkNoCknRx"}, {10, "mkInvalidRx"},
		{13, "suppEapTx"}, {17, "startTx"}, {14, "logoffTx"}, {15, "announcementTx"}, {16, "announcementReqTx"},
		{18, "authEapTx"}, {19, "mkaNoCknTx"}}
	// Received then sent, in the switch page's order: Join Empty, Empty,
	// Leave Empty, Join In, Leave In, Leave All.
	gvrpRxCols  = []statCol{{1, "joinEmpty"}, {3, "empty"}, {5, "leaveEmpty"}, {2, "joinIn"}, {4, "leaveIn"}, {6, "leaveAll"}}
	gvrpTxCols  = []statCol{{7, "joinEmpty"}, {9, "empty"}, {11, "leaveEmpty"}, {8, "joinIn"}, {10, "leaveIn"}, {12, "leaveAll"}}
	gvrpErrCols = []statCol{{1, "invalidProtocolId"}, {2, "invalidAttributeType"}, {3, "invalidAttributeValue"},
		{5, "invalidAttributeLength"}, {6, "invalidEvent"}}
)

func colsOf(cs []statCol) []int {
	out := make([]int, len(cs))
	for i, c := range cs {
		out[i] = c.col
	}
	return out
}

// counters puts each column of a row under its name (null when the switch
// left it out).
func counters(into M, w Row, cs []statCol) M {
	for _, c := range cs {
		into[c.name] = CounterValue(w.Cols[c.col])
	}
	return into
}

// statRows reads the named columns, and the extra ones, at the keys, as
// one answer object per row that answered.
func (r *R) statRows(table string, cs []statCol, keys []string, extra ...int) ([]Row, error) {
	return r.GetRows(table, append(colsOf(cs), extra...), keys)
}

// statIfs are the ports (front panel, every unit) and the port channels
// that exist, in ifIndex order.
func (r *R) statIfs() (ports, lags []int) {
	list, _ := r.PresentTypes()
	for _, p := range list {
		switch {
		case p.Type == 6 && p.IfIndex < 1000:
			ports = append(ports, p.IfIndex)
		case p.Type == 161:
			lags = append(lags, p.IfIndex)
		}
	}
	return ports, lags
}

func (r *R) readIfStats(keys []string) L {
	out := L{}
	ifs := noErr(r.statRows(ifXEntryHC, ifStatCols, keys))
	errs := map[string]any{}
	for _, w := range noErr(r.GetRows(ifEntry, []int{14}, keys)) {
		errs[w.Key] = CounterValue(w.Cols[14])
	}
	for _, w := range ifs {
		m := counters(M{"ifIndex": w.Index[0]}, w, ifStatCols)
		m["rxErrors"] = errs[w.Key]
		out = append(out, m)
	}
	return out
}

func (r *R) readEtherlike(keys []string) L {
	pause := map[string]Row{}
	for _, w := range noErr(r.GetRows(dot3Pause, []int{3, 4}, keys)) {
		pause[w.Key] = w
	}
	out := L{}
	for _, w := range noErr(r.statRows(dot3, etherlikeCols, keys)) {
		m := counters(M{"ifIndex": w.Index[0]}, w, etherlikeCols)
		p := pause[w.Key]
		m["pauseRx"], m["pauseTx"] = CounterValue(p.Cols[3]), CounterValue(p.Cols[4])
		out = append(out, m)
	}
	return out
}

// readRmonStats is etherStatsTable for each interface. The switch makes a
// row per interface whose etherStatsIndex is the ifIndex (owner
// "monitor"); a row is kept only when its data source says so, so a
// switch numbering them otherwise shows none rather than the wrong port's.
func (r *R) readRmonStats(keys []string) L {
	out := L{}
	for _, w := range noErr(r.statRows(etherStats, rmonCols, keys, 2)) {
		src := ifIndexOfSource(w.Cols[2])
		if src == nil || Number(src) != float64(w.Index[0]) {
			continue
		}
		out = append(out, counters(M{"ifIndex": w.Index[0]}, w, rmonCols))
	}
	return out
}

func (r *R) readEapStats(keys []string) L {
	out := L{}
	for _, w := range noErr(r.statRows(eapolStats, eapolCols, keys, 11, 12)) {
		m := counters(M{"ifIndex": w.Index[0]}, w, eapolCols)
		m["lastVersion"] = Num(w.Cols[11])
		m["lastSource"] = macOrNil(w.Cols[12])
		out = append(out, m)
	}
	return out
}

func (r *R) readGvrpStats(keys []string) L {
	errs := map[string]Row{}
	for _, w := range noErr(r.statRows(gvrpErrors, gvrpErrCols, keys)) {
		errs[w.Key] = w
	}
	out := L{}
	for _, w := range noErr(r.GetRows(gvrpStats, colsOf(append(append([]statCol{}, gvrpRxCols...), gvrpTxCols...)), keys)) {
		e, ok := errs[w.Key]
		var em any
		if ok {
			em = counters(M{}, e, gvrpErrCols)
		}
		out = append(out, M{"ifIndex": w.Index[0], "rx": counters(M{}, w, gvrpRxCols), "tx": counters(M{}, w, gvrpTxCols), "errors": em})
	}
	return out
}

// readPolicerStats is the counters kept for policers, which exist only in
// QoS advanced mode once "qos statistics" asks for them: single policers
// by port and policer, aggregate policers by policer. In and out of profile
// are bytes (the MIB's "counter value"; Counter64).
func (r *R) readPolicerStats() M {
	single := L{}
	for _, w := range noErr(r.WalkColumns(singlePolice, []int{1, 3})) {
		if len(w.Index) < 2 {
			continue
		}
		single = append(single, M{"ifIndex": w.Index[0], "policer": w.Index[1],
			"inProfile": CounterValue(w.Cols[1]), "outProfile": CounterValue(w.Cols[3])})
	}
	agg := L{}
	for _, w := range noErr(r.WalkColumns(aggPolice, []int{1, 3})) {
		agg = append(agg, M{"policer": w.Index[0], "inProfile": CounterValue(w.Cols[1]), "outProfile": CounterValue(w.Cols[3])})
	}
	return M{"single": single, "aggregate": agg}
}

// readSflowStats is rlsFlowStatisticsTable: packets sampled and datagrams
// sent to the receiver, per data source (SWITCH-NOTES "sFlow statistics").
// The table has a row for every one of the 416 ifIndexes on .253, so the
// front-panel ports' rows are read by GET at their length-prefixed index
// (11.1.3.6.1.2.1.2.2.1.1.<ifIndex>) instead of walking them all.
func (r *R) readSflowStats() L {
	ports, _ := r.statIfs()
	keys := make([]string, len(ports))
	for i, p := range ports {
		keys[i] = "11." + ifIndexOID + "." + itoa(p)
	}
	stats := L{}
	for _, w := range noErr(r.GetRows(sfStats, []int{2, 3}, keys)) {
		stats = append(stats, M{"ifIndex": w.Index[len(w.Index)-1], "samples": Num(w.Cols[2]), "datagrams": Num(w.Cols[3])})
	}
	return stats
}

// macOrNil is a MAC address as text; none (all zero: no frame yet) is nil.
func macOrNil(v any) any {
	b, ok := Bytes(v)
	if !ok || len(b) != 6 || string(b) == "\x00\x00\x00\x00\x00\x00" {
		return nil
	}
	out := make([]byte, 0, 17)
	const hexd = "0123456789abcdef"
	for i, x := range b {
		if i > 0 {
			out = append(out, ':')
		}
		out = append(out, hexd[x>>4], hexd[x&15])
	}
	return string(out)
}

// ReadStats is the Statistics pages' one read.
func (r *R) ReadStats() (any, error) {
	ports, lags := r.statIfs()
	all := Keys(append(append([]int{}, ports...), lags...))
	pk := Keys(ports)
	on, _ := r.GetScalars([]KV{{"dot1x", dot1xAuthOn}, {"gvrp", gvrpOn}, {"upTime", sysUpTimeOID}}, 0)
	if on == nil {
		on = M{}
	}
	dot1x := Number(on["dot1x"]) == 1
	gvrp := Number(on["gvrp"]) == 1
	eap := M{"on": dot1x, "ports": L{}}
	if dot1x {
		eap["ports"] = r.readEapStats(pk)
	}
	gv := M{"on": gvrp, "ports": L{}}
	if gvrp {
		gv["ports"] = r.readGvrpStats(pk)
	}
	return M{
		// The switch's own clock (hundredths of a second) as the interface
		// counters are read: Port Utilization is worked out between two reads.
		"upTime":     Num(on["upTime"]),
		"interfaces": r.readIfStats(all),
		"etherlike":  r.readEtherlike(all),
		"rmon":       r.readRmonStats(all),
		"eap":        eap,
		"gvrp":       gv,
		"sflow":      r.readSflowStats(),
		"policers":   r.readPolicerStats(),
		"poe":        r.readPoeStats(),
	}, nil
}
