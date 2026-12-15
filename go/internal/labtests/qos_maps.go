package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// qos-maps: the DSCP override map and Override ingress DSCP (basic mode),
// the out of profile DSCP map (advanced mode) and iSCSI, through the app's
// own routes (/api/qos/dscp-remap, /api/qos/dscp-override,
// /api/qos/restore-map, /api/qos/iscsi*). Each change is read back through
// /api/qos/status, then put back; the tables are snapshotted first and
// compared at the end. The iSCSI target added is in the 198.18.99.0/24
// benchmarking range. Nothing is saved to startup.
func init() {
	register(Test{Name: "qos-maps", Usage: "<address> [results folder]", Minutes: 5,
		SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runQosMaps})
}

const qmV = "1.3.6.1.4.1.9.6.1.101"

func runQosMaps(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{
		Objects: []string{qmV + ".88.46.1.2.1", qmV + ".88.46.1.3.1", qmV + ".88.46.1.6.1", qmV + ".232.1.1.0"},
		Tables:  []string{qmV + ".88.15", qmV + ".88.16", qmV + ".232.1.2", qmV + ".232.1.3"},
	}
	if v, ok := k.Num(qmV + ".1.13.0"); ok {
		k.Sayf("  unsaved changes before (1 saved, 2 unsaved): %d", v)
	}
	before, err := k.Snapshot(spec)
	if !k.Check("the QoS maps and iSCSI tables read", err == nil && len(before) > 0, errText(err)) {
		return k.Finish("RESTORED OK", false, "Nothing was changed.")
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	status := func() labkit.Reply { return k.Post("/api/qos/status", nil) }
	entry := func(d labkit.Reply, m string, dscp int) labkit.J {
		x, _ := d.J(m).Find(func(e labkit.J) bool { return e.G("dscp").Eq(dscp) })
		return x
	}
	step := func(label, url string, body labkit.M, test func(d labkit.Reply) bool) labkit.Reply {
		r := k.Post(url, body)
		d := status()
		l := label
		if r.J("via").B() {
			l += " (" + r.J("via").S() + ")"
		}
		k.Check(l, r.HTTPOK && test(d), r.Error())
		return d
	}

	d := status()
	k.Check("the status has both DSCP maps (64 entries each)", d.J("dscpOverrideMap").Len() == 64 && d.J("policedDscpMap").Len() == 64)
	k.Sayf("  mode %s, basic trust %s, override %s, iSCSI %s", d.J("mode").S(), d.J("basicTrust").S(), d.J("dscpOverride").S(), labkit.JSON(d.J("iscsi").V))

	// ---- the DSCP override map and Override ingress DSCP ----
	step("DSCP override: 10 becomes 12", "/api/qos/dscp-remap", labkit.M{"map": "override", "dscp": 10, "to": 12},
		func(d labkit.Reply) bool { return entry(d, "dscpOverrideMap", 10).G("to").Eq(12) })
	if d.J("mode").S() == "basic" && d.J("basicTrust").S() == "dscp" {
		was := d.J("dscpOverride").B()
		step("Override ingress DSCP flipped", "/api/qos/dscp-override", labkit.M{"on": !was},
			func(d labkit.Reply) bool { return d.J("dscpOverride").B() == !was })
		step("Override ingress DSCP back", "/api/qos/dscp-override", labkit.M{"on": was},
			func(d labkit.Reply) bool { return d.J("dscpOverride").B() == was })
	} else {
		k.Say("  Override ingress DSCP not flipped: it needs basic mode with the trust on DSCP")
	}
	step("DSCP override map put back", "/api/qos/restore-map", labkit.M{"map": "override"},
		func(d labkit.Reply) bool { return entry(d, "dscpOverrideMap", 10).G("to").Eq(10) })

	// ---- the out of profile DSCP map ----
	// .253 remarks only to a DSCP value in the same queue ("The re-mapped
	// dscp must be mapped to the same queue as the mapped dscp"), so the
	// test first shows that refusal, then uses one in DSCP 10's queue.
	q10 := labkit.J{}
	other, same := -1, -1
	for _, m := range d.J("dscpMap").L() {
		if m.G("dscp").Eq(10) {
			q10 = m.G("queue")
		}
	}
	for _, m := range d.J("dscpMap").L() {
		n := int(m.G("dscp").N())
		if n == 10 {
			continue
		}
		if m.G("queue").Eq(q10.V) && same < 0 {
			same = n
		} else if !m.G("queue").Eq(q10.V) && other < 0 {
			other = n
		}
	}
	if other >= 0 {
		r := k.Post("/api/qos/dscp-remap", labkit.M{"map": "policed", "dscp": 10, "exceed": other})
		k.Check(fmt.Sprintf("out of profile: 10 to %d (another queue) refused with the reason", other), strings.Contains(r.Error(), "same queue"), r.Error())
	}
	if k.Check("a DSCP value shares DSCP 10's queue", same >= 0) {
		step(fmt.Sprintf("out of profile: 10 exceeds and violates to %d", same), "/api/qos/dscp-remap", labkit.M{"map": "policed", "dscp": 10, "exceed": same, "to": same},
			func(d labkit.Reply) bool {
				e := entry(d, "policedDscpMap", 10)
				return e.G("exceed").Eq(same) && e.G("violate").Eq(same)
			})
	}
	step("out of profile map put back", "/api/qos/restore-map", labkit.M{"map": "policed"},
		func(d labkit.Reply) bool {
			e := entry(d, "policedDscpMap", 10)
			return e.G("exceed").Eq(10) && e.G("violate").Eq(10)
		})

	// ---- iSCSI ----
	i := d.J("iscsi")
	if k.Check("iSCSI is reported", i.G("queue").B()) {
		vpt, dscp, q, on := i.G("vpt").V, i.G("dscp").V, i.G("queue").V, i.G("on").B()
		step("iSCSI frames get VPT 5, DSCP 40, queue 8", "/api/qos/iscsi/profile", labkit.M{"vpt": 5, "dscp": 40, "queue": 8},
			func(d labkit.Reply) bool {
				x := d.J("iscsi")
				return x.G("vpt").Eq(5) && x.G("dscp").Eq(40) && x.G("queue").Eq(8)
			})
		hasTarget := func(d labkit.Reply) bool {
			_, ok := d.J("iscsi").G("flows").Find(func(f labkit.J) bool { return f.G("port").Eq(3270) && f.G("address").S() == "198.18.99.5" })
			return ok
		}
		step("iSCSI target 198.18.99.5:3270 added", "/api/qos/iscsi/flow/add", labkit.M{"port": 3270, "address": "198.18.99.5"}, hasTarget)
		step("iSCSI turned "+map[bool]string{true: "off", false: "on"}[on], "/api/qos/iscsi", labkit.M{"on": !on},
			func(d labkit.Reply) bool { return d.J("iscsi").G("on").B() == !on })
		step("iSCSI back "+map[bool]string{true: "on", false: "off"}[on], "/api/qos/iscsi", labkit.M{"on": on},
			func(d labkit.Reply) bool { return d.J("iscsi").G("on").B() == on })
		step("iSCSI target removed", "/api/qos/iscsi/flow/remove", labkit.M{"port": 3270, "address": "198.18.99.5"},
			func(d labkit.Reply) bool { return !hasTarget(d) })
		step("iSCSI frames back as they were", "/api/qos/iscsi/profile", labkit.M{"vpt": vpt, "dscp": dscp, "queue": q},
			func(d labkit.Reply) bool {
				x := d.J("iscsi")
				return x.G("vpt").Eq(vpt) && x.G("dscp").Eq(dscp) && x.G("queue").Eq(q)
			})
	}

	k.Restored(k.PutBackChanged(before, spec))
	if v, ok := k.Num(qmV + ".1.13.0"); ok {
		k.Sayf("  unsaved changes after (1 saved, 2 unsaved): %d", v)
	}
	return k.Finish("", true, "Nothing was saved to startup.")
}
