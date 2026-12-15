package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// mcast-groups-probe: Multicast > MAC Group Address and IP Multicast Group
// Address, for decoding (MODULE-STANDARD rule 6). On the test port's own
// VLAN (its PVID) it makes static groups the switch's own way (config
// lines), walks the tables, tries the same rows over SNMP and removes them.
//
//  1. MAC group 01:00:5e:7f:00:fa with the port static, 01:00:5e:7f:00:fb
//     with the port forbidden.
//  2. Bridge Multicast Filtering on, the VLAN's IPv4 forwarding method
//     IP group then source-specific IP group, and IP groups 239.255.0.250
//     (port static) and 192.0.2.10 -> 239.255.0.251.
//  3. Filtering and the forwarding method go back over SNMP.
//
// Test port default gi1/0/4 (ifIndex 4). Administratively scoped groups
// only. Nothing is saved.
func init() {
	register(Test{Name: "mcast-groups-probe", Usage: "[port ifIndex] [results folder]", Run: runMcastGroupsProbe, Minutes: 15,
		NotInAll: "a read-out for decoding the static multicast group tables, not a test of the app"})
}

const (
	mgV         = "1.3.6.1.4.1.9.6.1.101"
	mgStaticMac = "1.3.6.1.2.1.17.7.1.3.2.1"
	mgTpGroup   = "1.3.6.1.2.1.17.7.1.2.3.1"
	mgIpOld     = mgV + ".116.3.1"
	mgInet      = mgV + ".116.5.1"
	mgFilter    = mgV + ".55.1.0"
	mgMode      = mgV + ".117.1.1.2"
	mgModeOper  = mgV + ".117.1.1.3"
	mgInetMode  = mgV + ".117.2.1.3"
	mgInetOper  = mgV + ".117.2.1.4"
	mgPvid      = "1.3.6.1.2.1.17.7.1.4.5.1.1"
)

