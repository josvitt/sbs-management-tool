package labtests

import (
	"os"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// qos-advanced: TCP congestion avoidance, the VLAN ingress rate limit and
// QoS advanced mode, through the app's own routes. An aggregate policer, a
// class map, a policy map holding the class (send to a queue, then set
// DSCP, through the policer) are made, the policy bound to the test port
// in advanced mode, then all taken apart. The ACL the class matches is made
// and removed with config lines (the ACL page makes ACLs in the browser).
// Each step is read back through /api/qos/status; the tables are
// snapshotted first and compared at the end, and running is compared with
// the copy taken first. VLAN 3999 and 198.18.99.0/24 are the test's own.
// Nothing is saved to startup.
func init() {
	register(Test{Name: "qos-advanced", Usage: "<address> [results folder] [--port=gi1/0/4] [--ifindex=4]", Minutes: 8,
		SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runQosAdvanced})
}

func runQosAdvanced(k *labkit.Kit, a Args) int {
	if _, err := labkit.AssertLabHost(a.Host, os.Getenv); !k.Check("this is the lab switch", err == nil, errText(err)) {
		return k.Finish("", false, "-")
	}
	port, ifx := a.Flags["port"], 4
	if port == "" {
		port = "gi1/0/4"
	}
	if n := a.Flags["ifindex"]; n != "" {
		ifx = int(labkit.Num(n))
	}
	const unsaved = qmV + ".1.13.0"
	if v, ok := k.Num(unsaved); ok {
		k.Sayf("  unsaved changes before (1 saved, 2 unsaved): %d", v)
	}
	spec := labkit.Spec{
		Objects: []string{qmV + ".88.46.1.2.1", qmV + ".88.46.1.3.1", qmV + ".88.46.1.4.1", qmV + ".88.46.1.5.1", qmV + ".146.2.0",
			qmV + ".88.13.1.3." + itoa(ifx) + ".2"},
		Tables: []string{qmV + ".88.9", qmV + ".88.10", qmV + ".88.11", qmV + ".88.39", qmV + ".59.6.8"},
	}
	before, err := k.Snapshot(spec)
	if !k.Check("the QoS tables read", err == nil && len(before) > 0, errText(err)) {
		return k.Finish("RESTORED OK", false, "Nothing was changed.")
	}
	running, err := k.FetchConfig("running", 60*time.Second)
	if !k.Check("running copied to this PC", err == nil && running != "", errText(err)) {
		return k.Finish("RESTORED OK", false, "Nothing was changed.")
	}
	if !k.Check("running does not use VLAN 3999, 198.18.99.0/24 or sbs-lab names",
		!strings.Contains(running, "198.18.99.") && !strings.Contains(running, "3999") && !strings.Contains(running, "sbs-lab"), "pick another VLAN and range") {
		return k.Finish("RESTORED OK", false, "Nothing was changed.")
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	status := func() labkit.Reply { return k.Post("/api/qos/status", nil) }
	step := func(label, url string, body labkit.M, test func(d labkit.Reply) bool) (labkit.Reply, labkit.Reply) {
		r := k.Post(url, body)
		d := status()
		l := label
		if r.J("via").B() {
			l += " (" + r.J("via").S() + ")"
		}
		if r.J("refused").Len() > 0 {
			l += " after " + r.J("refused").String()
		}
		k.Check(l, r.HTTPOK && test(d), r.Error())
		return r, d
	}
	named := func(d labkit.Reply, list, name string) labkit.J {
		x, _ := d.J("advanced", list).Find(func(e labkit.J) bool { return e.G("name").S() == name })
		return x
	}
	runningNow := func(label string) string {
		now, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Check(label+": running copied back", false, errText(err))
			return ""
		}
		_, added := cfgcopy.ConfigChanges(running, now)
		for _, l := range added {
			k.Say("    + " + strings.TrimSpace(l))
		}
		return now
	}

	d := status()
	k.Sayf("  mode %s, TCP congestion %s, VLAN rates %s, ports trusted %s", d.J("mode").S(), d.J("tcpCongestion").String(),
		d.J("vlanRates").String(), d.J("advancedPortsTrusted").String())

	// ---- TCP congestion avoidance (from the next reboot; no reboot here) ----
	if k.Check("TCP congestion avoidance is reported", d.J("tcpCongestion").B()) {
		was := d.J("tcpCongestion", "afterReboot").B()
		step("TCP congestion avoidance after a restart flipped", "/api/qos/tcp-congestion", labkit.M{"on": !was},
			func(d labkit.Reply) bool { return d.J("tcpCongestion", "afterReboot").B() == !was })
		runningNow("TCP congestion")
		step("TCP congestion avoidance after a restart back", "/api/qos/tcp-congestion", labkit.M{"on": was},
			func(d labkit.Reply) bool { return d.J("tcpCongestion", "afterReboot").B() == was })
	}

	// ---- VLAN ingress rate limit ----
	k.Section("VLAN ingress rate limit", func() error {
		_, undo, err := k.EnsureVlan(3999)
		if !k.Check("VLAN 3999 there", err == nil, errText(err)) {
			return nil
		}
		defer undo()
		rate := func(cir int) func(d labkit.Reply) bool {
			return func(d labkit.Reply) bool {
				x, ok := d.J("vlanRates").Find(func(e labkit.J) bool { return e.G("vlan").Eq(3999) })
				if cir == 0 {
					return !ok
				}
				return ok && x.G("cir").Eq(cir)
			}
		}
		step("VLAN 3999 limited to 1000 kb/s", "/api/qos/vlan-rate", labkit.M{"vlan": 3999, "cir": 1000, "cbs": 4096}, rate(1000))
		runningNow("VLAN rate")
		step("VLAN 3999 limit changed to 2000 kb/s", "/api/qos/vlan-rate", labkit.M{"vlan": 3999, "cir": 2000, "cbs": 4096}, rate(2000))
		step("VLAN 3999 limit removed", "/api/qos/vlan-rate", labkit.M{"vlan": 3999, "cir": 0}, rate(0))
		return nil
	})

	// ---- advanced mode ----
	k.Section("advanced mode", func() error {
		acl := "ip access-list extended sbs-lab-ip\ndeny ip any 198.18.99.0 0.0.0.255\npermit ip any any\nexit"
		if err := k.MergeRunning(acl); err != nil {
			k.Sayf("  the ACL lines: %s", k.Hide(err.Error()))
		}
		defer func() {
			if err := k.MergeRunning("no ip access-list extended sbs-lab-ip"); err != nil {
				k.Sayf("  removing the ACL: %s", k.Hide(err.Error()))
			}
		}()
		d := status()
		if !k.Check("the ACL sbs-lab-ip is listed", d.J("advanced", "acls").Some(func(e labkit.J) bool { return e.G("name").S() == "sbs-lab-ip" })) {
			return nil
		}
		// .253 changes these tables only in advanced mode, so the mode
		// goes to advanced first and back at the end.
		mode := d.J("mode").S()
		if mode != "advanced" {
			r := k.Post("/api/qos/policer/add", labkit.M{"name": "sbs-lab-x", "cir": 2000, "cbs": 8192, "exceed": "drop"})
			k.Check("outside advanced mode the app refuses first", !r.HTTPOK && strings.Contains(r.Error(), "Advanced first"), r.Error())
			step("QoS mode advanced", "/api/qos/mode", labkit.M{"mode": "advanced"}, func(d labkit.Reply) bool { return d.J("mode").S() == "advanced" })
			defer step("QoS mode back to "+mode, "/api/qos/mode", labkit.M{"mode": mode}, func(d labkit.Reply) bool { return d.J("mode").S() == mode })
		}
		trusted := d.J("advancedPortsTrusted").B()
		step("ports with no policy map flipped", "/api/qos/ports-trusted", labkit.M{"on": !trusted},
			func(d labkit.Reply) bool { return d.J("advancedPortsTrusted").B() == !trusted })
		step("ports with no policy map back", "/api/qos/ports-trusted", labkit.M{"on": trusted},
			func(d labkit.Reply) bool { return d.J("advancedPortsTrusted").B() == trusted })

		r, d := step("aggregate policer sbs-lab-agg made", "/api/qos/policer/add", labkit.M{"name": "sbs-lab-agg", "cir": 2000, "cbs": 8192, "exceed": "drop"},
			func(d labkit.Reply) bool {
				x := named(d, "policers", "sbs-lab-agg")
				return x.G("cir").Eq(2000) && x.G("type").S() == "aggregate"
			})
		pol := r.J("index").I()
		r, _ = step("class map sbs-lab-c made", "/api/qos/class/add", labkit.M{"name": "sbs-lab-c", "acls": []any{"sbs-lab-ip"}, "matchAll": false},
			func(d labkit.Reply) bool {
				return named(d, "classes", "sbs-lab-c").G("acls").String() == `["sbs-lab-ip"]`
			})
		cl := r.J("index").I()
		r, _ = step("policy map sbs-lab-p made", "/api/qos/policy/add", labkit.M{"name": "sbs-lab-p"},
			func(d labkit.Reply) bool { return named(d, "policies", "sbs-lab-p").B() })
		po := r.J("index").I()
		k.Sayf("  indexes: policer %d, class map %d, policy map %d", pol, cl, po)
		if pol == 0 || cl == 0 || po == 0 {
			k.Check("all three made", false)
		} else {
			step("class map in the policy map: queue 3 through the policer", "/api/qos/policy/class",
				labkit.M{"policy": po, "class": cl, "action": "set-queue", "value": 3, "policer": pol},
				func(d labkit.Reply) bool {
					c := named(d, "classes", "sbs-lab-c")
					return c.G("action").S() == "set-queue" && c.G("value").Eq(3) && c.G("policer").Eq(pol) &&
						named(d, "policies", "sbs-lab-p").G("classes").Some(func(m labkit.J) bool { return m.G("class").Eq(cl) })
				})
			step("class map changed to set DSCP 10", "/api/qos/policy/class",
				labkit.M{"policy": po, "class": cl, "action": "set-dscp", "value": 10, "policer": pol},
				func(d labkit.Reply) bool {
					c := named(d, "classes", "sbs-lab-c")
					return c.G("action").S() == "set-dscp" && c.G("value").Eq(10)
				})
			r := k.Post("/api/qos/policer/delete", labkit.M{"index": pol})
			k.Check("a policer in use is not deleted", !r.HTTPOK && strings.Contains(r.Error(), "uses this policer"), r.Error())

			step("policy map bound to "+port, "/api/qos/policy/bind", labkit.M{"port": ifx, "policy": po},
				func(d labkit.Reply) bool {
					return d.J("advanced", "bindings").Some(func(b labkit.J) bool { return b.G("ifIndex").Eq(ifx) && b.G("policy").Eq(po) })
				})
			if now := runningNow("advanced"); now != "" {
				k.Check("running has the policy on the port", strings.Contains(now, "service-policy input sbs-lab-p"))
			}
			step("policy map unbound", "/api/qos/policy/bind", labkit.M{"port": ifx, "policy": 0},
				func(d labkit.Reply) bool {
					return !d.J("advanced", "bindings").Some(func(b labkit.J) bool { return b.G("ifIndex").Eq(ifx) })
				})
			step("class map taken out of the policy map", "/api/qos/policy/class/remove", labkit.M{"policy": po, "class": cl},
				func(d labkit.Reply) bool { return named(d, "policies", "sbs-lab-p").G("classes").Len() == 0 })
		}
		if po != 0 {
			step("policy map deleted", "/api/qos/policy/delete", labkit.M{"index": po}, func(d labkit.Reply) bool { return !named(d, "policies", "sbs-lab-p").B() })
		}
		if cl != 0 {
			step("class map deleted", "/api/qos/class/delete", labkit.M{"index": cl}, func(d labkit.Reply) bool { return !named(d, "classes", "sbs-lab-c").B() })
		}
		if pol != 0 {
			step("policer deleted", "/api/qos/policer/delete", labkit.M{"index": pol}, func(d labkit.Reply) bool { return !named(d, "policers", "sbs-lab-agg").B() })
		}
		return nil
	})

	final := k.PutBackChanged(before, spec)
	ok := k.Restored(final)
	if now, err := k.FetchConfig("running", 60*time.Second); k.Check("running copied back at the end", err == nil, errText(err)) {
		gone, added := cfgcopy.ConfigChanges(running, now)
		ok = k.Check("running is as it was", len(gone) == 0 && len(added) == 0, labkit.DescribeChanges(labkit.Changes{Dropped: gone, Added: added})) && ok
	}
	if v, ok := k.Num(unsaved); ok {
		k.Sayf("  unsaved changes after (1 saved, 2 unsaved): %d", v)
	}
	if ok {
		return k.Finish("RESTORED OK", true, labkit.PutBacks)
	}
	return k.Finish("NOT RESTORED", false, "Nothing was saved to startup.")
}
