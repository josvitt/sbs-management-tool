// Package dashkey is the dashboard key: a secret made once per install
// folder that every API, terminal and stream call must carry, so that
// another program or another person signed in to the same PC cannot use
// the app's local server. The app keeps it in the install folder
// (.dashboard-key); the tray, -run -open and -link open the dashboard with it
// in the address (?key=), and the server swaps that for a cookie
// the browser then sends on every call. A program sends it in the X-SBS-Key
// header instead.
package dashkey

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	// FileName is the key's file in the install folder.
	FileName = ".dashboard-key"
	// EnvName sets the key instead of the file (the tests and the lab
	// program start the server with one they know).
	EnvName = "SBS_DASHBOARD_KEY"
	// Header carries the key on a program's request.
	Header = "X-SBS-Key"
	// NotifyHeader carries the notifications token (NotifyToken).
	NotifyHeader = "X-SBS-Notify"
	// Query carries the key in the address that opens the dashboard.
	Query = "key"
	// UserFolder is the folder under the person's own settings folder
	// (%AppData% on Windows) that keeps a copy of the key for a service
	// install, whose folder only administrators and the service can open.
	UserFolder = "SBS Management Tool"
	// minLen is the shortest key the server takes from the environment.
	minLen = 16
)

// CookieName is the cookie that holds key. It is named after the key, so
// two installs on the same PC (on different ports) keep a cookie each.
func CookieName(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "sbs_key_" + hex.EncodeToString(sum[:4])
}

// Equal compares a key a request carries with the install's, in constant time.
func Equal(got, key string) bool {
	return key != "" && subtle.ConstantTimeCompare([]byte(got), []byte(key)) == 1
}

// FromRequest says whether r carries key, in its header or its cookie.
func FromRequest(r *http.Request, key string) bool {
	if Equal(r.Header.Get(Header), key) {
		return true
	}
	c, err := r.Cookie(CookieName(key))
	return err == nil && Equal(c.Value, key)
}

// NotifyToken is what the icon by the clock asks for notifications with. It
// is made from the key but does not give it away, and it opens nothing but
// GET /api/notifications: the icon asks every few seconds, also while the
// app is stopped, when any program on the PC could be answering on its port.
func NotifyToken(key string) string {
	if key == "" {
		return ""
	}
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte("GET /api/notifications"))
	return hex.EncodeToString(m.Sum(nil))
}

// NotifyRequest says whether r asks for the notifications with key's token.
func NotifyRequest(r *http.Request, key string) bool {
	return r.Method == http.MethodGet && r.URL.Path == "/api/notifications" && Equal(r.Header.Get(NotifyHeader), NotifyToken(key))
}

// Load is the server's key: SBS_DASHBOARD_KEY when set, else the one saved
// in appDir, else a new one, saved there (readable by its owner only).
func Load(appDir string) (string, error) {
	if k := strings.TrimSpace(os.Getenv(EnvName)); k != "" {
		if len(k) < minLen {
			return "", errors.New(EnvName + " must be at least 16 characters")
		}
		return k, nil
	}
	path := filepath.Join(appDir, FileName)
	if k, ok := readFile(path); ok {
		return k, nil
	}
	if _, err := os.Stat(path); err == nil {
		// Empty or cut short: make a new one.
		_ = os.Remove(path)
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	k := hex.EncodeToString(b)
	if err := writeFile(path, k); err != nil {
		// Another start wrote one at the same moment: use that.
		if got, ok := readFile(path); ok {
			return got, nil
		}
		return "", err
	}
	return k, nil
}

// Find is the key for a link to the dashboard of appDir: SBS_DASHBOARD_KEY
// in env, the install folder's file, or the person's own copy (a service
// install's folder is closed to them). "" when none can be read.
func Find(appDir string, env []string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, EnvName+"="); ok && len(strings.TrimSpace(v)) >= minLen {
			return strings.TrimSpace(v)
		}
	}
	if k, ok := readFile(filepath.Join(appDir, FileName)); ok {
		return k
	}
	if p := userCopy(appDir); p != "" {
		if k, ok := readFile(p); ok {
			return k
		}
	}
	return ""
}

// SaveUserCopy writes the person's own copy of appDir's key, for the
// links they open once a service install has closed the folder to them.
func SaveUserCopy(appDir, key string) error {
	p := userCopy(appDir)
	if p == "" {
		return errors.New("no settings folder for this user")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	_ = os.Remove(tmp)
	if err := writeFile(tmp, key); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Link is base (http://localhost:3000/) with key in its address.
func Link(base, key string) string {
	if key == "" {
		return base
	}
	return base + "?" + Query + "=" + url.QueryEscape(key)
}

// userCopy is where the person's copy of appDir's key is kept: one file
// per install folder.
func userCopy(appDir string) string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(appDir))))
	return filepath.Join(dir, UserFolder, "dashboard-key-"+hex.EncodeToString(sum[:6]))
}

func readFile(path string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	k := strings.TrimSpace(string(b))
	return k, len(k) >= minLen
}

// writeFile makes path with k, failing when it is there already.
func writeFile(path, k string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(k + "\n"); err != nil {
		f.Close()
		_ = os.Remove(path)
		return err
	}
	return f.Close()
}
