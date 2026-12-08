package labtests

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// stack: what the app shows of a stack, read only. The units are counted
// straight from the switch (rlPhdStackTable), then the app collects the
// switch and its snapshot must show the same stack:
//
//  1. every fitted unit's ports in the port list, named by unit
//     (gi2/0/1), with no name twice;
//  2. stackUnits: one row per unit, exactly one Active, each with a role,
//     a temperature and an uptime;
//  3. stackLinks: every stacking port in use names the unit and port at
//     the other end, and that port names it back;
//  4. the sensors are marked with their unit.
//
// On a single switch it checks the app adds none of this. Nothing is
// written.
func init() {
	register(Test{Name: "stack", Run: runStack})
}

var portUnitRE = regexp.MustCompile(`^[a-z]+(\d+)/\d+/\d+$`)

func runStack(k *labkit.Kit, a Args) int {
	k.RefuseIfAppRunning("")
	units, err := k.Walk(vendor + ".53.4.1.1") // rlPhdStackUnit
	if !k.Check("read the stack's units from the switch", err == nil && len(units) > 0, fmt.Sprintf("%d units %v", len(units), errText(err))) {
		return k.Finish("NOT STARTED", false, "-")
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if err := k.SaveSwitch(3600); err != nil {
		k.Check("the switch saved in the app", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	k.Do("POST", "/api/collect/now", labkit.M{"target": k.TargetJSON()})
	err = k.WaitForSnapshot(5 * time.Minute)
	k.Check("a full collection", err == nil, errText(err))
	snap := k.Do("GET", "/api/collector/snapshot?host="+url.QueryEscape(k.Host), nil).J("data")

	if len(units) == 1 {
		k.Check("a single switch has no stack rows", snap.G("stackUnits").Nil() && snap.G("stackLinks").Nil(), snap.G("stackUnits").String())
		return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
	}
	k.Sayf("The switch is a stack of %d units.", len(units))

	// 1. The ports, by unit.
	perUnit := map[string]int{}
	seen := map[string]bool{}
	dup := []string{}
	for _, r := range snap.G("interfaces").L() {
		name := r.G("rlifPresentName", "value").S()
		if seen[name] {
			dup = append(dup, name)
		}
		seen[name] = true
		if m := portUnitRE.FindStringSubmatch(name); m != nil {
			perUnit[m[1]]++
		}
	}
	k.Check("no port is listed twice", len(dup) == 0, strings.Join(dup, " "))
	for _, u := range units {
		n := labkit.Str(u.Value)
		k.Check("unit "+n+"'s ports are listed", perUnit[n] > 0, fmt.Sprintf("%d ports", perUnit[n]))
	}

	// 2. The units.
	rows := snap.G("stackUnits").L()
	k.Check("one stack row per unit", len(rows) == len(units), fmt.Sprintf("%d rows", len(rows)))
	active := 0
	for _, r := range rows {
		u := r.G("unit", "value").S()
		role := r.G("role", "display").S()
		if role == "Active" {
			active++
		}
		k.Check("unit "+u+" has a role, a temperature and an uptime", role != "" && r.G("tempC", "value").N() > 0 && !r.G("uptime").Nil(),
			fmt.Sprintf("%s, %v °C, ports up %s of %s", role, r.G("tempC", "value").V, r.G("portsUp", "value").S(), r.G("ports", "value").S()))
	}
	k.Check("exactly one unit is active", active == 1, fmt.Sprintf("%d", active))

	// 3. The stacking ports.
	links := snap.G("stackLinks").L()
	by := map[string]labkit.J{}
	inUse := 0
	for _, l := range links {
		by[l.G("index").S()] = l
	}
	for _, l := range links {
		if l.G("state", "display").S() != "active" {
			continue
		}
		inUse++
		far := l.G("neighbourPort", "value").S()
		back := by[far]
		k.Check("stacking port "+l.G("port", "display").S()+" goes to "+l.G("neighbourPort", "display").S()+" and back",
			far != "" && back.G("neighbourPort", "value").S() == l.G("index").S(),
			"unit "+l.G("neighbourUnit", "value").S()+", "+l.G("speed", "display").S())
	}
	k.Check("the units are joined", inUse >= 2*(len(units)-1), fmt.Sprintf("%d stacking ports in use, %s", inUse, snap.G("stackTopology").S()))

	// 4. The sensors.
	marked := 0
	for _, s := range snap.G("sensors").L() {
		if !s.G("unit").Nil() {
			marked++
		}
	}
	k.Check("the sensors are marked with their unit", marked > 0 && marked == snap.G("sensors").Len(), fmt.Sprintf("%d of %d", marked, snap.G("sensors").Len()))
	for _, al := range snap.G("alerts").L() {
		if al.G("area").S() == "Stack" {
			k.Say("Stack finding: " + al.G("severity").S() + ": " + al.G("message").S())
		}
	}
	return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
}
