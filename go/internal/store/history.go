package store

import (
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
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

// Sample is one point: its time (ms) and the numbers read then.
type Sample struct {
	T    float64
	Vals map[string]float64
}

// MarshalJSON writes { t, cpu, poeW, cpuPps, temp, fan } with only the
// numbers it has.
func (s Sample) MarshalJSON() ([]byte, error) {
	o := Obj{{K: "t", V: s.T}}
	for _, k := range SampleKeys {
		if v, ok := s.Vals[k]; ok {
			o = append(o, Field{K: k, V: v})
		}
	}
	return o.MarshalJSON()
}

// UnmarshalJSON reads a sample as history.json holds it.
func (s *Sample) UnmarshalJSON(b []byte) error {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	s.T, _ = m["t"].(float64)
	s.Vals = map[string]float64{}
	for _, k := range SampleKeys {
		if v, ok := m[k].(float64); ok {
			s.Vals[k] = v
		}
	}
	return nil
}

// History is the metric history (history.js): per switch, samples kept at
// full resolution for a week, one per five minutes to a month, one an hour
// beyond. Written to history.json, batched.
type History struct {
	file   string
	mu     sync.Mutex
	order  []string
	series map[string][]Sample
	dirty  bool
	timer  *time.Timer
	// Now is the clock (tests set it).
	Now func() time.Time
}

// NewHistory loads appDir/history.json.
func NewHistory(appDir string) *History {
	h := &History{file: filepath.Join(appDir, "history.json"), series: map[string][]Sample{}, Now: time.Now}
	h.load()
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

func (h *History) writeNow() {
	h.mu.Lock()
	if !h.dirty {
		h.mu.Unlock()
		return
	}
	h.dirty = false
	series := Obj{}
	for _, host := range h.order {
		series = append(series, Field{K: host, V: append([]Sample{}, h.series[host]...)})
	}
	out := Obj{{K: "savedAt", V: ISO(h.Now())}, {K: "series", V: series}}
	h.mu.Unlock()
	b, err := Marshal(out)
	if err == nil {
		err = WriteFileAtomic(h.file, b, 0)
	}
	if err != nil {
		log.Printf("[history] Could not write the history file: %v", err)
	}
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
		h.writeNow()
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
	h.writeNow()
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
		s := Sample{T: t, Vals: map[string]float64{}}
		for _, k := range SampleKeys {
			v, ok := raw[k]
			if !ok || v == nil {
				continue
			}
			if n := num(v); !math.IsNaN(n) && !math.IsInf(n, 0) {
				s.Vals[k] = n
			}
		}
		if len(s.Vals) > 0 {
			list = append(list, s)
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
func (h *History) Get(host string, sinceMs float64) []Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	list := h.series[host]
	out := []Sample{}
	cutoff := nowMs(h.Now()) - sinceMs
	for _, s := range list {
		if sinceMs == 0 || s.T >= cutoff {
			out = append(out, s)
		}
	}
	return out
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
