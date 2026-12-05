package api

import (
	"net/http"

	"github.com/josvitt/sbs-management-tool/go/internal/checks"
	"github.com/josvitt/sbs-management-tool/go/internal/health"
)

// POST /api/health (routes/health.js): the whole Health collection, or the
// tables named in `only`; the findings placed as the checks are set.
func (s *Server) healthRoute(w http.ResponseWriter, b map[string]any) {
	t, ok := targetOf(b)
	if !ok {
		fail(w, 400, "target.host is required.")
		return
	}
	mode, _ := b["mode"].(string)
	data, err := health.Collect(s.MIB, t, mode, health.Opts{Only: health.StringList(b["only"])})
	if err != nil {
		code := 502
		if health.ClientError(err.Error()) {
			code = 400
		}
		fail(w, code, err.Error())
		return
	}
	if data["partial"] != true {
		if alerts, ok := data["alerts"].([]health.Alert); ok {
			data["alerts"] = checks.PlaceFindings(alerts, nil, checks.MakePlan(s.AppDir))
		}
	}
	writeJSON(w, 200, data)
}
