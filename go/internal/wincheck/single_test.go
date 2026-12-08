//go:build windows

package wincheck

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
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
	if st := get(url + "api/update/status"); st == nil || jsonOf(st.text)["current"] != version {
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

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// runName and command are internal/autostart's Name and Command.
func runName(dir string) string {
	h := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dir))))
	return "SBSManagementTool-" + hex.EncodeToString(h[:])[:12]
}

func command(prog, dir string) string { return `"` + prog + `" -tray -app "` + dir + `"` }

func runValue(name string) string {
	out, err := exec.Command("reg", "query", runKey, "/v", name).Output()
	if err != nil {
		return ""
	}
	if m := regexp.MustCompile(`REG_SZ\s+(.*)\r?\n`).FindStringSubmatch(string(out)); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// A folder install (the release bundle unpacked, with what an older folder
// release also had beside it: the page, a .bat helper, Node's launcher)
// taking an update that makes it the single program (internal/updater
// convert.go, docs/UPDATE-PROTOCOL.md section 3): started as the old
// start.bat started it, the starter swaps in sbs-management-tool.exe, moves
// the folder's release files to updates\backup\, starts the single
// program, and points the sign-in start at it. Needs SBS_BUNDLE naming the
// built .tar.gz and SBS_SINGLE_EXE the built sbs-management-tool.exe. It
// writes and removes one value under HKCU\...\Run.
func TestAFolderInstallBecomesTheSingleProgram(t *testing.T) {
	bundle, built := os.Getenv("SBS_BUNDLE"), os.Getenv("SBS_SINGLE_EXE")
	if bundle == "" || built == "" {
		t.Skip("set SBS_BUNDLE and SBS_SINGLE_EXE (Windows)")
	}
	bundle, _ = filepath.Abs(bundle)
	built, _ = filepath.Abs(built)
	tmp := tempDir(t, "sbs-folder-")
	// Windows' own tar: Git Bash's GNU tar reads D:\... as a remote host.
	sysRoot := os.Getenv("SystemRoot")
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	if out, err := exec.Command(filepath.Join(sysRoot, "System32", "tar.exe"), "-xzf", bundle, "-C", tmp).CombinedOutput(); err != nil {
		t.Fatalf("unpack: %v\n%s", err, out)
	}
	ents, _ := os.ReadDir(tmp)
	app := filepath.Join(tmp, ents[0].Name())
	version := versionIn(app)
	bin := filepath.Join(app, "bin", progName)
	single := filepath.Join(app, "sbs-management-tool.exe")
	for _, n := range []string{"bin", "node_modules"} {
		if _, err := os.Stat(filepath.Join(app, n)); err != nil {
			t.Errorf("%s is not in the bundle", n)
		}
	}
	// What a folder release before 2.80.0 also had.
	for f, text := range map[string]string{"public/index.html": "page", "start.bat": "bat", "server.js": "node"} {
		write(t, filepath.Join(app, f), text)
	}
	var released []string
	ents, _ = os.ReadDir(app)
	for _, e := range ents {
		if e.Name() != "package.json" {
			released = append(released, e.Name())
		}
	}
	write(t, filepath.Join(app, "my-notes.txt"), "the person's own")

	// The sign-in start, as the tray's Start when I sign in wrote it.
	name := runName(app)
	if err := exec.Command("reg", "add", runKey, "/v", name, "/t", "REG_SZ", "/d", command(bin, app), "/f").Run(); err != nil {
		t.Fatal(err)
	}

	// What the updater prepares for a folder install it converts.
	staged := filepath.Join(app, "updates", "staging", "99.0.0")
	copyFile(t, built, filepath.Join(staged, "sbs-management-tool.exe"))
	write(t, filepath.Join(staged, "package.json"), `{"version":"99.0.0"}`)
	pending, _ := json.Marshal(map[string]any{"action": "install", "version": "99.0.0", "from": version, "staged": "staging/99.0.0", "convert": true, "leaving": released})
	write(t, filepath.Join(app, "updates", "pending.json"), string(pending))

	port := freePort(t)
	url := "http://127.0.0.1:" + itoa(port) + "/"
	log := func() string { return read(filepath.Join(app, "daemon", "sbs-run.log")) }
	defer func() {
		endRun()
		exec.Command("reg", "delete", runKey, "/v", name, "/f").Run()
		until(func() bool { return !answers(url) }, 20*time.Second)
		removeAll(tmp)
	}()
	// As the old start.bat started it: bin\'s program with -tray.
	c := exec.Command(bin, "-tray", "-app", app)
	c.Dir, c.Env = app, env(port, true)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	go c.Wait()
	if !until(func() bool { return answers(url) }, 60*time.Second) {
		t.Fatalf("it does not answer after the update\n%s", log())
	}
	if l := log(); !strings.Contains(l, "Installed 99.0.0") || !strings.Contains(l, "now the single program") {
		t.Errorf("log:\n%s", l)
	}
	if p := get(url); p == nil || p.status != 200 || !strings.Contains(p.text, "<title>SBS Management Tool") {
		t.Errorf("the page: %v", p)
	}
	if r := get(url + "mib/oid-db.json"); r == nil || r.status != 200 {
		t.Error("the page does not come from inside the program")
	}
	left := map[string]bool{}
	ents, _ = os.ReadDir(app)
	for _, e := range ents {
		left[e.Name()] = true
	}
	backup := filepath.Join(app, "updates", "backup", version)
	for _, n := range released {
		if left[n] {
			t.Errorf("%s is still in the folder", n)
		}
		if _, err := os.Stat(filepath.Join(backup, n)); err != nil {
			t.Errorf("%s is not kept to go back to", n)
		}
	}
	for _, n := range []string{"sbs-management-tool.exe", "package.json", "my-notes.txt", "daemon", "updates"} {
		if !left[n] {
			t.Errorf("%s is gone", n)
		}
	}
	if v := jsonOf(read(filepath.Join(app, "updates", "applied.json")))["version"]; v != "99.0.0" {
		t.Errorf("applied %v", v)
	}
	var manifest struct{ Names []string }
	json.Unmarshal([]byte(read(filepath.Join(app, "updates", "manifest.json"))), &manifest)
	sort.Strings(manifest.Names)
	if strings.Join(manifest.Names, ",") != "package.json,sbs-management-tool.exe" {
		t.Errorf("manifest %v", manifest.Names)
	}
	if v := runValue(name); v != command(single, app) {
		t.Errorf("the sign-in start runs %q", v)
	}
}
