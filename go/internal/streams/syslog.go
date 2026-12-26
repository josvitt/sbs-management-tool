// Package streams is the app's receivers for what a switch sends without
// being asked: syslog and SNMP traps and informs,
// with the part of the switch a trap makes stale.
//
// Messages are held in memory, in a bounded ring per source, and the server
// also writes each one to logs/<kind>/<source>.log.
package streams

import (
	"errors"
	"log"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// DefaultSyslogPort is the syslog receiver's port when SYSLOG_PORT is unset.
const DefaultSyslogPort = 514

const syslogPerSource = 2000

// RFC 3164: PRI = facility * 8 + severity.
var (
	Severities = []string{"Emergency", "Alert", "Critical", "Error", "Warning", "Notice", "Info", "Debug"}
	Facilities = []string{"kernel", "user", "mail", "daemon", "auth", "syslog", "lpr", "news",
		"uucp", "cron", "authpriv", "ftp", "ntp", "audit", "alert", "clock",
		"local0", "local1", "local2", "local3", "local4", "local5", "local6", "local7"}
)

// Entry is one syslog message as syslog.js parseMessage shapes it; the JSON
// keys are in its order.
type Entry struct {
	From             string  `json:"from"`
	Raw              string  `json:"raw"`
	At               string  `json:"at"`
	Severity         *int    `json:"severity"`
	SeverityName     string  `json:"severityName"`
	Facility         *int    `json:"facility"`
	FacilityName     *string `json:"facilityName"`
	Host             *string `json:"host"`
	Tag              *string `json:"tag"`
	Message          string  `json:"message"`
	Mnemonic         *string `json:"mnemonic"`
	Timestamp        *string `json:"timestamp,omitempty"`
	FacilityMnemonic *string `json:"facilityMnemonic,omitempty"`
	// Refresh is the part of the switch the message says changed
	// (SyslogRefreshFor), so an open page re-reads it as for a trap.
	Refresh *Refresh `json:"refresh,omitempty"`
}

// nowISO is new Date().toISOString().
func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func sp(s string) *string { return &s }

var (
	priRe   = regexp.MustCompile(`^<(\d{1,3})>`)
	v5424Re = regexp.MustCompile(`(?s)^1\s+(\S+)\s+(\S+)\s+(\S+)\s+\S+\s+\S+\s+(?:\[[^\]]*\]|-)\s*(.*)$`)
	v3164Re = regexp.MustCompile(`(?s)^([A-Z][a-z]{2}\s+\d{1,2}\s+\d{2}:\d{2}:\d{2})\s+(\S+)\s+(.*)$`)
	tagRe   = regexp.MustCompile(`(?s)^([\w.\-/]+)(?:\[(\d+)\])?:\s*(.*)$`)
	// %FACILITY-S-MNEMONIC: the facility can be mixed case and the mnemonic
	// can hold hyphens ("%Entity-I-SEND-ENT-CONF-CHANGE-TRAP:" on .253).
	ciscoRe = regexp.MustCompile(`(?s)%%?([A-Za-z0-9_]+(?:-[A-Za-z0-9_]+)*?)-([A-Z])-(\w+(?:-\w+)*)\s*:\s*(.*)$`)
	// A switch names a community it makes or removes in its log ("%POLICYSNMP-I-
	// COMMUNCR8: SNMP community <name> with ro access has been created", .253,
	// 26 Dec 2026). It is as good as a password, and these messages are kept in
	// a plain file, so the name is taken out as the message arrives.
	communityRe = regexp.MustCompile(`(?is)(\bSNMP community )(.+?)( (?:with|has|was|is)\b|$)`)
	trailNul    = regexp.MustCompile("\x00+$")
)

// severityLetter is the switch's own severity letter, when there is no PRI.
var severityLetter = map[string]int{"F": 0, "M": 0, "A": 1, "C": 2, "E": 3, "W": 4, "N": 5, "P": 5, "I": 6, "D": 7}

// ParseMessage is RFC 3164 or RFC 5424, and the
// switch's %FACILITY-S-MNEMONIC marker inside the message.
func ParseMessage(text, from string) Entry {
	raw := strings.TrimSpace(trailNul.ReplaceAllString(strings.ToValidUTF8(text, "�"), ""))
	raw = communityRe.ReplaceAllString(raw, "${1}(hidden)${3}")
	out := Entry{From: from, Raw: raw, At: nowISO(), SeverityName: "Unknown", Message: raw}

	rest := raw
	if m := priRe.FindStringSubmatch(rest); m != nil {
		v, _ := strconv.Atoi(m[1])
		sev, fac := v&0x07, v>>3
		out.Severity, out.Facility = &sev, &fac
		out.SeverityName = Severities[sev]
		if fac < len(Facilities) {
			out.FacilityName = sp(Facilities[fac])
		} else {
			out.FacilityName = sp("facility " + strconv.Itoa(fac))
		}
		rest = rest[len(m[0]):]
	}

	if m := v5424Re.FindStringSubmatch(rest); m != nil {
		out.Timestamp = sp(m[1])
		if m[2] != "-" {
			out.Host = sp(m[2])
		}
		if m[3] != "-" {
			out.Tag = sp(m[3])
		}
		out.Message = m[4]
	} else {
		if m := v3164Re.FindStringSubmatch(rest); m != nil {
			out.Timestamp = sp(m[1])
			out.Host = sp(m[2])
			out.Message = m[3]
		} else {
			out.Message = rest
		}
		if m := tagRe.FindStringSubmatch(out.Message); m != nil {
			out.Tag = sp(m[1])
			out.Message = m[3]
		}
	}

	if m := ciscoRe.FindStringSubmatch(out.Message); m != nil {
		out.Mnemonic = sp(m[1] + "-" + m[2] + "-" + m[3])
		out.FacilityMnemonic = sp(m[1])
		out.Message = m[4]
		if out.Severity == nil {
			if v, ok := severityLetter[m[2]]; ok {
				out.Severity = &v
				out.SeverityName = Severities[v]
			}
		}
	}
	return out
}

type syslogBucket struct {
	messages        []Entry
	total           int
	firstAt, lastAt string
	bytes           int    // what messages cost, by entryBytes
	seen            uint64 // the receiver's count when it last heard this source
}

// entryBytes is about what an entry holds in memory: its texts and fields.
func entryBytes(e Entry) int {
	n := 256 + len(e.Raw) + len(e.From) + len(e.At)
	if e.Message != "" && !strings.Contains(e.Raw, e.Message) {
		n += len(e.Message)
	}
	return n
}

// Syslog is the syslog receiver.
type Syslog struct {
	mu        sync.Mutex
	conn      *net.UDPConn
	listening bool
	port      *int
	bindErr   *string
	received  int
	order     []string
	by        map[string]*syslogBucket
	subs      map[int]func(Entry, int)
	nextSub   int
	limit     *limiter
	// Annotate, when set, may add to a received message before it is kept.
	Annotate func(*Entry)
}

// NewSyslog is a receiver, not yet listening.
func NewSyslog() *Syslog {
	return &Syslog{by: map[string]*syslogBucket{}, subs: map[int]func(Entry, int){}, limit: newLimiter("syslog")}
}

// Subscribe calls fn with each message as it lands and the source's total;
// the answer unsubscribes.
func (s *Syslog) Subscribe(fn func(e Entry, total int)) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextSub
	s.nextSub++
	s.subs[id] = fn
	return func() { s.mu.Lock(); delete(s.subs, id); s.mu.Unlock() }
}

