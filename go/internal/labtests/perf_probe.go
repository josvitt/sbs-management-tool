package labtests

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/health"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// perf-probe: where the time goes when the app reads the switch, for the
// speed-up plan. Read-only, except one write through the app (the time
// zone, as go-front does) to time a write's round trip; it is put back.
//
//  1. SNMP round trip: GETs of sysUpTime, and GETBULK sizes.
//  2. Each collector module on its own (time, requests), at the app's gate
//     (100 a second) and with the gate open.
//  3. The health tables (health.Collect), the same two ways.
//  4. Every module at once over 4 sessions, and the switch's CPU after.
//  5. Two TFTP running-config pulls (skipped with --no-tftp).
//  6. The app: time to its first snapshot, its Full read line, snapshot
//     size, and a time zone write's answer time and read-back time.
func init() {
	register(Test{Name: "perf-probe", Run: runPerfProbe, Minutes: 30,
		NotInAll: "timings for the speed-up plan, not a test of the app"})
}

var perfModules = []string{"snmpConfig", "flash", "captures", "maint", "system", "ports", "stp", "security", "ipv6", "qos", "dhcp", "fhs",
	"monitor", "logs", "watch", "stats", "access", "phonepower", "neighbours", "vlanExtras", "admin", "mactables", "cdpsettings", "vlanMore",
	"iprouting", "adminExtras", "smartport", "ipv6cfg", "dhcpserver", "advsec", "mcastGroups", "asv", "snmpfilters", "snmpengine", "mcastcfg"}

