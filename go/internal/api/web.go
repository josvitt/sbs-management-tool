// Package api is the app's HTTP server: the request guard and security
// headers every answer gets, saved credentials filled into a request's
// target, and every route.
package api

import (
	"bytes"
	"encoding/json"
	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"github.com/josvitt/sbs-management-tool/go/internal/store"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/confighist"
	"github.com/josvitt/sbs-management-tool/go/internal/health"
	"github.com/josvitt/sbs-management-tool/go/internal/lastread"
	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/notify"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/streams"
	"github.com/josvitt/sbs-management-tool/go/internal/terminal"
	"github.com/josvitt/sbs-management-tool/go/internal/tftp"
	"github.com/josvitt/sbs-management-tool/go/internal/updater"
	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

// Server holds what the routes share.
type Server struct {
	AppDir string
	MIB    *mib.DB
	Vault  *vault.Vault
	mux    *routeMux

	History    *store.History
	PortHist   *store.PortHistory // each port's traffic over time
	Events     *store.Events
	Notify     *notify.Feed // the icon's notifications (internal/notify)
	Collector  *collector.Collector
	TFTP       *tftp.Server        // the app's TFTP server (tftp.js)
	ConfigHist *confighist.History // config-history.js
	idents     identities          // which switch is at which address (config_routes.go)
	LastRead   *lastread.Store     // each switch's last full read, kept for a restart
	deltas     *deltaCache         // the reads each page was sent (snapdelta.go)
	Syslog     *streams.Syslog     // syslog.js
	Traps      *streams.Traps      // traps.js
	logWatch   *logWatch           // the switch's own log, while a page shows it (logwatch.go)
	Terminals  *terminal.Hub       // routes/terminal.js, the WebSocket
	Updater    *updater.Updater    // updater.js

	restart chan int // the updater's exit code 75

	key string // the dashboard key, once RequireKey is called (internal/dashkey)
}

// RequireKey makes every API, terminal and stream call carry key: the
// dashboard's cookie and its page's pass, or the X-SBS-Key header. The page and its files stay
// open, so a browser without the key can say how to open the dashboard.
func (s *Server) RequireKey(key string) { s.key = key }

// keyCookieAge is how long the browser keeps the key: 400 days, the most
// Chromium keeps any cookie. Each open of the page starts it again.
const keyCookieAge = 400 * 24 * 60 * 60

func (s *Server) setKeyCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: dashkey.CookieName(s.key), Value: dashkey.CookieValue(s.key), Path: "/",
		MaxAge: keyCookieAge, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// giveHalves answers a browser that showed the whole key with its two
// halves: the cookie, and after the # of the address it goes on to, the
// page's pass (public/src/01-core.js keeps it).
func (s *Server) giveHalves(w http.ResponseWriter, r *http.Request, to string) {
	s.setKeyCookie(w)
	if dashkey.HasOldCookie(r, s.key) {
		http.SetCookie(w, &http.Cookie{Name: dashkey.OldCookieName(s.key), Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, to+"#"+dashkey.PageQuery+"="+dashkey.PagePass(s.key), http.StatusSeeOther)
}

// keyGate answers a request the key decides, and says whether it did: an
// address with ?key= sets the cookie and goes on to the same address
// without it, the page's pass after its #; an API, terminal or stream call without the key is refused.
func (s *Server) keyGate(w http.ResponseWriter, r *http.Request) bool {
	if s.key == "" {
		return false
	}
	q := r.URL.Query()
	if got, ok := q[dashkey.Query]; ok && (r.Method == http.MethodGet || r.Method == http.MethodHead) && !strings.HasPrefix(r.URL.Path, "/api/") {
		q.Del(dashkey.Query)
		to := r.URL.Path
		if e := q.Encode(); e != "" {
			to += "?" + e
		}
		if len(got) == 1 && dashkey.Equal(got[0], s.key) {
			s.giveHalves(w, r, to)
			return true
		}
		log.Printf("[guard] Wrong dashboard key in the address of %s", r.URL.Path)
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, to, http.StatusSeeOther)
		return true
	}
	ok := dashkey.FromRequest(r, s.key) || dashkey.NotifyRequest(r, s.key)
	if !ok && (strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/internal/") || terminal.IsUpgrade(r)) {
		w.Header().Set("Cache-Control", "no-store")
		fail(w, http.StatusUnauthorized, "This needs the dashboard key. Open the dashboard from the app's icon by the clock, "+
			"or run the program with -link to print the address to open.")
		return true
	}
	if r.URL.Path == "/" && r.Method == http.MethodGet {
		if dashkey.HasOldCookie(r, s.key) {
			s.giveHalves(w, r, r.URL.RequestURI())
			return true
		}
		if dashkey.HasCookie(r, s.key) {
			// The page opened: keep the cookie another 400 days.
			s.setKeyCookie(w)
		}
	}
	return false
}

// New makes the server for an install folder.
func New(appDir string) *Server {
	s := &Server{AppDir: appDir, MIB: mib.LoadFrom(appfiles.FS(appDir), "public/mib/oid-db.json"), Vault: vault.New(appDir), TFTP: tftp.New()}
	s.ConfigHist = confighist.New(appDir, s.Vault)
	s.LastRead = lastread.New(appDir, s.Vault)
	health.SetAppDir(appDir)
	s.History = store.NewHistory(appDir)
	s.PortHist = store.NewPortHistory(appDir)
	s.Events = store.NewEvents(appDir)
	s.Notify = notify.New()
	s.Events.OnRecord = s.Notify.Offer
	s.deltas = newDeltaCache()
	s.Collector = s.newCollector()
	s.newStreams()
	// Every SET the switch takes is read back onto the snapshot (§3f).
	c := s.Collector
	snmpx.OnSwitchWrite(func(host string, oids []string) {
		c.NoteChange(host, oids)
		c.AfterWrite(host, oids)
	})
	s.mux = &routeMux{ServeMux: http.NewServeMux()}
	s.routes()
	if t := os.Getenv("SBS_TEST_TOKEN"); t != "" {
		s.testRoutes(t)
	}
	// The page and its files; anything else is a 404.
	files := newStatic(appfiles.FS(appDir))
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if files.serve(w, r) {
			return
		}
		notFound(w, r)
	})
	return s
}

