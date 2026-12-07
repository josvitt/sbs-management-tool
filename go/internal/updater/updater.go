package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---- updater.js: check, download, prepare ----

const (
	api            = "https://api.github.com"
	checkEvery     = 24 * time.Hour
	firstCheck     = 2 * time.Minute
	confirmAfter   = 60 * time.Second
	maxDownload    = 100 * 1024 * 1024
	npmTimeout     = 15 * time.Minute
	selfCheckLimit = 60 * time.Second
	userAgent      = "sbs-management-tool-updater"
)

// githubHost is GITHUB_HOST: where a download may be redirected to.
var githubHost = regexp.MustCompile(`(?i)^https://([a-z0-9-]+\.)*github(usercontent)?\.com/`)

var (
	sha256Re  = regexp.MustCompile(`(?i)^sha256:[0-9a-f]{64}$`)
	hex64Re   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	versionRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)
	npmTgzRe  = regexp.MustCompile(`^npm http (fetch|cache) .*\.tgz`)
	selfOkRe  = regexp.MustCompile(`self-check ok`)
)

// Repo is REPO: SBS_UPDATE_REPO, else the app's own repository.
func Repo() string {
	if r := os.Getenv("SBS_UPDATE_REPO"); r != "" {
		return r
	}
	return "josvitt/sbs-management-tool"
}

// BundleName is bundleName.
func BundleName(version string) string { return "sbs-management-tool-v" + version + ".tar.gz" }

// BundleAsset is bundleAsset: the bundle among a release's assets, or nil.
func BundleAsset(release map[string]any, version, repo string) map[string]any {
	assets, _ := release["assets"].([]any)
	name := BundleName(version)
	prefix := "https://github.com/" + repo + "/releases/download/"
	okURL := func(a map[string]any) bool {
		u, ok := a["browser_download_url"].(string)
		return ok && strings.HasPrefix(u, prefix)
	}
	find := func(n string) map[string]any {
		for _, x := range assets {
			if a, ok := x.(map[string]any); ok && a["name"] == n && okURL(a) {
				return a
			}
		}
		return nil
	}
	file := find(name)
	if file == nil {
		return nil
	}
	var sumURL any
	if sum := find(name + ".sha256"); sum != nil {
		sumURL = sum["browser_download_url"]
	}
	var digest any
	if d, ok := file["digest"].(string); ok && sha256Re.MatchString(d) {
		digest = strings.ToLower(d)
	}
	var size any
	if n, ok := file["size"].(float64); ok && n != 0 {
		size = n
	}
	return map[string]any{"name": name, "url": file["browser_download_url"], "size": size, "digest": digest, "sha256Url": sumURL}
}

// RunFunc runs a program to its end: its output, or an error that names
// failMessage and the output's last lines. onLine, when given, has the
// output a line at a time as it comes.
type RunFunc func(cmd string, args []string, dir string, env []string, timeout time.Duration, onLine func(string), failMessage string) (string, error)

// Deps is what the updater touches outside itself (deps in updater.js), so
// the tests run it offline.
type Deps struct {
	AppDir string
	// Do sends a request without following redirects.
	Do      func(*http.Request) (*http.Response, error)
	Run     RunFunc
	Restart func()
	Now     Clock
	// ConfirmHere: false under the launcher, which marks an update good.
	ConfirmHere  bool
	ConfirmAfter time.Duration
	// Node is the Node program (SBS_NODE) for scripts/self-check.js.
	Node string
}

// Updater is updater.js create().
type Updater struct {
	d     Deps
	p     Paths
	files struct{ settings, latest, lastRun, timings string }

	mu         sync.Mutex
	phase      string // idle | checking | downloading | preparing | restarting
	phaseError any
	timer      *time.Timer
	tracker    *Tracker
	job        chan struct{}
}

// New is create.
func New(d Deps) *Updater {
	u := &Updater{d: d, p: PathsOf(d.AppDir), phase: "idle"}
	u.files.settings = filepath.Join(u.p.Dir, "settings.json")
	u.files.latest = filepath.Join(u.p.Dir, "latest.json")
	u.files.lastRun = filepath.Join(u.p.Dir, "last-run.json")
	u.files.timings = filepath.Join(u.p.Dir, "timings.json")
	if u.d.Do == nil {
		c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		u.d.Do = c.Do
	}
	if u.d.Run == nil {
		u.d.Run = RunChild
	}
	if u.d.Now == nil {
		u.d.Now = wallClock
	}
	if u.d.ConfirmAfter == 0 {
		u.d.ConfirmAfter = confirmAfter
	}
	return u
}