func pct(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	s := append([]time.Duration{}, d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[min(len(s)-1, int(float64(len(s))*p))]
}

func ms(d time.Duration) string { return fmt.Sprintf("%d ms", d.Milliseconds()) }

func runPerfProbe(k *labkit.Kit, a Args) int {
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	if v, err := k.Get("1.3.6.1.2.1.1.1.0"); err == nil && len(v) == 1 {
		d := fmt.Sprint(v[0].Value)
		if b, ok := v[0].Value.([]byte); ok {
			d = string(b)
		}
		k.Sayf("sysDescr: %s", d)
	}
	cpu := func() string {
		v, err := k.Get(vendor+".1.7.0", vendor+".1.8.0")
		if err != nil || len(v) != 2 {
			return "?"
		}
		return fmt.Sprintf("last second %v%%, last minute %v%%", v[0].Value, v[1].Value)
	}
	k.Say("CPU at start: " + cpu())
	sent := func() int { return snmpx.RequestsSent(k.Host, 161) }
	target := map[string]any(k.TargetJSON())

	// ---- 1. round trip
	k.Section("1. SNMP round trip", func() error {
		s, err := k.Session()
		if err != nil {
			return err
		}
		defer s.Close()
		os.Setenv("SNMP_MAX_RPS", "100000")
		defer os.Unsetenv("SNMP_MAX_RPS")
		var d []time.Duration
		for i := 0; i < 40; i++ {
			t := time.Now()
			if _, err := s.Get([]string{"1.3.6.1.2.1.1.3.0"}); err == nil {
				d = append(d, time.Since(t))
			}
		}
		k.Sayf("  GET sysUpTime x%d: min %s, median %s, p90 %s, max %s", len(d), ms(pct(d, 0)), ms(pct(d, .5)), ms(pct(d, .9)), ms(pct(d, 1)))
		for _, reps := range []int{10, 25, 40, 60} {
			var dd []time.Duration
			n := 0
			for i := 0; i < 5; i++ {
				t := time.Now()
				vbs, err := s.GetBulk([]string{"1.3.6.1.2.1.2.2.1.10"}, reps) // ifInOctets
				if err != nil {
					k.Sayf("  GETBULK reps %d: %v", reps, err)
					break
				}
				dd = append(dd, time.Since(t))
				n = len(vbs)
			}
			k.Sayf("  GETBULK ifInOctets reps %d: %d varbinds, median %s", reps, n, ms(pct(dd, .5)))
		}
		for _, reps := range []int{10, 25, 40} {
			t := time.Now()
			vbs, err := s.GetBulk([]string{"1.3.6.1.2.1.31.1.1.1.1", "1.3.6.1.2.1.31.1.1.1.18", "1.3.6.1.2.1.2.2.1.8", "1.3.6.1.2.1.31.1.1.1.15"}, reps)
			k.Sayf("  GETBULK 4 ifX columns reps %d: %d varbinds, %s, err %v", reps, len(vbs), ms(time.Since(t)), err)
		}
		return nil
	})

	// ---- 2/3. modules and health, gate on and off
	type row struct {
		key  string
		d    time.Duration
		reqs int
	}
	runModules := func(label string) (time.Duration, int) {
		var rows []row
		t0, s0 := time.Now(), sent()
		for _, m := range perfModules {
			t, s := time.Now(), sent()
			out, _, err := collector.CollectModules(k.MIB(), target, []string{m})
			note := ""
			if err != nil {
				note = " ERR " + err.Error()
			} else if mm, ok := out[m].(map[string]any); ok && mm["ok"] == false {
				note = fmt.Sprintf(" failed: %v", cut(fmt.Sprint(mm["error"]), 80))
			}
			rows = append(rows, row{m, time.Since(t), sent() - s})
			if note != "" {
				k.Sayf("  %s:%s", m, note)
			}
		}
		total, reqs := time.Since(t0), sent()-s0
		sort.Slice(rows, func(i, j int) bool { return rows[i].d > rows[j].d })
		k.Sayf("  modules one at a time (%s): %s, %d requests", label, ms(total), reqs)
		for _, r := range rows {
			k.Sayf("    %-12s %6d ms %5d requests", r.key, r.d.Milliseconds(), r.reqs)
		}
		return total, reqs
	}
	runHealth := func(label string) {
		t, s := time.Now(), sent()
		data, err := health.Collect(k.MIB(), target, "", health.Opts{})
		n := 0
		if data != nil {
			n = len(data)
		}
		k.Sayf("  health.Collect (%s): %s, %d requests, %d keys, err %v", label, ms(time.Since(t)), sent()-s, n, err)
		// The cheap partial read the 30 s checks make, as a stand-in: interfaces only.
		t, s = time.Now(), sent()
		_, err = health.Collect(k.MIB(), target, "", health.Opts{Only: []string{"interfaces"}})
		k.Sayf("  health.Collect only interfaces (%s): %s, %d requests, err %v", label, ms(time.Since(t)), sent()-s, err)
	}
	k.Section("2. modules and health at the app's gate (100 a second)", func() error {
		os.Unsetenv("SNMP_MAX_RPS")
		runHealth("gate 100/s")
		runModules("gate 100/s")
		k.Say("  CPU after: " + cpu())
		return nil
	})
	k.Section("2b. where the heaviest modules' values go", func() error {
		os.Unsetenv("SNMP_MAX_RPS")
		for _, m := range []struct {
			name string
			read func(r *reads.R) (any, error)
		}{{"ports", (*reads.R).ReadPorts}, {"watch", (*reads.R).ReadWatch}, {"cdpsettings", (*reads.R).ReadCdp},
			{"stats", (*reads.R).ReadStats}, {"access", (*reads.R).ReadAccess}} {
			s, err := k.Session()
			if err != nil {
				return err
			}
			r := reads.New(s, k.MIB())
			r.PresentTypes()
			by := map[string]int{}
			total := 0
			s.Seen = func(oid string) {
				total++
				name := oid
				if e, _ := k.MIB().EntryFor(oid); e != nil {
					name = e.Name
				}
				by[name]++
			}
			t, s0 := time.Now(), sent()
			m.read(r)
			type kv struct {
				k string
				n int
			}
			var l []kv
			for n, c := range by {
				l = append(l, kv{n, c})
			}
			sort.Slice(l, func(i, j int) bool { return l[i].n > l[j].n })
			var parts []string
			for _, x := range l[:min(14, len(l))] {
				parts = append(parts, fmt.Sprintf("%s %d", x.k, x.n))
			}
			k.Sayf("  %s: %s, %d requests, %d values: %s", m.name, ms(time.Since(t)), sent()-s0, total, strings.Join(parts, ", "))
			s.Close()
		}
		return nil
	})
	if !a.Flag("all") {
		goto tftp
	}
	k.Section("3. the same with the gate open", func() error {
		os.Setenv("SNMP_MAX_RPS", "100000")
		defer os.Unsetenv("SNMP_MAX_RPS")
		runHealth("gate open")
		runModules("gate open")
		k.Say("  CPU after: " + cpu())
		return nil
	})

	// ---- 4. parallel
	k.Section("4. every module at once over 4 sessions (gate 100/s)", func() error {
		os.Unsetenv("SNMP_MAX_RPS")
		for _, workers := range []int{2, 4} {
			jobs := make(chan string)
			var wg sync.WaitGroup
			var mu sync.Mutex
			fails := 0
			t0, s0 := time.Now(), sent()
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for m := range jobs {
						out, _, err := collector.CollectModules(k.MIB(), target, []string{m})
						if mm, ok := out[m].(map[string]any); err != nil || (ok && mm["ok"] == false) {
							mu.Lock()
							fails++
							mu.Unlock()
						}
					}
				}()
			}
			for _, m := range perfModules {
				jobs <- m
			}
			close(jobs)
			wg.Wait()
			k.Sayf("  %d workers: %s, %d requests, %d modules failed; CPU after: %s", workers, ms(time.Since(t0)), sent()-s0, fails, cpu())
		}
		os.Setenv("SNMP_MAX_RPS", "100000")
		jobs := make(chan string)
		var wg sync.WaitGroup
		t0, s0 := time.Now(), sent()
		for w := 0; w < 4; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for m := range jobs {
					collector.CollectModules(k.MIB(), target, []string{m})
				}
			}()
		}
		for _, m := range perfModules {
			jobs <- m
		}
		close(jobs)
		wg.Wait()
		os.Unsetenv("SNMP_MAX_RPS")
		k.Sayf("  4 workers, gate open: %s, %d requests; CPU after: %s", ms(time.Since(t0)), sent()-s0, cpu())
		return nil
	})

	// ---- 5. TFTP
