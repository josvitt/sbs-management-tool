package labtests

import (
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The Port Management and Security settings the field-by-field GUI check
// found missing, each changed through the app's own route, read back and put
// back. Nothing is saved to startup. The port (default 4) should have
// nothing plugged in.
//
//  1. Port Security: Action on Violation, Trap and Trap Frequency.
//  2. Storm Control: broadcast by percentage with a trap, then back.
//  3. LACP: the system priority, and the port's LACP priority and timeout.
//     The lab switch's port channels are static, so no channel renegotiates.
//  4. Green Ethernet Properties: Port LEDs off and on. With --reset-energy it
//     also resets the energy saving counter (a meter, not a setting).
//  5. PoE Properties: Traps.
//  6. RSTP Interface Settings: Point to Point Administrative Status.
func init() {
	register(Test{Name: "port-gaps", Usage: "[port ifIndex] [--reset-energy]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runPortGaps})
}

func runPortGaps(k *labkit.Kit, a Args) int {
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
	ports := func() labkit.Reply { return k.Post("/api/ports/status", nil) }
	row := func(d labkit.Reply, path []string, key string) labkit.J {
		x, _ := d.J(path...).Find(func(r labkit.J) bool { return r.G(key).I() == ifx })
		return x
	}
	detail := func(r labkit.Reply, x labkit.J) string {
		if e := r.Error(); e != "" {
			return e
		}
		return x.String()
	}
	d0 := ports()
	if !k.Check("read the port features", d0.HTTPOK && d0.J("ports").IsArr(), d0.Error()) {
		return k.Finish("", false, "")
	}

	// ---- 1. Port Security
	sec0 := row(d0, []string{"security"}, "ifIndex")
	if k.Check("port "+itoa(ifx)+" has port security", !sec0.Nil(), "") {
		k.Say("  security: " + sec0.String())
		secNow := func() labkit.J { return row(ports(), []string{"security"}, "ifIndex") }
		was := labkit.M{"action": sec0.G("action").V, "trap": sec0.G("trap").V, "trapFreqSec": sec0.G("trapFreqSec").V}
		r := k.Post("/api/ports/security", labkit.M{"ifIndex": ifx, "action": "forward", "trap": true, "trapFreqSec": 30})
		x := secNow()
		k.Check("Action on violation Forward, Trap on, Trap frequency 30 s", r.HTTPOK && x.G("action").S() == "forward" && x.G("trap").IsTrue() && x.G("trapFreqSec").Eq(30), detail(r, x))
		r = k.Post("/api/ports/security", labkit.M{"ifIndex": ifx, "action": "shutdown"})
		x = secNow()
		k.Check("Action on violation Shutdown", r.HTTPOK && x.G("action").S() == "shutdown", detail(r, x))
		body := labkit.M{"ifIndex": ifx}
		for key, v := range was {
			if v != nil {
				body[key] = v
			}
		}
		r = k.Post("/api/ports/security", body)
		x = secNow()
		put("port security put back", r.HTTPOK && x.G("action").Eq(was["action"]) && x.G("trap").Eq(was["trap"]) && x.G("trapFreqSec").Eq(was["trapFreqSec"]), detail(r, x))
	}

	// ---- 2. Storm Control
	st0 := row(d0, []string{"storm"}, "ifIndex")
	if k.Check("port "+itoa(ifx)+" has storm control", !st0.Nil(), "") {
		b0 := st0.G("traffic").G("broadcast")
		k.Say("  broadcast storm control: " + b0.String())
		bNow := func() labkit.J { return row(ports(), []string{"storm"}, "ifIndex").G("traffic").G("broadcast") }
		r := k.Post("/api/ports/storm", labkit.M{"ifIndex": ifx, "traffic": "broadcast", "unit": "percent", "rate": 10, "action": "trap"})
		x := bNow()
		k.Check("broadcast storm control 10 %, trap", r.HTTPOK && x.G("unit").S() == "percent" && x.G("rate").Eq(10) && x.G("action").S() == "trap", detail(r, x))
		r = k.Post("/api/ports/storm", labkit.M{"ifIndex": ifx, "traffic": "broadcast", "action": "trapAndShutdown"})
		x = bNow()
		k.Check("broadcast storm control trap and shut down", r.HTTPOK && x.G("action").S() == "trapAndShutdown", detail(r, x))
		r = k.Post("/api/ports/storm", labkit.M{"ifIndex": ifx, "traffic": "broadcast", "unit": b0.G("unit").V, "rate": b0.G("rate").V, "action": b0.G("action").V})
		x = bNow()
		put("broadcast storm control put back", r.HTTPOK && x.String() == b0.String(), detail(r, x)+" vs "+b0.String())
	}

	// ---- 3. LACP
	lc0 := d0.J("lacp")
	k.Say("  LACP: system priority " + lc0.G("systemPriority").S())
	if !lc0.G("systemPriority").Nil() {
		sp := lc0.G("systemPriority").I()
		r := k.Post("/api/ports/lacp", labkit.M{"systemPriority": sp + 1})
		k.Check("LACP system priority "+itoa(sp+1), r.HTTPOK && ports().J("lacp", "systemPriority").Eq(sp+1), r.Error())
		r = k.Post("/api/ports/lacp", labkit.M{"systemPriority": sp})
		put("LACP system priority back to "+itoa(sp), r.HTTPOK && ports().J("lacp", "systemPriority").Eq(sp), r.Error())
	}
	lp0 := row(d0, []string{"lacp", "ports"}, "ifIndex")
	if k.Check("port "+itoa(ifx)+" has LACP settings", !lp0.Nil(), "") {
		k.Say("  LACP port: " + lp0.String())
		lpNow := func() labkit.J { return row(ports(), []string{"lacp", "ports"}, "ifIndex") }
		pr, to := lp0.G("priority").I(), lp0.G("timeout").S()
		other := map[string]string{"long": "short", "short": "long"}[to]
		r := k.Post("/api/ports/lacp", labkit.M{"ifIndex": ifx, "priority": pr + 100})
		x := lpNow()
		k.Check("LACP port priority "+itoa(pr+100), r.HTTPOK && x.G("priority").Eq(pr+100), detail(r, x))
		if other != "" {
			r = k.Post("/api/ports/lacp", labkit.M{"ifIndex": ifx, "timeout": other})
			x = lpNow()
			k.Check("LACP timeout "+other, r.HTTPOK && x.G("timeout").S() == other, detail(r, x))
		}
		body := labkit.M{"ifIndex": ifx, "priority": pr}
		if other != "" {
			body["timeout"] = to
		}
		r = k.Post("/api/ports/lacp", body)
		x = lpNow()
		put("LACP port settings put back", r.HTTPOK && x.String() == lp0.String(), detail(r, x)+" vs "+lp0.String())
	}

	// ---- 4. Green Ethernet Properties
	g0 := d0.J("green")
	if k.Check("the switch reports Port LEDs", !g0.G("portLeds").Nil(), g0.String()) {
		was := g0.G("portLeds").B()
		r := k.Post("/api/ports/green", labkit.M{"portLeds": !was})
		k.Check("Port LEDs "+onOff(!was), r.HTTPOK && ports().J("green", "portLeds").Eq(!was), r.Error())
		r = k.Post("/api/ports/green", labkit.M{"portLeds": was})
		put("Port LEDs back "+onOff(was), r.HTTPOK && ports().J("green", "portLeds").Eq(was), r.Error())
	}
	if a.Flag("reset-energy") {
		r := k.Post("/api/ports/green", labkit.M{"resetSaved": true})
		after := ports().J("green", "savedWh")
		k.Check("reset the energy saving counter (was "+g0.G("savedWh").S()+" Wh)", r.HTTPOK && after.I() <= g0.G("savedWh").I(), r.Error()+" now "+after.S())
	}

	// ---- 5. PoE Properties: Traps
	pp := k.Post("/api/phonepower/status", nil)
	if g, found := pp.J("poe").Find(func(r labkit.J) bool { return true }); k.Check("the switch reports a PoE unit", found, pp.Error()) {
		k.Say("  PoE unit: " + g.String())
		grp := g.G("group").I()
		trapNow := func() labkit.J {
			x, _ := k.Post("/api/phonepower/status", nil).J("poe").Find(func(r labkit.J) bool { return r.G("group").I() == grp })
			return x.G("traps")
		}
		if k.Check("the switch reports PoE traps", !g.G("traps").Nil(), "") {
			was := g.G("traps").B()
			r := k.Post("/api/phonepower/poe", labkit.M{"group": grp, "traps": !was})
			k.Check("PoE traps "+onOff(!was), r.HTTPOK && trapNow().Eq(!was), r.Error())
			r = k.Post("/api/phonepower/poe", labkit.M{"group": grp, "traps": was})
			put("PoE traps back "+onOff(was), r.HTTPOK && trapNow().Eq(was), r.Error())
		}
	}

	// ---- 6. RSTP point to point
	s0 := k.Post("/api/stp/status", nil)
	if p0, found := s0.J("ports").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == ifx }); k.Check("port "+itoa(ifx)+" has spanning tree settings", found, s0.Error()) {
		bp, was := p0.G("port").I(), p0.G("p2p").S()
		p2pNow := func() string {
			x, _ := k.Post("/api/stp/status", nil).J("ports").Find(func(y labkit.J) bool { return y.G("port").I() == bp })
			return x.G("p2p").S()
		}
		other := map[string]string{"auto": "off", "off": "on", "on": "auto"}[was]
		if other != "" {
			r := k.Post("/api/stp/port", labkit.M{"port": bp, "p2p": other})
			k.Check("point to point "+other, r.HTTPOK && p2pNow() == other, r.Error())
			r = k.Post("/api/stp/port", labkit.M{"port": bp, "p2p": was})
			put("point to point back to "+was, r.HTTPOK && p2pNow() == was, r.Error())
		}
	}

	k.Say("  running config after: " + unsaved())
	closing := "RESTORED OK"
	if !restored {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, true, "")
}
