package api

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/confighist"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/streams"
)

// ---- routes/config.js and the restore of routes/maint.js ----
//
// The configuration copies over the TFTP receiver (internal/cfgcopy) and the
// config history (internal/confighist). The fetch, sync and restore hold
// the switch's collection like every other write.

// tftpPort is TFTP_PORT, or -1 (69).
func tftpPort(b map[string]any) int {
	if b != nil {
		if n := reads.Number(b["tftpPort"]); n > 0 {
			return int(n)
		}
	}
	if n, err := strconv.Atoi(os.Getenv("TFTP_PORT")); err == nil && n > 0 {
		return n
	}
	return -1
}

// copier is a Copier for a request's target.
func (s *Server) copier(t map[string]any, port int) *cfgcopy.Copier {
	host := t["host"].(string)
	return &cfgcopy.Copier{
		Host: host, TFTP: s.TFTP, TftpPort: port,
		CopyFinished: func() (<-chan struct{}, func()) { return s.Traps.WaitFor(host, streams.RLCopyFinishedOID) },
		Open: func() (*reads.R, error) {
			sess, err := snmpx.Open(snmpx.TargetFrom(t))
			if err != nil {
				return nil, err
			}
			return reads.New(sess, s.MIB), nil
		},
	}
}

// ---- whose history it is ----
//
// The history belongs to the switch, by its base MAC address
// (dot1dBaseBridgeAddress), never to the address it answers on. What is
// stored or restored goes by the switch that answers now; the pages, which
// must also show the history of a switch that is down, by the last answer.

const baseMACOID = "1.3.6.1.2.1.17.1.1.0"

// identities is the base MAC address each host:port last gave when asked,
// and when (ISO).
type identities struct {
	mu sync.Mutex
	m  map[string][2]string
}

func addressOf(t map[string]any) confighist.Switch {
	host, _ := t["host"].(string)
	return confighist.Switch{Host: host, Port: reads.String(numOr(t["port"], 161))}
}

// switchNow asks the switch which one it is, and falls back to the last
// answer when it gives none.
func (s *Server) switchNow(t map[string]any) confighist.Switch {
	sess, err := snmpx.Open(snmpx.TargetFrom(t))
	if err != nil {
		return s.switchLast(addressOf(t))
	}
	defer sess.Close()
	mac := collector.BaseMACOf(hex.EncodeToString(reads.New(sess, s.MIB).GetBytes(baseMACOID)))
	if mac == "" {
		return s.switchLast(addressOf(t))
	}
	sw := addressOf(t)
	sw.ID = mac
	s.idents.mu.Lock()
	defer s.idents.mu.Unlock()
	if s.idents.m == nil {
		s.idents.m = map[string][2]string{}
	}
	s.idents.m[sw.Host+" "+sw.Port] = [2]string{mac, nowISO()}
	return sw
}

// switchLast is sw with the base MAC address its address last gave: to
// switchNow, or in the last full read (the one kept on disk after a
// restart), whichever is newer.
func (s *Server) switchLast(sw confighist.Switch) confighist.Switch {
	var at string
	if s.Collector != nil {
		sw.ID, at = s.Collector.BaseMAC(sw.Host, sw.Port)
	}
	s.idents.mu.Lock()
	defer s.idents.mu.Unlock()
	port := sw.Port
	if port == "" {
		port = "161"
	}
	if x := s.idents.m[sw.Host+" "+port]; x[0] != "" && (sw.ID == "" || x[1] >= at) {
		sw.ID = x[0]
	}
	return sw
}

// adoptOldVersions gives each saved switch the versions 2.132 and older kept
// under its address, before the first read of this run: the last read kept
// on disk says which switch was at that address then. One with no such read
// takes them when it first answers. The versions of an address that is no
// longer saved are set aside (confighist.SetAside).
func (s *Server) adoptOldVersions() {
	st, bad := s.Vault.Load()
	if bad || st == nil {
		return
	}
	var hosts []string
	for _, x := range keepableSwitches(st.Switches) {
		t, _ := x["target"].(map[string]any)
		sw := addressOf(t)
		hosts = append(hosts, sw.Host)
		if s.LastRead == nil || !s.ConfigHist.HasOld(sw.Host) {
			continue
		}
		var data map[string]any
		if js, _ := s.LastRead.Load(collector.KeyOf(t)); js != nil && json.Unmarshal(js, &data) == nil {
			sw.ID, _ = collector.ReadOf(data)
			s.ConfigHist.Adopt(sw)
		}
	}
	s.ConfigHist.SetAside(hosts)
}

// recordConfig offers a running-config to the history, with why it was
// fetched; the stored id or nil.
func (s *Server) recordConfig(t map[string]any, text, reason string) any {
	host := t["host"].(string)
	v, err := s.ConfigHist.Record(s.switchNow(t), text, reason)
	if err != nil {
		log.Printf("[config] Could not store the config version: %s %s", host, err.Error())
		return nil
	}
	if v == nil {
		return nil
	}
	return v.ID
}

