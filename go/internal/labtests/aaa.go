package labtests

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// Sign-in and reporting settings: RADIUS and TACACS+ servers, 802.1X
// (switch-wide and on one port), SNMP communities and the syslog
// collector. Every change is put back, and nothing is saved to startup.
//
// The port (default 4) should have nothing plugged in.
//
//  1. Reads everything it will touch.
//  2. RADIUS: a server at 192.0.2.81 (TEST-NET, never answers) added with
//     its own key, edited, deleted; then added with the global key and
//     deleted. TACACS+ the same at 192.0.2.82.
//  3. 802.1X for the switch: the guest VLAN and its timeout, then the
//     "More 802.1X settings" form (traps and MAC authentication) as one
//     SET, each put back. Port-based sign-in is turned off and on only
//     when no port that asks devices to sign in has a link, so nobody is
//     cut off.
//  4. 802.1X on the port: port control, devices on the port (through
//     force-authorized, as the editor does), the sign-in methods, and the
//     port's guest VLAN, each put back.
//  5. SNMP community: a throwaway read-only community added; it must read
//     and must not write. Changed to read-write; it must then write (the
//     contact, set to what it already is). Deleted; every SNMP table must
//     be as before.
//  6. Syslog: a collector at 192.0.2.83 (TEST-NET) added through the app's
//     own collector code, read back, and removed.
//  7. Compares everything with step 1, puts back anything that still
//     differs, and ends with RESTORED OK or NOT RESTORED.
//
// Writes go through the app's own routes (and its syslog code); the 802.1X
// varbinds are the ones public/src/07-ports.js and 09-aaa.js send. No
// community or key is written to the results file.
func init() {
	register(Test{Name: "aaa", Usage: "[port ifIndex]", Run: runAaa})
}

const (
	aaaRadius  = "1.3.6.1.4.1.9.6.1.101.80.8.1"
	aaaTacacs  = "1.3.6.1.4.1.9.6.1.101.79.40.9.1"
	sysContact = "1.3.6.1.2.1.1.4.0"
	syslogOn   = "1.3.6.1.4.1.9.6.1.101.82.2.1.0"
)

var d1x = map[string]string{
	"sysAuth":    "1.0.8802.1.1.1.1.1.1.0",
	"guestVid":   vendor + ".95.4.0",
	"guestPorts": vendor + ".95.5.0",
	"guestTime":  vendor + ".95.19.0",
	"succ":       vendor + ".95.26.0",
	"fail":       vendor + ".95.27.0",
	"suppSucc":   vendor + ".95.29.0",
	"suppFail":   vendor + ".95.30.0",
	"webQuiet":   vendor + ".95.25.0",
	"eap":        vendor + ".95.35.0",
	"groupSize":  vendor + ".95.36.0",
	"separator":  vendor + ".95.37.0",
	"lowercase":  vendor + ".95.38.0",
}

// The order the JS test listed them in (the put-back order).
var d1xOrder = []string{"sysAuth", "guestVid", "guestPorts", "guestTime", "succ", "fail", "suppSucc", "suppFail", "webQuiet", "eap", "groupSize", "separator", "lowercase"}

var dotPort = []struct{ key, oid string }{
	{"control", "1.0.8802.1.1.1.1.2.1.1.6"}, // dot1xAuthAuthControlledPortControl
	{"hostMode", vendor + ".43.1.1.30"},     // swIfHostMode
	{"method", vendor + ".95.10.1.1"},       // rldot1xAuthenticationPortMethod
}

var snmpTables = []string{"1.3.6.1.6.3.18.1.1.1", "1.3.6.1.6.3.16.1.2.1", "1.3.6.1.6.3.16.1.4.1", "1.3.6.1.6.3.12.1.2.1", "1.3.6.1.6.3.18.1.2.1"}

// asCommunity is one GET or SET with another community: "" when it worked,
// else why not.
func asCommunity(k *labkit.Kit, comm string, set bool, oid string, value any) string {
	t := k.Target
	t.Community, t.TimeoutMs, t.Retries = comm, 2500, 0
	s, err := snmpx.Open(t)
	if err != nil {
		return err.Error()
	}
	defer s.Close()
	var got []snmpx.Varbind
	if set {
		got, err = s.Set([]snmpx.SetVB{{OID: oid, Type: 4, Value: value}})
	} else {
		got, err = s.Get([]string{oid})
	}
	if err != nil {
		return err.Error()
	}
	for _, v := range got {
		if v.IsError() {
			return v.ErrorText()
		}
	}
	return ""
}

