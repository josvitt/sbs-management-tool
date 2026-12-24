//go:build windows

package desktop

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/autostart"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"github.com/josvitt/sbs-management-tool/go/internal/notify"
	"github.com/josvitt/sbs-management-tool/go/internal/starter"
	"golang.org/x/sys/windows/registry"
)

// NotifyEvery is how often the icon asks the app for new notifications.
const NotifyEvery = 15 * time.Second

// prefsKey keeps the icon's own settings for this user.
const prefsKey = `Software\SBS Management Tool`

func notifyValue(appDir string) string { return "Notifications-" + autostart.FolderKey(appDir) }

// notificationsOn says whether this user wants the folder's notifications:
// on unless they turned them off.
func notificationsOn(appDir string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, prefsKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(notifyValue(appDir))
	return err != nil || v != 0
}

func setNotifications(appDir string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, prefsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	v := uint32(0)
	if on {
		v = 1
	}
	return k.SetDWordValue(notifyValue(appDir), v)
}

func (a *app) toggleNotifications() {
	on := !notificationsOn(a.dir)
	if err := setNotifications(a.dir, on); err != nil {
		ShowMessage("Could not change the notifications: "+err.Error(), true)
		return
	}
	if on {
		a.log("Notifications on")
	} else {
		a.log("Notifications off")
	}
}

// fetchNotifications asks the app for the notifications after seq.
func (a *app) fetchNotifications(boot string, seq int64) (notify.Page, error) {
	var p notify.Page
	u := starter.AnswerURL(a.env) + "api/notifications?boot=" + url.QueryEscape(boot) + "&after=" + strconv.FormatInt(seq, 10)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return p, err
	}
	// Never the key itself: another program may hold the port.
	req.Header.Set(dashkey.NotifyHeader, dashkey.NotifyToken(dashkey.Find(a.dir, a.env)))
	c := http.Client{Timeout: 5 * time.Second}
	r, err := c.Do(req)
	if err != nil {
		return p, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, r.Body)
		return p, &httpStatus{r.StatusCode}
	}
	err = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&p)
	return p, err
}

type httpStatus struct{ code int }

func (e *httpStatus) Error() string { return "the app answered " + strconv.Itoa(e.code) }

// watchNotifications shows what the app finds worth a notification
// (internal/notify), one notification for each batch it fetches, until
// the tray quits. It starts from where the app's feed is now, so nothing
// from before the icon started is shown; after the app starts again (an
// update), the feed's boot changes and it shows the new one's from the
// start.
func (a *app) watchNotifications() {
	boot, seq := "", int64(-1)
	failed := false
	for {
		a.mu.Lock()
		quitting, t := a.quitting, a.tray
		a.mu.Unlock()
		if quitting {
			return
		}
		if a.notifier && !notifierWanted(a.dir) {
			// The service was removed (or the sign-in start taken away).
			a.log("No longer wanted at sign-in; ending")
			a.quitTray()
			return
		}
		p, err := a.fetchNotifications(boot, seq)
		switch {
		case err != nil:
			if !failed {
				a.log("Could not fetch notifications: " + err.Error())
			}
			failed = true
		default:
			if failed {
				a.log("Fetching notifications again")
			}
			failed = false
			boot, seq = p.Boot, p.Seq
			// A notifier stays quiet while the app also runs by the clock
			// for the folder, which shows them itself.
			if len(p.Items) > 0 && t != nil && notificationsOn(a.dir) && !(a.notifier && trayRunning(a.dir)) {
				title, text, sev := notify.Summary(p.Items)
				t.Balloon(title, text, sev)
				a.log("Notified: " + title)
			}
		}
		time.Sleep(NotifyEvery)
	}
}
