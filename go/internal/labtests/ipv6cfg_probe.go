package labtests

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ipv6cfg-probe: what the tables behind the switch GUI's IPv6 Configuration
// pages hold once each is set (MODULE-STANDARD rules 5 and 6): the ISATAP
// tunnel, router advertisement, the advertised prefixes, the default router
// list, the neighbor table, IPv6 prefix lists, IPv6 (standard) access lists
// and the DHCPv6 relay. It sets each from configuration lines first, reads
// the rows the switch made, takes them out again, then tries the SNMP
// writes the app will use, reads back and destroys them. Only VLAN 1 and
// documentation-range addresses are used. Nothing is saved.
func init() {
	register(Test{Name: "ipv6cfg-probe", Run: runIpv6CfgProbe, Minutes: 8,
		NotInAll: "a read-out for decoding the IPv6 Configuration tables, not a test of the app"})
}

const (
	v6pIfx       = 100000 // VLAN 1
	v6pTunIf     = vendor + ".122.11.1.1"
	v6pIsatap    = vendor + ".122.12.1.1.1"
	v6pIsaRS     = vendor + ".122.12.1.11.0"
	v6pIsaRob    = vendor + ".122.12.1.12.0"
	v6pTunStd    = "1.3.6.1.2.1.10.131.1.1.1.1"
	v6pRA        = "1.3.6.1.2.1.4.39.1"
	v6pRlRA      = vendor + ".129.7.1"
	v6pRAPrefix  = vendor + ".129.6.1"
	v6pNbr       = "1.3.6.1.2.1.4.35.1"
	v6pRlNbr     = vendor + ".26.22.1"
	v6pNbrClear  = vendor + ".129.10.1"
	v6pDefRtr    = "1.3.6.1.2.1.4.37.1"
	v6pStatic    = vendor + ".26.28.1"
	v6pPrefList  = vendor + ".212.1.1"
	v6pPrefInfo  = vendor + ".212.2.1"
	v6pStdAcl    = vendor + ".207.1.1"
	v6pStdFree   = vendor + ".207.2.0"
	v6pStdName   = vendor + ".207.3.1"
	v6pRelayIf   = vendor + ".214.3.1.1"
	v6pRelayGlob = vendor + ".214.3.2.1"
	v6pRelayIfD  = vendor + ".214.3.3.1"
)

// v6pIdx is an IPv6 address as an OID index part: type 2, length 16, bytes.
func v6pIdx(a string) string {
	ip := net.ParseIP(a).To16()
	parts := []string{"2", "16"}
	for _, b := range ip {
		parts = append(parts, strconv.Itoa(int(b)))
	}
	return strings.Join(parts, ".")
}

func v6pBytes(a string) []byte { return []byte(net.ParseIP(a).To16()) }

// v6pName is a name as an OID index part: length, then its bytes.
func v6pName(n string) string {
	parts := []string{strconv.Itoa(len(n))}
	for _, c := range []byte(n) {
		parts = append(parts, strconv.Itoa(int(c)))
	}
	return strings.Join(parts, ".")
}

