package reads

import "strconv"

// The switch's Hardware Resources and Health and Power pages: how much of
// the hardware tables policy based routes and VLAN mapping may take
// (CISCOSB-TUNING, V.29.8), the hardware routing state (V.204.7), Dying
// Gasp (V.245), the power savings meters (V.223 and Green Ethernet, V.134)
// and each unit's fans and temperature (V.53.15). docs/SWITCH-NOTES.md,
// "Hardware and statistics pages", says what was proven on which
// firmware.

const (
	hwPbr4     = V + ".29.8.28.9.0" // rsMaxIpv4PbrRoutes: in force now
	hwPbr4Next = V + ".29.8.28.10.0"
	hwPbr6     = V + ".29.8.28.11.0"
	hwPbr6Next = V + ".29.8.28.12.0"
	hwRouting  = V + ".204.7.0" // rlRouterHwStatus
	dyingGasp  = V + ".245.1.0" // rlDyGspModeConfig
	powerStats = V + ".223"
	unitEnv    = V + ".53.15.1"
	redFanHas  = V + ".83.7.0" // rlEnvRedundantFanSupported
	redFans    = V + ".83.6.1"
)

// The names and limits of the Hardware Resources settings, as the switch
// enforces them (out of range answers "Tuning value is out of range").
var hwLimits = []struct {
	Name, Label, Now, Next string
	Max                    int
}{
	{"ipv4Policy", "Maximum IPv4 policy based routes", hwPbr4, hwPbr4Next, 32},
	{"ipv6Policy", "Maximum IPv6 policy based routes", hwPbr6, hwPbr6Next, 32},
	{"vlanMapping", "Maximum VLAN mapping entries", mapMax, mapMaxNext, 228},
}

var (
	hwRoutingWord = map[int]string{1: "active", 2: "recovering", 3: "suspended"}
	envState      = map[int]string{1: "normal", 2: "warning", 3: "critical", 4: "shutdown", 5: "notPresent", 6: "notFunctioning", 7: "notAvailable", 8: "backingUp", 9: "readingFailed"}
	envTemp       = map[int]string{1: "ok", 2: "warning", 3: "critical"}
	envSensor     = map[int]string{1: "ok", 2: "unavailable", 3: "nonoperational"}
	redFanState   = map[int]string{1: "ready", 2: "active", 3: "failure", 4: "notPresent"}
)

// ReadHardware is the Hardware Resources and Health and Power pages.
func (r *R) ReadHardware() (any, error) {
	ask := []KV{{"routing", hwRouting}, {"gasp", dyingGasp}, {"redFan", redFanHas},
		{"nowMw", green + ".3.0"}, {"maxMw", green + ".4.0"},
		{"greenWh", powerStats + ".8.0"}, {"greenYear", powerStats + ".9.0"}, {"greenYearOk", powerStats + ".14.0"},
		{"poeNow", powerStats + ".15.0"}, {"poeWh", powerStats + ".7.0"}, {"poeYear", powerStats + ".12.0"}, {"poeYearOk", powerStats + ".13.0"}}
	for _, l := range hwLimits {
		ask = append(ask, KV{l.Name, l.Now}, KV{l.Name + "Next", l.Next})
	}
	s, err := r.GetScalars(ask, 0)
	if err != nil {
		return nil, err
	}
	limits := M{}
	for _, l := range hwLimits {
		limits[l.Name] = M{"now": Num(s[l.Name]), "afterRestart": Num(s[l.Name+"Next"])}
	}
	year := func(v, ok any) any {
		if Number(ok) != 1 {
			return nil
		}
		return CounterValue(v)
	}
	out := M{"limits": limits, "routing": NamedOrNil(hwRoutingWord, s["routing"]), "dyingGasp": dyingGaspOf(s["gasp"]),
		"power": M{"nowMw": Num(s["nowMw"]), "maxMw": Num(s["maxMw"]),
			"greenWh": CounterValue(s["greenWh"]), "greenYearWh": year(s["greenYear"], s["greenYearOk"]),
			"poeNowW": CounterValue(s["poeNow"]), "poeWh": CounterValue(s["poeWh"]), "poeYearWh": year(s["poeYear"], s["poeYearOk"])}}
	units, err := r.readUnitHealth(Number(s["redFan"]) == 1)
	if err != nil {
		return nil, err
	}
	out["units"] = units
	return out, nil
}

// dyingGaspOf is rlDyGspModeConfig as the page's two boxes and its choice:
// 1 syslog then SNMP, 2 SNMP then syslog, 3 syslog only, 4 SNMP only, 5 off.
func dyingGaspOf(v any) any {
	n := int(Number(v))
	if v == nil || n < 1 || n > 5 {
		return nil
	}
	primary := "syslog"
	if n == 2 || n == 4 {
		primary = "snmp"
	}
	return M{"syslog": n <= 3, "snmp": n == 1 || n == 2 || n == 4, "primary": primary}
}

