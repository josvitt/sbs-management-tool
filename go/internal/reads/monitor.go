package reads

import (
	"encoding/binary"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
)

// switch-monitor.js readMonitor and readHistory: the RMON and sFlow panels.

const rmon = "1.3.6.1.2.1.16"

var (
	rmonHC      = rmon + ".2.1.1"
	rmonHist    = rmon + ".2.2.1"
	rmonAlarm   = rmon + ".3.1.1"
	rmonEvent   = rmon + ".9.1.1"
	rmonLog     = rmon + ".9.2.1"
	sflow       = "1.3.6.1.4.1.14706.1.1"
	sfRcvr      = sflow + ".4.1"
	sfFS        = sflow + ".5.1"
	sfCP        = sflow + ".6.1"
	sfStats     = V + ".147.1.1"
	ifIndexOID  = "1.3.6.1.2.1.2.2.1.1"
	entryStatus = map[int]string{1: "valid", 2: "createRequest", 3: "underCreation", 4: "invalid"}
	eventType   = map[int]string{1: "none", 2: "log", 3: "trap", 4: "logAndTrap"}
	sampleType  = map[int]string{1: "absolute", 2: "delta"}
	startupType = map[int]string{1: "rising", 2: "falling", 3: "risingOrFalling"}
)

func ifIndexOfSource(v any) any {
	if v == nil {
		return nil
	}
	s := String(v)
	if s == "" || !strings.HasPrefix(s, ifIndexOID+".") {
		return nil
	}
	n := strNumber(s[len(ifIndexOID)+1:])
	if n != math.Trunc(n) || math.IsInf(n, 0) || math.IsNaN(n) {
		return nil
	}
	return n
}

// sfPort begins the index of a port's sampler and poller: its data source,
// ifIndex.<port>, with its length first. The instance after it is 1: the
// switch has one of each a port.
const sfPort = "11.1.3.6.1.2.1.2.2.1.1."

func samplerIndex(a []int) M {
	var source string
	if len(a) > 2 && a[0] == len(a)-2 {
		source = joinInts(a[1:len(a)-1], ".")
	} else {
		source = joinInts(sliceInts(a, 0, len(a)-1), ".")
	}
	return M{"source": source, "ifIndex": ifIndexOfSource(source), "instance": idx(a, len(a)-1)}
}

func monInetText(t any, v any) string {
	b, ok := v.([]byte)
	if !ok || len(b) == 0 {
		return ""
	}
	n := Number(t)
	if n == 1 && len(b) == 4 {
		return joinInts(bytesToInts(b), ".")
	}
	if n == 2 && len(b) == 16 {
		parts := make([]string, 8)
		for i := 0; i < 16; i += 2 {
			parts[i/2] = strconv.FormatUint(uint64(binary.BigEndian.Uint16(b[i:])), 16)
		}
		return replaceFirst(v6Zeros, strings.Join(parts, ":"), "::")
	}
	return latin1Ints(bytesToInts(b))
}

func (r *R) variableWords(v any) (string, string) {
	if v == nil {
		return "", ""
	}
	s := String(v)
	if s == "" {
		return "", ""
	}
	e, index := r.DB.EntryFor(s)
	if e == nil {
		return s, ""
	}
	return e.Name, index
}

func (r *R) readRmon() M {
	events := L{}
	for _, w := range noErr(r.WalkColumns(rmonEvent, seq(2, 6))) {
		events = append(events, M{"index": w.Index[0], "description": Text(w.Cols[2]), "type": Named(eventType, w.Cols[3]),
			"community": Text(w.Cols[4]), "lastSent": Num(w.Cols[5]), "owner": Text(w.Cols[6]), "status": Named(entryStatus, w.Cols[7])})
	}
	alarms := L{}
	for _, w := range noErr(r.WalkColumns(rmonAlarm, seq(2, 11))) {
		name, inst := r.variableWords(w.Cols[3])
		alarms = append(alarms, M{"index": w.Index[0], "intervalSec": Num(w.Cols[2]), "variable": strOrNil(w.Cols[3]),
			"variableName": name, "variableInstance": inst, "sampleType": Named(sampleType, w.Cols[4]), "value": Num(w.Cols[5]),
			"startup": Named(startupType, w.Cols[6]), "rising": Num(w.Cols[7]), "falling": Num(w.Cols[8]),
			"risingEvent": Num(w.Cols[9]), "fallingEvent": Num(w.Cols[10]), "owner": Text(w.Cols[11]), "status": Named(entryStatus, w.Cols[12])})
	}
	history := L{}
	for _, w := range noErr(r.WalkColumns(rmonHC, seq(2, 6))) {
		history = append(history, M{"index": w.Index[0], "source": strOrNil(w.Cols[2]), "ifIndex": ifIndexOfSource(w.Cols[2]),
			"bucketsRequested": Num(w.Cols[3]), "bucketsGranted": Num(w.Cols[4]), "intervalSec": Num(w.Cols[5]),
			"owner": Text(w.Cols[6]), "status": Named(entryStatus, w.Cols[7])})
	}
	log := L{}
	for _, w := range noErr(r.WalkColumns(rmonLog, []int{3, 4})) {
		log = append(log, M{"event": w.Index[0], "index": idx(w.Index, 1), "time": Num(w.Cols[3]), "description": Text(w.Cols[4])})
	}
	return M{"events": events, "alarms": alarms, "history": history, "log": log}
}

