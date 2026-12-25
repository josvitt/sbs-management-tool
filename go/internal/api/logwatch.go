package api

import (
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/streams"
)

// ---- the log watch: live from the switch's own log ----
//
// Most switches send no syslog and no trap to this app (nobody pointed them
// here), yet the switch writes every change it notices to its own log: a
// time zone update, a port going down, a new neighbour. While a page shows a
// switch, the newest end of that log is read every few seconds, one GETNEXT
// when nothing is new. Each new row goes to the page (the Events list) and,
// when it names a part of the switch, re-reads that part the way a syslog
// message of that kind does. A row the app already heard as syslog
// re-reads nothing more.

var (
	logWatchEvery = collectorEnvMs("LOG_WATCH_MS", 5000)
	// heardFor: a syslog message re-read this part already; the same row
	// in the log within this time re-reads nothing more.
	heardFor = 2 * time.Minute
	// Rows read in one look, at most: a busier log waits for the next.
	logWatchBatch = 40
	// emptyLog is the "newest row" of a log with none: the switch numbers
	// rows downward from 2147483647, so every row is newer.
	emptyLog = 1 << 31
	// maxHeard is how many syslog messages are remembered: anyone on the
	// network can send one, from any address and with any mnemonic.
	maxHeard = 500
)

// collectorEnvMs is a duration in ms from the environment, or def.
func collectorEnvMs(name string, def int) time.Duration {
	if n := envPort(name); n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return time.Duration(def) * time.Millisecond
}

type logWatch struct {
	s     *Server
	mu    sync.Mutex
	hosts map[string]*watchedLog
	// recent is when a syslog message re-read a part: host + "|" + mnemonic.
	recent map[string]time.Time
	// read is the look itself (a test replaces it): the newest row's index
	// and the rows newer than before, newest first (reads.LogNewest).
	read func(target map[string]any, before int) (newest int, rows reads.L, err error)
}

type watchedLog struct {
	subs map[int]func(v any)
	next int
	stop chan struct{}
}

func newLogWatch(s *Server) *logWatch {
	w := &logWatch{s: s, hosts: map[string]*watchedLog{}, recent: map[string]time.Time{}}
	w.read = w.readSwitch
	return w
}

// readSwitch is one look at the switch's log over SNMP.
func (w *logWatch) readSwitch(target map[string]any, before int) (int, reads.L, error) {
	sess, err := snmpx.Open(snmpx.TargetFrom(target))
	if err != nil {
		return -1, nil, err
	}
	defer sess.Close()
	return reads.New(sess, w.s.MIB).LogNewest(before, logWatchBatch)
}

// heard notes that a syslog message from host re-read its part.
func (w *logWatch) heard(host, mnemonic string) {
	if w == nil || host == "" || mnemonic == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	key := host + "|" + strings.ToUpper(mnemonic)
	oldest := w.forgetOld()
	if _, ok := w.recent[key]; !ok && len(w.recent) >= maxHeard {
		delete(w.recent, oldest)
	}
	w.recent[key] = time.Now()
}

// forgetOld drops the messages heard longer than heardFor ago and answers
// the oldest one left. The caller holds the lock.
func (w *logWatch) forgetOld() (oldest string) {
	now := time.Now()
	for k, at := range w.recent {
		if now.Sub(at) > heardFor {
			delete(w.recent, k)
		} else if oldest == "" || at.Before(w.recent[oldest]) {
			oldest = k
		}
	}
	return oldest
}

// heardRecently is whether a syslog message of this kind re-read host's
// part in the last heardFor.
func (w *logWatch) heardRecently(host, mnemonic string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.forgetOld()
	_, ok := w.recent[host+"|"+strings.ToUpper(mnemonic)]
	return ok
}

// watch starts watching host's log for one page; the answer stops it.
func (w *logWatch) watch(host string, send func(v any)) func() {
	if w == nil || host == "" {
		return func() {}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	h := w.hosts[host]
	if h == nil {
		h = &watchedLog{subs: map[int]func(v any){}, stop: make(chan struct{})}
		w.hosts[host] = h
		go w.run(host, h)
	}
	id := h.next
	h.next++
	h.subs[id] = send
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		delete(h.subs, id)
		if len(h.subs) == 0 && w.hosts[host] == h {
			delete(w.hosts, host)
			close(h.stop)
		}
	}
}

func (w *logWatch) send(h *watchedLog, v any) {
	w.mu.Lock()
	subs := make([]func(any), 0, len(h.subs))
	for _, f := range h.subs {
		subs = append(subs, f)
	}
	w.mu.Unlock()
	for _, f := range subs {
		f(v)
	}
}

// run looks at host's log every logWatchEvery until no page shows it.
func (w *logWatch) run(host string, h *watchedLog) {
	last := -1 // no baseline yet: the first look only learns where the log ends
	tick := time.NewTicker(logWatchEvery)
	defer tick.Stop()
	for {
		if c := w.s.Collector; c != nil {
			if t := c.TargetFor(host); t != nil && !c.HeldForWrite(host) {
				last = w.look(host, h, t, last)
			}
		}
		select {
		case <-h.stop:
			return
		case <-tick.C:
		}
	}
}

// look reads the rows newer than last (the newest row seen) and answers
// the new newest.
func (w *logWatch) look(host string, h *watchedLog, target map[string]any, last int) int {
	if last < 0 {
		newest, _, err := w.read(target, -1)
		if err != nil {
			return -1
		}
		if newest < 0 {
			return emptyLog
		}
		return newest
	}
	newest, rows, err := w.read(target, last)
	if err != nil || newest < 0 {
		return last
	}
	if newest > last {
		// The newest row is older than the one seen: the log was cleared,
		// or the switch restarted and numbers from the top again.
		return newest
	}
	for i := len(rows) - 1; i >= 0; i-- { // oldest first, as they happened
		m, _ := rows[i].(reads.M)
		if m == nil {
			continue
		}
		e := logRowEntry(host, m)
		var r *streams.Refresh
		mn := str(m["mnemonic"])
		if e != nil {
			r = streams.SyslogRefreshFor(*e)
			mn = *e.Mnemonic
		}
		if r != nil && w.heardRecently(host, mn) {
			r = nil // the syslog message of this row re-read it already
		}
		if r != nil {
			w.s.reReadFor(host, "Switch log entry", mn, r)
		}
		out := map[string]any{"host": host, "logEntry": m}
		if r != nil {
			out["refresh"] = r
		}
		w.send(h, out)
	}
	return newest
}

// logRowEntry is a log row as the syslog message it would have been,
// parsed the same way. The facility comes from the text's own
// %FACILITY-S-MNEMONIC: the app column holds only its first 8 characters
// ("TIMEMANA" on .253, 19 Dec 2026). A stack unit's copy ("%STCK SYSL-N-
// UNITTRP: UNIT ID 2,Trap:%TIMEMANAGE-N-...") is read as the message it
// carries.
func logRowEntry(host string, m reads.M) *streams.Entry {
	e := streams.ParseMessage(str(m["text"]), host)
	if e.FacilityMnemonic == nil {
		return nil
	}
	return &e
}

// str is a text value, "" for none.
func str(v any) string {
	if t, ok := v.(string); ok {
		return strings.TrimSpace(t)
	}
	return ""
}
