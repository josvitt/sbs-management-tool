package api

import (
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- routes/diag.js: ping and traceroute run from the switch ----
//
// Starting or removing one is a SET, so those routes pass the write hold
// like every other write. A traceroute runs on the switch while the page
// reads it; the page removes it when it is done or abandoned, and should
// the page go away first, the server removes it TRACE_CLEANUP_MS after it
// started.

var diagUserError = regexp.MustCompile(`must|is required|already running|is \d+ to \d+|no longer on the switch`)

func traceCleanupAfter() time.Duration {
	if n, err := strconv.Atoi(os.Getenv("TRACE_CLEANUP_MS")); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return 3 * time.Minute
}

type traceCleanups struct {
	mu     sync.Mutex
	timers map[string]*time.Timer
}

func (s *Server) diagRoutes() {
	c := &traceCleanups{timers: map[string]*time.Timer{}}
	w := func(path, what string, fn writeFn) { s.writeRoute("diag", path, what, fn, diagUserError, nil) }
	type M = reads.M
	type R = reads.R

	// { address, count?, timeoutMs? }
	w("/api/diag/ping", "Ping run from the switch", func(r *R, b map[string]any) (M, error) {
		return r.Ping(b["address"], b["count"], b["timeoutMs"])
	})
	// { address, maxHops? } -> { test, ... }
	w("/api/diag/traceroute/start", "Traceroute started from the switch", func(r *R, b map[string]any) (M, error) {
		out, err := r.StartTrace(b["address"], b["maxHops"])
		if err != nil {
			return nil, err
		}
		t, _ := targetOf(b)
		test := out["test"].(string)
		c.mu.Lock()
		c.timers[test] = time.AfterFunc(traceCleanupAfter(), func() {
			c.mu.Lock()
			delete(c.timers, test)
			c.mu.Unlock()
			if _, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) { return r.StopTrace(test) }); err == nil {
				log.Printf("[diag] Removed a traceroute the page left behind: %s %s", reads.String(t["host"]), test)
			}
		})
		c.mu.Unlock()
		return out, nil
	})
	// { test }
	w("/api/diag/traceroute/stop", "Traceroute removed from the switch", func(r *R, b map[string]any) (M, error) {
		out, err := r.StopTrace(b["test"])
		if err != nil {
			return nil, err
		}
		test := out["test"].(string)
		c.mu.Lock()
		if tm := c.timers[test]; tm != nil {
			tm.Stop()
		}
		delete(c.timers, test)
		c.mu.Unlock()
		return out, nil
	})

	// routes/opc.js /api/opc/status: one GET of a capture point's counters.
	s.mux.HandleFunc("POST /api/opc/status", s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		if !reads.Truthy(b["name"]) {
			fail(w, 400, "name is required.")
			return
		}
		i := reads.NameIndex(reads.String(b["name"]))
		names := []string{"state", "bufferUsed", "packets", "dropped", "pps"}
		cols := []int{13, 4, 5, 6, 7}
		oids := make([]string, len(cols))
		for k, col := range cols {
			oids[k] = opcCP + ".1.1." + strconv.Itoa(col) + "." + i
		}
		sess, err := snmpx.Open(snmpx.TargetFrom(t))
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		withDeadline(w, func() (int, any) {
			defer sess.Close()
			vbs, err := reads.New(sess, s.MIB).GetChunk(oids)
			if err != nil {
				return 502, map[string]any{"error": err.Error()}
			}
			out := map[string]any{}
			for k, n := range names {
				if k < len(vbs) && !vbs[k].IsErr() {
					out[n] = vbs[k].Value
				} else {
					out[n] = nil
				}
			}
			out["stateText"] = nil
			if out["state"] != nil {
				switch reads.Number(out["state"]) {
				case 1:
					out["stateText"] = "active"
				case 2:
					out["stateText"] = "inactive"
				}
			}
			return 200, out
		})
	}))
}
