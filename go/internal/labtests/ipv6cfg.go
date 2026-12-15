package labtests

import (
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// ipv6cfg-pages: the IPv6 Configuration pages, through the app's routes:
// the ISATAP tunnel made, changed and deleted; VLAN 1's router
// advertisement changed and put back; an advertised prefix added, changed
// and deleted, and the default prefix row changed and put back; default
// routers (link-local and global) added and deleted; a static neighbor
// added and deleted, and the dynamic neighbors cleared; an IPv6 prefix list
// and an IPv6 access list made and deleted; DHCPv6 relay global
// destinations added and deleted; and the relay on a test VLAN (--vlan=999,
// made with IPv6 on when the switch has none, and taken away again).
// Documentation-range addresses only. Nothing is saved.
func init() {
	register(Test{Name: "ipv6cfg-pages", Run: runIpv6CfgPages, Minutes: 8})
}

func runIpv6CfgPages(k *labkit.Kit, a Args) int {
	vlan := 999
	if v := a.Flags["vlan"]; v != "" {
		vlan, _ = strconv.Atoi(v)
	}
	testIfx := 99999 + vlan
	ifx := strconv.Itoa(v6pIfx)
	raObjs := []string{}
	for _, c := range []int{2, 3, 4, 5, 6, 8, 9, 10, 11} {
		raObjs = append(raObjs, v6pRA+"."+strconv.Itoa(c)+"."+ifx)
	}
	for _, c := range []int{1, 2, 3} {
		raObjs = append(raObjs, v6pRlRA+"."+strconv.Itoa(c)+"."+ifx)
	}
	spec := labkit.Spec{Objects: append([]string{v6pIsaRS, v6pIsaRob}, raObjs...),
		Tables: []string{v6pTunIf, v6pIsatap, v6pRAPrefix, v6pStatic, v6pPrefList, v6pStdAcl, v6pRelayIf, v6pRelayGlob, v6pRelayIfD}}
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
	status := func() labkit.J { return k.Post("/api/ipv6-config/status", nil).J() }
	via := func(r labkit.Reply) string {
		if !r.HTTPOK {
			return detail(r)
		}
		s := "via " + r.J("via").S()
		if r.J("refused").Len() > 0 {
			s += "; refused first: " + r.J("refused").String()
		}
		return s
	}
	post := func(label, url string, body labkit.M) labkit.Reply {
		x := k.Post(url, body)
		k.Check(label, x.HTTPOK, via(x))
		return x
	}
	st := status()
	k.Check("read the IPv6 configuration", st.G("routerAdvert").IsArr(), st.String()[:min(300, len(st.String()))])
	k.Say("  as read: tunnel " + st.G("tunnel").String() + "; isatap " + st.G("isatap").String())
	k.Say("  router advertisement: " + st.G("routerAdvert").String())
	k.Say("  prefixes: " + st.G("prefixes").String())
	k.Say("  default routers: " + st.G("defaultRouters").String() + "; neighbors: " + firstN(st.G("neighbors").String(), 40))
	k.Say("  prefix lists: " + st.G("prefixLists").String() + "; access lists: " + st.G("accessLists").String() + "; relay: " + st.G("relay").String())

	k.Section("1. IPv6 Tunnel", func() error {
		if !st.G("tunnel").Nil() {
			k.Say("  a tunnel is there already: left alone")
			return nil
		}
		post("ISATAP tunnel created, source auto", "/api/ipv6-config/tunnel", labkit.M{"source": "auto"})
		t := status().G("tunnel")
		k.Check("read back: tunnel 1, ISATAP, auto, router ISATAP", t.G("number").N() == 1 && t.G("isatap").IsTrue() && t.G("source").S() == "auto" && t.G("routerName").S() == "ISATAP", t.String())
		post("router name, solicitation interval and robustness", "/api/ipv6-config/tunnel/change", labkit.M{"routerName": "SBSLAB", "solicitationInterval": 20, "robustness": 4})
		s := status()
		k.Check("read back", s.G("tunnel", "routerName").S() == "SBSLAB" && s.G("isatap", "solicitationInterval").N() == 20 && s.G("isatap", "robustness").N() == 4, s.G("tunnel").String()+" "+s.G("isatap").String())
		post("source manual (the switch's own address)", "/api/ipv6-config/tunnel/change", labkit.M{"source": "manual", "address": a.Host})
		t = status().G("tunnel")
		k.Check("read back: manual", t.G("source").S() == "manual" && t.G("manualAddress").S() == a.Host, t.String())
		post("source interface VLAN 998", "/api/ipv6-config/tunnel/change", labkit.M{"source": "interface", "sourceIfIndex": 100997})
		t = status().G("tunnel")
		k.Check("read back: interface", t.G("source").S() == "interface" && t.G("sourceIfIndex").N() == 100997, t.String())
		post("defaults back", "/api/ipv6-config/tunnel/change", labkit.M{"source": "auto", "routerName": "", "solicitationInterval": "default", "robustness": "default"})
		s = status()
		k.Check("read back: defaults", s.G("tunnel", "routerName").S() == "ISATAP" && s.G("isatap", "solicitationInterval").N() == 10 && s.G("isatap", "robustness").N() == 3, s.G("tunnel").String()+" "+s.G("isatap").String())
		post("tunnel deleted", "/api/ipv6-config/tunnel/delete", labkit.M{})
		k.Check("read back: no tunnel", status().G("tunnel").Nil(), status().G("tunnel").String())
		return nil
	})

	k.Section("2. Router Advertisement on VLAN 1", func() error {
		ra0, ok := st.G("routerAdvert").Find(func(j labkit.J) bool { return j.G("ifIndex").I() == v6pIfx })
		if !k.Check("VLAN 1 has a router advertisement row", ok, st.G("routerAdvert").String()) {
			return nil
		}
		post("every setting changed", "/api/ipv6-config/router-advert", labkit.M{"ifIndex": v6pIfx, "suppress": true, "preference": "high", "intervalOption": true,
			"hopLimit": 60, "managed": true, "other": true, "nsInterval": 2000, "maxInterval": 700, "minInterval": 250, "lifetime": 1700, "reachable": 5000})
		r, _ := status().G("routerAdvert").Find(func(j labkit.J) bool { return j.G("ifIndex").I() == v6pIfx })
		k.Check("read back", r.G("suppress").IsTrue() && r.G("preference").S() == "high" && r.G("intervalOption").IsTrue() && r.G("hopLimit").N() == 60 &&
			r.G("managed").IsTrue() && r.G("other").IsTrue() && r.G("nsInterval").N() == 2000 && r.G("maxInterval").N() == 700 && r.G("minInterval").N() == 250 &&
			r.G("lifetime").N() == 1700 && r.G("reachable").N() == 5000, r.String())
		post("minimum interval and hop limit back to their defaults", "/api/ipv6-config/router-advert", labkit.M{"ifIndex": v6pIfx, "minInterval": "default", "hopLimit": "default"})
		r, _ = status().G("routerAdvert").Find(func(j labkit.J) bool { return j.G("ifIndex").I() == v6pIfx })
		k.Check("read back: a third of 700 and 64", r.G("minInterval").N() == 231 && r.G("hopLimit").N() == 64, r.String())
		bad := k.Post("/api/ipv6-config/router-advert", labkit.M{"ifIndex": v6pIfx, "maxInterval": 3})
		k.Check("a maximum interval of 3 refused by the app", bad.Status == 400, detail(bad))
		body := labkit.M{"ifIndex": v6pIfx, "suppress": ra0.G("suppress").V, "preference": ra0.G("preference").V, "intervalOption": ra0.G("intervalOption").V,
			"managed": ra0.G("managed").V, "other": ra0.G("other").V, "nsInterval": ra0.G("nsInterval").V, "maxInterval": ra0.G("maxInterval").V,
			"lifetime": ra0.G("lifetime").V, "reachable": ra0.G("reachable").V, "minInterval": ra0.G("minInterval").V, "hopLimit": ra0.G("hopLimit").V}
		if !ra0.G("hopLimitSet").IsTrue() {
			body["hopLimit"] = "default"
		}
		post("put back as read", "/api/ipv6-config/router-advert", body)
		return nil
	})

	k.Section("3. IPv6 Prefixes on VLAN 1", func() error {
		p := labkit.M{"ifIndex": v6pIfx, "prefix": "2001:db8:6::", "length": 64}
		with := func(m labkit.M) labkit.M {
			out := labkit.M{}
			for k, v := range p {
				out[k] = v
			}
			for k, v := range m {
				out[k] = v
			}
			return out
		}
		post("prefix 2001:db8:6::/64 added", "/api/ipv6-config/prefix", with(labkit.M{"advertise": true, "valid": 3600, "preferred": 1800, "autoconfig": false, "status": "no-onlink"}))
		find := func() labkit.J {
			x, _ := status().G("prefixes").Find(func(j labkit.J) bool { return j.G("prefix").S() == "2001:db8:6::" })
			return x
		}
		x := find()
		k.Check("read back", x.G("length").N() == 64 && x.G("advertise").IsTrue() && x.G("valid").N() == 3600 && x.G("preferred").N() == 1800 &&
			x.G("autoconfig").IsFalse() && x.G("status").S() == "no-onlink", x.String())
		post("valid and preferred infinite, offlink", "/api/ipv6-config/prefix/change", with(labkit.M{"valid": "infinite", "preferred": "infinite", "status": "offlink"}))
		x = find()
		k.Check("read back", x.G("valid").N() == 4294967295 && x.G("preferred").N() == 4294967295 && x.G("status").S() == "offlink", x.String())
		post("deleted", "/api/ipv6-config/prefix/delete", p)
		k.Check("read back: gone", find().Nil(), find().String())
		def, _ := st.G("prefixes").Find(func(j labkit.J) bool { return j.G("isDefault").IsTrue() && j.G("ifIndex").I() == v6pIfx })
		if !def.Nil() {
			d := labkit.M{"ifIndex": v6pIfx, "isDefault": true}
			post("default row: autoconfig off", "/api/ipv6-config/prefix/change", labkit.M{"ifIndex": v6pIfx, "isDefault": true, "autoconfig": false})
			y, _ := status().G("prefixes").Find(func(j labkit.J) bool { return j.G("isDefault").IsTrue() && j.G("ifIndex").I() == v6pIfx })
			k.Check("read back", y.G("autoconfig").IsFalse(), y.String())
			d["autoconfig"] = def.G("autoconfig").V
			post("default row put back", "/api/ipv6-config/prefix/change", d)
		}
		return nil
	})

	k.Section("4. IPv6 Default Router List", func() error {
		post("fe80::1 on VLAN 1, metric 300", "/api/ipv6-config/default-router", labkit.M{"ifIndex": v6pIfx, "address": "fe80::1", "metric": 300})
		// A global next hop must be on a subnet the switch is on: the lab has
		// no global IPv6 subnet, so the switch's refusal is the expected answer.
		g := k.Post("/api/ipv6-config/default-router", labkit.M{"ifIndex": 0, "address": "2001:db8::1", "metric": 1})
		gOK := g.HTTPOK
		k.Check("2001:db8::1, interface Auto: taken, or refused as not directly connected", gOK || strings.Contains(g.Error(), "directly connected"), via(g))
		s := status()
		ll, okL := s.G("defaultRouters").Find(func(j labkit.J) bool { return j.G("address").S() == "fe80::1" })
		gl, okG := s.G("defaultRouters").Find(func(j labkit.J) bool { return j.G("address").S() == "2001:db8::1" })
		k.Check("read back: static", okL && okG == gOK && ll.G("type").S() == "static" && ll.G("metric").N() == 300 && ll.G("ifIndex").I() == v6pIfx, s.G("defaultRouters").String())
		for _, x := range []labkit.J{ll, gl} {
			if !x.Nil() {
				post("deleted "+x.G("address").S(), "/api/ipv6-config/default-router/delete", labkit.M{"key": x.G("key").V})
			}
		}
		bad := k.Post("/api/ipv6-config/default-router", labkit.M{"address": "fe80::1"})
		k.Check("a link-local router without its interface refused by the app", bad.Status == 400, detail(bad))
		return nil
	})

	k.Section("5. IPv6 Neighbors", func() error {
		post("fe80::98 on VLAN 1, 00:11:22:33:44:98", "/api/ipv6-config/neighbor", labkit.M{"ifIndex": v6pIfx, "address": "fe80::98", "mac": "00:11:22:33:44:98"})
		n, ok := status().G("neighbors").Find(func(j labkit.J) bool { return j.G("address").S() == "fe80::98" })
		k.Check("read back: static", ok && n.G("type").S() == "static" && n.G("mac").S() == "00:11:22:33:44:98", n.String())
		if ok {
			post("deleted", "/api/ipv6-config/neighbor/delete", labkit.M{"key": n.G("key").V})
		}
		_, still := status().G("neighbors").Find(func(j labkit.J) bool { return j.G("address").S() == "fe80::98" })
		k.Check("read back: gone", !still, "")
		post("dynamic neighbors cleared", "/api/ipv6-config/neighbor/clear", labkit.M{"scope": "dynamic"})
		return nil
	})

	k.Section("6. IPv6 Prefix List", func() error {
		post("sbs-lab: permit 2001:db8::/32 ge 48 le 64 (auto numbering)", "/api/ipv6-config/prefix-list", labkit.M{"name": "sbs-lab", "action": "permit", "prefix": "2001:db8::", "length": 32, "ge": 48, "le": 64})
		post("sbs-lab: deny 2001:db8:9::/48 as 100", "/api/ipv6-config/prefix-list", labkit.M{"name": "sbs-lab", "seq": 100, "action": "deny", "prefix": "2001:db8:9::", "length": 48})
		post("description", "/api/ipv6-config/prefix-list/description", labkit.M{"name": "sbs-lab", "description": "sbs lab list"})
		l, _ := status().G("prefixLists").Find(func(j labkit.J) bool { return j.G("name").S() == "sbs-lab" })
		k.Check("read back: two rules and the description", l.G("rules").Len() == 2 && l.G("description").S() == "sbs lab list", l.String())
		post("rule 100 changed to permit le 56", "/api/ipv6-config/prefix-list/change", labkit.M{"name": "sbs-lab", "seq": 100, "action": "permit", "prefix": "2001:db8:9::", "length": 48, "le": 56})
		l, _ = status().G("prefixLists").Find(func(j labkit.J) bool { return j.G("name").S() == "sbs-lab" })
		r, _ := l.G("rules").Find(func(j labkit.J) bool { return j.G("seq").N() == 100 })
		k.Check("read back", r.G("action").S() == "permit" && r.G("le").N() == 56, l.String())
		post("rule 100 deleted", "/api/ipv6-config/prefix-list/delete", labkit.M{"name": "sbs-lab", "seq": 100})
		post("the list deleted", "/api/ipv6-config/prefix-list/delete", labkit.M{"name": "sbs-lab"})
		_, still := status().G("prefixLists").Find(func(j labkit.J) bool { return j.G("name").S() == "sbs-lab" })
		k.Check("read back: gone", !still, "")
		return nil
	})

	k.Section("7. IPv6 Access List", func() error {
		post("sbs-lab-acl: permit 2001:db8:1::/48", "/api/ipv6-config/access-list", labkit.M{"name": "sbs-lab-acl", "action": "permit", "prefix": "2001:db8:1::", "length": 48})
		post("sbs-lab-acl: deny any", "/api/ipv6-config/access-list", labkit.M{"name": "sbs-lab-acl", "action": "deny", "any": true})
		l, _ := status().G("accessLists").Find(func(j labkit.J) bool { return j.G("name").S() == "sbs-lab-acl" })
		k.Check("read back: two rules", l.G("aces").Len() == 2, l.String())
		if first, ok := l.G("aces").Find(func(j labkit.J) bool { return true }); ok {
			post("first rule deleted", "/api/ipv6-config/access-list/delete", labkit.M{"name": "sbs-lab-acl", "ace": first.G("ace").V})
		}
		post("the list deleted", "/api/ipv6-config/access-list/delete", labkit.M{"name": "sbs-lab-acl"})
		_, still := status().G("accessLists").Find(func(j labkit.J) bool { return j.G("name").S() == "sbs-lab-acl" })
		k.Check("read back: gone", !still, "")
		return nil
	})

	k.Section("8. DHCPv6 Relay > Global Destinations", func() error {
		post("2001:db8::547", "/api/ipv6-config/relay/global", labkit.M{"address": "2001:db8::547"})
		post("fe80::547 through VLAN 1", "/api/ipv6-config/relay/global", labkit.M{"address": "fe80::547", "outIfIndex": v6pIfx})
		post("ff02::1:2 through VLAN 1", "/api/ipv6-config/relay/global", labkit.M{"address": "ff02::1:2", "outIfIndex": v6pIfx})
		g := status().G("relay", "global")
		k.Check("read back: three", g.Len() == 3, g.String())
		for _, x := range g.L() {
			post("deleted "+x.G("address").S(), "/api/ipv6-config/relay/global/delete", labkit.M{"key": x.G("key").V})
		}
		return nil
	})

	k.Section("9. DHCPv6 Relay > Interface Settings", func() error {
		r := k.Post("/api/ipv6-config/relay/interface", labkit.M{"ifIndex": v6pIfx, "globalOnly": true})
		k.Say("  VLAN 1 (DHCPv6 client on): " + via(r))
		if r.HTTPOK {
			post("VLAN 1 taken out again", "/api/ipv6-config/relay/interface/delete", labkit.M{"ifIndex": v6pIfx})
		}
		made, undo, err := k.EnsureVlan(vlan)
		if !k.Check("VLAN "+strconv.Itoa(vlan)+" is there for the test", err == nil, errText(err)) {
			return nil
		}
		defer undo()
		if made {
			on := k.Post("/api/ipv6/enabled", labkit.M{"ifIndex": testIfx, "on": true})
			k.Check("IPv6 on for the new VLAN", on.HTTPOK, via(on))
		}
		post("relay on the test VLAN, global destinations only", "/api/ipv6-config/relay/interface", labkit.M{"ifIndex": testIfx, "globalOnly": true})
		post("and its own destination 2001:db8::548", "/api/ipv6-config/relay/interface", labkit.M{"ifIndex": testIfx, "address": "2001:db8::548"})
		ri, _ := status().G("relay", "interfaces").Find(func(j labkit.J) bool { return j.G("ifIndex").I() == testIfx })
		k.Check("read back: listed with one destination", ri.G("listed").IsTrue() && ri.G("destinations").Len() == 1, ri.String())
		post("the relay taken off the test VLAN", "/api/ipv6-config/relay/interface/delete", labkit.M{"ifIndex": testIfx})
		_, still := status().G("relay", "interfaces").Find(func(j labkit.J) bool { return j.G("ifIndex").I() == testIfx })
		k.Check("read back: gone", !still, "")
		if made {
			off := k.Post("/api/ipv6/enabled", labkit.M{"ifIndex": testIfx, "on": false})
			k.Check("IPv6 off for the test VLAN", off.HTTPOK, via(off))
		}
		return nil
	})

	final := k.PutBackChanged(before, spec)
	if len(final) > 0 {
		k.Say("  still different: " + strings.Join(final, " | "))
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
