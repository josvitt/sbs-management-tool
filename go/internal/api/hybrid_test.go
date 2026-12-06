package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
)

// A server with a Node program named, but not started: the routes between
// the two servers, and what is handed on.
func hybridServer(t *testing.T) *Server {
	t.Helper()
	t.Setenv("SBS_NODE", "node")
	s := New(t.TempDir())
	if !s.Hybrid() {
		t.Fatal("SBS_NODE set, but the server is not hybrid")
	}
	return s
}

func call(s *Server, method, path, token string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.Host = "127.0.0.1:3000"
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set(internalHeader, token)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestInternalRoutesNeedTheToken(t *testing.T) {
	s := hybridServer(t)
	for _, tok := range []string{"", "wrong", s.hybrid.token + "x"} {
		if w := call(s, "POST", "/internal/collector/hold", tok, map[string]any{"host": "192.0.2.1"}); w.Code != 404 {
			t.Fatalf("token %q: status %d, want 404", tok, w.Code)
		}
	}
	if w := call(s, "POST", "/internal/collector/hold", s.hybrid.token, map[string]any{"host": "192.0.2.1"}); w.Code != 200 {
		t.Fatalf("with the token: status %d", w.Code)
	}
}

func TestWriteStartedAndEnded(t *testing.T) {
	s := hybridServer(t)
	w := call(s, "POST", "/internal/collector/write-started", s.hybrid.token, map[string]any{"host": "192.0.2.1"})
	var out struct{ ID string }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.ID == "" {
		t.Fatalf("write-started: %d %s", w.Code, w.Body.String())
	}
	if len(s.hybrid.writes) != 1 {
		t.Fatalf("writes held: %d, want 1", len(s.hybrid.writes))
	}
	for i := 0; i < 2; i++ { // a second end is no error
		if w := call(s, "POST", "/internal/collector/write-ended", s.hybrid.token, map[string]any{"id": out.ID}); w.Code != 200 {
			t.Fatalf("write-ended: %d", w.Code)
		}
	}
	if len(s.hybrid.writes) != 0 {
		t.Fatalf("writes held after the end: %d", len(s.hybrid.writes))
	}
}

func TestHandedOnToNode(t *testing.T) {
	s := hybridServer(t)
	var got []string
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+" host="+r.Host+" internal="+r.Header.Get(internalHeader))
		w.Header().Set("X-Frame-Options", "DENY")
		w.WriteHeader(200)
	}))
	defer node.Close()
	u, _ := url.Parse(node.URL)
	rw := s.hybrid.proxy.Rewrite
	s.hybrid.proxy.Rewrite = func(p *httputil.ProxyRequest) { rw(p); p.SetURL(u); p.Out.Host = p.In.Host }

	// The page, a route Go does not have, and a write Go leaves to Node.
	call(s, "GET", "/", "", nil)
	call(s, "POST", "/api/vlans/create", "", map[string]any{})
	call(s, "POST", "/api/snmp-config/community-add-apply", "x", map[string]any{"target": map[string]any{"host": "192.0.2.1"}, "cfg": map[string]any{"view": 1.0}})
	// What Go answers itself.
	if w := call(s, "GET", "/api/mib/stats", "", nil); w.Code != 200 {
		t.Fatalf("mib stats: %d", w.Code)
	}
	want := []string{
		"GET / host=127.0.0.1:3000 internal=",
		"POST /api/vlans/create host=127.0.0.1:3000 internal=",
		"POST /api/snmp-config/community-add-apply host=127.0.0.1:3000 internal=",
	}
	if len(got) != len(want) {
		t.Fatalf("handed on %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("handed on %q, want %q", got[i], want[i])
		}
	}
	// One X-Frame-Options, Node's.
	w := call(s, "GET", "/", "", nil)
	if n := len(w.Header().Values("X-Frame-Options")); n != 1 {
		t.Fatalf("X-Frame-Options %d times", n)
	}
}

func TestAloneWhenTheLauncherSaysSo(t *testing.T) {
	t.Setenv("SBS_NODE", "node")
	t.Setenv("SBS_HYBRID", "0")
	s := New(t.TempDir())
	if s.Hybrid() {
		t.Fatal("SBS_HYBRID=0, but Node would start behind")
	}
	if w := call(s, "POST", "/internal/collector/reload", "", map[string]any{}); w.Code != 404 {
		t.Fatalf("%d", w.Code)
	}
	if w := get(s, "/api/nothing", nil); w.Code != 404 || !strings.Contains(w.Body.String(), "Cannot GET") {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
}
