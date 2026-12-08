package labtests

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// Switching security (/api/security/*) on a test VLAN (--vlan=999, made
// when the switch has none) and a port (default ifIndex 4): IGMP and MLD
// snooping, the querier, DHCP snooping, ARP inspection with a list, each
// flipped and put back; switch-wide changes only when the test VLAN is the
// only user. --cleanup takes the test's leftovers off.
func init() {
	register(Test{Name: "security", Usage: "<address> [port ifIndex] [--vlan=999] [--cleanup] [results folder]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runSecurity})
}

func runSecurity(k *labkit.Kit, a Args) int {
	ifx := 4
	if len(a.Pos) > 0 && regexp.MustCompile(`^\d+$`).MatchString(a.Pos[0]) {
		ifx, _ = strconv.Atoi(a.Pos[0])
		k.OutDir = ""
		if len(a.Pos) > 1 {
			k.OutDir = a.Pos[1]
		}
	}
	vlan := 999
	if v := a.Flags["vlan"]; v != "" {
		vlan, _ = strconv.Atoi(v)
	}
	if vlan < 2 || vlan > 4094 {
		fmt.Fprintln(os.Stderr, "Usage: SBS_COMM=<community> lab test security <address> [port ifIndex] [--vlan=999] [--cleanup] [results folder]")
		return 2
	}
	cleanup := a.Flag("cleanup")
	const testList, refList = "sbs-test-arp", "sbs-ref-arp"
	vl, is := strconv.Itoa(vlan), strconv.Itoa(ifx)
	var undoVlan func()
	finish := func() int {
		if undoVlan != nil {
			undoVlan()
		}
		what := "put-backs."
		if cleanup {
			what = "removals."
		}
		return k.Finish("", true, "Nothing was saved to startup. If the switch now says it has unsaved changes, that is from these "+what)
	}
	byVlan := func(l labkit.J) labkit.J {
		x, _ := l.Find(func(e labkit.J) bool { return e.G("vlan").Eq(vlan) })
		return x
	}
	includes := func(l labkit.J, n int) bool { return l.Some(func(e labkit.J) bool { return e.Eq(n) }) }
	v4 := func(d labkit.Reply) labkit.J { return byVlan(d.J("igmp", "vlans")) }
	v6 := func(d labkit.Reply) labkit.J { return byVlan(d.J("mld", "vlans")) }
	qr := func(d labkit.Reply) labkit.J { return byVlan(d.J("igmp", "queriers")) }
	av := func(d labkit.Reply) (labkit.J, bool) {
		return d.J("arp", "vlans").Find(func(e labkit.J) bool { return e.G("vlan").Eq(vlan) })
	}
	// What the test VLAN and port look like, as one comparable line.
	view := func(d labkit.Reply) string {
		x, arp := av(d)
		var lists []string
		for _, r := range d.J("arp", "lists").L() {
			lists = append(lists, r.G("name").S()+"/"+r.G("ip").S()+"/"+r.G("mac").S())
		}
		sort.Strings(lists)
		var arpList any
		if arp {
			arpList = x.G("list").V
		}
		return labkit.JSON(map[string]any{
			"igmp": v4(d).G("enabled").V, "leave": v4(d).G("immediateLeave").V, "mld": v6(d).G("enabled").V,
			"q": qr(d).G("enabled").V, "qAddr": qr(d).G("address").V, "qVer": qr(d).G("version").V, "qElect": qr(d).G("election").V,
			"dhcp": includes(d.J("dhcp", "vlans"), vlan), "dhcpTrust": includes(d.J("dhcp", "trusted"), ifx), "verifyMac": d.J("dhcp", "verifyMac").V,
			"arp": arp, "arpList": arpList, "arpTrust": includes(d.J("arp", "trusted"), ifx), "validation": d.J("arp", "validation").V, "logInterval": d.J("arp", "logInterval").V,
			"lists": lists,
			"on":    []any{d.J("igmp", "enabled").V, d.J("igmp", "querier").V, d.J("mld", "enabled").V, d.J("dhcp", "enabled").V, d.J("arp", "enabled").V},
		})
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	status := func() labkit.Reply { return k.Post("/api/security/status", nil) }
	if !cleanup {
		_, undo, err := k.EnsureVlan(vlan)
		if err != nil {
			k.Check("VLAN "+vl+" is there for the test", false, err.Error())
			return finish()
		}
		undoVlan = undo
	}

	// ---- 1. read
	d0 := status()
	if !k.Check("read the switching security settings", d0.HTTPOK && d0.J("igmp").B() && d0.J("dhcp").B() && d0.J("arp").B(), d0.Error()) {
		return finish()
	}
	joinNums := func(l labkit.J) string {
		var s []string
		for _, e := range l.L() {
			s = append(s, e.S())
		}
		return strings.Join(s, ",")
	}
	if !k.Check("VLAN "+vl+" is on the switch", includes(d0.J("vlanIds"), vlan), "VLANs: "+joinNums(d0.J("vlanIds"))) {
		return finish()
	}
	var arpV, igV, mldV []string
	var otherDhcp, otherArp []string
	for _, x := range d0.J("arp", "vlans").L() {
		s := x.G("vlan").S()
		if x.G("list").B() {
			s += "/" + x.G("list").S()
		}
		arpV = append(arpV, s)
		if !x.G("vlan").Eq(vlan) {
			otherArp = append(otherArp, x.G("vlan").S())
		}
	}
	for _, x := range d0.J("dhcp", "vlans").L() {
		if !x.Eq(vlan) {
			otherDhcp = append(otherDhcp, x.S())
		}
	}
	for _, x := range d0.J("igmp", "vlans").L() {
		if x.G("enabled").B() {
			igV = append(igV, x.G("vlan").S())
		}
	}
	for _, x := range d0.J("mld", "vlans").L() {
		if x.G("enabled").B() {
			mldV = append(mldV, x.G("vlan").S())
		}
	}
	k.Say("  switch: IGMP snooping " + d0.J("igmp", "enabled").S() + ", querier " + d0.J("igmp", "querier").S() + ", MLD snooping " + d0.J("mld", "enabled").S() +
		", DHCP snooping " + d0.J("dhcp", "enabled").S() + " on VLANs " + joinNums(d0.J("dhcp", "vlans")) + ", ARP inspection " + d0.J("arp", "enabled").S() +
		" on VLANs " + strings.Join(arpV, ","))
	k.Say("  IGMP snooping on VLANs " + strings.Join(igV, ",") + "; MLD snooping on VLANs " + strings.Join(mldV, ",") +
		"; trusted ports DHCP " + joinNums(d0.J("dhcp", "trusted")) + ", ARP " + joinNums(d0.J("arp", "trusted")))
	k.Say("  VLAN " + vl + " and port " + is + ": " + view(d0))

	step := func(label, url string, body labkit.M, test func(labkit.Reply) bool) bool {
		r := k.Post(url, body)
		d := status()
		ok := r.HTTPOK && test(d)
		det := r.Error()
		if det == "" && !ok {
			det = view(d)
		}
		return k.Check(label, ok, det)
	}
	noArp := func(d labkit.Reply) bool { _, ok := av(d); return !ok }
	listHas := func(d labkit.Reply, name, ip string) bool {
		return d.J("arp", "lists").Some(func(x labkit.J) bool { return x.G("name").S() == name && x.G("ip").S() == ip })
	}

	if cleanup {
		if includes(d0.J("dhcp", "vlans"), vlan) {
			step("DHCP snooping off on VLAN "+vl, "/api/security/dhcp-vlan", labkit.M{"vlan": vlan, "on": false}, func(d labkit.Reply) bool { return !includes(d.J("dhcp", "vlans"), vlan) })
		}
		if _, ok := av(d0); ok {
			step("ARP inspection off on VLAN "+vl, "/api/security/arp-vlan", labkit.M{"vlan": vlan, "on": false}, noArp)
		}
		if includes(d0.J("dhcp", "trusted"), ifx) {
			step("port "+is+" not trusted for DHCP snooping", "/api/security/dhcp-trust", labkit.M{"ifIndex": ifx, "on": false}, func(d labkit.Reply) bool { return !includes(d.J("dhcp", "trusted"), ifx) })
		}
		if includes(d0.J("arp", "trusted"), ifx) {
			step("port "+is+" not trusted for ARP inspection", "/api/security/arp-trust", labkit.M{"ifIndex": ifx, "on": false}, func(d labkit.Reply) bool { return !includes(d.J("arp", "trusted"), ifx) })
		}
		for _, r := range d0.J("arp", "lists").L() {
			name, ip := r.G("name").S(), r.G("ip").S()
			if name == refList || name == testList {
				step("removed "+name+" "+ip, "/api/security/arp-list/remove", labkit.M{"name": name, "ip": ip}, func(d labkit.Reply) bool { return !listHas(d, name, ip) })
			}
		}
		if qr(d0).G("enabled").B() {
			step("querier off on VLAN "+vl, "/api/security/querier", labkit.M{"vlan": vlan, "enabled": false}, func(d labkit.Reply) bool { return qr(d).G("enabled").IsFalse() })
		}
		if v4(d0).G("enabled").B() {
			step("IGMP snooping off on VLAN "+vl, "/api/security/snoop-vlan", labkit.M{"family": "ipv4", "vlan": vlan, "enabled": false}, func(d labkit.Reply) bool { return v4(d).G("enabled").IsFalse() })
		}
		if d0.J("dhcp", "enabled").B() && len(otherDhcp) == 0 {
			step("DHCP snooping off for the switch", "/api/security/dhcp", labkit.M{"enabled": false}, func(d labkit.Reply) bool { return d.J("dhcp", "enabled").IsFalse() })
		}
		if d0.J("arp", "enabled").B() && len(otherArp) == 0 {
			step("ARP inspection off for the switch", "/api/security/arp", labkit.M{"enabled": false}, func(d labkit.Reply) bool { return d.J("arp", "enabled").IsFalse() })
		}
		k.Say("  now: " + view(status()))
		return finish()
	}

	// ---- 2. multicast on the test VLAN
	{
		a4, b6, q := v4(d0), v6(d0), qr(d0)
		en, il := a4.G("enabled").B(), a4.G("immediateLeave").B()
		step("IGMP snooping "+onOff(!en)+" on VLAN "+vl, "/api/security/snoop-vlan", labkit.M{"family": "ipv4", "vlan": vlan, "enabled": !en}, func(d labkit.Reply) bool { return v4(d).G("enabled").Eq(!en) })
		step("IGMP snooping back "+onOff(en), "/api/security/snoop-vlan", labkit.M{"family": "ipv4", "vlan": vlan, "enabled": en}, func(d labkit.Reply) bool { return v4(d).G("enabled").Eq(en) })
		step("immediate leave "+onOff(!il), "/api/security/snoop-vlan", labkit.M{"family": "ipv4", "vlan": vlan, "immediateLeave": !il}, func(d labkit.Reply) bool { return v4(d).G("immediateLeave").Eq(!il) })
		step("immediate leave back "+onOff(il), "/api/security/snoop-vlan", labkit.M{"family": "ipv4", "vlan": vlan, "immediateLeave": il}, func(d labkit.Reply) bool { return v4(d).G("immediateLeave").Eq(il) })
		if !b6.G("enabled").Nil() {
			e6 := b6.G("enabled").B()
			step("MLD snooping "+onOff(!e6)+" on VLAN "+vl, "/api/security/snoop-vlan", labkit.M{"family": "ipv6", "vlan": vlan, "enabled": !e6}, func(d labkit.Reply) bool { return v6(d).G("enabled").Eq(!e6) })
			step("MLD snooping back "+onOff(e6), "/api/security/snoop-vlan", labkit.M{"family": "ipv6", "vlan": vlan, "enabled": e6}, func(d labkit.Reply) bool { return v6(d).G("enabled").Eq(e6) })
		} else {
			k.Say("SKIP MLD snooping on the VLAN: not reported")
		}
		if !d0.J("mld", "enabled").B() && !d0.J("mld", "vlans").Some(func(v labkit.J) bool { return v.G("enabled").B() }) {
			step("MLD snooping on for the switch", "/api/security/multicast", labkit.M{"mld": true}, func(d labkit.Reply) bool { return d.J("mld", "enabled").IsTrue() })
			step("MLD snooping off again for the switch", "/api/security/multicast", labkit.M{"mld": false}, func(d labkit.Reply) bool { return d.J("mld", "enabled").IsFalse() })
		} else {
			k.Say("SKIP MLD snooping for the switch: it is on, or a VLAN uses it")
		}
		if !q.G("enabled").Nil() {
			qe, qel := q.G("enabled").B(), q.G("election").B()
			step("querier "+onOff(!qe)+" on VLAN "+vl, "/api/security/querier", labkit.M{"vlan": vlan, "enabled": !qe}, func(d labkit.Reply) bool { return qr(d).G("enabled").Eq(!qe) })
			step("querier back "+onOff(qe), "/api/security/querier", labkit.M{"vlan": vlan, "enabled": qe}, func(d labkit.Reply) bool { return qr(d).G("enabled").Eq(qe) })
			step("querier address 192.0.2.1", "/api/security/querier", labkit.M{"vlan": vlan, "address": "192.0.2.1"}, func(d labkit.Reply) bool { return qr(d).G("address").S() == "192.0.2.1" })
			back := q.G("address").S()
			if back == "255.255.255.255" {
				back = ""
			}
			label := back
			if label == "" {
				label = "automatic"
			}
			step("querier address back to "+label, "/api/security/querier", labkit.M{"vlan": vlan, "address": back}, func(d labkit.Reply) bool { return qr(d).G("address").Eq(q.G("address").V) })
			ver := 3
			if q.G("version").Eq(3) {
				ver = 2
			}
			step("querier version "+itoa(ver), "/api/security/querier", labkit.M{"vlan": vlan, "version": ver}, func(d labkit.Reply) bool { return qr(d).G("version").Eq(ver) })
			step("querier version back to "+q.G("version").S(), "/api/security/querier", labkit.M{"vlan": vlan, "version": q.G("version").V}, func(d labkit.Reply) bool { return qr(d).G("version").Eq(q.G("version").V) })
			step("querier election "+onOff(!qel), "/api/security/querier", labkit.M{"vlan": vlan, "election": !qel}, func(d labkit.Reply) bool { return qr(d).G("election").Eq(!qel) })
			step("querier election back "+onOff(qel), "/api/security/querier", labkit.M{"vlan": vlan, "election": qel}, func(d labkit.Reply) bool { return qr(d).G("election").Eq(qel) })
		} else {
			k.Say("SKIP the querier: not reported for the VLAN")
		}
	}

	// ---- 3. DHCP snooping
	{
		on := includes(d0.J("dhcp", "vlans"), vlan)
		step("DHCP snooping "+onOff(!on)+" on VLAN "+vl, "/api/security/dhcp-vlan", labkit.M{"vlan": vlan, "on": !on}, func(d labkit.Reply) bool { return includes(d.J("dhcp", "vlans"), vlan) == !on })
		step("DHCP snooping back "+onOff(on), "/api/security/dhcp-vlan", labkit.M{"vlan": vlan, "on": on}, func(d labkit.Reply) bool { return includes(d.J("dhcp", "vlans"), vlan) == on })
		t := includes(d0.J("dhcp", "trusted"), ifx)
		not := ""
		if t {
			not = " not"
		}
		step("port "+is+not+" trusted for DHCP snooping", "/api/security/dhcp-trust", labkit.M{"ifIndex": ifx, "on": !t}, func(d labkit.Reply) bool { return includes(d.J("dhcp", "trusted"), ifx) == !t })
		step("port "+is+" trust for DHCP snooping put back", "/api/security/dhcp-trust", labkit.M{"ifIndex": ifx, "on": t}, func(d labkit.Reply) bool { return includes(d.J("dhcp", "trusted"), ifx) == t })
		m := d0.J("dhcp", "verifyMac").B()
		step("MAC check "+onOff(!m), "/api/security/dhcp", labkit.M{"verifyMac": !m}, func(d labkit.Reply) bool { return d.J("dhcp", "verifyMac").Eq(!m) })
		step("MAC check back "+onOff(m), "/api/security/dhcp", labkit.M{"verifyMac": m}, func(d labkit.Reply) bool { return d.J("dhcp", "verifyMac").Eq(m) })
	}

	// ---- 4. ARP inspection
	{
		x, had := av(d0)
		if had {
			list := x.G("list")
			listIs := func(want any) func(labkit.Reply) bool {
				return func(d labkit.Reply) bool { y, ok := av(d); return ok && y.G("list").Eq(want) }
			}
			step("ARP inspection off on VLAN "+vl, "/api/security/arp-vlan", labkit.M{"vlan": vlan, "on": false}, noArp)
			body := labkit.M{"vlan": vlan, "on": true}
			label := "ARP inspection back on"
			if list.B() {
				body["list"] = list.V
				label += " with " + list.S()
			}
			step(label, "/api/security/arp-vlan", body, listIs(list.V))
			if list.B() {
				step("ARP list cleared on VLAN "+vl, "/api/security/arp-vlan", labkit.M{"vlan": vlan, "list": ""}, listIs(""))
				step("ARP list "+list.S()+" put back", "/api/security/arp-vlan", labkit.M{"vlan": vlan, "list": list.V}, listIs(list.V))
			}
		} else {
			step("ARP inspection on for VLAN "+vl, "/api/security/arp-vlan", labkit.M{"vlan": vlan, "on": true}, func(d labkit.Reply) bool { return !noArp(d) })
			step("ARP inspection off again on VLAN "+vl, "/api/security/arp-vlan", labkit.M{"vlan": vlan, "on": false}, noArp)
		}
		t := includes(d0.J("arp", "trusted"), ifx)
		not := ""
		if t {
			not = " not"
		}
		step("port "+is+not+" trusted for ARP inspection", "/api/security/arp-trust", labkit.M{"ifIndex": ifx, "on": !t}, func(d labkit.Reply) bool { return includes(d.J("arp", "trusted"), ifx) == !t })
		step("port "+is+" trust for ARP inspection put back", "/api/security/arp-trust", labkit.M{"ifIndex": ifx, "on": t}, func(d labkit.Reply) bool { return includes(d.J("arp", "trusted"), ifx) == t })
		val := d0.J("arp", "validation").B()
		step("packet check "+onOff(!val), "/api/security/arp", labkit.M{"validation": !val}, func(d labkit.Reply) bool { return d.J("arp", "validation").Eq(!val) })
		step("packet check back "+onOff(val), "/api/security/arp", labkit.M{"validation": val}, func(d labkit.Reply) bool { return d.J("arp", "validation").Eq(val) })
		if li0 := d0.J("arp", "logInterval"); !li0.Nil() && li0.N() <= 86400 {
			li := 60
			if li0.Eq(60) {
				li = 120
			}
			step("log interval "+itoa(li), "/api/security/arp", labkit.M{"logInterval": li}, func(d labkit.Reply) bool { return d.J("arp", "logInterval").Eq(li) })
			step("log interval back to "+li0.S(), "/api/security/arp", labkit.M{"logInterval": li0.V}, func(d labkit.Reply) bool { return d.J("arp", "logInterval").Eq(li0.V) })
		}
		for _, r := range d0.J("arp", "lists").L() {
			if r.G("name").S() == testList {
				ip := r.G("ip").S()
				step("removed "+testList+" "+ip+" left by an earlier run", "/api/security/arp-list/remove", labkit.M{"name": testList, "ip": ip}, func(d labkit.Reply) bool { return !listHas(d, testList, ip) })
			}
		}
		has := func(d labkit.Reply, ip, mac string) bool {
			return d.J("arp", "lists").Some(func(x labkit.J) bool {
				return x.G("name").S() == testList && x.G("ip").S() == ip && (mac == "" || x.G("mac").S() == mac)
			})
		}
		step("new list "+testList+" with 192.0.2.30", "/api/security/arp-list/add", labkit.M{"name": testList, "ip": "192.0.2.30", "mac": "02:00:5e:10:00:30"}, func(d labkit.Reply) bool { return has(d, "192.0.2.30", "02:00:5e:10:00:30") })
		step("a second entry 192.0.2.31", "/api/security/arp-list/add", labkit.M{"name": testList, "ip": "192.0.2.31", "mac": "02:00:5e:10:00:31"}, func(d labkit.Reply) bool { return has(d, "192.0.2.31", "02:00:5e:10:00:31") })
		step("192.0.2.30 removed", "/api/security/arp-list/remove", labkit.M{"name": testList, "ip": "192.0.2.30"}, func(d labkit.Reply) bool { return !has(d, "192.0.2.30", "") && has(d, "192.0.2.31", "") })
		step("192.0.2.31 removed, and the list with it", "/api/security/arp-list/remove", labkit.M{"name": testList, "ip": "192.0.2.31"}, func(d labkit.Reply) bool {
			return !d.J("arp", "lists").Some(func(x labkit.J) bool { return x.G("name").S() == testList })
		})
	}

	// ---- 5. switch-wide, only when the test VLAN is the only user
	if d0.J("dhcp", "enabled").B() && len(otherDhcp) == 0 {
		step("DHCP snooping off for the switch", "/api/security/dhcp", labkit.M{"enabled": false}, func(d labkit.Reply) bool { return d.J("dhcp", "enabled").IsFalse() })
		step("DHCP snooping on again for the switch", "/api/security/dhcp", labkit.M{"enabled": true}, func(d labkit.Reply) bool { return d.J("dhcp", "enabled").IsTrue() })
	} else if d0.J("dhcp", "enabled").B() {
		k.Say("SKIP DHCP snooping for the switch: VLANs " + strings.Join(otherDhcp, ",") + " use it")
	} else {
		k.Say("SKIP DHCP snooping for the switch: it is off")
	}
	if d0.J("arp", "enabled").B() && len(otherArp) == 0 {
		step("ARP inspection off for the switch", "/api/security/arp", labkit.M{"enabled": false}, func(d labkit.Reply) bool { return d.J("arp", "enabled").IsFalse() })
		step("ARP inspection on again for the switch", "/api/security/arp", labkit.M{"enabled": true}, func(d labkit.Reply) bool { return d.J("arp", "enabled").IsTrue() })
	} else if d0.J("arp", "enabled").B() {
		k.Say("SKIP ARP inspection for the switch: VLANs " + strings.Join(otherArp, ",") + " use it")
	} else {
		k.Say("SKIP ARP inspection for the switch: it is off")
	}

	d := status()
	k.Check("VLAN "+vl+", port "+is+" and the switch are as they were", view(d) == view(d0), view(d)+" vs "+view(d0))
	return finish()
}
