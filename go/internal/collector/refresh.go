package collector

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// ---- targeted refresh (a trap) ----
//
// A trap says one part of a switch changed: re-read just that part now and
// put it on the snapshot. One read serves everyone who asks about the same
// change; a request for parts read in the last targetedFloor is answered
// from what that read found. The read waits for a write hold and for a poll
// that is running, and never overlaps another read of the switch.

// oset is an ordered set of strings (a JavaScript Set).
type oset struct {
	list []string
	has  map[string]bool
}

func newOset(xs ...string) *oset {
	s := &oset{has: map[string]bool{}}
	for _, x := range xs {
		s.add(x)
	}
	return s
}

func (s *oset) add(x string) {
	if !s.has[x] {
		s.has[x] = true
		s.list = append(s.list, x)
	}
}

func (s *oset) del(x string) {
	if !s.has[x] {
		return
	}
	delete(s.has, x)
	for i, y := range s.list {
		if y == x {
			s.list = append(s.list[:i:i], s.list[i+1:]...)
			break
		}
	}
}

// want is what a refresh asks to read; ports are ifIndexes as text.
type want struct {
	tables, modules, ports, portNames, portTables *oset
	full                                          bool
}

func emptyWant() *want {
	return &want{newOset(), newOset(), newOset(), newOset(), newOset(), false}
}

// Parts is a refresh's request.
type Parts struct {
	Tables, Modules, PortNames, PortTables []string
	Ports                                  []float64
	Full                                   bool
}

type targetedRead struct {
	want        *want
	waiters     []chan map[string]any
	timer       *time.Timer
	running     *runningRead
	lastAt      time.Time
	lastWant    *want
	lastResult  map[string]any
	timerQueued bool
}

type runningRead struct {
	want    *want
	waiters []chan map[string]any
	stale   bool // a write landed after it began: no later ask joins it
}

