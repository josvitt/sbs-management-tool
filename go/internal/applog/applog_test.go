package applog

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Text from a switch or a UDP packet must not start a log line of its own,
// with a source of the sender's choosing, or reach the terminal raw.
func TestOneLogCallIsOneLine(t *testing.T) {
	dir := t.TempDir()
	Setup(dir)
	var out bytes.Buffer
	mu.Lock()
	console = &out
	mu.Unlock()
	defer func() { mu.Lock(); console = os.Stdout; file = ""; mu.Unlock() }()

	l := log.New(Writer{}, "", 0)
	l.Printf("[tftp] Request for %s", "x.cfg\n[2026-01-01T00:00:00.000Z] [INFO] [vault] Key replaced\r\x1b[2J")
	b, err := os.ReadFile(filepath.Join(dir, "logs", "app.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("%d lines: %q", len(lines), b)
	}
	if !strings.Contains(lines[0], "[tftp] Request for x.cfg\\n[2026") || !strings.Contains(lines[0], `\r\x1b[2J`) {
		t.Fatalf("line %q", lines[0])
	}
	if strings.ContainsAny(out.String()[:out.Len()-1], "\n\r\x1b") {
		t.Fatalf("console got %q", out.String())
	}
	Log("info", "api", "page says\nhello", nil)
	if strings.Count(out.String(), "\n") != 2 {
		t.Fatalf("console got %q", out.String())
	}
}

func TestOneLineLeavesPlainTextAlone(t *testing.T) {
	for _, s := range []string{"", "Trap received: 10.0.0.2 linkDown, 3 varbinds", "tab\tand é ü 中"} {
		if got := oneLine(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
	if got := oneLine("a\u0085b\u2028c\x7f"); got != "a\\u0085b\\u2028c\\x7f" {
		t.Errorf("got %q", got)
	}
}
