package snmpx

import (
	"errors"
	"testing"
	"time"
)

// A session whose Stop has closed sends nothing more: each request answers
// ErrStopped at once (the collector's reads end so a write can go ahead).
func TestStoppedSessionSendsNothing(t *testing.T) {
	s, err := Open(Target{Host: "192.0.2.77", Port: 161, Version: "2c", Community: "x", TimeoutMs: 100, Retries: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stop := make(chan struct{})
	s.Stop = stop
	if s.Stopped() {
		t.Fatal("stopped before Stop closed")
	}
	close(stop)
	before := RequestsSent("192.0.2.77", 161)
	if _, err := s.Get([]string{"1.3.6.1.2.1.1.3.0"}); !errors.Is(err, ErrStopped) {
		t.Fatalf("GET answered %v", err)
	}
	if _, err := s.GetBulk([]string{"1.3.6.1.2.1.2.2.1.10"}, 10); !errors.Is(err, ErrStopped) {
		t.Fatalf("GETBULK answered %v", err)
	}
	if n := RequestsSent("192.0.2.77", 161) - before; n != 0 {
		t.Fatalf("%d requests sent after Stop", n)
	}
}

// The collector's own reads (Background) wait while a page's read or a
// write runs on the same switch, then go on.
func TestBackgroundWaitsForForeground(t *testing.T) {
	s, err := Open(Target{Host: "192.0.2.78", Port: 161, Version: "2c", Community: "x", TimeoutMs: 100, Retries: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Background = true
	key := "192.0.2.78:161"
	fgStart(key)
	before := RequestsSent("192.0.2.78", 161)
	done := make(chan struct{})
	go func() { s.Get([]string{"1.3.6.1.2.1.1.3.0"}); close(done) }()
	time.Sleep(150 * time.Millisecond)
	if n := RequestsSent("192.0.2.78", 161) - before; n != 0 {
		t.Fatal("a background request went out during a foreground one")
	}
	fgEnd(key)
	<-done
	if n := RequestsSent("192.0.2.78", 161) - before; n != 1 {
		t.Fatalf("%d requests after the foreground one ended", n)
	}
}
