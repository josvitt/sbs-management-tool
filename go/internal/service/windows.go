//go:build windows

package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/starter"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	// Name is the service's name; DisplayName what the Services window shows.
	Name        = "SBSManagementTool"
	DisplayName = "SBS Management Tool"
	Description = "SBS Management Tool - Cisco Catalyst 1200/1300 management over SNMP/SSH/serial. " +
		"Collects switch health, alerts, traps and syslog on its own, with no browser open."
	// ExeName is the program's copy in daemon/ that Windows runs.
	ExeName = "sbs-service.exe"
	// localServiceSID is LocalService by SID, so the grant works whatever the
	// language of Windows.
	localServiceSID = "*S-1-5-19"
)

// ---- running as the service ----

type handler struct{ appDir string }

func (h handler) logLine(m string) {
	f, err := OpenLog(h.appDir)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "[%s] [INFO] [service] %s\r\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), m)
}

func (h handler) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending}
	stop := make(chan struct{})
	done := make(chan int, 1)
	host := Host{AppDir: h.appDir, Log: h.logLine, Copy: true}
	h.logLine("Service started")
	go func() { done <- host.Run(stop) }()
	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				s <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				s <- svc.Status{State: svc.StopPending, WaitHint: uint32((StopWait + 5*time.Second) / time.Millisecond)}
				close(stop)
				<-done
				h.logLine("Service stopped")
				return false, 0
			}
		case code := <-done:
			// The starter cannot run: a service-specific error, so Windows'
			// recovery starts the service again.
			h.logLine("Service ends (code " + fmt.Sprint(code) + ")")
			return true, uint32(code)
		}
	}
}

// RunService is `-service run`: what Windows starts.
func RunService(appDir string) error {
	is, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !is {
		return errors.New("-service run is what Windows starts; to run the app yourself open the program, or run it with -tray (no window, an icon by the clock)")
	}
	return svc.Run(Name, handler{appDir})
}

// ---- install and uninstall ----

func connect() (*mgr.Mgr, error) {
	m, err := mgr.Connect()
	if err != nil {
		return nil, errors.New("Could not open the Windows service manager (" + err.Error() + "). Run the install as administrator.")
	}
	return m, nil
}

// stopAndDelete stops a service of that name if there is one and removes
// it, waiting until Windows has; false when there was none.
func stopAndDelete(m *mgr.Mgr, name string, say func(string)) (bool, error) {
	s, err := m.OpenService(name)
	if err != nil {
		return false, nil
	}
	if st, err := s.Query(); err == nil && st.State != svc.Stopped {
		say("Stopping the service " + name + "...")
		_, _ = s.Control(svc.Stop)
		for end := time.Now().Add(45 * time.Second); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
			if st, err := s.Query(); err != nil || st.State == svc.Stopped {
				break
			}
		}
	}
	err = s.Delete()
	s.Close()
	if err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return true, errors.New("Could not remove the service " + name + ": " + err.Error())
	}
	// Removed once no handle is open; wait for that.
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		s, err := m.OpenService(name)
		if err != nil {
			return true, nil
		}
		s.Close()
	}
	return true, errors.New("Windows has not finished removing the service " + name + ". Close the Services window if it is open, and run this again.")
}

// Install is `-service install` (install-service): the service of the
// folder appDir, running the copy of exe in daemon/.
func Install(appDir, exe string, o InstallOptions) error {
	say := o.Say
	if say == nil {
		say = func(string) {}
	}
	// LocalService cannot open a profile; LocalSystem can, but the profile's
	// owner (or, in C:\Users\Public, everyone) could then change the
	// programs it runs as SYSTEM.
	if p := UserProfileFolder(appDir, nil); p != "" {
		why := []string{"The service runs as the LocalService account, which cannot open that",
			"profile, so it would stop as soon as it started. Nothing was installed."}
		if o.LocalSystem {
			why = []string{"A service running as LocalSystem from there would run programs that the",
				"profile's owner can change. Nothing was installed."}
		}
		return errors.New(strings.Join(append(append([]string{
			"This folder is inside the user profile " + p + ":",
			"  " + appDir}, why...),
			"",
			"Move the whole folder somewhere outside C:\\Users, for example",
			"  C:\\sbs-management-tool",
			"and install the service again from there (sbs-management-tool.exe",
			"install-service, as administrator). Your saved switches, key, history",
			"and logs move with the folder.",
			"If a service from this folder is already installed, remove it first",
			"(sbs-management-tool.exe uninstall-service).",
		), "\r\n"))
	}
	// Before anything changes: a file another account owns would stay
	// theirs to change after the lock (LockFolder checks again).
	if me, err := currentUser(); err == nil {
		if found, _ := foreignOwned(appDir, me); len(found) > 0 {
			return errForeign(appDir, found)
		}
	}
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if found, err := stopAndDelete(m, Name, say); err != nil {
		return err
	} else if found {
		say("Removed the service installed before, to install it again.")
	}

	target := filepath.Join(appDir, "daemon", ExeName)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Clean(exe), filepath.Clean(target)) {
		if err := copyFile(exe, target); err != nil {
			return errors.New("Could not copy the program to " + target + ": " + err.Error())
		}
	}

	account := "NT AUTHORITY\\LocalService"
	if o.LocalSystem {
		account = "LocalSystem"
		say("SBS_SERVICE_ACCOUNT=LocalSystem: the service runs as LocalSystem.")
	}
	if UserProfileFolder(appDir, nil) == "" {
		// The folder holds the vault key, the saved switches, configuration
		// backups and the program the service runs: only administrators,
		// SYSTEM and the service may open it, so another person signed in
		// to this PC can neither read a switch's password nor swap the
		// program. A folder inside a user profile is private already.
		if err := LockFolder(appDir); err != nil {
			return errors.New("Could not limit who can open this folder: " + err.Error())
		}
		say("This folder can now be opened only by administrators and the service.")
	}
	cfg := mgr.Config{DisplayName: DisplayName, Description: Description, StartType: mgr.StartAutomatic}
	if !o.LocalSystem {
		cfg.ServiceStartName = account
	}
	s, err := m.CreateService(Name, target, cfg, "-service", "run", "-app", appDir)
	if err != nil {
		return errors.New("Could not create the service: " + err.Error())
	}
	defer s.Close()
	// Started again 5 s after it ends with an error, every time.
	restart := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: RestartWait}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{restart, restart, restart}, 24*60*60); err != nil {
		say("Could not set the service to restart after a failure: " + err.Error())
	}
	if env := serviceEnv(o.Env); len(env) > 0 {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+Name, registry.SET_VALUE)
		if err == nil {
			err = k.SetStringsValue("Environment", env)
			k.Close()
		}
		if err != nil {
			say("Could not give the service " + strings.Join(env, " ") + ": " + err.Error())
		}
	}
	say("Service installed (account: " + map[bool]string{true: "LocalSystem", false: "LocalService"}[o.LocalSystem] + "). Starting it...")
	if err := s.Start(); err != nil {
		return errors.New("The service was installed but did not start: " + err.Error())
	}
	return nil
}

