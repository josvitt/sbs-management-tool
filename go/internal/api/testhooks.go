package api

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
)

// testHeader carries SBS_TEST_TOKEN on a test hook's request.
const testHeader = "X-SBS-Internal"

// testRoutes are the browser tests' reset hooks (test/e2e/support/serve-go.js),
// only with SBS_TEST_TOKEN set and only for a request that carries it:
// settle waits out a write still under way (a save the last test left
// running), flag-settings has the settings tables read afresh on the next
// pass.
func (s *Server) testRoutes(token string) {
	s.mux.HandleFunc("POST /internal/test/{step}", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(testHeader)), []byte(token)) != 1 {
			fail(w, 404, "Not found.")
			return
		}
		var b map[string]any
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&b)
		h, _ := b["host"].(string)
		switch r.PathValue("step") {
		case "settle":
			s.Collector.WaitForWrites(h)
		case "flag-settings":
			s.Collector.FlagSettingsChange(h)
		default:
			fail(w, 404, "Not found.")
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
