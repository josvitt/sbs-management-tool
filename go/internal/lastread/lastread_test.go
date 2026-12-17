package lastread

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

func TestAKeptReadComesBackAndIsNotPlainText(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, vault.New(dir))
	at := time.UnixMilli(1765000000123)
	js := []byte(`{"system":{"community":"secret-word"}}`)
	if err := s.Save("10.0.0.1:161", at, js); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(s.File("10.0.0.1:161"))
	if bytes.Contains(raw, []byte("secret-word")) {
		t.Fatal("the kept read is stored in the clear")
	}
	got, when := s.Load("10.0.0.1:161")
	if string(got) != string(js) || !when.Equal(at) {
		t.Fatalf("got %s at %v", got, when)
	}
	if st, _ := os.Stat(s.File("10.0.0.1:161")); st.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("mode %v", st.Mode())
	}
	if err := s.Save("10.0.0.1:161", time.Time{}, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Load("10.0.0.1:161"); got != nil {
		t.Fatal("a deleted read came back")
	}
}

func TestADamagedOrForeignFileIsNoRead(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, vault.New(dir))
	os.MkdirAll(dir+"/last-read", 0o700)
	os.WriteFile(s.File("h:161"), []byte("not a kept read at all, just bytes"), 0o600)
	if got, _ := s.Load("h:161"); got != nil {
		t.Fatal("a damaged file was read")
	}
	if got, _ := s.Load("missing:161"); got != nil {
		t.Fatal("a missing file was read")
	}
}

func TestAHostIsMadeFileSafe(t *testing.T) {
	s := New("/x", nil)
	for _, k := range []string{"../../etc:161", "..", "a/b:1"} {
		f := s.File(k)
		if !bytes.HasPrefix([]byte(f), []byte("/x/last-read/")) || bytes.Contains([]byte(f[len("/x/last-read/"):]), []byte("/")) {
			t.Fatalf("%q -> %q", k, f)
		}
	}
}
