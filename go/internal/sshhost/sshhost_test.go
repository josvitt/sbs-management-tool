package sshhost

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// The file as known-hosts.js reads and writes it.
func TestTrustWritesAsNodeDoes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "known-hosts.json")
	if err := os.WriteFile(file, []byte(`{"b.example:22":{"fingerprint":"SHA256:x","firstSeen":"2026-12-01T09:00:00.000Z","note":"<kept>"},"gone:22":{"firstSeen":"x"},"A.example:2222":{"fingerprint":"SHA256:y","firstSeen":"2026-12-02T09:00:00.000Z"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	fp := "SHA256:" + strings.Repeat("A", 43)
	if err := Trust(file, " A.EXAMPLE ", 2222, fp); err != nil {
		t.Fatal(err)
	}
	if got := Remembered(file, "a.example", 2222); got != fp {
		t.Fatalf("remembered %q", got)
	}
	if err := Trust(file, "b.example", 22, fp); err != nil {
		t.Fatal(err)
	}
	if err := Trust(file, "new.example", 0, fp); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(file)
	text := string(data)
	for _, want := range []string{"{\n  \"b.example:22\": {\n    \"fingerprint\": \"SHA256:A", "\"firstSeen\": \"2026-12-01T09:00:00.000Z\",\n    \"trustedAt\": \"", "\"A.example:2222\": {\n    \"fingerprint\": \"SHA256:y\"", "\"a.example:2222\"", "\"new.example:22\""} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
	// Node keeps a key as the file spells it, and drops one with no fingerprint.
	if strings.Contains(text, "gone:22") {
		t.Fatalf("kept an entry Node drops:\n%s", text)
	}
	if err := Trust(file, "x", 22, "SHA256:short"); err == nil || err.Error() != "Not a SHA256 host-key fingerprint." {
		t.Fatalf("bad fingerprint: %v", err)
	}
	// Node reads it back the same (when node is here).
	if node, err := exec.LookPath("node"); err == nil {
		cmd := exec.Command(node, "-e", `process.env.SBS_KNOWN_HOSTS_FILE=process.argv[2];const kh=require(process.argv[1]);process.stdout.write(String(kh.remembered("a.example",2222)))`, mustAbs(t, "../../../known-hosts.js"), file)
		got, err2 := cmd.Output()
		if err2 != nil {
			t.Fatalf("node: %v", err2)
		}
		if string(got) != fp {
			t.Fatalf("node reads %q", got)
		}
	}
}

func mustAbs(t *testing.T, p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// The key an SSH server presents, read before any sign-in.
func TestPresented(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	cfg := &ssh.ServerConfig{NoClientAuth: false, PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { return nil, nil }}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _, _, _ = ssh.NewServerConn(c, cfg); c.Close() }()
		}
	}()
	port, _ := strconv.Atoi(strings.Split(ln.Addr().String(), ":")[1])
	fp, err := Presented("127.0.0.1", port, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if fp != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Fatalf("got %s", fp)
	}
	ln.Close()
	if _, err := Presented("127.0.0.1", port, time.Second); err == nil || !strings.HasPrefix(err.Error(), "SSH: connect ECONNREFUSED 127.0.0.1:") {
		t.Fatalf("closed port: %v", err)
	}
}
