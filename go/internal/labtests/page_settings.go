package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The settings the switch's own pages show that the app added in 2.107:
// STP Status & Global Settings (STP Loopback Guard, BPDU Handling, Path
// Cost Default Values, Hello Time, Max Age, Forward Delay), STP Interface
// Settings (Root Guard, BPDU Handling on one port), LLDP Properties (the
// timers, Chassis ID Advertisement, Frames Handling, LLDP-MED Fast Start
// Repeat Count) and Port Settings (Link Status SNMP Traps, Auto
// Advertisement, Preference Mode, Back Pressure). Each is changed through
// the app's own route (or, for the Port Settings fields, the page's own
// write code), read back, and put back. Nothing is saved to startup. The
// port (default 4) should have nothing plugged in: its advertisement and
// master/slave preference change.
//
// --skip-path-cost leaves Path Cost Default Values alone (a change makes
// every automatic port cost be worked out again).
func init() {
	register(Test{Name: "page-settings", Usage: "[port ifIndex] [--skip-path-cost]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runPageSettings})
}

func runPageSettings(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	unsaved := func() string {
		if v, ok := k.Num(vendor + ".1.13.0"); ok {
			return map[int64]string{1: "saved", 2: "unsaved changes"}[v]
		}
		return "not read"
	}
	k.Say("  running config before: " + unsaved())
	if d, ok := k.Text("1.3.6.1.2.1.1.1.0"); ok {
		k.Say("  " + d)
	}
	restored := true
	put := func(label string, ok bool, detail string) {
		if !k.Check(label, ok, detail) {
			restored = false
		}
	}

	// ---- 1. STP Status & Global Settings
	stp := func() labkit.Reply { return k.Post("/api/stp/status", nil) }
	s0 := stp()
	if !k.Check("read the spanning tree settings", s0.HTTPOK && s0.J("ports").IsArr(), s0.Error()) {
		return k.Finish("", false, "")
	}
	view := func(d labkit.Reply) string {
		return labkit.JSON(labkit.M{"lbg": d.J("loopbackGuard").V, "fb": d.J("filterBpdu").V, "pc": d.J("pathCost").V, "t": d.J("timers").V})
	}
	k.Say("  STP: on " + s0.J("enabled").S() + ", mode " + s0.J("mode").S() + ", " + view(s0))
	glob := func(label string, body labkit.M, test func(labkit.Reply) bool) bool {
		r := k.Post("/api/stp/global", body)
		d := stp()
		det := r.Error()
		if det == "" {
			det = view(d)
		}
		return k.Check(label, r.HTTPOK && test(d), det)
	}
	flip := func(name, key string) {
		was := s0.J(key).B()
		glob(name+" "+onOff(!was), labkit.M{key: !was}, func(d labkit.Reply) bool { return d.J(key).Eq(!was) })
		ok := glob(name+" back "+onOff(was), labkit.M{key: was}, func(d labkit.Reply) bool { return d.J(key).Eq(was) })
		if !ok {
			restored = false
		}
	}
	flip("STP Loopback Guard", "loopbackGuard")
	flip("BPDU Handling filtering", "filterBpdu")
	if !a.Flag("skip-path-cost") && !s0.J("pathCost").Nil() {
		pc0 := s0.J("pathCost").S()
		other := map[string]string{"long": "short", "short": "long"}[pc0]
		glob("Path Cost Default Values "+other, labkit.M{"pathCost": other}, func(d labkit.Reply) bool { return d.J("pathCost").S() == other })
		labkit.Wait(2 * time.Second)
		if !glob("Path Cost Default Values back to "+pc0, labkit.M{"pathCost": pc0}, func(d labkit.Reply) bool { return d.J("pathCost").S() == pc0 }) {
			restored = false
		}
	}
	t0 := s0.J("timers")
	h0, m0, f0 := t0.G("helloTime").I(), t0.G("maxAge").I(), t0.G("forwardDelay").I()
	timer := func(key string) func(labkit.Reply) int {
		return func(d labkit.Reply) int { return d.J("timers", key).I() }
	}
	tstep := func(label string, body labkit.M) bool {
		return glob(label, body, func(d labkit.Reply) bool {
			for key, v := range body {
				if timer(key)(d) != v.(int) {
					return false
				}
			}
			return true
		})
	}
	// Each change keeps 2 x (Forward Delay - 1) >= Max Age >= 2 x (Hello + 1)
	// from the defaults (2, 20, 15).
	tstep("Forward Delay "+itoa(f0+1)+" s", labkit.M{"forwardDelay": f0 + 1})
	tstep("Hello Time "+itoa(h0+1)+" s", labkit.M{"helloTime": h0 + 1})
	tstep("Max Age "+itoa(m0+2)+" s", labkit.M{"maxAge": m0 + 2})
	tstep("Max Age and Forward Delay in one PDU", labkit.M{"maxAge": m0 - 2, "forwardDelay": f0 - 1})
	{
		r := k.Post("/api/stp/global", labkit.M{"maxAge": 40})
		d := stp()
		k.Check("Max Age 40 s refused by the app's own check (2 x (Forward Delay - 1) is less)", !r.HTTPOK && r.Status == 400 && timer("maxAge")(d) == m0-2, r.Error())
	}
	if !tstep("the timers back to "+itoa(h0)+", "+itoa(m0)+", "+itoa(f0), labkit.M{"helloTime": h0, "maxAge": m0, "forwardDelay": f0}) {
		restored = false
	}

	// ---- 2. STP Interface Settings on the port
	p0, found := s0.J("ports").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == ifx })
	if k.Check("port "+itoa(ifx)+" has spanning tree settings", found) {
		bp := p0.G("port").I()
		portOf := func() labkit.J {
			x, _ := stp().J("ports").Find(func(y labkit.J) bool { return y.G("port").I() == bp })
			return x
		}
		pstep := func(label string, body labkit.M, test func(labkit.J) bool) bool {
			body["port"] = bp
			r := k.Post("/api/stp/port", body)
			x := portOf()
			det := r.Error()
			if det == "" {
				det = labkit.JSON(labkit.M{"rootGuard": x.G("rootGuard").V, "bpduHandling": x.G("bpduHandling").V})
			}
			return k.Check(label, r.HTTPOK && test(x), det)
		}
		rg := p0.G("rootGuard").B()
		pstep("Root Guard "+onOff(!rg), labkit.M{"rootGuard": !rg}, func(x labkit.J) bool { return x.G("rootGuard").Eq(!rg) })
		if !pstep("Root Guard back "+onOff(rg), labkit.M{"rootGuard": rg}, func(x labkit.J) bool { return x.G("rootGuard").Eq(rg) }) {
			restored = false
		}
		bh0 := p0.G("bpduHandling").S()
		for _, v := range []string{"filtering", "flooding", "global"} {
			if v == bh0 {
				continue
			}
			pstep("port BPDU Handling "+v, labkit.M{"bpduHandling": v}, func(x labkit.J) bool { return x.G("bpduHandling").S() == v })
		}
		if !pstep("port BPDU Handling back to "+bh0, labkit.M{"bpduHandling": bh0}, func(x labkit.J) bool { return x.G("bpduHandling").S() == bh0 }) {
			restored = false
		}
	}

	// ---- 3. LLDP Properties
	ports := func() labkit.J { return k.Post("/api/ports/status", nil).J("lldp") }
	l0 := ports()
	lview := func(l labkit.J) string {
		return labkit.JSON(labkit.M{"i": l.G("txInterval").V, "n": l.G("notifyInterval").V, "h": l.G("holdMultiplier").V, "r": l.G("reinitDelay").V,
			"d": l.G("txDelay").V, "f": l.G("frames").V, "c": l.G("chassisId").V, "m": l.G("medFastStart").V})
	}
	k.Say("  LLDP: on " + l0.G("enabled").S() + ", " + lview(l0))
	if k.Check("read the LLDP properties", !l0.G("txInterval").Nil(), lview(l0)) {
		lstep := func(label string, body labkit.M) bool {
			r := k.Post("/api/ports/lldp", body)
			l := ports()
			ok := r.HTTPOK
			for key, v := range body {
				ok = ok && l.G(key).Eq(v)
			}
			det := r.Error()
			if det == "" {
				det = lview(l)
			}
			return k.Check(label, ok, det)
		}
		lstep("TLV Advertise Interval 40 and Transmit Delay 10 in one PDU", labkit.M{"txInterval": 40, "txDelay": 10})
		lstep("Hold Multiplier 5", labkit.M{"holdMultiplier": 5})
		lstep("Reinitializing Delay 3", labkit.M{"reinitDelay": 3})
		lstep("Topology Change SNMP Notification Interval 10", labkit.M{"notifyInterval": 10})
		lstep("Fast Start Repeat Count 4", labkit.M{"medFastStart": 4})
		other := map[string]string{"mac": "hostName", "hostName": "mac"}[l0.G("chassisId").S()]
		if other != "" {
			lstep("Chassis ID Advertisement "+other, labkit.M{"chassisId": other})
		}
		fo := map[string]string{"filtering": "flooding", "flooding": "filtering"}[l0.G("frames").S()]
		if fo != "" {
			lstep("LLDP Frames Handling "+fo, labkit.M{"frames": fo})
		}
		{
			r := k.Post("/api/ports/lldp", labkit.M{"txDelay": 11})
			k.Check("Transmit Delay 11 with interval 40 refused by the app's own check", !r.HTTPOK && r.Status == 400, r.Error())
		}
		back := labkit.M{}
		for _, key := range []string{"txInterval", "notifyInterval", "holdMultiplier", "reinitDelay", "txDelay", "frames", "chassisId", "medFastStart"} {
			if !l0.G(key).Nil() {
				back[key] = l0.G(key).V
			}
		}
		if !lstep("LLDP properties back to "+lview(l0), back) {
			restored = false
		}
	}

	// ---- 4. Port Settings link fields, through the page's own write code
	w, err := k.LoadPageWrites("switch", "")
	if err != nil {
		k.Check("load the page's write code", false, err.Error())
		return k.Finish("NOT RESTORED", false, "")
	}
	defer w.Close()
	s := w.Obj(labkit.M{"target": k.TargetJSON(), "host": k.Host})
	oids := w.Get("LINK_OIDS")
	oid := func(key string) string { return oids.G(key).S() + "." + itoa(ifx) }
	num := func(key string) int {
		v, _ := k.Num(oid(key))
		return int(v)
	}
	hexOf := func(key string) string { return k.Hex(oid(key)) }
	caps := k.Hex(vendor + ".43.1.1.46." + itoa(ifx))
	was := labkit.M{"linkTrap": num("linkTrap"), "msPref": num("msPref"), "backPressure": num("backPressure"), "advertise": hexOf("advertise")}
	k.Say("  port " + itoa(ifx) + ": " + labkit.JSON(was) + ", capabilities " + caps + ", advertising now " + hexOf("advertiseOper") +
		", back pressure running " + itoa(int(func() int64 { v, _ := k.Num(vendor + ".43.1.1.19." + itoa(ifx)); return v }())))
	apply := func(label string, want labkit.M, test func() (bool, string)) bool {
		now := labkit.M{"linkTrap": num("linkTrap"), "msPref": num("msPref"), "backPressure": num("backPressure"), "advertise": hexOf("advertise")}
		v, err := w.Call("linkSettingsSteps", ifx, now, want)
		if err != nil {
			return k.Check(label, false, err.Error())
		}
		var why []string
		for _, st := range (labkit.J{V: v}).L() {
			if e := set(w, s, st.L()[1].V); e != "" {
				why = append(why, st.L()[0].S()+": "+e)
			}
		}
		ok, det := test()
		if len(why) > 0 {
			det = strings.Join(why, "; ") + " / " + det
		}
		return k.Check(label, len(why) == 0 && ok, det)
	}
	intIs := func(key string, want int) func() (bool, string) {
		return func() (bool, string) { n := num(key); return n == want, key + " reads " + itoa(n) }
	}
	other := func(v int) int { return 3 - v }
	for _, f := range []struct{ key, name string }{{"linkTrap", "Link Status SNMP Traps"}, {"msPref", "Preference Mode"}} {
		v0 := was[f.key].(int)
		apply(f.name+" "+itoa(other(v0)), labkit.M{f.key: other(v0)}, intIs(f.key, other(v0)))
		if !apply(f.name+" back to "+itoa(v0), labkit.M{f.key: v0}, intIs(f.key, v0)) {
			restored = false
		}
	}
	// Back Pressure: the switch refuses it while Energy Efficient Ethernet
	// is on on the port ("EEE Enable prevents executing BackPressure
	// Enable", 14 Dec 2026). With EEE on, that refusal is checked, then EEE
	// is turned off for the change and turned on again after.
	{
		bp0 := was["backPressure"].(int)
		eeeOn := false
		if e, ok := k.Post("/api/ports/status", nil).J("eee", "ports").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == ifx }); ok {
			eeeOn = e.G("admin").IsTrue()
		}
		k.Say("  port " + itoa(ifx) + " EEE on: " + onOff(eeeOn))
		if eeeOn && bp0 == 2 {
			v, _ := w.Call("linkSettingsSteps", ifx, was, labkit.M{"backPressure": 1})
			e := set(w, s, (labkit.J{V: v}).L()[0].L()[1].V)
			k.Check("Back Pressure refused while EEE is on", strings.Contains(e, "EEE") && num("backPressure") == 2, e)
			r := k.Post("/api/ports/discovery", labkit.M{"ifIndex": ifx, "eee": false})
			k.Check("EEE off on the port", r.HTTPOK, r.Error())
		}
		apply("Back Pressure "+itoa(other(bp0)), labkit.M{"backPressure": other(bp0)}, intIs("backPressure", other(bp0)))
		k.Say("  back pressure running " + itoa(int(func() int64 { v, _ := k.Num(vendor + ".43.1.1.19." + itoa(ifx)); return v }())))
		if !apply("Back Pressure back to "+itoa(bp0), labkit.M{"backPressure": bp0}, intIs("backPressure", bp0)) {
			restored = false
		}
		if eeeOn && bp0 == 2 {
			r := k.Post("/api/ports/discovery", labkit.M{"ifIndex": ifx, "eee": true})
			e, _ := k.Post("/api/ports/status", nil).J("eee", "ports").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == ifx })
			put("EEE back on on the port", r.HTTPOK && e.G("admin").IsTrue(), r.Error())
		}
	}
	adv0 := was["advertise"].(string)
	advIs := func(want string) func() (bool, string) {
		return func() (bool, string) {
			h := hexOf("advertise")
			words, _ := w.Call("advertiseWords", h)
			return h == want, "reads " + h + " (" + labkit.Str(words) + "), advertising now " + hexOf("advertiseOper")
		}
	}
	two, err := w.Call("(function (c) { return advertiseHex(false, new Set([5, 7]), c); })", caps)
	if err == nil {
		apply("Auto Advertisement 100 Full and 1000 Full", labkit.M{"advertise": labkit.Str(two)}, advIs(labkit.Str(two)))
		labkit.Wait(3 * time.Second)
		max, _ := w.Call("advertiseHex", true, nil, caps)
		apply("Auto Advertisement Max Capability", labkit.M{"advertise": labkit.Str(max)}, advIs(labkit.Str(max)))
		// The default bit alone: does the switch take it as Max Capability?
		apply("probe: the default bit alone (800000)", labkit.M{"advertise": "800000"}, func() (bool, string) {
			h := hexOf("advertise")
			return true, "reads " + h
		})
		labkit.Wait(3 * time.Second)
	} else {
		k.Check("work out the advertisement", false, err.Error())
	}
	if !apply("Auto Advertisement back to "+adv0, labkit.M{"advertise": adv0}, advIs(adv0)) {
		restored = false
	}
	end := labkit.M{"linkTrap": num("linkTrap"), "msPref": num("msPref"), "backPressure": num("backPressure"), "advertise": hexOf("advertise")}
	put("port "+itoa(ifx)+" is as it was", labkit.JSON(end) == labkit.JSON(was), labkit.JSON(end)+" vs "+labkit.JSON(was))
	put("spanning tree is as it was", view(stp()) == view(s0), view(stp())+" vs "+view(s0))
	put("LLDP is as it was", lview(ports()) == lview(l0), lview(ports())+" vs "+lview(l0))
	k.Say("  running config after: " + unsaved())
	closing := "RESTORED OK"
	if !restored {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, true, "")
}
