package labtests

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// stack-actions: the stack's own writes, through the app's routes
// (/api/stack/*), on a stack of two or more units. It restarts a unit and
// hands control from one unit to another and back, so it is left out of
// "all":
//
//  1. flash a unit's lights: the switch names the unit and counts the time
//     down (rlPhdPhyLedStackUnit, rlPhdPhyLedTimeRemaining);
//  2. try rlIfClearStackPortsCounters, which 4.1.9.92 refuses, and say
//     whether it still does (the app does not offer it);
//  3. renumber the standby unit from its next restart, read it back, the
//     app warns about it, then put the number back;
//     3b. number every unit automatically, read back 0 on each, a unit
//     numbered by hand while the others are on auto is refused, then every
//     unit by hand again with its own number;
//     3c. choose other stack ports for every unit from the next restart
//     (rlCascadeAdminIndexList), read back the bit map, the app warns
//     about the change, then put the bit maps back as they were;
//  4. restart the standby unit: the stack keeps answering, the unit leaves
//     and comes back as standby;
//  5. make the standby unit active, wait for the stack to settle with it
//     active, then make the first unit active again.
//
// It ends with the same unit active and every unit keeping its number:
// RESTORED OK or NOT RESTORED. Nothing is saved to startup.
//
// --no-restarts leaves out 4 and 5.
func init() {
	register(Test{Name: "stack-actions", Minutes: 75, Usage: "[--no-restarts]", Run: runStackActions,
		NotInAll: "restarts a stack unit and moves the active role, so it runs only when named"})
}

const (
	stackRoleCol  = vendor + ".53.2.1.8"   // rlPhdModuleRole: 2 controller, 3 backup
	stackStartCol = vendor + ".53.2.1.4"   // rlPhdModuleStartingPort
	stackUnitCol  = vendor + ".53.4.1.1"   // rlPhdStackUnit
	ledUnitOID    = vendor + ".53.21.0"    // rlPhdPhyLedStackUnit
	ledLeftOID    = vendor + ".53.27.0"    // rlPhdPhyLedTimeRemaining
	unitNextCol   = vendor + ".107.1.1.2." // rlStackActiveUnitIdAfterReset.<unit>
	ifNameCol     = "1.3.6.1.2.1.31.1.1.1.1."
	clearStackOID = vendor + ".54.16.0" // rlIfClearStackPortsCounters
	sysUpTimeOID  = "1.3.6.1.2.1.1.3.0"
)

// stackRoles is each unit's role (2 active, 3 standby, other member),
// nil when the switch does not answer.
func stackRoles(k *labkit.Kit) map[int]int {
	roles, err := k.Walk(stackRoleCol)
	if err != nil || len(roles) == 0 {
		return nil
	}
	starts, err := k.Walk(stackStartCol)
	if err != nil {
		return nil
	}
	start := map[string]int64{}
	for _, st := range starts {
		start[st.OID[len(stackStartCol)+1:]] = int64(labkit.Num(st.Value))
	}
	out := map[int]int{}
	for _, ro := range roles {
		idx := ro.OID[len(stackRoleCol)+1:]
		name, ok := k.Text(ifNameCol + strconv.FormatInt(start[idx], 10))
		if !ok {
			continue
		}
		if m := portUnitRE.FindStringSubmatch(name); m != nil {
			u, _ := strconv.Atoi(m[1])
			out[u] = int(labkit.Num(ro.Value))
		}
	}
	return out
}

func activeOf(roles map[int]int) int {
	for u, r := range roles {
		if r == 2 {
			return u
		}
	}
	return 0
}

func rolesText(roles map[int]int) string {
	var parts []string
	for u := 1; u <= 8; u++ {
		if r, ok := roles[u]; ok {
			w := map[int]string{2: "active", 3: "standby"}[r]
			if w == "" {
				w = "role " + strconv.Itoa(r)
			}
			parts = append(parts, fmt.Sprintf("unit %d %s", u, w))
		}
	}
	if len(parts) == 0 {
		return "no answer"
	}
	return strings.Join(parts, ", ")
}

// waitForRoles waits up to d for the stack to answer with want active, a
// standby, and n units, saying what it saw on the way.
func waitForRoles(k *labkit.Kit, want, n int, d time.Duration) (map[int]int, bool) {
	t0 := time.Now()
	last := ""
	var roles map[int]int
	for time.Since(t0) < d {
		labkit.Wait(15 * time.Second)
		roles = stackRoles(k)
		if txt := rolesText(roles); txt != last {
			k.Sayf("  %3d s: %s", int(time.Since(t0)/time.Second), txt)
			last = txt
		}
		standby := false
		for _, r := range roles {
			standby = standby || r == 3
		}
		if len(roles) == n && activeOf(roles) == want && standby {
			return roles, true
		}
	}
	return roles, false
}

