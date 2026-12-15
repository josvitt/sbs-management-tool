package labtests

import (
	"bufio"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The syslog and trap receivers, on the lab switch only, with the app on
// the receivers' own ports (UDP 514 and 162 on this PC).
//
//  1. Both receivers listen.
//  2. The switch is pointed at this app: its syslog (/api/syslog/configure,
//     severity info) and a v2c trap recipient (snmp-config
//     recipient-add-apply). What was already there is left as it was.
//  3. A change the switch reports both ways: the time zone, to +01:30
//     "TST". Its syslog message and its trap arrive, the trap names the
//     clock as the part to re-read, the collector re-reads it, and both are
//     kept under logs/ in the install folder. The live trap stream carries
//     it too.
//  4. The time zone is put back, and what step 2 added is taken off.
//
// RESTORED OK when the time zone, the syslog collectors and the recipients
// are as they were. Nothing is saved to startup.
func init() {
	register(Test{Name: "receivers", Minutes: 20, Run: runReceivers})
}

// sseStream keeps every event's JSON data from a server-sent event stream.
type sseStream struct {
	mu     sync.Mutex
	events []labkit.J
	resp   *http.Response
}

func openSSE(k *labkit.Kit, u string) *sseStream {
	s := &sseStream{}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return s
	}
	k.Authorize(req)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return s
	}
	s.resp = r
	go func() {
		sc := bufio.NewScanner(r.Body)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		var data []string
		for sc.Scan() {
			line := sc.Text()
			if line == "" {
				if len(data) > 0 {
					var v any
					if json.Unmarshal([]byte(strings.Join(data, "\n")), &v) == nil {
						s.mu.Lock()
						s.events = append(s.events, labkit.J{V: v})
						s.mu.Unlock()
					}
				}
				data = nil
				continue
			}
			if strings.HasPrefix(line, "data: ") {
				data = append(data, line[6:])
			}
		}
	}()
	return s
}

func (s *sseStream) all() []labkit.J {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]labkit.J{}, s.events...)
}

func (s *sseStream) close() {
	if s.resp != nil {
		s.resp.Body.Close()
	}
}

// waitFor calls fn each second until it gives a value that is not nil, or d passes.
func waitFor(d time.Duration, fn func() any) any {
	end := time.Now().Add(d)
	for {
		if v := fn(); v != nil || time.Now().After(end) {
			return v
		}
		time.Sleep(time.Second)
	}
}

