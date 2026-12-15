package e2e

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A browser without the dashboard key gets a page that says how to open
// the dashboard, not an app whose every call fails.
func TestWithoutTheKeyThePageSaysHowToOpenIt(t *testing.T) {
	p := NewPage(t, browser, app.URL(""), "")
	p.Goto("/")
	p.GetByRole("heading", Name("Open the dashboard from the app")).ToBeVisible()
	p.GetByRole("alert").Filter(HasText("-link")).ToBeVisible()
	p.GetByRole("button", Name("+ Add switch")).ToBeDisabled()
}

// The tray's link (/?key=...) leaves the key in a cookie and the dashboard
// loads; the address bar no longer shows the key.
func TestTheTraysLinkOpensTheDashboard(t *testing.T) {
	if err := app.Reset(nil); err != nil {
		t.Fatal(err)
	}
	p := NewPage(t, browser, app.URL(""), "")
	p.Goto("/?key=" + app.Key)
	p.GetByRole("definition").Filter(HasText("C1300-24MGP-4X")).ToBeVisible()
	var u string
	p.run(chromedp.Location(&u))
	if u != app.URL("/") {
		t.Fatalf("the address is %s, want %s", u, app.URL("/"))
	}
}
