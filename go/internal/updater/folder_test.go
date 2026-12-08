package updater

import (
	"net/http"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
)

// A folder install at 2.0.0: bin's program, the page, the data, and a file
// the person put there themselves.
func folderInstall(t *testing.T, dir string) {
	t.Helper()
	for f, s := range map[string]string{
		"bin/" + ProgramName(runtime.GOOS, runtime.GOARCH): "program 2.0.0",
		"public/index.html":     "page",
		"rules/never-read.json": "{}",
		"state.enc":             "vault",
		"logs/app.log":          "log",
		"my-notes.txt":          "the person's own",
	} {
		put(t, filepath.Join(dir, filepath.FromSlash(f)), s)
	}
}

// updateTo prepares version from a fake release and returns pending.json.
func updateTo(t *testing.T, gh *fakeGitHub, u *Updater, restarted chan struct{}, dir, version string) map[string]any {
	t.Helper()
	gz := release(t, version, entry{name: "sbs-management-tool-v" + version + "/bin/" + ProgramName(runtime.GOOS, runtime.GOARCH), data: "program " + version},
		entry{name: "sbs-management-tool-v" + version + "/public/index.html", data: "page " + version})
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

// A folder install (bin's program, as a Linux systemd install may be)
// updates as a folder: bin's program is replaced, the data is untouched.
func TestFolderInstallUpdatesAsAFolder(t *testing.T) {
	dir, gh, u, restarted, _ := setup(t, "2.0.0")
	folderInstall(t, dir)
	updateTo(t, gh, u, restarted, dir, "2.1.0")
	if StartUp(dir, quiet) != Restart {
		t.Fatal("no swap")
	}
	if text(t, filepath.Join(dir, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))) != "program 2.1.0" || exists(filepath.Join(dir, appfiles.SingleName())) {
		t.Fatal("not a folder update")
	}
	if text(t, filepath.Join(dir, "state.enc")) != "vault" || text(t, filepath.Join(dir, "my-notes.txt")) != "the person's own" {
		t.Fatal("data touched")
	}
}
