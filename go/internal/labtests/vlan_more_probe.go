package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// vlan-more-probe: Private VLAN Settings, both Multicast TV VLAN folders and
// VLAN Translation, for decoding (MODULE-STANDARD rule 6). It makes test
// VLANs 3001 to 3004, then for each page makes a row the switch's own way
// (config lines) and walks it, tries the same row over SNMP, and removes it.
//
//  1. Private VLAN: 3001 primary, 3002 isolated, 3003 community, associated.
//  2. Access Port Multicast TV VLAN: 3001 gets groups 239.255.0.1 count 4;
//     the port (an access port) joins 3001 as its multicast TV VLAN.
//  3. Customer Port Multicast TV VLAN: CPE VLAN 3004 maps to 3001; the port
//     is put in customer mode, joins 3001, and goes back to its mode.
//  4. VLAN Translation: the mapping objects are read; the default tunneling
//     CoS is changed and put back.
//
// Test port default gi1/0/4 (ifIndex 4). Documentation-range multicast
// groups only. Nothing is saved.
func init() {
	register(Test{Name: "vlan-more-probe", Usage: "[port ifIndex] [results folder]", Run: runVlanMoreProbe, Minutes: 25,
		NotInAll: "a read-out for decoding Private VLAN, Multicast TV VLAN and VLAN Translation, not a test of the app"})
}

const (
	vmV          = "1.3.6.1.4.1.9.6.1.101"
	vmPriv       = vmV + ".48.59.1"
	vmPrivMap    = vmV + ".48.60.1"
	vmPrivOld    = vmV + ".48.42.1"
	vmPrivComm   = vmV + ".48.43.1"
	vmTvOld      = vmV + ".48.44.1"
	vmCpe        = vmV + ".48.51.1"
	vmTvPorts    = vmV + ".48.52.1"
	vmCpeInet    = vmV + ".48.56.1"
	vmTvPortsIn  = vmV + ".48.57.1"
	vmAccess     = vmV + ".48.62.1"
	vmCustomer   = vmV + ".48.63.1"
	vmPortTv     = vmV + ".48.71.1"
	vmPortMode   = vmV + ".48.22.1.1"
	vmSwCat      = vmV + ".48.64.1.1"
	vmGroupsOld  = vmV + ".55.2.10.1"
	vmGroups     = vmV + ".55.5.6.1"
	vmMapEth     = vmV + ".48.74.0"
	vmMapCos     = vmV + ".48.79.0"
	vmMaxMap     = vmV + ".29.8.15.3.0"
	vmMaxMapNext = vmV + ".29.8.15.4.0"
	vmPveSup     = vmV + ".48.35.0"
	vmNniEth     = vmV + ".48.76.1.1"
	vmVlanStatus = "1.3.6.1.2.1.17.7.1.4.3.1.5"
)

