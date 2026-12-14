package labtests

import (
	"regexp"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// dos-filters: the per-port DoS filter pages (SYN Filtering, SYN Rate
// Protection, ICMP Filtering, IP Fragments Filtering) through the app's own
// routes, on one port (default 4) with TEST-NET addresses only.
//
//  1. With DoS prevention not set to include per-port rules, an add is
//     refused by the app before anything is sent.
//  2. DoS prevention set to all rules (when it was not).
//  3. Each kind of filter added, read back through /api/security/status,
//     removed, and read back gone: SYN to 192.0.2.10/32 port 80, SYN to
//     every address and port, ICMP to 192.0.2.0/24, fragments to every
//     address, a SYN rate limit of 300 to 192.0.2.20/32.
//  4. The mode put back; both tables as they were.
//
// Nothing is saved to startup.
func init() {
	register(Test{Name: "dos-filters", Usage: "[port ifIndex] [results folder]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runDosFilters})
}

func runDosFilters(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	dos := func() labkit.J { return k.Post("/api/security/status", nil).J("dos") }
	count := func(d labkit.J) int { return d.G("denyRules").Len() + d.G("synRates").Len() }
	d0 := dos()
	mode0 := d0.G("mode").S()
	k.Sayf("DoS prevention mode %q, %d per-port filters before; port ifIndex %d", mode0, count(d0), ifx)
	if mode0 == "" {
		k.Check("the security reader answered", false, d0.String())
		return k.Finish("NOT STARTED", false, "-")
	}

	setMode := func(m string) bool {
		r := k.Post("/api/security/dos", labkit.M{"mode": m})
		ok := r.HTTPOK && dos().G("mode").S() == m
		k.Check("DoS prevention set to "+m, ok, r.Error())
		return ok
	}

	k.Section("refused before the switch while per-port rules are out", func() error {
		if mode0 == "all" || mode0 == "per-port" {
			k.Say("SKIP: the mode already includes per-port rules")
			return nil
		}
		r := k.Post("/api/security/dos-filter/add", labkit.M{"ifIndex": ifx, "kind": "icmp", "ip": "192.0.2.0", "mask": "255.255.255.0"})
		k.Check("an ICMP filter is refused with the mode named", !r.HTTPOK && regexp.MustCompile(`System-Level and Interface-Level`).MatchString(r.Error()), r.Error())
		k.Check("and nothing was made", count(dos()) == count(d0))
		return nil
	})

	if mode0 != "all" && !setMode("all") {
		return k.Finish("NOT RESTORED", false, "")
	}

	k.Section("each filter added and removed", func() error {
		for _, f := range []struct {
			what string
			body labkit.M
			list string
			is   func(labkit.J) bool
		}{
			{"SYN filter to 192.0.2.10/32 port 80", labkit.M{"kind": "syn", "ip": "192.0.2.10", "mask": "255.255.255.255", "port": 80}, "denyRules",
				func(r labkit.J) bool {
					return r.G("type").S() == "syn" && r.G("ip").S() == "192.0.2.10" && r.G("port").I() == 80
				}},
			{"SYN filter to all addresses, all ports", labkit.M{"kind": "syn", "ip": "any", "port": 0}, "denyRules",
				func(r labkit.J) bool {
					return r.G("type").S() == "syn" && r.G("ip").S() == "0.0.0.0" && r.G("port").I() == 0
				}},
			{"ICMP filter to 192.0.2.0/24", labkit.M{"kind": "icmp", "ip": "192.0.2.0", "mask": "255.255.255.0"}, "denyRules",
				func(r labkit.J) bool { return r.G("type").S() == "icmp" && r.G("mask").S() == "255.255.255.0" }},
			{"fragments filter to all addresses", labkit.M{"kind": "fragmented", "ip": "any"}, "denyRules",
				func(r labkit.J) bool { return r.G("type").S() == "fragmented" && r.G("ip").S() == "0.0.0.0" }},
			{"SYN rate limit 300 to 192.0.2.20/32", labkit.M{"kind": "rate", "ip": "192.0.2.20", "rate": 300}, "synRates",
				func(r labkit.J) bool { return r.G("ip").S() == "192.0.2.20" && r.G("rate").I() == 300 }},
		} {
			f.body["ifIndex"] = ifx
			on := func() bool {
				return dos().G(f.list).Some(func(r labkit.J) bool { return r.G("ifIndex").I() == ifx && f.is(r) })
			}
			r := k.Post("/api/security/dos-filter/add", f.body)
			k.Check(f.what+" added", r.HTTPOK && on(), r.Error()+" via "+r.J("via").S())
			r = k.Post("/api/security/dos-filter/remove", f.body)
			k.Check(f.what+" removed", r.HTTPOK && !on(), r.Error())
		}
		return nil
	})

	if mode0 != "all" {
		setMode(mode0)
	}
	d1 := dos()
	ok := d1.G("mode").S() == mode0 && count(d1) == count(d0)
	k.Check("the mode and the filter tables are as they were", ok, d1.G("mode").S())
	closing := "RESTORED OK"
	if !ok {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, ok, "")
}
