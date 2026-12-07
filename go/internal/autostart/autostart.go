// Package autostart is the per-user sign-in start of an install folder:
// the value Windows' Run key holds for it (the tray's "Start when I sign
// in", internal/desktop). It names the program of the version on disk, so
// when an update changes which program that is (a folder install becoming
// a single-file one, or going back), the update points it at the new one
// (Repoint, called by internal/updater after a swap).
package autostart

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
)

// FolderKey names an install folder in names Windows keeps per user (the
// one-at-a-time lock, the sign-in start).
func FolderKey(appDir string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(appDir))))
	return hex.EncodeToString(sum[:6])
}

// Name is the Run key's value name for an install folder.
func Name(appDir string) string { return "SBSManagementTool-" + FolderKey(appDir) }

// QuoteArg quotes a path for a command line: a trailing \ would escape the
// closing quote, so it gets a dot.
func QuoteArg(p string) string {
	if strings.HasSuffix(p, `\`) {
		p += "."
	}
	return `"` + p + `"`
}

// Command is what Windows runs at sign-in: prog with -tray, which hands
// over to daemon\ as a double-click does, without opening the browser.
func Command(prog, appDir string) string {
	return QuoteArg(prog) + " -tray -app " + QuoteArg(appDir)
}
