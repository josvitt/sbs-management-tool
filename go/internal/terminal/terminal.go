// Package terminal is the SSH and serial-console terminals over the
// WebSocket (routes/terminal.js, serial.js): one socket per browser tab,
// carrying one session, SSH or console, and the show tech-support capture
// run in it.
package terminal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/josvitt/sbs-management-tool/go/internal/sshhost"
)

func itoa(n int) string { return strconv.Itoa(n) }

// Live is one session this app holds (GET /api/sessions).
type Live struct {
	ID        int
	Kind      string
	Target    string
	Since     string
	started   time.Time
	Capturing bool
}

// Hub is every terminal socket of one server.
type Hub struct {
	KnownHosts string
	// Resolve fills in a saved switch's SSH password (credentials.js
	// resolveSsh); nil leaves the message as it came.
	Resolve func(msg map[string]any) map[string]any

	mu      sync.Mutex
	counter int
	live    map[int]*Live
}

// NewHub is a hub using the known-hosts file given.
func NewHub(knownHosts string) *Hub { return &Hub{KnownHosts: knownHosts, live: map[int]*Live{}} }

// Sessions is GET /api/sessions's answer.
func (h *Hub) Sessions() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	out := []map[string]any{}
	ids := make([]int, 0, len(h.live))
	for id := range h.live {
		ids = append(ids, id)
	}
	sortInts(ids)
	for _, id := range ids {
		x := h.live[id]
		out = append(out, map[string]any{"id": x.ID, "kind": x.Kind, "target": x.Target, "since": x.Since,
			"seconds": int(now.Sub(x.started).Seconds() + 0.5), "capturing": x.Capturing})
	}
	return map[string]any{"sessions": out}
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

func (h *Hub) setLive(id int, kind, target string) {
	h.mu.Lock()
	h.live[id] = &Live{ID: id, Kind: kind, Target: target, Since: iso(time.Now()), started: time.Now()}
	h.mu.Unlock()
}

func (h *Hub) dropLive(id int) {
	h.mu.Lock()
	delete(h.live, id)
	h.mu.Unlock()
}

func (h *Hub) setCapturing(id int, on bool) {
	h.mu.Lock()
	if x := h.live[id]; x != nil {
		x.Capturing = on
	}
	h.mu.Unlock()
}

func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// IsUpgrade says whether a request asks for a WebSocket.
func IsUpgrade(r *http.Request) bool { return websocket.IsWebSocketUpgrade(r) }

// The request guard has already run (request-guard.js verifyClient): the
// Host is one of this server's names and any Origin is this server.
var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

// maxMessageBytes is the largest message a browser tab may send.
const maxMessageBytes = 16 << 20

// idleLimit is SESSION_IDLE_MS, five minutes by default.
func idleLimit() time.Duration {
	if n, err := strconv.Atoi(os.Getenv("SESSION_IDLE_MS")); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return 5 * time.Minute
}

// ServeHTTP takes one browser tab's socket.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	h.mu.Lock()
	h.counter++
	id := h.counter
	h.mu.Unlock()
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	log.Printf("[ws] Browser tab connected [#%d]: %s", id, ip)
	// One browser message is a keystroke, a paste or a command: 16 MiB is
	// far past any of them, and stops one message from filling memory.
	ws.SetReadLimit(maxMessageBytes)
	c := &conn{hub: h, id: id, ws: ws, idleMs: idleLimit()}
	c.run()
}

// conn is one socket and the session on it.
type conn struct {
	hub    *Hub
	id     int
	ws     *websocket.Conn
	wmu    sync.Mutex
	idleMs time.Duration

	mu            sync.Mutex
	client        *ssh.Client
	session       *ssh.Session
	stdin         io.WriteCloser
	console       *consolePort
	target        string
	endedNotified bool
	capture       *capture
	idleTimer     *time.Timer
	closing       bool
	gone          bool
	dialing       bool
}

func (c *conn) send(v map[string]any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_ = c.ws.WriteMessage(websocket.TextMessage, b)
}

func (c *conn) closeSocket(after time.Duration) {
	time.AfterFunc(after, func() {
		c.wmu.Lock()
		_ = c.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
		c.wmu.Unlock()
		_ = c.ws.Close()
	})
}