func runStackActions(k *labkit.Kit, a Args) int {
	k.RefuseIfAppRunning("")
	units, err := k.Walk(stackUnitCol)
	if !k.Check("read the stack's units from the switch", err == nil, errText(err)) {
		return k.Finish("NOT STARTED", false, "-")
	}
	if len(units) < 2 {
		k.Sayf("STOPPED: this switch has %d unit; the stack actions need a stack.", len(units))
		return k.Finish("NOT STARTED", false, "-")
	}
	n := len(units)
	roles0 := stackRoles(k)
	active0 := activeOf(roles0)
	k.Sayf("A stack of %d units: %s.", n, rolesText(roles0))
	if !k.Check("one unit is active", active0 > 0, rolesText(roles0)) {
		return k.Finish("NOT STARTED", false, "-")
	}
	other := 0
	for u, r := range roles0 {
		if r == 3 {
			other = u
		}
	}
	if !k.Check("one unit is standby", other > 0, rolesText(roles0)) {
		return k.Finish("NOT STARTED", false, "-")
	}
	next0 := map[int]int64{}
	for u := range roles0 {
		v, _ := k.Num(unitNextCol + strconv.Itoa(u))
		next0[u] = v
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if err := k.SaveSwitch(3600); err != nil {
		k.Check("the switch saved in the app", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	// collect is a fresh collection: the data and the alerts.
	collect := func() (labkit.J, labkit.J) {
		r := k.Do("POST", "/api/collect/now", labkit.M{"target": k.TargetJSON()})
		return r.J("data"), r.J("checks", "alerts")
	}

	k.Section("1. Flash a unit's lights", func() error {
		r := k.Post("/api/stack/locate", labkit.M{"unit": other, "seconds": 20})
		if !k.Check(fmt.Sprintf("flash unit %d's lights for 20 s", other), r.HTTPOK && r.J("ok").B(), r.Error()+" "+r.J("remaining").S()) {
			return nil
		}
		u, _ := k.Num(ledUnitOID)
		left, _ := k.Num(ledLeftOID)
		k.Check("the switch names the unit", u == int64(other), fmt.Sprint(u))
		k.Check("the switch counts the time down", left > 0 && left <= 20, fmt.Sprint(left, " s left"))
		labkit.Wait(25 * time.Second)
		left, _ = k.Num(ledLeftOID)
		k.Check("the lights stop by themselves", left == 0, fmt.Sprint(left, " s left"))
		bad := k.Post("/api/stack/locate", labkit.M{"unit": 7})
		k.Check("a unit the stack does not have is refused", bad.Status == 400, bad.Error())
		return nil
	})

	k.Section("2. The stacking ports' counters (not offered)", func() error {
		// rlIfClearStackPortsCounters is read-write in the MIB, but 4.1.9.92
		// answered "Set function was not bound" (8 Dec 2026), so the app
		// does not offer it. This says whether the switch still refuses it.
		err := k.Set(snmpx.SetVB{OID: clearStackOID, Type: 2, Value: 1})
		if err != nil {
			k.Say("  The switch still refuses rlIfClearStackPortsCounters: " + err.Error())
		} else {
			k.Say("  The switch now takes rlIfClearStackPortsCounters: the app could offer it.")
		}
		return nil
	})

	restored := true
	k.Section("3. Renumber the standby unit, then put it back", func() error {
		to := 0
		for c := 8; c >= 1; c-- {
			if _, used := roles0[c]; !used {
				to = c
				break
			}
		}
		oid := unitNextCol + strconv.Itoa(other)
		r := k.Post("/api/stack/renumber", labkit.M{"unit": other, "to": to})
		if !k.Check(fmt.Sprintf("unit %d becomes unit %d at its next restart", other, to), r.HTTPOK && r.J("ok").B(), r.Error()) {
			return nil
		}
		v, _ := k.Num(oid)
		k.Check("the switch reads back the new number", v == int64(to), fmt.Sprint(v))
		_, alerts := collect()
		want := fmt.Sprintf("Unit %d becomes unit %d", other, to)
		k.Check("the app warns about the new number", alerts.Some(func(al labkit.J) bool { return strings.Contains(al.G("message").S(), want) }), alerts.String())
		taken := k.Post("/api/stack/renumber", labkit.M{"unit": other, "to": active0})
		k.Check("a number another unit keeps is refused", taken.Status == 400, taken.Error())
		back := k.Post("/api/stack/renumber", labkit.M{"unit": other, "to": next0[other]})
		v, _ = k.Num(oid)
		if !k.Check("put the number back", back.HTTPOK && v == next0[other], back.Error()+" "+fmt.Sprint(v)) {
			restored = false
		}
		return nil
	})

	k.Section("3b. Number every unit automatically, then by hand again", func() error {
		r := k.Post("/api/stack/renumber", labkit.M{"to": "auto"})
		if !k.Check("every unit numbered automatically from its next restart", r.HTTPOK && r.J("ok").B(), r.Error()) {
			return nil
		}
		all0 := true
		for u := range roles0 {
			v, _ := k.Num(unitNextCol + strconv.Itoa(u))
			all0 = all0 && v == 0
		}
		k.Check("every unit reads back 0 (auto)", all0, "")
		_, alerts := collect()
		k.Check("the app finds nothing wrong with all on auto", !alerts.Some(func(al labkit.J) bool {
			m := al.G("message").S()
			return strings.Contains(m, "numbered automatically") || strings.Contains(m, "will not form") || strings.Contains(m, "becomes unit")
		}), alerts.String())
		one := k.Post("/api/stack/renumber", labkit.M{"unit": other, "to": 3})
		k.Check("one unit by hand while the others are on auto is refused", one.Status == 400, one.Error())
		m := k.Post("/api/stack/renumber", labkit.M{"to": "manual"})
		ok := m.HTTPOK
		for u := range roles0 {
			v, _ := k.Num(unitNextCol + strconv.Itoa(u))
			ok = ok && v == int64(u)
		}
		if !k.Check("every unit by hand again, with its own number", ok, m.Error()) {
			restored = false
		}
		return nil
	})

	k.Section("3c. Choose other stack ports, then put them back", func() error {
		var oids []string
		for u := range roles0 {
			oids = append(oids, vendor+".53.24.1.2."+strconv.Itoa(u))
		}
		before, err := k.Snapshot(labkit.Spec{Objects: oids})
		if !k.Check("read every unit's stack ports after restart", err == nil, errText(err)) {
			return nil
		}
		for _, o := range oids {
			k.Sayf("  %s: %s", o[len(vendor):], k.Hex(o))
		}
		// te1 and te2 unless that is what is chosen now, then te1 and te4.
		ports, want := []any{"te1", "te2"}, "03"
		if h := k.Hex(oids[0]); len(h) >= 14 && h[12:14] == "03" {
			ports, want = []any{"te1", "te4"}, "09"
		}
		r := k.Post("/api/stack/ports", labkit.M{"unit": 0, "ports": ports})
		if k.Check(fmt.Sprintf("every unit stacks on %v from its next restart", ports), r.HTTPOK && r.J("ok").B(), r.Error()) {
			readOK := true
			for _, o := range oids {
				h := k.Hex(o)
				readOK = readOK && len(h) >= 14 && h[12:14] == want
				k.Sayf("  now %s: %s", o[len(vendor):], h)
			}
			k.Check("the switch reads back the bit map", readOK, "")
			_, alerts := collect()
			k.Check("the app warns about the change at the next restart", alerts.Some(func(al labkit.J) bool {
				return strings.Contains(al.G("message").S(), "from its next reboot")
			}), alerts.String())
			bad := k.Post("/api/stack/ports", labkit.M{"unit": 0, "ports": []any{"gi1"}})
			k.Check("a port that cannot stack is refused", bad.Status == 400, bad.Error())
		}
		if refused := k.PutBack(before, oids...); !k.Check("put the stack ports back", len(refused) == 0, fmt.Sprint(refused)) {
			restored = false
		}
		return nil
	})

	k.Section("3d. Draw the stack the other way up, then put it back", func() error {
		oids := []string{vendor + ".53.16.0", vendor + ".53.17.0"}
		before, err := k.Snapshot(labkit.Spec{Objects: oids})
		if !k.Check("read the stack order", err == nil, errText(err)) {
			return nil
		}
		top0, _ := k.Num(oids[0])
		bottom0, _ := k.Num(oids[1])
		k.Sayf("  top %d, bottom %d", top0, bottom0)
		r := k.Post("/api/stack/order", labkit.M{"top": other, "bottom": active0})
		if k.Check(fmt.Sprintf("unit %d at the top, unit %d at the bottom", other, active0), r.HTTPOK && r.J("ok").B(), r.Error()) {
			t, _ := k.Num(oids[0])
			b, _ := k.Num(oids[1])
			k.Check("the switch reads back the order", t == int64(other) && b == int64(active0), fmt.Sprintf("top %d bottom %d", t, b))
			h, _ := collect()
			k.Check("the app's snapshot has the order", h.G("stackOrder", "top").S() == strconv.Itoa(other), h.G("stackOrder").String())
			bad := k.Post("/api/stack/order", labkit.M{"top": other, "bottom": other})
			k.Check("one unit at both ends is refused", bad.Status == 400, bad.Error())
		}
		if refused := k.PutBack(before, oids...); !k.Check("put the stack order back", len(refused) == 0, fmt.Sprint(refused)) {
			restored = false
		}
		return nil
	})

	if !a.Flag("no-restarts") {
		k.Section(fmt.Sprintf("4. Restart unit %d (standby)", other), func() error {
			up0, _ := k.Num(sysUpTimeOID)
			r := k.Post("/api/stack/reload-unit", labkit.M{"unit": other})
			if !k.Check(fmt.Sprintf("restart unit %d", other), r.HTTPOK && r.J("ok").B() && r.J("wasActive").IsFalse(), r.Error()) {
				return nil
			}
			labkit.Wait(20 * time.Second)
			gone := stackRoles(k)
			k.Sayf("  20 s later: %s", rolesText(gone))
			up, ok := k.Num(sysUpTimeOID)
			k.Check("the stack keeps answering while the unit restarts", ok && up >= up0, fmt.Sprint(up))
			roles, back := waitForRoles(k, active0, n, 15*time.Minute)
			if !k.Check(fmt.Sprintf("unit %d comes back as standby", other), back, rolesText(roles)) {
				restored = false
			}
			return nil
		})

		k.Section(fmt.Sprintf("5. Make unit %d active, then unit %d again", other, active0), func() error {
			same := k.Post("/api/stack/make-active", labkit.M{"unit": active0})
			k.Check("the unit already active is refused", same.Status == 400, same.Error())
			r := k.Post("/api/stack/make-active", labkit.M{"unit": other})
			if !k.Check(fmt.Sprintf("make unit %d active", other), r.HTTPOK && r.J("ok").B(), r.Error()) {
				return nil
			}
			roles, ok := waitForRoles(k, other, n, 15*time.Minute)
			if !k.Check(fmt.Sprintf("unit %d runs the stack", other), ok, rolesText(roles)) {
				restored = activeOf(roles) == active0 && restored
				return nil
			}
			labkit.Wait(60 * time.Second) // let the new active unit's services settle
			snap, _ := collect()
			act, _ := snap.G("stackUnits").Find(func(u labkit.J) bool { return cellText(u.G("role")) == "Active" })
			k.Check("the app shows the new active unit", cellText(act.G("unit")) == strconv.Itoa(other), act.String())
			r = k.Post("/api/stack/make-active", labkit.M{"unit": active0})
			if !k.Check(fmt.Sprintf("make unit %d active again", active0), r.HTTPOK && r.J("ok").B(), r.Error()) {
				restored = false
				return nil
			}
			roles, ok = waitForRoles(k, active0, n, 15*time.Minute)
			if !k.Check(fmt.Sprintf("unit %d runs the stack again", active0), ok, rolesText(roles)) {
				restored = false
			}
			labkit.Wait(60 * time.Second)
			return nil
		})
	}

	roles := stackRoles(k)
	for u, v := range next0 {
		now, _ := k.Num(unitNextCol + strconv.Itoa(u))
		if now != v {
			restored = false
			k.Sayf("  unit %d: number after restart %d, was %d", u, now, v)
		}
	}
	ok := activeOf(roles) == active0 && len(roles) == n
	k.Check("the stack is as it was", ok && restored, rolesText(roles))
	if ok && restored {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", false, "")
}

// cellText is a snapshot cell's display, else its value, else the plain value.
func cellText(j labkit.J) string {
	if _, ok := j.V.(map[string]any); !ok {
		return j.S()
	}
	if d := j.G("display").S(); d != "" {
		return d
	}
	return j.G("value").S()
}