tftp:
	if !a.Flag("no-tftp") {
		k.Section("5. TFTP running-config pull", func() error {
			for i := 0; i < 2; i++ {
				t := time.Now()
				text, err := k.FetchConfig("running", 60*time.Second)
				k.Sayf("  pull %d: %s, %d bytes, err %v", i+1, ms(time.Since(t)), len(text), err)
			}
			return nil
		})
	}

	// ---- 6. the app
	closing := "RESTORED OK"
	k.Section("6. the app", func() error {
		k.AppEnv = map[string]string{"SNMP_MAX_RPS": "100", "COLLECT_INITIAL_DELAY_MS": "200", "TFTP_PORT": os.Getenv("TFTP_PORT")}
		if err := k.StartApp(); err != nil {
			return err
		}
		defer k.Stop()
		t0 := time.Now()
		if err := k.SaveSwitch(3600); err != nil {
			return err
		}
		if err := k.WaitForSnapshot(5 * time.Minute); err != nil {
			return err
		}
		k.Sayf("  first snapshot after %s", ms(time.Since(t0)))
		for _, re := range []string{`Full read done[^\n]*`, `Config pull[^\n]*`, `Read back after a write[^\n]*`} {
			for _, l := range regexp.MustCompile(re).FindAllString(k.App.Output(), -1) {
				k.Say("  log: " + l)
			}
		}
		snap := k.Do("GET", "/api/collector/snapshot?host="+url.QueryEscape(k.Host), nil)
		k.Sayf("  snapshot JSON %d bytes", len(labkit.JSON(snap.M)))
		var sizes []string
		if d, ok := snap.M["data"].(map[string]any); ok {
			type kv struct {
				k string
				n int
			}
			var l []kv
			for key, v := range d {
				l = append(l, kv{key, len(labkit.JSON(v))})
			}
			sort.Slice(l, func(i, j int) bool { return l[i].n > l[j].n })
			for _, x := range l[:min(12, len(l))] {
				sizes = append(sizes, fmt.Sprintf("%s %d", x.k, x.n))
			}
		}
		k.Say("  largest parts: " + strings.Join(sizes, ", "))
		zone := func() labkit.J {
			r := k.Post("/api/system/status", nil)
			return r.J("time")
		}
		t := time.Now()
		z0 := zone()
		k.Sayf("  POST /api/system/status (a live page read): %s", ms(time.Since(t)))
		if !z0.B() {
			return fmt.Errorf("no time zone read")
		}
		t = time.Now()
		w := k.Post("/api/system/timezone", labkit.M{"offset": "+01:30", "code": "TST"})
		k.Sayf("  write time zone: answered %d in %s", w.Status, ms(time.Since(t)))
		rb := waitFor(90*time.Second, func() any {
			s := k.Do("GET", "/api/collector/snapshot?host="+url.QueryEscape(k.Host), nil)
			if s.Status == 200 && strings.Contains(s.J("data", "system").String(), `"TST"`) {
				return true
			}
			return nil
		}) != nil
		k.Sayf("  write shown on the snapshot: %v after %s", rb, ms(time.Since(t)))
		off := z0.G("zoneOffset").S()
		if !strings.HasPrefix(off, "+") && !strings.HasPrefix(off, "-") {
			off = "+" + off
		}
		t = time.Now()
		back := k.Post("/api/system/timezone", labkit.M{"offset": off, "code": z0.G("zoneCode").S()})
		k.Sayf("  put back: answered %d in %s", back.Status, ms(time.Since(t)))

		// A write while a full read runs: it stops the read (2.112.0).
		go k.Post("/api/collect/now", nil)
		time.Sleep(4 * time.Second)
		t = time.Now()
		w2 := k.Post("/api/system/timezone", labkit.M{"offset": "+01:30", "code": "TST"})
		k.Sayf("  write during a full read: answered %d in %s", w2.Status, ms(time.Since(t)))
		t = time.Now()
		back2 := k.Post("/api/system/timezone", labkit.M{"offset": off, "code": z0.G("zoneCode").S()})
		k.Sayf("  put back: answered %d in %s", back2.Status, ms(time.Since(t)))
		back = back2
		z2 := zone()
		bare := func(j labkit.J) string { return strings.TrimPrefix(j.G("zoneOffset").S(), "+") }
		if !(back.Status == 200 && bare(z2) == bare(z0) && z2.G("zoneCode").S() == z0.G("zoneCode").S()) {
			closing = "NOT RESTORED"
		}
		for _, l := range regexp.MustCompile(`(Read back after a write|Config pull|Write hold|Full read)[^\n]*`).FindAllString(k.App.Output(), -1) {
			k.Say("  log: " + l)
		}
		return nil
	})
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v (1 saved, 2 unsaved)", n)
	}
	return k.Finish(closing, closing == "RESTORED OK", "Read-only, except the time zone set to +01:30 TST and put back; nothing saved.")
}
