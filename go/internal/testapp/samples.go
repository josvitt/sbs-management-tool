package testapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/josvitt/sbs-management-tool/go/internal/contract"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The recording proxy: with Options.Samples naming a file, the server
// listens on another port and every JSON answer under /api/ that passes
// through the app's port is kept in that file, one line each, for the API
// contract (go/cmd/api-contract).

type bodyKey struct{}

type routeMatcher struct {
	method string
	re     *regexp.Regexp
	route  string
	fixed  bool
}

// routesOf is the contract's routes as patterns, a fixed path before a
// pattern (/api/x/status before /api/x/{id}).
func routesOf(spec contract.Spec) []routeMatcher {
	var out []routeMatcher
	for _, op := range spec.Ops() {
		re := regexp.MustCompile("^" + regexp.MustCompile(`\\\{[^}]+\\\}`).ReplaceAllString(regexp.QuoteMeta(op.Path), "[^/]+") + "$")
		out = append(out, routeMatcher{op.Method, re, contract.RoutePath(op.Path), !strings.Contains(op.Path, "{")})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].fixed && !out[j].fixed })
	return out
}

func startProxy(port, upstream int, file string, spec contract.Spec) (*http.Server, error) {
	routes := routesOf(spec)
	target, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(upstream))
	var mu sync.Mutex
	rp := httputil.NewSingleHostReverseProxy(target)
	rp.ErrorLog = log.New(io.Discard, "", 0)
	direct := rp.Director
	rp.Director = func(r *http.Request) {
		direct(r)
		r.Header.Del("Accept-Encoding") // the answer is read here
	}
	rp.ModifyResponse = func(res *http.Response) error {
		r := res.Request
		if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") || !strings.HasPrefix(r.URL.Path, "/api/") {
			return nil
		}
		raw, err := io.ReadAll(res.Body)
		res.Body.Close()
		res.Body = io.NopCloser(bytes.NewReader(raw))
		if err != nil {
			return nil
		}
		route := ""
		for _, m := range routes {
			if m.method == r.Method && m.re.MatchString(r.URL.Path) {
				route = m.route
				break
			}
		}
		if route == "" {
			return nil
		}
		var body any
		if json.Unmarshal(raw, &body) != nil {
			return nil
		}
		s := contract.Sample{Method: r.Method, Route: route, URL: r.URL.RequestURI(), Status: res.StatusCode, Body: body}
		if reqBody, _ := r.Context().Value(bodyKey{}).([]byte); len(reqBody) > 0 {
			var b any
			if json.Unmarshal(reqBody, &b) == nil {
				if m, ok := b.(map[string]any); ok && len(m) > 0 {
					s.Request = contract.Scrub(m)
				}
			}
		}
		line, err := json.Marshal(s)
		if err != nil {
			return nil
		}
		mu.Lock()
		defer mu.Unlock()
		f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			f.Write(append(line, '\n'))
			f.Close()
		}
		return nil
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return nil, err
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") == "" && r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(b))
			r = r.WithContext(context.WithValue(r.Context(), bodyKey{}, b))
		}
		rp.ServeHTTP(w, r)
	})}
	go srv.Serve(ln)
	return srv, nil
}

// The sweep: what a read needs to say something useful.
var sweepBody = map[string]map[string]any{
	"/api/snmp/walk":               {"oid": "1.3.6.1.2.1.1"},
	"/api/snmp/get":                {"oids": []string{"1.3.6.1.2.1.1.5.0", "1.3.6.1.2.1.1.3.0"}},
	"/api/monitor/history/samples": {"index": 1},
	"/api/ports/errors":            {"ifIndex": 1},
	"/api/history":                 {"host": Host},
	"/api/traps/messages":          {"host": Host},
	"/api/syslog/messages":         {"host": Host},
	"/api/state":                   {"switches": []any{map[string]any{"host": Host, "target": map[string]any{"host": Host}, "interval": 300}}, "activeId": nil},
}

var sweepQuery = map[string]string{
	"/api/config/history":     "?host=" + Host,
	"/api/history":            "?host=" + Host,
	"/api/collector/snapshot": "?host=" + Host,
	"/api/events":             "?host=" + Host,
}

// Routes that reach beyond the recording (the updater asks GitHub), and the streams.
var sweepSkip = regexp.MustCompile(`^/api/update/(check|install|rollback)$|/stream$`)

