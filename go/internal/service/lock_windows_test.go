//go:build windows

package service

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sidsWithAccess lists the SIDs an allow entry of file's DACL names.
func sidsWithAccess(t *testing.T, file string) map[string]bool {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(file, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		out[sid.String()+" (flags "+strconv.Itoa(int(ace.Header.AceFlags))+")"] = true
	}
	return out
}

// A locked folder lets only Administrators, SYSTEM and LocalService in, on
// the folder and on a file that was already in it (the vault key); an
// unlocked one inherits from its parent again.
func TestLockFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	key := filepath.Join(dir, ".state-key")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if folderLocked(dir) {
		t.Fatal("a new folder already counts as locked")
	}
	if err := LockFolder(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = UnlockFolder(dir) })
	if !folderLocked(dir) {
		t.Fatal("the folder still inherits its parent's permissions")
	}
	want := map[string]bool{"S-1-5-32-544": true, "S-1-5-18": true, "S-1-5-19": true}
	for _, f := range []string{dir, key} {
		got := sidsWithAccess(t, f)
		ls := false
		for e := range got {
			sid, _, _ := strings.Cut(e, " ")
			if !want[sid] {
				t.Errorf("%s: %s may still open it", f, e)
			}
			ls = ls || sid == "S-1-5-19"
		}
		if !ls {
			t.Errorf("%s: LocalService cannot open it", f)
		}
	}
	// A file the service writes later gets the same.
	later := filepath.Join(dir, "state.enc")
	if err := os.WriteFile(later, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for e := range sidsWithAccess(t, later) {
		if sid, _, _ := strings.Cut(e, " "); !want[sid] {
			t.Errorf("a new file: %s may open it", e)
		}
	}
	if err := UnlockFolder(dir); err != nil {
		t.Fatal(err)
	}
	if folderLocked(dir) {
		t.Fatal("still locked after UnlockFolder")
	}
}

func ownerOf(t *testing.T, file string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(file, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	o, _, err := sd.Owner()
	if err != nil {
		t.Fatal(err)
	}
	return o.String()
}

// The lock makes Administrators the owner of everything: an owner may
// always change an object's permissions.
func TestLockFolderTakesOwnership(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	bin := filepath.Join(dir, "bin", "sbs-server-windows-amd64.exe")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("program"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := LockFolder(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = UnlockFolder(dir) })
	for _, f := range []string{dir, filepath.Dir(bin), bin} {
		if o := ownerOf(t, f); o != "S-1-5-32-544" {
			t.Errorf("%s is owned by %s, not Administrators", f, o)
		}
	}
}

// A folder outside the person's profile, outside a drive's own temp
// folder (RUNNER_TEMP or the system drive's root).
func outsideProfile(t *testing.T) string {
	t.Helper()
	root := os.Getenv("RUNNER_TEMP")
	if root == "" || insideOwnProfile(root) {
		root = os.Getenv("SystemDrive") + `\`
	}
	dir, err := os.MkdirTemp(root, "sbs-private-")
	if err != nil || insideOwnProfile(dir) {
		t.Skip("no folder outside the profile to test in")
	}
	t.Cleanup(func() { _ = UnlockFolder(dir); _ = os.RemoveAll(dir) })
	return dir
}

// The tray makes a folder outside the profile private to the person, as
// the service install does for the service.
func TestPrivateFolder(t *testing.T) {
	dir := outsideProfile(t)
	key := filepath.Join(dir, ".state-key")
	if err := os.WriteFile(key, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PrivateFolder(dir, func(m string) { t.Error(m) }); err != nil {
		t.Fatal(err)
	}
	if !folderLocked(dir) {
		t.Fatal("the folder still inherits its parent's permissions")
	}
	me, err := currentUser()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"S-1-5-32-544": true, "S-1-5-18": true, me.String(): true}
	for _, f := range []string{dir, key} {
		for e := range sidsWithAccess(t, f) {
			if sid, _, _ := strings.Cut(e, " "); !want[sid] {
				t.Errorf("%s: %s may still open it", f, e)
			}
		}
	}
	// Once private, it is left as it is.
	if err := PrivateFolder(dir, func(m string) { t.Error(m) }); err != nil {
		t.Fatal(err)
	}
}

// A file another account put in the folder while it was open stays
// theirs to change, so neither the tray nor the service install takes the
// folder until it is gone.
func TestForeignFilesRefused(t *testing.T) {
	dir := outsideProfile(t)
	planted := filepath.Join(dir, "bin", "sbs-server-windows-amd64.exe")
	if err := os.MkdirAll(filepath.Dir(planted), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(planted, []byte("not ours"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The Users group stands in for another account.
	if err := icacls(planted, "/setowner", "*S-1-5-32-545", "/Q"); err != nil {
		t.Skip("cannot give a file another owner here (needs administrator): " + err.Error())
	}
	if err := PrivateFolder(dir, func(string) {}); err == nil || !strings.Contains(err.Error(), planted) {
		t.Fatalf("the tray took a folder with a planted program: %v", err)
	}
	if folderLocked(dir) {
		t.Fatal("the folder was changed anyway")
	}
	if err := LockFolder(dir); err == nil || !strings.Contains(err.Error(), planted) {
		t.Fatalf("the service install took a folder with a planted program: %v", err)
	}
	if err := os.Remove(planted); err != nil {
		t.Fatal(err)
	}
	if err := PrivateFolder(dir, func(string) {}); err != nil {
		t.Fatalf("with the planted file gone: %v", err)
	}
}
