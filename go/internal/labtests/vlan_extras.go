package labtests

import (
	"fmt"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// vlan-extras: GVRP Settings and the VLAN Groups pages through the app's
// own routes, on one port (default 4), with a TEST-NET subnet and a
// documentation MAC only.
//
//  1. GVRP on the switch turned on, the port's three GVRP settings flipped
//     and read back through /api/vlan-extras/status, then put back.
//  2. A MAC, a subnet and a protocol group added (and an LLC-SNAP and an
//     LLC protocol group, which the probe did not try), each read back.
//  3. Each group mapped to VLAN 1 on the port; the subnet mapping's VLAN
//     changed to VLAN --vlan (default 11) and back; a mapped group's last
//     row refused by the app; every mapping and group removed.
//  4. GVRP and the group tables as they were.
//
// Nothing is saved to startup.
func init() {
	register(Test{Name: "vlan-extras", Usage: "[port ifIndex] [--vlan=11] [results folder]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runVlanExtras})
}

func runVlanExtras(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	editVlan := 11
	if v, ok := a.Flags["vlan"]; ok {
		fmt.Sscan(v, &editVlan)
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	read := func() labkit.Reply { return k.Post("/api/vlan-extras/status", nil) }
	port := func(r labkit.Reply) labkit.J {
		p, _ := r.J("gvrp", "ports").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == ifx })
		return p
	}
	rows := func(r labkit.Reply) int {
		n := 0
		for _, kind := range []string{"mac", "subnet", "protocol"} {
			n += r.J("groups", kind).Len() + r.J("mappings", kind).Len()
		}
		return n
	}
	r0 := read()
	if !r0.HTTPOK {
		k.Check("the reader answered", false, r0.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	on0 := r0.J("gvrp", "on").IsTrue()
	p0 := port(r0)
	k.Sayf("GVRP on: %v; port %d: %s; %d group and mapping rows before", on0, ifx, p0.String(), rows(r0))
	if p0.Nil() {
		k.Check("the port is in the GVRP table", false, "")
		return k.Finish("NOT STARTED", false, "-")
	}

	k.Section("GVRP", func() error {
		r := k.Post("/api/vlan-extras/gvrp", labkit.M{"on": !on0})
		k.Check(fmt.Sprintf("GVRP set to %v", !on0), r.HTTPOK && read().J("gvrp", "on").IsTrue() == !on0, r.Error())
		r = k.Post("/api/vlan-extras/gvrp", labkit.M{"on": on0})
		k.Check("GVRP put back", r.HTTPOK && read().J("gvrp", "on").IsTrue() == on0, r.Error())
		for _, f := range []string{"gvrp", "dynamicCreation", "registration"} {
			was := p0.G(f).IsTrue()
			r := k.Post("/api/vlan-extras/gvrp-port", labkit.M{"ifIndex": ifx, "set": labkit.M{f: !was}})
			k.Check(fmt.Sprintf("port %s set to %v", f, !was), r.HTTPOK && port(read()).G(f).IsTrue() == !was, r.Error())
			r = k.Post("/api/vlan-extras/gvrp-port", labkit.M{"ifIndex": ifx, "set": labkit.M{f: was}})
			k.Check("port "+f+" put back", r.HTTPOK && port(read()).G(f).IsTrue() == was, r.Error())
		}
		return nil
	})

	type group struct {
		what string
		body labkit.M
		is   func(labkit.J) bool
	}
	groups := []group{
		{"MAC group 7: 00:00:5e:00:53:00/48", labkit.M{"kind": "mac", "mac": "00:00:5e:00:53:00", "mask": 48, "group": 7},
			func(x labkit.J) bool {
				return x.G("mac").S() == "00:00:5e:00:53:00" && x.G("mask").I() == 48 && x.G("group").I() == 7
			}},
		{"subnet group 8: 192.0.2.0/24", labkit.M{"kind": "subnet", "ip": "192.0.2.0", "prefix": 24, "group": 8},
			func(x labkit.J) bool {
				return x.G("ip").S() == "192.0.2.0" && x.G("prefix").I() == 24 && x.G("group").I() == 8
			}},
		{"protocol group 9: Ethernet V2 0x0800", labkit.M{"kind": "protocol", "frame": "ethernet", "value": "0800", "group": 9},
			func(x labkit.J) bool {
				return x.G("frame").S() == "ethernet" && x.G("value").S() == "0800" && x.G("group").I() == 9
			}},
		{"protocol group 10: LLC-SNAP (rfc1042) 0x86dd", labkit.M{"kind": "protocol", "frame": "rfc1042", "value": "86dd", "group": 10},
			func(x labkit.J) bool { return x.G("frame").S() == "rfc1042" && x.G("value").S() == "86dd" }},
		{"protocol group 11: LLC 0xaaaa", labkit.M{"kind": "protocol", "frame": "llc", "value": "aaaa", "group": 11},
			func(x labkit.J) bool { return x.G("frame").S() == "llc" && x.G("value").S() == "aaaa" }},
	}
	made := map[int]bool{}
	k.Section("VLAN groups", func() error {
		for i, g := range groups {
			kind := g.body["kind"].(string)
			r := k.Post("/api/vlan-extras/group/add", g.body)
			ok := r.HTTPOK && read().J("groups", kind).Some(g.is)
			made[i] = r.HTTPOK
			k.Check(g.what+" added", ok, r.Error()+" via "+r.J("via").S())
		}
		return nil
	})

	k.Section("groups to VLAN", func() error {
		for _, m := range []struct {
			kind  string
			group int
		}{{"mac", 7}, {"subnet", 8}, {"protocol", 9}} {
			has := func(r labkit.Reply, vlan int) bool {
				return r.J("mappings", m.kind).Some(func(x labkit.J) bool {
					return x.G("ifIndex").I() == ifx && x.G("group").I() == m.group && x.G("vlan").I() == vlan
				})
			}
			body := labkit.M{"kind": m.kind, "ifIndex": ifx, "group": m.group, "vlan": 1}
			r := k.Post("/api/vlan-extras/map", body)
			k.Check(fmt.Sprintf("%s group %d mapped to VLAN 1", m.kind, m.group), r.HTTPOK && has(read(), 1), r.Error()+" via "+r.J("via").S())
			if m.kind == "subnet" {
				body["vlan"] = editVlan
				r = k.Post("/api/vlan-extras/map", body)
				k.Check(fmt.Sprintf("the subnet mapping changed to VLAN %d", editVlan), r.HTTPOK && has(read(), editVlan), r.Error()+" via "+r.J("via").S())
				body["vlan"] = 1
				r = k.Post("/api/vlan-extras/map", body)
				k.Check("and back to VLAN 1", r.HTTPOK && has(read(), 1), r.Error())
				g := k.Post("/api/vlan-extras/group/remove", labkit.M{"kind": "subnet", "ip": "192.0.2.0", "prefix": 24})
				k.Check("a mapped group's last row is refused", !g.HTTPOK && read().J("groups", "subnet").Some(groups[1].is), g.Error())
			}
			r = k.Post("/api/vlan-extras/map/remove", labkit.M{"kind": m.kind, "ifIndex": ifx, "group": m.group})
			k.Check(fmt.Sprintf("%s mapping removed", m.kind), r.HTTPOK && !read().J("mappings", m.kind).Some(func(x labkit.J) bool {
				return x.G("ifIndex").I() == ifx && x.G("group").I() == m.group
			}), r.Error())
		}
		return nil
	})

	k.Section("groups removed", func() error {
		for i, g := range groups {
			if !made[i] {
				continue
			}
			body := labkit.M{}
			for key, v := range g.body {
				if key != "group" {
					body[key] = v
				}
			}
			r := k.Post("/api/vlan-extras/group/remove", body)
			k.Check(g.what+" removed", r.HTTPOK && !read().J("groups", g.body["kind"].(string)).Some(g.is), r.Error())
		}
		return nil
	})

	r1 := read()
	p1 := port(r1)
	ok := r1.J("gvrp", "on").IsTrue() == on0 && rows(r1) == rows(r0) && p1.String() == p0.String()
	k.Check("GVRP, the port and the group tables are as they were", ok, p1.String())
	closing := "RESTORED OK"
	if !ok {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, ok, "")
}
