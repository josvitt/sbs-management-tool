package reads

import (
	"fmt"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// What the Statistics pages ACL, PoE Statistics and RADIUS Server
// Statistics (one NAS) add to the readers they draw from: watch, stats and
// advsec. docs/SWITCH-NOTES.md, "Hardware and statistics pages", says what
// the lab switch answered.

const (
	portStatLast = V + ".223.4.1.9" // rlPortStatLastSampleCounterValue: ifIndex, sub-type, counter
	// The counter poePowerConsumption, and the sub-types hour, day, week.
	poeConsumption = "40"
	statHour       = "3"
	statDay        = "4"
	statWeek       = "5"

	radAuthClients = radAuthServ + ".16.1" // radiusAuthClientExtEntry
	radAccClients  = radAccServ + ".15.1"  // radiusAccClientExtEntry
	radClearNas    = radServ + ".16.1"     // rlRadiusServClearClientStatisticsEntry, row 1

	// clearACLOther is rlQosDenyAceStatisticsClearOtherFlowCounter: packets
	// denied on no particular interface. The MIB names no value; .253 takes 1.
	clearACLOther = V + ".88.45.0"
	// vlanIfBase is the ifIndex of VLAN 1's interface; VLAN n is n-1 later.
	vlanIfBase = 100000
)

// poeStatWatts is a poePowerConsumption average in watts. The MIB names no
// unit; the switch's own page prints the number followed by "Watt". This
// is the one place that says so.
func poeStatWatts(v any) any { return CounterValue(v) }

// poeEventCols are the four counters the switch's PoE Statistics page shows,
// from POWER-ETHERNET-MIB pethPsePortEntry (index group.port, port being the
// ifIndex).
var poeEventCols = []statCol{{13, "overload"}, {12, "denied"}, {8, "absent"}, {11, "invalidSignature"}}

// readPoeStats is a row per PoE port: its event counters, and its average
// consumption over the last hour, day and week (nil while the switch has no
// average for that long). Empty on a switch with no PoE.
func (r *R) readPoeStats() L {
	out := L{}
	rows := noErr(r.WalkColumns(peth, colsOf(poeEventCols)))
	var oids []string
	for _, w := range rows {
		for _, sub := range []string{statHour, statDay, statWeek} {
			oids = append(oids, portStatLast+"."+itoa(At(w.Index, 1))+"."+sub+"."+poeConsumption)
		}
	}
	got := map[string]any{}
	for i := 0; i < len(oids); i += 30 {
		vbs, _ := r.GetChunk(oids[i:min(len(oids), i+30)])
		for _, vb := range vbs {
			if !vb.IsErr() {
				got[vb.OID] = poeStatWatts(vb.Value)
			}
		}
	}
	for i, w := range rows {
		m := counters(M{"ifIndex": At(w.Index, 1)}, w, poeEventCols)
		m["hour"], m["day"], m["week"] = got[oids[3*i]], got[oids[3*i+1]], got[oids[3*i+2]]
		out = append(out, m)
	}
	return out
}

// readVlanDenies is the packets denied on each VLAN's interface. The table
// answers for the whole ifIndex space, so the walk starts at the VLANs.
func (r *R) readVlanDenies() L {
	out := L{}
	base := aclDeny + ".2"
	rows, _, _ := snmpx.WalkRaw(r.S, base, snmpx.WalkOpts{After: base + "." + itoa(vlanIfBase-1), MaxRows: 4094})
	for _, vb := range rows {
		ifIndex := int(Number(strings.TrimPrefix(vb.OID, base+".")))
		if vid := ifIndex - vlanIfBase + 1; vid >= 1 && vid <= 4094 {
			out = append(out, M{"ifIndex": ifIndex, "vlan": vid, "denied": Num(raw(vb))})
		}
	}
	return out
}

// radAuthClientCols are the columns of a RADIUS server MIB's per-client table with
// the RadiusServerStatNames name of the global counter each is a share of.
var radAuthClientCols = []statCol{{5, "authRequests"}, {6, "authDuplicates"}, {7, "accepts"}, {8, "rejects"}, {9, "challenges"},
	{10, "authMalformed"}, {11, "authBadAuthenticators"}, {12, "authDropped"}, {13, "authUnknownTypes"}}

// The accounting table's columns are not in its scalars' order.
var radAccClientCols = []statCol{{6, "acctRequests"}, {7, "acctDuplicates"}, {8, "acctResponses"}, {10, "acctMalformed"},
	{9, "acctBadAuthenticators"}, {5, "acctDropped"}, {11, "acctNoRecord"}, {12, "acctUnknownTypes"}}

// readRadiusNasStats is the counters of each NAS, by its address. The two
// "unknown addresses" counters are only global. Not read with no NAS set up.
func (r *R) readRadiusNasStats(nas L) L {
	out := L{}
	if len(nas) == 0 {
		return out
	}
	byAddr := map[string]M{}
	for _, t := range []struct {
		table string
		cols  []statCol
	}{{radAuthClients, radAuthClientCols}, {radAccClients, radAccClientCols}} {
		for _, w := range noErr(r.WalkColumns(t.table, append([]int{2, 3}, colsOf(t.cols)...))) {
			addr := inetBytesText(intOr0(w.Cols[2]), BytesOf(w.Cols[3]))
			if addr == "" {
				continue
			}
			m, ok := byAddr[addr]
			if !ok {
				m = M{"address": addr}
				byAddr[addr] = m
				out = append(out, m)
			}
			counters(m, w, t.cols)
		}
	}
	return out
}

// clearRadiusNas sets one NAS's counters back to zero: its address type and
// address, together, in the switch's clear row.
func (r *R) clearRadiusNas(address any) (M, error) {
	ix, addr, err := secInetIdx(address, false)
	if err != nil {
		return nil, err
	}
	arcs := Ints(ix) // type, length, the address's bytes
	if err := r.SetVarbinds(I(radClearNas+".2.1", arcs[0]), OCT(radClearNas+".3.1", intsToBytes(arcs[2:]))); err != nil {
		return nil, err
	}
	return M{"cleared": "nas", "address": addr}, nil
}

// clearAclDenies clears one interface's denied packets, or with 0 every
// interface's and the global counter, as the switch's page does.
func (r *R) clearAclDenies(ifIndex int) error {
	if err := r.SetVarbinds(I(clearACLDenies, ifIndex)); err != nil || ifIndex != 0 {
		return err
	}
	if err := r.SetVarbinds(I(clearACLOther, 1)); err != nil {
		return fmt.Errorf("the interfaces are cleared, but not the global counter: %w", err)
	}
	return nil
}
