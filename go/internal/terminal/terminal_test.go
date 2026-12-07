package terminal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

// fakeSwitch is an SSH server with a shell that answers like the switch's
// CLI: a prompt, "terminal datadump" taken quietly, "show version" a few
// lines and the prompt again, "exit" the end.
func fakeSwitch(t *testing.T) (port int, signer ssh.Signer) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ = ssh.NewSignerFromKey(priv)
	cfg := &ssh.ServerConfig{PasswordCallback: func(m ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if m.User() == "admin" && string(p) == "secret" {
			return nil, nil
		}
		return nil, io.EOF
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for nch := range chans {
					ch, creqs, _ := nch.Accept()
					go func() {
						for r := range creqs {
							_ = r.Reply(r.Type == "pty-req" || r.Type == "shell" || r.Type == "window-change", nil)
						}
					}()
					go func() {
						defer ch.Close()
						_, _ = io.WriteString(ch, "\r\nsw1#")
						buf := make([]byte, 1024)
						line := ""
						for {
							n, err := ch.Read(buf)
							if err != nil {
								return
							}
							line += string(buf[:n])
							for strings.Contains(line, "\n") {
								i := strings.Index(line, "\n")
								cmd := strings.TrimSpace(line[:i])
								line = line[i+1:]
								switch cmd {
								case "exit":
									_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{0}))
									return
								case "show version":
									_, _ = io.WriteString(ch, "show version\r\nActive-image: \x1b[1mimage1\x1b[0m\r\nVersion: 4.1.9.92\r\nsw1#")
								default:
									_, _ = io.WriteString(ch, cmd+"\r\nsw1#")
								}
							}
						}
					}()
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, signer
}

type client struct {
	t    *testing.T
	ws   *websocket.Conn
	seen []map[string]any
}

func dialHub(t *testing.T, h *Hub) *client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	return &client{t: t, ws: ws}
}

func (c *client) send(m map[string]any) {
	b, _ := json.Marshal(m)
	if err := c.ws.WriteMessage(websocket.TextMessage, b); err != nil {
		c.t.Fatal(err)
	}
}

// until reads frames until one of type typ arrives.
func (c *client) until(typ string) map[string]any {
	c.t.Helper()
	_ = c.ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		_, b, err := c.ws.ReadMessage()
		if err != nil {
			c.t.Fatalf("no %s frame (%v); saw %v", typ, err, c.seen)
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		c.seen = append(c.seen, m)
		if m["type"] == typ {
			return m
		}
	}
}

func TestSSHSessionAndCapture(t *testing.T) {
	port, signer := fakeSwitch(t)
	known := filepath.Join(t.TempDir(), "known-hosts.json")
	h := NewHub(known)
	c := dialHub(t, h)
	c.send(map[string]any{"type": "exec", "command": "show version"})
	if m := c.until("exec-error"); m["message"] != "No active session." {
		t.Fatalf("%v", m)
	}
	c.send(map[string]any{"type": "connect", "host": "127.0.0.1", "port": port, "username": "admin", "password": "secret", "cols": 80, "rows": 24})
	if m := c.until("status"); !strings.HasPrefix(m["message"].(string), "First connection: remembered host key SHA256:") {
		t.Fatalf("%v", m)
	}
	c.until("ready")
	if got := h.Sessions()["sessions"].([]map[string]any); len(got) != 1 || got[0]["kind"] != "ssh" {
		t.Fatalf("sessions %v", got)
	}
	b, _ := os.ReadFile(known)
	if !strings.Contains(string(b), ssh.FingerprintSHA256(signer.PublicKey())) || !strings.Contains(string(b), "127.0.0.1:"+strconv.Itoa(port)) {
		t.Fatalf("known hosts: %s", b)
	}
	c.send(map[string]any{"type": "resize", "cols": 120, "rows": 40})
	c.send(map[string]any{"type": "exec", "command": "show version", "idleMs": 1000, "keepOpen": true})
	c.until("exec-started")
	done := c.until("exec-done")
	text, _ := done["text"].(string)
	if done["reason"] != "prompt returned" || !strings.Contains(text, "Active-image: image1") || strings.Contains(text, "\x1b") {
		t.Fatalf("%v", done)
	}
	if done["bytes"].(float64) != float64(len(text)) {
		t.Fatalf("bytes %v for %d", done["bytes"], len(text))
	}
	c.send(map[string]any{"type": "disconnect"})
	if m := c.until("ended"); m["message"] == "" {
		t.Fatalf("%v", m)
	}
}

