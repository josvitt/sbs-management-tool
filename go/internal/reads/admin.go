package reads

import (
	"strconv"
	"strings"
)

// The Administration pages the app added in 2.107: System Settings (the
// host name's source; the location and contact are the system group's),
// Console Settings (CISCOSB-rs232) and the time ranges of Time Settings >
// Time Range and Recurring Range (CISCOSB-tbi, rlTBIMib, vendor .145).
// docs/SWITCH-NOTES.md, "Administration pages", says what was proven on
// which firmware.

const (
	// rlRs232AutoBaudRateStatusAfterReset (1 on, 2 off) and rlRs232BaudRate.
	consoleAuto = V + ".104.3.0"
	consoleBaud = V + ".104.4.0"
	// rlDefaultSysName: the name the switch takes without one ("switch" and
	// the last three bytes of its MAC address).
	defaultSysName = V + ".1.21.0"
	// rlTBITimeRangeTable (IMPLIED name index) and rlTBIPeriodicTable.
	timeRangeTable = V + ".145.1.1"
	periodicTable  = V + ".145.2.1"
)

// ConsoleBauds are rlRs232BaudRate's values the switch's own page offers,
// by their code.
var ConsoleBauds = map[int]int{3: 9600, 4: 19200, 5: 38400, 6: 57600, 7: 115200}

// WeekDays are RlTBIWeekDayList's bits and the periodic start's weekday
// (1 Monday to 7 Sunday), by the short names the page uses.
var WeekDays = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

// tbiAbsolute is an absolute start or end as the switch keeps it, "MM DD
// YY HH:MM" (CISCOSB-tbi: month, day, year 0-99 for 2000-2099, hours,
// minutes), as "YYYY-MM-DD HH:MM", or "" for none (immediate, infinite).
func tbiAbsolute(v any) string {
	f := strings.Fields(Text(v))
	if len(f) != 4 {
		return ""
	}
	y, err := strconv.Atoi(f[2])
	if err != nil {
		return ""
	}
	return strconv.Itoa(2000+y) + "-" + f[0] + "-" + f[1] + " " + f[3]
}

// tbiAbsoluteText is the switch's form of "YYYY-MM-DD HH:MM".
func tbiAbsoluteText(s string) (string, bool) {
	var y, mo, d, h, mi int
	if n, err := fmtSscan(s, &y, &mo, &d, &h, &mi); err != nil || n != 5 {
		return "", false
	}
	if y < 2000 || y > 2099 || mo < 1 || mo > 12 || d < 1 || d > 31 || h < 0 || h > 23 || mi < 0 || mi > 59 {
		return "", false
	}
	return pad2(mo) + " " + pad2(d) + " " + pad2(y-2000) + " " + pad2(h) + ":" + pad2(mi), true
}

// fmtSscan reads "YYYY-MM-DD HH:MM".
func fmtSscan(s string, y, mo, d, h, mi *int) (int, error) {
	s = strings.TrimSpace(s)
	date, clock, ok := strings.Cut(s, " ")
	if !ok {
		return 0, Fail("no time")
	}
	parts := strings.Split(date, "-")
	hm := strings.Split(strings.TrimSpace(clock), ":")
	if len(parts) != 3 || len(hm) != 2 {
		return 0, Fail("not a date and time")
	}
	vals := []*int{y, mo, d, h, mi}
	for i, t := range append(parts, hm...) {
		n, err := strconv.Atoi(t)
		if err != nil {
			return i, err
		}
		*vals[i] = n
	}
	return 5, nil
}

// periodicTime is a periodic start or end, "D HH:MM" (D 0 when the days
// come from the list), as { day, time }; day "" for none.
func periodicTime(s string) M {
	f := strings.Fields(s)
	day, at := "", ""
	switch len(f) {
	case 1:
		at = f[0]
	case 2:
		if n, err := strconv.Atoi(f[0]); err == nil && n >= 1 && n <= 7 {
			day = WeekDays[n-1]
		}
		at = f[1]
	}
	if hh, mm, ok := strings.Cut(at, ":"); ok {
		h, e1 := strconv.Atoi(hh)
		m, e2 := strconv.Atoi(mm)
		if e1 == nil && e2 == nil {
			at = pad2(h) + ":" + pad2(m)
		}
	}
	return M{"day": day, "time": at}
}

// lenString reads a length-prefixed string out of index arcs from i, and
// where the next field starts.
func lenString(ix []int, i int) (string, int, bool) {
	if i >= len(ix) || i+1+ix[i] > len(ix) {
		return "", i, false
	}
	n := ix[i]
	return string(intsToBytes(ix[i+1 : i+1+n])), i + 1 + n, true
}

// weekDaysOf is a RlTBIWeekDayList as the days it holds.
func weekDaysOf(b []int) L {
	out := L{}
	for i, d := range WeekDays {
		if i/8 < len(b) && b[i/8]&(0x80>>(i%8)) != 0 {
			out = append(out, d)
		}
	}
	return out
}

func (r *R) readTimeRanges() L {
	out := L{}
	byName := map[string]M{}
	rows, _ := r.WalkColumns(timeRangeTable, []int{2, 3, 4, 5})
	for _, w := range rows {
		name := string(intsToBytes(w.Index))
		tr := M{"name": name, "start": tbiAbsolute(w.Cols[2]), "end": tbiAbsolute(w.Cols[3]),
			"active": Truth(w.Cols[4]), "recurring": L{}}
		byName[name] = tr
		out = append(out, tr)
	}
	if len(out) == 0 {
		// A recurring range lives under a time range, so with none there is
		// nothing to walk (MODULE-STANDARD §B5a).
		return out
	}
	per, _ := r.WalkColumns(periodicTable, []int{5})
	for _, w := range per {
		name, i, ok := lenString(w.Index, 0)
		if !ok || i >= len(w.Index) {
			continue
		}
		n := w.Index[i]
		if i+1+n > len(w.Index) {
			continue
		}
		days := weekDaysOf(w.Index[i+1 : i+1+n])
		start, j, ok1 := lenString(w.Index, i+1+n)
		end, _, ok2 := lenString(w.Index, j)
		tr := byName[name]
		if !ok1 || !ok2 || tr == nil {
			continue
		}
		tr["recurring"] = append(tr["recurring"].(L), M{"key": w.Key, "days": days, "start": periodicTime(start), "end": periodicTime(end)})
	}
	return out
}

// ReadAdmin is the Administration pages' reader: the console, the host
// name's source and the time ranges.
func (r *R) ReadAdmin() (any, error) {
	s, err := r.GetScalars([]KV{{"auto", consoleAuto}, {"baud", consoleBaud}, {"defaultName", defaultSysName},
		{"name", sysNameOID}}, 0)
	if err != nil {
		return nil, err
	}
	var baud any
	if s["baud"] != nil {
		if b, ok := ConsoleBauds[int(Number(s["baud"]))]; ok {
			baud = float64(b)
		}
	}
	console := M{"auto": Truth(s["auto"]), "baud": baud}
	// The switch keeps a static name row (rlSysNameTable 3.1) even for its
	// default name, so the name is the user's own only when it differs from
	// the default.
	def, name := Text(s["defaultName"]), Text(s["name"])
	host := M{"defaultName": nilIfEmpty(def), "userDefined": name != "" && name != def, "name": nilIfEmpty(name)}
	return M{"console": console, "host": host, "timeRanges": r.readTimeRanges()}, nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
