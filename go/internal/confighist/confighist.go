// Package confighist is the config history: an encrypted copy of a switch's
// running-config each time its content changes, one file per version under
// config-history/mac=<base MAC>/<time>-<hash>.<reason>.enc
// (SBS_CONFIG_HISTORY_DIR moves the folder), the newest
// SBS_CONFIG_HISTORY_KEEP (50) kept, encrypted with the vault's key
// (docs/STORAGE.md). The base MAC address is the switch's own: its history
// goes with it to another address, and another switch at its old address
// has a history of its own.
package confighist

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/store"
	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

// Why a version was stored, as its file name and the API say it. A version
// stored before 2.133 has none.
const (
	ReasonApp     = "app"     // the app changed the switch since the last version
	ReasonOutside = "outside" // something else changed it
	ReasonRestart = "restart" // the switch had restarted
	ReasonFirst   = "first"   // the first check since the app started
	ReasonFetch   = "fetch"   // fetched by hand on a page
)

var (
	idRe   = regexp.MustCompile(`^\d{8}T\d{9}Z-[0-9a-f]{12}$`)
	nameRe = regexp.MustCompile(`^(\d{8}T\d{9}Z-[0-9a-f]{12})(?:\.([a-z]+))?\.enc$`)
	idOnly = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// Switch says whose history: ID is its base MAC address as 12 hex digits,
// or "" while that is not known, and then its address stands for it.
type Switch struct {
	ID   string
	Host string
	Port string // "" is 161
}

// Version is one stored version: { id, at, hash, reason }, and text when read.
type Version struct {
	ID     string  `json:"id"`
	At     string  `json:"at"`
	Hash   string  `json:"hash"`
	Reason string  `json:"reason,omitempty"`
	Text   *string `json:"text,omitempty"`
}

// History is one install folder's config history.
type History struct {
	dir   string
	vault *vault.Vault
	mu    sync.Mutex
}

// New is the history of an install folder, encrypted with v's key.
func New(appDir string, v *vault.Vault) *History {
	dir := os.Getenv("SBS_CONFIG_HISTORY_DIR")
	if dir == "" {
		dir = filepath.Join(appDir, "config-history")
	}
	return &History{dir: dir, vault: v}
}

func keep() int {
	if n, err := strconv.Atoi(os.Getenv("SBS_CONFIG_HISTORY_KEEP")); err == nil && n > 0 {
		return n
	}
	return 50
}

var unsafeRe = regexp.MustCompile(`[^A-Za-z0-9._-]`)
var dotsRe = regexp.MustCompile(`^\.+$`)

func safeName(host string) string {
	if host == "" {
		host = "unknown"
	}
	safe := unsafeRe.ReplaceAllString(host, "_")
	if dotsRe.MatchString(safe) {
		safe = strings.ReplaceAll(safe, ".", "_")
	}
	return safe
}

// hostDir is where 2.132 and older kept an address's versions: the host made
// file-safe; a name of only dots is not the folder or its parent.
func (h *History) hostDir(host string) string { return filepath.Join(h.dir, safeName(host)) }

// dirFor is a switch's folder. No host makes a name with "=" in it, so
// neither form can be an older version's folder.
func (h *History) dirFor(sw Switch) string {
	if idOnly.MatchString(sw.ID) {
		return filepath.Join(h.dir, "mac="+sw.ID)
	}
	at := sw.Host
	if sw.Port != "" && sw.Port != "161" {
		at += "_" + sw.Port
	}
	return filepath.Join(h.dir, "address="+safeName(at))
}

func stamp(t time.Time) string {
	return t.UTC().Format("20060102T150405") + t.UTC().Format(".000Z")[1:]
}

// file is one stored version's file.
type file struct{ dir, name, id, reason string }

func (f file) path() string { return filepath.Join(f.dir, f.name) }

func (f file) version() Version {
	t := f.id[:18]
	at := t[0:4] + "-" + t[4:6] + "-" + t[6:8] + "T" + t[9:11] + ":" + t[11:13] + ":" + t[13:15] + "." + t[15:18] + "Z"
	return Version{ID: f.id, At: at, Hash: f.id[20:], Reason: f.reason}
}

func filesIn(dir string) []file {
	ents, _ := os.ReadDir(dir)
	var out []file
	for _, e := range ents {
		if m := nameRe.FindStringSubmatch(e.Name()); m != nil {
			out = append(out, file{dir, e.Name(), m[1], m[2]})
		}
	}
	return out
}

// files is a switch's versions, newest first. An older version's folder for
// its address becomes its own first; while the switch is not known, that
// folder is only read, so that the switch it belongs to can still take it.
func (h *History) files(sw Switch) []file {
	out := filesIn(h.dirFor(sw))
	if idOnly.MatchString(sw.ID) {
		if moved, _ := h.move(h.hostDir(sw.Host), h.dirFor(sw)); moved > 0 {
			out = filesIn(h.dirFor(sw))
		}
	} else {
		out = append(out, filesIn(h.hostDir(sw.Host))...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id > out[j].id })
	return out
}

// move puts every version of one folder in another, file by file, and says
// how many went. None is deleted: one that cannot be moved stays, to be
// tried again. The same id is the same text at the same millisecond.
func (h *History) move(from, to string) (int, error) {
	list := filesIn(from)
	if len(list) == 0 {
		return 0, nil
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		log.Printf("[config-history] Could not make a switch's folder: %v", err)
		return 0, err
	}
	n := 0
	var failed error
	for _, f := range list {
		if err := os.Rename(f.path(), filepath.Join(to, f.name)); err != nil {
			failed = err
			log.Printf("[config-history] Could not move a stored version: %v", err)
			continue
		}
		n++
	}
	_ = os.Remove(from) // only when it is empty
	log.Printf("[config-history] Stored versions moved: %s to %s (%d)", filepath.Base(from), filepath.Base(to), n)
	return n, failed
}

// HasOld says there are versions kept for host by an older version of the app.
func (h *History) HasOld(host string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(filesIn(h.hostDir(host))) > 0
}

// Adopt gives a switch the versions an older version of the app kept under
// its address.
func (h *History) Adopt(sw Switch) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if idOnly.MatchString(sw.ID) {
		_, _ = h.move(h.hostDir(sw.Host), h.dirFor(sw))
	}
}

