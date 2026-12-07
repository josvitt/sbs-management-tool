package updater

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
)

// A folder install at 2.0.0: bin\'s program, the page, the helpers, Node's
// leftovers, the data, and a file the person put there themselves.
func folderInstall(t *testing.T, dir string) {
	t.Helper()
	for f, s := range map[string]string{
		"bin/" + ProgramName(runtime.GOOS, runtime.GOARCH): "program 2.0.0",
		"public/index.html":     "page",
		"rules/never-read.json": "{}",
		"start.bat":             "bat",
		"install-service.bat":   "bat",
		"server.js":             "node",
		"launcher.js":           "node",
		"node_modules/node-windows/lib/wrapper.js": "wrapper",
		"switch-ports.js":                          "from a much older zip",
		"state.enc":                                "vault",
		"logs/app.log":                             "log",
		"my-notes.txt":                             "the person's own",
	} {
		put(t, filepath.Join(dir, filepath.FromSlash(f)), s)
	}
}

// updateTo prepares version from a fake release and returns pending.json.
func updateTo(t *testing.T, gh *fakeGitHub, u *Updater, restarted chan struct{}, dir, version string) map[string]any {
	t.Helper()
	gz := release(t, version, entry{name: "sbs-management-tool-v" + version + "/bin/" + ProgramName(runtime.GOOS, runtime.GOARCH), data: "program " + version},
		entry{name: "sbs-management-tool-v" + version + "/public/index.html", data: "page " + version},
		entry{name: "sbs-management-tool-v" + version + "/start.bat", data: "bat " + version})
	rel := latestRelease(version, gz, true)
	gh.reply[latestURL] = jsonResp(rel)
	gh.reply[rel["assets"].([]any)[0].(map[string]any)["browser_download_url"].(string)] = func() *http.Response { return resp(200, gz, nil) }
	_, _ = u.Check()
	if _, err := u.Install(); err != nil {
		t.Fatal(err)
	}
	waitSettled(t, u)
	select {
	case <-restarted:
	case <-time.After(5 * time.Second):
		t.Fatal("no restart asked for", u.Status()["phaseError"])
	}
	return ReadJSON(filepath.Join(dir, "updates", "pending.json"))
}

func withConvert(t *testing.T) {
	old := convertFolders
	convertFolders = true
	t.Cleanup(func() { convertFolders = old })
}

func TestFolderInstallBecomesTheSingleProgram(t *testing.T) {
	withConvert(t)
	dir, gh, u, restarted, _ := setup(t, "2.0.0")
	folderInstall(t, dir)
	pending := updateTo(t, gh, u, restarted, dir, "2.1.0")
	if pending["convert"] != true {
		t.Fatalf("not converting: %v", pending)
	}
	if StartUp(dir, quiet) != Restart {
		t.Fatal("no swap")
	}
	es, _ := os.ReadDir(dir)
	names := []string{}
	for _, e := range es {
		names = append(names, e.Name())
	}
	if got, want := strings.Join(names, ","), strings.Join([]string{"logs", "my-notes.txt", "package.json", appfiles.SingleName(), "state.enc", "updates"}, ","); got != want {
		// os.ReadDir sorts; SingleName sorts between package.json and state.enc.
		t.Fatalf("the folder holds %s, want %s", got, want)
	}
	if text(t, filepath.Join(dir, appfiles.SingleName())) != "program 2.1.0" || ReadJSON(filepath.Join(dir, "package.json"))["version"] != "2.1.0" {
		t.Fatal("not the new program")
	}
	back := filepath.Join(dir, "updates", "backup", "2.0.0")
	for _, f := range []string{"bin", "public", "start.bat", "server.js", "node_modules", "switch-ports.js"} {
		if !exists(filepath.Join(back, f)) {
			t.Errorf("%s was not kept to go back to", f)
		}
	}
	if m := ReadJSON(filepath.Join(dir, "updates", "manifest.json")); strings.Join(strs(m["names"]), ",") != "package.json,"+appfiles.SingleName() &&
		strings.Join(strs(m["names"]), ",") != appfiles.SingleName()+",package.json" {
		t.Fatalf("manifest %v", m)
	}

	// Go back: the whole folder returns, the single program leaves.
	applied := ReadJSON(filepath.Join(dir, "updates", "applied.json"))
	if _, err := rollback(PathsOf(dir), applied, "test", quiet); err != nil {
		t.Fatal(err)
	}
	if text(t, filepath.Join(dir, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))) != "program 2.0.0" || text(t, filepath.Join(dir, "start.bat")) != "bat" ||
		!exists(filepath.Join(dir, "node_modules", "node-windows", "lib", "wrapper.js")) || exists(filepath.Join(dir, appfiles.SingleName())) {
		t.Fatal("the folder did not come back")
	}
	if text(t, filepath.Join(dir, "state.enc")) != "vault" || text(t, filepath.Join(dir, "my-notes.txt")) != "the person's own" {
		t.Fatal("data touched")
	}
}

