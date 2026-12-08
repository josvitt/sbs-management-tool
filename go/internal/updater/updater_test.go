package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type entry struct {
	name, data string
	typ        byte
	link       string
}

func tarGz(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		h := &tar.Header{Name: e.name, Typeflag: typ, Mode: 0o644, Linkname: e.link, Format: tar.FormatPAX}
		if typ == tar.TypeReg {
			h.Size = int64(len(e.data))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if typ == tar.TypeReg {
			_, _ = tw.Write([]byte(e.data))
		}
	}
	_ = tw.Close()
	_ = zw.Close()
	return buf.Bytes()
}

func release(t *testing.T, version string, extra ...entry) []byte {
	top := "sbs-management-tool-v" + version + "/"
	return tarGz(t, append([]entry{
		{name: top, typ: tar.TypeDir},
		{name: top + "package.json", data: `{"name":"sbs-management-tool","version":"` + version + `"}`},
		{name: top + "bin/" + ProgramName(runtime.GOOS, runtime.GOARCH), data: "program " + version},
		{name: top + "state.enc", data: "never shipped"},
	}, extra...))
}

func TestExtractTarGz(t *testing.T) {
	dir := t.TempDir()
	long := "a/" + strings.Repeat("deep/", 30) + "file.txt"
	out, err := ExtractTarGz(tarGz(t, []entry{
		{name: "top/", typ: tar.TypeDir},
		{name: "top/readme.md", data: "hello"},
		{name: "top/" + long, data: "long path"},
		{name: "top/link", typ: tar.TypeSymlink, link: "/etc/passwd"},
	}), dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "readme.md")); string(b) != "hello" {
		t.Fatal("readme")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(long))); string(b) != "long path" {
		t.Fatal("long name")
	}
	if out.Files != 2 || out.Skipped != 1 || exists(filepath.Join(dir, "link")) {
		t.Fatalf("%+v", out)
	}
	for _, bad := range []string{"top/../../evil.txt", "/etc/evil", "top/a\\b"} {
		if _, err := ExtractTarGz(tarGz(t, []entry{{name: bad, data: "x"}}), t.TempDir(), 1); err == nil || !strings.Contains(err.Error(), "unsafe path") {
			t.Errorf("%s: %v", bad, err)
		}
	}
}

func TestBundleAsset(t *testing.T) {
	repo := "josvitt/sbs-management-tool"
	base := "https://github.com/" + repo + "/releases/download/v2.0.0/"
	rel := map[string]any{"assets": []any{
		map[string]any{"name": "sbs-management-tool-v2.0.0.tar.gz", "browser_download_url": base + "sbs-management-tool-v2.0.0.tar.gz", "size": 5.0, "digest": "SHA256:" + strings.Repeat("A", 64)},
		map[string]any{"name": "sbs-management-tool-v2.0.0.tar.gz.sha256", "browser_download_url": base + "x.sha256"},
	}}
	b := BundleAsset(rel, "2.0.0", repo)
	if b["digest"] != "sha256:"+strings.Repeat("a", 64) || b["sha256Url"] != base+"x.sha256" || b["size"] != 5.0 {
		t.Fatalf("%v", b)
	}
	if BundleAsset(rel, "2.0.0", "someone/else") != nil {
		t.Fatal("another repository's download address was taken")
	}
}

// fakeGitHub answers the updater's requests by URL.
type fakeGitHub struct {
	mu    sync.Mutex
	seen  []string
	reply map[string]func() *http.Response
}

func resp(status int, body []byte, h map[string]string) *http.Response {
	r := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}
	for k, v := range h {
		r.Header.Set(k, v)
	}
	return r
}

func (f *fakeGitHub) Do(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.seen = append(f.seen, req.URL.String())
	fn := f.reply[req.URL.String()]
	f.mu.Unlock()
	if req.Header.Get("Authorization") != "" {
		panic("a token was sent")
	}
	if fn == nil {
		return resp(404, nil, nil), nil
	}
	return fn(), nil
}

