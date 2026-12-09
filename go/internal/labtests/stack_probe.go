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
//
// --order tries the stack (display) order: rlPhdStackOrderTopUnit and
// BottomUnit (.53.16, .53.17), rlPhdStackOrderPermutation (.53.18), the
// rlPhdStackOrderTable (.53.6) and rlPhdStackReorder (.53.7). It sets top 2
// and bottom 1, reads everything back, and puts the values back. A display
// order only: no unit restarts or changes number, and nothing is saved.
func init() {
	register(Test{Name: "stack-probe", Usage: "[--auto-id] [--order]", Run: runStackProbe,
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

	if a.Flag("order") {
		return stackOrderProbe(k, show)
	}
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

func stackOrderProbe(k *labkit.Kit, show func(title, oid string)) int {
	top, bottom, perm, reorder := vendor+".53.16.0", vendor+".53.17.0", vendor+".53.18.0", vendor+".53.7.0"
	read := func(when string) (int64, int64, string) {
		t, tok := k.Num(top)
		b, bok := k.Num(bottom)
		p := k.Hex(perm)
		r, rok := k.Num(reorder)
		k.Sayf("  %s: top %d (%v), bottom %d (%v), permutation %s, reorder %d (%v)", when, t, tok, b, bok, p, r, rok)
		show("rlPhdStackOrderTable "+when, vendor+".53.6")
		return t, b, p
	}
	t0, b0, p0 := read("before")
	set := func(label string, vbs ...snmpx.SetVB) {
		err := k.Set(vbs...)
		k.Sayf("  set %s: %s", label, map[bool]string{true: "accepted", false: "refused: " + errText(err)}[err == nil])
	}
	num := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: v} }

	// 1. Top and bottom together, then each alone.
	set("top 2 and bottom 1 in one PDU", num(top, 2), num(bottom, 1))
	read("after top 2 / bottom 1")
	set("top 2 alone", num(top, 2))
	set("bottom 1 alone", num(bottom, 1))
	read("after top and bottom alone")
	// 2. The reorder trigger, in case the order waits for it.
	set("rlPhdStackReorder = 1", num(reorder, 1))
	read("after reorder")
	// 3. The permutation itself, written the other way round.
	if b, err := hex.DecodeString(p0); err == nil && len(b) >= 2 {
		rev := append([]byte{}, b...)
		rev[0], rev[1] = b[1], b[0]
		set("permutation "+hex.EncodeToString(rev), snmpx.SetVB{OID: perm, Type: 4, Value: rev})
		read("after permutation")
	}

	// Put it back.
	k.Say("Putting it back.")
	if b, err := hex.DecodeString(p0); err == nil && len(b) > 0 && k.Hex(perm) != p0 {
		set("permutation back to "+p0, snmpx.SetVB{OID: perm, Type: 4, Value: b})
	}
	set(fmt.Sprintf("top %d and bottom %d", t0, b0), num(top, t0), num(bottom, b0))
	t1, b1, p1 := read("after putting back")
	if k.Check("back as before", t1 == t0 && b1 == b0 && p1 == p0, fmt.Sprintf("top %d bottom %d permutation %s", t1, b1, p1)) {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", false, "")
}
