package labtests

import (
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// DHCP relay (the DHCP panel), IP source guard and DoS prevention (the
// security panel). Every change is put back, and nothing is saved to
// startup.
//
// It works on a test VLAN (default 999), a port (default 4) with nothing
// plugged in, and TEST-NET addresses only. When the test VLAN is missing
// it is made (named sbs-test-<id>) with the VLANs card's own write and
// deleted again at the end.
//
//  1. Reads both panels.
//  2. DHCP relay: a server 192.0.2.67 added and removed; relay on for the
//     test VLAN and off again; relay for the whole switch off and back on
//     (about two seconds; only when it was on).
//  3. IP source guard: on for the port and off again; the switch-wide
//     setting flipped and put back.
//  4. DoS prevention: the mode, the SYN-FIN and reserved-address checks,
//     SYN protection's mode, threshold and recovery time, and one known
//     attack, each changed and put back; a dropped range 203.0.113.0/24
//     added and removed.
//  5. Checks the relay, the port and the switch are as they were.
func init() {
	register(Test{Name: "dhcp-security", Usage: "[port ifIndex] [--vlan=999]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runDhcpSecurity})
}

func runDhcpSecurity(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	vlan := 999
	if v, ok := a.Flags["vlan"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 2 || n > 4094 {
			k.Say("--vlan takes a VLAN from 2 to 4094")
			return 2
		}
		vlan = n
	}
	const server = "192.0.2.67"
	rangeIP, rangeMask := "203.0.113.0", "255.255.255.0"
	vl, is := itoa(vlan), itoa(ifx)

	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	w, err := k.LoadPageWrites("vlan", "")
	if err != nil {
		k.Check("load the page's write code", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	defer w.Close()
	vs := w.Obj(labkit.M{"target": k.TargetJSON(), "host": k.Host, "health": labkit.M{"sviAddrs": []any{}}})

	type state struct{ dh, sec labkit.Reply }
	both := func() state {
		return state{k.Post("/api/dhcp/status", nil), k.Post("/api/security/status", nil)}
	}
	has := func(l labkit.J, v any) bool { return l.Some(func(e labkit.J) bool { return e.Eq(v) }) }
	view := func(s state) string {
		r, g, d := s.dh.J("relay"), s.sec.J("ipsg"), s.sec.J("dos")
		var servers, known, martians []string
		var vlans []int
		for _, x := range r.G("servers").L() {
			servers = append(servers, x.S())
		}
		for _, x := range r.G("vlans").L() {
			vlans = append(vlans, x.I())
		}
		for _, x := range d.G("known").L() {
			known = append(known, x.G("id").S()+":"+x.G("on").S())
		}
		for _, x := range d.G("martians").L() {
			martians = append(martians, x.G("ip").S()+"/"+x.G("mask").S())
		}
		sort.Strings(servers)
		sort.Ints(vlans)
		sort.Strings(martians)
		return labkit.JSON(labkit.M{
			"relay": r.G("enabled").V, "servers": servers, "vlans": vlans,
			"ipsg": g.G("enabled").V, "ipsgPort": has(g.G("ports"), ifx),
			"dos":   []any{d.G("mode").V, d.G("synFin").V, d.G("reservedMartian").V, d.G("synMode").V, d.G("synThreshold").V, d.G("synRecovery").V},
			"known": known, "martians": martians,
		})
	}

	// ---- 1. read
	s0 := both()
	if !k.Check("read the DHCP settings", s0.dh.HTTPOK && s0.dh.J("relay").B(), s0.dh.Error()) {
		return k.Finish("", true, "")
	}
	if !k.Check("read the security settings", s0.sec.HTTPOK && s0.sec.J("dos").B() && s0.sec.J("ipsg").B(), s0.sec.Error()) {
		return k.Finish("", true, "")
	}
	made := false
	if !has(s0.sec.J("vlanIds"), vlan) {
		r, cerr := w.Call("createVlan", vs, vlan, "sbs-test-"+vl)
		after := k.Post("/api/security/status", nil)
		rj := labkit.J{V: r}
		made = cerr == nil && rj.G("ok").B()
		detail := rj.G("error").S()
		if cerr != nil {
			detail = cerr.Error()
		}
		if detail == "" {
			detail = "VLANs: " + after.J("vlanIds").String()
		}
		if !k.Check("VLAN "+vl+" made for the test (it was missing)", made && has(after.J("vlanIds"), vlan), detail) {
			return k.Finish("", true, "")
		}
	} else {
		k.Say("  VLAN " + vl + " is on the switch")
	}
	before := view(s0)
	k.Say("  before: " + before)

	step := func(label, url string, body labkit.M, test func(s state) bool) bool {
		r := k.Post(url, body)
		s := both()
		ok := r.HTTPOK && test(s)
		detail := r.Error()
		if detail == "" && !ok {
			detail = view(s)
		}
		return k.Check(label, ok, detail)
	}
	relay := func(s state) labkit.J { return s.dh.J("relay") }
	dos := func(s state) labkit.J { return s.sec.J("dos") }
	onOffWord := func(b bool) string { return onOff(b) }

	// ---- 2. DHCP relay
	r0 := relay(s0)
	if has(r0.G("servers"), server) {
		k.Say("SKIP adding " + server + ": already a relay server")
	} else {
		step("relay server "+server+" added", "/api/dhcp/relay-server/add", labkit.M{"ip": server}, func(s state) bool { return has(relay(s).G("servers"), server) })
		step("relay server "+server+" removed", "/api/dhcp/relay-server/remove", labkit.M{"ip": server}, func(s state) bool { return !has(relay(s).G("servers"), server) })
	}
	on := has(r0.G("vlans"), vlan)
	step("relay "+onOffWord(!on)+" for VLAN "+vl, "/api/dhcp/relay-vlan", labkit.M{"vlan": vlan, "on": !on}, func(s state) bool { return has(relay(s).G("vlans"), vlan) == !on })
	step("relay back "+onOffWord(on)+" for VLAN "+vl, "/api/dhcp/relay-vlan", labkit.M{"vlan": vlan, "on": on}, func(s state) bool { return has(relay(s).G("vlans"), vlan) == on })
	if r0.G("enabled").B() {
		step("relay off for the switch", "/api/dhcp/relay", labkit.M{"enabled": false}, func(s state) bool { return relay(s).G("enabled").IsFalse() })
		step("relay on again for the switch", "/api/dhcp/relay", labkit.M{"enabled": true}, func(s state) bool { return relay(s).G("enabled").IsTrue() })
	} else {
		k.Say("SKIP relay for the switch: it is off")
	}

	// ---- 3. IP source guard
	g := s0.sec.J("ipsg")
	p := has(g.G("ports"), ifx)
	ipsgPort := func(s state) bool { return has(s.sec.J("ipsg", "ports"), ifx) }
	step("IP source guard "+onOffWord(!p)+" for port "+is, "/api/security/ipsg-port", labkit.M{"ifIndex": ifx, "on": !p}, func(s state) bool { return ipsgPort(s) == !p })
	step("IP source guard back "+onOffWord(p)+" for port "+is, "/api/security/ipsg-port", labkit.M{"ifIndex": ifx, "on": p}, func(s state) bool { return ipsgPort(s) == p })
	if !g.G("enabled").Nil() {
		e := g.G("enabled").B()
		step("IP source guard "+onOffWord(!e)+" for the switch", "/api/security/ipsg", labkit.M{"enabled": !e}, func(s state) bool { return s.sec.J("ipsg", "enabled").Eq(!e) })
		step("IP source guard back "+onOffWord(e)+" for the switch", "/api/security/ipsg", labkit.M{"enabled": e}, func(s state) bool { return s.sec.J("ipsg", "enabled").Eq(e) })
	}

	// ---- 4. DoS prevention
	d := dos(s0)
	flip := func(field string, x, y any, words string) {
		cur := d.G(field)
		if cur.Nil() {
			k.Say("SKIP " + words + ": not reported")
			return
		}
		other := x
		if cur.Eq(x) {
			other = y
		}
		step(words+" "+labkit.Str(other), "/api/security/dos", labkit.M{field: other}, func(s state) bool { return dos(s).G(field).Eq(other) })
		step(words+" back to "+cur.S(), "/api/security/dos", labkit.M{field: cur.V}, func(s state) bool { return dos(s).G(field).Eq(cur.V) })
	}
	flip("mode", "off", "switch-wide", "DoS prevention")
	flip("synFin", true, false, "SYN-FIN check")
	flip("synMode", "block", "report", "SYN protection")
	flip("synThreshold", 80, 90, "SYN threshold")
	flip("synRecovery", 60, 90, "recovery time")
	// Known attacks, new dropped ranges and the reserved-address check are
	// taken only while DoS prevention is on; with it off the app says so and
	// sends nothing. With it off, it is turned on (switch-wide) for these
	// steps and back off after.
	modeOff := d.G("mode").S() == "off"
	if modeOff {
		r := k.Post("/api/security/dos-attack", labkit.M{"attack": 3, "on": true})
		k.Check("a known attack is refused while DoS prevention is off, before anything is sent",
			!r.HTTPOK && regexp.MustCompile(`Turn DoS prevention on first`).MatchString(r.Error()), orStr(r.Error(), "it was sent"))
		step("DoS prevention switch-wide for the next steps", "/api/security/dos", labkit.M{"mode": "switch-wide"}, func(s state) bool { return dos(s).G("mode").S() == "switch-wide" })
	}
	flip("reservedMartian", true, false, "reserved-address check")
	attack3 := func(s state) labkit.J {
		x, _ := dos(s).G("known").Find(func(e labkit.J) bool { return e.G("id").Eq(3) })
		return x
	}
	if a3 := attack3(s0); !a3.Nil() {
		o := a3.G("on").B()
		step("Back Orifice blocking "+onOffWord(!o), "/api/security/dos-attack", labkit.M{"attack": 3, "on": !o}, func(s state) bool { return attack3(s).G("on").Eq(!o) })
		step("Back Orifice blocking back "+onOffWord(o), "/api/security/dos-attack", labkit.M{"attack": 3, "on": o}, func(s state) bool { return attack3(s).G("on").Eq(o) })
	}
	hasRange := func(s state) bool {
		return dos(s).G("martians").Some(func(m labkit.J) bool { return m.G("ip").S() == rangeIP && m.G("mask").S() == rangeMask })
	}
	rangeBody := labkit.M{"ip": rangeIP, "mask": rangeMask}
	if hasRange(s0) {
		k.Say("SKIP the dropped range: " + rangeIP + " is already there")
	} else {
		step("dropped range "+rangeIP+"/24 added", "/api/security/martian/add", rangeBody, hasRange)
		step("dropped range "+rangeIP+"/24 removed", "/api/security/martian/remove", rangeBody, func(s state) bool { return !hasRange(s) })
	}
	if modeOff {
		step("DoS prevention back to off", "/api/security/dos", labkit.M{"mode": "off"}, func(s state) bool { return dos(s).G("mode").S() == "off" })
	}

	// ---- 5. the end state
	now := view(both())
	k.Check("relay, port "+is+" and DoS prevention are as they were", now == before, map[bool]string{true: "", false: now + " vs " + before}[now == before])
	if made {
		r, derr := w.Call("deleteVlan", vs, vlan)
		after := k.Post("/api/security/status", nil)
		rj := labkit.J{V: r}
		detail := rj.G("error").S()
		if derr != nil {
			detail = derr.Error()
		}
		k.Check("VLAN "+vl+" deleted again", derr == nil && rj.G("ok").B() && !has(after.J("vlanIds"), vlan), detail)
	}
	return k.Finish("", true, "")
}