func setup(t *testing.T, current string) (string, *fakeGitHub, *Updater, chan struct{}, *[]string) {
	t.Helper()
	t.Setenv("SBS_UPDATE_REPO", "")
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"version":"`+current+`"}`), 0o644)
	gh := &fakeGitHub{reply: map[string]func() *http.Response{}}
	restarted := make(chan struct{}, 1)
	var ran []string
	u := New(Deps{AppDir: dir, Do: gh.Do, Restart: func() { restarted <- struct{}{} },
		Run: func(cmd string, args []string, wd string, env []string, timeout time.Duration, onLine func(string), fail string) (string, error) {
			ran = append(ran, cmd+" "+strings.Join(args, " ")+" in "+filepath.Base(wd))
			return "sbs-server ok\n", nil
		}})
	return dir, gh, u, restarted, &ran
}

func latestRelease(version string, gz []byte, digest bool) map[string]any {
	base := "https://github.com/josvitt/sbs-management-tool/releases/download/v" + version + "/"
	a := map[string]any{"name": BundleName(version), "browser_download_url": base + BundleName(version), "size": float64(len(gz))}
	if digest {
		sum := sha256.Sum256(gz)
		a["digest"] = "sha256:" + hex.EncodeToString(sum[:])
	}
	return map[string]any{"tag_name": "v" + version, "name": "v" + version, "body": "notes", "html_url": "https://github.com/x", "assets": []any{a,
		map[string]any{"name": BundleName(version) + ".sha256", "browser_download_url": base + BundleName(version) + ".sha256"}}}
}

func jsonResp(v any) func() *http.Response {
	return func() *http.Response { b, _ := json.Marshal(v); return resp(200, b, nil) }
}

const latestURL = "https://api.github.com/repos/josvitt/sbs-management-tool/releases/latest"

func TestCheckRecordsTheNewestRelease(t *testing.T) {
	dir, gh, u, _, _ := setup(t, "2.0.0")
	gh.reply[latestURL] = jsonResp(latestRelease("2.1.0", []byte("x"), true))
	st, err := u.Check()
	if err != nil || st["available"] != true || st["checkError"] != nil {
		t.Fatalf("%v %v", st, err)
	}
	if l := ReadJSON(filepath.Join(dir, "updates", "latest.json"))["latest"].(map[string]any); l["version"] != "2.1.0" || l["bundle"] == nil {
		t.Fatalf("%v", l)
	}
	// The same version is not offered; a failed check keeps the last release found.
	gh.reply[latestURL] = func() *http.Response { return resp(403, nil, map[string]string{"x-ratelimit-remaining": "0"}) }
	st, _ = u.Check()
	if !strings.Contains(st["checkError"].(string), "hourly limit") || st["latest"] == nil {
		t.Fatalf("%v", st)
	}
	gh.reply[latestURL] = func() *http.Response { return resp(404, nil, nil) }
	st, _ = u.Check()
	if st["checkError"] != "GitHub could not find a release in josvitt/sbs-management-tool." {
		t.Fatalf("%v", st["checkError"])
	}
	gh.reply[latestURL] = jsonResp(map[string]any{"tag_name": "nightly"})
	st, _ = u.Check()
	if st["checkError"] != `The newest release is tagged "nightly", not vX.Y.Z.` {
		t.Fatalf("%v", st["checkError"])
	}
}

func waitSettled(t *testing.T, u *Updater) {
	t.Helper()
	select {
	case <-u.Settled():
	case <-time.After(10 * time.Second):
		t.Fatal("the install did not end")
	}
}

func TestInstallFromABundle(t *testing.T) {
	dir, gh, u, restarted, ran := setup(t, "2.0.0")
	gz := release(t, "2.1.0")
	rel := latestRelease("2.1.0", gz, true)
	gh.reply[latestURL] = jsonResp(rel)
	assetURL := rel["assets"].([]any)[0].(map[string]any)["browser_download_url"].(string)
	gh.reply[assetURL] = func() *http.Response {
		return resp(302, nil, map[string]string{"Location": "https://release-assets.githubusercontent.com/x"})
	}
	gh.reply["https://release-assets.githubusercontent.com/x"] = func() *http.Response { return resp(200, gz, nil) }
	if _, err := u.Install(); err == nil || !strings.Contains(err.Error(), "Check for updates first") {
		t.Fatalf("installed before a check: %v", err)
	}
	_, _ = u.Check()
	st, err := u.Install()
	if err != nil || st["phase"] != "downloading" {
		t.Fatalf("%v %v", st, err)
	}
	if _, err := u.Install(); err == nil || err.Error() != "An update is already in progress." {
		t.Fatalf("%v", err)
	}
	waitSettled(t, u)
	select {
	case <-restarted:
	case <-time.After(5 * time.Second):
		t.Fatal("no restart asked for")
	}
	pending := ReadJSON(filepath.Join(dir, "updates", "pending.json"))
	if pending["action"] != "install" || pending["version"] != "2.1.0" || pending["from"] != "2.0.0" || pending["staged"] != filepath.Join("staging", "2.1.0") {
		t.Fatalf("%v", pending)
	}
	staged := filepath.Join(dir, "updates", "staging", "2.1.0")
	if !exists(filepath.Join(staged, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))) || exists(filepath.Join(staged, "state.enc")) {
		t.Fatal("the staged copy is wrong (a protected name came with it?)")
	}
	if len(*ran) != 1 || (*ran)[0] != filepath.Join(staged, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))+" -check -app "+staged+" in 2.1.0" {
		t.Fatalf("%v", *ran)
	}
	st = u.Status()
	p := st["progress"].(map[string]any)
	if p["state"] != "restarting" || st["phase"] != "restarting" {
		t.Fatalf("%v", p)
	}
	logText, _ := json.Marshal(p["log"])
	for _, want := range []string{"Updating from 2.0.0 to 2.1.0", "matches GitHub", "self-check ok: sbs-server ok"} {
		if !strings.Contains(string(logText), want) {
			t.Errorf("log lacks %q: %s", want, logText)
		}
	}
	last := ReadJSON(filepath.Join(dir, "updates", "last-run.json"))
	if last["state"] != "restarting" || ReadJSON(filepath.Join(dir, "updates", "timings.json"))["steps"] == nil {
		t.Fatalf("%v", last)
	}

	// After the swap the new version finishes the run; as another version it fails it.
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"version":"2.1.0"}`), 0o644)
	u2 := New(Deps{AppDir: dir, Do: gh.Do})
	u2.finishRestart()
	if r := ReadJSON(filepath.Join(dir, "updates", "last-run.json")); r["state"] != "done" {
		t.Fatalf("%v", r["state"])
	}
}

func TestAFailedInstallChangesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		gz     func(t *testing.T) []byte
		digest string
		where  string
		want   string
	}{
		"checksum": {gz: func(t *testing.T) []byte { return release(t, "2.1.0") }, digest: "sha256:" + strings.Repeat("0", 64), want: "does not match the release's checksum"},
		"version":  {gz: func(t *testing.T) []byte { return release(t, "2.2.0") }, want: "says version 2.2.0, not 2.1.0"},
		"redirect": {gz: func(t *testing.T) []byte { return release(t, "2.1.0") }, where: "https://evil.example/x", want: "somewhere unexpected"},
		"no program": {gz: func(t *testing.T) []byte {
			return tarGz(t, []entry{{name: "t/package.json", data: `{"version":"2.1.0"}`}})
		}, want: "no program for this machine"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, gh, u, _, _ := setup(t, "2.0.0")
			gz := tc.gz(t)
			rel := latestRelease("2.1.0", gz, true)
			a := rel["assets"].([]any)[0].(map[string]any)
			if tc.digest != "" {
				a["digest"] = tc.digest
			}
			gh.reply[latestURL] = jsonResp(rel)
			where := "https://objects.githubusercontent.com/x"
			if tc.where != "" {
				where = tc.where
			}
			gh.reply[a["browser_download_url"].(string)] = func() *http.Response { return resp(302, nil, map[string]string{"Location": where}) }
			gh.reply["https://objects.githubusercontent.com/x"] = func() *http.Response { return resp(200, gz, nil) }
			_, _ = u.Check()
			if _, err := u.Install(); err != nil {
				t.Fatal(err)
			}
			waitSettled(t, u)
			st := u.Status()
			if pe, _ := st["phaseError"].(string); !strings.Contains(pe, tc.want) || st["phase"] != "idle" {
				t.Fatalf("%v", st["phaseError"])
			}
			if exists(filepath.Join(dir, "updates", "pending.json")) || exists(filepath.Join(dir, "updates", "staging")) {
				t.Fatal("something was left behind")
			}
			if p := st["progress"].(map[string]any); p["state"] != "failed" {
				t.Fatalf("%v", p["state"])
			}
		})
	}
}