// SetAside keeps the versions an older version of the app stored under the
// address of a switch that is no longer saved (known is the saved switches'
// hosts): whose they are is not known, so a switch given that address later
// must not take them. They stay on disk, under address=<host>.
func (h *History) SetAside(known []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	saved := map[string]bool{}
	for _, host := range known {
		saved[strings.ToLower(safeName(host))] = true
	}
	ents, err := os.ReadDir(h.dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("[config-history] Could not read the folder: %v", err)
		}
		return
	}
	for _, e := range ents {
		if e.IsDir() && !strings.Contains(e.Name(), "=") && !saved[strings.ToLower(e.Name())] {
			_, _ = h.move(filepath.Join(h.dir, e.Name()), filepath.Join(h.dir, "address="+e.Name()))
		}
	}
}

// List is a switch's versions, newest first.
func (h *History) List(sw Switch) []Version {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []Version{}
	for _, f := range h.files(sw) {
		out = append(out, f.version())
	}
	return out
}

// Get is one version with its text, or nil.
func (h *History) Get(sw Switch, id string) *Version {
	if !idRe.MatchString(id) {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, f := range h.files(sw) {
		if f.id != id {
			continue
		}
		raw, err := os.ReadFile(f.path())
		if err == nil {
			var key []byte
			if key, err = h.vault.Key(); err == nil {
				var plain []byte
				if plain, err = vault.Decrypt(key, raw); err == nil {
					v := f.version()
					s := string(plain)
					v.Text = &s
					return &v
				}
			}
		}
		log.Printf("[config-history] Could not read a stored config version: %s %s %s", sw.Host, id, err)
		return nil
	}
	return nil
}

// Record stores text as the switch's newest version, with why, unless it is
// the newest already. The stored version, or nil when nothing changed.
func (h *History) Record(sw Switch, text, reason string) (*Version, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sum := sha256.Sum256([]byte(text))
	hash := hex.EncodeToString(sum[:])[:12]
	existing := h.files(sw)
	if len(existing) > 0 && strings.HasSuffix(existing[0].id, "-"+hash) {
		return nil, nil
	}
	// Two versions within one millisecond must not share a stamp.
	at := time.Now().UTC().Truncate(time.Millisecond)
	if len(existing) > 0 {
		if prev, err := time.Parse("2006-01-02T15:04:05.000Z", existing[0].version().At); err == nil && !at.After(prev) {
			at = prev.Add(time.Millisecond)
		}
	}
	f := file{dir: h.dirFor(sw), id: stamp(at) + "-" + hash, reason: reason}
	f.name = f.id + ".enc"
	if reason != "" {
		f.name = f.id + "." + reason + ".enc"
	}
	if !nameRe.MatchString(f.name) {
		return nil, errors.New("not a reason to store a version: " + reason)
	}
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return nil, err
	}
	key, err := h.vault.Key()
	if err != nil {
		return nil, err
	}
	enc, err := vault.Encrypt(key, []byte(text))
	if err != nil {
		return nil, err
	}
	if err := store.WriteFileAtomic(f.path(), enc, 0o600); err != nil {
		return nil, err
	}
	if k := keep(); len(existing) >= k {
		for _, old := range existing[k-1:] {
			// An older version's folder is not this switch's for certain.
			if old.dir == f.dir {
				_ = os.Remove(old.path())
			}
		}
	}
	log.Printf("[config-history] Stored a running-config version: %s %s (%d bytes)", sw.Host, f.id, len(text))
	v := f.version()
	return &v, nil
}