func TestSSHRefusals(t *testing.T) {
	port, _ := fakeSwitch(t)
	known := filepath.Join(t.TempDir(), "known-hosts.json")
	// A different key remembered for the switch: refused, and the page told.
	other := "SHA256:" + strings.Repeat("A", 43)
	_ = os.WriteFile(known, []byte(`{"127.0.0.1:`+strconv.Itoa(port)+`":{"fingerprint":"`+other+`","firstSeen":"2026-01-01T00:00:00.000Z"}}`), 0o600)
	h := NewHub(known)
	c := dialHub(t, h)
	c.send(map[string]any{"type": "connect", "host": "127.0.0.1", "port": port, "username": "admin", "password": "secret"})
	m := c.until("hostkey-changed")
	if m["expected"] != other || !strings.HasPrefix(m["fingerprint"].(string), "SHA256:") || m["port"].(float64) != float64(port) {
		t.Fatalf("%v", m)
	}
	if e := c.until("ended"); !strings.Contains(e["message"].(string), "host key has changed") {
		t.Fatalf("%v", e)
	}

	// A wrong password.
	_ = os.Remove(known)
	c = dialHub(t, h)
	c.send(map[string]any{"type": "connect", "host": "127.0.0.1", "port": port, "username": "admin", "password": "nope"})
	if e := c.until("error"); e["message"] != "SSH error: All configured authentication methods failed" {
		t.Fatalf("%v", e)
	}
	c.until("ended")

	// Missing fields.
	c = dialHub(t, h)
	c.send(map[string]any{"type": "connect", "host": "127.0.0.1"})
	if e := c.until("error"); e["message"] != "Host, username, and password are required." {
		t.Fatalf("%v", e)
	}
	if e := c.until("ended"); e["message"] != "Connection rejected: missing fields." {
		t.Fatalf("%v", e)
	}

	// A console on a port that is not there.
	c = dialHub(t, h)
	c.send(map[string]any{"type": "serial-connect", "path": "/dev/not-there-sbs", "baudRate": 115200})
	if e := c.until("ssh-error"); e["message"] == "" {
		t.Fatalf("%v", e)
	}
}

func TestStripAnsiAndControls(t *testing.T) {
	in := "\x1b[1mbold\x1b[0m \x1b]0;title\x07ab\bc\x1bZ\x07"
	if got := StripAnsiAndControls(in); got != "bold ac" {
		t.Fatalf("%q", got)
	}
}

func TestDecoderHoldsASplitCharacter(t *testing.T) {
	var d decoder
	b := []byte("é€")
	if got := d.text(b[:3]); got != "é" {
		t.Fatalf("%q", got)
	}
	if got := d.text(b[3:]); got != "€" {
		t.Fatalf("%q", got)
	}
}

// A message past maxMessageBytes closes the socket instead of being read
// into memory; an ordinary message on another socket is still answered.
func TestOversizedMessageClosesSocket(t *testing.T) {
	h := NewHub(filepath.Join(t.TempDir(), "known-hosts.json"))
	c := dialHub(t, h)
	big := make([]byte, maxMessageBytes+1)
	for i := range big {
		big[i] = ' '
	}
	_ = c.ws.WriteMessage(websocket.TextMessage, big)
	_ = c.ws.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		if _, _, err := c.ws.ReadMessage(); err != nil {
			var ce *websocket.CloseError
			if errors.As(err, &ce) && ce.Code != websocket.CloseMessageTooBig {
				t.Fatalf("closed with %d, want %d", ce.Code, websocket.CloseMessageTooBig)
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				t.Fatal("the socket stayed open")
			}
			break
		}
	}
	ok := dialHub(t, h)
	ok.send(map[string]any{"type": "disconnect"})
	ok.until("ended")
}
