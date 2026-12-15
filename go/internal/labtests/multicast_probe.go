package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// multicast-probe: what the switch holds behind the GUI's Multicast pages
// the app does not have yet (Properties, IGMP and MLD Interface Settings,
// IGMP and MLD Proxy, Multicast Router Port, Forward All and Unregistered
// Multicast), for decoding them (MODULE-STANDARD rules 5 and 6). It reads
// as found, then over SNMP alone (no TFTP) makes an IGMP and an MLD
// router row on gi1/0/6, sets each column, makes gi1/0/6 an IGMP and MLD
// proxy downstream of gi1/0/5, reads each, and takes each back out. With
// --bridge it first sets the bridge's settings on VLAN 11 too. Nothing is
// saved.
func init() {
	register(Test{Name: "multicast-probe", Run: runMulticastProbe, Minutes: 15,
		NotInAll: "a read-out for decoding the Multicast tables, not a test of the app"})
}

const (
	mpBridge     = vendor + ".55.1.0"   // rlMacMulticastEnable
	mpUnreg      = vendor + ".55.4.1.0" // rlMacMulticastUnregFilterEnable
	mpMgrInet    = vendor + ".117.2.1"  // rlBrgMulticastInetManagerEntry
	mpMgr        = vendor + ".117.1.1"  // rlBrgMulticastManagerEntry
	mpSnoopVlan  = vendor + ".55.5.5.1" // rlIgmpMldSnoopVlanEntry
	mpIpm4       = vendor + ".46.1.0"   // rlIpmRouterEnable
	mpIpm6       = vendor + ".46.8.0"   // rlIpmv6RouterEnable
	mpIgmpDown   = vendor + ".225.2.0"  // rlIgmpProxyDownOnly
	mpMldDown    = vendor + ".225.3.0"
	mpIgmpSsm    = vendor + ".225.4.0"
	mpMldSsm     = vendor + ".225.5.0"
	mpMgmdExt    = vendor + ".225.1"        // rlMgmdInterfaceExtTable
	mpMgmdRouter = "1.3.6.1.2.1.185.1.2"    // mgmdRouterInterfaceTable
	mpFwdAll     = "1.3.6.1.2.1.17.7.1.2.4" // dot1qForwardAllTable
	mpFwdUnreg   = "1.3.6.1.2.1.17.7.1.2.5" // dot1qForwardUnregisteredTable
	mpVlan       = "11"
)

// mpVlans are the VLANs .253 has; mpTypes the snoop table's address types.
var mpVlans = []string{"1", "10", "11", "998"}

