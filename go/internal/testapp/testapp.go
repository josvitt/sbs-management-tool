// Package testapp is the app for the tests that need it whole: the Go
// server built from this module, run from a copy of the app folder, with a
// recorded switch (internal/testswitch) behind it on real SNMP. The parity
// cases, the API contract check and the browser tests run against it, and
// go/cmd/test-app runs it on its own.
//
// The server is started the way the starter starts it (stdin a pipe,
// SBS_LAUNCHED=1), with one saved switch at 192.0.2.10 whose SNMP goes to
// the recorded agent (SBS_SNMP_REDIRECT) and the test hooks on
// (SBS_TEST_TOKEN).
package testapp

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/contract"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// Host is the address the recorded switch is saved under.
const Host = "192.0.2.10"

// Community is the recorded switch's SNMP community (the agent takes any).
const Community = "public"

// skip is what a copy of the app leaves out: what is not the app, and what
// it writes.
var skip = map[string]bool{".git": true, "logs": true, "config-history": true, "last-read": true, "updates": true,
	"state.enc": true, ".state-key": true, ".dashboard-key": true, "history.json": true,
	"layouts.json": true, "checks.json": true, "known-hosts.json": true, "go": true, "dist": true, "bin": true}

var (
	buildOnce sync.Once
	built     string
	buildErr  error
)

// Program is the Go server for this machine: SBS_GO_SERVER when set,
// otherwise built from this module once per process.
func Program(root string) (string, error) {
	if p := os.Getenv("SBS_GO_SERVER"); p != "" {
		return p, nil
	}
	buildOnce.Do(func() {
		if runtime.GOOS == "windows" {
			built, buildErr = buildAtFixedPath(root)
			return
		}
		dir, err := os.MkdirTemp("", "sbs-go-")
		if err != nil {
			buildErr = err
			return
		}
		built = filepath.Join(dir, "sbs-server"+exe())
		buildErr = goBuild(root, built)
	})
	return built, buildErr
}

func goBuild(root, out string) error {
	cmd := exec.Command("go", "build", "-o", out, "./cmd/sbs-server")
	cmd.Dir = filepath.Join(root, "go")
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build: %v\n%s", err, b)
	}
	return nil
}

// buildAtFixedPath builds the server at one path that stays the same from
// run to run (%LOCALAPPDATA%\sbs-management-tool\lab\sbs-server.exe).
// Windows Firewall keys its program rules by path: a new temp folder each
// run asked "allow access?" every time, and each prompt left unanswered
// added a block rule that beat the UDP 69 allow rule, so the switch's TFTP
// copies never reached the server (Joe's PC, 16 Dec 2026: 336 such rules).
// When the fixed copy is running (another test holds it), it is used as
// it is only if this one can't replace it; then the build goes to a second
// fixed name.
func buildAtFixedPath(root string) (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "sbs-management-tool", "lab")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "sbs-server.exe")
	fresh := filepath.Join(dir, "sbs-server-build.exe")
	if err := goBuild(root, fresh); err != nil {
		return "", err
	}
	if err := os.Rename(fresh, target); err != nil {
		// The fixed copy is in use: run the build under its own fixed name.
		alt := filepath.Join(dir, "sbs-server-2.exe")
		if err2 := os.Rename(fresh, alt); err2 != nil {
			return fresh, nil
		}
		return alt, nil
	}
	return target, nil
}

