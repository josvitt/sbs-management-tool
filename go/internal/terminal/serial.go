package terminal

import (
	"errors"
	"log"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// ---- the console port ----
//
// A switch that will not answer on the network still answers on its
// console port. A serial port is exclusive, so the handles this process
// holds are tracked: a stale one is closed and the open tried again,
// rather than blaming the cable.

var BaudRates = []int{115200, 9600, 19200, 38400, 57600, 230400}

var (
	openMu    sync.Mutex
	openPorts = map[string]*consolePort{}
	busyRe    = regexp.MustCompile(`(?i)busy|unavailable|EBUSY|EAGAIN|Access denied|cannot open|No such file|in use|permission denied`)
)

// PortInfo is one port in the list.
type PortInfo struct {
	Path         string  `json:"path"`
	Label        string  `json:"label"`
	Manufacturer *string `json:"manufacturer"`
	SerialNumber *string `json:"serialNumber"`
}

// ListPorts is the ports the machine can see. A list
// that cannot be read is said so, with no ports.
func ListPorts() map[string]any {
	list, err := enumerator.GetDetailedPortsList()
	if err != nil {
		log.Printf("[serial] Could not list serial ports: %s", err.Error())
		return map[string]any{"available": true, "error": err.Error(), "ports": []PortInfo{}}
	}
	ports := []PortInfo{}
	for _, p := range list {
		label := p.Product
		if label == "" {
			label = p.Name
		}
		var sn *string
		if p.SerialNumber != "" {
			s := p.SerialNumber
			sn = &s
		}
		ports = append(ports, PortInfo{Path: p.Name, Label: label, SerialNumber: sn})
	}
	return map[string]any{"available": true, "ports": ports}
}

// consolePort is one open console.
type consolePort struct {
	path     string
	baudRate int
	port     serial.Port
	mu       sync.Mutex
	closed   bool
	done     chan struct{}
}

// Hooks are what a console tells its session.
type Hooks struct {
	OnOpen  func(path string, baudRate int)
	OnData  func(b []byte)
	OnError func(message string)
	OnClose func()
}

// release closes a handle this process still holds for path.
func release(path string) bool {
	openMu.Lock()
	held := openPorts[path]
	openMu.Unlock()
	if held == nil {
		return false
	}
	log.Printf("[serial] Releasing a port still held from a previous session: %s", path)
	held.Close()
	time.Sleep(250 * time.Millisecond) // the OS needs a moment before it hands it back
	return true
}

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		var f float64
		for _, c := range strings.TrimSpace(x) {
			if c < '0' || c > '9' {
				return 0
			}
			f = f*10 + float64(c-'0')
		}
		return f
	}
	return 0
}

func modeOf(opts map[string]any, baud int) *serial.Mode {
	m := &serial.Mode{BaudRate: baud, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit}
	if d := int(num(opts["dataBits"])); d > 0 {
		m.DataBits = d
	}
	switch v := opts["stopBits"].(type) {
	case float64:
		if v == 2 {
			m.StopBits = serial.TwoStopBits
		} else if v == 1.5 {
			m.StopBits = serial.OnePointFiveStopBits
		}
	case string:
		if v == "2" {
			m.StopBits = serial.TwoStopBits
		} else if v == "1.5" {
			m.StopBits = serial.OnePointFiveStopBits
		}
	}
	switch p, _ := opts["parity"].(string); p {
	case "even":
		m.Parity = serial.EvenParity
	case "odd":
		m.Parity = serial.OddParity
	case "mark":
		m.Parity = serial.MarkParity
	case "space":
		m.Parity = serial.SpaceParity
	}
	return m
}

var (
	comPortRe = regexp.MustCompile(`(?i)^(\\\\[.?]\\)?COM[0-9]{1,3}$`)
	devPathRe = regexp.MustCompile(`^/dev/[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
)

// isPortPath says whether path names a serial port on goos: COMn (or
// \\.\COMn) on Windows, a device under /dev elsewhere. The path comes from
// the page, and opening anything else, such as a \\server\share path that
// makes Windows sign in to another machine, is not what the console is for.
func isPortPath(goos, path string) bool {
	if goos == "windows" {
		return comPortRe.MatchString(path)
	}
	return devPathRe.MatchString(path) && !strings.Contains(path, "/../") && !strings.HasSuffix(path, "/..")
}

// Attach is one port opened and bridged to the hooks.
func Attach(opts map[string]any, hooks Hooks) (*consolePort, error) {
	path, _ := opts["path"].(string)
	path = strings.TrimSpace(path)
	baud := int(num(opts["baudRate"]))
	if baud == 0 {
		baud = 115200
	}
	if path == "" {
		return nil, errors.New("No serial port given.")
	}
	if !isPortPath(runtime.GOOS, path) {
		return nil, errors.New("Not a serial port: " + path + ". Choose a COM port (Windows) or a device under /dev.")
	}
	release(path)
	mode := modeOf(opts, baud)
	p, err := serial.Open(path, mode)
	if err != nil {
		busy := busyRe.MatchString(err.Error())
		log.Printf("[serial] Could not open the port: %s @ %d: %s (will retry: %v)", path, baud, err.Error(), busy)
		if !busy {
			return nil, err
		}
		release(path)
		time.Sleep(600 * time.Millisecond)
		if p, err = serial.Open(path, mode); err != nil {
			return nil, errors.New(err.Error() + " (retried once after releasing our own handle)")
		}
		log.Printf("[serial] Console port opened on retry: %s", path)
	}
	c := &consolePort{path: path, baudRate: baud, port: p, done: make(chan struct{})}
	openMu.Lock()
	openPorts[path] = c
	openMu.Unlock()
	log.Printf("[serial] Console port open: %s @ %d", path, baud)
	hooks.OnOpen(path, baud)
	c.Write("\r\n")
	go c.read(hooks)
	return c, nil
}

func (c *consolePort) read(hooks Hooks) {
	defer close(c.done)
	buf := make([]byte, 4096)
	for {
		n, err := c.port.Read(buf)
		if n > 0 {
			hooks.OnData(append([]byte(nil), buf[:n]...))
		}
		if err != nil {
			c.mu.Lock()
			ours := c.closed
			c.mu.Unlock()
			if !ours {
				log.Printf("[serial] Port error: %s: %s", c.path, err.Error())
				c.shut()
			}
			break
		}
	}
	openMu.Lock()
	if openPorts[c.path] == c {
		delete(openPorts, c.path)
	}
	openMu.Unlock()
	log.Printf("[serial] Console port closed: %s", c.path)
	hooks.OnClose()
}

// Write sends text to the port; a closed port takes nothing.
func (c *consolePort) Write(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		_, _ = c.port.Write([]byte(s))
	}
}

// shut drains and closes the port, once.
func (c *consolePort) shut() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	c.closed = true
	_ = c.port.Drain()
	_ = c.port.Close()
	return true
}

// Close closes the port and waits (1.5 s at most) for it to go.
func (c *consolePort) Close() {
	c.shut()
	select {
	case <-c.done:
	case <-time.After(1500 * time.Millisecond):
	}
}

// Describe is "path @ baud".
func (c *consolePort) Describe() string { return c.path + " @ " + itoa(c.baudRate) }
