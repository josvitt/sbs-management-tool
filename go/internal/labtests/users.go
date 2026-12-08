package labtests

import (
	"crypto/rand"
	"math/big"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/sshhost"
)

// Adding local users and changing their passwords. One throwaway user,
// privilege 1, removed at the end; nothing is saved to startup.
//
//  1. Read the switch's password rules and its users.
//  2. Add "sbstest" with a random password the rules allow, then sign in
//     as it over SSH with that password.
//  3. Change its password, then sign in with the new one and check the old
//     one no longer works.
//  4. Delete it, and check it is gone.
//
// No password is written to the output.
func init() {
	register(Test{Name: "users", Minutes: 20, SNMP: &labkit.Options{Timeout: 10 * time.Second, Retries: 0}, Run: runUsers})
}

// strongPassword is 16 characters from all four classes, no character next
// to itself or to its neighbour in the alphabet, so any complexity setting
// takes it.
func strongPassword() string {
	sets := []string{"ABCDEFGHJKMNPQRSTUVWXYZ", "abcdefghjkmnpqrstuvwxyz", "23456789", "!%*+-_=."}
	for {
		p := make([]byte, 16)
		for i := range p {
			set := sets[i%4]
			n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
			p[i] = set[n.Int64()]
		}
		ok := true
		seen := map[byte]bool{}
		for i, c := range p {
			seen[c] = true
			if i > 0 {
				d := int(c) - int(p[i-1])
				if d >= -1 && d <= 1 {
					ok = false
				}
			}
		}
		if ok && len(seen) >= 14 {
			return string(p)
		}
	}
}

var (
	userNamePrompt = regexp.MustCompile(`(?i)User ?Name:`)
	signInRefused  = regexp.MustCompile(`(?i)fail|incorrect|denied|User ?Name:\s*$`)
)

// signsIn says whether the switch lets user/pass in over SSH, with the
// terminal's own algorithms. The switch checks the password in the SSH
// handshake; if it asks again inside the shell ("User Name:"), the sign-in
// is finished there.
func signsIn(host, user, pass string) bool {
	done := make(chan bool, 1)
	go func() {
		cfg := sshhost.ClientConfig(user, pass, ssh.InsecureIgnoreHostKey(), 20*time.Second)
		c, err := ssh.Dial("tcp", net.JoinHostPort(host, "22"), cfg)
		if err != nil {
			done <- false
			return
		}
		defer c.Close()
		s, err := c.NewSession()
		if err != nil {
			done <- true
			return
		}
		defer s.Close()
		var mu sync.Mutex
		var out strings.Builder
		s.Stdout = writerFunc(func(b []byte) { mu.Lock(); out.Write(b); mu.Unlock() })
		in, _ := s.StdinPipe()
		_ = s.RequestPty("vt100", 24, 80, ssh.TerminalModes{})
		if err := s.Shell(); err != nil {
			done <- true
			return
		}
		text := func() string { mu.Lock(); defer mu.Unlock(); return out.String() }
		time.Sleep(2500 * time.Millisecond)
		if !userNamePrompt.MatchString(text()) {
			done <- true
			return
		}
		in.Write([]byte(user + "\r"))
		time.Sleep(1500 * time.Millisecond)
		in.Write([]byte(pass + "\r"))
		time.Sleep(4 * time.Second)
		t := text()
		if len(t) > 200 {
			t = t[len(t)-200:]
		}
		done <- !signInRefused.MatchString(t)
	}()
	select {
	case ok := <-done:
		return ok
	case <-time.After(30 * time.Second):
		return false
	}
}

type writerFunc func([]byte)

func (f writerFunc) Write(b []byte) (int, error) { f(b); return len(b), nil }

func runUsers(k *labkit.Kit, a Args) int {
	const name = "sbstest"
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	const note = "Nothing was saved to startup."
	status := func() labkit.Reply { return k.Post("/api/system/status", nil) }
	has := func(st labkit.Reply, n string) bool {
		return st.J("users", "list").Some(func(u labkit.J) bool { return u.G("name").S() == n })
	}
	find := func() labkit.J {
		u, _ := status().J("users", "list").Find(func(u labkit.J) bool { return u.G("name").S() == name })
		return u
	}

	// ---- 1. read
	st0 := status()
	if !k.Check("read the users", st0.HTTPOK && st0.J("users").B(), st0.Error()) {
		return k.Finish("", true, note)
	}
	k.Say("  " + itoa(st0.J("users", "list").Len()) + " local users; password rules " + st0.J("users", "rules").String())
	if has(st0, name) {
		r := k.Post("/api/system/user/delete", labkit.M{"name": name})
		res := "yes"
		if !r.HTTPOK {
			res = r.Error()
		}
		k.Say("  a " + name + " left from an earlier run was removed: " + res)
	}

	p1, p2 := strongPassword(), strongPassword()
	k.Section("add, sign in, change the password", func() error {
		// ---- 2. add
		ad := k.Post("/api/system/user/add", labkit.M{"name": name, "password": p1, "privilege": 1})
		u := find()
		d := ad.Error()
		if d == "" {
			d = "via " + ad.J("via").S()
		}
		k.Check("add "+name+" with privilege 1", ad.HTTPOK && u.G("privilege").Eq(1), d)
		if !u.Nil() {
			k.Check("sign in as "+name+" with its password", signsIn(k.Host, name, p1))
		}

		// ---- 3. change the password
		if !u.Nil() {
			c := k.Post("/api/system/user/password", labkit.M{"name": name, "password": p2})
			d := c.Error()
			if d == "" {
				d = "via " + c.J("via").S()
			}
			k.Check("change its password", c.HTTPOK, d)
			k.Check("sign in with the new password", signsIn(k.Host, name, p2))
			k.Check("the old password no longer works", !signsIn(k.Host, name, p1))
		}

		// ---- refusals
		dup := k.Post("/api/system/user/add", labkit.M{"name": name, "password": p1, "privilege": 1})
		d = dup.Error()
		if d == "" {
			d = "it was accepted"
		}
		k.Check("a second user with the same name is refused", !dup.HTTPOK || u.Nil(), d)
		weak := k.Post("/api/system/user/add", labkit.M{"name": "sbsweak", "password": "abc", "privilege": 1})
		d = weak.Error()
		if d == "" {
			d = "it was accepted"
		}
		k.Check("a password shorter than the rules allow is refused", !weak.HTTPOK && !has(status(), "sbsweak"), d)
		return nil
	})

	// ---- 4. delete
	for _, n := range []string{name, "sbsweak"} {
		if has(status(), n) {
			k.Post("/api/system/user/delete", labkit.M{"name": n})
		}
	}
	st := status()
	left := has(st, name) || has(st, "sbsweak")
	d := ""
	if left {
		d = "remove it with: no username " + name
	}
	k.Check("the test user is gone", !left, d)
	return k.Finish("", true, note)
}