// notifyEnded sends "the session is over" once per attempt, however it
// ended, and closes the socket: the page opens a new one for the next.
func (c *conn) notifyEnded(message string) {
	c.hub.dropLive(c.id)
	c.mu.Lock()
	if c.endedNotified {
		c.mu.Unlock()
		return
	}
	c.endedNotified = true
	c.mu.Unlock()
	c.send(map[string]any{"type": "ended", "message": message})
	c.closeSocket(0)
}

// promptAtEnd is a device prompt at the very end of the output.
var promptAtEnd = regexp.MustCompile(`(?:^|\n)\s*\S[\w.\-]*(?:\([^)]*\))?\s*[#>]\s*$`)

var (
	ansiCSI = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
	ansiOSC = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	ansiEsc = regexp.MustCompile(`\x1b.`)
)

// StripAnsiAndControls is routes/terminal.js stripAnsiAndControls: the
// escape sequences out, and a backspace taking the character before it.
func StripAnsiAndControls(s string) string {
	if s == "" {
		return s
	}
	s = ansiCSI.ReplaceAllString(s, "")
	s = ansiOSC.ReplaceAllString(s, "")
	s = ansiEsc.ReplaceAllString(s, "")
	s = strings.NewReplacer("\x1b", "", "\x07", "").Replace(s)
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '\b' {
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// jsLen is a string's length as JavaScript counts it (UTF-16 units).
func jsLen(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// lastRunes is the last n characters of s.
func lastRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return string(r)
}

// capture is a running show tech-support collection.
type capture struct {
	command  string
	keepOpen bool
	buffer   strings.Builder
	started  time.Time
	idleMs   time.Duration
	idle     *time.Timer
	hard     *time.Timer
	progress *time.Ticker
	stop     chan struct{}
}

// decoder turns a byte stream into text, holding a character split
// between two reads until the rest of it comes.
type decoder struct{ carry []byte }

func (d *decoder) text(b []byte) string {
	b = append(d.carry, b...)
	d.carry = nil
	cut := len(b)
	for i := len(b) - 1; i >= 0 && i >= len(b)-3; i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				cut = i
			}
			break
		}
	}
	d.carry = append([]byte(nil), b[cut:]...)
	return strings.ToValidUTF8(string(b[:cut]), "�")
}

func (c *conn) onOutput(text string) {
	if text == "" {
		return
	}
	c.send(map[string]any{"type": "data", "data": text})
	c.feedCapture(text)
}

func (c *conn) feedCapture(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := c.capture
	if cp == nil {
		return
	}
	cp.buffer.WriteString(text)
	if cp.idle != nil {
		cp.idle.Stop()
	}
	cp.idle = time.AfterFunc(cp.idleMs, func() {
		c.mu.Lock()
		if c.capture != cp {
			c.mu.Unlock()
			return
		}
		tail := lastRunes(StripAnsiAndControls(cp.buffer.String()), 400)
		c.mu.Unlock()
		// Quiet plus a prompt means done; quiet alone too, but said so.
		if promptAtEnd.MatchString(tail) {
			c.finishCapture(cp, "prompt returned")
		} else {
			c.finishCapture(cp, "output went idle")
		}
	})
}

func (c *conn) finishCapture(cp *capture, reason string) {
	c.mu.Lock()
	if c.capture != cp || cp == nil {
		c.mu.Unlock()
		return
	}
	c.capture = nil
	cp.stopTimers()
	text := StripAnsiAndControls(cp.buffer.String())
	console := c.console
	target := c.target
	c.mu.Unlock()
	secs := int(time.Since(cp.started).Seconds() + 0.5)
	log.Printf("[exec] Capture finished [#%d]: %s, %s, %d bytes, %d s", c.id, target, reason, jsLen(text), secs)
	c.send(map[string]any{"type": "exec-done", "command": cp.command, "reason": reason, "text": text, "bytes": jsLen(text), "seconds": secs})
	c.hub.setCapturing(c.id, false)
	if cp.keepOpen {
		return
	}
	if console != nil {
		// A console is a physical port someone else may want: hand it back.
		log.Printf("[serial] Closing console after capture [#%d]: %s", c.id, console.Describe())
		c.mu.Lock()
		c.console = nil
		c.mu.Unlock()
		console.Close()
		c.send(map[string]any{"type": "ended", "message": "Console closed after the capture finished."})
		return
	}
	log.Printf("[ssh] Closing session after capture [#%d]: %s", c.id, target)
	c.closeGracefully("Session closed after the capture finished.")
}

