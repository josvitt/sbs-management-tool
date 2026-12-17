package testswitch

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
)

// Agent is a recorded switch as a real SNMP agent on UDP: SNMPv2c GET,
// GETNEXT, GETBULK and SET from the recording, any community accepted.
// Its control port (the UDP port + 1, HTTP) takes POST /reset with
// {"varbinds": [[oid, type, value], ...]} (the recording again, with those
// values on top; bytes as {"$buf": "<hex>"}), GET /sets (every SET PDU
// since the last call, [[oid, type, value], ...] each) and GET /ready.
type Agent struct {
	Switch *Switch
	Port   int
	// Requests counts the SNMP messages the agent has taken.
	Requests atomic.Int64

	conn *net.UDPConn
	http *http.Server
	wg   sync.WaitGroup
}

var setError = regexp.MustCompile(`^(\w+)(?::\s*(\S+))?`)

// Answer is the agent's reply to one datagram, or nil when it is not SNMP.
func (s *Switch) Answer(msg []byte) []byte {
	req, err := decodeMessage(msg)
	if err != nil {
		return nil
	}
	oids := make([]string, len(req.varbinds))
	for i, vb := range req.varbinds {
		oids[i] = vb.OID
	}
	switch req.pduType {
	case pduGet:
		return s.answerRead(req, s.Get(oids))
	case pduGetNext:
		return s.answerRead(req, s.GetNext(oids))
	case pduGetBulk:
		return s.answerRead(req, s.GetBulk(oids, int(req.a), int(req.b)))
	case pduSet:
		if err := s.Set(req.varbinds); err != nil {
			m := setError.FindStringSubmatch(err.Error())
			status, ok := 0, false
			if m != nil {
				status, ok = errorStatus[m[1]]
			}
			if !ok {
				status = errorStatus["GenErr"]
			}
			at := 1
			for i, vb := range req.varbinds {
				if m != nil && vb.OID == m[2] {
					at = i + 1
				}
			}
			return encodeResponse(req, status, at, req.varbinds)
		}
		return encodeResponse(req, 0, 0, req.varbinds)
	}
	return encodeResponse(req, errorStatus["GenErr"], 1, req.varbinds)
}

func (s *Switch) answerRead(req *message, vbs []Varbind) []byte {
	s.Values.Add(int64(len(vbs)))
	return encodeResponse(req, 0, 0, vbs)
}

// Listen answers SNMP on 127.0.0.1:port (UDP) only, with no control port;
// port 0 picks a free one.
func Listen(sw *Switch, port int) (*Agent, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		return nil, err
	}
	a := &Agent{Switch: sw, Port: conn.LocalAddr().(*net.UDPAddr).Port, conn: conn}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		buf := make([]byte, 65536)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			a.Requests.Add(1)
			if out := sw.Answer(append([]byte{}, buf[:n]...)); out != nil {
				conn.WriteToUDP(out, from)
			}
		}
	}()
	return a, nil
}

// Start listens on 127.0.0.1:port (UDP) and port + 1 (HTTP, the control
// port).
func Start(sw *Switch, port int) (*Agent, error) {
	a, err := Listen(sw, port)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(a.Port+1))
	if err != nil {
		a.Close()
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"ready":true}`) })
	mux.HandleFunc("GET /sets", func(w http.ResponseWriter, r *http.Request) {
		sets := [][][]any{}
		for _, pdu := range sw.TakeSets() {
			one := [][]any{}
			for _, vb := range pdu {
				one = append(one, vb.Recorded())
			}
			sets = append(sets, one)
		}
		json.NewEncoder(w).Encode(map[string]any{"sets": sets})
	})
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Varbinds []json.RawMessage `json:"varbinds"`
		}
		if r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
		}
		var extra []Varbind
		for _, raw := range body.Varbinds {
			vb, err := ParseRecorded(raw)
			if err != nil {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			extra = append(extra, vb)
		}
		sw.Reset(extra)
		fmt.Fprint(w, `{"reset":true}`)
	})
	a.http = &http.Server{Handler: mux}
	a.wg.Add(1)
	go func() { defer a.wg.Done(); a.http.Serve(ln) }()
	return a, nil
}

// Close stops the listeners.
func (a *Agent) Close() {
	a.conn.Close()
	if a.http != nil {
		a.http.Close()
	}
	a.wg.Wait()
}
