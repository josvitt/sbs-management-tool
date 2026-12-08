package labtests

import (
	"encoding/hex"
	"fmt"
	"strconv"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// stack-probe: prints the stack's configuration tables as the switch
// answers them, to decode them against a setting made in the switch's own
// web page (MODULE-STANDARD rule 6): rlCascadeAdminTable (which ports stack),
// rlCascadeTable, rlPhdUnitStackPortTable and the CISCOSB-stack scalars.
// Nothing here is secret: bitmaps, numbers and port names.
//
// --auto-id also sets the standby unit's number after its next restart to
// 0 (by the MIB's range 0..255, the "auto" setting), reads it back and puts
// the number back. Nothing restarts and nothing is saved.
func init() {
	register(Test{Name: "stack-probe", Usage: "[--auto-id]", Run: runStackProbe,
		NotInAll: "a read-out for decoding the stack tables, not a test of the app"})
}

func runStackProbe(k *labkit.Kit, a Args) int {
	show := func(title, oid string) {
		rows, err := k.Walk(oid)
		if !k.Check("walk "+title, err == nil, errText(err)) {
			return
		}
		k.Sayf("  %s: %d rows", title, len(rows))
		for _, r := range rows {
			v := fmt.Sprint(r.Value)
			if b, ok := r.Value.([]byte); ok {
				v = "hex " + hex.EncodeToString(b)
				if printable(b) {
					v += " (" + string(b) + ")"
				}
			}
			k.Sayf("    %s = %s", r.OID[len(oid):], v)
		}
	}
	show("rlCascadeAdminTable", vendor+".53.24")
	show("rlCascadeTable", vendor+".53.23")
	show("rlPhdUnitStackPortTable", vendor+".53.25")
	show("CISCOSB-stack", vendor+".107")

	if !a.Flag("auto-id") {
		return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
	}
	roles := stackRoles(k)
	other := 0
	for u, r := range roles {
		if r == 3 {
			other = u
		}
	}
	if !k.Check("one unit is standby", other > 0, rolesText(roles)) {
		return k.Finish("NOT STARTED", false, "-")
	}
	oid := unitNextCol + strconv.Itoa(other)
	was, _ := k.Num(oid)
	err := k.Set(snmpx.SetVB{OID: oid, Type: 2, Value: int64(0)})
	now, _ := k.Num(oid)
	k.Check(fmt.Sprintf("unit %d's number after restart set to 0 (auto)", other), err == nil, errText(err)+" reads "+fmt.Sprint(now))
	show("CISCOSB-stack with auto", vendor+".107")
	err = k.Set(snmpx.SetVB{OID: oid, Type: 2, Value: was})
	back, _ := k.Num(oid)
	if k.Check("put the number back", err == nil && back == was, errText(err)+" reads "+fmt.Sprint(back)) {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", false, "")
}

func printable(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}
