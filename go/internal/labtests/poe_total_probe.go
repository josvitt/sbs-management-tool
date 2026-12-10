package labtests

import (
	"math"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// poe-total-probe: prints the power drawn on each PSE group
// (pethMainPseConsumptionPower, one group per stack unit), then checks that
// the app's 30-second probe, which feeds the PoE graph, reports their total
// and not group 1 alone. Read only.
func init() {
	register(Test{Name: "poe-total-probe", Run: runPoeTotalProbe, Minutes: 3,
		NotInAll: "a read-out of the PoE power per stack unit, not a test of the app"})
}

func runPoeTotalProbe(k *labkit.Kit, a Args) int {
	const col = "1.3.6.1.2.1.105.1.3.1.1.4"
	vbs, err := k.Walk(col)
	k.Check("walk pethMainPseConsumptionPower", err == nil && len(vbs) > 0, errText(err))
	total := 0.0
	for _, v := range vbs {
		n := labkit.Num(v.Value)
		if !math.IsNaN(n) {
			total += n
		}
		k.Sayf("  PSE group %s: %s W", strings.TrimPrefix(v.OID, col+"."), valueWords(v.Value))
	}
	k.Sayf("  total on the switch: %v W", total)

	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
	}
	d := k.Post("/api/ping", labkit.M{"target": k.TargetJSON()})
	if k.Check("the app's probe answered", d.HTTPOK && d.J("reachable").IsTrue(), d.Error()) {
		got := d.J("poeW").N()
		k.Sayf("  app probe poeW: %v W", got)
		// A device can change its draw between the walk and the probe.
		k.Check("the probe's PoE power is the total of every group", math.Abs(got-total) <= 2,
			"probe "+d.J("poeW").S()+" W, groups add up to "+labkit.Str(total)+" W")
	}
	return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
}
