package labkit

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// quiet runs fn with stdout thrown away.
func quiet(t *testing.T, fn func()) {
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	done := make(chan struct{})
	go func() { io.Copy(io.Discard, r); close(done) }()
	defer func() { w.Close(); <-done; os.Stdout = old }()
	fn()
}

func TestTheTargetTakesTheTestsTimeoutElseFiveSecondsAndOneRetry(t *testing.T) {
	k := New("x", "192.0.2.1", "test-comm", "")
	if k.Target.TimeoutMs != 5000 || k.Target.Retries != 1 || k.Target.Community != "test-comm" || k.Target.Port != 161 || k.Target.Version != "2c" {
		t.Errorf("default target %+v", k.Target)
	}
	k = New("x", "192.0.2.1", "test-comm", "", Options{Timeout: 8 * time.Second, Retries: 0})
	if k.Target.TimeoutMs != 8000 || k.Target.Retries != 0 {
		t.Errorf("given target %+v", k.Target)
	}
}

func TestTheCommunityNeverReachesAPrintedLine(t *testing.T) {
	k := New("x", "192.0.2.1", "test-comm", "")
	quiet(t, func() {
		k.Say("sent test-comm to the switch")
		k.Check("a check", false, "with test-comm in it")
	})
	for _, l := range k.Lines {
		if strings.Contains(l, "test-comm") {
			t.Errorf("printed: %q", l)
		}
	}
	if strings.Contains(k.Results[0].Detail, "test-comm") {
		t.Errorf("result: %q", k.Results[0].Detail)
	}
}

func TestRawReadsKeepTypeAndBytesAndPutBackSetsExactlyWhatWasRead(t *testing.T) {
	root, err := testswitch.Root()
	if err != nil {
		t.Skip(err)
	}
	sw, err := testswitch.Load(root, "switch-253")
	if err != nil {
		t.Fatal(err)
	}
	a, err := testswitch.Listen(sw, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	k := New("x", "127.0.0.1", "public", "")
	k.Target.Port = a.Port
	const alias = "1.3.6.1.2.1.1.6.0" // sysLocation
	before, err := k.Snapshot(Spec{Objects: []string{alias, "1.3.6.1.2.1.1.3.0"}})
	if err != nil {
		t.Fatal(err)
	}
	b, ok := before[alias].Value.([]byte)
	if !ok || before[alias].Type != 4 {
		t.Fatalf("sysLocation read as %#v", before[alias])
	}
	sw.TakeSets()
	if refused := k.PutBack(before, alias); len(refused) > 0 {
		t.Fatal(refused)
	}
	sets := sw.TakeSets()
	if len(sets) != 1 || len(sets[0]) != 1 || sets[0][0].OID != alias || sets[0][0].Type != 4 || !bytes.Equal(sets[0][0].Bytes, b) {
		t.Errorf("put back %#v, read %q", sets, b)
	}
}

func TestFinishWritesTheResultsFileAndTheExitCodeSaysHowItWent(t *testing.T) {
	dir := t.TempDir()
	var code int
	a := New("qos", "192.0.2.1", "test-comm", dir)
	quiet(t, func() { a.Check("one", true); code = a.Finish("", true, "") })
	text, _ := os.ReadFile(filepath.Join(dir, "switch-test-qos-192.0.2.1.txt"))
	if code != 0 || !strings.Contains(string(text), "ALL 1 CHECKS PASSED") || !strings.Contains(string(text), "Nothing was saved to startup") {
		t.Errorf("qos: %d\n%s", code, text)
	}

	b := New("", "192.0.2.1", "test-comm", dir)
	quiet(t, func() {
		b.Check("one", true)
		code = b.Finish("NOT RESTORED", false, "The configuration was not saved.")
	})
	text, _ = os.ReadFile(filepath.Join(dir, "switch-test-192.0.2.1.txt"))
	if code != 1 || !regexp.MustCompile(`ALL 1 CHECKS PASSED\n.*NOT RESTORED\n.*The configuration was not saved\.`).Match(text) {
		t.Errorf("no name: %d\n%s", code, text)
	}

	c := New("maint", "192.0.2.1", "test-comm", "")
	quiet(t, func() { c.Check("one", false); code = c.Finish("RESTORED OK", true, "-") })
	if code != 1 {
		t.Errorf("a failed check: %d", code)
	}
	for _, l := range c.Lines {
		if strings.Contains(l, "Nothing was saved") {
			t.Errorf(`note "-" printed %q`, l)
		}
	}
}

func TestBitOfReadsAPortListBitBitOneTheTopBitOfByteZero(t *testing.T) {
	for _, c := range []struct {
		hex  string
		n    int
		want bool
	}{{"80", 1, true}, {"80", 2, false}, {"0010", 12, true}, {"", 1, false}} {
		if BitOf(c.hex, c.n) != c.want {
			t.Errorf("BitOf(%q, %d) != %v", c.hex, c.n, c.want)
		}
	}
}
