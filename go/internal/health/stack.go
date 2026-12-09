package health

import (
	"sort"
	"strconv"
	"strings"
)

// A stack (several C1200/C1300 units run as one switch, CISCOSB-physdescription)
// is read only when rlPhdStackTable lists more than one unit, so a standalone
// switch costs nothing more. What .253 answered as a stack of two
// C1300-24MGP-4X (8 Dec 2026, read-only recording switch-stack):
//
//   - rlPhdModuleTable: one row per unit; rlPhdModuleStartingPort is the
//     unit's first ifIndex (1, 53: each unit has 52 ifIndexes) and
//     rlPhdModuleRole says controller (the active unit), backup or member.
//     Its first index arc was 1 for both units, so the unit is taken from
//     the starting port's interface name (gi2/0/1 is unit 2), else from
//     rlPhdModuleIndex.
//   - rlCascadeTable: one row per port that can stack (its ifIndex), with
//     the unit at the other end and its port, the speed and the state
//     (CISCOSB-physdescription CascadePortState: 3 active, 2 down). Ports in
//     use for the stack are not in rlifPresentTable, so the Interfaces list
//     never shows them (te1/0/1-2 and te2/0/1-2 on .253); their names come
//     from IF-MIB ifName, which lists them.
//   - rlPhdUnitEnvParamTable: per unit, the temperature against its own
//     warning and critical thresholds, the supplies, the fan and the uptime.
//   - entPhysical indexes carry the unit in their top bits (unit << 26):
//     67109120 is unit 1's chassis, 134217984 unit 2's.
var stackDetailWalks = []spec{
	{Key: "stackModules", OID: "rlPhdModuleTable", MaxRows: 64, Columns: []string{
		"rlPhdModuleIndex", "rlPhdModuleStartingPort", "rlPhdModuleNumberOfPorts", "rlPhdModuleRole"}},
	{Key: "stackPorts", OID: "rlCascadeTable", MaxRows: 64, Columns: []string{
		"rlCascadeUnitId", "rlCascadeNeighborUnit", "rlCascadeNeighborIfIndex", "rlCascadePortSpeed", "rlCascadePortState"}},
	{Key: "unitEnv", OID: "rlPhdUnitEnvParamTable", MaxRows: 16, Columns: []string{
		"rlPhdUnitEnvParamMainPSStatus", "rlPhdUnitEnvParamRedundantPSStatus", "rlPhdUnitEnvParamFan1Status",
		"rlPhdUnitEnvParamTempSensorValue", "rlPhdUnitEnvParamTempSensorStatus",
		"rlPhdUnitEnvParamTempSensorWarningThresholdValue", "rlPhdUnitEnvParamTempSensorCriticalThresholdValue",
		"rlPhdUnitEnvParamUpTime", "rlPhdUnitEnvParamFan1Speed"}},
	{Key: "unitGen", OID: "rlPhdUnitGenParamTable", MaxRows: 16, Columns: []string{
		"rlPhdUnitGenParamSerialNum", "rlPhdUnitGenParamHardwareVersion", "rlPhdUnitGenParamFirmwareVersion"}},
	{Key: "stackCapable", OID: "rlPhdUnitStackPortTable", MaxRows: 64, Columns: []string{"rlPhdUnitStackPortName"}},
	{Key: "afterReset", OID: "rlStackActiveUnitIdTable", MaxRows: 16, Columns: []string{"rlStackActiveUnitIdAfterReset"}},
	{Key: "stackAdmin", OID: "rlCascadeAdminTable", MaxRows: 16, Columns: []string{"rlCascadeAdminIndexList", "rlCascadeAdminSpeed"}},
}

var stackScalars = []string{"rlStackTopology.0", "rlPhdStackOrderTopUnit.0", "rlPhdStackOrderBottomUnit.0"}

// CISCOSB-physdescription's CascadePortState and CascadePortSpeed, which the
// MIB database has no enumeration for (they are textual conventions).
var cascadeState = map[int]string{0: "error", 1: "starting", 2: "down", 3: "active", 4: "standby"}
var cascadeSpeed = map[int]string{1: "100M", 2: "1G", 3: "10G", 6: "5G", 8: "20G", 9: "40G", 13: "100G", 14: "auto", 21: "25G"}

// roleWords is rlPhdModuleRole in the words the CLI's show stack uses.
var roleWords = map[int]string{1: "Standalone", 2: "Active", 3: "Standby", 4: "Member"}

// unitOfEntity is the stack unit an entPhysicalIndex belongs to, 0 when it
// carries none.
func unitOfEntity(idx string) int {
	n, err := strconv.ParseInt(idx, 10, 64)
	if err != nil || n < 1<<26 {
		return 0
	}
	if u := int(n >> 26); u <= 8 {
		return u
	}
	return 0
}

