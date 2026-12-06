package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/josvitt/sbs-management-tool/go/internal/applog"
)

func get(s *Server, path string, h map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.Host = "127.0.0.1:3000"
	for k, v := range h {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func staticServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	pub := filepath.Join(dir, "public")
	_ = os.MkdirAll(filepath.Join(pub, "vendor"), 0o755)
	_ = os.WriteFile(filepath.Join(pub, "index.html"), []byte("<!doctype html><title>SBS</title>"), 0o644)
	_ = os.WriteFile(filepath.Join(pub, "app.js"), bytes.Repeat([]byte("console.log('sbs');\n"), 500), 0o644)
	_ = os.WriteFile(filepath.Join(pub, "vendor", "index.html"), []byte("vendor"), 0o644)
	_ = os.WriteFile(filepath.Join(pub, "logo.png"), []byte("\x89PNG"), 0o644)
	_ = os.WriteFile(filepath.Join(pub, ".secret"), []byte("no"), 0o644)
	return New(dir)
}

func TestThePageAndItsFiles(t *testing.T) {
	s := staticServer(t)
	w := get(s, "/", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "<title>SBS</title>") || w.Header().Get("Content-Type") != "text/html; charset=UTF-8" ||
		!strings.HasPrefix(w.Header().Get("ETag"), `W/"`) || w.Header().Get("Cache-Control") != "public, max-age=0" || w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("%d %v %q", w.Code, w.Header(), w.Body)
	}
	if w2 := get(s, "/", map[string]string{"If-None-Match": w.Header().Get("ETag")}); w2.Code != 304 {
		t.Fatalf("no 304: %d", w2.Code)
	}
	if w := get(s, "/logo.png", map[string]string{"Accept-Encoding": "gzip"}); w.Code != 200 || w.Header().Get("Content-Encoding") != "" || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if w := get(s, "/vendor", nil); w.Code != 301 || w.Header().Get("Location") != "/vendor/" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	for _, p := range []string{"/.secret", "/nothing.js", "/vendor/.hidden"} {
		if w := get(s, p, nil); w.Code != 404 || !strings.Contains(w.Body.String(), "Cannot GET") {
			t.Fatalf("%s: %d %q", p, w.Code, w.Body)
		}
	}

	// gzip at once, then Brotli once it is built; each with its own validator.
	raw, _ := os.ReadFile(filepath.Join(s.AppDir, "public", "app.js"))
	w = get(s, "/app.js", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
	if w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("Content-Type") != "application/javascript; charset=UTF-8" {
		t.Fatalf("%v", w.Header())
	}
	zr, _ := gzip.NewReader(w.Body)
	if got, _ := io.ReadAll(zr); !bytes.Equal(got, raw) {
		t.Fatal("the gzip body is not the file")
	}
	gzTag := w.Header().Get("ETag")
	if w := get(s, "/app.js", map[string]string{"Accept-Encoding": "gzip", "If-None-Match": gzTag}); w.Code != 304 {
		t.Fatalf("%d", w.Code)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		w = get(s, "/app.js", map[string]string{"Accept-Encoding": "br"})
		if w.Header().Get("Content-Encoding") == "br" || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got, _ := io.ReadAll(brotli.NewReader(w.Body)); !bytes.Equal(got, raw) || w.Header().Get("ETag") != strings.TrimSuffix(gzTag, `"`)+`-br"` {
		t.Fatalf("brotli: %v", w.Header())
	}
	// Neither encoding taken: the plain file.
	if w := get(s, "/app.js", map[string]string{"Accept-Encoding": "identity"}); !bytes.Equal(w.Body.Bytes(), raw) || w.Header().Get("Content-Encoding") != "" {
		t.Fatal("identity")
	}
}

func TestBigAPIAnswersAreGzipped(t *testing.T) {
	s := staticServer(t)
	big := strings.Repeat("x", 9000)
	s.mux.HandleFunc("GET /api/test-big", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]any{"v": big}) })
	s.mux.HandleFunc("GET /api/test-small", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 201, map[string]any{"v": "x"}) })
	w := get(s, "/api/test-big", map[string]string{"Accept-Encoding": "gzip"})
	zr, err := gzip.NewReader(w.Body)
	if err != nil || w.Code != 200 || w.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("%d %v %v", w.Code, w.Header(), err)
	}
	if got, _ := io.ReadAll(zr); !strings.Contains(string(got), big) {
		t.Fatal("body")
	}
	if w := get(s, "/api/test-small", map[string]string{"Accept-Encoding": "gzip"}); w.Code != 201 || w.Header().Get("Content-Encoding") != "" || !strings.Contains(w.Body.String(), `"v":"x"`) {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if w := get(s, "/api/test-big", nil); w.Header().Get("Content-Encoding") != "" {
		t.Fatal("gzipped for a client that does not take it")
	}
}

func TestTheClientLog(t *testing.T) {
	s := staticServer(t)
	applog.Setup(s.AppDir)
	w := call(s, "POST", "/api/log", "", map[string]any{"level": "warn", "message": "it broke", "meta": map[string]any{"line": 3, "password": "hunter2"}})
	if w.Code != 204 {
		t.Fatalf("%d", w.Code)
	}
	call(s, "POST", "/api/log", "", map[string]any{"level": "debug"})
	b, _ := os.ReadFile(filepath.Join(s.AppDir, "logs", "app.log"))
	text := string(b)
	if !strings.Contains(text, `[WARN] [client] it broke {"line":3,"password":"[REDACTED]"}`) || !strings.Contains(text, "[ERROR] [client] (no message)") || strings.Contains(text, "hunter2") {
		t.Fatalf("%s", text)
	}
}