func (u *Updater) logf(format string, a ...any) { log.Printf("[update] "+format, a...) }

func (u *Updater) saveRun() {
	if u.tracker != nil {
		_ = WriteJSON(u.files.lastRun, u.tracker.Run)
	}
}

// ---- versions ----

// CurrentVersion is the version in package.json, or 0.0.0.
func (u *Updater) CurrentVersion() string {
	if pkg := ReadJSON(filepath.Join(u.d.AppDir, "package.json")); pkg != nil {
		if v, ok := pkg["version"].(string); ok && v != "" {
			return v
		}
	}
	return "0.0.0"
}

func parseVersion(v string) []int {
	m := versionRe.FindStringSubmatch(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if m == nil {
		return nil
	}
	out := make([]int, 3)
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out
}

// IsNewer says whether a is newer than b.
func IsNewer(a, b string) bool {
	x, y := parseVersion(a), parseVersion(b)
	if x == nil || y == nil {
		return false
	}
	for i := 0; i < 3; i++ {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// ---- settings ----

func (u *Updater) settings() map[string]any {
	out := map[string]any{"autoCheck": true}
	for k, v := range ReadJSON(u.files.settings) {
		out[k] = v
	}
	return out
}

// SaveSettings is saveSettings: autoCheck, when it is a boolean.
func (u *Updater) SaveSettings(patch map[string]any) (map[string]any, error) {
	next := u.settings()
	if b, ok := patch["autoCheck"].(bool); ok {
		next["autoCheck"] = b
	}
	if err := WriteJSON(u.files.settings, next); err != nil {
		return nil, err
	}
	u.schedule()
	return next, nil
}

// ---- GitHub ----

func (u *Updater) get(rawURL string, apiHeaders bool, timeout time.Duration) (*http.Response, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if apiHeaders {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	}
	res, err := u.d.Do(req)
	if err != nil {
		cancel()
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, nil, errTimeout
		}
		return nil, nil, err
	}
	return res, cancel, nil
}

var errTimeout = errors.New("timeout")

func explain(r *http.Response) string {
	st := r.StatusCode
	limited := r.Header.Get("x-ratelimit-remaining") == "0"
	switch {
	case st == 401:
		return "GitHub refused the request."
	case st == 403 || st == 429:
		if limited || st == 429 {
			return "GitHub's hourly limit for update checks from this address is used up. Try again in an hour."
		}
		return "GitHub refused the request (HTTP " + strconv.Itoa(st) + ")."
	case st == 404:
		return "GitHub could not find a release in " + Repo() + "."
	}
	return "GitHub answered HTTP " + strconv.Itoa(st) + "."
}

func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

// Check is check: GitHub's newest release, recorded in latest.json.
func (u *Updater) Check() (map[string]any, error) {
	u.mu.Lock()
	if u.phase != "idle" {
		u.mu.Unlock()
		return nil, errors.New("An update is already in progress.")
	}
	u.phase, u.phaseError = "checking", nil
	u.mu.Unlock()
	// A failed check keeps the release the last good one found.
	prior := ReadJSON(u.files.latest)["latest"]
	record := map[string]any{"checkedAt": nowISO(), "latest": prior, "error": nil}
	err := func() error {
		res, cancel, err := u.get(api+"/repos/"+Repo()+"/releases/latest", true, 30*time.Second)
		if err != nil {
			return err
		}
		// fetch follows a redirect (a renamed repository); one, to GitHub.
		if res, cancel, err = u.follow(res, cancel); err != nil {
			return err
		}
		defer cancel()
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode > 299 {
			return errors.New(explain(res))
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 10*1024*1024))
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return errTimeout
			}
			return err
		}
		var b map[string]any
		if err := json.Unmarshal(raw, &b); err != nil {
			return err
		}
		tag := ""
		if b["tag_name"] != nil {
			tag = fmt.Sprint(b["tag_name"])
		}
		version := strings.TrimPrefix(tag, "v")
		if parseVersion(version) == nil {
			return errors.New("The newest release is tagged \"" + tag + "\", not vX.Y.Z.")
		}
		name := b["name"]
		if s, _ := name.(string); s == "" {
			name = b["tag_name"]
		}
		body, _ := b["body"].(string)
		r := []rune(body)
		if len(r) > 20000 {
			body = string(r[:20000])
		}
		orNil := func(v any) any {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
			return nil
		}
		latest := map[string]any{"version": version, "tag": b["tag_name"], "name": name, "notes": body,
			"publishedAt": orNil(b["published_at"]), "url": orNil(b["html_url"]), "bundle": BundleAsset(b, version, Repo())}
		if latest["bundle"] == nil {
			latest["bundle"] = nil
		}
		record["latest"] = latest
		u.logf("Checked for updates: current %s, latest %s", u.CurrentVersion(), version)
		return nil
	}()
	if err != nil {
		msg := err.Error()
		if err == errTimeout {
			msg = "GitHub did not answer within 30 seconds."
		}
		record["error"] = msg
		u.logf("Update check failed: %s", msg)
	}
	u.mu.Lock()
	u.phase = "idle"
	u.mu.Unlock()
	_ = WriteJSON(u.files.latest, record)
	return u.Status(), nil
}