func runMcastGroupsProbe(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	x := itoa(ifx)
	port := "GigabitEthernet1/0/" + x
	i := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: v} }
	val := func(v labkit.VB) string {
		if v.Missing != "" {
			return v.Missing
		}
		if b, ok := v.Value.([]byte); ok {
			return fmt.Sprintf("%x", b)
		}
		return fmt.Sprint(v.Value)
	}
	walk := func(label string, tables ...string) int {
		n := 0
		for _, t := range tables {
			rows, err := k.Walk(t)
			if err != nil {
				k.Sayf("  %s %s: %v", label, t, err)
				continue
			}
			for j, v := range rows {
				if j >= 40 {
					k.Sayf("  %s %s: %d rows, the rest not printed", label, t, len(rows))
					break
				}
				s := val(v)
				if len(s) > 80 {
					s = strings.TrimRight(s, "0") + "..."
				}
				k.Sayf("  %s %s = %s (type %d)", label, v.OID, s, v.Type)
			}
			n += len(rows)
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
			l = strings.TrimRight(l, " \r")
			if strings.HasPrefix(l, "interface ") {
				section = l
			} else if l == "exit" || l == "!" {
				section = ""
			}
			for _, w := range words {
				if strings.Contains(l, w) {
					k.Sayf("  %s running: [%s] %s", label, section, strings.TrimSpace(l))
					break
				}
			}
		}
	}
	merge := func(text string) {
		err := k.MergeRunning(text)
		k.Sayf("  merged %q: %v", strings.ReplaceAll(text, "\n", " / "), err)
	}

	pv, ok := k.Num(mgPvid + "." + x)
	if !ok || pv < 1 {
		k.Check("the test port's VLAN read", false)
		return k.Finish("RESTORED OK", false, "")
	}
	vid := itoa(int(pv))
	k.Sayf("  port %s, PVID %s", port, vid)
	scal := []string{mgFilter, mgMode + "." + vid, mgModeOper + "." + vid, mgInetMode + "." + vid + ".1", mgInetOper + "." + vid + ".1",
		mgInetMode + "." + vid + ".2", mgInetOper + "." + vid + ".2"}
	values := func(label string) string {
		vb, err := k.Get(scal...)
		var s []string
		for _, v := range vb {
			s = append(s, val(v))
		}
		k.Sayf("  %s (filtering, MAC mode admin/oper, IPv4 admin/oper, IPv6 admin/oper): %v %v", label, s, err)
		return fmt.Sprint(s, err)
	}
	tables := []string{mgStaticMac, mgIpOld, mgInet}
	start := values("start")
	k.Section("tables before", func() error {
		walk("before", append(tables, mgTpGroup)...)
		running("before", "bridge multicast")
		return nil
	})
	filt0, _ := k.Num(mgFilter)
	inet0, _ := k.Num(mgInetMode + "." + vid + ".1")

	ivlan := "interface vlan " + vid + "\n"
	k.Section("MAC Group Address", func() error {
		merge(ivlan + "bridge multicast address 01:00:5e:7f:00:fa add " + port + "\nbridge multicast forbidden address 01:00:5e:7f:00:fb add " + port + "\nexit")
		walk("cli", mgStaticMac)
		running("cli", "bridge multicast")
		merge(ivlan + "bridge multicast forbidden address 01:00:5e:7f:00:fb remove " + port + "\nno bridge multicast address 01:00:5e:7f:00:fa\nno bridge multicast address 01:00:5e:7f:00:fb\nexit")
		left := walk("cli removed", mgStaticMac+".5")
		k.Check("the CLI's MAC groups removed", left == 0, fmt.Sprintf("%d rows left", left))

		// The same over SNMP: index VLAN . MAC (6 octets) . receive port 0.
		pl := make([]byte, (ifx+7)/8)
		pl[(ifx-1)/8] = 0x80 >> uint((ifx-1)%8)
		macA := vid + ".1.0.94.127.0.250.0"
		macB := vid + ".1.0.94.127.0.251.0"
		for _, s := range []struct {
			what string
			vbs  []snmpx.SetVB
		}{
			{"static ports + permanent(3)", []snmpx.SetVB{{OID: mgStaticMac + ".3." + macA, Type: 4, Value: pl}, i(mgStaticMac+".5."+macA, 3)}},
			{"forbidden ports + permanent(3)", []snmpx.SetVB{{OID: mgStaticMac + ".4." + macB, Type: 4, Value: pl}, i(mgStaticMac+".5."+macB, 3)}},
		} {
			err := k.Set(s.vbs...)
			k.Sayf("  snmp %s: %v", s.what, err)
		}
		walk("snmp", mgStaticMac)
		running("snmp", "bridge multicast")
		// The ports emptied, then the rows invalid(2).
		err := k.Set(snmpx.SetVB{OID: mgStaticMac + ".3." + macA, Type: 4, Value: make([]byte, len(pl))})
		k.Sayf("  snmp empty the static ports: %v", err)
		walk("snmp emptied", mgStaticMac)
		for _, m := range []string{macA, macB} {
			err := k.Set(i(mgStaticMac+".5."+m, 2))
			k.Sayf("  snmp %s invalid(2): %v", m, err)
		}
		left = walk("snmp removed", mgStaticMac+".5")
		if left > 0 {
			merge(ivlan + "bridge multicast forbidden address 01:00:5e:7f:00:fb remove " + port + "\nno bridge multicast address 01:00:5e:7f:00:fa\nno bridge multicast address 01:00:5e:7f:00:fb\nexit")
			left = walk("cli clean-up", mgStaticMac+".5")
		}
		k.Check("every MAC group removed", left == 0, fmt.Sprintf("%d rows left", left))
		return nil
	})

	k.Section("IP Multicast Group Address", func() error {
		// Without filtering, as the switch's page would have it.
		merge(ivlan + "bridge multicast ip-address 239.255.0.250 add " + port + "\nexit")
		walk("cli, filtering off", mgIpOld, mgInet)
		merge("bridge multicast filtering\n" + ivlan + "bridge multicast mode ipv4-group\nexit")
		values("filtering on, ipv4-group")
		merge(ivlan + "bridge multicast ip-address 239.255.0.250 add " + port + "\nbridge multicast forbidden ip-address 239.255.0.252 add " + port + "\nexit")
		walk("cli", mgIpOld, mgInet)
		running("cli", "bridge multicast")
		merge(ivlan + "bridge multicast mode ipv4-src-group\nbridge multicast source 192.0.2.10 group 239.255.0.251 add " + port + "\nexit")
		values("ipv4-src-group")
		walk("cli source", mgIpOld, mgInet)
		running("cli source", "bridge multicast")
		merge(ivlan + "no bridge multicast source 192.0.2.10 group 239.255.0.251\nno bridge multicast ip-address 239.255.0.250\nbridge multicast forbidden ip-address 239.255.0.252 remove " + port + "\nno bridge multicast ip-address 239.255.0.252\nexit")
		left := walk("cli removed", mgIpOld+".6", mgInet+".8")
		k.Check("the CLI's IP groups removed", left == 0, fmt.Sprintf("%d rows left", left))

		// Over SNMP, the Inet table: VLAN . type 1 . 4 . group . type 1 . 4 . source.
		pl := make([]byte, (ifx+7)/8)
		pl[(ifx-1)/8] = 0x80 >> uint((ifx-1)%8)
		noSrc := vid + ".1.4.239.255.0.253.1.4.0.0.0.0"
		withSrc := vid + ".1.4.239.255.0.254.1.4.192.0.2.10"
		noSrc0 := vid + ".1.4.239.255.0.249.0.0"
		var undo []string
		for _, s := range []struct {
			what string
			vbs  []snmpx.SetVB
			row  string
		}{
			{"inet group, source 0.0.0.0, ports + createAndGo", []snmpx.SetVB{{OID: mgInet + ".6." + noSrc, Type: 4, Value: pl}, i(mgInet+".8."+noSrc, 4)}, mgInet + ".8." + noSrc},
			{"inet group and source, ports + createAndGo", []snmpx.SetVB{{OID: mgInet + ".6." + withSrc, Type: 4, Value: pl}, i(mgInet+".8."+withSrc, 4)}, mgInet + ".8." + withSrc},
			{"inet group, source type 0 length 0, ports + createAndGo", []snmpx.SetVB{{OID: mgInet + ".6." + noSrc0, Type: 4, Value: pl}, i(mgInet+".8."+noSrc0, 4)}, mgInet + ".8." + noSrc0},
			{"old ip table 239.255.0.248 source 0.0.0.0, ports + createAndGo", []snmpx.SetVB{{OID: mgIpOld + ".4." + vid + ".239.255.0.248.0.0.0.0", Type: 4, Value: pl}, i(mgIpOld+".6."+vid+".239.255.0.248.0.0.0.0", 4)}, mgIpOld + ".6." + vid + ".239.255.0.248.0.0.0.0"},
		} {
			err := k.Set(s.vbs...)
			k.Sayf("  snmp %s: %v", s.what, err)
			if err == nil {
				undo = append(undo, s.row)
			}
		}
		walk("snmp", mgIpOld, mgInet)
		running("snmp", "bridge multicast")
		for j := len(undo) - 1; j >= 0; j-- {
			err := k.Set(i(undo[j], 6))
			k.Sayf("  destroy %s: %v", undo[j], err)
		}
		left = walk("snmp removed", mgIpOld+".6", mgInet+".8")
		if left > 0 {
			merge(ivlan + "no bridge multicast ip-address 239.255.0.253\nno bridge multicast source 192.0.2.10 group 239.255.0.254\nno bridge multicast ip-address 239.255.0.249\nno bridge multicast ip-address 239.255.0.248\nexit")
			left = walk("cli clean-up", mgIpOld+".6", mgInet+".8")
		}
		k.Check("every IP group removed", left == 0, fmt.Sprintf("%d rows left", left))

		// The forwarding method and filtering over SNMP, then back.
		for _, m := range []int64{1, 2, 3} {
			err := k.Set(i(mgInetMode+"."+vid+".1", m))
			k.Sayf("  snmp IPv4 forwarding method %d: %v", m, err)
			values(fmt.Sprintf("after method %d", m))
		}
		return nil
	})

	err := k.Set(i(mgInetMode+"."+vid+".1", inet0))
	k.Sayf("  put back IPv4 forwarding method %d: %v", inet0, err)
	err = k.Set(i(mgFilter, filt0))
	k.Sayf("  put back filtering %d: %v", filt0, err)
	if values("after put-back") != start {
		if filt0 == 2 {
			merge("no bridge multicast filtering")
		}
		merge(ivlan + "no bridge multicast mode\nexit")
	}
	end := values("end")
	left := walk("end", mgStaticMac+".5", mgIpOld+".6", mgInet+".8")
	running("end", "bridge multicast")
	ok = end == start && left == 0
	k.Check("the switch as before", ok, start+" / "+end)
	return k.Finish(map[bool]string{true: "RESTORED OK", false: "NOT RESTORED"}[ok], ok, labkit.PutBacks)
}
