// Package desktop is how the app runs on a Windows desktop with no window
// of its own (sbs-server -tray), since 2.77.0:
//
//   - The Windows program is built as a windowed program (-H windowsgui,
//     scripts/build-bundle.sh), so Windows opens no command window for it.
//     A double-click, start.bat or a sign-in start runs it with -tray.
//   - -tray hands over to a copy in daemon\sbs-run.exe (an update renames
//     bin\ and replaces the single program, which Windows refuses while it
//     runs) started with -tray-run, and ends.
//   - -tray-run is the app: the same host as the service (service.Host,
//     the starter of the version on disk, started again after an update),
//     its output in daemon\sbs-run.log, and an icon in the notification
//     area with Open the dashboard, Open the logs folder, Start when I sign
//     in, Install as a Windows service and Quit. One runs per install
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
	"crypto/sha256"
	"encoding/hex"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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

// folderKey names an install folder in names Windows keeps per user (the
// one-at-a-time lock, the sign-in start).
func folderKey(appDir string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(appDir))))
	return hex.EncodeToString(sum[:6])
}

// quoteArg quotes a path for a command line: a trailing \ would escape the
// closing quote, so it gets a dot.
func quoteArg(p string) string {
	if strings.HasSuffix(p, `\`) {
		p += "."
	}
	return `"` + p + `"`
}