var (
	reTableKey  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*$`)
	reModPart   = regexp.MustCompile(`^[A-Za-z]+\.[A-Za-z]+$`)
	rePortName  = regexp.MustCompile(`^[a-z]+[\d/]+$`)
	reTableKeyF = func(k string) bool { return reTableKey.MatchString(k) }
)

func (c *Collector) moduleKeys() []string {
	return append(append([]string{}, c.d.EveryCycle...), c.d.OnSettings...)
}

// covers says whether a read of had already holds everything w asks for.
func covers(had, w *want) bool {
	if had.full {
		return true
	}
	if w.full {
		return false
	}
	all := func(xs []string, ok func(string) bool) bool {
		for _, x := range xs {
			if !ok(x) {
				return false
			}
		}
		return true
	}
	return all(w.tables.list, func(k string) bool { return had.tables.has[k] }) &&
		all(w.modules.list, func(k string) bool { return had.modules.has[k] }) &&
		all(w.portTables.list, func(k string) bool {
			return had.tables.has[k] || (had.portTables.has[k] &&
				all(w.ports.list, func(p string) bool { return had.ports.has[p] }) &&
				all(w.portNames.list, func(n string) bool { return had.portNames.has[n] }))
		})
}

func (c *Collector) entryForHost(host string) map[string]any {
	order, m := c.entries()
	for _, k := range order {
		if hostOfKey(k) == host {
			return m[k]
		}
	}
	return nil
}

// Refresh re-reads part of the saved switch at host now. It answers
// { at, host, full, keys, tables, rows, modules, ports, scalars } once the
// read lands (a full read: { at, host, full, data }), or nil when the host
// is not a saved switch, nothing known was named, or the collector is not
// running.
func (c *Collector) Refresh(host string, parts Parts) map[string]any {
	ch := c.refresh(host, parts)
	if ch == nil {
		return nil
	}
	return <-ch
}

func (c *Collector) refresh(host string, parts Parts) chan map[string]any {
	c.mu.Lock()
	run := c.running
	c.mu.Unlock()
	if !run || host == "" {
		return nil
	}
	known := newOset(c.moduleKeys()...)
	w := emptyWant()
	for _, k := range parts.Tables {
		if reTableKeyF(k) {
			w.tables.add(k)
		}
	}
	if c.d.CollectModules != nil {
		for _, k := range parts.Modules {
			if known.has[k] || (reModPart.MatchString(k) && known.has[strings.Split(k, ".")[0]]) {
				w.modules.add(k)
			}
		}
	}
	for _, n := range parts.Ports {
		if n == math.Trunc(n) && n > 0 && !math.IsInf(n, 0) {
			w.ports.add(strconv.FormatFloat(n, 'f', -1, 64))
		}
	}
	for _, n := range parts.PortNames {
		n = strings.ToLower(n)
		if rePortName.MatchString(n) {
			w.portNames.add(n)
		}
	}
	for _, k := range parts.PortTables {
		if reTableKeyF(k) {
			w.portTables.add(k)
		}
	}
	w.full = parts.Full
	if (len(w.ports.list) > 0 || len(w.portNames.list) > 0) && len(w.portTables.list) == 0 {
		w.portTables = newOset("interfaces")
	}
	if len(w.ports.list) == 0 && len(w.portNames.list) == 0 && len(w.portTables.list) > 0 {
		for _, k := range w.portTables.list {
			w.tables.add(k)
		}
		w.portTables = newOset()
	}
	if !w.full && len(w.tables.list) == 0 && len(w.modules.list) == 0 && len(w.portTables.list) == 0 {
		return nil
	}
	entry := c.entryForHost(host)
	if entry == nil {
		return nil
	}
	target, _ := entry["target"].(map[string]any)
	key := KeyOf(target)

	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.targeted[key]
	if t == nil {
		t = &targetedRead{want: emptyWant(), lastWant: emptyWant()}
		c.targeted[key] = t
	}
	ch := make(chan map[string]any, 1)
	if t.running != nil && !t.running.stale && covers(t.running.want, w) {
		t.running.waiters = append(t.running.waiters, ch)
		return ch
	}
	if t.timer == nil && t.lastResult != nil && c.Now().Sub(t.lastAt) < targetedFloor && covers(t.lastWant, w) {
		ch <- t.lastResult
		return ch
	}
	for _, k := range w.tables.list {
		t.want.tables.add(k)
	}
	for _, k := range w.modules.list {
		t.want.modules.add(k)
	}
	for _, k := range w.ports.list {
		t.want.ports.add(k)
	}
	for _, k := range w.portNames.list {
		t.want.portNames.add(k)
	}
	for _, k := range w.portTables.list {
		t.want.portTables.add(k)
	}
	if w.full {
		t.want.full = true
	}
	t.waiters = append(t.waiters, ch)
	if t.timer == nil {
		wait := max(targetedDelay, targetedFloor-c.Now().Sub(t.lastAt))
		t.timer = time.AfterFunc(wait, func() { c.runTargeted(key) })
	}
	return ch
}

// RefreshModules is refresh(host, { modules: keys }).
func (c *Collector) RefreshModules(host string, keys []string) map[string]any {
	return c.Refresh(host, Parts{Modules: keys})
}

func (c *Collector) runTargeted(key string) {
	c.mu.Lock()
	t := c.targeted[key]
	if t == nil {
		c.mu.Unlock()
		return
	}
	t.timer = nil
	w := t.want
	waiters := t.waiters
	t.want = emptyWant()
	t.waiters = nil
	// This read's own record: another targeted read of the same switch can
	// start while this one runs (its timer was set after this one began),
	// and replaces t.running.
	run := &runningRead{want: w, waiters: waiters}
	t.running = run
	c.mu.Unlock()

	var result map[string]any
	func() {
		defer func() {
			if r := recover(); r != nil {
				logf("Targeted refresh failed: %s: %v", key, r)
				result = nil
			}
		}()
		_, m := c.entries()
		entry := m[key]
		c.mu.Lock()
		run := c.running
		c.mu.Unlock()
		if entry == nil || !run {
			return
		}
		target, _ := entry["target"].(map[string]any)
		host := hostOf(target)
		if w.full {
			c.FlagSettingsChange(host)
			snap := c.Nudge(target)
			c.mu.Lock()
			if snap != nil && snap.Data != nil {
				result = map[string]any{"at": isoNow(c.Now()), "host": host, "full": true, "data": snap.Data}
			}
			c.mu.Unlock()
			return
		}
		c.waitForHold(host)
		c.mu.Lock()
		for c.running {
			f, busy := c.inflight[key]
			if !busy {
				break
			}
			c.mu.Unlock()
			<-f.done
			c.mu.Lock()
		}
		if !c.running {
			c.mu.Unlock()
			return
		}
		ports := c.resolvePortsLocked(key, w)
		f := c.startFlightLocked(key)
		c.mu.Unlock()
		if f == nil {
			return
		}
		defer c.endFlight(key, f)
		result = c.readPartsInto(key, target, w.tables.list, w.modules.list, ports, w.portTables.list)
	}()

	c.mu.Lock()
	t.lastAt = c.Now()
	if result != nil {
		t.lastWant = w
	} else {
		t.lastWant = emptyWant()
	}
	t.lastResult = result
	all := run.waiters
	if t.running == run {
		t.running = nil
	}
	c.mu.Unlock()
	for _, ch := range all {
		ch <- result
	}
}

// resolvePortsLocked is the ifIndexes a refresh names, by number or by
// name; with none found, or more than targetedPortsMax, the port tables
// are read whole instead.
func (c *Collector) resolvePortsLocked(key string, w *want) []int {
	ports := newOset(w.ports.list...)
	if len(w.portNames.list) > 0 {
		var data map[string]any
		if st := c.state[key]; st != nil {
			data = st.lastData
		}
		for _, r := range rows(data["interfaces"]) {
			n := strings.ToLower(strings.TrimSpace(colDisp(r, "rlifPresentName")))
			if n != "" && w.portNames.has[n] {
				ports.add(numText(reads.Number(r["index"])))
			}
		}
	}
	var list []int
	for _, p := range ports.list {
		n := reads.Number(p)
		if n == math.Trunc(n) && n > 0 && !math.IsInf(n, 0) {
			list = append(list, int(n))
		}
	}
	if len(w.portTables.list) > 0 && (len(list) == 0 || len(list) > targetedPortsMax) {
		for _, k := range w.portTables.list {
			w.tables.add(k)
		}
		w.portTables = newOset()
		return nil
	}
	for _, k := range w.tables.list {
		w.portTables.del(k)
	}
	return list
}

func numText(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

// readPartsInto reads the tables and modules and puts what came back on the
// switch's snapshot (and the data its next full collection carries).
func (c *Collector) readPartsInto(key string, target map[string]any, tables, modules []string, ports []int, portTables []string) map[string]any {
	out := map[string]any{"at": isoNow(c.Now()), "host": hostOf(target), "full": false}
	outKeys := []string{}
	outTables := map[string]any{}
	outRows := map[string]any{}
	outModules := map[string]any{}
	outPorts := map[string]any{}
	outScalars := map[string]map[string]any{}
	good := map[string]any{}
	var goodOrder []string
	patch := map[string]any{}
	rowPatch := map[string]any{}
	var rowOrder []string
	tables = append([]string{}, tables...)

	known := func() map[string]any {
		c.mu.Lock()
		defer c.mu.Unlock()
		st := c.state[key]
		if st == nil || st.lastData == nil {
			return nil
		}
		cp := map[string]any{}
		for k, v := range st.lastData {
			cp[k] = v
		}
		return cp
	}
	if len(ports) > 0 && len(portTables) > 0 {
		if contains(portTables, "interfaces") {
			if c.d.ReadPorts != nil {
				p, err := c.d.ReadPorts(target, ports)
				if err != nil {
					panic(err)
				}
				if p != nil {
					outPorts = p
				}
			} else {
				tables = append(tables, "interfaces")
			}
		}
		var others []string
		for _, k := range portTables {
			if k != "interfaces" {
				others = append(others, k)
			}
		}
		if len(others) > 0 {
			body, err := c.d.Collect(target, CollectOpts{Only: others, OnlyPorts: ports, Known: known()})
			if err != nil {
				panic(err)
			}
			for _, k := range keysOf(body) {
				if k == "scalars" || !isArray(body[k]) {
					continue
				}
				outRows[k] = body[k]
				if _, ok := rowPatch[k]; !ok {
					rowOrder = append(rowOrder, k)
				}
				rowPatch[k] = body[k]
			}
		}
	}
	if len(tables) > 0 {
		body, err := c.d.Collect(target, CollectOpts{Only: tables})
		if err != nil {
			panic(err)
		}
		for _, k := range keysOf(body) {
			if k == "scalars" {
				if sc, ok := body["scalars"].(map[string]map[string]any); ok {
					for n, v := range sc {
						outScalars[n] = v
					}
				}
				continue
			}
			v, ok := body[k]
			if !ok {
				continue
			}
			outTables[k] = v
			patch[k] = v
			outKeys = append(outKeys, k)
		}
	}
	if len(modules) > 0 {
		got, cols, err := c.d.CollectModules(target, modules, nil)
		if err != nil {
			panic(err)
		}
		c.mu.Lock()
		c.noteCols(key, cols)
		var base map[string]any
		if st := c.state[key]; st != nil {
			base = st.lastData
		}
		for _, k := range modules {
			v, ok := got[k]
			if !ok {
				continue
			}
			if !strings.Contains(k, ".") {
				outModules[k] = v
				if !failed(v) {
					good[k] = v
					goodOrder = append(goodOrder, k)
				}
				continue
			}
			mod, part, _ := strings.Cut(k, ".")
			if failed(v) {
				outModules[mod] = v
				continue
			}
			good[k] = v
			goodOrder = append(goodOrder, k)
			if b, ok := base[mod].(map[string]any); ok && !failed(b) {
				merged := map[string]any{}
				for n, x := range b {
					merged[n] = x
				}
				merged[part] = v
				outModules[mod] = merged
				patch[mod] = merged
			}
		}
		c.mu.Unlock()
		if c.d.ScalarsFromModules != nil {
			for n, v := range c.d.ScalarsFromModules(good) {
				if m, ok := v.(map[string]any); ok {
					outScalars[n] = m
				}
			}
		}
		for _, k := range goodOrder {
			if !strings.Contains(k, ".") {
				patch[k] = good[k]
			}
		}
	}

	c.mu.Lock()
	var datas []map[string]any
	if st := c.state[key]; st != nil && st.lastData != nil {
		datas = append(datas, st.lastData)
	}
	if snap := c.snapshots[key]; snap != nil && snap.Data != nil && (len(datas) == 0 || !sameMap(datas[0], snap.Data)) {
		datas = append(datas, snap.Data)
	}
	for _, data := range datas {
		for k, v := range patch {
			data[k] = v
		}
		for ix, cols := range outPorts {
			cm, _ := cols.(map[string]any)
			for _, r := range rows(data["interfaces"]) {
				if reads.String(r["index"]) == ix {
					for n, v := range cm {
						r[n] = v
					}
					break
				}
			}
		}
		for _, k := range rowOrder {
			data[k] = mergeRows(data[k], rows(rowPatch[k]))
		}
		if len(outScalars) > 0 {
			merged := map[string]map[string]any{}
			old, _ := data["scalars"].(map[string]map[string]any)
			for n, v := range old {
				merged[n] = v
			}
			for n, v := range outScalars {
				merged[n] = v
			}
			data["scalars"] = merged
		}
	}
	c.mu.Unlock()
	pl := []string{}
	for _, p := range ports {
		pl = append(pl, strconv.Itoa(p))
	}
	logf("Re-read after a trap: host %s, tables %s, modules %s, ports %s, portTables %s", hostOf(target),
		strings.Join(tables, ","), strings.Join(modules, ","), strings.Join(pl, ","), strings.Join(portTables, ","))
	out["keys"] = outKeys
	out["tables"] = outTables
	out["rows"] = outRows
	out["modules"] = outModules
	out["ports"] = outPorts
	out["scalars"] = outScalars
	return out
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// sameMap says whether two maps are the same object.
func sameMap(a, b map[string]any) bool {
	if len(a) != len(b) {
		return false
	}
	const probe = "\x00sameMap"
	a[probe] = true
	_, same := b[probe]
	delete(a, probe)
	return same
}

// mergeRows puts rows read again in place of the rows of the same index,
// or adds them.
func mergeRows(old any, fresh []map[string]any) []map[string]any {
	out := append([]map[string]any{}, rows(old)...)
	for _, r := range fresh {
		at := -1
		for i, x := range out {
			if reads.String(x["index"]) == reads.String(r["index"]) {
				at = i
				break
			}
		}
		if at >= 0 {
			out[at] = r
		} else {
			out = append(out, r)
		}
	}
	return out
}

// forgetTargetedLocked: a write changed the switch, so what the last
// targeted read found (or one still running finds) answers no later ask,
// and the next one is not held back by TARGETED_FLOOR_MS.
// Holds c.mu.
func (c *Collector) forgetTargetedLocked(host string) {
	for key, t := range c.targeted {
		if hostOfKey(key) != host {
			continue
		}
		t.lastResult = nil
		t.lastAt = time.Time{} // and the read after it need not wait out the floor
		if t.running != nil {
			t.running.stale = true
		}
	}
}

// TargetFor is the saved switch at host's target (address and
// credentials), or nil.
func (c *Collector) TargetFor(host string) map[string]any {
	t, _ := c.entryForHost(host)["target"].(map[string]any)
	return t
}

// HeldForWrite is whether a write, or the quiet after one, stands on host.
func (c *Collector) HeldForWrite(host string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.heldForWriteLocked(host, c.Now())
}
