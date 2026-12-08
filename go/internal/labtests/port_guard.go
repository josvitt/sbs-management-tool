package labtests

import (
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The port defaults on gi1/0/4: protected, UDLD and Green Ethernet on the
// port, and UDLD and Green Ethernet switch-wide, each set and put back
// through the app's routes. Nothing is saved to startup and nothing restarts.
func init() {
	register(Test{Name: "port-guard", Run: runPortGuard})
}

func runPortGuard(k *labkit.Kit, a Args) int {
	const p = 4
	ps := itoa(p)
	udld, green := vendor+".218", vendor+".134"
	spec := labkit.Spec{Objects: []string{udld + ".3.0", udld + ".4.0", green + ".1.0", green + ".2.0",
		vendor + ".132.1.1.1." + ps, udld + ".1.1.2." + ps,
		green + ".8.1.2." + ps + ".1", green + ".8.1.2." + ps + ".2", vendor + ".149.2.1.1." + ps}}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	byIf := func(l labkit.J) labkit.J {
		x, _ := l.Find(func(r labkit.J) bool { return r.G("ifIndex").I() == p })
		return x
	}

	// ---- 1. read
	r0 := k.Post("/api/ports/status", nil)
	if !k.Check("read the port defaults", r0.HTTPOK && r0.J("udld").B() && r0.J("green").B() && r0.J("protected").IsArr(), r0.Error()) {
		return k.Finish("", true, "")
	}
	prot0, udld0, green0 := byIf(r0.J("protected")), byIf(r0.J("udld", "ports")), byIf(r0.J("green", "ports"))
	on := 0
	for _, x := range r0.J("protected").L() {
		if x.G("on").B() {
			on++
		}
	}
	g := r0.J("green")
	k.Say("  protected " + itoa(on) + " of " + itoa(r0.J("protected").Len()) + "; UDLD " + r0.J("udld", "mode").S() + ", every " + r0.J("udld", "messageTimeSec").S() + " s; " +
		"Green Ethernet energy detect " + g.G("energyDetect").S() + ", short reach " + g.G("shortReach").S() + ", " + g.G("powerNowMw").S() + " of " + g.G("powerWithoutMw").S() + " mW")
	k.Say("  gi1/0/" + ps + ": " + labkit.JSON(labkit.M{"prot0": prot0.V, "udld0": udld0.V, "green0": green0.V}))
	k.Check("gi1/0/"+ps+" has a row in each", !prot0.Nil() && !udld0.Nil() && green0.G("energyDetect").B() && green0.G("shortReach").B())

	// ---- 2. protected
	k.Section("gi1/0/"+ps+" protected", func() error {
		was := prot0.G("on").B()
		x := k.Post("/api/ports/protected", labkit.M{"ifIndex": p, "on": !was})
		k.Check("protected set to "+boolStr(!was), x.HTTPOK && x.J("protected").Eq(!was), detail(x))
		y := k.Post("/api/ports/protected", labkit.M{"ifIndex": p, "on": was})
		k.Check("protected put back to "+boolStr(was), y.HTTPOK && y.J("protected").Eq(was), detail(y))
		return nil
	})

	// ---- 3. UDLD on the port
	k.Section("gi1/0/"+ps+" UDLD", func() error {
		for _, mode := range []string{"normal", "aggressive"} {
			x := k.Post("/api/ports/udld/port", labkit.M{"ifIndex": p, "mode": mode})
			k.Check("port UDLD set to "+mode, x.HTTPOK && x.J("udld").S() == mode, detail(x))
		}
		st := k.Post("/api/ports/status", nil)
		row := byIf(st.J("udld", "ports"))
		k.Say("  read back: " + row.String())
		k.Check("the status read shows aggressive", row.G("admin").S() == "aggressive")
		was := udld0.G("admin").S()
		y := k.Post("/api/ports/udld/port", labkit.M{"ifIndex": p, "mode": was})
		k.Check("port UDLD put back to "+was, y.HTTPOK && y.J("udld").S() == was, detail(y))
		return nil
	})

	// ---- 4. Green Ethernet on the port. The switch refuses short reach on
	// a port with EEE on ("EEE Enable prevents executing Green Short Reach
	// Enable", 6 Dec 2026), so EEE is off on the port for sections 4 and 5b
	// and put back after them.
	eee0 := byIf(r0.J("eee", "ports"))
	eeeOn := eee0.G("admin").B()
	if eeeOn {
		e := k.Post("/api/ports/discovery", labkit.M{"ifIndex": p, "eee": false})
		k.Check("EEE off on gi1/0/"+ps+" for short reach", e.HTTPOK && e.J("eee").IsFalse(), detail(e))
	}
	k.Section("gi1/0/"+ps+" Green Ethernet", func() error {
		for _, kind := range []string{"energyDetect", "shortReach"} {
			was := green0.G(kind, "admin").B()
			x := k.Post("/api/ports/green/port", labkit.M{"ifIndex": p, "kind": kind, "on": !was})
			k.Check(kind+" set to "+boolStr(!was), x.HTTPOK && x.J("on").Eq(!was), detail(x))
			y := k.Post("/api/ports/green/port", labkit.M{"ifIndex": p, "kind": kind, "on": was})
			k.Check(kind+" put back to "+boolStr(was), y.HTTPOK && y.J("on").Eq(was), detail(y))
		}
		return nil
	})

	// ---- 5. switch-wide
	k.Section("switch-wide UDLD and Green Ethernet", func() error {
		x := k.Post("/api/ports/udld", labkit.M{"mode": "normal", "messageTimeSec": 30})
		k.Check("UDLD normal, every 30 s", x.HTTPOK && x.J("mode").S() == "normal" && x.J("messageTimeSec").Eq(30), detail(x))
		mode, sec := r0.J("udld", "mode"), r0.J("udld", "messageTimeSec")
		y := k.Post("/api/ports/udld", labkit.M{"mode": mode.V, "messageTimeSec": sec.V})
		k.Check("UDLD put back to "+mode.S()+", every "+sec.S()+" s", y.HTTPOK && y.J("mode").Eq(mode.V) && y.J("messageTimeSec").Eq(sec.V), detail(y))
		ed, sr := g.G("energyDetect").B(), g.G("shortReach").B()
		want := labkit.M{"energyDetect": !ed, "shortReach": !sr}
		c := k.Post("/api/ports/green", want)
		k.Check("Green Ethernet set to "+labkit.JSON(want), c.HTTPOK && c.J("energyDetect").Eq(!ed) && c.J("shortReach").Eq(!sr), detail(c))
		d := k.Post("/api/ports/green", labkit.M{"energyDetect": ed, "shortReach": sr})
		k.Check("Green Ethernet put back", d.HTTPOK && d.J("energyDetect").Eq(ed) && d.J("shortReach").Eq(sr), detail(d))
		return nil
	})

	// ---- 5b. On 2 Dec 2026 the switch answered GeneralError to short reach
	// on gi1/0/4 while short reach was off switch-wide (and the port admin
	// down). Try it once more with it on switch-wide, to tell the two apart.
	k.Section("gi1/0/"+ps+" short reach with short reach on switch-wide", func() error {
		x := k.Post("/api/ports/green", labkit.M{"shortReach": true})
		k.Check("short reach on switch-wide", x.HTTPOK && x.J("shortReach").IsTrue(), detail(x))
		was := green0.G("shortReach", "admin").B()
		y := k.Post("/api/ports/green/port", labkit.M{"ifIndex": p, "kind": "shortReach", "on": !was})
		if y.HTTPOK {
			k.Say("  port short reach to " + boolStr(!was) + ": taken")
			k.Post("/api/ports/green/port", labkit.M{"ifIndex": p, "kind": "shortReach", "on": was})
		} else {
			k.Say("  port short reach to " + boolStr(!was) + ": refused: " + y.Error())
		}
		sr := g.G("shortReach").B()
		c := k.Post("/api/ports/green", labkit.M{"shortReach": sr})
		k.Check("short reach put back switch-wide", c.HTTPOK && c.J("shortReach").Eq(sr), detail(c))
		return nil
	})
	if eeeOn {
		e := k.Post("/api/ports/discovery", labkit.M{"ifIndex": p, "eee": true})
		k.Check("EEE put back on gi1/0/"+ps, e.HTTPOK && e.J("eee").IsTrue(), detail(e))
	}

	// ---- 6. refusal
	bad := k.Post("/api/ports/udld", labkit.M{"mode": "loud"})
	k.Check("an unknown UDLD mode is refused with 400", bad.Status == 400, bad.Error())

	return finishRestored(k, k.PutBackChanged(before, spec))
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
