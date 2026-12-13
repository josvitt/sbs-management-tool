package labtests

import (
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// time: every Time Settings write the app makes, through its own routes,
// each read back through the system status and the running configuration,
// then put back: the clock source, the clock from a browser, the time zone
// from DHCP, unicast polling and its interval, the broadcast and anycast
// clients for IPv4 and IPv6, SNTP authentication, a key (made trusted,
// untrusted, refused removal while a server uses it, removed), a test
// server 192.0.2.11 with that key, polled and not, and the default servers
// put back after a test server 192.0.2.12 is added. Nothing is saved.
func init() {
	register(Test{Name: "time", Run: runTime, Minutes: 10})
}

func runTime(k *labkit.Kit, a Args) int {
	objects := []string{vendor + ".92.1.5.0", vendor + ".92.1.17.0", vendor + ".92.1.18.0", vendor + ".92.2.1.4.0",
		vendor + ".92.2.2.2.0", vendor + ".92.2.2.3.0", vendor + ".92.2.2.4.0", vendor + ".92.2.2.5.0", vendor + ".92.2.2.8.0"}
	spec := labkit.Spec{Objects: objects}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	state := func() labkit.J { return k.Post("/api/system/status", nil).J("time") }
	running := func() []string {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Say("  running configuration: fetch failed: " + err.Error())
			return nil
		}
		var out []string
		for _, l := range strings.Split(t, "\n") {
			if l = strings.TrimRight(l, " \r"); l != "" {
				out = append(out, maskKeyLine(l))
			}
		}
		return out
	}
	base := running()
	diff := func() string {
		now := running()
		if now == nil || base == nil {
			return "?"
		}
		return lineDiff(base, now)
	}
	was := state()
	k.Say("read before: " + was.String())
	servers := func(t labkit.J) map[string]labkit.J {
		out := map[string]labkit.J{}
		for _, s := range t.G("servers").L() {
			out[s.G("address").S()] = s
		}
		return out
	}
	post := func(path string, body labkit.M, what string) labkit.Reply {
		r := k.Post(path, body)
		d := r.Error()
		if d == "" && r.J("via").S() != "" {
			d = "via " + via(r)
		}
		k.Check(what, r.HTTPOK, d)
		return r
	}

	type change struct {
		name  string
		body  labkit.M
		reads func(t labkit.J) bool
		back  labkit.M
	}
	sn := func(t labkit.J, key string) labkit.J { return t.G("sntp", key) }
	changes := []change{
		{"clock source: the switch's own clock", labkit.M{"setting": "source", "on": false},
			func(t labkit.J) bool { return t.G("method").Eq("none") }, labkit.M{"setting": "source", "on": was.G("method").Eq("sntp")}},
		{"set from a browser on", labkit.M{"setting": "pcClock", "on": true},
			func(t labkit.J) bool { return t.G("pcClock").IsTrue() }, labkit.M{"setting": "pcClock", "on": was.G("pcClock").B()}},
		{"time zone from DHCP on", labkit.M{"setting": "dhcpZone", "on": true},
			func(t labkit.J) bool { return t.G("dhcpZone").IsTrue() }, labkit.M{"setting": "dhcpZone", "on": was.G("dhcpZone").B()}},
		{"unicast polling off", labkit.M{"setting": "poll", "on": false},
			func(t labkit.J) bool { return sn(t, "poll").IsFalse() }, labkit.M{"setting": "poll", "on": sn(was, "poll").B()}},
		{"poll interval 600 s", labkit.M{"setting": "interval", "value": 600},
			func(t labkit.J) bool { return sn(t, "pollIntervalSec").Eq(600) }, labkit.M{"setting": "interval", "value": sn(was, "pollIntervalSec").V}},
		{"IPv4 multicast client on", labkit.M{"setting": "broadcast", "ipv4": true, "ipv6": false},
			func(t labkit.J) bool { return sn(t, "broadcast").Eq("ipv4") }, nil},
		{"IPv6 multicast client on too", labkit.M{"setting": "broadcast", "ipv4": true, "ipv6": true},
			func(t labkit.J) bool { return sn(t, "broadcast").Eq("both") }, nil},
		{"IPv6 anycast client on", labkit.M{"setting": "anycast", "ipv4": false, "ipv6": true},
			func(t labkit.J) bool { return sn(t, "anycast").Eq("ipv6") }, nil},
		{"SNTP authentication on", labkit.M{"setting": "auth", "on": true},
			func(t labkit.J) bool { return sn(t, "auth").IsTrue() }, labkit.M{"setting": "auth", "on": sn(was, "auth").B()}},
	}
	mode := func(m string) labkit.M {
		v := sn(was, m).S()
		return labkit.M{"setting": m, "ipv4": v == "both" || v == "ipv4", "ipv6": v == "both" || v == "ipv6"}
	}
	for _, c := range changes {
		k.Section(c.name, func() error {
			post("/api/system/time", c.body, "the switch took it")
			now := state()
			k.Check("it reads back", c.reads(now), now.G("sntp").String())
			k.Say("  running configuration: " + diff())
			if c.back != nil {
				post("/api/system/time", c.back, "put back")
			}
			return nil
		})
	}
	k.Section("multicast and anycast clients put back", func() error {
		post("/api/system/time", mode("broadcast"), "broadcast put back")
		post("/api/system/time", mode("anycast"), "anycast put back")
		return nil
	})

	const keyID = 4242
	const testServer = "192.0.2.11"
	secret := make([]byte, 8)
	_, _ = rand.Read(secret)
	k.Section("an authentication key and a server that uses it", func() error {
		post("/api/system/sntp/key/add", labkit.M{"id": keyID, "key": "Lab-" + hex.EncodeToString(secret), "algorithm": "sha1", "trusted": true}, "add key 4242, SHA-1, trusted")
		key, found := state().G("sntp", "keys").Find(func(j labkit.J) bool { return j.G("id").Eq(keyID) })
		k.Check("key 4242 is listed, trusted, SHA-1", found && key.G("trusted").IsTrue() && key.G("algorithm").Eq("sha1"), key.String())
		k.Say("  running configuration: " + diff())
		post("/api/system/sntp/key/trust", labkit.M{"id": keyID, "trusted": false}, "stop trusting it")
		key, _ = state().G("sntp", "keys").Find(func(j labkit.J) bool { return j.G("id").Eq(keyID) })
		k.Check("it reads untrusted", key.G("trusted").IsFalse(), key.String())
		post("/api/system/sntp/server/add", labkit.M{"address": testServer, "keyId": keyID}, "add "+testServer+" with key 4242")
		s := servers(state())[testServer]
		k.Check("it reads polled, key 4242", s.G("polled").IsTrue() && s.G("keyId").Eq(keyID), s.String())
		k.Say("  running configuration: " + diff())
		r := k.Post("/api/system/sntp/key/delete", labkit.M{"id": keyID})
		k.Check("removing a key a server uses is refused", !r.HTTPOK && strings.Contains(r.Error(), testServer), r.Error())
		post("/api/system/sntp/server/set", labkit.M{"address": testServer, "polled": false, "keyId": 0}, "the server not polled, no key")
		s = servers(state())[testServer]
		k.Check("it reads not polled, key 0", s.G("polled").IsFalse() && s.G("keyId").Eq(0), s.String())
		post("/api/system/sntp/server/set", labkit.M{"address": testServer, "keyId": keyID}, "its key set again on its own")
		s = servers(state())[testServer]
		k.Check("it reads key 4242", s.G("keyId").Eq(keyID), s.String())
		k.Say("  running configuration: " + diff())
		post("/api/system/sntp/server/delete", labkit.M{"address": testServer}, "remove "+testServer)
		post("/api/system/sntp/key/delete", labkit.M{"id": keyID}, "remove key 4242")
		_, found = state().G("sntp", "keys").Find(func(j labkit.J) bool { return j.G("id").Eq(keyID) })
		k.Check("key 4242 is gone", !found)
		return nil
	})

	k.Section("default servers put back", func() error {
		orig := servers(was)
		post("/api/system/sntp/server/add", labkit.M{"address": "192.0.2.12"}, "add 192.0.2.12")
		post("/api/system/sntp/restore-defaults", labkit.M{}, "restore the default servers")
		labkit.Wait(3 * time.Second)
		now := servers(state())
		_, still := now["192.0.2.12"]
		k.Check("192.0.2.12 is gone", !still)
		var missing []string
		for a := range orig {
			if _, ok := now[a]; !ok {
				missing = append(missing, a)
			}
		}
		sort.Strings(missing)
		k.Check("every server the switch had is there", len(missing) == 0, strings.Join(missing, ", "))
		for _, a := range missing {
			post("/api/system/sntp/server/add", labkit.M{"address": a}, "put "+a+" back")
		}
		var added []string
		for a := range now {
			if _, ok := orig[a]; !ok {
				added = append(added, a)
			}
		}
		if len(added) > 0 {
			k.Say("  the defaults include servers the switch did not have: " + strings.Join(added, ", ") + "; removing them")
			for _, a := range added {
				post("/api/system/sntp/server/delete", labkit.M{"address": a}, "remove "+a)
			}
		}
		return nil
	})

	final := k.PutBackChanged(before, spec)
	k.Check("every setting reads as it did before", len(final) == 0, strings.Join(final, " | "))
	// Other lab tests may run against the same switch at the same time; only
	// time and SNTP lines (and the "!" a key leaves) are this test's.
	end := "?"
	if now := running(); now != nil && base != nil {
		var mine, other []string
		for _, l := range lineChanges(base, now) {
			if timeLine(l) {
				mine = append(mine, l)
			} else {
				other = append(other, l)
			}
		}
		if len(other) > 0 {
			k.Say("  running configuration lines this test never writes changed too (another test?): " + labkit.JSON(other))
		}
		end = "no change"
		if len(mine) > 0 {
			end = labkit.JSON(mine)
		}
	}
	k.Check("the running configuration is as it was", end == "no change", end)
	k.Say("read after: " + state().String())
	if len(final) == 0 && end == "no change" {
		k.Say("RESTORED OK")
	} else {
		k.Say("NOT RESTORED")
	}
	return k.Finish("", true, "")
}

