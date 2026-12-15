//go:build windows

package service

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Owners that may hold a file in the install folder besides the person
// running the app: Administrators, SYSTEM, LocalService (what the service
// wrote before an uninstall) and TrustedInstaller.
var trustedOwners = []string{"S-1-5-32-544", "S-1-5-18", "S-1-5-19",
	"S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"}

// currentUser is the SID of the account this program runs as.
func currentUser() (*windows.SID, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid.Copy()
}

// foreignOwned lists (up to 5) things in dir, dir included, owned by
// someone other than me and trustedOwners: what another local account
// put there while the folder was open to it, and so can still change
// after it is locked (the owner may always change an object's permissions).
func foreignOwned(dir string, me *windows.SID) ([]string, error) {
	ok := map[string]bool{}
	for _, s := range trustedOwners {
		ok[s] = true
	}
	if me != nil {
		ok[me.String()] = true
	}
	var found []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable: what the lock is for
		}
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			return nil
		}
		owner, _, err := sd.Owner()
		if err != nil || owner == nil || ok[owner.String()] {
			return nil
		}
		name := owner.String()
		if acct, dom, _, err := owner.LookupAccount(""); err == nil {
			name = dom + `\` + acct
		}
		found = append(found, p+" (owner "+name+")")
		if len(found) == 5 {
			return filepath.SkipAll
		}
		return nil
	})
	return found, err
}

// errForeign says what to do about files another account owns.
func errForeign(dir string, found []string) error {
	return errors.New(strings.Join(append(append([]string{
		"Some files in " + dir + " belong to another account on this PC:",
	}, indent(found)...),
		"",
		"That account could still change them, and so change the programs this app runs.",
		"Nothing was started. Check those files, delete any you do not recognise, or",
		"download the app again into a new folder, then start it again."), "\r\n"))
}

func indent(l []string) []string {
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = "  " + s
	}
	return out
}

// PrivateFolder makes the install folder private to the person running the
// app, Administrators and SYSTEM, the first time the app starts from it
// (the tray, a double-click, -run), as the service install does for the
// service: a folder made at C:\ lets every account on the PC read the
// vault key and the saved switches, and change the programs the app runs.
// A folder inside this person's own profile is private already, and a
// folder already locked (here or by the service install) is left as it is.
//
// It refuses a folder that holds anything another account owns. A failure
// to set the permissions (a drive with none, such as FAT) is said through
// warn and the app runs on.
func PrivateFolder(dir string, warn func(string)) error {
	if folderLocked(dir) || insideOwnProfile(dir) {
		return nil
	}
	me, err := currentUser()
	if err != nil {
		warn("Could not make this folder private: " + err.Error())
		return nil
	}
	found, err := foreignOwned(dir, me)
	if err != nil {
		warn("Could not check who owns the files in this folder: " + err.Error())
	}
	if len(found) > 0 {
		return errForeign(dir, found)
	}
	if err := privateTo(dir, me); err != nil {
		warn("Could not make this folder private to you: " + err.Error())
	}
	return nil
}

// privateTo makes dir and everything in it private to the account me,
// Administrators and SYSTEM.
func privateTo(dir string, me *windows.SID) error {
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + me.String() + ")(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)")
	if err != nil {
		return err
	}
	return applyDACL(dir, sd)
}

// insideOwnProfile says dir is in the running account's own profile
// folder (C:\Users\<name>), which only that account opens.
func insideOwnProfile(dir string) bool {
	home, err := windows.GetCurrentProcessToken().GetUserProfileDirectory()
	if err != nil || home == "" {
		return false
	}
	prefix := strings.ToLower(strings.TrimSuffix(filepath.Clean(home), `\`)) + `\`
	return strings.HasPrefix(strings.ToLower(filepath.Clean(dir))+`\`, prefix)
}

// applyDACL replaces dir's whole DACL with sd's, protected, and gives
// everything in it what dir passes down.
func applyDACL(dir string, sd *windows.SECURITY_DESCRIPTOR) error {
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		return err
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range es {
		if err := icacls(filepath.Join(dir, e.Name()), "/reset", "/T", "/C", "/Q"); err != nil {
			return err
		}
	}
	return nil
}
