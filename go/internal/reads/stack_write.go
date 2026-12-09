package reads

import (
	"bytes"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The stack's own actions (CISCOSB-physdescription and CISCOSB-stack):
// light a unit's LEDs to find it, restart one unit, make a unit the
// active one, give a unit another number from its next restart, and
// choose the ports each unit stacks on from its next restart. docs/SWITCH-NOTES.md, "Stacks", says what
// .253 did with each.
const (
	phd              = "1.3.6.1.4.1.9.6.1.101.53"
	stackUnitCol     = phd + ".4.1.1"                    // rlPhdStackUnit
	moduleRoleCol    = phd + ".2.1.8"                    // rlPhdModuleRole
	moduleStartCol   = phd + ".2.1.4"                    // rlPhdModuleStartingPort
	ledUnit          = phd + ".21.0"                     // rlPhdPhyLedStackUnit
	ledTimeout       = phd + ".22.0"                     // rlPhdPhyLedTimeout
	ledRemaining     = phd + ".27.0"                     // rlPhdPhyLedTimeRemaining
	ledPattern       = phd + ".28.0"                     // rlPhdPhyLedPattern
	reloadUnit       = phd + ".13.0"                     // rlPhdStackReloadUnit
	forceController  = phd + ".10.0"                     // rlPhdForceControllerUnit
	orderTop         = phd + ".16.0"                     // rlPhdStackOrderTopUnit
	orderBottom      = phd + ".17.0"                     // rlPhdStackOrderBottomUnit
	unitIDAfterReset = "1.3.6.1.4.1.9.6.1.101.107.1.1.2" // rlStackActiveUnitIdAfterReset
	ifNameCol        = "1.3.6.1.2.1.31.1.1.1.1"
	cascadeAdminList = phd + ".24.1.2" // rlCascadeAdminIndexList.<unit>
	stackPortNameCol = phd + ".25.1.1" // rlPhdUnitStackPortName.<unit>.<ifIndex>
)

// stackUnits is the units the switch lists in rlPhdStackTable.
func (r *R) stackUnits() ([]int, error) {
	vbs, err := r.WalkSubtree(stackUnitCol, 16)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, vb := range vbs {
		out = append(out, int(Number(vb.Value)))
	}
	return out, nil
}

// unitArg is the unit asked for, refused when the switch has no such unit.
func (r *R) unitArg(v any, what string) (int, []int, error) {
	n, ok := intArg(v)
	if !ok || n < 1 || n > 8 {
		return 0, nil, errors.New(what + " must be a unit number, 1 to 8.")
	}
	units, err := r.stackUnits()
	if err != nil {
		return 0, nil, err
	}
	for _, u := range units {
		if u == n {
			return n, units, nil
		}
	}
	return 0, nil, errors.New("There is no unit " + strconv.Itoa(n) + " in this stack.")
}

func intArg(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		if x == float64(int(x)) {
			return int(x), true
		}
	case int:
		return x, true
	case string:
		if n, err := strconv.Atoi(x); err == nil {
			return n, true
		}
	}
	return 0, false
}

// activeUnit is the unit rlPhdModuleTable calls controller (2), 0 when none
// does. The unit is the one whose first port the module starts at
// (rlPhdModuleStartingPort), named unit/slot/port.
func (r *R) activeUnit() int {
	roles, err := r.WalkSubtree(moduleRoleCol, 16)
	if err != nil {
		return 0
	}
	starts, _ := r.WalkSubtree(moduleStartCol, 16)
	for _, ro := range roles {
		if Number(ro.Value) != 2 {
			continue
		}
		idx := ro.OID[len(moduleRoleCol)+1:]
		for _, st := range starts {
			if st.OID[len(moduleStartCol)+1:] != idx {
				continue
			}
			if vb := r.GetOne(ifNameCol + "." + strconv.Itoa(int(Number(st.Value)))); vb != nil {
				if m := unitOfName.FindStringSubmatch(String(vb.Value)); m != nil {
					n, _ := strconv.Atoi(m[1])
					return n
				}
			}
		}
	}
	return 0
}

// LocateUnit lights a unit's LEDs for seconds (2 to 60), in one PDU: the
// unit, the blink pattern (LedLocatorPattern 1) and the time. The switch
// counts the time down in rlPhdPhyLedTimeRemaining, read back.
func (r *R) LocateUnit(unit, seconds any) (M, error) {
	u, _, err := r.unitArg(unit, "unit")
	if err != nil {
		return nil, err
	}
	sec := 30
	if seconds != nil {
		n, ok := intArg(seconds)
		if !ok || n < 2 || n > 60 {
			return nil, errors.New("seconds must be 2 to 60.")
		}
		sec = n
	}
	if err := r.SetVarbinds(I(ledUnit, u), I(ledPattern, 1), I(ledTimeout, sec)); err != nil {
		return nil, err
	}
	out := M{"unit": u, "seconds": sec}
	if left := r.Int(ledRemaining); left != nil {
		out["remaining"] = int(*left)
	}
	return out, nil
}