func cut(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func runReceivers(k *labkit.Kit, a Args) int {
	if _, err := labkit.AssertLabHost(k.Host, os.Getenv); err != nil {
		k.Say(err.Error())
		return 2
	}
	note := "The switch was pointed at this app and back; the time zone was set to +01:30 TST and put back; nothing was saved to startup."
	// The receivers on their own ports, as installed; the collector reads the switch at once.
	k.AppEnv = map[string]string{"SYSLOG_PORT": "", "TRAP_PORT": "", "COLLECT_INITIAL_DELAY_MS": "200"}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, note)
	}
	restored := true
	var cleanups []func()
	var zone0 labkit.J
	var stream *sseStream

	err := func() error {
		// ---- 1. listening
		ss := k.Do("GET", "/api/syslog/status", nil)
		ts := k.Do("GET", "/api/traps/status", nil)
		sysOk := k.Check("the Go server's syslog receiver listens on 514", ss.Status == 200 && ss.J("listening").B() && ss.J("port").Eq(514), labkit.JSON(ss.M))
		trapOk := k.Check("its trap receiver listens on 162", ts.Status == 200 && ts.J("listening").B() && ts.J("port").Eq(162), labkit.JSON(ts.M))
		out := k.App.Output()
		ns, nt := strings.Count(out, "Syslog receiver listening"), strings.Count(out, "Trap receiver listening")
		k.Check("one receiver of each kind started", ns == 1 && nt == 1, itoa(ns)+" syslog and "+itoa(nt)+" trap receiver(s) started")
		if !sysOk || !trapOk {
			return errors.New("the receivers are not listening")
		}
		if err := k.SaveSwitch(3600); err != nil {
			return err
		}
		if err := k.WaitForSnapshot(5 * time.Minute); err != nil {
			return err
		}

		// ---- 2. point the switch at this app
		c0 := k.Post("/api/syslog/collectors", nil)
		if !k.Check("read the syslog collectors", c0.Status == 200 && c0.J("collectors").IsArr(), cut(labkit.JSON(c0.M), 300)) {
			return errors.New("no collectors")
		}
		me := c0.J("ourAddress").S()
		k.Say("  this app: " + me)
		if c0.J("configured").B() {
			m := c0.J("matching")
			k.Say("  the switch already sends its syslog here (" + m.G("table").S() + " " + m.G("index").S() + ", severity " + m.G("severityName").S() + ")")
		} else {
			add := k.Post("/api/syslog/configure", labkit.M{"severity": 6})
			k.Check("pointed the switch's syslog at this app", add.Status == 200 && !add.J("index").Nil(), labkit.JSON(add.M))
			if add.Status == 200 {
				cleanups = append(cleanups, func() {
					rm := k.Post("/api/syslog/remove", labkit.M{"index": add.J("index").V, "table": add.J("table").V})
					if !k.Check("took the syslog collector off", rm.Status == 200, labkit.JSON(rm.M)) {
						restored = false
					}
				})
			}
		}
		recipients := func() labkit.J { return k.Post("/api/snmp-config/recipients", nil).J("recipients") }
		mine := func(r labkit.J) bool { return r.G("address").S() == me }
		if recipients().Some(mine) {
			k.Say("  this app is already a notification recipient")
		} else {
			add := k.Post("/api/snmp-config/recipient-add-apply", labkit.M{"cfg": labkit.M{"ip": me, "port": 162, "ntype": "trap", "version": "2c", "community": "sbstest"}})
			k.Check("made this app a v2c trap recipient", add.Status == 200, cut(labkit.JSON(add.M), 300))
			if row, ok := recipients().Find(mine); ok {
				cleanups = append(cleanups, func() {
					del := k.Post("/api/snmp-config/recipient-delete-apply", labkit.M{"key": row.G("key").V})
					if !k.Check("took the recipient off", del.Status == 200 && !recipients().Some(mine), cut(labkit.JSON(del.M), 300)) {
						restored = false
					}
				})
			}
		}

		// ---- 3. a change the switch reports
		stream = openSSE(k, k.Base+"/api/traps/stream?host="+url.QueryEscape(k.Host))
		zone := func() labkit.J {
			r := k.Post("/api/system/status", nil)
			if r.Status == 200 {
				return r.J("time")
			}
			return labkit.J{}
		}
		zone0 = zone()
		if !k.Check("read the time zone", zone0.B()) {
			return errors.New("no time zone")
		}
		syslogBefore := k.Post("/api/syslog/messages", labkit.M{"host": k.Host}).J("total").N()
		trapsBefore := k.Post("/api/traps/messages", labkit.M{"host": k.Host}).J("total").N()
		w := k.Post("/api/system/timezone", labkit.M{"offset": "+01:30", "code": "TST"})
		k.Check("set the time zone to +01:30 TST", w.Status == 200, labkit.JSON(w.M))

		sys := waitFor(time.Minute, func() any {
			m := k.Post("/api/syslog/messages", labkit.M{"host": k.Host, "search": "TZONE"})
			if m.J("total").N() > syslogBefore && m.J("matched").N() > 0 {
				return m.J("messages", "0")
			}
			return nil
		})
		d := "nothing in 60 s"
		if sys != nil {
			s := sys.(labkit.J)
			d = cut(s.G("mnemonic").S()+": "+s.G("message").S(), 160)
		}
		k.Check("its syslog message arrived", sys != nil, d)
		isClock := func(x labkit.J) bool { return x.G("refresh", "what").S() == "clock" }
		trap := waitFor(time.Minute, func() any {
			m := k.Post("/api/traps/messages", labkit.M{"host": k.Host})
			if m.J("total").N() > trapsBefore {
				if t, ok := m.J("messages").Find(isClock); ok {
					return t
				}
			}
			return nil
		})
		d = "no clock trap in 60 s"
		if trap != nil {
			t := trap.(labkit.J)
			d = t.G("name").S() + " (" + t.G("oid").S() + ")"
		}
		k.Check("its trap arrived and names the clock", trap != nil, d)
		evs := stream.all()
		carried := false
		for _, e := range evs {
			if isClock(e) {
				carried = true
			}
		}
		k.Check("the live trap stream carried it", carried, itoa(len(evs))+" event(s)")
		reRE := regexp.MustCompile(`Trap re-reads part of the switch: [^\n]*clock`)
		reread := waitFor(10*time.Second, func() any {
			if reRE.MatchString(k.App.Output()) {
				return true
			}
			return nil
		}) != nil
		line := regexp.MustCompile(`Trap re-reads part[^\n]*`).FindString(k.App.Output())
		if line == "" {
			line = "not logged"
		}
		k.Check("the Go collector re-read the clock", reread, line)
		kept := func(kind string) string {
			b, _ := os.ReadFile(filepath.Join(k.App.Dir, "logs", kind, k.Host+".log"))
			return string(b)
		}
		ks, kt := kept("syslog"), kept("traps")
		k.Check("both were kept under logs/", strings.Contains(ks, "TZONE") && strings.Contains(kt, `"what":"clock"`),
			"syslog "+itoa(len(ks))+" bytes, traps "+itoa(len(kt))+" bytes")
		return nil
	}()
	if err != nil {
		k.Check("the test ran to the end", false, err.Error())
		lines := strings.Split(k.App.Output(), "\n")
		if len(lines) > 30 {
			lines = lines[len(lines)-30:]
		}
		k.Say(strings.Join(lines, "\n"))
	}
	if stream != nil {
		stream.close()
	}

	// ---- 4. put back
	if zone0.B() {
		off := zone0.G("zoneOffset").S()
		if !strings.HasPrefix(off, "+") && !strings.HasPrefix(off, "-") {
			off = "+" + off
		}
		back := k.Post("/api/system/timezone", labkit.M{"offset": off, "code": zone0.G("zoneCode").S()})
		z2 := k.Post("/api/system/status", nil).J("time")
		bare := func(j labkit.J) string { return strings.TrimPrefix(j.G("zoneOffset").S(), "+") }
		same := back.Status == 200 && z2.B() && bare(z2) == bare(zone0) && z2.G("zoneCode").S() == zone0.G("zoneCode").S()
		d := "no read"
		if z2.B() {
			d = "reads " + z2.G("zoneOffset").S() + " " + z2.G("zoneCode").S()
		}
		if !k.Check("put the time zone back", same, d) {
			restored = false
		}
	}
	for i := len(cleanups) - 1; i >= 0; i-- {
		cleanups[i]()
	}
	closing := "RESTORED OK"
	if !restored {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, true, note)
}