// serviceEnv is the installer's PORT and SBS_BIND, for the service.
func serviceEnv(env []string) []string {
	out := []string{}
	for _, kv := range env {
		if strings.HasPrefix(kv, "PORT=") || strings.HasPrefix(kv, "SBS_BIND=") {
			if !strings.HasSuffix(kv, "=") {
				out = append(out, kv)
			}
		}
	}
	return out
}

// Uninstall is `-service uninstall` (uninstall-service): this folder's
// service. The data stays.
func Uninstall(appDir string, say func(string)) error {
	if say == nil {
		say = func(string) {}
	}
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	found, err := stopAndDelete(m, Name, say)
	if err != nil {
		return err
	}
	if found {
		say("Service removed.")
	} else {
		say("No SBS Management Tool service was installed.")
	}
	for _, n := range []string{ExeName, "sbs-install.exe"} {
		_ = os.Remove(filepath.Join(appDir, "daemon", n))
	}
	if folderLocked(appDir) {
		// Private to the account that removed the service, administrators
		// and SYSTEM, as the app makes it when it runs by the clock: not
		// open to every account on the PC again.
		me, err := currentUser()
		if err == nil {
			err = privateTo(appDir, me)
		}
		if err != nil {
			say("Could not give this folder back to you: " + err.Error())
		} else {
			say("This folder is now private to you and administrators.")
		}
	}
	return nil
}

// lockedDACL is who may open a locked folder, in SDDL so it works in any
// language of Windows: Administrators (BA) and SYSTEM (SY) in full,
// LocalService (LS, the service) to change files (Modify, 0x1301bf), each
// passed down to everything inside. Protected (P): nothing is inherited
// from the folder above. Nobody else, not even to read.
const lockedDACL = "D:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)(A;OICI;0x1301bf;;;LS)"

func icacls(args ...string) error {
	c := exec.Command("icacls", args...)
	starter.Hide(c) // no console window when installed from the tray (no console)
	out, err := c.CombinedOutput()
	if err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return nil
}

// LockFolder makes dir and everything in it private to lockedDACL: dir's
// whole DACL is replaced (the rights it inherited, Users and Authenticated
// Users, go), and any a file in it carries of its own are replaced by what
// dir passes down.
//
// It refuses a folder holding anything another account owns (the owner of
// a file may always change its permissions, so a lock would not hold it),
// and then makes Administrators the owner of everything in it.
func LockFolder(dir string) error {
	me, err := currentUser()
	if err != nil {
		return err
	}
	found, err := foreignOwned(dir, me)
	if err != nil {
		return err
	}
	if len(found) > 0 {
		return errForeign(dir, found)
	}
	if err := icacls(dir, "/setowner", "*S-1-5-32-544", "/T", "/C", "/Q"); err != nil {
		return errors.New("Could not make Administrators the owner of this folder: " + err.Error())
	}
	sd, err := windows.SecurityDescriptorFromString(lockedDACL)
	if err != nil {
		return err
	}
	return applyDACL(dir, sd)
}

// UnlockFolder gives dir and everything in it the permissions of the folder
// it is in again (the tests; an uninstall makes it private, privateTo).
func UnlockFolder(dir string) error {
	return icacls(dir, "/reset", "/T", "/C", "/Q")
}

// folderLocked says whether dir's permissions no longer come from its parent.
func folderLocked(dir string) bool {
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	ctl, _, err := sd.Control()
	return err == nil && ctl&windows.SE_DACL_PROTECTED != 0
}
