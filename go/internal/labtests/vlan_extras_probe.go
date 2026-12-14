package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// vlan-extras-probe: GVRP Settings and the VLAN Groups pages, for decoding
// (MODULE-STANDARD rule 6), on one port (default gi1/0/4, ifIndex 4).
//
//  1. GVRP: the global status flipped and put back over SNMP; on the port,
//     each of "gvrp enable", "gvrp vlan-creation-forbid" and
//     "gvrp registration-forbid" merged from the CLI and its "no" form after,
//     with the port's GVRP objects printed after each step.
//  2. VLAN groups: a MAC-based, a subnet-based and a protocol-based group
//     made over SNMP (createAndGo), each mapped to VLAN 1 on the port, the
//     running configuration's lines printed, and all of it destroyed.
//
// Documentation addresses only (00:00:5e:00:53:xx, 192.0.2.0/24). Nothing is
// saved.
func init() {
	register(Test{Name: "vlan-extras-probe", Usage: "[port ifIndex] [results folder]", Run: runVlanExtrasProbe, Minutes: 20,
		NotInAll: "a read-out for decoding GVRP and the VLAN groups, not a test of the app"})
}

const (
	gvrpGlobal   = "1.3.6.1.2.1.17.7.1.1.5.0"
	gvrpPort     = "1.3.6.1.2.1.17.7.1.4.5.1.4"
	rlGvrp       = "1.3.6.1.4.1.9.6.1.101.64"
	vlanV        = "1.3.6.1.4.1.9.6.1.101.48"
	macGroup     = vlanV + ".45.1"
	macPort      = vlanV + ".46.1"
	subnetGroup  = vlanV + ".49.1"
	subnetPort   = vlanV + ".50.1"
	protoGroup   = "1.3.6.1.2.1.17.7.1.5.1.1"
	protoPort    = "1.3.6.1.2.1.17.7.1.5.2.1"
	probeMacArcs = "0.0.94.0.83.0"
)

