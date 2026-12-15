package labtests

import (
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// dhcp-server-pages: the DHCP Server pages, Option 82 Settings and UDP
// Relay/IP Helper, through the app's routes. Every address is in
// 198.51.100.0/24 (TEST-NET-2), which no interface of the lab switch has,
// so the DHCP server never hands out an address on the lab network, even
// in the moment it is on. Nothing is saved and nothing restarts.
//
//  1. A network pool added with its options, read back, changed (infinite
//     lease, no default router) and read back.
//  2. An excluded range, a static host (by MAC address) and a pool option.
//  3. A UDP relay from every interface to 198.51.100.9, port 37.
//  4. Option 82 insertion, the numeric token format and both templates.
//  5. The DHCP server on, read back, off again.
//  6. Everything deleted through the app and the tables compared with
//     how they were; anything left is taken out by configuration lines.
func init() {
	register(Test{Name: "dhcp-server-pages", Run: runDhcpServerPages, Minutes: 8})
}

func runDhcpServerPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{dsEnable, dsO82Ins, dsO82Rx, dsO82Sub + ".3.1", dsO82Sub + ".5.1", dsO82Sub + ".6.1", dsO82Sub + ".7.1"},
		Tables: []string{dsIPAddr + ".10", dsDynamic + ".10", dsConf + ".14", dsOption + ".6", dsUDPRelay + ".4"}}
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
	status := func() labkit.J { return k.Post("/api/dhcp-server/status", nil).J() }
	st := status()
	k.Check("read the DHCP server, option 82 and UDP relay settings", st.G("server").G("supported").IsTrue() && !st.G("option82").Nil(), st.String())
	if st.G("server").G("enabled").IsTrue() {
		k.Check("the DHCP server was off before the test (it is on: the test stops so as not to disturb it)", false)
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	o82 := st.G("option82")
	named := func(list labkit.J, key, val string) (labkit.J, bool) {
		return list.Find(func(j labkit.J) bool { return j.G(key).S() == val })
	}

	k.Section("1. a network pool", func() error {
		x := k.Post("/api/dhcp-server/pool", labkit.M{"name": "sbs-lab-pool", "subnet": "198.51.100.0", "mask": "255.255.255.0", "start": "198.51.100.10",
			"end": "198.51.100.50", "lease": 2*86400 + 3*3600 + 4*60, "router": "user", "routerIp": "198.51.100.1", "dns": "198.51.100.2", "domain": "lab.test",
			"netbios": "198.51.100.3", "nodeType": "peer-to-peer", "timeServer": "198.51.100.4", "nextServer": "198.51.100.5", "nextServerName": "tftp.lab.test", "bootfile": "boot.cfg"})
		k.Check("pool added", x.HTTPOK, detail(x))
		p, ok := named(status().G("pools"), "name", "sbs-lab-pool")
		o := p.G("options")
		k.Check("read back", ok && p.G("start").S() == "198.51.100.10" && p.G("end").S() == "198.51.100.50" && p.G("mask").S() == "255.255.255.0" &&
			p.G("lease").N() == 2*86400+3*3600+4*60 && o.G("routers").String() == `["198.51.100.1"]` && o.G("dns").String() == `["198.51.100.2"]` &&
			o.G("domain").S() == "lab.test" && o.G("nodeType").S() == "peer-to-peer" && o.G("timeServers").String() == `["198.51.100.4"]` &&
			o.G("nextServer").S() == "198.51.100.5" && o.G("nextServerName").S() == "tftp.lab.test" && o.G("bootfile").S() == "boot.cfg", p.String())
		k.Say("  running: " + runningWith(k, "ip dhcp pool", "address", "lease", "default-router", "dns-server", "domain-name", "netbios", "time-server", "next-server", "bootfile"))
		y := k.Post("/api/dhcp-server/pool/change", labkit.M{"name": "sbs-lab-pool", "mask": "255.255.255.0", "start": "198.51.100.10", "end": "198.51.100.60",
			"lease": nil, "router": "disable"})
		k.Check("pool changed: end .60, infinite lease, no default router", y.HTTPOK, detail(y))
		p, _ = named(status().G("pools"), "name", "sbs-lab-pool")
		k.Check("read back", p.G("end").S() == "198.51.100.60" && p.G("lease").Nil() && p.G("options").G("routers").Len() == 0 && p.G("options").G("autoRouter").IsFalse(), p.String())
		b := k.Post("/api/dhcp-server/pool", labkit.M{"name": "sbs-lab-bad", "mask": "255.255.255.0", "start": "198.51.100.10", "end": "198.51.101.9"})
		k.Check("a range outside its subnet refused by the app", b.Status == 400, detail(b))
		return nil
	})
	k.Section("2. an excluded range, a static host and a pool option", func() error {
		x := k.Post("/api/dhcp-server/excluded", labkit.M{"start": "198.51.100.20", "end": "198.51.100.25"})
		k.Check("excluded range added", x.HTTPOK, detail(x))
		_, ok := named(status().G("excluded"), "start", "198.51.100.20")
		k.Check("read back", ok, status().G("excluded").String())
		h := k.Post("/api/dhcp-server/host", labkit.M{"name": "sbs-lab-host", "ip": "198.51.100.30", "mask": "255.255.255.0", "idType": "mac", "id": "00:11:22:33:44:55",
			"clientName": "sbs-client", "router": "user", "routerIp": "198.51.100.1"})
		k.Check("static host added", h.HTTPOK, detail(h))
		host, ok := named(status().G("hosts"), "name", "sbs-lab-host")
		k.Check("read back", ok && host.G("ip").S() == "198.51.100.30" && host.G("idType").S() == "mac" && host.G("id").S() == "001122334455" &&
			host.G("clientName").S() == "sbs-client" && host.G("options").G("routers").String() == `["198.51.100.1"]`, host.String())
		o := k.Post("/api/dhcp-server/option", labkit.M{"pool": "sbs-lab-pool", "code": 150, "type": "ip", "value": "198.51.100.6", "description": "sbs-lab"})
		k.Check("option 150 added to the pool", o.HTTPOK, detail(o))
		opt, ok := status().G("options").Find(func(j labkit.J) bool { return j.G("pool").S() == "sbs-lab-pool" && j.G("code").N() == 150 })
		k.Check("read back", ok && opt.G("type").S() == "ip" && opt.G("value").S() == "198.51.100.6" && opt.G("description").S() == "sbs-lab", opt.String())
		k.Say("  running: " + runningWith(k, "ip dhcp", "address", "client-name", "option"))
		return nil
	})
	k.Section("3. a UDP relay", func() error {
		x := k.Post("/api/udp-relay", labkit.M{"source": "all", "port": 37, "destination": "198.51.100.9"})
		k.Check("UDP relay added", x.HTTPOK, detail(x))
		r, ok := named(status().G("relays"), "destination", "198.51.100.9")
		k.Check("read back", ok && r.G("port").N() == 37 && r.G("source").S() == "0.0.0.0", status().G("relays").String())
		k.Say("  running: " + runningWith(k, "ip helper"))
		b := k.Post("/api/udp-relay", labkit.M{"source": "all", "port": 67, "destination": "198.51.100.9"})
		k.Check("DHCP's port refused by the app", b.Status == 400, detail(b))
		return nil
	})
	k.Section("4. option 82", func() error {
		x := k.Post("/api/dhcp-server/option82", labkit.M{"insertion": true, "tokenFormat": "ascii", "circuitId": "$int-ifindex$$vlan-id$", "remoteId": "$switch-hostname-16$"})
		k.Check("option 82 changed", x.HTTPOK, detail(x))
		o := status().G("option82")
		k.Check("read back", o.G("insertion").IsTrue() && o.G("tokenFormat").S() == "ascii" && o.G("circuitId").S() == "$int-ifindex$$vlan-id$" &&
			o.G("remoteId").S() == "$switch-hostname-16$", o.String())
		k.Say("  running: " + runningWith(k, "ip dhcp information"))
		y := k.Post("/api/dhcp-server/option82", labkit.M{"insertion": o82.G("insertion").V, "tokenFormat": o82.G("tokenFormat").V,
			"circuitId": o82.G("circuitId").S(), "remoteId": o82.G("remoteId").S()})
		k.Check("put back", y.HTTPOK, detail(y))
		return nil
	})
	k.Section("5. the DHCP server on and off", func() error {
		x := k.Post("/api/dhcp-server/enable", labkit.M{"enabled": true})
		k.Check("server on", x.HTTPOK, detail(x))
		k.Check("read back", status().G("server").G("enabled").IsTrue())
		y := k.Post("/api/dhcp-server/enable", labkit.M{"enabled": false})
		k.Check("server off again", y.HTTPOK, detail(y))
		k.Check("read back", status().G("server").G("enabled").IsFalse())
		return nil
	})
	k.Section("6. delete everything", func() error {
		for _, d := range []struct {
			what, path string
			body       labkit.M
		}{
			{"UDP relay", "/api/udp-relay/delete", labkit.M{"source": "0.0.0.0", "port": 37, "destination": "198.51.100.9"}},
			{"pool option", "/api/dhcp-server/option/delete", labkit.M{"pool": "sbs-lab-pool", "code": 150}},
			{"static host", "/api/dhcp-server/host/delete", labkit.M{"name": "sbs-lab-host"}},
			{"excluded range", "/api/dhcp-server/excluded/delete", labkit.M{"start": "198.51.100.20", "end": "198.51.100.25"}},
			{"network pool", "/api/dhcp-server/pool/delete", labkit.M{"name": "sbs-lab-pool"}},
		} {
			x := k.Post(d.path, d.body)
			k.Check(d.what+" deleted", x.HTTPOK, detail(x))
		}
		s := status()
		k.Check("read back: none of them left", !s.G("pools").Some(func(j labkit.J) bool { return strings.HasPrefix(j.G("name").S(), "sbs-lab") }) &&
			s.G("hosts").Len() == st.G("hosts").Len() && s.G("excluded").Len() == st.G("excluded").Len() && s.G("relays").Len() == st.G("relays").Len() &&
			s.G("options").Len() == st.G("options").Len(), s.String())
		return nil
	})
	k.Stop()
	final := k.PutBackChanged(before, spec)
	if len(final) > 0 {
		err := k.MergeRunning(strings.Join([]string{"no ip helper-address all 198.51.100.9 37", "no ip dhcp pool host sbs-lab-host",
			"no ip dhcp excluded-address 198.51.100.20 198.51.100.25", "no ip dhcp pool network sbs-lab-pool"}, "\n"))
		k.Sayf("  undo lines for what was left: %s", orOK(errText(err)))
		labkit.Wait(3e9)
		final = k.PutBackChanged(before, spec)
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
