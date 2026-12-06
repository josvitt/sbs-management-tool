// Package confighist is config-history.js: an encrypted copy of a switch's
// running-config each time its content changes, one file per version under
// config-history/<host>/<time>-<hash>.enc (SBS_CONFIG_HISTORY_DIR moves the
// folder), the newest SBS_CONFIG_HISTORY_KEEP (50) kept. The same files the
// Node server reads and writes, with the vault's key.
package confighist

import (
	"crypto/sha256"
	"encoding/hex"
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

var idRe = regexp.MustCompile(`^\d{8}T\d{9}Z-[0-9a-f]{12}$`)

// Version is one stored version: { id, at, hash }, and text when read.
type Version struct {
	ID   string  `json:"id"`
	At   string  `json:"at"`
	Hash string  `json:"hash"`
	Text *string `json:"text,omitempty"`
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

// dirFor is dirFor: the host made file-safe; a name of only dots is not the
// folder or its parent.
func (h *History) dirFor(host string) string {
	if host == "" {
		host = "unknown"
	}
	safe := unsafeRe.ReplaceAllString(host, "_")
	if dotsRe.MatchString(safe) {
		safe = strings.ReplaceAll(safe, ".", "_")
	}
	return filepath.Join(h.dir, safe)
}

func stamp(t time.Time) string {
	return t.UTC().Format("20060102T150405") + t.UTC().Format(".000Z")[1:]
}

func (h *History) ids(host string) []string {
	ents, err := os.ReadDir(h.dirFor(host))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		n := e.Name()
		if strings.HasSuffix(n, ".enc") && idRe.MatchString(n[:len(n)-4]) {
			out = append(out, n[:len(n)-4])
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out))) // newest first
	return out
}

func describe(id string) Version {
	t := id[:18]
	at := t[0:4] + "-" + t[4:6] + "-" + t[6:8] + "T" + t[9:11] + ":" + t[11:13] + ":" + t[13:15] + "." + t[15:18] + "Z"
	return Version{ID: id, At: at, Hash: id[20:]}
}

// List is list: a host's versions, newest first.
func (h *History) List(host string) []Version {
	out := []Version{}
	for _, id := range h.ids(host) {
		out = append(out, describe(id))
	}
	return out
}

// Get is get: one version with its text, or nil.
func (h *History) Get(host, id string) *Version {
	if !idRe.MatchString(id) {
		return nil
	}
	found := false
	for _, x := range h.ids(host) {
		found = found || x == id
	}
	if !found {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(h.dirFor(host), id+".enc"))
	if err == nil {
		var key []byte
		if key, err = h.vault.Key(); err == nil {
			var plain []byte
			if plain, err = vault.Decrypt(key, raw); err == nil {
				v := describe(id)
				s := string(plain)
				v.Text = &s
				return &v
			}
		}
	}
	log.Printf("[config-history] Could not read a stored config version: %s %s %s", host, id, err)
	return nil
}

// Record is record: text stored as the host's newest version unless it is
// the newest already. The stored version, or nil when nothing changed.
func (h *History) Record(host, text string) (*Version, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sum := sha256.Sum256([]byte(text))
	hash := hex.EncodeToString(sum[:])[:12]
	existing := h.ids(host)
	if len(existing) > 0 && strings.HasSuffix(existing[0], "-"+hash) {
		return nil, nil
	}
	// Two versions within one millisecond must not share a stamp.
	at := time.Now().UTC().Truncate(time.Millisecond)
	if len(existing) > 0 {
		if prev, err := time.Parse("2006-01-02T15:04:05.000Z", describe(existing[0]).At); err == nil && !at.After(prev) {
			at = prev.Add(time.Millisecond)
		}
	}
	id := stamp(at) + "-" + hash
	dir := h.dirFor(host)
	if err := os.MkdirAll(dir, 0o700); err != nil {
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
	if err := store.WriteFileAtomic(filepath.Join(dir, id+".enc"), enc, 0o600); err != nil {
		return nil, err
	}
	all := append([]string{id}, existing...)
	sort.Sort(sort.Reverse(sort.StringSlice(all)))
	if k := keep(); len(all) > k {
		for _, old := range all[k:] {
			_ = os.Remove(filepath.Join(dir, old+".enc"))
		}
	}
	log.Printf("[config-history] Stored a running-config version: %s %s (%d bytes)", host, id, len(text))
	v := describe(id)
	return &v, nil
}