// follow is follow: one redirect, only to a GitHub host.
func (u *Updater) follow(res *http.Response, cancel context.CancelFunc) (*http.Response, context.CancelFunc, error) {
	if res.StatusCode < 300 || res.StatusCode >= 400 {
		return res, cancel, nil
	}
	loc := res.Header.Get("Location")
	res.Body.Close()
	cancel()
	if loc == "" || !githubHost.MatchString(loc) {
		return nil, nil, errors.New("GitHub sent the download somewhere unexpected.")
	}
	return u.get(loc, false, 5*time.Minute)
}

// body is body: the reply read up to limit, with progress.
func (u *Updater) body(res *http.Response, cancel context.CancelFunc, onProgress func(n float64, total *float64), limit int64) ([]byte, error) {
	defer cancel()
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, errors.New("Download failed: " + explain(res))
	}
	length, _ := strconv.ParseFloat(res.Header.Get("Content-Length"), 64)
	if length > float64(limit) {
		return nil, errors.New("The release archive is larger than expected.")
	}
	var total *float64
	if length > 0 {
		total = &length
	}
	if onProgress != nil {
		onProgress(0, total)
	}
	var out []byte
	buf := make([]byte, 64*1024)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			out = append(out, buf[:n]...)
			if int64(len(out)) > limit {
				return nil, errors.New("The release archive is larger than expected.")
			}
			if onProgress != nil {
				onProgress(float64(len(out)), total)
			}
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return nil, errors.New("The download took too long.")
			}
			return nil, err
		}
	}
}

func (u *Updater) fileGet(rawURL string) (*http.Response, context.CancelFunc, error) {
	return u.get(rawURL, false, 60*time.Second)
}

// download is the source archive: the API redirects to codeload.
func (u *Updater) download(tag string, onProgress func(float64, *float64)) ([]byte, error) {
	res, cancel, err := u.get(api+"/repos/"+Repo()+"/tarball/"+url.PathEscape(tag), true, 60*time.Second)
	if err != nil {
		return nil, err
	}
	res, cancel, err = u.follow(res, cancel)
	if err != nil {
		return nil, err
	}
	return u.body(res, cancel, onProgress, maxDownload)
}

func (u *Updater) downloadBundle(bundle map[string]any, onProgress func(float64, *float64)) ([]byte, error) {
	link, _ := bundle["url"].(string)
	if !githubHost.MatchString(link) {
		return nil, errors.New("GitHub sent the download somewhere unexpected.")
	}
	res, cancel, err := u.fileGet(link)
	if err != nil {
		return nil, err
	}
	res, cancel, err = u.follow(res, cancel)
	if err != nil {
		return nil, err
	}
	return u.body(res, cancel, onProgress, maxDownload)
}

// expectedSha256 is GitHub's digest for the bundle, else its .sha256 file.
func (u *Updater) expectedSha256(bundle map[string]any) (hexSum, from string, err error) {
	if d, ok := bundle["digest"].(string); ok && d != "" {
		return strings.TrimPrefix(d, "sha256:"), "GitHub", nil
	}
	name, _ := bundle["name"].(string)
	sumURL, _ := bundle["sha256Url"].(string)
	if sumURL == "" || !githubHost.MatchString(sumURL) {
		return "", "", errors.New("The release gives no checksum for " + name + ", so it was not installed.")
	}
	res, cancel, err := u.fileGet(sumURL)
	if err != nil {
		return "", "", err
	}
	res, cancel, err = u.follow(res, cancel)
	if err != nil {
		return "", "", err
	}
	raw, err := u.body(res, cancel, nil, 4096)
	if err != nil {
		return "", "", err
	}
	text := strings.ToLower(firstField(strings.TrimSpace(string(raw))))
	if !hex64Re.MatchString(text) {
		return "", "", errors.New("The checksum file for " + name + " could not be read.")
	}
	return text, name + ".sha256", nil
}

