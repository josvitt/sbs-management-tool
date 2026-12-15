package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// advsec-pages: the advanced Security pages (RADIUS Server, Dynamic
// Authorization Server, Key Management, SSH Client, Supplicant
// Credentials, Certificate Settings), through the app's routes. Every row
// is the lab's own (names with "sbslab", addresses in 192.0.2.0/24) and is
// deleted again; every setting changed is put back. FIPS mode, management
// sign-in, SNMP, the uplink and Smartport are never touched. Nothing is
// saved and nothing restarts.
//
//  1. RADIUS server: status, a port and a trap changed and put back; a
//     group, a user in it and a NAS key made, read back and deleted.
//  2. Dynamic Authorization Server: the port and a client.
//  3. Key Management: a key chain with one key, then deleted.
//  4. SSH client: the user name and the MAC algorithms changed and put
//     back; its password set to the switch's default (anonymous); a
//     password change asked of a server that is not there, which must
//     fail with a reason. Trusted servers can't be changed over SNMP (SSD).
//  5. A supplicant credential, and a revoked CA certificate.
func init() {
	register(Test{Name: "advsec-pages", Run: runAdvsecPages, Minutes: 10})
}

func runAdvsecPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{asRad + ".1.0", asRad + ".2.0", asRad + ".3.0", asRad + ".6.0", asRad + ".7.0", asRad + ".8.0",
		asCoA + ".4.0", asCoA + ".7.0", asCoA + ".8.0", asCoA + ".9.0", asCoA + ".10.0", asCoA + ".11.0", asCoA + ".12.0",
		asSshC + ".1.0", asSshC + ".5.0", asSshC + ".11.0", asSshC + ".13.0", asSsl + ".17.0"}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	if n := asCleanup(k); n > 0 {
		k.Sayf("%d lab rows from an earlier run removed first", n)
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	status := func() labkit.J { return k.Post("/api/advsec/status", nil).J() }
	st := status()
	if !k.Check("read the advanced Security settings", st.G("radiusServer").G("authPort").N() > 0, firstN(st.String(), 400)) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	rs0, das0, sc0 := st.G("radiusServer"), st.G("das"), st.G("sshClient")
	k.Say("  RADIUS server: " + firstN(rs0.String(), 300))
	k.Say("  DAS: " + firstN(das0.String(), 300))
	k.Say("  SSH client: " + firstN(sc0.String(), 500))
	k.Say("  FIPS: " + st.G("fips").String() + "; SSD shared: " + st.G("ssd").G("shared").String())
	has := func(list labkit.J, key, want string) bool {
		_, ok := list.Find(func(j labkit.J) bool { return j.G(key).S() == want })
		return ok
	}
	ok := func(name string, r labkit.Reply) bool { return k.Check(name, r.HTTPOK, detail(r)) }

	k.Section("1. RADIUS Server", func() error {
		ok("RADIUS server on, authentication port 1645, failure traps on", k.Post("/api/advsec/radius-server",
			labkit.M{"enabled": true, "authPort": 1645, "trapAuthFailure": true}))
		r := status().G("radiusServer")
		k.Check("read back", r.G("enabled").IsTrue() && r.G("authPort").N() == 1645 && r.G("traps").G("authFailure").IsTrue(), r.String())
		ok("put back", k.Post("/api/advsec/radius-server", labkit.M{"enabled": rs0.G("enabled").V, "authPort": rs0.G("authPort").V,
			"trapAuthFailure": rs0.G("traps").G("authFailure").V}))
		ok("group sbslab, privilege 7", k.Post("/api/advsec/radius-server/group", labkit.M{"name": "sbslab", "privilege": 7}))
		ok("user sbslabusr in it", k.Post("/api/advsec/radius-server/user", labkit.M{"name": "sbslabusr", "group": "sbslab", "password": "sbslab-pw1"}))
		ok("NAS key for 192.0.2.10", k.Post("/api/advsec/radius-server/nas", labkit.M{"address": "192.0.2.10", "key": "sbslab-key"}))
		r = status().G("radiusServer")
		k.Check("group, user and NAS key read back", has(r.G("groups"), "name", "sbslab") && has(r.G("users"), "name", "sbslabusr") &&
			has(r.G("nas"), "address", "192.0.2.10"), r.String())
		k.Say("  running: " + runningWith(k, "radius server"))
		k.Say("  user rows: " + rawWalkColsN(k, asRad+".10.1", 3, 4, 5))
		b := k.Post("/api/advsec/radius-server/group/delete", labkit.M{"name": "sbslab"})
		k.Say("  delete the group while a user is in it: " + detail(b))
		ok("user deleted", k.Post("/api/advsec/radius-server/user/delete", labkit.M{"name": "sbslabusr"}))
		ok("group deleted", k.Post("/api/advsec/radius-server/group/delete", labkit.M{"name": "sbslab"}))
		ok("NAS key deleted", k.Post("/api/advsec/radius-server/nas/delete", labkit.M{"address": "192.0.2.10"}))
		r = status().G("radiusServer")
		k.Check("all three gone", !has(r.G("groups"), "name", "sbslab") && !has(r.G("users"), "name", "sbslabusr") && !has(r.G("nas"), "address", "192.0.2.10"), r.String())
		return nil
	})
	k.Section("2. Dynamic Authorization Server", func() error {
		ok("port 3799", k.Post("/api/advsec/das", labkit.M{"port": 3799}))
		ok("client 192.0.2.11 with its own key", k.Post("/api/advsec/das/client", labkit.M{"address": "192.0.2.11", "key": "sbslab-key"}))
		d := status().G("das")
		k.Check("read back", d.G("port").N() == 3799 && has(d.G("clients"), "address", "192.0.2.11"), d.String())
		ok("client deleted", k.Post("/api/advsec/das/client/delete", labkit.M{"address": "192.0.2.11"}))
		ok("port put back", k.Post("/api/advsec/das", labkit.M{"port": das0.G("port").V}))
		return nil
	})
	k.Section("3. Key Management", func() error {
		ok("key 3 of chain sbslab", k.Post("/api/advsec/key", labkit.M{"chain": "sbslab", "id": 3, "keyString": "sbslabks",
			"accept": labkit.M{"start": "2026-01-01 00:00:00", "end": "2027-01-01 00:00:00"}}))
		kc := status().G("keyChains")
		k.Check("read back", has(kc, "chain", "sbslab"), kc.String())
		k.Say("  running: " + runningNames(k, "key chain ", "dot1x credentials ", "radius server group ", "radius server user "))
		ok("chain deleted", k.Post("/api/advsec/key/delete", labkit.M{"chain": "sbslab"}))
		k.Check("gone", !has(status().G("keyChains"), "chain", "sbslab"), "")
		return nil
	})
	k.Section("4. SSH Client", func() error {
		ok("user name sbslab", k.Post("/api/advsec/ssh-client", labkit.M{"username": "sbslab"}))
		k.Check("read back", status().G("sshClient").G("username").S() == "sbslab", "")
		ok("user name put back", k.Post("/api/advsec/ssh-client", labkit.M{"username": sc0.G("username").V}))
		mac := sc0.G("algorithms").G("mac")
		ok("MAC algorithms: hmac-sha2-512 only", k.Post("/api/advsec/ssh-client/algorithms", labkit.M{"kind": "mac", "list": []string{"hmac-sha2-512"}}))
		k.Check("read back", status().G("sshClient").G("algorithms").G("mac").String() == `["hmac-sha2-512"]`, status().G("sshClient").G("algorithms").String())
		ok("MAC algorithms put back", k.Post("/api/advsec/ssh-client/algorithms", labkit.M{"kind": "mac", "list": mac.V}))
		ok("password set to the switch's default, anonymous", k.Post("/api/advsec/ssh-client", labkit.M{"password": "anonymous"}))
		x := k.Post("/api/advsec/ssh-client/change-password", labkit.M{"address": "192.0.2.13", "username": "sbslab", "oldPassword": "sbslab-old", "newPassword": "sbslab-new"})
		k.Check("a password change on a server that is not there answers, not changed", x.HTTPOK && !x.J().G("changed").IsTrue(), detail(x))
		k.Say("  answer: " + x.J().String())
		return nil
	})
	k.Section("5. Supplicant credential and CA revocation", func() error {
		ok("credential sbslab", k.Post("/api/advsec/supplicant", labkit.M{"name": "sbslab", "username": "sbslab", "password": "sbslab-pw", "description": "sbslab test"}))
		k.Check("read back", has(status().G("supplicants"), "name", "sbslab"), status().G("supplicants").String())
		k.Say("  running: " + runningNames(k, "dot1x credentials "))
		ok("credential deleted", k.Post("/api/advsec/supplicant/delete", labkit.M{"name": "sbslab"}))
		ok("revoke CN=sbslab 0a0b0c", k.Post("/api/advsec/revocation", labkit.M{"issuer": "CN=sbslab", "serial": "0a0b0c"}))
		k.Check("read back", has(status().G("revocations"), "issuer", "CN=sbslab"), status().G("revocations").String())
		ok("revocation deleted", k.Post("/api/advsec/revocation/delete", labkit.M{"issuer": "CN=sbslab", "serial": "0a0b0c"}))
		c := k.Post("/api/advsec/ca-certificates", nil)
		k.Check("CA certificates read", c.HTTPOK && c.J().G("certificates").Len() > 0, firstN(detail(c), 200))
		return nil
	})

	left := asCleanup(k)
	k.Check("no lab row left behind", left == 0, "")
	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// runningNames is the running config's lines that start with one of the
// prefixes, cut after the name that follows (so no key or password shows).
func runningNames(k *labkit.Kit, prefixes ...string) string {
	t, err := k.FetchConfig("running", 60*time.Second)
	if err != nil {
		return "fetch failed: " + err.Error()
	}
	got := []string{}
	for _, l := range strings.Split(t, "\n") {
		l = strings.TrimSpace(l)
		for _, p := range prefixes {
			if strings.HasPrefix(l, p) {
				name := strings.Fields(strings.TrimPrefix(l, p) + " ")
				if len(name) > 0 {
					got = append(got, p+name[0])
				}
			}
		}
	}
	return labkit.JSON(got)
}
