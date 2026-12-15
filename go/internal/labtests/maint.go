package labtests

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// Reboot, firmware and configuration restore. Without options it never
// reboots the switch and leaves it as it found it:
//
//  1. Read the firmware images, the next boot image, the reboot schedule
//     and whether the running configuration is saved.
//
//  2. Schedule a reboot an hour out, check it, cancel it, check that.
//
//  3. Make the other image the next boot image, check, and put it back.
//
//  4. Only with --roundtrip: read the startup configuration and copy the
//     same text back into startup over TFTP, then read startup again and
//     compare. If it differs, startup is put back. The running
//     configuration is never touched. Off by default: on 4.1.9.92 the
//     switch drops lines from a startup copied this way (SWITCH-NOTES.md). A
//     login banner is left out: the switch refuses a file with one. When
//     running is saved, then the same through the app's routes: running
//     fetched into the config history, that version restored to startup,
//     and startup put back with a sync (running to startup).
//
//     --image=<file>  also installs that firmware file into the inactive
//     image slot. Use the version the switch already runs unless you mean
//     to upgrade: the old inactive image is overwritten.
//     --roundtrip     runs step 4.
//     --save-first    saves running to startup before the round trip, so
//     startup starts as a known copy and a rewritten one can be put back by
//     saving again.
//     --diff-only     writes nothing: reads running and startup and prints
//     where they differ, as line numbers and each line's first word only
//     (never whole lines, which can hold keys).
//     --reboot        then reboots the switch, waits for it to come back,
//     and checks the image it runs and that its running configuration is
//     the restored startup one. Refused while the running configuration has
//     unsaved changes.
//
// No configuration text is ever written to disk.
func init() {
	register(Test{Name: "maint", Minutes: 30, Usage: "[--image=<file>] [--roundtrip] [--save-first] [--reboot] [--diff-only]", Run: runMaint})
}

var configHeader = regexp.MustCompile(`^(config-file-header|v\d[\w./ -]*|CLI v[\d.]+|file SSD indicator \w+|@|!|exit|unit-type-control-(start|end))$`)

// diffSummary is where two configurations differ, without printing their
// contents: line numbers, + or -, and each line's first word. The file
// header lines the switch writes itself are shown whole.
func diffSummary(aText, bText string) []string {
	norm := func(t string) []string {
		t = strings.TrimRight(strings.ReplaceAll(strings.ReplaceAll(t, "\r\n", "\n"), "\r", "\n"), "\n")
		l := strings.Split(t, "\n")
		for i := range l {
			l[i] = strings.TrimRight(l[i], " \t")
		}
		return l
	}
	a, b := norm(aText), norm(bText)
	n, m := len(a), len(b)
	L := make([][]int32, n+1)
	for i := range L {
		L[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				L[i][j] = L[i+1][j+1] + 1
			} else if L[i+1][j] > L[i][j+1] {
				L[i][j] = L[i+1][j]
			} else {
				L[i][j] = L[i][j+1]
			}
		}
	}
	show := func(l string) string {
		t := strings.TrimSpace(l)
		if configHeader.MatchString(t) {
			return `"` + t + `"`
		}
		w := "(blank)"
		if f := strings.Fields(t); len(f) > 0 {
			w = f[0]
		}
		return cut(w, 24) + " ..."
	}
	var out []string
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			i++
			j++
		case j < m && (i >= n || L[i][j+1] >= L[i+1][j]):
			out = append(out, "    + line "+itoa(j+1)+": "+show(b[j]))
			j++
		default:
			out = append(out, "    - line "+itoa(i+1)+": "+show(a[i]))
			i++
		}
	}
	return out
}

func lineCount(t string) int { return len(strings.Split(strings.TrimRight(t, "\n"), "\n")) }

