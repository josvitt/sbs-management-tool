package updater

import (
	"encoding/json"
	"math"
	"strings"
	"time"
)

// ---- update-progress.js: where an update is, for the Updates window ----
//
// A run is kept as the JSON update-progress.js makes, so the version that
// starts after the restart (Go's or Node's) can read last-run.json back.

type stepDef struct{ id, label string }

var steps = []stepDef{
	{"download", "Download the release"},
	{"unpack", "Unpack it"},
	{"verify", "Check it is the right version"},
	{"dependencies", "Check its dependencies"},
	{"selfcheck", "Check the new version loads"},
	{"restart", "Restart into the new version"},
}

// DefaultMs is DEFAULT_MS: first-update guesses.
var DefaultMs = map[string]float64{"download": 15000, "unpack": 3000, "verify": 1000, "dependencies": 90000, "selfcheck": 10000, "restart": 30000}

// BundledDependenciesMs is BUNDLED_DEPENDENCIES_MS.
const BundledDependenciesMs = 1000

const maxLog = 400

// Step is one step of a run.
type Step struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	State     string   `json:"state"`
	EstMs     float64  `json:"estMs"`
	StartedAt *float64 `json:"startedAt"`
	EndedAt   *float64 `json:"endedAt"`
	Fraction  *float64 `json:"fraction"`
	Detail    any      `json:"detail"`
}

// LogLine is one line of a run's log, at ms after its start.
type LogLine struct {
	At   float64 `json:"at"`
	Text string  `json:"text"`
}

// Run is a run as last-run.json holds it.
type Run struct {
	Version   string    `json:"version"`
	From      string    `json:"from"`
	StartedAt float64   `json:"startedAt"`
	EndedAt   *float64  `json:"endedAt"`
	State     string    `json:"state"` // running | restarting | done | failed
	Basis     string    `json:"basis"`
	Steps     []*Step   `json:"steps"`
	Log       []LogLine `json:"log"`
	Error     *string   `json:"error"`
}

// Clock is milliseconds since the epoch (Date.now).
type Clock func() float64

func wallClock() float64 { return float64(time.Now().UnixMilli()) }

func numPositive(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok && f > 0
}

// NewRun is createRun.
func NewRun(version, from string, timings map[string]any, now Clock, estMs map[string]float64) *Tracker {
	if now == nil {
		now = wallClock
	}
	t, _ := timings["steps"].(map[string]any)
	r := &Run{Version: version, From: from, StartedAt: now(), State: "running", Basis: "guess", Log: []LogLine{}}
	if t != nil {
		r.Basis = "last"
	}
	for _, s := range steps {
		est := DefaultMs[s.id]
		if v, ok := numPositive(t[s.id]); ok {
			est = v
		}
		if v := estMs[s.id]; v > 0 {
			est = v
		}
		r.Steps = append(r.Steps, &Step{ID: s.id, Label: s.label, State: "pending", EstMs: est})
	}
	return Track(r, now)
}

// RunFrom reads a run back from its JSON (last-run.json), or nil.
func RunFrom(m map[string]any) *Run {
	if m == nil {
		return nil
	}
	b, _ := json.Marshal(m)
	var r Run
	if json.Unmarshal(b, &r) != nil {
		return nil
	}
	if r.Log == nil {
		r.Log = []LogLine{}
	}
	return &r
}

// Tracker is track: a run's step calls.
type Tracker struct {
	Run   *Run
	clock Clock
}

// Track is track.
func Track(r *Run, now Clock) *Tracker {
	if now == nil {
		now = wallClock
	}
	return &Tracker{Run: r, clock: now}
}

func (t *Tracker) step(id string) *Step {
	for _, s := range t.Run.Steps {
		if s.ID == id {
			return s
		}
	}
	return &Step{ID: id}
}

func ptr(f float64) *float64 { return &f }

// jsSlice500 is String.slice(0, 500), counted in UTF-16 units.
func jsSlice500(s string) string {
	n := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if n+w > 500 {
			return s[:i]
		}
		n += w
	}
	return s
}

// Line adds text to the log, a line at a time.
func (t *Tracker) Line(text string) {
	at := t.clock() - t.Run.StartedAt
	for _, one := range splitLines(text) {
		if strings.TrimSpace(one) == "" {
			continue
		}
		t.Run.Log = append(t.Run.Log, LogLine{At: at, Text: jsSlice500(one)})
	}
	if len(t.Run.Log) > maxLog {
		t.Run.Log = append([]LogLine{}, t.Run.Log[len(t.Run.Log)-maxLog:]...)
	}
}

