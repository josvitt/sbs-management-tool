package notify

import (
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/josvitt/sbs-management-tool/go/internal/store"
)

func ev(kv ...any) store.Obj {
	o := store.Obj{}
	for i := 0; i+1 < len(kv); i += 2 {
		o = append(o, store.Field{K: kv[i].(string), V: kv[i+1]})
	}
	return o
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newFeed() (*Feed, *clock) {
	c := &clock{time.Date(2026, 12, 16, 8, 0, 0, 0, time.UTC)}
	f := New()
	f.Now = c.now
	return f, c
}

func TestOfferKeepsOnlyWhatIsNews(t *testing.T) {
	f, _ := newFeed()
	h := "192.0.2.10"
	f.Offer(h, ev("type", "reachability", "state", "down", "error", "Request timeout"))
	f.Offer(h, ev("type", "reachability", "state", "up"))
	f.Offer(h, ev("type", "reboot", "fromTicks", 500.0, "toTicks", 10.0))
	f.Offer(h, ev("type", "alert", "state", "raised", "severity", "critical", "area", "Power", "message", "PSU 1: critical"))
	f.Offer(h, ev("type", "alert", "state", "cleared", "severity", "critical", "area", "Power", "message", "PSU 1: critical"))
	// Not news: warnings, what the first judgement found, config changes.
	f.Offer(h, ev("type", "alert", "state", "raised", "severity", "warning", "area", "CPU", "message", "CPU at 90%"))
	f.Offer(h, ev("type", "alert", "state", "raised", "severity", "critical", "area", "Cooling", "message", "Fan 1: critical", "initial", true))
	f.Offer(h, ev("type", "config-change", "hash", "a"))

	p := f.After("", 0, func(string) string { return "core-sw" })
	if len(p.Items) != 5 || p.Seq != 5 {
		t.Fatalf("got %d items, seq %d: %+v", len(p.Items), p.Seq, p.Items)
	}
	want := []struct{ title, sev string }{
		{"core-sw isn't answering", Critical},
		{"core-sw is answering again", Info},
		{"core-sw restarted", Warning},
		{"core-sw: Power", Critical},
		{"core-sw: Power is back to normal", Info},
	}
	for i, w := range want {
		if p.Items[i].Title != w.title || p.Items[i].Severity != w.sev {
			t.Errorf("item %d: %q %s, want %q %s", i, p.Items[i].Title, p.Items[i].Severity, w.title, w.sev)
		}
	}
	if !strings.Contains(p.Items[0].Text, "core-sw (192.0.2.10)") || !strings.Contains(p.Items[0].Text, "(Request timeout)") {
		t.Errorf("down text: %q", p.Items[0].Text)
	}
	if p.Items[3].Text != "PSU 1: critical" || p.Items[4].Text != "Cleared: PSU 1: critical" {
		t.Errorf("alert texts: %q / %q", p.Items[3].Text, p.Items[4].Text)
	}
}

func TestNameFallsBackToHost(t *testing.T) {
	f, _ := newFeed()
	f.Offer("192.0.2.10", ev("type", "reachability", "state", "down", "error", "unreachable"))
	it := f.After("", 0, nil).Items[0]
	if it.Title != "192.0.2.10 isn't answering" || it.Name != "192.0.2.10" {
		t.Fatalf("%+v", it)
	}
	if strings.Contains(it.Text, "(unreachable)") || strings.Contains(it.Text, "(192.0.2.10)") {
		t.Fatalf("text repeats itself: %q", it.Text)
	}
}

func TestAfterPagesAndBoot(t *testing.T) {
	f, _ := newFeed()
	h := "192.0.2.10"
	f.Offer(h, ev("type", "reboot"))
	// A reader starting out learns where the feed is, and gets nothing old.
	p := f.After("", -1, nil)
	if len(p.Items) != 0 || p.Seq != 1 || p.Boot == "" {
		t.Fatalf("start: %+v", p)
	}
	f.Offer(h, ev("type", "reachability", "state", "down"))
	p2 := f.After(p.Boot, p.Seq, nil)
	if len(p2.Items) != 1 || p2.Items[0].Seq != 2 {
		t.Fatalf("next: %+v", p2)
	}
	if p3 := f.After(p.Boot, p2.Seq, nil); len(p3.Items) != 0 {
		t.Fatalf("nothing new: %+v", p3)
	}
	// The app started again: a reader of the old boot gets everything.
	if p4 := f.After("old", 7, nil); len(p4.Items) != 2 {
		t.Fatalf("other boot: %+v", p4)
	}
}

func TestFeedKeepsTheNewest(t *testing.T) {
	f, _ := newFeed()
	for i := 0; i < Keep+20; i++ {
		f.Offer("h", ev("type", "reboot"))
	}
	p := f.After("", 0, nil)
	if len(p.Items) != Keep || p.Items[0].Seq != 21 || p.Seq != Keep+20 {
		t.Fatalf("%d items from %d, seq %d", len(p.Items), p.Items[0].Seq, p.Seq)
	}
}

func TestAskedRestartIsNotAnOutage(t *testing.T) {
	f, c := newFeed()
	h := "192.0.2.10"
	f.Expect(h, 0)
	f.Offer(h, ev("type", "reachability", "state", "down"))
	f.Offer(h, ev("type", "reboot"))
	f.Offer(h, ev("type", "reachability", "state", "up"))
	p := f.After("", 0, nil)
	if len(p.Items) != 1 || p.Items[0].Title != h+" restarted" {
		t.Fatalf("%+v", p.Items)
	}
	// Once the window has passed, an outage is news again.
	c.t = c.t.Add(ExpectFor + time.Second)
	f.Offer(h, ev("type", "reachability", "state", "down"))
	if p := f.After("", 0, nil); len(p.Items) != 2 {
		t.Fatalf("after the window: %+v", p.Items)
	}
}

func TestScheduledRestartWindow(t *testing.T) {
	f, c := newFeed()
	h := "192.0.2.10"
	f.Expect(h, time.Hour)
	// Before the restart is due, an outage is news.
	f.Offer(h, ev("type", "reachability", "state", "down"))
	c.t = c.t.Add(time.Hour)
	f.Offer(h, ev("type", "reachability", "state", "up"))
	if p := f.After("", 0, nil); len(p.Items) != 1 || p.Items[0].Severity != Critical {
		t.Fatalf("%+v", p.Items)
	}
	// Called off: news again.
	f.Unexpect(h)
	f.Offer(h, ev("type", "reachability", "state", "down"))
	if p := f.After("", 0, nil); len(p.Items) != 2 {
		t.Fatalf("called off: %+v", p.Items)
	}
}

func TestSummary(t *testing.T) {
	if a, b, c := Summary(nil); a+b+c != "" {
		t.Fatal("nothing to say")
	}
	one := []Item{{Title: "sw1 restarted", Text: "Its uptime went back to zero.", Severity: Warning}}
	if ti, tx, sev := Summary(one); ti != "sw1 restarted" || tx != "Its uptime went back to zero." || sev != Warning {
		t.Fatalf("%q %q %q", ti, tx, sev)
	}
	var many []Item
	for _, s := range []string{Info, Critical, Warning, Info, Info, Info} {
		many = append(many, Item{Title: "sw " + s, Severity: s})
	}
	ti, tx, sev := Summary(many)
	if ti != "6 new notifications from your switches" || sev != Critical {
		t.Fatalf("%q %q", ti, sev)
	}
	lines := strings.Split(tx, "\n")
	if len(lines) != 5 || lines[0] != "sw info" || lines[4] != "and 2 more. Open the dashboard to see them all." {
		t.Fatalf("%q", tx)
	}
}

func TestCutFitsWindows(t *testing.T) {
	long := strings.Repeat("é", 300)
	got := cut(long, textMax)
	if n := len(utf16.Encode([]rune(got))); n > textMax || !strings.HasSuffix(got, "…") {
		t.Fatalf("%d units", n)
	}
	if cut("short", textMax) != "short" {
		t.Fatal("cut a short text")
	}
}
