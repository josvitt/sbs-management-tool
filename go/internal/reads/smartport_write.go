package reads

import (
	"strconv"
	"strings"
	"time"
)

// The Smartport pages' writes (smartport.go): Auto Smartport's global
// settings (Properties), a Smartport type's macro parameters (Smartport
// Type Settings), a port's or LAG's Smartport application and persistence,
// and reapplying the macros (Interface Settings). Every write is read back.

// spDetectTypes are the types the Properties page turns detection on and
// off for, in the page's order.
var spDetectTypes = []int{7, 9, 10, 11, 12, 13}

// SetSmartportProperties sets Auto Smartport (admin: enabled, disabled or
// controlled, the page's "Enable by Auto Voice VLAN"), the device detection
// methods (learning: { cdp, lldp }) and which device types Auto Smartport
// detects (detect: { host: true, ... }). Only the fields given change.
func (r *R) SetSmartportProperties(b map[string]any) (M, error) {
	out := M{"refused": L{}}
	changed := false
	if v, ok := b["admin"]; ok && v != nil {
		n := 0
		for k, w := range spAdminWords {
			if w == String(v) {
				n = k
			}
		}
		if n == 0 {
			return nil, Fail("admin must be enabled, disabled or controlled.")
		}
		t, err := r.TryForms([]Form{{"Auto Smartport", [][]SetVBAlias{{I(spAdmin, n)}}}}, func() (bool, error) {
			return IntIs(r.Int(spAdmin), float64(n)), nil
		}, nil, false)
		if err != nil {
			return nil, Fail("Auto Smartport: " + err.Error())
		}
		out["admin"], out["via"] = spAdminWords[n], t.Via
		changed = true
	}
	if v, ok := b["learning"].(map[string]any); ok {
		vb := r.GetOne(spLearning)
		if vb == nil || vb.IsErr() {
			return nil, Fail("The switch did not answer its detection methods.")
		}
		cur := BytesOf(vb.Value)
		bits := byte(0)
		if len(cur) > 0 {
			bits = cur[0]
		}
		for name, bit := range map[string]byte{"cdp": 0x80, "lldp": 0x40} {
			if x, ok := v[name]; ok && x != nil {
				if Truthy(x) {
					bits |= bit
				} else {
					bits &^= bit
				}
			}
		}
		_, err := r.TryForms([]Form{{"the detection method bits", [][]SetVBAlias{{OCT(spLearning, []byte{bits})}}}}, func() (bool, error) {
			now := BytesOf(r.GetBytes(spLearning))
			return len(now) > 0 && now[0]&0xc0 == bits&0xc0, nil
		}, nil, false)
		if err != nil {
			return nil, Fail("Auto Smartport device detection method: " + err.Error())
		}
		out["learning"] = M{"cdp": bits&0x80 != 0, "lldp": bits&0x40 != 0}
		changed = true
	}
	if v, ok := b["detect"].(map[string]any); ok {
		got := M{}
		for _, n := range spDetectTypes {
			x, ok := v[spTypeNames[n]]
			if !ok || x == nil {
				continue
			}
			want := 2
			if Truthy(x) {
				want = 1
			}
			oid := spTypes + ".2." + strconv.Itoa(n)
			_, err := r.TryForms([]Form{{"the type's status", [][]SetVBAlias{{I(oid, want)}}}}, func() (bool, error) {
				return IntIs(r.Int(oid), float64(want)), nil
			}, nil, false)
			if err != nil {
				return nil, Fail("Auto Smartport device detection (" + spTypeNames[n] + "): " + err.Error())
			}
			got[spTypeNames[n]] = want == 1
		}
		out["detect"] = got
		changed = len(got) > 0 || changed
	}
	if !changed {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

// SetSmartportType sets the values of a Smartport type's built-in macro
// parameters (params: { "$native_vlan": "10", ... }), or with restore puts
// them back to the switch's defaults (the page's Restore Defaults).
func (r *R) SetSmartportType(b map[string]any) (M, error) {
	n := spTypeNumber(b["type"])
	if n < 3 {
		return nil, Fail("type must be a Smartport type from printer to ap.")
	}
	out := M{"type": spTypeNames[n]}
	if Truthy(b["restore"]) {
		if err := r.SetVarbinds(I(spTypes+".5."+strconv.Itoa(n), 1)); err != nil {
			return nil, err
		}
		out["restored"] = true
		return out, nil
	}
	ps, _ := b["params"].(map[string]any)
	if len(ps) == 0 {
		return nil, Fail("Name a parameter to change.")
	}
	set := M{}
	for name, v := range ps {
		if !strings.HasPrefix(name, "$") || len(name) > 32 {
			return nil, Fail("A parameter name must start with $ (" + name + ").")
		}
		val := strings.TrimSpace(String(v))
		if val == "" || len(val) > 32 {
			return nil, Fail("A parameter value must be 1 to 32 characters (" + name + ").")
		}
		idx := strconv.Itoa(n) + ".1." + spNameIndex(name)
		vo, oo := spMacroPar+".4."+idx, spMacroPar+".3."+idx
		if r.GetOne(vo) == nil || r.GetOne(vo).IsErr() || r.GetOne(vo).Value == nil {
			return nil, Fail("The " + spTypeNames[n] + " macro has no parameter " + name + ".")
		}
		before := r.GetBytes(vo)
		t, err := r.TryForms([]Form{
			{"the value alone", [][]SetVBAlias{{OCT(vo, val)}}},
			{"order single with the value", [][]SetVBAlias{{I(oo, 1), OCT(vo, val)}}},
		}, func() (bool, error) { return Text(r.GetBytes(vo)) == val, nil }, func() {
			if Text(r.GetBytes(vo)) != Text(before) {
				_ = r.SetVarbinds(OCT(vo, before))
			}
		}, false)
		if err != nil {
			return nil, Fail(name + ": " + err.Error())
		}
		set[name] = val
		out["via"] = t.Via
	}
	out["params"] = set
	return out, nil
}

// SetSmartportInterface sets a port's or LAG's Smartport application
// (application: auto, disable, or a type from printer to ap, set
// statically) and whether its type is persistent. Only the fields given
// change.
func (r *R) SetSmartportInterface(b map[string]any) (M, error) {
	ifx, err := CheckIfIndex(b["ifIndex"], false)
	if err != nil {
		return nil, err
	}
	k := strconv.Itoa(ifx)
	if r.GetOne(spPorts+".3."+k) == nil || r.GetOne(spPorts+".3."+k).IsErr() {
		return nil, Fail("The switch has no Smartport row for this interface.")
	}
	out := M{"ifIndex": ifx}
	changed := false
	if v, ok := b["application"]; ok && v != nil {
		app := String(v)
		statusOID, typeOID := spPorts+".2."+k, spPorts+".3."+k
		var forms []Form
		var check func() (bool, error)
		switch app {
		case "auto":
			// A port set to a type by hand goes back to the type the
			// switch learnt (rlAutoSmartPortSetLearntPortType): .253 refuses
			// Default for any port whose type is not Unknown, and Unknown
			// outright (15 Dec 2026).
			learnt := spPorts + ".9." + k
			acq := spPorts + ".6." + k
			if IntIs(r.Int(acq), 2) {
				// .253 takes SetLearnt at once but runs the no_<type> macro
				// after it answers: for about a second the port still reads
				// as set by configuration and a write to its status is
				// refused ResourceUnavailable (16 Dec 2026). So wait for it,
				// and turn Auto Smartport on only if it is off.
				forms = []Form{{"the learnt type", [][]SetVBAlias{{I(learnt, 1)}}}}
				check = func() (bool, error) {
					return spWaitFor(func() bool { return !IntIs(r.Int(acq), 2) }), nil
				}
			} else {
				forms = []Form{{"Auto Smartport on", [][]SetVBAlias{{I(statusOID, 1)}}}}
				check = func() (bool, error) { return IntIs(r.Int(statusOID), 1), nil }
			}
		case "disable":
			forms = []Form{{"Auto Smartport off", [][]SetVBAlias{{I(statusOID, 2)}}}}
			check = func() (bool, error) { return IntIs(r.Int(statusOID), 2), nil }
		default:
			n := spTypeNumber(app)
			if n < 3 {
				return nil, Fail("application must be auto, disable or a Smartport type from printer to ap.")
			}
			forms = []Form{{"the type", [][]SetVBAlias{{I(typeOID, n)}}}}
			check = func() (bool, error) { return IntIs(r.Int(typeOID), float64(n)), nil }
		}
		t, err := r.TryForms(forms, check, nil, false)
		if err != nil {
			return nil, Fail("Smartport application: " + err.Error())
		}
		if app == "auto" && t.Via == "the learnt type" && !IntIs(r.Int(statusOID), 1) {
			if _, err := r.TryForms([]Form{{"Auto Smartport on", [][]SetVBAlias{{I(statusOID, 1)}}}}, func() (bool, error) {
				return IntIs(r.Int(statusOID), 1), nil
			}, nil, false); err != nil {
				return nil, Fail("Smartport application: the learnt type was set, but Auto Smartport on was refused (" + err.Error() + ").")
			}
			t.Via += ", then Auto Smartport on"
		}
		out["application"], out["via"] = app, t.Via
		changed = true
	}
	if v, ok := b["persistent"]; ok && v != nil {
		oid := spPorts + ".4." + k
		want := 2
		if Truthy(v) {
			want = 1
		}
		if _, err := r.TryForms([]Form{{"persistence", [][]SetVBAlias{{I(oid, want)}}}}, func() (bool, error) {
			return IntIs(r.Int(oid), float64(want)), nil
		}, nil, false); err != nil {
			return nil, Fail("Persistent status: " + err.Error())
		}
		out["persistent"] = want == 1
		changed = true
	}
	if !changed {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

// ReapplySmartport runs the Smartport macros again on the ports of a type
// (switch, router or ap), or of all three (all): the page's Reapply
// Smartport Macro. The switch takes it as a row it removes once done.
func (r *R) ReapplySmartport(which any) (M, error) {
	n := map[string]int{"all": 1, "switch": 11, "router": 12, "ap": 13}[String(which)]
	if n == 0 {
		return nil, Fail("Reapply must name all, switch, router or ap.")
	}
	if err := r.SetVarbinds(I(spRefresh+".3."+strconv.Itoa(n)+".0", RowCreateAndGo)); err != nil {
		return nil, err
	}
	return M{"reapplied": String(which)}, nil
}

// spWaitFor polls ok for up to 10 s: .253 runs a Smartport macro after it
// answers the SET that starts it.
func spWaitFor(ok func() bool) bool {
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(300 * time.Millisecond) {
		if ok() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}
