package labtests

import (
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// dhcpsrv-probe: what the DHCP server tables (CISCOSB-dhcp rsDHCP, vendor
// .38: rlDhcpSrvDynamicTable, ConfParams, IpAddr, OptionParams), the UDP
// relay table (CISCOSB-udp rsUdpRelayTable, vendor .42.1) and the option 82
// objects (CISCOSB-bridgesecurity rlIpDhcpOpt82, vendor .112) hold once the
// switch has a network pool, an excluded range, a static host, a pool option
// and a UDP relay, for the DHCP Server, Option 82 Settings and UDP Relay/IP
// Helper pages (MODULE-STANDARD rules 5 and 6).
//
// The rows are made twice: by configuration lines (the switch's own rows,
// decoded byte for byte) and then over SNMP (which forms the switch takes).
// Every address is in 198.51.100.0/24 and 198.51.101.0/24 (TEST-NET-2),
// which no interface of the lab switch has, so the DHCP server never hands
// out an address on the lab network even while it is on. Everything made is
// taken out again and the tables compared with how they were. Nothing is
// saved.
func init() {
	register(Test{Name: "dhcpsrv-probe", Run: runDhcpSrvProbe, Minutes: 10,
		NotInAll: "a read-out for decoding the DHCP server, UDP relay and option 82 tables, not a test of the app"})
}

const (
	dsBase     = vendor + ".38"
	dsEnable   = dsBase + ".30.0"
	dsIPAddr   = dsBase + ".45.1"
	dsDynamic  = dsBase + ".46.1"
	dsConf     = dsBase + ".47.1"
	dsOption   = dsBase + ".57.1"
	dsUDPRelay = vendor + ".42.1.1"
	dsO82Ins   = vendor + ".112.1.8.0"
	dsO82Rx    = vendor + ".112.1.9.0"
	dsO82Sub   = vendor + ".112.5.2.1"
)

var dsCounters = []string{dsBase + ".48.0", dsBase + ".49.0", dsBase + ".50.0", dsBase + ".52.0"}

// dsCliMake are the configuration lines that make the switch's own rows.
var dsCliMake = []string{
	"ip dhcp pool network sbs-lab-net",
	"address low 198.51.100.10 high 198.51.100.50 255.255.255.0",
	"lease 2 3 4",
	"default-router 198.51.100.1",
	"dns-server 198.51.100.2",
	"domain-name lab.test",
	"netbios-name-server 198.51.100.3",
	"netbios-node-type p-node",
	"time-server 198.51.100.4",
	"next-server 198.51.100.5",
	"next-server-name tftp.lab.test",
	"bootfile boot.cfg",
	"option 150 ip 198.51.100.6 description sbs-lab",
	"exit",
	"ip dhcp excluded-address 198.51.100.20 198.51.100.25",
	"ip dhcp pool host sbs-lab-host",
	"address 198.51.100.30 255.255.255.0 hardware-address 00:11:22:33:44:55",
	"client-name sbs-client",
	"default-router 198.51.100.1",
	"exit",
	"ip helper-address all 198.51.100.9 37",
}

var dsCliUndo = []string{
	"no ip helper-address all 198.51.100.9 37",
	"no ip dhcp pool host sbs-lab-host",
	"no ip dhcp excluded-address 198.51.100.20 198.51.100.25",
	"no ip dhcp pool network sbs-lab-net",
}

func runDhcpSrvProbe(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{dsEnable, dsO82Ins, dsO82Rx, dsO82Sub + ".3.1", dsO82Sub + ".5.1", dsO82Sub + ".6.1", dsO82Sub + ".7.1"},
		Tables: []string{dsIPAddr + ".10", dsDynamic + ".10", dsConf + ".14", dsOption + ".6", dsUDPRelay + ".4"}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	read := func(when string) {
		k.Say("---- " + when)
		k.Say("  server enable: " + numText(k, dsEnable) + "; network/excluded/host pools, used entries: " +
			numText(k, dsCounters[0]) + "/" + numText(k, dsCounters[1]) + "/" + numText(k, dsCounters[2]) + "/" + numText(k, dsCounters[3]))
		k.Say("  dynamic: " + rawWalk(k, dsDynamic))
		k.Say("  conf params: " + rawWalk(k, dsConf))
		k.Say("  ip addr: " + rawWalk(k, dsIPAddr))
		k.Say("  options: " + rawWalk(k, dsOption))
		k.Say("  udp relay: " + rawWalk(k, dsUDPRelay))
		k.Say("  option 82 insertion/rx-untrusted: " + numText(k, dsO82Ins) + "/" + numText(k, dsO82Rx))
		k.Say("  option 82 sub-options: " + rawWalk(k, dsO82Sub))
	}
	read("as found")

	k.Section("1. the switch's own rows, by configuration lines", func() error {
		err := k.MergeRunning(strings.Join(dsCliMake, "\n"))
		labkit.Wait(3e9)
		k.Sayf("  merge: %s", orOK(errText(err)))
		read("after the configuration lines")
		k.Say("  running: " + runningWith(k, "ip dhcp", "ip helper", "address", "lease", "default-router", "dns-server", "domain-name",
			"netbios", "time-server", "next-server", "bootfile", "option", "client-name"))
		err = k.MergeRunning(strings.Join(dsCliUndo, "\n"))
		labkit.Wait(3e9)
		k.Sayf("  undo lines: %s", orOK(errText(err)))
		read("after the undo lines")
		return nil
	})

	set := func(what string, vbs ...snmpx.SetVB) bool {
		err := k.Set(vbs...)
		k.Sayf("  %s: %s", what, orOK(errText(err)))
		return err == nil
	}
	ip := func(o, v string) snmpx.SetVB { return snmpx.SetVB{OID: o, Type: 64, Value: v} }
	str := func(o, v string) snmpx.SetVB { return snmpx.SetVB{OID: o, Type: 4, Value: []byte(v)} }
	num := func(o string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: o, Type: 2, Value: v} }
	gauge := func(o string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: o, Type: 66, Value: v} }
	col := func(table string, c int, idx string) string { return table + "." + itoa(c) + "." + idx }
	pool := reads.NameIndex("sbs-snmp")
	excl := reads.NameIndex("sbs-snmp-ex")
	hostIP := "198.51.101.30"
	optIdx := reads.NameIndex("sbs-snmp") + ".150"
	relayIdx := "37.0.0.0.0.198.51.101.9"

	k.Section("2. the same rows over SNMP", func() error {
		// Conf params first: the pool names it.
		ok := set("conf params sbs-snmp, createAndGo with routers", gauge(col(dsConf, 14, pool), 4), str(col(dsConf, 5, pool), "198.51.101.1"))
		if !ok {
			ok = set("conf params sbs-snmp, createAndGo alone", num(col(dsConf, 14, pool), 4))
			if ok {
				set("  then routers list", str(col(dsConf, 5, pool), "198.51.101.1"))
			}
		}
		set("  dns list", str(col(dsConf, 7, pool), "198.51.101.2"))
		set("  domain name", str(col(dsConf, 8, pool), "lab.test"))
		set("  netbios node type m-node", num(col(dsConf, 10, pool), 4))
		set("  next server ip", ip(col(dsConf, 2, pool), "198.51.101.5"))
		set("  auto default router false", num(col(dsConf, 15, pool), 2))
		if !set("dynamic sbs-snmp, createAndGo with range, mask, lease, conf params", num(col(dsDynamic, 10, pool), 4),
			ip(col(dsDynamic, 2, pool), "198.51.101.10"), ip(col(dsDynamic, 3, pool), "198.51.101.50"), ip(col(dsDynamic, 4, pool), "255.255.255.0"),
			gauge(col(dsDynamic, 5, pool), 86400), str(col(dsDynamic, 9, pool), "sbs-snmp")) {
			set("dynamic sbs-snmp, createAndGo without conf params", num(col(dsDynamic, 10, pool), 4),
				ip(col(dsDynamic, 2, pool), "198.51.101.10"), ip(col(dsDynamic, 3, pool), "198.51.101.50"), ip(col(dsDynamic, 4, pool), "255.255.255.0"),
				gauge(col(dsDynamic, 5, pool), 86400))
		}
		set("excluded sbs-snmp-ex as a dynamic row with lease 0", num(col(dsDynamic, 10, excl), 4),
			ip(col(dsDynamic, 2, excl), "198.51.101.20"), ip(col(dsDynamic, 3, excl), "198.51.101.25"), ip(col(dsDynamic, 4, excl), "255.255.255.255"),
			gauge(col(dsDynamic, 5, excl), 0))
		if !set("host conf params sbs-snmp-h", num(col(dsConf, 14, reads.NameIndex("sbs-snmp-h")), 4)) {
			k.Say("  (host conf params refused)")
		}
		set("static host 198.51.101.30, createAndGo", num(col(dsIPAddr, 10, hostIP), 4), ip(col(dsIPAddr, 2, hostIP), "255.255.255.0"),
			snmpx.SetVB{OID: col(dsIPAddr, 3, hostIP), Type: 4, Value: []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x66}}, num(col(dsIPAddr, 4, hostIP), 1),
			str(col(dsIPAddr, 5, hostIP), "sbs-client2"), num(col(dsIPAddr, 6, hostIP), 1), str(col(dsIPAddr, 8, hostIP), "sbs-snmp-h"),
			str(col(dsIPAddr, 9, hostIP), "sbs-snmp-h"))
		set("option 150 ip on sbs-snmp, createAndGo", num(col(dsOption, 6, optIdx), 4), num(col(dsOption, 3, optIdx), 4),
			str(col(dsOption, 4, optIdx), "198.51.101.6"), str(col(dsOption, 5, optIdx), "sbs-lab"))
		set("udp relay all -> 198.51.101.9 port 37, createAndGo", num(col(dsUDPRelay, 4, relayIdx), 4))
		set("dhcp server on", num(dsEnable, 1))
		read("after the SNMP rows, server on")
		set("dhcp server back off", num(dsEnable, 2))
		k.Say("  running: " + runningWith(k, "ip dhcp", "ip helper", "address", "lease", "default-router", "dns-server", "domain-name",
			"netbios", "next-server", "option", "client-name"))
		return nil
	})

	k.Section("3. option 82 settings over SNMP", func() error {
		set("insertion on", num(dsO82Ins, 1))
		set("numeric token format 2 (ascii?)", num(dsO82Sub+".6.1", 2))
		set("circuit-id template", str(dsO82Sub+".3.1", "$int-ifindex$$vlan-id$"))
		set("remote-id template", str(dsO82Sub+".5.1", "$switch-hostname-16$"))
		read("option 82 changed")
		k.Say("  running: " + runningWith(k, "ip dhcp information"))
		return nil
	})

	k.Section("4. take the SNMP rows out", func() error {
		set("udp relay destroy", num(col(dsUDPRelay, 4, relayIdx), 6))
		set("option destroy", num(col(dsOption, 6, optIdx), 6))
		set("static host destroy", num(col(dsIPAddr, 10, hostIP), 6))
		set("host conf params destroy", num(col(dsConf, 14, reads.NameIndex("sbs-snmp-h")), 6))
		set("excluded destroy", num(col(dsDynamic, 10, excl), 6))
		set("dynamic destroy", num(col(dsDynamic, 10, pool), 6))
		set("conf params destroy", num(col(dsConf, 14, pool), 6))
		read("after the destroys")
		return nil
	})
	final := k.PutBackChanged(before, spec)
	if len(final) > 0 {
		// Rows the destroys missed: the configuration lines take out what is left.
		err := k.MergeRunning(strings.Join(append(dsCliUndo, "no ip helper-address all 198.51.101.9 37", "no ip dhcp pool host sbs-snmp-h",
			"no ip dhcp excluded-address 198.51.101.20 198.51.101.25", "no ip dhcp pool network sbs-snmp"), "\n"))
		k.Sayf("  undo lines for what was left: %s", orOK(errText(err)))
		labkit.Wait(3e9)
		final = k.PutBackChanged(before, spec)
	}
	read("at the end")
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
