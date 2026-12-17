// Package sshhost is the SSH host key a switch presents
// and the keys the app trusts (known-hosts.json, docs/STORAGE.md).
package sshhost

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/josvitt/sbs-management-tool/go/internal/store"
)

// appAlgorithms is ssh-algorithms.js APP_SSH_ALGORITHMS, in its order: the
// switch takes the first it also has, so the same key is presented to both
// servers.
var appAlgorithms = struct{ kex, cipher, hostKey, mac []string }{
	kex: []string{"curve25519-sha256", "curve25519-sha256@libssh.org", "ecdh-sha2-nistp256", "ecdh-sha2-nistp384", "ecdh-sha2-nistp521",
		"diffie-hellman-group-exchange-sha256", "diffie-hellman-group14-sha256", "diffie-hellman-group16-sha512",
		"diffie-hellman-group14-sha1", "diffie-hellman-group-exchange-sha1", "diffie-hellman-group1-sha1"},
	cipher: []string{"aes128-gcm@openssh.com", "aes256-gcm@openssh.com", "chacha20-poly1305@openssh.com",
		"aes128-ctr", "aes192-ctr", "aes256-ctr", "aes128-cbc", "aes192-cbc", "aes256-cbc", "3des-cbc"},
	hostKey: []string{"ssh-ed25519", "ecdsa-sha2-nistp256", "rsa-sha2-512", "rsa-sha2-256", "ssh-rsa", "ssh-dss"},
	mac:     []string{"hmac-sha2-256-etm@openssh.com", "hmac-sha2-512-etm@openssh.com", "hmac-sha2-256", "hmac-sha2-512", "hmac-sha1", "hmac-md5"},
}

// usable is the names x/crypto implements, in the order given.
func usable(names []string, have ...[]string) []string {
	ok := map[string]bool{}
	for _, l := range have {
		for _, n := range l {
			ok[n] = true
		}
	}
	var out []string
	for _, n := range names {
		if ok[n] {
			out = append(out, n)
		}
	}
	return out
}

var errSeen = errors.New("host key seen")

// Presented is presentedFingerprint: the key's "SHA256:..." fingerprint,
// read in the key exchange and the connection closed before any user name
// or password is sent.
func Presented(host string, port int, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	if port == 0 {
		port = 22
	}
	late := fmt.Errorf("The switch did not answer on SSH within %d seconds.", int(math.Round(timeout.Seconds())))
	sup, insec := ssh.SupportedAlgorithms(), ssh.InsecureAlgorithms()
	fp := ""
	cfg := &ssh.ClientConfig{
		User: "host-key-check",
		Config: ssh.Config{
			KeyExchanges: usable(appAlgorithms.kex, sup.KeyExchanges, insec.KeyExchanges),
			Ciphers:      usable(appAlgorithms.cipher, sup.Ciphers, insec.Ciphers),
			MACs:         usable(appAlgorithms.mac, sup.MACs, insec.MACs),
		},
		HostKeyAlgorithms: usable(appAlgorithms.hostKey, sup.HostKeys, insec.HostKeys),
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fp = ssh.FingerprintSHA256(key)
			return errSeen
		},
		Timeout: timeout,
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return "", late
		}
		return "", errors.New("SSH: " + nodeNetError(err, addr))
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	c, _, _, err := ssh.NewClientConn(conn, addr, cfg)
	if c != nil {
		c.Close()
	}
	if fp != "" {
		return fp, nil
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "", late
	}
	return "", errors.New("SSH: " + err.Error())
}

// nodeNetError is a dial failure as Node words it (connect ECONNREFUSED ...).
// Windows words them its own way ("No connection could be made because the
// target machine actively refused it", WSAECONNREFUSED 10061), so the error
// number is checked as well as the text.
func nodeNetError(err error, addr string) string {
	s := err.Error()
	var en syscall.Errno
	winErr := func(n syscall.Errno) bool { return runtime.GOOS == "windows" && errors.As(err, &en) && en == n }
	switch {
	case errors.Is(err, syscall.ECONNREFUSED) || winErr(10061) || strings.Contains(s, "connection refused"):
		return "connect ECONNREFUSED " + addr
	case winErr(10065) || strings.Contains(s, "no route to host"):
		return "connect EHOSTUNREACH " + addr
	case winErr(10051) || strings.Contains(s, "network is unreachable"):
		return "connect ENETUNREACH " + addr
	}
	return s
}

// File is known-hosts.json beside the app, or SBS_KNOWN_HOSTS_FILE.
func File(appDir string) string {
	if f := os.Getenv("SBS_KNOWN_HOSTS_FILE"); f != "" {
		return f
	}
	return filepath.Join(appDir, "known-hosts.json")
}

func keyOf(host string, port int) string {
	if port == 0 {
		port = 22
	}
	return strings.ToLower(strings.TrimSpace(host)) + ":" + strconv.Itoa(port)
}

type entry struct {
	key string
	raw json.RawMessage
}

