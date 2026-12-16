package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The switch routes no other lab test called (16 Dec 2026 audit of
// api/openapi.json against the tests), each through the app's own route.
// Nothing is saved to startup, and every value reads as it did before.
//
//  1. Clears: end the sign-in block, RIP statistics, IP device tracking (one
//     port and all), the RADIUS server's four logs and counters, and DHCP
//     snooping's dynamic bindings (only when IP source guard and ARP
//     inspection are off, so no port loses traffic).
//  2. Settings written with the value they already have, where a change
//     could cut the lab off: Spanning Tree on, the RADIUS server's default
//     key none (only when it has none), a Smartport type's parameter
//     (a type no port has, only with Auto Smartport disabled).
//  3. Settings changed and put back: SSH client server authentication, and
//     the AP device detection of Auto Smartport (only when disabled).
//  4. A DHCP server static host in 198.51.100.0/24 added, changed with
//     /api/dhcp-server/host/change, read back and deleted; a binding that
//     is not there refused by /api/dhcp-server/binding/delete.
//  5. A capture point made, started, stopped, its counters read
//     (/api/opc/status), copied to flash (/api/copy/capture-to-flash), the
//     file deleted (/api/flash/delete) and the capture point deleted.
//
// Never run here: /api/smartport/reapply (it reapplies the Switch macro to
// the uplink Po1 and cut the lab off on 15 Dec 2026).
func init() {
	register(Test{Name: "route-gaps", Minutes: 20, Run: runRouteGaps})
}

func runRouteGaps(k *labkit.Kit, a Args) int {
	stpOn := vendor + ".57.2.3.0"
	sshAuth := vendor + ".78.3.11.0"
	radKey := vendor + ".226.5.0"
	spLearn := vendor + ".150.1.5.0"
	spAdmin := vendor + ".150.1.1.0"
	spec := labkit.Spec{
		Objects: []string{stpOn, sshAuth, radKey, spLearn, spAdmin},
		Tables:  []string{vendor + ".150.1.6.1.2", vendor + ".150.1.7.1.4"},
	}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	saved0, _ := k.Num(vendor + ".1.13.0")
	k.Sayf("  configuration saved before: %d (1 saved, 2 unsaved)", saved0)
	took := func(r labkit.Reply) bool { return r.HTTPOK && r.Error() == "" }

	k.Section("1. clears", func() error {
		r := k.Post("/api/access/lockout/end", nil)
		k.Check("end the sign-in block", took(r), detail(r))
		r = k.Post("/api/rip/clear-statistics", nil)
		k.Check("clear RIP statistics", took(r), detail(r))
		r = k.Post("/api/ipdt/clear", labkit.M{"ifIndex": 4})
		k.Check("clear IP device tracking on gi1/0/4", took(r) && r.J("ifIndex").Eq(4), detail(r))
		k.Say("  taken as: " + via(r))
		r = k.Post("/api/ipdt/clear", nil)
		k.Check("clear IP device tracking on every port", took(r) && r.J("ifIndex").Eq(0), detail(r))
		for _, what := range []string{"accounting", "rejected", "unknownNas", "statistics"} {
			r = k.Post("/api/advsec/radius-server/clear", labkit.M{"what": what})
			k.Check("clear the RADIUS server's "+what, took(r), detail(r))
		}
		r = k.Post("/api/advsec/radius-server/clear", labkit.M{"what": "everything"})
		k.Check("an unknown clear is refused with 400", r.Status == 400, r.Error())
		sec := k.Post("/api/security/status", nil)
		if !k.Check("read Security", took(sec), detail(sec)) {
			return nil
		}
		if sec.J("ipsg", "enabled").IsTrue() || sec.J("arp", "enabled").IsTrue() {
			k.Say("  SKIP clearing DHCP snooping bindings: IP source guard or ARP inspection is on")
			return nil
		}
		r = k.Post("/api/security/dhcp-binding/clear", nil)
		k.Check("clear DHCP snooping dynamic bindings", took(r), detail(r))
		return nil
	})

	k.Section("2. written with the value they have", func() error {
		on, _ := k.Num(stpOn)
		r := k.Post("/api/stp/enabled", labkit.M{"on": on == 1})
		k.Check("Spanning Tree enabled written as it is", took(r) && r.J("enabled").Eq(on == 1), detail(r))
		adv := k.Post("/api/advsec/status", nil)
		if k.Check("read Advanced Security", took(adv), detail(adv)) {
			if adv.J("radiusServer", "defaultKeyMd5").S() == "" {
				r = k.Post("/api/advsec/radius-server/default-key", labkit.M{"none": true})
				k.Check("RADIUS server default key none, as it is", took(r), detail(r))
			} else {
				k.Say("  SKIP the RADIUS server default key: it has one, which can't be read back to restore")
			}
			r = k.Post("/api/advsec/radius-server/default-key", labkit.M{})
			k.Check("no key and not none is refused with 400", r.Status == 400, r.Error())
		}
		sp := k.Post("/api/smartport/status", nil)
		if !k.Check("read Smartport", took(sp), detail(sp)) {
			return nil
		}
		if sp.J("admin").S() != "disabled" {
			k.Say("  SKIP the Smartport type parameter: Auto Smartport is " + sp.J("admin").S())
			return nil
		}
		used := map[string]bool{}
		for _, p := range sp.J("ports").L() {
			used[p.G("type").S()], used[p.G("learnt").S()] = true, true
		}
		var typ, name, val string
		for _, t := range sp.J("types").L() {
			if used[t.G("type").S()] || t.G("type").S() == "switch" || t.G("type").S() == "router" || t.G("type").S() == "ap" {
				continue
			}
			for _, p := range t.G("params").L() {
				if p.G("value").S() != "" {
					typ, name, val = t.G("type").S(), p.G("name").S(), p.G("value").S()
					break
				}
			}
			if typ != "" {
				break
			}
		}
		if typ == "" {
			k.Say("  SKIP the Smartport type parameter: no type that no port has carries a parameter")
			return nil
		}
		r = k.Post("/api/smartport/type", labkit.M{"type": typ, "params": labkit.M{name: val}})
		k.Check("Smartport "+typ+" "+name+" written as it is ("+val+")", took(r), detail(r))
		r = k.Post("/api/smartport/type", labkit.M{"type": "default", "params": labkit.M{name: val}})
		k.Check("the Default type is refused with 400", r.Status == 400, r.Error())
		return nil
	})

	k.Section("3. changed and put back", func() error {
		adv := k.Post("/api/advsec/status", nil)
		auth0 := adv.J("sshClient", "serverAuth").IsTrue()
		r := k.Post("/api/advsec/ssh-client/server-auth", labkit.M{"enabled": !auth0})
		k.Check("SSH client server authentication the other way", took(r), detail(r))
		got := k.Post("/api/advsec/status", nil).J("sshClient", "serverAuth").IsTrue()
		k.Check("it reads back", got == !auth0, labkit.JSON(got))
		r = k.Post("/api/advsec/ssh-client/server-auth", labkit.M{"enabled": auth0})
		k.Check("and back", took(r), detail(r))
		got = k.Post("/api/advsec/status", nil).J("sshClient", "serverAuth").IsTrue()
		k.Check("it reads as before", got == auth0, labkit.JSON(got))

		sp := k.Post("/api/smartport/status", nil)
		if sp.J("admin").S() != "disabled" {
			k.Say("  SKIP Smartport device detection: Auto Smartport is " + sp.J("admin").S())
			return nil
		}
		detect := func() (bool, bool) {
			for _, t := range k.Post("/api/smartport/status", nil).J("types").L() {
				if t.G("type").S() == "ap" {
					return t.G("status").S() == "enabled", true
				}
			}
			return false, false
		}
		ap0, found := detect()
		if !k.Check("read AP detection", found) {
			return nil
		}
		r = k.Post("/api/smartport/properties", labkit.M{"detect": labkit.M{"ap": !ap0}})
		k.Check("AP detection the other way", took(r) && r.J("detect", "ap").Eq(!ap0), detail(r))
		now, _ := detect()
		k.Check("it reads back", now == !ap0, labkit.JSON(now))
		r = k.Post("/api/smartport/properties", labkit.M{"detect": labkit.M{"ap": ap0}})
		k.Check("and back", took(r) && r.J("detect", "ap").Eq(ap0), detail(r))
		now, _ = detect()
		k.Check("it reads as before", now == ap0, labkit.JSON(now))
		r = k.Post("/api/smartport/properties", labkit.M{})
		k.Check("nothing to change is refused with 400", r.Status == 400, r.Error())
		return nil
	})

	k.Section("4. DHCP server static host changed", func() error {
		const name = "sbs-gap-host"
		hosts := func() (labkit.J, bool) {
			return k.Post("/api/dhcp-server/status", nil).J("hosts").Find(func(h labkit.J) bool { return h.G("name").S() == name })
		}
		if _, there := hosts(); there {
			k.Say("SKIP: a static host named " + name + " is already there")
			return nil
		}
		add := k.Post("/api/dhcp-server/host", labkit.M{"name": name, "ip": "198.51.100.40", "mask": "255.255.255.0", "idType": "mac", "id": "00:11:22:33:44:66"})
		if !k.Check("static host added", took(add), detail(add)) {
			return nil
		}
		ch := k.Post("/api/dhcp-server/host/change", labkit.M{"name": name, "ip": "198.51.100.41", "mask": "255.255.255.0", "idType": "mac", "id": "00:11:22:33:44:67", "clientName": "sbs-gap"})
		k.Check("changed with host/change", took(ch), detail(ch))
		h, _ := hosts()
		k.Check("the change reads back", h.G("ip").S() == "198.51.100.41" && h.G("id").S() == "001122334467" && h.G("clientName").S() == "sbs-gap", h.String())
		del := k.Post("/api/dhcp-server/host/delete", labkit.M{"name": name})
		k.Check("deleted", took(del), detail(del))
		_, left := hosts()
		k.Check("it is gone", !left)
		b := k.Post("/api/dhcp-server/binding/delete", labkit.M{"ip": "198.51.100.77"})
		k.Check("deleting a binding that is not there is refused with its reason", !b.HTTPOK && strings.Contains(b.Error(), "not bound"), detail(b))
		return nil
	})

	k.Section("5. capture to flash", func() error {
		const name = "sbsgap"
		capture := func() bool {
			return k.Post("/api/opc/list", nil).J("captures").Some(func(c labkit.J) bool { return c.G("name").S() == name })
		}
		if capture() {
			k.Say("SKIP: a capture point named " + name + " is already there")
			return nil
		}
		// Files an earlier run left on flash (cap_sbsgap_*.pcap) go first.
		ours := func() []string {
			var out []string
			for _, f := range k.Post("/api/flash/list", nil).J("files").L() {
				n, full := f.G("name").S(), f.G("fullName").S()
				if strings.Contains(n+" "+full, "cap_"+name+"_") {
					out = append(out, n)
				}
			}
			return out
		}
		for _, f := range ours() {
			fd := k.Post("/api/flash/delete", labkit.M{"fileName": f})
			k.Check("an earlier run's "+f+" deleted from flash", took(fd), detail(fd))
		}
		mk := k.Post("/api/opc/configure", labkit.M{"name": name, "bufferType": "linear", "filter": "any", "bufferSizeMb": 1, "direction": "both"})
		if !k.Check("capture point made", took(mk), detail(mk)) {
			return nil
		}
		defer func() {
			del := k.Post("/api/opc/delete", labkit.M{"name": name})
			k.Check("capture point deleted", took(del), detail(del))
			k.Check("it is gone", !capture())
		}()
		st := k.Post("/api/opc/action", labkit.M{"name": name, "action": "start"})
		k.Check("started", took(st), detail(st))
		labkit.Wait(3 * time.Second)
		stat := k.Post("/api/opc/status", labkit.M{"name": name})
		k.Check("its counters read (/api/opc/status)", took(stat), detail(stat))
		sp := k.Post("/api/opc/action", labkit.M{"name": name, "action": "stop"})
		k.Check("stopped", took(sp), detail(sp))
		bad := k.Post("/api/copy/capture-to-flash", labkit.M{"name": name})
		k.Check("not confirmed is refused with 400", bad.Status == 400, bad.Error())
		cp := k.Post("/api/copy/capture-to-flash", labkit.M{"name": name, "confirm": true, "waitSeconds": 120})
		file := cp.J("flashFileName").S()
		k.Check("copied to flash", took(cp) && cp.J("ok").IsTrue() && file != "", trunc(detail(cp), 400))
		k.Say("  steps " + cp.J("steps").String() + ", state " + cp.J("state").String())
		// Whatever the answer, no file of this test stays on flash.
		files := ours()
		for _, f := range k.Post("/api/flash/list", nil).J("files").L() {
			if strings.Contains(f.G("name").S(), name) {
				k.Sayf("  on flash: name %q, full name %q", f.G("name").S(), f.G("fullName").S())
			}
		}
		found := false
		for _, f := range files {
			found = found || (file != "" && strings.Contains(f, strings.TrimSuffix(file, ".pcap")))
		}
		k.Check("the file is in flash", found, file+" among "+strings.Join(files, " "))
		for _, f := range files {
			fd := k.Post("/api/flash/delete", labkit.M{"fileName": f})
			k.Check(f+" deleted (/api/flash/delete)", took(fd), detail(fd))
		}
		k.Check("no file of this test is left on flash", len(ours()) == 0, strings.Join(ours(), " "))
		return nil
	})

	after, _ := k.Snapshot(spec)
	saved1, _ := k.Num(vendor + ".1.13.0")
	k.Sayf("  configuration saved after: %d", saved1)
	final := labkit.Differences(before, after)
	if len(final) > 0 {
		k.Say("  putting back: " + strings.Join(final, " | "))
		final = k.PutBackChanged(before, spec)
	}
	return finishRestored(k, final)
}