func firstField(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// Install is install: starts preparing the newest release and answers at
// once with the status. Refuses when there is nothing to install or an
// update is already running.
func (u *Updater) Install() (map[string]any, error) {
	u.mu.Lock()
	if u.phase != "idle" {
		u.mu.Unlock()
		return nil, errors.New("An update is already in progress.")
	}
	latest, _ := ReadJSON(u.files.latest)["latest"].(map[string]any)
	from := u.CurrentVersion()
	version, _ := latest["version"].(string)
	if latest == nil || !IsNewer(version, from) {
		u.mu.Unlock()
		return nil, errors.New("There is no newer version to install. Check for updates first.")
	}
	u.phaseError = nil
	u.phase = "downloading"
	timings := ReadJSON(u.files.timings)
	var est map[string]float64
	if latest["bundle"] != nil {
		est = map[string]float64{"dependencies": BundledDependenciesMs}
	}
	u.tracker = NewRun(version, from, timings, u.d.Now, est)
	u.tracker.Line("Updating from " + from + " to " + version)
	done := make(chan struct{})
	u.job = done
	u.mu.Unlock()
	// The answer is the install as it starts (phase downloading), read
	// before the work can move it on.
	st := u.Status()
	go func() {
		defer close(done)
		_ = u.prepare(latest, from, timings)
	}()
	return st, nil
}

// Settled is settled: a channel closed once a running install has ended.
func (u *Updater) Settled() <-chan struct{} {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.job == nil {
		c := make(chan struct{})
		close(c)
		return c
	}
	return u.job
}

// with runs fn on the tracker under the lock (the status route reads it).
func (u *Updater) with(fn func(t *Tracker)) {
	u.mu.Lock()
	defer u.mu.Unlock()
	fn(u.tracker)
}

func (u *Updater) setPhase(p string) {
	u.mu.Lock()
	u.phase = p
	u.mu.Unlock()
}

func (u *Updater) prepare(latest map[string]any, from string, timings map[string]any) (err error) {
	version, _ := latest["version"].(string)
	tag := fmt.Sprint(latest["tag"])
	dir := filepath.Join(u.p.Staging, version)
	defer func() {
		if err == nil {
			return
		}
		u.mu.Lock()
		u.phase = "idle"
		u.phaseError = err.Error()
		u.tracker.Fail(err.Error())
		u.saveRun()
		u.mu.Unlock()
		Remove(u.p.Staging)
		u.logf("Update failed; nothing was changed: %s, %s", version, err.Error())
	}()
	bundle, _ := latest["bundle"].(map[string]any)
	bname, _ := bundle["name"].(string)
	u.logf("Downloading update %s (bundle %s)", version, bname)
	u.with(func(t *Tracker) {
		if bundle != nil {
			t.Begin("download", "Downloading "+bname+" (the app with its dependencies) from GitHub")
		} else {
			t.Begin("download", "Downloading "+tag+" from GitHub (source only: this release has no bundle)")
		}
		u.saveRun()
	})
	var expected float64
	if s, ok := bundle["size"].(float64); ok && s > 0 {
		expected = s
	} else if b, ok := timings["bytes"].(float64); ok {
		expected = b
	}
	onBytes := func(n float64, total *float64) {
		of := 0.0
		if total != nil {
			of = *total
		} else {
			of = expected
		}
		u.with(func(t *Tracker) {
			var f *float64
			var ofv any
			if of > 0 {
				f = ptr(min(0.99, n/of))
				ofv = of
			}
			t.Progress("download", f, map[string]any{"bytes": n, "total": ofv, "approx": total == nil && of > 0})
		})
	}
	var gz []byte
	if bundle != nil {
		gz, err = u.downloadBundle(bundle, onBytes)
	} else {
		gz, err = u.download(tag, onBytes)
	}
	if err != nil {
		if err == errTimeout {
			err = errors.New("The download took too long.")
		}
		return err
	}
	size := float64(len(gz))
	u.with(func(t *Tracker) {
		t.Progress("download", ptr(1), map[string]any{"bytes": size, "total": size, "approx": false})
	})
	if bundle != nil {
		want, wantFrom, err := u.expectedSha256(bundle)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(gz)
		got := hex.EncodeToString(sum[:])
		if got != want {
			return errors.New("The download does not match the release's checksum (SHA-256 " + got + ", " + wantFrom + " says " + want + ").")
		}
		u.with(func(t *Tracker) { t.Line("SHA-256 " + got + " matches " + wantFrom) })
	}
	u.with(func(t *Tracker) {
		extra := ""
		if bundle != nil {
			extra = ", checksum matches"
		}
		t.End("download", "Downloaded "+strconv.Itoa(len(gz))+" bytes"+extra)
	})

	u.setPhase("preparing")
	u.with(func(t *Tracker) {
		t.Begin("unpack", "Unpacking into updates/staging/"+version)
		u.saveRun()
	})
	Remove(u.p.Staging)
	out, err := ExtractTarGz(gz, dir, 1)
	if err != nil {
		return err
	}
	u.with(func(t *Tracker) { t.End("unpack", "Unpacked "+strconv.Itoa(out.Files)+" files") })

	u.with(func(t *Tracker) { t.Begin("verify", "Checking the release says version "+version) })
	pkg := ReadJSON(filepath.Join(dir, "package.json"))
	if pkg == nil || pkg["version"] != version {
		said := "undefined"
		if pkg != nil {
			said = fmt.Sprint(pkg["version"])
			if pkg["version"] == nil {
				said = "undefined"
			}
		}
		return errors.New("The downloaded release says version " + said + ", not " + version + ".")
	}
	if names, err := os.ReadDir(dir); err == nil {
		for _, n := range names {
			if IsProtected(n.Name()) {
				Remove(filepath.Join(dir, n.Name()))
			}
		}
	}
	u.with(func(t *Tracker) { t.End("verify", "It is version "+version) })

	if bundle != nil {
		u.with(func(t *Tracker) { t.Begin("dependencies", "Checking the dependencies that came with the release") })
		lock := ReadJSON(filepath.Join(dir, "node_modules", ".package-lock.json"))
		pk, _ := lock["packages"].(map[string]any)
		if pk == nil {
			return errors.New("The release bundle has no installed dependencies (node_modules).")
		}
		n := 0
		for k := range pk {
			if k != "" {
				n++
			}
		}
		u.with(func(t *Tracker) {
			t.End("dependencies", "Included in the release: "+strconv.Itoa(n)+" packages, nothing to install")
		})
	} else if err := u.npmInstall(dir); err != nil {
		return err
	}

	u.with(func(t *Tracker) {
		t.Begin("selfcheck", "Loading every module of the new version (scripts/self-check.js)")
		u.saveRun()
	})
	said, err := u.selfCheck(dir)
	if err != nil {
		return err
	}
	if !selfOkRe.MatchString(said) {
		return errors.New("The new version failed its start-up check.")
	}
	u.with(func(t *Tracker) { t.End("selfcheck", strings.TrimSpace(said)) })

	// A single-file install takes only the program for this machine and
	// the version: the swap then replaces just those two. A folder install
	// that can becomes one (convert.go): the folder's release files leave
	// with the rest.
	pending := map[string]any{"action": "install", "version": version, "from": from, "at": nowISO()}
	if name := u.singleName(); name != "" {
		if err := keepSingle(dir, name); err != nil {
			return err
		}
		u.with(func(t *Tracker) { t.Line("A single-file install: only " + name + " and package.json are replaced") })
	} else if ok, why := u.convertible(); ok {
		name := appfiles.SingleName()
		if err := keepSingle(dir, name); err != nil {
			return err
		}
		pending["leaving"] = folderLeaving(u.d.AppDir)
		pending["convert"] = true
		u.with(func(t *Tracker) {
			t.Line("This folder install becomes the single program " + name + ": the folder's other release files move to updates/backup/" + from + ", and Go back returns them")
		})
	} else if why != "" {
		u.with(func(t *Tracker) { t.Line("This folder stays a folder install: " + why) })
	}

	rel, _ := filepath.Rel(u.p.Dir, dir)
	pending["staged"] = rel
	if err := WriteJSON(u.p.Pending, pending); err != nil {
		return err
	}
	u.with(func(t *Tracker) { _ = WriteJSON(u.files.timings, TimingsOf(t.Run, timings)) })
	u.logf("Update prepared; restarting into it: %s (from %s)", version, from)
	u.with(func(t *Tracker) {
		t.Begin("restart", "Restarting: the app swaps the new version in as it starts, then starts again")
		u.saveRun()
	})
	u.setPhase("restarting")
	time.AfterFunc(300*time.Millisecond, u.restart)
	return nil
}

func (u *Updater) restart() {
	if u.d.Restart != nil {
		u.d.Restart()
	}
}

// selfCheck is `node scripts/self-check.js` in the staged release, which
// also runs its Go server with -check. Without Node, the staged release's
// Go server for this machine is run with -check alone.
func (u *Updater) selfCheck(dir string) (string, error) {
	if u.d.Node != "" {
		return u.d.Run(u.d.Node, []string{filepath.Join("scripts", "self-check.js")}, dir, nil, selfCheckLimit, nil,
			"The new version failed its start-up check")
	}
	prog := filepath.Join(dir, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))
	said, err := u.d.Run(prog, []string{"-check", "-app", dir}, dir, nil, selfCheckLimit, nil, "The new version failed its start-up check")
	if err != nil {
		return "", err
	}
	if !strings.Contains(said, "sbs-server ok") {
		return "", errors.New("The new version failed its start-up check: " + strings.TrimSpace(said))
	}
	return "self-check ok: " + strings.TrimSpace(said), nil
}

