package store

import (
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// PortSample is one port's traffic over a stretch of time: T is when the
// stretch ended (epoch ms) and Secs how long it was; Rx and Tx the bits a
// second received and sent, averaged over it; RxMax and TxMax the highest
// reading inside it (a reading is the average between two full reads, so
// the same as Rx/Tx until stretches are merged); Speed the port's speed in
// Mb/s (0: not known).
type PortSample struct {
	T, Secs, Rx, Tx, RxMax, TxMax, Speed float64
}

// MarshalJSON writes the sample as port-history/<host>.json holds it:
// [t, secs, rx, tx, rxMax, txMax, speed].
func (p PortSample) MarshalJSON() ([]byte, error) {
	return p.append(nil), nil
}

// append writes [t, secs, rx, tx, rxMax, txMax, speed].
func (p PortSample) append(b []byte) []byte {
	b = append(b, '[')
	for i, f := range [7]float64{p.T, p.Secs, p.Rx, p.Tx, p.RxMax, p.TxMax, p.Speed} {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendNum(b, f)
	}
	return append(b, ']')
}

// portList marshals as one array, in one go.
type portList []PortSample

func (l portList) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, len(l)*48+2)
	b = append(b, '[')
	for i, s := range l {
		if i > 0 {
			b = append(b, ',')
		}
		b = s.append(b)
	}
	return append(b, ']'), nil
}

// UnmarshalJSON reads [t, secs, rx, tx, rxMax, txMax, speed].
func (p *PortSample) UnmarshalJSON(b []byte) error {
	var a []float64
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	for len(a) < 7 {
		a = append(a, 0)
	}
	*p = PortSample{T: a[0], Secs: a[1], Rx: a[2], Tx: a[3], RxMax: a[4], TxMax: a[5], Speed: a[6]}
	return nil
}

// Obj is the sample as the API answers it.
func (p PortSample) Obj() Obj {
	return Obj{{K: "t", V: p.T}, {K: "secs", V: p.Secs}, {K: "rx", V: p.Rx}, {K: "tx", V: p.Tx},
		{K: "rxMax", V: p.RxMax}, {K: "txMax", V: p.TxMax}, {K: "speed", V: p.Speed}}
}

// portTiers is how finely the port history is kept, by age: each reading
// for a day, then one per half hour to a week, one per two hours to a
// month, one a day to a year. Older is dropped.
var portTiers = []struct{ upTo, bucket float64 }{
	{day, 0},
	{week, 30 * 60 * 1000},
	{31 * day, 2 * 60 * 60 * 1000},
	{366 * day, day},
}

// PortHistory is each switch's per-port traffic over time, one file per
// switch under port-history/. New samples are appended to a backlog, at
// most once a minute; the files are written whole once an hour and on
// shutdown.
type PortHistory struct {
	dir   string
	mu    sync.Mutex
	ports map[string]map[string]portList // host -> ifIndex -> samples, oldest first
	dirty map[string]bool
	log   backlog
	write sync.Mutex // one write at a time
	timer *time.Timer
	// Now is the clock (tests set it).
	Now func() time.Time
}

// NewPortHistory loads appDir/port-history/*.json.
func NewPortHistory(appDir string) *PortHistory {
	h := &PortHistory{dir: filepath.Join(appDir, "port-history"), ports: map[string]map[string]portList{},
		dirty: map[string]bool{}, Now: time.Now, log: newBacklog(appDir, "ports.log")}
	h.load()
	h.log.replay(h.Now(), h.replayed)
	return h
}

// portFile is a host's file: the host with every character outside
// A-Za-z0-9._- made _, and leading dots too.
func (h *PortHistory) portFile(host string) string {
	safe := unsafeName.ReplaceAllString(host, "_")
	lead := len(safe) - len(strings.TrimLeft(safe, "."))
	return filepath.Join(h.dir, strings.Repeat("_", lead)+safe[lead:]+".json")
}

type portFileJSON struct {
	Host    string              `json:"host"`
	SavedAt string              `json:"savedAt"`
	Ports   map[string]portList `json:"ports"`
}

