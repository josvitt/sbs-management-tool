package labtests

import (
	"strconv"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// fhs: IPv6 First Hop Security through the app's own routes. Every change
// is put back, and nothing is saved to startup.
//
//  1. Reads /api/fhs/status.
//  2. Each of the six features turned on for one VLAN (--vlan, default 1)
//     and off again, read back after each.
//  3. Each switch-wide setting changed to a test value and put back, the
//     min/max pairs together.
//  4. The counters cleared.
//  5. Checks every VLAN list and setting is as it was.
func init() {
	register(Test{Name: "fhs", Usage: "[--vlan=1]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runFhs})
}

func runFhs(k *labkit.Kit, a Args) int {
	vlan := 1
	if v, ok := a.Flags["vlan"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 4094 {
			k.Say("--vlan takes a VLAN from 1 to 4094")
			return 2
		}
		vlan = n
	}
	const saved = "1.3.6.1.4.1.9.6.1.101.1.13.0"
	if st, ok := k.Num(saved); ok {
		k.Sayf("unsaved state before: %d (1 = saved, 2 = unsaved changes)", st)
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	read := func() labkit.Reply { return k.Post("/api/fhs/status", nil) }
	view := func(r labkit.Reply) string {
		return labkit.JSON(labkit.M{"features": r.J("features").V, "settings": r.J("settings").V})
	}
	onFor := func(r labkit.Reply, key string) bool {
		f, ok := r.J("features").Find(func(x labkit.J) bool { return x.G("key").S() == key })
		return ok && f.G("vlans").Some(func(v labkit.J) bool { return v.I() == vlan })
	}

	// ---- 1. read
	s0 := read()
	if !k.Check("read the first hop security settings", s0.HTTPOK && s0.J("supported").IsTrue(), s0.Error()) {
		return k.Finish("", true, "")
	}
	before := view(s0)
	k.Say("  before: " + before)

	// ---- 2. each feature on and off for the VLAN
	for _, f := range []string{"fhs", "raGuard", "dhcpGuard", "ndInspection", "binding", "sourceGuard"} {
		was := onFor(s0, f)
		for _, want := range []bool{!was, was} {
			r := k.Post("/api/fhs/vlan", labkit.M{"feature": f, "vlan": vlan, "on": want})
			s := read()
			k.Check(f+" "+onOff(want)+" for VLAN "+itoa(vlan)+" (via "+r.J("via").S()+")", r.HTTPOK && onFor(s, f) == want, r.Error())
		}
	}

	// ---- 3. the switch-wide settings
	set := s0.J("settings")
	orig := func(path ...string) any { return set.G(path...).V }
	flip := func(path ...string) any { return !set.G(path...).B() }
	cases := []struct {
		label string
		test  labkit.M
		back  labkit.M
	}{
		{"log dropped packets", labkit.M{"logDrop": flip("logDrop")}, labkit.M{"logDrop": orig("logDrop")}},
		{"ND inspection: check the source MAC", labkit.M{"ndInspection.validateMac": flip("ndInspection", "validateMac")}, labkit.M{"ndInspection.validateMac": orig("ndInspection", "validateMac")}},
		{"ND inspection: drop unsecured", labkit.M{"ndInspection.dropUnsecured": flip("ndInspection", "dropUnsecured")}, labkit.M{"ndInspection.dropUnsecured": orig("ndInspection", "dropUnsecured")}},
		{"ND inspection: minimum security level 3", labkit.M{"ndInspection.secLevelMin": 3}, labkit.M{"ndInspection.secLevelMin": orig("ndInspection", "secLevelMin")}},
		{"RA guard: hop limits 10 to 200", labkit.M{"raGuard.hopLimitMin": 10, "raGuard.hopLimitMax": 200},
			labkit.M{"raGuard.hopLimitMin": orig("raGuard", "hopLimitMin"), "raGuard.hopLimitMax": orig("raGuard", "hopLimitMax")}},
		{"RA guard: managed flag must be on", labkit.M{"raGuard.managedFlag": "must-be-on"}, labkit.M{"raGuard.managedFlag": orig("raGuard", "managedFlag")}},
		{"RA guard: other flag must be off", labkit.M{"raGuard.otherFlag": "must-be-off"}, labkit.M{"raGuard.otherFlag": orig("raGuard", "otherFlag")}},
		{"RA guard: router preference low to high", labkit.M{"raGuard.prefMin": "low", "raGuard.prefMax": "high"},
			labkit.M{"raGuard.prefMin": orig("raGuard", "prefMin"), "raGuard.prefMax": orig("raGuard", "prefMax")}},
		{"DHCPv6 guard: preference 1 to 200", labkit.M{"dhcpGuard.prefMin": 1, "dhcpGuard.prefMax": 200},
			labkit.M{"dhcpGuard.prefMin": orig("dhcpGuard", "prefMin"), "dhcpGuard.prefMax": orig("dhcpGuard", "prefMax")}},
		{"neighbor binding: lifetime 600 s", labkit.M{"binding.lifetime": 600}, labkit.M{"binding.lifetime": orig("binding", "lifetime")}},
		{"neighbor binding: log events", labkit.M{"binding.logBinding": flip("binding", "logBinding")}, labkit.M{"binding.logBinding": orig("binding", "logBinding")}},
		{"neighbor binding: prefix validation", labkit.M{"binding.prefixValidation": flip("binding", "prefixValidation")}, labkit.M{"binding.prefixValidation": orig("binding", "prefixValidation")}},
		{"neighbor binding: every address method", labkit.M{"binding.addressConfig": "all"}, labkit.M{"binding.addressConfig": orig("binding", "addressConfig")}},
		{"neighbor binding: limits 50, 20 and 10", labkit.M{"binding.maxPerVlan": 50, "binding.maxPerPort": 20, "binding.maxPerMac": 10},
			labkit.M{"binding.maxPerVlan": orig("binding", "maxPerVlan"), "binding.maxPerPort": orig("binding", "maxPerPort"), "binding.maxPerMac": orig("binding", "maxPerMac")}},
	}
	for _, c := range cases {
		r := k.Post("/api/fhs/settings", labkit.M{"set": c.test})
		s := read()
		ok := r.HTTPOK
		for key, want := range c.test {
			if got := s.J("settings").G(splitDot(key)...); !got.Eq(want) {
				ok = false
				k.Sayf("  %s reads %s, wanted %v", key, got.String(), want)
			}
		}
		k.Check(c.label, ok, r.Error())
		b := k.Post("/api/fhs/settings", labkit.M{"set": c.back})
		k.Check(c.label+": put back", b.HTTPOK, b.Error())
	}
	// A min above its max is refused by the app before anything is sent.
	bad := k.Post("/api/fhs/settings", labkit.M{"set": labkit.M{"raGuard.hopLimitMin": 200, "raGuard.hopLimitMax": 100}})
	why := "the app took it"
	if !bad.HTTPOK {
		why = bad.Error()
	}
	k.Check("a minimum hop limit above the maximum is refused", !bad.HTTPOK, why)

	// ---- 4. counters
	c := k.Post("/api/fhs/clear-counters", nil)
	k.Check("clear the counters", c.HTTPOK, c.Error())

	// ---- 5. as it was
	after := read()
	same := view(after) == before
	if !same {
		k.Say("  after:  " + view(after))
	}
	if st, ok := k.Num(saved); ok {
		k.Sayf("unsaved state after: %d", st)
	}
	if same {
		return k.Finish("RESTORED OK", true, "Every VLAN list and setting is as it was.")
	}
	return k.Finish("NOT RESTORED", false, "A first hop security setting differs from before the test.")
}

// splitDot is "a.b" as ["a", "b"].
func splitDot(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}
