package reads

import (
	"strconv"
	"strings"
)

// The source interface pickers above Remote Log Servers and Notification
// Recipients, and the time range of a port's Port Settings row
// (docs/SWITCH-NOTES.md, "The last settings of the switch's own pages").

var (
	sourceIfTable  = V + ".26.35.1" // rlSourceAddressSelectionTable, by the application's name (IMPLIED): .2 IPv4, .3 IPv6
	portTimeRanges = V + ".208.2.1" // rlTimeBasedPortTable, by port and time range name
)

// sourceApps is the application names of the table this app writes.
var sourceApps = map[string]string{"syslog": "syslog", "traps": "snmpTraps", "informs": "snmpInforms"}

// readSourceIfs is the source interfaces of the applications named:
// { traps: { v4: ifIndex, 0 for Auto, v6 } }; nil when the switch has no
// such table.
func (r *R) readSourceIfs(apps ...string) any {
	rows, err := r.WalkColumns(sourceIfTable, []int{2, 3})
	if err != nil || len(rows) == 0 {
		return nil
	}
	by := map[string]map[int]any{}
	for _, w := range rows {
		by[w.Key] = w.Cols
	}
	out := M{}
	for _, app := range apps {
		if c, ok := by[trIndex(sourceApps[app])]; ok {
			out[app] = M{"v4": Num(c[2]), "v6": Num(c[3])}
		}
	}
	return out
}

// SetSourceIf picks the interface whose address the switch sends an
// application's messages from: { app: syslog, traps or informs, version: 4
// or 6, ifIndex: 0 for Auto }.
func (r *R) SetSourceIf(p M) (M, error) {
	name, ok := sourceApps[String(p["app"])]
	if !ok {
		return nil, Fail("The application must be syslog, traps or informs.")
	}
	col := map[float64]string{4: ".2.", 6: ".3."}[Number(p["version"])]
	if col == "" {
		return nil, Fail("The IP version must be 4 or 6.")
	}
	n := 0
	if Number(p["ifIndex"]) != 0 {
		var err error
		if n, err = CheckIfIndex(p["ifIndex"], false); err != nil {
			return nil, err
		}
	}
	return r.setNumbers(M{}, nil, I(sourceIfTable+col+trIndex(name), n))
}

// readPortTimeRanges is each port's time range and whether it is active now.
func (r *R) readPortTimeRanges() map[int]M {
	out := map[int]M{}
	for _, w := range walkSafe(r, portTimeRanges, []int{2, 3, 4}) {
		if len(w.Index) < 2 {
			continue
		}
		b := make([]byte, 0, len(w.Index)-2)
		for _, c := range w.Index[2:] {
			b = append(b, byte(c))
		}
		out[w.Index[0]] = M{"name": string(b), "active": Truth(w.Cols[3])}
	}
	return out
}

// SetPortTimeRange is Port Settings' and LAG Settings' Time Range: the port
// is up only inside the time range named; an empty name takes it off.
func (r *R) SetPortTimeRange(p M) (M, error) {
	ifx, err := checkPortOrLag(p["ifIndex"])
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(jsOrEmpty(p["name"]))
	if name != "" && r.timeRangeNamed(name) == nil {
		return nil, Fail("There is no time range named " + name + ".")
	}
	now, had := r.readPortTimeRanges()[ifx]
	was := ""
	if had {
		was = String(now["name"])
	}
	if name == was {
		return nil, Fail("Nothing to change.")
	}
	row := func(n string, v int) SetVBAlias {
		return I(portTimeRanges+".4."+strconv.Itoa(ifx)+"."+NameIndex(n), v)
	}
	var steps [][]SetVBAlias
	if was != "" {
		steps = append(steps, []SetVBAlias{row(was, RowDestroy)})
	}
	if name != "" {
		steps = append(steps, []SetVBAlias{row(name, RowCreateAndGo)})
	}
	t, err := r.TryForms([]Form{{"the old row destroyed, then createAndGo", steps}}, func() (bool, error) {
		x, there := r.readPortTimeRanges()[ifx]
		if name == "" {
			return !there, nil
		}
		return there && x["name"] == name, nil
	}, func() {
		if name != "" {
			_ = r.SetVarbinds(row(name, RowDestroy))
		}
		if was != "" {
			_ = r.SetVarbinds(row(was, RowCreateAndGo))
		}
	}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["ifIndex"], out["timeRange"] = ifx, name
	return out, nil
}

// timeRangeNames is every time range's name.
func (r *R) timeRangeNames() L {
	out := L{}
	for _, w := range walkSafe(r, timeRangeTable, []int{5}) {
		b := make([]byte, 0, len(w.Index))
		for _, c := range w.Index {
			b = append(b, byte(c))
		}
		out = append(out, string(b))
	}
	return out
}
