package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// The history routes read what the history stores; a restore of a version
// that is not there is a 404 before anything is sent.
func TestConfigHistoryRoutes(t *testing.T) {
	t.Setenv("SBS_PASSPHRASE", "test")
	t.Setenv("SBS_CONFIG_HISTORY_DIR", "")
	s := New(t.TempDir())
	v, err := s.ConfigHist.Record("192.0.2.1", "hostname a\n")
	if err != nil || v == nil {
		t.Fatal(v, err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "127.0.0.1:3000"
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	w := get("/api/config/history?host=192.0.2.1")
	var l struct {
		Host     string
		Versions []map[string]any
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &l) != nil || len(l.Versions) != 1 || l.Versions[0]["id"] != v.ID || l.Versions[0]["text"] != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := get("/api/config/history/version?host=192.0.2.1&id=" + v.ID); w.Code != 200 || !strings.Contains(w.Body.String(), `"text":"hostname a\n"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := get("/api/config/history"); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := get("/api/config/history/version?host=192.0.2.1&id=nope"); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := call(s, "POST", "/api/config/restore", "", map[string]any{"target": map[string]any{"host": "192.0.2.1"}, "id": "nope"}); w.Code != 404 || !strings.Contains(w.Body.String(), "not there any more") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
