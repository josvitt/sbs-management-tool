package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// call makes one JSON request to the server; token, when set, is the test
// hooks' token.
func call(s *Server, method, path, token string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.Host = "127.0.0.1:3000"
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set(testHeader, token)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

// The test hooks are there only with SBS_TEST_TOKEN set, and answer only a
// request that carries it; nothing else under /internal/ is.
func TestTestHooksNeedTheToken(t *testing.T) {
	s := New(t.TempDir())
	if w := call(s, "POST", "/internal/test/settle", "", map[string]any{}); w.Code != 404 {
		t.Fatalf("no token set: %d", w.Code)
	}
	t.Setenv("SBS_TEST_TOKEN", "secret")
	s = New(t.TempDir())
	if w := call(s, "POST", "/internal/test/settle", "wrong", map[string]any{}); w.Code != 404 {
		t.Fatalf("wrong token: %d", w.Code)
	}
	if w := call(s, "POST", "/internal/test/settle", "secret", map[string]any{"host": "192.0.2.1"}); w.Code != 200 {
		t.Fatalf("settle: %d %s", w.Code, w.Body)
	}
	for _, p := range []string{"/internal/collector/reload", "/internal/tftp/start"} {
		if w := call(s, "POST", p, "secret", map[string]any{}); w.Code != 404 {
			t.Fatalf("%s: %d", p, w.Code)
		}
	}
	if w := get(s, "/api/nothing", nil); w.Code != 404 || !strings.Contains(w.Body.String(), "Cannot GET") {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
}
