package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// keys-engine-pages: the SSH Server Authentication and SNMP Engine ID
// pages, through the app's own routes.
//
//  1. SSH Server Authentication: the host key table the app reads
//     (/api/access/status ssh.hostKeys) matches the switch's fingerprint
//     table. The DSA key is made new (/api/access/ssh-dsa-key new) and then
//     dropped so the switch makes one of its own again (default). The DSA
//     key cannot be brought back, so its fingerprint ends different; the
//     app never uses it, and the default key flag must be as found. The RSA
//     key (the one SSH clients and the app's terminal use) is never touched.
//     The DSA change runs only with --dsa, once Joe has said yes to it.
//  2. Engine ID, local: user defined, default and none, each read back by
//     the app's reader; then put back as found (by the CLI line "no
//     snmp-server engineid local" if the app's none form did not take).
//     Refused before any SET: an ID of all zeros or all F, and odd lengths.
//  3. Engine ID, remote: an IPv4 and an IPv6 row added, the IPv4 one
//     changed, a second add refused, both deleted.
//  4. Secure Sensitive Data: whether its settings take a SET over SNMPv2c
//     at all, each written with its default value (the values .253 has).
//
// Nothing is saved. Management access is never changed: the engine ID
// only matters to SNMPv3, and .253 has no SNMPv3 user (checked first).
func init() {
	register(Test{Name: "keys-engine-pages", Run: runKeysEnginePages, Minutes: 10,
		NotInAll: "changes the local engine ID; with --dsa it makes a new DSA host key, which cannot be brought back"})
}

