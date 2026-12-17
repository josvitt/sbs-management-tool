package collector

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/checks"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/store"
)

// Ports of test/write-hold.test.js and test/trap-refresh.test.js: the loop
// with a fake switch.

func up(map[string]any, *checks.Plan) *Probe {
	u := 100.0
	return &Probe{Reachable: true, Uptime: &u}
}

func target(host string) map[string]any { return map[string]any{"host": host, "port": 161.0} }

func emptyCollect(map[string]any, CollectOpts) (map[string]any, error) {
	return map[string]any{"alerts": []map[string]any{}, "summary": map[string]any{}}, nil
}

func TestWriteHoldSkipsFullCollection(t *testing.T) {
	WriteQuiet, writeWaitMax = 300*time.Millisecond, 2*time.Second
	var mu sync.Mutex
	fulls := 0
	c := New(Deps{Probe: up, Collect: func(t map[string]any, o CollectOpts) (map[string]any, error) {
		mu.Lock()
		fulls++
		mu.Unlock()
		return emptyCollect(t, o)
	}})
	c.Start(false)
	defer c.Stop()
	tg := target("10.0.0.1")
	c.HoldForWrite("10.0.0.1")
	c.mu.Lock()
	held := c.heldForWriteLocked("10.0.0.1", c.Now())
	c.mu.Unlock()
	if !held {
		t.Fatal("not held")
	}
	c.pollOnce(map[string]any{"target": tg}, false)
	if fulls != 0 {
		t.Fatal("a full collection ran during the hold")
	}
	t0 := time.Now()
	c.Nudge(tg)
	if fulls != 1 {
		t.Fatalf("fulls %d after the Refresh", fulls)
	}
	if time.Since(t0) < 200*time.Millisecond {
		t.Fatal("the Refresh did not wait for the hold")
	}
}

func TestWriteWaitsForRunningCollection(t *testing.T) {
	WriteQuiet, writeWaitMax = 300*time.Millisecond, 2*time.Second
	gate := make(chan struct{})
	var collecting sync.Mutex
	state := "idle"
	c := New(Deps{Probe: up, Collect: func(t map[string]any, o CollectOpts) (map[string]any, error) {
		collecting.Lock()
		state = "collecting"
		collecting.Unlock()
		<-gate
		collecting.Lock()
		state = "done"
		collecting.Unlock()
		return emptyCollect(t, o)
	}})
	c.Start(false)
	defer c.Stop()
	polled := make(chan struct{})
	go func() { c.Nudge(target("10.0.0.2")); close(polled) }()
	time.Sleep(50 * time.Millisecond)
	wrote := make(chan struct{})
	go func() { c.HoldForWrite("10.0.0.2"); close(wrote) }()
	select {
	case <-wrote:
		t.Fatal("the write did not wait")
	case <-time.After(80 * time.Millisecond):
	}
	close(gate)
	<-polled
	<-wrote
	collecting.Lock()
	defer collecting.Unlock()
	if state != "done" {
		t.Fatal("the write went ahead before the collection finished")
	}
}

// A write stops a running full read at its next request instead of waiting
// up to writeWaitMax for it: the read is dropped, the last one stays, and
// the read runs again once the write's hold is over.
func TestWriteStopsRunningCollection(t *testing.T) {
	WriteQuiet, writeWaitMax = 300*time.Millisecond, 5*time.Second
	var mu sync.Mutex
	calls := 0
	first := true
	c := New(Deps{Probe: up, Collect: func(tg map[string]any, o CollectOpts) (map[string]any, error) {
		mu.Lock()
		calls++
		slow := !first
		first = false
		mu.Unlock()
		if !slow {
			d, _ := emptyCollect(tg, o)
			d["mark"] = "first"
			return d, nil
		}
		select {
		case <-o.Stop:
			return nil, snmpx.ErrStopped
		case <-time.After(4 * time.Second):
			d, _ := emptyCollect(tg, o)
			d["mark"] = "second"
			return d, nil
		}
	}})
	c.Start(false)
	defer c.Stop()
	tg := target("10.0.0.3")
	c.Nudge(tg) // the first full read
	key := KeyOf(tg)
	c.mu.Lock()
	firstAt := c.state[key].lastFullAt
	c.mu.Unlock()
	polled := make(chan struct{})
	go func() { c.Nudge(tg); close(polled) }()
	time.Sleep(100 * time.Millisecond)
	t0 := time.Now()
	c.HoldForWrite("10.0.0.3")
	if d := time.Since(t0); d > time.Second {
		t.Fatalf("the write waited %v for the read", d)
	}
	<-polled
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.state[key]
	if !st.lastFullAt.Equal(firstAt) {
		t.Fatal("the stopped read counted as a full read")
	}
	if st.lastData["mark"] != "first" || c.snapshots[key].Data["mark"] != "first" {
		t.Fatalf("the last full read was not kept: %v", c.snapshots[key].Data["mark"])
	}
}

