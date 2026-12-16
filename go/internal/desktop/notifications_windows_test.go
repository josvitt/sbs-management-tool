//go:build windows

package desktop

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"github.com/josvitt/sbs-management-tool/go/internal/notify"
	"golang.org/x/sys/windows/registry"
)

// The "Show notifications" choice is kept per user and per folder, and is
// on until turned off.
func TestNotificationsChoice(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() {
		if k, err := registry.OpenKey(registry.CURRENT_USER, prefsKey, registry.SET_VALUE); err == nil {
			_ = k.DeleteValue(notifyValue(dir))
			k.Close()
		}
	})
	if !notificationsOn(dir) {
		t.Fatal("off before anyone chose")
	}
	if err := setNotifications(dir, false); err != nil {
		t.Fatal(err)
	}
	if notificationsOn(dir) || !notificationsOn(t.TempDir()) {
		t.Fatal("off for this folder only")
	}
	if err := setNotifications(dir, true); err != nil || !notificationsOn(dir) {
		t.Fatal("on again", err)
	}
}

// The icon asks the app with the dashboard key and reads its page.
func TestFetchNotifications(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(dashkey.Header) != key {
			w.WriteHeader(401)
			return
		}
		asked = r.URL.RequestURI()
		_ = json.NewEncoder(w).Encode(notify.Page{Boot: "b1", Seq: 3, Items: []notify.Item{{Seq: 3, Title: "sw1 restarted", Severity: "warning"}}})
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	a := &app{dir: t.TempDir(), env: []string{"PORT=" + port, dashkey.EnvName + "=" + key}}
	p, err := a.fetchNotifications("b0", 2)
	if err != nil {
		t.Fatal(err)
	}
	if asked != "/api/notifications?boot=b0&after=2" || p.Boot != "b1" || p.Seq != 3 || len(p.Items) != 1 || p.Items[0].Title != "sw1 restarted" {
		t.Fatalf("asked %q, got %+v", asked, p)
	}
	a.env = []string{"PORT=" + port, dashkey.EnvName + "=wrong-key-wrong-key"}
	if _, err := a.fetchNotifications("", -1); err == nil {
		t.Fatal("a refused answer is an error")
	}
}