func runMaint(k *labkit.Kit, a Args) int {
	imagePath := a.Flags["image"]
	doReboot, diffOnly, saveFirst := a.Flag("reboot"), a.Flag("diff-only"), a.Flag("save-first")
	roundTrip := a.Flag("roundtrip") || saveFirst
	if a.Flag("image") && imagePath == "" {
		k.Say("--image needs a file: --image=<file>")
		return 2
	}
	// --roundtrip and --save-first write startup on purpose, so no "nothing was saved" note.
	finish := func(closing string, ok bool) int { return k.Finish(closing, ok, "-") }
	k.RefuseIfAppRunning("it also holds the TFTP port")
	var image []byte
	if imagePath != "" {
		b, err := os.ReadFile(imagePath)
		if err != nil || len(b) < 1024*1024 {
			k.Say(imagePath + " is too small to be a firmware image.")
			return 2
		}
		image = b
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finish("NOT STARTED", false)
	}
	const sysDescr, sysUptime, savedOID = "1.3.6.1.2.1.1.1.0", "1.3.6.1.2.1.1.3.0", vendor + ".1.13.0"
	// Values only, nil where the switch has no answer (it is down during a reboot).
	get := func(oid string) any {
		v, err := k.Get(oid)
		if err != nil || len(v) == 0 || v[0].Missing != "" {
			return nil
		}
		return v[0].Value
	}
	isSaved := func() string {
		v := get(savedOID)
		if v == nil {
			return "null"
		}
		return strconv.FormatBool(labkit.Num(v) == 1)
	}
	status := func() labkit.Reply { return k.Post("/api/maint/status", nil) }
	describe := func(st labkit.Reply) string {
		var units []string
		for _, u := range st.J("units").L() {
			var imgs []string
			for _, i := range u.G("images").L() {
				v, n := i.G("version").S(), i.G("name").S()
				if v == "" {
					v = "?"
				}
				if n == "" {
					n = "no name"
				}
				if d := i.G("date").S(); d != "" {
					n += ", " + d
				}
				imgs = append(imgs, i.G("slot").S()+" "+v+" ("+n+")")
			}
			units = append(units, "unit "+u.G("unit").S()+": running "+u.G("active").S()+", boots "+u.G("nextBoot").S()+" next; "+strings.Join(imgs, "; "))
		}
		return strings.Join(units, " | ")
	}

	// ---- 1. read
	descr := get(sysDescr)
	first := "(no answer)"
	if descr != nil {
		first = strings.Split(labkit.Str(descr), "\n")[0]
		if b, ok := descr.([]byte); ok {
			first = strings.Split(string(b), "\n")[0]
		}
	}
	k.Say("Switch " + k.Host + ": " + first)
	if descr == nil {
		k.Say("STOPPED: the switch does not answer.")
		return finish("NOT STARTED", false)
	}
	st0 := status()
	if !k.Check("read the images and the reboot schedule", st0.HTTPOK && st0.J("units").IsArr(), st0.Error()) {
		return finish("NOT STARTED", false)
	}
	k.Say("  " + describe(st0))
	rb := st0.J("reboot")
	switch {
	case !rb.G("readable").B():
		k.Say("  reboot: not readable")
	case rb.G("scheduled").B():
		k.Say("  reboot: scheduled in " + rb.G("inSeconds").S() + " s")
	default:
		k.Say("  reboot: none scheduled")
	}
	if rb.G("scheduled").B() {
		k.Say("STOPPED: a reboot is already scheduled on this switch; cancel or wait for it first.")
		return finish("NOT STARTED", false)
	}
	saved0 := isSaved()
	k.Say("  running configuration saved: " + saved0)
	unit0 := st0.J("units", "0")

	if diffOnly {
		err := k.Copy(func(c *cfgcopy.Copier) error {
			run, err := c.FetchConfig("running", 0)
			if err != nil {
				return err
			}
			start, err := c.FetchConfig("startup", 0)
			if err != nil {
				return err
			}
			rt, stt := labkit.Str(run["text"]), labkit.Str(start["text"])
			k.Say("  running " + labkit.Str(run["lines"]) + " lines, startup " + labkit.Str(start["lines"]) + " lines. Where startup differs from running:")
			d := diffSummary(rt, stt)
			for _, l := range d {
				k.Say(l)
			}
			k.Check("read and compare running and startup", true, itoa(len(d))+" line(s) differ")
			return nil
		})
		if err != nil {
			k.Check("read and compare running and startup", false, err.Error())
		}
		return finish("NOTHING WRITTEN", true)
	}

	// ---- 2. schedule and cancel
	sch := k.Post("/api/maint/reboot", labkit.M{"seconds": 3600})
	d := sch.Error()
	if d == "" {
		d = "via " + sch.J("via").S()
	}
	if k.Check("schedule a reboot in an hour", sch.HTTPOK && sch.J("ok").B(), d) {
		st1 := status()
		in := st1.J("reboot", "inSeconds").N()
		d = st1.Error()
		if st1.J("reboot").B() {
			d = "in " + st1.J("reboot", "inSeconds").S() + " s"
		}
		k.Check("the switch reports it scheduled", st1.J("reboot", "scheduled").B() && in > 3400 && in <= 3600, d)
		can := k.Post("/api/maint/reboot/cancel", nil)
		st2 := status()
		if !k.Check("cancel it", can.HTTPOK && can.J("ok").B() && st2.J("reboot").B() && !st2.J("reboot", "scheduled").B(), can.Error()) {
			secs := st2.J("reboot", "inSeconds").N()
			if secs == 0 {
				secs = 3600
			}
			at := time.Now().Add(time.Duration(secs) * time.Second)
			k.Say("!!! THE SWITCH WILL REBOOT AT ABOUT " + at.Format("15:04:05") + " unless the reboot is cancelled from its own CLI.")
		}
	}

	// ---- 3. next boot image round trip
	next0 := unit0.G("nextBoot")
	other, found := unit0.G("images").Find(func(i labkit.J) bool { return !i.G("slot").Eq(next0.V) })
	if found && next0.B() {
		set := k.Post("/api/maint/next-boot", labkit.M{"unit": unit0.G("unit").V, "image": other.G("slot").V})
		u3 := status().J("units", "0")
		d = set.Error()
		if d == "" {
			d = "reads " + u3.G("nextBoot").S()
		}
		k.Check("make "+other.G("slot").S()+" the next boot image", set.HTTPOK && u3.G("nextBoot").Eq(other.G("slot").V), d)
		back := k.Post("/api/maint/next-boot", labkit.M{"unit": unit0.G("unit").V, "image": next0.V})
		u4 := status().J("units", "0")
		d = back.Error()
		if d == "" {
			d = "reads " + u4.G("nextBoot").S()
		}
		k.Check("put the next boot image back to "+next0.S(), back.HTTPOK && u4.G("nextBoot").Eq(next0.V), d)
	} else {
		k.Say("SKIP next boot image: the switch lists only one image.")
	}

	// ---- 4. startup configuration round trip
	startupText := ""
	haveStartup := false
	savedNow := saved0 == "true"
	if !roundTrip {
		k.Say("SKIP startup round trip: add --roundtrip to run it.")
	}
	if roundTrip && saveFirst && !savedNow {
		sv := k.Post("/api/config/sync", labkit.M{"from": "running", "to": "startup"})
		savedNow = k.Check("save running to startup first (--save-first)", sv.HTTPOK && sv.Error() == "" && isSaved() == "true", sv.Error())
	}
	if roundTrip {
		err := k.Copy(func(c *cfgcopy.Copier) error {
			am, err := c.FetchConfig("startup", 0)
			if err != nil {
				return err
			}
			startupText, haveStartup = labkit.Str(am["text"]), true
			k.Say("  startup configuration read: " + labkit.Str(am["lines"]) + " lines")
			// The switch refuses a file holding a login banner: it is left out.
			sent, banners := cfgcopy.WithoutBanners(startupText)
			if len(banners) > 0 {
				k.Say("  leaving out the " + strings.Join(banners, ", ") + " banner (a file copied in cannot hold one)")
			}
			pushed, err := c.PushFile(cfgcopy.Push{Dest: "startup", Buffer: []byte(sent)})
			if err != nil {
				return err
			}
			k.Check("copy it back into startup over TFTP", labkit.Truthy(pushed["finished"]), `row shape "`+labkit.Str(pushed["shape"])+`", completion via `+labkit.Str(pushed["via"]))
			bm, err := c.FetchConfig("startup", 0)
			if err != nil {
				return err
			}
			bt := labkit.Str(bm["text"])
			same := cfgcopy.SameConfig(startupText, bt)
			if len(banners) > 0 {
				// The switch drops an empty "aaa server radius dynamic-author"
				// block from any file copied in (SWITCH-NOTES): its two lines
				// are not counted.
				dropped, added := cfgcopy.ConfigChanges(sent, bt)
				for i := 0; i+1 < len(dropped); i++ {
					if dropped[i] == "aaa server radius dynamic-author" && dropped[i+1] == "exit" {
						dropped = append(dropped[:i], dropped[i+2:]...)
						break
					}
				}
				d := itoa(len(dropped)) + " line(s) gone, " + itoa(len(added)) + " new"
				var parts []string
				two := func(l string) string {
					f := strings.Fields(l)
					if len(f) > 2 {
						f = f[:2]
					}
					return strings.Join(f, " ")
				}
				for _, l := range dropped {
					parts = append(parts, "- "+two(l))
				}
				for _, l := range added {
					parts = append(parts, "+ "+two(l))
				}
				if len(parts) > 0 {
					d += ": " + strings.Join(parts, " | ")
				}
				k.Check("startup reads back as sent (without the banner)", len(added) == 0 && len(dropped) == 0, d)
			} else {
				d := ""
				if !same {
					d = itoa(lineCount(startupText)) + " lines before, " + itoa(lineCount(bt)) + " after"
				}
				k.Check("startup reads back the same", same, d)
			}
			if savedNow && len(banners) == 0 {
				k.Check("the switch still says running and startup are equal", isSaved() == "true")
			}
			if !same {
				k.Say("  Where startup changed (before -> after):")
				for _, l := range diffSummary(startupText, bt) {
					k.Say(l)
				}
				switch {
				case savedNow:
					// Running still holds what startup was, so saving it is the exact put-back.
					k.Say("  Putting startup back: saving running to startup.")
					c.CopyConfig("running", "startup", 1, 0)
				case len(banners) > 0:
					k.Say("  Running has unsaved changes and a file copied in cannot hold the banner: the lab guard puts startup back.")
				default:
					k.Say("  Putting startup back: copying the text read at the start into startup again.")
					c.PushFile(cfgcopy.Push{Dest: "startup", Buffer: []byte(startupText)})
				}
				cm, err := c.FetchConfig("startup", 0)
				if err != nil {
					return err
				}
				k.Check("startup put back", cfgcopy.SameConfig(startupText, labkit.Str(cm["text"])))
			}
			return nil
		})
		if err != nil {
			k.Check("startup round trip", false, err.Error())
		}
	}
	// The same through the app's routes: running fetched into the config
	// history, that version restored to startup, and startup put back by
	// saving running. Only when running is saved, so the save is the exact
	// put-back.
	if roundTrip && savedNow {
		f := k.Post("/api/config/fetch", labkit.M{"kind": "running"})
		_, isText := f.M["text"].(string)
		k.Check("fetch running through the app", f.HTTPOK && isText, f.Error())
		hist := k.Do("GET", "/api/config/history?host="+url.QueryEscape(k.Host), nil)
		v := hist.J("versions", "0")
		k.Check("it is in the config history", v.B(), cut(labkit.JSON(hist.M), 200))
		if v.B() {
			rs := k.Post("/api/config/restore", labkit.M{"id": v.G("id").V})
			odd := rs.J("added").Len()
			for _, l := range rs.J("dropped").L() {
				if s := l.S(); s != "aaa server radius dynamic-author" && s != "exit" {
					odd++
				}
			}
			d := rs.Error()
			if d == "" {
				d = "banners left out: " + rs.J("bannersLeftOut").String() + ", other lines differing: " + itoa(odd)
			}
			k.Check("restore that version through the app", rs.HTTPOK && rs.J("restored").IsTrue() && odd == 0, d)
			sy := k.Post("/api/config/sync", labkit.M{"from": "running", "to": "startup"})
			d = sy.Error()
			if d == "" {
				d = labkit.JSON(sy.M)
			}
			k.Check("put startup back with a sync through the app", sy.HTTPOK && sy.Error() == "" && isSaved() == "true", d)
		}
	}

	// ---- 5. firmware install (opt-in)
	expectBoot := ""
	if image != nil {
		name := filepath.Base(imagePath)
		req, _ := http.NewRequest("POST", k.Base+"/api/firmware/stage?name="+url.QueryEscape(name), bytes.NewReader(image))
		req.Header.Set("Content-Type", "application/octet-stream")
		k.Authorize(req)
		staged := labkit.Reply{M: labkit.M{}}
		if r, err := http.DefaultClient.Do(req); err == nil {
			raw, _ := io.ReadAll(r.Body)
			r.Body.Close()
			staged = labkit.Reply{M: labkit.M{}}
			_ = jsonInto(raw, &staged.M)
		} else {
			staged.M["error"] = err.Error()
		}
		d := staged.Error()
		if d == "" {
			d = staged.J("bytes").S() + " bytes, sha256 " + cut(staged.J("sha256").S(), 16)
		}
		if k.Check("upload "+name+" to the app", staged.J("ok").B(), d) {
			k.Say("  Installing. The switch writes flash for several minutes; do not power it off.")
			t0 := time.Now()
			ins := k.Post("/api/firmware/install", labkit.M{"id": staged.J("id").V})
			d = ins.Error()
			if d == "" {
				d = `row shape "` + ins.J("shape").S() + `", ` + itoa(int(time.Since(t0)/time.Second)) + " s"
			}
			k.Check("the switch pulls and installs it", ins.HTTPOK && ins.J("ok").B(), d)
			st5 := status()
			k.Say("  after install: " + describe(st5))
			u5 := st5.J("units", "0")
			k.Check("the switch still runs "+unit0.G("active").S(), u5.G("active").Eq(unit0.G("active").V))
			expectBoot = u5.G("nextBoot").S()
			k.Say("  next boot image is now " + expectBoot)
		}
	}

	// ---- 6. reboot (opt-in)
	if doReboot {
		if isSaved() != "true" {
			k.Say("SKIP reboot: the running configuration has unsaved changes, and a reboot would lose them.")
		} else {
			up0 := labkit.Num(get(sysUptime))
			r := k.Post("/api/maint/reboot", labkit.M{"seconds": 0})
			d := r.Error()
			if d == "" {
				d = "via " + r.J("via").S()
			}
			if k.Check("reboot now", r.HTTPOK && r.J("ok").B(), d) {
				k.Say("  Waiting for the switch to go down and come back (up to 12 minutes).")
				t0 := time.Now()
				down, back := false, false
				for time.Since(t0) < 12*time.Minute {
					labkit.Wait(10 * time.Second)
					up := get(sysUptime)
					if up == nil {
						if !down {
							k.Say("  down")
						}
						down = true
						continue
					}
					if labkit.Num(up) < up0 || down {
						back = true
						break
					}
				}
				k.Check("the switch came back", back, itoa(int(time.Since(t0)/time.Second))+" s")
				if back {
					labkit.Wait(30 * time.Second) // let its services settle before more reads
					st6 := status()
					k.Say("  after reboot: " + describe(st6))
					u6 := st6.J("units", "0")
					want := expectBoot
					if want == "" {
						want = next0.S()
					}
					k.Check("it runs the image chosen to boot next ("+want+")", u6.G("active").S() == want, "runs "+u6.G("active").S())
					k.Check("running and startup are equal after the reboot", isSaved() == "true")
					if haveStartup {
						run, err := k.FetchConfig("running", 0)
						if err != nil {
							k.Check("read the running configuration", false, err.Error())
						} else {
							k.Check("the running configuration is the restored startup one", cfgcopy.SameConfig(run, startupText), itoa(lineCount(run))+" lines")
						}
					}
				}
			}
		}
	}
	return finish("", true)
}