// singleName is the program's name when this is a single-file install (the
// program beside the data, no bin/ program), else "".
func (u *Updater) singleName() string {
	if exists(filepath.Join(u.d.AppDir, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))) {
		return ""
	}
	if name := appfiles.SingleName(); exists(filepath.Join(u.d.AppDir, name)) {
		return name
	}
	return ""
}

// keepSingle turns a staged release into what a single-file install needs:
// its program for this machine, named name, and its package.json.
func keepSingle(dir, name string) error {
	prog := filepath.Join(dir, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))
	if !exists(prog) {
		return errors.New("The release has no program for this machine (" + ProgramName(runtime.GOOS, runtime.GOARCH) + ").")
	}
	if err := os.Rename(prog, filepath.Join(dir, name)); err != nil {
		return err
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range es {
		if e.Name() != name && e.Name() != "package.json" {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// ProgramName is launcher.js goProgram's name for a machine.
func ProgramName(goos, goarch string) string {
	n := "sbs-server-" + goos + "-" + goarch
	if goos == "windows" {
		n += ".exe"
	}
	return n
}

// npmInstall is the fallback for a release without a bundle: npm ci with
// the Node beside the app (a release made by hand; the workflow always
// publishes a bundle).
func (u *Updater) npmInstall(dir string) error {
	u.with(func(t *Tracker) {
		t.Begin("dependencies", "Running npm ci (installing the new version's dependencies)")
		u.saveRun()
	})
	if u.d.Node == "" {
		return errors.New("This release has no bundle, and installing its dependencies needs Node, which is not here.")
	}
	cli, err := npmCli(u.d.Node)
	if err != nil {
		return err
	}
	lock := ReadJSON(filepath.Join(dir, "package-lock.json"))
	pk, _ := lock["packages"].(map[string]any)
	total := 0
	for k, v := range pk {
		m, _ := v.(map[string]any)
		if k != "" && !(m != nil && m["dev"] == true) {
			total++
		}
	}
	doneN := 0
	onLine := func(ln string) {
		if strings.TrimSpace(ln) == "" {
			return
		}
		u.with(func(t *Tracker) {
			if npmTgzRe.MatchString(ln) {
				doneN++
				if total > 0 {
					t.Progress("dependencies", ptr(min(0.98, float64(doneN)/float64(total))), map[string]any{"done": float64(min(doneN, total)), "total": float64(total)})
				}
			}
			t.Line(ln)
		})
	}
	env := append(os.Environ(), "npm_config_cache="+filepath.Join(u.p.Dir, "npm-cache"), "npm_config_update_notifier=false")
	if _, err := u.d.Run(u.d.Node, []string{cli, "ci", "--omit=dev", "--no-audit", "--no-fund", "--loglevel=http"}, dir, env, npmTimeout, onLine,
		"Installing the new version's dependencies failed"); err != nil {
		return err
	}
	// The Windows service starts node_modules/node-windows/lib/wrapper.js:
	// carried over from this install when the release does not list it.
	nw := ReadJSON(filepath.Join(u.d.AppDir, "node_modules", "node-windows", "package.json"))
	if v, _ := nw["version"].(string); v != "" && !exists(filepath.Join(dir, "node_modules", "node-windows", "package.json")) {
		u.with(func(t *Tracker) { t.Line("Carrying the Windows service helper (node-windows " + v + ") over") })
		if _, err := u.d.Run(u.d.Node, []string{cli, "install", "--no-save", "--no-audit", "--no-fund", "node-windows@" + v}, dir, env, npmTimeout,
			func(x string) { u.with(func(t *Tracker) { t.Line(x) }) }, "Carrying the Windows service helper (node-windows) over failed"); err != nil {
			return err
		}
	}
	u.with(func(t *Tracker) { t.End("dependencies", "Dependencies installed") })
	return nil
}

// npmCli is npmCli: npm-cli.js beside node, or SBS_NPM_CLI.
func npmCli(node string) (string, error) {
	dir := filepath.Dir(node)
	for _, c := range []string{os.Getenv("SBS_NPM_CLI"), filepath.Join(dir, "node_modules", "npm", "bin", "npm-cli.js"),
		filepath.Join(dir, "..", "lib", "node_modules", "npm", "bin", "npm-cli.js")} {
		if c != "" && exists(c) {
			return c, nil
		}
	}
	return "", errors.New("npm was not found next to node (" + node + "). Set SBS_NPM_CLI to npm-cli.js.")
}

// finishRestart is finishRestart: a run that ended in a restart is finished
// here, as done when this is the version it installed, else as failed.
func (u *Updater) finishRestart() {
	m := ReadJSON(u.files.lastRun)
	if m == nil || m["state"] != "restarting" {
		return
	}
	last := RunFrom(m)
	if last == nil {
		return
	}
	t := Track(last, u.d.Now)
	if u.CurrentVersion() == last.Version {
		t.End("restart", "Running "+last.Version)
		_ = WriteJSON(u.files.timings, TimingsOf(last, ReadJSON(u.files.timings)))
	} else {
		msg := ""
		if outcome := ReadJSON(u.p.Status); outcome != nil {
			msg, _ = outcome["message"].(string)
		}
		if msg == "" {
			msg = "The app started again as " + u.CurrentVersion() + ", not " + last.Version + "."
		}
		t.Fail(msg)
	}
	_ = WriteJSON(u.files.lastRun, last)
}

// RequestRollback is requestRollback: back to the version before, at the
// next start.
func (u *Updater) RequestRollback() (map[string]any, error) {
	u.mu.Lock()
	if u.phase != "idle" {
		u.mu.Unlock()
		return nil, errors.New("An update is already in progress.")
	}
	applied := ReadJSON(u.p.Applied)
	backup, _ := applied["backup"].(string)
	if applied == nil || backup == "" || !exists(filepath.Join(u.p.Dir, backup)) {
		u.mu.Unlock()
		return nil, errors.New("There is no earlier version to go back to.")
	}
	if err := WriteJSON(u.p.Pending, map[string]any{"action": "rollback", "at": nowISO()}); err != nil {
		u.mu.Unlock()
		return nil, err
	}
	u.logf("Going back to the previous version; restarting: from %v to %v", applied["version"], applied["from"])
	u.phase = "restarting"
	u.mu.Unlock()
	time.AfterFunc(300*time.Millisecond, u.restart)
	return u.Status(), nil
}

// confirmWhenHealthy marks a just-installed version good once it has
// served for a minute (when the launcher does not).
func (u *Updater) confirmWhenHealthy() {
	a := ReadJSON(u.p.Applied)
	if a == nil || a["confirmed"] == true {
		return
	}
	time.AfterFunc(u.d.ConfirmAfter, func() {
		a := ReadJSON(u.p.Applied)
		if a == nil || a["confirmed"] == true || a["version"] != u.CurrentVersion() {
			return
		}
		a["confirmed"] = true
		a["confirmedAt"] = nowISO()
		_ = WriteJSON(u.p.Applied, a)
		u.logf("Updated version is running normally: %v (from %v)", a["version"], a["from"])
	})
}

func (u *Updater) schedule() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.timer != nil {
		u.timer.Stop()
		u.timer = nil
	}
	if on, _ := u.settings()["autoCheck"].(bool); !on {
		return
	}
	last := 0.0
	if s, ok := ReadJSON(u.files.latest)["checkedAt"].(string); ok {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			last = float64(t.UnixMilli())
		}
	}
	wait := time.Duration(last+float64(checkEvery.Milliseconds())-u.d.Now()) * time.Millisecond
	if wait < firstCheck {
		wait = firstCheck
	}
	u.timer = time.AfterFunc(wait, func() {
		_, _ = u.Check()
		u.schedule()
	})
}

// Start is start: the old token file removed, a restart's run finished,
// the confirmation (when not the launcher's) and the daily check.
func (u *Updater) Start() {
	Remove(filepath.Join(u.p.Dir, "token.enc"))
	u.finishRestart()
	if u.d.ConfirmHere {
		u.confirmWhenHealthy()
	}
	u.schedule()
}

// Stop is stop.
func (u *Updater) Stop() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.timer != nil {
		u.timer.Stop()
	}
	u.timer = nil
}