func TestWriteStartedHoldsUntilEnd(t *testing.T) {
	WriteQuiet, writeWaitMax = 300*time.Millisecond, 2*time.Second
	c := New(Deps{Probe: up, Collect: emptyCollect})
	c.Start(false)
	defer c.Stop()
	end := c.WriteStarted("10.0.0.5")
	time.Sleep(400 * time.Millisecond)
	held := func() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.heldForWriteLocked("10.0.0.5", c.Now()) }
	if !held() {
		t.Fatal("not held while the route works")
	}
	end()
	end()
	if !held() {
		t.Fatal("the quiet period does not follow the end")
	}
	time.Sleep(350 * time.Millisecond)
	if held() {
		t.Fatal("still held after the quiet period")
	}
}

// startFake is trap-refresh.test.js startCollector: one saved switch, the
// module reads counted.
func startFake(host string, slow time.Duration, probe func(map[string]any, *checks.Plan) *Probe) (*Collector, *[]string, *sync.Mutex) {
	var mu sync.Mutex
	reads := []string{}
	n := 0
	if probe == nil {
		probe = up
	}
	c := New(Deps{
		Probe: probe,
		Collect: func(map[string]any, CollectOpts) (map[string]any, error) {
			mu.Lock()
			n++
			k := n
			mu.Unlock()
			return map[string]any{"collectedAt": strings.Repeat("x", k), "alerts": []map[string]any{}, "summary": map[string]any{},
				"scalars": map[string]map[string]any{"rlClockStatus": {"value": 4}}}, nil
		},
		CollectModules: func(_ map[string]any, keys []string, _ <-chan struct{}) (map[string]any, map[string][]string, error) {
			mu.Lock()
			sorted := append([]string{}, keys...)
			sortStrings(sorted)
			reads = append(reads, strings.Join(sorted, ","))
			count := len(reads)
			mu.Unlock()
			time.Sleep(slow)
			out := map[string]any{}
			for _, k := range keys {
				if k == "system" {
					out[k] = map[string]any{"time": map[string]any{"clock": "synchronizedBySntp", "sntp": map[string]any{"unicast": true, "sinceSyncSec": 5.0}}, "read": count}
				} else {
					out[k] = map[string]any{"ok": true, "read": count}
				}
			}
			return out, nil, nil
		},
		ScalarsFromModules: ScalarsFromModules,
		EveryCycle:         []string{"captures"},
		OnSettings:         []string{"system", "flash"},
		LoadSwitches:       func() []map[string]any { return []map[string]any{{"target": target(host)}} },
	})
	c.Start(false)
	return c, &reads, &mu
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func TestClockTrapReadsOnceForEveryAsker(t *testing.T) {
	targetedDelay, targetedFloor = 200*time.Millisecond, 2*time.Second
	c, reads, mu := startFake("192.0.2.80", 0, nil)
	defer c.Stop()
	first := c.pollOnce(map[string]any{"target": target("192.0.2.80")}, false)
	if first.Data["system"].(map[string]any)["read"] != 1 {
		t.Fatal("the first full read did not read System")
	}
	mu.Lock()
	*reads = (*reads)[:0]
	mu.Unlock()
	var a, b map[string]any
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); a = c.RefreshModules("192.0.2.80", []string{"system"}) }()
	go func() { defer wg.Done(); b = c.RefreshModules("192.0.2.80", []string{"system", "not-a-module"}) }()
	wg.Wait()
	if len(*reads) != 1 || (*reads)[0] != "system" {
		t.Fatalf("reads %v, want one read of system", *reads)
	}
	if a == nil || b == nil || a["at"] != b["at"] {
		t.Fatal("the two askers did not share the read")
	}
	sc := a["scalars"].(map[string]map[string]any)
	if sc["rlClockStatus"]["value"] != 3 {
		t.Fatalf("clock scalar %v", sc["rlClockStatus"])
	}
	var onSnap any
	c.SnapshotJSON("192.0.2.80", func(s *Snapshot) {
		onSnap = s.Data["scalars"].(map[string]map[string]any)["rlClockStatus"]["value"]
	})
	if onSnap != 3 {
		t.Fatal("the Overview clock did not follow on the snapshot")
	}
	again := c.RefreshModules("192.0.2.80", []string{"system"})
	if again["at"] != a["at"] || len(*reads) != 1 {
		t.Fatal("a second ask moments later read again")
	}
}