// stackDetail reads what a stack has beyond one unit and puts the stack's
// story in h: stackUnits (one row per fitted unit), stackLinks (one row
// per port that can stack; "stacking": false on one set up as an ordinary
// port) and stackTopology. A single unit reads nothing more.
func (k *collector) stackDetail() {
	units := k.rows("stack")
	if len(units) < 2 {
		return
	}
	raw := map[string][]Row{}
	for _, s := range stackDetailWalks {
		rows, err := k.fetchTable(k.c, s)
		if err != nil {
			k.fail(s.OID, err.Error())
			continue
		}
		raw[s.Key] = rows
	}
	if res, err := k.c.get(stackScalars); err == nil {
		k.putScalars(res)
	}
	// A port in use for the stack is not in rlifPresentTable: its name is
	// IF-MIB's ifName, asked for those ports only.
	known := map[string]bool{}
	for _, r := range k.rows("interfaces") {
		known[indexOf(r)] = true
	}
	names := map[string]string{}
	var oids []string
	var asked []string
	for _, p := range raw["stackPorts"] {
		asked = append(asked, indexOf(p), jsString(valOr(p, "rlCascadeNeighborIfIndex")))
	}
	for _, p := range raw["stackCapable"] {
		if parts := strings.SplitN(indexOf(p), ".", 2); len(parts) == 2 {
			asked = append(asked, parts[1])
		}
	}
	for _, ifx := range asked {
		if ifx != "" && ifx != "0" && !known[ifx] {
			known[ifx] = true
			oids = append(oids, ifNameOID+"."+ifx)
		}
	}
	for i := 0; i < len(oids); i += getBatch {
		if res, err := k.c.get(oids[i:min(len(oids), i+getBatch)]); err == nil {
			for _, r := range res {
				if !truthy(r["error"]) {
					names[jsString(r["index"])] = jsString(r["value"])
				}
			}
		}
	}
	buildStack(k.h, raw, names)
}

const ifNameOID = "1.3.6.1.2.1.31.1.1.1.1"

