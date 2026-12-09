package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
)

const testKey = "0123456789abcdef0123456789abcdef"

func keyServer(t *testing.T) *Server {
	s := New(t.TempDir())
	s.RequireKey(testKey)
	return s
}

func serve(s *Server, r *http.Request) *httptest.ResponseRecorder {
	r.Host = "localhost:3000"
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

// Another program on this PC, or another person signed in to it, gets
// nothing from the API, the terminal or the streams without the key.
func TestKeyRequiredForTheAPI(t *testing.T) {
	s := keyServer(t)
	for _, r := range []*http.Request{
		httptest.NewRequest("GET", "/api/state", nil),
		httptest.NewRequest("POST", "/api/history", strings.NewReader("{}")),
		httptest.NewRequest("GET", "/api/syslog/stream", nil),
		httptest.NewRequest("POST", "/internal/test/reset", nil),
		httptest.NewRequest("GET", "/api/state?key=wrong", nil),
	} {
		if w := serve(s, r); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without the key: %d, want 401", r.Method, r.URL, w.Code)
		}
	}
	ws := httptest.NewRequest("GET", "/terminal", nil)
	ws.Header.Set("Connection", "Upgrade")
	ws.Header.Set("Upgrade", "websocket")
	if w := serve(s, ws); w.Code != http.StatusUnauthorized {
		t.Errorf("a terminal upgrade without the key: %d, want 401", w.Code)
	}
	bad := httptest.NewRequest("GET", "/api/state", nil)
	bad.Header.Set(dashkey.Header, testKey[:len(testKey)-1]+"0")
	if w := serve(s, bad); w.Code != http.StatusUnauthorized {
		t.Errorf("a wrong key in the header: %d, want 401", w.Code)
	}
}

func TestKeyInHeaderOrCookie(t *testing.T) {
	s := keyServer(t)
	h := httptest.NewRequest("GET", "/api/state", nil)
	h.Header.Set(dashkey.Header, testKey)
	if w := serve(s, h); w.Code != http.StatusOK {
		t.Errorf("with the header: %d, want 200", w.Code)
	}
	c := httptest.NewRequest("GET", "/api/state", nil)
	c.AddCookie(&http.Cookie{Name: dashkey.CookieName(testKey), Value: testKey})
	if w := serve(s, c); w.Code != http.StatusOK {
		t.Errorf("with the cookie: %d, want 200", w.Code)
	}
	other := httptest.NewRequest("GET", "/api/state", nil)
	other.AddCookie(&http.Cookie{Name: dashkey.CookieName("another install's key!!"), Value: testKey})
	if w := serve(s, other); w.Code != http.StatusUnauthorized {
		t.Errorf("the key under another install's cookie name: %d, want 401", w.Code)
	}
}

// The tray opens /?key=...: the server keeps the key in a cookie the page
// cannot read and sends the browser on to the address without it.
func TestKeyInAddressBecomesCookie(t *testing.T) {
	s := keyServer(t)
	w := serve(s, httptest.NewRequest("GET", "/?key="+testKey+"&tab=ports", nil))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/?tab=ports" {
		t.Fatalf("got %d to %q, want 303 to /?tab=ports", w.Code, w.Header().Get("Location"))
	}
	var got *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == dashkey.CookieName(testKey) {
			got = c
		}
	}
	if got == nil || got.Value != testKey || !got.HttpOnly || got.SameSite != http.SameSiteStrictMode || got.Path != "/" || got.MaxAge <= 0 {
		t.Fatalf("cookie %+v", got)
	}
	// A wrong key goes on to the page with no cookie: the page says how to open it.
	w = serve(s, httptest.NewRequest("GET", "/?key=wrong", nil))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" || len(w.Result().Cookies()) != 0 {
		t.Fatalf("a wrong key: %d to %q, cookies %v", w.Code, w.Header().Get("Location"), w.Result().Cookies())
	}
}

// The page and its files load without the key, so it can say how to get in.
func TestPageOpenWithoutKey(t *testing.T) {
	s := keyServer(t)
	if w := serve(s, httptest.NewRequest("GET", "/", nil)); w.Code == http.StatusUnauthorized {
		t.Fatalf("the page without the key: %d", w.Code)
	}
}

// With no key required (the api unit tests), nothing changes.
func TestNoKeyNoGate(t *testing.T) {
	s := New(t.TempDir())
	if w := serve(s, httptest.NewRequest("GET", "/api/state", nil)); w.Code != http.StatusOK {
		t.Fatalf("got %d", w.Code)
	}
}