// load is the file's entries in their order, those with a fingerprint.
func load(file string) []entry {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	var out []entry
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil
		}
		k, _ := t.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil
		}
		var v struct {
			Fingerprint any `json:"fingerprint"`
		}
		if json.Unmarshal(raw, &v) != nil || !truthy(v.Fingerprint) {
			continue
		}
		// A key met twice: the last one, in the first one's place.
		found := false
		for i := range out {
			if out[i].key == k {
				out[i].raw, found = raw, true
			}
		}
		if !found {
			out = append(out, entry{k, raw})
		}
	}
	return out
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	}
	return true
}

// Remembered is the fingerprint trusted for host:port, or "".
func Remembered(file, host string, port int) string {
	k := keyOf(host, port)
	for _, e := range load(file) {
		if e.key == k {
			var v struct {
				Fingerprint any `json:"fingerprint"`
			}
			_ = json.Unmarshal(e.raw, &v)
			if s, ok := v.Fingerprint.(string); ok {
				return s
			}
			b, _ := jsonText(v.Fingerprint)
			return string(b)
		}
	}
	return ""
}

var fpText = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)

// jsonText is JSON.stringify's text of v (no HTML escapes).
func jsonText(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

func iso(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// Trust is trust: the key the user (or the app, after changing it) trusts
// for host:port, written as known-hosts.js writes the file.
func Trust(file, host string, port int, fp string) error {
	if !fpText.MatchString(fp) {
		return errors.New("Not a SHA256 host-key fingerprint.")
	}
	knownMu.Lock()
	defer knownMu.Unlock()
	k := keyOf(host, port)
	list := load(file)
	now := iso(time.Now())
	first := now
	at := -1
	for i, e := range list {
		if e.key == k {
			at = i
			var v struct {
				FirstSeen any `json:"firstSeen"`
			}
			_ = json.Unmarshal(e.raw, &v)
			if truthy(v.FirstSeen) {
				b, _ := jsonText(v.FirstSeen)
				first = string(b)
			} else {
				b, _ := jsonText(first)
				first = string(b)
			}
		}
	}
	if at < 0 {
		b, _ := jsonText(first)
		first = string(b)
	}
	fpJSON, _ := jsonText(fp)
	nowJSON, _ := jsonText(now)
	raw := json.RawMessage(`{"fingerprint":` + string(fpJSON) + `,"firstSeen":` + first + `,"trustedAt":` + string(nowJSON) + `}`)
	if at >= 0 {
		list[at].raw = raw
	} else {
		list = append(list, entry{k, raw})
	}
	return store.WriteFileAtomic(file, render(list), 0)
}

// render is JSON.stringify(object, null, 2).
func render(list []entry) []byte {
	if len(list) == 0 {
		return []byte("{}")
	}
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, e := range list {
		kb, _ := jsonText(e.key)
		var v bytes.Buffer
		_ = json.Indent(&v, e.raw, "  ", "  ")
		b.WriteString("  " + string(kb) + ": " + v.String())
		if i < len(list)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}")
	return b.Bytes()
}

// knownMu keeps one check or trust at a time on the file.
var knownMu sync.Mutex

// Check is trust on first use. A host:port not met
// before has its key remembered ("new"); the remembered key again is
// "match"; another key is "changed", with the one expected.
func Check(file, host string, port int, key ssh.PublicKey) (result, fp, expected string) {
	knownMu.Lock()
	defer knownMu.Unlock()
	fp = ssh.FingerprintSHA256(key)
	if known := Remembered(file, host, port); known != "" {
		if known == fp {
			return "match", fp, ""
		}
		return "changed", fp, known
	}
	list := load(file)
	fpJSON, _ := jsonText(fp)
	nowJSON, _ := jsonText(iso(time.Now()))
	list = append(list, entry{keyOf(host, port), json.RawMessage(`{"fingerprint":` + string(fpJSON) + `,"firstSeen":` + string(nowJSON) + `}`)})
	_ = store.WriteFileAtomic(file, render(list), 0) // still accepted when it cannot be written
	return "new", fp, ""
}

// ClientConfig is the terminal's connection (routes/terminal.js
// conn.connect): the password, the algorithms ssh-algorithms.js offers in
// its order, and hostKey deciding on the key.
func ClientConfig(user, password string, hostKey ssh.HostKeyCallback, timeout time.Duration) *ssh.ClientConfig {
	sup, insec := ssh.SupportedAlgorithms(), ssh.InsecureAlgorithms()
	return &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
			// A switch that asks for the password by keyboard-interactive
			// gets the same password.
			ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = password
				}
				return answers, nil
			}),
		},
		Config: ssh.Config{
			KeyExchanges: usable(appAlgorithms.kex, sup.KeyExchanges, insec.KeyExchanges),
			Ciphers:      usable(appAlgorithms.cipher, sup.Ciphers, insec.Ciphers),
			MACs:         usable(appAlgorithms.mac, sup.MACs, insec.MACs),
		},
		HostKeyAlgorithms: usable(appAlgorithms.hostKey, sup.HostKeys, insec.HostKeys),
		HostKeyCallback:   hostKey,
		Timeout:           timeout,
	}
}