// Status is status: what the Updates window shows.
func (u *Updater) Status() map[string]any {
	rec := ReadJSON(u.files.latest)
	applied := ReadJSON(u.p.Applied)
	current := u.CurrentVersion()
	now := u.d.Now()
	u.mu.Lock()
	var run *Run
	if u.tracker != nil {
		b, _ := json.Marshal(u.tracker.Run)
		_ = json.Unmarshal(b, &run)
	}
	phase, phaseError := u.phase, u.phaseError
	u.mu.Unlock()
	if run == nil {
		run = RunFrom(ReadJSON(u.files.lastRun))
	}
	var progress any
	if run != nil {
		var m map[string]any
		b, _ := json.Marshal(run)
		_ = json.Unmarshal(b, &m)
		m["estimate"] = Estimate(run, now)
		progress = m
	}
	latest := rec["latest"]
	lv := ""
	if l, ok := latest.(map[string]any); ok {
		lv, _ = l["version"].(string)
	}
	var previous any
	if backup, _ := applied["backup"].(string); applied != nil && backup != "" && exists(filepath.Join(u.p.Dir, backup)) {
		previous = map[string]any{"version": applied["from"], "confirmed": applied["confirmed"] == true}
	}
	orNil := func(v any) any {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
		return nil
	}
	var lastOutcome any
	if s := ReadJSON(u.p.Status); s != nil {
		lastOutcome = s
	}
	return map[string]any{
		"current": current, "repo": Repo(),
		"settings":    u.settings(),
		"checkedAt":   orNil(rec["checkedAt"]),
		"checkError":  orNil(rec["error"]),
		"latest":      latest,
		"available":   latest != nil && IsNewer(lv, current),
		"phase":       phase,
		"phaseError":  phaseError,
		"progress":    progress,
		"now":         now,
		"lastOutcome": lastOutcome,
		"previous":    previous,
	}
}

