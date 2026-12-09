package e2e

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/testapp"
	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

// switchTabs is the switch tabs in the strip, without "All switches".
func switchTabs(p *Page) Locator { return p.Locator("#tab-strip .tab:not(.topo-tab)") }

// addSwitch adds a switch on a new tab: "+", its address, Save and connect.
func addSwitch(p *Page, host string) {
	p.t.Helper()
	p.Locator("#new-switch").Click()
	pane := p.Locator(".switch-pane.active")
	pane.Locator(".f-host").Fill(host)
	pane.Locator(".f-collect-btn").Click()
}

// Adding a switch that already has a tab goes to that tab, whether it is
// on screen or put away, and the new tab is dropped without asking the
// switch anything.
func TestTabsOneTabPerSwitch(t *testing.T) {
	p := open(t)
	var pings atomic.Int32
	p.Route("/api/ping", func() Reply { pings.Add(1); return Reply{Continue: true} })
	tabs := switchTabs(p)
	tabs.ToHaveCount(1)

	addSwitch(p, " "+testapp.Host+" ")
	tabs.ToHaveCount(1)
	p.GetByText("is already open, so this is its tab.").ToBeVisible()
	p.Locator("#tab-strip .tab.active .tab-label").NotToContainText("New switch")
	p.GetByRole("definition").Filter(HasText("C1300-24MGP-4X")).ToBeVisible()

	// Put away, then added again: it comes back rather than being added twice.
	p.Locator("#tab-strip .tab.active .tab-close").Click()
	tabs.ToHaveCount(0)
	addSwitch(p, testapp.Host)
	tabs.ToHaveCount(1)
	p.GetByRole("definition").Filter(HasText("C1300-24MGP-4X")).ToBeVisible()

	if n := pings.Load(); n != 0 {
		t.Fatalf("the switch was checked %d times; want 0", n)
	}
	st, bad := vault.New(app.Dir).Load()
	if bad || st == nil || len(st.Switches) != 1 {
		t.Fatalf("saved switches: %v (unreadable %v)", st, bad)
	}
}

// A list saved before this change can hold a tab with no SNMP details and
// a second entry for the same switch: one tab comes back, and that is all
// that stays saved.
func TestTabsRestoreLeavesOutBlankAndDuplicate(t *testing.T) {
	if err := app.Reset(nil); err != nil {
		t.Fatal(err)
	}
	v := vault.New(app.Dir)
	st, bad := v.Load()
	if bad || st == nil || len(st.Switches) != 1 {
		t.Fatalf("no saved switch (unreadable %v)", bad)
	}
	one := st.Switches[0]
	twin := map[string]any{}
	for k, x := range one {
		twin[k] = x
	}
	twin["id"] = "0123456789abcdef"
	blank := map[string]any{"id": "fedcba9876543210", "host": nil, "target": nil, "console": map[string]any{"path": "COM3", "baudRate": 9600}}
	if !v.Save(map[string]any{"switches": []any{one, blank, twin}, "activeId": nil, "savedAt": "2026-12-08T00:00:00.000Z"}) {
		t.Fatal("could not write the old saved list")
	}
	t.Cleanup(func() { _ = app.Reset(nil) })

	p := NewPage(t, browser, app.URL(""), app.Key)
	p.Goto("/")
	p.GetByRole("definition").Filter(HasText("C1300-24MGP-4X")).ToBeVisible()
	switchTabs(p).ToHaveCount(1)
	p.Eventually(10*time.Second, func() {
		st, bad := vault.New(app.Dir).Load()
		if bad || st == nil || len(st.Switches) != 1 {
			p.fail("saved switches: %v", st)
		}
	})
}