func exe() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// CopyApp copies the app folder under root to a new temp folder, without
// what skip names.
func CopyApp(root string) (string, error) {
	dir, err := os.MkdirTemp("", "sbs-app-")
	if err != nil {
		return "", err
	}
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		if skip[d.Name()] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		to := filepath.Join(dir, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(p, to)
	})
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// FreePort is a TCP port on 127.0.0.1 that nothing listens on now.
func FreePort() (int, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// Options says how to start the app. Zero values pick a free port and the
// switch-253 recording.
type Options struct {
	Recording string
	Port      int
	// Env is added to the server's environment.
	Env map[string]string
	// Samples, when set, keeps every JSON answer under /api/ that passes
	// through the app's port in this file (samples.go).
	Samples string
	// RealSwitch starts the app with no recorded switch behind it, nothing
	// saved and no test settings: the lab tests (internal/labkit) point it
	// at a real switch.
	RealSwitch bool
}

// App is the server running with its recorded switch.
type App struct {
	Port   int
	Dir    string
	Switch *testswitch.Switch
	Agent  *testswitch.Agent
	Token  string
	// Key is the dashboard key the server is started with
	// (SBS_DASHBOARD_KEY): every API call carries it (internal/dashkey).
	Key string

	proxy  *http.Server
	direct int // the server's own port (Port, unless a proxy keeps samples)
	proc   *exec.Cmd
	stdin  io.WriteCloser
	out    *lockedBuffer
	done   chan struct{}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// Start starts the app and waits until it has read the switch once.
func Start(o Options) (*App, error) {
	root, err := testswitch.Root()
	if err != nil {
		return nil, err
	}
	if o.Recording == "" {
		o.Recording = "switch-253"
	}
	prog, err := Program(root)
	if err != nil {
		return nil, err
	}
	a := &App{out: &lockedBuffer{}, done: make(chan struct{})}
	if !o.RealSwitch {
		if a.Switch, err = testswitch.Load(root, o.Recording); err != nil {
			return nil, err
		}
		if a.Agent, err = testswitch.Listen(a.Switch, 0); err != nil {
			return nil, err
		}
	}
	fail := func(err error) (*App, error) {
		a.Stop()
		return nil, err
	}
	if a.Port = o.Port; a.Port == 0 {
		if a.Port, err = FreePort(); err != nil {
			return fail(err)
		}
	}
	if a.Dir, err = CopyApp(root); err != nil {
		return fail(err)
	}
	tok := make([]byte, 24)
	rand.Read(tok)
	a.Token = hex.EncodeToString(tok)
	key := make([]byte, 32)
	rand.Read(key)
	a.Key = hex.EncodeToString(key)
	serverPort := a.Port
	if o.Samples != "" {
		spec, err := contract.Load(root)
		if err != nil {
			return fail(err)
		}
		if serverPort, err = FreePort(); err != nil {
			return fail(err)
		}
		if a.proxy, err = startProxy(a.Port, serverPort, o.Samples, spec); err != nil {
			return fail(err)
		}
	}
	a.direct = serverPort
	env := map[string]string{
		"PORT": strconv.Itoa(serverPort), "SBS_LAUNCHED": "1",
		dashkey.EnvName: a.Key,
		"SYSLOG_PORT":   strconv.Itoa(a.Port + 10), "TRAP_PORT": strconv.Itoa(a.Port + 11), "TFTP_PORT": strconv.Itoa(a.Port + 12),
	}
	if !o.RealSwitch {
		env["SBS_SNMP_REDIRECT"] = Host + "=127.0.0.1:" + strconv.Itoa(a.Agent.Port)
		env["SBS_TEST_TOKEN"] = a.Token
		env["SNMP_MAX_RPS"], env["WRITE_QUIET_MS"], env["COLLECT_INITIAL_DELAY_MS"] = "100000", "200", "200"
	}
	for k, v := range o.Env {
		env[k] = v
	}
	a.proc = exec.Command(prog, "-app", a.Dir)
	a.proc.Dir = a.Dir
	a.proc.Env = os.Environ()
	for k, v := range env {
		a.proc.Env = append(a.proc.Env, k+"="+v)
	}
	a.proc.Stdout, a.proc.Stderr = a.out, a.out
	if a.stdin, err = a.proc.StdinPipe(); err != nil {
		return fail(err)
	}
	if err := a.proc.Start(); err != nil {
		return fail(err)
	}
	go func() { a.proc.Wait(); close(a.done) }()
	end := time.Now().Add(120 * time.Second)
	for {
		req, _ := http.NewRequest("GET", a.URL("/api/state"), nil)
		req.Header.Set(dashkey.Header, a.Key)
		if r, err := http.DefaultClient.Do(req); err == nil {
			r.Body.Close()
			if r.StatusCode == 200 {
				break
			}
		}
		select {
		case <-a.done:
			return fail(fmt.Errorf("the server exited:\n%s", a.Output()))
		default:
		}
		if time.Now().After(end) {
			return fail(fmt.Errorf("the server did not answer on %d:\n%s", a.Port, a.Output()))
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !o.RealSwitch {
		if err := a.Reset(nil); err != nil {
			return fail(err)
		}
	}
	return a, nil
}

// URL is the app's address for path.
func (a *App) URL(path string) string { return "http://127.0.0.1:" + strconv.Itoa(a.Port) + path }

// KeyHeader is a header with the dashboard key, for a request or a
// WebSocket dial of a test's own.
func (a *App) KeyHeader() http.Header { return http.Header{dashkey.Header: {a.Key}} }

// Output is what the server has written so far.
func (a *App) Output() string { return a.out.String() }

// Do sends one request (body as JSON when not nil) and returns the status
// and the answer's bytes.
func (a *App) Do(method, path string, body any) (int, []byte, error) {
	return a.do(a.Port, method, path, body)
}

func (a *App) do(port int, method, path string, body any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(port)+path, rd)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set(dashkey.Header, a.Key)
	c := http.Client{Timeout: 60 * time.Second}
	r, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer r.Body.Close()
	raw, err := io.ReadAll(r.Body)
	return r.StatusCode, raw, err
}

func (a *App) hook(step string) error {
	req, _ := http.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(a.direct)+"/internal/test/"+step, strings.NewReader(`{"host":"`+Host+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-SBS-Internal", a.Token)
	req.Header.Set(dashkey.Header, a.Key)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("the server did not take %s: %d", step, r.StatusCode)
	}
	return nil
}

// Target is the saved switch's SNMP target, as the API takes it.
func Target() map[string]any {
	return map[string]any{"host": Host, "port": 161, "version": "2c", "community": Community}
}

// Reset puts the app back as a test starts: a write the last test left
// running finishes, the switch is its recording again (with extra on top),
// the Health checks are the usual ones, the switch is saved again and read
// afresh.
func (a *App) Reset(extra []testswitch.Varbind) error {
	if err := a.hook("settle"); err != nil {
		return err
	}
	a.Switch.Reset(extra)
	os.Remove(filepath.Join(a.Dir, "checks.json"))
	state := map[string]any{"switches": []any{map[string]any{"host": Host, "target": Target(), "interval": 300}}, "activeId": nil}
	if st, raw, err := a.do(a.direct, "PUT", "/api/state", state); err != nil || st != 200 {
		return errors.Join(err, fmt.Errorf("PUT /api/state: %d %s", st, raw))
	}
	if err := a.hook("flag-settings"); err != nil {
		return err
	}
	if st, raw, err := a.do(a.direct, "POST", "/api/collect/now", map[string]any{"target": Target()}); err != nil || st != 200 {
		return errors.Join(err, fmt.Errorf("POST /api/collect/now: %d %s", st, raw))
	}
	return nil
}

// Stop ends the server as the starter does (its stdin closed), the agent,
// and removes the copy.
func (a *App) Stop() {
	if a.proc != nil && a.proc.Process != nil {
		a.stdin.Close()
		select {
		case <-a.done:
		case <-time.After(10 * time.Second):
			a.proc.Process.Kill()
			<-a.done
		}
	}
	if a.proxy != nil {
		a.proxy.Close()
	}
	if a.Agent != nil {
		a.Agent.Close()
	}
	if a.Dir != "" {
		for i := 0; i < 3; i++ {
			if os.RemoveAll(a.Dir) == nil {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
}

// ExitCode is the server's exit code once it has stopped (-1 while it runs).
func (a *App) ExitCode() int {
	if a.proc == nil || a.proc.ProcessState == nil {
		return -1
	}
	return a.proc.ProcessState.ExitCode()
}
