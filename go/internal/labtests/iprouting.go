package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// iprouting-pages: the IPv4 routing pages (RIPv2, Access List, ARP Proxy,
// Policy Based Routing, IPDT) through the app's routes. A test VLAN 3999
// with 198.18.99.1/24 and an extended list sbs-lab-ip are made by
// configuration lines first (the app has no page for an extended list here),
// with no port in the VLAN, so nothing the lab switch routes changes. The
// uplink, the management interface and Smartport are never touched.
//
//  1. ARP proxy on, read back, off.
//  2. IPDT globals, gi1/0/4's settings and back to the global values, an auto
//     source with a network mask (a wildcard mask refused by the app), removed.
//  3. A standard access list of three rules, read back in order, one rule
//     deleted, then the list.
//  4. A route map on sbs-lab-ip bound to VLAN 3999, read back, unbound and
//     deleted.
//  5. RIP on, on 198.18.99.1 with offset, passive, default route and an
//     inbound list, read back and in the running configuration, then off.
//
// Everything is put back by the same routes, the test lines are taken out,
// and the running configuration is compared with the copy taken first.
// Nothing is saved.
func init() {
	register(Test{Name: "iprouting-pages", Run: runIpRoutingPages, Minutes: 12})
}

const (
	ipVlanIf = 103998 // VLAN 3999's interface
	ipPort   = 4
)

var ipLinesOn = []string{
	"vlan database", "vlan " + irCliVlan, "exit",
	"interface vlan " + irCliVlan, "ip address " + irCliIfAddr + " 255.255.255.0", "exit",
	"ip access-list extended sbs-lab-ip", "permit ip any 198.19.0.0 0.0.0.255", "exit",
}

var ipLinesOff = []string{
	"interface vlan " + irCliVlan, "no ip policy route-map", "exit",
	"no route-map sbs-lab 10", "no route-map sbs-lab",
	"no ip access-list sbs-lab-std",
	"no ip access-list extended sbs-lab-ip",
	"interface vlan " + irCliVlan, "no ip address", "exit",
	"vlan database", "no vlan " + irCliVlan, "exit",
}

func runIpRoutingPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{irRipOn, irLeakSt, irArpProxy, irIpdt + ".1.0", irIpdt + ".2.0", irIpdt + ".3.0", irIpdt + ".4.0",
		irIpdtIf + ".2.4", irIpdtIf + ".3.4", irIpdtIf + ".4.4", irIpdtIf + ".6.4"},
		Tables: []string{irRsRip, irIpdtAuto, irStdAcl + ".1", irRouteMap, irPbr + ".1", irRip2 + ".3"}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	running0, err := k.FetchConfig("running", 60*time.Second)
	if !k.Check("running configuration fetched first", err == nil, errText(err)) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	status := func() labkit.J { return k.Post("/api/ip-routing/status", nil).J() }
	st := status()
	if !k.Check("read the IPv4 routing pages", st.G("ipdt").G("ports").Len() > 0, firstN(st.String(), 40)) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	rip0 := st.G("rip")
	k.Say("  RIP as read: state " + rip0.G("state").String() + ", advertise " + rip0.G("advertise").String() + ", default route " + rip0.G("defaultRoute").String())

	k.Section("0. test VLAN and extended list by configuration lines", func() error {
		err := k.MergeRunning(strings.Join(ipLinesOn, "\n"))
		k.Sayf("  merge: %s", orOK(errText(err)))
		labkit.Wait(5 * time.Second)
		k.Say("  running: " + runningWith(k, "interface vlan 3999", "ip address 198.18.99", "ip access-list extended sbs-lab"))
		return nil
	})

	k.Section("1. ARP Proxy", func() error {
		was := st.G("arpProxy").V == true
		x := k.Post("/api/arp-proxy", labkit.M{"on": !was})
		k.Check("ARP proxy turned "+map[bool]string{true: "on", false: "off"}[!was], x.HTTPOK, detail(x))
		k.Check("read back", status().G("arpProxy").V == !was, "")
		y := k.Post("/api/arp-proxy", labkit.M{"on": was})
		k.Check("put back", y.HTTPOK && status().G("arpProxy").V == was, detail(y))
		return nil
	})

	k.Section("2. IPDT", func() error {
		ip := st.G("ipdt")
		x := k.Post("/api/ipdt", labkit.M{"probeCount": 5, "probeInterval": 90, "probeDelay": 7})
		n := status().G("ipdt")
		k.Check("globals 5, 90, 7", x.HTTPOK && n.G("probeCount").N() == 5 && n.G("probeInterval").N() == 90 && n.G("probeDelay").N() == 7, detail(x))
		x = k.Post("/api/ipdt/port", labkit.M{"ifIndex": ipPort, "enabled": true, "maxHosts": 10, "probeCount": 6, "probeInterval": 120})
		portOf := func(j labkit.J) labkit.J {
			p, _ := j.G("ipdt").G("ports").Find(func(p labkit.J) bool { return p.G("ifIndex").N() == ipPort })
			return p
		}
		p := portOf(status())
		k.Check("gi1/0/4 on, 10 hosts, count 6, interval 120", x.HTTPOK && p.G("enabled").V == true && p.G("maxHosts").N() == 10 &&
			p.G("probeCount").N() == 6 && p.G("countSet").V == true && p.G("probeInterval").N() == 120, detail(x)+" "+p.String())
		x = k.Post("/api/ipdt/port", labkit.M{"ifIndex": ipPort, "probeCount": "global", "probeInterval": "global"})
		p = portOf(status())
		k.Check("gi1/0/4 back on the global count and interval", x.HTTPOK && p.G("countSet").V == false && p.G("intervalSet").V == false, detail(x)+" "+p.String())
		// What the switch keeps of an auto source made over SNMP, for the
		// address forms the CLI guide hints at (a host part, or a full address).
		for _, src := range [][2][]byte{{{0, 0, 0, 1}, {255, 255, 255, 0}}, {{198, 18, 99, 5}, {255, 255, 255, 0}}} {
			e := k.Set(snmpx.SetVB{OID: irIpdtAuto + ".2.1", Type: 2, Value: int64(1)}, snmpx.SetVB{OID: irIpdtAuto + ".3.1", Type: 4, Value: src[0]},
				snmpx.SetVB{OID: irIpdtAuto + ".4.1", Type: 2, Value: int64(1)}, snmpx.SetVB{OID: irIpdtAuto + ".5.1", Type: 4, Value: src[1]},
				snmpx.SetVB{OID: irIpdtAuto + ".6.1", Type: 2, Value: int64(4)})
			k.Sayf("  raw auto source %v / %v createAndGo: %s", src[0], src[1], orOK(errText(e)))
			k.Say("    row: " + rawWalk(k, irIpdtAuto))
			k.Say("    running: " + runningWith(k, "ip device tracking probe auto"))
			e = k.Set(snmpx.SetVB{OID: irIpdtAuto + ".6.1", Type: 2, Value: int64(6)})
			k.Sayf("    destroy: %s", orOK(errText(e)))
		}
		w := k.Post("/api/ipdt", labkit.M{"autoSource": labkit.M{"ip": "198.18.99.5", "mask": "0.0.0.255"}})
		k.Check("a wildcard auto source mask refused by the app", w.Status == 400, detail(w))
		x = k.Post("/api/ipdt", labkit.M{"autoSource": labkit.M{"ip": "198.18.99.5", "mask": "255.255.255.0"}})
		as := status().G("ipdt").G("autoSource")
		// The switch keeps only the host part under the mask.
		k.Check("auto source 198.18.99.5 / 255.255.255.0 kept as 0.0.0.5", x.HTTPOK && as.G("ip").S() == "0.0.0.5" && as.G("mask").S() == "255.255.255.0", detail(x))
		k.Say("  running: " + runningWith(k, "ip device tracking"))
		x = k.Post("/api/ipdt", labkit.M{"autoSource": nil})
		k.Check("auto source removed", x.HTTPOK && status().G("ipdt").G("autoSource").V == nil, detail(x))
		p0, _ := ip.G("ports").Find(func(p labkit.J) bool { return p.G("ifIndex").N() == ipPort })
		x = k.Post("/api/ipdt/port", labkit.M{"ifIndex": ipPort, "enabled": p0.G("enabled").V, "maxHosts": p0.G("maxHosts").V})
		y := k.Post("/api/ipdt", labkit.M{"probeCount": ip.G("probeCount").V, "probeInterval": ip.G("probeInterval").V, "probeDelay": ip.G("probeDelay").V})
		k.Check("put back", x.HTTPOK && y.HTTPOK, detail(x)+" "+detail(y))
		return nil
	})

	k.Section("3. Access List", func() error {
		for _, r := range []labkit.M{{"action": "permit", "source": "198.18.99.0/24"}, {"action": "deny", "source": "198.18.98.7/32"}, {"action": "deny", "source": "any"}} {
			r["name"] = "sbs-lab-std"
			x := k.Post("/api/access-list/rule", r)
			k.Check("rule "+r["action"].(string)+" "+r["source"].(string), x.HTTPOK, detail(x))
		}
		l, _ := status().G("accessLists").Find(func(j labkit.J) bool { return j.G("name").S() == "sbs-lab-std" })
		var got []string
		for i := 0; i < l.G("rules").Len(); i++ {
			r := l.G("rules").L()[i]
			got = append(got, r.G("action").S()+" "+r.G("source").S())
		}
		k.Check("read back in order", strings.Join(got, ", ") == "permit 198.18.99.0/24, deny 198.18.98.7/32, deny any", strings.Join(got, ", "))
		k.Say("  running: " + runningWith(k, "ip access-list sbs-lab-std"))
		if l.G("rules").Len() > 1 {
			ix := l.G("rules").L()[1].G("index").V
			x := k.Post("/api/access-list/delete", labkit.M{"name": "sbs-lab-std", "index": ix})
			l2, _ := status().G("accessLists").Find(func(j labkit.J) bool { return j.G("name").S() == "sbs-lab-std" })
			k.Check("one rule deleted", x.HTTPOK && l2.G("rules").Len() == 2, detail(x))
		}
		return nil
	})

	k.Section("4. Policy Based Routing", func() error {
		x := k.Post("/api/route-map", labkit.M{"name": "sbs-lab", "seq": 10, "acl": "sbs-lab-ip", "nextHop": "198.18.99.2"})
		k.Check("route map sbs-lab 10 on sbs-lab-ip, next hop 198.18.99.2", x.HTTPOK, detail(x))
		pbr := status().G("pbr")
		k.Say("  route maps: " + pbr.G("routeMaps").String())
		x = k.Post("/api/route-map/binding", labkit.M{"ifIndex": ipVlanIf, "ipv4": "sbs-lab"})
		k.Check("bound to VLAN 3999", x.HTTPOK, detail(x))
		pbr = status().G("pbr")
		k.Say("  bindings: " + pbr.G("bindings").String())
		k.Say("  routes: " + pbr.G("routes").String())
		k.Say("  running: " + runningWith(k, "route-map", "match ip", "set ip", "ip policy"))
		x = k.Post("/api/route-map/binding", labkit.M{"ifIndex": ipVlanIf, "ipv4": ""})
		k.Check("unbound", x.HTTPOK && status().G("pbr").G("bindings").Len() == before0(pbr), detail(x))
		x = k.Post("/api/route-map/delete", labkit.M{"name": "sbs-lab", "seq": 10})
		k.Check("route map deleted", x.HTTPOK, detail(x))
		return nil
	})

	k.Section("5. RIPv2", func() error {
		x := k.Post("/api/rip/properties", labkit.M{"state": "enable", "defaultRoute": true})
		k.Check("RIP on, default route advertised", x.HTTPOK, detail(x))
		x = k.Post("/api/rip/interface", labkit.M{"ip": irCliIfAddr})
		k.Check("RIP on 198.18.99.1", x.HTTPOK, detail(x))
		x = k.Post("/api/rip/interface/change", labkit.M{"ip": irCliIfAddr, "offset": 3, "passive": true,
			"defaultRoute": labkit.M{"state": "enabled", "metric": 2}, "in": labkit.M{"list": "sbs-lab-std"}})
		k.Check("offset 3, passive, default route metric 2, inbound list", x.HTTPOK, detail(x))
		r, _ := status().G("rip").G("interfaces").Find(func(j labkit.J) bool { return j.G("ip").S() == irCliIfAddr })
		k.Check("read back", r.G("offset").N() == 3 && r.G("passive").V == true && r.G("defaultRoute").G("state").S() == "enabled" &&
			r.G("defaultRoute").G("metric").N() == 2 && r.G("in").G("list").S() == "sbs-lab-std", r.String())
		k.Say("  running: " + runningWith(k, "router rip", "network", "default-information", "interface ip", "ip rip"))
		b := k.Post("/api/rip/properties", labkit.M{"defaultMetric": 4})
		k.Check("the default metric refused by the app", b.Status == 400 && strings.Contains(detail(b), "does not change"), detail(b))
		x = k.Post("/api/rip/interface/delete", labkit.M{"ip": irCliIfAddr})
		k.Check("RIP off on 198.18.99.1", x.HTTPOK, detail(x))
		x = k.Post("/api/rip/properties", labkit.M{"state": rip0.G("state").V, "defaultRoute": rip0.G("defaultRoute").S() == "enabled"})
		k.Check("RIP put back", x.HTTPOK, detail(x))
		return nil
	})

	k.Section("6. put back", func() error {
		x := k.Post("/api/access-list/delete", labkit.M{"name": "sbs-lab-std"})
		k.Check("access list deleted", x.HTTPOK, detail(x))
		err := k.MergeRunning(strings.Join(ipLinesOff, "\n"))
		k.Sayf("  configuration lines undone: %s", orOK(errText(err)))
		labkit.Wait(5 * time.Second)
		return nil
	})
	final := k.PutBackChanged(before, spec)
	after, err := k.FetchConfig("running", 60*time.Second)
	if err != nil {
		k.Check("running configuration as it was", false, "fetch failed: "+err.Error())
	} else {
		d := irLineDiff(running0, after)
		k.Check("running configuration as it was", d == "", d)
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// before0 is how many PBR bindings there were before this test's own.
func before0(pbr labkit.J) int {
	n := 0
	for i := 0; i < pbr.G("bindings").Len(); i++ {
		if pbr.G("bindings").L()[i].G("routeMap").S() != "sbs-lab" {
			n++
		}
	}
	return n
}
