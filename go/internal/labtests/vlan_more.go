package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// vlan-more: Private VLAN Settings, both Multicast TV VLAN folders and
// Protocol Handling through the app's own routes, on test VLANs 3001 to
// 3004 and one port (default 4, an access port), with multicast groups in
// 239.255.0.0/24 only.
//
//  1. Test VLANs 3001 to 3004 made (config lines; the pages don't make
//     VLANs).
//  2. A private VLAN made (primary 3001, isolated 3002, community 3003),
//     changed (no isolated, communities 3003-3004), a VLAN of it refused as
//     a second primary, and removed.
//  3. Two group ranges mapped to 3001 (by size and by end), and removed;
//     the port's multicast TV VLAN set to 3001 and back.
//  4. CPE VLAN 3004 mapped to 3001 and removed; the port put in customer
//     mode (config lines, test setup only), given TV VLANs 3001 and 3002 and
//     none again, and put back in access mode.
//  5. The default tunneling CoS changed and put back.
//  6. The test VLANs removed, and every table, the port's lines and the
//     CoS as they were.
//
// Nothing is saved to startup.
func init() {
	register(Test{Name: "vlan-more", Usage: "[port ifIndex] [results folder]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runVlanMore, Minutes: 15})
}

func runVlanMore(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	x := itoa(ifx)
	portName := "GigabitEthernet1/0/" + x
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	read := func() labkit.Reply { return k.Post("/api/vlan-more/status", nil) }
	port := func(r labkit.Reply) labkit.J {
		p, _ := r.J("tv", "ports").Find(func(j labkit.J) bool { return j.G("ifIndex").I() == ifx })
		return p
	}
	tables := func(r labkit.Reply) string {
		return r.J("private").String() + r.J("tv", "groups").String() + r.J("tv", "cpe").String() + r.J("mapping", "cos").String()
	}
	portLines := func() string {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			return "fetch failed: " + err.Error()
		}
		var out []string
		in := false
		for _, l := range strings.Split(t, "\n") {
			l = strings.TrimRight(l, " \r")
			if strings.HasPrefix(l, "interface ") {
				in = strings.EqualFold(l, "interface "+portName)
			}
			if in {
				out = append(out, strings.TrimSpace(l))
				if l == "exit" {
					in = false
				}
			}
		}
		return strings.Join(out, " | ")
	}
	merge := func(text string) {
		err := k.MergeRunning(text)
		k.Sayf("  merged %q: %v (a timeout here can still take effect; the reads decide)", strings.ReplaceAll(text, "\n", " / "), err)
	}

	r0 := read()
	if !r0.HTTPOK {
		k.Check("the reader answered", false, r0.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	p0 := port(r0)
	t0 := tables(r0)
	lines0 := portLines()
	k.Sayf("port %d: %s; lines: %s", ifx, p0.String(), lines0)
	k.Sayf("tables before: %s", t0)
	if p0.Nil() || p0.G("mode").I() != 11 {
		k.Check("the port is an access port", false, p0.String())
		return k.Finish("NOT STARTED", false, "-")
	}

	vids := []string{"3001", "3002", "3003", "3004"}
	status := "1.3.6.1.2.1.17.7.1.4.3.1.5."
	for _, v := range vids {
		if n, ok := k.Num(status + v); ok && n != 0 {
			k.Check("test VLANs 3001 to 3004 are free", false, "VLAN "+v+" is already there")
			return k.Finish("RESTORED OK", false, "")
		}
	}
	merge("vlan database\nvlan 3001-3004\nexit")
	dropVlans := func() bool {
		merge("vlan database\nno vlan 3001-3004\nexit")
		gone := 0
		for _, v := range vids {
			if n, ok := k.Num(status + v); ok && n != 0 {
				err := k.Set(snmpx.SetVB{OID: status + v, Type: 2, Value: int64(6)})
				k.Sayf("  destroy VLAN %s over SNMP: %v", v, err)
			}
			if n, ok := k.Num(status + v); !ok || n == 0 {
				gone++
			}
		}
		return gone == 4
	}
	made := 0
	for _, v := range vids {
		if n, _ := k.Num(status + v); n == 1 {
			made++
		}
	}
	k.Check("test VLANs 3001 to 3004 made", made == 4, fmt.Sprintf("%d of 4", made))
	if made != 4 {
		ok := dropVlans()
		return k.Finish(map[bool]string{true: "RESTORED OK", false: "NOT RESTORED"}[ok], false, "")
	}
	// The app reads the VLAN list once a cycle; this read sees the new ones.
	read()

	k.Section("Private VLAN", func() error {
		pv := func(r labkit.Reply) labkit.J {
			p, _ := r.J("private", "vlans").Find(func(j labkit.J) bool { return j.G("primary").I() == 3001 })
			return p
		}
		r := k.Post("/api/vlan-more/private", labkit.M{"primary": 3001, "isolated": 3002, "shared": "3003"})
		got := pv(read())
		k.Check("private VLAN 3001 made: isolated 3002, community 3003", r.HTTPOK && got.G("isolated").I() == 3002 && got.G("shared").String() == "[3003]", r.Error()+" "+got.String())
		r = k.Post("/api/vlan-more/private", labkit.M{"primary": 3001, "isolated": nil, "shared": "3003-3004"})
		got = pv(read())
		k.Check("changed: no isolated, communities 3003-3004", r.HTTPOK && got.G("isolated").Nil() && got.G("shared").String() == "[3003,3004]", r.Error()+" "+got.String())
		r = k.Post("/api/vlan-more/private", labkit.M{"primary": 3003})
		k.Check("a community VLAN refused as a primary", !r.HTTPOK && r.Status == 400, r.Error())
		r = k.Post("/api/vlan-more/private/remove", labkit.M{"primary": 3001})
		k.Check("private VLAN 3001 removed", r.HTTPOK && read().J("private", "vlans").Len() == r0.J("private", "vlans").Len() && read().J("private", "unassociated").Len() == r0.J("private", "unassociated").Len(), r.Error())
		return nil
	})

	k.Section("Access Port Multicast TV VLAN", func() error {
		has := func(start, end string, size int) bool {
			return read().J("tv", "groups").Some(func(j labkit.J) bool {
				return j.G("vlan").I() == 3001 && j.G("start").S() == start && j.G("end").S() == end && j.G("size").I() == size
			})
		}
		r := k.Post("/api/vlan-more/tv-group/add", labkit.M{"vlan": 3001, "start": "239.255.0.1", "size": 4})
		k.Check("239.255.0.1, 4 groups, mapped to 3001", r.HTTPOK && has("239.255.0.1", "239.255.0.4", 4), r.Error()+" via "+r.J("via").S())
		r = k.Post("/api/vlan-more/tv-group/add", labkit.M{"vlan": 3001, "start": "239.255.0.17", "end": "239.255.0.18"})
		k.Check("239.255.0.17 to .18 mapped to 3001", r.HTTPOK && has("239.255.0.17", "239.255.0.18", 2), r.Error())
		for _, s := range []string{"239.255.0.1", "239.255.0.17"} {
			r = k.Post("/api/vlan-more/tv-group/remove", labkit.M{"vlan": 3001, "start": s})
			k.Check(s+" removed", r.HTTPOK, r.Error())
		}
		k.Check("the group table as before", read().J("tv", "groups").String() == r0.J("tv", "groups").String())
		was := p0.G("tvVlan").I()
		r = k.Post("/api/vlan-more/tv-access", labkit.M{"ifIndex": ifx, "vlan": 3001})
		k.Check("the port's multicast TV VLAN set to 3001", r.HTTPOK && port(read()).G("tvVlan").I() == 3001, r.Error()+" via "+r.J("via").S())
		r = k.Post("/api/vlan-more/tv-access", labkit.M{"ifIndex": ifx, "vlan": was})
		k.Check(fmt.Sprintf("and back to %d", was), r.HTTPOK && port(read()).G("tvVlan").I() == was, r.Error())
		return nil
	})

	k.Section("Customer Port Multicast TV VLAN", func() error {
		r := k.Post("/api/vlan-more/cpe/add", labkit.M{"cpe": 3004, "vlan": 3001})
		k.Check("CPE VLAN 3004 mapped to 3001", r.HTTPOK && read().J("tv", "cpe").Some(func(j labkit.J) bool { return j.G("cpe").I() == 3004 && j.G("vlan").I() == 3001 }), r.Error())
		r = k.Post("/api/vlan-more/cpe/remove", labkit.M{"cpe": 3004})
		k.Check("and removed", r.HTTPOK && read().J("tv", "cpe").String() == r0.J("tv", "cpe").String(), r.Error())

		r = k.Post("/api/vlan-more/tv-customer", labkit.M{"ifIndex": ifx, "vlans": "3001"})
		k.Check("TV VLANs refused on an access port", !r.HTTPOK && r.Status == 400, r.Error())
		merge("interface " + portName + "\nswitchport mode customer\nexit")
		if port(read()).G("mode").I() != 15 {
			k.Check("the port is in customer mode (test setup)", false, port(read()).String())
		} else {
			r = k.Post("/api/vlan-more/tv-customer", labkit.M{"ifIndex": ifx, "vlans": "3001-3002"})
			k.Check("the customer port receives 3001 and 3002", r.HTTPOK && port(read()).G("tvVlans").String() == "[3001,3002]", r.Error()+" "+port(read()).String())
			r = k.Post("/api/vlan-more/tv-customer", labkit.M{"ifIndex": ifx, "vlans": ""})
			k.Check("and none again", r.HTTPOK && port(read()).G("tvVlans").String() == "[]", r.Error()+" "+port(read()).String())
		}
		err := k.Set(snmpx.SetVB{OID: "1.3.6.1.4.1.9.6.1.101.48.22.1.1." + x, Type: 2, Value: int64(11)})
		k.Check("the port back in access mode", err == nil && port(read()).G("mode").I() == 11, fmt.Sprint(err))
		return nil
	})

	k.Section("Protocol Handling", func() error {
		c0 := r0.J("mapping", "cos").I()
		to := 3
		if c0 == 3 {
			to = 4
		}
		r := k.Post("/api/vlan-more/tunnel-cos", labkit.M{"cos": to})
		k.Check(fmt.Sprintf("default tunneling CoS set to %d", to), r.HTTPOK && read().J("mapping", "cos").I() == to, r.Error())
		r = k.Post("/api/vlan-more/tunnel-cos", labkit.M{"cos": c0})
		k.Check(fmt.Sprintf("and back to %d", c0), r.HTTPOK && read().J("mapping", "cos").I() == c0, r.Error())
		return nil
	})

	gone := dropVlans()
	k.Check("test VLANs 3001 to 3004 removed", gone)
	r1 := read()
	lines1 := portLines()
	if lines1 != lines0 {
		k.Sayf("port lines now: %s", lines1)
		merge(strings.ReplaceAll(lines0, " | ", "\n"))
		lines1 = portLines()
	}
	ok := gone && tables(r1) == t0 && port(r1).String() == p0.String() && lines1 == lines0
	k.Check("the tables, the port and its lines are as they were", ok, tables(r1)+" "+port(r1).String()+" "+lines1)
	closing := "RESTORED OK"
	if !ok {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, ok, "")
}
