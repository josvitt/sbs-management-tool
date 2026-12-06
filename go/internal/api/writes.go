package api

import (
	"log"
	"net/http"
	"regexp"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- writes (routes/lib/settings-route.js writeRoute, write-hold.js) ----

// userError is settings-route.js USER_ERROR: a message that names a bad
// value is the operator's mistake, a 400.
var userError = regexp.MustCompile(`must|is required|Nothing to change|is 0 to|is 1 to`)

// hold is write-hold.js writeHold for one request: the switch's full
// collection held before anything is sent, and until end, which the route
// calls once it has answered.
func (s *Server) hold(b map[string]any) func() {
	t, ok := targetOf(b)
	if !ok || s.Collector == nil {
		return func() {}
	}
	host := t["host"].(string)
	s.Collector.HoldForWrite(host)
	return s.Collector.WriteStarted(host)
}

// writeFn is a module's write: what it returns is added to { ok: true }.
type writeFn func(r *reads.R, b map[string]any) (reads.M, error)

// writeRoute is settings-route.js writeRoute: POST path, a write under the
// write hold over one session, logged under tag; 400 without target.host,
// 400 when the message matches ue (userError when nil), 502 otherwise.
// session ({ timeout, retries }) overrides the target's.
func (s *Server) writeRoute(tag, path, what string, fn writeFn, ue *regexp.Regexp, session map[string]any) {
	if ue == nil {
		ue = userError
	}
	s.mux.HandleFunc("POST "+path, s.post(func(w http.ResponseWriter, b map[string]any) {
		end := s.hold(b)
		defer end()
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		if session != nil {
			t = copyMap(t)
			for k, v := range session {
				t[k] = v
			}
		}
		host := t["host"].(string)
		out, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) { return fn(r, b) })
		if err != nil {
			log.Printf("[%s] %s failed: %s %s", tag, what, host, err.Error())
			st := 502
			if ue.MatchString(err.Error()) {
				st = 400
			}
			fail(w, st, err.Error())
			return
		}
		log.Printf("[%s] %s: %s", tag, what, host)
		res := reads.M{"ok": true}
		for k, v := range out {
			res[k] = v
		}
		writeJSON(w, 200, res)
	}))
}

// withWriteSession runs fn over one session to t, closed after.
func (s *Server) withWriteSession(t map[string]any, fn func(r *reads.R) (reads.M, error)) (reads.M, error) {
	sess, err := snmpx.Open(snmpx.TargetFrom(t))
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	return fn(reads.New(sess, s.MIB))
}
