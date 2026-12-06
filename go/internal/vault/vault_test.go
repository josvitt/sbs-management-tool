package vault

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// docs/STORAGE.md: with a passphrase the key is scrypt(passphrase,
// sha256("switch-console-v1")[:16], N 16384, r 8, p 1, 32 bytes), and a file
// is AES-256-GCM, iv (12) | tag (16) | ciphertext. specFile and specKey were
// made by Node's crypto from those words alone, so a file an install wrote
// before the Go server stays readable.
const (
	specPass = "storage-spec-passphrase"
	specKey  = "8858f8125c92cf95ca2e4761457333ddf97faacde471e496d5764ac0711d6dce"
	specFile = "000102030405060708090a0b0e1be3c295061308f2fd1acc6d1f9e0a06cb9d688b7a140f1fcdce43891eb1d99fe48e37fae11104c8b435deaafbd9c04bf439cb614dbffc810d4492b0776b3e83508b7dd0e52c707ac7acb5d38fe9111ac31b384225051f1f123f72"
)

func TestStorageSpec(t *testing.T) {
	t.Setenv("SBS_PASSPHRASE", specPass)
	dir := t.TempDir()
	v := New(dir)
	key, err := v.Key()
	if err != nil || hex.EncodeToString(key) != specKey {
		t.Fatalf("key %x %v", key, err)
	}
	file, _ := hex.DecodeString(specFile)
	if err := os.WriteFile(v.File(), file, 0o600); err != nil {
		t.Fatal(err)
	}
	st, bad := v.Load()
	if bad || st == nil || len(st.Switches) != 1 || st.Switches[0]["host"] != "192.0.2.10" {
		t.Fatalf("%+v %v", st, bad)
	}
	if _, err := os.Stat(filepath.Join(dir, ".state-key")); err == nil {
		t.Fatal("a key file was written although a passphrase is set")
	}

	plain := []byte(`{"switches":[],"activeId":null}`)
	enc, err := Encrypt(key, plain)
	if err != nil || len(enc) != 12+16+len(plain) {
		t.Fatal(len(enc), err)
	}
	back, err := Decrypt(key, enc)
	if err != nil || !bytes.Equal(back, plain) {
		t.Fatal(string(back), err)
	}
	var doc map[string]any
	if json.Unmarshal(back, &doc) != nil {
		t.Fatal("not JSON")
	}
}

// A state file the vault cannot read is moved aside by the next save, never
// overwritten, and a save is seen by the next load at once.
func TestUnreadableKeptAndSaveSeen(t *testing.T) {
	t.Setenv("SBS_PASSPHRASE", "")
	t.Setenv("SWITCH_CONSOLE_PASSPHRASE", "")
	dir := t.TempDir()
	v := New(dir)
	if !v.Save(map[string]any{"switches": []any{map[string]any{"host": "a"}}}) {
		t.Fatal("save")
	}
	if st, bad := v.Load(); bad || len(st.Switches) != 1 {
		t.Fatal(st, bad)
	}
	if err := os.WriteFile(v.File(), []byte("not a vault at all, just bytes......"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A file of another size is read again.
	if st, bad := v.Load(); !bad || st != nil {
		t.Fatal(st, bad)
	}
	if !v.Save(map[string]any{"switches": []any{map[string]any{"host": "b"}, map[string]any{"host": "c"}}}) {
		t.Fatal("save")
	}
	st, bad := v.Load()
	if bad || len(st.Switches) != 2 {
		t.Fatal(st, bad)
	}
	kept, _ := filepath.Glob(v.File() + ".unreadable-*")
	if len(kept) != 1 {
		t.Fatal(kept)
	}
}
