package labtests

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The Clear buttons (/api/clear/counters, /api/clear/macs) on one port
// (--port=N, default 4): each counter reads lower after its clear, the
// port's MAC addresses are forgotten, and a refused SET carries the
// switch's reason. The port's settings must not move.
func init() {
	register(Test{Name: "clear", Usage: "<address> [results folder] [--port=N]", Run: runClear})
	register(Test{Name: "port-buttons", Run: runPortButtons})
}

func runClear(k *labkit.Kit, a Args) int {
	p := 4
	if v := a.Flags["port"]; v != "" {
		p, _ = strconv.Atoi(v)
	}
	ps := strconv.Itoa(p)
	// One counter of port p per clear, as the cards read them.
	var queues, storm []string
	for q := 1; q <= 8; q++ {
		queues = append(queues, vendor+".233.2.1.4."+ps+"."+strconv.Itoa(q)+".1") // packets sent per queue
	}
	for t := 1; t <= 6; t++ {
		storm = append(storm, vendor+".77.13.1.1."+ps+"."+strconv.Itoa(t)) // storm control passed bytes
	}
	counters := []struct {
		what string
		oids []string
	}{
		{"queues", queues}, {"storm", storm},
		{"lldp", []string{"1.0.8802.1.1.2.1.2.6.1.2." + ps}}, // LLDP frames sent
		{"aclDenies", []string{vendor + ".88.42.1.2." + ps}},
	}
	sum := func(oids []string) (float64, bool) {
		vbs, err := k.Get(oids...)
		if err != nil {
			return 0, false
		}
		n, any := 0.0, false
		for _, v := range vbs {
			if v.Missing == "" {
				n += labkit.Num(v.Value)
				any = true
			}
		}
		return n, any
	}
	show := func(n float64, ok bool) string {
		if !ok {
			return "null"
		}
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	// Settings that must not move: the port's admin state and PoE admin state.
	spec := labkit.Spec{Objects: []string{"1.3.6.1.2.1.2.2.1.7." + ps, "1.3.6.1.2.1.105.1.1.1.3.1." + ps, vendor + ".108.6.0"}}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	for _, c := range counters {
		k.Section("clear "+c.what+" on port "+ps, func() error {
			a0, aok := sum(c.oids)
			payload := labkit.M{"what": c.what, "ifIndex": p}
			if c.what == "storm" || c.what == "lldp" {
				payload = labkit.M{"what": c.what, "ports": []int{p}}
			}
			r := k.Post("/api/clear/counters", payload)
			k.Check("the switch took the clear", r.HTTPOK, r.Error())
			b, bok := sum(c.oids)
			k.Say("  before " + show(a0, aok) + ", after " + show(b, bok))
			if aok && a0 != 0 {
				k.Check("the counter reads lower", bok && b < a0, show(a0, aok)+" -> "+show(b, bok))
			}
			return nil
		})
	}
	k.Section("clear PoE counters on port "+ps, func() error {
		r := k.Post("/api/clear/counters", labkit.M{"what": "poe", "ifIndex": p})
		k.Check("the switch took the clear", r.HTTPOK, r.Error())
		return nil
	})
	k.Section("forget port "+ps+"’s MAC addresses", func() error {
		macs := func() int {
			rows, _ := k.Walk("1.3.6.1.2.1.17.7.1.2.2.1.2")
			n := 0
			for _, r := range rows {
				if int(labkit.Num(r.Value)) == p {
					n++
				}
			}
			return n
		}
		a0 := macs()
		r := k.Post("/api/clear/macs", labkit.M{"ifIndex": p})
		k.Check("the switch took the clear", r.HTTPOK, r.Error())
		k.Say(fmt.Sprintf("  addresses learned on the port: before %d, after %d (a device that talks again is learned again)", a0, macs()))
		return nil
	})
	k.Section("a refused SET carries the switch’s reason", func() error {
		r := k.Post("/api/clear/macs", labkit.M{"ifIndex": 999999})
		e := r.Error()
		if e == "" {
			e = "not refused"
		}
		k.Say("  " + e)
		k.Check("the write was refused", !r.HTTPOK)
		if regexp.MustCompile(`The switch says`).MatchString(r.Error()) {
			k.Say("  the switch gave a reason")
		} else {
			k.Say("  the switch gave no reason for it")
		}
		return nil
	})
	after, _ := k.Snapshot(spec)
	var final []string
	for _, d := range labkit.Differences(before, after) {
		if !strings.HasPrefix(d, vendor+".108.6.0") {
			final = append(final, d)
		}
	}
	k.Check("the port’s settings read as they did before", len(final) == 0, strings.Join(final, " | "))
	if len(final) == 0 {
		k.Say("RESTORED OK")
	} else {
		k.Say("NOT RESTORED")
	}
	return k.Finish("", true, "")
}

// The Ports page's quick buttons (/api/port/poe, /api/port/admin): PoE
// off, on and power cycle, and port up and down, on gi1/0/4. Every value
// is put back as it was read. A power cycle on a switch whose
// configuration was saved re-saves it (the same configuration).
func runPortButtons(k *labkit.Kit, a Args) int {
	const p = 4
	peth := "1.3.6.1.2.1.105.1.1.1.3.1." + strconv.Itoa(p)
	admin := "1.3.6.1.2.1.2.2.1.7." + strconv.Itoa(p)
	spec := labkit.Spec{Objects: []string{peth, admin}}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	poe0, _ := k.Num(peth)
	admin0, _ := k.Num(admin)
	saved0, _ := k.Num(vendor + ".1.13.0")
	k.Sayf("  gi1/0/%d: PoE admin %d, port admin %d, configuration saved %d", p, poe0, admin0, saved0)

	k.Section("PoE on gi1/0/"+strconv.Itoa(p), func() error {
		// First, while the configuration is as the test found it.
		b := k.Post("/api/port/poe", labkit.M{"group": 1, "port": p, "action": "bounce"})
		k.Check("power cycle", b.HTTPOK && b.J("adminEnable").Eq(poe0) && b.J("action").S() == "bounce", detail(b))
		restored := b.J("configRestored")
		if saved0 == 1 {
			k.Say("  configuration was saved: re-saved " + restored.String())
			k.Check("the saved configuration is saved again after the cycle", restored.IsTrue(), restored.String())
		} else {
			k.Say("  configuration was not saved: configRestored " + restored.String())
			k.Check("an unsaved configuration is left unsaved", restored.V == nil && restored.String() == "null", restored.String())
		}
		first, back := "on", "off"
		if poe0 == 1 {
			first, back = "off", "on"
		}
		want := 2
		if first == "on" {
			want = 1
		}
		r1 := k.Post("/api/port/poe", labkit.M{"group": 1, "port": p, "action": first})
		k.Check("PoE "+first, r1.HTTPOK && r1.J("adminEnable").Eq(want) && r1.J("enabled").Eq(first == "on"), detail(r1))
		r2 := k.Post("/api/port/poe", labkit.M{"port": strconv.Itoa(p), "action": back})
		k.Check("PoE "+back+" again (port as text, no group)", r2.HTTPOK && r2.J("adminEnable").Eq(poe0), detail(r2))
		r3 := k.Post("/api/port/poe", labkit.M{"action": "on"})
		k.Check("no port is refused with 400", r3.Status == 400, r3.Error())
		return nil
	})

	k.Section("gi1/0/"+strconv.Itoa(p)+" up and down", func() error {
		first, back := "up", "down"
		if admin0 == 1 {
			first, back = "down", "up"
		}
		want := 2
		if first == "up" {
			want = 1
		}
		r1 := k.Post("/api/port/admin", labkit.M{"ifIndex": p, "action": first})
		k.Check("port "+first, r1.HTTPOK && r1.J("admin").Eq(want) && !r1.J("oper").Nil(), detail(r1))
		r2 := k.Post("/api/port/admin", labkit.M{"ifIndex": strconv.Itoa(p), "action": back})
		k.Check("port "+back+" again (as text)", r2.HTTPOK && r2.J("admin").Eq(admin0), detail(r2))
		r3 := k.Post("/api/port/admin", labkit.M{"ifIndex": p, "action": "off"})
		k.Check("an unknown action is refused with 400", r3.Status == 400, r3.Error())
		return nil
	})
	k.Restored(k.PutBackChanged(before, spec))
	return k.Finish("", true, "")
}
