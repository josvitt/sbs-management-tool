package reads

import (
	"sort"
	"strconv"
)

// The IPv6 First Hop Security writes (reads/fhs.go). docs/SWITCH-NOTES.md,
// "IPv6 first hop security", says what the switch took on which firmware.

// SetFhsVlan turns one feature on or off for one VLAN: the VLAN's bit in
// the feature's list (rl*EnableVlan row 1), read, changed and written back
// whole, then read back. A failed form puts the list back as it was.
func (r *R) SetFhsVlan(feature any, vlan any, on bool) (M, error) {
	f, ok := FhsFeatureOf(feature)
	if !ok {
		return nil, Fail("Name a first hop security feature.")
	}
	v, err := CheckVlan(vlan)
	if err != nil {
		return nil, err
	}
	part, off := (v-1)/1024, (v-1)%1024
	byt, mask := off/8, byte(0x80>>(off%8))
	oid := fhsEnableOID(f.N, part)
	cur := r.GetBytes(oid)
	if cur == nil {
		return nil, Fail("The switch did not report the VLANs " + f.Words + " is on for.")
	}
	bitIs := func(want bool) bool {
		b := r.GetBytes(oid)
		has := b != nil && len(b) > byt && b[byt]&mask != 0
		return b != nil && has == want
	}
	if (len(cur) > byt && cur[byt]&mask != 0) == on {
		return M{"feature": f.Key, "vlan": v, "on": on, "via": "already so"}, nil
	}
	next := make([]byte, 128)
	copy(next, cur)
	if on {
		next[byt] |= mask
	} else {
		next[byt] &^= mask
	}
	t, err := r.TryForms([]Form{{"the VLAN list with its bit " + map[bool]string{true: "set", false: "cleared"}[on], [][]SetVBAlias{{OCT(oid, next)}}}},
		func() (bool, error) { return bitIs(on), nil }, r.UndoPDU(OCT(oid, cur)), false)
	if err != nil {
		return nil, err
	}
	return M{"feature": f.Key, "vlan": v, "on": on, "via": t.Via}, nil
}

// fhsSetting is one switch-wide setting: its scalar, how a value from the
// page becomes the number written, and the number the switch reads back.
type fhsSetting struct {
	scalar string
	words  string
	encode func(v any) (int, error)
}

// fhsBool is a TruthValue (or an enabled(1)/disabled(2)) from true/false.
func fhsBool(v any) (int, error) {
	b, ok := v.(bool)
	if !ok {
		return 0, Fail("must be on or off")
	}
	if b {
		return 1, nil
	}
	return 2, nil
}

// fhsRange is a whole number lo..hi; none (nil or "none") is noneAs.
func fhsRange(lo, hi int, noneAs *int) func(v any) (int, error) {
	return func(v any) (int, error) {
		if v == nil || v == "none" || v == "off" {
			if noneAs != nil {
				return *noneAs, nil
			}
			return 0, Fail("must be a number")
		}
		n := Number(v)
		if !isWhole(n) || n < float64(lo) || n > float64(hi) {
			return 0, Fail("must be a whole number from " + strconv.Itoa(lo) + " to " + strconv.Itoa(hi))
		}
		return int(n), nil
	}
}

// fhsWord is one of a set of words.
func fhsWord(words map[int]string) func(v any) (int, error) {
	return func(v any) (int, error) {
		s, _ := v.(string)
		for n, w := range words {
			if w == s {
				return n, nil
			}
		}
		var all []string
		for _, w := range words {
			all = append(all, w)
		}
		sort.Strings(all)
		return 0, Fail("must be one of " + joinStr(all, ", "))
	}
}

func joinStr(a []string, sep string) string {
	out := ""
	for i, s := range a {
		if i > 0 {
			out += sep
		}
		out += s
	}
	return out
}

var (
	minus2 = -2
	zero   = 0
)

// fhsSettings are the switch-wide settings by the names the page sends
// them as ("section.key"). Ranges are the MIB's.
var fhsSettings = map[string]fhsSetting{
	"logDrop":                    {"logDrop", "Logging of dropped packets", fhsBool},
	"ndInspection.validateMac":   {"ndValidateMac", "Checking the source MAC", fhsBool},
	"ndInspection.dropUnsecured": {"ndDropUnsecured", "Dropping unsecured messages", fhsBool},
	"ndInspection.secLevelMin":   {"ndSecLevelMin", "The minimum security level", fhsRange(0, 7, &minus2)},
	"raGuard.hopLimitMin":        {"raHopMin", "The minimum hop limit", fhsRange(0, 255, &zero)},
	"raGuard.hopLimitMax":        {"raHopMax", "The maximum hop limit", fhsRange(0, 255, &zero)},
	"raGuard.managedFlag":        {"raManaged", "The managed address flag check", fhsWord(fhsFlagWords)},
	"raGuard.otherFlag":          {"raOther", "The other configuration flag check", fhsWord(fhsFlagWords)},
	"raGuard.prefMin":            {"raPrefMin", "The minimum router preference", fhsWord(fhsPrefWords)},
	"raGuard.prefMax":            {"raPrefMax", "The maximum router preference", fhsWord(fhsPrefWords)},
	"binding.lifetime":           {"nbLifetime", "The binding lifetime", fhsRange(60, 3600, nil)},
	"binding.logBinding":         {"nbLog", "Logging of binding table events", fhsBool},
	"binding.maxPerVlan":         {"nbMaxVlan", "The most entries per VLAN", fhsRange(0, 65535, &minus2)},
	"binding.maxPerPort":         {"nbMaxPort", "The most entries per port", fhsRange(0, 65535, &minus2)},
	"binding.maxPerMac":          {"nbMaxMac", "The most entries per MAC address", fhsRange(0, 65535, &minus2)},
	"binding.prefixValidation":   {"nbPrefixCheck", "Prefix validation", fhsBool},
	"binding.addressConfig":      {"nbAddrConfig", "The allowed address methods", fhsWord(fhsAddrConfigWords)},
	"dhcpGuard.prefMin":          {"dhcpPrefMin", "The minimum server preference", fhsRange(0, 255, &minus2)},
	"dhcpGuard.prefMax":          {"dhcpPrefMax", "The maximum server preference", fhsRange(0, 255, &minus2)},
}