// ReloadUnit restarts one unit of a stack. A single switch is restarted
// from Reboot instead, and so is the whole stack.
func (r *R) ReloadUnit(unit any) (M, error) {
	u, units, err := r.unitArg(unit, "unit")
	if err != nil {
		return nil, err
	}
	if len(units) < 2 {
		return nil, errors.New("This switch is not a stack: restart it from Reboot.")
	}
	active := r.activeUnit()
	if err := r.SetVarbinds(I(reloadUnit, u)); err != nil {
		return nil, err
	}
	return M{"unit": u, "wasActive": u == active}, nil
}

// MakeActive makes a unit the stack's active unit.
func (r *R) MakeActive(unit any) (M, error) {
	u, units, err := r.unitArg(unit, "unit")
	if err != nil {
		return nil, err
	}
	if len(units) < 2 {
		return nil, errors.New("This switch is not a stack.")
	}
	if r.activeUnit() == u {
		return nil, errors.New("Unit " + strconv.Itoa(u) + " is already the active unit.")
	}
	if err := r.SetVarbinds(I(forceController, u)); err != nil {
		return nil, err
	}
	return M{"unit": u}, nil
}

// RenumberUnit gives a unit another number from its next restart
// (rlStackActiveUnitIdAfterReset, indexed by the unit's number now), and
// reads it back. The numbers must stay all different, or all automatic
// (0, the MIB's "auto"; .253 took and read back 0 on 8 Dec 2026): two units
// on one number do not form a stack. So to "auto" sets every unit to auto,
// and to "manual" gives every unit its number now, each in one PDU.
func (r *R) RenumberUnit(unit, to any) (M, error) {
	if w, ok := to.(string); ok && (w == "auto" || w == "manual") {
		units, err := r.stackUnits()
		if err != nil {
			return nil, err
		}
		numberOf := func(u int) int {
			if w == "auto" {
				return 0
			}
			return u
		}
		var vbs []snmpx.SetVB
		for _, u := range units {
			vbs = append(vbs, I(unitIDAfterReset+"."+strconv.Itoa(u), numberOf(u)))
		}
		if err := r.SetVarbinds(vbs...); err != nil {
			return nil, err
		}
		for _, u := range units {
			if !IntIs(r.Int(unitIDAfterReset+"."+strconv.Itoa(u)), float64(numberOf(u))) {
				return nil, errors.New("The switch took the change but unit " + strconv.Itoa(u) + " reads back another number.")
			}
		}
		return M{"to": w, "units": len(units)}, nil
	}
	u, units, err := r.unitArg(unit, "unit")
	if err != nil {
		return nil, err
	}
	n, ok := intArg(to)
	if !ok || n < 1 || n > 8 {
		return nil, errors.New("to must be a unit number, 1 to 8, auto or manual.")
	}
	for _, other := range units {
		if other == u {
			continue
		}
		next := other
		if p := r.Int(unitIDAfterReset + "." + strconv.Itoa(other)); p != nil {
			next = int(*p)
		}
		if next == 0 {
			return nil, errors.New("Unit " + strconv.Itoa(other) + " is numbered automatically: set every unit by hand first (manual), so no two units end up on one number.")
		}
		if next == n {
			return nil, errors.New("Unit " + strconv.Itoa(other) + " already has number " + strconv.Itoa(n) + " after its next restart.")
		}
	}
	oid := unitIDAfterReset + "." + strconv.Itoa(u)
	if err := r.SetVarbinds(I(oid, n)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(oid), float64(n)) {
		return nil, errors.New("The switch took the change but reads back another number.")
	}
	return M{"unit": u, "to": n}, nil
}

// SetStackOrder sets which unit is drawn at the top of the stack and which
// at the bottom (rlPhdStackOrderTopUnit and BottomUnit). 0 means not set:
// the units are drawn by number. Only the order in which the stack is shown
// changes; no unit restarts or changes number. Both go in one PDU and are
// read back. Proven on .253, firmware 4.1.9.92 (SWITCH-NOTES).
func (r *R) SetStackOrder(top, bottom any) (M, error) {
	units, err := r.stackUnits()
	if err != nil {
		return nil, err
	}
	if len(units) < 2 {
		return nil, errors.New("This switch is not a stack.")
	}
	in := map[int]bool{}
	for _, u := range units {
		in[u] = true
	}
	pick := func(v any, what string) (int, error) {
		n, ok := intArg(v)
		if !ok || (n != 0 && !in[n]) {
			return 0, errors.New(what + " must be 0 (not set) or a unit of this stack.")
		}
		return n, nil
	}
	t, err := pick(top, "top")
	if err != nil {
		return nil, err
	}
	b, err := pick(bottom, "bottom")
	if err != nil {
		return nil, err
	}
	if t != 0 && t == b {
		return nil, errors.New("top and bottom must be different units.")
	}
	if err := r.SetVarbinds(I(orderTop, t), I(orderBottom, b)); err != nil {
		return nil, err
	}
	if !IntIs(r.Int(orderTop), float64(t)) || !IntIs(r.Int(orderBottom), float64(b)) {
		return nil, errors.New("The switch took the change but reads back another order.")
	}
	return M{"top": t, "bottom": b}, nil
}