func (cp *capture) stopTimers() {
	if cp.idle != nil {
		cp.idle.Stop()
	}
	if cp.hard != nil {
		cp.hard.Stop()
	}
	if cp.progress != nil {
		cp.progress.Stop()
		close(cp.stop)
	}
}

// writeToSession writes to whichever transport the tab uses.
func (c *conn) writeToSession(text string) bool {
	c.mu.Lock()
	console, stdin := c.console, c.stdin
	c.mu.Unlock()
	if console != nil {
		console.Write(text)
		return true
	}
	if stdin != nil {
		_, _ = io.WriteString(stdin, text)
		return true
	}
	return false
}

// forConsole: a terminal sends DEL for Backspace; the console line erases
// on BS, and the Catalyst CLI accepts both.
func forConsole(s string) string { return strings.ReplaceAll(s, "\x7f", "\b") }

func (c *conn) resetIdle() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetIdleLocked()
}

func (c *conn) resetIdleLocked() {
	if c.idleTimer != nil {
		c.idleTimer.Stop()
	}
	if c.client == nil && c.console == nil {
		return
	}
	c.idleTimer = time.AfterFunc(c.idleMs, c.idleFired)
}

func (c *conn) idleFired() {
	c.mu.Lock()
	if c.capture != nil {
		c.resetIdleLocked() // still working
		c.mu.Unlock()
		return
	}
	console := c.console
	target := c.target
	c.console = nil
	c.mu.Unlock()
	idle := fmt.Sprintf("%d s", int(c.idleMs.Seconds()+0.5))
	if c.idleMs >= time.Minute {
		idle = fmt.Sprintf("%d min", int(c.idleMs.Minutes()+0.5))
	}
	log.Printf("[ws] Session idle, closing [#%d]: %s, %s", c.id, target, idle)
	c.send(map[string]any{"type": "status", "message": "closing after 5 minutes with no activity"})
	if console != nil {
		console.Close()
		c.send(map[string]any{"type": "ended", "message": "Console closed after 5 minutes idle."})
		return
	}
	c.closeGracefully("Session closed after 5 minutes idle.")
}

func (c *conn) stopIdle() {
	c.mu.Lock()
	if c.idleTimer != nil {
		c.idleTimer.Stop()
		c.idleTimer = nil
	}
	c.mu.Unlock()
}

// closeGracefully ends the session as a person would: "exit", a moment for
// the switch to close its side, then the connection.
func (c *conn) closeGracefully(reason string) {
	c.mu.Lock()
	if c.closing {
		c.mu.Unlock()
		return
	}
	c.closing = true
	client, stdin, session := c.client, c.stdin, c.session
	c.mu.Unlock()
	if client == nil {
		c.notifyEnded(reason)
		return
	}
	if stdin != nil {
		_, _ = io.WriteString(stdin, "exit\n")
	}
	time.AfterFunc(400*time.Millisecond, func() {
		if session != nil {
			_ = session.Close()
		}
		_ = client.Close()
	})
}

