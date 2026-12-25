package store

import (
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

const (
	day   = 24 * 60 * 60 * 1000
	week  = 7 * day
	month = 30 * day
)

// SampleKeys are the numbers a sample may carry, in order.
var SampleKeys = []string{"cpu", "poeW", "cpuPps", "temp", "fan"}

// Sample is one point: its time (ms) and the numbers read then:
// V in SampleKeys order, Has a bit for each it has.
type Sample struct {
	T   float64
	V   [5]float64
	Has uint8
}

// appendNum writes a number as JSON; whole ones the quick way.
func appendNum(b []byte, f float64) []byte {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.AppendInt(b, int64(f), 10)
	}
	x, _ := json.Marshal(f)
	return append(b, x...)
}

// append writes { t, cpu, poeW, cpuPps, temp, fan } with only the numbers
// it has.
func (s Sample) append(b []byte) []byte {
	b = append(b, `{"t":`...)
	b = appendNum(b, s.T)
	for i, k := range SampleKeys {
		if s.Has&(1<<i) != 0 {
			b = append(b, ',', '"')
			b = append(b, k...)
			b = append(b, '"', ':')
			b = appendNum(b, s.V[i])
		}
	}
	return append(b, '}')
}

// MarshalJSON writes the sample as history.json holds it.
func (s Sample) MarshalJSON() ([]byte, error) { return s.append(nil), nil }

// Samples marshals as one array.
type Samples []Sample

// MarshalJSON writes the array in one go: a month is over 40,000 samples.
func (l Samples) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, len(l)*76+2)
	b = append(b, '[')
	for i, s := range l {
		if i > 0 {
			b = append(b, ',')
		}
		b = s.append(b)
	}
	return append(b, ']'), nil
}

// UnmarshalJSON reads a sample as history.json holds it.
func (s *Sample) UnmarshalJSON(b []byte) error {
	var m struct {
		T                            float64
		Cpu, PoeW, CpuPps, Temp, Fan *float64
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	*s = Sample{T: m.T}
	for i, p := range []*float64{m.Cpu, m.PoeW, m.CpuPps, m.Temp, m.Fan} {
		if p != nil {
			s.V[i], s.Has = *p, s.Has|1<<i
		}
	}
	return nil
}

// History is the metric history: per switch, samples kept at
// full resolution for a week, one per five minutes to a month, one an hour
// beyond. New samples are appended to a backlog, batched; history.json is
// written whole once an hour and on shutdown.
type History struct {
	file   string
	mu     sync.Mutex
	order  []string
	series map[string][]Sample
	dirty  bool
	log    backlog
	write  sync.Mutex // one write at a time
	timer  *time.Timer
	// Now is the clock (tests set it).
	Now func() time.Time
}

// NewHistory loads appDir/history.json.
func NewHistory(appDir string) *History {
	h := &History{file: filepath.Join(appDir, "history.json"), series: map[string][]Sample{}, Now: time.Now,
		log: newBacklog(appDir, "metrics.log")}
	h.load()
	h.log.replay(h.Now(), h.replayed)
	return h
}

func nowMs(t time.Time) float64 { return float64(t.UnixMilli()) }

func (h *History) load() {
	b, err := os.ReadFile(h.file)
	if err != nil {
		return
	}
	var parsed struct {
		Series json.RawMessage `json:"series"`
	}
	if err := json.Unmarshal(b, &parsed); err != nil {
		log.Printf("[history] Could not read the history file; starting a new one: %v", err)
		return
	}
	// Keep the hosts in the file's order.
	dec := json.NewDecoder(bytesReader(parsed.Series))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return
	}
	total := 0
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return
		}
		host, _ := t.(string)
		var raw json.RawMessage
		if dec.Decode(&raw) != nil {
			return
		}
		var list []Sample
		if json.Unmarshal(raw, &list) != nil {
			continue
		}
		if _, ok := h.series[host]; !ok {
			h.order = append(h.order, host)
		}
		h.series[host] = list
		total += len(list)
	}
	log.Printf("[history] Loaded metric history: %d switches, %d samples", len(h.series), total)
}

// replayed takes a backlog line, [host, sample], unless history.json has it.
func (h *History) replayed(v []json.RawMessage) {
	var host string
	var s Sample
	if len(v) != 2 || json.Unmarshal(v[0], &host) != nil || json.Unmarshal(v[1], &s) != nil {
		return
	}
	l, ok := h.series[host]
	if len(l) > 0 && l[len(l)-1].T >= s.T {
		return
	}
	if !ok {
		h.order = append(h.order, host)
	}
	h.series[host] = append(l, s)
}

