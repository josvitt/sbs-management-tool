package dashkey

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadMakesOneKeyAndKeepsIt(t *testing.T) {
	t.Setenv(EnvName, "")
	dir := t.TempDir()
	k, err := Load(dir)
	if err != nil || len(k) != 64 {
		t.Fatalf("%q %v", k, err)
	}
	if again, err := Load(dir); err != nil || again != k {
		t.Fatalf("a second start made another key: %q %v", again, err)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(filepath.Join(dir, FileName)); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("the key file is %v %v, want 0600", fi.Mode(), err)
		}
	}
	// A file cut short is replaced.
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := Load(dir); err != nil || len(n) != 64 || n == k {
		t.Fatalf("%q %v", n, err)
	}
}

func TestLoadTakesTheEnvironment(t *testing.T) {
	t.Setenv(EnvName, "short")
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("a short key from the environment was taken")
	}
	t.Setenv(EnvName, "0123456789abcdef0123")
	dir := t.TempDir()
	if k, err := Load(dir); err != nil || k != "0123456789abcdef0123" {
		t.Fatalf("%q %v", k, err)
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); err == nil {
		t.Fatal("a key from the environment was written to the folder")
	}
}

func TestFindAndUserCopy(t *testing.T) {
	t.Setenv(EnvName, "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	dir := t.TempDir()
	if k := Find(dir, nil); k != "" {
		t.Fatalf("a key with none made: %q", k)
	}
	k, _ := Load(dir)
	if got := Find(dir, nil); got != k {
		t.Fatalf("Find %q, want the folder's %q", got, k)
	}
	if got := Find(dir, []string{EnvName + "=fromtheenvironment1"}); got != "fromtheenvironment1" {
		t.Fatalf("Find %q, want the environment's", got)
	}
	// A service install's folder is closed to the person: their copy opens it.
	if err := SaveUserCopy(dir, k); err != nil {
		t.Fatal(err)
	}
	if err := SaveUserCopy(dir, k); err != nil {
		t.Fatalf("saving the copy again: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, FileName)); err != nil {
		t.Fatal(err)
	}
	if got := Find(dir, nil); got != k {
		t.Fatalf("Find %q from the user copy, want %q", got, k)
	}
	if got := Find(t.TempDir(), nil); got != "" {
		t.Fatalf("another folder found this one's key: %q", got)
	}
}

func TestLinkAndCookieName(t *testing.T) {
	if l := Link("http://localhost:3000/", "a+b"); l != "http://localhost:3000/?key=a%2Bb" {
		t.Fatal(l)
	}
	if l := Link("http://localhost:3000/", ""); l != "http://localhost:3000/" {
		t.Fatal(l)
	}
	if a, b := CookieName("one key......."), CookieName("another key..."); a == b || !strings.HasPrefix(a, "sbs_key_") {
		t.Fatal(a, b)
	}
	if Equal("", "") || !Equal("x", "x") || Equal("x", "y") {
		t.Fatal("Equal")
	}
}
