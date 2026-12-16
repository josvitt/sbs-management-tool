// Package notify picks, from the events the collector records, the ones
// worth a Windows notification, and keeps the latest of them for the icon
// by the clock to fetch (GET /api/notifications). The icon shows them; the
// server never shows anything itself, since as a service it has no desktop.
//
// What is worth one:
//
//   - a switch stops answering, and answers again;
//   - a switch restarted (its uptime went back);
//   - a critical alert is raised, and cleared.
//
// Warnings are left to the dashboard: "running differs from startup" comes
// with every change made, and others come and go with load. Alerts raised
// by a switch's first judgement after the app starts are already on the
// dashboard, so they are not news either. A restart asked for from the
// app does not notify that the switch stopped and came back, only that it
// restarted.
package notify

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/josvitt/sbs-management-tool/go/internal/store"
)

// Keep is how many notifications the feed holds; older ones are dropped.
const Keep = 100

// ExpectFor is how long, after a restart is asked for, a switch not
// answering and answering again is expected.
const ExpectFor = 15 * time.Minute

// Severity names the icon a notification shows.
const (
	Critical = "critical"
	Warning  = "warning"
	Info     = "info"
)

// Item is one notification. Name is filled in when it is read (Render).
type Item struct {
	Seq      int64  `json:"seq"`
	At       string `json:"at"`
	Host     string `json:"host"`
	Name     string `json:"name"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Text     string `json:"text"`

	kind  string
	area  string
	msg   string
	error string
}

// Feed is the notifications since the app started.
type Feed struct {
	Now func() time.Time

	mu     sync.Mutex
	boot   string
	seq    int64
	items  []Item
	expect map[string]window
}

// window is when a switch asked to restart is expected not to answer.
type window struct{ from, until time.Time }

// New is an empty feed with a boot id of its own: a reader that holds
// another one starts again from the first notification.
func New() *Feed {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return &Feed{Now: time.Now, boot: hex.EncodeToString(b), expect: map[string]window{}}
}

// expectEarly is how long before a scheduled restart its window opens.
const expectEarly = 30 * time.Second

// Expect says host was asked to restart in "in": from then for ExpectFor,
// it not answering and answering again are not notified.
func (f *Feed) Expect(host string, in time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	at := f.Now().Add(in)
	f.expect[host] = window{at.Add(-expectEarly), at.Add(ExpectFor)}
}

// Unexpect says host's restart was called off.
func (f *Feed) Unexpect(host string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.expect, host)
}

func (f *Feed) expected(host string) bool {
	w, ok := f.expect[host]
	if !ok {
		return false
	}
	now := f.Now()
	if now.After(w.until) {
		delete(f.expect, host)
		return false
	}
	return !now.Before(w.from)
}

func field(ev store.Obj, k string) any {
	var v any
	for _, x := range ev {
		if x.K == k {
			v = x.V
		}
	}
	return v
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// Offer is given every event recorded for host (store.Events.OnRecord) and
// keeps the ones worth a notification. It takes no other lock, so the
// collector may call it under its own.
func (f *Feed) Offer(host string, ev store.Obj) {
	it := Item{Host: host, kind: str(field(ev, "type"))}
	switch it.kind {
	case "reachability":
		switch str(field(ev, "state")) {
		case "down":
			it.kind, it.Severity, it.error = "down", Critical, str(field(ev, "error"))
		case "up":
			it.kind, it.Severity = "up", Info
		default:
			return
		}
	case "reboot":
		it.Severity = Warning
	case "alert":
		if str(field(ev, "severity")) != Critical || field(ev, "initial") == true {
			return
		}
		it.area, it.msg = str(field(ev, "area")), str(field(ev, "message"))
		switch str(field(ev, "state")) {
		case "raised":
			it.Severity = Critical
		case "cleared":
			it.kind, it.Severity = "cleared", Info
		default:
			return
		}
	default:
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if (it.kind == "down" || it.kind == "up") && f.expected(host) {
		return
	}
	f.seq++
	it.Seq = f.seq
	it.At = store.ISO(f.Now())
	f.items = append(f.items, it)
	if len(f.items) > Keep {
		f.items = append([]Item(nil), f.items[len(f.items)-Keep:]...)
	}
}

// Page is what a reader is given: the boot id, the newest sequence number,
// and the notifications after the one it asked from.
type Page struct {
	Boot  string `json:"boot"`
	Seq   int64  `json:"seq"`
	Items []Item `json:"items"`
}

// After is the notifications after seq, for a reader that last saw boot.
// A reader of another boot (the app started again) gets them all; a
// negative seq asks only for where the feed is, with no items.
func (f *Feed) After(boot string, seq int64, nameOf func(host string) string) Page {
	f.mu.Lock()
	p := Page{Boot: f.boot, Seq: f.seq, Items: []Item{}}
	if boot != f.boot && seq >= 0 {
		seq = 0
	}
	var got []Item
	if seq >= 0 {
		for _, it := range f.items {
			if it.Seq > seq {
				got = append(got, it)
			}
		}
	}
	f.mu.Unlock()
	for _, it := range got {
		name := ""
		if nameOf != nil {
			name = nameOf(it.Host)
		}
		p.Items = append(p.Items, it.Render(name))
	}
	return p
}

// Render fills in the switch's name (its host when it has none) and the
// title and text, in the words the icon shows.
func (it Item) Render(name string) Item {
	if name == "" {
		name = it.Host
	}
	it.Name = name
	where := it.Host
	if name != it.Host {
		where = name + " (" + it.Host + ")"
	}
	switch it.kind {
	case "down":
		it.Title = name + " isn't answering"
		it.Text = "The app can't reach " + where + ". Check the switch's power and its network link."
		if it.error != "" && it.error != "unreachable" {
			it.Text += " (" + it.error + ")"
		}
	case "up":
		it.Title = name + " is answering again"
		it.Text = "The app can reach " + where + " again."
	case "reboot":
		it.Title = name + " restarted"
		it.Text = "Its uptime went back to zero. Changes that were not saved to the startup configuration are gone."
	case "alert":
		it.Title = name + ": " + it.area
		it.Text = it.msg
	case "cleared":
		it.Title = name + ": " + it.area + " is back to normal"
		it.Text = "Cleared: " + it.msg
	}
	return it
}

// Balloon limits: Windows keeps at most 63 characters of a notification's
// title and 255 of its text.
const (
	titleMax = 63
	textMax  = 255
	listMax  = 4
)

// Summary is what one notification on screen says for the items a reader
// fetched at once: the item itself when there is one, else how many there
// are and the first few titles. Severity is the worst of them.
func Summary(items []Item) (title, text, severity string) {
	if len(items) == 0 {
		return "", "", ""
	}
	severity = Info
	for _, it := range items {
		if rank(it.Severity) > rank(severity) {
			severity = it.Severity
		}
	}
	if len(items) == 1 {
		return cut(items[0].Title, titleMax), cut(items[0].Text, textMax), severity
	}
	title = strconv.Itoa(len(items)) + " new notifications from your switches"
	var lines []string
	for i, it := range items {
		if i == listMax {
			lines = append(lines, "and "+strconv.Itoa(len(items)-listMax)+" more. Open the dashboard to see them all.")
			break
		}
		lines = append(lines, it.Title)
	}
	return cut(title, titleMax), cut(strings.Join(lines, "\n"), textMax), severity
}

func rank(sev string) int {
	switch sev {
	case Critical:
		return 2
	case Warning:
		return 1
	}
	return 0
}

// cut shortens s to at most n UTF-16 units, ending it with "…" when cut.
func cut(s string, n int) string {
	u := utf16.Encode([]rune(s))
	if len(u) <= n {
		return s
	}
	r := []rune(s)
	for len(utf16.Encode(r)) > n-1 {
		r = r[:len(r)-1]
	}
	return strings.TrimRight(string(r), " ") + "…"
}
