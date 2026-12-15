package labtests

import (
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// gui-extras-pages: the Auto-Surveillance VLAN pages, the Bandwidth page's
// rate limit with a burst and the SNMP Notification Filter page, through the
// app's routes. Port gi1/0/4 only. Nothing is saved and nothing restarts.
//
//  1. ASV General Settings: VLAN 11, CoS 4, aging 60 minutes, read back and
//     put back.
//  2. Surveillance traffic sources: an OUI with a description and a MAC
//     address added, the description changed, both deleted.
//  3. ASV Interface Settings: gi1/0/4's membership on, read back, put back.
//  4. Bandwidth: gi1/0/4's ingress rate limit 64000 kbps with a 5000 byte
//     burst, read back, put back.
//  5. Notification Filter: a filter row added, changed to excluded, deleted.
//
// Every setting is compared with the snapshot at the end, and anything
// still different is written back.
func init() {
	register(Test{Name: "gui-extras-pages", Run: runGuiExtrasPages, Minutes: 5})
}

func runGuiExtrasPages(k *labkit.Kit, a Args) int {
	p := itoa(gxPort)
	spec := labkit.Spec{Objects: []string{gxAsv + ".80.0", gxAsv + ".81.0", gxAsv + ".82.0", gxAsv + ".84.1.1." + p,
		gxStorm + ".2." + p + ".6", gxStorm + ".5." + p + ".6"},
		Tables: []string{gxAsv + ".83", gxFilter}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	asv := func() labkit.J { return k.Post("/api/asv/status", nil).J() }
	st := asv()
	if !k.Check("read the ASV settings and interfaces", st.G("interfaces").Len() > 0, st.String()) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	k.Say("  as read: vlan " + st.G("vlan").String() + ", cos " + st.G("cos").String() + ", aging " + st.G("aging").String() +
		", sources " + st.G("sources").String())

	k.Section("1. ASV General Settings", func() error {
		x := k.Post("/api/asv/settings", labkit.M{"vlan": 11, "cos": 4, "aging": 60})
		k.Check("VLAN 11, CoS 4, aging 60 taken", x.HTTPOK, detail(x))
		k.Say("  via " + x.J().G("via").S())
		s := asv()
		k.Check("read back", s.G("vlan").N() == 11 && s.G("cos").N() == 4 && s.G("aging").N() == 60, s.String())
		k.Say("  running: " + runningWith(k, "surveillance-vlan"))
		y := k.Post("/api/asv/settings", labkit.M{"vlan": st.G("vlan").V, "cos": st.G("cos").V, "aging": st.G("aging").V})
		k.Check("put back", y.HTTPOK, detail(y))
		b := k.Post("/api/asv/settings", labkit.M{"aging": 0})
		k.Check("aging 0 refused by the app", b.Status == 400, detail(b))
		return nil
	})
	k.Section("2. Surveillance traffic sources", func() error {
		x := k.Post("/api/asv/source", labkit.M{"type": "oui", "source": "00:11:aa", "description": "sbs lab"})
		k.Check("OUI 00:11:aa with a description added", x.HTTPOK && x.J().G("key").S() == gxAsvIdx, detail(x))
		k.Say("  via " + x.J().G("via").S())
		m := k.Post("/api/asv/source", labkit.M{"type": "mac", "source": "00:11:aa:01:02:03"})
		k.Check("MAC 00:11:aa:01:02:03 added", m.HTTPOK, detail(m))
		d := k.Post("/api/asv/source", labkit.M{"type": "oui", "source": "00-11-AA"})
		k.Check("the same OUI again refused", d.Status == 400, detail(d))
		c := k.Post("/api/asv/source/change", labkit.M{"key": gxAsvIdx, "description": "sbs door"})
		k.Check("description changed", c.HTTPOK, detail(c))
		s := asv()
		row, _ := s.G("sources").Find(func(j labkit.J) bool { return j.G("key").S() == gxAsvIdx })
		k.Check("read back", row.G("description").S() == "sbs door" && row.G("source").S() == "00:11:aa" && row.G("type").S() == "oui", s.G("sources").String())
		k.Say("  running: " + runningWith(k, "surveillance-vlan"))
		for _, key := range []string{gxAsvIdx, m.J().G("key").S()} {
			r := k.Post("/api/asv/source/delete", labkit.M{"key": key})
			k.Check("source "+key+" deleted", r.HTTPOK, detail(r))
		}
		k.Check("the table is as it was", asv().G("sources").String() == st.G("sources").String(), asv().G("sources").String())
		return nil
	})
	k.Section("3. ASV Interface Settings", func() error {
		portOf := func(s labkit.J) labkit.J {
			r, _ := s.G("interfaces").Find(func(j labkit.J) bool { return j.G("ifIndex").N() == gxPort })
			return r
		}
		was := portOf(st)
		x := k.Post("/api/asv/interface", labkit.M{"ifIndex": gxPort, "enabled": !was.G("enabled").IsTrue()})
		k.Check("gi1/0/4's membership flipped", x.HTTPOK, detail(x))
		now := portOf(asv())
		k.Check("read back", now.G("enabled").IsTrue() != was.G("enabled").IsTrue(), now.String())
		y := k.Post("/api/asv/interface", labkit.M{"ifIndex": gxPort, "enabled": was.G("enabled").IsTrue()})
		k.Check("put back", y.HTTPOK, detail(y))
		return nil
	})
	k.Section("4. Bandwidth: ingress rate limit with a burst", func() error {
		qos := func() labkit.J {
			r, _ := k.Post("/api/qos/status", nil).J().G("ports").Find(func(j labkit.J) bool { return j.G("ifIndex").N() == gxPort })
			return r
		}
		was := qos()
		k.Say("  gi1/0/4 as read: rate " + was.G("rateLimit").String() + ", burst " + was.G("rateBurst").String())
		x := k.Post("/api/qos/rate-limit", labkit.M{"ifIndex": gxPort, "rate": 64000, "burst": 5000})
		k.Check("64000 kbps with a 5000 byte burst taken", x.HTTPOK, detail(x))
		k.Say("  via " + x.J().G("via").S())
		now := qos()
		k.Check("read back", now.G("rateLimit").N() == 64000 && now.G("rateBurst").N() == 5000, now.String())
		k.Say("  running: " + runningWith(k, "rate-limit", "interface GigabitEthernet1/0/4", "interface gi1/0/4"))
		b := k.Post("/api/qos/rate-limit", labkit.M{"ifIndex": gxPort, "rate": 64000, "burst": 100})
		k.Check("a burst under 3000 refused by the app", b.Status == 400, detail(b))
		// Rate 0 leaves the burst as it is, so the burst goes back with the
		// test's rate first, then the rate.
		z := k.Post("/api/qos/rate-limit", labkit.M{"ifIndex": gxPort, "rate": 64000, "burst": was.G("rateBurst").V})
		y := k.Post("/api/qos/rate-limit", labkit.M{"ifIndex": gxPort, "rate": orZeroN(was.G("rateLimit")), "burst": was.G("rateBurst").V})
		k.Check("put back", z.HTTPOK && y.HTTPOK, detail(z)+" "+detail(y))
		return nil
	})
	k.Section("5. Notification Filter", func() error {
		x := k.Post("/api/snmp/filter", labkit.M{"name": "sbslab", "subtree": "ip", "included": true})
		k.Check("filter sbslab, subtree ip, included, added", x.HTTPOK, detail(x))
		k.Say("  via " + x.J().G("via").S())
		key := x.J().G("key").S()
		c := k.Post("/api/snmp/filter/change", labkit.M{"key": key, "included": false})
		k.Check("changed to excluded", c.HTTPOK, detail(c))
		l := k.Post("/api/snmp/filters", nil).J()
		row, _ := l.G("filters").Find(func(j labkit.J) bool { return j.G("key").S() == key })
		k.Check("read back", row.G("name").S() == "sbslab" && row.G("included").IsFalse() && row.G("subtree").S() == "1.3.6.1.2.1.4", l.String())
		k.Say("  running: " + runningWith(k, "snmp-server filter"))
		b := k.Post("/api/snmp/filter", labkit.M{"name": "has space", "subtree": "ip", "included": true})
		k.Check("a name with a space refused by the app", b.Status == 400, detail(b))
		r := k.Post("/api/snmp/filter/delete", labkit.M{"key": key})
		k.Check("deleted", r.HTTPOK, detail(r))
		return nil
	})

	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// orZeroN is a number from the app, or 0 when it has none.
func orZeroN(j labkit.J) float64 {
	if j.Nil() {
		return 0
	}
	return j.N()
}
