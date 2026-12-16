package store

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The event log: one rotating JSONL file per switch under
// logs/events/.
const (
	eventsMaxBytes = 5 * 1024 * 1024
	eventsKeep     = 10
)

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// Events is the event log of one install folder.
type Events struct {
	Dir string
	Now func() time.Time
	// OnRecord, when set, is given every event as it is recorded (the
	// notifications, internal/notify). It must not wait on the collector.
	OnRecord func(host string, event Obj)
}

// NewEvents is the event log under appDir/logs/events.
func NewEvents(appDir string) *Events {
	return &Events{Dir: filepath.Join(appDir, "logs", "events"), Now: time.Now}
}

// FileFor is fileFor: the host made safe as a file name.
func (e *Events) FileFor(host string) string {
	if host == "" {
		host = "unknown"
	}
	safe := unsafeName.ReplaceAllString(host, "_")
	lead := len(safe) - len(strings.TrimLeft(safe, "."))
	safe = strings.Repeat("_", lead) + safe[lead:]
	return filepath.Join(e.Dir, safe+".log")
}

// ISO is Date.toISOString.
func ISO(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// Record is record: { at, host, ...event } appended to the host's log.
func (e *Events) Record(host string, event Obj) Obj {
	rec := append(Obj{{K: "at", V: ISO(e.Now())}, {K: "host", V: host}}, event...)
	if b, err := Marshal(rec); err == nil {
		AppendLine(e.FileFor(host), string(b), eventsMaxBytes, eventsKeep)
	}
	if e.OnRecord != nil {
		e.OnRecord(host, event)
	}
	return rec
}

// RecentOpts are recent's options.
type RecentOpts struct {
	Limit, Generations int
	Type               string
	Since              float64
}

// Recent is recent: a host's events, oldest first.
func (e *Events) Recent(host string, o RecentOpts) []json.RawMessage {
	// No more generations exist than the log keeps; the count comes from a
	// query string, so a larger one only costs memory.
	lines := ReadLines(e.FileFor(host), 5000, min(o.Generations, eventsKeep))
	out := []json.RawMessage{}
	for _, ln := range lines {
		var rec map[string]any
		if json.Unmarshal([]byte(ln), &rec) != nil || rec == nil {
			continue
		}
		if o.Type != "" && rec["type"] != o.Type {
			continue
		}
		if o.Since != 0 {
			if at, ok := rec["at"].(string); ok {
				if t, err := time.Parse(time.RFC3339Nano, at); err == nil && float64(t.UnixMilli()) < o.Since {
					continue
				}
			}
		}
		out = append(out, json.RawMessage(ln))
	}
	limit := o.Limit
	if limit <= 0 {
		limit = 200
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}