func TestNothingReadForUnknown(t *testing.T) {
	c, reads, _ := startFake("192.0.2.80", 0, nil)
	defer c.Stop()
	if c.RefreshModules("192.0.2.99", []string{"system"}) != nil || c.RefreshModules("192.0.2.80", []string{"nope"}) != nil ||
		c.RefreshModules("192.0.2.80", nil) != nil {
		t.Fatal("something was answered")
	}
	if len(*reads) != 0 {
		t.Fatal("something was read")
	}
}

func TestSettingsReadAfreshAfterComingBack(t *testing.T) {
	var mu sync.Mutex
	isUp := true
	c, reads, _ := startFake("192.0.2.82", 0, func(tg map[string]any, p *checks.Plan) *Probe {
		mu.Lock()
		defer mu.Unlock()
		if isUp {
			return up(tg, p)
		}
		return &Probe{Error: "timeout"}
	})
	defer c.Stop()
	now := time.Now()
	c.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	entry := map[string]any{"target": target("192.0.2.82")}
	c.pollOnce(entry, false)
	mu.Lock()
	isUp = false
	now = now.Add(6 * time.Minute)
	mu.Unlock()
	c.pollOnce(entry, false)
	mu.Lock()
	isUp = true
	now = now.Add(6 * time.Minute)
	mu.Unlock()
	c.pollOnce(entry, false)
	want := []string{"captures,flash,system", "captures,flash,system"}
	if strings.Join(*reads, "|") != strings.Join(want, "|") {
		t.Fatalf("reads %v, want %v", *reads, want)
	}
}

func TestRestartTrapRunsFullCollection(t *testing.T) {
	targetedDelay, targetedFloor = 100*time.Millisecond, 200*time.Millisecond
	c, reads, _ := startFake("192.0.2.84", 0, nil)
	defer c.Stop()
	c.pollOnce(map[string]any{"target": target("192.0.2.84")}, false)
	r := c.Refresh("192.0.2.84", Parts{Full: true})
	if r == nil || r["full"] != true || r["data"].(map[string]any)["collectedAt"] == nil {
		t.Fatalf("answer %v", r)
	}
	if strings.Join(*reads, "|") != "captures,flash,system|captures,flash,system" {
		t.Fatalf("reads %v", *reads)
	}
}

func TestLinkTrapJoinsRunningRead(t *testing.T) {
	targetedDelay, targetedFloor = 100*time.Millisecond, 200*time.Millisecond
	var mu sync.Mutex
	var collects []string
	c := New(Deps{
		Probe: up,
		Collect: func(_ map[string]any, o CollectOpts) (map[string]any, error) {
			mu.Lock()
			if o.Only != nil {
				collects = append(collects, strings.Join(o.Only, ","))
			} else {
				collects = append(collects, "full")
			}
			mu.Unlock()
			if o.Only != nil {
				time.Sleep(200 * time.Millisecond)
				return map[string]any{"partial": true, "keys": []string{"interfaces", "scalars"},
					"interfaces": []map[string]any{{"index": 1, "up": true}}, "scalars": map[string]map[string]any{"x": {"value": 1}}}, nil
			}
			return map[string]any{"collectedAt": "1", "alerts": []map[string]any{}, "summary": map[string]any{},
				"interfaces": []map[string]any{{"index": 1, "up": false}}, "scalars": map[string]map[string]any{}}, nil
		},
		LoadSwitches: func() []map[string]any { return []map[string]any{{"target": target("192.0.2.83")}} },
	})
	c.Start(false)
	defer c.Stop()
	c.pollOnce(map[string]any{"target": target("192.0.2.83")}, false)
	var a, b map[string]any
	done := make(chan struct{})
	go func() { a = c.Refresh("192.0.2.83", Parts{Tables: []string{"interfaces"}}); close(done) }()
	time.Sleep(200 * time.Millisecond) // the read has started
	b = c.Refresh("192.0.2.83", Parts{Tables: []string{"interfaces"}})
	<-done
	if a == nil || a["at"] != b["at"] {
		t.Fatal("did not join the running read")
	}
	if strings.Join(collects, "|") != "full|interfaces" {
		t.Fatalf("collects %v", collects)
	}
	var upNow any
	c.SnapshotJSON("192.0.2.83", func(s *Snapshot) { upNow = rows(s.Data["interfaces"])[0]["up"] })
	if upNow != true {
		t.Fatal("not on the snapshot")
	}
}

