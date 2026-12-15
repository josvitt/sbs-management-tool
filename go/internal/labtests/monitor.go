package labtests

import (
	"errors"
	"net"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// Loopback detection, jumbo frames, RMON and sFlow, through the app's
// routes, each read back over SNMP and in the switch's running
// configuration (over TFTP), then put back. RMON rows and sFlow collectors
// left over are removed by merging "no ..." lines into running. Nothing is
// saved to startup.
func init() {
	register(Test{Name: "monitor", Run: runMonitor})
}

var monitorArea = regexp.MustCompile(`loopback-detection|jumbo|^\s*rmon\b|sflow`)

// areaLines are the running lines of these areas, an interface's own lines
// as "<interface> > <line>".
func areaLines(text string) []string {
	out := []string{}
	block := ""
	for _, l := range strings.Split(text, "\n") {
		if l != "" && l[0] != ' ' && l[0] != '\t' {
			block = strings.TrimSpace(l)
		}
		if monitorArea.MatchString(l) {
			indented := l != "" && (l[0] == ' ' || l[0] == '\t')
			if indented && block != "" {
				out = append(out, block+" > "+strings.TrimSpace(l))
			} else {
				out = append(out, strings.TrimSpace(l))
			}
		}
	}
	return out
}

func tftpPortFree() bool {
	port := labkit.TftpPortFromEnv()
	if port == 0 {
		port = 69
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		return !strings.Contains(err.Error(), "address already in use")
	}
	c.Close()
	return true
}

func runMonitor(k *labkit.Kit, a Args) int {
	const p = 4
	ps := itoa(p)
	lbd, jumbo := vendor+".127", vendor+".91"
	rmon := "1.3.6.1.2.1.16"
	al, ev := rmon+".3.1.1", rmon+".9.1.1"
	sf := "1.3.6.1.4.1.14706.1.1"
	rcvr := sf + ".4.1"
	key := "11.1.3.6.1.2.1.2.2.1.1." + ps + ".1"
	k.RefuseIfAppRunning("it holds the TFTP port")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	spec := labkit.Spec{
		Objects: []string{lbd + ".1.0", lbd + ".2.0", lbd + ".3.0", lbd + ".4.1.1." + ps, jumbo + ".2.0",
			sf + ".5.1.3." + key, sf + ".5.1.4." + key, sf + ".5.1.5." + key, sf + ".6.1.3." + key, sf + ".6.1.4." + key},
		Tables: []string{rmon + ".2.1.1", al, ev, rcvr},
	}
	if !tftpPortFree() {
		k.Say("Another program on this PC holds UDP port 69 (TFTP). Close it, then run this again. Nothing was changed.")
		return k.Finish("", false, "-")
	}
	// A copy that stalls (the TFTP port taken, say) keeps the switch busy
	// for a while, and it answers ResourceUnavailable to writes until it
	// gives up, so wait between tries and never go on with a running read
	// that failed.
	running := func() (string, error) {
		var last error
		for i := 0; i < 4; i++ {
			t, err := k.FetchConfig("running", 30*time.Second)
			if err == nil {
				return t, nil
			}
			last = err
			k.Say("  reading running stalled (" + err.Error() + "); again in 15 s")
			labkit.Wait(15 * time.Second)
		}
		return "", errors.New("could not read the running configuration: " + last.Error())
	}
	area := func() []string {
		t, err := running()
		if err != nil {
			panic(err)
		}
		return areaLines(t)
	}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	run0, err := running()
	if err != nil {
		k.Say("Stopped before any change: " + err.Error() + ". Nothing was changed.")
		return k.Finish("", false, "-")
	}
	area0 := areaLines(run0)
	k.Say("running, these areas: " + labkit.JSON(area0))
	has := func(lines []string, f func(string) bool) bool {
		for _, l := range lines {
			if f(l) {
				return true
			}
		}
		return false
	}
	byIf := func(l labkit.J) labkit.J {
		x, _ := l.Find(func(r labkit.J) bool { return r.G("ifIndex").I() == p })
		return x
	}

	ports0 := k.Post("/api/ports/status", nil)
	if !k.Check("read the port features", ports0.HTTPOK && ports0.J("loopback").B() && ports0.J("jumbo").B(), ports0.Error()) {
		return k.Finish("", true, "")
	}
	lb := ports0.J("loopback")
	var onPorts []any
	for _, x := range lb.G("ports").L() {
		if x.G("on").B() {
			onPorts = append(onPorts, x.G("ifIndex").V)
		}
	}
	lbShow := labkit.M{}
	for _, kk := range lb.Keys() {
		lbShow[kk] = lb.G(kk).V
	}
	lbShow["ports"] = onPorts
	k.Say("  loopback " + labkit.JSON(lbShow) + "; jumbo " + ports0.J("jumbo").String())
	mon0 := k.Post("/api/monitor/status", nil)
	if !k.Check("read RMON and sFlow", mon0.HTTPOK && mon0.J("rmon").B() && mon0.J("sflow").B(), mon0.Error()) {
		return k.Finish("", true, "")
	}
	owned := 0
	for _, r := range mon0.J("sflow", "receivers").L() {
		if r.G("owner").B() {
			owned++
		}
	}
	k.Say("  rmon: " + itoa(mon0.J("rmon", "alarms").Len()) + " alarm(s), " + itoa(mon0.J("rmon", "events").Len()) + " event(s), " +
		itoa(mon0.J("rmon", "history").Len()) + " history row(s); sflow: " + itoa(owned) + " collector(s) in use of " + itoa(mon0.J("sflow", "receivers").Len()))

	// ---- 1. loopback detection
	k.Section("loopback detection", func() error {
		iv := lb.G("intervalSec").I()
		want := 45
		if iv == 45 {
			want = 50
		}
		r1 := k.Post("/api/ports/loopback", labkit.M{"intervalSec": want})
		k.Check("interval set to "+itoa(want)+" s", r1.HTTPOK && r1.J("intervalSec").Eq(want), r1.Error())
		k.Check("running shows the interval", has(area(), func(l string) bool { return l == "loopback-detection interval "+itoa(want) }))
		r2 := k.Post("/api/ports/loopback", labkit.M{"intervalSec": lb.G("intervalSec").V})
		k.Check("interval put back", r2.HTTPOK && r2.J("intervalSec").Eq(lb.G("intervalSec").V), r2.Error())
		p0 := byIf(lb.G("ports")).G("on").B()
		r3 := k.Post("/api/ports/loopback/port", labkit.M{"ifIndex": p, "on": !p0})
		s3 := k.Post("/api/ports/status", nil)
		k.Check("gi1/0/"+ps+" "+onOff(!p0), r3.HTTPOK && byIf(s3.J("loopback", "ports")).G("on").Eq(!p0), r3.Error())
		others := 0
		for _, x := range lb.G("ports").L() {
			if x.G("on").B() && x.G("ifIndex").I() != p {
				others++
			}
		}
		if lb.G("enabled").IsFalse() && others == 0 {
			if !p0 {
				k.Post("/api/ports/loopback/port", labkit.M{"ifIndex": p, "on": true})
			}
			r4 := k.Post("/api/ports/loopback", labkit.M{"on": true})
			labkit.Wait(6 * time.Second)
			s4 := k.Post("/api/ports/status", nil)
			d := r4.Error()
			if d == "" {
				d = "gi1/0/" + ps + " " + byIf(s4.J("loopback", "ports")).G("state").S()
			}
			k.Check("switch-wide on (only gi1/0/"+ps+" watched)", r4.HTTPOK && s4.J("loopback", "enabled").IsTrue(), d)
			r5 := k.Post("/api/ports/loopback", labkit.M{"on": false})
			k.Check("switch-wide back off", r5.HTTPOK && r5.J("on").IsFalse(), r5.Error())
		} else if lb.G("enabled").B() {
			k.Say("  switch-wide test skipped: detection is already on")
		} else {
			k.Say("  switch-wide test skipped: " + itoa(others) + " other port(s) have detection on")
		}
		r6 := k.Post("/api/ports/loopback/port", labkit.M{"ifIndex": p, "on": p0})
		k.Check("gi1/0/"+ps+" put back", r6.HTTPOK, r6.Error())
		return nil
	})

	// ---- 2. jumbo frames
	k.Section("jumbo frames", func() error {
		j := ports0.J("jumbo")
		ar := j.G("afterRestart").B()
		r1 := k.Post("/api/ports/jumbo", labkit.M{"on": !ar})
		k.Check("after restart "+onOff(!ar), r1.HTTPOK && r1.J("afterRestart").Eq(!ar) && r1.J("now").Eq(j.G("now").V), detail(r1))
		lines := area()
		var jl []string
		for _, l := range lines {
			if strings.Contains(l, "jumbo") {
				jl = append(jl, l)
			}
		}
		k.Check("running follows it at once", has(lines, func(l string) bool { return l == "port jumbo-frame" }) == !ar, labkit.JSON(jl))
		r2 := k.Post("/api/ports/jumbo", labkit.M{"on": ar})
		k.Check("put back", r2.HTTPOK && r2.J("afterRestart").Eq(ar) && !r2.J("restartNeeded").B() == j.G("afterRestart").Eq(j.G("now").V), r2.Error())
		return nil
	})

	// ---- 3. RMON
	k.Section("RMON alarm", func() error {
		r1 := k.Post("/api/monitor/alarm/add", labkit.M{"variable": "ifInErrors." + ps, "intervalSec": 60, "sampleType": "delta", "rising": 1000, "falling": 10,
			"action": "log", "description": "sbst receive errors"})
		d := r1.Error()
		if d == "" {
			d = r1.J("via").String()
		}
		if !k.Check("alarm added", r1.HTTPOK && r1.J("index").B(), d) {
			return nil
		}
		idx := r1.J("index")
		k.Say("  via " + r1.J("via").String())
		s1 := k.Post("/api/monitor/status", nil)
		al, _ := s1.J("rmon", "alarms").Find(func(x labkit.J) bool { return x.G("index").Eq(idx.V) })
		e, _ := s1.J("rmon", "events").Find(func(x labkit.J) bool { return x.G("index").Eq(idx.V) })
		k.Check("alarm and event read back", al.G("status").S() == "valid" && al.G("variableName").S() == "ifInErrors" && al.G("risingEvent").Eq(idx.V) &&
			e.G("type").S() == "log" && e.G("description").S() == "sbst receive errors", labkit.JSON(labkit.M{"a": al.V, "e": e.V}))
		lines := area()
		var rl []string
		for _, l := range lines {
			if strings.Contains(l, "rmon") {
				rl = append(rl, l)
			}
		}
		k.Say("  running: " + labkit.JSON(rl))
		k.Check("running lists the alarm and its event by number",
			has(lines, func(l string) bool { return strings.HasPrefix(l, "rmon alarm "+idx.S()+" ") }) && has(lines, func(l string) bool { return strings.HasPrefix(l, "rmon event "+idx.S()+" ") }))
		r2 := k.Post("/api/monitor/alarm/remove", labkit.M{"index": idx.V})
		s2 := k.Post("/api/monitor/status", nil)
		same := func(x labkit.J) bool { return x.G("index").Eq(idx.V) }
		k.Check("alarm and its event removed", r2.HTTPOK && !s2.J("rmon", "alarms").Some(same) && !s2.J("rmon", "events").Some(same), r2.Error())
		return nil
	})
	k.Section("RMON port history", func() error {
		r1 := k.Post("/api/monitor/history/add", labkit.M{"ifIndex": p, "intervalSec": 30, "buckets": 5})
		if !k.Check("history added", r1.HTTPOK && r1.J("index").B(), r1.Error()) {
			return nil
		}
		idx := r1.J("index")
		k.Say("  index " + idx.S() + " via " + r1.J("via").S())
		var lines []string
		for _, l := range area() {
			if strings.Contains(l, "rmon collection") {
				lines = append(lines, l)
			}
		}
		k.Say("  running: " + labkit.JSON(lines))
		// The switch lists a history row made over SNMP under its interface
		// without its number (SWITCH-NOTES, RMON); the row is found by its owner.
		k.Check("running lists the history under gi1/0/"+ps, has(lines, func(l string) bool {
			return strings.HasPrefix(l, "interface GigabitEthernet1/0/"+ps+" > rmon collection stats") && strings.Contains(l, "owner sbs-management-tool")
		}), labkit.JSON(lines))
		k.Say("  waiting 35 s for a sample")
		labkit.Wait(35 * time.Second)
		smp := k.Post("/api/monitor/history/samples", labkit.M{"index": idx.V})
		d := smp.Error()
		if d == "" {
			d = itoa(smp.J("samples").Len()) + " sample(s); newest " + smp.J("samples", "0").String()
		}
		k.Check("its samples read", smp.HTTPOK && smp.J("samples").IsArr(), d)
		r2 := k.Post("/api/monitor/history/remove", labkit.M{"index": idx.V})
		s2 := k.Post("/api/monitor/status", nil)
		k.Check("history removed", r2.HTTPOK && !s2.J("rmon", "history").Some(func(x labkit.J) bool { return x.G("index").Eq(idx.V) }), r2.Error())
		return nil
	})

	// ---- 4. sFlow
	k.Section("sFlow", func() error {
		var free []labkit.J
		for _, r := range mon0.J("sflow", "receivers").L() {
			if !r.G("owner").B() {
				free = append(free, r)
			}
		}
		if !k.Check("a free collector row", len(free) > 0) {
			return nil
		}
		idx := free[len(free)-1].G("index")
		r1 := k.Post("/api/monitor/sflow/receiver", labkit.M{"index": idx.V, "address": "192.0.2.60", "port": 6343, "maxDatagram": 1400})
		d := r1.Error()
		if d == "" {
			d = "via " + via(r1)
		}
		k.Check("collector "+idx.S()+" set", r1.HTTPOK && r1.J("address").S() == "192.0.2.60", d)
		r2 := k.Post("/api/monitor/sflow/port", labkit.M{"ifIndexes": []any{p}, "receiver": idx.V, "rate": 4096, "intervalSec": 30, "headerSize": 96})
		s2 := k.Post("/api/monitor/status", nil)
		fsx, cpx := byIf(s2.J("sflow", "samplers")), byIf(s2.J("sflow", "pollers"))
		d = r2.Error()
		if d == "" {
			d = labkit.JSON(labkit.M{"fsx": fsx.V, "cpx": cpx.V})
		}
		k.Check("gi1/0/"+ps+" samples to it", r2.HTTPOK && fsx.G("receiver").Eq(idx.V) && fsx.G("rate").Eq(4096) && fsx.G("headerSize").Eq(96) && cpx.G("receiver").Eq(idx.V) && cpx.G("intervalSec").Eq(30), d)
		lines := area()
		var sl []string
		sampling := 0
		for _, l := range lines {
			if strings.Contains(l, "sflow") {
				sl = append(sl, l)
			}
			if regexp.MustCompile(`sflow (flow|counters)-sampling`).MatchString(l) {
				sampling++
			}
		}
		k.Say("  running: " + labkit.JSON(sl))
		k.Check("running lists the collector and the sampling", has(lines, func(l string) bool { return strings.HasPrefix(l, "sflow receiver "+idx.S()+" 192.0.2.60") }) && sampling == 2)
		r3 := k.Post("/api/monitor/sflow/port/stop", labkit.M{"ifIndex": p})
		k.Check("sampling stopped", r3.HTTPOK, r3.Error())
		r4 := k.Post("/api/monitor/sflow/receiver/remove", labkit.M{"index": idx.V})
		d = r4.Error()
		if d == "" {
			d = "via " + via(r4)
		}
		k.Check("collector removed over SNMP", r4.HTTPOK, d)
		var after []string
		for _, l := range area() {
			if strings.Contains(l, "sflow") {
				after = append(after, l)
			}
		}
		k.Check("running no longer lists them", !has(after, func(l string) bool { return regexp.MustCompile(`192\.0\.2\.60|sampling`).MatchString(l) }), labkit.JSON(after))
		return nil
	})

	// ---- put back
	k.Say("---- put back")
	area1, err := func() (l []string, err error) {
		defer func() {
			if r := recover(); r != nil {
				err = errors.New(labkit.Str(r))
			}
		}()
		return area(), nil
	}()
	if err != nil {
		k.Check("read running to put back", false, err.Error())
		return k.Finish("NOT RESTORED", false, "")
	}
	in0 := map[string]bool{}
	for _, l := range area0 {
		in0[l] = true
	}
	var extra []string
	for _, l := range area1 {
		if !in0[l] {
			extra = append(extra, l)
		}
	}
	if len(extra) > 0 {
		k.Say("  left over: " + labkit.JSON(extra))
		var cli []string
		reA, reE, reR := regexp.MustCompile(`^rmon alarm (\d+)`), regexp.MustCompile(`^rmon event (\d+)`), regexp.MustCompile(`^sflow receiver (\d+)`)
		reH := regexp.MustCompile(`> rmon collection stats (\d+)`)
		for _, l := range extra {
			if m := reA.FindStringSubmatch(l); m != nil {
				cli = append(cli, "no rmon alarm "+m[1])
			} else if m := reE.FindStringSubmatch(l); m != nil {
				cli = append(cli, "no rmon event "+m[1])
			} else if m := reR.FindStringSubmatch(l); m != nil {
				cli = append(cli, "no sflow receiver "+m[1])
			} else if strings.Contains(l, "> sflow flow-sampling") {
				cli = append(cli, "interface gi1/0/"+ps+"\nno sflow flow-sampling\nexit")
			} else if strings.Contains(l, "> sflow counters-sampling") {
				cli = append(cli, "interface gi1/0/"+ps+"\nno sflow counters-sampling\nexit")
			} else if m := reH.FindStringSubmatch(l); m != nil {
				cli = append(cli, "interface gi1/0/"+ps+"\nno rmon collection stats "+m[1]+"\nexit")
			}
		}
		// Alarms before the events they point at; sampling before its collector.
		first := regexp.MustCompile(`alarm|sampling`)
		sort.SliceStable(cli, func(i, j int) bool { return first.MatchString(cli[i]) && !first.MatchString(cli[j]) })
		if len(cli) > 0 {
			text := strings.Join(cli, "\n")
			if err := k.MergeRunning(text); err != nil {
				k.Say("  clean-up by CLI failed: " + err.Error())
			} else {
				k.Say("  clean-up by CLI: " + labkit.JSON(text))
			}
			if t, err := running(); err == nil {
				area1 = areaLines(t)
			}
		}
	}
	after, _ := k.Snapshot(spec)
	// RMON rows and collectors go by CLI above; single settings are set back exactly.
	var putBack []string
	for _, d := range labkit.Differences(before, after) {
		o, _, _ := strings.Cut(d, ":")
		if _, ok := before[o]; ok && !strings.HasPrefix(o, rmon+".") && !strings.HasPrefix(o, rcvr+".") {
			putBack = append(putBack, o)
		}
	}
	if len(putBack) > 0 {
		if refused := k.PutBack(before, putBack...); len(refused) > 0 {
			k.Say("  put-back refused: " + strings.Join(refused, "; "))
		}
	}
	// Values that move by themselves: an alarm's last sample, an event's
	// last time sent, a collector's remaining time.
	moving := []string{al + ".5.", ev + ".5.", rcvr + ".3."}
	now, _ := k.Snapshot(spec)
	var final []string
	for _, d := range labkit.Differences(before, now) {
		skip := false
		for _, m := range moving {
			if strings.HasPrefix(d, m) {
				skip = true
			}
		}
		if !skip {
			final = append(final, d)
		}
	}
	// The single values were set back after area1 was read, so read running again.
	if len(putBack) > 0 {
		if t, err := running(); err == nil {
			area1 = areaLines(t)
		}
	}
	areaSame := labkit.JSON(area1) == labkit.JSON(area0)
	k.Check("every value read as it did before", len(final) == 0, strings.Join(final, " | "))
	k.Check("the running configuration of these areas is as before", areaSame, labkit.JSON(area1))
	if len(final) == 0 && areaSame {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", true, "")
}
