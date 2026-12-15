package health

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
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

// buildAlerts is the findings from a full collection.
func buildAlerts(h map[string]any, previousErrors map[string]float64) []Alert {
	alerts := []Alert{}
	add := func(sev, area, msg string) {
		alerts = append(alerts, Alert{"severity": sev, "area": area, "message": msg})
	}

	if c := sc(h, "rlEnvSystemLed"); c != nil && reAmber.MatchString(scDisp(h, "rlEnvSystemLed")) {
		add("critical", "System", "Front-panel status LED is amber - the switch is reporting a fault.")
	}
	if cpu5 := scNum(h, "rlCpuUtilDuringLast5Minutes"); finite(cpu5) && cpu5 >= cpuWarn {
		add("warning", "CPU", "CPU at "+numStr(cpu5)+"% averaged over 5 minutes.")
	}
	total, free := scNum(h, "rlFileTotalSizeOfFlash"), scNum(h, "rlFileFreeSizeOfFlash")
	if finite(total) && finite(free) && total > 0 {
		if pct := free / total * 100; pct < flashFreeWarn {
			add("warning", "Flash", "Only "+toFixed(pct, 1)+"% of flash remains free.")
		}
	}
	if c := sc(h, "rlRunningCDBequalToStartupCDB"); c != nil && reCfgDiffers.MatchString(scDisp(h, "rlRunningCDBequalToStartupCDB")) {
		add("warning", "Config", "Running configuration differs from startup - changes will be lost on reload.")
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
		name := nameOr(p, "rlEnvMonSupplyStatusDescr", "PSU "+indexOf(p))
		if reNotPresentI.MatchString(state) {
			continue
		}
		if !reNormal.MatchString(state) {
			add(severity(state), "Power", name+": "+state)
		}
	}
	for _, f := range rowsOf(h, "fans") {
		state := dispOr(f, "rlEnvMonFanState")
		name := nameOr(f, "rlEnvMonFanStatusDescr", "Fan "+indexOf(f))
		if reNotPresentNA.MatchString(state) {
			continue
		}
		if !reNormal.MatchString(state) {
			add(severity(state), "Cooling", name+": "+state)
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
			add("critical", "Temperature", name+" at "+numStr(v)+"°C.")
		} else if v >= tempWarn {
			add("warning", "Temperature", name+" at "+numStr(v)+"°C.")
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
			faults = append(faults, fault{indexOf(port), status})
		}
		if denied := num(port, "pethPsePortPowerDeniedCounter"); finite(denied) && denied > 0 {
			add("warning", "PoE", "Port "+indexOf(port)+" has denied power "+numStr(denied)+
				" time(s) - the port asked for more than the budget allowed.")
		}
	}
	for _, f := range faults {
		add("critical", "PoE", "Port "+f.port+" PoE detection reports "+f.status+". The port has no link, so this is a port-side fault.")
	}
	for _, p := range rowsOf(h, "poe") {
		budget, used := num(p, "pethMainPsePower"), num(p, "pethMainPseConsumptionPower")
		if reFaulty.MatchString(dispOr(p, "pethMainPseOperStatus")) {
			add("critical", "PoE", "PSE "+indexOf(p)+" reports faulty.")
		}
		if finite(budget) && finite(used) && budget > 0 {
			if pct := used / budget * 100; pct >= poeUsageWarn {
				add("warning", "PoE", "PSE "+indexOf(p)+" drawing "+numStr(used)+"W of "+numStr(budget)+"W ("+toFixed(pct, 0)+"%).")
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
		add("warning", "802.1x", itoa(len(locked))+" client(s) are locked out after failed authentication: "+strings.Join(parts, ", "))
	}

	since, changes := scNum(h, "dot1dStpTimeSinceTopologyChange"), scNum(h, "dot1dStpTopChanges")
	if finite(since) && finite(changes) && changes > 0 {
		if seconds := since / 100; seconds < 300 {
			add("warning", "Spanning tree", "Topology changed "+numStr(jsRound(seconds))+"s ago ("+numStr(changes)+" change(s) since boot). "+
				"Frequent changes mean a link is flapping or a device is joining and leaving.")
		}
	}
	var broken []string
	for _, p := range rowsOf(h, "stpPorts") {
		if reBroken.MatchString(dispOr(p, "dot1dStpPortState")) {
			broken = append(broken, dispText(p, "port"))
		}
	}
	if len(broken) > 0 {
		add("critical", "Spanning tree", itoa(len(broken))+" port(s) report the spanning-tree state \"broken\": "+strings.Join(broken, ", "))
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
		add("critical", "Spanning tree", itoa(len(inc))+" port/VLAN pair(s) are blocked for a spanning-tree "+
			"inconsistency: "+strings.Join(parts, ", "))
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
		add("warning", "Interfaces", fmt.Sprintf("Error counters still rising on %d interface(s)", len(rising))+per+": "+strings.Join(parts, ", ")+more)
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
	reModelFull = regexp.MustCompile(`C1300-[0-9]+[A-Z]*(?:-[A-Z])?-[0-9]*[A-Z]+`)
	reModelAny  = regexp.MustCompile(`C1300-[A-Z0-9-]+`)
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
