package labtests

import (
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The spanning tree settings. Every change is put back, and nothing is
// saved to startup. The port (default 4) should have nothing plugged in:
// its spanning tree is turned off and on again.
//
//  1. Read everything.
//  2. The port: priority, cost, PortFast, automatic PortFast, BPDU guard
//     and spanning tree off and on, each changed and put back.
//  3. The bridge priority for the switch, raised to 61440 (so the switch is
//     less likely to become root, never more) and put back.
//     3b. Under PVST, in VLAN N (default 10, never 1): the VLAN's own bridge
//     priority made, changed and cleared; the port's own cost and priority
//     in that VLAN made, each changed in place, and cleared, after which
//     the port's priority running in that VLAN must read 128 again.
//     Whatever the VLAN and port had of their own before is put back.
//     --vlan-only runs just this part.
//  4. With --mode only: the mode changed to RSTP (or MSTP when it is RSTP)
//     and put back. Every switch on the network rebuilds its tree twice,
//     which stops traffic for a few seconds each time.
func init() {
	register(Test{Name: "stp", Usage: "[port ifIndex] [--mode] [--vlan=N] [--vlan-only]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runStp})
}

func runStp(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	tryMode, vlanOnly := a.Flag("mode"), a.Flag("vlan-only")
	testVlan := 10
	if v, ok := a.Flags["vlan"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 2 || n > 4094 {
			k.Say("--vlan must be 2 to 4094.")
			return 2
		}
		testVlan = n
	}
	portView := func(x labkit.J) string {
		if x.Nil() {
			return "null"
		}
		return labkit.JSON(labkit.M{"on": x.G("enabled").V, "pri": x.G("priority").V, "cost": x.G("adminCost").V, "edge": x.G("edge").V,
			"auto": x.G("autoEdge").V, "guard": x.G("bpduGuard").V})
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	status := func() labkit.Reply { return k.Post("/api/stp/status", nil) }

	// ---- 1. read
	d0 := status()
	if !k.Check("read the spanning tree settings", d0.HTTPOK && d0.J("ports").IsArr(), d0.Error()) {
		return k.Finish("", true, "")
	}
	p0, found := d0.J("ports").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == ifx })
	var bps []string
	for _, x := range d0.J("ports").L() {
		bps = append(bps, x.G("port").S()+"="+x.G("ifIndex").S())
	}
	if !k.Check("port "+itoa(ifx)+" has spanning tree settings", found, "bridge ports: "+strings.Join(bps, ",")) {
		return k.Finish("", true, "")
	}
	bp := p0.G("port").I()
	k.Say("  on " + d0.J("enabled").S() + ", mode " + d0.J("mode").S() + ", priority " + d0.J("priority").S() + ", type " + d0.J("type").S() + ", supported " + d0.J("supportedType").S())
	k.Say("  port " + itoa(ifx) + " (bridge port " + itoa(bp) + "): " + portView(p0) + ", role " + p0.G("role").S() + ", cost in use " + p0.G("cost").S())
	var vr, ir []string
	for _, v := range d0.J("vlans").L() {
		vr = append(vr, v.G("vlan").S()+"@"+v.G("priority").S()+"/"+v.G("rowStatus").S()+" ("+itoa(v.G("ports").Len())+" port rows)")
	}
	for _, i := range d0.J("instances").L() {
		ir = append(ir, i.G("instance").S()+"@"+i.G("priority").S()+" ("+itoa(i.G("ports").Len())+" port rows)")
	}
	k.Say("  VLAN rows: " + strings.Join(vr, ", "))
	k.Say("  instances: " + strings.Join(ir, ", "))
	if role := p0.G("role").S(); role != "" && role != "disabled" {
		k.Say("  NOTE: port " + itoa(ifx) + " is " + role + "; a port with nothing plugged in is better.")
	}
	portOf := func(d labkit.Reply) labkit.J {
		x, _ := d.J("ports").Find(func(y labkit.J) bool { return y.G("port").I() == bp })
		return x
	}
	portStep := func(label string, body labkit.M, test func(labkit.J) bool) bool {
		body["port"] = bp
		r := k.Post("/api/stp/port", body)
		x := portOf(status())
		d := r.Error()
		if d == "" {
			d = portView(x)
		}
		return k.Check(label, r.HTTPOK && !x.Nil() && test(x), d)
	}

	// ---- 2. the port
	if !vlanOnly {
		pri0 := p0.G("priority").I()
		pri := 64
		if pri0 == 64 {
			pri = 96
		}
		portStep("port priority "+itoa(pri), labkit.M{"priority": pri}, func(x labkit.J) bool { return x.G("priority").I() == pri })
		portStep("port priority back to "+itoa(pri0), labkit.M{"priority": pri0}, func(x labkit.J) bool { return x.G("priority").I() == pri0 })
		cost0 := p0.G("adminCost").I()
		portStep("port cost 100000", labkit.M{"cost": 100000}, func(x labkit.J) bool { return x.G("adminCost").Eq(100000) || x.G("cost").Eq(100000) })
		c0 := "automatic"
		if cost0 != 0 {
			c0 = itoa(cost0)
		}
		portStep("port cost back to "+c0, labkit.M{"cost": cost0}, func(x labkit.J) bool { return x.G("adminCost").I() == cost0 })
		flip := func(name, key string, was bool) {
			portStep(name+" "+onOff(!was), labkit.M{key: !was}, func(x labkit.J) bool { return x.G(key).Eq(!was) })
			portStep(name+" back "+onOff(was), labkit.M{key: was}, func(x labkit.J) bool { return x.G(key).Eq(was) })
		}
		flip("PortFast", "edge", p0.G("edge").B())
		if !p0.G("autoEdge").Nil() {
			flip("automatic PortFast", "autoEdge", p0.G("autoEdge").B())
		} else {
			k.Say("SKIP automatic PortFast: not reported")
		}
		flip("BPDU guard", "bpduGuard", p0.G("bpduGuard").B())
		if !p0.G("enabled").IsFalse() {
			portStep("spanning tree off on the port", labkit.M{"enabled": false}, func(x labkit.J) bool { return x.G("enabled").IsFalse() })
			portStep("spanning tree on again on the port", labkit.M{"enabled": true}, func(x labkit.J) bool { return x.G("enabled").IsTrue() })
		}
	}

	// ---- 3. the switch's bridge priority
	if !vlanOnly {
		r := k.Post("/api/stp/priority", labkit.M{"priority": 61440})
		d := status()
		k.Check("bridge priority 61440", r.HTTPOK && d.J("priority").Eq(61440), orReads(r, d.J("priority")))
		r = k.Post("/api/stp/priority", labkit.M{"priority": d0.J("priority").V})
		d = status()
		k.Check("bridge priority back to "+d0.J("priority").S(), r.HTTPOK && d.J("priority").Eq(d0.J("priority").V), orReads(r, d.J("priority")))
	}

	// ---- 3b. per VLAN (PVST)
	if m := d0.J("mode").S(); m == "pvst" || m == "rapid-pvst" {
		n := testVlan
		operPri := func() string {
			if v, ok := k.Num(vendor + ".57.9.4.1.5." + itoa(n) + "." + itoa(bp)); ok {
				return strconv.FormatInt(v, 10)
			}
			return "null"
		}
		vRow := func(d labkit.Reply) labkit.J {
			x, _ := d.J("vlans").Find(func(v labkit.J) bool { return v.G("vlan").I() == n })
			return x
		}
		vPri := func(d labkit.Reply) labkit.J { return vRow(d).G("priority") }
		pRow := func(d labkit.Reply) labkit.J {
			x, _ := vRow(d).G("ports").Find(func(q labkit.J) bool { return q.G("port").I() == bp })
			return x
		}
		v0, pr0 := vPri(d0), pRow(d0)
		k.Say("  VLAN " + itoa(n) + ": own priority " + v0.String() + "; port " + itoa(ifx) + " in VLAN " + itoa(n) + ": " + pr0.String() + ", priority running " + operPri())
		vStep := func(label string, priority any) {
			r := k.Post("/api/stp/vlan-priority", labkit.M{"vlan": n, "priority": priority})
			d := status()
			k.Check(label, r.HTTPOK && labkit.JSON(vPri(d).V) == labkit.JSON(priority), orReads(r, vPri(d)))
		}
		x1, x2 := 40960, 36864
		if v0.Eq(40960) {
			x1 = 45056
		}
		if v0.Eq(36864) {
			x2 = 49152
		}
		vs := "VLAN " + itoa(n)
		vStep(vs+" priority "+itoa(x1), x1)
		vStep(vs+" priority changed to "+itoa(x2), x2)
		back := "back to the switch's"
		if !v0.Nil() {
			back = "back to " + v0.S()
		}
		vStep(vs+" priority "+back, v0.V)
		pStep := func(label string, body labkit.M, test func(labkit.J) bool) {
			body["vlan"], body["port"] = n, bp
			r := k.Post("/api/stp/vlan-port", body)
			x := pRow(status())
			d := r.Error()
			if d == "" {
				d = x.String()
			}
			k.Check(label, r.HTTPOK && test(x), d)
		}
		pin := "port " + itoa(ifx) + " in " + vs + ": "
		gone := func(x labkit.J) bool { return x.Nil() }
		if !pr0.Nil() {
			pStep(pin+"clear what it had", labkit.M{"clear": true}, gone)
		}
		pStep(pin+"cost 8, priority 64", labkit.M{"cost": 8, "priority": 64}, func(x labkit.J) bool { return x.G("cost").Eq(8) && x.G("priority").Eq(64) })
		pStep(pin+"cost 12 in place", labkit.M{"cost": 12}, func(x labkit.J) bool { return x.G("cost").Eq(12) && x.G("priority").Eq(64) })
		pStep(pin+"priority 32 in place", labkit.M{"priority": 32}, func(x labkit.J) bool { return x.G("cost").Eq(12) && x.G("priority").Eq(32) })
		pStep(pin+"cleared", labkit.M{"clear": true}, gone)
		op := operPri()
		k.Check("port "+itoa(ifx)+" priority running in "+vs+" is 128 again", op == "128", "reads "+op)
		if !pr0.Nil() {
			pStep(pin+"put back", labkit.M{"cost": pr0.G("cost").V, "priority": pr0.G("priority").V}, func(x labkit.J) bool {
				return x.G("cost").Eq(pr0.G("cost").V) && x.G("priority").Eq(pr0.G("priority").V)
			})
		}
	} else {
		k.Say("SKIP per VLAN: the switch runs " + m + ", not PVST")
	}

	// ---- 4. the mode (only with --mode)
	if tryMode && !vlanOnly {
		m0 := d0.J("mode").S()
		other := "rstp"
		if m0 == "rstp" {
			other = "mstp"
		}
		r := k.Post("/api/stp/mode", labkit.M{"mode": other})
		labkit.Wait(5 * time.Second)
		d := status()
		k.Check("mode "+other, r.HTTPOK && d.J("mode").S() == other, orReads(r, d.J("mode")))
		r = k.Post("/api/stp/mode", labkit.M{"mode": m0})
		labkit.Wait(5 * time.Second)
		d = status()
		k.Check("mode back to "+m0, r.HTTPOK && d.J("mode").S() == m0, orReads(r, d.J("mode")))
	} else {
		k.Say("SKIP the mode: run with --mode to try it")
	}

	// ---- the end state
	d := status()
	p := portOf(d)
	k.Check("port "+itoa(ifx)+" is as it was", portView(p) == portView(p0), portView(p)+" vs "+portView(p0))
	k.Check("the switch is as it was", d.J("priority").Eq(d0.J("priority").V) && d.J("mode").Eq(d0.J("mode").V) && d.J("enabled").Eq(d0.J("enabled").V),
		"priority "+d.J("priority").S()+", mode "+d.J("mode").S()+", on "+d.J("enabled").S())
	vl := func(x labkit.Reply) string {
		var out []any
		for _, v := range x.J("vlans").L() {
			var ps []any
			for _, q := range v.G("ports").L() {
				ps = append(ps, []any{q.G("port").V, q.G("cost").V, q.G("priority").V})
			}
			out = append(out, []any{v.G("vlan").V, v.G("priority").V, ps})
		}
		return labkit.JSON(out)
	}
	k.Check("the per-VLAN settings are as they were", vl(d) == vl(d0), vl(d)+" vs "+vl(d0))
	return k.Finish("", true, "")
}

// orReads is a reply's error, or "reads <value>".
func orReads(r labkit.Reply, v labkit.J) string {
	if e := r.Error(); e != "" {
		return e
	}
	return "reads " + v.S()
}
