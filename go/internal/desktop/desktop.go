// Package desktop is how the app runs on a Windows desktop with no window
// of its own (sbs-server -tray), since 2.77.0:
//
//   - The Windows program is built as a windowed program (-H windowsgui,
//     scripts/build-bundle.sh), so Windows opens no command window for it.
//     A double-click or a sign-in start runs it with -tray.
//   - -tray hands over to a copy in daemon\sbs-run.exe (an update renames
//     bin\ and replaces the single program, which Windows refuses while it
//     runs) started with -tray-run, and ends.
//   - -tray-run is the app: the same host as the service (service.Host,
//     the starter of the version on disk, started again after an update),
//     its output in daemon\sbs-run.log, and an icon in the notification
//     area with Open the dashboard, Open the logs folder, Show notifications,
//     Start when I sign in, Install as a Windows service and Quit. It shows
//     the app's notifications (internal/notify) as Windows notifications.
//   - -notify is the icon of a service install, which shows the service's
//     notifications for the person who installed it (notifier_windows.go). One runs per install
//     folder; a second start opens the dashboard instead.
//   - Run from a command prompt with other flags (-service install, -check,
//     -version, -run), the program writes to that prompt's window
//     (AttachConsole); with no prompt at all (the service installed from
//     the tray), -service install and uninstall show what they said in a
//     message box instead.
//
// Elsewhere (Linux) -tray is -run -open.
package desktop

import (
	"os/exec"
	"runtime"
)

// OpenBrowser opens url in the default browser, if there is one.
func OpenBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}
