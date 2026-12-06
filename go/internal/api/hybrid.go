package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// Go in front, Node behind (docs/GO-PILOT.md "Go in front"). With SBS_NODE
// naming the Node program (the launcher sets it), the Go server starts
// node-server.js as its own child on a loopback port of its own and hands
// it every request it does not answer itself: the writes, the file
// receivers' routes, SSH and serial (WebSockets), the updater, the static
// files. The Go server's collector is the only one; Node reaches it for
// the write hold, a write's read-back and a trap's re-read over
// /internal/collector (SBS_COLLECTOR_URL), and its TFTP receiver over
// /internal/tftp. Both carry a token made at start, so nothing else can
// use them.

const internalHeader = "X-SBS-Internal"

type hybrid struct {
	node    string // the Node program
	script  string // node-server.js
	port    int    // Node's loopback port
	token   string
	proxy   *httputil.ReverseProxy
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	mu      sync.Mutex
	stop    bool
	exited  chan int
	writes  map[string]func()
	writeID int
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// setupHybrid reads SBS_NODE and SBS_HYBRID: Node behind only when
// SBS_NODE names it and SBS_HYBRID is not "0" (the launcher sets "0" unless
// SBS_SERVER=hybrid asks for Node behind); otherwise the Go server answers
// alone, and SBS_NODE is only the Node the updater checks a release with.
func (s *Server) setupHybrid() {
	node := os.Getenv("SBS_NODE")
	if node == "" || os.Getenv("SBS_HYBRID") == "0" {
		return
	}
	port, err := freePort()
	if err != nil {
		log.Printf("[hybrid] No port for the Node server: %v", err)
		return
	}
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	u, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(port))
	h := &hybrid{node: node, script: filepath.Join(s.AppDir, "node-server.js"), port: port, token: hex.EncodeToString(b),
		exited: make(chan int, 1), writes: map[string]func(){}}
	h.proxy = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(u)
			r.Out.Host = r.In.Host // Node's request guard checks the name the browser used
			r.Out.Header.Del(internalHeader)
		},
		FlushInterval: -1, // event streams pass through as they come
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("[hybrid] The Node server did not answer %s %s: %v", r.Method, r.URL.Path, err)
			fail(w, 502, "The server is still starting; try again in a moment.")
		},
	}
	s.hybrid = h
}

// Hybrid says whether Node runs behind this server.
func (s *Server) Hybrid() bool { return s.hybrid != nil }

// NodeExited delivers the Node server's exit code when it stops on its own.
func (s *Server) NodeExited() <-chan int {
	if s.hybrid == nil {
		return nil
	}
	return s.hybrid.exited
}

// StartNode starts node-server.js behind this server, which listens on
// goPort.
func (s *Server) StartNode(goPort string) error {
	h := s.hybrid
	if h == nil {
		return nil
	}
	cmd := exec.Command(h.node, h.script)
	cmd.Dir = s.AppDir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "PORT="+strconv.Itoa(h.port), "SBS_BIND=127.0.0.1", "SBS_LAUNCHED=1",
		"SBS_COLLECTOR_URL=http://127.0.0.1:"+goPort, "SBS_INTERNAL_TOKEN="+h.token, "SBS_NODE=", "SBS_HYBRID=")
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	h.cmd, h.stdin = cmd, in
	log.Printf("[hybrid] Node server started behind the Go server on 127.0.0.1:%d", h.port)
	go func() {
		err := cmd.Wait()
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
			if code < 0 {
				code = 1
			}
		} else if err != nil {
			code = 1
		}
		h.mu.Lock()
		stopping := h.stop
		h.mu.Unlock()
		if !stopping {
			log.Printf("[hybrid] The Node server exited (code %d)", code)
			h.exited <- code
		}
	}()
	return nil
}

// stopNode closes Node's stdin (its signal to save and exit) and waits for
// it, then ends it.
func (h *hybrid) stopNode() {
	h.mu.Lock()
	h.stop = true
	cmd, in := h.cmd, h.stdin
	h.mu.Unlock()
	if cmd == nil {
		return
	}
	_ = in.Close()
	done := make(chan struct{})
	go func() { _, _ = cmd.Process.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		log.Printf("[hybrid] The Node server did not stop; ending it")
		_ = cmd.Process.Kill()
	}
}