// unitStarts is each unit's first ifIndex (rlPhdModuleStartingPort), the
// unit taken from that port's name.
func (r *R) unitStarts() map[int]int {
	out := map[int]int{}
	starts, err := r.WalkSubtree(moduleStartCol, 16)
	if err != nil {
		return out
	}
	for _, st := range starts {
		sp := int(Number(st.Value))
		if vb := r.GetOne(ifNameCol + "." + strconv.Itoa(sp)); vb != nil {
			if m := unitOfName.FindStringSubmatch(String(vb.Value)); m != nil {
				u, _ := strconv.Atoi(m[1])
				out[u] = sp
			}
		}
	}
	return out
}

// SetStackPorts chooses the ports a unit stacks on from its next restart
// (rlCascadeAdminIndexList), unit 0 meaning every unit, ports by the names
// the switch gives them (te1 to te4, rlPhdUnitStackPortName). The list is a
// bit map of the unit's own port numbers, the lowest bit of each byte
// first: port p is bit p-1 (.253, 8 Dec 2026: te1 and te3, ports 49 and 51,
// read 05 in byte 6). Every unit's row goes in one PDU and is read back.
func (r *R) SetStackPorts(unit, ports any) (M, error) {
	all, err := r.stackUnits()
	if err != nil {
		return nil, err
	}
	var targets []int
	if n, ok := intArg(unit); ok && n == 0 {
		targets = all
	} else {
		u, _, err := r.unitArg(unit, "unit")
		if err != nil {
			return nil, err
		}
		targets = []int{u}
	}
	list, _ := ports.([]any)
	var names []string
	for _, p := range list {
		if s, ok := p.(string); ok && s != "" {
			names = append(names, strings.ToLower(s))
		}
	}
	if len(names) == 0 {
		return nil, errors.New("ports must name at least one stacking port, such as te1.")
	}
	capable, err := r.WalkSubtree(stackPortNameCol, 64)
	if err != nil {
		return nil, err
	}
	starts := r.unitStarts()
	var vbs []snmpx.SetVB
	want := map[int][]byte{}
	for _, u := range targets {
		byName := map[string]int{}
		prefix := stackPortNameCol + "." + strconv.Itoa(u) + "."
		for _, c := range capable {
			if strings.HasPrefix(c.OID, prefix) {
				ifx, _ := strconv.Atoi(c.OID[len(prefix):])
				byName[strings.ToLower(String(c.Value))] = ifx
			}
		}
		if starts[u] == 0 {
			return nil, errors.New("Could not work out unit " + strconv.Itoa(u) + "'s first port.")
		}
		bm := make([]byte, 16)
		for _, n := range names {
			ifx, ok := byName[n]
			if !ok {
				return nil, errors.New("Unit " + strconv.Itoa(u) + " cannot stack on " + n + ": it can stack on " + strings.Join(sortedKeys(byName), ", ") + ".")
			}
			b := ifx - starts[u]
			if b < 0 || b >= 128 {
				return nil, errors.New("Could not place " + n + " in unit " + strconv.Itoa(u) + "'s port list.")
			}
			bm[b/8] |= 1 << (b % 8)
		}
		want[u] = bm
		vbs = append(vbs, OCT(cascadeAdminList+"."+strconv.Itoa(u), bm))
	}
	if err := r.SetVarbinds(vbs...); err != nil {
		return nil, err
	}
	for u, bm := range want {
		var got []byte
		if vb := r.GetOne(cascadeAdminList + "." + strconv.Itoa(u)); vb != nil {
			got, _ = Bytes(vb.Value)
		}
		if !bytes.Equal(got, bm) {
			return nil, errors.New("The switch took the change but unit " + strconv.Itoa(u) + "'s stack ports read back otherwise.")
		}
	}
	return M{"units": targets, "ports": names}, nil
}

func sortedKeys(m map[string]int) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// unitOfName takes the unit number out of an interface name such as "gi2/0/5".
var unitOfName = regexp.MustCompile(`(?i)^[a-z]+(\d+)/\d+/\d+$`)
