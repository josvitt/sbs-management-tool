package labtests

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The SNMP settings changes (/api/snmp-config/*) the community test in aaa
// does not make:
//
//  1. The location (sysLocation) changed through status-set-apply, read
//     back, and put back.
//  2. A notification recipient (v2c traps to 192.0.2.77, a documentation
//     address) added, listed, added again (refused), then deleted.
//  3. An SNMPv3 group made, listed, its views changed, then its access rows
//     removed (all views cleared).
//  4. A target-row reference outside snmpTargetAddrTable refused.
//
// Each part ends with the SNMP tables it touched as they were.
func init() {
	register(Test{Name: "snmp-config", Run: runSnmpConfig})
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func runSnmpConfig(k *labkit.Kit, a Args) int {
	const sysLocation = "1.3.6.1.2.1.1.6.0"
	const recipient = "192.0.2.77"
	tables := labkit.Spec{Tables: []string{"1.3.6.1.6.3.18.1.1.1", "1.3.6.1.6.3.16.1.4.1", "1.3.6.1.6.3.12.1.2.1", "1.3.6.1.6.3.12.1.3.1", "1.3.6.1.6.3.13.1.1.1"}}
	k.RefuseIfAppRunning("")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	restored := true
	sayLog := func(r labkit.Reply) {
		for _, l := range r.J("applied", "log").L() {
			k.Say("  " + regexp.MustCompile(` \(.*$`).ReplaceAllString(l.G("title").S(), "") + ": " + l.G("detail").S())
		}
	}
	applied := func(r labkit.Reply) bool { return r.HTTPOK && r.J("applied", "ok").IsTrue() }
	same := func(before labkit.Snapshot, what string) {
		now, _ := k.Snapshot(tables)
		diff := labkit.Differences(before, now)
		for _, d := range diff {
			k.Say("  left behind: " + d)
		}
		if !k.Check(what, len(diff) == 0, strconv.Itoa(len(diff))+" row(s) differ") {
			restored = false
		}
	}
	location := func() (string, bool) {
		v, err := k.Get(sysLocation)
		if err != nil || len(v) == 0 || v[0].Missing != "" {
			return "", false
		}
		b, _ := v[0].Value.([]byte)
		return string(b), true
	}

	k.Section("location", func() error {
		old, _ := location()
		k.Say("  location now: \"" + old + "\"")
		want := "sbs-test " + randHex(2)
		set := k.Post("/api/snmp-config/status-set-apply", labkit.M{"cfg": labkit.M{"oid": sysLocation, "value": want}})
		sayLog(set)
		now, ok := location()
		d := set.Error()
		if d == "" {
			d = set.J("applied").String()
		}
		k.Check("changed it", applied(set) && ok && now == want, d)
		back := k.Post("/api/snmp-config/status-set-apply", labkit.M{"cfg": labkit.M{"oid": sysLocation, "value": old}})
		after, ok := location()
		if !k.Check("put it back", applied(back) && ok && after == old, back.Error()) {
			restored = false
		}
		bad := k.Post("/api/snmp-config/status-set-apply", labkit.M{"cfg": labkit.M{"oid": "1.3.6.1.2.1.1.1.0", "value": "x"}})
		k.Check("a value that cannot be changed is refused with 400", bad.Status == 400 && strings.Contains(bad.Error(), "cannot be changed"), bad.Error())
		return nil
	})

	k.Section("recipient "+recipient, func() error {
		list := func() labkit.J { return k.Post("/api/snmp-config/recipients", nil).J("recipients") }
		isOurs := func(r labkit.J) bool { return r.G("address").S() == recipient }
		if list().Some(isOurs) {
			k.Say("SKIP: " + recipient + " is already a recipient")
			return nil
		}
		before, _ := k.Snapshot(tables)
		add := k.Post("/api/snmp-config/recipient-add-apply", labkit.M{"cfg": labkit.M{"ip": recipient, "port": 162, "ntype": "trap", "version": "2c", "community": "sbstest"}})
		sayLog(add)
		row, found := list().Find(isOurs)
		d := add.Error()
		if d == "" && !found {
			d = "not listed"
		}
		k.Check("added it (v2c traps)", applied(add) && found, d)
		if found {
			k.Say("  listed: " + strings.Join([]string{row.G("type").S(), row.G("version").S(), row.G("security_level").S(), row.G("port").S()}, ", "))
		}
		again := k.Post("/api/snmp-config/recipient-add-apply", labkit.M{"cfg": labkit.M{"ip": recipient, "community": "sbstest"}})
		d = again.Error()
		if d == "" {
			d = again.J("applied").String()
		}
		k.Check("adding it again is refused", again.Status == 400 && strings.Contains(again.Error(), "already"), d)
		if found {
			del := k.Post("/api/snmp-config/recipient-delete-apply", labkit.M{"key": row.G("key").V})
			sayLog(del)
			k.Check("deleted it", applied(del) && !list().Some(isOurs), del.Error())
		}
		same(before, "the SNMP tables are as before")
		return nil
	})

	k.Section("SNMPv3 group", func() error {
		group := "sbstest" + randHex(2)
		find := func() (labkit.J, bool) {
			return k.Post("/api/snmp-config/groups", nil).J("groups").Find(func(x labkit.J) bool { return x.G("group").S() == group })
		}
		before, _ := k.Snapshot(tables)
		add := k.Post("/api/snmp-config/group-add-apply", labkit.M{"cfg": labkit.M{"group": group, "levels": labkit.M{"authPriv": labkit.M{"read": "Default", "notify": "Default"}}}})
		sayLog(add)
		g, found := find()
		took := applied(add) && add.J("applied", "log").Every(func(l labkit.J) bool { return strings.Contains(l.G("detail").S(), "accepted") })
		d := add.Error()
		if d == "" {
			d = "not listed"
			if found {
				d = g.G("views").String()
			}
		}
		k.Check("made it (authPriv, read Default)", took && found && g.G("views", "authPriv").B() && g.G("views", "authPriv", "read").S() == "Default", d)
		bad := k.Post("/api/snmp-config/group-add-apply", labkit.M{"cfg": labkit.M{"group": group, "levels": labkit.M{"authPriv": labkit.M{"read": "NoSuchView" + group}}}})
		k.Check("a view that is not there is refused with 400", bad.Status == 400 && strings.Contains(bad.Error(), "does not exist"), bad.Error())
		if found {
			mod := k.Post("/api/snmp-config/group-modify-apply", labkit.M{"cfg": labkit.M{"group": group, "levels": labkit.M{"authPriv": labkit.M{"read": "Default", "write": "Default", "notify": "Default"}}}})
			sayLog(mod)
			g, found = find()
			d := mod.Error()
			if d == "" {
				d = "not listed"
				if found {
					d = g.G("views").String()
				}
			}
			k.Check("changed its views (write Default)", applied(mod) && found && g.G("views", "authPriv").B() && g.G("views", "authPriv", "write").S() == "Default", d)
			clear := k.Post("/api/snmp-config/group-modify-apply", labkit.M{"cfg": labkit.M{"group": group, "levels": labkit.M{"authPriv": labkit.M{}}}})
			sayLog(clear)
			_, still := find()
			k.Check("removed it (all views cleared)", applied(clear) && !still, clear.Error())
		}
		same(before, "the SNMP tables are as before")
		return nil
	})

	k.Section("guards", func() error {
		tr := k.Post("/api/snmp-config/target-row-delete-apply", labkit.M{"key": labkit.M{"destroyOid": sysLocation}})
		k.Check("a target row outside the table is refused with 400", tr.Status == 400 && strings.Contains(tr.Error(), "Invalid target-row"), tr.Error())
		un := k.Post("/api/snmp-config/no-such-apply", labkit.M{})
		k.Check("an unknown change is refused with 404", un.Status == 404, un.Error())
		return nil
	})
	if restored {
		k.Say("RESTORED OK")
	} else {
		k.Say("NOT RESTORED")
	}
	return k.Finish("", true, "")
}
