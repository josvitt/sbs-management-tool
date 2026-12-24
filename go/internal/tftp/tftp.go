// Package tftp is tftp.js: the app's own TFTP server, for moving a file to
// or from a switch with no external server.
//
// Writes (WRQ): a switch copies its configuration or a capture to the app,
// accepted only under a name the app is waiting for (Expect). Reads (RRQ):
// a switch copies a file from the app (a configuration to restore, a
// firmware image), only one the app offered (Offer), under a name that
// expires. Received files are held in memory, never written to disk.
package tftp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	opRRQ   = 1
	opWRQ   = 2
	opDATA  = 3
	opACK   = 4
	opERROR = 5
	opOACK  = 6

	// DefaultPort is TFTP's port.
	DefaultPort = 69
	block       = 512
)

var (
	transferTimeout = 60 * time.Second // without a new block
	readResend      = 2 * time.Second
	readRetries     = 6
	completedTTL    = 2 * time.Minute
	linger          = 5 * time.Second
	maxFileBytes    = envInt("TFTP_MAX_BYTES", 256*1024*1024)
	maxTransfers    = envInt("TFTP_MAX_TRANSFERS", 16)
	pathPart        = regexp.MustCompile(`^.*[\\/]`)
)

func envInt(name string, def int) int {
	if n, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil && n != 0 && !math.IsNaN(n) {
		return int(n)
	}
	return def
}

type opts struct {
	keys []string
	vals map[string]string
}

func (o *opts) set(k, v string) {
	if o.vals == nil {
		o.vals = map[string]string{}
	}
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

type transfer struct {
	read    bool
	name    string
	from    string
	addr    *net.UDPAddr
	blksize int
	oack    *opts
	done    bool
	timer   *time.Timer
	linger  *time.Timer
	// a write
	chunks [][]byte
	bytes  int
	block  int
	// a read
	buf   []byte
	n     int
	last  int
	tries int
}

type offer struct {
	buf    []byte
	served []chan Served
	sentTo string
	timer  *time.Timer
}

// Served is a whole offered file read by a client.
type Served struct {
	Bytes int
	To    string
}

type received struct {
	buf   []byte
	timer *time.Timer
}

// Server is the TFTP server (one per app).
type Server struct {
	mu        sync.Mutex
	conn      *net.UDPConn
	port      int
	transfers map[string]*transfer
	offers    map[string]*offer
	completed map[string]*received
	waiters   map[string][]chan []byte
}

// New is a server not yet listening.
func New() *Server {
	return &Server{transfers: map[string]*transfer{}, offers: map[string]*offer{}, completed: map[string]*received{}, waiters: map[string][]chan []byte{}}
}

// Start listens (once): 0 asks for any free port, -1 is DefaultPort.
// Answers the port in use.
func (s *Server) Start(port int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		return s.port, nil
	}
	if port < 0 {
		port = DefaultPort
	}
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		log.Printf("[tftp] Socket error: %s", err.Error())
		return 0, nodeError(err, port)
	}
	s.conn = c
	s.port = c.LocalAddr().(*net.UDPAddr).Port
	log.Printf("[tftp] TFTP receiver listening: port %d", s.port)
	go s.serve(c)
	return s.port, nil
}

// nodeError is a bind failure as Node's dgram words it.
func nodeError(err error, port int) error {
	t := err.Error()
	switch {
	case strings.Contains(t, "address already in use"):
		return fmt.Errorf("bind EADDRINUSE 0.0.0.0:%d", port)
	case strings.Contains(t, "permission denied"):
		return fmt.Errorf("bind EACCES 0.0.0.0:%d", port)
	}
	return err
}

func (s *Server) serve(c *net.UDPConn) {
	buf := make([]byte, 65536)
	for {
		n, addr, err := c.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		msg := append([]byte(nil), buf[:n]...)
		func() {
			defer func() {
				if e := recover(); e != nil {
					log.Printf("[tftp] Failed handling packet: %v", e)
				}
			}()
			s.mu.Lock()
			defer s.mu.Unlock()
			s.onMessage(msg, addr)
		}()
	}
}

// Close stops listening (tests).
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		s.conn.Close()
		s.conn = nil
	}
}

func cstr(b []byte, off int) (string, int) {
	end := off
	for end < len(b) && b[end] != 0 {
		end++
	}
	if off > len(b) {
		return "", end + 1
	}
	return string(b[off:end]), end + 1
}

func (s *Server) send(addr *net.UDPAddr, pkt []byte) {
	if s.conn != nil {
		_, _ = s.conn.WriteToUDP(pkt, addr)
	}
}

