package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// smartport-pages: the Smartport pages' writes that touch one port only,
// through the app's routes, on gi1/0/4. It never turns Auto Smartport on,
// never reapplies the macros and never touches Po1 or any other port: with
// Auto Smartport on the switch puts its macros on every port whose device
// it knows, the uplink included (docs/SWITCH-NOTES.md, "Smartport pages").
// It refuses to start unless Auto Smartport is off. Nothing is saved.
//
//  1. gi1/0/4's Smartport application set to Printer (the switch runs the
//     printer macro on it), read back, then back to Auto Smartport (the
//     learnt type; the switch runs no_printer).
//  2. gi1/0/4's Auto Smartport off (Disable), read back, and on again.
//
// gi1/0/4's running configuration is fetched before and after and must be
// the same.
func init() {
	register(Test{Name: "smartport-pages", Run: runSmartportPages, Minutes: 5,
		NotInAll: "runs the printer macro on gi1/0/4; run it by name, once Joe has OK'd it"})
}

func runSmartportPages(k *labkit.Kit, a Args) int {
	if n, ok := k.Num(spAdmin); !ok || n != 2 {
		k.Check("Auto Smartport is off before the test (it must be, or a type change would spread)", false, numText(k, spAdmin))
		return k.Finish("NOT STARTED", false, "-")
	}
	spec := labkit.Spec{Objects: []string{spAdmin, spLearn, spPorts + ".2.4", spPorts + ".3.4", spPorts + ".4.4"}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	block := func() ([]string, bool) {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Say("  running: fetch failed: " + err.Error())
			return nil, false
		}
		return interfaceBlock(t, "gi1/0/4", "GigabitEthernet1/0/4"), true
	}
	was, haveWas := block()
	k.Say("  gi1/0/4 in running: " + labkit.JSON(was))
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	port := func() labkit.J {
		st := k.Post("/api/smartport/status", nil).J()
		p, _ := st.G("ports").Find(func(j labkit.J) bool { return j.G("ifIndex").N() == 4 })
		return p
	}
	p4 := port()
	if !k.Check("read gi1/0/4's Smartport row, type Default by Auto Smartport", p4.G("type").S() == "default" && p4.G("auto").IsTrue(), p4.String()) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	k.Section("1. Printer, then back to Auto Smartport", func() error {
		x := k.Post("/api/smartport/interface", labkit.M{"ifIndex": 4, "application": "printer"})
		k.Check("gi1/0/4 set to Printer", x.HTTPOK, detail(x))
		n := port()
		k.Check("read back: Printer, set by configuration", n.G("type").S() == "printer" && n.G("method").S() == "configuration", n.String())
		y := k.Post("/api/smartport/interface", labkit.M{"ifIndex": 4, "application": "auto"})
		k.Check("back to Auto Smartport", y.HTTPOK, detail(y))
		k.Say("  via: " + y.J("via").S())
		n = port()
		k.Check("read back: Default again, not by configuration", n.G("type").S() == "default" && n.G("method").S() != "configuration" && n.G("auto").IsTrue(), n.String())
		return nil
	})
	k.Section("2. Disable, then Auto Smartport", func() error {
		x := k.Post("/api/smartport/interface", labkit.M{"ifIndex": 4, "application": "disable"})
		k.Check("gi1/0/4's Auto Smartport off", x.HTTPOK, detail(x))
		k.Check("read back: off", port().G("auto").IsFalse(), port().String())
		y := k.Post("/api/smartport/interface", labkit.M{"ifIndex": 4, "application": "auto"})
		k.Check("on again", y.HTTPOK, detail(y))
		k.Check("read back: on", port().G("auto").IsTrue(), port().String())
		return nil
	})
	k.Stop()
	if now, ok := block(); ok && haveWas {
		k.Check("gi1/0/4's running configuration is as it was", strings.Join(now, "\n") == strings.Join(was, "\n"), "before "+labkit.JSON(was)+" after "+labkit.JSON(now))
	}
	if n, ok := k.Num(spAdmin); ok {
		k.Check("Auto Smartport still off", n == 2, numText(k, spAdmin))
	}
	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
