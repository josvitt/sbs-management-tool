package labtests

import (
	"fmt"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// gui-extras-probe: what the switch holds for the Auto Voice VLAN,
// Auto-Surveillance VLAN, Bandwidth, Egress Shaping Per Queue and SNMP
// Notification Filter pages, and the rows it makes for them (MODULE-STANDARD
// rules 5 and 6). It reads the voice VLAN's auto state, the ASV scalars and
// tables, port 4's storm and QoS rows and the notification filter tables;
// makes a rate limit with a burst and a notification filter from
// configuration lines, an ASV source over SNMP, and turns ASV on for port 4;
// reads again and takes everything out. Nothing is saved.
func init() {
	register(Test{Name: "gui-extras-probe", Run: runGuiExtrasProbe, Minutes: 8,
		NotInAll: "a read-out for decoding the voice, ASV, bandwidth and notification filter tables, not a test of the app"})
}

const (
	gxVoice    = vendor + ".48.54"
	gxAsv      = vendor + ".48"
	gxStorm    = vendor + ".77.12.1"
	gxQosPol   = vendor + ".88.13.1"
	gxShape    = vendor + ".88.23.1"
	gxFiltProf = "1.3.6.1.6.3.13.1.2"
	gxFilter   = "1.3.6.1.6.3.13.1.3"
	gxPort     = 4
	// The ASV source the probe makes: OUI 00-11-AA (a made-up maker).
	gxAsvIdx = "0.17.170.0.0.0.1"
)

func runGuiExtrasProbe(k *labkit.Kit, a Args) int {
	p := itoa(gxPort)
	spec := labkit.Spec{
		Objects: []string{gxVoice + ".11.1.1.0", gxVoice + ".11.1.2.0", gxAsv + ".80.0", gxAsv + ".81.0", gxAsv + ".82.0",
			gxAsv + ".84.1.1." + p, gxStorm + ".2." + p + ".6", gxStorm + ".5." + p + ".6",
			gxQosPol + ".17." + p + ".2", gxQosPol + ".18." + p + ".2", gxQosPol + ".19." + p + ".2"},
		Tables: []string{gxAsv + ".83", gxFiltProf, gxFilter}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	one := func(oid string) string {
		vbs, err := k.Get(oid)
		if err != nil || len(vbs) != 1 {
			return "?"
		}
		if vbs[0].Missing != "" {
			return vbs[0].Missing
		}
		if b, ok := vbs[0].Value.([]byte); ok {
			s := fmt.Sprintf("%x", b)
			if printable(b) && len(b) > 0 {
				s += "(" + string(b) + ")"
			}
			return s
		}
		return fmt.Sprint(vbs[0].Value)
	}
	read := func(when string) {
		k.Say("---- " + when)
		for _, o := range []struct{ n, oid string }{
			{"voice admin state", gxVoice + ".6.0"}, {"voice oper state", gxVoice + ".7.0"},
			{"voice admin vid", gxVoice + ".8.0"}, {"voice oper vid", gxVoice + ".9.0"},
			{"auto admin vpt", gxVoice + ".11.1.1.0"}, {"auto admin dscp", gxVoice + ".11.1.2.0"},
			{"auto oper vpt", gxVoice + ".11.2.1.0"}, {"auto oper dscp", gxVoice + ".11.2.2.0"},
			{"auto oper source", gxVoice + ".11.2.3.0"}, {"auto oper priority", gxVoice + ".11.2.4.0"},
			{"auto refresh", gxVoice + ".11.3.0"}, {"auto agreed vlan last change", gxVoice + ".11.4.0"},
			{"asv vlan", gxAsv + ".80.0"}, {"asv cos", gxAsv + ".81.0"}, {"asv aging", gxAsv + ".82.0"},
			{"asv restore default OUIs", gxAsv + ".85.0"},
			{"asv port enable", gxAsv + ".84.1.1." + p}, {"asv port active", gxAsv + ".84.1.2." + p},
			{"qos rate limit status", gxQosPol + ".17." + p + ".2"}, {"qos rate limit cir", gxQosPol + ".18." + p + ".2"},
			{"qos rate limit cbs", gxQosPol + ".19." + p + ".2"},
			{"qos port shaper status", gxQosPol + ".6." + p + ".2"}, {"qos port shaper cir", gxQosPol + ".7." + p + ".2"},
			{"qos port shaper cbs", gxQosPol + ".8." + p + ".2"}, {"qos queue shape pointer", gxQosPol + ".11." + p + ".2"},
			{"snmp notify filter testing level", vendor + ".98.1.2.0"},
		} {
			k.Sayf("  %s = %s", o.n, one(o.oid))
		}
		for _, c := range []int{2, 3, 4, 5, 6, 7, 8} {
			k.Sayf("  storm col %d, port %s: %s", c, p, firstN(rawWalk(k, gxStorm+"."+itoa(c)+"."+p), 8))
		}
		k.Say("  voice local sources: " + firstN(rawWalk(k, gxVoice+".10"), 40))
		k.Say("  asv sources: " + firstN(rawWalk(k, gxAsv+".83"), 40))
		k.Say("  asv interfaces (enable): " + firstN(rawWalk(k, gxAsv+".84.1.1"), 12))
		k.Say("  shape profiles: " + firstN(rawWalk(k, gxShape), 40))
		k.Say("  filter profiles: " + firstN(rawWalk(k, gxFiltProf), 20))
		k.Say("  filters: " + firstN(rawWalk(k, gxFilter), 40))
	}
	read("as found")

	k.Section("1. rate limit with a burst, by configuration lines", func() error {
		err := k.MergeRunning("interface gi1/0/" + p + "\nrate-limit 64000 burst 3000\nexit")
		labkit.Wait(3e9)
		k.Sayf("  merge: %s", orOK(errText(err)))
		read("after rate-limit 64000 burst 3000")
		k.Say("  running: " + runningWith(k, "rate-limit", "traffic-shape"))
		err = k.MergeRunning("interface gi1/0/" + p + "\nno rate-limit\nexit")
		labkit.Wait(3e9)
		k.Sayf("  no rate-limit: %s", orOK(errText(err)))
		return nil
	})
	k.Section("2. rate limit with a burst, over SNMP (storm row, traffic all)", func() error {
		rate := snmpx.SetVB{OID: gxStorm + ".2." + p + ".6", Type: 0x42, Value: uint32(64000)}
		burst := snmpx.SetVB{OID: gxStorm + ".5." + p + ".6", Type: 0x42, Value: uint32(5000)}
		err := k.Set(rate, burst)
		k.Sayf("  rate and burst in one PDU: %s", orOK(errText(err)))
		k.Sayf("  storm rate %s, burst %s", one(rate.OID), one(burst.OID))
		err = k.Set(snmpx.SetVB{OID: rate.OID, Type: 0x42, Value: uint32(0)})
		k.Sayf("  rate 0: %s; burst now %s", orOK(errText(err)), one(burst.OID))
		return nil
	})
	k.Section("3. a notification filter, by configuration lines", func() error {
		err := k.MergeRunning("snmp-server filter sbslab 1.3.6.1.2.1.1 included\nsnmp-server filter sbslab 1.3.6.1.2.1.2 excluded")
		labkit.Wait(3e9)
		k.Sayf("  merge: %s", orOK(errText(err)))
		read("after two snmp-server filter lines")
		k.Say("  running: " + runningWith(k, "snmp-server filter"))
		err = k.MergeRunning("no snmp-server filter sbslab")
		labkit.Wait(3e9)
		k.Sayf("  no snmp-server filter sbslab: %s", orOK(errText(err)))
		k.Say("  filters now: " + firstN(rawWalk(k, gxFilter), 20))
		return nil
	})
	k.Section("4. a notification filter over SNMP", func() error {
		// INDEX { snmpNotifyFilterProfileName, IMPLIED snmpNotifyFilterSubtree }:
		// the name with its length, then the subtree's arcs.
		idx := "6.115.98.115.108.97.98.1.3.6.1.2.1.4"
		err := k.Set(snmpx.SetVB{OID: gxFilter + ".1.3." + idx, Type: 2, Value: int64(1)},
			snmpx.SetVB{OID: gxFilter + ".1.5." + idx, Type: 2, Value: int64(4)})
		k.Sayf("  type included + createAndGo: %s", orOK(errText(err)))
		k.Say("  filters: " + firstN(rawWalk(k, gxFilter), 20))
		err = k.Set(snmpx.SetVB{OID: gxFilter + ".1.5." + idx, Type: 2, Value: int64(6)})
		k.Sayf("  destroy: %s", orOK(errText(err)))
		return nil
	})
	k.Section("5. an ASV source over SNMP and ASV on port 4", func() error {
		desc := snmpx.SetVB{OID: gxAsv + ".83.1.3." + gxAsvIdx, Type: 4, Value: []byte("sbs lab")}
		rs := gxAsv + ".83.1.6." + gxAsvIdx
		err := k.Set(desc, snmpx.SetVB{OID: rs, Type: 2, Value: int64(4)})
		k.Sayf("  OUI 00-11-AA, description + createAndGo: %s", orOK(errText(err)))
		if err != nil {
			err = k.Set(snmpx.SetVB{OID: rs, Type: 2, Value: int64(4)})
			k.Sayf("  createAndGo alone: %s", orOK(errText(err)))
		}
		macIdx := "0.17.170.1.2.3.2"
		err = k.Set(snmpx.SetVB{OID: gxAsv + ".83.1.6." + macIdx, Type: 2, Value: int64(4)})
		k.Sayf("  MAC 00-11-AA-01-02-03 createAndGo: %s", orOK(errText(err)))
		err = k.Set(snmpx.SetVB{OID: gxAsv + ".80.0", Type: 2, Value: int64(11)})
		k.Sayf("  ASV VLAN 11: %s", orOK(errText(err)))
		err = k.Set(snmpx.SetVB{OID: gxAsv + ".84.1.1." + p, Type: 2, Value: int64(1)})
		k.Sayf("  ASV on port %s: %s", p, orOK(errText(err)))
		labkit.Wait(2e9)
		read("ASV sources made, VLAN 11, port on")
		k.Say("  running: " + runningWith(k, "surveillance-vlan", "interface gi1/0/"+p+" "))
		for _, i := range []string{gxAsvIdx, macIdx} {
			e := k.Set(snmpx.SetVB{OID: gxAsv + ".83.1.6." + i, Type: 2, Value: int64(6)})
			k.Sayf("  destroy %s: %s", i, orOK(errText(e)))
		}
		// The voice VLAN's restart: true starts the auto voice VLAN choice again.
		e := k.Set(snmpx.SetVB{OID: gxVoice + ".11.3.0", Type: 2, Value: int64(1)})
		k.Sayf("  auto voice VLAN refresh (restart): %s; reads %s", orOK(errText(e)), one(gxVoice+".11.3.0"))
		return nil
	})
	final := k.PutBackChanged(before, spec)
	read("put back")
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
