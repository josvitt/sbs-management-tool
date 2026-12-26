// Package collector is collector.js: the server's own heartbeat. On a
// wall-clock cadence it probes every saved switch (reachability, reboot,
// the saved flag, a metric sample), runs the full Health collection and the
// server-side panels when a switch's interval is due, and keeps the latest
// snapshot per switch, the metric history and the event log. A browser
// views what it collected; it never drives it.
//
// Everything that touches a switch, the vault or the disk is in Deps, so
// the loop is testable without a switch. Writes hold a switch's full
// collection (HoldForWrite, WriteStarted) as in Node.
package collector

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/checks"
	"github.com/josvitt/sbs-management-tool/go/internal/health"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/store"
)

func envMs(name string, def float64) time.Duration {
	if n, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil && n != 0 && !math.IsNaN(n) {
		return time.Duration(n * float64(time.Millisecond))
	}
	return time.Duration(def * float64(time.Millisecond))
}

// The cadences and holds of collector.js, with the same environment names.
var (
	MetricProbe      = envMs("METRIC_PROBE_MS", 30000)
	DefaultInterval  = envMs("COLLECT_INTERVAL_MS", 300000)
	minInterval      = 5 * time.Second
	maxInterval      = time.Hour
	SwitchPace       = envMs("COLLECT_PACE_MS", 1500)
	configPullMinGap = envMs("CONFIG_PULL_MIN_GAP_MS", 60000)
	InitialDelay     = envMs("COLLECT_INITIAL_DELAY_MS", 3000)
	settingsMaxAge   = envMs("SETTINGS_MAX_AGE_MS", 3600000)
	WriteQuiet       = envMs("WRITE_QUIET_MS", 15000)
	writeWaitMax     = envMs("WRITE_WAIT_MAX_MS", 30000)
	writeActiveMax   = envMs("WRITE_ACTIVE_MAX_MS", 30*60000)
	targetedDelay    = envMs("TRAP_REFRESH_DELAY_MS", 1500)
	targetedFloor    = envMs("TRAP_REFRESH_FLOOR_MS", 10000)
)

// probeAgainAfter: how long after a failed probe a switch that was answering
// is probed again, before it is called down.
var probeAgainAfter = 5 * time.Second

const targetedPortsMax = 8

// CollectOpts are a collection's options (collectHealthFor opts).
type CollectOpts struct {
	Only      []string
	OnlyPorts []int
	Known     map[string]any
	Reuse     map[string]any
	// Stop, closed, ends the collection at its next request: a write has
	// started (HoldForWrite). The collection then answers snmpx.ErrStopped.
	Stop <-chan struct{}
}

// Deps is what the collector is given.
type Deps struct {
	Probe        func(target map[string]any, plan *checks.Plan) *Probe
	Plan         func() *checks.Plan // nil: no Health checks module
	BuildAlerts  func(h map[string]any) []map[string]any
	Place        func(full, fresh []map[string]any, plan checks.Plan) []map[string]any
	Collect      func(target map[string]any, o CollectOpts) (map[string]any, error)
	RequestsSent func(host string, port int) int
	ReadPorts    func(target map[string]any, ifIndexes []int) (map[string]any, error)
	LoadSwitches func() []map[string]any
	// FetchConfig pulls the running configuration (the config change gate)
	// and stores it in the config history: its text and the stored version's
	// id (nil when it matched the newest). reason is why it is pulled, as the
	// history keeps it (confighist). nil when there is no TFTP receiver.
	// giveUp closes when a write to the switch starts: the pull stops at
	// once and answers ErrPullDropped, so the write never waits for it.
	FetchConfig    func(target map[string]any, reason string, giveUp <-chan struct{}) (text string, version any, err error)
	SettingsTables []string
	EveryCycle     []string
	OnSettings     []string
	// CollectModules reads the server-side panels named; stop (nil: never)
	// ends it early, and then it answers snmpx.ErrStopped.
	CollectModules func(target map[string]any, keys []string, stop <-chan struct{}) (map[string]any, map[string][]string, error)
	// ReadBack is one GET of what a write set, each answer described; ColumnOf
	// the MIB column of an OID. A module whose last read touched a written
	// column is read again.
	ReadBack           func(target map[string]any, oids []string) ([]map[string]any, error)
	ColumnOf           func(oid string) string
	ScalarsFromModules func(got map[string]any) map[string]any
	History            *store.History
	PortHistory        *store.PortHistory // each port's traffic, from every full read (nil: none)
	Events             *store.Events
	// SaveLast keeps a switch's last full read (JSON) on disk, so the page
	// has something to show at once after a restart; nil JSON deletes it.
	// LoadLast is what was kept and when (nil: nothing). Both may be nil.
	// Both are keyed by KeyOf (host:port).
	SaveLast func(key string, at time.Time, js []byte)
	LoadLast func(key string) (js []byte, at time.Time)
}

// swState is a switch's change-detection state (freshState).
type swState struct {
	reachable         *bool
	sysUpTime         *float64
	lastConfigEqual   *bool
	configHash        string
	configHashAt      time.Time // when configHash was pulled
	configRebooted    bool      // restarted since then
	lastConfigPullAt  time.Time
	configTripPending bool
	alertSigs         []sigAlert
	judged            bool // alerts judged once since the app started
	lastFullAt        time.Time
	lastData          map[string]any
	// restored is the last full read kept on disk, shown until this run's
	// first full read; never read back into or merged (display only).
	restored        map[string]any
	settingsGen     int
	settingsReadGen int
	lastSettingsAt  time.Time
	fullAlerts      []map[string]any
	errBase         *errBase
	stpHist         []health.CountSample // topology change counts this tick read (health.StpRecent)
	checks          map[string]any
	checksSig       string
	moduleCols      map[string][]string
}

type sigAlert struct {
	sig string
	a   map[string]any
}

type errBase struct {
	at time.Time
	m  map[string]float64
}

func freshState() *swState { return &swState{settingsGen: 1, moduleCols: map[string][]string{}} }

// Snapshot is the latest of one switch.
type Snapshot struct {
	At     int64
	Host   string
	Target map[string]any
	Error  *string
	Data   map[string]any
	Probe  *Probe
	Checks map[string]any
}