// passOn hands a request to the Node server.
// Node sets its own security headers, so the ones set here are taken off
// first (a header twice, X-Frame-Options above all, reads as no header).
func (s *Server) passOn(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	for k := range h {
		delete(h, k)
	}
	s.hybrid.proxy.ServeHTTP(w, r)
}

// StopNode ends the Node server behind, if there is one.
func (s *Server) StopNode() {
	if s.hybrid != nil {
		s.hybrid.stopNode()
	}
}

// internal wraps a route only the Node server behind may call.
func (s *Server) internal(h func(w http.ResponseWriter, b map[string]any)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.hybrid == nil || subtle.ConstantTimeCompare([]byte(r.Header.Get(internalHeader)), []byte(s.hybrid.token)) != 1 {
			fail(w, 404, "Not found.")
			return
		}
		var b map[string]any
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&b); err != nil || b == nil {
			b = map[string]any{}
		}
		h(w, b)
	}
}

func strList(v any) []string {
	a, _ := v.([]any)
	out := []string{}
	for _, x := range a {
		if x != nil {
			out = append(out, reads.String(x))
		}
	}
	return out
}

// The collector's calls from the Node server (collector.js, bridged).
func (s *Server) internalRoutes() {
	c := s.Collector
	host := func(b map[string]any) string { h, _ := b["host"].(string); return h }
	ok := func(w http.ResponseWriter) { writeJSON(w, 200, map[string]any{"ok": true}) }
	s.mux.HandleFunc("POST /internal/collector/hold", s.internal(func(w http.ResponseWriter, b map[string]any) {
		c.HoldForWrite(host(b))
		ok(w)
	}))
	s.mux.HandleFunc("POST /internal/collector/write-started", s.internal(func(w http.ResponseWriter, b map[string]any) {
		end := c.WriteStarted(host(b))
		h := s.hybrid
		h.mu.Lock()
		h.writeID++
		id := strconv.Itoa(h.writeID)
		h.writes[id] = end
		h.mu.Unlock()
		writeJSON(w, 200, map[string]any{"id": id})
	}))
	s.mux.HandleFunc("POST /internal/collector/write-ended", s.internal(func(w http.ResponseWriter, b map[string]any) {
		h := s.hybrid
		id := reads.String(b["id"])
		h.mu.Lock()
		end := h.writes[id]
		delete(h.writes, id)
		h.mu.Unlock()
		if end != nil {
			end()
		}
		ok(w)
	}))
	s.mux.HandleFunc("POST /internal/collector/after-write", s.internal(func(w http.ResponseWriter, b map[string]any) {
		c.AfterWrite(host(b), strList(b["oids"]))
		ok(w)
	}))
	s.mux.HandleFunc("POST /internal/collector/flag-config", s.internal(func(w http.ResponseWriter, b map[string]any) {
		c.FlagConfigChange(host(b))
		ok(w)
	}))
	s.mux.HandleFunc("POST /internal/collector/flag-settings", s.internal(func(w http.ResponseWriter, b map[string]any) {
		c.FlagSettingsChange(host(b))
		ok(w)
	}))
	s.mux.HandleFunc("POST /internal/collector/reload", s.internal(func(w http.ResponseWriter, b map[string]any) {
		c.Reload()
		ok(w)
	}))
	s.mux.HandleFunc("POST /internal/collector/refresh", s.internal(func(w http.ResponseWriter, b map[string]any) {
		p, _ := b["parts"].(map[string]any)
		var ports []float64
		if a, ok := p["ports"].([]any); ok {
			for _, x := range a {
				ports = append(ports, reads.Number(x))
			}
		}
		res := c.Refresh(host(b), collector.Parts{Tables: strList(p["tables"]), Modules: strList(p["modules"]), Ports: ports,
			PortNames: strList(p["portNames"]), PortTables: strList(p["portTables"]), Full: reads.Truthy(p["full"])})
		var out []byte
		c.Locked(func() { out = jsonOf(map[string]any{"result": res}) })
		writeBytes(w, 200, out)
	}))
}

// testRoutes are the browser tests' reset hooks for the Go server alone
// (test/e2e/support/serve-go.js), only with SBS_TEST_TOKEN set and only for
// a request that carries it: settle waits out a write still under way (a
// save the last test left running), flag-settings has the settings tables
// read afresh on the next pass, as serve.js asks of collector.js.
func (s *Server) testRoutes(token string) {
	s.mux.HandleFunc("POST /internal/test/{step}", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(internalHeader)), []byte(token)) != 1 {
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
