package health

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	reAmber        = regexp.MustCompile(`(?i)amber`)
	reCfgDiffers   = regexp.MustCompile(`(?i)false|no\b|notEqual`)
	reNotPresentI  = regexp.MustCompile(`(?i)notPresent`)
	reNotPresentNA = regexp.MustCompile(`(?i)notPresent|notAvailable`)
	reNormal       = regexp.MustCompile(`(?i)normal`)
	reSevere       = regexp.MustCompile(`(?i)critical|shutdown|notFunctioning`)
	reCelsius      = regexp.MustCompile(`(?i)celsius`)
	reCelsiusOr8   = regexp.MustCompile(`(?i)celsius|^8$`)
	reUp           = regexp.MustCompile(`(?i)^up`)
	reDown         = regexp.MustCompile(`(?i)^down`)
	reFault        = regexp.MustCompile(`(?i)fault`)
	reFaulty       = regexp.MustCompile(`(?i)faulty`)
	reBroken       = regexp.MustCompile(`(?i)broken`)
	reBlocking     = regexp.MustCompile(`(?i)blocking|discarding`)
	reForwarding   = regexp.MustCompile(`(?i)forwarding`)
	reTrue         = regexp.MustCompile(`(?i)true`)
)

// Alert is one finding.
type Alert = map[string]any

func sc(h map[string]any, k string) Cell {
	c := scalarsOf(h)[k]
	return c
}

func scNum(h map[string]any, k string) float64 {
	c := sc(h, k)
	if c == nil {
		return math.NaN()
	}
	return jsNumber(c["value"])
}

func scDisp(h map[string]any, k string) string {
	c := sc(h, k)
	if c == nil || !truthyJS(c["display"]) {
		return ""
	}
	return jsString(c["display"])
}

// sensorValue is an entPhySensorValue scaled by its precision.
func sensorValue(row Row) (float64, bool) {
	raw := jsNumber(valOr(row, "entPhySensorValue"))
	if _, ok := val(row, "entPhySensorValue"); !ok {
		raw = math.NaN()
	}
	if !finite(raw) {
		return 0, false
	}
	t := valOr(row, "entPhySensorType")
	ts := ""
	if truthyJS(t) {
		ts = jsString(t)
	}
	if reCelsiusOr8.MatchString(ts) {
		return raw, true
	}
	p := jsNumber(valOr(row, "entPhySensorPrecision"))
	if _, ok := val(row, "entPhySensorPrecision"); !ok || !finite(p) {
		p = 0
	}
	if p > 0 {
		return raw / math.Pow(10, p), true
	}
	return raw, true
}

// num is Number(val(row, col)) (NaN when undefined).
func num(row Row, col string) float64 {
	v, ok := val(row, col)
	if !ok {
		return math.NaN()
	}
	return jsNumber(v)
}

// countOf is n with its noun: "1 port", "3 ports".
func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

// named is a part's name led by its kind ("Fan 2"), unless the name says
// the kind already ("Fan1", "PS1" for a power supply).
func named(kind, name string) string {
	low := strings.ToLower(name)
	if strings.HasPrefix(low, strings.ToLower(kind)) || (kind == "Power supply" && (strings.HasPrefix(low, "ps") || strings.HasPrefix(low, "power"))) {
		return name
	}
	return kind + " " + name
}

// times is a count of times in words: "once", "3 times".
func times(n float64) string {
	if n == 1 {
		return "once"
	}
	return numStr(n) + " times"
}

// minutes is a time in whole minutes, rounded up: "1 minute", "5 minutes".
func minutes(d time.Duration) string {
	return countOf(int(math.Max(1, math.Ceil(d.Minutes()))), "minute", "minutes")
}

// poePortName is a PoE port row's port name (gi1/0/5), or its index when the
// row was not given one.
func poePortName(row Row) string {
	if s, ok := disp(row, "port"); ok && s != "" {
		return s
	}
	return indexOf(row)
}