// buildStack makes stackUnits, stackLinks and stackTopology from the
// collection and the stack tables, and marks which unit each entity row
// (sensors, supplies, fans, inventory) sits in.
func buildStack(h map[string]any, raw map[string][]Row, names map[string]string) {
	ifName := map[string]string{}
	for ifx, n := range names {
		ifName[ifx] = n
	}
	unitOfIf := map[string]int{}
	for _, r := range rowsOf(h, "interfaces") {
		name := dispOr(r, "rlifPresentName")
		ifName[indexOf(r)] = name
		if m := unitRe.FindStringSubmatch(name); m != nil {
			u, _ := strconv.Atoi(m[1])
			unitOfIf[indexOf(r)] = u
		}
	}
	intOf := func(row Row, col string) (int, bool) {
		f := jsNumber(valOr(row, col))
		if !finite(f) {
			return 0, false
		}
		return int(f), true
	}

	role := map[int]int{}
	start := map[int]int{} // each unit's first ifIndex
	for _, m := range raw["stackModules"] {
		r, ok := intOf(m, "rlPhdModuleRole")
		if !ok {
			continue
		}
		u := 0
		if sp, ok := intOf(m, "rlPhdModuleStartingPort"); ok {
			u = unitOfIf[strconv.Itoa(sp)]
		}
		if u == 0 {
			u, _ = intOf(m, "rlPhdModuleIndex")
		}
		if u > 0 {
			role[u] = r
			if sp, ok := intOf(m, "rlPhdModuleStartingPort"); ok {
				start[u] = sp
			}
		}
	}
	gen := map[int]Row{}
	for _, g := range raw["unitGen"] {
		if u, err := strconv.Atoi(indexOf(g)); err == nil {
			gen[u] = g
		}
	}
	// rlStackActiveUnitIdTable: indexed by the unit's number now, its value
	// the number it takes at the next reboot.
	next := map[int]int{}
	for _, r := range raw["afterReset"] {
		if u, err := strconv.Atoi(indexOf(r)); err == nil {
			if n, ok := intOf(r, "rlStackActiveUnitIdAfterReset"); ok {
				next[u] = n
			}
		}
	}
	// rlCascadeAdminTable: the ports each unit stacks on from its next
	// restart, rlCascadeAdminIndexList a bit map of the unit's own port
	// numbers, the first bit of each byte its lowest (.253, 8 Dec 2026: te1
	// and te3 of a C1300-24MGP-4X, ifIndex 49 and 51, read 05 in byte 6).
	admin := map[int][]string{}
	speed := map[int]int{}
	for _, r := range raw["stackAdmin"] {
		u, err := strconv.Atoi(indexOf(r))
		if err != nil {
			continue
		}
		if sp, ok := intOf(r, "rlCascadeAdminSpeed"); ok {
			speed[u] = sp
		}
		if start[u] == 0 {
			continue
		}
		for _, ifx := range StackPortBits(bytesOf(valOr(r, "rlCascadeAdminIndexList")), start[u]) {
			admin[u] = append(admin[u], portNameOr(ifName, strconv.Itoa(ifx)))
		}
	}
	// The ports each unit stacks on now: its rows in rlCascadeTable.
	nowPorts := map[int][]string{}
	for _, p := range raw["stackPorts"] {
		if u, ok := intOf(p, "rlCascadeUnitId"); ok {
			ifx, _ := strconv.Atoi(indexOf(p))
			nowPorts[u] = append(nowPorts[u], portNameOr(ifName, strconv.Itoa(ifx)))
		}
	}
	for u := range nowPorts {
		sort.Strings(nowPorts[u])
	}
	// rlPhdUnitStackPortTable: unit.ifIndex for every port that can stack.
	capable := map[int][]string{}
	for _, r := range raw["stackCapable"] {
		parts := strings.SplitN(indexOf(r), ".", 2)
		if len(parts) != 2 {
			continue
		}
		if u, err := strconv.Atoi(parts[0]); err == nil {
			capable[u] = append(capable[u], portNameOr(ifName, parts[1]))
		}
	}
	env := map[int]Row{}
	for _, e := range raw["unitEnv"] {
		if u, err := strconv.Atoi(indexOf(e)); err == nil {
			env[u] = e
		}
	}
	ports, up := map[int]int{}, map[int]int{}
	for _, r := range rowsOf(h, "interfaces") {
		if u := unitOfIf[indexOf(r)]; u > 0 {
			ports[u]++
			if reUp.MatchString(dispOr(r, "rlifPresentOperStatus")) {
				up[u]++
			}
		}
	}

	var out []Row
	seenUnit := map[int]bool{}
	for _, s := range rowsOf(h, "stack") {
		u, ok := intOf(s, "rlPhdStackUnit")
		if !ok {
			u, _ = strconv.Atoi(indexOf(s))
		}
		// One row a unit: a unit named again (only a broken or hostile
		// agent does that) would otherwise repeat its port lists.
		if seenUnit[u] {
			continue
		}
		seenUnit[u] = true
		row := Row{"index": strconv.Itoa(u), "unit": cell(u),
			"model":    cell(valOr(s, "rlPhdStackProductID")),
			"software": cell(valOr(s, "rlPhdStackSofrwareVer")),
			"mac":      cell(valOr(s, "rlPhdStackMacAddr")),
			"ports":    cell(ports[u]), "portsUp": cell(up[u])}
		if r, ok := role[u]; ok {
			row["role"] = cell(r, roleWords[r])
		}
		if g, ok := gen[u]; ok {
			for col, key := range map[string]string{
				"rlPhdUnitGenParamSerialNum":       "serial",
				"rlPhdUnitGenParamHardwareVersion": "hardware",
				"rlPhdUnitGenParamFirmwareVersion": "boot",
			} {
				if v := strings.TrimSpace(jsString(valOr(g, col))); v != "" {
					row[key] = cell(v)
				}
			}
		}
		if n, ok := next[u]; ok && n > 0 {
			row["unitAfterReboot"] = cell(n)
		} else if ok && n == 0 {
			row["unitAfterReboot"] = cell(0, "auto")
		}
		if a, ok := admin[u]; ok {
			row["stackPortsNext"] = cell(strings.Join(a, ", "))
			row["stackPortsNow"] = cell(strings.Join(nowPorts[u], ", "))
		}
		if sp, ok := speed[u]; ok {
			row["stackSpeed"] = cell(sp, stateWord(cascadeSpeed, sp))
		}
		if c := capable[u]; len(c) > 0 {
			row["stackCapable"] = cell(strings.Join(c, ", "))
		}
		if e, ok := env[u]; ok {
			if t, ok := intOf(e, "rlPhdUnitEnvParamTempSensorValue"); ok {
				row["tempC"] = cell(t)
			}
			// A plain number: the MIB's formatter reads "Speed" as bits a second.
			if rpm, ok := intOf(e, "rlPhdUnitEnvParamFan1Speed"); ok {
				row["fanRpm"] = cell(rpm)
			}
			for col, key := range map[string]string{
				"rlPhdUnitEnvParamTempSensorWarningThresholdValue":  "tempWarnC",
				"rlPhdUnitEnvParamTempSensorCriticalThresholdValue": "tempCritC",
				"rlPhdUnitEnvParamUpTime":                           "uptime",
			} {
				if c := cellOf(e, col); c != nil {
					row[key] = c
				}
			}
			for col, key := range map[string]string{
				"rlPhdUnitEnvParamTempSensorStatus":  "tempStatus",
				"rlPhdUnitEnvParamMainPSStatus":      "power",
				"rlPhdUnitEnvParamFan1Status":        "fan",
				"rlPhdUnitEnvParamRedundantPSStatus": "power2",
			} {
				if c := cellOf(e, col); c != nil {
					row[key] = c
				}
			}
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, _ := strconv.Atoi(indexOf(out[i]))
		b, _ := strconv.Atoi(indexOf(out[j]))
		return a < b
	})
	h["stackUnits"] = out

	links := []Row{}
	for _, p := range raw["stackPorts"] {
		ifx := indexOf(p)
		row := Row{"index": ifx, "port": cell(ifx, portNameOr(ifName, ifx))}
		if u, ok := intOf(p, "rlCascadeUnitId"); ok {
			row["unit"] = cell(u)
		}
		if st, ok := intOf(p, "rlCascadePortState"); ok {
			row["state"] = cell(st, stateWord(cascadeState, st))
		}
		if sp, ok := intOf(p, "rlCascadePortSpeed"); ok {
			row["speed"] = cell(sp, stateWord(cascadeSpeed, sp))
		}
		if nu, ok := intOf(p, "rlCascadeNeighborUnit"); ok && nu > 0 {
			row["neighbourUnit"] = cell(nu)
			if nif, ok := intOf(p, "rlCascadeNeighborIfIndex"); ok && nif > 0 {
				n := strconv.Itoa(nif)
				row["neighbourPort"] = cell(nif, portNameOr(ifName, n))
			}
		}
		links = append(links, row)
	}
	// The ports that can stack but are set up as ordinary ports.
	inLinks := map[string]bool{}
	for _, l := range links {
		inLinks[indexOf(l)] = true
	}
	for _, r := range raw["stackCapable"] {
		parts := strings.SplitN(indexOf(r), ".", 2)
		if len(parts) != 2 || inLinks[parts[1]] {
			continue
		}
		u, _ := strconv.Atoi(parts[0])
		links = append(links, Row{"index": parts[1], "port": cell(parts[1], portNameOr(ifName, parts[1])), "unit": cell(u), "stacking": false})
	}
	sort.SliceStable(links, func(i, j int) bool {
		a, _ := strconv.Atoi(indexOf(links[i]))
		b, _ := strconv.Atoi(indexOf(links[j]))
		return a < b
	})
	h["stackLinks"] = links

	h["stackTopology"] = nil
	if c, ok := scalarsOf(h)["rlStackTopology"]; ok {
		switch jsString(c["value"]) {
		case "1":
			h["stackTopology"] = "chain"
		case "2":
			h["stackTopology"] = "ring"
		case "3":
			h["stackTopology"] = "star"
		}
	}

	// The order the units are drawn in, top first (rlPhdStackOrderTopUnit
	// and BottomUnit, 0 when not set).
	order := map[string]any{"top": 0, "bottom": 0}
	for key, name := range map[string]string{"top": "rlPhdStackOrderTopUnit", "bottom": "rlPhdStackOrderBottomUnit"} {
		if c, ok := scalarsOf(h)[name]; ok {
			if n, err := strconv.Atoi(jsString(c["value"])); err == nil {
				order[key] = n
			}
		}
	}
	h["stackOrder"] = order

	for _, key := range []string{"sensors", "psus", "fans", "inventory"} {
		for _, r := range rowsOf(h, key) {
			if u := unitOfEntity(indexOf(r)); u > 0 {
				r["unit"] = cell(u)
			}
		}
	}
}