// writeNow appends the new samples to the backlog, and writes history.json
// when whole says so or its hour is up.
func (h *History) writeNow(whole bool) {
	h.write.Lock()
	defer h.write.Unlock()
	h.mu.Lock()
	lines := h.log.lines
	h.log.lines = nil
	whole = h.dirty && (whole || h.log.due(h.Now()))
	var out Obj
	if whole {
		h.dirty, h.log.forgot, h.log.wholeAt = false, false, h.Now()
		series := Obj{}
		for _, host := range h.order {
			series = append(series, Field{K: host, V: append(Samples{}, h.series[host]...)})
		}
		out = Obj{{K: "savedAt", V: ISO(h.Now())}, {K: "series", V: series}}
	}
	h.mu.Unlock()
	if err := h.log.write(lines); err != nil {
		log.Printf("[history] Could not write the new samples: %v", err)
	}
	if !whole {
		return
	}
	b, err := Marshal(out)
	if err == nil {
		err = WriteFileAtomic(h.file, b, 0)
	}
	if err != nil {
		log.Printf("[history] Could not write the history file: %v", err)
		h.mu.Lock() // the backlog still has the samples
		h.dirty, h.log.wholeAt = true, time.Time{}
		h.mu.Unlock()
		return
	}
	h.log.clear()
}

// schedule batches the write: one every 20 s at most. Holds h.mu.
func (h *History) schedule() {
	h.dirty = true
	if h.timer != nil {
		return
	}
	h.timer = time.AfterFunc(20*time.Second, func() {
		h.mu.Lock()
		h.timer = nil
		h.mu.Unlock()
		h.writeNow(false)
	})
}

// Flush writes what is pending now (on shutdown).
func (h *History) Flush() {
	h.mu.Lock()
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
	h.mu.Unlock()
	h.writeNow(true)
}

func thin(samples []Sample, now float64) []Sample {
	out := []Sample{}
	var lastKept float64
	have := false
	for _, s := range samples {
		age := now - s.T
		spacing := 0.0
		if age > week {
			spacing = 60 * 60 * 1000
			if age <= month {
				spacing = 5 * 60 * 1000
			}
		}
		if !have || s.T-lastKept >= spacing {
			out = append(out, s)
			lastKept, have = s.T, true
		}
	}
	return out
}

// Append is append: samples newer than the last one kept; how many were added.
// Each raw sample's values go through num (JavaScript's Number).
func (h *History) Append(host string, samples []map[string]any, num func(any) float64) int {
	if host == "" || len(samples) == 0 {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	list := append([]Sample{}, h.series[host]...)
	known := 0.0
	if len(list) > 0 {
		known = list[len(list)-1].T
	}
	added := 0
	for _, raw := range samples {
		tv, ok := raw["t"]
		t := math.NaN()
		if ok {
			t = num(tv)
		}
		if math.IsNaN(t) || math.IsInf(t, 0) || t <= known {
			continue
		}
		s := Sample{T: t}
		for i, k := range SampleKeys {
			v, ok := raw[k]
			if !ok || v == nil {
				continue
			}
			if n := num(v); !math.IsNaN(n) && !math.IsInf(n, 0) {
				s.V[i], s.Has = n, s.Has|1<<i
			}
		}
		if s.Has != 0 {
			list = append(list, s)
			name, _ := json.Marshal(host)
			h.log.add(append(s.append(append(append([]byte{'['}, name...), ',')), ']'))
			added++
		}
	}
	if added == 0 {
		return 0
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].T < list[j].T })
	if _, ok := h.series[host]; !ok {
		h.order = append(h.order, host)
	}
	h.series[host] = thin(list, nowMs(h.Now()))
	h.schedule()
	return added
}

// Get is get: a switch's samples, only the last sinceMs when given.
func (h *History) Get(host string, sinceMs float64) Samples {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.series[host]
	out := Samples{}
	cutoff := nowMs(h.Now()) - sinceMs
	for _, s := range list {
		if sinceMs == 0 || s.T >= cutoff {
			out = append(out, s)
		}
	}
	return out
}

// After is a switch's samples later than t.
func (h *History) After(host string, t float64) Samples {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.series[host]
	return append(Samples{}, list[sort.Search(len(list), func(i int) bool { return list[i].T > t }):]...)
}

// Hosts is hosts: each switch with its sample count and first time.
func (h *History) Hosts() []Obj {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []Obj{}
	for _, host := range h.order {
		list := h.series[host]
		var from any
		if len(list) > 0 {
			from = list[0].T
		}
		out = append(out, Obj{{K: "host", V: host}, {K: "samples", V: len(list)}, {K: "from", V: from}})
	}
	return out
}

// Forget is forget: one switch's samples, or every one.
func (h *History) Forget(host string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.log.forgot = true
	if host != "" {
		if _, ok := h.series[host]; ok {
			delete(h.series, host)
			for i, x := range h.order {
				if x == host {
					h.order = append(h.order[:i:i], h.order[i+1:]...)
					break
				}
			}
		}
	} else {
		h.series = map[string][]Sample{}
		h.order = nil
	}
	h.schedule()
}
