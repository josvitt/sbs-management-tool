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
)

// doubleClick starts exe as a double-click does: no arguments, from its
// own folder, with nowhere to write. The program hands over and ends; the
// copy writes to daemon\sbs-run.log.
type started struct {
	cmd    *exec.Cmd
	exited chan int
	log    string
}

func doubleClick(t *testing.T, exe string, e []string) *started {
	c := exec.Command(exe)
	c.Dir, c.Env = filepath.Dir(exe), e
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	s := &started{cmd: c, exited: make(chan int, 1), log: filepath.Join(filepath.Dir(exe), "daemon", "sbs-run.log")}
	go func() { c.Wait(); s.exited <- c.ProcessState.ExitCode() }()
	return s
}

func (s *started) text() string { return read(s.log) }

// The single-file download (scripts/build-bundle.sh) on its own in a
// folder: opened with no arguments, it hands over to a copy in daemon\
// that runs with no window (an icon by the clock), serves the page it
// carries, writes its version to package.json, and takes in a prepared
// update of itself. A second start while it runs starts nothing more.
// Needs SBS_SINGLE_EXE naming the built sbs-management-tool.exe.
func TestTheSingleExeRunsAloneAndUpdatesItself(t *testing.T) {
	built := os.Getenv("SBS_SINGLE_EXE")
	if built == "" {
		t.Skip("set SBS_SINGLE_EXE to the built sbs-management-tool.exe (Windows)")
	}
	built, _ = filepath.Abs(built)
	dir := tempDir(t, "sbs-single-")
	exe := filepath.Join(dir, "sbs-management-tool.exe")
	copyFile(t, built, exe)
	vout, _ := exec.Command(exe, "-version").Output()
	version := strings.TrimSpace(string(vout))
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(version) {
		t.Fatalf("-version said %q", version)
	}
	port := freePort(t)
	url := "http://127.0.0.1:" + itoa(port) + "/"
	e := env(port, true)
	defer func() {
		endRun()
		until(func() bool { return !answers(url) }, 20*time.Second)
		removeAll(dir)
	}()

	out := doubleClick(t, exe, e)
	if !until(func() bool { return answers(url) }, 30*time.Second) {
		t.Fatalf("it does not answer\n%s", out.text())
	}
	if p := get(url); p == nil || p.status != 200 || !strings.Contains(p.text, "<title>SBS Management Tool") {
		t.Errorf("the page: %v", p)
	}
	if r := get(url + "mib/oid-db.json"); r == nil || r.status != 200 {
		t.Error("the MIB database does not come from inside the program")
	}
	if v := versionIn(dir); v != version {
		t.Errorf("package.json says %q", v)
	}
	if st := getAPI(dir, url+"api/update/status"); st == nil || jsonOf(st.text)["current"] != version {
		t.Errorf("update status %v", st)
	}
	if _, err := os.Stat(filepath.Join(dir, "daemon", "sbs-run.exe")); err != nil {
		t.Error("it does not run from a copy")
	}
	select {
	case c := <-out.exited:
		if c != 0 {
			t.Errorf("the program opened ended with %d", c)
		}
	case <-time.After(20 * time.Second):
		t.Error("the program opened did not end once it handed over")
	}
	if !strings.Contains(out.text(), "[tray] Started in the notification area") {
		t.Errorf("log:\n%s", out.text())
	}
	// Started again while it runs (no browser in CI, so -tray without
	// -open): it ends at once and no second copy runs.
	again := exec.Command(exe, "-tray", "-app", dir)
	again.Env = e
	if err := again.Run(); err != nil {
		t.Errorf("a second start: %v", err)
	}
	if n := runCount(); n != 1 {
		t.Errorf("%d copies run", n)
	}
	for _, n := range []string{"public", "rules", "bin", "node_modules"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			t.Errorf("%s is beside it", n)
		}
	}
	endRun()
	if !until(func() bool { return !answers(url) }, 20*time.Second) {
		t.Fatal("it did not stop")
	}

	// An update the updater prepared for a single-file install: the program and the version.
	staged := filepath.Join(dir, "updates", "staging", "99.0.0")
	copyFile(t, built, filepath.Join(staged, "sbs-management-tool.exe"))
	write(t, filepath.Join(staged, "package.json"), `{"version":"99.0.0"}`)
	write(t, filepath.Join(dir, "updates", "pending.json"), `{"action":"install","version":"99.0.0","from":"`+version+`","staged":"staging/99.0.0"}`)
	out = doubleClick(t, exe, e)
	if !until(func() bool { return answers(url) }, 30*time.Second) {
		t.Fatalf("it does not answer after the update\n%s", out.text())
	}
	if !strings.Contains(out.text(), "Installed 99.0.0") {
		t.Errorf("log:\n%s", out.text())
	}
	if v := jsonOf(read(filepath.Join(dir, "updates", "applied.json")))["version"]; v != "99.0.0" {
		t.Errorf("applied %v", v)
	}
	if _, err := os.Stat(filepath.Join(dir, "updates", "backup", version, "sbs-management-tool.exe")); err != nil {
		t.Error("the old program is not kept to go back to")
	}
}
