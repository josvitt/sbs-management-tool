package e2e

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

// savedTarget is the SNMP target of the first saved switch, secrets and all.
func savedTarget(t *testing.T) map[string]any {
	t.Helper()
	st, bad := vault.New(app.Dir).Load()
	if bad || st == nil || len(st.Switches) == 0 {
		t.Fatalf("no saved switch (unreadable %v)", bad)
	}
	tg, _ := st.Switches[0]["target"].(map[string]any)
	return tg
}

// A saved switch's community is changed on its Connection page: one check
// of the new community, and it is the one saved.
func TestConnectionChangeCommunity(t *testing.T) {
	p := open(t)
	var pings atomic.Int32
	p.Route("/api/ping", func() Reply { pings.Add(1); return Reply{Continue: true} })
	openSection(p, "Connection", "")
	field := p.Locator(".f-community")
	field.ToBeVisible()
	field.ToHaveAttribute("placeholder", "saved — leave blank to keep")
	field.Fill("changed-community")
	p.Locator(".f-collect-btn").Click()
	p.Eventually(10*time.Second, func() {
		if got := savedTarget(t)["community"]; got != "changed-community" {
			p.fail("saved community is %v", got)
		}
	})
	time.Sleep(time.Second)
	if n := pings.Load(); n != 1 {
		t.Fatalf("Save and connect checked the switch %d times; want 1", n)
	}
}

// A saved SNMPv3 switch keeps its authentication and privacy methods on the
// Connection form, so saving it again sends them unchanged.
func TestConnectionKeepsV3Methods(t *testing.T) {
	if err := app.Reset(nil); err != nil {
		t.Fatal(err)
	}
	v3 := map[string]any{"host": "192.0.2.10", "port": 161, "version": "3", "v3": map[string]any{
		"username": "sbs", "authProtocol": "sha256", "authKey": "auth-pass-1", "privProtocol": "aes256", "privKey": "priv-pass-1"}}
	state := map[string]any{"switches": []any{map[string]any{"host": "192.0.2.10", "target": v3, "interval": 300}}, "activeId": nil}
	// The next test saves the recorded switch again.
	t.Cleanup(func() { _ = app.Reset(nil) })
	if st, raw, err := app.Do("PUT", "/api/state", state); err != nil || st != 200 {
		t.Fatalf("PUT /api/state: %d %s %v", st, raw, err)
	}
	p := NewPage(t, browser, app.URL(""), app.Key)
	p.Goto("/")
	p.Locator(".f-v3-auth", IncludeHidden()).ToHaveValue("sha256")
	p.Locator(".f-v3-priv", IncludeHidden()).ToHaveValue("aes256")
}
