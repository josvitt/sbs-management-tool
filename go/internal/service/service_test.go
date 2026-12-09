package service

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test binary doubles as the starter: with FAKE_STARTER set it is one.
// FAKE_STARTER=seq: each run takes the next code from FAKE_CODES (a list
// like "75,75,3") by the count in FAKE_COUNT (a file), and "wait" waits for
// stdin to close and then exits 0.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_STARTER") == "" {
		os.Exit(m.Run())
	}
	f := os.Getenv("FAKE_COUNT")
	b, _ := os.ReadFile(f)
	_ = os.WriteFile(f, append(b, 'x'), 0o644)
	codes := strings.Split(os.Getenv("FAKE_CODES"), ",")
	c := "wait"
	if len(b) < len(codes) {
		c = codes[len(b)]
	}
	os.Stdout.WriteString("run " + strconv.Itoa(len(b)+1) + " SBS_LAUNCHED=" + os.Getenv("SBS_LAUNCHED") + "\n")
	if c == "wait" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	n, _ := strconv.Atoi(c)
	os.Exit(n)
}

type logs struct {
	mu sync.Mutex
	l  []string
}

func (g *logs) add(m string) { g.mu.Lock(); g.l = append(g.l, m); g.mu.Unlock() }
func (g *logs) count(s string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, m := range g.l {
		if strings.Contains(m, s) {
			n++
		}
	}
	return n
}

func host(t *testing.T, codes string, g *logs) (Host, string) {
	app := t.TempDir()
	self, _ := os.Executable()
	count := filepath.Join(app, "count")
	return Host{
		AppDir: app, Log: g.add,
		Env:         append(os.Environ(), "FAKE_STARTER=seq", "FAKE_CODES="+codes, "FAKE_COUNT="+count),
		Program:     func(string) (string, []string) { return self, nil },
		RestartWait: 100 * time.Millisecond, StopWait: 2 * time.Second, Quick: time.Minute,
	}, count
}

func runs(t *testing.T, count string) int {
	b, _ := os.ReadFile(count)
	return len(b)
}

func waitRuns(t *testing.T, count string, n int) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if runs(t, count) >= n {
			return
		}
	}
	t.Fatalf("%d runs, wanted %d", runs(t, count), n)
}

