package reads

import "strconv"

// Two read-only pages of the switch's GUI, each read when it is shown:
//
//   - Port Management > UDLD > UDLD Neighbors: rlUdldNeighborTable
//     (CISCOSB-udld, vendor .218.2), indexed by the local port's ifIndex and
//     two SnmpAdminStrings, the neighbour's device ID and port ID, each with
//     its length first, then the neighbour's MAC address. The MAC's own
//     column is not-accessible, so it is read from the index.
//   - Administration > Discovery - LLDP > LLDP Overloading:
//     rlLldpTLVsTxOverloadingSizeTable (CISCOSB-lldp, .110.1.3.2), one row a
//     port, and, for one port's details, rlLldpTLVsTxOverloadingTable
//     (.110.1.3.1), indexed by port and the group's place in the LLDPDU.
//
// docs/SWITCH-NOTES.md, "UDLD neighbours and LLDP overloading", says what
// was proven on which firmware.

const (
	udldNeighbours = udld + ".2.1"
	lldpOvlGroups  = V + ".110.1.3.1.1"
	lldpOvlSizes   = V + ".110.1.3.2.1"
	// The switch lists at most 11 TLV groups a port (rlLldpTxOverloadingGroupId).
	lldpOvlMaxGroups = 11
)

var (
	udldNeighbourState = map[int]string{1: "disabled", 2: "enabled", 3: "undefined", 4: "bidirectional"}
	lldpOvlGroupNames  = map[int]string{1: "mandatory", 2: "optional", 3: "medCap", 4: "medLocation", 5: "medNetPolicy",
		6: "medPoe", 7: "medInventory", 8: "xDot3", 9: "xDot1", 10: "dcbx", 11: "cisco"}
)

// ReadUdldNeighbours is the UDLD Neighbors page: every neighbour UDLD has
// heard on each port.
func (r *R) ReadUdldNeighbours() (M, error) {
	rows, err := r.WalkColumns(udldNeighbours, []int{5, 6, 7, 8})
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, w := range rows {
		if len(w.Index) < 3 {
			continue
		}
		dev, at, ok := lenString(w.Index, 1)
		if !ok {
			continue
		}
		port, at, ok := lenString(w.Index, at)
		if !ok {
			continue
		}
		var mac any
		if rest := w.Index[at:]; len(rest) >= 6 {
			mac = macOfArcs(rest[len(rest)-6:])
		}
		out = append(out, M{"ifIndex": w.Index[0], "deviceId": dev, "mac": mac, "portId": port, "deviceName": Text(w.Cols[5]),
			"messageTimeSec": Num(w.Cols[6]), "expiresSec": Num(w.Cols[7]), "state": NamedOrNil(udldNeighbourState, w.Cols[8])})
	}
	return M{"neighbours": out}, nil
}

// ReadLldpOverloading is the LLDP Overloading table: for each front port,
// the bytes its LLDPDU's TLVs take, the bytes left and whether some TLVs
// did not fit.
func (r *R) ReadLldpOverloading() (M, error) {
	ports, err := r.PresentPorts()
	if err != nil {
		return nil, err
	}
	rows := orEmpty(r.GetRows(lldpOvlSizes, []int{2, 3, 4}, Keys(ports)))
	out := L{}
	for _, w := range rows {
		if len(w.Index) != 1 || w.Cols[2] == nil {
			continue
		}
		out = append(out, M{"ifIndex": w.Index[0], "inUseBytes": Num(w.Cols[2]), "leftBytes": Num(w.Cols[4]),
			"overloading": Number(w.Cols[3]) == 1})
	}
	return M{"ports": out}, nil
}

// ReadLldpOverloadingPort is one port's LLDP Overloading details: each TLV
// group in the order it goes into the LLDPDU, its size, whether it was
// left out and the bytes left after it.
func (r *R) ReadLldpOverloadingPort(ifIndex any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	keys := make([]string, lldpOvlMaxGroups)
	for i := range keys {
		keys[i] = strconv.Itoa(ifx) + "." + strconv.Itoa(i+1)
	}
	rows := orEmpty(r.GetRows(lldpOvlGroups, []int{3, 4, 5, 6}, keys))
	groups := L{}
	for _, w := range rows {
		if len(w.Index) != 2 || w.Cols[3] == nil {
			continue
		}
		groups = append(groups, M{"order": w.Index[1], "group": NamedOrNil(lldpOvlGroupNames, w.Cols[3]), "sizeBytes": Num(w.Cols[4]),
			"overloading": Number(w.Cols[5]) == 1, "leftBytes": Num(w.Cols[6])})
	}
	return M{"ifIndex": ifx, "groups": groups}, nil
}