// buildAlerts is the findings from a full collection.
func buildAlerts(h map[string]any, previousErrors map[string]float64) []Alert {
	alerts := []Alert{}
	add := func(sev, area, msg string) {
		alerts = append(alerts, Alert{"severity": sev, "area": area, "message": msg})
	}

	if c := sc(h, "rlEnvSystemLed"); c != nil && reAmber.MatchString(scDisp(h, "rlEnvSystemLed")) {
		add("critical", "System", "The front-panel status LED is amber: the switch is reporting a fault. Events and logs shows what it reported.")
	}
	if cpu5 := scNum(h, "rlCpuUtilDuringLast5Minutes"); finite(cpu5) && cpu5 >= cpuWarn {
		add("warning", "CPU", "CPU at "+numStr(cpu5)+"% averaged over 5 minutes. The switch is busy handling traffic itself; CPU input rate shows how much.")
	}
	total, free := scNum(h, "rlFileTotalSizeOfFlash"), scNum(h, "rlFileFreeSizeOfFlash")
	if finite(total) && finite(free) && total > 0 {
		if pct := free / total * 100; pct < flashFreeWarn {
			add("warning", "Flash", "Only "+toFixed(pct, 1)+"% of flash is free. Delete files the switch no longer needs, on File Directory.")
		}
	}
	if c := sc(h, "rlRunningCDBequalToStartupCDB"); c != nil && reCfgDiffers.MatchString(scDisp(h, "rlRunningCDBequalToStartupCDB")) {
		add("warning", "Config", "Changes are running but not saved to startup, so they are lost if the switch restarts.")
	}
	severity := func(state string) string {
		if reSevere.MatchString(state) {
			return "critical"
		}
		return "warning"
	}
	nameOr := func(row Row, col, dflt string) string {
		if v := valOr(row, col); truthyJS(v) {
			return jsString(v)
		}
		return dflt
	}
	for _, p := range rowsOf(h, "psus") {
		state := dispOr(p, "rlEnvMonSupplyState")
		name := nameOr(p, "rlEnvMonSupplyStatusDescr", "Power supply "+indexOf(p))
		if reNotPresentI.MatchString(state) {
			continue
		}
		if !reNormal.MatchString(state) {
			add(severity(state), "Power", named("Power supply", name)+" reports "+state+".")
		}
	}
	for _, f := range rowsOf(h, "fans") {
		state := dispOr(f, "rlEnvMonFanState")
		name := nameOr(f, "rlEnvMonFanStatusDescr", "Fan "+indexOf(f))
		if reNotPresentNA.MatchString(state) {
			continue
		}
		if !reNormal.MatchString(state) {
			add(severity(state), "Cooling", named("Fan", name)+" reports "+state+".")
		}
	}
	for _, s := range rowsOf(h, "sensors") {
		if !reCelsius.MatchString(dispOr(s, "entPhySensorType")) {
			continue
		}
		v, ok := sensorValue(s)
		if !ok {
			continue
		}
		name := "Sensor " + indexOf(s)
		if u := valOr(s, "unit"); u != nil {
			name = "Unit " + jsString(u) + " sensor " + indexOf(s)
		}
		if v >= tempCrit {
			add("critical", "Temperature", name+" reads "+numStr(v)+" °C, at or over the "+numStr(tempCrit)+" °C critical level.")
		} else if v >= tempWarn {
			add("warning", "Temperature", name+" reads "+numStr(v)+" °C, at or over the "+numStr(tempWarn)+" °C warning level.")
		}
	}
	stackAlerts(h, add)

	linkUp := map[string]bool{}
	for _, i := range rowsOf(h, "interfaces") {
		if reUp.MatchString(dispOr(i, "rlifPresentOperStatus")) {
			linkUp[indexOf(i)] = true
		}
	}
	type fault struct{ port, status string }
	var faults []fault
	// Power refused lately (PoeDeniedRecent), not since the switch started.
	refused, _ := h["poeDeniedRecent"].(map[string]Rise)
	for _, port := range rowsOf(h, "poePorts") {
		status := dispOr(port, "pethPsePortDetectionStatus")
		var portIf string
		if pi, ok := port["portIndex"]; ok && pi != nil {
			portIf = jsString(pi)
		} else {
			parts := strings.Split(indexOf(port), ".")
			portIf = parts[len(parts)-1]
		}
		if reFault.MatchString(status) && !linkUp[portIf] {
			faults = append(faults, fault{poePortName(port), status})
		}
		if r, ok := refused[indexOf(port)]; ok {
			add("warning", "PoE", "Port "+poePortName(port)+": the switch refused power "+times(r.N)+
				" in the last "+minutes(r.Span)+
				", because the device asked for more than the port or the power budget allows.")
		}
	}
	for _, f := range faults {
		add("critical", "PoE", "Port "+f.port+": PoE detection reports "+f.status+" and the port has no link. Check the cable and the device.")
	}
	for _, p := range rowsOf(h, "poe") {
		budget, used := num(p, "pethMainPsePower"), num(p, "pethMainPseConsumptionPower")
		if reFaulty.MatchString(dispOr(p, "pethMainPseOperStatus")) {
			add("critical", "PoE", "PoE power source "+indexOf(p)+" reports a fault.")
		}
		if finite(budget) && finite(used) && budget > 0 {
			if pct := used / budget * 100; pct >= poeUsageWarn {
				add("warning", "PoE", "PoE power source "+indexOf(p)+" is supplying "+numStr(used)+" W of its "+numStr(budget)+" W ("+toFixed(pct, 0)+"%). A new device may not get power.")
			}
		}
	}

	if locked := rowsOf(h, "dot1xLocked"); len(locked) > 0 {
		var parts []string
		for i, r := range locked {
			if i >= 5 {
				break
			}
			m, p := dispOr(r, "mac"), dispOr(r, "port")
			if m == "" {
				m = "?"
			}
			if p == "" {
				p = "?"
			}
			parts = append(parts, m+" on "+p)
		}
		add("warning", "802.1x", countOf(len(locked), "device is", "devices are")+" locked out after failing to sign in: "+strings.Join(parts, ", "))
	}

	// Churn, not one change: the count of changes over the last few reads
	// (StpRecent). Without an earlier read to compare, nothing is said yet.
	if recent, ok := h["stpRecentChanges"].(float64); ok && recent >= stpChurn {
		ms, _ := h["stpRecentMs"].(float64)
		add("warning", "Spanning tree", "The spanning tree changed "+numStr(recent)+" times in the last "+minutes(time.Duration(ms)*time.Millisecond)+". "+
			"A link may be going up and down, or a device keeps joining and leaving.")
	}
	var broken []string
	for _, p := range rowsOf(h, "stpPorts") {
		if reBroken.MatchString(dispOr(p, "dot1dStpPortState")) {
			broken = append(broken, dispText(p, "port"))
		}
	}
	if len(broken) > 0 {
		add("critical", "Spanning tree", countOf(len(broken), "port", "ports")+" in the spanning-tree state \"broken\", passing no traffic: "+strings.Join(broken, ", "))
	}
	if inc := rowsOf(h, "pvstInconsistencies"); len(inc) > 0 {
		var parts []string
		for i, r := range inc {
			if i >= 6 {
				break
			}
			v := dispOr(r, "vlan")
			if v == "" {
				v = "?"
			}
			s := dispText(r, "port") + " VLAN " + v
			if st := dispOr(r, "state"); st != "" {
				s += " (" + st + ")"
			}
			parts = append(parts, s)
		}
		add("critical", "Spanning tree", countOf(len(inc), "port and VLAN pair is", "port and VLAN pairs are")+" blocked for a spanning-tree "+
			"inconsistency: "+strings.Join(parts, ", ")+". PVST Inconsistent Ports lists them.")
	}

	type rise struct {
		name  string
		delta float64
	}
	var rising []rise
	for _, i := range rowsOf(h, "interfaces") {
		now := orZero(num(i, "rlifPresentInErrors")) + orZero(num(i, "rlifPresentOutErrors"))
		if now == 0 || now != now {
			continue
		}
		name := indexOf(i)
		if v := valOr(i, "rlifPresentName"); truthyJS(v) {
			name = jsString(v)
		}
		was, ok := previousErrors[indexOf(i)]
		if previousErrors == nil || !ok {
			continue
		}
		if d := now - was; d > 0 {
			rising = append(rising, rise{name, d})
		}
	}
	if len(rising) > 0 {
		per := ""
		if ms, ok := h["previousElapsedMs"].(float64); ok && ms != 0 {
			per = " in the last " + numStr(math.Max(1, jsRound(ms/1000))) + "s"
		}
		sort.SliceStable(rising, func(a, b int) bool { return rising[a].delta > rising[b].delta })
		var parts []string
		for i, r := range rising {
			if i >= 8 {
				break
			}
			parts = append(parts, r.name+" (+"+groupDigits(r.delta)+")")
		}
		more := ""
		if len(rising) > 8 {
			more = " …"
		}
		add("warning", "Interfaces", "Error counters still rising on "+countOf(len(rising), "port", "ports")+per+": "+strings.Join(parts, ", ")+more+". Often a bad cable or a speed or duplex mismatch.")
	}
	if len(alerts) == 0 {
		add("ok", "System", "No problems detected in the polled health data.")
	}
	return alerts
}

