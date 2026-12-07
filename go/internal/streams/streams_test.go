package streams

import (
	"encoding/json"
	"net"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
)

// The expected answers in testdata were made by syslog.js parseMessage and
// trap-refresh.js refreshFor, so the Go port is checked against Node's own.

func roundTrip(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestParseMessageMatchesNode(t *testing.T) {
	raw, err := os.ReadFile("testdata/syslog-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Line string         `json:"line"`
		Want map[string]any `json:"want"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got := roundTrip(t, ParseMessage(c.Line, "10.0.0.1")).(map[string]any)
		if _, ok := got["at"].(string); !ok {
			t.Errorf("%q: no time", c.Line)
		}
		delete(got, "at")
		if !reflect.DeepEqual(got, c.Want) {
			t.Errorf("%q:\n got %v\nwant %v", c.Line, got, c.Want)
		}
	}
}

func TestRefreshForMatchesNode(t *testing.T) {
	raw, err := os.ReadFile("testdata/refresh-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Trap Trap `json:"trap"`
		Want any  `json:"want"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		r := RefreshFor(c.Trap)
		var got any
		if r != nil {
			got = roundTrip(t, r)
		}
		if !reflect.DeepEqual(got, c.Want) {
			t.Errorf("%s:\n got %v\nwant %v", c.Trap.Name, got, c.Want)
		}
	}
}

func freeUDPPort(t *testing.T) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

func TestSyslogReceives(t *testing.T) {
	s := NewSyslog()
	port := freeUDPPort(t)
	if st := s.Start(port); !st.Listening {
		t.Fatalf("not listening: %+v", st)
	}
	defer s.Stop()
	got := make(chan Entry, 4)
	s.Subscribe(func(e Entry, total int) { got <- e })
	c, err := net.Dial("udp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, _ = c.Write([]byte("<187>Dec  6 10:00:00 sw %LINK-E-Down: gi1/0/1"))
	select {
	case e := <-got:
		if e.From != "127.0.0.1" || e.Mnemonic == nil || *e.Mnemonic != "LINK-E-Down" || *e.Severity != 3 {
			t.Fatalf("got %+v", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no message")
	}
	st := s.Status()
	if st.Received != 1 || len(st.Sources) != 1 || st.Sources[0].From != "127.0.0.1" {
		t.Fatalf("status %+v", st)
	}
	m := s.MessagesFor("127.0.0.1", nil, "2", nil)
	if m["matched"] != 0 {
		t.Fatalf("severity filter: %v", m)
	}
	m = s.MessagesFor("127.0.0.1", nil, nil, "GI1/0/1")
	if m["matched"] != 1 {
		t.Fatalf("search: %v", m)
	}
	// A second start while listening answers the same port.
	if st := s.Start(0); !st.Listening || st.Port != port {
		t.Fatalf("restart: %+v", st)
	}
}

func TestSyslogBindFailureIsReported(t *testing.T) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := NewSyslog()
	st := s.Start(c.LocalAddr().(*net.UDPAddr).Port)
	if st.Listening || st.Error == nil {
		t.Fatalf("want a failure: %+v", st)
	}
	if s.Status().Error == nil {
		t.Fatal("status carries no error")
	}
}

func TestTrapsReceiveNameAndAnswerInforms(t *testing.T) {
	tr := NewTraps(nil, func(m *Trap) { m.Refresh = RefreshFor(*m) })
	port := freeUDPPort(t)
	if st := tr.Start(port); !st.Listening {
		t.Fatalf("not listening: %+v", st)
	}
	defer tr.Stop()
	got := make(chan Trap, 4)
	tr.Subscribe(func(m Trap) { got <- m })
	done, cancel := tr.WaitFor("127.0.0.1", "1.3.6.1.6.3.1.1.5.3")
	defer cancel()

	g := &gosnmp.GoSNMP{Target: "127.0.0.1", Port: uint16(port), Community: "public", Version: gosnmp.Version2c,
		Timeout: 2 * time.Second, Retries: 1}
	if err := g.Connect(); err != nil {
		t.Fatal(err)
	}
	defer g.Conn.Close()
	trap := gosnmp.SnmpTrap{Variables: []gosnmp.SnmpPDU{
		{Name: ".1.3.6.1.2.1.1.3.0", Type: gosnmp.TimeTicks, Value: uint32(100)},
		{Name: ".1.3.6.1.6.3.1.1.4.1.0", Type: gosnmp.ObjectIdentifier, Value: ".1.3.6.1.6.3.1.1.5.3"},
		{Name: ".1.3.6.1.2.1.2.2.1.1.5", Type: gosnmp.Integer, Value: 5},
		{Name: ".1.3.6.1.2.1.2.2.1.2.5", Type: gosnmp.OctetString, Value: []byte("gi1/0/5")},
	}}
	if _, err := g.SendTrap(trap); err != nil {
		t.Fatal(err)
	}
	select {
	case m := <-got:
		if m.Name != "linkDown" || m.Severity != "warning" || m.OID == nil || *m.OID != "1.3.6.1.6.3.1.1.5.3" {
			t.Fatalf("got %+v", m)
		}
		if len(m.Varbinds) != 2 || m.Varbinds[0].Value != "5" || m.Varbinds[1].Value != "gi1/0/5" {
			t.Fatalf("varbinds %+v", m.Varbinds)
		}
		if m.Refresh == nil || m.Refresh.What != "link" || !reflect.DeepEqual(m.Refresh.Ports, []int{5}) {
			t.Fatalf("refresh %+v", m.Refresh)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no trap")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("WaitFor did not fire")
	}

	// An inform is answered: SendTrap waits for the reply.
	trap.IsInform = true
	if _, err := g.SendTrap(trap); err != nil {
		t.Fatalf("inform not answered: %v", err)
	}
	if m := tr.MessagesFor("127.0.0.1", nil, "GI1/0/5"); m["total"] != 2 || m["shown"] != 2 {
		t.Fatalf("messages %v", m)
	}
	if st := tr.Status(); !reflect.DeepEqual(st.Sources, []string{"127.0.0.1"}) {
		t.Fatalf("status %+v", st)
	}
}

func TestV1TrapIdentity(t *testing.T) {
	p := &gosnmp.SnmpPacket{Version: gosnmp.Version1}
	p.Enterprise = ".1.3.6.1.4.1.9.6.1.101"
	p.SpecificTrap = 180
	m := Shape(p, "10.0.0.2", nil)
	// enterprise.specific, as traps.js makes it (no ".0" between them).
	if want := "1.3.6.1.4.1.9.6.1.101.180"; m.OID == nil || *m.OID != want || m.Name != want {
		t.Fatalf("got %+v", m)
	}
}

func TestSourceLimit(t *testing.T) {
	l := newLimiter("test")
	if !l.admit(false, sourceLimit-1, "a") || !l.admit(true, sourceLimit, "b") {
		t.Fatal("refused within the limit")
	}
	if l.admit(false, sourceLimit, "c") {
		t.Fatal("admitted a new source past the limit")
	}
}

// A busy source keeps exactly its newest syslogPerSource messages, in order,
// however the buffer is trimmed.
func TestSyslogKeepsNewestPerSource(t *testing.T) {
	s := NewSyslog()
	n := syslogPerSource*2 + 37
	for i := 0; i < n; i++ {
		s.Record(Entry{From: "10.0.0.1", Raw: strconv.Itoa(i), At: "t"})
	}
	got := s.MessagesFor("10.0.0.1", 1000, nil, nil)
	if got["held"] != syslogPerSource {
		t.Fatalf("held %v, want %d", got["held"], syslogPerSource)
	}
	msgs := got["messages"].([]Entry)
	if msgs[0].Raw != strconv.Itoa(n-1) || msgs[len(msgs)-1].Raw != strconv.Itoa(n-len(msgs)) {
		t.Fatalf("newest %s, oldest %s", msgs[0].Raw, msgs[len(msgs)-1].Raw)
	}
	b := s.by["10.0.0.1"]
	if first := b.messages[0].Raw; first != strconv.Itoa(n-syslogPerSource) {
		t.Fatalf("oldest held %s, want %d", first, n-syslogPerSource)
	}
}
