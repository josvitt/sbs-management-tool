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

// ---- ping and traceroute run from the switch ----
//
// Starting or removing one is a SET, so those routes pass the write hold
// like every other write. A traceroute runs on the switch while the page
// reads it, and so does a ping; the page removes it when it is done or
// abandoned, and should the page go away first, the server removes it
// TRACE_CLEANUP_MS after the last read.

var diagUserError = regexp.MustCompile(`must|is required|already running|is \d+ to \d+|no longer on the switch`)

func traceCleanupAfter() time.Duration {
	if n, err := strconv.Atoi(os.Getenv("TRACE_CLEANUP_MS")); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return 3 * time.Minute
}

// diagCleanups removes the pings and traceroutes a page left behind: each is
// armed when it starts and again at every read, by its name on the switch.
type diagCleanups struct {
	mu     sync.Mutex
	timers map[string]*time.Timer
}

func (c *diagCleanups) disarm(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tm := c.timers[name]; tm != nil {
		tm.Stop()
	}
	delete(c.timers, name)
}

func (s *Server) diagRoutes() {
	c := &diagCleanups{timers: map[string]*time.Timer{}}
	w := func(path, what string, fn writeFn) { s.writeRoute("diag", path, what, fn, diagUserError, nil) }
	type M = reads.M
	type R = reads.R
	arm := func(b map[string]any, what string, name string, stop func(r *R) (M, error)) {
		t, _ := targetOf(b)
		key := reads.String(t["host"]) + " " + name
		c.disarm(key)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.timers[key] = time.AfterFunc(traceCleanupAfter(), func() {
			c.disarm(key)
			if _, err := s.withWriteSession(t, stop); err == nil {
				log.Printf("[diag] Removed a %s the page left behind: %s", what, key)
			}
		})
	}
	disarm := func(b map[string]any, name any) {
		t, _ := targetOf(b)
		c.disarm(reads.String(t["host"]) + " " + reads.String(name))
	}
	stopPing := func(name any) func(r *R) (M, error) { return func(r *R) (M, error) { return r.StopPing(name) } }
	stopTrace := func(name any) func(r *R) (M, error) { return func(r *R) (M, error) { return r.StopTrace(name) } }

	// { address, count?, timeoutMs? }: a short ping, answered when it ends.
	w("/api/diag/ping", "Ping run from the switch", func(r *R, b map[string]any) (M, error) {
		return r.Ping(b["address"], b["count"], b["timeoutMs"])
	})
	// { address, by?, version?, ifIndex?, source?, intervalMs?, count? } -> { ping, ... }
	w("/api/diag/ping/start", "Ping started from the switch", func(r *R, b map[string]any) (M, error) {
		out, err := r.StartPing(M(b))
		if err == nil {
			arm(b, "ping", out["ping"].(string), stopPing(out["ping"]))
		}
		return out, err
	})
	// { ping }
	s.readRoute("/api/diag/ping/read", func(r *reads.R, b map[string]any) (any, error) {
		out, err := r.ReadPing(b["ping"])
		if err != nil {
			return nil, err
		}
		arm(b, "ping", reads.String(b["ping"]), stopPing(b["ping"]))
		return out, nil
	})
	w("/api/diag/ping/stop", "Ping removed from the switch", func(r *R, b map[string]any) (M, error) {
		out, err := r.StopPing(b["ping"])
		if err == nil {
			disarm(b, b["ping"])
		}
		return out, err
	})
	// { address, by?, version?, ifIndex?, source?, maxHops?, timeoutSec? } -> { test, ... }
	w("/api/diag/traceroute/start", "Traceroute started from the switch", func(r *R, b map[string]any) (M, error) {
		out, err := r.StartTrace(M(b))
		if err == nil {
			arm(b, "traceroute", out["test"].(string), stopTrace(out["test"]))
		}
		return out, err
	})
	// { test }
	s.readRoute("/api/diag/traceroute/read", func(r *reads.R, b map[string]any) (any, error) {
		out, err := r.ReadTrace(b["test"])
		if err != nil {
			return nil, err
		}
		arm(b, "traceroute", reads.String(b["test"]), stopTrace(b["test"]))
		return out, nil
	})
	w("/api/diag/traceroute/stop", "Traceroute removed from the switch", func(r *R, b map[string]any) (M, error) {
		out, err := r.StopTrace(b["test"])
		if err == nil {
			disarm(b, b["test"])
		}
		return out, err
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
