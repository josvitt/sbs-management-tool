package labtests

import (
	"fmt"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// mstp-probe: what the MSTP tables (CISCOSB-bridgemibobjects rldot1sMstp,
// vendor .57.6) hold once the switch runs MSTP, for the MSTP pages
// (MODULE-STANDARD rules 5 and 6). It turns MSTP on, reads, maps VLAN 11
// to instance 1 through the pending configuration (name, revision, the
// VLAN's pending group, then copy pending to active), reads again, and puts
// everything back by the same objects. Nothing is saved.
func init() {
	register(Test{Name: "mstp-probe", Run: runMstpProbe, Minutes: 10,
		NotInAll: "a read-out for decoding the MSTP tables, not a test of the app"})
}

const (
	msBase     = vendor + ".57.6"
	msMode     = "1.3.6.1.2.1.17.2.16.0"
	msMaxHops  = msBase + ".3.0"
	msName     = msBase + ".4.0"
	msRev      = msBase + ".5.0"
	msPendName = msBase + ".11.0"
	msPendRev  = msBase + ".12.0"
	msAction   = msBase + ".13.0"
	msVlan     = msBase + ".6.1"
	msInst     = msBase + ".1.1"
	msInstPort = msBase + ".2.1"
	msInstVlan = msBase + ".15.1"
	msSwInst   = msBase + ".18.1"
	msRegRoot  = msBase + ".9.0"
	msRemHops  = msBase + ".14.0"
)

func runMstpProbe(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{msMode, msMaxHops, msName, msRev, msPendName, msPendRev, msAction, msVlan + ".2.11", msVlan + ".3.11", msVlan + ".3.10"},
		Tables: []string{msInstVlan, msSwInst}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	first := func(base string, n int) string { return firstN(rawWalk(k, base), n) }
	read := func(when string) {
		k.Say("---- " + when)
		for _, o := range []struct{ n, oid string }{{"mode", msMode}, {"maxHops", msMaxHops}, {"name", msName}, {"revision", msRev},
			{"pendingName", msPendName}, {"pendingRevision", msPendRev}, {"pendingAction", msAction}, {"regionalRoot", msRegRoot}, {"remainingHops", msRemHops}} {
			vbs, err := k.Get(o.oid)
			v := "?"
			if err == nil && len(vbs) == 1 {
				v = fmt.Sprint(vbs[0].Value)
				if b, ok := vbs[0].Value.([]byte); ok {
					v = fmt.Sprintf("%x", b)
				}
				if vbs[0].Missing != "" {
					v = vbs[0].Missing
				}
			}
			k.Sayf("  %s = %s", o.n, v)
		}
		for _, vl := range []string{"1", "10", "11"} {
			g, _ := k.Num(msVlan + ".2." + vl)
			p, _ := k.Num(msVlan + ".3." + vl)
			k.Sayf("  VLAN %s: group %d, pending group %d", vl, g, p)
		}
		k.Say("  instances: " + first(msInst, 60))
		k.Say("  instance ports: " + first(msInstPort, 60))
		k.Say("  instance VLAN lists: " + first(msInstVlan, 16))
		k.Say("  sw instances: " + first(msSwInst, 20))
	}
	read("as found")
	mode, _ := k.Num(msMode)
	pname, _ := k.Text(msPendName)
	prev, _ := k.Num(msPendRev)

	k.Section("1. MSTP on", func() error {
		err := k.Set(snmpx.SetVB{OID: msMode, Type: 2, Value: int64(3)})
		k.Check("mode set to mstp", err == nil, errText(err))
		labkit.Wait(3e9)
		read("in MSTP, no instance mapped")
		return nil
	})
	k.Section("2. VLAN 11 to instance 1 by configuration lines", func() error {
		err := k.MergeRunning("spanning-tree mst configuration\ninstance 1 vlan 11\nname sbs-lab-cli\nrevision 5\nexit")
		labkit.Wait(3e9)
		k.Sayf("  merge: %s", orOK(errText(err)))
		read("after the configuration lines")
		k.Say("  running: " + runningWith(k, "spanning-tree") + " " + runningWith(k, "instance"))
		err = k.MergeRunning("spanning-tree mst configuration\nno instance 1 vlan 11\nexit")
		labkit.Wait(3e9)
		k.Sayf("  no instance 1 vlan 11: %s", orOK(errText(err)))
		read("after no instance 1 vlan 11")
		return nil
	})
	k.Section("3. VLAN 11 to instance 1 over SNMP", func() error {
		sw := msSwInst + ".3.1"
		err := k.Set(snmpx.SetVB{OID: sw, Type: 2, Value: int64(4)})
		k.Sayf("  sw instance 1 createAndGo: %s", orOK(errText(err)))
		if err != nil {
			e1 := k.Set(snmpx.SetVB{OID: sw, Type: 2, Value: int64(5)})
			e2 := k.Set(snmpx.SetVB{OID: sw, Type: 2, Value: int64(1)})
			k.Sayf("  createAndWait: %s; active: %s", orOK(errText(e1)), orOK(errText(e2)))
		}
		k.Say("  sw instances: " + first(msSwInst, 20) + " | instances: " + first(msInst, 30))
		err = k.Set(snmpx.SetVB{OID: msVlan + ".3.11", Type: 2, Value: int64(1)})
		k.Check("VLAN 11's pending group 1", err == nil, errText(err))
		err = k.Set(snmpx.SetVB{OID: msPendName, Type: 4, Value: []byte("sbs-lab")}, snmpx.SetVB{OID: msPendRev, Type: 2, Value: int64(7)})
		k.Check("pending name and revision", err == nil, errText(err))
		err = k.Set(snmpx.SetVB{OID: msAction, Type: 2, Value: int64(1)})
		k.Check("copy pending to active", err == nil, errText(err))
		labkit.Wait(3e9)
		read("VLAN 11 in instance 1")
		k.Say("  running: " + runningWith(k, "spanning-tree") + " " + runningWith(k, "instance"))
		// Back to the CIST: the sw instance row destroyed, then copy.
		err = k.Set(snmpx.SetVB{OID: sw, Type: 2, Value: int64(6)})
		k.Sayf("  sw instance 1 destroy: %s", orOK(errText(err)))
		err = k.Set(snmpx.SetVB{OID: msAction, Type: 2, Value: int64(1)})
		k.Sayf("  copy pending to active: %s", orOK(errText(err)))
		labkit.Wait(3e9)
		read("after destroying sw instance 1")
		return nil
	})
	k.Section("4. put back", func() error {
		if g, _ := k.Num(msVlan + ".3.11"); g != 0 {
			e := k.Set(snmpx.SetVB{OID: msSwInst + ".3.1", Type: 2, Value: int64(6)})
			k.Sayf("  VLAN 11 still in group %d; sw instance 1 destroy: %s", g, orOK(errText(e)))
		}
		err := k.Set(snmpx.SetVB{OID: msPendName, Type: 4, Value: []byte(pname)}, snmpx.SetVB{OID: msPendRev, Type: 2, Value: prev})
		k.Check("pending name and revision back", err == nil, errText(err))
		err = k.Set(snmpx.SetVB{OID: msAction, Type: 2, Value: int64(1)})
		k.Check("copy pending to active", err == nil, errText(err))
		err = k.Set(snmpx.SetVB{OID: msAction, Type: 2, Value: int64(2)})
		k.Check("copy active to pending (as found)", err == nil, errText(err))
		err = k.Set(snmpx.SetVB{OID: msMode, Type: 2, Value: mode})
		k.Check(fmt.Sprintf("mode back to %d", mode), err == nil, errText(err))
		labkit.Wait(3e9)
		read("put back")
		return nil
	})
	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
