package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// fhs-attach-probe: what the switch's FHS Status and Policy Attachment pages
// read and write (CISCOSB-IPV6FHS-MIB, vendor .215), for building them
// (MODULE-STANDARD rules 5 and 6).
//
//  1. Reads each feature's active policy row (.N.7, by ifIndex and VLAN) for
//     the test port, and how far a walk of .1.7 goes.
//  2. Makes a throwaway VLAN (--vlan, default 3990) and, by SNMP, an RA guard
//     policy "sbslab" (role router), attaches it to the VLAN through the
//     policy's VLAN list (.3.5) and to the test port (.3.2), reads every
//     table and the running configuration, then takes it all out.
//  3. Tries the per-VLAN attachment rows (.3.4) and a built-in policy on the
//     port, and makes one policy of each other feature.
//  4. Makes the same with the switch's own configuration lines, reads the
//     rows the switch made, and takes them out.
//
// Only the test port (--port, default ifIndex 4, gi1/0/4) and the throwaway
// VLAN are used. Nothing is saved.
func init() {
	register(Test{Name: "fhs-attach-probe", Usage: "[--port=4] [--vlan=3990] [--phase=2]", Run: runFhsAttachProbe, Minutes: 10,
		NotInAll: "a read-out for decoding the FHS Status and Policy Attachment tables, not a test of the app"})
}

const fapBase = vendor + ".215"