// A release with no bundle (one made by hand) is not offered for install.
func TestAReleaseWithoutABundleIsRefused(t *testing.T) {
	dir, gh, u, _, _ := setup(t, "2.0.0")
	rel := latestRelease("2.1.0", []byte("x"), true)
	rel["assets"] = []any{}
	gh.reply[latestURL] = jsonResp(rel)
	_, _ = u.Check()
	if _, err := u.Install(); err == nil || err.Error() != "Release 2.1.0 has no sbs-management-tool-v2.1.0.tar.gz to install from." {
		t.Fatalf("%v", err)
	}
	if exists(filepath.Join(dir, "updates", "staging")) || u.Status()["phase"] != "idle" {
		t.Fatal("something was started")
	}
}

func TestTheSha256FileIsUsedWithoutADigest(t *testing.T) {
	_, gh, u, restarted, _ := setup(t, "2.0.0")
	gz := release(t, "2.1.0")
	rel := latestRelease("2.1.0", gz, false)
	gh.reply[latestURL] = jsonResp(rel)
	assets := rel["assets"].([]any)
	gh.reply[assets[0].(map[string]any)["browser_download_url"].(string)] = func() *http.Response { return resp(200, gz, nil) }
	sum := sha256.Sum256(gz)
	gh.reply[assets[1].(map[string]any)["browser_download_url"].(string)] = func() *http.Response {
		return resp(200, []byte(hex.EncodeToString(sum[:])+"  bundle.tar.gz\n"), nil)
	}
	_, _ = u.Check()
	_, _ = u.Install()
	waitSettled(t, u)
	select {
	case <-restarted:
	case <-time.After(5 * time.Second):
		t.Fatalf("%v", u.Status()["phaseError"])
	}
}

func TestADownloadPastTheLimitIsAbandoned(t *testing.T) {
	_, _, u, _, _ := setup(t, "2.0.0")
	big := resp(200, nil, map[string]string{"Content-Length": "999999999"})
	if _, err := u.body(big, func() {}, nil, 1000); err == nil || !strings.Contains(err.Error(), "larger than expected") {
		t.Fatal(err)
	}
	if _, err := u.body(resp(200, bytes.Repeat([]byte("x"), 2000), nil), func() {}, nil, 1000); err == nil {
		t.Fatal("no limit without a length")
	}
}

func TestRollbackAndSettings(t *testing.T) {
	dir, _, u, restarted, _ := setup(t, "2.1.0")
	if _, err := u.RequestRollback(); err == nil || err.Error() != "There is no earlier version to go back to." {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(dir, "updates", "backup", "2.0.0"), 0o755)
	_ = WriteJSON(filepath.Join(dir, "updates", "applied.json"), map[string]any{"version": "2.1.0", "from": "2.0.0", "backup": filepath.Join("backup", "2.0.0")})
	if st := u.Status(); st["previous"].(map[string]any)["version"] != "2.0.0" {
		t.Fatalf("%v", st["previous"])
	}
	if _, err := u.RequestRollback(); err != nil {
		t.Fatal(err)
	}
	if ReadJSON(filepath.Join(dir, "updates", "pending.json"))["action"] != "rollback" {
		t.Fatal("no rollback pending")
	}
	<-restarted
	u.setPhase("idle")
	if s, _ := u.SaveSettings(map[string]any{"autoCheck": false}); s["autoCheck"] != false {
		t.Fatalf("%v", s)
	}
	if u.Status()["settings"].(map[string]any)["autoCheck"] != false {
		t.Fatal("not kept")
	}
}