func runMulticastProbe(k *labkit.Kit, a Args) int {
	objs := []string{mpBridge, mpUnreg, mpIpm4, mpIpm6, mpIgmpDown, mpMldDown, mpIgmpSsm, mpMldSsm}
	for _, t := range []string{"1", "2"} {
		for _, v := range mpVlans {
			objs = append(objs, mpMgrInet+".3."+t+"."+v)
			for _, c := range []string{"3", "4", "11", "12"} {
				objs = append(objs, mpSnoopVlan+"."+c+"."+t+"."+v)
			}
		}
	}
	for _, v := range mpVlans {
		objs = append(objs, mpMgr+".2."+v)
	}
	spec := labkit.Spec{Objects: objs, Tables: []string{mpFwdAll + ".1.2", mpFwdAll + ".1.3", mpFwdUnreg, mpMgmdRouter, mpMgmdExt}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	show := func(oid string) string {
		vbs, err := k.Get(oid)
		if err != nil || len(vbs) != 1 {
			return "?" + errText(err)
		}
		if vbs[0].Missing != "" {
			return vbs[0].Missing
		}
		if b, ok := vbs[0].Value.([]byte); ok {
			s := strings.TrimRight(fmt.Sprintf("%x", b), "0")
			if printable(b) && len(b) > 0 {
				s += "(" + string(b) + ")"
			}
			return "hex:" + s + fmt.Sprintf(" [%d bytes]", len(b))
		}
		return fmt.Sprint(vbs[0].Value)
	}
	read := func(when string) {
		k.Say("---- " + when)
		for _, o := range []struct{ n, oid string }{{"bridge multicast filtering (rlMacMulticastEnable)", mpBridge},
			{"unregistered filtering ports (rlMacMulticastUnregFilterEnable)", mpUnreg},
			{"rlIpmRouterEnable", mpIpm4}, {"rlIpmv6RouterEnable", mpIpm6},
			{"rlIgmpProxyDownOnly", mpIgmpDown}, {"rlMldProxyDownOnly", mpMldDown},
			{"rlIgmpProxySsmAcl", mpIgmpSsm}, {"rlMldProxySsmAcl", mpMldSsm}} {
			k.Sayf("  %s = %s", o.n, show(o.oid))
		}
		for _, t := range []string{"1", "2"} {
			for _, v := range mpVlans {
				k.Sayf("  type %s VLAN %s: forwarding admin %s oper %s; snoop %s learn %s; mrouter learned %s static %s forbidden %s", t, v,
					show(mpMgrInet+".3."+t+"."+v), show(mpMgrInet+".4."+t+"."+v), show(mpSnoopVlan+".3."+t+"."+v), show(mpSnoopVlan+".4."+t+"."+v),
					show(mpSnoopVlan+".10."+t+"."+v), show(mpSnoopVlan+".11."+t+"."+v), show(mpSnoopVlan+".12."+t+"."+v))
			}
		}
		for _, v := range mpVlans {
			k.Sayf("  old manager VLAN %s: admin %s oper %s", v, show(mpMgr+".2."+v), show(mpMgr+".3."+v))
		}
		k.Say("  forward all: " + firstN(rawWalk(k, mpFwdAll), 40))
		k.Say("  forward unregistered: " + firstN(rawWalk(k, mpFwdUnreg), 40))
		k.Say("  mgmd router interfaces: " + firstN(rawWalk(k, mpMgmdRouter), 200))
		k.Say("  rl mgmd interface ext: " + firstN(rawWalk(k, mpMgmdExt), 200))
	}
	set := func(what string, vbs ...snmpx.SetVB) {
		err := k.Set(vbs...)
		k.Sayf("  SET %s: %s", what, orOK(errText(err)))
	}
	read("as found")
	if a.Flag("bridge") {
		bridgeSteps(k, set, read)
	}
	k.Say("  IP interfaces (ipAdEntIfIndex): " + firstN(rawWalk(k, "1.3.6.1.2.1.4.20.1.2"), 20))
	router := func(when string) {
		k.Say("---- " + when)
		k.Say("  mgmd router interfaces: " + firstN(rawWalk(k, mpMgmdRouter), 200))
		k.Say("  rl mgmd interface ext: " + firstN(rawWalk(k, mpMgmdExt), 200))
		k.Sayf("  rlIpmRouterEnable = %s; rlIpmv6RouterEnable = %s", show(mpIpm4), show(mpIpm6))
	}
	for _, fam := range []string{"1", "2"} {
		word := map[string]string{"1": "IGMP", "2": "MLD"}[fam]
		row := ".6." + fam
		k.Section("3"+fam+". "+word+" interface row over SNMP on gi1/0/6, defaults then each column", func() error {
			set("createAndGo alone", snmpx.SetVB{OID: mpMgmdRouter + ".1.5" + row, Type: 2, Value: int64(4)})
			router(word + " row as the switch made it")
			for _, c := range []struct {
				n   string
				col string
				v   uint64
			}{{"version 2", ".1.6", 2}, {"query interval 200", ".1.4", 200}, {"max response 150 (tenths)", ".1.7", 150},
				{"robustness 3", ".1.14", 3}, {"last member query interval 20 (tenths)", ".1.15", 20}} {
				set(c.n, snmpx.SetVB{OID: mpMgmdRouter + c.col + row, Type: 66, Value: c.v})
			}
			set("ext admin status up", snmpx.SetVB{OID: mpMgmdExt + ".1.15" + row, Type: 2, Value: int64(1)})
			router(word + " row with each column set")
			set("destroy", snmpx.SetVB{OID: mpMgmdRouter + ".1.5" + row, Type: 2, Value: int64(6)})
			router(word + " row destroyed")
			return nil
		})
	}
	k.Section("4. IGMP proxy over SNMP: gi1/0/6 downstream of gi1/0/5", func() error {
		set("rlIpmRouterEnable igmp-proxy(3)", snmpx.SetVB{OID: mpIpm4, Type: 2, Value: int64(3)})
		router("IGMP proxy routing on")
		set("gi1/0/6 row createAndGo with proxy ifIndex 5", snmpx.SetVB{OID: mpMgmdRouter + ".1.12.6.1", Type: 2, Value: int64(5)},
			snmpx.SetVB{OID: mpMgmdRouter + ".1.5.6.1", Type: 2, Value: int64(4)})
		if v := show(mpMgmdRouter + ".1.5.6.1"); v != "1" {
			set("gi1/0/6 row createAndGo alone", snmpx.SetVB{OID: mpMgmdRouter + ".1.5.6.1", Type: 2, Value: int64(4)})
			set("then proxy ifIndex 5", snmpx.SetVB{OID: mpMgmdRouter + ".1.12.6.1", Type: 2, Value: int64(5)})
		}
		router("gi1/0/6 downstream of gi1/0/5")
		set("downstream protected enabled(1)", snmpx.SetVB{OID: mpMgmdExt + ".1.18.6.1", Type: 2, Value: int64(1)})
		set("downstream protected disabled(2)", snmpx.SetVB{OID: mpMgmdExt + ".1.18.6.1", Type: 2, Value: int64(2)})
		router("downstream protection set")
		set("proxy ifIndex 0", snmpx.SetVB{OID: mpMgmdRouter + ".1.12.6.1", Type: 2, Value: int64(0)})
		router("proxy ifIndex 0")
		set("destroy gi1/0/6 row", snmpx.SetVB{OID: mpMgmdRouter + ".1.5.6.1", Type: 2, Value: int64(6)})
		set("rlIpmRouterEnable disabled(1)", snmpx.SetVB{OID: mpIpm4, Type: 2, Value: int64(1)})
		return nil
	})
	k.Section("5. MLD proxy over SNMP (IPv6 routing is off)", func() error {
		set("rlIpmv6RouterEnable 3", snmpx.SetVB{OID: mpIpm6, Type: 2, Value: int64(3)})
		router("MLD proxy asked for")
		set("gi1/0/6 MLD row with proxy ifIndex 5", snmpx.SetVB{OID: mpMgmdRouter + ".1.12.6.2", Type: 2, Value: int64(5)},
			snmpx.SetVB{OID: mpMgmdRouter + ".1.5.6.2", Type: 2, Value: int64(4)})
		router("MLD downstream row")
		set("destroy gi1/0/6 MLD row", snmpx.SetVB{OID: mpMgmdRouter + ".1.5.6.2", Type: 2, Value: int64(6)})
		set("rlIpmv6RouterEnable disabled(1)", snmpx.SetVB{OID: mpIpm6, Type: 2, Value: int64(1)})
		return nil
	})
	k.Section("6. put back any row left", func() error {
		for _, ix := range []string{".6.1", ".6.2"} {
			if show(mpMgmdRouter+".1.5"+ix) == "1" {
				set("destroy "+ix, snmpx.SetVB{OID: mpMgmdRouter + ".1.5" + ix, Type: 2, Value: int64(6)})
			}
		}
		return nil
	})
	final := k.PutBackChanged(before, spec)
	read("put back")
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// bridgeSteps are the bridge writes (Properties, router ports, Forward All,
// unregistered), run with --bridge; their answers are in SWITCH-NOTES.
func bridgeSteps(k *labkit.Kit, set func(string, ...snmpx.SetVB), read func(string)) {
	set("bridge multicast filtering on", snmpx.SetVB{OID: mpBridge, Type: 2, Value: int64(1)})
	set("VLAN 11 IPv4 forwarding ip-group", snmpx.SetVB{OID: mpMgrInet + ".3.1." + mpVlan, Type: 2, Value: int64(2)})
	set("VLAN 11 IPv6 forwarding ip-src-group", snmpx.SetVB{OID: mpMgrInet + ".3.2." + mpVlan, Type: 2, Value: int64(3)})
	set("IPv4 mrouter static gi5", snmpx.SetVB{OID: mpSnoopVlan + ".11.1." + mpVlan, Type: 4, Value: []byte{0x08}})
	set("IPv6 mrouter forbidden gi6", snmpx.SetVB{OID: mpSnoopVlan + ".12.2." + mpVlan, Type: 4, Value: []byte{0x04}})
	set("forward all static gi5", snmpx.SetVB{OID: mpFwdAll + ".1.2." + mpVlan, Type: 4, Value: []byte{0x08}})
	set("forward all forbidden gi6", snmpx.SetVB{OID: mpFwdAll + ".1.3." + mpVlan, Type: 4, Value: []byte{0x04}})
	set("unregistered filtering gi5 gi6", snmpx.SetVB{OID: mpUnreg, Type: 4, Value: []byte{0x0c}})
	labkit.Wait(2 * time.Second)
	read("bridge settings set")
}