// Public is the snapshot as it leaves the server: the target without its
// secrets (redactTarget).
func (s *Snapshot) Public() map[string]any {
	out := map[string]any{"at": s.At, "host": s.Host, "target": RedactTarget(s.Target)}
	if s.Error != nil {
		out["error"] = *s.Error
	}
	if s.Data != nil {
		out["data"] = s.Data
	}
	if s.Probe != nil {
		out["probe"] = s.Probe.JSON()
	}
	if s.Checks != nil {
		out["checks"] = s.Checks
	}
	return out
}

// RedactTarget is redactTarget.
func RedactTarget(t map[string]any) map[string]any {
	c := map[string]any{}
	for k, v := range t {
		c[k] = v
	}
	if reads.Truthy(c["community"]) {
		c["community"] = "[REDACTED]"
	}
	if v3, ok := c["v3"].(map[string]any); ok {
		n := map[string]any{}
		for k, v := range v3 {
			n[k] = v
		}
		if reads.Truthy(n["authKey"]) {
			n["authKey"] = "[REDACTED]"
		}
		if reads.Truthy(n["privKey"]) {
			n["privKey"] = "[REDACTED]"
		}
		c["v3"] = n
	}
	return c
}

type flight struct{ done chan struct{} }

// ErrPullDropped is Deps.FetchConfig's answer when its giveUp closed.
var ErrPullDropped = errors.New("config pull dropped for a write")

type writeMark struct{ at time.Time }

// Collector is one server's collector.
type Collector struct {
	d       Deps
	mu      sync.Mutex
	running bool

	timers   map[string]*schedule
	inflight map[string]*flight
	// pulls: the background config pull running on a host, as the channel
	// that drops it when closed (HoldForWrite).
	pulls map[string]chan struct{}
	// stops: the channel each host's running collection ends on, closed by
	// HoldForWrite so a write never waits for a long read.
	stops map[string]chan struct{}

	snapOrder []string
	snapshots map[string]*Snapshot
	state     map[string]*swState

	pendingConfigHosts map[string]bool
	writeHolds         map[string]time.Time
	// lastWriteAt: when the app last wrote to each switch. A running
	// config that changed with no write of ours since the last pull was
	// changed by someone else (maybeConfigDiff).
	lastWriteAt map[string]time.Time
	// changedAt: when the app last changed a setting of each switch
	// (NoteChange). A copy or a save holds the switch as a write does and
	// changes none, so a version's reason goes by this one.
	changedAt map[string]time.Time
	// rereadSettings re-reads every setting of host now (a test replaces it).
	rereadSettings func(host string)
	activeWrites   map[string]map[*writeMark]bool
	targeted       map[string]*targetedRead
	readbacks      map[string]*readBack

	// Now is the clock (tests set it).
	Now func() time.Time
}

// New makes a collector; Start runs it.
func New(d Deps) *Collector {
	c := &Collector{
		d: d, timers: map[string]*schedule{}, inflight: map[string]*flight{}, pulls: map[string]chan struct{}{}, stops: map[string]chan struct{}{},
		snapshots: map[string]*Snapshot{}, state: map[string]*swState{},
		pendingConfigHosts: map[string]bool{}, writeHolds: map[string]time.Time{}, lastWriteAt: map[string]time.Time{}, changedAt: map[string]time.Time{},
		activeWrites: map[string]map[*writeMark]bool{}, targeted: map[string]*targetedRead{}, readbacks: map[string]*readBack{},
		Now: time.Now,
	}
	c.rereadSettings = func(host string) {
		c.Refresh(host, Parts{Modules: append([]string{}, d.OnSettings...), Tables: append([]string{}, d.SettingsTables...)})
	}
	return c
}

func targetPort(t map[string]any) string {
	if p, ok := t["port"]; ok && reads.Truthy(p) {
		return reads.String(p)
	}
	return "161"
}

// KeyOf is keyOf: host:port.
func KeyOf(t map[string]any) string { return reads.String(t["host"]) + ":" + targetPort(t) }

func hostOfKey(key string) string { return key[:max(0, strings.LastIndex(key, ":"))] }

func hostOf(t map[string]any) string {
	h, _ := t["host"].(string)
	return h
}

func logf(format string, args ...any) { log.Printf("[collector] "+format, args...) }

func (c *Collector) setSnapshot(key string, s *Snapshot) {
	if _, ok := c.snapshots[key]; !ok {
		c.snapOrder = append(c.snapOrder, key)
	}
	c.snapshots[key] = s
}

func (c *Collector) deleteSnapshot(key string) {
	if _, ok := c.snapshots[key]; !ok {
		return
	}
	delete(c.snapshots, key)
	for i, k := range c.snapOrder {
		if k == key {
			c.snapOrder = append(c.snapOrder[:i:i], c.snapOrder[i+1:]...)
			break
		}
	}
}

func (c *Collector) nowMs() int64 { return c.Now().UnixMilli() }

func (c *Collector) record(host string, ev store.Obj) {
	if c.d.Events != nil {
		c.d.Events.Record(host, ev)
	}
}

// colDisp is a cell's display, else its value, else "".
func colDisp(row map[string]any, name string) string {
	cell, _ := row[name].(map[string]any)
	if cell == nil {
		return ""
	}
	if d, ok := cell["display"]; ok && d != nil {
		return reads.String(d)
	}
	if v, ok := cell["value"]; ok && v != nil {
		return reads.String(v)
	}
	return ""
}

var (
	reFanAbsent = regexp.MustCompile(`(?i)notPresent|notAvailable`)
	reFanOK     = regexp.MustCompile(`(?i)normal|ok`)
	reFanCrit   = regexp.MustCompile(`(?i)critical|shutdown|notFunctioning|fault`)
	reDigits    = regexp.MustCompile(`\d+(?:\.\d+)?`)
	// A reading in an alert's words: a number with its unit, or a count of
	// something. The number in a name (gi1/0/3, Fan 2, VLAN 10) is neither.
	reReading = regexp.MustCompile(`\d[\d.,]*(?:\s?(?:%|°C|W\b)|\s(?:times|minutes?|ports?|devices?|port and VLAN)\b)|\bonce\b`)
)

// fanStateCode is the worst fan state: 0 unknown, 1 ok, 2 warn, 3 crit.
func fanStateCode(data map[string]any) *int {
	var worst *int
	for _, f := range rows(data["fans"]) {
		st := colDisp(f, "rlEnvMonFanState")
		if reFanAbsent.MatchString(st) {
			continue
		}
		code := 2
		switch {
		case st == "":
			code = 0
		case reFanOK.MatchString(st):
			code = 1
		case reFanCrit.MatchString(st):
			code = 3
		}
		if worst == nil || code > *worst {
			v := code
			worst = &v
		}
	}
	return worst
}