func (c *conn) run() {
	defer c.closed()
	for {
		_, raw, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		var msg map[string]any
		if err := json.Unmarshal(raw, &msg); err != nil || msg == nil {
			if err == nil {
				err = errors.New("not an object")
			}
			log.Printf("[ws] Malformed message from browser [#%d]: %s", c.id, err.Error())
			continue
		}
		c.handle(msg)
	}
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (c *conn) handle(msg map[string]any) {
	switch t, _ := msg["type"].(string); t {
	case "connect":
		c.connectSSH(msg)
	case "input":
		c.resetIdle()
		c.mu.Lock()
		console, stdin := c.console, c.stdin
		c.mu.Unlock()
		if console != nil {
			console.Write(forConsole(str(msg["data"])))
		} else if stdin != nil {
			_, _ = io.WriteString(stdin, str(msg["data"]))
		}
	case "exec":
		c.exec(msg)
	case "exec-cancel":
		c.mu.Lock()
		cp := c.capture
		c.mu.Unlock()
		if cp != nil {
			c.finishCapture(cp, "cancelled")
		}
	case "resize":
		c.mu.Lock()
		session := c.session
		c.mu.Unlock()
		if session != nil {
			_ = session.WindowChange(int(num(msg["rows"])), int(num(msg["cols"])))
		}
	case "disconnect":
		c.mu.Lock()
		console, target := c.console, c.target
		c.console = nil
		c.mu.Unlock()
		if console != nil {
			log.Printf("[serial] Console disconnect requested [#%d]: %s", c.id, console.Describe())
			console.Close()
			return
		}
		log.Printf("[ssh] Disconnect requested by browser [#%d]: %s", c.id, target)
		c.closeGracefully("Disconnected.")
	case "serial-connect":
		c.serialConnect(msg)
	case "client-error":
		m := str(msg["message"])
		if m == "" {
			m = "Unspecified client error"
		}
		meta, _ := json.Marshal(msg["meta"])
		log.Printf("[client] %s %s", m, meta)
	}
}

func (c *conn) sessionOpen() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.console != nil || c.stdin != nil
}

func (c *conn) exec(msg map[string]any) {
	if !c.sessionOpen() {
		c.send(map[string]any{"type": "exec-error", "message": "No active session."})
		return
	}
	c.mu.Lock()
	busy := c.capture != nil
	c.mu.Unlock()
	if busy {
		c.send(map[string]any{"type": "exec-error", "message": "A collection is already running."})
		return
	}
	command := strings.TrimSpace(str(msg["command"]))
	if command == "" {
		c.send(map[string]any{"type": "exec-error", "message": "No command given."})
		return
	}
	clampMs := func(v any, dflt, lo, hi float64) time.Duration {
		n := num(v)
		if n == 0 {
			n = dflt
		}
		if n < lo {
			n = lo
		}
		if n > hi {
			n = hi
		}
		return time.Duration(n) * time.Millisecond
	}
	idleMs := clampMs(msg["idleMs"], 4000, 1000, 60000)
	maxMs := clampMs(msg["maxMs"], 600000, 10000, 30*60000)
	keep, _ := msg["keepOpen"].(bool)
	c.mu.Lock()
	target := c.target
	cp := &capture{command: command, keepOpen: keep, started: time.Now(), idleMs: idleMs, stop: make(chan struct{})}
	c.capture = cp
	c.mu.Unlock()
	log.Printf("[exec] Starting capture [#%d]: %s %q, idle %v, at most %v", c.id, target, command, idleMs, maxMs)
	c.hub.setCapturing(c.id, true)
	c.resetIdle()
	cp.hard = time.AfterFunc(maxMs, func() { c.finishCapture(cp, "time limit reached") })
	cp.progress = time.NewTicker(time.Second)
	go func() {
		for {
			select {
			case <-cp.stop:
				return
			case <-cp.progress.C:
				c.mu.Lock()
				if c.capture != cp {
					c.mu.Unlock()
					return
				}
				n := jsLen(cp.buffer.String())
				c.mu.Unlock()
				c.send(map[string]any{"type": "exec-progress", "bytes": n, "seconds": int(time.Since(cp.started).Seconds() + 0.5)})
			}
		}
	}()
	c.send(map[string]any{"type": "exec-started", "command": command})
	// Paging off first, or the capture stalls on a "More:" prompt.
	c.writeToSession("terminal datadump\n")
	time.AfterFunc(400*time.Millisecond, func() {
		c.mu.Lock()
		still := c.capture == cp
		c.mu.Unlock()
		if still {
			c.writeToSession(command + "\n")
		}
	})
}

