package labtests

import (
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The PoE settings and the LLDP-MED network policies, through the app's
// routes. Everything is put back exactly as it was read. Nothing is saved
// to startup and nothing restarts.
//
//  1. Read the PoE settings, the voice mode, the policies and what ports send.
//  2. PoE: the warning threshold down 5 %, then back; older devices flipped,
//     then back; the power limit to port limit (or class limit when it is
//     already port limit), then back. Powered devices keep their power: the
//     budget is far from used.
//  3. The voice mode flipped, then back. While it is manual for a second,
//     phones may hear no voice policy.
//  4. A network policy for video conferencing made on the highest free
//     number (the switch takes 1 to 32) with the test port only (gi1/0/4 by
//     default), read back; its VLAN changed; then deleted. Not voice: the
//     switch takes no voice policy by hand while voice is automatic.
//
// Before the snapshot, a policy that an earlier run made and could not
// delete (video conferencing, priority 4, DSCP 34, on the test port alone)
// is deleted.
func init() {
	register(Test{Name: "phonepower", Usage: "[--port=<ifIndex>]", Run: runPhonepower})
}

const (
	rlPse        = vendor + ".108.2.1"
	pse          = "1.3.6.1.2.1.105.1.3.1.1"
	medPolicy    = vendor + ".110.1.2.1.1"
	medVoiceMode = vendor + ".110.1.2.2.0"
	maxPolicy    = 32
)

func runPhonepower(k *labkit.Kit, a Args) int {
	port := 4
	if n, err := strconv.Atoi(a.Flags["port"]); err == nil {
		port = n
	}
	spec := labkit.Spec{Objects: []string{medVoiceMode, rlPse + ".6.1", rlPse + ".7.1", rlPse + ".9.1", rlPse + ".10.1", pse + ".5.1"},
		Tables: []string{medPolicy}}
	k.RefuseIfAppRunning("")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	isLeftover := func(q labkit.J) bool {
		return q.G("app").S() == "videoconferencing" && q.G("priority").Eq(4) && q.G("dscp").Eq(34) &&
			q.G("ports").Len() == 1 && q.G("ports", "0").Eq(port)
	}
	st0 := k.Post("/api/phonepower/status", nil)
	for _, x := range st0.J("policies").L() {
		if !isLeftover(x) {
			continue
		}
		d := k.Post("/api/phonepower/policy/delete", labkit.M{"number": x.G("number").V})
		k.Check("policy "+x.G("number").S()+" left by an earlier run deleted", d.HTTPOK, detail(d))
		k.Say("  taken as: " + via(d))
	}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}

	// ---- 1. read
	r0 := k.Post("/api/phonepower/status", nil)
	if !k.Check("read PoE settings, voice mode and policies", r0.HTTPOK && r0.J("poe").IsArr() && r0.J("policies").IsArr(), r0.Error()) {
		return k.Finish("", true, "")
	}
	k.Say("  poe: " + r0.J("poe").String())
	k.Say("  voice from the voice VLAN: " + r0.J("voiceAuto").S() + "; policies: " + r0.J("policies").String())
	var sends []string
	for _, x := range r0.J("advertised").L() {
		s := x.G("port").S() + " " + x.G("app").S() + " vlan " + x.G("vlan").S() + " pri " + x.G("priority").S() + " dscp " + x.G("dscp").S()
		if x.G("tagged").B() {
			s += " tagged"
		}
		sends = append(sends, s)
	}
	k.Say("  ports send: " + strings.Join(sends, "; "))
	g0 := r0.J("poe", "0")

	// ---- 2. PoE
	if g0.Nil() {
		k.Say("  No PoE group: the PoE steps are skipped.")
	} else {
		k.Section("PoE settings", func() error {
			step := func(what string, change, back labkit.M) {
				change["group"], back["group"] = g0.G("group").V, g0.G("group").V
				x := k.Post("/api/phonepower/poe", change)
				k.Check(what+" set", x.HTTPOK, detail(x))
				k.Say("  taken as: " + via(x))
				y := k.Post("/api/phonepower/poe", back)
				k.Check(what+" put back", y.HTTPOK, detail(y))
			}
			if th := g0.G("thresholdPct"); !th.Nil() {
				n := th.I()
				step("warning threshold "+itoa(n-5)+" %", labkit.M{"thresholdPct": n - 5}, labkit.M{"thresholdPct": n})
			}
			if lg := g0.G("legacy"); !lg.Nil() {
				was := lg.B()
				step("older devices "+onOff(!was), labkit.M{"legacy": !was}, labkit.M{"legacy": was})
			}
			if m := g0.G("mode").S(); m != "" {
				other := "port"
				if m == "port" {
					other = "class"
				}
				step("power limit "+other, labkit.M{"mode": other}, labkit.M{"mode": m})
			}
			st := k.Post("/api/phonepower/status", nil)
			k.Say("  after: " + st.J("poe", "0").String())
			return nil
		})
	}

	// ---- 3. voice mode
	if va := r0.J("voiceAuto"); !va.Nil() {
		was := va.B()
		k.Section("voice policy mode", func() error {
			mode := "manual"
			if !was {
				mode = "auto"
			}
			x := k.Post("/api/phonepower/voice-auto", labkit.M{"auto": !was})
			k.Check("voice mode "+mode, x.HTTPOK && x.J("voiceAuto").Eq(!was), detail(x))
			y := k.Post("/api/phonepower/voice-auto", labkit.M{"auto": was})
			k.Check("voice mode put back", y.HTTPOK && y.J("voiceAuto").Eq(was), detail(y))
			return nil
		})
	}

	// ---- 4. a network policy
	used := map[int]bool{}
	for _, x := range r0.J("policies").L() {
		used[x.G("number").I()] = true
	}
	number := maxPolicy
	for used[number] {
		number--
	}
	k.Section("network policy "+itoa(number)+" on port "+itoa(port), func() error {
		pol := labkit.M{"number": number, "app": "videoconferencing", "vlan": 0, "priority": 4, "dscp": 34, "tagged": false, "ports": []any{port}}
		x := k.Post("/api/phonepower/policy", pol)
		k.Check("policy made", x.HTTPOK, detail(x))
		k.Say("  taken as: " + via(x))
		st := k.Post("/api/phonepower/status", nil)
		got, found := st.J("policies").Find(func(q labkit.J) bool { return q.G("number").I() == number })
		k.Say("  read back: " + got.String())
		k.Check("it reads back with port "+itoa(port), found && got.G("ports").Len() == 1 && got.G("ports", "0").Eq(port))
		if found {
			ch := labkit.M{}
			for key, v := range pol {
				ch[key] = v
			}
			ch["tagged"], ch["vlan"] = true, 4000
			c := k.Post("/api/phonepower/policy/change", ch)
			k.Check("policy changed to tagged VLAN 4000", c.HTTPOK, detail(c))
			k.Say("  taken as: " + via(c))
		}
		d := k.Post("/api/phonepower/policy/delete", labkit.M{"number": number})
		k.Check("policy deleted", d.HTTPOK, detail(d))
		k.Say("  taken as: " + via(d))
		return nil
	})

	// ---- put back: a policy row left behind is deleted; values are set as they were.
	if now, err := k.Snapshot(spec); err == nil {
		if diffs := labkit.Differences(before, now); len(diffs) > 0 {
			k.Say("  differences before put-back: " + strings.Join(diffs, " | "))
			done := map[string]bool{}
			for _, d := range diffs {
				o, _, _ := strings.Cut(d, ":")
				if _, was := before[o]; !was && strings.HasPrefix(o, medPolicy+".") {
					n := o[strings.LastIndex(o, ".")+1:]
					if !done[n] {
						done[n] = true
						num, _ := strconv.Atoi(n)
						k.Post("/api/phonepower/policy/delete", labkit.M{"number": num})
					}
				}
			}
		}
	}
	return finishRestored(k, k.PutBackChanged(before, spec))
}

// finishRestored checks nothing differs and finishes with RESTORED OK or NOT RESTORED.
func finishRestored(k *labkit.Kit, final []string) int {
	k.Check("every value read as it did before", len(final) == 0, strings.Join(final, " | "))
	if len(final) == 0 {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", true, "")
}
