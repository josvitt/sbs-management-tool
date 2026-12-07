package updater

import (
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
	"github.com/josvitt/sbs-management-tool/go/internal/autostart"
)

// Moving a folder install to the single program (since 2.78.0).
//
// A folder install (the zip, or a copy that came through the Node
// releases: bin\, public\, node_modules\, the .bat helpers and the Node
// launcher beside the data) takes its next update as a single-file install
// does: the staged release keeps only the program for this machine, named
// sbs-management-tool.exe, and package.json (keepSingle), and the swap moves
// the folder's release files out to updates/backup/<version>/ with the rest
// of what leaves (pending.json "leaving"). Going back puts the whole folder
// back. The data is never touched (IsProtected).
//
// It is done only where nothing still needs the folder's files:
//
//   - Windows only. A Linux systemd unit names bin/'s program
//     (sbs-management-tool.service), so a Linux folder stays a folder.
//   - Not while node-windows' service is installed (daemon\sbsmanagementtool.xml,
//     installed before 2.73.0): it runs `node server.js` in the folder.
//     Reinstalling the service (sbs-management-tool.exe install-service, or
//     install-service.bat) moves it to the Go one, and the next update
//     converts the folder.
//   - Not when the Go service's program in daemon\ was installed before
//     2.75.0: that copy looks for the starter in bin\ only, so it could not
//     start the app without bin\. One that answers -version with 2.75.0 or
//     later finds the single program.
//
// The tray's copy in daemon\ (sbs-run.exe) is copied fresh at every start
// and has found the single program since it was added (2.77.0). The
// sign-in start names the program, so a swap that changes the program
// points it at the new one (repointAutostart).

// convertFolders is false where a folder install stays a folder (all but
// Windows); the tests turn it on.
var convertFolders = runtime.GOOS == "windows"

// singleSince is the first version whose service program finds the single
// program when there is no bin\ program.
const singleSince = "2.75.0"

// folderNames are the top-level names any release of the folder layout has
// shipped (every top-level path in the repository's history, bin and
// node_modules): what a conversion moves out, when it is there. Names the
// person added to the folder themselves are left where they are.
var folderNames = strings.Fields(`
	.claude .gitattributes .github .gitignore PRODUCT.md README.md aaa.js api bin
	checks.js collection.js collector-bridge.js collector.js config-fetch.js
	config-history.js credentials.js docs events.js go health.js history.js
	install-service.bat known-hosts.js lab-runner launcher.js logger.js mibdb.js
	module-collection.js node-server.js node_modules opc.js open-ui.bat
	package-lock.json playwright.config.js products.js public release-notes
	request-guard.js rotate.js routes rules sbs-management-tool.service scripts
	security-headers.js serial.js server.js service-install.js
	service-location.js service-uninstall.js snmp-config.js snmp-core.js
	snmp-crypto.js snmp-write.js source-limit.js ssh-algorithms.js ssh-hostkey.js
	start.bat switch-access.js switch-clear.js switch-dhcp.js switch-diag.js
	switch-files.js switch-ipv6.js switch-logs.js switch-maint.js
	switch-mgmt-acl.js switch-monitor.js switch-neighbours.js
	switch-phonepower.js switch-ports.js switch-qos.js switch-read.js
	switch-security.js switch-stp.js switch-system.js
	switch-watch.js syslog-config.js syslog.js targz.js test tftp-bridge.js
	tftp.js tools-compact-oiddb.py tools-parse-mibs.py trap-refresh.js traps.js
	tsconfig.json uninstall-service.bat update-boot.js update-progress.js
	updater.js vault.js web.js write-hold.js`)

// oldNodeService is node-windows' service definition in daemon\ while it is
// installed (service.OldService + ".xml").
const oldNodeService = "sbsmanagementtool.xml"

// convertible says this folder install can move to the single program now;
// why says why not ("" when it can, or when it is not a folder install).
func (u *Updater) convertible() (ok bool, why string) {
	app := u.d.AppDir
	if !convertFolders || !exists(filepath.Join(app, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))) {
		return false, ""
	}
	if exists(filepath.Join(app, "daemon", oldNodeService)) {
		return false, "the Windows service here still runs through Node (installed before 2.73.0); install the service again to move to the single program"
	}
	svc := filepath.Join(app, "daemon", "sbs-service.exe")
	if exists(svc) {
		said, err := u.d.Run(svc, []string{"-version"}, app, nil, 30*time.Second, nil, "the service's program did not say its version")
		v := strings.TrimSpace(said)
		if err != nil || len(parseVersion(v)) != 3 || IsNewer(singleSince, v) {
			return false, "the Windows service here was installed before " + singleSince + "; install the service again to move to the single program"
		}
	}
	return true, ""
}

// folderLeaving is what a conversion moves out besides what the release
// brings: the folder-layout names that are here.
func folderLeaving(app string) []string {
	out := []string{}
	for _, n := range folderNames {
		if !IsProtected(n) && exists(filepath.Join(app, n)) {
			out = append(out, n)
		}
	}
	return out
}

// repointAutostart points this user's sign-in start, when it is on, at the
// program of the version now on disk (bin\'s, else the single program).
func repointAutostart(app string, log func(string)) {
	prog := filepath.Join(app, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))
	if !exists(prog) {
		prog = filepath.Join(app, appfiles.SingleName())
	}
	if exists(prog) && autostart.Repoint(app, prog) {
		log("The sign-in start now runs " + prog)
	}
}