// dropSmallPse drops PSE rows whose budget is too small to be real.
func dropSmallPse(h map[string]any) {
	ignored := []any{}
	kept := []Row{}
	min := minRealPseWatts()
	for _, row := range rowsOf(h, "poe") {
		budget := num(row, "pethMainPsePower")
		if !finite(budget) || budget < min {
			ignored = append(ignored, map[string]any{
				"index":  row["index"],
				"budget": jsonNum(budget),
				"reason": "budget below " + numStr(min) + "W, the smallest any C1300 PoE model provides",
			})
			continue
		}
		kept = append(kept, row)
	}
	h["poeIgnored"] = ignored
	h["poe"] = kept
}

var (
	// C1200-, C1300- and C1300X- model numbers (C1300-24MGP-4X, C1300X-24T-4X).
	reModelFull = regexp.MustCompile(`C1[23]00X?-[0-9]+[A-Z]*(?:-[A-Z])?-[0-9]*[A-Z]+`)
	reModelAny  = regexp.MustCompile(`C1[23]00X?-[A-Z0-9-]+`)
)

// detectModel pulls a model number out of sysDescr, stack product id or
// inventory ("" when none).
func detectModel(strs []any) string {
	models := modelPoe()
	for _, s := range strs {
		if !truthyJS(s) {
			continue
		}
		if m := reModelFull.FindString(strings.ToUpper(jsString(s))); m != "" {
			if _, ok := models[m]; ok {
				return m
			}
		}
	}
	for _, s := range strs {
		if !truthyJS(s) {
			continue
		}
		if m := reModelAny.FindString(strings.ToUpper(jsString(s))); m != "" {
			return m
		}
	}
	return ""
}

