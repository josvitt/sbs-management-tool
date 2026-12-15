package streams

import (
	"fmt"
	"log"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
)

// DefaultTrapPort is the trap receiver's port when TRAP_PORT is unset.
const DefaultTrapPort = 162

const trapsPerSource = 1000

// RLCopyFinishedOID is the rlCopyFinished trap: any rlCopyTable copy sends
// it when it is done.
const RLCopyFinishedOID = "1.3.6.1.4.1.9.6.1.101.0.180"

type wellKnown struct{ name, severity string }

// trapWellKnown is the common notifications by name.
var trapWellKnown = map[string]wellKnown{
	"1.3.6.1.6.3.1.1.5.1": {"coldStart", "warning"},
	"1.3.6.1.6.3.1.1.5.2": {"warmStart", "warning"},
	"1.3.6.1.6.3.1.1.5.3": {"linkDown", "warning"},
	"1.3.6.1.6.3.1.1.5.4": {"linkUp", "info"},
	"1.3.6.1.6.3.1.1.5.5": {"authenticationFailure", "warning"},
	"1.3.6.1.6.3.1.1.5.6": {"egpNeighborLoss", "warning"},
	"1.3.6.1.6.3.1.2.1.1": {"newRoot", "warning"},
	"1.3.6.1.6.3.1.2.1.2": {"topologyChange", "warning"},
	"1.3.6.1.2.1.17.0.1":  {"newRoot", "warning"},
	"1.3.6.1.2.1.17.0.2":  {"topologyChange", "warning"},
}

var badName = regexp.MustCompile(`(?i)fail|error|down|denied|lost|violation|fault|critical|reject`)

func severityFor(oid, name string) string {
	if k, ok := trapWellKnown[oid]; ok {
		return k.severity
	}
	if badName.MatchString(name) {
		return "warning"
	}
	return "info"
}

