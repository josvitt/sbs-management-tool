// Package vault reads state.enc, the saved switches (docs/STORAGE.md), with
// the key vault.js keeps. The pilot only reads it: it never writes the
// state or makes a key.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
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
