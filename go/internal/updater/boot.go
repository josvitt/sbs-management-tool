// Package updater is the running half of self-update (updater.js,
// update-progress.js, targz.js and the file helpers of update-boot.js): it
// checks GitHub's newest release and, on the user's click, prepares it
// under updates/staging/<version>/, writes updates/pending.json and asks to
// be restarted (exit 75). The swap itself (swap.go) is run by the starter
// (internal/starter) before it starts the server again; the files written
// here are the ones it reads (docs/UPDATE-PROTOCOL.md).
package updater

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Restart is the exit code that asks the starter to run the update step
// and start the server again.
const Restart = 75

// protected: machine-local data no update moves (docs/UPDATE-PROTOCOL.md section 5).
var protected = map[string]bool{
	"state.enc": true, ".state-key": true, ".dashboard-key": true, "logs": true, "history.json": true, "port-history": true, "layouts.json": true, "checks.json": true,
	"known-hosts.json": true, "config-history": true, "last-read": true, "updates": true, "daemon": true, ".npm": true, ".git": true,
}

var stateEncRe = regexp.MustCompile(`^state\.enc\.`)
var tmpRe = regexp.MustCompile(`\.tmp-`)

// IsProtected says an update never moves, replaces or deletes the name.
func IsProtected(name string) bool {
	return protected[name] || stateEncRe.MatchString(name) || tmpRe.MatchString(name)
}

// Paths are the self-update's files under updates/.
type Paths struct {
	App, Dir, Staging, Backup, Failed, Pending, Journal, Applied, Manifest, Status string
}

func PathsOf(appDir string) Paths {
	u := filepath.Join(appDir, "updates")
	return Paths{
		App: appDir, Dir: u,
		Staging: filepath.Join(u, "staging"), Backup: filepath.Join(u, "backup"), Failed: filepath.Join(u, "failed"),
		Pending: filepath.Join(u, "pending.json"), Journal: filepath.Join(u, "journal.json"),
		Applied: filepath.Join(u, "applied.json"), Manifest: filepath.Join(u, "manifest.json"),
		Status: filepath.Join(u, "status.json"),
	}
}

// ReadJSON is readJson: the file's JSON, or nil when it is missing or not JSON.
func ReadJSON(file string) map[string]any {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	m, _ := v.(map[string]any)
	return m
}

// WriteJSON is writeJson: JSON.stringify(value, null, 2) to a temp file,
// flushed, then renamed over the file.
func WriteJSON(file string, value any) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	b, err := marshalIndent(value)
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp-%d", file, os.Getpid())
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, file)
}

func marshalIndent(v any) ([]byte, error) {
	var buf jsonBuf
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	b := buf.b
	if n := len(b); n > 0 && b[n-1] == '\n' {
		b = b[:n-1]
	}
	return b, nil
}

type jsonBuf struct{ b []byte }

func (j *jsonBuf) Write(p []byte) (int, error) { j.b = append(j.b, p...); return len(p), nil }

// Remove is remove: rm -rf, failures ignored.
func Remove(file string) { _ = os.RemoveAll(file) }

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }
