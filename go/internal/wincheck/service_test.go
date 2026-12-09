//go:build windows

package wincheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

const progName = "sbs-server-windows-amd64.exe"

// appFolder is an app folder at version 1.0.0 with 2.0.0 prepared, as the
// updater leaves it, outside C:\Users (the service's account cannot run
// from a profile).
func appFolder(t *testing.T, prog string) string {
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	dir := tempDir(t, "sbs-service-")
	version := func(d, v string) {
		copyDir(t, filepath.Join(root, "public"), filepath.Join(d, "public"))
		copyDir(t, filepath.Join(root, "rules"), filepath.Join(d, "rules"))
		copyFile(t, prog, filepath.Join(d, "bin", progName))
		write(t, filepath.Join(d, "package.json"), `{"version":"`+v+`"}`)
	}
	version(dir, "1.0.0")
	version(filepath.Join(dir, "updates", "staging", "2.0.0"), "2.0.0")
	write(t, filepath.Join(dir, "updates", "pending.json"), `{"action":"install","version":"2.0.0","from":"1.0.0","staged":"staging/2.0.0"}`)
	return dir
}

func scQuery() (string, bool) {
	out, err := exec.Command("sc.exe", "query", "SBSManagementTool").CombinedOutput()
	return string(out), err == nil
}

// The Go Windows service (internal/service), for real: installed with
// -service install from a copy in daemon\ (so the update swap can rename
// bin\ while the install still waits), it swaps in a prepared update and
// answers as the new version, stops and starts with Windows' service
// control, and is removed by -service uninstall. Needs SBS_SERVICE_SMOKE=1,
// SBS_SERVER_EXE naming the built program, and an administrator.
func TestTheServiceInstallsUpdatesStopsStartsAndUninstalls(t *testing.T) {
	prog := os.Getenv("SBS_SERVER_EXE")
	if os.Getenv("SBS_SERVICE_SMOKE") == "" || prog == "" {
		t.Skip("set SBS_SERVICE_SMOKE=1 and SBS_SERVER_EXE (Windows, as administrator)")
	}
	dir := appFolder(t, prog)
	port := freePort(t)
	url := "http://127.0.0.1:" + itoa(port) + "/"
	exe := filepath.Join(dir, "bin", progName)
	log := func() string {
		if s := read(filepath.Join(dir, "daemon", "sbs-service.log")); s != "" {
			return s
		}
		return "(no service log)"
	}
	func() {
		defer func() {
			cmd := exec.Command(exe, "-service", "uninstall", "-app", dir)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("uninstall: %v\n%s", err, out)
			}
		}()
		installer := filepath.Join(dir, "daemon", "sbs-install.exe")
		copyFile(t, exe, installer)
		cmd := exec.Command(installer, "-service", "install", "-app", dir)
		cmd.Dir, cmd.Env = dir, env(port, false)
		out, err := cmd.CombinedOutput()
		said := string(out)
		if err != nil || !strings.Contains(said, "SBS Management Tool service is running") {
			t.Fatalf("install: %v\n%s\n%s", err, said, log())
		}
		if q, _ := scQuery(); !strings.Contains(q, "RUNNING") {
			t.Fatalf("not running: %s", q)
		}
		// The update the starter found at start is in, and the new version answers.
		if !until(func() bool { return answers(url) }, 30*time.Second) {
			t.Fatalf("it does not answer\n%s", log())
		}
		if v := versionIn(dir); v != "2.0.0" {
			t.Errorf("version %s\n%s", v, log())
		}
		if b := jsonOf(read(filepath.Join(dir, "updates", "applied.json")))["boots"]; b != float64(1) {
			t.Errorf("boots %v\n%s", b, log())
		}
		if _, err := os.Stat(filepath.Join(dir, "daemon", "sbs-service.exe")); err != nil {
			t.Error("no daemon\\sbs-service.exe")
		}
		ents, _ := os.ReadDir(filepath.Join(dir, "updates", "run"))
		copied := false
		for _, e := range ents {
			copied = copied || regexp.MustCompile(`^sbs-start-\d+\.exe$`).MatchString(e.Name())
		}
		if !copied {
			t.Error("the starter does not run from a copy")
		}
		if st := getAPI(dir, url+"api/update/status"); st == nil || jsonOf(st.text)["current"] != "2.0.0" {
			t.Errorf("update status %v", st)
		}
		// Windows' stop stops the server; start brings it back.
		exec.Command("sc.exe", "stop", "SBSManagementTool").Run()
		if !until(func() bool { q, _ := scQuery(); return !answers(url) && strings.Contains(q, "STOPPED") }, 40*time.Second) {
			t.Fatalf("it did not stop\n%s", log())
		}
		exec.Command("sc.exe", "start", "SBSManagementTool").Run()
		if !until(func() bool { return answers(url) }, 30*time.Second) {
			t.Fatalf("it does not answer again\n%s", log())
		}
		if !regexp.MustCompile(`Service started[\s\S]*Service stopped[\s\S]*Service started`).MatchString(log()) {
			t.Errorf("the log:\n%s", log())
		}
	}()
	if _, ok := scQuery(); ok {
		t.Error("the service is still there")
	}
	if !until(func() bool { return !answers(url) }, 20*time.Second) {
		t.Error("the server did not stop with it")
	}
	removeAll(dir)
}

// The way the old start.bat ran it: the program copied to
// daemon\sbs-run.exe and run with -run takes in a prepared update (bin\ is
// renamed while it runs) and answers as the new version; when it ends, the
// server ends with it.
func TestRunFromACopyTakesInAnUpdateAndAnswers(t *testing.T) {
	prog := os.Getenv("SBS_SERVER_EXE")
	if os.Getenv("SBS_SERVICE_SMOKE") == "" || prog == "" {
		t.Skip("set SBS_SERVICE_SMOKE=1 and SBS_SERVER_EXE (Windows)")
	}
	dir := appFolder(t, prog)
	port := freePort(t)
	url := "http://127.0.0.1:" + itoa(port) + "/"
	run := filepath.Join(dir, "daemon", "sbs-run.exe")
	copyFile(t, filepath.Join(dir, "bin", progName), run)
	var out syncBuf
	cmd := exec.Command(run, "-run", "-app", dir)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env(port, true), &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	func() {
		defer cmd.Process.Kill()
		if !until(func() bool { return answers(url) }, 30*time.Second) {
			t.Fatalf("it does not answer\n%s", out.String())
		}
		if v := versionIn(dir); v != "2.0.0" {
			t.Errorf("version %s\n%s", v, out.String())
		}
		if !strings.Contains(out.String(), "Installed 2.0.0") {
			t.Errorf("output:\n%s", out.String())
		}
	}()
	cmd.Wait()
	if !until(func() bool { return !answers(url) }, 20*time.Second) {
		t.Error("the server did not end with it")
	}
	removeAll(dir)
}