// 75 runs the starter again at once; another exit after the wait; a stop
// closes its stdin and the host ends with 0.
func TestRestartsAndStops(t *testing.T) {
	g := &logs{}
	h, count := host(t, "75,3", g)
	stop := make(chan struct{})
	done := make(chan int, 1)
	go func() { done <- h.Run(stop) }()
	waitRuns(t, count, 3)
	if g.count("Starting the version now on disk") != 1 || g.count("exited (code 3)") != 1 {
		t.Fatal(g.l)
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
	if runs(t, count) != 3 {
		t.Fatal("ran again after the stop")
	}
	b, _ := os.ReadFile(filepath.Join(h.AppDir, "daemon", LogName))
	if !strings.Contains(string(b), "run 3 SBS_LAUNCHED=1") {
		t.Fatalf("the starter's output is not in the log: %q", b)
	}
}

// Many quick 75s in a row are slowed down by the wait.
func TestQuickRestartsWait(t *testing.T) {
	g := &logs{}
	h, count := host(t, "75,75,75,75,75", g)
	stop := make(chan struct{})
	defer close(stop)
	go h.Run(stop)
	waitRuns(t, count, 6)
	if g.count("Starting the version now on disk") != QuickRuns || g.count("times in a row") != 2 {
		t.Fatal(g.l)
	}
}

func TestMissingProgramEnds(t *testing.T) {
	g := &logs{}
	h := Host{AppDir: t.TempDir(), Log: g.add}
	if h.Run(make(chan struct{})) != 1 || g.count("is missing") != 1 {
		t.Fatal(g.l)
	}
}

func TestStarterCopy(t *testing.T) {
	app := t.TempDir()
	prog := filepath.Join(app, "bin", "sbs-server.exe")
	_ = os.MkdirAll(filepath.Dir(prog), 0o755)
	_ = os.WriteFile(prog, []byte("program"), 0o755)
	old := filepath.Join(app, "updates", "run", "sbs-start-1.exe")
	_ = os.MkdirAll(filepath.Dir(old), 0o755)
	_ = os.WriteFile(old, []byte("old"), 0o755)
	c, err := StarterCopy(app, prog)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(c); string(b) != "program" || filepath.Ext(c) != ".exe" || filepath.Dir(c) != filepath.Dir(old) {
		t.Fatal(c)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("the old copy stayed")
	}
}

func TestLogKeptSmall(t *testing.T) {
	app := t.TempDir()
	file := filepath.Join(app, "daemon", LogName)
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	_ = os.WriteFile(file, make([]byte, LogMax+1), 0o644)
	f, err := OpenLog(app)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("line one\r\n\r\nline two\n")
	f.Close()
	if fi, _ := os.Stat(file + ".old"); fi == nil || fi.Size() != LogMax+1 {
		t.Fatal("not moved aside")
	}
	if LogTail(app, 1) != "line two" || LogTail(app, 5) != "line one\nline two" || LogTail(t.TempDir(), 5) != "" {
		t.Fatal(LogTail(app, 5))
	}
}

func TestUserProfileFolder(t *testing.T) {
	envOf := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	env := envOf(map[string]string{"PUBLIC": `C:\Users\Public`, "SystemDrive": "C:", "USERPROFILE": `C:\Users\Administrator`})
	for dir, want := range map[string]string{
		`C:\Users\Administrator\Desktop\sbs-management-tool-1.2.0`: `C:\Users\Administrator`,
		`c:\users\joe\Downloads\app`:                               `c:\users\joe`,
		`C:\Users\Public\app`:                                      `C:\Users\Public`,
		`C:\sbs-management-tool`:                                   "",
		`D:\Apps\sbs-management-tool`:                              "",
		`C:\UsersData\sbs`:                                         "",
		`C:\Users`:                                                 "",
		`C:\Users\joe\..\..\sbs`:                                   "",
	} {
		if got := UserProfileFolder(dir, env); got != want {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
	noPublic := envOf(map[string]string{"SystemDrive": "D:"})
	if UserProfileFolder(`D:\Users\ops\Desktop\app`, noPublic) != `D:\Users\ops` || UserProfileFolder(`C:\Users\ops\Desktop\app`, noPublic) != "" {
		t.Fatal("the Users folder from SystemDrive")
	}
	elsewhere := envOf(map[string]string{"PUBLIC": `C:\Users\Public`, "USERPROFILE": `E:\Profiles\admin`})
	if UserProfileFolder(`E:\Profiles\admin\Desktop\app`, elsewhere) != `E:\Profiles\admin` {
		t.Fatal("a profile outside the Users folder")
	}
}

// An interactive run (the tray, -run) starts the starter again on 75 only.
func TestInteractiveEndsWithTheStarter(t *testing.T) {
	g := &logs{}
	h, count := host(t, "75,4", g)
	h.Interactive = true
	if code := h.Run(make(chan struct{})); code != 4 || runs(t, count) != 2 {
		t.Fatal(code, runs(t, count), g.l)
	}
}

// The starter's output is kept to about LogMax while it runs, not only
// when the log is next opened.
func TestStarterOutputStaysCapped(t *testing.T) {
	app := t.TempDir()
	l := &cappedLog{appDir: app}
	line := []byte(strings.Repeat("x", 1023) + "\n")
	for i := 0; i < int(3*LogMax)/len(line); i++ {
		if n, err := l.Write(line); n != len(line) || err != nil {
			t.Fatal(n, err)
		}
	}
	_ = l.Close()
	file := filepath.Join(app, "daemon", LogName)
	cur, _ := os.Stat(file)
	old, _ := os.Stat(file + ".old")
	if cur == nil || old == nil || cur.Size() > LogMax+int64(len(line)) || old.Size() > LogMax+int64(len(line)) {
		t.Fatalf("log %v, old %v", cur, old)
	}
}
