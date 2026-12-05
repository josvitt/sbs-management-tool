package api

import (
	"net/http"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The module reads the collector keeps: SNMP configuration
// (routes/snmp-config.js, its read actions), the flash listing
// (routes/flash.js) and the capture points (routes/opc.js).
func (s *Server) moduleRoutes() {
	s.mux.HandleFunc("POST /api/snmp-config/{action}", func(w http.ResponseWriter, r *http.Request) {
		action := r.PathValue("action")
		if s.hybrid != nil && strings.HasSuffix(action, "-apply") {
			s.passOn(w, r) // the writes stay in the Node server until phase 3
			return
		}
		s.post(func(w http.ResponseWriter, b map[string]any) { s.snmpConfig(w, b, action) })(w, r)
	})
	s.readRoute("/api/flash/list", func(r *reads.R, b map[string]any) (any, error) { return r.ListFlash() })
	s.readRoute("/api/opc/list", func(r *reads.R, b map[string]any) (any, error) { return r.ListCaptures() })
}

func (s *Server) snmpConfig(w http.ResponseWriter, b map[string]any, action string) {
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
	if strings.HasSuffix(action, "-apply") {
		// The writes come with phase 3; the Node server answers them for now.
		fail(w, 501, "This change is not in the Go server yet.")
		return
	}
	meta := reads.SnmpMeta{Version: t["version"], Community: t["community"]}
	if v3, ok := t["v3"].(map[string]any); ok {
		meta.User = v3["username"]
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