func hostOnly(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if h == "" {
		return ""
	}
	if strings.HasPrefix(h, "[") {
		if i := strings.Index(h, "]"); i > 0 {
			return h[1:i]
		}
		return h[1:]
	}
	if c := strings.LastIndex(h, ":"); c > -1 && strings.Index(h, ":") == c {
		return h[:c]
	}
	return h
}

// localSuffixes are the domains this computer's name may carry and still be
// accepted without SBS_ALLOWED_HOSTS. Each is reserved for local use and
// cannot be registered on the public internet, so a page cannot rebind a
// name under it to this server. Any other domain, such as the company's own,
// goes in SBS_ALLOWED_HOSTS: accepting "<name>.<anything>" would let
// "<name>.attacker.example" through.
var localSuffixes = []string{"local", "lan", "home", "home.arpa", "internal", "localdomain"}

// isOwnName reports whether host is this computer's name me, alone or under
// one of localSuffixes.
func isOwnName(host, me string) bool {
	if me == "" {
		return false
	}
	if host == me {
		return true
	}
	rest, ok := strings.CutPrefix(host, me+".")
	if !ok {
		return false
	}
	for _, s := range localSuffixes {
		if rest == s {
			return true
		}
	}
	return false
}

func isAllowedHost(hostHeader string) bool {
	host := hostOnly(hostHeader)
	if host == "" {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if me, err := os.Hostname(); err == nil && isOwnName(host, strings.ToLower(me)) {
		return true
	}
	for _, x := range strings.Split(os.Getenv("SBS_ALLOWED_HOSTS"), ",") {
		if x = strings.ToLower(strings.TrimSpace(x)); x != "" && x == host {
			return true
		}
	}
	return false
}

// refusal is why a request is refused, or "".
func refusal(r *http.Request) string {
	if !isAllowedHost(r.Host) {
		return `Host "` + hostOnly(r.Host) + `" is not a name for this server. ` +
			`Open the dashboard by IP address or this computer's name, or add the name to SBS_ALLOWED_HOSTS.`
	}
	if origin, ok := r.Header["Origin"]; ok {
		u, err := url.Parse(origin[0])
		if err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
			return "Cross-site request refused (Origin " + origin[0] + ")."
		}
	}
	return ""
}

