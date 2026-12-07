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
