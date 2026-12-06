package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFirmwareStage(t *testing.T) {
	s := New(t.TempDir())
	stage := func(body []byte, ct string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/firmware/stage?name=a%20b/c.bin", bytes.NewReader(body))
		r.Host = "127.0.0.1:3000"
		r.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := stage(make([]byte, 1000), "application/octet-stream"); w.Code != 400 || !strings.Contains(w.Body.String(), "too small") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := stage(make([]byte, 2<<20), "text/plain"); w.Code != 400 {
		t.Fatalf("not octet-stream: %d", w.Code)
	}
	w := stage(make([]byte, 2<<20), "application/octet-stream")
	var out struct {
		OK    bool
		ID    string
		Name  string
		Bytes int
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || !out.OK || out.Name != "a_b_c.bin" || out.Bytes != 2<<20 || len(out.ID) != 24 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := call(s, "POST", "/api/firmware/install", "", map[string]any{"target": map[string]any{"host": "192.0.2.1"}, "id": "nope"}); w.Code != 404 || !strings.Contains(w.Body.String(), "expired") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := call(s, "POST", "/api/copy/capture-to-flash", "", map[string]any{"target": map[string]any{"host": "192.0.2.1"}, "name": "c1"}); w.Code != 400 || !strings.Contains(w.Body.String(), "Not confirmed") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := call(s, "POST", "/api/opc/fetch-flash", "", map[string]any{"target": map[string]any{"host": "192.0.2.1"}}); w.Code != 400 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