// portNameOr is the interface's name, else "ifIndex n".
func portNameOr(ifName map[string]string, ifx string) string {
	if n := ifName[ifx]; n != "" {
		return n
	}
	return "ifIndex " + ifx
}

func stateWord(m map[int]string, n int) string {
	if w, ok := m[n]; ok {
		return w
	}
	return strconv.Itoa(n)
}

// stackAlerts are the findings only a stack has: a unit whose temperature is
// past the unit's own threshold, units on different software, a stack
// with no standby unit, and a stacking port that is in error.
func stackAlerts(h map[string]any, add func(sev, area, msg string)) {
	units := rowsOf(h, "stackUnits")
	if len(units) < 2 {
		return
	}
	soft := map[string][]string{}
	var softOrder []string
	standby := false
	for _, u := range units {
		name := "Unit " + indexOf(u)
		if t := jsNumber(valOr(u, "tempC")); finite(t) {
			crit, warn := jsNumber(valOr(u, "tempCritC")), jsNumber(valOr(u, "tempWarnC"))
			switch {
			case finite(crit) && crit > 0 && t >= crit:
				add("critical", "Stack", name+" is at "+numStr(t)+"°C, past its critical "+numStr(crit)+"°C.")
			case finite(warn) && warn > 0 && t >= warn:
				add("warning", "Stack", name+" is at "+numStr(t)+"°C, past its warning "+numStr(warn)+"°C.")
			}
		}
		if v := valOr(u, "unitAfterReboot"); v != nil && jsString(v) != indexOf(u) && jsString(v) != "0" {
			n := jsString(v)
			add("warning", "Stack", name+" becomes unit "+n+" at the next reboot.")
		}
		if next, now := dispOr(u, "stackPortsNext"), dispOr(u, "stackPortsNow"); next != "" && next != now {
			add("warning", "Stack", name+" stacks on "+next+" from its next reboot (now "+orWord(now, "none")+").")
		}
		for _, k := range []string{"power", "power2", "fan"} {
			st := dispOr(u, k)
			if st != "" && !reNormal.MatchString(st) && !reNotPresentNA.MatchString(st) {
				what := map[string]string{"power": "power supply", "power2": "redundant power supply", "fan": "fan"}[k]
				add(map[bool]string{true: "critical", false: "warning"}[reSevere.MatchString(st)], "Stack", name+" "+what+": "+st)
			}
		}
		v := jsString(valOr(u, "software"))
		if _, ok := soft[v]; !ok {
			softOrder = append(softOrder, v)
		}
		soft[v] = append(soft[v], indexOf(u))
		if jsString(valOr(u, "role")) == "3" {
			standby = true
		}
	}
	numberingAlerts(units, add)
	if len(softOrder) > 1 {
		parts := []string{}
		for _, v := range softOrder {
			parts = append(parts, "unit "+joinComma(soft[v])+" "+v)
		}
		add("warning", "Stack", "The units run different software: "+joinComma(parts)+".")
	}
	hasRoles := false
	for _, u := range units {
		hasRoles = hasRoles || valOr(u, "role") != nil
	}
	if hasRoles && !standby {
		add("warning", "Stack", "No unit is standing by: if the active unit stops, the whole stack stops.")
	}
	for _, l := range rowsOf(h, "stackLinks") {
		if jsString(valOr(l, "state")) == "0" {
			add("warning", "Stack", "Stacking port "+dispOr(l, "port")+" is in error.")
		}
	}
}

