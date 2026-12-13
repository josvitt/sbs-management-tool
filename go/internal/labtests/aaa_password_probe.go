package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// aaa-password-probe: the AAA and password objects the app did not read
// before 2.105 (CISCOSB-aaa.mib, rlAAA), printed by their MIB names with
// the values as the switch sends them. GET and GETNEXT only, rows capped.
// Password, salt and hash columns are never read. User names are masked.
// With --aging, password aging is turned on for a moment (365 days) so the
// expiry dates appear, then put back; nothing is saved.
func init() {
	register(Test{Name: "aaa-password-probe", Usage: "[--aging]", Run: runAaaPasswordProbe, Minutes: 3,
		NotInAll: "a read-out for decoding the AAA and password objects, not a test of the app"})
}

func runAaaPasswordProbe(k *labkit.Kit, a Args) int {
	aaa := vendor + ".79"
	show := func(v any) string {
		if b, ok := v.([]byte); ok {
			s := fmt.Sprintf("%x", b)
			if printable(b) {
				s += " (" + string(b) + ")"
			}
			return s
		}
		return fmt.Sprint(v)
	}
	scalars := []struct{ name, oid string }{
		{"rlAAARetries", aaa + ".2.0"},
		{"rlAAASystemPasswordEnabled", aaa + ".6.0"},
		{"rlAAALinePasswordEnabled", aaa + ".7.0"},
		{"rlAAAAlwaysSuccessEnabled", aaa + ".8.0"},
		{"rlAAAAccountingMngMethod", aaa + ".55.0"},
		{"rlAAAAccountingDot1xMethod", aaa + ".56.0"},
		{"rlAAAPasswordComplexityNotOldPasswordEnabled", aaa + ".63.0"},
		{"rlAAAPasswordGlobalAgingTime", aaa + ".67.0"},
		{"rlAAAPasswordRecoveryDisable", aaa + ".70.0"},
		{"rlAAAPasswordHistory", aaa + ".75.0"},
		{"rlAAAAccountingDot1xInterimUpdateInterval", aaa + ".89.0"},
		{"rlAAACommandsAuthorizationConsoleEnable", aaa + ".91.0"},
		{"rlAAACommandsAuthorizationConfigContextEnable", aaa + ".92.0"},
		{"rlRadiusGlobalDefaultSource", vendor + ".80.6.0"},
		{"rlRadiusGlobalIPv6DefaultSource", vendor + ".80.9.0"},
		{"rlTacacsGlobalDefaultSourceIpInterface", aaa + ".40.6.0"},
		{"rlTacacsGlobalDefaultSourceIPv6Interface", aaa + ".40.8.0"},
		{"rlRunningCDBequalToStartupCDB", vendor + ".1.13.0"},
	}
	readScalars := func() {
		for _, s := range scalars {
			vb, err := k.Get(s.oid)
			switch {
			case err != nil:
				k.Sayf("  %s: %v", s.name, err)
			case vb[0].Missing != "":
				k.Sayf("  %s: %s", s.name, vb[0].Missing)
			default:
				k.Sayf("  %s = %s", s.name, show(vb[0].Value))
			}
		}
	}
	// A table's columns by row, the index shown masked when it is a name.
	table := func(label, entry string, cols map[int]string, maskIndex bool) {
		k.Say("---- " + label)
		rows := map[string][]string{}
		var order []string
		for c := 1; c <= 30; c++ {
			name, ok := cols[c]
			if !ok {
				continue
			}
			vbs, err := k.Walk(entry + "." + fmt.Sprint(c))
			if err != nil {
				k.Sayf("  %s: %v", name, err)
				continue
			}
			for n, vb := range vbs {
				if n >= 40 || !strings.HasPrefix(vb.OID, entry+"."+fmt.Sprint(c)+".") {
					break
				}
				ix := vb.OID[len(entry)+len(fmt.Sprint(c))+2:]
				if _, ok := rows[ix]; !ok {
					order = append(order, ix)
				}
				rows[ix] = append(rows[ix], name+"="+show(vb.Value))
			}
		}
		for n, ix := range order {
			shown := ix
			if maskIndex {
				shown = fmt.Sprintf("user%d (index %d arcs)", n+1, len(strings.Split(ix, ".")))
			}
			k.Say("  [" + shown + "] " + strings.Join(rows[ix], "  "))
		}
		if len(order) == 0 {
			k.Say("  (no rows)")
		}
	}
	readTables := func() {
		table("rlAAALocalUserTable (no password, salt or hash)", aaa+".17.1", map[int]string{3: "privilege", 4: "status", 5: "locked", 6: "consFailed", 7: "validDays", 8: "expires", 9: "created"}, true)
		table("rlAAASysPassStatTable (enable passwords per level)", aaa+".49.1", map[int]string{1: "level", 2: "locked", 3: "consFailed", 4: "validDays", 5: "expires", 6: "created"}, false)
		table("rlAAALineTable (line passwords; no password, salt or hash)", aaa+".16.1", map[int]string{1: "portType", 3: "service", 20: "status", 21: "locked", 22: "consFailed", 23: "validDays", 24: "expires", 27: "created"}, false)
	}

	k.Say("---- scalars")
	readScalars()
	readTables()
	if !a.Flag("aging") {
		return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
	}
	ageOID := aaa + ".67.0"
	was, ok := k.Num(ageOID)
	if !ok {
		k.Say("password aging not answered; nothing written")
		return k.Finish("RESTORED OK", true, "Nothing was written.")
	}
	err := k.Set(snmpx.SetVB{OID: ageOID, Type: 2, Value: int64(365)})
	k.Say("---- password aging 365 days: " + orOK(errText(err)))
	labkit.Wait(2 * time.Second)
	readTables()
	err = k.Set(snmpx.SetVB{OID: ageOID, Type: 2, Value: was})
	now, _ := k.Num(ageOID)
	k.Sayf("---- password aging back to %d: %s, reads %d", was, orOK(errText(err)), now)
	if now == was {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", false, "password aging differs")
}
