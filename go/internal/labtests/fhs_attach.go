package labtests

import (
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// fhs-attach: IPv6 first hop security policies, their VLAN attachments and
// FHS Status through the app's own routes, on a throwaway VLAN (--vlan,
// default 3990, made for the test and removed after) and a test port
// (--port, default ifIndex 4, gi1/0/4). Never VLAN 1 or the uplink. Every
// change is put back, and nothing is saved to startup.
//
//  1. Reads /api/fhs/status.
//  2. For each feature: makes policy sbslab with a setting, changes the
//     setting, and (but for source guard, which is port only) attaches it to
//     the VLAN. FHS Status for the port in that VLAN shows it as the VLAN
//     policy. The running config shows the RA guard attachment.
//  3. Attaches the RA guard policy to the port for the VLAN through the
//     route the page keeps read only (the switch leaves SNMP-made port
//     attachments out of its running config), checks FHS Status shows it,
//     and removes it.
//  4. Detaches and deletes every policy, and checks the read is as before.
func init() {
	register(Test{Name: "fhs-attach", Usage: "[--port=4] [--vlan=3990]", Minutes: 10,
		SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runFhsAttach})
}

func runFhsAttach(k *labkit.Kit, a Args) int {
	port, vlan := 4, 3990
	for _, f := range []struct {
		name   string
		to     *int
		lo, hi int
	}{{"port", &port, 1, 999}, {"vlan", &vlan, 2, 4094}} {
		if v, ok := a.Flags[f.name]; ok {
			n, err := strconv.Atoi(v)
			if err != nil || n < f.lo || n > f.hi {
				k.Sayf("--%s takes %d to %d", f.name, f.lo, f.hi)
				return 2
			}
			*f.to = n
		}
	}
	const saved = "1.3.6.1.4.1.9.6.1.101.1.13.0"
	if st, ok := k.Num(saved); ok {
		k.Sayf("unsaved state before: %d (1 = saved, 2 = unsaved changes)", st)
	}
	made, undoVlan, err := k.EnsureVlan(vlan)
	if !k.Check("VLAN "+itoa(vlan)+" is there for the test", err == nil, errText(err)) {
		return k.Finish("NOT STARTED", false, "-")
	}
	if made {
		k.Sayf("  made VLAN %d for the test", vlan)
	}
	defer undoVlan()
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}

	read := func() labkit.Reply { return k.Post("/api/fhs/status", nil) }
	view := func(r labkit.Reply) string {
		return labkit.JSON(labkit.M{"policies": r.J("policies").V, "ports": r.J("portAttachments").V, "vlans": r.J("vlanAttachments").V})
	}
	policy := func(r labkit.Reply, f, name string) (labkit.J, bool) {
		return r.J("policies").Find(func(x labkit.J) bool { return x.G("feature").S() == f && x.G("name").S() == name })
	}
	active := func(f string) labkit.J {
		r := k.Post("/api/fhs/active", labkit.M{"ifIndex": port, "vlan": vlan})
		got, _ := r.J("features").Find(func(x labkit.J) bool { return x.G("key").S() == f })
		return got
	}

	s0 := read()
	if !k.Check("read the first hop security policies", s0.HTTPOK && s0.J("supported").IsTrue(), s0.Error()) {
		return k.Finish("", true, "")
	}
	before := view(s0)
	k.Say("  before: " + before)
	for _, f := range []string{"fhs", "raGuard", "dhcpGuard", "ndInspection", "binding", "sourceGuard"} {
		if _, there := policy(s0, f, "sbslab"); there {
			k.Check("no "+f+" policy sbslab is left from an earlier run", false, "delete it first")
			return k.Finish("NOT STARTED", false, "-")
		}
	}

	// ---- 2. a policy in each feature, edited and attached to the VLAN
	cases := []struct {
		feature  string
		set, edt labkit.M
	}{
		{"fhs", labkit.M{"logDrop": "on"}, labkit.M{"logDrop": "off"}},
		{"raGuard", labkit.M{"role": "router", "hopLimitMin": 10}, labkit.M{"hopLimitMin": 20, "managedFlag": "must-be-on"}},
		{"dhcpGuard", labkit.M{"role": "server", "prefMin": 1}, labkit.M{"prefMin": 5}},
		{"ndInspection", labkit.M{"role": "router"}, labkit.M{"validateMac": "on"}},
		{"binding", labkit.M{"role": "internal", "maxPerPort": 5}, labkit.M{"maxPerPort": "none"}},
		{"sourceGuard", labkit.M{"trusted": "on"}, labkit.M{"trusted": "off"}},
	}
	settingsAre := func(f string, want labkit.M) bool {
		p, ok := policy(read(), f, "sbslab")
		if !ok {
			return false
		}
		for key, v := range want {
			got := p.G("settings", key)
			if v == "none" {
				// A policy reads back the switch's own "none" number (-2 for
				// the binding limits), as the page takes it.
				v = -2
			}
			if !got.Eq(v) {
				k.Sayf("  %s %s reads %s, wanted %v", f, key, got.String(), v)
				return false
			}
		}
		return true
	}
	for _, c := range cases {
		r := k.Post("/api/fhs/policy", labkit.M{"feature": c.feature, "name": "sbslab", "set": c.set, "create": true})
		k.Check(c.feature+": add policy sbslab (via "+r.J("via").S()+")", r.HTTPOK && settingsAre(c.feature, c.set), r.Error())
		r = k.Post("/api/fhs/policy", labkit.M{"feature": c.feature, "name": "sbslab", "set": c.edt})
		k.Check(c.feature+": edit policy sbslab", r.HTTPOK && settingsAre(c.feature, c.edt), r.Error())
		if c.feature == "sourceGuard" {
			continue
		}
		r = k.Post("/api/fhs/policy/vlans", labkit.M{"feature": c.feature, "name": "sbslab", "vlans": itoa(vlan)})
		p, _ := policy(read(), c.feature, "sbslab")
		k.Check(c.feature+": attach sbslab to VLAN "+itoa(vlan), r.HTTPOK && p.G("vlans").Len() == 1 && p.G("vlans").Some(func(v labkit.J) bool { return v.I() == vlan }), r.Error())
		act := active(c.feature)
		k.Check(c.feature+": FHS Status shows sbslab as the VLAN policy", act.G("vlanPolicy").S() == "sbslab", act.String())
	}
	run := runningWith(k, "interface vlan "+itoa(vlan), "ipv6 nd raguard attach-policy")
	k.Check("the running config shows the RA guard VLAN attachment", strings.Contains(run, "ipv6 nd raguard attach-policy sbslab"), run)

	// ---- 3. a port attachment through the route the page keeps read only
	r := k.Post("/api/fhs/port-policy", labkit.M{"feature": "raGuard", "ifIndex": port, "name": "sbslab", "vlans": itoa(vlan), "create": true})
	act := active("raGuard")
	k.Check("RA guard: attach sbslab to the port for VLAN "+itoa(vlan)+" (via "+r.J("via").S()+")", r.HTTPOK && act.G("portPolicy").S() == "sbslab", r.Error()+" "+act.String())
	bi := k.Post("/api/fhs/port-policy", labkit.M{"feature": "raGuard", "ifIndex": port, "name": "vlan_default", "vlans": "all", "create": true})
	why := "the app took it"
	if !bi.HTTPOK {
		why = bi.Error()
	}
	k.Check("a built-in policy on a port is refused", !bi.HTTPOK, why)
	r = k.Post("/api/fhs/port-policy/remove", labkit.M{"feature": "raGuard", "ifIndex": port, "name": "sbslab"})
	act = active("raGuard")
	// With no attachment of its own, the port reads the built-in port_default.
	k.Check("RA guard: remove the port attachment", r.HTTPOK && act.G("portPolicy").S() != "sbslab", r.Error()+" "+act.String())

	// ---- 4. detach and delete, then compare
	for _, c := range cases {
		if c.feature != "sourceGuard" {
			r := k.Post("/api/fhs/policy/vlans", labkit.M{"feature": c.feature, "name": "sbslab", "vlans": ""})
			k.Check(c.feature+": detach sbslab from the VLAN", r.HTTPOK, r.Error())
		}
		r := k.Post("/api/fhs/policy/remove", labkit.M{"feature": c.feature, "name": "sbslab"})
		_, left := policy(read(), c.feature, "sbslab")
		k.Check(c.feature+": delete policy sbslab", r.HTTPOK && !left, r.Error())
	}
	after := read()
	same := view(after) == before
	if !same {
		k.Say("  after:  " + view(after))
	}
	if st, ok := k.Num(saved); ok {
		k.Sayf("unsaved state after: %d", st)
	}
	if same {
		return k.Finish("RESTORED OK", true, "Every policy and attachment is as it was.")
	}
	return k.Finish("NOT RESTORED", false, "A first hop security policy or attachment differs from before the test.")
}