func (s *Server) sendError(addr *net.UDPAddr, code int, msg string) {
	pkt := make([]byte, 4, 5+len(msg))
	binary.BigEndian.PutUint16(pkt, opERROR)
	binary.BigEndian.PutUint16(pkt[2:], uint16(code))
	pkt = append(append(pkt, msg...), 0)
	s.send(addr, pkt)
}

func (s *Server) sendOack(addr *net.UDPAddr, o *opts) {
	pkt := []byte{0, opOACK}
	for _, k := range o.keys {
		pkt = append(append(append(append(pkt, k...), 0), o.vals[k]...), 0)
	}
	s.send(addr, pkt)
}

func (s *Server) sendAck(addr *net.UDPAddr, blk int) {
	pkt := make([]byte, 4)
	binary.BigEndian.PutUint16(pkt, opACK)
	binary.BigEndian.PutUint16(pkt[2:], uint16(blk&0xffff))
	s.send(addr, pkt)
}

// parseOpts is the option/value pairs after the file name and mode.
func parseOpts(msg []byte, pos int) map[string]string {
	out := map[string]string{}
	for pos < len(msg) {
		k, next := cstr(msg, pos)
		if next > len(msg) {
			break
		}
		v, after := cstr(msg, next)
		out[strings.ToLower(k)] = v
		pos = after
	}
	return out
}

// jsParseInt is parseInt(s, 10) for an option value.
func jsParseInt(s string) (int, bool) {
	s = strings.TrimLeft(s, " \t\n\r\v\f")
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(s[:i])
	if err != nil {
		n = math.MaxInt32
	}
	if neg {
		n = -n
	}
	return n, true
}

