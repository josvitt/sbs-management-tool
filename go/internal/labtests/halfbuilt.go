package labtests

import (
	"encoding/hex"
	"regexp"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// Summer time and the management access list. Every change is put back,
// and nothing is saved to startup.
//
//  1. Summer time: the EU rule, the US rule and a rule of its own, each read
//     back over SNMP and as the switch's own configuration line, then off,
//     then put back as it was.
//  2. Management access list "sbst-test": adds an IPv4, an IPv6, a port and
//     a deny rule; checks the list is refused as the list in use while it
//     would shut this app out; adds a permit-everything rule; puts the list
//     in use behind a reboot scheduled 20 minutes out (cancelled as soon as
//     the list is out of use again, so a lock-out undoes itself); checks a
//     rule that would shut the app out cannot be removed from the list in
//     use; takes it out of use; removes a rule; deletes the list.
func init() {
	register(Test{Name: "halfbuilt", Run: runHalfbuilt})
}

func linesOf(text string, re *regexp.Regexp) []string {
	out := []string{}
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); re.MatchString(l) {
			out = append(out, l)
		}
	}
	return out
}

func runHalfbuilt(k *labkit.Kit, a Args) int {
	k.RefuseIfAppRunning("it holds the TFTP port")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	finish := func(restored bool) int {
		if restored {
			return k.Finish("RESTORED OK", true, "")
		}
		return k.Finish("NOT RESTORED", false, "")
	}
	status := func() labkit.Reply { return k.Post("/api/system/status", nil) }
	running := func() string {
		for i := 0; i < 2; i++ {
			t, err := k.FetchConfig("running", 30*time.Second)
			if err == nil {
				return t
			}
			k.Say("  reading running stalled; once more")
			labkit.Wait(3 * time.Second)
		}
		return ""
	}
	clock := regexp.MustCompile(`^clock summer-time`)
	mng := regexp.MustCompile(`^management |^(permit|deny) (ip-source|service|GigabitEthernet|gi)`)
	accessClass := regexp.MustCompile(`^management access-class`)

	st0 := status()
	if !k.Check("read the system settings", st0.HTTPOK && st0.J("time").B(), st0.Error()) {
		return finish(false)
	}
	run0 := running()
	dst0 := st0.J("time", "dst")
	k.Say("  summer time: " + dst0.String() + "; running " + labkit.JSON(linesOf(run0, clock)))
	ma := st0.J("access", "mgmtAcl")
	k.Say("  management list: " + labkit.JSON(labkit.M{"enabled": ma.G("enabled").V, "active": ma.G("active").V, "rules": ma.G("rules").Len()}))

	// ---- 0. per-VLAN spanning tree, read only. If a per-VLAN priority or
	// cost was set on the switch's own web page, its rows show here byte for
	// byte, to encode the SNMP write from.
	for _, t := range [][2]string{{"rlBrgPvstVlanTable", vendor + ".57.9.1"}, {"rlBrgPvstPortTable", vendor + ".57.9.3"}, {"rldot1sMstpInstanceTable", vendor + ".57.6.1"}} {
		rows, _ := k.Walk(t[1])
		if len(rows) > 201 {
			rows = rows[:201]
		}
		k.Say("  " + t[0] + ": " + itoa(len(rows)) + " value(s)")
		for i, vb := range rows {
			if i == 60 {
				break
			}
			v := labkit.Str(vb.Value)
			if b, ok := vb.Value.([]byte); ok {
				v = hex.EncodeToString(b)
			}
			k.Say("    " + strings.TrimPrefix(vb.OID, t[1]+".") + " = " + v + " (type " + itoa(vb.Type) + ")")
		}
	}
	k.Say("  spanning tree lines: " + labkit.JSON(linesOf(run0, regexp.MustCompile(`spanning-tree`))))

	// ---- 1. summer time
	sameDay := func(x labkit.J, w labkit.M) bool {
		if x.Nil() {
			return false
		}
		for _, key := range []string{"week", "day", "month", "time"} {
			if !x.G(key).Eq(w[key]) {
				return false
			}
		}
		return true
	}
	cs := labkit.M{"week": 2, "day": 1, "month": 4, "time": "01:30"}
	ce := labkit.M{"week": 6, "day": 7, "month": 9, "time": "23:15"}
	rules := []struct {
		label string
		body  labkit.M
		want  func(d labkit.J) bool
	}{
		{"EU rule", labkit.M{"on": true, "preset": "eu", "offsetMin": 60, "code": "TST"}, func(d labkit.J) bool { return d.G("rule", "preset").S() == "eu" }},
		{"US rule", labkit.M{"on": true, "preset": "usa", "offsetMin": 60, "code": "TST"}, func(d labkit.J) bool { return d.G("rule", "preset").S() == "usa" }},
		{"own rule", labkit.M{"on": true, "offsetMin": 45, "code": "TST", "start": cs, "end": ce}, func(d labkit.J) bool {
			return d.G("rule", "preset").S() == "custom" && sameDay(d.G("rule", "start"), cs) && sameDay(d.G("rule", "end"), ce) && d.G("offsetMin").Eq(45)
		}},
	}
	for _, r := range rules {
		x := k.Post("/api/system/summer-time", r.body)
		s := status()
		cfg := linesOf(running(), clock)
		vv := x.J("via").S()
		if vv == "" {
			vv = "?"
		}
		k.Check("summer time: "+r.label, x.HTTPOK && r.want(s.J("time", "dst")), x.Error()+" reads "+s.J("time", "dst", "rule").String()+", via "+vv+"; the switch shows "+labkit.JSON(cfg))
	}
	{
		x := k.Post("/api/system/summer-time", labkit.M{"on": false})
		s := status()
		cfg := linesOf(running(), clock)
		k.Check("summer time off", x.HTTPOK && s.J("time", "dst", "mode").S() == "none" && len(cfg) == 0, x.Error()+" the switch shows "+labkit.JSON(cfg))
	}
	if dst0.G("mode").S() == "recurring" && dst0.G("rule").B() {
		x := k.Post("/api/system/summer-time", labkit.M{"on": true, "start": dst0.G("rule", "start").V, "end": dst0.G("rule", "end").V,
			"offsetMin": dst0.G("offsetMin").V, "code": dst0.G("code").S()})
		k.Check("summer time put back", x.HTTPOK, x.Error())
	}

	// ---- 2. management access list
	const list = "sbst-test"
	add := func(rule labkit.M) labkit.Reply {
		return k.Post("/api/system/mgmt-acl/rule/add", labkit.M{"list": list, "rule": rule})
	}
	rulesOf := func() []labkit.J {
		var out []labkit.J
		for _, r := range status().J("access", "mgmtAcl", "rules").L() {
			if r.G("list").S() == list {
				out = append(out, r)
			}
		}
		return out
	}
	stopApp := regexp.MustCompile(`stop this app`)
	scheduled := false
	k.Section("management access list "+list, func() error {
		kinds := []struct {
			label string
			rule  labkit.M
		}{
			{"IPv4 network, SNMP", labkit.M{"action": "permit", "service": "snmp", "address": "192.0.2.0/24"}},
			{"one IPv4 address, Telnet, deny", labkit.M{"action": "deny", "service": "telnet", "address": "198.51.100.7"}},
			{"IPv6 prefix, SSH", labkit.M{"action": "permit", "service": "ssh", "address": "2001:db8::/32"}},
			{"a port, HTTP", labkit.M{"action": "permit", "service": "http", "portIfIndex": 4}},
		}
		for _, kd := range kinds {
			r := add(kd.rule)
			d := r.Error()
			if d == "" {
				d = "priority " + r.J("priority").S() + " via " + r.J("via").S()
			}
			k.Check("add rule: "+kd.label, r.HTTPOK, d)
		}
		rs := rulesOf()
		var shown []any
		for _, r := range rs {
			shown = append(shown, []any{r.G("priority").V, r.G("action").V, r.G("service").V, r.G("address").V, r.G("prefix").V, r.G("portIfIndex").V})
		}
		k.Say("  read back: " + labkit.JSON(shown))
		k.Check("the rules read back as sent", len(rs) == 4 && rs[0].G("prefix").Eq(24) && rs[1].G("action").S() == "deny" &&
			rs[2].G("family").S() == "ipv6" && rs[2].G("prefix").Eq(32) && rs[3].G("portIfIndex").Eq(4))
		k.Say("  the switch shows " + labkit.JSON(linesOf(running(), mng)))

		refused := k.Post("/api/system/mgmt-acl/active", labkit.M{"list": list})
		d := refused.Error()
		if d == "" {
			d = "it was accepted"
		}
		k.Check("a list that would shut the app out is not put in use", refused.Status == 400 && stopApp.MatchString(refused.Error()), d)

		all := add(labkit.M{"action": "permit", "service": "any"})
		d = all.Error()
		if d == "" {
			d = "priority " + all.J("priority").S()
		}
		k.Check("add rule: permit everything", all.HTTPOK, d)

		sch := k.Post("/api/maint/reboot", labkit.M{"seconds": 1200})
		scheduled = k.Check("safety reboot scheduled in 20 minutes", sch.HTTPOK, sch.Error())
		if scheduled {
			on := k.Post("/api/system/mgmt-acl/active", labkit.M{"list": list})
			s := status().J("access", "mgmtAcl")
			d = on.Error()
			if d == "" {
				d = labkit.JSON(labkit.M{"enabled": s.G("enabled").V, "active": s.G("active").V})
			}
			k.Check("put the list in use", on.HTTPOK && s.G("active").S() == list && s.G("enabled").IsTrue(), d)
			k.Say("  the switch shows " + labkit.JSON(linesOf(running(), accessClass)))
			guard := k.Post("/api/system/mgmt-acl/rule/delete", labkit.M{"list": list, "priority": all.J("priority").V})
			d = guard.Error()
			if d == "" {
				d = "it was removed"
			}
			k.Check("the rule that lets the app in cannot be removed from the list in use", guard.Status == 400 && stopApp.MatchString(guard.Error()), d)
			delList := k.Post("/api/system/mgmt-acl/list/delete", labkit.M{"list": list})
			d = delList.Error()
			if d == "" {
				d = "it was deleted"
			}
			k.Check("the list in use cannot be deleted", delList.Status == 400, d)
			off := k.Post("/api/system/mgmt-acl/active", labkit.M{"list": ""})
			s2 := status().J("access", "mgmtAcl")
			cls := linesOf(running(), accessClass)
			d = off.Error()
			if d == "" {
				d = labkit.JSON(labkit.M{"enabled": s2.G("enabled").V, "active": s2.G("active").V, "cfg": cls})
			}
			k.Check("take the list out of use", off.HTTPOK && !s2.G("active").B() && len(cls) == 0, d)
			if !s2.G("active").B() {
				c := k.Post("/api/maint/reboot/cancel", labkit.M{})
				scheduled = !k.Check("safety reboot cancelled", c.HTTPOK, c.Error())
			}
		}
		del := k.Post("/api/system/mgmt-acl/rule/delete", labkit.M{"list": list, "priority": 2})
		left := false
		for _, r := range rulesOf() {
			if r.G("priority").Eq(2) {
				left = true
			}
		}
		k.Check("remove one rule", del.HTTPOK && !left, del.Error())
		return nil
	})
	gone := k.Post("/api/system/mgmt-acl/list/delete", labkit.M{"list": list})
	k.Check("delete the list", gone.HTTPOK && len(rulesOf()) == 0, gone.Error())
	// The list the switch had in use before the test, back in use.
	if was := ma.G("active").S(); ma.G("enabled").B() && was != "" && status().J("access", "mgmtAcl", "active").S() != was {
		back := k.Post("/api/system/mgmt-acl/active", labkit.M{"list": was})
		k.Check("the list in use before ("+was+") is in use again", back.HTTPOK, back.Error())
	}

	// ---- put back
	run1 := running()
	same := func(re *regexp.Regexp) bool { return labkit.JSON(linesOf(run0, re)) == labkit.JSON(linesOf(run1, re)) }
	restored := same(clock) && same(mng) && same(accessClass) && !scheduled
	if !same(clock) {
		k.Say("  summer time lines before " + labkit.JSON(linesOf(run0, clock)) + ", after " + labkit.JSON(linesOf(run1, clock)))
	}
	if !same(mng) {
		k.Say("  management lines before " + labkit.JSON(linesOf(run0, mng)) + ", after " + labkit.JSON(linesOf(run1, mng)))
	}
	if scheduled {
		k.Say("  A REBOOT IS STILL SCHEDULED: cancel it in the app or let it undo the list.")
	}
	return finish(restored)
}
