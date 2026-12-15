package labtests

import (
	"testing"
	"time"
)

// A wait whose test reads the terminal's text must not hang: until used to
// hold the lock while it ran the test, and Text takes the same lock.
func TestUntilMayReadTheTerminalItself(t *testing.T) {
	ta := &term{frames: []frame{{"type": "ready"}}}
	ta.text.WriteString("sw#")
	done := make(chan frame, 1)
	go func() { done <- ta.until(func(frame) bool { return ta.Text() == "sw#" }, time.Second) }()
	select {
	case f := <-done:
		if f == nil {
			t.Error("no frame")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("until hung")
	}
}
