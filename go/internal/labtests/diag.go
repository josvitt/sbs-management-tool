package labtests

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// The ARP table, and ping and traceroute from the switch:
//
//  1. Read the ARP table the way a full collection does.
//  2. Ping the switch's own address (answers) and 192.0.2.1 (TEST-NET,
//     never answers), and check a host name is refused.
//  3. Trace to the gateway (default: the first learned ARP entry) and to
//     --far (default 8.8.8.8, at most 8 hops), reading as the page does,
//     then remove each trace.
//  4. Check no ping or traceroute row is left and the saved flag did not
//     change. Ping and traceroute rows are not configuration; nothing is
//     saved.
func init() {
	register(Test{Name: "diag", Usage: "[--gateway=<address>] [--far=<address>]", SNMP: &labkit.Options{Timeout: 10 * time.Second, Retries: 0}, Run: runDiag})
}

func nOf(n int) string {
	if n == 1 {
		return "1 row"
	}
	return strconv.Itoa(n) + " rows"
}

func runDiag(k *labkit.Kit, a Args) int {
	const saved = "1.3.6.1.4.1.9.6.1.101.1.13.0"
	k.RefuseIfAppRunning("")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	numOr := func(oid string) string {
		if n, ok := k.Num(oid); ok {
			return strconv.FormatInt(n, 10)
		}
		return "null"
	}
	saved0 := numOr(saved)
	k.Say("saved flag before: " + saved0)
	var traces []string
	pinged := []string{k.Host, "192.0.2.1"}

	k.Section("ARP, ping and traceroute", func() error {
		// ---- 1. ARP
		h := k.Post("/api/health", labkit.M{"only": []any{"arpTable"}})
		arp := h.J("data", "arpTable")
		if arp.Nil() {
			arp = h.J("arpTable")
		}
		d := h.Error()
		if d == "" {
			d = nOf(arp.Len())
		}
		k.Check("read the ARP table", h.HTTPOK && arp.Len() > 0, d)
		val := func(c labkit.J) string {
			if c.Nil() {
				return ""
			}
			if !c.G("display").Nil() {
				return c.G("display").S()
			}
			return c.G("value").S()
		}
		or := func(s string) string {
			if s == "" {
				return "-"
			}
			return s
		}
		for i, r := range arp.L() {
			if i == 10 {
				break
			}
			k.Say("  " + val(r.G("ip")) + "  " + val(r.G("mac")) + "  VLAN " + or(val(r.G("vlan"))) + "  port " + or(val(r.G("port"))) + "  type " + val(r.G("ipNetToMediaType")))
		}
		k.Check("every row has an address and a MAC", arp.Len() > 0 && arp.Every(func(r labkit.J) bool { return r.G("ip").B() && r.G("mac").B() }))
		gateway := a.Flags["gateway"]
		if gateway == "" && arp.Len() > 0 {
			gateway = val(arp.G("0", "ip"))
		}

		// ---- 2. ping
		short := func(r labkit.Reply, keys ...string) string {
			if e := r.Error(); e != "" {
				return e
			}
			m := labkit.M{}
			for _, key := range keys {
				m[key] = r.M[key]
			}
			return labkit.JSON(m)
		}
		p1 := k.Post("/api/diag/ping", labkit.M{"address": k.Host, "count": 4})
		k.Check("ping the switch itself: 4 of 4 answered", p1.HTTPOK && p1.J("sent").I() == 4 && p1.J("received").I() == 4, short(p1, "sent", "received", "avgMs", "result"))
		p2 := k.Post("/api/diag/ping", labkit.M{"address": "192.0.2.1", "count": 2})
		_, hasAvg := p2.M["avgMs"]
		k.Check("ping 192.0.2.1: nothing answers, result timeout", p2.HTTPOK && p2.J("received").I() == 0 && p2.J("received").V != nil && p2.J("result").S() == "timeout" && hasAvg && p2.M["avgMs"] == nil, short(p2, "sent", "received", "result"))
		p3 := k.Post("/api/diag/ping", labkit.M{"address": "gateway.example"})
		k.Check("a host name is refused with 400", p3.Status == 400, p3.Error())

		// ---- 3. traceroute
		noLonger := regexp.MustCompile(`no longer`)
		trace := func(address string, maxHops int) labkit.J {
			st := k.Post("/api/diag/traceroute/start", labkit.M{"address": address, "maxHops": maxHops})
			d := st.Error()
			if d == "" {
				d = "via " + st.J("via").S()
			}
			if !k.Check("start a traceroute to "+address, st.HTTPOK && st.J("test").B(), d) {
				return labkit.J{}
			}
			test := st.J("test").S()
			traces = append(traces, test)
			var t labkit.Reply
			until := time.Now().Add(2 * time.Minute)
			for time.Now().Before(until) {
				labkit.Wait(2 * time.Second)
				t = k.Post("/api/diag/traceroute/read", labkit.M{"test": test})
				if !t.HTTPOK || t.J("done").B() {
					break
				}
			}
			k.Check("it finishes", t.M != nil && t.HTTPOK && t.J("done").B(), t.Error())
			for _, hp := range t.J("hops").L() {
				var times []string
				for _, x := range hp.G("times").L() {
					if x.Nil() {
						times = append(times, "*")
					} else {
						times = append(times, x.S()+" ms")
					}
				}
				addr := hp.G("address").S()
				if addr == "" {
					addr = "*"
				}
				k.Say("  hop " + hp.G("hop").S() + "  " + addr + "  " + strings.Join(times, " "))
			}
			stop := k.Post("/api/diag/traceroute/stop", labkit.M{"test": test})
			k.Check("remove it", stop.HTTPOK, stop.Error())
			after := k.Post("/api/diag/traceroute/read", labkit.M{"test": test})
			d = after.Error()
			if d == "" {
				d = "still there"
			}
			k.Check("it is gone from the switch", !after.HTTPOK && noLonger.MatchString(after.Error()), d)
			if t.M == nil {
				return labkit.J{}
			}
			return labkit.J{V: map[string]any(t.M)}
		}
		if gateway != "" {
			t := trace(gateway, 4)
			h0 := t.G("hops", "0")
			k.Check("the gateway is reached at hop 1", t.G("reached").B() && h0.G("address").S() == gateway && h0.G("answered").N() > 0, h0.String())
		} else {
			k.Say("no gateway in the ARP table; its trace is skipped")
		}
		far := a.Flags["far"]
		if far == "" {
			far = "8.8.8.8"
		}
		t2 := trace(far, 8)
		n := t2.G("hops").Len()
		k.Check("the far trace lists its hops, at most 8", n > 0 && n <= 8 && t2.G("hops", "0", "answered").N() > 0, nOf(n))
		return nil
	})

	// ---- 4. nothing left
	for _, test := range traces {
		k.Post("/api/diag/traceroute/stop", labkit.M{"test": test})
	}
	var leftTraces, leftPings []string
	for _, test := range traces {
		if _, ok := k.Num(reads.TraceStatusOID(test)); ok {
			leftTraces = append(leftTraces, test)
		}
	}
	for _, ip := range pinged {
		if _, ok := k.Num(reads.PingStatusOID(ip)); ok {
			leftPings = append(leftPings, ip)
		}
	}
	k.Check("no traceroute row is left", len(leftTraces) == 0, strings.Join(leftTraces, ", "))
	k.Check("no ping row is left", len(leftPings) == 0, strings.Join(leftPings, ", "))
	saved1 := numOr(saved)
	k.Check("the saved flag did not change", saved1 == saved0, saved0+" then "+saved1)
	restored := len(leftTraces) == 0 && len(leftPings) == 0
	closing := "NOT RESTORED"
	if restored {
		closing = "RESTORED OK"
	}
	return k.Finish(closing, restored, "Nothing was saved to startup.")
}