func runKeysEnginePages(k *labkit.Kit, a Args) int {
	fpTable := vendor + ".78.2.2.1.3"
	spec := labkit.Spec{Objects: []string{kepEngState, kepSnmpEng, kepFlag}, Tables: []string{kepRemote}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	k.Say("sysDescr: " + textOr(k, "1.3.6.1.2.1.1.1.0"))
	if n := kepUserCount(k); n != 0 {
		k.Sayf("The switch has %d SNMPv3 user(s); a new engine ID would break them. Stopping before any change.", n)
		return k.Finish("NOT STARTED", true, "Nothing was changed.")
	}
	state0, _ := k.Num(kepEngState)
	runBefore, err := k.FetchConfig("running", 60*time.Second)
	if err != nil {
		k.Say("running before: fetch failed: " + err.Error())
	}
	rsa0 := textOr(k, fpTable+".1.0")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	say := func(what string, r labkit.Reply) {
		d := r.Error()
		if d == "" {
			d = "ok, via " + r.J("via").S() + " " + firstN(labkit.JSON(r.M), 240)
		}
		k.Say("  " + what + ": " + d)
	}

	k.Section("1. SSH Server Authentication", func() error {
		keys := k.Post("/api/access/status", nil).J("ssh", "hostKeys")
		k.Say("  the app lists: " + firstN(keys.String(), 600))
		for _, t := range []struct {
			name string
			alg  string
		}{{"RSA", "1"}, {"DSA", "2"}} {
			row, ok := keys.Find(func(x labkit.J) bool { return x.G("type").S() == t.name })
			k.Check("the app lists the "+t.name+" key with the switch's fingerprint", ok && row.G("fingerprint").S() == textOr(k, fpTable+"."+t.alg+".0"), row.String())
			k.Check("the "+t.name+" key is the switch's own (Auto Generated)", ok && row.G("source").S() == "Auto Generated", row.G("source").S())
		}
		if !a.Flag("dsa") {
			k.Say("  the DSA key is left alone (it cannot be brought back): run with --dsa to make a new one")
			return nil
		}
		dsa0 := textOr(k, fpTable+".2.0")
		x := k.Post("/api/access/ssh-dsa-key", labkit.M{"action": "default"})
		k.Check("going back when the DSA key is already the switch's own is refused", !x.HTTPOK && strings.Contains(x.Error(), "already the switch"), x.Error())
		t := time.Now()
		r := k.Post("/api/access/ssh-dsa-key", labkit.M{"action": "new"})
		say("Generate DSA ("+time.Since(t).Round(time.Second).String()+")", r)
		dsa1 := textOr(k, fpTable+".2.0")
		k.Check("Generate made a new DSA key", r.HTTPOK && dsa1 != dsa0 && r.J("after").S() == dsa1, dsa1)
		k.Say("  default key flag now: " + rawGet(k, kepFlag))
		keys = k.Post("/api/access/status", nil).J("ssh", "hostKeys")
		row, _ := keys.Find(func(x labkit.J) bool { return x.G("type").S() == "DSA" })
		k.Check("the app now lists the DSA key as User Defined", row.G("source").S() == "User Defined", row.String())
		t = time.Now()
		r = k.Post("/api/access/ssh-dsa-key", labkit.M{"action": "default"})
		say("Delete DSA ("+time.Since(t).Round(time.Second).String()+")", r)
		dsa2 := textOr(k, fpTable+".2.0")
		k.Check("Delete made the switch make a DSA key of its own", r.HTTPOK && dsa2 != dsa1, dsa2)
		k.Say("  default key flag now: " + rawGet(k, kepFlag))
		k.Say("  DSA key at the end is the same as at the start: " + map[bool]string{true: "yes", false: "no (expected: a key can't be brought back)"}[dsa2 == dsa0])
		k.Check("the RSA key was not touched", textOr(k, fpTable+".1.0") == rsa0)
		return nil
	})

	engine := func() labkit.J { return k.Post("/api/snmp/engine", nil).J() }
	k.Section("2. local engine ID", func() error {
		e := engine()
		k.Say("  as found: " + e.String())
		for _, bad := range []string{"0000000000", "FFFFFFFFFF", "800000090", "0000000001"} {
			r := k.Post("/api/snmp/engine/local", labkit.M{"mode": "user", "engineId": bad})
			k.Check("user defined "+bad+" is refused before any SET", !r.HTTPOK && r.Status == 400, r.Error())
		}
		r := k.Post("/api/snmp/engine/local", labkit.M{"mode": "user", "engineId": "80000009047362736C6162"})
		say("user defined 80000009047362736C6162", r)
		e = engine()
		k.Check("user defined reads back", r.HTTPOK && e.G("state").S() == "user" && e.G("localId").S() == "80000009047362736C6162", e.String())
		r = k.Post("/api/snmp/engine/local", labkit.M{"mode": "default"})
		say("default", r)
		e = engine()
		k.Check("default reads back", r.HTTPOK && e.G("state").S() == "default" && strings.HasPrefix(e.G("engineId").S(), "80000009"), e.String())
		r = k.Post("/api/snmp/engine/local", labkit.M{"mode": "none"})
		say("none", r)
		e = engine()
		k.Check("none reads back", r.HTTPOK && e.G("state").S() == "none", e.String())
		now, _ := k.Num(kepEngState)
		if now != state0 {
			switch state0 {
			case 1:
				k.Say("  put back by CLI: " + orOK(errText(k.MergeRunning("no snmp-server engineid local"))))
			case 2:
				k.Say("  put back: " + orOK(k.Post("/api/snmp/engine/local", labkit.M{"mode": "default"}).Error()))
			}
			labkit.Wait(2e9)
		}
		k.Say("  at the end: " + engine().String())
		return nil
	})

	k.Section("3. remote engine IDs", func() error {
		r := k.Post("/api/snmp/engine/remote", labkit.M{"address": "192.0.2.50", "engineId": "80000009047362736c616231"})
		say("add 192.0.2.50", r)
		key := r.J("key").S()
		has := func(addr, id string) bool {
			return engine().G("remote").Some(func(x labkit.J) bool { return x.G("address").S() == addr && (id == "" || x.G("engineId").S() == id) })
		}
		k.Check("192.0.2.50 is listed with its engine ID", r.HTTPOK && has("192.0.2.50", "80000009047362736C616231"))
		again := k.Post("/api/snmp/engine/remote", labkit.M{"address": "192.0.2.50", "engineId": "80000009047362736c616233"})
		k.Check("a second row for 192.0.2.50 is refused", !again.HTTPOK && again.Status == 400, again.Error())
		r = k.Post("/api/snmp/engine/remote/change", labkit.M{"key": key, "engineId": "80000009047362736c616232"})
		say("change 192.0.2.50", r)
		k.Check("the change reads back", r.HTTPOK && has("192.0.2.50", "80000009047362736C616232"))
		r6 := k.Post("/api/snmp/engine/remote", labkit.M{"address": "2001:db8::50", "engineId": "80000009047362736c616234"})
		say("add 2001:db8::50", r6)
		k.Check("2001:db8::50 is listed", r6.HTTPOK && has("2001:db8::50", "80000009047362736C616234"))
		if t, err := k.FetchConfig("running", 60*time.Second); err == nil {
			k.Say("  running engine lines: " + labkit.JSON(linesStarting(t, "snmp-server engine")))
		}
		for _, kk := range []string{key, r6.J("key").S()} {
			if kk == "" {
				continue
			}
			d := k.Post("/api/snmp/engine/remote/delete", labkit.M{"key": kk})
			say("delete "+kk, d)
			k.Check("delete "+kk+" took", d.HTTPOK)
		}
		k.Check("no test row is left", !has("192.0.2.50", "") && !has("2001:db8::50", ""))
		return nil
	})

	k.Section("4. Secure Sensitive Data over SNMPv2c", func() error {
		k.Say("  GET .209.3/.6/.7/.10: " + rawGet(k, kepSsd+".3.0", kepSsd+".6.0", kepSsd+".7.0", kepSsd+".10.0"))
		for _, f := range []struct {
			what string
			vb   snmpx.SetVB
		}{
			{"file integrity control disable (2, the default)", snmpx.SetVB{OID: kepSsd + ".7.0", Type: 2, Value: int64(2)}},
			{"file passphrase control unrestricted (2, the default)", snmpx.SetVB{OID: kepSsd + ".6.0", Type: 2, Value: int64(2)}},
			{"session read mode default (4)", snmpx.SetVB{OID: kepSsd + ".3.0", Type: 2, Value: int64(4)}},
		} {
			k.Sayf("  SET %s: %s", f.what, orOK(errText(k.Set(f.vb))))
		}
		return nil
	})

	final := k.PutBackChanged(before, spec)
	if end, err := k.FetchConfig("running", 60*time.Second); err == nil && runBefore != "" {
		gone, added := configOnly(runBefore, end), configOnly(end, runBefore)
		k.Check("running configuration as found", len(gone) == 0 && len(added) == 0, "gone "+labkit.JSON(gone)+" new "+labkit.JSON(added))
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	k.Stop()
	return finishRestored(k, final)
}
