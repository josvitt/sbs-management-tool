package api

import (
	"log"
	"net/http"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The module reads the collector keeps: SNMP configuration
// (routes/snmp-config.js, its reads and its *-apply writes), the flash listing
// and the capture points.
func (s *Server) moduleRoutes() {
	s.mux.HandleFunc("POST /api/snmp-config/{action}", func(w http.ResponseWriter, r *http.Request) {
		action := r.PathValue("action")
		s.post(func(w http.ResponseWriter, b map[string]any) { s.snmpConfig(w, r, b, action) })(w, r)
	})
	s.readRoute("/api/flash/list", func(r *reads.R, b map[string]any) (any, error) { return r.ListFlash() })
	s.readRoute("/api/opc/list", func(r *reads.R, b map[string]any) (any, error) { return r.ListCaptures() })
}

func (s *Server) snmpConfig(w http.ResponseWriter, r *http.Request, b map[string]any, action string) {
	apply := strings.HasSuffix(action, "-apply")
	if apply && reads.SnmpConfigUnsupported(action, b) {
		fail(w, 400, "This SNMP settings change is not one the app can make: a value is not of a form it takes.")
		return
	}
	if apply {
		// write-hold.js: every *-apply action holds the collection.
		end := s.hold(b)
		defer end()
	}
	t, ok := targetOf(b)
	if !ok {
		fail(w, 400, "target.host is required.")
		return
	}
	sess, err := snmpx.Open(snmpx.TargetFrom(t))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	defer sess.Close()
	meta := reads.SnmpMeta{Version: t["version"], Community: t["community"]}
	if v3, ok := t["v3"].(map[string]any); ok {
		meta.User = v3["username"]
	}
	if apply {
		// What this app signs in with, so a change cannot shut it out.
		self := reads.SnmpSelf{Address: appAddress(b)}
		if v, _ := t["version"].(string); v != "3" {
			self.Community, _ = t["community"].(string)
		}
		out, known, err := reads.New(sess, s.MIB).SnmpConfigApplyAs(action, b, self, meta)
		if !known {
			fail(w, 404, "Unknown action: "+action)
			return
		}
		if err != nil {
			log.Printf("[snmp-config] %s failed: %s", action, err.Error())
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		res := map[string]any{"ok": true}
		for k, v := range out {
			res[k] = v
		}
		writeJSON(w, 200, res)
		return
	}
	out, known := reads.New(sess, s.MIB).SnmpConfigAction(action, meta, b["all"])
	if !known {
		fail(w, 404, "Unknown action: "+action)
		return
	}
	res := map[string]any{"ok": true}
	for k, v := range out {
		res[k] = v
	}
	writeJSON(w, 200, res)
}
