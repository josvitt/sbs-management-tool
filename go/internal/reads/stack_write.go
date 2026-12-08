package reads

import (
	"errors"
	"regexp"
	"strconv"
)

// The stack's own actions (CISCOSB-physdescription and CISCOSB-stack):
// light a unit's LEDs to find it, clear the stacking ports' counters,
// restart one unit, make a unit the active one, and give a unit another
// number from its next restart. docs/SWITCH-NOTES.md, "Stacks", says what
// .253 did with each.
const (
	phd                = "1.3.6.1.4.1.9.6.1.101.53"
	stackUnitCol       = phd + ".4.1.1"                    // rlPhdStackUnit
	moduleRoleCol      = phd + ".2.1.8"                    // rlPhdModuleRole
	moduleStartCol     = phd + ".2.1.4"                    // rlPhdModuleStartingPort
	ledUnit            = phd + ".21.0"                     // rlPhdPhyLedStackUnit
	ledTimeout         = phd + ".22.0"                     // rlPhdPhyLedTimeout
	ledRemaining       = phd + ".27.0"                     // rlPhdPhyLedTimeRemaining
	ledPattern         = phd + ".28.0"                     // rlPhdPhyLedPattern
	reloadUnit         = phd + ".13.0"                     // rlPhdStackReloadUnit
	forceController    = phd + ".10.0"                     // rlPhdForceControllerUnit
	unitIDAfterReset   = "1.3.6.1.4.1.9.6.1.101.107.1.1.2" // rlStackActiveUnitIdAfterReset
	clearStackCounters = "1.3.6.1.4.1.9.6.1.101.54.16.0"   // rlIfClearStackPortsCounters
	ifNameCol          = "1.3.6.1.2.1.31.1.1.1.1"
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

// ClearStackCounters sets every stacking port's counters back to zero.
func (r *R) ClearStackCounters() (M, error) {
	if err := r.SetVarbinds(I(clearStackCounters, 1)); err != nil {
		return nil, err
	}
	return M{"cleared": "stack ports"}, nil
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
// reads it back. Two units may not be given the same number.
func (r *R) RenumberUnit(unit, to any) (M, error) {
	u, units, err := r.unitArg(unit, "unit")
	if err != nil {
		return nil, err
	}
	n, ok := intArg(to)
	if !ok || n < 1 || n > 8 {
		return nil, errors.New("to must be a unit number, 1 to 8.")
	}
	for _, other := range units {
		if other == u {
			continue
		}
		next := other
		if p := r.Int(unitIDAfterReset + "." + strconv.Itoa(other)); p != nil && *p > 0 {
			next = int(*p)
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

// unitOfName takes the unit number out of an interface name such as "gi2/0/5".
var unitOfName = regexp.MustCompile(`(?i)^[a-z]+(\d+)/\d+/\d+$`)
