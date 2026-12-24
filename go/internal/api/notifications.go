package api

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// The notifications the icon by the clock shows (internal/notify): the icon
// asks for the ones after the last it saw.
func (s *Server) notificationRoutes() {
	s.mux.HandleFunc("GET /api/notifications", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		after, err := strconv.ParseInt(q.Get("after"), 10, 64)
		if err != nil {
			after = -1 // where the feed is, with nothing from before
		}
		writeJSON(w, 200, s.Notify.After(q.Get("boot"), after, s.switchName))
	})
}

// switchName is the name a switch gives itself (sysName), from its latest
// snapshot; "" when there is none yet.
func (s *Server) switchName(host string) string {
	name := ""
	s.Collector.SnapshotJSON(host, func(snap *collector.Snapshot) {
		if snap == nil || snap.Data == nil {
			return
		}
		sc, _ := snap.Data["scalars"].(map[string]map[string]any)
		if c := sc["sysName"]; c != nil {
			if v := c["display"]; reads.Truthy(v) {
				name = reads.String(v)
			} else if v := c["value"]; reads.Truthy(v) {
				name = reads.String(v)
			}
		}
	})
	return name
}

// expectReboot tells the notifications that a restart asked for here is
// coming, so the switch not answering while it restarts is not news. One
// that failed and cancelled the one before leaves none to expect.
func (s *Server) expectReboot(fn func(b map[string]any, r *reads.R) (reads.M, error)) func(b map[string]any, r *reads.R) (reads.M, error) {
	return func(b map[string]any, r *reads.R) (reads.M, error) {
		out, err := fn(b, r)
		var gone *reads.RebootGone
		if t, ok := targetOf(b); ok && errors.As(err, &gone) {
			s.Notify.Unexpect(t["host"].(string))
		} else if ok && err == nil {
			secs := reads.Number(out["inSeconds"])
			if secs != secs || secs < 0 { // NaN
				secs = 0
			}
			s.Notify.Expect(t["host"].(string), time.Duration(secs*float64(time.Second)))
		}
		return out, err
	}
}

// unexpectReboot: the restart was called off.
func (s *Server) unexpectReboot(fn func(b map[string]any, r *reads.R) (reads.M, error)) func(b map[string]any, r *reads.R) (reads.M, error) {
	return func(b map[string]any, r *reads.R) (reads.M, error) {
		out, err := fn(b, r)
		if t, ok := targetOf(b); ok && err == nil {
			s.Notify.Unexpect(t["host"].(string))
		}
		return out, err
	}
}