func runVlanMoreProbe(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	x := itoa(ifx)
	port := "GigabitEthernet1/0/" + x
	i := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: v} }
	g := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 66, Value: v} }
	val := func(v labkit.VB) string {
		if v.Missing != "" {
			return v.Missing
		}
		if b, ok := v.Value.([]byte); ok {
			s := strings.TrimRight(fmt.Sprintf("%x", b), "0")
			if s == "" && len(b) > 0 {
				return fmt.Sprintf("zeros(%d)", len(b))
			}
			return s
		}
		return fmt.Sprint(v.Value)
	}
	show := func(label string, oids ...string) string {
		var out []string
		vb, err := k.Get(oids...)
		if err != nil {
			k.Sayf("  %s: %v", label, err)
			return "error"
		}
		for _, v := range vb {
			out = append(out, v.OID+"="+val(v)+fmt.Sprintf("(t%d)", v.Type))
		}
		s := strings.Join(out, " ")
		k.Sayf("  %s: %s", label, s)
		return s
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
				k.Sayf("  %s %s = %s (type %d)", label, v.OID, val(v), v.Type)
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
			if strings.HasPrefix(l, "interface ") || l == "vlan database" {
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
	portSection := func() string {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			return "fetch failed: " + err.Error()
		}
		var out []string
		in := false
		for _, l := range strings.Split(t, "\n") {
			l = strings.TrimRight(l, " \r")
			if strings.HasPrefix(l, "interface ") {
				in = strings.EqualFold(l, "interface "+port) || strings.EqualFold(l, "interface gi1/0/"+x)
			}
			if in {
				out = append(out, strings.TrimSpace(l))
				if l == "exit" {
					in = false
				}
			}
		}
		return strings.Join(out, " | ")
	}
	merge := func(text string) error {
		err := k.MergeRunning(text)
		k.Sayf("  merged %q: %v", strings.ReplaceAll(text, "\n", " / "), err)
		return err
	}

	portObjs := []string{vmPortMode + "." + x, vmSwCat + "." + x, vmAccess + ".1." + x, vmAccess + ".2." + x,
		vmCustomer + ".1." + x, vmCustomer + ".2." + x, vmPortTv + ".1." + x, vmNniEth + "." + x}
	scalars := []string{vmMapCos, vmMapEth, vmMaxMap, vmMaxMapNext, vmPveSup}
	values := func() string {
		vb, err := k.Get(append(append([]string{}, scalars...), portObjs...)...)
		var s []string
		for _, v := range vb {
			s = append(s, val(v))
		}
		return fmt.Sprint(s, err)
	}
	start := values()
	startPort := portSection()
	k.Sayf("  start port section: %s", startPort)
	show("scalars (CoS, ethertype, max mapping, max after reset, PVE supported)", scalars...)
	show("port (mode, category, access VLAN, access TV VLAN, customer VLAN, customer TV list, port TV list, NNI ethertype)", portObjs...)
	k.Section("tables before", func() error {
		walk("before", vmPriv, vmPrivMap, vmPrivOld+".2", vmPrivComm+".2", vmTvOld+".2", vmCpe, vmCpeInet, vmGroupsOld, vmGroups, vmPortTv)
		return nil
	})

	vids := []string{"3001", "3002", "3003", "3004"}
	for _, v := range vids {
		if n, ok := k.Num(vmVlanStatus + "." + v); ok && n != 0 {
			k.Check("test VLANs 3001 to 3004 are free", false, "VLAN "+v+" is already there; the probe makes nothing")
			return k.Finish("RESTORED OK", false, "")
		}
	}
	// A merge can answer "did not finish in 30 s" and still take effect, so
	// the VLANs' own status decides.
	merge("vlan database\nvlan 3001-3004\nexit")
	dropVlans := func() int {
		gone := 0
		for _, v := range vids {
			if n, ok := k.Num(vmVlanStatus + "." + v); ok && n != 0 {
				err := k.Set(i(vmVlanStatus+"."+v, 6))
				k.Sayf("  destroy VLAN %s over SNMP: %v", v, err)
			}
			if n, ok := k.Num(vmVlanStatus + "." + v); !ok || n == 0 {
				gone++
			}
		}
		return gone
	}
	made := 0
	for _, v := range vids {
		if n, _ := k.Num(vmVlanStatus + "." + v); n == 1 {
			made++
		}
	}
	k.Check("test VLANs 3001 to 3004 made", made == 4, fmt.Sprintf("%d of 4", made))
	if made != 4 {
		gone := dropVlans()
		ok := gone == 4 && values() == start
		k.Check("the switch as before", ok)
		return k.Finish(map[bool]string{true: "RESTORED OK", false: "NOT RESTORED"}[ok], false, "")
	}

	k.Section("Private VLAN", func() error {
		merge("interface vlan 3002\nprivate-vlan isolated\nexit\ninterface vlan 3003\nprivate-vlan community\nexit\ninterface vlan 3001\nprivate-vlan primary\nprivate-vlan association add 3002-3003\nexit")
		walk("cli", vmPriv, vmPrivMap, vmPrivOld+".2", vmPrivComm+".2")
		running("cli", "private-vlan")
		merge("interface vlan 3001\nprivate-vlan association remove 3002-3003\nno private-vlan\nexit\ninterface vlan 3002\nno private-vlan\nexit\ninterface vlan 3003\nno private-vlan\nexit")
		left := walk("cli removed", vmPriv+".4", vmPrivMap+".7")
		k.Check("the CLI's private VLANs removed", left == 0, fmt.Sprintf("%d rows left", left))

		type step struct {
			what string
			vbs  []snmpx.SetVB
			undo string
		}
		steps := []step{
			{"3002 isolated", []snmpx.SetVB{i(vmPriv+".2.3002", 2), i(vmPriv+".4.3002", 4)}, vmPriv + ".4.3002"},
			{"3003 community", []snmpx.SetVB{i(vmPriv+".2.3003", 3), i(vmPriv+".4.3003", 4)}, vmPriv + ".4.3003"},
			{"3001 primary", []snmpx.SetVB{i(vmPriv+".2.3001", 1), i(vmPriv+".4.3001", 4)}, vmPriv + ".4.3001"},
			{"associate 3002 with 3001", []snmpx.SetVB{i(vmPrivMap+".7.3001.3002", 4)}, vmPrivMap + ".7.3001.3002"},
			{"associate 3003 with 3001", []snmpx.SetVB{i(vmPrivMap+".7.3001.3003", 4)}, vmPrivMap + ".7.3001.3003"},
		}
		var undo []string
		for _, s := range steps {
			err := k.Set(s.vbs...)
			k.Sayf("  snmp %s: %v", s.what, err)
			if err == nil {
				undo = append(undo, s.undo)
			}
		}
		walk("snmp", vmPriv, vmPrivMap)
		running("snmp", "private-vlan")
		for j := len(undo) - 1; j >= 0; j-- {
			err := k.Set(i(undo[j], 6))
			k.Sayf("  destroy %s: %v", undo[j], err)
		}
		left = walk("snmp removed", vmPriv+".4", vmPrivMap+".7")
		if left > 0 {
			merge("interface vlan 3001\nprivate-vlan association remove 3002-3003\nno private-vlan\nexit\ninterface vlan 3002\nno private-vlan\nexit\ninterface vlan 3003\nno private-vlan\nexit")
			left = walk("cli clean-up", vmPriv+".4", vmPrivMap+".7")
		}
		k.Check("every private VLAN removed", left == 0, fmt.Sprintf("%d rows left", left))
		return nil
	})

	k.Section("Access Port Multicast TV VLAN", func() error {
		merge("ip igmp snooping multicast-tv vlan 3001 add 239.255.0.1 count 4")
		walk("cli", vmGroups, vmGroupsOld)
		running("cli", "multicast-tv")
		merge("ip igmp snooping multicast-tv vlan 3001 remove 239.255.0.1 count 4")
		left := walk("cli removed", vmGroups+".5", vmGroupsOld+".3")
		k.Check("the CLI's groups removed", left == 0, fmt.Sprintf("%d rows left", left))

		for _, s := range []struct {
			what string
			vbs  []snmpx.SetVB
			undo string
		}{
			{"rlIgmpMldSnoopMulticastTv 239.255.0.9 (ipv4, length-prefixed group)", []snmpx.SetVB{i(vmGroups+".5.1.3001.1.4.239.255.0.9", 4)}, vmGroups + ".5.1.3001.1.4.239.255.0.9"},
			{"rlIgmpSnoopMulticastTv 239.255.0.17 count 2", []snmpx.SetVB{i(vmGroupsOld+".4.3001.239.255.0.17", 2), i(vmGroupsOld+".3.3001.239.255.0.17", 4)}, vmGroupsOld + ".3.3001.239.255.0.17"},
			{"rlIgmpSnoopMulticastTv 239.255.0.25 (status only)", []snmpx.SetVB{i(vmGroupsOld+".3.3001.239.255.0.25", 4)}, vmGroupsOld + ".3.3001.239.255.0.25"},
		} {
			err := k.Set(s.vbs...)
			k.Sayf("  snmp %s: %v", s.what, err)
			walk("snmp", vmGroups, vmGroupsOld)
			if err == nil {
				running("snmp", "multicast-tv")
				err = k.Set(i(s.undo, 6))
				k.Sayf("  destroy %s: %v", s.undo, err)
			}
		}
		left = walk("snmp removed", vmGroups+".5", vmGroupsOld+".3")
		if left > 0 {
			merge("ip igmp snooping multicast-tv vlan 3001 remove 239.255.0.9\nip igmp snooping multicast-tv vlan 3001 remove 239.255.0.17 count 2\nip igmp snooping multicast-tv vlan 3001 remove 239.255.0.25")
			left = walk("cli clean-up", vmGroups+".5", vmGroupsOld+".3")
		}
		k.Check("every multicast TV group removed", left == 0, fmt.Sprintf("%d rows left", left))

		mode, _ := k.Num(vmPortMode + "." + x)
		tv0, _ := k.Num(vmAccess + ".2." + x)
		k.Sayf("  port mode %d, access multicast TV VLAN %d", mode, tv0)
		if mode != 11 {
			k.Say("  the port is not an access port (mode 11): the membership step is left out")
			return nil
		}
		merge("interface " + port + "\nswitchport access multicast-tv vlan 3001\nexit")
		show("cli member", vmAccess+".1."+x, vmAccess+".2."+x, vmTvPorts+".2.3001")
		running("cli", "multicast-tv")
		merge("interface " + port + "\nno switchport access multicast-tv vlan\nexit")
		show("cli removed", vmAccess+".2."+x, vmTvPorts+".2.3001")
		for _, vb := range []snmpx.SetVB{g(vmAccess+".2."+x, 3001), i(vmAccess+".2."+x, 3001)} {
			err := k.Set(vb)
			show(fmt.Sprintf("snmp set type %d: %v", vb.Type, err), vmAccess+".2."+x, vmTvPorts+".2.3001")
			if err == nil {
				err = k.Set(snmpx.SetVB{OID: vb.OID, Type: vb.Type, Value: tv0})
				show(fmt.Sprintf("put back %d: %v", tv0, err), vmAccess+".2."+x, vmTvPorts+".2.3001")
				break
			}
		}
		return nil
	})

	k.Section("Customer Port Multicast TV VLAN", func() error {
		merge("ip igmp snooping map cpe vlan 3004 multicast-tv vlan 3001")
		walk("cli", vmCpe, vmCpeInet)
		running("cli", "map cpe")
		merge("no ip igmp snooping map cpe vlan 3004")
		left := walk("cli removed", vmCpe+".3", vmCpeInet+".4")
		k.Check("the CLI's CPE map removed", left == 0, fmt.Sprintf("%d rows left", left))
		for _, s := range []struct {
			what string
			vbs  []snmpx.SetVB
			undo string
		}{
			{"vlanTriplePlay 3004 to 3001", []snmpx.SetVB{g(vmCpe+".2.3004", 3001), i(vmCpe+".3.3004", 4)}, vmCpe + ".3.3004"},
			{"vlanTriplePlay 3004 to 3001 (VLAN as Integer)", []snmpx.SetVB{i(vmCpe+".2.3004", 3001), i(vmCpe+".3.3004", 4)}, vmCpe + ".3.3004"},
			{"vlanInetTriplePlay ipv4 3004 to 3001", []snmpx.SetVB{g(vmCpeInet+".3.1.3004", 3001), i(vmCpeInet+".4.1.3004", 4)}, vmCpeInet + ".4.1.3004"},
		} {
			err := k.Set(s.vbs...)
			k.Sayf("  snmp %s: %v", s.what, err)
			if err == nil {
				walk("snmp", vmCpe, vmCpeInet)
				running("snmp", "map cpe")
				err = k.Set(i(s.undo, 6))
				k.Sayf("  destroy %s: %v", s.undo, err)
				break
			}
		}
		left = walk("snmp removed", vmCpe+".3", vmCpeInet+".4")
		if left > 0 {
			merge("no ip igmp snooping map cpe vlan 3004")
			left = walk("cli clean-up", vmCpe+".3", vmCpeInet+".4")
		}
		k.Check("every CPE map removed", left == 0, fmt.Sprintf("%d rows left", left))

		mode, _ := k.Num(vmPortMode + "." + x)
		if mode != 11 {
			k.Say("  the port is not an access port: the customer-mode step is left out")
			return nil
		}
		merge("interface " + port + "\nswitchport mode customer\nswitchport customer multicast-tv vlan add 3001\nexit")
		show("customer member", portObjs...)
		show("TV VLAN 3001 ports", vmTvPorts+".2.3001", vmTvPortsIn+".2.3001")
		running("customer", "switchport", "multicast-tv")
		merge("interface " + port + "\nswitchport customer multicast-tv vlan remove 3001\nexit")
		show("customer removed", vmCustomer+".2."+x, vmPortTv+".1."+x, vmTvPorts+".2.3001")
		// The same membership over SNMP: the port's list of TV VLANs. VLAN
		// 3001 is in the 2049-3072 list (column 3), octet 119, top bit.
		list := make([]byte, 128)
		off := 3001 - 2049
		list[off/8] = 0x80 >> uint(off%8)
		err := k.Set(snmpx.SetVB{OID: vmPortTv + ".3." + x, Type: 4, Value: list})
		show(fmt.Sprintf("snmp port TV list 2049-3072 set: %v", err), vmPortTv+".3."+x, vmCustomer+".4."+x, vmTvPorts+".2.3001")
		if err == nil {
			err = k.Set(snmpx.SetVB{OID: vmPortTv + ".3." + x, Type: 4, Value: make([]byte, 128)})
			show(fmt.Sprintf("snmp port TV list cleared: %v", err), vmPortTv+".3."+x, vmCustomer+".4."+x)
		}
		// Back to the port's own mode, the way the app sets it.
		err = k.Set(i(vmPortMode+"."+x, mode))
		k.Sayf("  mode back to %d over SNMP: %v", mode, err)
		if now := portSection(); now != startPort {
			k.Sayf("  port section after: %s", now)
			merge(strings.ReplaceAll(startPort, " | ", "\n"))
			k.Sayf("  port section after the start lines merged: %s", portSection())
		}
		return nil
	})

	k.Section("VLAN Translation", func() error {
		show("mapping", vmMapCos, vmMapEth, vmMaxMap, vmMaxMapNext)
		walk("mapping", vmV+".48.77.1.7", vmV+".48.78.1.4", vmV+".48.75.1.2")
		c0, ok := k.Num(vmMapCos)
		k.Check("default tunneling CoS read", ok)
		if !ok {
			return nil
		}
		to := int64(3)
		if c0 == 3 {
			to = 4
		}
		err := k.Set(i(vmMapCos, to))
		c1, _ := k.Num(vmMapCos)
		k.Sayf("  set CoS %d: %v, reads %d", to, err, c1)
		running("cos", "tunnel", "vlan-mapping", "l2protocol")
		err = k.Set(i(vmMapCos, c0))
		c2, _ := k.Num(vmMapCos)
		k.Check("default tunneling CoS put back", err == nil && c2 == c0, fmt.Sprint(err))
		return nil
	})

	merge("vlan database\nno vlan 3001-3004\nexit")
	gone := dropVlans()
	k.Check("test VLANs 3001 to 3004 removed", gone == 4, fmt.Sprintf("%d of 4", gone))
	endPort := portSection()
	k.Sayf("  end port section: %s", endPort)
	if endPort != startPort {
		k.Check("the port's configuration lines as before", false, "start: "+startPort)
	}
	ok := values() == start && gone == 4 && endPort == startPort
	k.Check("the switch and the port as before", ok)
	closing := "RESTORED OK"
	if !ok {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, ok, "")
}
