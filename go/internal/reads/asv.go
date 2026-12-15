package reads

import (
	"sort"
	"strconv"
)

// The Auto-Surveillance VLAN pages (VLAN Management > Auto-Surveillance
// VLAN: ASV General Settings and ASV Interface Settings), from
// CISCOSB-vlan.mib (vendor .48.80 to .48.85). docs/SWITCH-NOTES.md,
// "Auto-Surveillance VLAN", says what was proven on which firmware.

const (
	asvVlan    = V + ".48.80.0" // vlanAutoSurveillanceVlanId, 0 = none
	asvCos     = V + ".48.81.0" // vlanAutoSurveillanceAdminPriority, 0 to 7
	asvAging   = V + ".48.82.0" // vlanAutoSurveillanceAgingTimeout, minutes
	asvSources = V + ".48.83.1" // INDEX { MacAddress (6), IsOUI (TruthValue) }
	asvIfs     = V + ".48.84.1" // INDEX { ifIndex }: .1 Enable, .2 IsActive
)

// asvSourceOf reads a source row's index: the six MAC bytes, then 1 when
// the row is an OUI prefix (its last three bytes 0) and 2 when it is a
// whole MAC address.
func asvSourceOf(ix []int) (mac []int, oui bool, ok bool) {
	if len(ix) != 7 || (ix[6] != 1 && ix[6] != 2) {
		return nil, false, false
	}
	for _, x := range ix[:6] {
		if x < 0 || x > 255 {
			return nil, false, false
		}
	}
	return ix[:6], ix[6] == 1, true
}

// asvSourceText is the source as the GUI shows it: the OUI's three bytes
// (00:11:aa) or the whole MAC address.
func asvSourceText(mac []int, oui bool) string {
	s, _ := macOfInts(mac).(string)
	if oui && len(s) >= 8 {
		return s[:8]
	}
	return s
}

func (r *R) readAsvSources() L {
	out := L{}
	rows, _ := r.WalkColumns(asvSources, []int{3, 4, 5, 6})
	for _, w := range rows {
		mac, oui, ok := asvSourceOf(w.Index)
		if !ok {
			continue
		}
		kind := "mac"
		if oui {
			kind = "oui"
		}
		out = append(out, M{"key": w.Key, "type": kind, "source": asvSourceText(mac, oui),
			"description": Text(w.Cols[3]), "active": Truth(w.Cols[4]), "interfaces": PortList(w.Cols[5])})
	}
	return out
}

// asvInterfaces are the front-panel ports and the port channels, which the
// GUI's ASV Interface Settings lists (Port of Unit and LAG).
func (r *R) asvInterfaces() []int {
	list, err := r.PresentTypes()
	if err != nil {
		return nil
	}
	out := []int{}
	for _, p := range list {
		if (p.Type == 6 && p.IfIndex < 1000) || p.Type == 161 {
			out = append(out, p.IfIndex)
		}
	}
	sort.Ints(out)
	return out
}

// ReadAsv is the Auto-Surveillance VLAN pages' reader: the VLAN, CoS and
// aging time, the surveillance traffic sources, and each interface's
// membership choice and state. The interface table has a row for every
// possible ifIndex (424 on .253), so the present ones are read by GET.
func (r *R) ReadAsv() (any, error) {
	s, err := r.GetScalars([]KV{{"vlan", asvVlan}, {"cos", asvCos}, {"aging", asvAging}}, 0)
	if err != nil {
		return nil, err
	}
	keys := []string{}
	for _, ifx := range r.asvInterfaces() {
		keys = append(keys, strconv.Itoa(ifx))
	}
	rows, err := r.GetRows(asvIfs, []int{1, 2}, keys)
	if err != nil {
		return nil, err
	}
	ifs := L{}
	for _, w := range rows {
		ifs = append(ifs, M{"ifIndex": w.Index[0], "enabled": Truth(w.Cols[1]), "active": Truth(w.Cols[2])})
	}
	return M{"vlan": Num(s["vlan"]), "cos": Num(s["cos"]), "aging": Num(s["aging"]),
		"sources": r.readAsvSources(), "interfaces": ifs}, nil
}
