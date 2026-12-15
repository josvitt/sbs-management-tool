package e2e

import (
	"context"
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/testapp"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// One app and one recorded switch for the whole run: the tests take turns,
// and each starts from the recording (open).
var (
	app     *testapp.App
	browser context.Context
)

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		fmt.Println("browser tests skipped (-short)")
		os.Exit(0)
	}
	os.Exit(run(m))
}

func run(m *testing.M) int {
	var err error
	app, err = testapp.Start(testapp.Options{Samples: os.Getenv("SBS_API_SAMPLES")})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer app.Stop()
	var stop func()
	browser, stop, err = NewBrowser()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer stop()
	code := m.Run()
	if code != 0 {
		out := app.Output()
		if len(out) > 4000 {
			out = out[len(out)-4000:]
		}
		fmt.Fprintln(os.Stderr, "--- the app's output (tail) ---\n"+out)
	}
	return code
}

// open is what every browser test starts from: the recorded switch as
// recorded (with any varbinds on top), saved in the app, read, and its
// Health page open.
func open(t *testing.T, varbinds ...testswitch.Varbind) *Page {
	t.Helper()
	if err := app.Reset(varbinds); err != nil {
		t.Fatal(err)
	}
	p := NewPage(t, browser, app.URL(""), app.Key)
	p.Goto("/")
	p.GetByRole("heading", Level(1)).ToBeVisible()
	p.GetByRole("definition").Filter(HasText("C1300-24MGP-4X")).ToBeVisible()
	return p
}

// openSection opens a page from the side menu, through each folder that
// holds it: openSection(p, "Port Management", "PoE", "Settings"). A last
// name of "" opens a page that sits straight under its group.
func openSection(p *Page, path ...string) {
	p.t.Helper()
	scope := p.GetByRole("navigation", Name("Sections"))
	if len(path) == 2 && path[1] == "" {
		scope.GetByRole("button", Name(path[0]), Exact()).Click()
		return
	}
	// A folder only opens and closes, so open it unless its pages already
	// show; its pages are a group named after it.
	for _, f := range path[:len(path)-1] {
		g := scope.GetByRole("button", Name(f), Exact()).First()
		if g.Attr("aria-expanded") != "true" {
			g.Click()
		}
		scope = scope.GetByRole("group", Name(f), Exact())
	}
	scope.GetByRole("button", Name(path[len(path)-1]), Exact()).Click()
}

// v is one value the recorded switch holds on top of the recording: an int
// for INTEGER, Counter32, Gauge32 and TimeTicks; a string or []byte for an
// OCTET STRING; a dotted string for an IpAddress or an OID; an int for a
// Counter64.
func v(oid string, typ int, val any) testswitch.Varbind {
	x := testswitch.Value{Type: typ}
	switch typ {
	case testswitch.Integer:
		x.Int = int64(val.(int))
	case testswitch.Counter32, testswitch.Gauge32, testswitch.TimeTicks:
		x.Uint = uint64(val.(int))
	case testswitch.OctetString, testswitch.Opaque:
		switch b := val.(type) {
		case string:
			x.Bytes = []byte(b)
		case []byte:
			x.Bytes = b
		}
	case testswitch.IPAddress, testswitch.OID:
		x.Str = val.(string)
	case testswitch.Counter64:
		n := uint64(val.(int))
		var b []byte
		for {
			b = append([]byte{byte(n)}, b...)
			n >>= 8
			if n == 0 {
				break
			}
		}
		x.Bytes = b
	default:
		panic(fmt.Sprintf("type %d", typ))
	}
	return testswitch.Varbind{OID: oid, Value: x}
}

// BER types, as the varbinds above take them.
const (
	tInt   = testswitch.Integer
	tStr   = testswitch.OctetString
	tIP    = testswitch.IPAddress
	tCnt   = testswitch.Counter32
	tGauge = testswitch.Gauge32
	tC64   = testswitch.Counter64
)
