package reads

import (
	"regexp"
	"strconv"
	"strings"
)

// The Administration pages' writes (admin.go): Console Settings, System
// Settings and the time ranges. Every one is read back before it counts.

const (
	sysLocationOID = "1.3.6.1.2.1.1.6.0"
	sysContactOID  = "1.3.6.1.2.1.1.4.0"
	sysNameOID     = "1.3.6.1.2.1.1.5.0"
)

// SetConsole sets the console port's speed: auto detection, or a fixed
// baud rate (9600 to 115200). The read-back decides.
func (r *R) SetConsole(auto bool, baud any) (M, error) {
	var vbs []SetVBAlias
	if auto {
		vbs = []SetVBAlias{I(consoleAuto, 1)}
	} else {
		code := 0
		for c, b := range ConsoleBauds {
			if float64(b) == Number(baud) {
				code = c
			}
		}
		if code == 0 {
			return nil, Fail("The baud rate must be 9600, 19200, 38400, 57600 or 115200.")
		}
		vbs = []SetVBAlias{I(consoleAuto, 2), I(consoleBaud, code)}
	}
	back := func() (bool, error) {
		a := r.Int(consoleAuto)
		if auto {
			return IntIs(a, 1), nil
		}
		return IntIs(a, 2) && IntIs(r.Int(consoleBaud), float64(vbs[1].Value.(int64))), nil
	}
	forms := []Form{{"one PDU", [][]SetVBAlias{vbs}}}
	if !auto {
		forms = append(forms, Form{"the speed, then auto detection off", [][]SetVBAlias{{vbs[1]}, {vbs[0]}}})
	}
	t, err := r.TryForms(forms, back, nil, false)
	if err != nil {
		return nil, err
	}
	return t.M(), nil
}

var sysHostNameRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,56}[A-Za-z0-9])?$`)

// SetSystemSettings sets what the System Settings page changes: the
// location and contact (up to 160 characters each), and the host name,
// made by hand (up to 58 letters, digits and hyphens, as the switch's page
// allows) or back to the switch's default. Only the fields given change.
func (r *R) SetSystemSettings(b map[string]any) (M, error) {
	out := M{}
	text := func(key, oid, what string) error {
		v, ok := b[key]
		if !ok || v == nil {
			return nil
		}
		s := String(v)
		if len([]rune(s)) > 160 {
			return Fail(what + " is more than 160 characters.")
		}
		t, err := r.TryForms([]Form{{"one PDU", [][]SetVBAlias{{OCT(oid, s)}}}}, func() (bool, error) {
			vb := r.GetOne(oid)
			return vb != nil && Text(vb.Value) == strings.TrimSpace(s), nil
		}, nil, false)
		if err != nil {
			return Fail(what + ": " + err.Error())
		}
		out[key] = t.M()
		return nil
	}
	if err := text("location", sysLocationOID, "The location"); err != nil {
		return nil, err
	}
	if err := text("contact", sysContactOID, "The contact"); err != nil {
		return nil, err
	}
	if Truthy(b["hostDefault"]) {
		// Destroying the static name row empties the table and sysName but
		// leaves "hostname" in the running config (4.1.9.92, 14 Dec 2026), so
		// the default goes back the way the switch's own page does it: the
		// default name, set as the name.
		def := ""
		if vb := r.GetOne(defaultSysName); vb != nil {
			def = Text(vb.Value)
		}
		if def == "" {
			return nil, Fail("The host name: the switch does not say what its default name is.")
		}
		t, err := r.TryForms([]Form{{"sysName set to the default", [][]SetVBAlias{{OCT(sysNameOID, def)}}}}, func() (bool, error) {
			vb := r.GetOne(sysNameOID)
			return vb != nil && Text(vb.Value) == def, nil
		}, nil, false)
		if err != nil {
			return nil, Fail("The host name: " + err.Error())
		}
		out["hostName"] = t.M()
	} else if v, ok := b["hostName"]; ok && v != nil {
		name := strings.TrimSpace(String(v))
		if !sysHostNameRe.MatchString(name) {
			return nil, Fail("The host name must be 1 to 58 letters, digits and hyphens, and must start and end with a letter or digit.")
		}
		t, err := r.TryForms([]Form{{"sysName", [][]SetVBAlias{{OCT(sysNameOID, name)}}}}, func() (bool, error) {
			vb := r.GetOne(sysNameOID)
			return vb != nil && Text(vb.Value) == name, nil
		}, nil, false)
		if err != nil {
			return nil, Fail("The host name: " + err.Error())
		}
		out["hostName"] = t.M()
	}
	if len(out) == 0 {
		return nil, Fail("Name a setting to change.")
	}
	return out, nil
}

var timeRangeNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)

func checkTimeRangeName(v any) (string, error) {
	n := String(v)
	if v == nil || !timeRangeNameRe.MatchString(n) {
		return "", Fail("The time range name must be 1 to 32 letters, digits, dots, hyphens or underscores.")
	}
	return n, nil
}

// trIndex is a time range's IMPLIED name index.
func trIndex(name string) string { return joinInts(bytesToInts([]byte(name)), ".") }

func (r *R) timeRangeNamed(name string) M {
	for _, x := range r.readTimeRanges() {
		if x.(M)["name"] == name {
			return x.(M)
		}
	}
	return nil
}

// absoluteOf is an absolute start or end from the page: "" (immediate or
// infinite) or "YYYY-MM-DD HH:MM", in the switch's form.
func absoluteOf(v any, what string) (string, string, error) {
	s := ""
	if v != nil {
		s = strings.TrimSpace(String(v))
	}
	if s == "" {
		return "", "", nil
	}
	t, ok := tbiAbsoluteText(s)
	if !ok {
		return "", "", Fail(what + " must be a date from 2000 to 2099 and a time, as 2027-01-31 08:00.")
	}
	return t, tbiAbsolute(t), nil
}

// SetTimeRange makes a time range, or changes the absolute start and end
// of one (change true). Its recurring ranges are kept.
func (r *R) SetTimeRange(b map[string]any, change bool) (M, error) {
	name, err := checkTimeRangeName(b["name"])
	if err != nil {
		return nil, err
	}
	start, startShown, err := absoluteOf(b["start"], "The start")
	if err != nil {
		return nil, err
	}
	end, endShown, err := absoluteOf(b["end"], "The end")
	if err != nil {
		return nil, err
	}
	if start != "" && end != "" && startShown >= endShown {
		return nil, Fail("The end must come after the start.")
	}
	ix := trIndex(name)
	col := func(c int) string { return timeRangeTable + "." + strconv.Itoa(c) + "." + ix }
	now := r.timeRangeNamed(name)
	if !change && now != nil {
		return nil, Fail("There is already a time range named " + name + ".")
	}
	if change && now == nil {
		return nil, Fail("There is no time range named " + name + ".")
	}
	back := func() (bool, error) {
		x := r.timeRangeNamed(name)
		return x != nil && x["start"] == startShown && x["end"] == endShown, nil
	}
	cols := []SetVBAlias{OCT(col(2), start), OCT(col(3), end)}
	var forms []Form
	var undo func()
	if change {
		forms = []Form{{"one PDU", [][]SetVBAlias{cols}}, {"the start, then the end", [][]SetVBAlias{{cols[0]}, {cols[1]}}}}
		undo = func() {
			s0, _, _ := absoluteOf(now["start"], "")
			e0, _, _ := absoluteOf(now["end"], "")
			_ = r.SetVarbinds(OCT(col(2), s0), OCT(col(3), e0))
		}
	} else {
		rs := I(col(5), RowCreateAndGo)
		forms = []Form{
			{"createAndGo with the start and end", [][]SetVBAlias{append(append([]SetVBAlias{}, cols...), rs)}},
			{"createAndGo, then the start and end", [][]SetVBAlias{{rs}, cols}},
			{"createAndWait, the start and end, then active", [][]SetVBAlias{{I(col(5), RowCreateAndWait)}, cols, {I(col(5), RowActive)}}},
		}
		undo = r.UndoPDU(I(col(5), RowDestroy))
	}
	t, err := r.TryForms(forms, back, undo, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"] = name
	return out, nil
}

// DeleteTimeRange deletes a time range and its recurring ranges.
func (r *R) DeleteTimeRange(v any) (M, error) {
	name, err := checkTimeRangeName(v)
	if err != nil {
		return nil, err
	}
	if r.timeRangeNamed(name) == nil {
		return M{"name": name, "deleted": true, "via": "not there", "refused": L{}}, nil
	}
	rs := timeRangeTable + ".5." + trIndex(name)
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(rs, RowDestroy)}}}}, func() (bool, error) {
		return r.timeRangeNamed(name) == nil, nil
	}, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["deleted"] = name, true
	return out, nil
}

var hhmmRe = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)

func dayNumber(v any) int {
	for i, d := range WeekDays {
		if String(v) == d {
			return i + 1
		}
	}
	return 0
}

// AddRecurring adds a recurring range to a time range: from a day and time
// to a day and time (startDay, endDay), or the same hours on each of the
// days listed (days).
func (r *R) AddRecurring(b map[string]any) (M, error) {
	name, err := checkTimeRangeName(b["name"])
	if err != nil {
		return nil, err
	}
	if r.timeRangeNamed(name) == nil {
		return nil, Fail("There is no time range named " + name + ".")
	}
	clock := func(v any, what string) (string, error) {
		m := hhmmRe.FindStringSubmatch(String(v))
		if m == nil {
			return "", Fail(what + " must be a time as 08:00.")
		}
		h, _ := strconv.Atoi(m[1])
		return pad2(h) + ":" + m[2], nil
	}
	st, err := clock(b["startTime"], "The starting time")
	if err != nil {
		return nil, err
	}
	et, err := clock(b["endTime"], "The ending time")
	if err != nil {
		return nil, err
	}
	var bitmap []byte
	var start, end string
	if list, ok := b["days"].([]any); ok && len(list) > 0 {
		bitmap = []byte{0}
		for _, d := range list {
			n := dayNumber(d)
			if n == 0 {
				return nil, Fail("A day must be one of mon, tue, wed, thu, fri, sat and sun.")
			}
			bitmap[0] |= 0x80 >> (n - 1)
		}
		if st >= et {
			return nil, Fail("On each day, the ending time must come after the starting time.")
		}
		start, end = "0 "+st, "0 "+et
	} else {
		sd, ed := dayNumber(b["startDay"]), dayNumber(b["endDay"])
		if sd == 0 || ed == 0 {
			return nil, Fail("Name the starting and ending day, or the days.")
		}
		start, end = strconv.Itoa(sd)+" "+st, strconv.Itoa(ed)+" "+et
		if start == end {
			return nil, Fail("The ending time must differ from the starting time.")
		}
	}
	want := func() M {
		for _, x := range r.timeRangeNamed(name)["recurring"].(L) {
			m := x.(M)
			s, e := m["start"].(M), m["end"].(M)
			if s["time"] == st && e["time"] == et && sameDays(m["days"], weekDaysOf(bytesToInts(bitmap))) &&
				(len(bitmap) > 0 || (s["day"] == WeekDays[dayNumber(b["startDay"])-1] && e["day"] == WeekDays[dayNumber(b["endDay"])-1])) {
				return m
			}
		}
		return nil
	}
	if want() != nil {
		return nil, Fail("That recurring range is already there.")
	}
	ixOf := func(bm []byte, s, e string) string {
		return NameIndex(name) + "." + joinInts(append([]int{len(bm)}, bytesToInts(bm)...), ".") + "." + NameIndex(s) + "." + NameIndex(e)
	}
	var forms []Form
	add := func(label string, bm []byte, s, e string) {
		ix := ixOf(bm, s, e)
		rs := periodicTable + ".5." + ix
		forms = append(forms, Form{label, [][]SetVBAlias{{I(rs, RowCreateAndGo)}}},
			Form{label + ", createAndWait then active", [][]SetVBAlias{{I(rs, RowCreateAndWait)}, {I(rs, RowActive)}}})
	}
	if len(bitmap) > 0 {
		add("the days and the times", bitmap, start, end)
		add("the days and the times without a weekday", bitmap, st, et)
	} else {
		add("from a day and time to a day and time", []byte{0}, start, end)
		add("from a day and time to a day and time, no day list", []byte{}, start, end)
	}
	var made string
	t, err := r.TryForms(forms, func() (bool, error) {
		m := want()
		if m != nil {
			made = String(m["key"])
		}
		return m != nil, nil
	}, func() {
		for _, f := range forms {
			for _, step := range f.Steps {
				_ = r.SetVarbinds(I(step[0].OID, RowDestroy))
			}
		}
	}, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["key"] = name, made
	return out, nil
}

// DeleteRecurring deletes one recurring range by its row's index (its key
// on the reader's answer).
func (r *R) DeleteRecurring(b map[string]any) (M, error) {
	name, err := checkTimeRangeName(b["name"])
	if err != nil {
		return nil, err
	}
	key := String(b["key"])
	if !strings.HasPrefix(key, NameIndex(name)+".") {
		return nil, Fail("That recurring range is not on " + name + ".")
	}
	there := func() bool {
		tr := r.timeRangeNamed(name)
		if tr == nil {
			return false
		}
		for _, x := range tr["recurring"].(L) {
			if x.(M)["key"] == key {
				return true
			}
		}
		return false
	}
	if !there() {
		return M{"name": name, "key": key, "deleted": true, "via": "not there", "refused": L{}}, nil
	}
	t, err := r.TryForms([]Form{{"destroy", [][]SetVBAlias{{I(periodicTable+".5."+key, RowDestroy)}}}}, func() (bool, error) { return !there(), nil }, nil, false)
	if err != nil {
		return nil, err
	}
	out := t.M()
	out["name"], out["key"], out["deleted"] = name, key, true
	return out, nil
}

func sameDays(a any, b L) bool {
	l, _ := a.(L)
	if len(l) != len(b) {
		return false
	}
	for i := range l {
		if l[i] != b[i] {
			return false
		}
	}
	return true
}
