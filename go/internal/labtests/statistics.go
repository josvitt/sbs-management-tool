package labtests

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// statistics: the Watch > Statistics pages through the app's own routes.
// /api/stats/status is checked against the switch's own counters read
// straight after it (a counter only goes up), Port Utilization comes from
// two collections in a row, and GVRP is turned on for a few seconds to see
// its counter rows come back, then put back off. Nothing is saved.
func init() {
	register(Test{Name: "statistics", Run: runStatistics, Minutes: 6,
		NotInAll: "turns GVRP on for a few seconds; run it by name"})
}

func runStatistics(k *labkit.Kit, a Args) int {
	const saved = vendor + ".1.13.0"
	const gvrpOn = "1.3.6.1.2.1.17.7.1.1.5.0"
	const dot1xOn = "1.0.8802.1.1.1.1.1.1.0"
	const portGvrp = "1.3.6.1.2.1.17.7.1.4.5.1.4.1" // dot1qPortGvrpStatus, bridge port 1
	if b, _ := k.Get(saved); len(b) > 0 {
		k.Sayf("  unsaved before: %s (1 saved, 2 unsaved)", valueWords(b[0].Value))
	}
	if d, _ := k.Text("1.3.6.1.2.1.1.1.0"); d != "" {
		k.Sayf("  sysDescr: %s", d)
	}
	spec := labkit.Spec{Objects: []string{portGvrp, gvrpOn}}
	before, err := k.Snapshot(spec)
	if !k.Check("record GVRP's state", err == nil, errText(err)) {
		return k.Finish("RESTORED OK", true, "Nothing was written.")
	}
	if !k.Check("start the app", k.StartApp() == nil) {
		return k.Finish("RESTORED OK", true, "Nothing was written.")
	}
	defer k.Stop()

	k.Section("Statistics against the switch's own counters", func() error {
		r := k.Post("/api/stats/status", nil)
		if !k.Check("read /api/stats/status", r.HTTPOK, r.Error()) {
			return nil
		}
		ifs := r.J("interfaces")
		k.Check("interface rows for the ports", ifs.Len() >= 24, fmt.Sprintf("%d rows", ifs.Len()))
		k.Check("Etherlike rows", r.J("etherlike").Len() >= 24, fmt.Sprintf("%d rows", r.J("etherlike").Len()))
		k.Check("RMON rows", r.J("rmon").Len() >= 24, fmt.Sprintf("%d rows", r.J("rmon").Len()))
		k.Check("sFlow rows", r.J("sflow").Len() >= 24, fmt.Sprintf("%d rows", r.J("sflow").Len()))
		dx, _ := k.Num(dot1xOn)
		k.Check("802.1x EAP is read only while 802.1x is on", r.J("eap", "on").B() == (dx == 1),
			fmt.Sprintf("dot1xPaeSystemAuthControl %d, eap.on %v, %d rows", dx, r.J("eap", "on").B(), r.J("eap", "ports").Len()))
		gv, _ := k.Num(gvrpOn)
		k.Check("GVRP follows dot1qGvrpStatus", r.J("gvrp", "on").B() == (gv == 1), fmt.Sprintf("dot1qGvrpStatus %d", gv))
		k.Sayf("  single policer rows %d, aggregate policer rows %d", r.J("policers", "single").Len(), r.J("policers", "aggregate").Len())

		// The busiest port's counters, read again straight from the switch.
		var row labkit.J
		best := -1.0
		for _, x := range ifs.L() {
			if v := x.G("rxOctets").N(); v > best {
				best, row = v, x
			}
		}
		if row.V == nil {
			return nil
		}
		ix := itoa(row.G("ifIndex").I())
		pairs := []struct{ name, oid string }{
			{"rxOctets", "1.3.6.1.2.1.31.1.1.1.6." + ix},
			{"rxUnicast", "1.3.6.1.2.1.31.1.1.1.7." + ix},
			{"txOctets", "1.3.6.1.2.1.31.1.1.1.10." + ix},
		}
		for _, p := range pairs {
			got, err := k.Get(p.oid)
			if err != nil || len(got) == 0 {
				k.Check("read "+p.name+" directly", false, errText(err))
				continue
			}
			now, was := labkit.Num(got[0].Value), row.G(p.name).N()
			k.Check(fmt.Sprintf("ifIndex %s %s: app %.0f, switch now %.0f", ix, p.name, was, now), now >= was && now-was < 5e9)
		}
		rm, _ := r.J("rmon").Find(func(x labkit.J) bool { return itoa(x.G("ifIndex").I()) == ix })
		if rm.V != nil {
			got, _ := k.Get("1.3.6.1.2.1.16.1.1.1.5." + ix)
			if len(got) > 0 {
				now, was := labkit.Num(got[0].Value), rm.G("packets").N()
				k.Check(fmt.Sprintf("ifIndex %s RMON packets: app %.0f, switch now %.0f", ix, was, now), now >= was)
			}
		}
		return nil
	})

	k.Section("Port Utilization from two collections", func() error {
		if !k.Check("save the switch in the app", k.SaveSwitch(3600) == nil) {
			return nil
		}
		k.Do("POST", "/api/collect/now", labkit.M{"target": k.TargetJSON()})
		labkit.Wait(15 * time.Second)
		k.Do("POST", "/api/collect/now", labkit.M{"target": k.TargetJSON()})
		snap := k.Do("GET", "/api/collector/snapshot?host="+url.QueryEscape(k.Host), nil).J("data")
		pu := snap.G("health", "portUtilization")
		if pu.Nil() {
			pu = snap.G("portUtilization")
		}
		ports := pu.G("ports")
		k.Check("utilization for the ports", ports.Len() >= 24, fmt.Sprintf("%d rows over %v s", ports.Len(), pu.G("seconds").V))
		var busy []string
		for _, p := range ports.L() {
			if p.G("rx").N() > 0 || p.G("tx").N() > 0 {
				busy = append(busy, fmt.Sprintf("%v rx %v%% tx %v%%", p.G("index").V, p.G("rx").V, p.G("tx").V))
			}
		}
		k.Sayf("  ports with traffic: %s", strings.Join(busy, "; "))
		k.Check("every value is 0 to 100 or empty", ports.Every(func(p labkit.J) bool {
			for _, f := range []string{"rx", "tx"} {
				if v := p.G(f); !v.Nil() && (v.N() < 0 || v.N() > 100) {
					return false
				}
			}
			return true
		}))
		return nil
	})

	k.Section("GVRP counters while GVRP is on", func() error {
		if err := k.Set(snmpx.SetVB{OID: gvrpOn, Type: 2, Value: int64(1)}); !k.Check("turn GVRP on", err == nil, errText(err)) {
			return nil
		}
		labkit.Wait(5 * time.Second)
		look := func(when string) int {
			for _, t := range []string{vendor + ".64.4.1.1", vendor + ".64.5.1.1"} {
				vbs, err := k.Walk(t)
				first := ""
				if len(vbs) > 0 {
					first = strings.TrimPrefix(vbs[0].OID, t+".")
				}
				k.Sayf("  %s: walk %s: %d rows, first index %q %s", when, t, len(vbs), first, errText(err))
			}
			r := k.Post("/api/stats/status", nil)
			k.Check("GVRP reads as on ("+when+")", r.J("gvrp", "on").IsTrue())
			n := r.J("gvrp", "ports").Len()
			if n > 0 {
				k.Sayf("  first row: %s", r.J("gvrp", "ports").L()[0].String())
			}
			return n
		}
		ps, _ := k.Num(portGvrp)
		k.Sayf("  dot1qPortGvrpStatus.1: %d (1 on, 2 off)", ps)
		n := look("GVRP on")
		if n == 0 && ps != 1 {
			// The counters may only exist where a port takes part in GVRP.
			if err := k.Set(snmpx.SetVB{OID: portGvrp, Type: 2, Value: int64(1)}); k.Check("turn GVRP on for port 1", err == nil, errText(err)) {
				labkit.Wait(5 * time.Second)
				n = look("GVRP on for port 1")
			}
		}
		// On .253 (4.1.9.92, 14 Dec 2026) both tables stayed empty with
		// GVRP on, also for port 1 with no GVRP neighbour: Empty, so
		// support is unproven, not refused. The page then has no rows.
		k.Sayf("  GVRP counter rows: %d (Empty when 0: unproven, not unsupported)", n)
		return nil
	})

	k.Restored(k.PutBack(before, portGvrp, gvrpOn))
	if b, _ := k.Get(saved); len(b) > 0 {
		k.Sayf("  unsaved after: %s", valueWords(b[0].Value))
	}
	return k.Finish("", true, "GVRP was turned on for a few seconds and put back; nothing was saved.")
}

// valueWords is a raw SNMP value as text: bytes as hex, with the text too
// when it is printable.
func valueWords(v any) string {
	if b, ok := v.([]byte); ok {
		w := fmt.Sprintf("hex %x", b)
		if printable(b) {
			w += " (" + string(b) + ")"
		}
		return w
	}
	return fmt.Sprint(v)
}

func printable(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}