func runIpv6CfgProbe(k *labkit.Kit, a Args) int {
	ifx := strconv.Itoa(v6pIfx)
	raObjs := []string{}
	for _, c := range []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11} {
		raObjs = append(raObjs, v6pRA+"."+strconv.Itoa(c)+"."+ifx)
	}
	for _, c := range []int{1, 2, 3} {
		raObjs = append(raObjs, v6pRlRA+"."+strconv.Itoa(c)+"."+ifx)
	}
	spec := labkit.Spec{Objects: append([]string{v6pIsaRS, v6pIsaRob}, raObjs...),
		Tables: []string{v6pTunIf, v6pIsatap, v6pRAPrefix, v6pNbr, v6pStatic, v6pPrefList, v6pStdAcl, v6pRelayIf, v6pRelayGlob, v6pRelayIfD}}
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
		for _, t := range []struct{ n, oid string }{
			{"tunnel (rl)", v6pTunIf}, {"tunnel (std)", v6pTunStd}, {"isatap conf", v6pIsatap}, {"isatap RS interval", v6pIsaRS}, {"isatap robustness", v6pIsaRob},
			{"RA (std)", v6pRA}, {"RA (rl)", v6pRlRA}, {"RA prefixes", v6pRAPrefix},
			{"neighbors", v6pNbr}, {"neighbors (rl)", v6pRlNbr}, {"neighbor clear", v6pNbrClear},
			{"default routers", v6pDefRtr}, {"static routes", v6pStatic},
			{"prefix lists", v6pPrefList}, {"prefix list info", v6pPrefInfo},
			{"std ACL", v6pStdAcl}, {"std ACL free index", v6pStdFree}, {"std ACL names", v6pStdName},
			{"relay interfaces", v6pRelayIf}, {"relay global", v6pRelayGlob}, {"relay interface destinations", v6pRelayIfD},
		} {
			k.Sayf("  %s: %s", t.n, first(t.oid, 80))
		}
	}
	read("as found")
	k.Say("  running: " + runningWith(k, "interface tunnel", "tunnel ", "ipv6 nd", "ipv6 neighbor", "ipv6 default-gateway", "ipv6 route", "ipv6 prefix-list", "ipv6 access-list", "ipv6 dhcp relay"))

	// 1. The rows the switch makes itself, from configuration lines.
	k.Section("1. set from configuration lines", func() error {
		lines := strings.Join([]string{
			"interface tunnel 1",
			"tunnel mode ipv6ip isatap",
			"tunnel source auto",
			"tunnel isatap router SBSLAB",
			"exit",
			"tunnel isatap solicitation-interval 20",
			"tunnel isatap robustness 4",
			"interface vlan 1",
			"ipv6 nd router-preference high",
			"ipv6 nd ra interval 700 300",
			"ipv6 nd ra lifetime 1700",
			"ipv6 nd ra hop-limit 60",
			"ipv6 nd managed-config-flag",
			"ipv6 nd other-config-flag",
			"ipv6 nd reachable-time 5000",
			"ipv6 nd ns-interval 2000",
			"ipv6 nd advertisement-interval",
			"ipv6 nd prefix 2001:db8:5::/64 3600 1800 no-autoconfig",
			"ipv6 dhcp relay destination 2001:db8::548",
			"exit",
			"ipv6 neighbor fe80::99 vlan 1 00:11:22:33:44:99",
			"ipv6 default-gateway fe80::1%vlan1",
			"ipv6 prefix-list sbs-lab seq 5 permit 2001:db8::/32 ge 48 le 64",
			"ipv6 prefix-list sbs-lab seq 10 deny 2001:db8:9::/48",
			"ipv6 prefix-list sbs-lab description sbs lab list",
			"ipv6 access-list sbs-lab-acl permit 2001:db8:1::/48",
			"ipv6 access-list sbs-lab-acl deny any",
			"ipv6 dhcp relay destination 2001:db8::547",
		}, "\n")
		err := k.MergeRunning(lines)
		labkit.Wait(3e9)
		k.Sayf("  merge: %s", orOK(errText(err)))
		read("after the configuration lines")
		k.Say("  running: " + runningWith(k, "interface tunnel", "tunnel ", "ipv6 nd", "ipv6 neighbor", "ipv6 default-gateway", "ipv6 route", "ipv6 prefix-list", "ipv6 access-list", "ipv6 dhcp relay", "interface vlan 1"))
		undo := strings.Join([]string{
			"interface vlan 1",
			"no ipv6 dhcp relay destination 2001:db8::548",
			"no ipv6 nd prefix 2001:db8:5::/64",
			"no ipv6 nd router-preference",
			"no ipv6 nd ra interval",
			"no ipv6 nd ra lifetime",
			"no ipv6 nd ra hop-limit",
			"no ipv6 nd managed-config-flag",
			"no ipv6 nd other-config-flag",
			"no ipv6 nd reachable-time",
			"no ipv6 nd ns-interval",
			"no ipv6 nd advertisement-interval",
			"exit",
			"no ipv6 dhcp relay destination 2001:db8::547",
			"no ipv6 neighbor fe80::99 vlan 1",
			"no ipv6 default-gateway fe80::1%vlan1",
			"no ipv6 prefix-list sbs-lab",
			"no ipv6 access-list sbs-lab-acl",
			"no tunnel isatap solicitation-interval",
			"no tunnel isatap robustness",
			"interface tunnel 1",
			"no tunnel isatap router",
			"no tunnel source",
			"no tunnel mode ipv6ip",
			"exit",
			"no interface tunnel 1",
		}, "\n")
		err = k.MergeRunning(undo)
		labkit.Wait(3e9)
		k.Sayf("  undo merge: %s", orOK(errText(err)))
		read("after the undo lines")
		return nil
	})

	// 2. The SNMP writes the app would send, each read back and taken out.
	set := func(label string, vbs ...snmpx.SetVB) bool {
		err := k.Set(vbs...)
		k.Sayf("  %s: %s", label, orOK(errText(err)))
		return err == nil
	}
	i := func(o string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: o, Type: 2, Value: v} }
	g := func(o string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: o, Type: 0x42, Value: v} }
	oct := func(o string, v []byte) snmpx.SetVB { return snmpx.SetVB{OID: o, Type: 4, Value: v} }

	k.Section("2a. prefix list over SNMP", func() error {
		n := "2." + v6pName("sbs-snmp")
		r5, r9 := n+".5", n+".9"
		ok := set("rule createAndGo", i(v6pPrefList+".13."+r5, 4), i(v6pPrefList+".4."+r5, 1), i(v6pPrefList+".5."+r5, 2),
			oct(v6pPrefList+".6."+r5, v6pBytes("2001:db8::")), i(v6pPrefList+".7."+r5, 32), i(v6pPrefList+".8."+r5, 2),
			i(v6pPrefList+".9."+r5, 48), i(v6pPrefList+".10."+r5, 64))
		if !ok {
			set("rule createAndGo, no ge/le", i(v6pPrefList+".13."+r5, 4), i(v6pPrefList+".4."+r5, 1), i(v6pPrefList+".5."+r5, 2),
				oct(v6pPrefList+".6."+r5, v6pBytes("2001:db8::")), i(v6pPrefList+".7."+r5, 32), i(v6pPrefList+".8."+r5, 2))
		}
		set("description createAndGo", i(v6pPrefList+".13."+r9, 4), i(v6pPrefList+".4."+r9, 2), oct(v6pPrefList+".11."+r9, []byte("snmp desc")))
		k.Say("  prefix lists: " + first(v6pPrefList, 60))
		k.Say("  info: " + first(v6pPrefInfo, 30))
		set("destroy description", i(v6pPrefList+".13."+r9, 6))
		set("destroy rule", i(v6pPrefList+".13."+r5, 6))
		k.Say("  after: " + first(v6pPrefList, 20))
		return nil
	})
	k.Section("2b. IPv6 access list over SNMP", func() error {
		free, _ := k.Num(v6pStdFree)
		r := v6pName("sbs-snmp-acl") + "." + strconv.FormatInt(free, 10)
		ok := set(fmt.Sprintf("ACE %d createAndGo (src ipv6 prefix, dst ipv6any)", free), i(v6pStdAcl+".12."+r, 4), i(v6pStdAcl+".3."+r, 4), i(v6pStdAcl+".4."+r, 2),
			oct(v6pStdAcl+".5."+r, v6pBytes("2001:db8:1::")), g(v6pStdAcl+".6."+r, 48), i(v6pStdAcl+".7."+r, 3), i(v6pStdAcl+".11."+r, 2))
		if !ok {
			set("ACE createAndGo (src ipv6 prefix only)", i(v6pStdAcl+".12."+r, 4), i(v6pStdAcl+".3."+r, 4), i(v6pStdAcl+".4."+r, 2),
				oct(v6pStdAcl+".5."+r, v6pBytes("2001:db8:1::")), g(v6pStdAcl+".6."+r, 48), i(v6pStdAcl+".11."+r, 2))
		}
		k.Say("  std ACL: " + first(v6pStdAcl, 40) + " | names: " + first(v6pStdName, 10))
		set("destroy ACE", i(v6pStdAcl+".12."+r, 6))
		k.Say("  after: " + first(v6pStdAcl, 20) + " | names: " + first(v6pStdName, 10))
		return nil
	})
	k.Section("2c. DHCPv6 relay over SNMP", func() error {
		gk := v6pIdx("2001:db8::547") + ".0"
		set("global destination createAndGo", i(v6pRelayGlob+".4."+gk, 4))
		k.Say("  global: " + first(v6pRelayGlob, 20))
		set("global destroy", i(v6pRelayGlob+".4."+gk, 6))
		set("interface list createAndGo", i(v6pRelayIf+".2."+ifx, 4))
		dk := ifx + "." + v6pIdx("2001:db8::548") + ".0"
		set("interface destination createAndGo", i(v6pRelayIfD+".5."+dk, 4))
		k.Say("  interfaces: " + first(v6pRelayIf, 10) + " | destinations: " + first(v6pRelayIfD, 20))
		set("interface destination destroy", i(v6pRelayIfD+".5."+dk, 6))
		set("interface list destroy", i(v6pRelayIf+".2."+ifx, 6))
		k.Say("  after: " + first(v6pRelayIf, 10) + " | " + first(v6pRelayIfD, 10))
		return nil
	})
	k.Section("2d. neighbor over SNMP", func() error {
		for _, t := range []struct{ label, idx string }{
			{"ipv6 fe80::98", ifx + "." + v6pIdx("fe80::98")},
		} {
			ok := set("static "+t.label+" createAndGo", i(v6pNbr+".8."+t.idx, 4), oct(v6pNbr+".4."+t.idx, []byte{0, 0x11, 0x22, 0x33, 0x44, 0x98}), i(v6pNbr+".6."+t.idx, 4))
			if !ok {
				set("static "+t.label+" createAndGo, no type", i(v6pNbr+".8."+t.idx, 4), oct(v6pNbr+".4."+t.idx, []byte{0, 0x11, 0x22, 0x33, 0x44, 0x98}))
			}
			k.Say("  neighbors: " + first(v6pNbr, 30))
			set("destroy", i(v6pNbr+".8."+t.idx, 6))
		}
		k.Say("  after: " + first(v6pNbr, 20))
		return nil
	})
	k.Section("2e. RA prefix over SNMP", func() error {
		pk := ifx + ".2." + v6pIdx("2001:db8:6::") + ".64"
		ok := set("prefix createAndGo", i(v6pRAPrefix+".12."+pk, 4), i(v6pRAPrefix+".7."+pk, 1), i(v6pRAPrefix+".8."+pk, 1), i(v6pRAPrefix+".9."+pk, 1),
			g(v6pRAPrefix+".10."+pk, 1800), g(v6pRAPrefix+".11."+pk, 3600))
		if !ok {
			set("prefix createAndGo alone", i(v6pRAPrefix+".12."+pk, 4))
		}
		k.Say("  RA prefixes: " + first(v6pRAPrefix, 40))
		set("destroy", i(v6pRAPrefix+".12."+pk, 6))
		k.Say("  after: " + first(v6pRAPrefix, 20))
		return nil
	})
	k.Section("2f. router advertisement over SNMP", func() error {
		set("max interval 700", g(v6pRA+".3."+ifx, 700))
		set("min interval 250", g(v6pRA+".4."+ifx, 250))
		set("managed flag true", i(v6pRA+".5."+ifx, 1))
		set("reachable time 5000", g(v6pRA+".8."+ifx, 5000))
		set("retransmit 2000", g(v6pRA+".9."+ifx, 2000))
		set("hop limit 60", g(v6pRA+".10."+ifx, 60))
		set("lifetime 1700", g(v6pRA+".11."+ifx, 1700))
		set("send adverts false (suppress)", i(v6pRA+".2."+ifx, 2))
		set("router preference high", i(v6pRlRA+".2."+ifx, 3))
		set("interval option true", i(v6pRlRA+".1."+ifx, 1))
		k.Say("  RA: " + first(v6pRA, 20) + " | rl: " + first(v6pRlRA, 6))
		k.Say("  running: " + runningWith(k, "ipv6 nd", "interface vlan 1"))
		return nil
	})
	k.Section("2g. ISATAP tunnel over SNMP", func() error {
		t := "3000"
		ok := set("tunnel createAndGo isatap auto", i(v6pTunIf+".5."+t, 4), i(v6pTunIf+".1."+t, 13), i(v6pTunIf+".2."+t, 2))
		if !ok {
			ok = set("tunnel createAndGo alone", i(v6pTunIf+".5."+t, 4))
			if ok {
				set("encaps isatap", i(v6pTunIf+".1."+t, 13))
			}
		}
		set("isatap router name createAndGo", i(v6pIsatap+".2."+t, 4), oct(v6pIsatap+".1."+t, []byte("SBSSNMP")))
		set("RS interval 30", g(v6pIsaRS, 30))
		set("robustness 5", g(v6pIsaRob, 5))
		k.Say("  tunnel: " + first(v6pTunIf, 10) + " | std: " + first(v6pTunStd, 12) + " | isatap: " + first(v6pIsatap, 6))
		set("isatap conf destroy", i(v6pIsatap+".2."+t, 6))
		set("tunnel destroy", i(v6pTunIf+".5."+t, 6))
		k.Say("  after: " + first(v6pTunIf, 10) + " | " + first(v6pIsatap, 6))
		return nil
	})
	k.Section("2h. default router over SNMP", func() error {
		// ::/0 via fe80::1 on VLAN 1: next hop type ipv6z (4), 20 bytes, zone the ifIndex.
		ll := net.ParseIP("fe80::1").To16()
		parts := []string{"4", "20"}
		for _, b := range ll {
			parts = append(parts, strconv.Itoa(int(b)))
		}
		u := uint32(v6pIfx)
		parts = append(parts, strconv.Itoa(int(u>>24&255)), strconv.Itoa(int(u>>16&255)), strconv.Itoa(int(u>>8&255)), strconv.Itoa(int(u&255)))
		rk := v6pIdx("::") + ".0." + strings.Join(parts, ".") + "." + ifx
		ok := set("::/0 via fe80::1%vlan1 createAndGo", i(v6pStatic+".10."+rk, 4), g(v6pStatic+".7."+rk, 1), i(v6pStatic+".8."+rk, 4))
		if !ok {
			rk2 := v6pIdx("::") + ".0." + v6pIdx("fe80::1") + "." + ifx
			ok = set("::/0 via fe80::1 (type 2) createAndGo", i(v6pStatic+".10."+rk2, 4), g(v6pStatic+".7."+rk2, 1), i(v6pStatic+".8."+rk2, 4))
			if ok {
				rk = rk2
			}
		}
		k.Say("  static routes: " + first(v6pStatic, 40) + " | default routers: " + first(v6pDefRtr, 10))
		if ok {
			set("destroy", i(v6pStatic+".10."+rk, 6))
		}
		k.Say("  after: " + first(v6pStatic, 20))
		return nil
	})
	k.Section("3. put back", func() error {
		final := k.PutBackChanged(before, spec)
		k.Say("  still different: " + strings.Join(final, " | "))
		read("put back")
		k.Say("  running: " + runningWith(k, "interface tunnel", "tunnel ", "ipv6 nd", "ipv6 neighbor", "ipv6 default-gateway", "ipv6 route", "ipv6 prefix-list", "ipv6 access-list", "ipv6 dhcp relay"))
		return nil
	})
	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
