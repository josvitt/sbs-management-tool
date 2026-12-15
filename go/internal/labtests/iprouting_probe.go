package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// iprouting-probe: what the IPv4 routing tables hold once the switch's own
// command line has made a row in each, for the IPv4 routing pages (RIPv2,
// IPv4 Access List, ARP Proxy, Policy Based Routing, IPDT; MODULE-STANDARD
// rules 5 and 6). It reads them as found, adds a test VLAN 3999 with
// 198.18.99.1/24 and, by configuration lines, a standard access list, an
// extended one, a route map bound to the VLAN and RIP on the VLAN with its
// interface settings; reads again; then sets the IPDT globals, an auto source
// and IPDT on the ports that are up over SNMP, and reads the mapping table.
// Everything is put back by the same paths and the running configuration is
// compared with the copy taken first. Nothing is saved. Addresses and MACs
// in the mapping table are masked.
func init() {
	register(Test{Name: "iprouting-probe", Run: runIpRoutingProbe, Minutes: 12,
		NotInAll: "a read-out for decoding the IPv4 routing tables, not a test of the app"})
}

const (
	irRip2      = "1.3.6.1.2.1.23"
	irRsRip     = vendor + ".26.3"
	irRipOn     = vendor + ".26.9.0"
	irLeakSt    = vendor + ".26.7.1.0"
	irArpProxy  = vendor + ".26.4.3.0"
	irArpIf     = vendor + ".26.4.10"
	irStdAcl    = vendor + ".207"
	irRouteMap  = vendor + ".227"
	irPbr       = vendor + ".228"
	irIpdt      = vendor + ".251"
	irIpdtIf    = irIpdt + ".6.1"
	irIpdtMap   = irIpdt + ".7.1"
	irIpdtAuto  = irIpdt + ".5.1"
	irIfOper    = "1.3.6.1.2.1.2.2.1.8"
	irCliVlan   = "3999"
	irCliIfAddr = "198.18.99.1"
)

var irCliOn = []string{
	"vlan database", "vlan " + irCliVlan, "exit",
	"interface vlan " + irCliVlan, "ip address " + irCliIfAddr + " 255.255.255.0", "exit",
	// The C1300 CLI guide: a standard list is one line a rule, prefix or any.
	"ip access-list sbs-probe-std permit 198.18.99.0/24", "ip access-list sbs-probe-std deny 198.18.98.7",
	"ip access-list sbs-probe-std deny any", "ip access-list sbs-probe-out permit 198.18.100.0/22",
	"ip access-list extended sbs-probe-ip", "permit ip any 198.19.0.0 0.0.0.255", "exit",
	// route-map map-tag [sequence-number]: no permit or deny.
	"route-map sbs-probe 10", "match ip address access-list sbs-probe-ip", "set ip next-hop 198.18.99.2", "exit",
	"interface vlan " + irCliVlan, "ip policy route-map sbs-probe", "exit",
	"router rip", "network " + irCliIfAddr, "default-information originate", "redistribute static metric transparent",
	"redistribute connected metric 5", "default-metric 3", "exit",
	"interface ip " + irCliIfAddr, "ip rip offset 3", "ip rip passive-interface", "ip rip default-information originate 2",
	"ip rip distribute-list access sbs-probe-std in", "ip rip distribute-list access sbs-probe-out out", "exit",
}

var irCliOff = []string{
	"interface ip " + irCliIfAddr, "no ip rip distribute-list in", "no ip rip distribute-list out", "no ip rip default-information originate",
	"no ip rip passive-interface", "no ip rip offset", "exit",
	"no router rip",
	"interface vlan " + irCliVlan, "no ip policy route-map", "exit",
	"no route-map sbs-probe 10", "no route-map sbs-probe",
	"no ip access-list extended sbs-probe-ip", "no ip access-list sbs-probe-std", "no ip access-list sbs-probe-out",
	"interface vlan " + irCliVlan, "no ip address " + irCliIfAddr, "exit",
	"vlan database", "no vlan " + irCliVlan, "exit",
}