// Record keeps a message and tells the subscribers.
func (s *Syslog) Record(e Entry) {
	s.mu.Lock()
	_, known := s.by[e.From]
	if s.limit.full(known, len(s.by), e.From) {
		old := leastRecent(s.by, func(b *syslogBucket) uint64 { return b.seen })
		delete(s.by, old)
		s.order = without(s.order, old)
	}
	s.received++
	b := s.by[e.From]
	if b == nil {
		b = &syslogBucket{firstAt: e.At, lastAt: e.At}
		s.by[e.From] = b
		s.order = append(s.order, e.From)
		log.Printf("[syslog] First message from a new source: %s", e.From)
	}
	b.messages = append(b.messages, e)
	b.total++
	b.lastAt = e.At
	b.seen = uint64(s.received)
	b.bytes += entryBytes(e)
	// Dropped from the front, by count and by bytes, without copying:
	// append moves the kept ones to a new array only when this one is
	// full, so a busy source costs no copy of the whole buffer per message.
	drop := 0
	for n := len(b.messages); drop < n-1 && (n-drop > syslogPerSource || b.bytes > sourceBytes); drop++ {
		b.bytes -= entryBytes(b.messages[drop])
		b.messages[drop] = Entry{} // let the dropped texts go now
	}
	b.messages = b.messages[drop:]
	total := b.total
	subs := make([]func(Entry, int), 0, len(s.subs))
	for _, fn := range s.subs {
		subs = append(subs, fn)
	}
	s.mu.Unlock()
	for _, fn := range subs {
		func() {
			// One broken subscriber must not stop the others, or reception.
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[syslog] Subscriber threw: %v", r)
				}
			}()
			fn(e, total)
		}()
	}
}

// bindError is syslog.js's bind failure text.
func bindError(err error, envName, inUse string) string {
	msg := err.Error()
	switch {
	case errors.Is(err, syscall.EACCES):
		msg += " (ports below 1024 need elevated privileges on this OS; set " + envName + " to use another)"
	case errors.Is(err, syscall.EADDRINUSE):
		msg += " (" + inUse + ")"
	}
	return msg
}

// SyslogStart is what Start answers: syslog.js start's result.
type SyslogStart struct {
	Listening bool    `json:"listening"`
	Port      int     `json:"port"`
	Error     *string `json:"error,omitempty"`
}

