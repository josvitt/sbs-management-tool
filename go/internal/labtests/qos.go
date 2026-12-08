package labtests

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// QoS (/api/qos/*) on two ports (--port=4, --port2=5): trust and QoS mode
// flipped and back, trust on the port, a rate limit, a port shaper and a
// queue shaper, a new shape profile on the second port, the CoS and DSCP
// maps; whatever differs at the end is put back. --trust-only runs only
// the port trust step; --cleanup turns the samples off and puts the maps
// back to the defaults.
func init() {
	register(Test{Name: "qos", Usage: "<address> [--port=4] [--port2=5] [--cleanup] [--trust-only] [results folder]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runQos})
}

func runQos(k *labkit.Kit, a Args) int {
	p, p2 := 4, 5
	if v := a.Flags["port"]; v != "" {
		p, _ = strconv.Atoi(v)
	}
	if v := a.Flags["port2"]; v != "" {
		p2, _ = strconv.Atoi(v)
	}
	if p <= 0 || p >= 1000 || p2 <= 0 || p2 >= 1000 || p == p2 {
		fmt.Fprintln(os.Stderr, "Usage: SBS_COMM=<community> lab test qos <address> [--port=4] [--port2=5] [--cleanup] [results folder]")
		return 2
	}
	cleanup, trustOnly := a.Flag("cleanup"), a.Flag("trust-only")
	const rate = 500000
	ps, p2s := strconv.Itoa(p), strconv.Itoa(p2)
	finish := func() int {
		what := "put-backs."
		if cleanup {
			what = "removals."
		}
		return k.Finish("", true, "Nothing was saved to startup. If the switch now says it has unsaved changes, that is from these "+what)
	}
	port := func(d labkit.Reply, ifx int) (labkit.J, bool) {
		return d.J("ports").Find(func(x labkit.J) bool { return x.G("ifIndex").Eq(ifx) })
	}
	pj := func(d labkit.Reply, ifx int) labkit.J { x, _ := port(d, ifx); return x }
	qShaped := func(d labkit.Reply, ifx, q int) (labkit.J, bool) {
		return pj(d, ifx).G("queueShaper", "queues").Find(func(y labkit.J) bool { return y.G("queue").Eq(q) })
	}
	qCir := func(d labkit.Reply, ifx, q int) labkit.J { x, _ := qShaped(d, ifx, q); return x.G("cir") }
	mapQ := func(d labkit.Reply, m, key string, v int) labkit.J {
		x, _ := d.J(m).Find(func(e labkit.J) bool { return e.G(key).Eq(v) })
		return x.G("queue")
	}
	portView := func(x labkit.J, ok bool) any {
		if !ok {
			return nil
		}
		shaper := "off"
		if x.G("shaper", "on").B() {
			shaper = x.G("shaper", "cir").S() + "/" + x.G("shaper", "cbs").S()
		}
		var qs []string
		for _, q := range x.G("queueShaper", "queues").L() {
			qs = append(qs, q.G("queue").S()+":"+q.G("cir").S()+"/"+q.G("cbs").S())
		}
		return map[string]any{"trust": x.G("trust").V, "rateLimit": x.G("rateLimit").V, "shaper": shaper, "queues": strings.Join(qs, ",")}
	}
	// The mode, the two test ports and the maps, as one comparable line.
	view := func(d labkit.Reply) string {
		var cos, dscp strings.Builder
		for _, m := range d.J("cosMap").L() {
			cos.WriteString(m.G("queue").S())
		}
		for _, m := range d.J("dscpMap").L() {
			dscp.WriteString(m.G("queue").S())
		}
		x, okx := port(d, p)
		y, oky := port(d, p2)
		return labkit.JSON(map[string]any{"mode": d.J("mode").V, "basicTrust": d.J("basicTrust").V, "advancedTrust": d.J("advancedTrust").V,
			"p": portView(x, okx), "p2": portView(y, oky), "cos": cos.String(), "dscp": dscp.String()})
	}
	forms := func(r labkit.Reply) string {
		if !r.J("via").B() {
			return ""
		}
		s := " (" + r.J("via").S()
		if r.J("refused").Len() > 0 {
			var parts []string
			for _, x := range r.J("refused").L() {
				parts = append(parts, x.S())
			}
			s += "; refused first: " + strings.Join(parts, "; ")
		}
		return s + ")"
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	status := func() labkit.Reply { return k.Post("/api/qos/status", nil) }
	step := func(label, url string, body labkit.M, test func(d, r labkit.Reply) bool) labkit.Reply {
		r := k.Post(url, body)
		d := status()
		ok := r.HTTPOK && test(d, r)
		l := label
		if r.HTTPOK {
			l += forms(r)
		}
		det := r.Error()
		if det == "" && !ok {
			det = view(d)
		}
		k.Check(l, ok, det)
		return d
	}

	// ---- 1. read
	d0 := status()
	if !k.Check("read the QoS settings", d0.HTTPOK && d0.J("ports").IsArr(), d0.Error()) {
		return finish()
	}
	k.Say("  mode " + d0.J("mode").S() + ", trust basic " + d0.J("basicTrust").S() + ", advanced " + d0.J("advancedTrust").S() + ", " + itoa(d0.J("ports").Len()) + " ports")
	var sch, prof, ids []string
	for _, s := range d0.J("scheduling").L() {
		var q []string
		for _, x := range s.G("queues").L() {
			q = append(q, x.G("queue").S()+x.G("type").S())
		}
		sch = append(sch, s.G("name").S()+" "+strings.Join(q, " "))
	}
	for _, s := range d0.J("shapeProfiles").L() {
		var q []string
		for _, x := range s.G("queues").L() {
			if x.G("cir").B() {
				q = append(q, x.G("queue").S()+":"+x.G("cir").S())
			}
		}
		prof = append(prof, s.G("index").S()+" ["+strings.Join(q, ",")+"]")
	}
	for _, x := range d0.J("ports").L() {
		ids = append(ids, x.G("ifIndex").S())
	}
	k.Say("  scheduling: " + strings.Join(sch, "; "))
	k.Say("  shape profiles: " + strings.Join(prof, "; "))
	k.Say("  start: " + view(d0))
	_, ok1 := port(d0, p)
	_, ok2 := port(d0, p2)
	if !k.Check("ports "+ps+" and "+p2s+" are reported", ok1 && ok2, "ports: "+strings.Join(ids, ",")) {
		return finish()
	}
	x0 := pj(d0, p)

	if cleanup {
		if x0.G("rateLimit").B() {
			step("rate limit off on port "+ps, "/api/qos/rate-limit", labkit.M{"ifIndex": p, "rate": 0}, func(d, _ labkit.Reply) bool { return !pj(d, p).G("rateLimit").B() })
		}
		if x0.G("shaper", "on").B() {
			step("shaper off on port "+ps, "/api/qos/port-shaper", labkit.M{"ifIndex": p, "cir": 0}, func(d, _ labkit.Reply) bool { return !pj(d, p).G("shaper", "on").B() })
		}
		for _, q := range x0.G("queueShaper", "queues").L() {
			qn := q.G("queue").I()
			step("queue "+q.G("queue").S()+" shaper off on port "+ps, "/api/qos/queue-shaper", labkit.M{"ifIndex": p, "queue": qn, "cir": 0}, func(d, _ labkit.Reply) bool { _, ok := qShaped(d, p, qn); return !ok })
		}
		defaults := func(m string) func(d, _ labkit.Reply) bool {
			return func(d, _ labkit.Reply) bool {
				return d.J(m).Every(func(e labkit.J) bool { return e.G("queue").Eq(e.G("default").V) })
			}
		}
		step("CoS map back to the defaults", "/api/qos/restore-map", labkit.M{"map": "cos"}, defaults("cosMap"))
		step("DSCP map back to the defaults", "/api/qos/restore-map", labkit.M{"map": "dscp"}, defaults("dscpMap"))
		return finish()
	}

	rowStatus := vendor + ".88.13.1.13." + ps + ".2"
	readRow := func() string {
		s, _ := k.Snapshot(labkit.Spec{Objects: []string{rowStatus}})
		if v, ok := s[rowStatus]; ok {
			return labkit.JSON(map[string]any{"type": v.Type, "value": v.Value})
		}
		return "null"
	}
	if trustOnly {
		k.Say("  port " + ps + " QoS row status before: " + readRow())
	}

	// ---- 2. trust mode and QoS mode
	mode := d0.J("mode").S()
	switch {
	case trustOnly:
	case mode == "basic" || mode == "advanced":
		key := "basicTrust"
		if mode == "advanced" {
			key = "advancedTrust"
		}
		was := d0.J(key).S()
		other := "cos"
		if was == "cos" {
			other = "dscp"
		}
		step("trust set to "+other, "/api/qos/trust", labkit.M{"trust": other}, func(d, _ labkit.Reply) bool { return d.J(key).S() == other })
		step("trust put back to "+was, "/api/qos/trust", labkit.M{"trust": was}, func(d, _ labkit.Reply) bool { return d.J(key).S() == was })
		otherMode := "basic"
		if mode == "basic" {
			otherMode = "advanced"
		}
		step("QoS mode set to "+otherMode, "/api/qos/mode", labkit.M{"mode": otherMode}, func(d, _ labkit.Reply) bool { return d.J("mode").S() == otherMode })
		d := step("QoS mode put back to "+mode, "/api/qos/mode", labkit.M{"mode": mode}, func(d, _ labkit.Reply) bool { return d.J("mode").S() == mode })
		if view(d) != view(d0) {
			k.Say("  NOTE after the mode change and back: " + view(d))
		}
	default:
		k.Say("  QoS is off on this switch; the trust and mode changes are skipped.")
	}

	// ---- 3. trust on the port
	t0 := x0.G("trust").B()
	step("trust "+onOff(!t0)+" on port "+ps, "/api/qos/port-trust", labkit.M{"ifIndex": p, "on": !t0}, func(d, _ labkit.Reply) bool { return pj(d, p).G("trust").Eq(!t0) })
	step("trust put back on port "+ps, "/api/qos/port-trust", labkit.M{"ifIndex": p, "on": x0.G("trust").V}, func(d, _ labkit.Reply) bool { return pj(d, p).G("trust").Eq(x0.G("trust").V) })
	if trustOnly {
		k.Say("  port " + ps + " QoS row status after: " + readRow())
	}

	if !trustOnly {
		// ---- 4. rate limit, shaper, queue shaper on the port
		rl := x0.G("rateLimit").I()
		step(fmt.Sprintf("rate limit %d kb/s on port %s", rate, ps), "/api/qos/rate-limit", labkit.M{"ifIndex": p, "rate": rate}, func(d, _ labkit.Reply) bool { return pj(d, p).G("rateLimit").Eq(rate) })
		step(fmt.Sprintf("rate limit put back (%d)", rl), "/api/qos/rate-limit", labkit.M{"ifIndex": p, "rate": rl}, func(d, _ labkit.Reply) bool { return pj(d, p).G("rateLimit").I() == rl })
		step(fmt.Sprintf("shaper %d kb/s on port %s", rate, ps), "/api/qos/port-shaper", labkit.M{"ifIndex": p, "cir": rate, "cbs": 128000}, func(d, _ labkit.Reply) bool {
			return pj(d, p).G("shaper", "on").B() && pj(d, p).G("shaper", "cir").Eq(rate)
		})
		if x0.G("shaper", "on").B() {
			cir := x0.G("shaper", "cir")
			step("shaper put back ("+cir.S()+")", "/api/qos/port-shaper", labkit.M{"ifIndex": p, "cir": cir.V, "cbs": x0.G("shaper", "cbs").V}, func(d, _ labkit.Reply) bool { return pj(d, p).G("shaper", "cir").Eq(cir.V) })
		} else {
			step("shaper off again", "/api/qos/port-shaper", labkit.M{"ifIndex": p, "cir": 0}, func(d, _ labkit.Reply) bool { return !pj(d, p).G("shaper", "on").B() })
		}
		q3, had := qShaped(d0, p, 3)
		step(fmt.Sprintf("queue 3 shaped at %d kb/s on port %s", rate, ps), "/api/qos/queue-shaper", labkit.M{"ifIndex": p, "queue": 3, "cir": rate, "cbs": 128000}, func(d, _ labkit.Reply) bool { return qCir(d, p, 3).Eq(rate) })
		if had {
			step("queue 3 shaper put back ("+q3.G("cir").S()+")", "/api/qos/queue-shaper", labkit.M{"ifIndex": p, "queue": 3, "cir": q3.G("cir").V, "cbs": q3.G("cbs").V}, func(d, _ labkit.Reply) bool { return qCir(d, p, 3).Eq(q3.G("cir").V) })
		} else {
			step("queue 3 shaper off again", "/api/qos/queue-shaper", labkit.M{"ifIndex": p, "queue": 3, "cir": 0}, func(d, _ labkit.Reply) bool { _, ok := qShaped(d, p, 3); return !ok })
		}

		// ---- 5. a new shape profile on the second port
		if pj(d0, p2).G("queueShaper").B() {
			k.Say("  port " + p2s + " already has a queue shaper, so making a new shape profile is skipped. Give --port2= a port with none.")
		} else {
			var made labkit.J
			step(fmt.Sprintf("queue 5 shaped at %d kb/s on port %s (a new shape profile)", rate, p2s), "/api/qos/queue-shaper",
				labkit.M{"ifIndex": p2, "queue": 5, "cir": rate, "cbs": 128000}, func(d, r labkit.Reply) bool { made = r.J("profile"); return qCir(d, p2, 5).Eq(rate) })
			step("queue 5 shaper off on port "+p2s+" (profile "+made.S()+" removed)", "/api/qos/queue-shaper",
				labkit.M{"ifIndex": p2, "queue": 5, "cir": 0}, func(d, r labkit.Reply) bool {
					return !pj(d, p2).G("queueShaper").B() && r.J("profileRemoved").B() && !d.J("shapeProfiles").Some(func(s labkit.J) bool { return s.G("index").Eq(made.V) })
				})
		}

		// ---- 6. the maps
		c5, d10 := mapQ(d0, "cosMap", "cos", 5), mapQ(d0, "dscpMap", "dscp", 10)
		cTo, dTo := 3, 4
		if c5.Eq(3) {
			cTo = 4
		}
		if d10.Eq(4) {
			dTo = 5
		}
		step("CoS 5 to queue "+itoa(cTo), "/api/qos/cos-map", labkit.M{"cos": 5, "queue": cTo}, func(d, _ labkit.Reply) bool { return mapQ(d, "cosMap", "cos", 5).Eq(cTo) })
		if d0.J("cosMap").Every(func(m labkit.J) bool { return m.G("queue").Eq(m.G("default").V) }) {
			step("CoS map put back with \"Put back the defaults\"", "/api/qos/restore-map", labkit.M{"map": "cos"}, func(d, r labkit.Reply) bool { return mapQ(d, "cosMap", "cos", 5).Eq(c5.V) && r.J("changed").Eq(1) })
		} else {
			step("CoS 5 put back to queue "+c5.S(), "/api/qos/cos-map", labkit.M{"cos": 5, "queue": c5.V}, func(d, _ labkit.Reply) bool { return mapQ(d, "cosMap", "cos", 5).Eq(c5.V) })
		}
		step("DSCP 10 to queue "+itoa(dTo), "/api/qos/dscp-map", labkit.M{"dscp": 10, "queue": dTo}, func(d, _ labkit.Reply) bool { return mapQ(d, "dscpMap", "dscp", 10).Eq(dTo) })
		step("DSCP 10 put back to queue "+d10.S(), "/api/qos/dscp-map", labkit.M{"dscp": 10, "queue": d10.V}, func(d, _ labkit.Reply) bool { return mapQ(d, "dscpMap", "dscp", 10).Eq(d10.V) })
	}

	// ---- 7. put back anything that changed, and compare
	d := status()
	if view(d) != view(d0) {
		k.Say("  differs from the start: " + view(d))
		for _, m := range d0.J("cosMap").L() {
			if !mapQ(d, "cosMap", "cos", m.G("cos").I()).Eq(m.G("queue").V) {
				k.Post("/api/qos/cos-map", labkit.M{"cos": m.G("cos").V, "queue": m.G("queue").V})
			}
		}
		for _, m := range d0.J("dscpMap").L() {
			if !mapQ(d, "dscpMap", "dscp", m.G("dscp").I()).Eq(m.G("queue").V) {
				k.Post("/api/qos/dscp-map", labkit.M{"dscp": m.G("dscp").V, "queue": m.G("queue").V})
			}
		}
		y := pj(d, p)
		if !y.G("trust").Eq(x0.G("trust").V) {
			k.Post("/api/qos/port-trust", labkit.M{"ifIndex": p, "on": x0.G("trust").V})
		}
		if !y.G("rateLimit").Eq(x0.G("rateLimit").V) {
			k.Post("/api/qos/rate-limit", labkit.M{"ifIndex": p, "rate": x0.G("rateLimit").I()})
		}
		if labkit.JSON(portView(y, true).(map[string]any)["shaper"]) != labkit.JSON(portView(x0, true).(map[string]any)["shaper"]) {
			cir := any(0)
			if x0.G("shaper", "on").B() {
				cir = x0.G("shaper", "cir").V
			}
			k.Post("/api/qos/port-shaper", labkit.M{"ifIndex": p, "cir": cir, "cbs": x0.G("shaper", "cbs").V})
		}
		for _, q := range x0.G("queueShaper", "queues").L() {
			if now, ok := qShaped(d, p, q.G("queue").I()); !ok || !now.G("cir").Eq(q.G("cir").V) {
				k.Post("/api/qos/queue-shaper", labkit.M{"ifIndex": p, "queue": q.G("queue").V, "cir": q.G("cir").V, "cbs": q.G("cbs").V})
			}
		}
		d = status()
	}
	k.Check("the mode, ports "+ps+" and "+p2s+" and the maps are as they were", view(d) == view(d0), view(d)+" vs "+view(d0))
	return finish()
}
