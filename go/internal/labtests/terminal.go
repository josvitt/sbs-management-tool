package labtests

import (
	"encoding/json"
	"errors"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The SSH terminal, over the page's own WebSocket, on the lab switch only.
//
//  1. A throwaway local user "sbsterm" (privilege 1, a random password) is
//     added through the app (/api/system/user/add).
//  2. A terminal signs in as it: the switch's host key is remembered on
//     first use, the shell opens, the session shows in /api/sessions, and a
//     sign-in the switch asks for again in the shell is answered.
//  3. show version is captured in that session (keepOpen) and the prompt
//     ends it; then a second capture without keepOpen closes the session by
//     itself, as the tech-support button does.
//  4. A second connection finds the key it remembered; a wrong password is
//     refused with SSH's own words.
//  5. The user is deleted.
//
// The app is given a known-hosts file of its own, so the first connection
// is a first use. The password is never written to the output.
func init() {
	register(Test{Name: "terminal", Minutes: 20, Run: runTerminal})
}

type frame = map[string]any

// term is one terminal socket: the frames as they come, and waits on them.
type term struct {
	c      *websocket.Conn
	mu     sync.Mutex
	frames []frame
	text   strings.Builder
}

func openTerm(base, key string) (*term, error) {
	u := "ws" + strings.TrimPrefix(base, "http") + "/"
	h := map[string][]string{"Origin": {base}, dashkey.Header: {key}}
	c, _, err := websocket.DefaultDialer.Dial(u, h)
	if err != nil {
		return nil, err
	}
	t := &term{c: c}
	go func() {
		for {
			_, raw, err := c.ReadMessage()
			if err != nil {
				return
			}
			var f frame
			if json.Unmarshal(raw, &f) != nil {
				continue
			}
			t.mu.Lock()
			t.frames = append(t.frames, f)
			if f["type"] == "data" {
				t.text.WriteString(labkit.Str(f["data"]))
			}
			t.mu.Unlock()
		}
	}()
	return t, nil
}

func (t *term) send(m frame) { raw, _ := json.Marshal(m); t.c.WriteMessage(websocket.TextMessage, raw) }

func (t *term) Text() string { t.mu.Lock(); defer t.mu.Unlock(); return t.text.String() }

func (t *term) some(pred func(frame) bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, f := range t.frames {
		if pred(f) {
			return true
		}
	}
	return false
}

func (t *term) dump() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := labkit.JSON(t.frames)
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// until is the first frame pred takes, waiting up to d; nil when none came.
func (t *term) until(pred func(frame) bool, d time.Duration) frame {
	end := time.Now().Add(d)
	for {
		// pred may read the terminal itself (Text), so it runs on a copy,
		// without the lock held.
		t.mu.Lock()
		frames := append([]frame(nil), t.frames...)
		t.mu.Unlock()
		for _, f := range frames {
			if pred(f) {
				return f
			}
		}
		if time.Now().After(end) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (t *term) close() { t.c.Close() }

func isType(types ...string) func(frame) bool {
	return func(f frame) bool {
		for _, ty := range types {
			if f["type"] == ty {
				return true
			}
		}
		return false
	}
}

func runTerminal(k *labkit.Kit, a Args) int {
	const name = "sbsterm"
	if _, err := labkit.AssertLabHost(k.Host, os.Getenv); err != nil {
		k.Say(err.Error())
		return 2
	}
	note := "A throwaway user " + name + " was added, used over SSH and deleted; nothing was saved to startup."
	tmp, err := os.MkdirTemp("", "sbs-terminal-")
	if err != nil {
		k.Check("a folder for the trusted keys", false, err.Error())
		return k.Finish("NOT STARTED", false, note)
	}
	defer os.RemoveAll(tmp)
	known := filepath.Join(tmp, "known-hosts.json")
	os.Setenv("SBS_KNOWN_HOSTS_FILE", known)
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, note)
	}
	password := strongPassword()
	restored, added := true, false
	users := func() labkit.J { return k.Post("/api/system/status", nil).J("users", "list") }
	hasUser := func() bool { return users().Some(func(u labkit.J) bool { return u.G("name").S() == name }) }
	short := func(r labkit.Reply) string {
		s := labkit.JSON(r.M)
		if len(s) > 200 {
			s = s[:200]
		}
		return s
	}
	prompt := regexp.MustCompile(`[\w.-]+[#>]\s*$`)

	err = func() error {
		// ---- 1. a user to sign in as
		if hasUser() {
			k.Post("/api/system/user/delete", labkit.M{"name": name})
		}
		add := k.Post("/api/system/user/add", labkit.M{"name": name, "password": password, "privilege": 1})
		added = add.Status == 200
		if !k.Check("added the user "+name+" through the app", added, short(add)) {
			return errors.New("no user")
		}

		// ---- 2. sign in
		ta, err := openTerm(k.Base, k.Key)
		if err != nil {
			return err
		}
		defer ta.close()
		ta.send(frame{"type": "connect", "host": k.Host, "port": 22, "username": name, "password": password, "cols": 100, "rows": 30})
		firstRE := regexp.MustCompile(`^First connection: remembered host key SHA256:`)
		first := ta.until(func(f frame) bool { return f["type"] == "status" && firstRE.MatchString(labkit.Str(f["message"])) }, 30*time.Second)
		d := ta.dump()
		if first != nil {
			d = labkit.Str(first["message"])
		}
		k.Check("the switch's host key is remembered on first use", first != nil, d)
		ready := ta.until(isType("ready", "error", "ended"), 30*time.Second)
		if !k.Check("the shell opens", ready != nil && ready["type"] == "ready", labkit.JSON(ready)) {
			return errors.New("no shell")
		}
		kh, _ := os.ReadFile(known)
		fp := "-"
		if first != nil {
			m := strings.Fields(labkit.Str(first["message"]))
			fp = m[len(m)-1]
		}
		k.Check("known-hosts.json holds it", strings.Contains(string(kh), k.Host+":22") && strings.Contains(string(kh), fp))
		sessions := k.Do("GET", "/api/sessions", nil).J("sessions")
		k.Check("the session shows in /api/sessions", sessions.Some(func(x labkit.J) bool { return x.G("kind").S() == "ssh" && x.G("target").S() == k.Host }), sessions.String())
		time.Sleep(2500 * time.Millisecond)
		if userNamePrompt.MatchString(ta.Text()) {
			// The switch asks again in the shell: answered as a person would.
			ta.send(frame{"type": "input", "data": name + "\r"})
			time.Sleep(1500 * time.Millisecond)
			ta.send(frame{"type": "input", "data": password + "\r"})
			time.Sleep(3 * time.Second)
			k.Say("  the switch asked for the sign-in again in the shell; answered")
		}
		ta.send(frame{"type": "input", "data": "\r"})
		got := ta.until(func(frame) bool { return prompt.MatchString(ta.Text()) }, 10*time.Second)
		tail := ta.Text()
		if len(tail) > 80 {
			tail = tail[len(tail)-80:]
		}
		k.Check("a prompt comes back", got != nil || regexp.MustCompile(`[#>]\s*$`).MatchString(ta.Text()), labkit.JSON(tail))

		// ---- 3. captures
		ta.send(frame{"type": "exec", "command": "show version", "idleMs": 3000, "keepOpen": true})
		done := ta.until(isType("exec-done", "exec-error"), time.Minute)
		d = "no answer"
		if done != nil {
			d = labkit.Str(done["reason"]) + ", " + labkit.Str(done["bytes"]) + " bytes"
		}
		txt := labkit.Str(done["text"])
		k.Check("show version is captured, the prompt ending it", done != nil && done["type"] == "exec-done" && done["reason"] == "prompt returned" &&
			regexp.MustCompile(`(?i)version`).MatchString(txt) && !strings.Contains(txt, "\x1b"), d)
		k.Check("the progress was reported", ta.some(isType("exec-started")) && ta.some(isType("exec-progress")))
		ta.send(frame{"type": "exec", "command": "show clock", "idleMs": 2000})
		done2 := ta.until(func(f frame) bool { return f["type"] == "exec-done" && f["command"] == "show clock" }, time.Minute)
		ended := ta.until(isType("ended"), 15*time.Second)
		d = "no end"
		if ended != nil {
			d = labkit.Str(ended["message"])
		}
		k.Check("a capture without keepOpen closes the session by itself", done2 != nil && ended != nil, d)

		// ---- 4. again, and a wrong password
		tb, err := openTerm(k.Base, k.Key)
		if err != nil {
			return err
		}
		defer tb.close()
		tb.send(frame{"type": "connect", "host": k.Host, "port": 22, "username": name, "password": password, "cols": 100, "rows": 30})
		rb := tb.until(isType("ready", "error", "hostkey-changed"), 30*time.Second)
		firstAgain := tb.some(func(f frame) bool {
			return f["type"] == "status" && strings.Contains(labkit.Str(f["message"]), "First connection")
		})
		k.Check("a second connection finds the key it remembered", rb != nil && rb["type"] == "ready" && !firstAgain, labkit.JSON(rb))
		tb.send(frame{"type": "disconnect"})
		eb := tb.until(isType("ended"), 15*time.Second)
		k.Check("disconnect ends it", eb != nil, labkit.Str(eb["message"]))
		tc, err := openTerm(k.Base, k.Key)
		if err != nil {
			return err
		}
		defer tc.close()
		tc.send(frame{"type": "connect", "host": k.Host, "port": 22, "username": name, "password": password + "x"})
		rc := tc.until(isType("error", "ready"), 40*time.Second)
		d = "no answer"
		if rc != nil {
			d = labkit.Str(rc["message"])
		}
		k.Check("a wrong password is refused", rc != nil && rc["type"] == "error", d)
		return nil
	}()
	if err != nil {
		k.Check("the test ran to the end", false, strings.ReplaceAll(err.Error(), password, "***"))
	}

	// ---- 5. put back
	if added {
		time.Sleep(time.Second)
		del := k.Post("/api/system/user/delete", labkit.M{"name": name})
		if !k.Check("deleted the user "+name, del.Status == 200 && !hasUser(), short(del)) {
			restored = false
		}
	}
	closing := "RESTORED OK"
	if !restored {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, true, note)
}
