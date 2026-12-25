package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/store"
	"github.com/josvitt/sbs-management-tool/go/internal/streams"
)

// ---- the syslog and trap receivers and their routes ----
//
// The receivers start with the app and are left running: a trap that
// arrives while nobody is looking is exactly the one worth having kept. Each
// message is also written to logs/<kind>/<source>.log, and a trap that names
// a part of the switch re-reads that part now.

// envPort is a receiver's port from its environment variable, 0 for the default.
func envPort(name string) int {
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// newStreams makes the receivers; StartReceivers starts them.
func (s *Server) newStreams() {
	s.Syslog = streams.NewSyslog()
	s.Traps = streams.NewTraps(s.MIB, func(m *streams.Trap) {
		// The part of the switch the trap says changed, carried on the
		// message so the page asks for the same targeted re-read.
		m.Refresh = streams.RefreshFor(*m)
	})
	s.Traps.Subscribe(s.onTrap)
	// A syslog message that says a part of the switch changed re-reads it
	// as a trap of that kind would: switches sending only syslog here still
	// keep the app current.
	s.Syslog.Annotate = func(e *streams.Entry) { e.Refresh = streams.SyslogRefreshFor(*e) }
	s.Syslog.Subscribe(func(e streams.Entry, _ int) {
		s.persistStreamLine("syslog", e.From, e)
		if e.Refresh != nil {
			s.logWatch.heard(e.From, derefOr(e.Mnemonic, ""))
			s.reReadFor(e.From, "Syslog message", derefOr(e.Mnemonic, "message"), e.Refresh)
		}
	})
	s.logWatch = newLogWatch(s)
}

// trapCommunity is the community the switch puts on the traps it sends
// here: the receiver takes any, and the switch's own communities must not
// travel in every trap.
const trapCommunity = "sbs-traps"

// trapRecipientState is whether the recipients list holds this app (its
// address on the trap port, as a trap or inform), and what has arrived.
func (s *Server) trapRecipientState(host, addr string, recipients any) map[string]any {
	st := s.Traps.Status()
	port := DefaultTrapPortOr(st.Port)
	configured := false
	n := 0
	list, _ := recipients.([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		if m == nil {
			continue
		}
		n++
		if reads.String(m["address"]) == addr && reads.String(m["port"]) == strconv.Itoa(port) &&
			reads.String(m["status"]) == "active" {
			configured = true
		}
	}
	heard := 0
	for _, src := range st.Sources {
		if src == host {
			heard, _ = s.Traps.MessagesFor(host, 1, nil)["total"].(int)
		}
	}
	return map[string]any{"ourAddress": addr, "port": port, "receiver": st, "configured": configured,
		"recipients": n, "heard": heard}
}

// DefaultTrapPortOr is the receiver's port, or the default when it has none.
func DefaultTrapPortOr(p *int) int {
	if p != nil && *p > 0 {
		return *p
	}
	return streams.DefaultTrapPort
}

// firstFailure is the detail of the first step of an applied plan that failed.
func firstFailure(ap reads.M) string {
	if l, ok := ap["log"].(reads.L); ok {
		for _, e := range l {
			if m, ok := e.(reads.M); ok && m["ok"] == false {
				return reads.String(m["title"]) + ": " + reads.String(m["detail"])
			}
		}
	}
	return "the switch refused the recipient"
}

func derefOr(p *string, or string) string {
	if p == nil || *p == "" {
		return or
	}
	return *p
}

// StartReceivers starts the syslog and trap receivers. A port that cannot be
// had is logged and shown in the receiver's status; the app still runs.
func (s *Server) StartReceivers() {
	// What earlier runs left counts too: the limit is on the folder.
	trimStreamLogs(filepath.Join(s.AppDir, "logs", "syslog"), true)
	trimStreamLogs(filepath.Join(s.AppDir, "logs", "traps"), true)
	s.Traps.Start(envPort("TRAP_PORT"))
	s.Syslog.Start(envPort("SYSLOG_PORT"))
}

// StopReceivers closes them.
func (s *Server) StopReceivers() {
	s.Traps.Stop()
	s.Syslog.Stop()
}

// jsonLine is JSON.stringify: no HTML escaping, no newline.
func jsonLine(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}

// streamLogBytes is the most logs/syslog and logs/traps may each hold
// (SBS_STREAM_LOG_MAX_MB, 1024). Each source's file is capped by rotation,
// but the source is the packet's own, easily forged, address, so without
// this the number of files, and the disk they fill, has no end.
var streamLogBytes = func() int64 {
	if n, err := strconv.Atoi(os.Getenv("SBS_STREAM_LOG_MAX_MB")); err == nil && n > 0 {
		return int64(n) << 20
	}
	return 1 << 30
}()

// streamTrimEvery is how often a stream folder is checked against
// streamLogBytes while messages arrive.
const streamTrimEvery = time.Minute

var (
	streamTrimMu sync.Mutex
	streamTrimAt = map[string]time.Time{}
)

// trimStreamLogs keeps a stream folder within streamLogBytes, oldest files
// first, at most once per streamTrimEvery unless now is set.
func trimStreamLogs(dir string, now bool) {
	streamTrimMu.Lock()
	if !now && time.Since(streamTrimAt[dir]) < streamTrimEvery {
		streamTrimMu.Unlock()
		return
	}
	streamTrimAt[dir] = time.Now()
	streamTrimMu.Unlock()
	if n := store.TrimDir(dir, streamLogBytes); n > 0 {
		log.Printf("[streams] Deleted the oldest received-message logs to stay within %d MB: %s, %d files", streamLogBytes>>20, dir, n)
	}
}

// persistStreamLine is one message onto
// logs/<kind>/<host>.log, 5 MB a file, ten kept, and the folder kept
// within streamLogBytes.
func (s *Server) persistStreamLine(kind, host string, v any) {
	if host == "" {
		host = "unknown"
	}
	dir := filepath.Join(s.AppDir, "logs", kind)
	file := filepath.Join(dir, unsafeFileChars.ReplaceAllString(host, "_")+".log")
	store.AppendLine(file, jsonLine(v), 5*1024*1024, 10)
	trimStreamLogs(dir, false)
}

var configChangedTrap = regexp.MustCompile(`(?i)ccmCLIRunningConfigChanged|runningConfigChanged`)

// trapSuggestsConfigChange: a trap that announces a running-config change.
// The C1200/C1300 have none (their copy traps fire on the app's own pulls
// too, routes/streams.js), so this is for platforms that send one.
func trapSuggestsConfigChange(m streams.Trap) bool {
	hay := m.Name + " "
	if m.OID != nil {
		hay += *m.OID
	}
	hay += " "
	parts := make([]string, len(m.Varbinds))
	for i, v := range m.Varbinds {
		parts[i] = v.Name + " " + v.OID
	}
	return configChangedTrap.MatchString(hay + strings.Join(parts, " "))
}

// onTrap keeps each trap on disk, and re-reads the part of the switch it
// names, with or without a browser open.
func (s *Server) onTrap(m streams.Trap) {
	s.persistStreamLine("traps", m.Source, m)
	if s.Collector == nil || m.Source == "" || m.Source == "unknown" {
		return
	}
	if trapSuggestsConfigChange(m) {
		s.Collector.FlagConfigChange(m.Source)
	}
	if r := m.Refresh; r != nil {
		s.reReadFor(m.Source, "Trap", m.Name, r)
	}
}

// reReadFor re-reads the part of the switch at source that a trap or a
// syslog message (what, named name) says changed.
func (s *Server) reReadFor(source, what, name string, r *streams.Refresh) {
	if s.Collector == nil || source == "" || source == "unknown" {
		return
	}
	log.Printf("[traps] %s re-reads part of the switch: %s %s, %s", what, source, name, r.What)
	ports := make([]float64, len(r.Ports))
	for i, p := range r.Ports {
		ports[i] = float64(p)
	}
	parts := collector.Parts{Tables: r.Tables, Modules: r.Modules, Ports: ports, PortNames: r.PortNames,
		PortTables: r.PortTables, Full: r.Full}
	c := s.Collector
	go c.Refresh(source, parts)
}

// sse starts a server-sent event stream; send writes one event, and done
// is closed when the browser goes away.
func sse(w http.ResponseWriter, r *http.Request, ping string, attach func(send func(v any)) func()) {
	fl, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "streaming is not supported")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	out := make(chan string, 1024)
	write := func(s string) {
		select {
		case out <- s:
		default: // a browser that cannot keep up misses messages, never stalls a receiver
		}
	}
	// Attached before the first line goes out, so a message that arrives as
	// soon as the client sees the stream open is not missed; it waits in out.
	detach := attach(func(v any) { write("data: " + jsonLine(v) + "\n\n") })
	defer detach()
	_, _ = w.Write([]byte("retry: 3000\n\n"))
	fl.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case s := <-out:
			if _, err := w.Write([]byte(s)); err != nil {
				return
			}
			fl.Flush()
		case <-tick.C:
			if _, err := w.Write([]byte(": " + ping + "\n\n")); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func (s *Server) streamRoutes() {
	// ---- live, for every switch a page holds ----
	// One stream for them all: a browser opens six connections to one
	// address, and a stream keeps its own for as long as the page is open.
	// Each event names its switch: { host, trap }, { host, message, total }
	// for a syslog message, { host, logEntry, refresh } for a new row in the
	// switch's own log, which is watched while a page asks for it.
	s.mux.HandleFunc("GET /api/live", func(w http.ResponseWriter, r *http.Request) {
		hosts := map[string]bool{}
		for _, h := range strings.Split(r.URL.Query().Get("hosts"), ",") {
			if h = strings.TrimSpace(h); h != "" {
				hosts[h] = true
			}
		}
		if len(hosts) == 0 {
			fail(w, 400, "hosts is required.")
			return
		}
		sse(w, r, "ping", func(send func(v any)) func() {
			offs := []func(){
				s.Traps.Subscribe(func(m streams.Trap) {
					if hosts[m.Source] {
						send(map[string]any{"host": m.Source, "trap": m})
					}
				}),
				s.Syslog.Subscribe(func(e streams.Entry, total int) {
					if hosts[e.From] {
						send(map[string]any{"host": e.From, "message": e, "total": total})
					}
				}),
			}
			for h := range hosts {
				offs = append(offs, s.logWatch.watch(h, send))
			}
			return func() {
				for _, off := range offs {
					off()
				}
			}
		})
	})

	// ---- SNMP traps ----
	s.mux.HandleFunc("GET /api/traps/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.Traps.Status())
	})
	s.mux.HandleFunc("POST /api/traps/messages", s.post(func(w http.ResponseWriter, b map[string]any) {
		if !reads.Truthy(b["host"]) {
			fail(w, 400, "host is required.")
			return
		}
		writeJSON(w, 200, s.Traps.MessagesFor(reads.String(b["host"]), b["limit"], b["search"]))
	}))
	// Is this switch sending its traps to us? Its notification recipients,
	// whether one is this app's address, and how many traps have arrived.
	s.mux.HandleFunc("POST /api/traps/recipient", s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		host := t["host"].(string)
		addr := localAddressFor(host)
		if addr == nil {
			fail(w, 502, "Could not determine a local address reachable from "+host)
			return
		}
		var kinds reads.M
		out, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) {
			m, _ := r.SnmpConfigAction("recipients", reads.SnmpMeta{}, false)
			kinds, _ = r.LiveTraps()
			return m, nil
		})
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		st := s.trapRecipientState(host, *addr, out["recipients"])
		st["kinds"] = kinds
		writeJSON(w, 200, st)
	}))

	// Writes to the switch: adds this machine as an SNMPv2c trap recipient,
	// so the pages follow the switch's changes as they happen.
	s.mux.HandleFunc("POST /api/traps/configure", s.post(func(w http.ResponseWriter, b map[string]any) {
		end := s.hold(b)
		defer end()
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		host := t["host"].(string)
		started := s.Traps.Start(envPort("TRAP_PORT"))
		if !started.Listening || started.Port == nil {
			why := "unknown reason"
			if started.Error != nil {
				why = *started.Error
			}
			fail(w, 502, "The trap receiver is not running, so there is nothing to point the switch at: "+why)
			return
		}
		addr := localAddressFor(host)
		if addr == nil {
			fail(w, 502, "Could not determine a local address reachable from "+host)
			return
		}
		var list any
		var kinds reads.M
		out, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) {
			m, _ := r.SnmpConfigAction("recipients", reads.SnmpMeta{}, false)
			// The kinds of trap the pages use but the switch leaves off:
			// LLDP neighbours and PoE (reads/live_traps.go).
			k, err := r.TurnOnLiveTraps()
			if err != nil {
				return nil, err
			}
			kinds = k
			if st := s.trapRecipientState(host, *addr, m["recipients"]); st["configured"] == true {
				list = m["recipients"]
				return reads.M{"already": true}, nil
			}
			res, _, err := r.SnmpConfigApply("recipient-add-apply", map[string]any{"cfg": map[string]any{
				"ip": *addr, "port": float64(*started.Port), "ntype": "trap", "version": "2c", "community": trapCommunity}})
			if err != nil {
				return nil, err
			}
			if ap, ok := res["applied"].(reads.M); ok && ap["ok"] == false {
				return nil, errors.New(firstFailure(ap))
			}
			m, _ = r.SnmpConfigAction("recipients", reads.SnmpMeta{}, false)
			list = m["recipients"]
			return res, nil
		})
		if err != nil {
			log.Printf("[traps] Could not point the switch's traps here: %s %s", host, err.Error())
			fail(w, 502, err.Error())
			return
		}
		st := s.trapRecipientState(host, *addr, list)
		st["kinds"] = kinds
		if out["already"] != true {
			log.Printf("[traps] The switch now sends its traps here: %s -> %s:%d", host, *addr, *started.Port)
		}
		log.Printf("[traps] Traps the pages use turned on: %s, LLDP on %v port(s), PoE on %v group(s)", host, kinds["lldpPortsOn"], kinds["poeGroupsOn"])
		if s.Collector != nil {
			c := s.Collector
			go c.RefreshModules(host, []string{"snmpConfig", "phonepower"})
		}
		st["ok"] = st["configured"] == true
		writeJSON(w, 200, st)
	}))

	// ---- syslog ----
	s.mux.HandleFunc("GET /api/syslog/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.Syslog.Status())
	})
	s.mux.HandleFunc("POST /api/syslog/messages", s.post(func(w http.ResponseWriter, b map[string]any) {
		if !reads.Truthy(b["host"]) {
			fail(w, 400, "host is required.")
			return
		}
		out := map[string]any{"receiver": s.Syslog.Status()}
		for k, v := range s.Syslog.MessagesFor(reads.String(b["host"]), b["limit"], b["maxSeverity"], b["search"]) {
			out[k] = v
		}
		writeJSON(w, 200, out)
	}))

	// Is this switch already sending to us? What the switch says its
	// collectors are, and whether anything has arrived.
	s.mux.HandleFunc("POST /api/syslog/collectors", s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		host := t["host"].(string)
		addr := localAddressFor(host)
		if addr == nil {
			fail(w, 502, "Could not determine a local address reachable from "+host)
			return
		}
		info, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) { return r.ReadSyslogCollectors(*addr), nil })
		if err != nil {
			log.Printf("[syslog] Could not read syslog collectors: %s %s", host, err.Error())
			fail(w, 502, err.Error())
			return
		}
		status := s.Syslog.Status()
		var heard any
		for _, src := range status.Sources {
			if src.From == host {
				heard = src
				break
			}
		}
		out := map[string]any{"ourAddress": *addr, "receiver": status, "heard": heard}
		for k, v := range info {
			out[k] = v
		}
		writeJSON(w, 200, out)
	}))

	// Writes to the switch: adds this machine as a syslog destination.
	s.mux.HandleFunc("POST /api/syslog/configure", s.post(func(w http.ResponseWriter, b map[string]any) {
		end := s.hold(b)
		defer end()
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		host := t["host"].(string)
		if sev, ok := b["severity"]; ok && sev != nil {
			n, isNum := sev.(float64)
			if !isNum || n != float64(int(n)) || n < 0 || n > 7 {
				fail(w, 400, "severity must be a number from 0 (emergency) to 7 (debug).")
				return
			}
		}
		started := s.Syslog.Start(envPort("SYSLOG_PORT"))
		if !started.Listening {
			why := "unknown reason"
			if started.Error != nil {
				why = *started.Error
			}
			fail(w, 502, "The syslog receiver is not running, so there is nothing to point the switch at: "+why)
			return
		}
		addr := localAddressFor(host)
		if addr == nil {
			fail(w, 502, "Could not determine a local address reachable from "+host)
			return
		}
		out, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) {
			return r.AddSyslogCollector(host, *addr, started.Port, b["severity"])
		})
		if err != nil {
			log.Printf("[syslog] Could not configure syslog: %s %s", host, err.Error())
			fail(w, 502, err.Error())
			return
		}
		writeJSON(w, 200, out)
	}))
}