// A targeted read that cannot join the running one starts while it runs:
// each read answers its own callers, and neither loses its record (a nil
// t.running crashed the server, 6 Dec 2026).
func TestOverlappingTargetedReads(t *testing.T) {
	targetedDelay, targetedFloor = 50*time.Millisecond, 50*time.Millisecond
	c := New(Deps{
		Probe: up,
		Collect: func(_ map[string]any, o CollectOpts) (map[string]any, error) {
			if o.Only != nil {
				time.Sleep(300 * time.Millisecond)
				return map[string]any{"partial": true, "keys": o.Only, "interfaces": []map[string]any{{"index": 1, "up": true}}, "vlans": []map[string]any{}}, nil
			}
			return map[string]any{"collectedAt": "1", "alerts": []map[string]any{}, "summary": map[string]any{},
				"interfaces": []map[string]any{{"index": 1, "up": false}}, "scalars": map[string]map[string]any{}}, nil
		},
		LoadSwitches: func() []map[string]any { return []map[string]any{{"target": target("192.0.2.82")}} },
	})
	c.Start(false)
	defer c.Stop()
	c.pollOnce(map[string]any{"target": target("192.0.2.82")}, false)
	var a, b map[string]any
	done := make(chan struct{})
	go func() { a = c.Refresh("192.0.2.82", Parts{Tables: []string{"interfaces"}}); close(done) }()
	time.Sleep(150 * time.Millisecond) // the first read is running
	b = c.Refresh("192.0.2.82", Parts{Tables: []string{"vlans"}})
	<-done
	if a == nil || b == nil {
		t.Fatalf("a read went unanswered: %v %v", a != nil, b != nil)
	}
}

func TestAlertSigAndFan(t *testing.T) {
	if alertSig(map[string]any{"area": "CPU", "message": "CPU at 85.5%"}) != alertSig(map[string]any{"area": "CPU", "message": "CPU at 86%"}) {
		t.Fatal("numbers are not blanked")
	}
	fans := map[string]any{"fans": []map[string]any{
		{"rlEnvMonFanState": map[string]any{"value": 1, "display": "normal"}},
		{"rlEnvMonFanState": map[string]any{"value": 5, "display": "notPresent"}},
		{"rlEnvMonFanState": map[string]any{"value": 3, "display": "critical"}},
	}}
	if f := fanStateCode(fans); f == nil || *f != 3 {
		t.Fatal("worst fan state")
	}
	if intervalFor(map[string]any{"interval": 1.0}) != minInterval || intervalFor(map[string]any{}) != DefaultInterval {
		t.Fatal("interval clamp")
	}
}

// A switch forgotten and saved again while its tick runs is polled by one
// chain of ticks, not two: the old chain ends when it sees its schedule
// was replaced.
func TestReAddedDuringPollKeepsOneChain(t *testing.T) {
	oldProbe, oldInitial, oldPace := MetricProbe, InitialDelay, SwitchPace
	MetricProbe, InitialDelay, SwitchPace = 40*time.Millisecond, 10*time.Millisecond, 10*time.Millisecond
	defer func() { MetricProbe, InitialDelay, SwitchPace = oldProbe, oldInitial, oldPace }()
	const host = "192.0.2.90"
	var mu sync.Mutex
	saved := true
	probes := 0
	release := make(chan struct{})
	first := make(chan struct{})
	c := New(Deps{
		Probe: func(tg map[string]any, p *checks.Plan) *Probe {
			mu.Lock()
			probes++
			n := probes
			mu.Unlock()
			if n == 1 {
				close(first)
				<-release
			}
			return up(tg, p)
		},
		Collect: emptyCollect,
		LoadSwitches: func() []map[string]any {
			mu.Lock()
			defer mu.Unlock()
			if !saved {
				return nil
			}
			return []map[string]any{{"target": target(host)}}
		},
	})
	c.Start(true)
	defer c.Stop()
	<-first
	mu.Lock()
	saved = false
	mu.Unlock()
	c.Reload()
	mu.Lock()
	saved = true
	mu.Unlock()
	c.Reload()
	close(release)
	time.Sleep(1200 * time.Millisecond) // the new schedule's first tick is 800 ms out
	mu.Lock()
	before := probes
	mu.Unlock()
	time.Sleep(800 * time.Millisecond)
	mu.Lock()
	n := probes - before
	mu.Unlock()
	// One chain probes about 20 times in 800 ms at 40 ms; two chains about 40.
	if n > 28 {
		t.Fatalf("%d probes in 800 ms: the switch is polled by two chains", n)
	}
	if n < 5 {
		t.Fatalf("%d probes in 800 ms: the switch stopped being polled", n)
	}
}