func rows(v any) []map[string]any {
	switch x := v.(type) {
	case []map[string]any:
		return x
	case []any:
		out := make([]map[string]any, 0, len(x))
		for _, e := range x {
			if m, ok := e.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	}
	return nil
}

func isArray(v any) bool {
	switch v.(type) {
	case []map[string]any, []any:
		return true
	}
	return false
}

// alertSig is an alert's identity across cycles: its area and its message
// with the readings blanked. The port or part it names stays, so a second
// port or fan with the same fault is an alert of its own. Rising error
// counters are one alert however many ports it lists, in the order of the
// latest read, so there every number is blanked.
func alertSig(a map[string]any) string {
	area := ""
	if v, ok := a["area"]; ok && reads.Truthy(v) {
		area = reads.String(v)
	}
	msg := ""
	if v, ok := a["message"]; ok && reads.Truthy(v) {
		msg = reads.String(v)
	}
	if area == "Interfaces" {
		return area + "|" + reDigits.ReplaceAllString(msg, "#")
	}
	return area + "|" + reReading.ReplaceAllString(msg, "#")
}

func alertEvent(state string, a map[string]any) store.Obj {
	return obj("type", "alert", "state", state, "severity", a["severity"], "area", a["area"], "message", a["message"])
}

// diffAlerts records alerts raised and cleared since the last judgement.
func (c *Collector) diffAlerts(host string, st *swState, data map[string]any) {
	var now []sigAlert
	at := map[string]int{}
	for _, a := range rows(data["alerts"]) {
		s := alertSig(a)
		if i, ok := at[s]; ok {
			now[i].a = a
			continue
		}
		at[s] = len(now)
		now = append(now, sigAlert{s, a})
	}
	had := map[string]bool{}
	for _, x := range st.alertSigs {
		had[x.sig] = true
	}
	// The first judgement since the app started finds what was already
	// there: marked initial, so it is not notified as news.
	initial := !st.judged
	st.judged = true
	for _, x := range now {
		if !had[x.sig] {
			ev := alertEvent("raised", x.a)
			if initial {
				ev = append(ev, obj("initial", true)...)
			}
			c.record(host, ev)
		}
	}
	for _, x := range st.alertSigs {
		if _, ok := at[x.sig]; !ok {
			c.record(host, alertEvent("cleared", x.a))
		}
	}
	st.alertSigs = now
}

// maybeConfigDiff is the gated running-config content diff of a full
// collection. Called without c.mu.
func (c *Collector) maybeConfigDiff(host string, target map[string]any, st *swState, rebooted bool) {
	c.mu.Lock()
	st.configRebooted = st.configRebooted || rebooted
	told := rebooted || st.configTripPending
	trip := told || st.configHash == ""
	if _, busy := c.pulls[host]; busy {
		c.mu.Unlock() // the last read's pull still runs
		return
	}
	// While the switch says its running config differs from startup, a
	// second change (someone at the CLI, the switch's web page, another
	// SNMP tool) flips nothing: the flag already reads unsaved, and a change
	// over SNMP logs nothing. So the running config is compared at every
	// full read while it is unsaved.
	unsaved := st.lastConfigEqual != nil && !*st.lastConfigEqual
	if (!trip && !unsaved) || c.d.FetchConfig == nil {
		c.mu.Unlock()
		return
	}
	now := c.Now()
	if !rebooted && now.Sub(st.lastConfigPullAt) < configPullMinGap {
		c.mu.Unlock()
		return
	}
	// A write on its way in, or settling: the pull waits for the next read.
	if c.heldForWriteLocked(host, now) {
		st.configTripPending = true
		c.mu.Unlock()
		return
	}
	// A write of ours since the last pull: its own route re-read what it
	// changed, so a difference is ours, not someone else's.
	ours := !st.lastConfigPullAt.IsZero() && c.lastWriteAt[host].After(st.lastConfigPullAt)
	st.lastConfigPullAt = now
	st.configTripPending = false
	giveUp := make(chan struct{})
	c.pulls[host] = giveUp
	reason := pullReason(st, c.changedAt[host])
	restarted := st.configRebooted
	st.configRebooted = false // one noted while this pull runs is the next one's
	c.mu.Unlock()
	text, version, err := c.d.FetchConfig(target, reason, giveUp)
	c.mu.Lock()
	if c.pulls[host] == giveUp {
		delete(c.pulls, host)
	}
	if err != nil {
		st.configRebooted = st.configRebooted || restarted
	}
	if errors.Is(err, ErrPullDropped) {
		// Dropped for a write: owed again, at the next full read.
		st.configTripPending = true
		st.lastConfigPullAt = time.Time{}
		c.mu.Unlock()
		logf("Config pull for change-detection dropped for a write: host %s", host)
		return
	}
	c.mu.Unlock()
	if err != nil {
		logf("Config pull for change-detection failed: host %s: %v", host, err)
		// Without the running config a change cannot be ruled out: the
		// next full read reads every setting again. Not for the check made
		// only because the config is unsaved, nor for the run's first pull: a
		// pull that always fails (a firewall) would read every setting at
		// every poll.
		if told {
			c.mu.Lock()
			st.settingsGen++
			c.mu.Unlock()
		}
		return
	}
	sum := sha256.Sum256([]byte(text))
	hash := hex.EncodeToString(sum[:])
	c.mu.Lock()
	changed := st.configHash != "" && hash != st.configHash
	now2 := changed && !ours && !rebooted
	if changed {
		ev := obj("type", "config-change", "hash", hash, "previousHash", st.configHash, "bytes", utf16Len(text))
		if version != nil {
			ev = append(ev, obj("version", version)...)
		}
		c.record(host, ev)
		logf("Running-config change detected: host %s", host)
		if !now2 {
			st.settingsGen++ // the next full read reads every setting again
		}
	}
	st.configHash, st.configHashAt = hash, now
	c.mu.Unlock()
	if now2 {
		// Someone else changed it: read every setting now, not at the next
		// full read five minutes on.
		logf("Running config changed outside the app: host %s: re-reading the settings now", host)
		go c.rereadSettings(host)
	}
}

// addModules reads the server-side panels with a full collection when due,
// else carries them from the previous one. Called without c.mu; previous
// is read under it. An error (cutShort) means the read ended part-way.
func (c *Collector) addModules(target map[string]any, data, previous map[string]any, settingsRead bool, stop <-chan struct{}) error {
	if c.d.CollectModules == nil {
		return nil
	}
	read := append([]string{}, c.d.EveryCycle...)
	var carry []string
	if settingsRead {
		read = append(read, c.d.OnSettings...)
	} else {
		carry = c.d.OnSettings
	}
	got, cols, err := c.d.CollectModules(target, read, stop)
	if cutShort(err) {
		return err
	}
	if err != nil {
		logf("Module read failed: host %s: %v", hostOf(target), err)
		got = map[string]any{}
	}
	c.mu.Lock()
	c.noteCols(KeyOf(target), cols)
	var missing []string
	for _, k := range read {
		if v, ok := got[k]; ok {
			data[k] = v
		} else if v, ok := previous[k]; ok && previous != nil {
			data[k] = v
		}
	}
	for _, k := range carry {
		if v, ok := previous[k]; ok && previous != nil {
			data[k] = v
		} else {
			missing = append(missing, k)
		}
	}
	c.mu.Unlock()
	// Never read yet (an older snapshot): read it now.
	for _, k := range missing {
		one, cols, err := c.d.CollectModules(target, []string{k}, stop)
		if cutShort(err) {
			return err
		}
		if err == nil {
			if v, ok := one[k]; ok {
				c.mu.Lock()
				data[k] = v
				c.noteCols(KeyOf(target), cols)
				c.mu.Unlock()
			}
		}
	}
	return nil
}

// cutShort: the read ended part-way, for a write or because the switch
// stopped answering, so what it found is not the switch.
func cutShort(err error) bool {
	return errors.Is(err, snmpx.ErrStopped) || errors.Is(err, snmpx.ErrSilent)
}

// showFirstPart: on a switch with nothing to show yet (just added, and no
// read kept on disk) the health tables go to the page as soon as they are
// read, about 4 s, without waiting for the settings panels (about 20 s
// more). Marked complete false, so each panel the open page shows reads
// its own data (and the collector's reads give way to it).
func (c *Collector) showFirstPart(key, host string, target map[string]any, st *swState, data map[string]any, p *Probe) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if st.lastData != nil || st.restored != nil {
		return
	}
	first := make(map[string]any, len(data)+2)
	for k, v := range data {
		first[k] = v
	}
	first["complete"] = false
	first["firstPart"] = true
	c.setSnapshot(key, &Snapshot{At: c.nowMs(), Host: host, Target: target, Data: first, Probe: p})
}

