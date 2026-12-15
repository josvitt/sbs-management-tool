package api

import (
	"errors"
	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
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

// recordConfig offers a running-config to the history; the stored id or nil.
func (s *Server) recordConfig(host, text string) any {
	v, err := s.ConfigHist.Record(host, text)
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
func (s *Server) collectorFetch(t map[string]any, giveUp <-chan struct{}) (string, any, error) {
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
	return text, s.recordConfig(t["host"].(string), text), nil
}

func (s *Server) configRoutes() {
	s.mux.HandleFunc("GET /api/tftp/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.TFTP.Status())
	})
	hostOf := func(r *http.Request) string {
		h := r.URL.Query().Get("host")
		if len(h) > 255 {
			return ""
		}
		return h
	}
	// Stored running-config versions of one switch; nothing talks to it.
	s.mux.HandleFunc("GET /api/config/history", func(w http.ResponseWriter, r *http.Request) {
		host := hostOf(r)
		if host == "" {
			fail(w, 400, "host is required.")
			return
		}
		writeJSON(w, 200, map[string]any{"host": host, "versions": s.ConfigHist.List(host)})
	})
	s.mux.HandleFunc("GET /api/config/history/version", func(w http.ResponseWriter, r *http.Request) {
		host := hostOf(r)
		if host == "" {
			fail(w, 400, "host is required.")
			return
		}
		v := s.ConfigHist.Get(host, r.URL.Query().Get("id"))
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
			s.recordConfig(t["host"].(string), out["text"].(string))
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
		v := s.ConfigHist.Get(host, reads.String(b["id"]))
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