func runVlanExtrasProbe(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	x := itoa(ifx)
	port := "GigabitEthernet1/0/" + x
	i := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: v} }
	show := func(label string, oids ...string) {
		var out []string
		for _, o := range oids {
			vb, err := k.Get(o)
			v := "?"
			if err == nil && len(vb) == 1 {
				if vb[0].Missing != "" {
					v = vb[0].Missing
				} else if b, ok := vb[0].Value.([]byte); ok {
					v = fmt.Sprintf("%x", b)
				} else {
					v = fmt.Sprint(vb[0].Value)
				}
			}
			out = append(out, o+"="+v)
		}
		k.Sayf("  %s: %s", label, strings.Join(out, " "))
	}
	walk := func(label string, tables ...string) int {
		n := 0
		for _, t := range tables {
			rows, err := k.Walk(t)
			if err != nil {
				k.Sayf("  %s %s: %v", label, t, err)
				continue
			}
			for _, v := range rows {
				val := fmt.Sprint(v.Value)
				if b, ok := v.Value.([]byte); ok {
					val = fmt.Sprintf("%x", b)
				}
				k.Sayf("  %s %s = %s (type %d)", label, v.OID, val, v.Type)
				n++
			}
		}
		return n
	}
	running := func(label string, words ...string) {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Sayf("  %s running: fetch failed: %v", label, err)
			return
		}
		section := ""
		for _, l := range strings.Split(t, "\n") {
			l = strings.TrimRight(l, " ")
			if strings.HasPrefix(l, "interface ") || l == "vlan database" {
				section = l
			}
			for _, w := range words {
				if strings.Contains(l, w) {
					k.Sayf("  %s running: [%s] %s", label, section, strings.TrimSpace(l))
					break
				}
			}
		}
	}
	gvrpObjs := []string{gvrpPort + "." + x, "1.3.6.1.2.1.17.7.1.4.5.1.7." + x, rlGvrp + ".6.1.1." + x, rlGvrp + ".8.1.1." + x, rlGvrp + ".1.1.1." + x, rlGvrp + ".1.1.4." + x}
	values := func() string {
		vb, err := k.Get(append([]string{gvrpGlobal}, gvrpObjs...)...)
		return fmt.Sprint(vb, err)
	}
	start := values()

	k.Section("GVRP", func() error {
		g0, ok := k.Num(gvrpGlobal)
		k.Check("GVRP global status read", ok)
		k.Sayf("  GVRP global status %d (1 on, 2 off)", g0)
		flip := map[int64]int64{1: 2, 2: 1}[g0]
		if flip != 0 {
			err := k.Set(i(gvrpGlobal, flip))
			g1, _ := k.Num(gvrpGlobal)
			k.Sayf("  set global %d: %v, reads %d", flip, err, g1)
			err = k.Set(i(gvrpGlobal, g0))
			g2, _ := k.Num(gvrpGlobal)
			k.Check("GVRP global status put back", err == nil && g2 == g0, fmt.Sprint(err))
		}
		show("port before", gvrpObjs...)
		for _, line := range []string{"gvrp enable", "gvrp vlan-creation-forbid", "gvrp registration-forbid"} {
			err := k.MergeRunning("interface " + port + "\n" + line + "\nexit")
			k.Sayf("  merged %q: %v", line, err)
			show("after "+line, gvrpObjs...)
		}
		running("gvrp", "gvrp")
		for _, line := range []string{"no gvrp registration-forbid", "no gvrp vlan-creation-forbid", "no gvrp enable"} {
			err := k.MergeRunning("interface " + port + "\n" + line + "\nexit")
			k.Sayf("  merged %q: %v", line, err)
			show("after "+line, gvrpObjs...)
		}
		// The port's GVRP status over SNMP too.
		err := k.Set(i(gvrpPort+"."+x, 1))
		show("port GVRP set 1 over SNMP ("+fmt.Sprint(err)+")", gvrpObjs...)
		err = k.Set(i(gvrpPort+"."+x, 2))
		show("port GVRP set 2 over SNMP ("+fmt.Sprint(err)+")", gvrpObjs...)
		return nil
	})

	k.Section("VLAN groups", func() error {
		before := walk("before", macGroup+".4", macPort+".3", subnetGroup+".4", subnetPort+".3", protoGroup+".4", protoPort+".3")
		if before > 0 {
			k.Check("the group tables are empty before the probe", false, "rows already there; the probe makes none")
			return nil
		}
		type step struct {
			what string
			vbs  []snmpx.SetVB
			undo string
		}
		steps := []step{
			{"MAC group 7: 00:00:5e:00:53:00 mask 48", []snmpx.SetVB{i(macGroup+".3."+probeMacArcs+".48", 7), i(macGroup+".4."+probeMacArcs+".48", 4)}, macGroup + ".4." + probeMacArcs + ".48"},
			{"subnet group 8: 192.0.2.0/24", []snmpx.SetVB{i(subnetGroup+".3.192.0.2.0.24", 8), i(subnetGroup+".4.192.0.2.0.24", 4)}, subnetGroup + ".4.192.0.2.0.24"},
			{"protocol group 9: Ethernet II 0x0800 (frame 1, length-prefixed value)", []snmpx.SetVB{i(protoGroup+".3.1.2.8.0", 9), i(protoGroup+".4.1.2.8.0", 4)}, protoGroup + ".4.1.2.8.0"},
			{"protocol group 9: Ethernet II 0x0800 (frame 1, value without length)", []snmpx.SetVB{i(protoGroup+".3.1.8.0", 9), i(protoGroup+".4.1.8.0", 4)}, protoGroup + ".4.1.8.0"},
			{"MAC group 7 to VLAN 1 on the port", []snmpx.SetVB{i(macPort+".2."+x+".7", 1), i(macPort+".3."+x+".7", 4)}, macPort + ".3." + x + ".7"},
			{"MAC group 7 to VLAN 1 on the port (VLAN as Gauge32)", []snmpx.SetVB{{OID: macPort + ".2." + x + ".7", Type: 66, Value: int64(1)}, i(macPort+".3."+x+".7", 4)}, macPort + ".3." + x + ".7"},
			{"MAC group 7 to VLAN 1 on the port (VLAN as Unsigned32 in its own PDU after createAndWait)", nil, ""},
			{"subnet group 8 to VLAN 1 on the port", []snmpx.SetVB{i(subnetPort+".2."+x+".8", 1), i(subnetPort+".3."+x+".8", 4)}, subnetPort + ".3." + x + ".8"},
			{"protocol group 9 to VLAN 1 on the port", []snmpx.SetVB{i(protoPort+".2."+x+".9", 1), i(protoPort+".3."+x+".9", 4)}, protoPort + ".3." + x + ".9"},
		}
		var made []string
		for _, s := range steps {
			if s.vbs == nil {
				st := macPort + ".3." + x + ".7"
				if v, _ := k.Num(st); v == 1 {
					k.Sayf("  skip %s: the row is already made", s.what)
					continue
				}
				err := k.Set(i(st, 5))
				k.Sayf("  createAndWait %s: %v", st, err)
				if err != nil {
					continue
				}
				made = append(made, st)
				err = k.Set(snmpx.SetVB{OID: macPort + ".2." + x + ".7", Type: 66, Value: int64(1)})
				k.Sayf("  set the VLAN: %v", err)
				err = k.Set(i(st, 1))
				k.Sayf("  active: %v", err)
				continue
			}
			err := k.Set(s.vbs...)
			k.Sayf("  create %s: %v", s.what, err)
			if err == nil {
				made = append(made, s.undo)
			}
		}
		walk("made", macGroup, macPort, subnetGroup, subnetPort, protoGroup, protoPort)
		running("groups", "map ", "macs-group", "subnets-group", "protocols-group")
		for j := len(made) - 1; j >= 0; j-- {
			err := k.Set(i(made[j], 6))
			k.Sayf("  destroy %s: %v", made[j], err)
		}
		left := walk("end", macGroup+".4", macPort+".3", subnetGroup+".4", subnetPort+".3", protoGroup+".4", protoPort+".3")
		k.Check("every group and mapping removed", left == 0, fmt.Sprintf("%d rows left", left))
		return nil
	})

	show("port at the end", gvrpObjs...)
	running("end", "gvrp", "map ")
	ok := values() == start
	k.Check("GVRP on the switch and the port as before", ok)
	closing := "RESTORED OK"
	if !ok {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, ok, "")
}
