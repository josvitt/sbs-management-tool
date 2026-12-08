package labtests

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The app as the starter starts it, on the lab switch, with the switch
// saved in it.
//
//  1. The app answers the page and the API, and the internal routes are
//     not there.
//  2. The collector reads the switch, and its first full read pulls the
//     running config through the app's TFTP receiver into the config
//     history.
//  3. A write the app makes (the time zone, to +01:30 "TST") holds its
//     collector, which reads it back onto its snapshot; then it is put back.
//  4. Closing the app's stdin stops it.
//
// TFTP needs UDP port 69 free on this PC. RESTORED OK when the time zone
// was put back.
func init() {
	register(Test{Name: "go-front", Minutes: 20, Run: runGoFront})
}

func filesUnder(dir string) int {
	n := 0
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func runGoFront(k *labkit.Kit, a Args) int {
	if _, err := labkit.AssertLabHost(k.Host, os.Getenv); err != nil {
		k.Say(err.Error())
		return 2
	}
	note := "The time zone was set to +01:30 TST and put back; nothing was saved to startup."
	// TFTP on its own port 69 (TFTP_PORT empty), as installed; the collector reads at once.
	k.AppEnv = map[string]string{"TFTP_PORT": "", "COLLECT_INITIAL_DELAY_MS": "200"}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, note)
	}
	closing := "NOT RESTORED"
	zone := func() labkit.J {
		r := k.Post("/api/system/status", nil)
		if r.Status == 200 {
			return r.J("time")
		}
		return labkit.J{}
	}
	logLine := func(re, none string) string {
		if s := regexp.MustCompile(re).FindString(k.App.Output()); s != "" {
			return s
		}
		return none
	}

	err := func() error {
		// ---- 1. the app alone
		page := k.Do("GET", "/", nil)
		k.Check("the page comes from the Go server", page.Status == 200, "status "+itoa(page.Status))
		internal := k.Do("POST", "/internal/collector/reload", labkit.M{})
		k.Check("the internal routes are not there", internal.Status == 404, "status "+itoa(internal.Status))

		// ---- 2. the collector, and the config pull
		t0 := time.Now()
		if err := k.SaveSwitch(3600); err != nil {
			return err
		}
		if err := k.WaitForSnapshot(5 * time.Minute); err != nil {
			return err
		}
		snap := k.Do("GET", "/api/collector/snapshot?host="+url.QueryEscape(k.Host), nil)
		k.Check("the Go collector read the switch", snap.J("data", "collectedAt").B(), itoa(int(time.Since(t0)/time.Second))+" s")
		pulled := waitFor(3*time.Minute, func() any {
			if filesUnder(filepath.Join(k.App.Dir, "config-history")) > 0 {
				return true
			}
			return nil
		}) != nil
		d := "a version is in the config history"
		if !pulled {
			d = "no version stored; " + logLine(`Config pull[^\n]*`, "no log line")
		}
		k.Check("its first full read pulled the running config through the Go server's TFTP receiver", pulled, d)

		// ---- 3. a write, read back by the collector
		zone0 := zone()
		if !k.Check("read the time zone", zone0.B()) {
			return errors.New("no time zone")
		}
		k.Say("  zone " + zone0.G("zoneOffset").S() + " " + zone0.G("zoneCode").S())
		w := k.Post("/api/system/timezone", labkit.M{"offset": "+01:30", "code": "TST"})
		d = cut(labkit.JSON(w.M), 200)
		if w.Status == 200 {
			d = logLine(`\[system\] Time zone set[^\n]*`, "not in the Go server's log")
		}
		k.Check("the Go server wrote the time zone itself", w.Status == 200 && strings.Contains(k.App.Output(), "[system] Time zone set: "), d)
		readBack := waitFor(90*time.Second, func() any {
			s := k.Do("GET", "/api/collector/snapshot?host="+url.QueryEscape(k.Host), nil)
			if strings.Contains(k.App.Output(), "Read back after a write: host") && s.Status == 200 && strings.Contains(s.J("data", "system").String(), `"TST"`) {
				return true
			}
			return nil
		}) != nil
		k.Check("the Go collector read the write back onto its snapshot", readBack, logLine(`Read back after a write[^\n]*`, "no read-back logged"))
		off := zone0.G("zoneOffset").S()
		if !strings.HasPrefix(off, "+") && !strings.HasPrefix(off, "-") {
			off = "+" + off
		}
		back := k.Post("/api/system/timezone", labkit.M{"offset": off, "code": zone0.G("zoneCode").S()})
		z2 := zone()
		bare := func(j labkit.J) string { return strings.TrimPrefix(j.G("zoneOffset").S(), "+") }
		same := back.Status == 200 && z2.B() && bare(z2) == bare(zone0) && z2.G("zoneCode").S() == zone0.G("zoneCode").S()
		d = "no read"
		if z2.B() {
			d = "reads " + z2.G("zoneOffset").S() + " " + z2.G("zoneCode").S()
		}
		if k.Check("put the time zone back", same, d) {
			closing = "RESTORED OK"
		}

		// ---- 4. stopping
		app := k.App
		app.Stop()
		k.App = nil
		gone := k.Do("GET", "/api/mib/stats", nil).Status == 0
		k.Check("closing the Go server's stdin stops it", app.ExitCode() == 0 && gone, "exit "+itoa(app.ExitCode()))
		return nil
	}()
	if err != nil {
		k.Check("the test ran to the end", false, err.Error())
		if k.App != nil {
			lines := strings.Split(k.App.Output(), "\n")
			if len(lines) > 30 {
				lines = lines[len(lines)-30:]
			}
			k.Say(strings.Join(lines, "\n"))
		}
	}
	return k.Finish(closing, true, note)
}