func (s *Server) onMessage(msg []byte, addr *net.UDPAddr) {
	if len(msg) < 4 {
		return
	}
	op := int(binary.BigEndian.Uint16(msg))
	key := addr.String()
	switch op {
	case opWRQ:
		name, next := cstr(msg, 2)
		_, next = cstr(msg, next)
		o := parseOpts(msg, next)
		blksize := block
		if v, ok := o["blksize"]; ok {
			if want, ok := jsParseInt(v); ok && want >= 8 {
				blksize = min(want, 65464)
			}
		}
		accepted := &opts{}
		if _, ok := o["blksize"]; ok {
			accepted.set("blksize", strconv.Itoa(blksize))
		}
		if v, ok := o["tsize"]; ok {
			accepted.set("tsize", v)
		}
		hasOpts := len(accepted.keys) > 0
		if ex := s.transfers[key]; ex != nil && !ex.done {
			// A repeated WRQ: the first answer again, the data kept.
			if ex.oack != nil {
				s.sendOack(addr, ex.oack)
			} else {
				s.sendAck(addr, 0)
			}
			return
		}
		wanted := pathPart.ReplaceAllString(name, "")
		if _, ok := s.waiters[wanted]; !ok {
			log.Printf("[tftp] Write request refused: not a file this app asked for: %s from %s", wanted, addr.IP)
			s.sendError(addr, 2, "Access violation")
			return
		}
		if len(s.transfers) >= maxTransfers {
			log.Printf("[tftp] Write request refused: too many transfers in progress: from %s", addr.IP)
			s.sendError(addr, 3, "Too many transfers in progress")
			return
		}
		x := &transfer{name: wanted, from: addr.IP.String(), addr: addr, blksize: block}
		if hasOpts {
			// After an OACK this switch numbers its first DATA block 0.
			x.blksize, x.oack, x.block = blksize, accepted, -1
		}
		x.timer = time.AfterFunc(transferTimeout, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.transfers[key] == x {
				delete(s.transfers, key)
			}
			log.Printf("[tftp] Transfer timed out: %s from %s", name, x.from)
		})
		s.transfers[key] = x
		log.Printf("[tftp] Write request: %s from %s, blksize %d", x.name, x.from, x.blksize)
		if hasOpts {
			s.sendOack(addr, accepted)
		} else {
			s.sendAck(addr, 0)
		}
	case opRRQ:
		name, next := cstr(msg, 2)
		_, next = cstr(msg, next)
		o := parseOpts(msg, next)
		bare := pathPart.ReplaceAllString(name, "")
		off := s.offers[bare]
		if off == nil {
			log.Printf("[tftp] Read request refused: not an offered file: %s from %s", bare, addr.IP)
			s.sendError(addr, 1, "File not found")
			return
		}
		if ex := s.transfers[key]; ex != nil && ex.read && !ex.done {
			s.resendRead(ex)
			return
		}
		if len(s.transfers) >= maxTransfers {
			s.sendError(addr, 3, "Too many transfers in progress")
			return
		}
		blksize := block
		if v, ok := o["blksize"]; ok {
			// 1428 keeps a block inside one Ethernet frame.
			if want, ok := jsParseInt(v); ok && want >= 8 {
				blksize = min(want, 1428)
			}
		}
		accepted := &opts{}
		if _, ok := o["blksize"]; ok {
			accepted.set("blksize", strconv.Itoa(blksize))
		}
		if _, ok := o["tsize"]; ok {
			accepted.set("tsize", strconv.Itoa(len(off.buf)))
		}
		x := &transfer{read: true, name: bare, buf: off.buf, from: addr.IP.String(), addr: addr, blksize: blksize,
			last: len(off.buf)/blksize + 1}
		if len(accepted.keys) > 0 {
			x.oack = accepted
		}
		s.transfers[key] = x
		log.Printf("[tftp] Read request: %s from %s, %d bytes, blksize %d", bare, x.from, len(off.buf), blksize)
		if x.oack != nil {
			s.sendOack(addr, x.oack)
			s.armRead(key, x)
		} else {
			s.sendBlock(key, x, 1)
		}
	case opACK:
		x := s.transfers[key]
		if x == nil || !x.read || x.done {
			return
		}
		blk := int(binary.BigEndian.Uint16(msg[2:]))
		if blk != x.n&0xffff {
			return
		}
		if x.n == x.last {
			s.finishRead(key, x)
			return
		}
		s.sendBlock(key, x, x.n+1)
	case opDATA:
		x := s.transfers[key]
		if x == nil {
			s.sendError(addr, 5, "Unknown transfer")
			return
		}
		blk := int(binary.BigEndian.Uint16(msg[2:]))
		data := msg[4:]
		if x.done {
			s.sendAck(addr, blk)
			return
		}
		next := blk == (x.block+1)&0xffff
		if next {
			x.bytes += len(data)
			if x.bytes > maxFileBytes {
				x.timer.Stop()
				delete(s.transfers, key)
				log.Printf("[tftp] Upload refused: larger than TFTP_MAX_BYTES: %s from %s", x.name, x.from)
				s.sendError(addr, 3, "File too large")
				return
			}
			x.chunks = append(x.chunks, data)
			x.block = blk
			// The time limit is for a switch that goes silent, not for the
			// whole file: a 65 MB firmware image takes minutes.
			x.timer.Reset(transferTimeout)
		}
		s.sendAck(addr, blk)
		// Only the block that comes next can be the last: a short block
		// with any other number (a stray or a forged one) must not end
		// the file early.
		if next && len(data) < x.blksize {
			s.finish(key, x)
		}
	case opERROR:
		if x := s.transfers[key]; x != nil {
			if x.timer != nil {
				x.timer.Stop()
			}
			if x.linger != nil {
				x.linger.Stop()
			}
			delete(s.transfers, key)
		}
		m, _ := cstr(msg, 4)
		log.Printf("[tftp] Client reported an error: from %s: %s", addr.IP, m)
	}
}

func (s *Server) finish(key string, x *transfer) {
	x.timer.Stop()
	buf := bytes.Join(x.chunks, nil)
	if prior := s.completed[x.name]; prior != nil {
		prior.timer.Stop()
	}
	rec := &received{buf: buf}
	name := x.name
	rec.timer = time.AfterFunc(completedTTL, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.completed[name] == rec {
			delete(s.completed, name)
		}
	})
	s.completed[name] = rec
	log.Printf("[tftp] Received file: %s, %d bytes from %s", name, len(buf), x.from)
	if list, ok := s.waiters[name]; ok {
		delete(s.waiters, name)
		for _, ch := range list {
			ch <- buf
		}
	}
	// Kept a few seconds, done, so a repeated final block is ACKed again.
	x.done = true
	if x.linger != nil {
		x.linger.Stop()
	}
	x.linger = time.AfterFunc(linger, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.transfers[key] == x {
			delete(s.transfers, key)
		}
	})
}

func (s *Server) sendBlock(key string, x *transfer, n int) {
	x.n, x.tries = n, 0
	s.writeBlock(x)
	s.armRead(key, x)
}