func (r *R) readSflow() M {
	s, err := r.GetScalars([]KV{{"sflowVersion", sflow + ".1.0"}, {"sflowAgentType", sflow + ".2.0"}, {"sflowAgent", sflow + ".3.0"}}, 0)
	if err != nil {
		s = M{}
	}
	rows := noErr(r.WalkColumns(sfRcvr, []int{2, 3, 4, 5, 7, 8}))
	keys := make([]string, len(rows))
	for i, w := range rows {
		keys[i] = w.Key
	}
	addr := map[string]any{}
	for _, w := range noErr(r.GetRows(sfRcvr, []int{6}, keys)) {
		addr[w.Key] = w.Cols[6]
	}
	receivers := L{}
	for _, w := range rows {
		receivers = append(receivers, M{"index": w.Index[0], "owner": Text(w.Cols[2]), "timeout": Num(w.Cols[3]),
			"maxDatagram": Num(w.Cols[4]), "address": monInetText(w.Cols[5], addr[w.Key]), "port": Num(w.Cols[7]), "version": Num(w.Cols[8])})
	}
	samplers := L{}
	for _, w := range noErr(r.perPort(sfFS, []int{3, 4, 5}, sfPort, ".1")) {
		m := samplerIndex(w.Index)
		m["key"], m["receiver"], m["rate"], m["headerSize"] = w.Key, Num(w.Cols[3]), Num(w.Cols[4]), Num(w.Cols[5])
		samplers = append(samplers, m)
	}
	pollers := L{}
	for _, w := range noErr(r.perPort(sfCP, []int{3, 4}, sfPort, ".1")) {
		m := samplerIndex(w.Index)
		m["key"], m["receiver"], m["intervalSec"] = w.Key, Num(w.Cols[3]), Num(w.Cols[4])
		pollers = append(pollers, m)
	}
	stats := r.readSflowStats()
	return M{"version": textOrEmpty(s["sflowVersion"]), "agent": monInetText(s["sflowAgentType"], s["sflowAgent"]),
		"receivers": receivers, "samplers": samplers, "pollers": pollers, "stats": stats}
}

// ReadMonitor is readMonitor.
func (r *R) ReadMonitor() (any, error) {
	return M{"rmon": r.readRmon(), "sflow": r.readSflow()}, nil
}

// ReadHistory is readHistory: one history row's samples, newest first.
func (r *R) ReadHistory(index any) (any, error) {
	n := Number(index)
	if index == nil {
		n = 0
	}
	if _, isList := index.([]any); isList || n != math.Trunc(n) || math.IsNaN(n) || n < 1 || n > 65535 {
		return nil, errors.New("The history index is 1 to 65535.")
	}
	type sample struct {
		n    float64
		cols map[int]any
	}
	var order []*sample
	by := map[float64]*sample{}
	for c := 3; c <= 15; c++ {
		base := rmonHist + "." + itoa(c) + "." + NumStr(n)
		vbs, err := r.WalkSubtree(base, 400)
		if err != nil {
			continue
		}
		for _, vb := range vbs {
			k := strNumber(vb.OID[len(base)+1:])
			sm, ok := by[k]
			if !ok {
				sm = &sample{k, map[int]any{}}
				by[k] = sm
				order = append(order, sm)
			}
			sm.cols[c] = vb.Value
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].n > order[j].n })
	rows := L{}
	for _, sm := range order {
		c := sm.cols
		rows = append(rows, M{"sample": jnum(sm.n), "start": Num(c[3]), "drops": Num(c[4]), "octets": Num(c[5]), "packets": Num(c[6]),
			"broadcast": Num(c[7]), "multicast": Num(c[8]), "crc": Num(c[9]), "undersize": Num(c[10]), "oversize": Num(c[11]),
			"fragments": Num(c[12]), "jabbers": Num(c[13]), "collisions": Num(c[14]), "utilization": Num(c[15])})
	}
	return M{"index": n, "samples": rows}, nil
}
