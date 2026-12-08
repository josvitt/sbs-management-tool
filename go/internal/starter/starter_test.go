package starter

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/updater"
)

// The test binary doubles as the server: with FAKE_SERVER set it is one.
// FAKE_SERVER=answer listens on PORT and stops when its stdin closes;
// FAKE_SERVER=exit:<n> exits with n at once; FAKE_SERVER=restart-once exits
// 75 the first time (counted in FAKE_COUNT, a file) and then answers.
func TestMain(m *testing.M) {
	switch mode := os.Getenv("FAKE_SERVER"); {
	case mode == "":
		os.Exit(m.Run())
	case strings.HasPrefix(mode, "exit:"):
		n, _ := strconv.Atoi(mode[5:])
		os.Exit(n)
	case mode == "restart-once":
		f := os.Getenv("FAKE_COUNT")
		b, _ := os.ReadFile(f)
		_ = os.WriteFile(f, append(b, 'x'), 0o644)
		if len(b) == 0 {
			os.Exit(updater.Restart)
		}
		fallthrough
	default:
		ln, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("PORT"))
		if err != nil {
			os.Exit(3)
		}
		go func() { _ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})) }()
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

type logs struct {
	mu sync.Mutex
	l  []string
}

func (g *logs) add(m string) { g.mu.Lock(); g.l = append(g.l, m); g.mu.Unlock() }
func (g *logs) has(s string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, m := range g.l {
		if strings.Contains(m, s) {
			return true
		}
	}
	return false
}

func opts(t *testing.T, app, mode string, port int, g *logs, stop chan struct{}) Options {
	self, _ := os.Executable()
	return Options{
		AppDir: app, Log: g.add, Stop: stop,
		Env:          append(os.Environ(), "FAKE_SERVER="+mode, "PORT="+strconv.Itoa(port), "FAKE_COUNT="+filepath.Join(app, "count")),
		Program:      func(string) (string, []string) { return self, nil },
		ConfirmAfter: 300 * time.Millisecond, Poll: 50 * time.Millisecond, StopWait: 2 * time.Second,
	}
}

func TestExitCodeIsPassedOn(t *testing.T) {
	g := &logs{}
	if code := Main(opts(t, t.TempDir(), "exit:3", freePort(t), g, make(chan struct{}))); code != 3 {
		t.Fatal(code)
	}
}

func TestStopClosesTheServersStdin(t *testing.T) {
	g := &logs{}
	stop := make(chan struct{})
	port := freePort(t)
	done := make(chan int)
	go func() { done <- Main(opts(t, t.TempDir(), "answer", port, g, stop)) }()
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/"
	for i := 0; !Answers(url); i++ {
		if i > 100 {
			t.Fatal("the server never answered")
		}
		time.Sleep(50 * time.Millisecond)
	}
	close(stop)
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal(code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop")
	}
}

// A server that exits 75 with nothing to install is started again; an
// update installed at the last start is confirmed once it answers.
func TestRestartAndConfirm(t *testing.T) {
	app := t.TempDir()
	_ = os.WriteFile(filepath.Join(app, "package.json"), []byte(`{"version":"2.0.0"}`), 0o644)
	_ = updater.WriteJSON(updater.PathsOf(app).Applied, map[string]any{"version": "2.0.0", "from": "1.0.0", "boots": 0, "confirmed": false})
	g := &logs{}
	stop := make(chan struct{})
	done := make(chan int)
	go func() { done <- Main(opts(t, app, "restart-once", freePort(t), g, stop)) }()
	deadline := time.Now().Add(10 * time.Second)
	for updater.ReadJSON(updater.PathsOf(app).Applied)["confirmed"] != true {
		if time.Now().After(deadline) {
			t.Fatal("not confirmed", g.l)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !g.has("Starting the server again") {
		t.Fatal(g.l)
	}
	if b, _ := os.ReadFile(filepath.Join(app, "count")); len(b) != 2 {
		t.Fatalf("started %d times", len(b))
	}
	close(stop)
	<-done
}

// A server that exits 75 after preparing an update: the starter swaps it in
// and exits 75 itself, so the new version's starter takes over.
func TestUpdateSwappedThenHandedOver(t *testing.T) {
	app := t.TempDir()
	_ = os.WriteFile(filepath.Join(app, "package.json"), []byte(`{"version":"1.0.0"}`), 0o644)
	staged := filepath.Join(app, "updates", "staging", "2.0.0")
	_ = os.MkdirAll(staged, 0o755)
	_ = os.WriteFile(filepath.Join(staged, "package.json"), []byte(`{"version":"2.0.0"}`), 0o644)
	g := &logs{}
	o := opts(t, app, "exit:75", freePort(t), g, make(chan struct{}))
	// The server prepares the update, then asks to be started again.
	inner := o.Program
	o.Program = func(a string) (string, []string) {
		_ = updater.WriteJSON(updater.PathsOf(a).Pending, map[string]any{"action": "install", "version": "2.0.0", "from": "1.0.0", "staged": "staging/2.0.0"})
		return inner(a)
	}
	if code := Main(o); code != updater.Restart {
		t.Fatal(code)
	}
	if updater.ReadJSON(filepath.Join(app, "package.json"))["version"] != "2.0.0" {
		t.Fatal("not swapped in")
	}
}

func TestMissingProgram(t *testing.T) {
	g := &logs{}
	o := opts(t, t.TempDir(), "answer", freePort(t), g, make(chan struct{}))
	o.Program = Program
	if code := Main(o); code != 1 || !g.has("build it with: cd go && go build -o ../bin/") {
		t.Fatal(code, g.l)
	}
}

func TestAnswerURL(t *testing.T) {
	cases := map[string][]string{
		"http://127.0.0.1:3000/":  nil,
		"http://127.0.0.1:4100/":  {"PORT=4100", "SBS_BIND=0.0.0.0"},
		"http://10.1.2.3:3000/":   {"SBS_BIND=10.1.2.3"},
		"http://[fe80::1]:3000/":  {"SBS_BIND=fe80::1"},
		"http://127.0.0.1:3000/ ": nil,
	}
	for want, env := range cases {
		if got := AnswerURL(env); got != strings.TrimSpace(want) {
			t.Fatalf("%v: %s", env, got)
		}
	}
}