func TestConfirmWhenHealthy(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"version":"2.1.0"}`), 0o644)
	_ = WriteJSON(filepath.Join(dir, "updates", "applied.json"), map[string]any{"version": "2.1.0", "from": "2.0.0", "confirmed": false})
	u := New(Deps{AppDir: dir, ConfirmHere: true, ConfirmAfter: 50 * time.Millisecond, Do: (&fakeGitHub{}).Do})
	u.Start()
	defer u.Stop()
	deadline := time.Now().Add(3 * time.Second)
	for ReadJSON(filepath.Join(dir, "updates", "applied.json"))["confirmed"] != true {
		if time.Now().After(deadline) {
			t.Fatal("not confirmed")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEstimate(t *testing.T) {
	now := 1000.0
	tr := NewRun("2.1.0", "2.0.0", map[string]any{"steps": map[string]any{"download": 2000.0}}, func() float64 { return now }, nil)
	if tr.Run.Basis != "last" || tr.Run.Steps[0].EstMs != 2000 {
		t.Fatalf("%+v", tr.Run.Steps[0])
	}
	tr.Begin("download", "")
	now += 4000
	e := Estimate(tr.Run, now)
	if e["slow"] != true {
		t.Fatalf("%v", e)
	}
	tr.Progress("download", ptr(0.5), map[string]any{"bytes": 10.0})
	e = Estimate(tr.Run, now)
	if e["remainingMs"].(float64) < 4000 || e["slow"] != false {
		t.Fatalf("%v", e)
	}
	for i := 0; i < 450; i++ {
		tr.Line("line")
	}
	if len(tr.Run.Log) != maxLog {
		t.Fatal(len(tr.Run.Log))
	}
	tr.Fail("broke")
	if e := Estimate(tr.Run, now); e["remainingMs"] != nil || tr.Run.Steps[0].State != "failed" {
		t.Fatalf("%v", e)
	}
}

// A single-file install (the program beside the data, no bin/) stages only
// its program for this machine, under its own name, and package.json.
func TestSingleFileInstallStagesTheProgramOnly(t *testing.T) {
	dir, gh, u, restarted, _ := setup(t, "2.0.0")
	_ = os.WriteFile(filepath.Join(dir, appfiles.SingleName()), []byte("program 2.0.0"), 0o755)
	gz := release(t, "2.1.0", entry{name: "sbs-management-tool-v2.1.0/bin/" + ProgramName(runtime.GOOS, runtime.GOARCH), data: "program 2.1.0"},
		entry{name: "sbs-management-tool-v2.1.0/bin/sbs-server-other", data: "another machine's"})
	rel := latestRelease("2.1.0", gz, true)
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
	staged := filepath.Join(dir, "updates", "staging", "2.1.0")
	es, _ := os.ReadDir(staged)
	names := []string{}
	for _, e := range es {
		names = append(names, e.Name())
	}
	want := []string{appfiles.SingleName(), "package.json"}
	sort.Strings(want)
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatal(names)
	}
	if b, _ := os.ReadFile(filepath.Join(staged, appfiles.SingleName())); string(b) != "program 2.1.0" {
		t.Fatal(string(b))
	}
	// The swap replaces the program and the version, and keeps the rest.
	_ = os.WriteFile(filepath.Join(dir, "state.enc"), []byte("vault"), 0o644)
	if StartUp(dir, quiet) != Restart {
		t.Fatal("no swap")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, appfiles.SingleName())); string(b) != "program 2.1.0" || ReadJSON(filepath.Join(dir, "package.json"))["version"] != "2.1.0" {
		t.Fatal("not swapped in")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "updates", "backup", "2.0.0", appfiles.SingleName())); string(b) != "program 2.0.0" {
		t.Fatal("the old program was not kept to go back to")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "state.enc")); string(b) != "vault" {
		t.Fatal("data touched")
	}
}

func TestAReleaseWithoutThisMachinesProgram(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o644)
	if err := keepSingle(dir, "x"); err == nil || !strings.Contains(err.Error(), "no program for this machine") {
		t.Fatal(err)
	}
}