// CollectSamples writes out afresh: the browser tests' answers (when
// browser is true), then a sweep of every route that only reads and every
// example write in api/examples.json.
func CollectSamples(root, out string, browser bool) error {
	os.Remove(out)
	if browser {
		fmt.Println("Browser tests, keeping every answer...")
		cmd := exec.Command("go", "test", "-count=1", "./e2e/")
		cmd.Dir = filepath.Join(root, "go")
		cmd.Env = append(os.Environ(), "SBS_API_SAMPLES="+out)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("the browser tests: %v", err)
		}
	}
	fmt.Println("Sweeping the routes that only read...")
	spec, err := contract.Load(root)
	if err != nil {
		return err
	}
	prog, err := Program(root)
	if err != nil {
		return err
	}
	routes, err := contract.Routes(prog, root)
	if err != nil {
		return err
	}
	app, err := Start(Options{Samples: out})
	if err != nil {
		return err
	}
	defer app.Stop()
	writes := func(r contract.Route) bool {
		op := spec.Paths()[contract.OpenAPIPath(r.Path)]
		m, _ := op.(map[string]any)
		o, _ := m[strings.ToLower(r.Method)].(map[string]any)
		return o == nil || o["x-writes-switch"] == true
	}
	var reads []contract.Route
	for _, r := range routes {
		if !writes(r) && !sweepSkip.MatchString(r.Path) && !strings.Contains(r.Path, "{") {
			reads = append(reads, r)
		}
	}
	// Puts and deletes last: they change what the reads before them read.
	rank := map[string]int{"PUT": 1, "DELETE": 2}
	sort.SliceStable(reads, func(i, j int) bool { return rank[reads[i].Method] < rank[reads[j].Method] })
	for _, r := range reads {
		var body any
		if r.Method != "GET" && r.Method != "DELETE" {
			b := map[string]any{"target": map[string]any{"host": Host}}
			for k, v := range sweepBody[r.Path] {
				b[k] = v
			}
			body = b
		}
		q := ""
		if r.Method == "GET" {
			q = sweepQuery[r.Path]
		}
		st, _, err := app.Do(r.Method, r.Path+q, body)
		if err != nil {
			fmt.Printf("--- %s %s: %v\n", r.Method, r.Path, err)
		} else {
			fmt.Printf("%d %s %s\n", st, r.Method, r.Path)
		}
	}
	return writeSweep(app, root, out)
}

// writeSweep sends every example in api/examples.json that has a body (the
// writes no browser test makes), each from the recording as recorded: its
// varbinds put on top, its before requests made, then the request itself.
// A before route's body is its own example's, or a kept sample of it.
func writeSweep(app *App, root, out string) error {
	raw, err := os.ReadFile(filepath.Join(root, "api", "examples.json"))
	if err != nil {
		return err
	}
	var rawExamples map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawExamples); err != nil {
		return err
	}
	type example struct {
		URL      string            `json:"url"`
		Body     map[string]any    `json:"body"`
		Varbinds []json.RawMessage `json:"varbinds"`
		Before   []struct {
			Route   string            `json:"route"`
			Capture map[string]string `json:"capture"`
		} `json:"before"`
	}
	examples := map[string]example{}
	for k, v := range rawExamples {
		if strings.HasPrefix(k, "_") {
			continue
		}
		var ex example
		if err := json.Unmarshal(v, &ex); err != nil {
			return fmt.Errorf("api/examples.json %s: %v", k, err)
		}
		examples[k] = ex
	}
	sampled := func(key string) map[string]any {
		method, route, _ := strings.Cut(key, " ")
		samples, _ := contract.ReadSamples(out)
		for _, s := range samples {
			if s.Method == method && s.Route == contract.RoutePath(route) && s.Status < 300 {
				b := map[string]any{}
				if m, ok := s.Request.(map[string]any); ok {
					for k, v := range m {
						if k != "target" {
							b[k] = v
						}
					}
				}
				return b
			}
		}
		return nil
	}
	send := func(method, u string, body map[string]any) (int, map[string]any, error) {
		b := map[string]any{"target": map[string]any{"host": Host}}
		for k, v := range body {
			b[k] = v
		}
		st, raw, err := app.Do(method, u, Unredact(b))
		var answer map[string]any
		json.Unmarshal(raw, &answer)
		return st, answer, err
	}
	fmt.Println("Sending the example writes...")
	keys := make([]string, 0, len(examples))
	for k := range examples {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		ex := examples[key]
		if strings.HasPrefix(key, "_") || ex.Body == nil {
			continue
		}
		method, route, _ := strings.Cut(key, " ")
		var extra []testswitch.Varbind
		for _, r := range ex.Varbinds {
			vb, err := testswitch.ParseRecorded(r)
			if err != nil {
				return fmt.Errorf("%s: %v", key, err)
			}
			extra = append(extra, vb)
		}
		if err := app.Reset(extra); err != nil {
			return err
		}
		body := map[string]any{}
		for k, v := range ex.Body {
			body[k] = v
		}
		for _, b := range ex.Before {
			pre := examples[b.Route].Body
			if pre == nil {
				pre = sampled(b.Route)
			}
			bm, br, _ := strings.Cut(b.Route, " ")
			if u := examples[b.Route].URL; u != "" {
				br = u
			}
			st, answer, err := send(bm, br, pre)
			if err == nil && (st < 200 || st > 299) {
				fmt.Printf("    setup %s answered %d %v\n", b.Route, st, answer["error"])
			}
			for to, from := range b.Capture {
				body[to] = answer[from]
			}
		}
		u := ex.URL
		if u == "" {
			u = route
		}
		st, answer, err := send(method, u, body)
		switch {
		case err != nil:
			fmt.Printf("--- %s: %v\n", key, err)
		case st >= 200 && st < 300:
			fmt.Printf("%d %s\n", st, key)
		default:
			msg := answer["error"]
			if msg == nil {
				msg = answer["warning"]
			}
			fmt.Printf("%d %s: %v\n", st, key, msg)
		}
	}
	return nil
}
