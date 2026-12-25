// Package snmpx is the app's SNMP layer: one session per request, every request through a per-switch
// gate (pacing and the never-read rules), the bounded walk, and each value
// described with the MIB database.
package snmpx

import (
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gosnmp/gosnmp"
)

// Target is the SNMP part of a request (and of a saved switch).
type Target struct {
	Host      string
	Port      int
	Version   string // "1", "2c" or "3"
	Community string
	HasV3     bool
	V3        *V3
	Retries   int
	TimeoutMs int
}

// clampInt is a number from the request kept in range.
func clampInt(v any, lo, hi, dflt int) int {
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case string:
		if x == "" {
			return dflt
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return dflt
		}
		n = f
	default:
		return dflt
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return dflt
	}
	r := int(math.Floor(n + 0.5))
	if r < lo {
		return lo
	}
	if r > hi {
		return hi
	}
	return r
}

func portOf(v any) int {
	switch x := v.(type) {
	case float64:
		if x > 0 {
			return int(x)
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil && n > 0 {
			return n
		}
	}
	return 161
}

// TargetFrom reads a request's target object.
func TargetFrom(m map[string]any) Target {
	str := func(k string) string { s, _ := m[k].(string); return s }
	t := Target{Host: str("host"), Port: portOf(m["port"]), Version: str("version"), Community: str("community"),
		Retries: clampInt(m["retries"], 0, 5, 1), TimeoutMs: clampInt(m["timeout"], 100, 30000, 3000)}
	if v3, ok := m["v3"].(map[string]any); ok && v3 != nil {
		t.HasV3 = true
		t.V3 = v3From(v3)
	}
	if t.Community == "" {
		t.Community = "public"
	}
	return t
}

// ---- the never-read rules ----

// A rule names an object the app never reads, because reading it has
// crashed a switch. A GET that names Column (or anything under it) is
// refused unsent. A GETNEXT or GETBULK that would start in
// [SkipFrom, ResumeAt) starts at ResumeAt instead. A GETBULK that starts
// under Near and before SkipFrom asks for one row at a time: with more, the
// switch works out the rows that follow, and an empty table lets them run
// on into the column. A new rule gets a case in neverread_test.go and a note
// in docs/SWITCH-NOTES.md.
type rule struct {
	Name     string
	Column   string
	SkipFrom string
	ResumeAt string
	Near     string
}

var neverRead = []rule{
	// Seen on a C1300-24MGP-4X, firmware 4.1.9.92, 3 Dec 2026: reading it
	// for an ECDSA key crashed the switch (a fatal Range error in its SNMP
	// task, then a restart). It follows the SSH key table (V.78.2.3.1, last
	// column .4) and the fingerprint table's user name (.5.1.1); the app
	// reads the fingerprint (.5.1.4) and nothing in between.
	{
		Name:     "rlSshServerAuthorizedUserPublicKeyFingerprintAlgorithm",
		Column:   "1.3.6.1.4.1.9.6.1.101.78.2.5.1.2",
		SkipFrom: "1.3.6.1.4.1.9.6.1.101.78.2.3.1.4",
		ResumeAt: "1.3.6.1.4.1.9.6.1.101.78.2.5.1.4",
		Near:     "1.3.6.1.4.1.9.6.1.101.78",
	},
}

func under(oid, base string) bool { return oid == base || strings.HasPrefix(oid, base+".") }

// OIDCompare orders OIDs by their numbers (a missing number sorts first).
func OIDCompare(a, b string) int {
	for a != "" || b != "" {
		xi, yi := -1, -1
		if a != "" {
			var p string
			p, a, _ = strings.Cut(a, ".")
			xi = atoiLoose(p)
		}
		if b != "" {
			var p string
			p, b, _ = strings.Cut(b, ".")
			yi = atoiLoose(p)
		}
		if xi != yi {
			if xi < yi {
				return -1
			}
			return 1
		}
	}
	return 0
}

func atoiLoose(s string) int { n, _ := strconv.Atoi(s); return n }

func neverReadHit(oids []string) *rule {
	for i := range neverRead {
		for _, o := range oids {
			if under(o, neverRead[i].Column) {
				return &neverRead[i]
			}
		}
	}
	return nil
}

func neverReadNext(oid string) string {
	for _, r := range neverRead {
		if OIDCompare(oid, r.SkipFrom) >= 0 && OIDCompare(oid, r.ResumeAt) < 0 {
			return r.ResumeAt
		}
	}
	return oid
}

func neverReadNear(oid string) bool {
	for _, r := range neverRead {
		if under(oid, r.Near) && OIDCompare(oid, r.SkipFrom) < 0 {
			return true
		}
	}
	return false
}

// ---- the per-switch gate (SNMP_MAX_RPS) ----

var (
	gateMu     sync.Mutex
	nextSendAt = map[string]time.Time{}
	sentCount  = map[string]int{}
)

// RequestsSent is requestsSent: the requests sent to host:port through the
// gate since the server started.
func RequestsSent(host string, port int) int {
	if port == 0 {
		port = 161
	}
	gateMu.Lock()
	defer gateMu.Unlock()
	return sentCount[host+":"+strconv.Itoa(port)]
}

func maxRPS() float64 {
	if n, err := strconv.ParseFloat(os.Getenv("SNMP_MAX_RPS"), 64); err == nil && n > 0 {
		return n
	}
	return 100
}

// wait holds a request until its turn for host:port.
func wait(key string) {
	gap := time.Duration(float64(time.Second) / maxRPS())
	gateMu.Lock()
	now := time.Now()
	at := nextSendAt[key]
	if at.Before(now) {
		at = now
	}
	nextSendAt[key] = at.Add(gap)
	sentCount[key]++
	gateMu.Unlock()
	if d := time.Until(at); d > 0 {
		time.Sleep(d)
	}
}

// ---- foreground first ----

var (
	fgMu      sync.Mutex
	fgRunning = map[string]int{}
	fgLastEnd = map[string]time.Time{}
)

// fgGrace keeps background requests back a moment after a foreground one
// ends, so a page's next request (a walk's next GETBULK) is not cut in on.
const fgGrace = 40 * time.Millisecond

// fgMaxWait bounds how long one background request waits, so a stream of
// foreground requests never stops the collector for good.
var fgMaxWait = 15 * time.Second

func fgStart(key string) {
	fgMu.Lock()
	fgRunning[key]++
	fgMu.Unlock()
}

func fgEnd(key string) {
	fgMu.Lock()
	if fgRunning[key]--; fgRunning[key] <= 0 {
		delete(fgRunning, key)
	}
	fgLastEnd[key] = time.Now()
	fgMu.Unlock()
}

// yieldToForeground holds a background request while foreground ones run
// on key (or ended under fgGrace ago), up to fgMaxWait.
func (s *Session) yieldToForeground() {
	end := time.Now().Add(fgMaxWait)
	for time.Now().Before(end) && !s.Stopped() {
		fgMu.Lock()
		busy := fgRunning[s.key] > 0 || time.Since(fgLastEnd[s.key]) < fgGrace
		fgMu.Unlock()
		if !busy {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// ---- sessions ----

// Session is one switch's SNMP session.
type Session struct {
	t   Target
	g   *gosnmp.GoSNMP
	key string
	// Seen, when set, is told the OID of every varbind the switch answers
	// (the collector notes which columns each panel read).
	Seen func(oid string)
	// Stop, when set and closed, ends the session's reads: every request
	// after it answers ErrStopped unsent. The collector closes it when a
	// write starts, so the write never waits for a long read.
	Stop <-chan struct{}
	// Background marks the collector's own reads: each request waits while
	// a foreground one (a page's read, a write) is under way on the same
	// switch, so what a person is waiting for goes first. The switch answers
	// one request at a time, so sharing it would make both slow.
	Background bool
	// Silent, when set, counts the requests in a row that got no answer;
	// the sessions of one read share it. At silentMax the switch is asked
	// for its uptime, and when that gets no answer either, the read's other
	// requests fail unsent: a switch switched off part-way through a read
	// is known in half a minute, not after every request left timed out.
	Silent *atomic.Int32
}

// Key is the switch the session is to: host:port.
func (s *Session) Key() string { return s.key }

const silentMax = 3

// ErrSilent is a read's outcome once GoneSilent.
var ErrSilent = errors.New("The switch stopped answering during the read.")

// GoneSilent says whether the switch stopped answering during the read.
func (s *Session) GoneSilent() bool { return s.Silent != nil && s.Silent.Load() >= silentMax }

// ErrStopped is a request's answer once the session's Stop closed.
var ErrStopped = errors.New("The read was stopped for a write.")

// Stopped says whether the session's Stop has closed.
func (s *Session) Stopped() bool {
	if s.Stop == nil {
		return false
	}
	select {
	case <-s.Stop:
		return true
	default:
		return false
	}
}

// redirect is SBS_SNMP_REDIRECT, "host=addr:port[,...]": a switch's SNMP sent
// somewhere else (the recorded switch in the parity tests), keeping its name.
func redirect(host string, port int) (string, int) {
	for _, pair := range strings.Split(os.Getenv("SBS_SNMP_REDIRECT"), ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || !strings.EqualFold(k, host) {
			continue
		}
		h, p, err := net.SplitHostPort(v)
		if err != nil {
			continue
		}
		if n, err := strconv.Atoi(p); err == nil {
			return h, n
		}
	}
	return host, port
}

// Open makes a session: SNMPv1, v2c, or v3 with the target's user.
func Open(t Target) (*Session, error) {
	host, port := redirect(t.Host, t.Port)
	g := &gosnmp.GoSNMP{
		Target: host, Port: uint16(port), Community: t.Community,
		Version: gosnmp.Version2c, Timeout: time.Duration(t.TimeoutMs) * time.Millisecond,
		Retries: t.Retries, MaxOids: 1000,
	}
	switch t.Version {
	case "1":
		g.Version = gosnmp.Version1
	case "3":
		if err := v3Params(g, t.V3); err != nil {
			return nil, err
		}
	}
	if err := g.Connect(); err != nil {
		return nil, err
	}
	return &Session{t: t, g: g, key: t.Host + ":" + strconv.Itoa(t.Port)}, nil
}

// Close ends the session.
func (s *Session) Close() {
	if s.g.Conn != nil {
		_ = s.g.Conn.Close()
	}
}

// V1 says whether the session is SNMPv1 (no GETBULK).
func (s *Session) V1() bool { return s.t.Version == "1" }

// Varbind is one answer: oid without a leading dot, the BER type number,
// and the value (int64, uint64, []byte, string, or nil).
type Varbind struct {
	OID   string
	Type  int
	Value any
}

// Error types of a varbind (net-snmp isVarbindError).
const (
	NoSuchObject   = 0x80
	NoSuchInstance = 0x81
	EndOfMibView   = 0x82
)

var typeNames = map[int]string{1: "Boolean", 2: "Integer", 3: "BitString", 4: "OctetString", 5: "Null", 6: "OID",
	64: "IpAddress", 65: "Counter", 66: "Gauge", 67: "TimeTicks", 68: "Opaque", 70: "Counter64",
	128: "NoSuchObject", 129: "NoSuchInstance", 130: "EndOfMibView"}

// TypeName is the type's name as net-snmp gives it.
func TypeName(t int) string {
	if n, ok := typeNames[t]; ok {
		return n
	}
	return strconv.Itoa(t)
}

// IsError is net-snmp isVarbindError.
func (v Varbind) IsError() bool { return v.Type >= 0x80 && v.Type <= 0x82 }

// ErrorText is net-snmp varbindError: "NoSuchInstance: <oid>".
func (v Varbind) ErrorText() string {
	n, ok := typeNames[v.Type]
	if !ok {
		n = "NotAnError"
	}
	return n + ": " + v.OID
}

var errorStatus = []string{"NoError", "TooBig", "NoSuchName", "BadValue", "ReadOnly", "GeneralError", "NoAccess",
	"WrongType", "WrongLength", "WrongEncoding", "WrongValue", "NoCreation", "InconsistentValue",
	"ResourceUnavailable", "CommitFailed", "UndoFailed", "AuthorizationError", "NotWritable", "InconsistentName"}

// StatusError is an error status in the switch's answer (net-snmp RequestFailedError).
type StatusError struct {
	Status     int
	Message    string
	SwitchSays string // the switch's own reason for a refused SET, when it kept one
}

func (e *StatusError) Error() string { return e.Message }

func convert(p gosnmp.SnmpPDU) Varbind {
	v := Varbind{OID: strings.TrimPrefix(p.Name, "."), Type: int(p.Type)}
	switch x := p.Value.(type) {
	case nil:
	case int:
		v.Value = int64(x)
	case int64:
		v.Value = x
	case uint:
		v.Value = uint64(x)
	case uint32:
		v.Value = uint64(x)
	case uint64:
		v.Value = x
	case []byte:
		v.Value = x
	case string:
		if p.Type == gosnmp.ObjectIdentifier {
			x = nodeOID(strings.TrimPrefix(x, "."))
		}
		v.Value = x
	default:
		v.Value = fmt.Sprint(x)
	}
	return v
}

// nodeOID is an OID value as net-snmp decodes it: the first encoded
// sub-identifier X always split as X/40 and X%40, where gosnmp (X.690) makes
// any X of 80 or more 2.(X-80). Only a malformed value tells them apart.
func nodeOID(s string) string {
	parts := strings.SplitN(s, ".", 3)
	if len(parts) < 2 || parts[0] != "2" {
		return s
	}
	second, err := strconv.Atoi(parts[1])
	if err != nil || second < 40 {
		return s
	}
	x := 80 + second
	out := strconv.Itoa(x/40) + "." + strconv.Itoa(x%40)
	if len(parts) == 3 {
		out += "." + parts[2]
	}
	return out
}

// noAnswer counts a request with no answer. A table the switch never
// answers for is no silence, so the last one of the count is settled by
// asking for the uptime, which every switch answers at once.
func (s *Session) noAnswer() {
	if s.Silent.Load() < silentMax-1 {
		s.Silent.Add(1)
		return
	}
	wait(s.key)
	if _, err := s.g.Get([]string{".1.3.6.1.2.1.1.3.0"}); err == nil {
		s.Silent.Store(0)
		return
	}
	s.Silent.Store(silentMax)
}

// request runs one request through the gate and turns its answer into
// varbinds, or the error net-snmp would give.
func (s *Session) request(do func() (*gosnmp.SnmpPacket, error)) ([]Varbind, error) {
	if s.Stopped() {
		return nil, ErrStopped
	}
	if s.Background {
		s.yieldToForeground()
		if s.Stopped() {
			return nil, ErrStopped
		}
	} else {
		fgStart(s.key)
		defer fgEnd(s.key)
	}
	if s.GoneSilent() {
		return nil, errors.New("Request timed out")
	}
	wait(s.key)
	pkt, err := do()
	if err == nil && s.Silent != nil && !s.GoneSilent() {
		s.Silent.Store(0)
	}
	if err != nil {
		if strings.Contains(err.Error(), "timeout") {
			if s.Silent != nil {
				s.noAnswer()
			}
			return nil, errors.New("Request timed out")
		}
		return nil, err
	}
	if pkt.Error != gosnmp.NoError {
		st := int(pkt.Error)
		name := "GeneralError"
		if st < len(errorStatus) {
			name = errorStatus[st]
		}
		idx := int(pkt.ErrorIndex)
		if idx <= 0 || idx > len(pkt.Variables) {
			return nil, &StatusError{Status: st, Message: name}
		}
		return nil, &StatusError{Status: st, Message: name + ": " + strings.TrimPrefix(pkt.Variables[idx-1].Name, ".")}
	}
	out := make([]Varbind, len(pkt.Variables))
	for i, p := range pkt.Variables {
		out[i] = convert(p)
		if s.Seen != nil {
			s.Seen(out[i].OID)
		}
	}
	return out, nil
}

// Get is a GET. One that names a never-read object is refused unsent.
func (s *Session) Get(oids []string) ([]Varbind, error) {
	if r := neverReadHit(oids); r != nil {
		return nil, fmt.Errorf("The app never reads %s: reading it has crashed a switch (docs/SWITCH-NOTES.md).", r.Name)
	}
	vbs, err := s.request(func() (*gosnmp.SnmpPacket, error) { return s.g.Get(oids) })
	// An agent answers a GET with one varbind per OID asked; a longer
	// answer, from a broken or hostile agent, is cut to that, so what a
	// caller holds is bounded by what it asked for.
	return vbs[:min(len(vbs), len(oids))], err
}

// GetNext is a GETNEXT, moved past any never-read range.
func (s *Session) GetNext(oids []string) ([]Varbind, error) {
	moved := make([]string, len(oids))
	for i, o := range oids {
		moved[i] = neverReadNext(o)
	}
	vbs, err := s.request(func() (*gosnmp.SnmpPacket, error) { return s.g.GetNext(moved) })
	return vbs[:min(len(vbs), len(oids))], err // as in Get
}

// GetBulk is a GETBULK with no non-repeaters, moved past any never-read
// range, and one row at a time near one.
func (s *Session) GetBulk(oids []string, reps int) ([]Varbind, error) {
	moved := make([]string, len(oids))
	for i, o := range oids {
		moved[i] = neverReadNext(o)
		if neverReadNear(moved[i]) {
			reps = 1
		}
	}
	return s.request(func() (*gosnmp.SnmpPacket, error) { return s.g.GetBulk(moved, 0, uint32(reps)) })
}
