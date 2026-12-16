package labtests

import (
	"encoding/hex"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// One switch port made a routed port and back. Run it only on the port
// the owner chose (gi1/0/4 on the lab switch; SBS_TEST_ANY_PORT allows
// another).
//
// Every write goes through the dashboard's own code (public/src, run by
// labkit.PageWrites), so the SETs are exactly the ones the panels send:
//
//  1. A switchport change the "switch" refuses part-way (the refusal is
//     forced here, before it leaves), and the app's undo.
//  2. Routed mode ("no switchport"), a static address, a static route, the
//     DHCP client (skipped when the port has a link), then a refused return
//     to switchport whose undo must put the address back.
//  3. Back to a switchport through the editor's own path.
//  4. A nameserver, a search domain and a host mapping, added and deleted.
//
// It records everything it touches first, compares at the end, puts back
// anything that still differs, and ends with RESTORED OK or NOT RESTORED.
// It never saves the configuration, so a reboot of the switch would also
// bring back the saved state.
func init() {
	register(Test{Name: "routed-port", Usage: "<address> <ifIndex> [results folder]", ExtraArgs: 1, Run: runRoutedPort})
}

var routedPortCols = []string{"vlanSwitchPortModeCategory", "vlanPortModeState", "vlanAccessPortModeVlanId",
	"vlanTrunkPortModeNativeVlanId", "vlanTrunkModeList1to1024", "vlanTrunkModeList1025to2048",
	"vlanTrunkModeList2049to3072", "vlanTrunkModeList3073to4094"}

// rpState is what the test touches: the port's columns (value, or the
// reason there is none), rlDnsClEnable, and each table by row index.
type rpState struct {
	port      map[string][2]string
	dnsEnable string
	tables    map[string]map[string]string
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func runRoutedPort(k *labkit.Kit, a Args) int {
	ifx, err := strconv.Atoi(a.Extra[0])
	if err != nil {
		k.Say("The port must be an ifIndex, such as 4.")
		return 2
	}
	is := itoa(ifx)
	// Test values that cannot clash with a real network: a /30 and a /24
	// from 10.253.244-245, a documentation-range nameserver and a .invalid domain.
	tIP := envOr("SBS_TEST_IP", "10.253.244.1")
	const tMask = "255.255.255.252"
	tNextHop := envOr("SBS_TEST_NEXTHOP", "10.253.244.2")
	tRoute := envOr("SBS_TEST_ROUTE", "10.253.245.0")
	const tRouteMask, tNS, tDomain, tHostName, tHostAddr = "255.255.255.0", "192.0.2.53", "sbs-test.invalid", "sbs-test-host", "192.0.2.10"
	const note = "The configuration was not saved."

	// The dashboard service polls the switch too, and two writers is also
	// two sets of readings. Ask for it to be stopped first.
	k.RefuseIfAppRunning("")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	w, err := k.LoadPageWrites("switch", "")
	if err != nil {
		k.Check("load the page's write code", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	defer w.Close()
	s := w.Obj(labkit.M{"target": k.TargetJSON(), "host": k.Host})
	force := func(f labkit.M) { w.Call("(__force)", f) }
	forcedSay := func() {
		v, _ := w.Call("(function () { return __forcedOid; })")
		if v != nil {
			k.Say("  (refused here, not sent: " + labkit.Str(v) + ")")
		}
	}
	setR := func(vbs any) labkit.J { return setResult(w, s, vbs) }
	call := func(name string, args ...any) labkit.J {
		v, err := w.Call(name, args...)
		if err != nil {
			panic(err.Error())
		}
		return labkit.J{V: v}
	}
	bodyErr := func(r labkit.J) string { return r.G("body", "error").S() }
	str := func(path string) string { return w.S(path) }

	// Reads go straight to the switch as raw varbinds (exact bytes, so the
	// before/after compare and the put-back are exact).
	enc := func(v any) string {
		if b, ok := v.([]byte); ok {
			return "hex:" + hex.EncodeToString(b)
		}
		return labkit.Str(v)
	}
	get := func(names ...string) [][2]string {
		oids := make([]string, len(names))
		for i, n := range names {
			oids[i] = k.Resolve(n)
		}
		out := make([][2]string, len(names))
		vbs, err := k.Get(oids...)
		for i := range out {
			switch {
			case err != nil:
				out[i] = [2]string{"", err.Error()}
			case i < len(vbs) && vbs[i].Missing == "":
				out[i] = [2]string{enc(vbs[i].Value), ""}
			case i < len(vbs):
				out[i] = [2]string{"", vbs[i].Missing}
			}
		}
		return out
	}
	walk := func(base string) map[string]string {
		rows, _ := k.Walk(base)
		m := map[string]string{}
		for _, r := range rows {
			idx := r.OID
			if strings.HasPrefix(r.OID, base+".") {
				idx = r.OID[len(base)+1:]
			}
			m[idx] = enc(r.Value)
		}
		return m
	}
	atoi := func(v string) int {
		n, err := strconv.Atoi(v)
		if err != nil {
			return -1
		}
		return n
	}

	tableNames := []string{"addresses", "addressMasks", "dhcpClients", "staticRoutes", "nameservers", "nameserverRows", "domains", "hosts", "vlanEgress", "vlanUntagged"}
	tables := map[string]string{
		"addresses": str("SVI_IP.ifIndex"), "addressMasks": str("SVI_IP.netmask"),
		"dhcpClients":  str("DHCP_CL.status"),
		"staticRoutes": str("DNS_ROUTE.srRowStatus"),
		"nameservers":  str("DNS_ROUTE.v2ServerStatus"), "nameserverRows": str("DNS_ROUTE.nsInetStatus"),
		"domains": str("DNS_ROUTE.domRowStatus"), "hosts": str("DNS_ROUTE.hostRowStatus"),
		"vlanEgress": "1.3.6.1.2.1.17.7.1.4.3.1.2", "vlanUntagged": "1.3.6.1.2.1.17.7.1.4.3.1.4",
	}
	snapshot := func() rpState {
		st := rpState{port: map[string][2]string{}, tables: map[string]map[string]string{}}
		names := []string{}
		for _, n := range routedPortCols {
			names = append(names, n+"."+is)
		}
		rows := get(append(names, "rlDnsClEnable.0")...)
		for i, n := range routedPortCols {
			st.port[n] = rows[i]
		}
		st.dnsEnable = rows[len(routedPortCols)][0]
		for _, t := range tableNames {
			st.tables[t] = walk(tables[t])
		}
		return st
	}
	short := regexp.MustCompile(`(00)+$`)
	none := func(v string) string { return orStr(v, "(none)") }
	differences := func(x, y rpState) []string {
		var out []string
		for _, n := range routedPortCols {
			if x.port[n] != y.port[n] {
				out = append(out, "port "+n+": "+short.ReplaceAllString(x.port[n][0], "..")+" -> "+short.ReplaceAllString(y.port[n][0], ".."))
			}
		}
		if x.dnsEnable != y.dnsEnable {
			out = append(out, "rlDnsClEnable: "+x.dnsEnable+" -> "+y.dnsEnable)
		}
		for _, t := range tableNames {
			keys := map[string]bool{}
			for i := range x.tables[t] {
				keys[i] = true
			}
			for i := range y.tables[t] {
				keys[i] = true
			}
			var ks []string
			for i := range keys {
				ks = append(ks, i)
			}
			sort.Strings(ks)
			for _, i := range ks {
				av, aok := x.tables[t][i]
				bv, bok := y.tables[t][i]
				if av != bv || aok != bok {
					out = append(out, t+" "+i+": "+none(av)+" -> "+none(bv))
				}
			}
		}
		return out
	}

	// ---- before anything is written
	k.Say("Switch " + k.Host + ", ifIndex " + is + ". Reading the current state.")
	nm := get("ifName."+is, "ifOperStatus."+is)
	portName := nm[0][0]
	if strings.HasPrefix(portName, "hex:") {
		b, _ := hex.DecodeString(portName[4:])
		portName = string(b)
	}
	linkUp := atoi(nm[1][0]) == 1
	k.Say("Port " + portName + ", link " + map[bool]string{true: "up", false: "down"}[linkUp] + ".")
	before := snapshot()
	cat := atoi(before.port["vlanSwitchPortModeCategory"][0])
	mode := atoi(before.port["vlanPortModeState"][0])
	accessVlan := atoi(before.port["vlanAccessPortModeVlanId"][0])
	nativeVlan := atoi(before.port["vlanTrunkPortModeNativeVlanId"][0])
	var vlansOnSwitch []int
	for i := range before.tables["vlanEgress"] {
		if n := atoi(i[strings.LastIndex(i, ".")+1:]); n >= 0 {
			vlansOnSwitch = append(vlansOnSwitch, n)
		}
	}
	sort.Ints(vlansOnSwitch)

	stop := func(why string) int {
		k.Say("STOPPED before any write: " + why)
		return k.Finish("NOT STARTED", false, note)
	}
	if !regexp.MustCompile(`(?i)(^|[^0-9])1/0/4$|gi1/0/4`).MatchString(portName) && os.Getenv("SBS_TEST_ANY_PORT") == "" {
		return stop("ifIndex " + is + ` is "` + portName + `", not gi1/0/4.`)
	}
	if cat != 1 {
		return stop("the port is not a switchport now (category " + itoa(cat) + ").")
	}
	if mode != 11 && mode != 12 {
		return stop("the port is in mode " + itoa(mode) + ", not access or trunk.")
	}
	if v, ok := before.tables["addresses"][k.Host]; ok && atoi(v) == ifx {
		return stop("the switch’s management address is on this port.")
	}
	_, ipUsed := before.tables["addresses"][tIP]
	for i := range before.tables["staticRoutes"] {
		if strings.HasPrefix(i, tRoute+".") {
			ipUsed = true
		}
	}
	if ipUsed {
		return stop("the test addresses " + tIP + " / " + tRoute + " are already in use.")
	}
	otherVlan := -1
	for _, v := range vlansOnSwitch {
		if v != accessVlan {
			otherVlan = v
			break
		}
	}
	if mode == 11 && otherVlan < 0 {
		return stop("there is no second VLAN to move the port to.")
	}
	portBit := func(table map[string]string, vlan int) bool {
		for i, v := range table {
			if atoi(i[strings.LastIndex(i, ".")+1:]) != vlan {
				continue
			}
			h := strings.TrimPrefix(v, "hex:")
			at := (ifx - 1) / 8 * 2
			var byt int64
			if at+2 <= len(h) {
				byt, _ = strconv.ParseInt(h[at:at+2], 16, 0)
			}
			return byt&(0x80>>((ifx-1)%8)) != 0
		}
		return false
	}
	// The port as the editor sees it (what switchportBefore records).
	var editorBefore labkit.M
	var tagged []int
	if mode == 11 {
		editorBefore = labkit.M{"mode": "access", "access": accessVlan, "tagged": []int{}, "addrs": []any{}}
		k.Sayf("Before: access VLAN %d. VLANs on the switch: %s.", accessVlan, joinInts(vlansOnSwitch))
	} else {
		tagged = []int{}
		for _, v := range vlansOnSwitch {
			if portBit(before.tables["vlanEgress"], v) {
				tagged = append(tagged, v)
			}
		}
		editorBefore = labkit.M{"mode": "trunk", "native": nativeVlan, "tagged": tagged, "addrs": []any{}}
		k.Sayf("Before: trunk, native %d, VLANs %s. VLANs on the switch: %s.", nativeVlan, joinInts(tagged), joinInts(vlansOnSwitch))
	}
	with := func(base labkit.M, more labkit.M) labkit.M {
		r := labkit.M{}
		for k, v := range base {
			r[k] = v
		}
		for k, v := range more {
			r[k] = v
		}
		return r
	}

	type portState struct{ cat, mode, access, native int }
	portNow := func() portState {
		r := get("vlanSwitchPortModeCategory."+is, "vlanPortModeState."+is, "vlanAccessPortModeVlanId."+is, "vlanTrunkPortModeNativeVlanId."+is)
		return portState{atoi(r[0][0]), atoi(r[1][0]), atoi(r[2][0]), atoi(r[3][0])}
	}
	asBefore := func(p portState) bool {
		return p.cat == 1 && p.mode == mode && ((mode == 11 && p.access == accessVlan) || (mode != 11 && p.native == nativeVlan))
	}
	addrRow := func(ip string) int {
		if v, ok := walk(tables["addresses"])[ip]; ok {
			return atoi(v)
		}
		return -1
	}
	sayLog := func(r labkit.J) {
		for _, l := range r.G("log").L() {
			k.Say("   " + l.S())
		}
	}
	restoredWord := func(r labkit.J) string { return "ok=" + r.G("ok").S() + " restored=" + r.G("restored").S() }

	k.Section("the routed port", func() error {
		defer force(nil)
		// ---- 1. a switchport change refused part-way, and the undo
		k.Say("1. Switchport change refused on its last step.")
		var change labkit.M
		if mode == 11 {
			change = labkit.M{"ifIndex": ifx, "mode": "access", "access": otherVlan, "wasRouted": false, "before": editorBefore}
		} else {
			keep := []int{}
			for _, v := range tagged {
				if v != nativeVlan {
					keep = append(keep, v)
				}
			}
			if len(keep) > 0 {
				keep = keep[:len(keep)-1]
			}
			change = labkit.M{"ifIndex": ifx, "mode": "trunk", "native": nativeVlan, "tagged": keep, "wasRouted": false, "before": editorBefore}
		}
		force(labkit.M{"prefix": "vlanPortModeState.", "error": "WrongValue"})
		r1 := call("applySwitchportConfig", s, change)
		forcedSay()
		force(nil)
		sayLog(r1)
		k.Check("refused change reports failure and restored", !r1.G("ok").B() && r1.G("restored").IsTrue(), restoredWord(r1))
		p1 := portNow()
		k.Check("port is back as it was", asBefore(p1), labkit.JSON(labkit.M{"cat": p1.cat, "mode": p1.mode, "access": p1.access, "native": p1.native}))

		// ---- 2. routed mode, address, route, DHCP
		k.Say(`2. Routed mode ("no switchport").`)
		r2 := call("applySwitchportConfig", s, labkit.M{"ifIndex": ifx, "mode": "routed", "wasRouted": false, "before": editorBefore})
		sayLog(r2)
		k.Check("no switchport accepted", r2.G("ok").B())
		k.Check("port reads back as routed", portNow().cat == 2)
		time.Sleep(2500 * time.Millisecond) // the address write is refused for about 2 s after the category change

		k.Say("   Static address " + tIP + "/30.")
		vbs := call("ifAddressVarbinds", tIP, tMask, ifx)
		if e := set(w, s, vbs.V); e != "" {
			k.Check("address accepted", false, e)
		} else {
			k.Check("address accepted", true)
		}
		k.Check("address reads back on this port", addrRow(tIP) == ifx)

		k.Say("   Static route " + tRoute + "/24 via " + tNextHop + ".")
		rr := setR(call("staticRouteVarbinds", tRoute, tRouteMask, tNextHop, 1).V)
		routeErr := setErr(rr)
		if routeErr == "HTTP "+rr.G("status").S() {
			routeErr = ""
		}
		routeIdx := strings.Join([]string{tRoute, tRouteMask, "0", tNextHop}, ".")
		if k.Check("static route accepted", rr.G("ok").B() && routeErr == "", routeErr) {
			_, there := walk(tables["staticRoutes"])[routeIdx]
			k.Check("route reads back", there)
			del := call("rowStatusDelete", s, tables["staticRoutes"]+"."+routeIdx)
			k.Check("route deleted", del.G("ok").B() && bodyErr(del) == "", bodyErr(del))
			_, there = walk(tables["staticRoutes"])[routeIdx]
			k.Check("route is gone", !there)
		}

		k.Say("   Returning to switchport, refused at the category step: the undo must bring the address back.")
		force(labkit.M{"oid": "vlanSwitchPortModeCategory." + is, "value": 1, "error": "InconsistentValue"})
		back1 := with(editorBefore, labkit.M{"ifIndex": ifx, "wasRouted": true, "before": labkit.M{"mode": "routed", "addrs": []any{labkit.M{"ip": tIP, "mask": tMask, "owner": 1}}}})
		r3 := call("applySwitchportConfig", s, back1)
		forcedSay()
		force(nil)
		sayLog(r3)
		k.Check("refused return reports failure and restored", !r3.G("ok").B() && r3.G("restored").IsTrue(), restoredWord(r3))
		k.Check("port is still routed", portNow().cat == 2)
		k.Check("address is back on this port", addrRow(tIP) == ifx)

		k.Say("   Removing the address.")
		rm := call("removeIfAddress", s, ifx, labkit.M{"ip": tIP}, false)
		k.Check("address removed", rm.G("ok").B(), rm.G("error").S())
		k.Check("address is gone", addrRow(tIP) == -1)

		if linkUp {
			k.Say("   DHCP client skipped: the port has a link, and a lease could add a route.")
		} else {
			k.Say("   DHCP client on.")
			if e := set(w, s, vb(tables["dhcpClients"]+"."+is, "Integer", 4)); e != "" {
				k.Check("DHCP client accepted", false, e)
			} else {
				k.Check("DHCP client accepted", true)
			}
			_, on := walk(tables["dhcpClients"])[is]
			k.Check("DHCP client reads back", on)
			off := call("removeIfAddress", s, ifx, nil, true)
			k.Check("DHCP client removed", off.G("ok").B(), off.G("error").S())
			_, on = walk(tables["dhcpClients"])[is]
			k.Check("DHCP client is gone", !on)
		}

		// ---- 3. back to a switchport, the editor's own path
		k.Say("3. Back to switchport as it was.")
		r4 := call("applySwitchportConfig", s, with(editorBefore, labkit.M{"ifIndex": ifx, "wasRouted": true, "before": labkit.M{"mode": "routed", "addrs": []any{}}}))
		sayLog(r4)
		k.Check("switchport accepted", r4.G("ok").B())
		p4 := portNow()
		k.Check("port reads back as before", asBefore(p4), labkit.JSON(labkit.M{"cat": p4.cat, "mode": p4.mode, "access": p4.access, "native": p4.native}))

		// ---- 4. DNS
		k.Say("4. Nameserver " + tNS + ".")
		ns := setR(call("nameserverVarbinds", tNS).V)
		if k.Check("nameserver accepted", ns.G("ok").B() && bodyErr(ns) == "", bodyErr(ns)) {
			var rowOid string
			base := tables["nameservers"]
			for i := range walk(base) {
				d := call("dnsV2ServerIndex", i)
				if d.G("addr").S() == tNS {
					rowOid = base + "." + i
				}
			}
			if k.Check("nameserver reads back", rowOid != "") {
				del := call("rowStatusDelete", s, rowOid)
				k.Check("nameserver deleted", del.G("ok").B() && bodyErr(del) == "", bodyErr(del))
			}
		}
		k.Say("   Search domain " + tDomain + ".")
		domainsBefore := len(walk(tables["domains"]))
		dm := setR(call("dnsDomainVarbinds", tDomain).V)
		if k.Check("domain accepted", dm.G("ok").B() && bodyErr(dm) == "", bodyErr(dm)) {
			idx := call("dnsNameIndex", tDomain).S()
			rows := walk(tables["domains"])
			_, there := rows[idx]
			var keys []string
			for key, v := range rows {
				keys = append(keys, key+"="+v)
			}
			sort.Strings(keys)
			if !there && domainsBefore > 0 {
				// .253 answered yes but kept only the domain it had (16 Dec
				// 2026, internal.ciscotempe.com); the page's Add domain reads
				// the row back and says so instead of "added".
				k.Say("   the switch said yes but kept only the domain it had: " + strings.Join(keys, " "))
			} else {
				k.Check("domain reads back", there, "index "+idx+"; the table holds: "+strings.Join(keys, " "))
			}
			del := call("rowStatusDelete", s, tables["domains"]+"."+idx)
			k.Check("domain deleted", del.G("ok").B() && bodyErr(del) == "", bodyErr(del))
		}
		k.Say("   Host mapping " + tHostName + " = " + tHostAddr + ".")
		hm := setR(call("dnsHostVarbinds", tHostName, tHostAddr).V)
		if k.Check("host mapping accepted", hm.G("ok").B() && bodyErr(hm) == "", bodyErr(hm)) {
			idx := call("dnsHostIndex", tHostName).S()
			_, there := walk(tables["hosts"])[idx]
			k.Check("host mapping reads back", there)
			del := call("rowStatusDelete", s, tables["hosts"]+"."+idx)
			k.Check("host mapping deleted", del.G("ok").B() && bodyErr(del) == "", bodyErr(del))
		}
		return nil
	})

	// ---- compare, and put back anything that still differs
	time.Sleep(1500 * time.Millisecond)
	after := snapshot()
	diff := differences(before, after)
	if len(diff) > 0 {
		k.Say("Differences after the test (the app’s own steps left these):")
		for _, d := range diff {
			k.Say("   " + d)
		}
		k.Check("app steps left the switch as it was", false, itoa(len(diff))+" difference(s)")
		// Raw put-back: the port's recorded columns, then any row the test added.
		k.Say("Putting the recorded state back directly.")
		extra := func(t string) []string {
			var out []string
			for i := range after.tables[t] {
				if _, ok := before.tables[t][i]; !ok {
					out = append(out, i)
				}
			}
			sort.Strings(out)
			return out
		}
		for _, t := range []string{"staticRoutes", "nameservers", "nameserverRows", "domains", "hosts"} {
			for _, i := range extra(t) {
				w.Call("rowStatusDelete", s, tables[t]+"."+i)
			}
		}
		for _, i := range extra("dhcpClients") {
			setR(vb(tables["dhcpClients"]+"."+i, "Integer", 6))
		}
		for _, i := range extra("addresses") {
			setR(vb(str("SVI_IP.status")+"."+i, "Integer", 2))
		}
		p := before.port
		if atoi(after.port["vlanSwitchPortModeCategory"][0]) != atoi(p["vlanSwitchPortModeCategory"][0]) {
			setR(vb("vlanSwitchPortModeCategory."+is, "Integer", atoi(p["vlanSwitchPortModeCategory"][0])))
			time.Sleep(2500 * time.Millisecond)
		}
		type step struct {
			col string
			v   labkit.M
		}
		steps := []step{{"vlanTrunkPortModeNativeVlanId", vb("vlanTrunkPortModeNativeVlanId."+is, "Gauge", atoi(p["vlanTrunkPortModeNativeVlanId"][0]))}}
		for _, n := range []string{"vlanTrunkModeList1to1024", "vlanTrunkModeList1025to2048", "vlanTrunkModeList2049to3072", "vlanTrunkModeList3073to4094"} {
			steps = append(steps, step{n, vbHex(n+"."+is, strings.TrimPrefix(p[n][0], "hex:"))})
		}
		steps = append(steps,
			step{"vlanAccessPortModeVlanId", vb("vlanAccessPortModeVlanId."+is, "Gauge", atoi(p["vlanAccessPortModeVlanId"][0]))},
			step{"vlanPortModeState", vb("vlanPortModeState."+is, "Integer", atoi(p["vlanPortModeState"][0]))})
		for _, st := range steps {
			if after.port[st.col] == p[st.col] {
				continue
			}
			r := setR(st.v)
			k.Say("   " + labkit.Str(st.v["oid"]) + ": " + orStr(setErr(r), "ok"))
		}
		time.Sleep(1500 * time.Millisecond)
		after = snapshot()
		diff = differences(before, after)
	} else {
		k.Check("app steps left the switch as it was", true)
	}
	if len(diff) > 0 {
		k.Say("Still different after putting back:")
		for _, d := range diff {
			k.Say("   " + d)
		}
		return k.Finish("NOT RESTORED", false, note)
	}
	return k.Finish("RESTORED OK", true, note)
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = itoa(n)
	}
	return strings.Join(s, ",")
}