func splitLines(s string) []string {
	return strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
}

// Begin starts a step.
func (t *Tracker) Begin(id, text string) {
	s := t.step(id)
	s.State = "running"
	s.StartedAt = ptr(t.clock())
	if id == "restart" {
		t.Run.State = "restarting"
	}
	if text == "" {
		text = s.Label
	}
	t.Line(text)
}

// Progress sets a step's fraction (0..1, or nil) and detail.
func (t *Tracker) Progress(id string, fraction *float64, detail any) {
	s := t.step(id)
	if fraction == nil {
		s.Fraction = nil
	} else {
		s.Fraction = ptr(math.Max(0, math.Min(1, *fraction)))
	}
	if detail != nil {
		s.Detail = detail
	}
}

// End finishes a step.
func (t *Tracker) End(id, text string) {
	s := t.step(id)
	s.State = "done"
	s.EndedAt = ptr(t.clock())
	s.Fraction = ptr(1)
	if text != "" {
		t.Line(text)
	}
	for _, x := range t.Run.Steps {
		if x.State != "done" {
			return
		}
	}
	t.Run.State = "done"
	t.Run.EndedAt = s.EndedAt
}

// Fail ends the run as failed.
func (t *Tracker) Fail(message string) {
	for _, s := range t.Run.Steps {
		if s.State == "running" {
			s.State = "failed"
			s.EndedAt = ptr(t.clock())
			break
		}
	}
	t.Run.State = "failed"
	t.Run.EndedAt = ptr(t.clock())
	t.Run.Error = &message
	t.Line("Stopped: " + message)
}

// Estimate is estimate: { elapsedMs, remainingMs, fraction, slow }.
func Estimate(r *Run, now float64) map[string]any {
	if r == nil {
		return nil
	}
	end := now
	if r.EndedAt != nil {
		end = *r.EndedAt
	}
	total := 0.0
	for _, s := range r.Steps {
		total += s.EstMs
	}
	if total == 0 {
		total = 1
	}
	doneWeight, remaining, slow := 0.0, 0.0, false
	for _, s := range r.Steps {
		switch s.State {
		case "done":
			doneWeight += s.EstMs
			continue
		case "pending":
			remaining += s.EstMs
			continue
		case "running":
		default:
			continue
		}
		started := 0.0
		if s.StartedAt != nil {
			started = *s.StartedAt
		}
		inStep := now - started
		var f float64
		if s.Fraction != nil && *s.Fraction > 0.05 && *s.Fraction < 1 {
			f = *s.Fraction
			remaining += inStep * (1 - f) / f
		} else {
			if s.Fraction == nil {
				f = math.Min(0.95, inStep/s.EstMs)
			} else {
				f = *s.Fraction
			}
			remaining += math.Max(0, s.EstMs-inStep)
			if s.Fraction == nil && inStep > s.EstMs*1.5 {
				slow = true
			}
		}
		doneWeight += s.EstMs * f
	}
	ended := r.State == "done" || r.State == "failed"
	out := map[string]any{"elapsedMs": end - r.StartedAt, "slow": slow}
	if ended {
		out["remainingMs"] = nil
	} else {
		out["remainingMs"] = math.Round(remaining)
	}
	if r.State == "done" {
		out["fraction"] = 1.0
	} else {
		out["fraction"] = math.Min(0.99, doneWeight/total)
	}
	return out
}

// TimingsOf is timingsOf: the step durations of a finished run.
func TimingsOf(r *Run, previous map[string]any) map[string]any {
	st := map[string]any{}
	if p, ok := previous["steps"].(map[string]any); ok {
		for k, v := range p {
			st[k] = v
		}
	}
	for _, s := range r.Steps {
		if s.State == "done" && s.StartedAt != nil && s.EndedAt != nil && *s.StartedAt != 0 && *s.EndedAt != 0 {
			st[s.ID] = *s.EndedAt - *s.StartedAt
		}
	}
	var bytes any
	for _, s := range r.Steps {
		if s.ID == "download" {
			if d, ok := s.Detail.(map[string]any); ok {
				if b, ok := d["bytes"].(float64); ok && b != 0 {
					bytes = b
				}
			}
		}
	}
	if bytes == nil {
		if b, ok := previous["bytes"]; ok && b != nil && b != 0.0 {
			bytes = b
		}
	}
	return map[string]any{"at": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "steps": st, "bytes": bytes}
}