// shown is the data a switch's snapshot carries: the last full read, or
// before this run's first one the one kept on disk.
func shown(st *swState) map[string]any {
	if st.lastData != nil {
		return st.lastData
	}
	return st.restored
}

// stopFor is the channel host's next collection ends on (stops); called
// with c.mu held.
func (c *Collector) stopForLocked(host string) <-chan struct{} {
	ch, ok := c.stops[host]
	if !ok {
		ch = make(chan struct{})
		c.stops[host] = ch
	}
	return ch
}

// settingsFrom is the settings tables of a full collection.
func (c *Collector) settingsFrom(data map[string]any) map[string]any {
	if data == nil || len(c.d.SettingsTables) == 0 {
		return nil
	}
	out := map[string]any{}
	for _, k := range c.d.SettingsTables {
		if isArray(data[k]) {
			out[k] = data[k]
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// intervalFor is a switch's poll interval: its own interval (seconds),
// clamped, else the default.
func intervalFor(entry map[string]any) time.Duration {
	v, ok := entry["interval"]
	if !ok {
		return DefaultInterval
	}
	sec := reads.Number(v)
	if math.IsNaN(sec) || math.IsInf(sec, 0) || sec <= 0 {
		return DefaultInterval
	}
	ms := math.Floor(sec*1000 + 0.5)
	d := time.Duration(ms) * time.Millisecond
	if d < minInterval {
		return minInterval
	}
	if d > maxInterval {
		return maxInterval
	}
	return d
}

func finiteNum(v any) (float64, bool) {
	if v == nil {
		return 0, false
	}
	n := reads.Number(v)
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}

func cellNum(c any) (float64, bool) {
	m, _ := c.(map[string]any)
	if m == nil {
		return 0, false
	}
	return finiteNum(m["value"])
}

func isoNow(t time.Time) string { return store.ISO(t) }

// pollOnce is one tick for a switch: always the probe, and the full
// collection when its interval is due or full is asked.
func (c *Collector) pollOnce(entry map[string]any, full bool) *Snapshot {
	target, _ := entry["target"].(map[string]any)
	if target == nil || hostOf(target) == "" {
		return nil
	}
	key := KeyOf(target)
	host := hostOf(target)

	c.mu.Lock()
	st := c.state[key]
	if st == nil {
		st = freshState()
		c.state[key] = st
	}
	if c.pendingConfigHosts[host] {
		st.configTripPending = true
		delete(c.pendingConfigHosts, host)
	}
	writing := c.stopForLocked(host) // closed when a write starts, from the first probe on
	c.mu.Unlock()

	var plan *checks.Plan
	if c.d.Plan != nil {
		plan = c.d.Plan()
	}
	p := c.d.Probe(target, plan)
	if p == nil {
		p = &Probe{Error: "unreachable"}
	}
	if !p.Reachable {
		again, gone := c.probeAgain(key, st, target, plan, writing)
		if gone {
			return nil
		}
		if again != nil {
			p = again
		}
	}

	c.mu.Lock()
	if !p.Reachable {
		if st.reachable == nil || *st.reachable {
			ev := obj("type", "reachability", "state", "down")
			if p.Error != "" {
				ev = append(ev, obj("error", p.Error)...)
			}
			c.record(host, ev)
			logf("Switch unreachable: host %s: %s", host, p.Error)
		}
		f := false
		st.reachable = &f
		msg := p.Error
		if msg == "" {
			msg = "unreachable"
		}
		snap := &Snapshot{At: c.nowMs(), Host: host, Target: target, Error: &msg, Data: shown(st)}
		c.setSnapshot(key, snap)
		c.mu.Unlock()
		return snap
	}
	if st.reachable != nil && !*st.reachable {
		c.record(host, obj("type", "reachability", "state", "up"))
		logf("Switch reachable again: host %s", host)
		st.settingsGen++
	}
	t := true
	st.reachable = &t

	rebooted := false
	if p.Uptime != nil && st.sysUpTime != nil && *p.Uptime < *st.sysUpTime {
		rebooted = true
		st.configTripPending = true
		st.settingsGen++
		c.record(host, obj("type", "reboot", "fromTicks", *st.sysUpTime, "toTicks", *p.Uptime))
		logf("Reboot detected (sysUpTime reset): host %s", host)
	}
	if p.Uptime != nil {
		u := *p.Uptime
		st.sysUpTime = &u
	}
	noteConfigFlag(st, p.ConfigSaved)

	sample := map[string]any{"t": float64(c.nowMs())}
	if p.Cpu != nil {
		sample["cpu"] = *p.Cpu
	}
	if p.PoeW != nil {
		sample["poeW"] = *p.PoeW
	}
	if p.CpuPps != nil {
		sample["cpuPps"] = *p.CpuPps
	}

	now := c.Now()
	due := !c.heldForWriteLocked(host, now) && (full || now.Sub(st.lastFullAt) >= intervalFor(entry))
	gen := st.settingsGen
	settingsDue := full || st.lastData == nil || st.settingsReadGen != gen || now.Sub(st.lastSettingsAt) >= settingsMaxAge
	var reuse map[string]any
	if due && !settingsDue {
		reuse = c.settingsFrom(st.lastData)
	}
	previous := st.lastData
	stop := c.stopForLocked(host)
	c.mu.Unlock()

	if due {
		started := c.Now()
		port, _ := strconv.Atoi(targetPort(target))
		sentBefore := -1
		if c.d.RequestsSent != nil {
			sentBefore = c.d.RequestsSent(host, port)
		}
		data, err := c.d.Collect(target, CollectOpts{Reuse: reuse, Stop: stop})
		if err == nil && data != nil {
			c.showFirstPart(key, host, target, st, data, p)
			err = c.addModules(target, data, previous, settingsDue, stop)
		}
		if err != nil && !errors.Is(err, snmpx.ErrStopped) {
			logf("Collection failed after reachable probe: host %s: %v (%d ms)", host, err, c.Now().Sub(started).Milliseconds())
			data = nil
		}
		if errors.Is(err, snmpx.ErrStopped) {
			// A write started: the read is dropped and the last one stays,
			// and the next tick after the write's hold reads again.
			logf("Full read stopped for a write: host %s, after %d ms", host, c.Now().Sub(started).Milliseconds())
			data = nil
		}
		if data != nil {
			var requests any
			if sentBefore >= 0 {
				requests = c.d.RequestsSent(host, port) - sentBefore
			}
			readStats := map[string]any{"ms": c.Now().Sub(started).Milliseconds(), "requests": requests, "settings": reuse == nil}
			c.mu.Lock()
			data["readStats"] = readStats
			logf("Full read done: host %s, %v ms, %v requests, settings %v", host, readStats["ms"], requests, reuse == nil)
			st.lastData = data
			st.lastFullAt = now
			if reuse == nil {
				st.settingsReadGen = gen
				st.lastSettingsAt = now
			}
			st.fullAlerts = rows(data["alerts"])
			if st.fullAlerts == nil {
				st.fullAlerts = []map[string]any{}
			}
			c.noteErrorBase(st, data["interfaces"])
			if pu, ok := data["portUtilization"].(map[string]any); ok && c.d.PortHistory != nil {
				c.d.PortHistory.Append(host, pu, c.Now())
			}
			if plan != nil {
				sc, _ := data["scalars"].(map[string]map[string]any)
				if plan.Full["cpu"] {
					if n, ok := cellNum(sc["rlCpuUtilDuringLast5Minutes"]); ok {
						sample["cpu"] = n
					}
				}
				if plan.Full["pps"] {
					if n, ok := cellNum(sc["rlSctCpuRate"]); ok {
						sample["cpuPps"] = n
					}
				}
				if plan.Full["poe"] {
					if sum, ok := data["summary"].(map[string]any); ok {
						if n, ok := sum["poeUsedW"].(float64); ok && !math.IsNaN(n) && !math.IsInf(n, 0) {
							sample["poeW"] = n
						}
					}
				}
				if plan.Full["saved"] && sc["rlRunningCDBequalToStartupCDB"] != nil {
					n, ok := cellNum(sc["rlRunningCDBequalToStartupCDB"])
					b := ok && n == 1
					noteConfigFlag(st, &b)
				}
			}
			alerts := c.placeAlerts(st, plan, nil)
			data["alerts"] = alerts
			st.checks = map[string]any{"at": isoNow(c.Now()), "alerts": alerts, "scalars": map[string]any{}, "tables": map[string]any{}}
			st.checksSig = ""
			c.setSnapshot(key, &Snapshot{At: c.nowMs(), Host: host, Target: target, Data: data, Probe: p})
			st.restored = nil
			c.keepLastLocked(key, data)
			c.diffAlerts(host, st, data)
			if sum, ok := data["summary"].(map[string]any); ok {
				if n, ok := sum["maxTempC"].(float64); ok && !math.IsNaN(n) && !math.IsInf(n, 0) {
					sample["temp"] = n
				}
			}
			if fan := fanStateCode(data); fan != nil {
				sample["fan"] = float64(*fan)
			}
			c.mu.Unlock()
			// Not waited for: with the switch's TFTP blocked the copy takes up
			// to 100 s to give up, and the read is on the page already.
			go func() {
				defer func() {
					if r := recover(); r != nil {
						logf("Configuration check failed: %s: %v", host, r)
					}
				}()
				c.maybeConfigDiff(host, target, st, rebooted)
			}()
		} else {
			c.mu.Lock()
			c.setSnapshot(key, &Snapshot{At: c.nowMs(), Host: host, Target: target, Probe: p, Data: shown(st)})
			c.mu.Unlock()
		}
	} else {
		c.mu.Lock()
		have := plan != nil && st.lastData != nil
		c.mu.Unlock()
		if have {
			if err := c.fastChecks(host, target, st, *plan, p, now); err != nil {
				logf("30-second checks failed: host %s: %v", host, err)
			}
		}
		c.mu.Lock()
		c.setSnapshot(key, &Snapshot{At: c.nowMs(), Host: host, Target: target, Data: shown(st), Probe: p})
		c.mu.Unlock()
	}
	c.mu.Lock()
	snap := c.snapshots[key]
	if snap != nil && st.checks != nil {
		snap.Checks = st.checks
	}
	c.mu.Unlock()
	if len(sample) > 1 && c.d.History != nil {
		c.d.History.Append(host, []map[string]any{sample}, reads.Number)
	}
	return snap
}

// probeAgain gives a switch that was answering a second chance: one lost
// answer is not an outage. nil when the switch was not known to answer.
// Until it is settled the last snapshot stays as it was. A write that starts
// is not kept waiting: the probe then goes out at once. gone: the switch was
// removed or the collector stopped meanwhile, so there is nothing to say.
// Called without c.mu.
func (c *Collector) probeAgain(key string, st *swState, target map[string]any, plan *checks.Plan, writing <-chan struct{}) (p *Probe, gone bool) {
	c.mu.Lock()
	wasUp := st.reachable != nil && *st.reachable
	c.mu.Unlock()
	if !wasUp {
		return nil, false
	}
	left := func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return !c.running || c.state[key] != st
	}
	wait := time.NewTimer(probeAgainAfter)
	defer wait.Stop()
	select {
	case <-wait.C:
	case <-writing:
	}
	if left() {
		return nil, true
	}
	p = c.d.Probe(target, plan)
	if left() {
		return nil, true
	}
	if p != nil && p.Reachable {
		logf("Switch missed one probe and answered the next: host %s", hostOf(target))
	}
	return p, false
}

// noteConfigFlag: a flip of the saved flag either way trips the config gate;
// a flip to unsaved also marks the settings as possibly changed. A flip to
// saved is a save (running copied to startup), which changes no setting:
// re-reading every setting for it took 25 s on .253. A change made and
// saved between two probes is caught by the config pull the flip trips
// (maybeConfigDiff marks the settings when the running config differs).
func noteConfigFlag(st *swState, saved *bool) {
	if st.lastConfigEqual != nil && saved != nil && *saved != *st.lastConfigEqual {
		st.configTripPending = true
		if !*saved {
			st.settingsGen++
		}
	}
	if saved != nil {
		v := *saved
		st.lastConfigEqual = &v
	}
}

// noteErrorBase keeps each interface's error counters, the baseline of the
// next 30-second port-errors check.
func (c *Collector) noteErrorBase(st *swState, interfaces any) {
	if !isArray(interfaces) {
		return
	}
	m := map[string]float64{}
	for _, r := range rows(interfaces) {
		n := func(col string) float64 {
			cell, _ := r[col].(map[string]any)
			if cell == nil {
				return 0
			}
			v := reads.Number(cell["value"])
			if math.IsNaN(v) {
				return 0
			}
			return v
		}
		m[reads.String(r["index"])] = n("rlifPresentInErrors") + n("rlifPresentOutErrors")
	}
	st.errBase = &errBase{at: c.Now(), m: m}
}

// placeAlerts is the findings as the Health checks are set.
func (c *Collector) placeAlerts(st *swState, plan *checks.Plan, fresh []map[string]any) []map[string]any {
	if plan == nil || c.d.Place == nil {
		return st.fullAlerts
	}
	return c.d.Place(st.fullAlerts, fresh, *plan)
}

// fastChecks judges the checks in the 30-second preset between full reads:
// their scalars from the probe, their tables from one partial read.
func (c *Collector) fastChecks(host string, target map[string]any, st *swState, plan checks.Plan, p *Probe, now time.Time) error {
	tables := map[string]any{}
	c.mu.Lock()
	held := c.heldForWriteLocked(host, now)
	stop := c.stopForLocked(host)
	c.mu.Unlock()
	if len(plan.Tables) > 0 && !held {
		body, err := c.d.Collect(target, CollectOpts{Only: plan.Tables, Stop: stop})
		if errors.Is(err, snmpx.ErrStopped) {
			return nil // a write started; the last tables stay
		}
		if err != nil {
			return err
		}
		for _, k := range keysOf(body) {
			if k != "scalars" && isArray(body[k]) {
				tables[k] = body[k]
			}
		}
	}
	scalars := map[string]map[string]any{}
	for k, v := range p.Scalars {
		scalars[k] = v
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	data := st.lastData
	for k, v := range tables {
		data[k] = v
	}
	if len(scalars) > 0 {
		merged := map[string]map[string]any{}
		old, _ := data["scalars"].(map[string]map[string]any)
		for k, v := range old {
			merged[k] = v
		}
		for k, v := range scalars {
			merged[k] = v
		}
		data["scalars"] = merged
	}

	judged := map[string]any{}
	for k, v := range data {
		judged[k] = v
	}
	if p.ConfigSaved != nil {
		merged := map[string]map[string]any{}
		old, _ := data["scalars"].(map[string]map[string]any)
		for k, v := range old {
			merged[k] = v
		}
		val, disp := 2.0, "false"
		if *p.ConfigSaved {
			val, disp = 1, "true"
		}
		merged["rlRunningCDBequalToStartupCDB"] = map[string]any{"value": val, "display": disp}
		judged["scalars"] = merged
	}
	if ifs, ok := tables["interfaces"]; ok {
		if st.errBase != nil {
			judged["previousErrors"] = st.errBase.m
			judged["previousElapsedMs"] = float64(c.Now().Sub(st.errBase.at).Milliseconds())
		}
		c.noteErrorBase(st, ifs)
	}
	// Spanning tree churn needs the count over time: only a count this tick
	// read goes in, so a stale one from the last full read is never dated now.
	if cell := scalars["dot1dStpTopChanges"]; cell != nil {
		if n := reads.Number(cell["value"]); !math.IsNaN(n) {
			var changes float64
			var span time.Duration
			st.stpHist, changes, span = health.StpRecent(st.stpHist, c.Now(), n)
			judged["stpRecentChanges"] = changes
			judged["stpRecentMs"] = float64(span.Milliseconds())
		}
	}
	judged["poeDeniedRecent"] = health.PoeDeniedRecent(target, c.Now())
	var fresh []map[string]any
	if c.d.BuildAlerts != nil {
		fresh = c.d.BuildAlerts(judged)
	}
	if fresh == nil {
		fresh = []map[string]any{}
	}
	alerts := c.placeAlerts(st, &plan, fresh)
	data["alerts"] = alerts
	c.diffAlerts(host, st, data)

	sb, _ := store.Marshal([]any{alerts, scalars, tables})
	sig := string(sb)
	if st.checks == nil || sig != st.checksSig {
		st.checksSig = sig
		st.checks = map[string]any{"at": isoNow(c.Now()), "alerts": alerts, "scalars": scalars, "tables": tables}
	}
	return nil
}

// keysOf is a partial collection's keys (body.keys).
func keysOf(body map[string]any) []string {
	switch x := body["keys"].(type) {
	case []string:
		return x
	case []any:
		out := []string{}
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// entries is the saved switches by key, in the vault's order.
func (c *Collector) entries() ([]string, map[string]map[string]any) {
	var list []map[string]any
	if c.d.LoadSwitches != nil {
		list = c.d.LoadSwitches()
	}
	var order []string
	m := map[string]map[string]any{}
	for _, e := range list {
		t, _ := e["target"].(map[string]any)
		if t == nil || hostOf(t) == "" {
			continue
		}
		// A second entry for one switch (a list saved before keepable)
		// is left out, as GET /api/state leaves it out: the first wins.
		k := KeyOf(t)
		if _, ok := m[k]; ok {
			continue
		}
		order = append(order, k)
		m[k] = e
	}
	return order, m
}

// pruneLocked drops the snapshots and state of switches no longer saved.
func (c *Collector) pruneLocked(live map[string]map[string]any) {
	for _, k := range append([]string{}, c.snapOrder...) {
		if _, ok := live[k]; !ok {
			c.deleteSnapshot(k)
			c.forgetLast(k)
		}
	}
	for k := range c.state {
		if _, ok := live[k]; !ok {
			delete(c.state, k)
		}
	}
}

// startFlight marks a read of key as running; nil when one already is.
func (c *Collector) startFlightLocked(key string) *flight {
	if _, busy := c.inflight[key]; busy {
		return nil
	}
	f := &flight{done: make(chan struct{})}
	c.inflight[key] = f
	return f
}

func (c *Collector) endFlight(key string, f *flight) {
	c.mu.Lock()
	if c.inflight[key] == f {
		delete(c.inflight, key)
	}
	c.mu.Unlock()
	close(f.done)
}

// schedule is one switch's chain of ticks. A switch removed and saved
// again while its tick runs gets a new schedule; the old chain sees it is
// no longer the one in c.timers and ends, so the switch is never polled
// by two chains.
type schedule struct{ t *time.Timer }

func (c *Collector) armLocked(key string, me *schedule, after time.Duration) {
	me.t = time.AfterFunc(after, func() { c.tick(key, me) })
}

// tick probes one switch (and collects when due), then schedules the next.
func (c *Collector) tick(key string, me *schedule) {
	c.mu.Lock()
	if !c.running || c.timers[key] != me {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	_, m := c.entries()
	entry, ok := m[key]
	c.mu.Lock()
	if !ok {
		if c.timers[key] == me {
			delete(c.timers, key)
		}
		c.mu.Unlock()
		return
	}
	f := c.startFlightLocked(key)
	c.mu.Unlock()
	if f != nil {
		func() {
			defer func() {
				if r := recover(); r != nil {
					logf("Tick failed: %v", r)
				}
			}()
			defer c.endFlight(key, f)
			c.pollOnce(entry, false)
		}()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running || c.timers[key] != me {
		return
	}
	c.armLocked(key, me, MetricProbe)
}

// ensureScheduled reconciles the schedule with the saved switches.
func (c *Collector) ensureScheduled(initial bool) {
	order, m := c.entries()
	c.restoreLast(order, m)
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, t := range c.timers {
		if _, ok := m[k]; !ok {
			t.t.Stop()
			delete(c.timers, k)
		}
	}
	c.pruneLocked(m)
	base := 800 * time.Millisecond
	if initial {
		base = InitialDelay
	}
	i := 0
	for _, k := range order {
		if _, ok := c.timers[k]; ok {
			continue
		}
		me := &schedule{}
		c.timers[k] = me
		c.armLocked(k, me, base+time.Duration(i)*SwitchPace)
		i++
	}
}

// Start runs the collector; schedule false leaves the timers off (tests
// drive it through Nudge).
func (c *Collector) Start(schedule bool) {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return
	}
	c.running = true
	c.mu.Unlock()
	if schedule {
		c.ensureScheduled(true)
	}
	logf("Server-side collector started: metric probe %d ms, default interval %d ms, pace %d ms",
		MetricProbe.Milliseconds(), DefaultInterval.Milliseconds(), SwitchPace.Milliseconds())
}

// Stop stops every timer and answers every waiting refresh with nothing.
func (c *Collector) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.running = false
	for _, t := range c.timers {
		t.t.Stop()
	}
	c.timers = map[string]*schedule{}
	for _, t := range c.targeted {
		if t.timer != nil {
			t.timer.Stop()
		}
		for _, w := range t.waiters {
			w <- nil
		}
	}
	c.targeted = map[string]*targetedRead{}
}

// Reload picks up a saved-switch change now.
func (c *Collector) Reload() {
	c.mu.Lock()
	run := c.running
	c.mu.Unlock()
	if run {
		c.ensureScheduled(false)
	}
}

func (c *Collector) lastFull(key string) time.Time {
	if st := c.state[key]; st != nil {
		return st.lastFullAt
	}
	return time.Time{}
}

// Nudge is a manual Refresh: a full poll of one switch now, after any write
// and any poll already running; that poll's snapshot when it was a full one.
func (c *Collector) Nudge(target map[string]any) *Snapshot {
	if target == nil || hostOf(target) == "" {
		return nil
	}
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()
	key := KeyOf(target)
	c.waitForHold(hostOf(target))
	c.mu.Lock()
	if !c.running {
		defer c.mu.Unlock()
		return c.snapshots[key]
	}
	before := c.lastFull(key)
	for {
		f, busy := c.inflight[key]
		if !busy {
			break
		}
		c.mu.Unlock()
		<-f.done
		c.mu.Lock()
		if !c.running || !c.lastFull(key).Equal(before) {
			defer c.mu.Unlock()
			return c.snapshots[key]
		}
	}
	f := c.startFlightLocked(key)
	c.mu.Unlock()
	defer c.endFlight(key, f)
	return c.pollOnce(map[string]any{"target": target}, true)
}

// FlagConfigChange asks the next poll of host to re-check the running
// config (a config trap, an app write).
func (c *Collector) FlagConfigChange(host string) {
	if host == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, st := range c.state {
		if hostOfKey(key) == host {
			st.configTripPending = true
			st.settingsGen++
			return
		}
	}
	c.pendingConfigHosts[host] = true
}

// FlagSettingsChange: read the settings tables afresh on host's next full
// collection.
func (c *Collector) FlagSettingsChange(host string) {
	if host == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.flagSettingsLocked(host)
}

func (c *Collector) flagSettingsLocked(host string) {
	for key, st := range c.state {
		if hostOfKey(key) == host {
			st.settingsGen++
		}
	}
}

// ---- write hold ----

func (c *Collector) writingLocked(host string, now time.Time) bool {
	set := c.activeWrites[host]
	if set == nil {
		return false
	}
	for w := range set {
		if now.Sub(w.at) > writeActiveMax {
			delete(set, w)
		}
	}
	if len(set) == 0 {
		delete(c.activeWrites, host)
		return false
	}
	return true
}

func (c *Collector) heldForWriteLocked(host string, now time.Time) bool {
	if c.writingLocked(host, now) {
		return true
	}
	until, ok := c.writeHolds[host]
	if !ok {
		return false
	}
	if until.After(now) {
		return true
	}
	delete(c.writeHolds, host)
	return false
}

// waitForHold waits until no write hold stands on host (bounded).
func (c *Collector) waitForHold(host string) {
	for {
		c.mu.Lock()
		w := c.writingLocked(host, c.Now())
		c.mu.Unlock()
		if !w {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	stopAt := c.Now().Add(WriteQuiet + writeWaitMax)
	for {
		c.mu.Lock()
		held := c.heldForWriteLocked(host, c.Now())
		until := c.writeHolds[host]
		c.mu.Unlock()
		if !held || !c.Now().Before(stopAt) {
			return
		}
		d := until.Sub(c.Now())
		d = min(500*time.Millisecond, max(10*time.Millisecond, d))
		time.Sleep(d)
	}
}

// WaitForWrites returns once no write to host is under way or settling.
func (c *Collector) WaitForWrites(host string) { c.waitForHold(host) }

// HoldForWrite is called by every write route before it sends its SETs:
// the switch's full collection is held until WriteQuiet after this write,
// and a poll already running is waited for (bounded).
func (c *Collector) HoldForWrite(host string) {
	if host == "" {
		return
	}
	c.mu.Lock()
	c.lastWriteAt[host] = c.Now()
	until := c.Now().Add(WriteQuiet)
	if c.writeHolds[host].Before(until) {
		c.writeHolds[host] = until
	}
	// The background config pull can wait a minute and a half for a file
	// that never comes (a firewall): it is dropped, not waited for.
	if giveUp, ok := c.pulls[host]; ok {
		close(giveUp)
		delete(c.pulls, host)
	}
	// A collection running on the switch ends at its next request, so the
	// write waits for one SNMP answer, not for a whole read.
	if ch, ok := c.stops[host]; ok {
		close(ch)
		delete(c.stops, host)
	}
	c.mu.Unlock()
	stopAt := c.Now().Add(writeWaitMax)
	for {
		c.mu.Lock()
		var busy []*flight
		for key, f := range c.inflight {
			if hostOfKey(key) == host {
				busy = append(busy, f)
			}
		}
		c.mu.Unlock()
		if len(busy) == 0 || !c.Now().Before(stopAt) {
			return
		}
		timeout := time.After(stopAt.Sub(c.Now()))
		for _, f := range busy {
			select {
			case <-f.done:
			case <-timeout:
				return
			}
		}
	}
}

// WriteStarted holds the switch while a write route works; the returned end
// releases it (WriteQuiet later). end is safe to call more than once.
func (c *Collector) WriteStarted(host string) func() {
	if host == "" {
		return func() {}
	}
	w := &writeMark{at: c.Now()}
	c.mu.Lock()
	c.lastWriteAt[host] = w.at
	if c.activeWrites[host] == nil {
		c.activeWrites[host] = map[*writeMark]bool{}
	}
	c.activeWrites[host][w] = true
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if set := c.activeWrites[host]; set != nil {
				delete(set, w)
				if len(set) == 0 {
					delete(c.activeWrites, host)
				}
			}
			until := c.Now().Add(WriteQuiet)
			if c.writeHolds[host].Before(until) {
				c.writeHolds[host] = until
			}
		})
	}
}

// ---- snapshots ----

// SnapshotJSON runs fn on host's snapshot under the collector's lock (the
// data is shared with the loop), or with nil when there is none.
func (c *Collector) SnapshotJSON(host string, fn func(s *Snapshot)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range c.snapOrder {
		if s := c.snapshots[k]; s.Host == host {
			fn(s)
			return
		}
	}
	fn(nil)
}

// Locked runs fn under the collector's lock, for answering with data the
// loop shares.
func (c *Collector) Locked(fn func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn()
}

// Status is status(): what the server knows of each switch now.
func (c *Collector) Status() []map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := []map[string]any{}
	for _, k := range c.snapOrder {
		s := c.snapshots[k]
		var worst, alerts any
		if s.Data != nil {
			if sum, ok := s.Data["summary"].(map[string]any); ok {
				worst = sum["worstSeverity"]
			}
			if a, ok := s.Data["alerts"]; ok && a != nil {
				alerts = len(rows(a))
			}
		}
		var errv any
		if s.Error != nil && *s.Error != "" {
			errv = *s.Error
		}
		var probeMs, uptime any
		if s.Probe != nil && s.Probe.Reachable {
			probeMs = s.Probe.Ms
			if s.Probe.Uptime != nil {
				uptime = *s.Probe.Uptime
			}
		} else if s.Probe != nil {
			probeMs = s.Probe.Ms
		}
		out = append(out, map[string]any{"host": s.Host, "at": s.At, "reachable": s.Error == nil || *s.Error == "",
			"error": errv, "worst": worst, "alerts": alerts, "probeMs": probeMs, "uptime": uptime})
	}
	return out
}

// obj is a store.Obj from keys and values in turn.
func obj(kv ...any) store.Obj {
	o := store.Obj{}
	for i := 0; i+1 < len(kv); i += 2 {
		o = append(o, store.Field{K: kv[i].(string), V: kv[i+1]})
	}
	return o
}

// utf16Len is a string's length in JavaScript.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

// noteCols keeps the columns each module's last clean read touched. Holds c.mu.
func (c *Collector) noteCols(key string, cols map[string][]string) {
	st := c.state[key]
	if st == nil {
		return
	}
	for k, v := range cols {
		st.moduleCols[k] = v
	}
}