// fhsPairs are the min/max pairs the page sends together: the switch
// checks one against the other, so the order they are written in matters.
var fhsPairs = [][2]string{
	{"raGuard.hopLimitMin", "raGuard.hopLimitMax"},
	{"raGuard.prefMin", "raGuard.prefMax"},
	{"dhcpGuard.prefMin", "dhcpGuard.prefMax"},
}

// SetFhsSettings writes the switch-wide settings named in set, each in its
// own PDU and read back; a min/max pair is checked first and written in
// the order that keeps min at or under max at every step. A refused step
// puts back the ones already written.
func (r *R) SetFhsSettings(set map[string]any) (M, error) {
	if len(set) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	type step struct {
		name, oid, words string
		value            int
	}
	var steps []step
	for name, v := range set {
		def, ok := fhsSettings[name]
		if !ok {
			return nil, Fail("There is no first hop security setting called " + name + ".")
		}
		n, err := def.encode(v)
		if err != nil {
			return nil, Fail(def.words + " " + err.Error() + ".")
		}
		steps = append(steps, step{name, FhsScalarOID(def.scalar), def.words, n})
	}
	sort.Slice(steps, func(i, j int) bool { return steps[i].name < steps[j].name })
	// A pair: both limits, when checked (> 0 for hop limits and preference
	// words, >= 0 for the DHCPv6 preference), must have min <= max.
	for _, p := range fhsPairs {
		var lo, hi *step
		for i := range steps {
			if steps[i].name == p[0] {
				lo = &steps[i]
			}
			if steps[i].name == p[1] {
				hi = &steps[i]
			}
		}
		if lo == nil && hi == nil {
			continue
		}
		cur := func(name string) int {
			v := r.Int(FhsScalarOID(fhsSettings[name].scalar))
			if v == nil {
				return 0
			}
			return int(*v)
		}
		l, h := 0, 0
		if lo != nil {
			l = lo.value
		} else {
			l = cur(p[0])
		}
		if hi != nil {
			h = hi.value
		} else {
			h = cur(p[1])
		}
		checked := func(n int) bool {
			if p[0] == "dhcpGuard.prefMin" {
				return n >= 0
			}
			return n > 0
		}
		if checked(l) && checked(h) && l > h {
			return nil, Fail(fhsSettings[p[0]].words + " is more than " + lowerFirst(fhsSettings[p[1]].words) + ".")
		}
		// Raising both: max first; lowering both: min first.
		if lo != nil && hi != nil {
			li, hiIdx := -1, -1
			for i := range steps {
				if steps[i].name == p[0] {
					li = i
				}
				if steps[i].name == p[1] {
					hiIdx = i
				}
			}
			curMax := cur(p[1])
			wantMaxFirst := checked(curMax) && l > curMax
			if wantMaxFirst && li < hiIdx || !wantMaxFirst && li > hiIdx {
				steps[li], steps[hiIdx] = steps[hiIdx], steps[li]
			}
		}
	}
	type done struct {
		oid  string
		prev int
	}
	var written []done
	undo := func() {
		for i := len(written) - 1; i >= 0; i-- {
			_ = r.SetVarbinds(I(written[i].oid, written[i].prev))
		}
	}
	for _, st := range steps {
		prev := r.Int(st.oid)
		if prev == nil {
			undo()
			return nil, Fail("The switch did not report " + lowerFirst(st.words) + ".")
		}
		if int(*prev) == st.value {
			continue
		}
		if err := r.SetVarbinds(I(st.oid, st.value)); err != nil {
			undo()
			return nil, Fail("The switch refused " + lowerFirst(st.words) + ": " + err.Error())
		}
		if !IntIs(r.Int(st.oid), float64(st.value)) {
			_ = r.SetVarbinds(I(st.oid, int(*prev)))
			undo()
			return nil, Fail(st.words + " does not read back as set.")
		}
		written = append(written, done{st.oid, int(*prev)})
	}
	names := L{}
	for _, st := range steps {
		names = append(names, st.name)
	}
	return M{"set": names}, nil
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	b := []byte(s)
	if b[0] >= 'A' && b[0] <= 'Z' {
		b[0] += 'a' - 'A'
	}
	return string(b)
}

// ClearFhsCounters clears the per-port counters (rlFirstHopSecClearCounters,
// 0 is every port) and the error counters (rlFirstHopSecClearErrorCounters,
// true).
func (r *R) ClearFhsCounters() (M, error) {
	if err := r.SetVarbinds(I(fhsOID(1, "10.0"), 0)); err != nil {
		return nil, Fail("The switch refused to clear the counters: " + err.Error())
	}
	if err := r.SetVarbinds(I(fhsOID(1, "12.0"), 1)); err != nil {
		return nil, Fail("The switch cleared the port counters but refused to clear the error counters: " + err.Error())
	}
	return M{"cleared": true}, nil
}
