package tftp

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func client(t *testing.T, port int) (*net.UDPConn, func(pkt []byte), func() []byte) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	srv := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}
	var peer *net.UDPAddr
	send := func(pkt []byte) {
		to := srv
		if peer != nil {
			to = peer
		}
		if _, err := c.WriteToUDP(pkt, to); err != nil {
			t.Fatal(err)
		}
	}
	recv := func() []byte {
		buf := make([]byte, 70000)
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			t.Fatal(err)
		}
		peer = from
		return buf[:n]
	}
	return c, send, recv
}

func req(op int, name string, kv ...string) []byte {
	p := []byte{0, byte(op)}
	p = append(append(p, name...), 0)
	p = append(append(p, "octet"...), 0)
	for _, s := range kv {
		p = append(append(p, s...), 0)
	}
	return p
}

func data(blk int, b []byte) []byte {
	p := make([]byte, 4)
	binary.BigEndian.PutUint16(p, opDATA)
	binary.BigEndian.PutUint16(p[2:], uint16(blk))
	return append(p, b...)
}

func ack(blk int) []byte {
	p := make([]byte, 4)
	binary.BigEndian.PutUint16(p, opACK)
	binary.BigEndian.PutUint16(p[2:], uint16(blk))
	return p
}

// A switch's upload with blksize: OACK, then blocks from 0 (as the C1300 does).
func TestWriteWithBlksize(t *testing.T) {
	s := New()
	port, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got := make(chan []byte, 1)
	go func() { b, _ := s.Expect("run.cfg", 5*time.Second); got <- b }()
	time.Sleep(50 * time.Millisecond)
	c, send, recv := client(t, port)
	defer c.Close()
	send(req(opWRQ, "dir/run.cfg", "blksize", "16", "tsize", "20"))
	if r := recv(); !bytes.Equal(r, []byte("\x00\x06blksize\x0016\x00tsize\x0020\x00")) {
		t.Fatalf("oack %q", r)
	}
	send(data(0, []byte("0123456789abcdef")))
	if r := recv(); !bytes.Equal(r, ack(0)) {
		t.Fatalf("ack %v", r)
	}
	send(data(1, []byte("tail")))
	if r := recv(); !bytes.Equal(r, ack(1)) {
		t.Fatalf("ack %v", r)
	}
	if b := <-got; string(b) != "0123456789abcdeftail" {
		t.Fatalf("got %q", b)
	}
	// A repeated last block is ACKed again.
	send(data(1, []byte("tail")))
	if r := recv(); !bytes.Equal(r, ack(1)) {
		t.Fatalf("re-ack %v", r)
	}
	if s.Status()["held"] != 1 {
		t.Fatalf("status %v", s.Status())
	}
	s.Forget("run.cfg")
	// A name nobody waits for is refused.
	c2, send2, recv2 := client(t, port)
	defer c2.Close()
	send2(req(opWRQ, "other.cfg"))
	if r := recv2(); r[1] != opERROR || r[3] != 2 {
		t.Fatalf("refusal %v", r)
	}
}

// A switch's download of an offered file, then a name not offered.
func TestRead(t *testing.T) {
	s := New()
	port, _ := s.Start(0)
	defer s.Close()
	file := bytes.Repeat([]byte("x"), 1024)
	served := s.Offer("fw.bin", file, time.Minute)
	c, send, recv := client(t, port)
	defer c.Close()
	send(req(opRRQ, "fw.bin"))
	var got []byte
	for blk := 1; ; blk++ {
		r := recv()
		if r[1] != opDATA || int(binary.BigEndian.Uint16(r[2:])) != blk {
			t.Fatalf("block %d: %v", blk, r[:4])
		}
		got = append(got, r[4:]...)
		send(ack(blk))
		if len(r)-4 < block {
			break
		}
	}
	if !bytes.Equal(got, file) {
		t.Fatalf("read %d bytes", len(got))
	}
	select {
	case sv := <-served:
		if sv.Bytes != 1024 || sv.To != "127.0.0.1" {
			t.Fatalf("served %+v", sv)
		}
	case <-time.After(time.Second):
		t.Fatal("not served")
	}
	if !s.WasServed("fw.bin") {
		t.Fatal("WasServed")
	}
	c2, send2, recv2 := client(t, port)
	defer c2.Close()
	send2(req(opRRQ, "secret"))
	if r := recv2(); r[1] != opERROR || r[3] != 1 {
		t.Fatalf("refusal %v", r)
	}
}

func TestExpectTimesOut(t *testing.T) {
	s := New()
	if _, err := s.Expect("none", 1100*time.Millisecond); err == nil || err.Error() != "No file arrived over TFTP within 1s" {
		t.Fatalf("%v", err)
	}
}

// A short block out of sequence (a stray or a forged one) is not the end.
func TestShortOutOfOrderBlockDoesNotEndTheUpload(t *testing.T) {
	s := New()
	port, err := s.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got := make(chan []byte, 1)
	go func() { b, _ := s.Expect("run.cfg", 5*time.Second); got <- b }()
	time.Sleep(50 * time.Millisecond)
	c, send, recv := client(t, port)
	defer c.Close()
	send(req(opWRQ, "run.cfg"))
	recv() // ACK 0
	full := bytes.Repeat([]byte("a"), block)
	send(data(1, full))
	recv()
	send(data(7, []byte("cut"))) // not block 2
	recv()
	select {
	case b := <-got:
		t.Fatalf("upload ended early with %d bytes", len(b))
	case <-time.After(100 * time.Millisecond):
	}
	send(data(2, []byte("end")))
	recv()
	if b := <-got; !bytes.Equal(b, append(full, "end"...)) {
		t.Fatalf("got %d bytes", len(b))
	}
}
