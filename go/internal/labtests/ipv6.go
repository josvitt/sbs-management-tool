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

// IPv6 on a test VLAN (--vlan=999, made when the switch has none; its
// ifIndex --ifindex, default 99999 + VLAN): autoconfig flipped and back, an
// address added and removed, static routes (a /48 and the default) added
// and removed, a DNS server added and removed, IPv6 off and on, and
// whatever the switch dropped put back. --cleanup removes only the
// documentation-range samples left by an earlier run and turns IPv6 off.
// Give the switch's IPv4 address: this turns IPv6 off on an interface,
// which must not be the way the app reaches the switch.
func init() {
	register(Test{Name: "ipv6", Usage: "<IPv4 address> [--vlan=999] [--ifindex=N] [--cleanup] [results folder]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runIPv6})
}

func runIPv6(k *labkit.Kit, a Args) int {
	vlan := 999
	if v := a.Flags["vlan"]; v != "" {
		vlan, _ = strconv.Atoi(v)
	}
	ifx := 99999 + vlan
	if v := a.Flags["ifindex"]; v != "" {
		ifx, _ = strconv.Atoi(v)
	}
	cleanup := a.Flag("cleanup")
	if vlan < 2 || vlan > 4094 || ifx <= 0 {
		fmt.Fprintln(os.Stderr, "Usage: SBS_COMM=<community> lab test ipv6 <IPv4 address> [--vlan=999] [--ifindex=N] [--cleanup] [results folder]")
		return 2
	}
	if strings.Contains(a.Host, ":") {
		fmt.Fprintln(os.Stderr, "Give the switch's IPv4 address: this test turns IPv6 off on an interface, which must not be the way the app reaches the switch.")
		return 2
	}
	// A second prefix: a second address in the same /64 as the sample was
	// refused (WrongValue) by every form on .253, so it is tried only as a note.
	const testAddr, samePrefix, testRoute, nextHop, testDNS = "2001:db8:996::2", "2001:db8:999::2", "2001:db8:997::", "2001:db8:999::fe", "2001:db8:999::54"
	vl := strconv.Itoa(vlan)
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
	iface := func(d labkit.Reply) labkit.J {
		if i, ok := d.J("summary").Find(func(x labkit.J) bool { return x.G("ifIndex").Eq(ifx) }); ok {
			return i
		}
		return labkit.J{V: map[string]any{"on": false, "global": []any{}}}
	}
	routesVia := func(d labkit.Reply) []labkit.J {
		var out []labkit.J
		for _, r := range d.J("staticRoutes").L() {
			if r.G("ifIndex").Eq(ifx) {
				out = append(out, r)
			}
		}
		return out
	}
	staticDNS := func(d labkit.Reply) []labkit.J {
		var out []labkit.J
		for _, r := range d.J("dnsServers").L() {
			if r.G("source").S() == "static" {
				out = append(out, r)
			}
		}
		return out
	}
	// The test interface, its routes and the DNS servers, as one comparable line.
	view := func(d labkit.Reply) string {
		i := iface(d)
		var global, routes, dns []string
		for _, g := range i.G("global").L() {
			if g.G("origin").S() == "manual" {
				global = append(global, g.G("address").S()+"/"+g.G("prefixLength").S())
			}
		}
		for _, r := range routesVia(d) {
			routes = append(routes, r.G("dest").S()+">"+r.G("nextHop").S()+"/"+r.G("cost").S())
		}
		for _, r := range staticDNS(d) {
			dns = append(dns, r.G("address").S())
		}
		sort.Strings(global)
		sort.Strings(routes)
		sort.Strings(dns)
		return labkit.JSON(map[string]any{"on": i.G("on").V, "autoconfig": i.G("autoconfig").V, "global": global, "routes": routes, "dns": dns})
	}
	forms := func(r labkit.Reply) string {
		if !r.J("via").B() {
			return ""
		}
		s := " (" + r.J("via").S()
		if r.J("refused").Len() > 0 {
			var p []string
			for _, x := range r.J("refused").L() {
				p = append(p, x.S())
			}
			s += "; refused first: " + strings.Join(p, "; ")
		}
		return s + ")"
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	status := func() labkit.Reply { return k.Post("/api/ipv6/status", nil) }
	step := func(label, url string, body labkit.M, test func(labkit.Reply) bool) labkit.Reply {
		r := k.Post(url, body)
		d := status()
		ok := r.HTTPOK && test(d)
		l := label
		if r.HTTPOK {
			l += forms(r)
		}
		det := r.Error()
		if det == "" && !ok {
			det = view(d)
		}
		k.Check(l, ok, det)
		return d
	}
	hasAddr := func(d labkit.Reply, addr string) bool {
		return iface(d).G("global").Some(func(g labkit.J) bool { return g.G("address").S() == addr })
	}

	// ---- 0. the test VLAN, with IPv6 on, when the switch has none
	if !cleanup {
		made, undo, err := k.EnsureVlan(vlan)
		if err != nil {
			k.Check("VLAN "+vl+" is there for the test", false, err.Error())
			return finish()
		}
		undoVlan = undo
		if made {
			on := k.Post("/api/ipv6/enabled", labkit.M{"ifIndex": ifx, "on": true})
			d := on.Error()
			if d == "" {
				d = "via " + on.J("via").S()
			}
			k.Check("IPv6 on for the new VLAN "+vl, on.HTTPOK, d)
		}
	}

	// ---- 1. read
	d0 := status()
	if !k.Check("read the IPv6 settings", d0.HTTPOK && d0.J("summary").IsArr(), d0.Error()) {
		return finish()
	}
	var ifs []string
	for _, i := range d0.J("summary").L() {
		var g []string
		for _, x := range i.G("global").L() {
			g = append(g, x.G("address").S()+"/"+x.G("prefixLength").S()+" "+x.G("origin").S())
		}
		k.Say("  ifIndex " + i.G("ifIndex").S() + ": IPv6 " + i.G("on").S() + ", link-local " + i.G("linkLocal").S() + ", global " + strings.Join(g, ", ") +
			", autoconfig " + i.G("autoconfig").S() + ", DHCPv6 " + i.G("dhcp").S())
		ifs = append(ifs, i.G("ifIndex").S())
	}
	var rs, ds, en []string
	for _, r := range d0.J("staticRoutes").L() {
		s := r.G("dest").S() + " via " + r.G("nextHop").S() + " if " + r.G("ifIndex").S() + " metric " + r.G("cost").S()
		if r.G("active").B() {
			s += " in use"
		}
		rs = append(rs, s)
	}
	for _, r := range d0.J("dnsServers").L() {
		ds = append(ds, r.G("address").S()+" "+r.G("source").S())
	}
	for _, x := range d0.J("interfaces").L() {
		st := "down"
		if x.G("enabled").B() {
			st = "up"
		}
		en = append(en, x.G("ifIndex").S()+"="+st)
	}
	k.Say("  static routes: " + strings.Join(rs, "; "))
	k.Say("  DNS servers: " + strings.Join(ds, "; "))
	k.Say("  ipv6InterfaceEnableStatus: " + strings.Join(en, ", "))
	k.Say("  VLAN " + vl + " (ifIndex " + strconv.Itoa(ifx) + "): " + view(d0))
	if !k.Check("VLAN "+vl+" (ifIndex "+strconv.Itoa(ifx)+") has IPv6 on", iface(d0).G("on").B(), "interfaces: "+strings.Join(ifs, ",")) {
		return finish()
	}

	if cleanup {
		// Only the documentation-range samples (2001:db8::/32) are removed.
		sample := regexp.MustCompile(`(?i)^2001:db8:`)
		for _, g := range iface(d0).G("global").L() {
			if g.G("origin").S() == "manual" && sample.MatchString(g.G("address").S()) {
				addr := g.G("address").S()
				step("removed "+addr, "/api/ipv6/address/remove", labkit.M{"address": addr}, func(d labkit.Reply) bool { return !hasAddr(d, addr) })
			}
		}
		for _, r := range routesVia(d0) {
			if sample.MatchString(r.G("dest").S()) {
				idx := r.G("index")
				step("removed the route "+r.G("dest").S(), "/api/ipv6/route/remove", labkit.M{"index": idx.V}, func(d labkit.Reply) bool {
					return !d.J("staticRoutes").Some(func(x labkit.J) bool { return x.G("index").Eq(idx.V) })
				})
			}
		}
		for _, r := range staticDNS(d0) {
			addr := r.G("address").S()
			if sample.MatchString(addr) {
				step("removed the DNS server "+addr, "/api/ipv6/dns/remove", labkit.M{"index": r.G("index").V}, func(d labkit.Reply) bool {
					for _, x := range staticDNS(d) {
						if x.G("address").S() == addr {
							return false
						}
					}
					return true
				})
			}
		}
		step("IPv6 off on VLAN "+vl, "/api/ipv6/enabled", labkit.M{"ifIndex": ifx, "on": false}, func(d labkit.Reply) bool { return !iface(d).G("on").B() })
		k.Say("  now: " + view(status()))
		return finish()
	}

	// ---- 2. autoconfig
	ac := iface(d0).G("autoconfig").B()
	step("autoconfig "+onOff(!ac), "/api/ipv6/autoconfig", labkit.M{"ifIndex": ifx, "on": !ac}, func(d labkit.Reply) bool { return iface(d).G("autoconfig").Eq(!ac) })
	step("autoconfig back "+onOff(ac), "/api/ipv6/autoconfig", labkit.M{"ifIndex": ifx, "on": ac}, func(d labkit.Reply) bool { return iface(d).G("autoconfig").Eq(ac) })

	// ---- 3. an address
	if hasAddr(d0, testAddr) {
		step("removed "+testAddr+" left by an earlier run", "/api/ipv6/address/remove", labkit.M{"address": testAddr}, func(d labkit.Reply) bool { return !hasAddr(d, testAddr) })
	}
	if r := k.Post("/api/ipv6/address/add", labkit.M{"ifIndex": ifx, "address": samePrefix, "prefixLength": 64}); r.HTTPOK {
		k.Say("NOTE a second address in the same /64, " + samePrefix + ": taken" + forms(r))
		k.Post("/api/ipv6/address/remove", labkit.M{"address": samePrefix})
	} else {
		k.Say("NOTE a second address in the same /64, " + samePrefix + ": refused: " + r.Error())
	}
	step("address "+testAddr+"/64 added", "/api/ipv6/address/add", labkit.M{"ifIndex": ifx, "address": testAddr, "prefixLength": 64}, func(d labkit.Reply) bool {
		return iface(d).G("global").Some(func(g labkit.J) bool { return g.G("address").S() == testAddr && g.G("prefixLength").Eq(64) })
	})
	step("address "+testAddr+" removed", "/api/ipv6/address/remove", labkit.M{"address": testAddr}, func(d labkit.Reply) bool { return !hasAddr(d, testAddr) })

	// ---- 4. static routes
	route := func(d labkit.Reply, dest string) (labkit.J, bool) {
		return d.J("staticRoutes").Find(func(r labkit.J) bool {
			return r.G("dest").S() == dest && r.G("nextHop").S() == nextHop && r.G("ifIndex").Eq(ifx)
		})
	}
	for _, rt := range []struct {
		dest string
		n    int
	}{{testRoute, 48}, {"::", 0}} {
		key := rt.dest + "/" + strconv.Itoa(rt.n)
		if rt.n == 0 && d0.J("staticRoutes").Some(func(r labkit.J) bool { return r.G("dest").S() == "::/0" }) {
			k.Say("SKIP the default route: the switch has one")
			continue
		}
		gone := func(d labkit.Reply) bool { _, ok := route(d, key); return !ok }
		if left, ok := route(status(), key); ok {
			step("removed "+key+" left by an earlier run", "/api/ipv6/route/remove", labkit.M{"index": left.G("index").V}, gone)
		}
		d := step("route "+key+" via "+nextHop+", metric 5, added", "/api/ipv6/route/add",
			labkit.M{"dest": rt.dest, "prefixLength": rt.n, "nextHop": nextHop, "ifIndex": ifx, "cost": 5}, func(x labkit.Reply) bool {
				r, ok := route(x, key)
				return ok && r.G("cost").Eq(5)
			})
		if r, ok := route(d, key); ok {
			step("route "+key+" removed", "/api/ipv6/route/remove", labkit.M{"index": r.G("index").V}, gone)
		}
	}

	// ---- 5. a DNS server
	dnsOf := func(d labkit.Reply, addr string) (labkit.J, bool) {
		for _, r := range staticDNS(d) {
			if r.G("address").S() == addr {
				return r, true
			}
		}
		return labkit.J{}, false
	}
	noDNS := func(addr string) func(labkit.Reply) bool {
		return func(d labkit.Reply) bool { _, ok := dnsOf(d, addr); return !ok }
	}
	if r, ok := dnsOf(d0, testDNS); ok {
		step("removed "+testDNS+" left by an earlier run", "/api/ipv6/dns/remove", labkit.M{"index": r.G("index").V}, noDNS(testDNS))
	}
	d := step("DNS server "+testDNS+" added", "/api/ipv6/dns/add", labkit.M{"address": testDNS}, func(x labkit.Reply) bool { _, ok := dnsOf(x, testDNS); return ok })
	if r, ok := dnsOf(d, testDNS); ok {
		step("DNS server "+testDNS+" removed", "/api/ipv6/dns/remove", labkit.M{"index": r.G("index").V}, noDNS(testDNS))
	}

	// ---- 6. IPv6 off and on
	var manual []labkit.J
	for _, g := range iface(d0).G("global").L() {
		if g.G("origin").S() == "manual" {
			manual = append(manual, g)
		}
	}
	for _, g := range manual {
		addr := g.G("address").S()
		step("took "+addr+" off for the on/off test", "/api/ipv6/address/remove", labkit.M{"address": addr}, func(d labkit.Reply) bool { return !hasAddr(d, addr) })
	}
	step("IPv6 off on VLAN "+vl+" (the link-local address goes)", "/api/ipv6/enabled", labkit.M{"ifIndex": ifx, "on": false}, func(d labkit.Reply) bool { return !iface(d).G("on").B() })
	step("IPv6 on again (the link-local address comes back)", "/api/ipv6/enabled", labkit.M{"ifIndex": ifx, "on": true}, func(d labkit.Reply) bool { return iface(d).G("on").B() })
	for _, g := range manual {
		addr := g.G("address").S()
		step(addr+"/"+g.G("prefixLength").S()+" put back", "/api/ipv6/address/add", labkit.M{"ifIndex": ifx, "address": addr, "prefixLength": g.G("prefixLength").V}, func(d labkit.Reply) bool { return hasAddr(d, addr) })
	}

	// ---- 7. put back anything dropped, and compare
	d = status()
	if iface(d).G("autoconfig").B() != ac {
		d = step("autoconfig put back", "/api/ipv6/autoconfig", labkit.M{"ifIndex": ifx, "on": ac}, func(x labkit.Reply) bool { return iface(x).G("autoconfig").Eq(ac) })
	}
	destRE := regexp.MustCompile(`^(.+)/(\d+)$`)
	for _, r := range routesVia(d0) {
		idx := r.G("index")
		if d.J("staticRoutes").Some(func(x labkit.J) bool { return x.G("index").Eq(idx.V) }) {
			continue
		}
		m := destRE.FindStringSubmatch(r.G("dest").S())
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		d = step("route "+r.G("dest").S()+" put back (the switch dropped it)", "/api/ipv6/route/add",
			labkit.M{"dest": m[1], "prefixLength": n, "nextHop": r.G("nextHop").V, "ifIndex": ifx, "cost": r.G("cost").V}, func(x labkit.Reply) bool {
				return x.J("staticRoutes").Some(func(y labkit.J) bool { return y.G("index").Eq(idx.V) })
			})
	}
	for _, r := range staticDNS(d0) {
		addr := r.G("address").S()
		if _, ok := dnsOf(d, addr); ok {
			continue
		}
		d = step("DNS server "+addr+" put back (the switch dropped it)", "/api/ipv6/dns/add", labkit.M{"address": addr}, func(x labkit.Reply) bool { _, ok := dnsOf(x, addr); return ok })
	}
	d = status()
	k.Check("VLAN "+vl+", its routes and the DNS servers are as they were", view(d) == view(d0), view(d)+" vs "+view(d0))
	return finish()
}
