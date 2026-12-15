package snmpx

import (
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"
)

// ---- SET (snmp-core.js limitRequests, its set path) ----
//
// A SET goes through the same per-switch gate as a read. After one the
// switch takes, the write listeners are told the OIDs it set (the
// collector reads them back), unless every varbind starts a test (a ping,
// a traceroute, a cable test): those rows are not configuration. After one
// the switch refuses with an error status, one GET of the switch's last
// refusal (rsDiagnosticsTable) adds its reason to the error.

// SetVB is one varbind to set: the BER type number as net-snmp numbers it
// (2 Integer, 4 OctetString, 6 OID, 64 IpAddress, 65 Counter, 66 Gauge,
// 67 TimeTicks) and the value: an int64 for the numeric types, []byte for
// an OctetString, a string for an OID or an IpAddress.
type SetVB struct {
	OID   string
	Type  int
	Value any
}

// Write listeners: fn(host, oids), told after every SET the switch takes.
var (
	listenMu  sync.Mutex
	listeners []func(host string, oids []string)
)

func OnSwitchWrite(fn func(host string, oids []string)) {
	listenMu.Lock()
	listeners = append(listeners, fn)
	listenMu.Unlock()
}

// testTables are snmp-core.js TEST_TABLES: a SET made only of them starts a
// test and tells no write listener.
var testTables = []string{
	"1.3.6.1.4.1.9.6.1.101.35.4.",       // rsPingMIB
	"1.3.6.1.2.1.80.1.",                 // DISMAN-PING-MIB
	"1.3.6.1.2.1.81.1.",                 // DISMAN-TRACEROUTE-MIB
	"1.3.6.1.4.1.9.6.1.101.90.1.1.1.1.", // rlPhyTestSetType (cable test)
}