func (c *conn) connectSSH(msg map[string]any) {
	c.mu.Lock()
	if c.console != nil || c.client != nil || c.dialing {
		c.mu.Unlock()
		c.send(map[string]any{"type": "error", "message": "This tab already has a session open."})
		return
	}
	c.mu.Unlock()
	if c.hub.Resolve != nil {
		msg = c.hub.Resolve(msg)
	}
	host := strings.TrimSpace(str(msg["host"]))
	port := int(num(msg["port"]))
	user := str(msg["username"])
	password := str(msg["password"])
	cols, rows := int(num(msg["cols"])), int(num(msg["rows"]))
	if cols == 0 {
		cols = 100
	}
	if rows == 0 {
		rows = 30
	}
	c.mu.Lock()
	c.target = host
	c.endedNotified = false
	c.mu.Unlock()
	if host == "" || user == "" || password == "" {
		log.Printf("[ssh] Rejected connect attempt [#%d]: missing fields: host %q, user %q", c.id, host, user)
		c.send(map[string]any{"type": "error", "message": "Host, username, and password are required."})
		c.notifyEnded("Connection rejected: missing fields.")
		return
	}
	if port == 0 {
		port = 22
	}
	log.Printf("[ssh] Connect attempt [#%d]: %s port %d, user %s", c.id, host, port, user)
	// A second connect is refused while this one dials.
	c.mu.Lock()
	c.dialing = true
	c.mu.Unlock()
	go c.dial(host, port, user, password, cols, rows)
}

// sshError is ssh2's wording where the page shows it: a refused password
// reads as it did.
func sshError(err error) string {
	s := err.Error()
	if strings.Contains(s, "unable to authenticate") {
		return "All configured authentication methods failed"
	}
	s = strings.TrimPrefix(s, "ssh: handshake failed: ")
	s = strings.TrimPrefix(s, "ssh: ")
	return s
}

func (c *conn) dial(host string, port int, user, password string, cols, rows int) {
	var changed map[string]any
	hostKey := func(_ string, _ net.Addr, key ssh.PublicKey) error {
		result, fp, expected := sshhost.Check(c.hub.KnownHosts, host, port, key)
		switch result {
		case "new":
			log.Printf("[ssh] Remembered a new SSH host key [#%d]: %s port %d, %s", c.id, host, port, fp)
			c.send(map[string]any{"type": "status", "message": "First connection: remembered host key " + fp})
		case "changed":
			changed = map[string]any{"fingerprint": fp, "expected": expected}
			log.Printf("[ssh] SSH host key CHANGED; connection refused [#%d]: %s port %d, expected %s, presented %s", c.id, host, port, expected, fp)
			return errors.New("host key changed")
		}
		return nil
	}
	fail := func(err error) {
		c.mu.Lock()
		c.dialing = false
		c.mu.Unlock()
		if changed != nil {
			c.send(map[string]any{"type": "hostkey-changed", "host": host, "port": port, "fingerprint": changed["fingerprint"], "expected": changed["expected"]})
			c.notifyEnded("Connection refused: the switch's SSH host key has changed. Open Settings to review it.")
			return
		}
		log.Printf("[ssh] SSH error [#%d]: %s: %s", c.id, host, err.Error())
		c.send(map[string]any{"type": "error", "message": "SSH error: " + sshError(err)})
		c.notifyEnded("Session ended due to an error.")
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	cfg := sshhost.ClientConfig(user, password, hostKey, 15*time.Second)
	raw, err := net.DialTimeout("tcp", addr, 15*time.Second)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			err = errors.New("Timed out while waiting for handshake")
		}
		fail(err)
		return
	}
	_ = raw.SetDeadline(time.Now().Add(15 * time.Second))
	sc, chans, reqs, err := ssh.NewClientConn(raw, addr, cfg)
	if err != nil {
		_ = raw.Close()
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			err = errors.New("Timed out while waiting for handshake")
		}
		fail(err)
		return
	}
	_ = raw.SetDeadline(time.Time{})
	client := ssh.NewClient(sc, chans, reqs)
	c.mu.Lock()
	gone := c.gone || c.closing
	c.client = client
	c.dialing = false
	c.mu.Unlock()
	if gone { // the tab closed, or the page disconnected, while this dialled
		_ = client.Close()
		return
	}
	log.Printf("[ssh] SSH session established [#%d]: %s", c.id, host)
	c.send(map[string]any{"type": "status", "message": "Connected to " + host + ". Starting shell..."})
	go func() {
		_ = client.Wait()
		log.Printf("[ssh] SSH connection ended [#%d]: %s", c.id, host)
		c.notifyEnded("Connection ended.")
	}()

	session, err := client.NewSession()
	var stdin io.WriteCloser
	var stdout, stderr io.Reader
	if err == nil {
		stdin, _ = session.StdinPipe()
		stdout, _ = session.StdoutPipe()
		stderr, _ = session.StderrPipe()
		err = session.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{})
		if err == nil {
			err = session.Shell()
		}
	}
	if err != nil {
		log.Printf("[ssh] Shell open failed [#%d]: %s: %s", c.id, host, err.Error())
		c.send(map[string]any{"type": "error", "message": "Shell error: " + sshError(err)})
		c.notifyEnded("Shell could not be opened.")
		_ = client.Close()
		return
	}
	c.mu.Lock()
	c.session, c.stdin = session, stdin
	c.mu.Unlock()
	c.hub.setLive(c.id, "ssh", host)
	c.send(map[string]any{"type": "ready", "message": "Shell ready."})
	c.resetIdle()

	var wg sync.WaitGroup
	pump := func(r io.Reader) {
		defer wg.Done()
		var d decoder
		buf := make([]byte, 32*1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				c.onOutput(d.text(buf[:n]))
			}
			if err != nil {
				return
			}
		}
	}
	wg.Add(2)
	go pump(stdout)
	go pump(stderr)
	_ = session.Wait()
	wg.Wait()
	log.Printf("[ssh] Shell closed by remote host [#%d]: %s", c.id, host)
	c.notifyEnded("Session closed by remote host.")
	_ = client.Close()
}

