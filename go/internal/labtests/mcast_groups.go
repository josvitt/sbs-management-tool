package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// mcast-groups: Multicast > MAC Group Address and IP Multicast Group
// Address through the app's own routes, on the test port's own VLAN (its
// PVID) and that port (default 4), with groups in 239.255.0.0/24 and
// ff15::/16 only. Bridge Multicast Filtering and the forwarding method are
// not changed.
//
//  1. MAC group 01:00:5e:7f:00:fa made with the port static, changed to
//     the port forbidden, a unicast address refused, and removed.
//  2. IP group 239.255.0.250 made with the port static, changed to
//     forbidden, removed; group 239.255.0.251 from 192.0.2.10 made and
//     removed; IPv6 group ff15::fa made and removed.
//  3. The tables and the running config's multicast lines as they were.
//
// Nothing is saved to startup.
func init() {
	register(Test{Name: "mcast-groups", Usage: "[port ifIndex] [results folder]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runMcastGroups, Minutes: 8})
}

// mcInetRS is the IP group table's row status column, for the read-out.
const mcInetRS = "1.3.6.1.4.1.9.6.1.101.116.5.1.8"

func runMcastGroups(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	read := func() labkit.Reply { return k.Post("/api/mcast-groups/status", nil) }
	tables := func(r labkit.Reply) string {
		return r.J("mac").String() + r.J("ip").String() + fmt.Sprint(r.J("filtering").V)
	}
	lines := func() string {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			return "fetch failed: " + err.Error()
		}
		var out []string
		for _, l := range strings.Split(t, "\n") {
			if strings.Contains(l, "bridge multicast") || strings.Contains(l, "239.255.0.25") || strings.Contains(l, "ff15::fa") {
				out = append(out, strings.TrimSpace(l))
			}
		}
		return strings.Join(out, " | ")
	}
	r0 := read()
	if !r0.HTTPOK {
		k.Check("the reader answered", false, r0.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	pv, ok := k.Num("1.3.6.1.2.1.17.7.1.4.5.1.1." + itoa(ifx))
	if !ok || pv < 1 {
		k.Check("the test port's VLAN read", false)
		return k.Finish("NOT STARTED", false, "-")
	}
	vlan := int(pv)
	t0, l0 := tables(r0), lines()
	k.Sayf("VLAN %d; tables before: %s; lines: %s", vlan, t0, l0)

	findMac := func(r labkit.Reply) labkit.J {
		j, _ := r.J("mac").Find(func(j labkit.J) bool { return j.G("vlan").I() == vlan && j.G("mac").S() == "01:00:5e:7f:00:fa" })
		return j
	}
	findIP := func(r labkit.Reply, g, src string) labkit.J {
		j, _ := r.J("ip").Find(func(j labkit.J) bool {
			return j.G("vlan").I() == vlan && j.G("group").S() == g && j.G("source").S() == src
		})
		return j
	}
	one := fmt.Sprintf("[%d]", ifx)

	k.Section("MAC Group Address", func() error {
		r := k.Post("/api/mcast-groups/mac", labkit.M{"vlan": vlan, "mac": "01:00:5e:7f:00:fa", "static": []int{ifx}})
		m := findMac(read())
		k.Check("MAC group made with the port static", r.HTTPOK && m.G("static").String() == one && m.G("forbidden").String() == "[]", r.Error()+" "+m.String())
		k.Sayf("  running: %s", lines())
		r = k.Post("/api/mcast-groups/mac", labkit.M{"vlan": vlan, "mac": "01:00:5e:7f:00:fa", "forbidden": []int{ifx}})
		m = findMac(read())
		k.Check("changed to the port forbidden", r.HTTPOK && m.G("static").String() == "[]" && m.G("forbidden").String() == one, r.Error()+" "+m.String())
		r = k.Post("/api/mcast-groups/mac", labkit.M{"vlan": vlan, "mac": "00:11:22:33:44:55"})
		k.Check("a unicast address refused", r.Status == 400, r.Error())
		r = k.Post("/api/mcast-groups/mac/remove", labkit.M{"vlan": vlan, "mac": "01:00:5e:7f:00:fa"})
		k.Check("MAC group removed", r.HTTPOK && findMac(read()).Nil(), r.Error())
		return nil
	})

	k.Section("IP Multicast Group Address", func() error {
		r := k.Post("/api/mcast-groups/ip", labkit.M{"vlan": vlan, "group": "239.255.0.250", "static": []int{ifx}})
		g := findIP(read(), "239.255.0.250", "")
		k.Check("IP group made with the port static", r.HTTPOK && g.G("static").String() == one, r.Error()+" "+g.String())
		k.Sayf("  running: %s", lines())
		r = k.Post("/api/mcast-groups/ip", labkit.M{"vlan": vlan, "group": "239.255.0.250", "forbidden": []int{ifx}})
		g = findIP(read(), "239.255.0.250", "")
		k.Check("changed to the port forbidden", r.HTTPOK && g.G("static").String() == "[]" && g.G("forbidden").String() == one, r.Error()+" "+g.String())
		r = k.Post("/api/mcast-groups/ip/remove", labkit.M{"vlan": vlan, "group": "239.255.0.250"})
		k.Check("IP group removed", r.HTTPOK && findIP(read(), "239.255.0.250", "").Nil(), r.Error())

		r = k.Post("/api/mcast-groups/ip", labkit.M{"vlan": vlan, "group": "239.255.0.251", "source": "192.0.2.10", "static": []int{ifx}})
		g = findIP(read(), "239.255.0.251", "192.0.2.10")
		k.Check("source-specific group made", r.HTTPOK && g.G("static").String() == one, r.Error()+" "+g.String())
		k.Sayf("  running: %s", lines())
		r = k.Post("/api/mcast-groups/ip/remove", labkit.M{"vlan": vlan, "group": "239.255.0.251", "source": "192.0.2.10"})
		k.Check("and removed", r.HTTPOK && findIP(read(), "239.255.0.251", "192.0.2.10").Nil(), r.Error())

		r = k.Post("/api/mcast-groups/ip", labkit.M{"vlan": vlan, "group": "ff15::fa", "static": []int{ifx}})
		g = findIP(read(), "ff15::fa", "")
		made := k.Check("IPv6 group made", r.HTTPOK && g.G("static").String() == one && g.G("family").S() == "ipv6", r.Error()+" "+g.String())
		k.Sayf("  running: %s", lines())
		if !made {
			// Read-out for the decode: the app's whole reply, the rows the
			// switch holds, then the same group made by a config line.
			k.Sayf("  reply %d: %v", r.Status, r.M)
			k.Sayf("  VLAN %d ipv6 forwarding method: %v", vlan, read().J("vlans").String())
			rows := func() {
				vbs, err := k.Walk(mcInetRS)
				k.Sayf("  rows (%d, %v):", len(vbs), err)
				for _, vb := range vbs {
					k.Sayf("    %s = %v", strings.TrimPrefix(vb.OID, mcInetRS+"."), vb.Value)
				}
			}
			rows()
			// The row the app made, by GET: 1.ipv6(2).16 octets.ipv6(2).16 zeros.
			ix := fmt.Sprintf("%d.2.16.255.21.0.0.0.0.0.0.0.0.0.0.0.0.0.250.2.16.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0", vlan)
			for _, c := range []string{"6", "7", "8"} {
				vbs, err := k.Get(mcInetRS[:len(mcInetRS)-1] + c + "." + ix)
				k.Sayf("  GET col %s: %+v %v", c, vbs, err)
			}
			// Where does GETNEXT go from points before and inside the row?
			if ss, err := k.Session(); err == nil {
				for _, from := range []string{mcInetRS, mcInetRS + ".1", mcInetRS + ".1.2", mcInetRS + ".1.2.16", mcInetRS + ".1.2.16.255", mcInetRS + ".1.1.4.239"} {
					vbs, err := ss.GetNext([]string{from})
					out := ""
					for _, vb := range vbs {
						out += fmt.Sprintf("%s (%v) ", vb.OID, vb.Type)
					}
					k.Sayf("  GETNEXT %s -> %s %v", strings.TrimPrefix(from, mcInetRS), out, err)
				}
				vbs, err := ss.GetBulk([]string{mcInetRS}, 5)
				for _, vb := range vbs {
					k.Sayf("  GETBULK -> %s", vb.OID)
				}
				k.Sayf("  GETBULK err %v", err)
				ss.Close()
			}
			err := k.MergeRunning(fmt.Sprintf("interface vlan %d\nbridge multicast ipv6 ip-address ff15::fa add gi1/0/%d\nexit", vlan, ifx))
			k.Sayf("  config line merged: %v; running: %s", err, lines())
			rows()
			k.Sayf("  app reads: %s", read().J("ip").String())
		}
		r = k.Post("/api/mcast-groups/ip/remove", labkit.M{"vlan": vlan, "group": "ff15::fa"})
		k.Check("and removed", r.HTTPOK && findIP(read(), "ff15::fa", "").Nil(), r.Error())
		return nil
	})

	r1 := read()
	l1 := lines()
	if tables(r1) != t0 || l1 != l0 {
		k.Sayf("left behind: %s / %s; removing by config lines", tables(r1), l1)
		ivl := fmt.Sprintf("interface vlan %d\n", vlan)
		err := k.MergeRunning(ivl + "no bridge multicast address 01:00:5e:7f:00:fa\nno bridge multicast ip-address 239.255.0.250\n" +
			"no bridge multicast source 192.0.2.10 group 239.255.0.251\nno bridge multicast ipv6 ip-address ff15::fa\nexit")
		k.Sayf("  merged: %v", err)
		r1, l1 = read(), lines()
	}
	ok = tables(r1) == t0 && l1 == l0
	k.Check("the tables and the multicast lines are as they were", ok, tables(r1)+" / "+l1)
	return k.Finish(map[bool]string{true: "RESTORED OK", false: "NOT RESTORED"}[ok], ok, labkit.PutBacks)
}
