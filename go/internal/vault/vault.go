// Package vault reads state.enc, the saved switches (docs/STORAGE.md), with
// the key vault.js keeps. It never writes the state; it encrypts the config
// history (internal/confighist) with the same key, and makes the key file
// as vault.js does when there is none.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/scrypt"
)

// State is the decrypted plaintext, kept as JSON values.
type State struct {
	Switches []map[string]any `json:"switches"`
}

// Vault reads one install folder's state, again whenever the file changes.
type Vault struct {
	dir   string
	mu    sync.Mutex
	mtime time.Time
	size  int64
	state *State
	bad   bool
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
	if json.Unmarshal(text, &s) != nil {
		return nil, true
	}
	v.state, v.bad = &s, false
	return v.state, false
}

// Key is the vault's key, as vault.js getKey makes it: from the passphrase,
// or .state-key, written (32 random bytes, mode 0600) when there is none.
// A key file another process made first is the one used.
func (v *Vault) Key() ([]byte, error) {
	if k, err := v.key(); err == nil {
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
