//go:build windows

package wincheck

import (
	"encoding/json"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

type reply struct {
	status int
	text   string
}

// get is one GET, nil when nothing answers.
func get(url string) *reply {
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Get(url)
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return &reply{r.StatusCode, string(b)}
}

// getAPI is one GET to the API of the app in dir, with its dashboard key
// (internal/dashkey); nil when nothing answers.
func getAPI(dir, url string) *reply {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set(dashkey.Header, dashkey.Find(dir, nil))
	c := http.Client{Timeout: 3 * time.Second}
	r, err := c.Do(req)
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return &reply{r.StatusCode, string(b)}
}

func answers(url string) bool { return get(url) != nil }

func until(fn func() bool, d time.Duration) bool {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		if fn() {
			return true
		}
	}
	return false
}

func read(f string) string { b, _ := os.ReadFile(f); return string(b) }

func write(t *testing.T, f, s string) {
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyFile(t *testing.T, from, to string) {
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	write(t, to, string(b))
}

func copyDir(t *testing.T, from, to string) {
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// versionIn is package.json's version in dir.
func versionIn(dir string) string {
	var p struct{ Version string }
	json.Unmarshal([]byte(read(filepath.Join(dir, "package.json"))), &p)
	return p.Version
}

func jsonOf(s string) map[string]any {
	m := map[string]any{}
	json.Unmarshal([]byte(s), &m)
	return m
}

// env is this process's environment with the app's ports beside port.
func env(port int, all bool) []string {
	e := append(os.Environ(), "PORT="+strconv.Itoa(port))
	if all {
		e = append(e, "SYSLOG_PORT="+strconv.Itoa(port+10), "TRAP_PORT="+strconv.Itoa(port+11), "TFTP_PORT="+strconv.Itoa(port+12))
	}
	return e
}

func tempDir(t *testing.T, prefix string) string {
	base := os.Getenv("RUNNER_TEMP")
	if base == "" {
		base = os.TempDir()
	}
	dir, err := os.MkdirTemp(base, prefix)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func endRun() { exec.Command("taskkill", "/im", "sbs-run.exe", "/t", "/f").Run() }

func runCount() int {
	out, _ := exec.Command("tasklist", "/fi", "imagename eq sbs-run.exe", "/fo", "csv", "/nh").Output()
	return len(regexp.MustCompile(`(?i)"sbs-run\.exe"`).FindAll(out, -1))
}

func removeAll(dir string) {
	for i := 0; i < 5; i++ {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(time.Second)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// syncBuf is output read while the program still writes it.
type syncBuf struct {
	mu sync.Mutex
	b  []byte
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.b = append(s.b, p...)
	return len(p), nil
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.b)
}
