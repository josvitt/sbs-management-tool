// Package vault is vault.js: state.enc, the saved switches
// (docs/STORAGE.md), encrypted with the key in .state-key or derived from
// SBS_PASSPHRASE. The config history (internal/confighist) is encrypted
// with the same key.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/store"

	"golang.org/x/crypto/scrypt"
)

// State is the decrypted plaintext, kept as JSON values: Switches, and
// Doc the whole object (switches, activeId, savedAt).
type State struct {
	Switches []map[string]any `json:"switches"`
	Doc      map[string]any   `json:"-"`
}

// Vault reads one install folder's state, again whenever the file changes.
type Vault struct {
	dir   string
	mu    sync.Mutex
	mtime time.Time
	size  int64
	state *State
	bad   bool
	// keySource is vault.js keySource: passphrase, key file, key file (new).
	keySource string
	// logged is the number of switches last logged as restored.
	logged int
}

func New(dir string) *Vault { return &Vault{dir: dir} }

// key is the 32-byte key: scrypt of SBS_PASSPHRASE, or .state-key.
func (v *Vault) key() ([]byte, error) {
	pass := os.Getenv("SBS_PASSPHRASE")
	if pass == "" {
		pass = os.Getenv("SWITCH_CONSOLE_PASSPHRASE")
	}
	if pass != "" {
		sum := sha256.Sum256([]byte("switch-console-v1"))
		return scrypt.Key([]byte(pass), sum[:16], 16384, 8, 1, 32)
	}
	raw, err := os.ReadFile(filepath.Join(v.dir, ".state-key"))
	if err != nil {
		return nil, err
	}
	if len(raw) < 32 {
		return nil, errors.New("the key file is short")
	}
	return raw[:32], nil
}

// Decrypt is AES-256-GCM over iv (12) | tag (16) | ciphertext.
func Decrypt(key, file []byte) ([]byte, error) {
	if len(file) < 28 {
		return nil, errors.New("the state file is cut off")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	iv, tag, ct := file[:12], file[12:28], file[28:]
	return gcm.Open(nil, iv, append(append([]byte{}, ct...), tag...), nil)
}

// Load is the saved state, nil when there is none or it cannot be read
// (unreadable then says so).
func (v *Vault) Load() (state *State, unreadable bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	file := filepath.Join(v.dir, "state.enc")
	st, err := os.Stat(file)
	if err != nil {
		v.state, v.bad = nil, false
		return nil, false
	}
	if (v.state != nil || v.bad) && st.ModTime().Equal(v.mtime) && st.Size() == v.size {
		return v.state, v.bad
	}
	v.mtime, v.size, v.state, v.bad = st.ModTime(), st.Size(), nil, true
	key, err := v.key()
	if err != nil {
		return nil, true
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, true
	}
	text, err := Decrypt(key, raw)
	if err != nil {
		return nil, true
	}
	var s State
	if json.Unmarshal(text, &s) != nil || json.Unmarshal(text, &s.Doc) != nil {
		log.Printf("[vault] Could not read the saved state: %s", "the file is not JSON")
		return nil, true
	}
	v.state, v.bad = &s, false
	if n := len(s.Switches); n != v.logged {
		v.logged = n
		log.Printf("[vault] Restored saved state: %d switch(es), %s", n, v.source())
	}
	return v.state, false
}

func (v *Vault) source() string {
	if v.keySource != "" {
		return v.keySource
	}
	if passphrase() != "" {
		return "passphrase"
	}
	return "key file"
}

func passphrase() string {
	if p := os.Getenv("SBS_PASSPHRASE"); p != "" {
		return p
	}
	return os.Getenv("SWITCH_CONSOLE_PASSPHRASE")
}

// File is state.enc's path.
func (v *Vault) File() string { return filepath.Join(v.dir, "state.enc") }

// Save is save: the state encrypted and written whole (a file the last
// load could not read is moved aside first, not overwritten). False when
// it could not be written.
func (v *Vault) Save(doc map[string]any) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	payload, err := json.Marshal(doc)
	if err == nil {
		err = func() error {
			key, err := v.keyLocked()
			if err != nil {
				return err
			}
			file := v.File()
			if v.bad {
				if _, e := os.Stat(file); e == nil {
					kept := file + ".unreadable-" + strings.NewReplacer(":", "-", ".", "-").Replace(time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
					if err := os.Rename(file, kept); err != nil {
						return err
					}
					log.Printf("[vault] Kept the unreadable state file instead of overwriting it: %s", kept)
				}
				v.bad = false
			}
			enc, err := Encrypt(key, payload)
			if err != nil {
				return err
			}
			return store.WriteFileAtomic(file, enc, 0o600)
		}()
	}
	v.state, v.mtime, v.size = nil, time.Time{}, 0
	if err != nil {
		log.Printf("[vault] Could not save state: %s", err.Error())
		return false
	}
	return true
}

// Clear is clear: state.enc removed.
func (v *Vault) Clear() {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = os.Remove(v.File())
	v.state, v.bad, v.mtime, v.size = nil, false, time.Time{}, 0
	log.Printf("[vault] Saved state cleared")
}

// Describe is describe: what the page needs to explain how credentials
// are held. The key is made first, as getKey does.
func (v *Vault) Describe() map[string]any {
	v.mu.Lock()
	_, _ = v.keyLocked()
	src := v.source()
	v.mu.Unlock()
	_, err := os.Stat(v.File())
	return map[string]any{"file": v.File(), "key": src, "passphrase": passphrase() != "", "stored": err == nil}
}

// Key is the vault's key, as vault.js getKey makes it: from the passphrase,
// or .state-key, written (32 random bytes, mode 0600) when there is none.
// A key file another process made first is the one used.
func (v *Vault) Key() ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.keyLocked()
}

func (v *Vault) keyLocked() ([]byte, error) {
	if k, err := v.key(); err == nil {
		if v.keySource == "" {
			v.keySource = v.source()
		}
		return k, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(v.dir, ".state-key"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.Write(k)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, err
		}
		v.keySource = "key file (new)"
		log.Printf("[vault] Created a new encryption key: %s", filepath.Join(v.dir, ".state-key"))
		return k, nil
	}
	if errors.Is(err, os.ErrExist) {
		return v.key()
	}
	return nil, err
}

// Encrypt is vault.js encrypt: AES-256-GCM, iv (12) | tag (16) | ciphertext.
func Encrypt(key, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	iv := make([]byte, 12)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	sealed := gcm.Seal(nil, iv, plain, nil)
	ct, tag := sealed[:len(sealed)-16], sealed[len(sealed)-16:]
	out := append(append(append([]byte{}, iv...), tag...), ct...)
	return out, nil
}
