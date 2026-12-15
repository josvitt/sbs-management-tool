package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// admin-pages: the Administration pages (System Settings, Console
// Settings, Time Range, Recurring Range), through the app's routes. Nothing
// is saved and nothing restarts.
//
//  0. Decode (MODULE-STANDARD rule 6): a time range made by the switch's
//     own configuration lines, with an absolute start and end and a
//     recurring range of each kind, read raw, then removed the same way.
//  1. Console: a static 9600, read back; then auto detection or the speed
//     it had.
//  2. System Settings: the location and the contact changed and put back;
//     the host name set by hand, then to the default, then put back.
//  3. A time range made through the app, its end changed, a recurring
//     range of each kind added and one deleted, then the time range
//     deleted.
//
// Every value is compared with the snapshot at the end, and anything still
// different is written back.
func init() {
	register(Test{Name: "admin-pages", Run: runAdminPages, Minutes: 15})
}

const (
	apConsole   = vendor + ".104"
	apSysName   = vendor + ".1.19.1"
	apDefault   = vendor + ".1.21.0"
	apTimeRange = vendor + ".145.1.1"
	apPeriodic  = vendor + ".145.2.1"
	apLocation  = "1.3.6.1.2.1.1.6.0"
	apContact   = "1.3.6.1.2.1.1.4.0"
	apName      = "1.3.6.1.2.1.1.5.0"
	apCliRange  = "sbs-lab-cli"
	apAppRange  = "sbs-lab-tr"
)

func runAdminPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{apConsole + ".3.0", apConsole + ".4.0", apLocation, apContact, apName, apDefault},
		Tables: []string{apSysName, apTimeRange, apPeriodic}}
	k.RefuseIfAppRunning("")
	walk := func(base string) string { return rawWalk(k, base) }
	running := func(words ...string) string { return runningLines(k, words...) }
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	k.Say("console: " + walk(apConsole))
	k.Say("host name rows: " + walk(apSysName) + "; default: " + walk(apDefault))
	k.Say("time ranges: " + walk(apTimeRange) + " | periodic: " + walk(apPeriodic))

	k.Section("0. a time range made by configuration lines", func() error {
		err := k.MergeRunning("time-range " + apCliRange + "\nabsolute start 08:00 1 jan 2027\nabsolute end 18:00 31 dec 2027\n" +
			"periodic mon 08:00 to fri 17:30\nperiodic list 09:00 to 12:00 sat sun\nexit")
		labkit.Wait(2 * time.Second)
		k.Sayf("  merge: %s", orOK(errText(err)))
		k.Say("  time ranges: " + walk(apTimeRange))
		k.Say("  periodic: " + walk(apPeriodic))
		k.Say("  running: " + running("time-range", "absolute", "periodic"))
		err = k.MergeRunning("no time-range " + apCliRange)
		labkit.Wait(2 * time.Second)
		k.Sayf("  removed: %s; time ranges now %s", orOK(errText(err)), walk(apTimeRange))
		return nil
	})

	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	st := k.Post("/api/admin/status", nil)
	if !k.Check("read the administration settings", st.HTTPOK && st.J("timeRanges").IsArr(), st.Error()) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	k.Say("  as read: console " + st.J("console").String() + ", host " + st.J("host").String())

	k.Section("1. console speed", func() error {
		c := st.J("console")
		x := k.Post("/api/admin/console", labkit.M{"auto": false, "baud": 9600})
		k.Check("static 9600", x.HTTPOK, detail(x))
		k.Say("  taken as: " + via(x) + "; console now " + walk(apConsole))
		back := labkit.M{"auto": true}
		if c.G("auto").IsFalse() {
			back = labkit.M{"auto": false, "baud": c.G("baud").V}
		}
		y := k.Post("/api/admin/console", back)
		k.Check("console put back "+labkit.JSON(back), y.HTTPOK, detail(y))
		k.Say("  running: " + running("autobaud", "speed", "line"))
		return nil
	})

	k.Section("2. system settings", func() error {
		loc, _ := k.Text(apLocation)
		contact, _ := k.Text(apContact)
		x := k.Post("/api/admin/system", labkit.M{"location": "sbs lab test", "contact": "sbs lab test"})
		k.Check("location and contact set", x.HTTPOK, detail(x))
		y := k.Post("/api/admin/system", labkit.M{"location": loc, "contact": contact})
		k.Check("location and contact put back", y.HTTPOK, detail(y))
		h := st.J("host")
		name, _ := k.Text(apName)
		z := k.Post("/api/admin/system", labkit.M{"hostName": "sbs-lab-host"})
		k.Check("host name set by hand", z.HTTPOK, detail(z))
		k.Say("  host name rows: " + walk(apSysName) + "; running: " + running("hostname"))
		d := k.Post("/api/admin/system", labkit.M{"hostDefault": true})
		k.Check("host name back to the default", d.HTTPOK, detail(d))
		k.Say("  host name rows: " + walk(apSysName) + "; sysName " + walk(apName) + "; running: " + running("hostname"))
		s2 := k.Post("/api/admin/status", nil)
		k.Say("  as read now: " + s2.J("host").String())
		def := h.G("defaultName").S()
		run := running("hostname")
		k.Check("running config has the default host name", strings.Contains(run, "hostname "+def) || !strings.Contains(run, "hostname"), run)
		k.Check("the page reads the default", !s2.J("host").G("userDefined").IsTrue(), s2.J("host").String())
		if now, _ := k.Text(apName); now != name {
			b := k.Post("/api/admin/system", labkit.M{"hostName": name})
			k.Check("host name put back to "+name, b.HTTPOK, detail(b))
			k.Say("  host name rows: " + walk(apSysName) + "; running: " + running("hostname"))
		}
		return nil
	})

	k.Section("3. a time range and its recurring ranges", func() error {
		x := k.Post("/api/admin/time-range", labkit.M{"name": apAppRange, "start": "2027-01-04 08:00", "end": "2027-12-31 18:00"})
		k.Check("time range made", x.HTTPOK, detail(x))
		k.Say("  taken as: " + via(x) + "; rows " + walk(apTimeRange))
		c := k.Post("/api/admin/time-range/change", labkit.M{"name": apAppRange, "start": "", "end": ""})
		k.Check("time range changed to immediate and infinite", c.HTTPOK, detail(c))
		k.Say("  taken as: " + via(c) + "; rows " + walk(apTimeRange))
		r1 := k.Post("/api/admin/recurring", labkit.M{"name": apAppRange, "startDay": "mon", "startTime": "08:00", "endDay": "fri", "endTime": "17:30"})
		k.Check("recurring range from Monday 08:00 to Friday 17:30", r1.HTTPOK, detail(r1))
		k.Say("  taken as: " + via(r1))
		r2 := k.Post("/api/admin/recurring", labkit.M{"name": apAppRange, "days": []any{"sat", "sun"}, "startTime": "09:00", "endTime": "12:00"})
		k.Check("recurring range 09:00 to 12:00 on Saturday and Sunday", r2.HTTPOK, detail(r2))
		k.Say("  taken as: " + via(r2))
		k.Say("  periodic: " + walk(apPeriodic))
		k.Say("  running: " + running("time-range", "absolute", "periodic"))
		s := k.Post("/api/admin/status", nil)
		tr, _ := s.J("timeRanges").Find(func(j labkit.J) bool { return j.G("name").S() == apAppRange })
		k.Say("  as read: " + tr.String())
		k.Check("both recurring ranges read back", tr.G("recurring").Len() == 2, tr.String())
		if r1.HTTPOK {
			d := k.Post("/api/admin/recurring/delete", labkit.M{"name": apAppRange, "key": r1.J("key").V})
			k.Check("recurring range deleted", d.HTTPOK, detail(d))
		}
		d := k.Post("/api/admin/time-range/delete", labkit.M{"name": apAppRange})
		k.Check("time range deleted", d.HTTPOK, detail(d))
		k.Say("  time ranges now: " + walk(apTimeRange) + " | periodic: " + walk(apPeriodic))
		return nil
	})

	// Put back: a time range left behind goes by its configuration line.
	rows := walk(apTimeRange)
	for _, n := range []string{apCliRange, apAppRange} {
		var ix []string
		for _, c := range []byte(n) {
			ix = append(ix, fmt.Sprint(c))
		}
		if strings.Contains(rows, "."+strings.Join(ix, ".")+"=") {
			err := k.MergeRunning("no time-range " + n)
			k.Sayf("  %s left behind, removed: %s", n, orOK(errText(err)))
		}
	}
	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// rawWalk is a table or subtree as the switch sends it, short and
// printable where the bytes are text.
func rawWalk(k *labkit.Kit, base string) string {
	vbs, err := k.Walk(base)
	if err != nil {
		return "walk failed: " + err.Error()
	}
	var out []string
	for _, vb := range vbs {
		v := fmt.Sprint(vb.Value)
		if b, ok := vb.Value.([]byte); ok {
			v = fmt.Sprintf("%x", b)
			if printable(b) && len(b) > 0 {
				v += "(" + string(b) + ")"
			}
		}
		out = append(out, strings.TrimPrefix(vb.OID, base+".")+"="+v)
	}
	if len(out) == 0 {
		return "(empty)"
	}
	return strings.Join(out, " ")
}

// runningLines are the running config's lines that start with one of
// words, fetched over TFTP.
func runningLines(k *labkit.Kit, words ...string) string {
	t, err := k.FetchConfig("running", 60*time.Second)
	if err != nil {
		return "fetch failed: " + err.Error()
	}
	var got []string
	for _, l := range strings.Split(t, "\n") {
		l = strings.TrimSpace(l)
		for _, w := range words {
			if strings.HasPrefix(l, w) {
				got = append(got, l)
				break
			}
		}
	}
	return labkit.JSON(got)
}

// orOK is a write's error text, or "ok" when it has none.
func orOK(s string) string {
	if s == "" {
		return "ok"
	}
	return s
}