// collectorFetch is the collector's config pull: the running config over
// the TFTP receiver, offered to the history.
func (s *Server) collectorFetch(t map[string]any, reason string, giveUp <-chan struct{}) (string, any, error) {
	c := s.copier(t, tftpPort(nil))
	c.GiveUp = giveUp
	out, err := c.FetchConfig("running", 0)
	if errors.Is(err, cfgcopy.ErrGaveUp) {
		return "", nil, collector.ErrPullDropped
	}
	if err != nil {
		return "", nil, err
	}
	text := out["text"].(string)
	return text, s.recordConfig(t, text, reason), nil
}

func (s *Server) configRoutes() {
	s.mux.HandleFunc("GET /api/tftp/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.TFTP.Status())
	})
	// The switch last seen at ?host= (and ?port=, 161 when not given).
	switchOf := func(r *http.Request) (confighist.Switch, bool) {
		sw := confighist.Switch{Host: r.URL.Query().Get("host"), Port: r.URL.Query().Get("port")}
		if sw.Host == "" || len(sw.Host) > 255 || len(sw.Port) > 5 {
			return sw, false
		}
		return s.switchLast(sw), true
	}
	// Stored running-config versions of one switch; nothing talks to it.
	s.mux.HandleFunc("GET /api/config/history", func(w http.ResponseWriter, r *http.Request) {
		sw, ok := switchOf(r)
		if !ok {
			fail(w, 400, "host is required.")
			return
		}
		writeJSON(w, 200, map[string]any{"host": sw.Host, "versions": s.ConfigHist.List(sw)})
	})
	s.mux.HandleFunc("GET /api/config/history/version", func(w http.ResponseWriter, r *http.Request) {
		sw, ok := switchOf(r)
		if !ok {
			fail(w, 400, "host is required.")
			return
		}
		v := s.ConfigHist.Get(sw, r.URL.Query().Get("id"))
		if v == nil {
			fail(w, 404, "No such version.")
			return
		}
		writeJSON(w, 200, v)
	})
	// The switch copies its config to this app through rlCopyTable, a SET.
	s.mux.HandleFunc("POST /api/config/fetch", s.post(func(w http.ResponseWriter, b map[string]any) {
		end := s.hold(b)
		defer end()
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		kind, _ := b["kind"].(string)
		if kind == "" {
			kind = "running"
		}
		out, err := s.copier(t, tftpPort(b)).FetchConfig(kind, 0)
		if err != nil {
			log.Printf("[config] Configuration fetch failed: %s %s %s", t["host"], kind, err.Error())
			fail(w, 502, err.Error())
			return
		}
		// A running-config fetched by hand is a version too.
		if kind == "running" {
			s.recordConfig(t, out["text"].(string), confighist.ReasonFetch)
		}
		writeJSON(w, 200, out)
	}))
	// Copies one config over another: how "sync" saves running to startup.
	s.mux.HandleFunc("POST /api/config/sync", s.post(func(w http.ResponseWriter, b map[string]any) {
		end := s.hold(b)
		defer end()
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		from, _ := b["from"].(string)
		to, _ := b["to"].(string)
		if from == "" {
			from = "running"
		}
		if to == "" {
			to = "startup"
		}
		out, err := s.copier(t, -1).CopyConfig(from, to, int(reads.Number(b["unit"])), 0)
		if err != nil {
			log.Printf("[config] Configuration sync failed: %s %s -> %s %s", t["host"], from, to, err.Error())
			fail(w, 502, err.Error())
			return
		}
		writeJSON(w, 200, out)
	}))
	// Restore a stored version to startup. Body: { target, id }
	s.mux.HandleFunc("POST /api/config/restore", s.post(func(w http.ResponseWriter, b map[string]any) {
		end := s.hold(b)
		defer end()
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		host := t["host"].(string)
		v := s.ConfigHist.Get(s.switchLast(addressOf(t)), reads.String(b["id"]))
		// Another switch may have this address by now: a version goes back
		// only to the switch it came from.
		if v != nil {
			if v = s.ConfigHist.Get(s.switchNow(t), v.ID); v == nil {
				fail(w, 409, "Another switch answers at this address now, so the version was not restored.")
				return
			}
		}
		if v == nil {
			fail(w, 404, "That stored version is not there any more.")
			return
		}
		out, err := s.copier(t, tftpPort(nil)).RestoreStartup(*v.Text, -1)
		if err != nil {
			log.Printf("[maint] Config restore failed: %s %s %s", host, v.ID, err.Error())
			fail(w, 502, err.Error())
			return
		}
		log.Printf("[maint] Stored configuration restored to startup: %s %s", host, v.ID)
		res := reads.M{"ok": true, "id": v.ID, "at": v.At}
		for k, x := range out {
			res[k] = x
		}
		writeJSON(w, 200, res)
	}))
}