// readUnitHealth is the Health Table: each unit's fans as one state (the
// worst of those there), its redundant fan, sensor and temperature.
func (r *R) readUnitHealth(redundant bool) (L, error) {
	rows, err := r.WalkColumns(unitEnv, []int{4, 5, 6, 7, 8, 9, 10, 11, 16})
	if err != nil {
		return nil, err
	}
	spare := map[int]any{}
	if redundant {
		fans, err := r.WalkColumns(redFans, []int{3})
		if err != nil {
			return nil, err
		}
		for _, w := range fans {
			if n := int(Number(w.Cols[3])); n != 4 || spare[w.Index[0]] == nil {
				spare[w.Index[0]] = Named(redFanState, n)
			}
		}
	}
	out := L{}
	for _, w := range rows {
		var fan any
		for c := 4; c <= 9; c++ {
			n := int(Number(w.Cols[c]))
			// Not present and not available are no fan; the first that is not normal wins.
			if n == 0 || n == 5 || n == 7 || (fan != nil && fan != "normal") {
				continue
			}
			fan = Named(envState, n)
		}
		sensor := NamedOrNil(envSensor, w.Cols[11])
		if sensor == "ok" && w.Cols[16] != nil {
			sensor = Named(envTemp, w.Cols[16])
		}
		out = append(out, M{"unit": w.Index[0], "fan": fan, "redundantFan": spare[w.Index[0]], "sensor": sensor, "temperatureC": Num(w.Cols[10])})
	}
	return out, nil
}

// SetHardwareLimits sets how many entries the hardware tables keep for
// policy based routes and VLAN mapping. The switch holds them for its next
// restart but forgets them there, unless its startup configuration has the
// line HardwareLimitsLine gives (POST /api/hardware/limits/restart).
func (r *R) SetHardwareLimits(b M) (M, error) {
	type change struct {
		oid string
		n   int
	}
	var todo []change
	var vbs []SetVBAlias
	out := M{}
	for _, l := range hwLimits {
		v, ok := b[l.Name]
		if !ok || v == nil {
			continue
		}
		f := Number(v)
		if f != float64(int(f)) || f < 0 || int(f) > l.Max {
			return nil, Fail(l.Label + " must be 0 to " + strconv.Itoa(l.Max) + ".")
		}
		todo = append(todo, change{l.Next, int(f)})
		vbs = append(vbs, I(l.Next, int(f)))
		out[l.Name] = int(f)
	}
	if len(todo) == 0 {
		return nil, Fail("Nothing to change.")
	}
	t, err := r.setOne("Hardware resources", vbs, func() bool {
		for _, c := range todo {
			if !IntIs(r.Int(c.oid), float64(c.n)) {
				return false
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	for k, v := range t {
		out[k] = v
	}
	out["afterRestart"] = true
	return out, nil
}

// HardwareLimitsPrefix starts the configuration line of the limits.
const HardwareLimitsPrefix = "system resources "

// HardwareLimitsLine is the configuration line of the limits set for the
// next restart, as the switch writes it: none when all are at the default.
func (r *R) HardwareLimitsLine() (string, error) {
	var n [3]int
	now := true
	for i, l := range hwLimits {
		next, cur := r.GetInt(l.Next), r.GetInt(l.Now)
		if next == nil || cur == nil {
			return "", Fail("The switch did not report its hardware resources.")
		}
		n[i] = int(Number(next))
		now = now && Number(next) == Number(cur)
	}
	if now {
		return "", Fail("Nothing to change: the switch already runs with these numbers.")
	}
	if n == [3]int{12, 12, 0} {
		return "", nil
	}
	return HardwareLimitsPrefix + "policy-ip-routes " + strconv.Itoa(n[0]) + " policy-ipv6-routes " + strconv.Itoa(n[1]) + " vlan-mapping-entries " + strconv.Itoa(n[2]), nil
}

// SetDyingGasp changes how the switch says that its power is going: over
// syslog, over SNMP, and which goes first. What is left out stays as it is.
func (r *R) SetDyingGasp(b M) (M, error) {
	now, ok := dyingGaspOf(r.GetInt(dyingGasp)).(M)
	if !ok {
		return nil, Fail("The switch did not report its Dying Gasp setting.")
	}
	syslog, snmp, primary := now["syslog"].(bool), now["snmp"].(bool), now["primary"].(string)
	if is(b, "syslog") {
		syslog = Truthy(b["syslog"])
	}
	if is(b, "snmp") {
		snmp = Truthy(b["snmp"])
	}
	if is(b, "primary") {
		primary = Text(b["primary"])
		if primary != "syslog" && primary != "snmp" {
			return nil, Fail("primary must be syslog or snmp.")
		}
	}
	want := 5
	switch {
	case syslog && snmp && primary == "snmp":
		want = 2
	case syslog && snmp:
		want = 1
	case syslog:
		want = 3
	case snmp:
		want = 4
	}
	t, err := r.setOne("Dying Gasp", []SetVBAlias{I(dyingGasp, want)}, func() bool { return IntIs(r.Int(dyingGasp), float64(want)) })
	if err != nil {
		return nil, err
	}
	t["dyingGasp"] = dyingGaspOf(want)
	return t, nil
}

// SetGlobalEthertype is VLAN Interface Settings' Global Ethertype Tagging
// (vlanMappingEthType): the tag type of every interface that has none of
// its own.
func (r *R) SetGlobalEthertype(v any) (M, error) {
	e := Text(v)
	n, ok := ethertypes[e]
	if !ok {
		return nil, Fail("ethertype must be 8100, 88a8, 9100 or 9200.")
	}
	t, err := r.setOne("Global Ethertype Tagging", []SetVBAlias{I(globalEthertype, n)}, func() bool { return IntIs(r.Int(globalEthertype), float64(n)) })
	if err != nil {
		return nil, err
	}
	t["ethertype"] = e
	return t, nil
}

func globalEthertypeOf(v any) any {
	if Number(v) == 0 {
		return nil
	}
	return ethertypeOf(v)
}
