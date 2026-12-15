package labtests

import (
	"strconv"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The second batch of settings the field-by-field GUI check found missing,
// each changed through the app's own route, read back and put back. Nothing
// is saved to startup.
//
//  1. CDP Properties: hold time, transmission rate, device ID format, version,
//     voice VLAN advertisement, mandatory TLV validation and the duplex
//     mismatch syslog switch.
//  2. LLDP Statistics Table: read only.
//  3. System Time: Daylight Savings Type "By dates", which form of the date
//     the switch takes (4- or 2-digit year).
//  4. sFlow Statistics: Clear (a counter reset, not a setting).
//  5. ARP: Entry Age Out, and Clear ARP Table Entries (dynamic only; the
//     switch learns them again within a second).
//  6. MLD Snooping: MRouter Ports Auto Learn on VLAN 1, off and back.
//  7. DHCP Snooping/Relay Properties: Option 82 Pass Through, on and back.
//  8. Log Settings: syslog aggregator and its time, the flash threshold,
//     the originator identifier and the timestamp settings.
//  9. Remote Log Servers: add a server by address (192.0.2.55, a test
//     address nothing answers on) and one by name, read them, delete them.
//  10. SSL and SSH servers: HTTPS and SSH session logging, SSH password
//     sign-in, and the active HTTPS certificate, each changed and put back.
//  11. Quiet period access profile: the lockout on (50 failures in 10 s)
//     with the profile console-only, then a name with no rules (reported
//     only); the lockout put back through the route, the rest by snapshot.
func init() {
	register(Test{Name: "discovery-gaps", Usage: "[--lockout]", SNMP: &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runDiscoveryGaps})
}

const (
	cdpGlobal = "1.3.6.1.4.1.9.9.23.1.3"
	cdpVendor = vendor + ".137"
	dstBase   = vendor + ".92.1"
)

func runDiscoveryGaps(k *labkit.Kit, a Args) int {
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	unsaved := func() string {
		if v, ok := k.Num(vendor + ".1.13.0"); ok {
			return map[int64]string{1: "saved", 2: "unsaved changes"}[v]
		}
		return "not read"
	}
	k.Say("  running config before: " + unsaved())
	if d, ok := k.Text("1.3.6.1.2.1.1.1.0"); ok {
		k.Say("  " + d)
	}
	spec := labkit.Spec{Objects: []string{
		cdpGlobal + ".2.0", cdpGlobal + ".3.0", cdpGlobal + ".7.0",
		cdpVendor + ".1.0", cdpVendor + ".2.0", cdpVendor + ".9.0", cdpVendor + ".13.0",
		cdpVendor + ".14.0", cdpVendor + ".15.0", cdpVendor + ".17.0", cdpVendor + ".18.0",
		dstBase + ".8.0", dstBase + ".9.0", dstBase + ".10.0", dstBase + ".11.0", dstBase + ".12.0",
		vendor + ".26.4.2.0", vendor + ".55.5.5.1.4.2.1", vendor + ".55.5.5.1.4.1.1", vendor + ".112.1.9.0",
		vendor + ".82.2.14.0", vendor + ".82.2.15.0", vendor + ".82.2.29.0", vendor + ".82.2.18.0", vendor + ".82.2.19.0",
		vendor + ".82.2.32.0", vendor + ".82.2.33.0", vendor + ".82.2.34.0",
		vendor + ".66.26.0", vendor + ".66.33.0", vendor + ".78.2.108.0", vendor + ".78.2.109.0",
		vendor + ".79.81.0", vendor + ".79.85.1.2.1", vendor + ".79.85.1.3.1", vendor + ".79.85.1.4.1", vendor + ".79.85.1.7.1",
	}}
	before, err := k.Snapshot(spec)
	if !k.Check("recorded the settings first", err == nil, errText(err)) {
		return k.Finish("", false, "")
	}

	// ---- 1. CDP Properties
	cdpNow := func() labkit.J { return k.Post("/api/ports/status", nil).J("cdp") }
	c0 := cdpNow()
	k.Say("  CDP: " + c0.String())
	try := func(label string, body labkit.M, key string) {
		r := k.Post("/api/ports/cdp", body)
		x := cdpNow()
		detail := r.Error()
		if detail == "" {
			detail = x.G(key).S()
		}
		k.Check(label, r.HTTPOK && x.G(key).Eq(body[key]), detail)
	}
	if k.Check("the switch reports the CDP properties", !c0.G("holdTime").Nil(), c0.String()) {
		ht, tx := c0.G("holdTime").I(), c0.G("txRate").I()
		try("CDP hold time "+itoa(ht+10), labkit.M{"holdTime": ht + 10}, "holdTime")
		try("CDP transmission rate "+itoa(tx+5), labkit.M{"txRate": tx + 5}, "txRate")
		idf := map[string]string{"mac": "serialNumber", "serialNumber": "hostName", "hostName": "mac"}[c0.G("deviceIdFormat").S()]
		if idf != "" {
			try("CDP device ID format "+idf, labkit.M{"deviceIdFormat": idf}, "deviceIdFormat")
		}
		ver := map[string]string{"v1": "v2", "v2": "v1"}[c0.G("version").S()]
		if ver != "" {
			try("CDP version "+ver, labkit.M{"version": ver}, "version")
		}
		for _, key := range []string{"voiceAdvert", "validateTlvs", "logDuplex"} {
			was := c0.G(key).B()
			try("CDP "+key+" "+onOff(!was), labkit.M{key: !was}, key)
		}
		fr := map[string]string{"bridging": "flooding", "flooding": "bridging", "filtering": "bridging"}[c0.G("frames").S()]
		if fr != "" {
			try("CDP frames handling "+fr, labkit.M{"frames": fr}, "frames")
		}
		back := labkit.M{}
		for _, key := range []string{"holdTime", "txRate", "deviceIdFormat", "version", "voiceAdvert", "validateTlvs", "logDuplex", "frames"} {
			if v := c0.G(key).V; v != nil {
				back[key] = v
			}
		}
		r := k.Post("/api/ports/cdp", back)
		// The switch settles a few seconds after the write (15 Dec 2026).
		got := settled(10*time.Second, func() string { return cdpNow().String() }, c0.String())
		k.Check("CDP properties put back through the app", r.HTTPOK && got == c0.String(), r.Error()+" "+got)
	}

	// ---- 2. LLDP Statistics Table
	ls := k.Post("/api/lldp/statistics", nil)
	if k.Check("read the LLDP statistics table", ls.HTTPOK && ls.J("ports").IsArr(), ls.Error()) {
		p, _ := ls.J("ports").Find(func(x labkit.J) bool { return x.G("ifIndex").I() == 4 })
		k.Say("  LLDP statistics, port 4: " + p.String())
		k.Check("every port has transmit and receive totals", !p.G("txTotal").Nil() && !p.G("rxTotal").Nil(), p.String())
	}

	// ---- 3. Daylight saving by dates
	sysNow := func() labkit.J { return k.Post("/api/system/status", nil).J("time", "dst") }
	d0 := sysNow()
	k.Say("  summer time: " + d0.String())
	dates := labkit.M{"start": "2027-03-28 02:00", "end": "2027-10-31 03:00"}
	r := k.Post("/api/system/summer-time", labkit.M{"on": true, "dates": dates, "offsetMin": 60, "code": "TST"})
	x := sysNow()
	k.Say("  form the switch took: " + r.J("via").S() + "  refused: " + r.J("refused").String())
	k.Check("summer time by dates 2027-03-28 02:00 to 2027-10-31 03:00", r.HTTPOK && x.G("dates", "start").S() == "2027-03-28 02:00" && x.G("dates", "end").S() == "2027-10-31 03:00",
		r.Error()+" "+x.String())
	// Put summer time back. Off goes through the app (the switch refuses
	// the date objects over this management channel once the mode is off,
	// 15 Dec 2026); otherwise the five objects in one PDU, so the mode and
	// its dates never disagree on the way.
	if d0.G("mode").S() == "none" {
		r = k.Post("/api/system/summer-time", labkit.M{"on": false})
		if !r.HTTPOK {
			k.Say("  summer time off through the app refused: " + r.Error())
		}
	} else {
		var vbs []snmpx.SetVB
		for _, col := range []string{".8.0", ".9.0", ".10.0", ".11.0", ".12.0"} {
			if v, ok := before[dstBase+col]; ok {
				vbs = append(vbs, snmpx.SetVB{OID: dstBase + col, Type: v.Type, Value: v.Value})
			}
		}
		if err := k.Set(vbs...); err != nil {
			k.Say("  summer time put back in one PDU refused: " + err.Error())
		}
	}
	// The code clears a few seconds after the mode (15 Dec 2026).
	dNow := settled(10*time.Second, func() string { return sysNow().String() }, d0.String())
	k.Check("summer time reads as before", dNow == d0.String(), dNow)

	// ---- 4. sFlow Statistics: Clear
	r = k.Post("/api/clear/counters", labkit.M{"what": "sflow"})
	k.Check("clear the sFlow statistics", r.HTTPOK, r.Error())

	// ---- 5. ARP
	ip := func() labkit.Reply { return k.Post("/api/ip-routing/status", nil) }
	age := ip().J("arpAgeSec")
	if k.Check("the switch reports the ARP entry age out", !age.Nil(), ip().Error()) {
		was := age.I()
		r = k.Post("/api/arp/age", labkit.M{"ageSec": was + 60})
		k.Check("ARP entry age out "+itoa(was+60)+" s", r.HTTPOK && ip().J("arpAgeSec").Eq(was+60), r.Error())
		r = k.Post("/api/arp/age", labkit.M{"ageSec": was})
		k.Check("ARP entry age out back to "+itoa(was)+" s", r.HTTPOK && ip().J("arpAgeSec").Eq(was), r.Error())
	}
	r = k.Post("/api/arp/clear", labkit.M{"what": "dynamic"})
	k.Check("clear the dynamic ARP entries", r.HTTPOK, r.Error())
	r = k.Post("/api/system/status", nil)
	k.Check("the app still reaches the switch after the ARP clear", r.HTTPOK, r.Error())

	// ---- 6. MLD snooping: router port learning on VLAN 1
	learnNow := func() labkit.J {
		x, _ := k.Post("/api/security/status", nil).J("mld", "vlans").Find(func(y labkit.J) bool { return y.G("vlan").I() == 1 })
		return x.G("routerLearn")
	}
	if l0 := learnNow(); k.Check("VLAN 1 reports MLD router port learning", !l0.Nil(), "") {
		was := l0.B()
		r = k.Post("/api/security/snoop-vlan", labkit.M{"family": "ipv6", "vlan": 1, "routerLearn": !was})
		k.Check("MLD router port learning "+onOff(!was), r.HTTPOK && learnNow().Eq(!was), r.Error())
		r = k.Post("/api/security/snoop-vlan", labkit.M{"family": "ipv6", "vlan": 1, "routerLearn": was})
		k.Check("MLD router port learning back "+onOff(was), r.HTTPOK && learnNow().Eq(was), r.Error())
	}

	// ---- 7. Option 82 pass through
	ptNow := func() labkit.J { return k.Post("/api/security/status", nil).J("dhcp", "passThrough") }
	if p0 := ptNow(); k.Check("the switch reports option 82 pass through", !p0.Nil(), "") {
		was := p0.B()
		r = k.Post("/api/security/dhcp", labkit.M{"passThrough": !was})
		k.Check("option 82 pass through "+onOff(!was), r.HTTPOK && ptNow().Eq(!was), r.Error())
		r = k.Post("/api/security/dhcp", labkit.M{"passThrough": was})
		k.Check("option 82 pass through back "+onOff(was), r.HTTPOK && ptNow().Eq(was), r.Error())
	}

	// ---- 8. Log Settings
	lsNow := func() labkit.J { return k.Post("/api/logs/status", nil).J("settings") }
	if l0 := lsNow(); k.Check("the switch reports the log settings", !l0.G("aggregator").Nil(), l0.String()) {
		k.Say("  log settings: " + l0.String())
		one := func(label string, body labkit.M, key string, want any) {
			r := k.Post("/api/logs/settings", body)
			k.Check(label, r.HTTPOK && lsNow().G(key).Eq(want), r.Error()+" "+lsNow().G(key).S())
		}
		one("syslog aggregator "+onOff(!l0.G("aggregator").B()), labkit.M{"aggregator": !l0.G("aggregator").B()}, "aggregator", !l0.G("aggregator").B())
		one("max. aggregation time 120 s", labkit.M{"aggregationSec": 120}, "aggregationSec", 120)
		one("flash memory logging threshold 80 %", labkit.M{"flashThreshold": 80}, "flashThreshold", 80)
		one("originator identifier hostname", labkit.M{"origin": "hostname"}, "origin", "hostname")
		one("originator identifier user defined", labkit.M{"origin": "text", "originText": "sbs-lab-test"}, "originText", "sbs-lab-test")
		one("log timestamp UTC", labkit.M{"timestamp": "utc"}, "timestamp", "utc")
		one("include milliseconds on", labkit.M{"milliseconds": true}, "milliseconds", true)
		one("show timezone on", labkit.M{"showZone": true}, "showZone", true)
		back := labkit.M{}
		for _, key := range []string{"aggregator", "aggregationSec", "flashThreshold", "originText", "origin", "timestamp", "milliseconds", "showZone"} {
			v := l0.G(key).V
			if v == nil && key == "originText" {
				v = ""
			}
			if v != nil {
				back[key] = v
			}
		}
		r = k.Post("/api/logs/settings", back)
		k.Check("log settings put back through the app", r.HTTPOK && lsNow().String() == l0.String(), r.Error()+" "+lsNow().String())
	}

	// ---- 9. Remote Log Servers
	servers := func() labkit.J { return k.Post("/api/logs/status", nil).J("servers") }
	k.Say("  remote log servers before: " + servers().String())
	for _, srv := range []labkit.M{
		{"server": "192.0.2.55", "port": 5140, "facility": "local3", "description": "sbs-lab-test", "severity": "warning"},
		{"server": "sbs-lab-test.invalid", "severity": "error"},
	} {
		name := srv["server"].(string)
		r = k.Post("/api/syslog/servers/add", srv)
		k.Say("  add " + name + ": " + r.J().String())
		x, found := servers().Find(func(y labkit.J) bool { return y.G("address").S() == name })
		if k.Check("remote log server "+name+" added", r.HTTPOK && found, r.Error()+" "+x.String()) {
			k.Say("  row: " + x.String())
			if name == "192.0.2.55" {
				k.Check("its port, facility, description and severity read back", x.G("udpPort").Eq(5140) && x.G("facility").Eq(19) &&
					x.G("description").S() == "sbs-lab-test" && x.G("severityName").S() == "warning", x.String())
			}
			r = k.Post("/api/syslog/servers/delete", labkit.M{"table": x.G("table").V, "index": x.G("index").V})
			_, still := servers().Find(func(y labkit.J) bool { return y.G("address").S() == name })
			k.Check("remote log server "+name+" deleted", r.HTTPOK && !still, r.Error())
		}
	}
	k.Say("  remote log servers after: " + servers().String())

	// ---- 10. SSL and SSH servers
	acc := func() labkit.Reply { return k.Post("/api/access/status", nil) }
	a0 := acc()
	for _, o := range []struct {
		option, label string
		path          []string
	}{
		{"httpsLogging", "HTTPS session logging", []string{"https", "logging"}},
		{"sshLogging", "SSH session logging", []string{"ssh", "server", "logging"}},
		{"passwordAuth", "SSH user authentication by password", []string{"ssh", "server", "passwordAuth"}},
	} {
		was := a0.J(o.path...)
		if !k.Check("the switch reports "+o.label, !was.Nil(), "") {
			continue
		}
		r = k.Post("/api/access/ssh-key/option", labkit.M{"option": o.option, "on": !was.B()})
		k.Check(o.label+" "+onOff(!was.B()), r.HTTPOK && acc().J(o.path...).Eq(!was.B()), r.Error())
		r = k.Post("/api/access/ssh-key/option", labkit.M{"option": o.option, "on": was.B()})
		k.Check(o.label+" back "+onOff(was.B()), r.HTTPOK && acc().J(o.path...).Eq(was.B()), r.Error())
	}
	if c0 := a0.J("https", "certificate"); !c0.Nil() && a0.J("certificates").IsArr() {
		other := map[int]int{1: 2, 2: 1}[c0.I()]
		if _, has := a0.J("certificates").Find(func(x labkit.J) bool { return x.G("id").I() == other }); has {
			r = k.Post("/api/access/https-certificate", labkit.M{"certificate": other})
			k.Check("active HTTPS certificate "+itoa(other), r.HTTPOK && acc().J("https", "certificate").Eq(other), r.Error())
			r = k.Post("/api/access/https-certificate", labkit.M{"certificate": c0.I()})
			k.Check("active HTTPS certificate back to "+c0.S(), r.HTTPOK && acc().J("https", "certificate").Eq(c0.I()), r.Error())
		} else {
			k.Say("  only one HTTPS certificate, so the active one is not switched")
		}
	}

	// ---- 11. Quiet period access profile (lockout on with 50 failures in
	// 10 s, so a stray failure cannot block anyone; then put back)
	// Only with --lockout: on 15 Dec 2026 .253 reloaded itself (warm
	// startup, no crash recorded) 5 s after this write took 57 s; two other
	// runs took 2 s with no reload.
	lo0 := acc().J("lockout")
	k.Say("  lockout: " + lo0.String())
	if _, on := a.Flags["lockout"]; !on {
		k.Say("  quiet period access profile not written (run with --lockout to include it)")
	} else if k.Check("the switch reports the lockout", !lo0.Nil() && !lo0.G("on").Nil(), "") {
		for _, list := range []string{"console-only"} {
			r = k.Post("/api/access/lockout", labkit.M{"on": true, "attempts": 50, "withinSec": 10, "blockSec": 10, "accessList": list})
			got := acc().J("lockout", "accessList")
			if list == "console-only" {
				k.Check("quiet period access profile "+list, r.HTTPOK && got.Eq(list), r.Error()+" "+got.S())
			} else {
				k.Say("  a profile with no rules (" + list + "): HTTP ok " + strconv.FormatBool(r.HTTPOK) + ", reads back " + got.S() + " " + r.Error())
			}
			k.Say("  taken as: " + via(r))
		}
		back := labkit.M{"on": lo0.G("on").B()}
		if lo0.G("on").B() {
			back = labkit.M{"on": true, "attempts": lo0.G("attempts").I(), "withinSec": lo0.G("withinSec").I(), "blockSec": lo0.G("blockSec").I()}
		}
		if l := lo0.G("accessList"); !l.Nil() && l.S() != "" {
			back["accessList"] = l.S()
		}
		r = k.Post("/api/access/lockout", back)
		k.Check("lockout put back", r.HTTPOK, r.Error())
	}

	// ---- 12. 802.1X VLAN Authentication: the switch turns it off only on
	// a VLAN with no untagged ports (VLAN 998 was refused, 15 Dec 2026), so
	// a throwaway VLAN 3991 with no ports is made for it and removed after.
	vlansOff := func() labkit.J { return k.Post("/api/advsec/status", nil).J("vlansNoAuth") }
	v0 := vlansOff()
	k.Say("  VLANs with 802.1X authentication off: " + v0.String())
	if k.Check("the switch reports its VLAN authentication table", v0.IsArr(), v0.String()) {
		r = k.Post("/api/advsec/vlan-auth", labkit.M{"vlan": 998, "on": false})
		k.Say("  VLAN 998, which has untagged ports: HTTP ok " + strconv.FormatBool(r.HTTPOK) + " " + r.Error())
		if r.HTTPOK {
			r = k.Post("/api/advsec/vlan-auth", labkit.M{"vlan": 998, "on": true})
			k.Check("authentication back on on VLAN 998", r.HTTPOK, r.Error())
		}
		vid := 3991
		made, undo, err := k.EnsureVlan(vid)
		if k.Check("a VLAN with no ports for the test", err == nil, errText(err)) {
			has := func() bool { _, ok := vlansOff().Find(func(x labkit.J) bool { return x.I() == vid }); return ok }
			r = k.Post("/api/advsec/vlan-auth", labkit.M{"vlan": vid, "on": false})
			k.Say("  taken as: " + via(r))
			k.Check("authentication off on VLAN 3991", r.HTTPOK && has(), r.Error())
			r = k.Post("/api/advsec/vlan-auth", labkit.M{"vlan": vid, "on": true})
			k.Check("authentication back on on VLAN 3991", r.HTTPOK && !has(), r.Error())
			if made {
				undo()
			}
		}
	}

	final := k.PutBackChanged(before, spec)
	restored := k.Restored(final)
	k.Say("  running config after: " + unsaved())
	closing := "RESTORED OK"
	if !restored {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, true, "")
}

// settled reads until the answer is want or d has passed, and returns the
// last answer.
func settled(d time.Duration, read func() string, want string) string {
	end := time.Now().Add(d)
	for {
		got := read()
		if got == want || time.Now().After(end) {
			return got
		}
		time.Sleep(2 * time.Second)
	}
}
