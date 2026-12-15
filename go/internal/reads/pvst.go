package reads

import (
	"fmt"
	"strconv"
)

// Spanning Tree > PVST > PVST Interface Settings: every port's spanning tree
// state in one VLAN, read when the page shows that VLAN.

const (
	pvstOperPort = V + ".57.9.4.1"
)

// pvstBpduType is rlBrgPvstOperPortBpduType as the switch's page words it.
var pvstBpduType = map[int]string{1: "stp", 2: "rstp", 3: "pvst", 4: "rpvst"}

// ReadPvstPorts is one VLAN's rlBrgPvstOperPortTable for the ports the
// switch has. The table answers GETs by exact index, not walks.
func (r *R) ReadPvstPorts(vlan any) (any, error) {
	v, err := intIn(vlan, 1, 4094, "vlan")
	if err != nil {
		return nil, err
	}
	present, err := r.presentBridgePorts()
	if err != nil {
		return nil, err
	}
	keys := make([]string, len(present))
	for i, p := range present {
		keys[i] = strconv.Itoa(v) + "." + strconv.Itoa(p)
	}
	rows, err := r.GetRows(pvstOperPort, []int{3, 4, 5, 6, 7, 8, 10, 11, 12, 13, 14}, keys)
	if err != nil {
		return nil, err
	}
	ports := L{}
	for _, p := range rows {
		if len(p.Index) != 2 || p.Index[0] != v || p.Cols[6] == nil {
			continue
		}
		var dport any
		if b := BytesOf(p.Cols[12]); len(b) == 2 {
			dport = fmt.Sprintf("%d-%d", b[0], b[1])
		}
		ports = append(ports, M{"ifIndex": p.Index[1], "enabled": Truth(p.Cols[3]), "pathCost": Num(p.Cols[4]), "priority": Num(p.Cols[5]),
			"state": NamedOrNil(mstpPortState, p.Cols[6]), "role": NamedOrNil(mstpPortRole, p.Cols[7]),
			"mode": NamedOrNil(pvstBpduType, p.Cols[8]), "designatedCost": Num(p.Cols[10]), "designatedBridge": BridgeIDText(p.Cols[11]),
			"designatedPort": dport, "forwardTransitions": Num(p.Cols[13]), "edge": Truth(p.Cols[14])})
	}
	return M{"vlan": v, "ports": ports}, nil
}
