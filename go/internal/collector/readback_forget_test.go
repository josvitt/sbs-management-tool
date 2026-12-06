package collector

import "testing"

func TestAWriteForgetsTheLastTargetedRead(t *testing.T) {
	c := &Collector{targeted: map[string]*targetedRead{}}
	run := &runningRead{want: emptyWant()}
	c.targeted["192.0.2.1:161"] = &targetedRead{lastResult: map[string]any{"x": 1}, running: run}
	c.targeted["192.0.2.2:161"] = &targetedRead{lastResult: map[string]any{"x": 1}}
	c.forgetTargetedLocked("192.0.2.1")
	if c.targeted["192.0.2.1:161"].lastResult != nil || !run.stale {
		t.Fatal("the written switch's last read still answers")
	}
	if c.targeted["192.0.2.2:161"].lastResult == nil {
		t.Fatal("another switch's read was forgotten")
	}
}