func joinComma(s []string) string { return strings.Join(s, ", ") }

// bytesOf is an octet string cell's bytes.
func bytesOf(v any) []byte { return capBytes(v) }

// StackPortBits is the ifIndexes a rlCascadeAdminIndexList bit map names,
// for a unit whose first ifIndex is start: bit b (byte b/8, the byte's
// lowest bit first) is the unit's port b+1, ifIndex start+b.
func StackPortBits(b []byte, start int) []int {
	b = b[:min(len(b), maxPortBitmapBytes)]
	var out []int
	for i, x := range b {
		for bit := 0; bit < 8; bit++ {
			if x&(1<<bit) != 0 {
				out = append(out, start+i*8+bit)
			}
		}
	}
	return out
}

func orWord(s, w string) string {
	if s == "" {
		return w
	}
	return s
}

// numberingAlerts: the units' numbers after the next reboot must be all
// different, or all automatic (0). Two units on one number do not form a
// stack.
func numberingAlerts(units []Row, add func(sev, area, msg string)) {
	auto, manual := 0, 0
	by := map[string][]string{}
	var order []string
	for _, u := range units {
		v := valOr(u, "unitAfterReboot")
		if v == nil {
			return
		}
		n := jsString(v)
		if n == "0" {
			auto++
			continue
		}
		manual++
		if _, ok := by[n]; !ok {
			order = append(order, n)
		}
		by[n] = append(by[n], indexOf(u))
	}
	if auto > 0 && manual > 0 {
		add("warning", "Stack", "Some units are numbered automatically at the next reboot and some by hand: number them all by hand, or set them all to auto.")
	}
	for _, n := range order {
		if len(by[n]) > 1 {
			add("critical", "Stack", "Units "+joinAnd(by[n])+" all take number "+n+" at the next reboot: the stack will not form.")
		}
	}
}

func joinAnd(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}