// timeLine says whether a running-configuration diff line belongs to the
// settings this test writes.
func timeLine(l string) bool {
	l = strings.TrimLeft(l, "+-")
	return l == "!" || strings.Contains(l, "clock") || strings.Contains(l, "sntp") ||
		strings.Contains(l, "rlSntp") || strings.Contains(l, "rlTime")
}

// maskKeyLine hides an SNTP authentication key's value in a configuration
// line ("[encrypted] sntp authentication-key <n> <alg> <key>").
func maskKeyLine(l string) string {
	if i := strings.Index(l, "authentication-key"); i >= 0 {
		f := strings.Fields(l[i:])
		if len(f) > 3 {
			return l[:i] + strings.Join(f[:3], " ") + " ****"
		}
	}
	return l
}

// lineDiff is the lines added (+) and dropped (-) from a to b, or "no change".
func lineDiff(a, b []string) string {
	out := lineChanges(a, b)
	if len(out) == 0 {
		return "no change"
	}
	return labkit.JSON(out)
}

// lineChanges is the lines added (+) and dropped (-) from a to b.
func lineChanges(a, b []string) []string {
	in := func(l []string) map[string]int {
		m := map[string]int{}
		for _, x := range l {
			m[x]++
		}
		return m
	}
	ma, mb := in(a), in(b)
	var out []string
	for _, x := range b {
		if ma[x] > 0 {
			ma[x]--
			continue
		}
		out = append(out, "+"+strings.TrimSpace(x))
	}
	ma = in(a)
	for _, x := range a {
		if mb[x] > 0 {
			mb[x]--
			continue
		}
		out = append(out, "-"+strings.TrimSpace(x))
	}
	return out
}