func runFhsAttachProbe(k *labkit.Kit, a Args) int {
	port, vlan := 4, 3990
	if v, ok := a.Flags["port"]; ok {
		fmt.Sscan(v, &port)
	}
	if v, ok := a.Flags["vlan"]; ok {
		fmt.Sscan(v, &vlan)
	}
	if port == 1000 || vlan == 1 {
		k.Say("the uplink and VLAN 1 are never used")
		return 2
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %d (1 = saved, 2 = unsaved changes)", n)
	}
	k.Sayf("port ifIndex %d is %s", port, textOr(k, fmt.Sprintf("1.3.6.1.2.1.31.1.1.1.1.%d", port)))
	if a.Flags["phase"] == "2" {
		return fhsAttachProbe2(k, port, vlan)
	}
	name := "sbslab"
	nix := asciiIx(name)
	f := func(n int, rest string, a ...any) string {
		return fmt.Sprintf("%s.%d.%s", fapBase, n, fmt.Sprintf(rest, a...))
	}
	vlanBytes := func(v int) (part int, b []byte) {
		b = make([]byte, 128)
		off := (v - 1) % 1024
		b[off/8] |= 0x80 >> (off % 8)
		return (v - 1) / 1024, b
	}
	active := func(n, v int) string {
		cols := map[int]int{1: 6, 2: 12, 3: 22, 4: 20, 5: 14, 6: 6}[n]
		var oids []string
		for c := 3; c <= cols; c++ {
			oids = append(oids, f(n, "7.1.%d.%d.%d", c, port, v))
		}
		vbs, err := k.Get(oids...)
		if err != nil {
			return "GET failed: " + err.Error()
		}
		var out []string
		for i, vb := range vbs {
			out = append(out, fmt.Sprintf("%d=%s", i+3, asShow(vb)))
		}
		return strings.Join(out, " ")
	}
	tables := func(n int) {
		k.Sayf("  .%d.1 policies: %s", n, rawWalkColsN(k, f(n, "1.1"), 8, 2, 3))
		k.Sayf("  .%d.2 port attach: %s", n, rawWalkColsN(k, f(n, "2.1"), 8, 3, 6, 7))
		k.Sayf("  .%d.3 policy-port: %s", n, rawWalkColsN(k, f(n, "3.1"), 8, 3, 6))
		k.Sayf("  .%d.4 VLAN attach: %s", n, rawWalkColsN(k, f(n, "4.1"), 8, 2, 3))
		k.Sayf("  .%d.5 policy VLANs: %s", n, rawWalkColsN(k, f(n, "5.1"), 4, 5))
	}

	k.Section("read: active policies", func() error {
		for n := 1; n <= 6; n++ {
			k.Sayf("  .%d.7 for port %d VLAN 1: %s", n, port, active(n, 1))
		}
		vbs, err := k.Walk(f(1, "7.1.3"))
		if err != nil {
			k.Say("  walk .1.7.1.3: " + err.Error())
		} else {
			k.Sayf("  walk .1.7.1.3: %d rows; first %s", len(vbs), rawWalkColsN(k, f(1, "7.1"), 3, 3))
		}
		return nil
	})

	made, undoVlan, err := k.EnsureVlan(vlan)
	if err != nil {
		k.Check("the throwaway VLAN made", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	k.Sayf("VLAN %d made here: %v", vlan, made)

	k.Section("SNMP: RA guard policy, VLAN list and port attachment", func() error {
		st := f(3, "1.1.13.%s", nix)
		err := k.Set(snmpx.SetVB{OID: st, Type: 2, Value: int64(4)})
		k.Say("  policy createAndGo alone: " + orOK(errText(err)))
		if err != nil {
			err = k.Set(snmpx.SetVB{OID: f(3, "1.1.2.%s", nix), Type: 2, Value: int64(2)}, snmpx.SetVB{OID: st, Type: 2, Value: int64(4)})
			k.Say("  with role router: " + orOK(errText(err)))
		} else {
			err = k.Set(snmpx.SetVB{OID: f(3, "1.1.2.%s", nix), Type: 2, Value: int64(2)})
			k.Say("  role router after: " + orOK(errText(err)))
		}
		tables(3)
		part, b := vlanBytes(vlan)
		err = k.Set(snmpx.SetVB{OID: f(3, "5.1.%d.%s", 2+part, nix), Type: 4, Value: b})
		k.Sayf("  policy VLAN list (.3.5 col %d) with VLAN %d: %s", 2+part, vlan, orOK(errText(err)))
		// The port attachment, for the throwaway VLAN only.
		pix := fmt.Sprintf("%d.%s", port, nix)
		vbs := []snmpx.SetVB{}
		for p := 0; p < 4; p++ {
			bb := make([]byte, 128)
			if p == part {
				bb = b
			}
			vbs = append(vbs, snmpx.SetVB{OID: f(3, "2.1.%d.%s", 3+p, pix), Type: 4, Value: bb})
		}
		err = k.Set(snmpx.SetVB{OID: f(3, "2.1.7.%s", pix), Type: 2, Value: int64(4)})
		k.Say("  port attach createAndGo alone: " + orOK(errText(err)))
		tables(3)
		err = k.Set(vbs...)
		k.Say("  port attach VLAN lists to the throwaway VLAN: " + orOK(errText(err)))
		tables(3)
		k.Sayf("  active RA guard, port %d VLAN %d: %s", port, vlan, active(3, vlan))
		k.Sayf("  active RA guard, port %d VLAN 1: %s", port, active(3, 1))
		k.Say("  running: " + runningWith(k, "ipv6 nd raguard", "interface", "device-role"))
		err = k.Set(snmpx.SetVB{OID: f(3, "2.1.7.%s", pix), Type: 2, Value: int64(6)})
		k.Say("  port attach destroy: " + orOK(errText(err)))
		err = k.Set(snmpx.SetVB{OID: f(3, "5.1.%d.%s", 2+part, nix), Type: 4, Value: make([]byte, 128)})
		k.Say("  policy VLAN list cleared: " + orOK(errText(err)))
		tables(3)

		// The per-VLAN rows (.3.4): name and status in one PDU.
		vix := fmt.Sprint(vlan)
		err = k.Set(snmpx.SetVB{OID: f(3, "4.1.2.%s", vix), Type: 4, Value: []byte(name)}, snmpx.SetVB{OID: f(3, "4.1.3.%s", vix), Type: 2, Value: int64(4)})
		k.Say("  VLAN row (.3.4) name + createAndGo: " + orOK(errText(err)))
		tables(3)
		k.Sayf("  active RA guard, port %d VLAN %d: %s", port, vlan, active(3, vlan))
		err = k.Set(snmpx.SetVB{OID: f(3, "4.1.3.%s", vix), Type: 2, Value: int64(6)})
		k.Say("  VLAN row destroy: " + orOK(errText(err)))
		tables(3)

		// A built-in policy on the port.
		bix := fmt.Sprintf("%d.%s", port, asciiIx("vlan_default"))
		err = k.Set(snmpx.SetVB{OID: f(3, "2.1.7.%s", bix), Type: 2, Value: int64(4)})
		k.Say("  vlan_default on the port: " + orOK(errText(err)))
		if err == nil {
			tables(3)
			k.Say("  destroy: " + orOK(errText(k.Set(snmpx.SetVB{OID: f(3, "2.1.7.%s", bix), Type: 2, Value: int64(6)}))))
		}
		// Delete the policy.
		err = k.Set(snmpx.SetVB{OID: st, Type: 2, Value: int64(6)})
		k.Say("  policy destroy: " + orOK(errText(err)))
		tables(3)
		return nil
	})

	k.Section("SNMP: one policy of each other feature, attached to the port", func() error {
		status := map[int]int{1: 3, 2: 6, 4: 7, 5: 9, 6: 3}
		for _, n := range []int{1, 2, 4, 5, 6} {
			st := f(n, "1.1.%d.%s", status[n], nix)
			err := k.Set(snmpx.SetVB{OID: st, Type: 2, Value: int64(4)})
			k.Sayf("  .%d policy createAndGo: %s", n, orOK(errText(err)))
			pix := fmt.Sprintf("%d.%s", port, nix)
			err = k.Set(snmpx.SetVB{OID: f(n, "2.1.7.%s", pix), Type: 2, Value: int64(4)})
			k.Sayf("  .%d port attach: %s", n, orOK(errText(err)))
			tables(n)
			k.Sayf("  .%d active, port %d VLAN %d: %s", n, port, vlan, active(n, vlan))
			k.Sayf("  .%d port detach: %s", n, orOK(errText(k.Set(snmpx.SetVB{OID: f(n, "2.1.7.%s", pix), Type: 2, Value: int64(6)}))))
			k.Sayf("  .%d policy destroy: %s", n, orOK(errText(k.Set(snmpx.SetVB{OID: st, Type: 2, Value: int64(6)}))))
		}
		return nil
	})

	k.Section("CLI: RA guard policy attached to the port and the VLAN", func() error {
		pn := k.Hide(textOr(k, fmt.Sprintf("1.3.6.1.2.1.31.1.1.1.1.%d", port)))
		add := "ipv6 nd raguard policy sbscli\ndevice-role router\nexit\n" +
			"interface " + pn + "\nipv6 nd raguard attach-policy sbscli vlan " + fmt.Sprint(vlan) + "\nexit\n" +
			"interface vlan " + fmt.Sprint(vlan) + "\nipv6 nd raguard attach-policy sbscli\nexit"
		k.Say("  merge: " + orOK(errText(k.MergeRunning(add))))
		time.Sleep(2 * time.Second)
		tables(3)
		k.Sayf("  active RA guard, port %d VLAN %d: %s", port, vlan, active(3, vlan))
		k.Say("  running: " + runningWith(k, "ipv6 nd raguard", "interface", "device-role"))
		undo := "interface " + pn + "\nno ipv6 nd raguard attach-policy\nexit\n" +
			"interface vlan " + fmt.Sprint(vlan) + "\nno ipv6 nd raguard attach-policy\nexit\nno ipv6 nd raguard policy sbscli"
		k.Say("  undo merge: " + orOK(errText(k.MergeRunning(undo))))
		time.Sleep(2 * time.Second)
		tables(3)
		return nil
	})

	// Whatever is left of ours, by RowStatus.
	left := 0
	for n := 1; n <= 6; n++ {
		for _, t := range []struct{ entry, col string }{{"4.1", "3"}, {"2.1", "7"}, {"1.1", map[int]string{1: "3", 2: "6", 3: "13", 4: "7", 5: "9", 6: "3"}[n]}} {
			vbs, err := k.Walk(f(n, "%s.%s", t.entry, t.col))
			if err != nil {
				continue
			}
			for _, vb := range vbs {
				ix := strings.TrimPrefix(vb.OID, f(n, "%s.%s.", t.entry, t.col))
				ours := strings.Contains(ix, asciiIx("sbs")) || (t.entry == "4.1" && ix == fmt.Sprint(vlan)) || (t.entry == "2.1" && strings.HasSuffix(ix, asciiIx("vlan_default")) && strings.HasPrefix(ix, fmt.Sprint(port)+"."))
				if !ours {
					continue
				}
				left++
				k.Sayf("  .%d.%s row %s left, destroyed: %s", n, t.entry, ix, orOK(errText(k.Set(snmpx.SetVB{OID: vb.OID, Type: 2, Value: int64(6)}))))
			}
		}
	}
	undoVlan()
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %d", n)
	}
	k.Check("nothing of the probe's left behind", left == 0, fmt.Sprint(left, " rows removed by RowStatus at the end"))
	if left == 0 {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("RESTORED OK", true, "Rows left by a step were removed at the end.")
}

// fhsAttachProbe2: whether a port attachment made over SNMP reaches the
// running configuration in each way of making it, the neighbor binding
// active table (.4.9), and what attaching a second policy to a VLAN that
// has one does.
func fhsAttachProbe2(k *labkit.Kit, port, vlan int) int {
	f := func(n int, rest string, a ...any) string {
		return fmt.Sprintf("%s.%d.%s", fapBase, n, fmt.Sprintf(rest, a...))
	}
	nix, nix2 := asciiIx("sbslab"), asciiIx("sbslab2")
	pix := fmt.Sprintf("%d.%s", port, nix)
	part, off := (vlan-1)/1024, (vlan-1)%1024
	only := func() []snmpx.SetVB {
		var vbs []snmpx.SetVB
		for p := 0; p < 4; p++ {
			b := make([]byte, 128)
			if p == part {
				b[off/8] |= 0x80 >> (off % 8)
			}
			vbs = append(vbs, snmpx.SetVB{OID: f(3, "2.1.%d.%s", 3+p, pix), Type: 4, Value: b})
		}
		return vbs
	}
	run := func() string {
		return runningWith(k, "ipv6 nd raguard", "interface GigabitEthernet1/0/4", "device-role")
	}
	k.Sayf("  .4.9 for port %d VLAN 1: %s", port, rawGetCols(k, f(4, "9.1"), fmt.Sprintf("%d.1", port), 3, 20))
	made, undoVlan, err := k.EnsureVlan(vlan)
	if err != nil {
		k.Check("the throwaway VLAN made", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	k.Sayf("VLAN %d made here: %v", vlan, made)
	k.Section("port attachment and the running configuration", func() error {
		st := f(3, "1.1.13.%s", nix)
		k.Say("  policy sbslab: " + orOK(errText(k.Set(snmpx.SetVB{OID: f(3, "1.1.2.%s", nix), Type: 2, Value: int64(2)}, snmpx.SetVB{OID: st, Type: 2, Value: int64(4)}))))
		ps := f(3, "2.1.7.%s", pix)
		k.Say("  A. lists + createAndGo in one PDU: " + orOK(errText(k.Set(append(only(), snmpx.SetVB{OID: ps, Type: 2, Value: int64(4)})...))))
		k.Say("     row: " + rawGetCols(k, f(3, "2.1"), pix, 6, 7))
		k.Say("     running: " + run())
		k.Say("     destroy: " + orOK(errText(k.Set(snmpx.SetVB{OID: ps, Type: 2, Value: int64(6)}))))
		k.Say("  B. createAndGo alone (all VLANs): " + orOK(errText(k.Set(snmpx.SetVB{OID: ps, Type: 2, Value: int64(4)}))))
		k.Say("     running: " + run())
		k.Say("  C. then the lists to the VLAN: " + orOK(errText(k.Set(only()...))))
		k.Say("     running: " + run())
		k.Say("     destroy: " + orOK(errText(k.Set(snmpx.SetVB{OID: ps, Type: 2, Value: int64(6)}))))
		k.Say("     running after: " + run())
		k.Say("  D. createAndWait, the lists, then active: " + orOK(errText(k.Set(snmpx.SetVB{OID: ps, Type: 2, Value: int64(5)}))))
		k.Say("     lists: " + orOK(errText(k.Set(only()...))))
		k.Say("     active: " + orOK(errText(k.Set(snmpx.SetVB{OID: ps, Type: 2, Value: int64(1)}))))
		k.Say("     row: " + rawGetCols(k, f(3, "2.1"), pix, 6, 7))
		k.Say("     running: " + run())
		k.Say("     destroy: " + orOK(errText(k.Set(snmpx.SetVB{OID: ps, Type: 2, Value: int64(6)}))))
		k.Say("  E. the VLAN attachment (.3.5) while the port has one too:")
		b0 := make([]byte, 128)
		b0[off/8] |= 0x80 >> (off % 8)
		k.Say("     port: " + orOK(errText(k.Set(append(only(), snmpx.SetVB{OID: ps, Type: 2, Value: int64(4)})...))))
		k.Say("     VLAN: " + orOK(errText(k.Set(snmpx.SetVB{OID: f(3, "5.1.%d.%s", 2+part, nix), Type: 4, Value: b0}))))
		k.Say("     running: " + run())
		k.Say("     unsaved now: " + textOr(k, vendor+".1.13.0"))
		k.Say("     destroy port: " + orOK(errText(k.Set(snmpx.SetVB{OID: ps, Type: 2, Value: int64(6)}))))
		k.Say("     clear VLAN: " + orOK(errText(k.Set(snmpx.SetVB{OID: f(3, "5.1.%d.%s", 2+part, nix), Type: 4, Value: make([]byte, 128)}))))
		// A second policy on a VLAN that has one.
		st2 := f(3, "1.1.13.%s", nix2)
		k.Say("  policy sbslab2: " + orOK(errText(k.Set(snmpx.SetVB{OID: st2, Type: 2, Value: int64(4)}))))
		b := make([]byte, 128)
		b[off/8] |= 0x80 >> (off % 8)
		k.Say("  sbslab on the VLAN: " + orOK(errText(k.Set(snmpx.SetVB{OID: f(3, "5.1.%d.%s", 2+part, nix), Type: 4, Value: b}))))
		k.Say("  sbslab2 on the same VLAN: " + orOK(errText(k.Set(snmpx.SetVB{OID: f(3, "5.1.%d.%s", 2+part, nix2), Type: 4, Value: b}))))
		k.Say("  .3.4: " + rawWalkColsN(k, f(3, "4.1"), 4, 2))
		k.Say("  .3.5 col: " + rawWalkColsN(k, f(3, "5.1"), 4, 2+part))
		k.Say("  delete sbslab while attached to the VLAN: " + orOK(errText(k.Set(snmpx.SetVB{OID: st, Type: 2, Value: int64(6)}))))
		k.Say("  .3.4 after: " + rawWalkColsN(k, f(3, "4.1"), 4, 2))
		for _, o := range []string{f(3, "5.1.%d.%s", 2+part, nix), f(3, "5.1.%d.%s", 2+part, nix2)} {
			_ = k.Set(snmpx.SetVB{OID: o, Type: 4, Value: make([]byte, 128)})
		}
		for _, o := range []string{st, st2} {
			_ = k.Set(snmpx.SetVB{OID: o, Type: 2, Value: int64(6)})
		}
		return nil
	})
	left := 0
	for _, t := range []string{f(3, "4.1.3"), f(3, "2.1.7"), f(3, "1.1.13")} {
		vbs, _ := k.Walk(t)
		for _, vb := range vbs {
			ix := strings.TrimPrefix(vb.OID, t+".")
			if strings.Contains(ix, asciiIx("sbs")) || ix == fmt.Sprint(vlan) {
				left++
				k.Sayf("  %s left, destroyed: %s", vb.OID, orOK(errText(k.Set(snmpx.SetVB{OID: vb.OID, Type: 2, Value: int64(6)}))))
			}
		}
	}
	undoVlan()
	k.Say("  running at the end: " + run())
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %d", n)
	}
	k.Check("nothing of the probe's left behind", left == 0, fmt.Sprint(left, " rows removed at the end"))
	return k.Finish("RESTORED OK", true, "")
}

// rawGetCols is columns lo..hi of one row, read by GET.
func rawGetCols(k *labkit.Kit, entry, ix string, lo, hi int) string {
	var oids []string
	for c := lo; c <= hi; c++ {
		oids = append(oids, fmt.Sprintf("%s.%d.%s", entry, c, ix))
	}
	vbs, err := k.Get(oids...)
	if err != nil {
		return "GET failed: " + err.Error()
	}
	var out []string
	for i, vb := range vbs {
		out = append(out, fmt.Sprintf("%d=%s", lo+i, asShow(vb)))
	}
	return strings.Join(out, " ")
}