// irMask hides the end of each IPv4 address and MAC in a walk line.
func irMask(s string) string {
	f := strings.Fields(s)
	for i, w := range f {
		k, v, ok := strings.Cut(w, "=")
		if !ok {
			continue
		}
		parts := strings.Split(k, ".")
		if len(parts) > 8 {
			// index ifIndex.mac(6).type.len.a.b.c.d: keep the ifIndex and type
			for j := 2; j < len(parts); j++ {
				if j < 9 || j >= len(parts)-2 {
					parts[j] = "x"
				}
			}
		}
		if len(v) == 8 || len(v) == 12 {
			v = v[:2] + "…"
		}
		f[i] = strings.Join(parts, ".") + "=" + v
	}
	return strings.Join(f, " ")
}

func runIpRoutingProbe(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{irRipOn, irLeakSt, irArpProxy, irIpdt + ".1.0", irIpdt + ".2.0", irIpdt + ".3.0", irIpdt + ".4.0"},
		Tables: []string{irRsRip, irIpdtAuto, irStdAcl + ".1", irRouteMap, irPbr + ".1"}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	running0, ferr := k.FetchConfig("running", 60*time.Second)
	k.Check("running configuration fetched first", ferr == nil, errText(ferr))
	if sd, ok := k.Text("1.3.6.1.2.1.1.1.0"); ok {
		k.Say("sysDescr: " + sd)
	}
	first := func(base string, n int) string { return firstN(rawWalk(k, base), n) }
	read := func(when string) {
		k.Say("---- " + when)
		for _, o := range []struct{ n, oid string }{{"rsRipEnable", irRipOn}, {"ipLeakStaticToRip", irLeakSt}, {"rsArpProxy", irArpProxy},
			{"ipdtEnabled", irIpdt + ".1.0"}, {"ipdtProbeCount", irIpdt + ".2.0"}, {"ipdtProbeInterval", irIpdt + ".3.0"}, {"ipdtProbeDelay", irIpdt + ".4.0"},
			{"rsMaxIpv4PbrRoutes", vendor + ".29.8.28.9.0"}} {
			n, ok := k.Num(o.oid)
			k.Sayf("  %s = %v (%v)", o.n, n, ok)
		}
		k.Say("  rip2 globals: " + first(irRip2+".1", 4))
		k.Say("  rip2IfStat: " + first(irRip2+".2", 40))
		k.Say("  rip2IfConf: " + first(irRip2+".3", 40))
		k.Say("  rip2Peer: " + first(irRip2+".4", 30))
		k.Say("  rsRip2 (.26.3): " + first(irRsRip, 60))
		k.Say("  arp interface table: " + first(irArpIf, 20))
		k.Say("  std ACL: " + first(irStdAcl+".1", 80))
		k.Say("  std ACL free index: " + first(irStdAcl+".2", 2))
		k.Say("  std ACL name to index: " + first(irStdAcl+".3", 10))
		k.Say("  std ACL pairs: " + first(irStdAcl+".4", 20))
		k.Say("  route map PBR: " + first(irRouteMap, 40))
		k.Say("  PBR: " + first(irPbr+".1", 20))
		k.Say("  PBR info: " + first(irPbr+".2", 30))
		k.Say("  IPDT auto source: " + first(irIpdtAuto, 12))
		k.Say("  IPDT interfaces (first ports): " + first(irIpdtIf, 30))
		k.Say("  IPDT mapping: " + irMask(first(irIpdtMap, 40)))
	}
	read("as found")

	k.Section("1. rows made by configuration lines", func() error {
		err := k.MergeRunning(strings.Join(irCliOn, "\n"))
		k.Sayf("  merge: %s", orOK(errText(err)))
		labkit.Wait(5 * time.Second)
		read("after the configuration lines")
		k.Say("  running: " + runningWith(k, "router rip", "network", "default-information", "redistribute", "default-metric", "ip rip", "interface ip",
			"ip access-list", "permit", "deny", "route-map", "match", "set ip", "ip policy", "passive"))
		return nil
	})

	k.Section("1b. RIP redistribution over SNMP", func() error {
		// The redistribution lines did not show in these objects on 15 Dec
		// 2026: see whether a SET of each shows in the running config.
		for _, x := range []struct {
			what string
			vbs  []snmpx.SetVB
		}{
			{"rlRip2RedistConnected 1, metric 7", []snmpx.SetVB{{OID: irRsRip + ".8.0", Type: 2, Value: int64(1)}, {OID: irRsRip + ".10.0", Type: 66, Value: uint32(7)}}},
			{"rlRip2RedistConnectedTransparent 1", []snmpx.SetVB{{OID: irRsRip + ".9.0", Type: 2, Value: int64(1)}}},
			{"ipLeakStaticToRip 1", []snmpx.SetVB{{OID: irLeakSt, Type: 2, Value: int64(1)}}},
			{"rlRip2RedistStaticTransparent 1", []snmpx.SetVB{{OID: irRsRip + ".4.0", Type: 2, Value: int64(1)}}},
			{"rlRip2RedistDefaultMetric 9", []snmpx.SetVB{{OID: irRsRip + ".3.0", Type: 66, Value: uint32(9)}}},
		} {
			e := k.Set(x.vbs...)
			k.Sayf("  %s: %s", x.what, orOK(errText(e)))
			k.Say("    rsRip2 scalars: " + first(irRsRip+".3", 2) + " " + first(irRsRip+".4", 2) + " " + first(irRsRip+".8", 2) + " " + first(irRsRip+".9", 2) + " " + first(irRsRip+".10", 2) + " leak " + first(vendor+".26.7.1", 2))
			k.Say("    running: " + runningWith(k, "redistribute", "default-metric"))
		}
		return nil
	})

	k.Section("2. IPDT and ARP proxy over SNMP", func() error {
		e := k.Set(snmpx.SetVB{OID: irIpdt + ".2.0", Type: 2, Value: int64(5)}, snmpx.SetVB{OID: irIpdt + ".3.0", Type: 2, Value: int64(90)},
			snmpx.SetVB{OID: irIpdt + ".4.0", Type: 2, Value: int64(7)})
		k.Sayf("  probe count 5, interval 90, delay 7: %s", orOK(errText(e)))
		e = k.Set(snmpx.SetVB{OID: irIpdtAuto + ".6.1", Type: 2, Value: int64(4)},
			snmpx.SetVB{OID: irIpdtAuto + ".2.1", Type: 2, Value: int64(1)}, snmpx.SetVB{OID: irIpdtAuto + ".3.1", Type: 4, Value: []byte{198, 18, 99, 5}},
			snmpx.SetVB{OID: irIpdtAuto + ".4.1", Type: 2, Value: int64(1)}, snmpx.SetVB{OID: irIpdtAuto + ".5.1", Type: 4, Value: []byte{0, 0, 0, 255}})
		k.Sayf("  auto source 198.18.99.5 / 0.0.0.255 createAndGo: %s", orOK(errText(e)))
		k.Say("  IPDT auto source: " + first(irIpdtAuto, 12))
		k.Say("  running: " + runningWith(k, "ip device tracking"))
		e = k.Set(snmpx.SetVB{OID: irIpdtAuto + ".6.1", Type: 2, Value: int64(6)})
		k.Sayf("  auto source destroy: %s", orOK(errText(e)))
		var up []string
		vbs, err := k.Walk(irIfOper)
		if err == nil {
			for _, vb := range vbs {
				ix := strings.TrimPrefix(vb.OID, irIfOper+".")
				if labkit.Num(vb.Value) == 1 && len(ix) <= 3 {
					up = append(up, ix)
				}
			}
		}
		k.Sayf("  front ports up: %v", up)
		var on []snmpx.SetVB
		for _, ix := range up {
			on = append(on, snmpx.SetVB{OID: irIpdtIf + ".2." + ix, Type: 2, Value: int64(1)})
		}
		if len(on) > 0 {
			e = k.Set(on...)
			k.Sayf("  IPDT on for the ports up: %s", orOK(errText(e)))
			e = k.Set(snmpx.SetVB{OID: irIpdtIf + ".3." + up[0], Type: 2, Value: int64(10)}, snmpx.SetVB{OID: irIpdtIf + ".4." + up[0], Type: 2, Value: int64(6)},
				snmpx.SetVB{OID: irIpdtIf + ".6." + up[0], Type: 2, Value: int64(120)})
			k.Sayf("  port %s: maximum hosts 10, probe count 6, interval 120: %s", up[0], orOK(errText(e)))
			labkit.Wait(15 * time.Second)
			k.Say("  port " + up[0] + " row: " + rawWalkColsStr(k, irIpdtIf, up[0], 2, 3, 4, 5, 6, 7, 8))
			k.Say("  IPDT mapping: " + irMask(first(irIpdtMap, 60)))
			k.Say("  running: " + runningWith(k, "ip device tracking", "interface"))
			// -1 is "the global value" by the MIB's range (-1 | 1..255).
			e = k.Set(snmpx.SetVB{OID: irIpdtIf + ".4." + up[0], Type: 2, Value: int64(-1)}, snmpx.SetVB{OID: irIpdtIf + ".6." + up[0], Type: 2, Value: int64(-1)})
			k.Sayf("  port %s probe count and interval -1: %s", up[0], orOK(errText(e)))
			k.Say("  port " + up[0] + " row: " + rawWalkColsStr(k, irIpdtIf, up[0], 2, 3, 4, 5, 6, 7, 8))
			for i := range on {
				on[i].Value = int64(2)
			}
			e = k.Set(append(on, snmpx.SetVB{OID: irIpdtIf + ".3." + up[0], Type: 2, Value: int64(65535)})...)
			k.Sayf("  IPDT off again: %s", orOK(errText(e)))
		}
		e = k.Set(snmpx.SetVB{OID: irArpProxy, Type: 2, Value: int64(1)})
		k.Sayf("  ARP proxy on: %s", orOK(errText(e)))
		k.Say("  arp interface table: " + first(irArpIf, 20))
		k.Say("  running: " + runningWith(k, "ip proxy-arp", "ip arp proxy", "arp"))
		return nil
	})

	k.Section("3. put back", func() error {
		err := k.MergeRunning(strings.Join(irCliOff, "\n"))
		k.Sayf("  configuration lines undone: %s", orOK(errText(err)))
		labkit.Wait(5 * time.Second)
		return nil
	})
	final := k.PutBackChanged(before, spec)
	read("put back")
	if running0 != "" {
		after, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Check("running configuration as it was", false, "fetch failed: "+err.Error())
		} else {
			d := irLineDiff(running0, after)
			k.Check("running configuration as it was", d == "", d)
		}
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// irLineDiff names the configuration lines one text has that the other has
// not, masked, or "" when they hold the same lines.
func irLineDiff(a, b string) string {
	count := func(t string) map[string]int {
		m := map[string]int{}
		for _, l := range strings.Split(t, "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "!") {
				m[l]++
			}
		}
		return m
	}
	ma, mb := count(a), count(b)
	var out []string
	for l, n := range ma {
		if mb[l] < n {
			out = append(out, "gone: "+labkit.MaskLine(l))
		}
	}
	for l, n := range mb {
		if ma[l] < n {
			out = append(out, "new: "+labkit.MaskLine(l))
		}
	}
	return strings.Join(out, "; ")
}

// rawWalkColsStr is rawWalkCols for a row named by its index text.
func rawWalkColsStr(k *labkit.Kit, table, row string, cols ...int) string {
	oids := make([]string, len(cols))
	for i, c := range cols {
		oids[i] = fmt.Sprintf("%s.%d.%s", table, c, row)
	}
	vbs, err := k.Get(oids...)
	if err != nil {
		return "get failed: " + err.Error()
	}
	var out []string
	for i, vb := range vbs {
		v := fmt.Sprint(vb.Value)
		if b, ok := vb.Value.([]byte); ok {
			v = fmt.Sprintf("%x", b)
		}
		out = append(out, fmt.Sprintf("%d=%s", cols[i], v))
	}
	return strings.Join(out, " ")
}
