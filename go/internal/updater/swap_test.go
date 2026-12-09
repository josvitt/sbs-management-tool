package updater

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func quiet(string) {}

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func text(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// An installed app at version 1.0.0 with every kind of data an update must keep.
func installedApp(t *testing.T) (string, map[string]string) {
	app := t.TempDir()
	put(t, filepath.Join(app, "package.json"), `{"version":"1.0.0"}`)
	put(t, filepath.Join(app, "server.js"), "// v1.0.0")
	put(t, filepath.Join(app, "old-only.js"), "dropped in 2.0.0")
	put(t, filepath.Join(app, "bin", "sbs-server"), "server v1")
	keep := map[string]string{
		"state.enc": "vault", ".state-key": "key", "history.json": "{}", "layouts.json": "{}",
		"known-hosts.json": "{}", "logs/app.log": "log", "logs/events/10.0.0.1.log": "event",
		"config-history/10.0.0.1/x.enc": "cfg", "daemon/sbsmanagementtool.exe": "winsw",
		"state.enc.unreadable-123": "old vault", "updates/run/sbs-start.exe": "the running starter",
	}
	for f, s := range keep {
		put(t, filepath.Join(app, filepath.FromSlash(f)), s)
	}
	return app, keep
}

func stage(t *testing.T, app, version, from string, files map[string]string) {
	dir := filepath.Join(app, "updates", "staging", version)
	put(t, filepath.Join(dir, "package.json"), `{"version":"`+version+`"}`)
	put(t, filepath.Join(dir, "server.js"), "// v"+version)
	put(t, filepath.Join(dir, "bin", "sbs-server"), "server v"+version)
	for f, s := range files {
		put(t, filepath.Join(dir, f), s)
	}
	if err := WriteJSON(filepath.Join(app, "updates", "pending.json"),
		map[string]any{"action": "install", "version": version, "from": from, "staged": "staging/" + version}); err != nil {
		t.Fatal(err)
	}
}

func assertKept(t *testing.T, app string, keep map[string]string) {
	t.Helper()
	for f, s := range keep {
		if got := text(t, filepath.Join(app, filepath.FromSlash(f))); got != s {
			t.Fatalf("%s must be untouched: %q", f, got)
		}
	}
}

func TestNoUpdatesFolder(t *testing.T) {
	app := t.TempDir()
	if StartUp(app, quiet) != 0 {
		t.Fatal("did something")
	}
}

func TestSwapInKeepsData(t *testing.T) {
	app, keep := installedApp(t)
	stage(t, app, "2.0.0", "1.0.0", map[string]string{"state.enc": "a release must never bring this"})
	if StartUp(app, quiet) != Restart {
		t.Fatal("no restart")
	}
	if text(t, filepath.Join(app, "server.js")) != "// v2.0.0" || text(t, filepath.Join(app, "bin", "sbs-server")) != "server v2.0.0" {
		t.Fatal("not swapped in")
	}
	assertKept(t, app, keep)
	if text(t, filepath.Join(app, "updates", "backup", "1.0.0", "server.js")) != "// v1.0.0" {
		t.Fatal("old version not parked")
	}
	a := ReadJSON(filepath.Join(app, "updates", "applied.json"))
	if a["version"] != "2.0.0" || a["confirmed"] != false || a["backup"] != "backup/1.0.0" {
		t.Fatal(a)
	}
	if ReadJSON(filepath.Join(app, "updates", "status.json"))["kind"] != "installed" {
		t.Fatal("status")
	}
	if exists(filepath.Join(app, "updates", "pending.json")) || exists(filepath.Join(app, "updates", "staging")) {
		t.Fatal("pending or staging left")
	}
	if StartUp(app, quiet) != 0 {
		t.Fatal("the next start should only count the boot")
	}
	if ReadJSON(filepath.Join(app, "updates", "applied.json"))["boots"] != float64(1) {
		t.Fatal("boot not counted")
	}
}

func TestUnconfirmedRollsBack(t *testing.T) {
	app, keep := installedApp(t)
	stage(t, app, "2.0.0", "1.0.0", nil)
	StartUp(app, quiet)
	for i := 0; i < MaxUnconfirmedBoots; i++ {
		if StartUp(app, quiet) != 0 {
			t.Fatal("rolled back too soon", i)
		}
	}
	if StartUp(app, quiet) != Restart {
		t.Fatal("no rollback")
	}
	if text(t, filepath.Join(app, "server.js")) != "// v1.0.0" || text(t, filepath.Join(app, "old-only.js")) != "dropped in 2.0.0" {
		t.Fatal("not restored")
	}
	assertKept(t, app, keep)
	st := ReadJSON(filepath.Join(app, "updates", "status.json"))
	if st["kind"] != "rolled-back" || st["version"] != "1.0.0" || !strings.Contains(st["message"].(string), "did not stay running") {
		t.Fatal(st)
	}
	if exists(filepath.Join(app, "updates", "applied.json")) || StartUp(app, quiet) != 0 {
		t.Fatal("applied left")
	}
}

func TestConfirmedStaysAndRollbackOnRequest(t *testing.T) {
	app, keep := installedApp(t)
	stage(t, app, "2.0.0", "1.0.0", nil)
	StartUp(app, quiet)
	if !Confirm(app, quiet) || Confirm(app, quiet) {
		t.Fatal("confirm once")
	}
	for i := 0; i < 6; i++ {
		if StartUp(app, quiet) != 0 {
			t.Fatal("a confirmed version was touched")
		}
	}
	_ = WriteJSON(filepath.Join(app, "updates", "pending.json"), map[string]any{"action": "rollback"})
	if StartUp(app, quiet) != Restart || text(t, filepath.Join(app, "server.js")) != "// v1.0.0" {
		t.Fatal("rollback")
	}
	assertKept(t, app, keep)
}

func TestConfirmNeedsTheInstalledVersion(t *testing.T) {
	app, _ := installedApp(t)
	stage(t, app, "2.0.0", "1.0.0", nil)
	StartUp(app, quiet)
	put(t, filepath.Join(app, "package.json"), `{"version":"1.0.0"}`)
	if Confirm(app, quiet) {
		t.Fatal("confirmed a version that is not on disk")
	}
}

func TestDroppedFileRemovedByNextUpdate(t *testing.T) {
	app, _ := installedApp(t)
	stage(t, app, "2.0.0", "1.0.0", map[string]string{"extra.js": "only in 2"})
	StartUp(app, quiet)
	stage(t, app, "3.0.0", "2.0.0", nil)
	if StartUp(app, quiet) != Restart {
		t.Fatal("no restart")
	}
	if exists(filepath.Join(app, "extra.js")) || text(t, filepath.Join(app, "updates", "backup", "2.0.0", "extra.js")) != "only in 2" {
		t.Fatal("dropped file")
	}
}

func TestMissingStagedCopy(t *testing.T) {
	app, keep := installedApp(t)
	_ = WriteJSON(filepath.Join(app, "updates", "pending.json"), map[string]any{"action": "install", "version": "2.0.0", "from": "1.0.0", "staged": "staging/2.0.0"})
	if StartUp(app, quiet) != 0 || text(t, filepath.Join(app, "server.js")) != "// v1.0.0" {
		t.Fatal("changed")
	}
	assertKept(t, app, keep)
	st := ReadJSON(filepath.Join(app, "updates", "status.json"))
	if st["kind"] != "install-failed" || !strings.Contains(st["message"].(string), "missing") {
		t.Fatal(st)
	}
}

func TestPowerCutUndone(t *testing.T) {
	app, keep := installedApp(t)
	parked := filepath.Join(app, "updates", "backup", "1.0.0", "server.js")
	_ = os.MkdirAll(filepath.Dir(parked), 0o755)
	if err := os.Rename(filepath.Join(app, "server.js"), parked); err != nil {
		t.Fatal(err)
	}
	_ = WriteJSON(filepath.Join(app, "updates", "journal.json"), map[string]any{"done": []any{map[string]any{"from": filepath.Join(app, "server.js"), "to": parked}}})
	if StartUp(app, quiet) != Restart || text(t, filepath.Join(app, "server.js")) != "// v1.0.0" {
		t.Fatal("not undone")
	}
	if exists(filepath.Join(app, "updates", "journal.json")) || ReadJSON(filepath.Join(app, "updates", "status.json"))["kind"] != "install-failed" {
		t.Fatal("journal or status")
	}
	assertKept(t, app, keep)
}

// A move that fails part-way undoes the ones made, and the app is as it was.
func TestFailedMoveUndone(t *testing.T) {
	app, _ := installedApp(t)
	p := PathsOf(app)
	// A file is in the way of the folder the second move needs.
	put(t, filepath.Join(app, "blocker"), "x")
	err := moveAll(p, []move{
		{filepath.Join(app, "server.js"), filepath.Join(app, "updates", "y", "server.js")},
		{filepath.Join(app, "old-only.js"), filepath.Join(app, "blocker", "z")},
	})
	if err == nil {
		t.Fatal("the bad move did not fail")
	}
	if text(t, filepath.Join(app, "server.js")) != "// v1.0.0" || exists(p.Journal) {
		t.Fatal("not undone")
	}
}

// An install that fails part-way keeps the backup the last install made:
// the version before it can still be gone back to.
func TestFailedInstallKeepsTheBackup(t *testing.T) {
	app, keep := installedApp(t)
	stage(t, app, "2.0.0", "1.0.0", nil)
	if StartUp(app, quiet) != Restart {
		t.Fatal("2.0.0 not installed")
	}
	stage(t, app, "3.0.0", "2.0.0", nil)
	staging := filepath.Join(app, "updates", "staging", "3.0.0")
	rename = func(from, to string) error {
		if strings.HasPrefix(from, staging) {
			return os.ErrInvalid
		}
		return os.Rename(from, to)
	}
	defer func() { rename = os.Rename }()
	if StartUp(app, quiet) != 0 || ReadJSON(filepath.Join(app, "updates", "status.json"))["kind"] != "install-failed" {
		t.Fatal("the install did not fail")
	}
	rename = os.Rename
	if text(t, filepath.Join(app, "server.js")) != "// v2.0.0" {
		t.Fatal("2.0.0 not back in place")
	}
	if text(t, filepath.Join(app, "updates", "backup", "1.0.0", "server.js")) != "// v1.0.0" {
		t.Fatal("the backup of 1.0.0 was lost")
	}
	_ = WriteJSON(filepath.Join(app, "updates", "pending.json"), map[string]any{"action": "rollback"})
	if StartUp(app, quiet) != Restart || text(t, filepath.Join(app, "server.js")) != "// v1.0.0" {
		t.Fatal("rollback to 1.0.0")
	}
	assertKept(t, app, keep)
}
