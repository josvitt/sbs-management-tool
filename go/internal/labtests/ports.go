package labtests

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// Port features. Every change is put back, and nothing is saved to
// startup. The port (default 4) should have nothing plugged in: its PoE is
// turned off and on, it is locked for a moment, and a full cable test takes
// its link down. The next port up is copied to it by a mirroring session.
//
//  1. Read everything.
//  2. PoE: priority, power limit, off and on again.
//  3. Port security: lock with a 5-address limit, then put it back.
//  4. Storm control: broadcast rate 10000, then back. With --look it waits
//     for you to check the unit on the switch's web page.
//  5. LLDP, CDP and EEE on the port, each changed and put back.
//  6. Errdisable: BPDU guard recovery and the interval, changed and put back.
//  7. CDP for the whole switch, changed and put back.
//  8. Mirroring: copies the next port to this one in a free session, then
//     removes it. Sessions already on the switch are left alone. With
//     --touch-session it also adds the next port to the switch's first
//     existing session (receive only) and takes it out again.
//  9. A full cable test on the port.
func init() {
	register(Test{Name: "ports", Usage: "[port ifIndex] [--look] [--touch-session]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runPorts})
}

func runPorts(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	look, touchSession := a.Flag("look"), a.Flag("touch-session")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	status := func() labkit.Reply { return k.Post("/api/ports/status", nil) }
	find := func(list labkit.J, key string, v any) labkit.J {
		x, _ := list.Find(func(r labkit.J) bool { return r.G(key).Eq(v) })
		return x
	}
	orErr := func(r labkit.Reply, s string) string {
		if e := r.Error(); e != "" {
			return e
		}
		return s
	}

	// ---- 1. read
	d0 := status()
	if !k.Check("read the port features", d0.HTTPOK && d0.J("ports").IsArr(), d0.Error()) {
		return k.Finish("", true, "")
	}
	var plist []string
	src := 0
	isFront := false
	for _, p := range d0.J("ports").L() {
		plist = append(plist, p.S())
		if p.I() == ifx {
			isFront = true
		}
		if src == 0 && p.I() > ifx {
			src = p.I()
		}
	}
	if !k.Check("port "+itoa(ifx)+" is a front-panel port", isFront, "ports: "+strings.Join(plist, ",")) {
		return k.Finish("", true, "")
	}
	poe0 := find(d0.J("poe"), "port", ifx)
	sec0 := find(d0.J("security"), "ifIndex", ifx)
	storm0 := find(d0.J("storm"), "ifIndex", ifx)
	lldp0 := find(d0.J("lldp", "ports"), "port", ifx)
	cdp0 := find(d0.J("cdp", "ports"), "ifIndex", ifx)
	eee0 := find(d0.J("eee", "ports"), "ifIndex", ifx)
	if poe0.Nil() {
		k.Say("  PoE none")
	} else {
		k.Say("  PoE " + onOff(poe0.G("admin").B()) + ", " + poe0.G("priority").S() + ", limit " + poe0.G("limitMw").S() + " mW, " + poe0.G("detection").S())
	}
	if sec0.Nil() {
		k.Say("  security none")
	} else {
		l := "unlocked"
		if sec0.G("locked").B() {
			l = "locked"
		}
		k.Say("  security " + l + ", " + sec0.G("mode").S() + ", max " + sec0.G("maxMacs").S())
	}
	if storm0.Nil() {
		k.Say("  storm none")
	} else {
		k.Say("  storm " + storm0.G("traffic").String())
	}
	k.Say("  LLDP " + lldp0.G("admin").String() + ", CDP " + cdp0.G("on").String() + ", EEE " + eee0.G("admin").String())
	k.Say("  errdisable interval " + d0.J("errdisable", "intervalSec").S() + " s; switch CDP " + d0.J("cdp", "enabled").S())
	var sess []string
	for _, x := range d0.J("mirror", "destinations").L() {
		sess = append(sess, x.G("session").S()+"->"+x.G("ifIndex").S())
	}
	k.Say("  mirroring sessions: " + strings.Join(sess, ", "))
	if poe0.G("detection").S() == "deliveringPower" {
		k.Say("Port " + itoa(ifx) + " is powering a device. Choose a port with nothing plugged in.")
		return k.Finish("", true, "")
	}

	// ---- 2. PoE
	if !poe0.Nil() {
		with := func(m labkit.M) labkit.M { m["group"], m["port"] = poe0.G("group").V, poe0.G("port").V; return m }
		pri := "high"
		if poe0.G("priority").S() == "high" {
			pri = "critical"
		}
		r := k.Post("/api/ports/poe", with(labkit.M{"priority": pri, "limitMw": 15400}))
		x := find(status().J("poe"), "port", ifx)
		k.Check("PoE priority "+pri+" and limit 15.4 W", r.HTTPOK && x.G("priority").S() == pri && x.G("limitMw").Eq(15400), orErr(r, "reads "+x.G("priority").S()+", "+x.G("limitMw").S()+" mW"))
		r = k.Post("/api/ports/poe", with(labkit.M{"admin": false}))
		x = find(status().J("poe"), "port", ifx)
		k.Check("PoE off", r.HTTPOK && x.G("admin").IsFalse(), orErr(r, "reads "+x.G("admin").S()+", "+x.G("detection").S()))
		r = k.Post("/api/ports/poe", with(labkit.M{"admin": poe0.G("admin").V, "priority": poe0.G("priority").V, "limitMw": poe0.G("limitMw").V}))
		x = find(status().J("poe"), "port", ifx)
		k.Check("PoE put back", r.HTTPOK && x.G("admin").Eq(poe0.G("admin").V) && x.G("priority").Eq(poe0.G("priority").V) && x.G("limitMw").Eq(poe0.G("limitMw").V),
			orErr(r, "reads "+x.G("admin").S()+", "+x.G("priority").S()+", "+x.G("limitMw").S()))
	} else {
		k.Say("SKIP PoE: the port has none")
	}

	// ---- 3. port security
	if !sec0.Nil() {
		r := k.Post("/api/ports/security", labkit.M{"ifIndex": ifx, "mode": "dynamic", "maxMacs": 5, "locked": true})
		x := find(status().J("security"), "ifIndex", ifx)
		k.Check("lock the port, learning up to 5", r.HTTPOK && x.G("locked").B() && x.G("mode").S() == "dynamic" && x.G("maxMacs").Eq(5), orErr(r, x.String()))
		r = k.Post("/api/ports/security", labkit.M{"ifIndex": ifx, "mode": sec0.G("mode").V, "maxMacs": sec0.G("maxMacs").V, "locked": sec0.G("locked").V})
		x = find(status().J("security"), "ifIndex", ifx)
		k.Check("port security put back", r.HTTPOK && x.G("locked").Eq(sec0.G("locked").V) && x.G("mode").Eq(sec0.G("mode").V) && x.G("maxMacs").Eq(sec0.G("maxMacs").V), orErr(r, x.String()))
	}

	// ---- 4. storm control
	if b := storm0.G("traffic", "broadcast"); b.B() {
		was := b.G("rate").V
		r := k.Post("/api/ports/storm", labkit.M{"ifIndex": ifx, "traffic": "broadcast", "rate": 10000})
		x := find(status().J("storm"), "ifIndex", ifx).G("traffic", "broadcast")
		k.Check("broadcast storm control at 10000", r.HTTPOK && x.G("rate").Eq(10000), orErr(r, x.String()))
		if look && r.HTTPOK {
			fmt.Print("  On the switch's web page, open Security > Storm Control and look at port " + itoa(ifx) + ".\n  What does it show for broadcast (the number and its unit)? Type it, then Enter: ")
			ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			k.Say("  the web page shows: " + strings.TrimSpace(ans) + " (unit " + x.G("unit").S() + ", action " + x.G("action").S() + ")")
		}
		r = k.Post("/api/ports/storm", labkit.M{"ifIndex": ifx, "traffic": "broadcast", "rate": was})
		x = find(status().J("storm"), "ifIndex", ifx).G("traffic", "broadcast")
		k.Check("broadcast storm control put back", r.HTTPOK && x.G("rate").Eq(was), orErr(r, x.String()))
	}

	// ---- 5. LLDP, CDP and EEE on the port
	type disc struct {
		key           string
		before, other any
		read          func(labkit.Reply) labkit.J
	}
	var discs []disc
	if v := lldp0.G("admin"); !v.Nil() {
		other := "disabled"
		if v.S() == "disabled" {
			other = "txAndRx"
		}
		discs = append(discs, disc{"lldp", v.V, other, func(d labkit.Reply) labkit.J { return find(d.J("lldp", "ports"), "port", ifx).G("admin") }})
	} else {
		k.Say("SKIP lldp: not reported")
	}
	if v := cdp0.G("on"); !v.Nil() {
		discs = append(discs, disc{"cdp", v.V, !v.B(), func(d labkit.Reply) labkit.J { return find(d.J("cdp", "ports"), "ifIndex", ifx).G("on") }})
	} else {
		k.Say("SKIP cdp: not reported")
	}
	if v := eee0.G("admin"); !v.Nil() {
		discs = append(discs, disc{"eee", v.V, !v.B(), func(d labkit.Reply) labkit.J { return find(d.J("eee", "ports"), "ifIndex", ifx).G("admin") }})
	} else {
		k.Say("SKIP eee: not reported")
	}
	for _, dc := range discs {
		up := strings.ToUpper(dc.key)
		r := k.Post("/api/ports/discovery", labkit.M{"ifIndex": ifx, dc.key: dc.other})
		v := dc.read(status())
		k.Check(up+" on the port: "+labkit.Str(dc.other), r.HTTPOK && v.Eq(dc.other), orErr(r, "reads "+v.S()))
		r = k.Post("/api/ports/discovery", labkit.M{"ifIndex": ifx, dc.key: dc.before})
		v = dc.read(status())
		k.Check(up+" on the port put back", r.HTTPOK && v.Eq(dc.before), orErr(r, "reads "+v.S()))
	}

	// ---- 6. errdisable
	if c0 := find(d0.J("errdisable", "causes"), "cause", "stp-bpdu-guard"); !c0.Nil() {
		rec := c0.G("recover").B()
		r := k.Post("/api/ports/errdisable/cause", labkit.M{"cause": "stp-bpdu-guard", "on": !rec})
		c := find(status().J("errdisable", "causes"), "cause", "stp-bpdu-guard")
		k.Check("BPDU guard recovery "+onOff(!rec), r.HTTPOK && c.G("recover").Eq(!rec), orErr(r, "reads "+c.G("recover").S()))
		r = k.Post("/api/ports/errdisable/cause", labkit.M{"cause": "stp-bpdu-guard", "on": c0.G("recover").V})
		c = find(status().J("errdisable", "causes"), "cause", "stp-bpdu-guard")
		k.Check("BPDU guard recovery put back", r.HTTPOK && c.G("recover").Eq(c0.G("recover").V), orErr(r, "reads "+c.G("recover").S()))
	}
	if i0 := d0.J("errdisable", "intervalSec"); !i0.Nil() {
		to := 600
		if i0.Eq(600) {
			to = 900
		}
		r := k.Post("/api/ports/errdisable/interval", labkit.M{"seconds": to})
		v := status().J("errdisable", "intervalSec")
		k.Check("errdisable interval changed", r.HTTPOK && v.Eq(to), orErr(r, "reads "+v.S()))
		r = k.Post("/api/ports/errdisable/interval", labkit.M{"seconds": i0.V})
		v = status().J("errdisable", "intervalSec")
		k.Check("errdisable interval put back", r.HTTPOK && v.Eq(i0.V), orErr(r, "reads "+v.S()))
	}

	// ---- 7. CDP for the switch
	if e := d0.J("cdp", "enabled"); !e.Nil() {
		r := k.Post("/api/ports/global", labkit.M{"feature": "cdp", "on": !e.B()})
		v := status().J("cdp", "enabled")
		k.Check("switch CDP "+onOff(!e.B()), r.HTTPOK && v.Eq(!e.B()), orErr(r, "reads "+v.S()))
		r = k.Post("/api/ports/global", labkit.M{"feature": "cdp", "on": e.V})
		v = status().J("cdp", "enabled")
		k.Check("switch CDP put back", r.HTTPOK && v.Eq(e.V), orErr(r, "reads "+v.S()))
	}

	// ---- 8. mirroring
	mir := d0.J("mirror")
	used := map[int]bool{}
	for _, x := range mir.G("destinations").L() {
		used[x.G("session").I()] = true
	}
	for _, x := range mir.G("sources").L() {
		used[x.G("session").I()] = true
	}
	id := 0
	for n := 1; n <= 4; n++ {
		if !used[n] {
			id = n
			break
		}
	}
	busy := mir.G("destinations").Some(func(x labkit.J) bool { return x.G("ifIndex").I() == ifx }) ||
		mir.G("sources").Some(func(x labkit.J) bool { return x.G("index").I() == src || x.G("index").I() == ifx })
	if id == 0 || src == 0 || busy {
		k.Say("SKIP mirroring: no free session, or the ports are already mirrored")
	} else {
		r := k.Post("/api/ports/mirror/add", labkit.M{"session": id, "dest": ifx, "sources": []any{labkit.M{"ifIndex": src, "direction": "both"}}})
		m := status().J("mirror")
		dst := find(m.G("destinations"), "session", id)
		s1, _ := m.G("sources").Find(func(x labkit.J) bool { return x.G("session").I() == id && x.G("index").I() == src })
		k.Check("mirror port "+itoa(src)+" to port "+itoa(ifx)+" in session "+itoa(id), r.HTTPOK && dst.G("ifIndex").I() == ifx && s1.G("direction").S() == "both",
			orErr(r, labkit.JSON(labkit.M{"dst": dst.V, "s1": s1.V})))
		if !dst.Nil() {
			k.Say("  the destination row reads " + dst.String())
		}
		if r.J("via").B() {
			k.Say("  made by: " + via(r))
		}
		r = k.Post("/api/ports/mirror/remove", labkit.M{"session": id})
		m = status().J("mirror")
		k.Check("remove session "+itoa(id), r.HTTPOK && find(m.G("destinations"), "session", id).Nil() && !m.G("sources").Some(func(x labkit.J) bool { return x.G("session").I() == id }),
			orErr(r, m.String()))
	}
	if touchSession {
		dst := mir.G("destinations", "0")
		if dst.Nil() || src == 0 || dst.G("ifIndex").I() == src ||
			mir.G("sources").Some(func(x labkit.J) bool { return x.G("session").Eq(dst.G("session").V) && x.G("index").I() == src }) {
			k.Say("SKIP adding to an existing session: none fits")
		} else {
			s := dst.G("session")
			r := k.Post("/api/ports/mirror/source/add", labkit.M{"session": s.V, "ifIndex": src, "direction": "rx"})
			in := func(m labkit.J) (labkit.J, bool) {
				return m.G("sources").Find(func(y labkit.J) bool { return y.G("session").Eq(s.V) && y.G("index").I() == src })
			}
			x, _ := in(status().J("mirror"))
			k.Check("add port "+itoa(src)+" to session "+s.S()+" (receive only)", r.HTTPOK && x.G("direction").S() == "rx", orErr(r, x.String()))
			r = k.Post("/api/ports/mirror/source/remove", labkit.M{"session": s.V, "ifIndex": src})
			m := status().J("mirror")
			_, still := in(m)
			k.Check("take port "+itoa(src)+" out of session "+s.S()+" again", r.HTTPOK && !still, orErr(r, m.G("sources").String()))
		}
	}

	// ---- 9. cable test. The switch refuses a full (TDR) test on a port shut
	// down by the user; then the check is that the switch's own reason
	// reaches the page.
	{
		r := k.Post("/api/ports/cable-test", labkit.M{"ifIndex": ifx, "kind": "full"})
		if n, ok := k.Num("1.3.6.1.2.1.2.2.1.7." + itoa(ifx)); ok && n == 2 {
			k.Check("full cable test on port "+itoa(ifx)+" (shut down) refused with the switch’s reason",
				!r.HTTPOK && regexp.MustCompile(`The switch says: .*shutdown by the user`).MatchString(r.Error()), orErr(r, labkit.JSON(r.M)))
		} else {
			var parts []string
			for _, x := range r.J("results").L() {
				s := x.G("test").S() + " " + x.G("status").S() + " " + x.G("result").S()
				if x.G("units").B() {
					s += " u" + x.G("units").S()
				}
				parts = append(parts, s)
			}
			k.Check("full cable test on port "+itoa(ifx), r.HTTPOK && r.J("results").Len() > 0, orErr(r, strings.Join(parts, "; ")))
		}
	}

	// ---- the end state
	d := status()
	poeView := func(x labkit.J) string {
		if x.Nil() {
			return "null"
		}
		return labkit.JSON([]any{x.G("admin").V, x.G("priority").V, x.G("limitMw").V})
	}
	secView := func(x labkit.J) string {
		m := labkit.M{}
		for _, key := range x.Keys() {
			if key != "macCount" {
				m[key] = x.G(key).V
			}
		}
		return labkit.JSON(m)
	}
	admins := func(r labkit.Reply) string {
		var out []any
		for _, x := range r.J("eee", "ports").L() {
			out = append(out, x.G("admin").V)
		}
		return labkit.JSON(out)
	}
	same := poeView(find(d.J("poe"), "port", ifx)) == poeView(poe0) &&
		secView(find(d.J("security"), "ifIndex", ifx)) == secView(sec0) &&
		find(d.J("storm"), "ifIndex", ifx).String() == storm0.String() &&
		d.J("lldp").String() == d0.J("lldp").String() && d.J("cdp", "enabled").Eq(d0.J("cdp", "enabled").V) &&
		d.J("cdp", "ports").String() == d0.J("cdp", "ports").String() && admins(d) == admins(d0) &&
		d.J("errdisable", "causes").String() == d0.J("errdisable", "causes").String() && d.J("errdisable", "intervalSec").Eq(d0.J("errdisable", "intervalSec").V) &&
		d.J("mirror").String() == d0.J("mirror").String()
	k.Check("everything is as it was at the start", same)
	return k.Finish("", true, "")
}
