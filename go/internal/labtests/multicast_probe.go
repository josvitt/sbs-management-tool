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
// as found, then makes a real row of each kind on gi1/0/5, gi1/0/6 and
// VLAN 11, by configuration lines first and over SNMP second, reads again,
// and takes each back out. Nothing is saved.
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
	spec := labkit.Spec{Objects: objs, Tables: []string{mpFwdAll, mpFwdUnreg, mpMgmdRouter, mpMgmdExt}}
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
	running := func() {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Say("  running: fetch failed: " + err.Error())
			return
		}
		k.Say("  running: " + labkit.JSON(mcastLines(t)))
	}
	merge := func(what, text string) {
		var err error
		for i := 0; i < 3; i++ {
			if err = k.MergeRunning(text); err == nil || !strings.Contains(err.Error(), "locked") {
				break
			}
			labkit.Wait(5 * time.Second)
		}
		k.Sayf("  %s: %s", what, orOK(errText(err)))
		labkit.Wait(3 * time.Second)
	}
	set := func(what string, vbs ...snmpx.SetVB) {
		err := k.Set(vbs...)
		k.Sayf("  SET %s: %s", what, orOK(errText(err)))
	}
	read("as found")
	running()

	k.Section("1. Properties: bridge multicast filtering and VLAN 11 forwarding method", func() error {
		set("bridge multicast filtering on", snmpx.SetVB{OID: mpBridge, Type: 2, Value: int64(1)})
		set("VLAN 11 IPv4 forwarding ip-group", snmpx.SetVB{OID: mpMgrInet + ".3.1." + mpVlan, Type: 2, Value: int64(2)})
		set("VLAN 11 IPv6 forwarding ip-src-group", snmpx.SetVB{OID: mpMgrInet + ".3.2." + mpVlan, Type: 2, Value: int64(3)})
		labkit.Wait(2 * time.Second)
		read("filtering on, VLAN 11 by IP group (v4) and source (v6)")
		running()
		return nil
	})
	k.Section("2. Multicast Router Port, Forward All, Unregistered Multicast on VLAN 11", func() error {
		p5 := []byte{0x08} // port 5
		p56 := []byte{0x0c}
		set("IPv4 mrouter static gi5", snmpx.SetVB{OID: mpSnoopVlan + ".11.1." + mpVlan, Type: 4, Value: p5})
		set("IPv6 mrouter forbidden gi6", snmpx.SetVB{OID: mpSnoopVlan + ".12.2." + mpVlan, Type: 4, Value: []byte{0x04}})
		set("forward all static gi5", snmpx.SetVB{OID: mpFwdAll + ".1.2." + mpVlan, Type: 4, Value: p5})
		set("forward all forbidden gi6", snmpx.SetVB{OID: mpFwdAll + ".1.3." + mpVlan, Type: 4, Value: []byte{0x04}})
		set("unregistered filtering gi5 gi6", snmpx.SetVB{OID: mpUnreg, Type: 4, Value: p56})
		labkit.Wait(2 * time.Second)
		read("port lists set")
		running()
		return nil
	})
	k.Section("3. IGMP and MLD interface settings by configuration lines", func() error {
		merge("gi1/0/5 igmp and mld lines", "interface gi1/0/5\nip igmp version 2\nip igmp robustness 3\nip igmp query-interval 200\n"+
			"ip igmp query-max-response-time 15\nip igmp last-member-query-interval 2000\nip multicast ttl-threshold 5\n"+
			"ipv6 mld version 1\nipv6 mld robustness 4\nipv6 mld query-interval 300\nexit")
		read("gi1/0/5 with IGMP and MLD settings")
		running()
		return nil
	})
	k.Section("4. IGMP proxy by configuration lines", func() error {
		merge("igmp proxy globals", "ip multicast-routing igmp-proxy\nip igmp-proxy downstream protected\n")
		merge("vlan 1 downstream of vlan 998", "interface vlan 1\nip igmp-proxy vlan 998\nexit")
		read("IGMP proxy on")
		running()
		merge("igmp proxy off", "interface vlan 1\nno ip igmp-proxy\nexit\nno ip igmp-proxy downstream protected\nno ip multicast-routing")
		return nil
	})
	k.Section("5. IGMP interface row over SNMP on gi1/0/6", func() error {
		row := ".6.1"
		set("mgmdRouterInterfaceStatus createAndGo", snmpx.SetVB{OID: mpMgmdRouter + ".1.5" + row, Type: 2, Value: int64(4)})
		set("version 1", snmpx.SetVB{OID: mpMgmdRouter + ".1.6" + row, Type: 66, Value: uint64(1)})
		set("robustness 5", snmpx.SetVB{OID: mpMgmdRouter + ".1.14" + row, Type: 66, Value: uint64(5)})
		read("gi1/0/6 row over SNMP")
		set("mgmdRouterInterfaceStatus destroy", snmpx.SetVB{OID: mpMgmdRouter + ".1.5" + row, Type: 2, Value: int64(6)})
		return nil
	})
	k.Section("6. put back", func() error {
		merge("gi1/0/5 lines out", "interface gi1/0/5\nno ip igmp version\nno ip igmp robustness\nno ip igmp query-interval\n"+
			"no ip igmp query-max-response-time\nno ip igmp last-member-query-interval\nno ip multicast ttl-threshold\n"+
			"no ipv6 mld version\nno ipv6 mld robustness\nno ipv6 mld query-interval\nexit")
		return nil
	})
	final := k.PutBackChanged(before, spec)
	read("put back")
	running()
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// mcastLines are the running config's multicast lines, each under its
// interface when it sits in one.
func mcastLines(config string) []string {
	got := []string{}
	iface := ""
	for _, l := range strings.Split(config, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "interface ") {
			iface = strings.TrimPrefix(l, "interface ") + ": "
			continue
		}
		if l == "exit" || l == "!" {
			iface = ""
			continue
		}
		low := strings.ToLower(l)
		for _, w := range []string{"igmp", "mld", "multicast", "bridge multicast", "ipv6 routing", "ip routing"} {
			if strings.Contains(low, w) {
				got = append(got, iface+l)
				break
			}
		}
	}
	return got
}
