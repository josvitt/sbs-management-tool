package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// mstp-pages: the MSTP pages of 2.107 (MSTP Properties, Instance Settings,
// Interface Settings, VLAN to MSTP Instance), through the app's routes.
// Nothing is saved and nothing restarts.
//
//  1. The mode to MSTP (through the app's mode route).
//  2. Properties: the region name, revision and max hops changed and put back.
//  3. VLAN 11 put in instance 5 (a number other than the instance row the
//     switch picks, so the test tells them apart), the instance's bridge
//     priority and gi1/0/4's priority and cost in it changed, VLAN 11 taken
//     out again, which deletes the instance.
//  4. The mode back.
//
// Every value is compared with the snapshot at the end; the region and the
// instance are put back by the same objects if anything is left.
func init() {
	register(Test{Name: "mstp-pages", Run: runMstpPages, Minutes: 10})
}

func runMstpPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{msMode, msMaxHops, msName, msRev, msPendName, msPendRev, msAction, msVlan + ".2.11", msVlan + ".3.11"},
		Tables: []string{msSwInst}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	mode, _ := k.Num(msMode)
	name, _ := k.Text(msName)
	name = strings.TrimRight(name, "\x00")
	rev, _ := k.Num(msRev)
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	status := func() labkit.J { return k.Post("/api/stp/status", nil).J("mstp") }
	st := status()
	if !k.Check("read the MSTP settings", st.G("instances").IsArr(), st.String()) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	k.Say("  as read: name " + st.G("name").String() + ", revision " + st.G("revision").String() + ", max hops " + st.G("maxHops").String() +
		", IST master " + st.G("istMaster").String())
	modeName := map[int64]string{0: "stp", 2: "rstp", 3: "mstp", 6: "pvst", 8: "rapid-pvst"}[mode]

	k.Section("1. MSTP on", func() error {
		x := k.Post("/api/stp/mode", labkit.M{"mode": "mstp"})
		k.Check("mode mstp", x.HTTPOK, detail(x))
		return nil
	})
	k.Section("2. properties", func() error {
		x := k.Post("/api/stp/mstp", labkit.M{"name": "sbs-lab-region", "revision": 9, "maxHops": 12})
		k.Check("region name, revision and max hops", x.HTTPOK, detail(x))
		s := status()
		k.Check("read back", s.G("name").S() == "sbs-lab-region" && s.G("revision").N() == 9 && s.G("maxHops").N() == 12, s.String())
		k.Say("  running: " + runningWith(k, "spanning-tree", "name ", "revision "))
		y := k.Post("/api/stp/mstp", labkit.M{"name": name, "revision": rev, "maxHops": st.G("maxHops").V})
		k.Check("put back", y.HTTPOK, detail(y))
		bad := k.Post("/api/stp/mstp", labkit.M{"maxHops": 41})
		k.Check("41 hops refused by the app", bad.Status == 400, detail(bad))
		return nil
	})
	k.Section("3. VLAN 11 in instance 5", func() error {
		x := k.Post("/api/stp/mstp/vlans", labkit.M{"instance": 5, "vlans": "11"})
		k.Check("VLAN 11 to instance 5", x.HTTPOK, detail(x))
		k.Say("  taken as: " + via(x) + "; sw instances " + rawWalk(k, msSwInst))
		s := status()
		in, ok := s.G("instances").Find(func(j labkit.J) bool { return j.G("id").N() == 5 })
		k.Check("instance 5 read back with VLAN 11", ok && in.G("vlans").S() == "11", s.G("instances").String())
		k.Sayf("  instance 5: internal %v, priority %v, root %v, %d ports", in.G("internal").V, in.G("priority").V, in.G("designatedRoot").V, in.G("ports").Len())
		k.Say("  instance rows by priority column: " + rawWalk(k, msInst+".12") + " | SwId column: " + rawWalk(k, msInst+".14") +
			" | VLAN list rows: " + rawWalk(k, msInstVlan+".2") + " | VLAN 11 active/pending: " + numText(k, msVlan+".2.11") + "/" + numText(k, msVlan+".3.11") +
			" | digests: " + rawWalk(k, msBase+".16") + " " + rawWalk(k, msBase+".17"))
		k.Say("  instance port rows (first 3): " + firstN(rawWalk(k, msInstPort+".3"), 3))
		k.Say("  running: " + runningWith(k, "spanning-tree", "instance "))
		p := k.Post("/api/stp/mstp/instance-priority", labkit.M{"instance": 5, "priority": 4096})
		k.Check("instance 5 bridge priority 4096", p.HTTPOK, detail(p))
		port, ok := in.G("ports").Find(func(j labkit.J) bool { return j.G("ifIndex").N() == 4 })
		if k.Check("gi1/0/4 has a row in instance 5", ok, in.G("ports").String()) {
			k.Say("  gi1/0/4 as read: " + port.String())
			q := k.Post("/api/stp/mstp/port", labkit.M{"instance": 5, "port": port.G("port").V, "priority": 64, "adminCost": 20000})
			k.Check("gi1/0/4 priority 64, cost 20000 in instance 5", q.HTTPOK, detail(q))
			s2 := status()
			in2, _ := s2.G("instances").Find(func(j labkit.J) bool { return j.G("id").N() == 5 })
			p2, _ := in2.G("ports").Find(func(j labkit.J) bool { return j.G("ifIndex").N() == 4 })
			k.Check("read back", p2.G("priority").N() == 64 && p2.G("adminCost").N() == 20000 && in2.G("priority").N() == 4096, p2.String())
		}
		r := k.Post("/api/stp/mstp/vlans/remove", labkit.M{"instance": 5})
		k.Check("VLAN 11 out of instance 5, the instance deleted", r.HTTPOK && r.J("deleted").IsTrue(), detail(r))
		k.Say("  sw instances now " + rawWalk(k, msSwInst))
		return nil
	})
	k.Section("4. the mode back", func() error {
		x := k.Post("/api/stp/mode", labkit.M{"mode": modeName})
		k.Check("mode "+modeName, x.HTTPOK, detail(x))
		return nil
	})

	// Put back by the objects whatever is left: VLAN 11 back in the CIST and
	// instance 5 deleted, the region as found, the pending copy as found.
	if g, _ := k.Num(msVlan + ".2.11"); g != 0 {
		// The switch copies a moment after it answers, so each copy is
		// given time before the next step.
		e1 := k.Set(snmpx.SetVB{OID: msAction, Type: 2, Value: int64(2)})
		time.Sleep(3 * time.Second)
		e2 := k.Set(snmpx.SetVB{OID: msVlan + ".3.11", Type: 2, Value: int64(0)})
		e3 := k.Set(snmpx.SetVB{OID: msAction, Type: 2, Value: int64(1)})
		time.Sleep(3 * time.Second)
		k.Sayf("  VLAN 11 left in group %d; put back: %s %s %s", g, orOK(errText(e1)), orOK(errText(e2)), orOK(errText(e3)))
	}
	if rows := rawWalk(k, msSwInst); rows != "(empty)" {
		e := k.Set(snmpx.SetVB{OID: msSwInst + ".3.5", Type: 2, Value: int64(6)})
		k.Sayf("  sw instances left (%s); instance 5 destroyed: %s", rows, orOK(errText(e)))
	}
	if now, _ := k.Text(msName); strings.TrimRight(now, "\x00") != name {
		e1 := k.Set(snmpx.SetVB{OID: msPendName, Type: 4, Value: []byte(name)}, snmpx.SetVB{OID: msPendRev, Type: 2, Value: rev})
		e2 := k.Set(snmpx.SetVB{OID: msAction, Type: 2, Value: int64(1)})
		k.Sayf("  region left as %q; put back: %s %s", now, orOK(errText(e1)), orOK(errText(e2)))
	}
	if n, _ := k.Num(msAction); n != 2 {
		e := k.Set(snmpx.SetVB{OID: msAction, Type: 2, Value: int64(2)})
		k.Sayf("  pending action %d; copy active to pending: %s", n, orOK(errText(e)))
	}
	if m, _ := k.Num(msMode); m != mode {
		e := k.Set(snmpx.SetVB{OID: msMode, Type: 2, Value: mode})
		k.Sayf("  mode left %d; put back: %s", m, orOK(errText(e)))
	}
	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	k.Say(fmt.Sprintf("  as read at the end: %s", status().String()))
	return finishRestored(k, final)
}

func numText(k *labkit.Kit, oid string) string {
	if n, ok := k.Num(oid); ok {
		return fmt.Sprint(n)
	}
	return "?"
}