func (h *PortHistory) load() {
	names, _ := filepath.Glob(filepath.Join(h.dir, "*.json"))
	total := 0
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		var f portFileJSON
		if err := json.Unmarshal(b, &f); err != nil || f.Host == "" {
			log.Printf("[history] Could not read %s; it is left out: %v", filepath.Base(name), err)
			continue
		}
		if f.Ports == nil {
			f.Ports = map[string]portList{}
		}
		h.ports[f.Host] = f.Ports
		for _, l := range f.Ports {
			total += len(l)
		}
	}
	if len(h.ports) > 0 {
		log.Printf("[history] Loaded port traffic history: %d switches, %d samples", len(h.ports), total)
	}
}

// replayed takes a backlog line, [host, ifIndex, sample], unless the
// switch's file has it.
func (h *PortHistory) replayed(v []json.RawMessage) {
	var host, ix string
	var s PortSample
	if len(v) != 3 || json.Unmarshal(v[0], &host) != nil || json.Unmarshal(v[1], &ix) != nil || json.Unmarshal(v[2], &s) != nil {
		return
	}
	ports := h.ports[host]
	if ports == nil {
		ports = map[string]portList{}
		h.ports[host] = ports
	}
	if old := ports[ix]; len(old) == 0 || old[len(old)-1].T < s.T {
		ports[ix] = consolidate(append(old, s), s.T)
		h.dirty[host] = true
	}
}

// writeNow appends the new samples to the backlog, and writes the files of
// the switches that changed when whole says so or their hour is up.
func (h *PortHistory) writeNow(whole bool) {
	h.write.Lock()
	defer h.write.Unlock()
	h.mu.Lock()
	lines := h.log.lines
	h.log.lines = nil
	if !whole && !h.log.due(h.Now()) {
		h.mu.Unlock()
		if err := h.log.write(lines); err != nil {
			log.Printf("[history] Could not write the new port samples: %v", err)
		}
		return
	}
	h.log.forgot, h.log.wholeAt = false, h.Now()
	type job struct {
		host string
		file string
		out  []byte
		gone bool
	}
	jobs := []job{}
	for host := range h.dirty {
		ports, ok := h.ports[host]
		if !ok {
			jobs = append(jobs, job{host: host, file: h.portFile(host), gone: true})
			continue
		}
		b, err := json.Marshal(portFileJSON{Host: host, SavedAt: ISO(h.Now()), Ports: ports})
		if err == nil {
			jobs = append(jobs, job{host: host, file: h.portFile(host), out: b})
		}
	}
	h.dirty = map[string]bool{}
	h.mu.Unlock()
	if err := h.log.write(lines); err != nil {
		log.Printf("[history] Could not write the new port samples: %v", err)
	}
	failed := []string{}
	for _, j := range jobs {
		if j.gone {
			os.Remove(j.file)
			continue
		}
		err := os.MkdirAll(h.dir, 0o755)
		if err == nil {
			err = WriteFileAtomic(j.file, j.out, 0)
		}
		if err != nil {
			log.Printf("[history] Could not write the port history: %v", err)
			failed = append(failed, j.host)
		}
	}
	if len(failed) == 0 {
		h.log.clear()
		return
	}
	h.mu.Lock() // the backlog still has the samples
	h.log.wholeAt = time.Time{}
	for _, host := range failed {
		h.dirty[host] = true
	}
	h.mu.Unlock()
}

// schedule batches the writes: one a minute at most. Holds h.mu.
func (h *PortHistory) schedule(host string) {
	h.dirty[host] = true
	if h.timer != nil {
		return
	}
	h.timer = time.AfterFunc(time.Minute, func() {
		h.mu.Lock()
		h.timer = nil
		h.mu.Unlock()
		h.writeNow(false)
	})
}

// Flush writes what is pending now (on shutdown).
func (h *PortHistory) Flush() {
	h.mu.Lock()
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
	h.mu.Unlock()
	h.writeNow(true)
}

func finiteNum(v any) (float64, bool) {
	n, ok := v.(float64)
	return n, ok && !math.IsNaN(n) && !math.IsInf(n, 0)
}