// Two saved entries for one switch: the collector uses the first, as the
// page does (GET /api/state's keepable).
func TestDuplicateEntryFirstWins(t *testing.T) {
	c := New(Deps{LoadSwitches: func() []map[string]any {
		return []map[string]any{{"target": target("192.0.2.91"), "id": "a"}, {"target": target("192.0.2.91"), "id": "b"}}
	}})
	order, m := c.entries()
	if len(order) != 1 || m[order[0]]["id"] != "a" {
		t.Fatalf("order %v, entry %v", order, m[order[0]])
	}
}

// A write never waits for the background config pull: the pull is dropped
// the moment the write asks for the switch, and is owed again afterwards.
func TestWriteDropsBackgroundConfigPull(t *testing.T) {
	WriteQuiet, writeWaitMax = 300*time.Millisecond, 5*time.Second
	pulling := make(chan struct{}, 4)
	var mu sync.Mutex
	pulls := 0
	c := New(Deps{Probe: up, Collect: emptyCollect,
		FetchConfig: func(_ map[string]any, giveUp <-chan struct{}) (string, any, error) {
			mu.Lock()
			pulls++
			n := pulls
			mu.Unlock()
			if n > 1 {
				return "hostname lab\n", nil, nil
			}
			pulling <- struct{}{}
			// A file that never comes: only giving up ends the wait.
			<-giveUp
			return "", nil, ErrPullDropped
		}})
	c.Start(false)
	defer c.Stop()
	host := "10.0.0.9"
	polled := make(chan struct{})
	go func() { c.Nudge(target(host)); close(polled) }()
	select {
	case <-pulling:
	case <-time.After(2 * time.Second):
		t.Fatal("the first full read did not pull the configuration")
	}
	t0 := time.Now()
	c.HoldForWrite(host)
	if d := time.Since(t0); d > time.Second {
		t.Fatalf("the write waited %v behind the background config pull", d)
	}
	<-polled
	c.mu.Lock()
	owed := len(c.state) == 1
	for _, st := range c.state {
		owed = owed && st.configTripPending && st.lastConfigPullAt.IsZero()
	}
	left := len(c.pulls)
	c.mu.Unlock()
	if !owed {
		t.Fatal("the dropped pull is not owed again")
	}
	if left != 0 {
		t.Fatal("the dropped pull is still listed as running")
	}
	// Once the write has settled, the next full read pulls again.
	time.Sleep(WriteQuiet + 50*time.Millisecond)
	c.Nudge(target(host))
	mu.Lock()
	defer mu.Unlock()
	if pulls != 2 {
		t.Fatalf("config pulls %d, want 2 (the dropped one, then its retry)", pulls)
	}
}

// What the first judgement since the app started finds was already there:
// its raised alerts are marked initial, later ones are not.
func TestFirstJudgementMarksAlertsInitial(t *testing.T) {
	ev := store.NewEvents(t.TempDir())
	var got []store.Obj
	ev.OnRecord = func(_ string, e store.Obj) { got = append(got, e) }
	c := New(Deps{Events: ev})
	st := freshState()
	psu := map[string]any{"severity": "critical", "area": "Power", "message": "PSU 1: critical"}
	fan := map[string]any{"severity": "critical", "area": "Cooling", "message": "Fan 1: critical"}
	c.diffAlerts("h", st, map[string]any{"alerts": []map[string]any{psu}})
	c.diffAlerts("h", st, map[string]any{"alerts": []map[string]any{psu, fan}})
	c.diffAlerts("h", st, map[string]any{"alerts": []map[string]any{fan}})
	initial := func(e store.Obj) bool {
		for _, f := range e {
			if f.K == "initial" {
				return f.V == true
			}
		}
		return false
	}
	if len(got) != 3 || !initial(got[0]) || initial(got[1]) || initial(got[2]) {
		t.Fatalf("%v", got)
	}
}