// RunChild is runChild: the program run to its end, its output a line at
// a time to onLine, and on failure an error with failMessage and the last
// three lines of what it said.
func RunChild(cmd string, args []string, dir string, env []string, timeout time.Duration, onLine func(string), failMessage string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, cmd, args...)
	c.Dir = dir
	if env != nil {
		c.Env = env
	}
	hideWindow(c)
	var stdout, stderr strings.Builder
	so, err := c.StdoutPipe()
	if err != nil {
		return "", err
	}
	se, err := c.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := c.Start(); err != nil {
		return "", errors.New(failMessage + ": " + err.Error())
	}
	var wg sync.WaitGroup
	var lineMu sync.Mutex
	pump := func(r io.Reader, into *strings.Builder) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
		for sc.Scan() {
			ln := sc.Text()
			lineMu.Lock()
			into.WriteString(ln + "\n")
			if onLine != nil && strings.TrimSpace(ln) != "" {
				onLine(ln)
			}
			lineMu.Unlock()
		}
	}
	wg.Add(2)
	go pump(so, &stdout)
	go pump(se, &stderr)
	wg.Wait()
	if err := c.Wait(); err != nil {
		text := stderr.String()
		if strings.TrimSpace(text) == "" {
			text = stdout.String()
		}
		if strings.TrimSpace(text) == "" {
			text = err.Error()
		}
		lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
		if len(lines) > 3 {
			lines = lines[len(lines)-3:]
		}
		return "", errors.New(failMessage + ": " + strings.Join(lines, " "))
	}
	return stdout.String(), nil
}