// Append adds one full read's Port Utilization (health portUtilization:
// { seconds, ports: [{ index, rxBps, txBps, speed }] }) as of at. A port
// with neither rate is left out; one rate missing counts as 0. How many
// ports were added.
func (h *PortHistory) Append(host string, util map[string]any, at time.Time) int {
	if host == "" || util == nil {
		return 0
	}
	secs, ok := finiteNum(util["seconds"])
	list, _ := util["ports"].([]any)
	if !ok || secs <= 0 || len(list) == 0 {
		return 0
	}
	t := float64(at.UnixMilli())
	h.mu.Lock()
	defer h.mu.Unlock()
	ports := h.ports[host]
	if ports == nil {
		ports = map[string]portList{}
		h.ports[host] = ports
	}
	added := 0
	name, _ := json.Marshal(host)
	for _, x := range list {
		m, _ := x.(map[string]any)
		ix, _ := m["index"].(string)
		rx, rxOK := finiteNum(m["rxBps"])
		tx, txOK := finiteNum(m["txBps"])
		if ix == "" || (!rxOK && !txOK) {
			continue
		}
		speed, _ := finiteNum(m["speed"])
		old := ports[ix]
		if n := len(old); n > 0 && old[n-1].T >= t {
			continue
		}
		s := PortSample{T: t, Secs: secs, Rx: rx, Tx: tx, RxMax: rx, TxMax: tx, Speed: speed}
		ports[ix] = consolidate(append(old, s), t)
		h.log.add(append(s.append(append(append(append(append([]byte{'['}, name...), ',', '"'), ix...), '"', ',')), ']'))
		added++
	}
	if added > 0 {
		h.schedule(host)
	}
	return added
}

// tierOf is the bucket a sample of that age falls in (0: kept as read),
// and false when it is too old to keep.
func tierOf(age float64) (float64, bool) {
	for _, tier := range portTiers {
		if age <= tier.upTo {
			return tier.bucket, true
		}
	}
	return 0, false
}

// consolidate merges samples that share a bucket of their age's tier into
// one: averages weighted by time covered, the highest peak, the latest
// time and speed. Samples past the last tier are dropped.
func consolidate(list []PortSample, now float64) []PortSample {
	out := make([]PortSample, 0, len(list))
	lastKey := [2]float64{-1, -1}
	for _, s := range list {
		bucket, keep := tierOf(now - s.T)
		if !keep {
			continue
		}
		key := [2]float64{bucket, -1}
		if bucket > 0 {
			key[1] = math.Floor(s.T / bucket)
		}
		if bucket > 0 && key == lastKey && len(out) > 0 {
			p := &out[len(out)-1]
			total := p.Secs + s.Secs
			if total > 0 {
				p.Rx = math.Round((p.Rx*p.Secs + s.Rx*s.Secs) / total)
				p.Tx = math.Round((p.Tx*p.Secs + s.Tx*s.Secs) / total)
			}
			p.Secs = total
			p.RxMax = math.Max(p.RxMax, s.RxMax)
			p.TxMax = math.Max(p.TxMax, s.TxMax)
			if s.T > p.T {
				p.T = s.T
				if s.Speed > 0 {
					p.Speed = s.Speed
				}
			}
			continue
		}
		out = append(out, s)
		lastKey = key
	}
	return out
}

// Get is one port's samples, only the last sinceMs when given.
func (h *PortHistory) Get(host, index string, sinceMs float64) []Obj {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []Obj{}
	cutoff := nowMs(h.Now()) - sinceMs
	for _, s := range h.ports[host][index] {
		if sinceMs == 0 || s.T >= cutoff {
			out = append(out, s.Obj())
		}
	}
	return out
}

// Ports is each port a switch has history for: its ifIndex, how many
// samples and the first time, in ifIndex order.
func (h *PortHistory) Ports(host string) []Obj {
	h.mu.Lock()
	defer h.mu.Unlock()
	ix := []string{}
	for k := range h.ports[host] {
		ix = append(ix, k)
	}
	sort.Slice(ix, func(i, j int) bool {
		a, b := ix[i], ix[j]
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
	out := []Obj{}
	for _, k := range ix {
		l := h.ports[host][k]
		var from any
		if len(l) > 0 {
			from = l[0].T
		}
		out = append(out, Obj{{K: "index", V: k}, {K: "samples", V: len(l)}, {K: "from", V: from}})
	}
	return out
}

// Forget drops one switch's port history, or every switch's.
func (h *PortHistory) Forget(host string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.log.forgot = true
	if host != "" {
		if _, ok := h.ports[host]; ok {
			delete(h.ports, host)
			h.schedule(host)
		}
		return
	}
	for k := range h.ports {
		delete(h.ports, k)
		h.schedule(k)
	}
}
