package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// dos-filters-probe: the per-port DoS filter tables (SYN Filtering, ICMP
// Filtering and IP Fragments Filtering in rlSecuritySuiteDenyTypesTable,
// V.120.8; SYN Rate Protection in rlSecuritySuiteDoSSynAttackTable, V.120.7)
// on one port (default gi1/0/4, ifIndex 4), for decoding (MODULE-STANDARD
// rule 6).
//
//  1. DoS prevention is set to "all rules" (GlobalEnable 2): per-port rules
//     made in "switch-wide rules only" made nothing (SWITCH-NOTES).
//  2. One rule of each kind is made from the switch's own CLI, merged into
//     running one interface block at a time, and both tables are walked and
//     printed by index with the running configuration's security-suite lines.
//  3. Each switch-made row is removed with RowStatus destroy over SNMP.
//  4. The same rules are made over SNMP (createAndGo, the rate in the same
//     PDU), read back, printed, and destroyed.
//  5. The mode is put back and both tables are checked empty.
//
// Only TEST-NET addresses (192.0.2.0/24) on a port with nothing plugged in.
// Nothing is saved.
func init() {
	register(Test{Name: "dos-filters-probe", Usage: "[port ifIndex] [results folder]", Run: runDosFiltersProbe, Minutes: 20,
		NotInAll: "a read-out for decoding the per-port DoS filter tables, not a test of the app"})
}

const (
	dosOID     = "1.3.6.1.4.1.9.6.1.101.120"
	dosModeOID = dosOID + ".1.0"
	dosSynRate = dosOID + ".7.1"
	dosDeny    = dosOID + ".8.1"
)

func runDosFiltersProbe(k *labkit.Kit, a Args) int {
	ifx := portArg(k, a, 4)
	port := "GigabitEthernet1/0/" + itoa(ifx)
	i := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: v} }
	walk := func(label string) int {
		n := 0
		for _, t := range []struct{ name, oid string }{{"synRate(.7.1)", dosSynRate}, {"deny(.8.1)", dosDeny}} {
			rows, err := k.Walk(t.oid)
			if err != nil {
				k.Sayf("  %s %s: %v", label, t.name, err)
				continue
			}
			for _, v := range rows {
				k.Sayf("  %s %s %s = %v (type %d)", label, t.name, strings.TrimPrefix(v.OID, t.oid+"."), v.Value, v.Type)
				n++
			}
		}
		if n == 0 {
			k.Sayf("  %s: both tables empty", label)
		}
		return n
	}
	running := func(label string) {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Sayf("  %s running: fetch failed: %v", label, err)
			return
		}
		iface := ""
		for _, l := range strings.Split(t, "\n") {
			l = strings.TrimRight(l, " ")
			if strings.HasPrefix(l, "interface ") {
				iface = l
			}
			if strings.Contains(l, "security-suite") {
				k.Sayf("  %s running: [%s] %s", label, iface, strings.TrimSpace(l))
			}
		}
	}
	rowsOf := func() []string {
		var out []string
		for _, t := range []string{dosSynRate + ".6.", dosDeny + ".6."} {
			rows, _ := k.Walk(strings.TrimSuffix(t, "."))
			for _, v := range rows {
				out = append(out, v.OID)
			}
		}
		return out
	}

	mode0, ok := k.Num(dosModeOID)
	k.Check("DoS prevention mode read", ok)
	if !ok {
		return k.Finish("NOT STARTED", false, "-")
	}
	k.Sayf("DoS prevention mode before: %d (3 off, 1 switch-wide, 4 per-port, 2 all); port %s (ifIndex %d)", mode0, port, ifx)
	start := walk("before")
	if start > 0 {
		k.Check("both tables empty before the probe", false, "rows already there; the probe leaves them alone")
		return k.Finish("NOT STARTED", false, "-")
	}

	k.Section("mode all", func() error {
		if mode0 == 2 {
			return nil
		}
		err := k.Set(i(dosModeOID, 2))
		k.Check("DoS prevention set to all rules", err == nil, fmt.Sprint(err))
		return nil
	})

	k.Section("rules made from the CLI", func() error {
		for _, line := range []string{
			"security-suite deny syn 192.0.2.10 255.255.255.255 80",
			"security-suite deny syn any any",
			"security-suite deny icmp 192.0.2.0 255.255.255.0",
			"security-suite deny fragmented any",
			"security-suite dos syn-attack 300 192.0.2.20 255.255.255.255",
		} {
			err := k.MergeRunning("interface " + port + "\n" + line + "\nexit")
			k.Sayf("  merged %q: %v", line, err)
		}
		walk("cli")
		running("cli")
		for _, o := range rowsOf() {
			err := k.Set(i(o, 6))
			k.Sayf("  destroy %s: %v", strings.TrimPrefix(o, dosOID+"."), err)
		}
		k.Check("switch-made rows removed over SNMP", walk("after destroy") == 0)
		return nil
	})

	k.Section("rules made over SNMP", func() error {
		x := itoa(ifx)
		forms := []struct {
			what string
			vbs  []snmpx.SetVB
		}{
			{"syn 192.0.2.10/32 port 80", []snmpx.SetVB{i(dosDeny+".6."+x+".1.192.0.2.10.255.255.255.255.80", 4)}},
			{"syn any any (port 65553)", []snmpx.SetVB{i(dosDeny+".6."+x+".1.0.0.0.0.0.0.0.0.65553", 4)}},
			{"syn any any (port 0)", []snmpx.SetVB{i(dosDeny+".6."+x+".1.0.0.0.0.0.0.0.0.0", 4)}},
			{"icmp 192.0.2.0/24", []snmpx.SetVB{i(dosDeny+".6."+x+".2.192.0.2.0.255.255.255.0.0", 4)}},
			{"fragmented any", []snmpx.SetVB{i(dosDeny+".6."+x+".3.0.0.0.0.0.0.0.0.0", 4)}},
			{"syn rate 300 192.0.2.20/32", []snmpx.SetVB{i(dosSynRate+".4."+x+".192.0.2.20.255.255.255.255", 300), i(dosSynRate+".6."+x+".192.0.2.20.255.255.255.255", 4)}},
			{"syn rate 300 any", []snmpx.SetVB{i(dosSynRate+".4."+x+".0.0.0.0.0.0.0.0", 300), i(dosSynRate+".6."+x+".0.0.0.0.0.0.0.0", 4)}},
		}
		for _, f := range forms {
			err := k.Set(f.vbs...)
			k.Sayf("  create %s: %v", f.what, err)
		}
		walk("snmp")
		running("snmp")
		for _, o := range rowsOf() {
			err := k.Set(i(o, 6))
			k.Sayf("  destroy %s: %v", strings.TrimPrefix(o, dosOID+"."), err)
		}
		return nil
	})

	if mode0 != 2 {
		err := k.Set(i(dosModeOID, mode0))
		k.Check("DoS prevention mode put back", err == nil, fmt.Sprint(err))
	}
	mode1, _ := k.Num(dosModeOID)
	left := walk("end")
	ok = mode1 == mode0 && left == 0
	k.Check("the mode is as it was and both tables are empty", ok, fmt.Sprintf("mode %d, %d rows", mode1, left))
	closing := "RESTORED OK"
	if !ok {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, ok, "")
}