func (c *conn) serialConnect(msg map[string]any) {
	c.resetIdle()
	c.mu.Lock()
	if c.console != nil || c.client != nil || c.dialing {
		c.mu.Unlock()
		c.send(map[string]any{"type": "ssh-error", "message": "This tab already has a session open."})
		return
	}
	c.target = "console " + str(msg["path"])
	c.mu.Unlock()
	var d decoder
	cp, err := Attach(msg, Hooks{
		OnOpen: func(path string, baud int) {
			at := path + " @ " + itoa(baud)
			c.hub.setLive(c.id, "console", at)
			c.send(map[string]any{"type": "ready", "host": at})
		},
		OnData: func(b []byte) { c.onOutput(d.text(b)) },
		OnClose: func() {
			c.mu.Lock()
			c.console = nil
			target := c.target
			c.mu.Unlock()
			c.hub.dropLive(c.id)
			c.send(map[string]any{"type": "ended", "message": "Console closed."})
			log.Printf("[serial] Console ended; closing the session [#%d]: %s", c.id, target)
			c.closeSocket(50 * time.Millisecond)
		},
	})
	if err != nil {
		log.Printf("[serial] Console attach failed [#%d]: %s", c.id, err.Error())
		c.send(map[string]any{"type": "ssh-error", "message": err.Error()})
		// A console that cannot be opened is not a session.
		c.closeSocket(50 * time.Millisecond)
		return
	}
	c.mu.Lock()
	gone := c.gone
	c.console = cp
	c.mu.Unlock()
	if gone {
		cp.Close()
		return
	}
	c.resetIdle()
}

// closed is the socket gone: the session goes with it, and a console port
// is released for the next attempt.
func (c *conn) closed() {
	c.hub.dropLive(c.id)
	c.mu.Lock()
	c.gone = true
	target := c.target
	if cp := c.capture; cp != nil {
		cp.stopTimers()
		c.capture = nil
	}
	console, client := c.console, c.client
	c.console = nil
	c.mu.Unlock()
	log.Printf("[ws] Browser tab disconnected [#%d]: %s", c.id, target)
	c.stopIdle()
	if console != nil {
		console.Close()
	}
	if client != nil {
		_ = client.Close()
	}
	_ = c.ws.Close()
}