func TestFolderStaysAFolder(t *testing.T) {
	cases := map[string]func(dir string, u *Updater){
		"node-windows service": func(dir string, u *Updater) {
			put(t, filepath.Join(dir, "daemon", "sbsmanagementtool.xml"), "<service/>")
		},
		"service from 2.74.0": func(dir string, u *Updater) {
			put(t, filepath.Join(dir, "daemon", "sbs-service.exe"), "old")
			wrap(u, func(string) (string, error) { return "", errors.New("flag provided but not defined: -version") })
		},
		"service saying 2.74.9": func(dir string, u *Updater) {
			put(t, filepath.Join(dir, "daemon", "sbs-service.exe"), "old")
			wrap(u, func(string) (string, error) { return "2.74.9\n", nil })
		},
	}
	for name, prep := range cases {
		t.Run(name, func(t *testing.T) {
			withConvert(t)
			dir, gh, u, restarted, _ := setup(t, "2.0.0")
			folderInstall(t, dir)
			prep(dir, u)
			pending := updateTo(t, gh, u, restarted, dir, "2.1.0")
			if pending["convert"] != nil {
				t.Fatalf("converted: %v", pending)
			}
			if StartUp(dir, quiet) != Restart {
				t.Fatal("no swap")
			}
			if text(t, filepath.Join(dir, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))) != "program 2.1.0" || exists(filepath.Join(dir, appfiles.SingleName())) {
				t.Fatal("not a folder update")
			}
		})
	}
}

func TestServiceFrom275Converts(t *testing.T) {
	withConvert(t)
	dir, gh, u, restarted, _ := setup(t, "2.0.0")
	folderInstall(t, dir)
	put(t, filepath.Join(dir, "daemon", "sbs-service.exe"), "2.76")
	wrap(u, func(string) (string, error) { return "2.76.0\r\n", nil })
	if pending := updateTo(t, gh, u, restarted, dir, "2.1.0"); pending["convert"] != true {
		t.Fatalf("not converting: %v", pending)
	}
}

// Where folders are not converted (Linux), a folder install updates as a folder.
func TestNoConversionOffWindows(t *testing.T) {
	old := convertFolders
	convertFolders = false
	t.Cleanup(func() { convertFolders = old })
	dir, gh, u, restarted, _ := setup(t, "2.0.0")
	folderInstall(t, dir)
	if pending := updateTo(t, gh, u, restarted, dir, "2.1.0"); pending["convert"] != nil {
		t.Fatalf("converted: %v", pending)
	}
}

// wrap answers the service program's -version with answer, and the rest as before.
func wrap(u *Updater, answer func(cmd string) (string, error)) {
	run := u.d.Run
	u.d.Run = func(cmd string, args []string, wd string, env []string, timeout time.Duration, onLine func(string), fail string) (string, error) {
		if filepath.Base(cmd) == "sbs-service.exe" {
			return answer(cmd)
		}
		return run(cmd, args, wd, env, timeout, onLine, fail)
	}
}
