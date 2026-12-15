package labtests

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// admin-extras-probe: what the switch's Bluetooth Settings, Cisco Business
// Dashboard Settings and Discovery - Bonjour pages are made of
// (MODULE-STANDARD rules 5 and 6). It reads CISCOSB-bluetooth (rlBlth,
// vendor .246), the Bluetooth interface's IF-MIB rows and address,
// CISCOSB-findit (rlFindit, .235) with the probe's syslog choices (.82.2.24
// and .25) and CISCOSB-bonjour (rlBonjour, .114); changes each setting once
// by SNMP, diffs the running configuration to see which command each object
// is, and puts everything back by the same objects. Nothing is saved. The
// PIN and the dashboard's key and secret are never read or printed.
func init() {
	register(Test{Name: "admin-extras-probe", Run: runAdminExtrasProbe, Minutes: 10,
		NotInAll: "a read-out for decoding the Bluetooth, Dashboard and Bonjour pages, not a test of the app"})
}

const (
	axBt        = vendor + ".246.1.1"
	axBtIf      = 1800
	axIfAdmin   = "1.3.6.1.2.1.2.2.1.7"
	axIfOper    = "1.3.6.1.2.1.2.2.1.8"
	axIfAlias   = "1.3.6.1.2.1.31.1.1.1.18"
	axIfName    = "1.3.6.1.2.1.31.1.1.1.1"
	axIpAd      = vendor + ".26.1.1"
	axFi        = vendor + ".235"
	axFiTable   = axFi + ".3.1"
	axFiStatus  = axFi + ".8.1"
	axFiLevel   = vendor + ".82.2.24.0"
	axFiModule  = vendor + ".82.2.25.0"
	axBj        = vendor + ".114"
	axBjL2      = axBj + ".4.1"
	axBjCustom  = vendor + ".143.1.1"
	axTestIP    = "192.0.2.77"
	axTestMask  = "255.255.255.0"
	axTestMgrIP = "192.0.2.10"
)

