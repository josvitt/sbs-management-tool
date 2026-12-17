package e2e

import (
	"strings"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/pagewalk"
)

// Every page in the side menu opens against the recording of .253 without
// a panel failing to draw. A page that throws while it paints shows "Could
// not render this panel: ..." in place of its card; 2.109.0 to 2.114.0
// shipped nine IPv4, IPv6 and DNS pages that way ("dv is not defined")
// because no test opened them with the switch's real routes. The lab test
// every-page does the same walk on a live switch.
func TestEveryPageRendersFromTheRecording(t *testing.T) {
	p := open(t)
	r, err := pagewalk.Walk(p.ctx, 400*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Pages) < 200 {
		t.Fatalf("found %d pages in the menu, expected the whole menu", len(r.Pages))
	}
	if len(r.Failed) > 0 {
		t.Fatalf("%d failures across %d pages:\n%s", len(r.Failed), len(r.Pages), strings.Join(r.Failed, "\n"))
	}
	t.Logf("%d pages opened", len(r.Pages))
}
