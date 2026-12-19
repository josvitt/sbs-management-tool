package reads

import "strconv"

// ---- the traps that keep the app's pages live ----
//
// A C1200/C1300 sends link traps on every port as it comes, but no trap for
// a new or lost LLDP neighbour (lldpPortConfigNotificationEnable is off on
// every port) and none for PoE (pethNotificationControlEnable off), so the
// pages that show them wait for the next full read (trap-survey on .253,
// 18 Dec 2026, 4.1.9.92). LiveTraps says which of the two are off, and
// TurnOnLiveTraps turns them on: the switch's own interval between LLDP
// notifications (5 s by default) keeps a flapping neighbour from flooding.

const lldpNotify = lldpPorts + ".3" // lldpPortConfigNotificationEnable, by port

// liveTrapsState is the front ports whose LLDP notifications are off, and
// the PoE groups whose notifications are off.
func (r *R) liveTrapsState() (lldpOff []int, poeOff []int, err error) {
	ifs, err := r.PresentPorts()
	if err != nil {
		return nil, nil, err
	}
	front := []int{}
	for _, i := range ifs {
		if i < 1000 {
			front = append(front, i)
		}
	}
	for _, w := range orEmpty(r.GetRows(lldpPorts, []int{3}, Keys(front))) {
		if v, ok := w.Cols[3]; ok && v != nil && Number(v) != 1 {
			lldpOff = append(lldpOff, w.Index[0])
		}
	}
	rows, _ := r.WalkColumns(pseNotify, []int{2})
	for _, w := range rows {
		if Number(w.Cols[2]) != 1 {
			poeOff = append(poeOff, w.Index[0])
		}
	}
	return lldpOff, poeOff, nil
}

// LiveTraps is { lldpPortsOff, poeGroupsOff }: how many ports send no LLDP
// neighbour notifications, and how many PoE groups no PoE notifications.
func (r *R) LiveTraps() (M, error) {
	lldpOff, poeOff, err := r.liveTrapsState()
	if err != nil {
		return nil, err
	}
	return M{"lldpPortsOff": len(lldpOff), "poeGroupsOff": len(poeOff)}, nil
}

// liveTrapChunk is how many ports one SET carries.
const liveTrapChunk = 16

// TurnOnLiveTraps turns on LLDP neighbour notifications on every front port
// that has them off, and PoE notifications on every PoE group. A SET the
// switch refuses puts back what this call had already turned on. The
// read-back decides.
func (r *R) TurnOnLiveTraps() (M, error) {
	lldpOff, poeOff, err := r.liveTrapsState()
	if err != nil {
		return nil, err
	}
	var vbs []SetVBAlias
	for _, p := range lldpOff {
		vbs = append(vbs, I(lldpNotify+"."+strconv.Itoa(p), 1))
	}
	for _, g := range poeOff {
		vbs = append(vbs, I(pseNotify+".2."+strconv.Itoa(g), 1))
	}
	var done []SetVBAlias
	undo := func() {
		for i := 0; i < len(done); i += liveTrapChunk {
			var back []SetVBAlias
			for _, vb := range done[i:min(i+liveTrapChunk, len(done))] {
				back = append(back, I(vb.OID, 2))
			}
			_ = r.SetVarbinds(back...)
		}
	}
	for i := 0; i < len(vbs); i += liveTrapChunk {
		part := vbs[i:min(i+liveTrapChunk, len(vbs))]
		if err := r.SetVarbinds(part...); err != nil {
			undo()
			return nil, err
		}
		done = append(done, part...)
	}
	lldpLeft, poeLeft, err := r.liveTrapsState()
	if err != nil {
		return nil, err
	}
	if len(lldpLeft) > 0 || len(poeLeft) > 0 {
		undo()
		return nil, Fail("The switch took the change but still reads " + strconv.Itoa(len(lldpLeft)) +
			" port(s) without LLDP notifications and " + strconv.Itoa(len(poeLeft)) + " PoE group(s) without PoE notifications.")
	}
	return M{"ok": true, "lldpPortsOn": len(lldpOff), "poeGroupsOn": len(poeOff), "lldpPortsOff": 0, "poeGroupsOff": 0}, nil
}
