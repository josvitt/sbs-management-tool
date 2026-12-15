package reads

import "strconv"

// SetLldpMedNotify is LLDP MED Port Settings' SNMP Notification: whether the
// switch sends a trap when an LLDP-MED device appears or goes on the port
// (lldpXMedPortConfigNotifEnable, a TruthValue). The read-back decides.
func (r *R) SetLldpMedNotify(ifIndex, on any) (M, error) {
	ifx, err := checkFront(ifIndex)
	if err != nil {
		return nil, err
	}
	b, ok := on.(bool)
	if !ok {
		return nil, Fail("Say on as true or false.")
	}
	oid := lldpMedPorts + ".3." + strconv.Itoa(ifx)
	var undo func()
	if old := r.Int(oid); old != nil {
		undo = r.UndoPDU(I(oid, int(*old)))
	}
	t, err := r.TryForms([]Form{{"one SET", [][]SetVBAlias{{I(oid, tv(b))}}}}, func() (bool, error) {
		now := r.Int(oid)
		return now != nil && int(*now) == tv(b), nil
	}, undo, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["on"] = ifx, b
	return out, nil
}
