package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// A SET the switch refuses while its configuration database is locked is
// resent for snmpx.LockedWait. The route must still be waiting when it
// lands, not have answered "did not reply in time" (.253, 13 Dec 2026).
func TestSetDeadlineCoversTheLockRetry(t *testing.T) {
	if setDeadline < readDeadline+snmpx.LockedWait {
		t.Fatalf("setDeadline %v is shorter than a read's %v plus the lock retry %v", setDeadline, readDeadline, snmpx.LockedWait)
	}
}

func TestWithDeadlineOf(t *testing.T) {
	// Slower than a short deadline, inside a longer one: the longer one
	// answers with the result.
	slow := func() (int, any) {
		time.Sleep(120 * time.Millisecond)
		return 200, map[string]any{"ok": true}
	}
	w := httptest.NewRecorder()
	withDeadlineOf(w, 30*time.Millisecond, slow)
	if w.Code != 504 || !strings.Contains(w.Body.String(), "did not reply in time") {
		t.Fatalf("short deadline: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	withDeadlineOf(w, 2*time.Second, slow)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("long deadline: %d %s", w.Code, w.Body.String())
	}
}
