package labtests

import (
	"regexp"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// A capture point (/api/opc/*) made, changed, started, stopped and
// deleted; and the switch pointed at this app's syslog receiver and taken
// off again (or the other way round when it already sends here).
func init() {
	register(Test{Name: "capture-syslog", Run: runCaptureSyslog})
	register(Test{Name: "system", Run: runSystem})
}

func runCaptureSyslog(k *labkit.Kit, a Args) int {
	const name = "sbs-test"
	k.RefuseIfAppRunning("")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	restored := true
	capture := func() (labkit.J, bool) {
		return k.Post("/api/opc/list", nil).J("captures").Find(func(c labkit.J) bool { return c.G("name").S() == name })
	}
	k.Section("capture point "+name, func() error {
		l0 := k.Post("/api/opc/list", nil)
		if !k.Check("read the capture points", l0.HTTPOK && l0.J("captures").IsArr(), l0.Error()) {
			return nil
		}
		if l0.J("captures").Some(func(c labkit.J) bool { return c.G("name").S() == name }) {
			k.Say("SKIP: a capture point named " + name + " is already there")
			return nil
		}
		mk := k.Post("/api/opc/configure", labkit.M{"name": name, "bufferType": "linear", "filter": "any", "bufferSizeMb": 2, "limitPackets": 1000, "direction": "both"})
		k.Check("made it", mk.HTTPOK && mk.J("ok").IsTrue(), mk.Error())
		c, found := capture()
		// The packet limit is taken but reads 0 on .253 (4.1.9.92, 6 Dec
		// 2026), so it is only reported.
		k.Check("it reads back, linear, 2 MB", found && c.G("bufferTypeText").S() == "linear" && c.G("bufferSize").N() == 2, c.String())
		k.Say("  packet limit 1000 reads " + c.G("limitPackets").S())
		ch := k.Post("/api/opc/configure", labkit.M{"name": name, "existing": true, "bufferType": "circular", "filter": "any", "bufferSizeMb": 4, "direction": "in"})
		k.Check("changed it (existing, circular, 4 MB, inbound only)", ch.HTTPOK && ch.J("ok").IsTrue(), ch.Error())
		c, found = capture()
		k.Check("the change reads back", found && c.G("bufferTypeText").S() == "circular" && c.G("bufferSize").N() == 4, c.String())
		said := func(r labkit.Reply) string {
			if r.HTTPOK {
				return "accepted"
			}
			return r.Error()
		}
		st := k.Post("/api/opc/action", labkit.M{"name": name, "action": "start"})
		k.Say("  start: " + said(st))
		sp := k.Post("/api/opc/action", labkit.M{"name": name, "action": "stop"})
		k.Say("  stop: " + said(sp))
		k.Check("started and stopped", st.HTTPOK && sp.HTTPOK, strings.TrimSpace(st.Error()+" "+sp.Error()))
		bad := k.Post("/api/opc/action", labkit.M{"name": name, "action": "pause"})
		k.Check("an unknown action is refused with 400", bad.Status == 400, bad.Error())
		del := k.Post("/api/opc/delete", labkit.M{"name": name})
		k.Check("deleted it", del.HTTPOK && del.J("ok").IsTrue(), del.Error())
		if _, left := capture(); !k.Check("it is gone", !left) {
			restored = false
		}
		return nil
	})

	k.Section("syslog to this app", func() error {
		c0 := k.Post("/api/syslog/collectors", nil)
		if !k.Check("read the syslog collectors", c0.HTTPOK && c0.J("collectors").IsArr(), c0.Error()) {
			return nil
		}
		var list []string
		for _, c := range c0.J("collectors").L() {
			list = append(list, c.G("table").S()+" "+c.G("index").S()+" "+c.G("address").S())
		}
		k.Say("  this app: " + c0.J("ourAddress").S() + "; collectors " + strings.Join(list, ", "))
		removeOurs := func(m labkit.J) {
			rm := k.Post("/api/syslog/remove", labkit.M{"index": m.G("index").V, "table": m.G("table").V})
			k.Check("removed the collector for this app ("+m.G("table").S()+" "+m.G("index").S()+")",
				rm.HTTPOK && rm.J("removed").S() == m.G("index").S() && rm.J("table").Eq(m.G("table").V), detail(rm))
		}
		addOurs := func(severity any) {
			add := k.Post("/api/syslog/configure", labkit.M{"severity": severity})
			k.Check("pointed the switch at this app", add.HTTPOK && !add.J("index").Nil(), detail(add))
		}
		if c0.J("configured").B() {
			// Already sending here: take every row for this app off, then put one back.
			for _, m := range c0.J("collectors").L() {
				if m.G("address").S() == c0.J("ourAddress").S() {
					removeOurs(m)
				}
			}
			c1 := k.Post("/api/syslog/collectors", nil)
			k.Check("none is left for this app", c1.HTTPOK && !c1.J("configured").B(), c1.J("matching").String())
			sev := any(4)
			if !c0.J("matching", "severity").Nil() {
				sev = c0.J("matching", "severity").V
			}
			addOurs(sev)
			c2 := k.Post("/api/syslog/collectors", nil)
			if !k.Check("the switch sends to this app again", c2.HTTPOK && c2.J("configured").B(), c2.J("matching").String()) {
				restored = false
			}
		} else {
			addOurs(4)
			c1 := k.Post("/api/syslog/collectors", nil)
			k.Check("the collector reads back", c1.HTTPOK && c1.J("configured").B(), c1.J("matching").String())
			if !c1.J("matching").B() {
				restored = false
				return nil
			}
			removeOurs(c1.J("matching"))
			c2 := k.Post("/api/syslog/collectors", nil)
			if !k.Check("it is gone", c2.HTTPOK && !c2.J("configured").B(), c2.J("matching").String()) {
				restored = false
			}
		}
		none := k.Post("/api/syslog/remove", labkit.M{})
		k.Check("no index is refused with 400", none.Status == 400, none.Error())
		return nil
	})
	if restored {
		k.Say("RESTORED OK")
	} else {
		k.Say("NOT RESTORED")
	}
	return k.Finish("", true, "")
}

// The System panel's writes (/api/system/*). Every change is put back.
//
//  1. Reads the clock, SNTP, users and management access.
//  2. Sets the time zone to +01:30 "TST", checks, and puts it back.
//  3. Turns SNTP off and on again (or on and off, if it was off), then adds
//     time server 192.0.2.11 (TEST-NET, never answers) and removes it.
//  4. Sets the clock to this computer's time in the switch's time zone and
//     checks it reads back within a minute.
//  5. Checks that the only admin can be neither deleted nor demoted.
//  6. Turns Telnet on and off again (or off and on, if it was on).
func runSystem(k *labkit.Kit, a Args) int {
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	status := func() labkit.Reply { return k.Post("/api/system/status", nil) }
	sameOffset := func(x, y labkit.J) bool { return strings.TrimPrefix(x.S(), "+") == strings.TrimPrefix(y.S(), "+") }
	st0 := status()
	if !k.Check("read the system settings", st0.HTTPOK && st0.J("time").B(), st0.Error()) {
		return k.Finish("", true, "")
	}
	t0, a0 := st0.J("time"), st0.J("access")
	admins := func(r labkit.Reply) []labkit.J {
		var out []labkit.J
		for _, u := range r.J("users", "list").L() {
			if u.G("privilege").Eq(15) {
				out = append(out, u)
			}
		}
		return out
	}
	k.Say("  clock " + t0.G("now").S() + " (" + t0.G("clock").S() + "), zone " + t0.G("zoneOffset").S() + " " + t0.G("zoneCode").S() +
		", SNTP " + onOff(t0.G("sntp", "unicast").B()) + " with " + itoa(t0.G("servers").Len()) + " servers")
	k.Say("  " + itoa(st0.J("users", "list").Len()) + " local users, " + itoa(len(admins(st0))) + " admin(s)")
	k.Say("  SSH " + a0.G("ssh").S() + ", Telnet " + a0.G("telnet").S() + ", HTTPS " + a0.G("https").S() + ", HTTP " + a0.G("http").S())

	// ---- 2. time zone
	{
		r := k.Post("/api/system/timezone", labkit.M{"offset": "+01:30", "code": "TST"})
		s := status()
		d := r.Error()
		if d == "" {
			d = "reads " + s.J("time", "zoneOffset").S() + " " + s.J("time", "zoneCode").S() + ", total offset " + s.J("time", "totalOffsetSec").S() + " s"
		}
		k.Check("set the time zone to +01:30 TST", r.HTTPOK && regexp.MustCompile(`^\+?01:30$`).MatchString(s.J("time", "zoneOffset").S()) && s.J("time", "zoneCode").S() == "TST", d)
		off := t0.G("zoneOffset").S()
		if !regexp.MustCompile(`^[+-]`).MatchString(off) {
			off = "+" + off
		}
		back := k.Post("/api/system/timezone", labkit.M{"offset": off, "code": t0.G("zoneCode").S()})
		s2 := status()
		d = back.Error()
		if d == "" {
			d = "reads " + s2.J("time", "zoneOffset").S() + " " + s2.J("time", "zoneCode").S()
		}
		k.Check("put the time zone back", back.HTTPOK && sameOffset(s2.J("time", "zoneOffset"), t0.G("zoneOffset")) && s2.J("time", "zoneCode").S() == t0.G("zoneCode").S(), d)
	}

	// ---- 3. SNTP on/off
	{
		was := t0.G("sntp", "unicast").B()
		r := k.Post("/api/system/sntp", labkit.M{"on": !was})
		s := status()
		d := r.Error()
		if d == "" {
			d = "reads " + s.J("time", "sntp", "unicast").S()
		}
		k.Check("turn SNTP "+onOff(!was), r.HTTPOK && s.J("time", "sntp", "unicast").Eq(!was), d)
		back := k.Post("/api/system/sntp", labkit.M{"on": was})
		s2 := status()
		d = back.Error()
		if d == "" {
			d = "reads " + s2.J("time", "sntp", "unicast").S()
		}
		k.Check("turn SNTP "+onOff(was)+" again", back.HTTPOK && s2.J("time", "sntp", "unicast").Eq(was), d)
	}

	// ---- 3b. a time server added and removed
	{
		const addr = "192.0.2.11" // TEST-NET: never answers
		list := func(r labkit.Reply) []string {
			var out []string
			for _, v := range r.J("time", "servers").L() {
				out = append(out, v.G("address").S())
			}
			return out
		}
		has := func(l []string, s string) bool {
			for _, x := range l {
				if x == s {
					return true
				}
			}
			return false
		}
		if has(list(st0), addr) {
			k.Say("SKIP adding a time server: " + addr + " is already one")
		} else {
			r := k.Post("/api/system/sntp/server/add", labkit.M{"address": addr})
			s := status()
			row, found := s.J("time", "servers").Find(func(v labkit.J) bool { return v.G("address").S() == addr })
			label := "add time server " + addr
			if r.J("via").B() {
				label += " (via " + r.J("via").S() + ")"
			}
			d := r.Error()
			if d == "" {
				d = "it does not read back"
			}
			k.Check(label, r.HTTPOK && found && row.G("polled").IsTrue(), d)
			back := k.Post("/api/system/sntp/server/delete", labkit.M{"address": addr})
			s2 := status()
			d = back.Error()
			if d == "" {
				d = "it still reads back"
			}
			k.Check("remove time server "+addr, back.HTTPOK && !has(list(s2), addr), d)
			k.Check("the time servers are as they were", labkit.JSON(list(s2)) == labkit.JSON(list(st0)), strings.Join(list(s2), ", "))
		}
	}

	// ---- 4. clock
	{
		local := time.Now().UTC().Add(time.Duration(t0.G("totalOffsetSec").N()) * time.Second).Format("2006-01-02 15:04:05")
		r := k.Post("/api/system/clock", labkit.M{"local": local})
		s := status()
		got, err1 := time.Parse("2006-01-02 15:04:05", s.J("time", "now").S())
		sent, _ := time.Parse("2006-01-02 15:04:05", local)
		diff := got.Sub(sent)
		if diff < 0 {
			diff = -diff
		}
		d := r.Error()
		if d == "" {
			d = "sent " + local + ", reads " + s.J("time", "now").S() + " (" + s.J("time", "clock").S() + ")"
		}
		k.Check("set the clock to this computer's time", r.HTTPOK && err1 == nil && diff < time.Minute, d)
	}

	// ---- 5. users: the only-admin guard
	if ad := admins(st0); len(ad) == 1 {
		name := ad[0].G("name").S()
		g := k.Post("/api/system/user/delete", labkit.M{"name": name})
		g2 := k.Post("/api/system/user/privilege", labkit.M{"name": name, "privilege": 1})
		s := status()
		u, found := s.J("users", "list").Find(func(x labkit.J) bool { return x.G("name").S() == name })
		d := g.Error()
		if d == "" {
			d = "it was accepted"
		}
		k.Check("the only admin can be neither deleted nor demoted", !g.HTTPOK && !g2.HTTPOK && found && u.G("privilege").Eq(15), d)
	} else {
		k.Sayf("SKIP the only-admin guard: the switch has %d admins", len(ad))
	}

	// ---- 6. a management service
	{
		was := a0.G("telnet").B()
		r := k.Post("/api/system/service", labkit.M{"service": "telnet", "on": !was})
		s := status()
		d := r.Error()
		if d == "" {
			d = "reads " + s.J("access", "telnet").S()
		}
		k.Check("turn Telnet "+onOff(!was), r.HTTPOK && s.J("access", "telnet").Eq(!was), d)
		back := k.Post("/api/system/service", labkit.M{"service": "telnet", "on": was})
		s2 := status()
		d = back.Error()
		if d == "" {
			d = "reads " + s2.J("access", "telnet").S()
		}
		k.Check("turn Telnet "+onOff(was)+" again", back.HTTPOK && s2.J("access", "telnet").Eq(was), d)
	}

	// ---- the end state
	s := status()
	same := sameOffset(s.J("time", "zoneOffset"), t0.G("zoneOffset")) && s.J("time", "sntp", "unicast").Eq(t0.G("sntp", "unicast").V) &&
		s.J("users", "list").Len() == st0.J("users", "list").Len()
	for _, key := range []string{"ssh", "telnet", "https", "http"} {
		same = same && s.J("access", key).Eq(a0.G(key).V)
	}
	k.Check("everything is as it was at the start", same)
	return k.Finish("", true, "")
}