// Start listens on port (514 when 0). It answers even on failure, so the app
// still runs; a failed start can be tried again.
func (s *Syslog) Start(port int) SyslogStart {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listening {
		return SyslogStart{Listening: true, Port: *s.port}
	}
	if port <= 0 {
		port = DefaultSyslogPort
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		msg := bindError(err, "SYSLOG_PORT", "another syslog collector is already running")
		s.bindErr = &msg
		s.listening = false
		log.Printf("[syslog] Could not start the syslog receiver: port %d: %s", port, err.Error())
		return SyslogStart{Port: port, Error: &msg}
	}
	s.conn = conn
	s.listening = true
	p := conn.LocalAddr().(*net.UDPAddr).Port
	s.port = &p
	s.bindErr = nil
	log.Printf("[syslog] Syslog receiver listening: port %d", p)
	go s.serve(conn)
	return SyslogStart{Listening: true, Port: p}
}

func (s *Syslog) serve(conn *net.UDPConn) {
	buf := make([]byte, 65535)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		ip := from.IP.String()
		if v4 := from.IP.To4(); v4 != nil {
			ip = v4.String()
		}
		e := ParseMessage(string(buf[:min(n, maxSyslogBytes)]), ip)
		if s.Annotate != nil {
			func() {
				defer func() { _ = recover() }() // the message still counts
				s.Annotate(&e)
			}()
		}
		s.Record(e)
	}
}

// Stop closes the socket.
func (s *Syslog) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		_ = s.conn.Close()
		s.conn = nil
	}
	s.listening = false
}

// SourceStatus is one source in Status.
type SourceStatus struct {
	From    string `json:"from"`
	Total   int    `json:"total"`
	Held    int    `json:"held"`
	FirstAt string `json:"firstAt"`
	LastAt  string `json:"lastAt"`
}

type SyslogStatus struct {
	Listening bool           `json:"listening"`
	Port      *int           `json:"port"`
	Error     *string        `json:"error"`
	Received  int            `json:"received"`
	Sources   []SourceStatus `json:"sources"`
}

// Status is the receiver's state and what each source has sent.
func (s *Syslog) Status() SyslogStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := SyslogStatus{Listening: s.listening, Port: s.port, Error: s.bindErr, Received: s.received, Sources: []SourceStatus{}}
	for _, from := range s.order {
		b := s.by[from]
		if b == nil {
			continue
		}
		out.Sources = append(out.Sources, SourceStatus{from, b.total, len(b.messages), b.firstAt, b.lastAt})
	}
	return out
}

// Number is JavaScript's Number() of a JSON value, NaN when it is none.
func Number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case nil:
		return 0, true
	case string:
		t := strings.TrimSpace(x)
		if t == "" {
			return 0, true
		}
		f, err := strconv.ParseFloat(t, 64)
		return f, err == nil
	}
	return 0, false
}

// listLimit is Math.max(1, Math.min(1000, Number(limit) || 200)).
func listLimit(v any) int {
	n, ok := Number(v)
	if !ok || n == 0 {
		n = 200
	}
	if n > 1000 {
		n = 1000
	}
	if n < 1 {
		n = 1
	}
	return int(n)
}

// MessagesFor is one source's messages, newest
// first, filtered by severity and text.
func (s *Syslog) MessagesFor(host string, limit, maxSeverity, search any) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.by[host]
	if b == nil {
		return map[string]any{"messages": []Entry{}, "total": 0, "held": 0}
	}
	list := b.messages
	if maxSeverity != nil && maxSeverity != "" {
		lim, ok := Number(maxSeverity)
		kept := []Entry{}
		for _, m := range list {
			if m.Severity == nil || (ok && float64(*m.Severity) <= lim) {
				kept = append(kept, m)
			}
		}
		list = kept
	}
	if q := searchText(search); q != "" {
		kept := []Entry{}
		for _, m := range list {
			if strings.Contains(strings.ToLower(m.Raw), q) {
				kept = append(kept, m)
			}
		}
		list = kept
	}
	n := listLimit(limit)
	start := len(list) - n
	if start < 0 {
		start = 0
	}
	out := make([]Entry, 0, len(list)-start)
	for i := len(list) - 1; i >= start; i-- {
		out = append(out, list[i])
	}
	return map[string]any{
		"total": b.total, "held": len(b.messages), "matched": len(list),
		"firstAt": b.firstAt, "lastAt": b.lastAt, "messages": out,
	}
}

// searchText is the search option, lower-cased, or "" for none.
func searchText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.ToLower(x)
	case float64:
		if x == 0 {
			return ""
		}
		return strings.ToLower(strconv.FormatFloat(x, 'f', -1, 64))
	case bool:
		if !x {
			return ""
		}
		return "true"
	}
	return ""
}

// Clear forgets one source's messages, or every source's.
func (s *Syslog) Clear(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if host != "" {
		delete(s.by, host)
		for i, h := range s.order {
			if h == host {
				s.order = append(s.order[:i], s.order[i+1:]...)
				break
			}
		}
		return
	}
	s.by = map[string]*syslogBucket{}
	s.order = nil
}
