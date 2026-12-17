//go:build windows

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A service install sets up this user's notifications icon: a copy of the
// program in their local settings and a sign-in start for it, both taken
// away when the service is removed.
func TestNotifierInstallAndRemove(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(t.TempDir(), "prog.exe")
	if err := os.WriteFile(exe, []byte("not really a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveNotifier(dir) })
	if notifierWanted(dir) {
		t.Fatal("wanted before the install")
	}
	got, err := InstallNotifier(dir, exe)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := NotifierPath(dir)
	if got != want || !strings.Contains(got, `SBS Management Tool\notify-`) {
		t.Fatalf("copied to %q, want %q", got, want)
	}
	if b, err := os.ReadFile(got); err != nil || string(b) != "not really a program" {
		t.Fatalf("the copy: %q %v", b, err)
	}
	if !notifierWanted(dir) || notifierWanted(t.TempDir()) {
		t.Fatal("the sign-in start is for this folder only")
	}
	if c := NotifierCommand(got, dir); !strings.HasPrefix(c, `"`+got+`" -notify -app "`) {
		t.Fatalf("command %q", c)
	}
	// Installing again (the service installed again) replaces the copy.
	if _, err := InstallNotifier(dir, exe); err != nil {
		t.Fatal("again:", err)
	}
	if err := RemoveNotifier(dir); err != nil {
		t.Fatal(err)
	}
	if notifierWanted(dir) {
		t.Fatal("still starts at sign-in")
	}
	if _, err := os.Stat(got); !os.IsNotExist(err) {
		t.Fatal("the copy is still there", err)
	}
	if err := RemoveNotifier(dir); err != nil {
		t.Fatal("removing twice:", err)
	}
}