// summarise is the summary the Overview shows.
func summarise(h map[string]any, alerts []Alert) map[string]any {
	ifs := rowsOf(h, "interfaces")
	up, adminDown := 0, 0
	for _, i := range ifs {
		if reUp.MatchString(dispOr(i, "rlifPresentOperStatus")) {
			up++
		}
		if reDown.MatchString(dispOr(i, "rlifPresentAdminStatus")) {
			adminDown++
		}
	}
	poe := rowsOf(h, "poe")
	poeUsed, poeBudget := 0.0, 0.0
	for _, p := range poe {
		poeUsed += orZero(num(p, "pethMainPseConsumptionPower"))
		poeBudget += orZero(num(p, "pethMainPsePower"))
	}
	var temps []float64
	for _, s := range rowsOf(h, "sensors") {
		if reCelsius.MatchString(dispOr(s, "entPhySensorType")) {
			if v, ok := sensorValue(s); ok {
				temps = append(temps, v)
			}
		}
	}
	total, free := scNum(h, "rlFileTotalSizeOfFlash"), scNum(h, "rlFileFreeSizeOfFlash")
	sctRate := scNum(h, "rlSctCpuRate")
	var sctOn any
	if sc(h, "rlSctCpuRateEnabled") != nil {
		sctOn = reTrue.MatchString(scDisp(h, "rlSctCpuRateEnabled"))
	}
	stp := rowsOf(h, "stpPorts")
	blocked, forwarding := 0, 0
	for _, p := range stp {
		st := dispOr(p, "dot1dStpPortState")
		if reBlocking.MatchString(st) {
			blocked++
		}
		if reForwarding.MatchString(st) {
			forwarding++
		}
	}
	authed := 0
	for _, r := range rowsOf(h, "dot1xHosts") {
		if dispOr(r, "rldot1xAuthMultiSessionUserName") != "" {
			authed++
		}
	}
	orNull := func(n int) any {
		if n == 0 {
			return nil
		}
		return n
	}
	out := map[string]any{
		"mgmtSessionCount":    orNull(len(rowsOf(h, "mgmtSessions"))),
		"dot1xHostCount":      orNull(authed),
		"dot1xLockedCount":    orNull(len(rowsOf(h, "dot1xLocked"))),
		"stpMode":             nil,
		"stpPorts":            orNull(len(stp)),
		"stpForwarding":       orNull(forwarding),
		"stpBlocked":          orNull(blocked),
		"stpIsRoot":           nil,
		"stpTopologyChanges":  nil,
		"mstpInstances":       orNull(len(rowsOf(h, "mstpInstances"))),
		"pvstVlans":           orNull(len(rowsOf(h, "pvstVlans"))),
		"vlanCount":           orNull(len(rowsOf(h, "vlans"))),
		"neighbourCount":      orNull(len(rowsOf(h, "cdp")) + len(rowsOf(h, "lldp"))),
		"cdpCount":            orNull(len(rowsOf(h, "cdp"))),
		"lldpCount":           orNull(len(rowsOf(h, "lldp"))),
		"macCount":            orNull(len(rowsOf(h, "macTable"))),
		"inventoryCount":      orNull(len(rowsOf(h, "inventory"))),
		"model":               nil,
		"datasheetPoeW":       nil,
		"datasheetPoePorts":   nil,
		"poeIgnoredCount":     0,
		"cpuInputPps":         nil,
		"cpuInputEnabled":     sctOn,
		"interfacesUp":        up,
		"interfacesTotal":     len(ifs),
		"interfacesAdminDown": adminDown,
		"poeUsedW":            nil,
		"poeBudgetW":          nil,
		"maxTempC":            nil,
		"flashFreePct":        nil,
	}
	if m, ok := h["stpMode"].(string); ok && m != "" {
		out["stpMode"] = m
	}
	if len(stp) > 0 {
		out["stpIsRoot"] = scNum(h, "dot1dStpRootPort") == 0
	}
	if sc(h, "dot1dStpTopChanges") != nil {
		out["stpTopologyChanges"] = jsonNum(scNum(h, "dot1dStpTopChanges"))
	}
	if m, ok := h["model"].(string); ok && m != "" {
		out["model"] = m
	}
	if mp, ok := h["modelPoe"].(map[string]any); ok {
		out["datasheetPoeW"] = mp["watts"]
		out["datasheetPoePorts"] = mp["ports"]
	}
	if ig, ok := h["poeIgnored"].([]any); ok {
		out["poeIgnoredCount"] = len(ig)
	}
	if finite(sctRate) {
		out["cpuInputPps"] = sctRate
	}
	if len(poe) > 0 {
		out["poeUsedW"] = poeUsed
	}
	if poeBudget != 0 && poeBudget == poeBudget {
		out["poeBudgetW"] = poeBudget
	}
	if len(temps) > 0 {
		m := math.Inf(-1)
		for _, t := range temps {
			m = math.Max(m, t)
		}
		out["maxTempC"] = m
	}
	if finite(total) && finite(free) && total > 0 {
		out["flashFreePct"] = jsNumber(toFixed(free/total*100, 1))
	}
	worst := "ok"
	for _, sev := range []string{"critical", "warning", "ok"} {
		found := false
		for _, a := range alerts {
			if a["severity"] == sev {
				found = true
				break
			}
		}
		if found {
			worst = sev
			break
		}
	}
	out["worstSeverity"] = worst
	return out
}

// BuildAlerts is health.js buildAlerts(h) for the collector's 30-second
// checks: h.previousErrors (index -> errors at the last read) turns error
// counters into a rate.
func BuildAlerts(h map[string]any) []Alert {
	prev, _ := h["previousErrors"].(map[string]float64)
	return buildAlerts(h, prev)
}
