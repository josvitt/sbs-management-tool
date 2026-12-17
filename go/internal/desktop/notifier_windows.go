//go:build windows

package desktop

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/autostart"
	"github.com/josvitt/sbs-management-tool/go/internal/service"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The notifier (-notify) shows a service install's notifications. The
// service runs with no desktop, and its install folder is closed to the
// person, so nothing in it can show them or run for them. Installing the
// service copies the program into the person's own local settings
// (%LocalAppData%\SBS Management Tool\notify-<folder key>.exe) and starts
// that copy at their sign-in with -notify: an icon by the clock that asks
// the service for notifications as the tray does (watchNotifications), and
// opens the dashboard. Removing the service takes the sign-in start away,
// and a running notifier then ends by itself.
//
// The copy is not updated with the app. It only reads GET
// /api/notifications, which keeps its shape, and the next service install
// copies the program again.

// notifierValue is the Run key's value name for a folder's notifier.
func notifierValue(appDir string) string {
	return "SBSManagementToolNotify-" + autostart.FolderKey(appDir)
}

// NotifierPath is where a folder's notifier is copied for this user.
func NotifierPath(appDir string) (string, error) {
	dir, err := os.UserCacheDir() // %LocalAppData%
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "SBS Management Tool", "notify-"+autostart.FolderKey(appDir)+".exe"), nil
}

// NotifierCommand is what Windows runs at sign-in for the folder's notifier.
func NotifierCommand(prog, appDir string) string {
	return autostart.QuoteArg(prog) + " -notify -app " + autostart.QuoteArg(appDir)
}

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// notifierWanted says whether the folder's notifier still starts at sign-in.
func notifierWanted(appDir string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(notifierValue(appDir))
	return err == nil
}

// InstallNotifier copies exe for this user and starts the copy at their
// sign-in (it does not start it now: the service install runs as
// administrator, and the icon must not). The path of the copy.
func InstallNotifier(appDir, exe string) (string, error) {
	dst, err := NotifierPath(appDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return "", err
	}
	if err := service.CopyProgram(exe, dst); err != nil {
		// A notifier from an earlier install is running: end it and try again.
		if stopNotifier(appDir) {
			err = service.CopyProgram(exe, dst)
		}
		if err != nil {
			return "", err
		}
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	return dst, k.SetStringValue(notifierValue(appDir), NotifierCommand(dst, appDir))
}

// RemoveNotifier takes away the folder's notifier for this user: its
// sign-in start, then (once a running one has ended) its copy.
func RemoveNotifier(appDir string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err == nil {
		err = k.DeleteValue(notifierValue(appDir))
		k.Close()
	}
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	stopNotifier(appDir)
	if p, err := NotifierPath(appDir); err == nil {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// StartNotifier starts the folder's notifier copy now, when there is one.
// Only from a program not run as administrator (the tray after it installed
// the service).
func StartNotifier(appDir string) error {
	p, err := NotifierPath(appDir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(p); err != nil {
		return err
	}
	c := exec.Command(p, "-notify", "-app", appDir)
	c.Dir = filepath.Dir(p)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func mutexName(prefix, appDir string) *uint16 {
	n, _ := windows.UTF16PtrFromString(`Local\` + prefix + autostart.FolderKey(appDir))
	return n
}

// trayRunning says whether the app runs by the clock for the folder (-tray-run
// holds its lock): it shows the notifications itself.
func trayRunning(appDir string) bool {
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, mutexName("SBSManagementTool-", appDir))
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}

// stopNotifier asks a running notifier of the folder to end, through its
// stop event, and waits a moment for it; true when one was running.
func stopNotifier(appDir string) bool {
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, mutexName("SBSManagementToolNotifyStop-", appDir))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	_ = windows.SetEvent(h)
	time.Sleep(2 * time.Second)
	return true
}

// RunNotifier is -notify: the icon for a service install's notifications,
// until Quit, the service's removal, or the person signing out.
func RunNotifier(appDir string) int {
	lock, err := windows.CreateMutex(nil, false, mutexName("SBSManagementToolNotify-", appDir))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if lock != 0 {
			windows.CloseHandle(lock)
		}
		return 0 // one runs already
	}
	if lock != 0 {
		defer windows.CloseHandle(lock)
	}
	stop, _ := windows.CreateEvent(nil, 1, 0, mutexName("SBSManagementToolNotifyStop-", appDir))
	if stop != 0 {
		defer windows.CloseHandle(stop)
	}
	a := &app{dir: appDir, env: os.Environ(), out: io.Discard, notifier: true}
	if p, err := NotifierPath(appDir); err == nil {
		if f, err := os.Create(p[:len(p)-len(".exe")] + ".log"); err == nil {
			defer f.Close()
			a.out = f
		}
	}
	a.log("Notifications for the service of " + appDir)
	if stop != 0 {
		go func() {
			_, _ = windows.WaitForSingleObject(stop, windows.INFINITE)
			a.log("Asked to stop")
			a.quitTray()
		}()
	}
	go a.watchNotifications()
	err = RunTray(Title+" (service)", a.notifierMenu, func(t *Tray) {
		t.BalloonClick = func() { OpenBrowser(a.url()) }
		a.mu.Lock()
		a.tray = t
		quitting := a.quitting
		a.mu.Unlock()
		if quitting {
			t.Quit()
		}
	})
	if err != nil {
		a.log("No tray icon: " + err.Error())
		return 1
	}
	a.log("Quit")
	return 0
}

func (a *app) notifierMenu() []MenuItem {
	return []MenuItem{
		{Label: "Open the dashboard", Default: true, Do: func() { OpenBrowser(a.url()) }},
		{},
		{Label: "Show notifications", Checked: func() bool { return notificationsOn(a.dir) },
			Do: func() { a.toggleNotifications() }},
		{},
		{Label: "Quit (the service keeps running)", Do: func() { go a.quitTray() }},
	}
}