func runAdminExtrasProbe(k *labkit.Kit, a Args) int {
	bt := func(c int) string { return axBt + "." + strconv.Itoa(c) + "." + strconv.Itoa(axBtIf) }
	fi := func(c int) string { return axFiTable + "." + strconv.Itoa(c) + ".1" }
	spec := labkit.Spec{
		Objects: []string{bt(3), axIfAdmin + ".1800", axIfAlias + ".1800",
			axFi + ".1.0", fi(2), fi(3), fi(4), fi(5), fi(9), fi(10), fi(11), axFiLevel, axFiModule,
			axBj + ".1.0", axBj + ".5.0"},
		Tables: []string{axBjL2},
	}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	addrs := func() string {
		vbs, err := k.Walk(axIpAd + ".2")
		if err != nil {
			return "walk failed: " + err.Error()
		}
		var out []string
		for _, vb := range vbs {
			out = append(out, strings.TrimPrefix(vb.OID, axIpAd+".2.")+" on "+fmt.Sprint(vb.Value))
		}
		return strings.Join(out, ", ")
	}
	read := func(when string) {
		k.Say("---- " + when)
		// Column 2 is the PIN: never read. Column 4 (the dongle's MAC) only
		// says whether it is all zeros.
		k.Say("  bluetooth: " + rawWalkCols(k, axBt, axBtIf, 1, 3, 5, 6, 7, 8))
		mac := k.Hex(bt(4))
		k.Sayf("  dongle MAC all zeros: %v (length %d)", strings.Trim(mac, "0") == "", len(mac)/2)
		k.Say("  if 1800: name/admin/oper/alias: " + firstN(rawGet(k, axIfName+".1800", axIfAdmin+".1800", axIfOper+".1800", axIfAlias+".1800"), 8))
		k.Say("  IPv4 addresses (address on ifIndex): " + addrs())
		k.Say("  findit scalars 1,2,4,5,6,7,9: " + rawGet(k, axFi+".1.0", axFi+".2.0", axFi+".4.0", axFi+".5.0", axFi+".6.0", axFi+".7.0", axFi+".9.0"))
		k.Say("  findit table (2,3,4,5,8,9,10,11): " + rawWalkCols(k, axFiTable, 1, 2, 3, 4, 5, 8, 9, 10, 11))
		k.Say("  findit key id set: " + nonEmpty(k, fi(6)) + "; secret set: " + nonEmpty(k, fi(7)))
		k.Say("  findit status: " + rawWalkCols(k, axFiStatus, 1, 2, 3, 4))
		k.Say("  findit log level/module: " + rawGet(k, axFiLevel, axFiModule))
		k.Say("  bonjour publish/l2mode/instance/host: " + rawGet(k, axBj+".1.0", axBj+".5.0", axBj+".6.0", axBj+".7.0"))
		k.Say("  bonjour L2 table: " + rawWalk(k, axBjL2))
		k.Say("  bonjour status: " + firstN(rawWalk(k, axBj+".2.1"), 24))
		k.Say("  bonjour state: " + firstN(rawWalk(k, axBj+".3.1"), 40))
		k.Say("  custom bonjour services: " + firstN(rawWalk(k, axBjCustom), 40))
	}
	read("as found")
	runBefore, err := k.FetchConfig("running", 60*time.Second)
	if err != nil {
		k.Say("  running before: fetch failed: " + err.Error())
	}
	k.Say("  running, as found: " + labkit.JSON(linesStarting(runBefore, "bluetooth", "interface bluetooth", "bonjour", "cbd", "probe", "dashboard", "findit", "logging")))

	// The Bonjour test interface: an IP interface not in the L2 table yet.
	inL2 := map[string]bool{}
	if vbs, err := k.Walk(axBjL2 + ".2"); err == nil {
		for _, vb := range vbs {
			inL2[strings.TrimPrefix(vb.OID, axBjL2+".2.")] = true
		}
	}
	bjIf := ""
	if vbs, err := k.Walk(axIpAd + ".2"); err == nil {
		for _, vb := range vbs {
			if x := fmt.Sprint(vb.Value); !inL2[x] && x != "1800" && bjIf == "" {
				if n, _ := strconv.Atoi(x); n >= 100000 {
					bjIf = x
				}
			}
		}
	}
	if bjIf == "" {
		bjIf = "100010"
	}
	k.Say("  Bonjour test interface: ifIndex " + bjIf)

	admin, _ := k.Num(axIfAdmin + ".1800")
	flip := int64(2)
	if admin == 2 {
		flip = 1
	}
	try := func(what string, vbs ...snmpx.SetVB) {
		k.Sayf("  %s: %s", what, orOK(errText(k.Set(vbs...))))
	}
	k.Section("1. every setting changed once", func() error {
		try(fmt.Sprintf("ifAdminStatus.1800 %d -> %d", admin, flip), snmpx.SetVB{OID: axIfAdmin + ".1800", Type: 2, Value: flip})
		try("rlBlthDeviceName sbs-lab-bt", snmpx.SetVB{OID: bt(3), Type: 4, Value: []byte("sbs-lab-bt")})
		try("ifAlias.1800 sbs-lab-desc", snmpx.SetVB{OID: axIfAlias + ".1800", Type: 4, Value: []byte("sbs-lab-desc")})
		try("address "+axTestIP+"/24 on 1800", snmpx.SetVB{OID: axIpAd + ".6." + axTestIP, Type: 2, Value: int64(1)},
			snmpx.SetVB{OID: axIpAd + ".2." + axTestIP, Type: 2, Value: int64(axBtIf)},
			snmpx.SetVB{OID: axIpAd + ".3." + axTestIP, Type: 64, Value: axTestMask})
		try("findit log level debug(1)", snmpx.SetVB{OID: axFiLevel, Type: 2, Value: int64(1)})
		mod, _ := k.Num(axFiModule)
		try(fmt.Sprintf("findit log module %d -> %d", mod, mod^1), snmpx.SetVB{OID: axFiModule, Type: 66, Value: mod ^ 1})
		try("findit manager port 8443", snmpx.SetVB{OID: fi(5), Type: 2, Value: int64(8443)})
		try("findit manager address as text", snmpx.SetVB{OID: fi(4), Type: 4, Value: []byte(axTestMgrIP)})
		if v := k.Hex(fi(4)); v == "" {
			try("findit manager address as 4 bytes", snmpx.SetVB{OID: fi(4), Type: 4, Value: []byte{192, 0, 2, 10}})
		}
		try("findit organization sbs-lab-org", snmpx.SetVB{OID: fi(2), Type: 4, Value: []byte("sbs-lab-org")})
		try("findit network sbs-lab-net", snmpx.SetVB{OID: fi(3), Type: 4, Value: []byte("sbs-lab-net")})
		try("findit probe enabled(1)", snmpx.SetVB{OID: axFi + ".1.0", Type: 2, Value: int64(1)})
		try("bonjour publish disable(2)", snmpx.SetVB{OID: axBj + ".1.0", Type: 2, Value: int64(2)})
		try("bonjour L2 row "+bjIf+" createAndGo", snmpx.SetVB{OID: axBjL2 + ".2." + bjIf, Type: 2, Value: int64(4)})
		labkit.Wait(5e9)
		read("every setting changed")
		after, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Say("  running after: fetch failed: " + err.Error())
		} else {
			k.Say("  running lines gone: " + labkit.JSON(configOnly(runBefore, after)))
			k.Say("  running lines new: " + labkit.JSON(configOnly(after, runBefore)))
		}
		try("findit manager connection enabled(1) (deprecated column)", snmpx.SetVB{OID: fi(9), Type: 2, Value: int64(1)})
		labkit.Wait(3e9)
		k.Say("  findit table/status after connection on: " + rawWalkCols(k, axFiTable, 1, 9) + " | " + rawWalkCols(k, axFiStatus, 1, 2, 3, 4))
		after2, err := k.FetchConfig("running", 60*time.Second)
		if err == nil {
			k.Say("  running lines new with the connection on: " + labkit.JSON(configOnly(after2, after)))
		}
		return nil
	})
	k.Section("2. put back", func() error {
		try("findit manager connection back", snmpx.SetVB{OID: fi(9), Type: 2, Value: int64(2)})
		try("findit probe back", snmpx.SetVB{OID: axFi + ".1.0", Type: 2, Value: int64(2)})
		try("address "+axTestIP+" removed", snmpx.SetVB{OID: axIpAd + ".6." + axTestIP, Type: 2, Value: int64(2)})
		if !inL2[bjIf] {
			try("bonjour L2 row "+bjIf+" destroy", snmpx.SetVB{OID: axBjL2 + ".2." + bjIf, Type: 2, Value: int64(6)})
		}
		return nil
	})
	final := k.PutBackChanged(before, spec)
	labkit.Wait(3e9)
	read("put back")
	if end, err := k.FetchConfig("running", 60*time.Second); err == nil && runBefore != "" {
		gone, added := configOnly(runBefore, end), configOnly(end, runBefore)
		k.Check("running configuration as found", len(gone) == 0 && len(added) == 0, "gone "+labkit.JSON(gone)+" new "+labkit.JSON(added))
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// rawGet is some objects by GET, bytes in hexadecimal (and as text where
// printable).
func rawGet(k *labkit.Kit, oids ...string) string {
	vbs, err := k.Get(oids...)
	if err != nil {
		return "get failed: " + err.Error()
	}
	var out []string
	for _, vb := range vbs {
		v := fmt.Sprint(vb.Value)
		if b, ok := vb.Value.([]byte); ok {
			v = fmt.Sprintf("%x", b)
			if printable(b) && len(b) > 0 {
				v += "(" + string(b) + ")"
			}
		}
		if vb.Missing != "" {
			v = vb.Missing
		}
		out = append(out, v)
	}
	return strings.Join(out, " ")
}

// nonEmpty says whether a secret column holds anything, never what.
func nonEmpty(k *labkit.Kit, oid string) string {
	vbs, err := k.Get(oid)
	if err != nil || len(vbs) != 1 {
		return "?"
	}
	if b, ok := vbs[0].Value.([]byte); ok {
		return strconv.FormatBool(len(b) > 0)
	}
	return vbs[0].Missing
}

// configOnly is the lines of a that b does not have, secrets left out
// (linesStarting with an empty prefix keeps every line).
func configOnly(a, b string) []string {
	have := map[string]bool{}
	for _, l := range linesStarting(b, "") {
		have[l] = true
	}
	out := []string{}
	for _, l := range linesStarting(a, "") {
		if l != "" && !have[l] && !strings.HasPrefix(l, "!") {
			out = append(out, l)
		}
	}
	return out
}

// admin-extras-forms-probe: the forms the first read-out left open. Which
// encoding rlFinditInetAddress takes (the switch refused 192.0.2.10 as
// text and as four bytes), whether the dashboard connection turns on once
// an address and a key ID are set, what each rlSyslogFindItLogModule bit
// is, what the Bluetooth PIN and Clear Probe Database do, each seen in the
// running configuration. Everything is put back; nothing is saved.
func init() {
	register(Test{Name: "admin-extras-forms-probe", Run: runAdminExtrasFormsProbe, Minutes: 10,
		NotInAll: "a read-out for decoding the Dashboard and Bluetooth writes, not a test of the app"})
}

func runAdminExtrasFormsProbe(k *labkit.Kit, a Args) int {
	fi := func(c int) string { return axFiTable + "." + strconv.Itoa(c) + ".1" }
	spec := labkit.Spec{Objects: []string{axFi + ".1.0", fi(4), fi(5), fi(6), fi(9), axFiLevel, axFiModule, axBt + ".3.1800"}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	try := func(what string, vbs ...snmpx.SetVB) bool {
		err := k.Set(vbs...)
		k.Sayf("  %s: %s", what, orOK(errText(err)))
		return err == nil
	}
	running := func() string {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			return "fetch failed: " + err.Error()
		}
		return labkit.JSON(linesStarting(t, "cbd", "logging cbd", "bluetooth", "no cbd"))
	}
	k.Say("  running as found: " + running())

	k.Section("1. the dashboard address", func() error {
		forms := []struct {
			what string
			v    []byte
		}{
			{"4 bytes 10.20.30.40", []byte{10, 20, 30, 40}},
			{"text 10.20.30.40", []byte("10.20.30.40")},
			{"name cbd.example.com", []byte("cbd.example.com")},
			{"type 1 + 4 bytes", []byte{1, 10, 20, 30, 40}},
			{"type 1, length 4, 4 bytes", []byte{1, 4, 10, 20, 30, 40}},
			{"16 bytes 2001:db8::40", []byte{0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x40}},
		}
		for _, f := range forms {
			if try("address as "+f.what, snmpx.SetVB{OID: fi(4), Type: 4, Value: f.v}) {
				k.Say("    reads back as " + k.Hex(fi(4)) + "; running " + running())
			}
		}
		// The address with the port in one PDU, as a page would send them.
		try("address 10.20.30.40 with port 443 in one PDU", snmpx.SetVB{OID: fi(4), Type: 4, Value: []byte{10, 20, 30, 40}},
			snmpx.SetVB{OID: fi(5), Type: 2, Value: int64(443)})
		return nil
	})
	k.Section("2. key ID and the connection", func() error {
		try("key ID sbslabkeyid", snmpx.SetVB{OID: fi(6), Type: 4, Value: []byte("sbslabkeyid")})
		k.Say("  key ID set now: " + nonEmpty(k, fi(6)))
		try("connection on (address and key ID set)", snmpx.SetVB{OID: fi(9), Type: 2, Value: int64(1)})
		labkit.Wait(3e9)
		k.Say("  connection/status: " + rawWalkCols(k, axFiTable, 1, 9) + " | " + rawWalkCols(k, axFiStatus, 1, 2, 3, 4))
		k.Say("  running: " + running())
		try("connection off", snmpx.SetVB{OID: fi(9), Type: 2, Value: int64(2)})
		try("key ID cleared", snmpx.SetVB{OID: fi(6), Type: 4, Value: []byte{}})
		try("address cleared (empty)", snmpx.SetVB{OID: fi(4), Type: 4, Value: []byte{}})
		k.Say("  running after clearing: " + running())
		return nil
	})
	k.Section("3. the log module bits", func() error {
		for _, v := range []int64{1, 2, 4, 8, 16, 32, 0} {
			if try(fmt.Sprintf("module %d", v), snmpx.SetVB{OID: axFiModule, Type: 66, Value: v}) {
				k.Say("    running: " + running())
			}
		}
		return nil
	})
	k.Section("4. Clear Probe Database", func() error {
		try("probe on", snmpx.SetVB{OID: axFi + ".1.0", Type: 2, Value: int64(1)})
		labkit.Wait(2e9)
		try("rlFinditProbeMemoryClear true(1)", snmpx.SetVB{OID: axFi + ".7.0", Type: 2, Value: int64(1)})
		k.Say("  memory clear reads " + numText(k, axFi+".7.0") + ", probe " + numText(k, axFi+".1.0") + ", oper " + numText(k, axFi+".2.0"))
		try("probe off", snmpx.SetVB{OID: axFi + ".1.0", Type: 2, Value: int64(2)})
		try("rlFinditProbeMemoryClear with the probe off", snmpx.SetVB{OID: axFi + ".7.0", Type: 2, Value: int64(1)})
		return nil
	})
	k.Section("5. the Bluetooth PIN", func() error {
		k.Say("  PIN column answers: " + nonEmpty(k, axBt+".2.1800"))
		if try("PIN 4321", snmpx.SetVB{OID: axBt + ".2.1800", Type: 4, Value: []byte("4321")}) {
			k.Say("  PIN column answers now: " + nonEmpty(k, axBt+".2.1800") + "; running " + running())
		}
		try("PIN 12345 (five digits)", snmpx.SetVB{OID: axBt + ".2.1800", Type: 4, Value: []byte("12345")})
		try("PIN abcd", snmpx.SetVB{OID: axBt + ".2.1800", Type: 4, Value: []byte("abcd")})
		if try("PIN empty (back to none)", snmpx.SetVB{OID: axBt + ".2.1800", Type: 4, Value: []byte{}}) {
			k.Say("  running " + running())
		}
		return nil
	})
	final := k.PutBackChanged(before, spec)
	k.Say("  running at the end: " + running())
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// admin-extras-cbd-probe: the dashboard address and key as the switch
// makes them itself. rlFinditInetAddress refused every SNMP form tried
// (admin-extras-forms-probe), so the address and key are set once by the
// switch's own commands (cbd address, cbd key: C1300 CLI guide, CBD Probe
// Commands), read back byte for byte, cleared, and then the same bytes are
// sent over SNMP. The key used is the guide's example; the secret is never
// printed. Everything is put back by "no" commands; nothing is saved.
func init() {
	register(Test{Name: "admin-extras-cbd-probe", Run: runAdminExtrasCbdProbe, Minutes: 10,
		NotInAll: "a read-out for decoding the dashboard address, not a test of the app"})
}

func runAdminExtrasCbdProbe(k *labkit.Kit, a Args) int {
	fi := func(c int) string { return axFiTable + "." + strconv.Itoa(c) + ".1" }
	spec := labkit.Spec{Objects: []string{axFi + ".1.0", fi(2), fi(3), fi(4), fi(5), fi(6), fi(9)}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	try := func(what string, vbs ...snmpx.SetVB) bool {
		err := k.Set(vbs...)
		k.Sayf("  %s: %s", what, orOK(errText(err)))
		return err == nil
	}
	merge := func(lines string) {
		k.Sayf("  merge %q: %s", strings.ReplaceAll(lines, "secretExample123", "<secret>"), orOK(errText(k.MergeRunning(lines))))
		labkit.Wait(2e9)
	}
	show := func(when string) {
		k.Say("---- " + when)
		k.Say("  table 2,3,4,5,9: " + rawWalkCols(k, axFiTable, 1, 2, 3, 4, 5, 9))
		k.Say("  key id: " + k.Hex(fi(6)) + "; secret set: " + nonEmpty(k, fi(7)))
		k.Say("  status: " + rawWalkCols(k, axFiStatus, 1, 2, 3, 4))
		k.Say("  running: " + runningWith(k, "cbd", "no cbd", "encrypted cbd"))
	}
	show("as found")
	var addrV4, addrName []byte
	k.Section("1. cbd address by command", func() error {
		merge("cbd address 10.20.30.40 port 8443")
		addrV4 = []byte(k.Hex(fi(4)))
		show("after cbd address 10.20.30.40 port 8443")
		merge("cbd address cbd.example.com")
		addrName = []byte(k.Hex(fi(4)))
		show("after cbd address cbd.example.com")
		merge("no cbd address")
		show("after no cbd address")
		return nil
	})
	k.Section("2. the same bytes over SNMP", func() error {
		for _, x := range []struct {
			what string
			hex  []byte
		}{{"the IPv4 form", addrV4}, {"the name form", addrName}} {
			b := hexBytes(string(x.hex))
			if len(b) == 0 {
				k.Say("  " + x.what + ": nothing was read to send")
				continue
			}
			if try("address as "+x.what+" ("+string(x.hex)+")", snmpx.SetVB{OID: fi(4), Type: 4, Value: b}) {
				k.Say("    reads back " + k.Hex(fi(4)) + "; running " + runningWith(k, "cbd address"))
			}
		}
		return nil
	})
	k.Section("3. key, organization, network, then the connection", func() error {
		merge("cbd key id 5cecde9f21bb450005fb790b secret secretExample123")
		show("after cbd key")
		try("organization sbs-lab-org", snmpx.SetVB{OID: fi(2), Type: 4, Value: []byte("sbs-lab-org")})
		try("network sbs-lab-net", snmpx.SetVB{OID: fi(3), Type: 4, Value: []byte("sbs-lab-net")})
		merge("cbd address 10.20.30.40")
		try("connection on (address, key, organization and network set)", snmpx.SetVB{OID: fi(9), Type: 2, Value: int64(1)})
		labkit.Wait(3e9)
		show("connection on")
		try("connection off", snmpx.SetVB{OID: fi(9), Type: 2, Value: int64(2)})
		try("key ID cleared by SNMP", snmpx.SetVB{OID: fi(6), Type: 4, Value: []byte{}})
		k.Say("  secret set after clearing the key ID: " + nonEmpty(k, fi(7)))
		merge("no cbd key\nno cbd address")
		show("after no cbd key, no cbd address")
		return nil
	})
	final := k.PutBackChanged(before, spec)
	show("at the end")
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// hexBytes is a hexadecimal string as bytes (nil when it is not one).
func hexBytes(h string) []byte {
	if len(h)%2 != 0 {
		return nil
	}
	out := make([]byte, len(h)/2)
	for i := range out {
		n, err := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		if err != nil {
			return nil
		}
		out[i] = byte(n)
	}
	return out
}