func (s *Server) writeBlock(x *transfer) {
	start := (x.n - 1) * x.blksize
	end := min(start+x.blksize, len(x.buf))
	if start > len(x.buf) {
		start = len(x.buf)
	}
	pkt := make([]byte, 4, 4+end-start)
	binary.BigEndian.PutUint16(pkt, opDATA)
	binary.BigEndian.PutUint16(pkt[2:], uint16(x.n&0xffff))
	s.send(x.addr, append(pkt, x.buf[start:end]...))
}

func (s *Server) resendRead(x *transfer) {
	if x.n == 0 {
		s.sendOack(x.addr, x.oack)
	} else {
		s.writeBlock(x)
	}
}

func (s *Server) armRead(key string, x *transfer) {
	if x.timer != nil {
		x.timer.Stop()
	}
	x.timer = time.AfterFunc(readResend, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if x.done || s.transfers[key] != x {
			return
		}
		x.tries++
		if x.tries > readRetries {
			delete(s.transfers, key)
			log.Printf("[tftp] Read transfer timed out: %s to %s, block %d of %d", x.name, x.from, x.n, x.last)
			return
		}
		s.resendRead(x)
		s.armRead(key, x)
	})
}

func (s *Server) finishRead(key string, x *transfer) {
	x.timer.Stop()
	x.done = true
	log.Printf("[tftp] Sent file: %s, %d bytes to %s", x.name, len(x.buf), x.from)
	if off := s.offers[x.name]; off != nil {
		off.sentTo = x.from
		for _, ch := range off.served {
			ch <- Served{Bytes: len(x.buf), To: x.from}
		}
		off.served = nil
	}
	delete(s.transfers, key)
}

// Offer makes buf readable under name for ttl; the channel answers once a
// client has read the whole file. The offer stays until Withdraw or ttl.
func (s *Server) Offer(name string, buf []byte, ttl time.Duration) <-chan Served {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.withdraw(name)
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	ch := make(chan Served, 1)
	off := &offer{buf: buf, served: []chan Served{ch}}
	off.timer = time.AfterFunc(ttl, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.offers[name] == off {
			s.withdraw(name)
		}
	})
	s.offers[name] = off
	return ch
}

// Withdraw stops serving an offered file.
func (s *Server) Withdraw(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.withdraw(name)
}

func (s *Server) withdraw(name string) {
	if off := s.offers[name]; off != nil {
		off.timer.Stop()
		delete(s.offers, name)
	}
}

// WasServed says a client read the whole of this offered file.
func (s *Server) WasServed(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	off := s.offers[name]
	return off != nil && off.sentTo != ""
}

// Got is a file that arrived, or why none did.
type Got struct {
	Buf []byte
	Err error
}

// Expect waits for a named file to arrive, or times out.
func (s *Server) Expect(name string, timeout time.Duration) ([]byte, error) {
	g := <-s.ExpectAsync(name, timeout)
	return g.Buf, g.Err
}

// ExpectAsync is Expect with the wait registered before it returns, so a
// write of the file that starts right after is taken; the answer comes on
// the channel.
func (s *Server) ExpectAsync(name string, timeout time.Duration) <-chan Got {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	out := make(chan Got, 1)
	s.mu.Lock()
	if done := s.completed[name]; done != nil {
		s.mu.Unlock()
		out <- Got{Buf: done.buf}
		return out
	}
	ch := make(chan []byte, 1)
	s.waiters[name] = append(s.waiters[name], ch)
	s.mu.Unlock()
	go func() {
		b, err := s.await(name, ch, timeout)
		out <- Got{b, err}
	}()
	return out
}

func (s *Server) await(name string, ch chan []byte, timeout time.Duration) ([]byte, error) {
	select {
	case buf := <-ch:
		return buf, nil
	case <-time.After(timeout):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.waiters[name]
	for i, c := range list {
		if c == ch {
			list = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(s.waiters, name)
	} else {
		s.waiters[name] = list
	}
	select {
	case buf := <-ch:
		return buf, nil
	default:
	}
	if done := s.completed[name]; done != nil {
		return done.buf, nil
	}
	return nil, fmt.Errorf("No file arrived over TFTP within %ds", int(math.Round(timeout.Seconds())))
}

// Forget drops a received file and stops waiting for one.
func (s *Server) Forget(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.waiters, name)
	if done := s.completed[name]; done != nil {
		done.timer.Stop()
	}
	delete(s.completed, name)
}

// Status is status(): { listening, port, inFlight, held, offered }.
func (s *Server) Status() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	var port any
	if s.conn != nil {
		port = s.port
	}
	return map[string]any{"listening": s.conn != nil, "port": port, "inFlight": len(s.transfers), "held": len(s.completed), "offered": len(s.offers)}
}