func StartsATest(oids []string) bool {
	if len(oids) == 0 {
		return false
	}
	for _, o := range oids {
		hit := false
		for _, t := range testTables {
			if strings.HasPrefix(o, t) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

// DiagLast is the request id and the text of the
// switch's last refused request.
var DiagLast = []string{"1.3.6.1.4.1.9.6.1.101.29.4.1.1.4294967295", "1.3.6.1.4.1.9.6.1.101.29.4.1.4.4294967295"}

var (
	diagMu     sync.Mutex
	lastDiagID = map[string]*string{} // host:port -> the last refusal id reported (nil: none yet)
)

func pduOf(v SetVB) (gosnmp.SnmpPDU, error) {
	p := gosnmp.SnmpPDU{Name: "." + strings.TrimPrefix(v.OID, ".")}
	num := func() (int64, error) {
		switch x := v.Value.(type) {
		case int:
			return int64(x), nil
		case int64:
			return x, nil
		case uint32:
			return int64(x), nil
		case uint64:
			return int64(x), nil
		case float64:
			return int64(x), nil
		}
		return 0, fmt.Errorf("Value for %s is not a number", v.OID)
	}
	switch v.Type {
	case 2:
		n, err := num()
		if err != nil {
			return p, err
		}
		p.Type, p.Value = gosnmp.Integer, int(n)
	case 65, 66, 67:
		n, err := num()
		if err != nil {
			return p, err
		}
		p.Type, p.Value = map[int]gosnmp.Asn1BER{65: gosnmp.Counter32, 66: gosnmp.Gauge32, 67: gosnmp.TimeTicks}[v.Type], uint32(n)
	case 4:
		p.Type = gosnmp.OctetString
		switch x := v.Value.(type) {
		case []byte:
			p.Value = x
		case string:
			p.Value = []byte(x)
		default:
			p.Value = []byte(fmt.Sprint(x))
		}
	case 6:
		p.Type, p.Value = gosnmp.ObjectIdentifier, "."+strings.TrimPrefix(fmt.Sprint(v.Value), ".")
	case 64:
		p.Type, p.Value = gosnmp.IPAddress, fmt.Sprint(v.Value)
	default:
		return p, fmt.Errorf("Unknown SNMP type: %d", v.Type)
	}
	return p, nil
}

// Set is one SET of vbs in one PDU. Its error is the one net-snmp gives:
// "Request timed out", or "<Status>: <oid>" with the switch's reason added
// when it kept one. Varbind errors in the answer are left to the caller.
func (s *Session) Set(vbs []SetVB) ([]Varbind, error) {
	pdus := make([]gosnmp.SnmpPDU, len(vbs))
	oids := make([]string, len(vbs))
	for i, v := range vbs {
		p, err := pduOf(v)
		if err != nil {
			return nil, err
		}
		pdus[i], oids[i] = p, strings.TrimPrefix(v.OID, ".")
	}
	if len(pdus) == 0 {
		return nil, fmt.Errorf("Nothing to set")
	}
	// Before the first SET to a switch, note the id of the refusal it
	// already holds, so one from before this server started is never taken
	// for the reason of this one.
	diagMu.Lock()
	_, seen := lastDiagID[s.key]
	if !seen {
		lastDiagID[s.key] = nil
	}
	diagMu.Unlock()
	if !seen {
		if got, err := s.request(func() (*gosnmp.SnmpPacket, error) { return s.g.Get([]string{DiagLast[0]}) }); err == nil && len(got) == 1 && !got[0].IsError() {
			id := diagID(got[0].Value)
			diagMu.Lock()
			if lastDiagID[s.key] == nil {
				lastDiagID[s.key] = &id
			}
			diagMu.Unlock()
		}
	}
	var out []Varbind
	for try := 0; ; try++ {
		var err error
		out, err = s.request(func() (*gosnmp.SnmpPacket, error) { return s.g.Set(pdus) })
		if err == nil {
			break
		}
		se, ok := err.(*StatusError)
		if ok && se.Status > 0 {
			s.withSwitchReason(se)
		}
		// Busy, not a refusal: the switch took nothing, so send it again.
		if ok && se.Status == 13 && dbLocked.MatchString(se.SwitchSays+" "+se.Message) && try < lockedTries {
			log.Printf("[snmp] %s: configuration database locked, SET sent again (try %d)", s.t.Host, try+2)
			lockedPause()
			continue
		}
		return nil, err
	}
	if !StartsATest(oids) {
		listenMu.Lock()
		ls := append([]func(string, []string){}, listeners...)
		listenMu.Unlock()
		for _, fn := range ls {
			fn(s.t.Host, oids)
		}
	}
	return out, nil
}

// dbLocked is a C1200/C1300 answer to a SET while its configuration
// database is held: ResourceUnavailable, "Configuration data-base could not
// be locked". On .253 (4.1.9.92, 13 Dec 2026) it came after a password
// recovery change, and after some eight AAA writes in a second, and cleared
// within seconds (docs/SWITCH-NOTES.md, Passwords and accounting).
var dbLocked = regexp.MustCompile(`(?i)data-?base could not be locked`)

// lockedTries and lockedPause: how often and how far apart a SET refused
// as dbLocked is sent again, about 30 seconds in all.
var (
	lockedTries = 30
	lockedPause = func() { time.Sleep(time.Second) }
)

// LockedWait is how long Set keeps resending a SET refused as dbLocked. A
// route that answers the page waits at least this much longer for a SET.
const LockedWait = 30 * time.Second

func diagID(v any) string {
	switch x := v.(type) {
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case []byte:
		return string(x)
	}
	return fmt.Sprint(v)
}

func (s *Session) withSwitchReason(se *StatusError) {
	got, err := s.request(func() (*gosnmp.SnmpPacket, error) { return s.g.Get(DiagLast) })
	if err != nil || len(got) < 2 || got[0].IsError() || got[1].IsError() {
		return
	}
	id := diagID(got[0].Value)
	var said string
	if b, ok := got[1].Value.([]byte); ok {
		said = JSUTF8(b)
	} else if got[1].Value != nil {
		said = fmt.Sprint(got[1].Value)
	}
	said = strings.TrimSpace(strings.TrimRight(said, "\x00"))
	diagMu.Lock()
	defer diagMu.Unlock()
	if last := lastDiagID[s.key]; said != "" && (last == nil || *last != id) {
		lastDiagID[s.key] = &id
		se.SwitchSays = said
		se.Message += " The switch says: “" + said + "”"
	}
}