// TrapVarbind is one varbind of a trap, named and shown.
type TrapVarbind struct {
	OID   string `json:"oid"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Trap is one notification as traps.js shape makes it.
type Trap struct {
	At       string        `json:"at"`
	Source   string        `json:"source"`
	OID      *string       `json:"oid"`
	Name     string        `json:"name"`
	Severity string        `json:"severity"`
	Varbinds []TrapVarbind `json:"varbinds"`
	Refresh  *Refresh      `json:"refresh,omitempty"`
}

// latin1 is Buffer.toString('latin1').
func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// valueText is a varbind's value as traps.js shows it: String(value), with
// bytes read as latin1. ok is false for a value net-snmp gives as null.
func valueText(p gosnmp.SnmpPDU) (string, bool) {
	switch v := p.Value.(type) {
	case nil:
		return "null", false
	case []byte:
		return latin1(v), true
	case string:
		if p.Type == gosnmp.ObjectIdentifier {
			return strings.TrimPrefix(v, "."), true
		}
		return v, true
	case int:
		return strconv.Itoa(v), true
	case uint:
		return strconv.FormatUint(uint64(v), 10), true
	case uint32:
		return strconv.FormatUint(uint64(v), 10), true
	case uint64:
		return strconv.FormatUint(v, 10), true
	case int64:
		return strconv.FormatInt(v, 10), true
	}
	switch p.Type {
	case gosnmp.Null, gosnmp.NoSuchObject, gosnmp.NoSuchInstance, gosnmp.EndOfMibView:
		return "null", false
	}
	return fmt.Sprint(p.Value), true
}

// describe is an OID's MIB name and, given a
// value, the value as a person reads it ("down (2)", "30 seconds").
func describe(db *mib.DB, oid string, value string, hasValue bool) (string, string) {
	name := ""
	if db != nil {
		name = db.Describe(oid)
	}
	if name == "" {
		name = oid
	}
	if !hasValue {
		return name, value
	}
	display := value
	if db != nil {
		if e, _ := db.EntryFor(oid); e != nil {
			if label, ok := e.Enum[value]; ok && label != "" {
				display = label + " (" + value + ")"
			} else if e.Units != "" {
				display = value + " " + e.Units
			}
		}
	}
	return name, display
}

// Shape is a notification's identity as a name, and its
// varbinds named and shown.
func Shape(p *gosnmp.SnmpPacket, source string, db *mib.DB) Trap {
	vbs := []TrapVarbind{}
	trapOID := ""
	for _, vb := range p.Variables {
		oid := clip(strings.TrimPrefix(vb.Name, "."), maxTrapValueBytes)
		if oid == "1.3.6.1.6.3.1.1.4.1.0" {
			trapOID, _ = valueText(vb)
			trapOID = clip(trapOID, maxTrapValueBytes)
			continue
		}
		if oid == "1.3.6.1.2.1.1.3.0" {
			continue
		}
		raw, has := valueText(vb)
		name, display := describe(db, oid, clip(raw, maxTrapValueBytes), has)
		vbs = append(vbs, TrapVarbind{OID: oid, Name: clip(name, maxTrapValueBytes), Value: clip(display, maxTrapValueBytes)})
	}
	// v1 traps carry their identity in the PDU header rather than a varbind.
	if trapOID == "" && p.Enterprise != "" {
		trapOID = strings.TrimPrefix(p.Enterprise, ".") + "." + strconv.Itoa(p.SpecificTrap)
	}
	name := "unknown"
	if k, ok := trapWellKnown[trapOID]; ok {
		name = k.name
	} else if trapOID != "" {
		name, _ = describe(db, trapOID, "", false)
	}
	var oidp *string
	if trapOID != "" {
		oidp = &trapOID
	}
	return Trap{At: nowISO(), Source: source, OID: oidp, Name: name, Severity: severityFor(trapOID, name), Varbinds: vbs}
}

type trapBucket struct {
	messages []Trap
	total    int
	bytes    int    // what messages cost, by trapBytes
	seen     uint64 // the receiver's count when it last heard this source
}

// trapBytes is about what a trap holds in memory: its texts and fields.
func trapBytes(m Trap) int {
	n := 256 + len(m.At) + len(m.Source) + len(m.Name) + len(m.Severity)
	if m.OID != nil {
		n += len(*m.OID)
	}
	for _, v := range m.Varbinds {
		n += 64 + len(v.OID) + len(v.Name) + len(v.Value)
	}
	if m.Refresh != nil {
		n += 512
	}
	return n
}

type TrapState struct {
	Listening bool    `json:"listening"`
	Port      *int    `json:"port"`
	Error     *string `json:"error"`
}

// Traps is the trap and inform receiver.
type Traps struct {
	mu       sync.Mutex
	db       *mib.DB
	tl       *gosnmp.TrapListener
	state    TrapState
	order    []string
	by       map[string]*trapBucket
	subs     map[int]func(Trap)
	nextSub  int
	limit    *limiter
	annotate func(*Trap)
	received uint64
}

// NewTraps is a receiver that names what arrives from db. annotate may add
// to a message before anyone hears of it.
func NewTraps(db *mib.DB, annotate func(*Trap)) *Traps {
	return &Traps{db: db, by: map[string]*trapBucket{}, subs: map[int]func(Trap){}, limit: newLimiter("traps"), annotate: annotate}
}

// Subscribe calls fn with each trap as it lands; the answer unsubscribes.
func (t *Traps) Subscribe(fn func(Trap)) func() {
	t.mu.Lock()
	defer t.mu.Unlock()
	id := t.nextSub
	t.nextSub++
	t.subs[id] = fn
	return func() { t.mu.Lock(); delete(t.subs, id); t.mu.Unlock() }
}

// Record keeps a trap and tells the subscribers.
func (t *Traps) Record(m Trap) {
	t.mu.Lock()
	_, known := t.by[m.Source]
	if t.limit.full(known, len(t.by), m.Source) {
		old := leastRecent(t.by, func(b *trapBucket) uint64 { return b.seen })
		delete(t.by, old)
		t.order = without(t.order, old)
	}
	t.received++
	b := t.by[m.Source]
	if b == nil {
		b = &trapBucket{}
		t.by[m.Source] = b
		t.order = append(t.order, m.Source)
	}
	b.messages = append(b.messages, m)
	b.total++
	b.seen = t.received
	b.bytes += trapBytes(m)
	// Dropped from the front, by count and by bytes, without copying:
	// append moves the kept ones to a new array only when this one is
	// full, so a busy source costs no copy of the whole buffer per message.
	drop := 0
	for n := len(b.messages); drop < n-1 && (n-drop > trapsPerSource || b.bytes > sourceBytes); drop++ {
		b.bytes -= trapBytes(b.messages[drop])
		b.messages[drop] = Trap{} // let the dropped texts go now
	}
	b.messages = b.messages[drop:]
	subs := make([]func(Trap), 0, len(t.subs))
	for _, fn := range t.subs {
		subs = append(subs, fn)
	}
	t.mu.Unlock()
	for _, fn := range subs {
		func() {
			defer func() { _ = recover() }() // a bad listener must not stop the rest
			fn(m)
		}()
	}
}

func (t *Traps) receive(p *gosnmp.SnmpPacket, from *net.UDPAddr) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[traps] Could not read a trap: %v", r)
		}
	}()
	source := "unknown"
	if from != nil {
		source = from.IP.String()
		if v4 := from.IP.To4(); v4 != nil {
			source = v4.String()
		}
	}
	m := Shape(p, source, t.db)
	if t.annotate != nil {
		func() {
			defer func() { _ = recover() }() // the trap still counts
			t.annotate(&m)
		}()
	}
	log.Printf("[traps] Trap received: %s %s, %d varbinds", source, m.Name, len(m.Varbinds))
	t.Record(m)
}

// Start listens on port (162 when 0). The receiver authorises nothing: a
// trap is unsolicited and what arrives is logged; an inform is answered.
func (t *Traps) Start(port int) TrapState {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tl != nil {
		return t.state
	}
	if port <= 0 {
		port = DefaultTrapPort
	}
	tl := gosnmp.NewTrapListener()
	tl.Params = &gosnmp.GoSNMP{Version: gosnmp.Version2c, Community: "public", Timeout: 2 * time.Second}
	tl.OnNewTrap = t.receive
	errc := make(chan error, 1)
	go func() { errc <- tl.Listen(net.JoinHostPort("0.0.0.0", strconv.Itoa(port))) }()
	p := port
	select {
	case <-tl.Listening():
		t.tl = tl
		t.state = TrapState{Listening: true, Port: &p}
		log.Printf("[traps] Trap receiver listening: port %d", port)
	case err := <-errc:
		msg := bindError(err, "TRAP_PORT", "another trap receiver is already running")
		t.state = TrapState{Port: &p, Error: &msg}
		log.Printf("[traps] Trap receiver could not start: port %d: %s", port, err.Error())
	case <-time.After(5 * time.Second):
		msg := "the trap receiver did not start"
		t.state = TrapState{Port: &p, Error: &msg}
	}
	return t.state
}

// Stop closes the receiver.
func (t *Traps) Stop() {
	t.mu.Lock()
	tl := t.tl
	t.tl = nil
	t.state = TrapState{Port: t.state.Port}
	t.mu.Unlock()
	if tl != nil {
		tl.Close()
	}
}

type TrapStatus struct {
	TrapState
	Sources []string `json:"sources"`
}

// Status is the receiver's state and the sources it has heard.
func (t *Traps) Status() TrapStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	return TrapStatus{t.state, append([]string{}, t.order...)}
}

// MessagesFor is one source's traps, newest first,
// filtered by text in the name or a varbind.
func (t *Traps) MessagesFor(source string, limit, search any) map[string]any {
	t.mu.Lock()
	defer t.mu.Unlock()
	b := t.by[source]
	if b == nil {
		return map[string]any{"messages": []Trap{}, "total": 0, "listening": t.state.Listening}
	}
	list := b.messages
	if q := searchText(search); q != "" {
		kept := []Trap{}
		for _, m := range list {
			hit := strings.Contains(strings.ToLower(m.Name), q)
			for _, v := range m.Varbinds {
				if hit {
					break
				}
				hit = strings.Contains(strings.ToLower(v.Name), q) || strings.Contains(strings.ToLower(v.Value), q)
			}
			if hit {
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
	out := make([]Trap, 0, len(list)-start)
	for i := len(list) - 1; i >= start; i-- {
		out = append(out, list[i])
	}
	var last any
	if len(b.messages) > 0 {
		last = b.messages[len(b.messages)-1].At
	}
	shown := len(list)
	if n < shown {
		shown = n
	}
	return map[string]any{"messages": out, "total": b.total, "shown": shown, "listening": t.state.Listening, "lastAt": last}
}

// WaitFor is traps.js waitForTrap by source and OID: the channel is closed
// when such a trap arrives; cancel stops waiting.
func (t *Traps) WaitFor(source, oid string) (<-chan struct{}, func()) {
	ch, stop := make(chan struct{}), make(chan struct{})
	var fired, stopped sync.Once
	unsub := t.Subscribe(func(m Trap) {
		if m.Source == source && m.OID != nil && *m.OID == oid {
			fired.Do(func() { close(ch) })
		}
	})
	go func() {
		select {
		case <-ch:
		case <-stop:
		}
		unsub()
	}()
	return ch, func() { stopped.Do(func() { close(stop) }) }
}
