package api

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http/httptest"
	"testing"
	"time"
)

// The routes Node's tftp-bridge.js uses: the port, a file offered and read
// by a client, and a file the client writes that expect hands back.
func TestTftpRoutes(t *testing.T) {
	s := hybridServer(t)
	defer s.TFTP.Close()
	tok := s.hybrid.token
	w := call(s, "POST", "/internal/tftp/start", tok, map[string]any{"port": 0})
	var st struct{ Port int }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &st) != nil || st.Port == 0 {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	// Offer, then a client reads it.
	file := []byte("hello switch")
	r := httptest.NewRequest("POST", "/internal/tftp/offer?name=a.txt&ttlMs=5000", bytes.NewReader(file))
	r.Host = "127.0.0.1:3000"
	r.Header.Set(internalHeader, tok)
	rw := httptest.NewRecorder()
	s.ServeHTTP(rw, r)
	if rw.Code != 200 {
		t.Fatalf("offer: %d %s", rw.Code, rw.Body)
	}
	// A transfer answers from its own port: talk to it with a plain socket.
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	srv := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: st.Port}
	_, _ = pc.WriteToUDP(append([]byte{0, 1}, "a.txt\x00octet\x00"...), srv)
	b := make([]byte, 1024)
	_ = pc.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, from, err := pc.ReadFromUDP(b)
	if err != nil || n < 4 || b[1] != 3 || !bytes.Equal(b[4:n], file) {
		t.Fatalf("read: %v %x", err, b[:n])
	}
	_, _ = pc.WriteToUDP([]byte{0, 4, 0, 1}, from)
	done := make(chan *httptest.ResponseRecorder)
	go func() {
		r := httptest.NewRequest("POST", "/internal/tftp/served?name=a.txt", nil)
		r.Host = "127.0.0.1:3000"
		r.Header.Set(internalHeader, tok)
		rw := httptest.NewRecorder()
		s.ServeHTTP(rw, r)
		done <- rw
	}()
	select {
	case rw := <-done:
		if rw.Code != 200 {
			t.Fatalf("served: %d %s", rw.Code, rw.Body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("served did not answer")
	}
	if w := call(s, "POST", "/internal/tftp/was-served", tok, map[string]any{"name": "a.txt"}); !bytes.Contains(w.Body.Bytes(), []byte(`"served":true`)) {
		t.Fatalf("was-served: %s", w.Body)
	}

	// The client writes a file; expect hands it back.
	got := make(chan *httptest.ResponseRecorder)
	go func() {
		got <- call(s, "POST", "/internal/tftp/expect", tok, map[string]any{"name": "b.cfg", "timeoutMs": 3000})
	}()
	time.Sleep(100 * time.Millisecond)
	_, _ = pc.WriteToUDP(append([]byte{0, 2}, "b.cfg\x00octet\x00"...), srv)
	n, from, err = pc.ReadFromUDP(b)
	if err != nil || n != 4 || b[1] != 4 {
		t.Fatalf("wrq ack: %v %x", err, b[:n])
	}
	_, _ = pc.WriteToUDP(append([]byte{0, 3, 0, 1}, "config"...), from)
	if n, _, err = pc.ReadFromUDP(b); err != nil || b[1] != 4 {
		t.Fatalf("data ack: %v %x", err, b[:n])
	}
	select {
	case w := <-got:
		if w.Code != 200 || w.Body.String() != "config" {
			t.Fatalf("expect: %d %q", w.Code, w.Body)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("expect did not answer")
	}
}
