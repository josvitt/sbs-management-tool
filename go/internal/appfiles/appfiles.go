// Package appfiles is where the program finds the files a release ships
// beside it: the page (public/) and the rules (rules/).
//
// A program built for a release (scripts/build-bundle.sh, the "bundled"
// build tag) carries them inside itself, with its version, so one file is
// the whole app: the single-file download (sbs-management-tool.exe). When
// the install folder has its own public/ (the folder download, a copy of
// the source), the files on disk are used instead, so a folder install
// works as before and a change to the page needs no rebuild.
package appfiles

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// Version is the release the program was built for ("" in a build of the
// source); set by the bundled build.
var Version = ""

// Embedded says the program carries the page and rules.
func Embedded() bool { return embedded != nil }

// OnDisk says the install folder has its own copy of the page.
func OnDisk(appDir string) bool {
	st, err := os.Stat(filepath.Join(appDir, "public"))
	return err == nil && st.IsDir()
}

// FS is the app's shipped files, rooted like the install folder (public/,
// rules/): the folder's own when it has public/ or the program carries
// none, else the ones inside the program.
func FS(appDir string) fs.FS {
	if embedded == nil || OnDisk(appDir) {
		return os.DirFS(appDir)
	}
	return embedded
}

// ReadFile is fs.ReadFile on FS(appDir), name with forward slashes.
func ReadFile(appDir, name string) ([]byte, error) {
	return fs.ReadFile(FS(appDir), name)
}

// SingleName is the single-file program's name in an install folder
// (sbs-management-tool.exe on Windows).
func SingleName() string {
	if runtime.GOOS == "windows" {
		return "sbs-management-tool.exe"
	}
	return "sbs-management-tool"
}

// MarkVersion writes package.json with the program's version in a
// single-file install (no public/ of its own, a bundled program): the
// self-update and the Updates window read the installed version there.
// It does nothing in a folder install or a build of the source, and
// nothing when the file already says that version.
func MarkVersion(appDir string) {
	if Version == "" || embedded == nil || OnDisk(appDir) {
		return
	}
	file := filepath.Join(appDir, "package.json")
	var pkg map[string]any
	if b, err := os.ReadFile(file); err == nil && json.Unmarshal(b, &pkg) == nil && pkg["version"] == Version {
		return
	}
	b, _ := json.MarshalIndent(map[string]any{"name": "sbs-management-tool", "version": Version}, "", "  ")
	tmp := file + ".tmp-" + Version
	if os.WriteFile(tmp, append(b, '\n'), 0o644) == nil {
		if os.Rename(tmp, file) != nil {
			os.Remove(tmp)
		}
	}
}
