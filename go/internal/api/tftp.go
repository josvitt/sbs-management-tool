package api

import (
	"crypto/subtle"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/tftp"
)

// The app's TFTP server is the Go server's: the Node server behind reaches
// it over /internal/tftp (tftp-bridge.js) for the file transfers it still
// makes, so the one UDP port is held by one process.

// servedWaits keeps each offer's "read in full" until Node asks for it.
var servedWaits = struct {
	sync.Mutex
	m map[string]<-chan tftp.Served
}{m: map[string]<-chan tftp.Served{}}

func (s *Server) tftpRoutes() {
	ms := func(v any, def time.Duration) time.Duration {
		if n := reads.Number(v); n > 0 {
			return time.Duration(n) * time.Millisecond
		}
		return def
	}
	s.mux.HandleFunc("POST /internal/tftp/start", s.internal(func(w http.ResponseWriter, b map[string]any) {
		port := -1
		if v, ok := b["port"].(float64); ok {
			port = int(v)
		}
		p, err := s.TFTP.Start(port)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"port": p})
	}))
	s.mux.HandleFunc("POST /internal/tftp/expect", s.internal(func(w http.ResponseWriter, b map[string]any) {
		buf, err := s.TFTP.Expect(reads.String(b["name"]), ms(b["timeoutMs"], 60*time.Second))
		if err != nil {
			writeJSON(w, 504, map[string]any{"error": err.Error()})
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(buf)))
		_, _ = w.Write(buf)
	}))
	s.mux.HandleFunc("POST /internal/tftp/forget", s.internal(func(w http.ResponseWriter, b map[string]any) {
		s.TFTP.Forget(reads.String(b["name"]))
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	s.mux.HandleFunc("POST /internal/tftp/withdraw", s.internal(func(w http.ResponseWriter, b map[string]any) {
		name := reads.String(b["name"])
		s.TFTP.Withdraw(name)
		servedWaits.Lock()
		delete(servedWaits.m, name)
		servedWaits.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	s.mux.HandleFunc("POST /internal/tftp/was-served", s.internal(func(w http.ResponseWriter, b map[string]any) {
		writeJSON(w, 200, map[string]any{"served": s.TFTP.WasServed(reads.String(b["name"]))})
	}))
	s.mux.HandleFunc("POST /internal/tftp/status", s.internal(func(w http.ResponseWriter, b map[string]any) {
		writeJSON(w, 200, s.TFTP.Status())
	}))
	// The file to offer is the body as it is; name and ttlMs in the query.
	s.mux.HandleFunc("POST /internal/tftp/offer", func(w http.ResponseWriter, r *http.Request) {
		if s.hybrid == nil || subtle.ConstantTimeCompare([]byte(r.Header.Get(internalHeader)), []byte(s.hybrid.token)) != 1 {
			fail(w, 404, "Not found.")
			return
		}
		buf, err := io.ReadAll(r.Body)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		name := r.URL.Query().Get("name")
		ttl, _ := strconv.ParseFloat(r.URL.Query().Get("ttlMs"), 64)
		ch := s.TFTP.Offer(name, buf, time.Duration(ttl)*time.Millisecond)
		servedWaits.Lock()
		servedWaits.m[name] = ch
		servedWaits.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	// Answers once a client has read the whole offered file (or the offer
	// is gone, or Node stopped asking).
	s.mux.HandleFunc("POST /internal/tftp/served", func(w http.ResponseWriter, r *http.Request) {
		if s.hybrid == nil || subtle.ConstantTimeCompare([]byte(r.Header.Get(internalHeader)), []byte(s.hybrid.token)) != 1 {
			fail(w, 404, "Not found.")
			return
		}
		name := r.URL.Query().Get("name")
		servedWaits.Lock()
		ch := servedWaits.m[name]
		servedWaits.Unlock()
		if ch == nil {
			writeJSON(w, 404, map[string]any{"error": "not offered"})
			return
		}
		select {
		case sv := <-ch:
			writeJSON(w, 200, map[string]any{"bytes": sv.Bytes, "to": sv.To})
		case <-r.Context().Done():
		}
	})
}
