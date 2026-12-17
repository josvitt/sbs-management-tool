// Package lastread keeps each switch's last full read on disk, so after a
// restart the page shows it at once while the first read of the new run is
// under way: last-read/<host>_<port>.enc, the read's JSON gzipped and
// encrypted with the vault's key (it holds the switch's settings), with the
// time it was read ahead of it (docs/STORAGE.md).
package lastread

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/store"
	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

// maxPlain bounds what a kept read may unpack to.
const maxPlain = 64 << 20

// Store is one install folder's kept reads.
type Store struct {
	dir   string
	vault *vault.Vault
	mu    sync.Mutex
}

// New is the store of an install folder.
func New(appDir string, v *vault.Vault) *Store {
	return &Store{dir: filepath.Join(appDir, "last-read"), vault: v}
}

var unsafeRe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// File is the file of a switch's key (host:port).
func (s *Store) File(key string) string {
	safe := unsafeRe.ReplaceAllString(key, "_")
	if strings.Trim(safe, ".") == "" {
		safe = strings.ReplaceAll(safe, ".", "_")
	}
	return filepath.Join(s.dir, safe+".enc")
}

// Save keeps js as key's last read, made at; nil js deletes it. Errors are
// returned for the log only: the kept read is a convenience.
func (s *Store) Save(key string, at time.Time, js []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.File(key)
	if js == nil {
		err := os.Remove(f)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	var buf bytes.Buffer
	var stamp [8]byte
	binary.BigEndian.PutUint64(stamp[:], uint64(at.UnixMilli()))
	buf.Write(stamp[:])
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	zw.Write(js)
	zw.Close()
	k, err := s.vault.Key()
	if err != nil {
		return err
	}
	enc, err := vault.Encrypt(k, buf.Bytes())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return store.WriteFileAtomic(f, enc, 0o600)
}

// Load is key's kept read and when it was made; nil when there is none or
// it cannot be read (another key, a damaged file).
func (s *Store) Load(key string) ([]byte, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.File(key))
	if err != nil {
		return nil, time.Time{}
	}
	k, err := s.vault.Key()
	if err != nil {
		return nil, time.Time{}
	}
	plain, err := vault.Decrypt(k, raw)
	if err != nil || len(plain) < 8 {
		return nil, time.Time{}
	}
	at := time.UnixMilli(int64(binary.BigEndian.Uint64(plain[:8])))
	zr, err := gzip.NewReader(bytes.NewReader(plain[8:]))
	if err != nil {
		return nil, time.Time{}
	}
	js, err := io.ReadAll(io.LimitReader(zr, maxPlain))
	if err != nil {
		return nil, time.Time{}
	}
	return js, at
}
