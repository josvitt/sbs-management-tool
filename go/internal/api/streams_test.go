package api

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/streams"
)

func freeUDP(t *testing.T) int {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).Port
}

func TestStreamRoutes(t *testing.T) {
	dir := t.TempDir()
	syslogPort, trapPort := freeUDP(t), freeUDP(t)
	t.Setenv("SYSLOG_PORT", strconv.Itoa(syslogPort))
	t.Setenv("TRAP_PORT", strconv.Itoa(trapPort))
	s := New(dir)
	s.StartReceivers()
	defer s.StopReceivers()

	var st streams.SyslogStatus
	w := call(s, "GET", "/api/syslog/status", "", nil)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &st) != nil || !st.Listening || st.Port == nil || *st.Port != syslogPort {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w = call(s, "GET", "/api/traps/status", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"listening":true`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for _, p := range []string{"/api/syslog/messages", "/api/traps/messages"} {
		if w := call(s, "POST", p, "", map[string]any{}); w.Code != 400 || !strings.Contains(w.Body.String(), "host is required.") {
			t.Fatalf("%s: %d %s", p, w.Code, w.Body)
		}
	}
	if w := call(s, "POST", "/api/syslog/configure", "", map[string]any{}); w.Code != 400 {
		t.Fatalf("configure without a target: %d", w.Code)
	}
	for _, sev := range []any{"informational", 8, -1, 2.5} {
		body := map[string]any{"target": map[string]any{"host": "192.0.2.10"}, "severity": sev}
		if w := call(s, "POST", "/api/syslog/configure", "", body); w.Code != 400 || !strings.Contains(w.Body.String(), "0 (emergency) to 7") {
			t.Fatalf("severity %v: %d %s", sev, w.Code, w.Body)
		}
	}

	// The live stream, over a real connection: a message sent to the
	// receiver arrives as an event.
	hs := httptest.NewServer(s)
	defer hs.Close()
	req, _ := http.NewRequest("GET", hs.URL+"/api/syslog/stream?host=127.0.0.1", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	lines := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	if l := <-lines; l != "retry: 3000" {
		t.Fatalf("first line %q", l)
	}
	c, err := net.Dial("udp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(syslogPort)))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, _ = c.Write([]byte("<190>Dec  6 10:00:00 sw %LINK-I-Up: gi1/0/1"))
	deadline := time.After(3 * time.Second)
	for {
		select {
		case l := <-lines:
			if !strings.HasPrefix(l, "data: ") {
				continue
			}
			var ev struct {
				Message streams.Entry
				Total   int
			}
			if err := json.Unmarshal([]byte(l[6:]), &ev); err != nil || ev.Total != 1 || *ev.Message.Mnemonic != "LINK-I-Up" {
				t.Fatalf("event %q", l)
			}
			goto arrived
		case <-deadline:
			t.Fatal("no event")
		}
	}
arrived:
	w = call(s, "POST", "/api/syslog/messages", "", map[string]any{"host": "127.0.0.1"})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"matched":1`) || !strings.Contains(w.Body.String(), `"receiver":`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	// Kept on disk too.
	time.Sleep(50 * time.Millisecond)
	b, err := os.ReadFile(filepath.Join(dir, "logs", "syslog", "127.0.0.1.log"))
	if err != nil || !strings.Contains(string(b), `"mnemonic":"LINK-I-Up"`) {
		t.Fatalf("stored: %v %s", err, b)
	}
}