func runAaa(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	is := itoa(ifx)
	const radIP, tacIP, logIP = "192.0.2.81", "192.0.2.82", "192.0.2.83"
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
	s := w.Obj(labkit.M{"target": k.TargetJSON(), "host": k.Host})
	setR := func(vbs any) labkit.J { return setResult(w, s, vbs) }
	ipIdx := func(ip string) string { return "1.4." + ip }
	radIdx := func(ip string) string { return ipIdx(ip) + ".1812.1813" }
	radCol := func(c int, ip string) string { return aaaRadius + "." + itoa(c) + "." + radIdx(ip) }
	tacCol := func(c int, ip string) string { return aaaTacacs + "." + itoa(c) + "." + ipIdx(ip) }
	// nums reads objects as numbers, nil where the switch has none.
	nums := func(oids ...string) []any {
		out := make([]any, len(oids))
		v, err := k.Get(oids...)
		if err != nil {
			return out
		}
		for i := range v {
			if i < len(out) && v[i].Missing == "" && v[i].Value != nil {
				out[i] = labkit.Num(v[i].Value)
			}
		}
		return out
	}
	numOr := func(oid string) any {
		if n, ok := k.Num(oid); ok {
			return float64(n)
		}
		return nil
	}
	is1 := func(v any, n float64) bool { f, ok := v.(float64); return ok && f == n }

	var objects []string
	for _, n := range d1xOrder {
		objects = append(objects, d1x[n])
	}
	var portOids []string
	for _, p := range dotPort {
		portOids = append(portOids, p.oid+"."+is)
	}
	objects = append(objects, portOids...)
	objects = append(objects, sysContact, syslogOn)
	tables := []string{aaaRadius + ".13", aaaTacacs + ".12"}
	tables = append(tables, snmpTables...)
	for _, t := range reads.SyslogTables {
		tables = append(tables, t.Entry)
	}
	spec := labkit.Spec{Objects: objects, Tables: tables}

	// ---- 1. read
	k.Say("Switch " + k.Host + ", port ifIndex " + is + ". Reading the current state.")
	before, err := k.Snapshot(spec)
	ifName, ok := k.Text("1.3.6.1.2.1.31.1.1.1.1." + is)
	if !ok || ifName == "" {
		if ifName, ok = k.Text("1.3.6.1.2.1.2.2.1.2." + is); !ok || ifName == "" {
			ifName = "ifIndex " + is
		}
	}
	if !k.Check("read the switch", err == nil && len(before) > 20, itoa(len(before))+" objects") {
		return k.Finish("", true, "")
	}
	for _, ip := range []string{radIP, tacIP} {
		_, r := before[radCol(13, ip)]
		_, t := before[tacCol(12, ip)]
		if r || t {
			k.Say("A test server at " + ip + " is already on the switch. Remove it first.")
			return k.Finish("", true, "")
		}
	}
	gone := func(st any) string {
		if st == nil {
			return ""
		}
		return "it still reads back"
	}

	// ---- 2. RADIUS and TACACS+
	k.Section("RADIUS server", func() error {
		key := "sbs-" + randHex(6)
		row := func() map[string]any {
			r := nums(radCol(7, radIP), radCol(8, radIP), radCol(12, radIP), radCol(13, radIP), radCol(14, radIP), radCol(5, radIP), radCol(15, radIP))
			return map[string]any{"deadtime": r[0], "useGlobal": r[1], "priority": r[2], "status": r[3], "usage": r[4], "timeout": r[5], "forceMsgAuth": r[6]}
		}
		ports := labkit.M{"authPort": 1812, "acctPort": 1813}
		with := func(m labkit.M) labkit.M {
			for k, v := range ports {
				m[k] = v
			}
			m["address"] = radIP
			return m
		}
		r := k.Post("/api/aaa/radius", with(labkit.M{"edit": false, "priority": 9, "timeout": 3, "useGlobalKey": false, "key": key, "confirm": true, "usage": "802.1X"}))
		x := row()
		k.Check("add RADIUS server "+radIP+" with its own key", r.HTTPOK && r.J("ok").B() && is1(x["status"], 1) && is1(x["priority"], 9) && is1(x["usage"], 2) && is1(x["useGlobal"], 2) && is1(x["timeout"], 3),
			orStr(r.Error(), labkit.JSON(x)))
		r = k.Post("/api/aaa/radius", with(labkit.M{"edit": true, "priority": 8, "timeout": 4, "useGlobalKey": false, "confirm": true, "usage": "all"}))
		x = row()
		k.Check("edit it: priority 8, timeout 4, used for all", r.HTTPOK && r.J("ok").B() && is1(x["status"], 1) && is1(x["priority"], 8) && is1(x["timeout"], 4) && is1(x["usage"], 3), orStr(r.Error(), labkit.JSON(x)))
		r = k.Post("/api/aaa/radius", with(labkit.M{"edit": true, "useGlobalKey": false, "confirm": true, "forceMsgAuth": true}))
		x = row()
		k.Check("edit it: force message authenticator on", r.HTTPOK && r.J("ok").B() && is1(x["forceMsgAuth"], 1), orStr(r.Error(), labkit.JSON(x)))
		r = k.Post("/api/aaa/radius", with(labkit.M{"edit": true, "useGlobalKey": false, "confirm": true, "forceMsgAuth": false}))
		x = row()
		k.Check("edit it: force message authenticator off", r.HTTPOK && r.J("ok").B() && is1(x["forceMsgAuth"], 2), orStr(r.Error(), labkit.JSON(x)))
		r = k.Post("/api/aaa/radius/delete", with(labkit.M{}))
		x = row()
		k.Check("delete it", r.HTTPOK && r.J("ok").B() && x["status"] == nil, orStr(r.Error(), gone(x["status"])))
		r = k.Post("/api/aaa/radius", with(labkit.M{"edit": false, "priority": 9, "useGlobalKey": true, "usage": "login"}))
		x = row()
		k.Check("add it with the global key", r.HTTPOK && r.J("ok").B() && is1(x["status"], 1) && is1(x["useGlobal"], 1) && is1(x["usage"], 1), orStr(r.Error(), labkit.JSON(x)))
		r = k.Post("/api/aaa/radius/delete", with(labkit.M{}))
		x = row()
		k.Check("delete it again", r.HTTPOK && r.J("ok").B() && x["status"] == nil, orStr(r.Error(), gone(x["status"])))
		return nil
	})

	k.Section("TACACS+ server", func() error {
		key := "sbs-" + randHex(6)
		row := func() map[string]any {
			r := nums(tacCol(3, tacIP), tacCol(6, tacIP), tacCol(7, tacIP), tacCol(11, tacIP), tacCol(12, tacIP), tacCol(4, tacIP))
			return map[string]any{"port": r[0], "timeout": r[1], "useGlobal": r[2], "priority": r[3], "status": r[4], "connType": r[5]}
		}
		r := k.Post("/api/aaa/tacacs", labkit.M{"address": tacIP, "edit": false, "priority": 7, "timeout": 5, "useGlobalKey": false, "key": key, "confirm": true, "port": 49})
		x := row()
		k.Check("add TACACS+ server "+tacIP+" with its own key", r.HTTPOK && r.J("ok").B() && is1(x["status"], 1) && is1(x["priority"], 7) && is1(x["timeout"], 5) && is1(x["port"], 49) && is1(x["useGlobal"], 2), orStr(r.Error(), labkit.JSON(x)))
		r = k.Post("/api/aaa/tacacs", labkit.M{"address": tacIP, "edit": true, "priority": 6, "timeout": 6, "useGlobalKey": false, "confirm": true, "port": 4949})
		x = row()
		k.Check("edit it: priority 6, timeout 6, port 4949", r.HTTPOK && r.J("ok").B() && is1(x["status"], 1) && is1(x["priority"], 6) && is1(x["timeout"], 6) && is1(x["port"], 4949), orStr(r.Error(), labkit.JSON(x)))
		for _, single := range []bool{true, false} {
			r = k.Post("/api/aaa/tacacs", labkit.M{"address": tacIP, "edit": true, "useGlobalKey": false, "confirm": true, "port": 4949, "singleConnection": single})
			x = row()
			want := map[bool]float64{true: 0, false: 1}[single]
			k.Check("edit it: single connection "+onOff(single), r.HTTPOK && r.J("ok").B() && is1(x["connType"], want), orStr(r.Error(), labkit.JSON(x)))
		}
		r = k.Post("/api/aaa/tacacs/delete", labkit.M{"address": tacIP})
		x = row()
		k.Check("delete it", r.HTTPOK && r.J("ok").B() && x["status"] == nil, orStr(r.Error(), gone(x["status"])))
		r = k.Post("/api/aaa/tacacs", labkit.M{"address": tacIP, "edit": false, "priority": 7, "useGlobalKey": true, "port": 49})
		x = row()
		k.Check("add it with the global key", r.HTTPOK && r.J("ok").B() && is1(x["status"], 1) && is1(x["useGlobal"], 1), orStr(r.Error(), labkit.JSON(x)))
		r = k.Post("/api/aaa/tacacs/delete", labkit.M{"address": tacIP})
		x = row()
		k.Check("delete it again", r.HTTPOK && r.J("ok").B() && x["status"] == nil, orStr(r.Error(), gone(x["status"])))
		return nil
	})

	// ---- 3. 802.1X for the switch
	roundTrip := func(label, oid, typ string, to float64) {
		was := numOr(oid)
		if was == nil {
			k.Say("SKIP " + label + ": not reported")
			return
		}
		if was.(float64) == to {
			k.Say("SKIP " + label + ": already " + labkit.Str(to))
			return
		}
		r := setR(vb(oid, typ, to))
		now := numOr(oid)
		k.Check(label+" "+labkit.Str(was)+" -> "+labkit.Str(to), setOk(r) && is1(now, to), orStr(setErr(r), "reads "+labkit.Str(now)))
		b := setR(vb(oid, typ, was))
		now2 := numOr(oid)
		k.Check(label+" back to "+labkit.Str(was), setOk(b) && is1(now2, was.(float64)), orStr(setErr(b), "reads "+labkit.Str(now2)))
	}

	k.Section("802.1X for the switch", func() error {
		// The guest VLAN: another VLAN that exists (Gauge, as the card sends it).
		rows, _ := k.Walk("1.3.6.1.2.1.17.7.1.4.3.1.1")
		var vlans []int
		for _, r := range rows {
			if n, err := strconv.Atoi(r.OID[strings.LastIndex(r.OID, ".")+1:]); err == nil && n > 1 {
				vlans = append(vlans, n)
			}
		}
		voiceVid := numOr(voiceB + ".8.0")
		g0 := numOr(d1x["guestVid"])
		if is1(g0, 0) {
			for _, v := range vlans {
				if !is1(voiceVid, float64(v)) {
					roundTrip("guest VLAN", d1x["guestVid"], "Gauge", float64(v))
					break
				}
			}
		} else if g0 != nil {
			roundTrip("guest VLAN", d1x["guestVid"], "Gauge", 0)
		}
		t := 30.0
		if is1(numOr(d1x["guestTime"]), 30) {
			t = 60
		}
		roundTrip("guest VLAN timeout", d1x["guestTime"], "Integer", t)

		// "More 802.1X settings": everything the form changed, in one SET.
		formKeys := []string{"succ", "fail", "suppSucc", "suppFail", "webQuiet", "eap", "groupSize", "separator", "lowercase"}
		cur := map[string]any{}
		for _, n := range formKeys {
			cur[n] = numOr(d1x[n])
		}
		flip := func(n string) float64 {
			if is1(cur[n], 1) {
				return 2
			}
			return 1
		}
		pick := func(n string, eq, a, b float64) float64 {
			if is1(cur[n], eq) {
				return a
			}
			return b
		}
		to := map[string]float64{
			"succ": pick("succ", 7, 1, 7), "fail": pick("fail", 3, 1, 3), "suppSucc": flip("suppSucc"), "suppFail": flip("suppFail"),
			"webQuiet": flip("webQuiet"), "eap": flip("eap"), "groupSize": pick("groupSize", 2, 4, 2),
			"separator": pick("separator", 1, 3, 1), "lowercase": flip("lowercase"),
		}
		var keys []string
		for _, n := range formKeys {
			if cur[n] != nil {
				keys = append(keys, n)
			}
		}
		send := func(val func(string) any) labkit.J {
			var vbs []labkit.M
			for _, n := range keys {
				vbs = append(vbs, vb(d1x[n], "Integer", val(n)))
			}
			return setR(vbs)
		}
		r := send(func(n string) any { return to[n] })
		var wrong []string
		for _, n := range keys {
			if now := numOr(d1x[n]); !is1(now, to[n]) {
				wrong = append(wrong, fmt.Sprintf("%s reads %s, sent %s", n, labkit.Str(now), labkit.Str(to[n])))
			}
		}
		k.Check("the More 802.1X settings form ("+itoa(len(keys))+" settings, one SET)", setOk(r) && len(wrong) == 0, orStr(setErr(r), strings.Join(wrong, "; ")))
		b := send(func(n string) any { return cur[n] })
		wrong = nil
		for _, n := range keys {
			if now := numOr(d1x[n]); !is1(now, cur[n].(float64)) {
				wrong = append(wrong, n+" reads "+labkit.Str(now))
			}
		}
		k.Check("the More 802.1X settings back", setOk(b) && len(wrong) == 0, orStr(setErr(b), strings.Join(wrong, "; ")))

		// On and off for the whole switch, only when nobody can be cut off.
		ctl, _ := k.Walk(dotPort[0].oid)
		var live []string
		for _, x := range ctl {
			if labkit.Num(x.Value) != 2 {
				continue
			}
			p := x.OID[strings.LastIndex(x.OID, ".")+1:]
			if is1(numOr("1.3.6.1.2.1.2.2.1.8."+p), 1) {
				live = append(live, p)
			}
		}
		if len(live) > 0 {
			k.Say("SKIP turning 802.1X off and on: ports " + strings.Join(live, ", ") + " ask devices to sign in and have a link")
		} else {
			roundTrip("port-based sign-in", d1x["sysAuth"], "Integer", pick2(is1(numOr(d1x["sysAuth"]), 1), 2, 1))
		}
		return nil
	})

	// ---- 4. 802.1X on the port
	k.Section("802.1X on "+ifName, func() error {
		ctlOid, hmOid, mOid := portOids[0], portOids[1], portOids[2]
		c0, h0, m0 := numOr(ctlOid), numOr(hmOid), numOr(mOid)
		k.Say("  port control " + labkit.Str(c0) + ", devices " + labkit.Str(h0) + ", methods " + labkit.Str(m0))
		if c0 == nil {
			k.Say("SKIP: the port reports no 802.1X")
			return nil
		}
		roundTrip("port control", ctlOid, "Integer", pick2(is1(c0, 2), 3, 2))
		// Devices on the port: the editor goes through force-authorized (3).
		editorHostMode := func(hm float64) labkit.J {
			c := numOr(ctlOid)
			var out []labkit.J
			if !is1(c, 3) {
				out = append(out, setR(vb(ctlOid, "Integer", 3)))
			}
			out = append(out, setR(vb(hmOid, "Integer", hm)))
			if !is1(c, 3) {
				out = append(out, setR(vb(ctlOid, "Integer", c)))
			}
			for _, x := range out {
				if !setOk(x) {
					return x
				}
			}
			return out[len(out)-1]
		}
		if h0 != nil {
			hTo := pick2(is1(h0, 3), 2, 3)
			r := editorHostMode(hTo)
			h, c := numOr(hmOid), numOr(ctlOid)
			k.Check("devices on the port "+labkit.Str(h0)+" -> "+labkit.Str(hTo), setOk(r) && is1(h, hTo) && is1(c, c0.(float64)), orStr(setErr(r), "reads "+labkit.Str(h)+", control "+labkit.Str(c)))
			r = editorHostMode(h0.(float64))
			h, c = numOr(hmOid), numOr(ctlOid)
			k.Check("devices on the port back to "+labkit.Str(h0), setOk(r) && is1(h, h0.(float64)) && is1(c, c0.(float64)), orStr(setErr(r), "reads "+labkit.Str(h)+", control "+labkit.Str(c)))
		}
		if m0 != nil {
			roundTrip("sign-in methods", mOid, "Integer", pick2(is1(m0, 2), 1, 2))
		}

		// The port's guest VLAN: its bit in the switch-wide bitmap.
		g0 := k.Hex(d1x["guestPorts"])
		if g0 == "" {
			k.Say("SKIP the port's guest VLAN: not reported")
			return nil
		}
		was := labkit.BitOf(g0, ifx)
		want, err := w.Call("setPortBit", g0, ifx, !was)
		if err != nil {
			return err
		}
		r := setR(vbHex(d1x["guestPorts"], labkit.Str(want)))
		g1 := k.Hex(d1x["guestPorts"])
		k.Check("guest VLAN on "+ifName+" "+onOff(!was), setOk(r) && labkit.BitOf(g1, ifx) == !was && g1 == labkit.Str(want), orStr(setErr(r), "reads "+strconv.FormatBool(labkit.BitOf(g1, ifx))))
		b := setR(vbHex(d1x["guestPorts"], g0))
		g2 := k.Hex(d1x["guestPorts"])
		k.Check("guest VLAN on "+ifName+" back", setOk(b) && g2 == g0, orStr(setErr(b), map[bool]string{true: "", false: "bitmap differs"}[g2 == g0]))
		return nil
	})

	// ---- 5. SNMP community
	k.Section("SNMP community", func() error {
		name := "sbstest" + randHex(3)
		tables0, err := k.Snapshot(labkit.Spec{Tables: snmpTables})
		if err != nil {
			return err
		}
		find := func() (labkit.J, bool) {
			return k.Post("/api/snmp-config/communities", nil).J("communities").Find(func(c labkit.J) bool { return c.G("community").S() == name })
		}
		cv, err := k.Get(sysContact)
		if err != nil || len(cv) == 0 {
			return fmt.Errorf("the contact could not be read")
		}
		contact := cv[0].Value
		title := regexp.MustCompile(` \(.*$`)
		logSteps := func(r labkit.Reply) {
			for _, l := range r.J("applied", "log").L() {
				k.Say("  " + title.ReplaceAllString(l.G("title").S(), "") + ": " + l.G("detail").S())
			}
		}

		add := k.Post("/api/snmp-config/community-add-apply", labkit.M{"cfg": labkit.M{"community": name, "access": "read-only"}})
		logSteps(add)
		row, listed := find()
		k.Check("add a read-only community", add.HTTPOK && add.J("applied", "ok").B() && listed && row.G("access").S() == "read-only",
			orStr(add.Error(), map[bool]string{true: "listed as " + row.G("access").S(), false: "not listed"}[listed]))
		if !listed && !add.J("applied", "ok").B() {
			return nil
		}
		time.Sleep(time.Second)
		g := asCommunity(k, name, false, "1.3.6.1.2.1.1.5.0", nil)
		k.Check("it can read", g == "", g)
		st := asCommunity(k, name, true, sysContact, contact)
		k.Check("it cannot write", st != "", map[bool]string{true: "refused: " + st, false: "a SET was accepted"}[st != ""])

		mod := k.Post("/api/snmp-config/community-modify-apply", labkit.M{"cfg": labkit.M{"community": name, "access": "read-write"}})
		logSteps(mod)
		row, listed = find()
		modTook := mod.J("applied", "log").IsArr() && mod.J("applied", "log").Every(func(l labkit.J) bool { return strings.Contains(l.G("detail").S(), "accepted") })
		d := map[bool]string{true: "listed as " + row.G("access").S(), false: "not listed"}[listed]
		if !modTook {
			d += ", the switch skipped the access row"
		}
		k.Check("change it to read-write", mod.HTTPOK && modTook && listed && row.G("access").S() == "read-write", orStr(mod.Error(), d))
		time.Sleep(time.Second)
		st = asCommunity(k, name, true, sysContact, contact)
		k.Check("it can now write", st == "", st)

		row, listed = find()
		del := labkit.Reply{M: labkit.M{"error": "not listed"}}
		if listed {
			del = k.Post("/api/snmp-config/community-delete-apply", labkit.M{"key": row.G("key").V})
		}
		logSteps(del)
		_, listed = find()
		k.Check("delete it", del.HTTPOK && del.J("applied", "ok").B() && !listed, orStr(del.Error(), map[bool]string{true: "still listed", false: ""}[listed]))
		g = asCommunity(k, name, false, "1.3.6.1.2.1.1.5.0", nil)
		k.Check("it can no longer read", g != "", map[bool]string{true: "", false: "it still reads"}[g != ""])
		tables1, err := k.Snapshot(labkit.Spec{Tables: snmpTables})
		if err != nil {
			return err
		}
		diff := labkit.Differences(tables0, tables1)
		for _, x := range diff {
			k.Say("  left behind: " + x)
		}
		k.Check("the SNMP tables are as before", len(diff) == 0, itoa(len(diff))+" row(s) differ")
		return nil
	})

	// ---- 6. syslog collector
	k.Section("Syslog collector", func() error {
		r, done, err := k.Reader()
		if err != nil {
			return err
		}
		defer done()
		info0 := labkit.J{V: map[string]any(r.ReadSyslogCollectors(""))}
		var seen []string
		for _, t := range info0.G("tablesSeen").L() {
			seen = append(seen, t.S())
		}
		logging := "not reported"
		if g := info0.G("globalEnabled"); !g.Nil() {
			logging = onOff(g.B())
		}
		k.Say("  " + itoa(info0.G("collectors").Len()) + " collector(s): " + orStr(strings.Join(seen, ", "), "none") + "; logging " + logging)
		atLog := func(c labkit.J) bool { return c.G("address").S() == logIP }
		if info0.G("collectors").Some(atLog) {
			k.Say("SKIP: " + logIP + " is already a collector")
			return nil
		}
		added, aerr := r.AddSyslogCollector(k.Host, logIP, 5514, 4)
		info1 := labkit.J{V: map[string]any(r.ReadSyslogCollectors(""))}
		row, found := info1.G("collectors").Find(atLog)
		label := "add collector " + logIP + ":5514"
		if added != nil {
			label += " (" + reads.String(added["table"]) + ", " + reads.String(added["method"]) + ")"
		}
		detail := map[bool]string{true: row.String(), false: "it does not read back"}[found]
		if aerr != nil {
			detail = aerr.Error()
		}
		k.Check(label, added != nil && found && (row.G("udpPort").Nil() || row.G("udpPort").Eq(5514)), detail)
		if found && !row.G("severity").Nil() {
			k.Check("its level is warning", row.G("severity").Eq(4), "reads "+row.G("severity").S())
		}
		index, table := row.G("index").S(), row.G("table").S()
		if !found && added != nil {
			index, table = reads.String(added["index"]), reads.String(added["table"])
		}
		if index != "" {
			entry := ""
			rowStatus := 0
			for _, t := range reads.SyslogTables {
				if t.Name == table {
					entry, rowStatus = t.Entry, t.Cols["rowStatus"]
				}
			}
			rerr := r.SetVarbinds(reads.I(entry+"."+itoa(rowStatus)+"."+index, 6))
			info2 := labkit.J{V: map[string]any(r.ReadSyslogCollectors(""))}
			left := info2.G("collectors").Some(atLog)
			d := map[bool]string{true: "it still reads back", false: ""}[left]
			if rerr != nil {
				d = rerr.Error()
			}
			k.Check("remove it", rerr == nil && !left, d)
		}
		if added != nil && reads.Truthy(added["enabledNow"]) {
			refused := k.PutBack(before, syslogOn)
			k.Check("logging switched back off, as it was", len(refused) == 0, strings.Join(refused, "; "))
		}
		return nil
	})

	// ---- 7. compare and put back
	closing := "NOT RESTORED"
	k.Section("Everything as it was", func() error {
		after, err := k.Snapshot(spec)
		if err != nil {
			return err
		}
		diff := labkit.Differences(before, after)
		if len(diff) > 0 {
			k.Say("Differences, putting them back:")
			for _, d := range diff {
				k.Say("  " + d)
			}
			var order []string
			for _, o := range append(append([]string{}, objects[:len(d1xOrder)]...), portOids...) {
				for _, d := range diff {
					if strings.HasPrefix(d, o+":") {
						order = append(order, o)
						break
					}
				}
			}
			for _, x := range k.PutBack(before, order...) {
				k.Say("  refused: " + x)
			}
			// Rows the test made and could not remove.
			for _, x := range [][2]string{{aaaRadius + ".13", radIdx(radIP)}, {aaaTacacs + ".12", ipIdx(tacIP)}} {
				if _, ok := after[x[0]+"."+x[1]]; ok {
					setR(vb(x[0]+"."+x[1], "Integer", 6))
				}
			}
			time.Sleep(time.Second)
			if after, err = k.Snapshot(spec); err != nil {
				return err
			}
			diff = labkit.Differences(before, after)
		}
		sort.Strings(diff)
		for _, d := range diff {
			k.Say("  still differs: " + d)
		}
		if len(diff) == 0 {
			closing = "RESTORED OK"
		}
		k.Check(closing, len(diff) == 0, itoa(len(diff))+" difference(s)")
		return nil
	})
	return k.Finish("", true, "")
}

// pick2 is a when cond, else b.
func pick2(cond bool, a, b float64) float64 {
	if cond {
		return a
	}
	return b
}