func csp(host string) string {
	ws := ""
	if host != "" {
		ws = " ws://" + host + " wss://" + host
	}
	return strings.Join([]string{"default-src 'self'", "script-src 'self'", "style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:", "font-src 'self' data:", "connect-src 'self'" + ws, "object-src 'none'",
		"base-uri 'none'", "form-action 'self'", "frame-ancestors 'none'"}, "; ")
}

// ServeHTTP runs the guard, sets the headers, and hands on to the routes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if why := refusal(r); why != "" {
		log.Printf("[guard] Request refused %s %s: %s", r.Method, r.URL.Path, why)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, why)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", csp(r.Host))
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	if s.keyGate(w, r) {
		return
	}
	if terminal.IsUpgrade(r) {
		s.Terminals.ServeHTTP(w, r)
		return
	}
	// API answers of 8 KB or more are gzipped for a browser that takes it.
	if strings.HasPrefix(r.URL.Path, "/api/") && takesGzipRe.MatchString(r.Header.Get("Accept-Encoding")) {
		g := &gzipJSON{ResponseWriter: w}
		s.mux.ServeHTTP(g, r)
		g.finish()
		return
	}
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// body reads a JSON request body as express.json() does: only for a JSON
// content type, at most 100 kB; anything else is an empty body.
func body(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	out := map[string]any{}
	if !strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "json") {
		return out, true
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 100*1024+1))
	if err != nil {
		fail(w, 400, err.Error())
		return nil, false
	}
	if len(raw) > 100*1024 {
		fail(w, 413, "request entity too large")
		return nil, false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return out, true
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		fail(w, 400, err.Error())
		return nil, false
	}
	if m, ok := v.(map[string]any); ok {
		m[rawBodyKey] = raw
		return m, true
	}
	return out, true
}

// rawBodyKey holds the request's JSON as sent, for the one route that needs
// an object's keys in the order the page wrote them (a civic address,
// keyOrder). JSON cannot put bytes under it.
const rawBodyKey = "\x00raw"

// keyOrder is Object.keys of the object at b[path...] as the request wrote
// it: Go's maps forget the order, JavaScript's objects keep it.
func keyOrder(b map[string]any, path ...string) []string {
	raw, _ := b[rawBodyKey].([]byte)
	dec := json.NewDecoder(bytes.NewReader(raw))
	return objectKeys(dec, path)
}

// objectKeys walks dec to the object at path and lists its keys in order
// (a key given twice is listed where it first came, as in JavaScript).
func objectKeys(dec *json.Decoder, path []string) []string {
	t, err := dec.Token()
	if err != nil || t != json.Delim('{') {
		return nil
	}
	keys := []string{}
	seen := map[string]bool{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return keys
		}
		k, _ := kt.(string)
		if len(path) > 0 && k == path[0] {
			if got := objectKeys(dec, path[1:]); got != nil {
				return got
			}
			continue
		}
		if len(path) == 0 && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return keys
		}
	}
	if len(path) > 0 {
		return nil
	}
	return keys
}

// routeMux is the server's mux, keeping each pattern it was given, so the
// routes can be listed (Routes; sbs-server -routes, for the API contract).
type routeMux struct {
	*http.ServeMux
	patterns []string
}

func (m *routeMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.HandleFunc(pattern, h)
}

// Routes is every "METHOD /path" the server answers, sorted.
func (s *Server) Routes() []string {
	out := append([]string{}, s.mux.patterns...)
	sort.Strings(out)
	return out
}
