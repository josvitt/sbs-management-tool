package labtests

import (
	"strconv"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// multicast-pages: the Multicast pages (Properties, Multicast Router Port,
// Forward All, Unregistered Multicast, IGMP and MLD Interface Settings,
// IGMP and MLD Proxy), through the app's routes, on VLAN 11 and gi1/0/4
// (gi1/0/5 as the proxy's upstream). Nothing is saved and nothing restarts.
//
//  1. Bridge Multicast Filtering turned over and back; VLAN 11's IPv6
//     forwarding method to IP Group Address and back.
//  2. gi1/0/4 a static, then a forbidden, IPv4 multicast router port of
//     VLAN 11, then neither.
//  3. gi1/0/4 a static, then a forbidden, Forward All port of VLAN 11,
//     then neither.
//  4. gi1/0/4 filtering unregistered multicast, then forwarding again.
//  5. gi1/0/4's IGMP and MLD interface settings changed and read back
//     (MLDv1 to check RFC 5519's numbering in the running configuration).
//  6. The IGMP and MLD proxy: routing on, gi1/0/4 downstream of gi1/0/5
//     with downstream protection, read back, removed, routing back.
//
// A router row the test made is destroyed over SNMP (the GUI has no page
// that does it); every other setting is compared with the snapshot at the
// end, and anything still different is written back.
func init() {
	register(Test{Name: "multicast-pages", Run: runMulticastPages, Minutes: 8})
}

const (
	mcPort = 4
	mcUp   = 5
	mcVlan = 11
)

func runMulticastPages(k *labkit.Kit, a Args) int {
	objs := []string{mpBridge, mpUnreg, mpIpm4, mpIpm6}
	for _, t := range []string{"1", "2"} {
		objs = append(objs, mpMgrInet+".3."+t+".11", mpSnoopVlan+".11."+t+".11", mpSnoopVlan+".12."+t+".11")
	}
	spec := labkit.Spec{Objects: objs, Tables: []string{mpFwdAll + ".1.2", mpFwdAll + ".1.3", mpMgmdRouter, mpMgmdExt}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	// The router rows the test may make, destroyed at the end unless the
	// switch had them before.
	rowStatus := func(ifx, fam int) string {
		return mpMgmdRouter + ".1.5." + strconv.Itoa(ifx) + "." + strconv.Itoa(fam)
	}
	cleanup := func() []string {
		for _, ifx := range []int{mcPort, mcUp} {
			for _, fam := range []int{1, 2} {
				oid := rowStatus(ifx, fam)
				if _, had := before[oid]; had {
					continue
				}
				if n, ok := k.Num(oid); ok && n != 0 {
					err := k.Set(snmpx.SetVB{OID: oid, Type: 2, Value: int64(6)})
					k.Sayf("  destroyed the test's router row %d.%d: %s", ifx, fam, orOK(errText(err)))
				}
			}
		}
		return k.PutBackChanged(before, spec)
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, cleanup())
	}
	status := func() labkit.J { return k.Post("/api/multicast/status", nil).J() }
	vlanOf := func(st labkit.J) labkit.J {
		v, _ := st.G("vlans").Find(func(j labkit.J) bool { return j.G("vlan").N() == mcVlan })
		return v
	}
	has := func(l labkit.J, ifx int) bool { return l.Some(func(j labkit.J) bool { return j.N() == float64(ifx) }) }
	st := status()
	v11 := vlanOf(st)
	if !k.Check("read the multicast settings, VLAN 11 among them", v11.G("vlan").N() == mcVlan, detailJ(st)) {
		return finishRestored(k, cleanup())
	}
	k.Say("  as read: bridge filtering " + st.G("bridgeFiltering").String() + "; unregistered filtering " + st.G("unregFiltering").String() +
		"; VLAN 11 " + v11.String())
	k.Say("  igmp: " + st.G("igmp").String())
	k.Say("  mld: " + st.G("mld").String())

	k.Section("1. Properties", func() error {
		was := st.G("bridgeFiltering").IsTrue()
		x := k.Post("/api/multicast/bridge-filtering", labkit.M{"enabled": !was})
		k.Check("Bridge Multicast Filtering turned over", x.HTTPOK, detail(x))
		k.Check("read back", status().G("bridgeFiltering").IsTrue() == !was, "")
		x = k.Post("/api/multicast/bridge-filtering", labkit.M{"enabled": was})
		k.Check("put back", x.HTTPOK && status().G("bridgeFiltering").IsTrue() == was, detail(x))
		old := v11.G("ipv6", "forwarding").S()
		want := "ip-group"
		if old == want {
			want = "mac-group"
		}
		x = k.Post("/api/multicast/forwarding", labkit.M{"vlan": mcVlan, "family": "ipv6", "method": want})
		k.Check("VLAN 11's IPv6 forwarding method to "+want, x.HTTPOK, detail(x))
		n := vlanOf(status())
		k.Check("read back, IPv4 kept its own", n.G("ipv6", "forwarding").S() == want && n.G("ipv4", "forwarding").S() == v11.G("ipv4", "forwarding").S(), n.String())
		x = k.Post("/api/multicast/forwarding", labkit.M{"vlan": mcVlan, "family": "ipv6", "method": old})
		k.Check("put back", x.HTTPOK && vlanOf(status()).G("ipv6", "forwarding").S() == old, detail(x))
		return nil
	})

	// A port's state in two lists, set to each of the states in turn.
	states := func(route string, body labkit.M, static, forbidden func(labkit.J) labkit.J) {
		for _, s := range []string{"static", "forbidden", "none"} {
			b := labkit.M{"ifIndex": mcPort, "state": s}
			for f, v := range body {
				b[f] = v
			}
			x := k.Post(route, b)
			k.Check("gi1/0/4 "+s, x.HTTPOK, detail(x))
			n := vlanOf(status())
			inS, inF := has(static(n), mcPort), has(forbidden(n), mcPort)
			k.Check("read back", inS == (s == "static") && inF == (s == "forbidden"), "static "+static(n).String()+" forbidden "+forbidden(n).String())
		}
	}
	k.Section("2. Multicast Router Port", func() error {
		states("/api/multicast/router-port", labkit.M{"vlan": mcVlan, "family": "ipv4"},
			func(j labkit.J) labkit.J { return j.G("ipv4", "routerStatic") }, func(j labkit.J) labkit.J { return j.G("ipv4", "routerForbidden") })
		return nil
	})
	k.Section("3. Forward All", func() error {
		states("/api/multicast/forward-all", labkit.M{"vlan": mcVlan},
			func(j labkit.J) labkit.J { return j.G("forwardAll", "static") }, func(j labkit.J) labkit.J { return j.G("forwardAll", "forbidden") })
		return nil
	})
	k.Section("4. Unregistered Multicast", func() error {
		x := k.Post("/api/multicast/unregistered", labkit.M{"ifIndex": mcPort, "mode": "filtering"})
		k.Check("gi1/0/4 filtering", x.HTTPOK && has(status().G("unregFiltering"), mcPort), detail(x))
		x = k.Post("/api/multicast/unregistered", labkit.M{"ifIndex": mcPort, "mode": "forwarding"})
		k.Check("gi1/0/4 forwarding again", x.HTTPOK && !has(status().G("unregFiltering"), mcPort), detail(x))
		return nil
	})
	k.Section("5. IGMP and MLD Interface Settings", func() error {
		ifOf := func(fam string) labkit.J {
			j, _ := status().G(fam, "interfaces").Find(func(j labkit.J) bool { return j.G("ifIndex").N() == mcPort })
			return j
		}
		x := k.Post("/api/multicast/interface", labkit.M{"family": "igmp", "ifIndex": mcPort, "version": 2, "robustness": 3, "queryInterval": 200,
			"maxResponse": 15, "lastMemberInterval": 2000})
		k.Check("gi1/0/4's IGMP settings changed", x.HTTPOK, detail(x))
		r := ifOf("igmp")
		k.Check("read back", r.G("version").N() == 2 && r.G("robustness").N() == 3 && r.G("queryInterval").N() == 200 &&
			r.G("maxResponse").N() == 15 && r.G("lastMemberInterval").N() == 2000, r.String())
		x = k.Post("/api/multicast/interface", labkit.M{"family": "mld", "ifIndex": mcPort, "version": 1})
		k.Check("gi1/0/4 runs MLDv1", x.HTTPOK && ifOf("mld").G("version").N() == 1, detail(x)+" "+ifOf("mld").String())
		k.Say("  switch keeps the MLD version as: " + numText(k, mpMgmdRouter+".1.6.4.2") + " (RFC 5519: 2 is MLDv1)")
		k.Say("  running: " + runningWith(k, "interface GigabitEthernet1/0/4", "interface gi1/0/4", "ip igmp", "ipv6 mld"))
		b := k.Post("/api/multicast/interface", labkit.M{"family": "igmp", "ifIndex": mcPort, "lastMemberInterval": 150})
		k.Check("a last member interval off the 100 ms steps refused by the app", b.Status == 400, detail(b))
		return nil
	})
	k.Section("6. IGMP and MLD Proxy", func() error {
		for _, fam := range []string{"igmp", "mld"} {
			was := st.G(fam, "proxyRouting").IsTrue()
			x := k.Post("/api/multicast/proxy-routing", labkit.M{"family": fam, "enabled": true})
			k.Check(fam+" proxy routing on", x.HTTPOK && status().G(fam, "proxyRouting").IsTrue(), detail(x))
			x = k.Post("/api/multicast/proxy", labkit.M{"family": fam, "upstream": mcUp, "downstream": mcPort, "protection": "enabled"})
			k.Check(fam+": gi1/0/4 downstream of gi1/0/5, protected", x.HTTPOK, detail(x))
			p, _ := status().G(fam, "proxies").Find(func(j labkit.J) bool { return j.G("downstream").N() == mcPort })
			k.Check("read back", p.G("upstream").N() == mcUp && p.G("protection").S() == "enabled", p.String())
			d := k.Post("/api/multicast/proxy", labkit.M{"family": fam, "upstream": mcUp, "downstream": mcPort})
			k.Check("a second upstream refused by the app", d.Status == 400, detail(d))
			x = k.Post("/api/multicast/proxy/delete", labkit.M{"family": fam, "downstream": mcPort})
			gone := !status().G(fam, "proxies").Some(func(j labkit.J) bool { return j.G("downstream").N() == mcPort })
			k.Check(fam+": gi1/0/4 removed from the proxy", x.HTTPOK && gone, detail(x))
			x = k.Post("/api/multicast/proxy-routing", labkit.M{"family": fam, "enabled": was})
			k.Check(fam+" proxy routing put back", x.HTTPOK && status().G(fam, "proxyRouting").IsTrue() == was, detail(x))
		}
		return nil
	})

	final := cleanup()
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

func detailJ(j labkit.J) string {
	s := j.String()
	return s[:min(400, len(s))]
}
