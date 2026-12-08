package labtests

import (
	"regexp"
	"strconv"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/sshhost"
)

// The SSH server's RSA host key. It CANNOT be fully undone:
//
//  1. A new RSA host key (rlSshServerRegenerateHostKey = rsa), through the
//     app's own route. The switch must present a different key, the default
//     key flag must stop naming RSA, and the app's known-hosts.json must
//     hold the new key.
//  2. Back to the switch's own key (rlSshServerDeleteSelfKey = rsa). The
//     flag must name RSA again and the app must trust the key presented
//     then. Whether that key is the same one the switch had before step 1
//     is recorded, not assumed.
//
// The keys are read by opening an SSH connection and closing it before any
// user name or password is checked. No key table is read over SNMP.
// Nothing is saved to startup and nothing restarts. SSH clients other than
// the app (PuTTY, OpenSSH) will warn that the key changed. Last line:
// RESTORED OK (the flag is back and the original key is presented again),
// KEY CHANGED (the flag is back but the switch made a different key of its
// own), or NOT RESTORED.
func init() {
	register(Test{Name: "ssh-host-key", NotInAll: "replaces the SSH host key and cannot be fully undone", Run: runSshHostKey})
}

type hostKeyState struct {
	on, port, flag     int64
	flagOK             bool
	presented, trusted string
}

var (
	keyFlag  = map[int64]string{1: "rsa", 2: "dsa", 3: "rsa and dsa", 4: "ec", 99: "all", 100: "none"}
	sha256RE = regexp.MustCompile(`^SHA256:`)
)

func rsaDefault(f int64) bool { return f == 1 || f == 3 || f == 99 }

func runSshHostKey(k *labkit.Kit, a Args) int {
	sshOn, sshPort, sshDefaultKeys := vendor+".78.2.102.0", vendor+".78.2.101.0", vendor+".78.2.105.0"
	state := func() hostKeyState {
		var s hostKeyState
		s.on, _ = k.Num(sshOn)
		if p, ok := k.Num(sshPort); ok && p != 0 {
			s.port = p
		} else {
			s.port = 22
		}
		s.flag, s.flagOK = k.Num(sshDefaultKeys)
		fp, err := sshhost.Presented(k.Host, int(s.port), 20*time.Second)
		if err != nil {
			fp = "unreadable: " + err.Error()
		}
		s.presented = fp
		s.trusted = sshhost.Remembered(k.KnownHosts(), k.Host, int(s.port))
		return s
	}
	flagStr := func(s hostKeyState) string {
		if !s.flagOK {
			return "null"
		}
		return strconv.FormatInt(s.flag, 10)
	}
	show := func(s hostKeyState) string {
		name := keyFlag[s.flag]
		if name == "" {
			name = "?"
		}
		t := s.trusted
		if t == "" {
			t = "nothing yet"
		}
		return "flag " + flagStr(s) + " (" + name + "), presents " + s.presented + ", app trusts " + t
	}
	nothing := "Nothing was changed."

	k.RefuseIfAppRunning("")
	s0 := state()
	k.Say("before: SSH " + map[bool]string{true: "on", false: "off"}[s0.on == 1] + " on port " + strconv.FormatInt(s0.port, 10) + "; " + show(s0))
	if s0.on != 1 || !sha256RE.MatchString(s0.presented) {
		k.Say("SSH is off or its key could not be read; stopping before any change.")
		return k.Finish("NOT STARTED", true, nothing)
	}
	if s0.trusted != "" && s0.trusted != s0.presented {
		k.Say("The app trusts a different key from the one the switch presents; review it in the app first. Stopping before any change.")
		return k.Finish("NOT STARTED", true, nothing)
	}
	if !rsaDefault(s0.flag) {
		k.Say("Note: the RSA key is already one made on request; step 2 will still go back to the switch's own.")
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	answered := func(t time.Time, r labkit.Reply) {
		d := r.Error()
		if d == "" {
			d = "before " + r.J("before").S() + ", after " + r.J("after").S() + ", default keys " + r.J("defaultKeys").S()
		}
		k.Say("  answered in " + itoa(int(time.Since(t).Round(time.Second)/time.Second)) + " s: " + d)
	}

	s1 := s0
	k.Section("1. a new RSA host key", func() error {
		t := time.Now()
		r := k.Post("/api/access/ssh-host-key", labkit.M{"action": "new"})
		answered(t, r)
		k.Check("the switch took it", r.HTTPOK, r.Error())
		s1 = state()
		k.Say("  now: " + show(s1))
		k.Check("the switch presents a different key", sha256RE.MatchString(s1.presented) && s1.presented != s0.presented, s1.presented)
		k.Check("the default key flag no longer names RSA", s1.flagOK && !rsaDefault(s1.flag), flagStr(s1))
		k.Check("the app trusts the new key", s1.trusted == s1.presented, s1.trusted)
		return nil
	})

	s2 := s1
	k.Section("2. back to the switch's own key", func() error {
		t := time.Now()
		r := k.Post("/api/access/ssh-host-key", labkit.M{"action": "default"})
		answered(t, r)
		k.Check("the switch took it", r.HTTPOK, r.Error())
		s2 = state()
		k.Say("  now: " + show(s2))
		k.Check("the default key flag names RSA again", rsaDefault(s2.flag), flagStr(s2))
		k.Check("the app trusts the key presented now", sha256RE.MatchString(s2.presented) && s2.trusted == s2.presented, s2.trusted)
		if s2.presented == s0.presented {
			k.Say("  the switch's own key is the SAME one it had before step 1")
		} else {
			k.Say("  the switch's own key is a DIFFERENT one from before step 1")
		}
		return nil
	})

	k.Section("refused before any SET", func() error {
		x := k.Post("/api/access/ssh-host-key", labkit.M{"action": "default"})
		d := x.Error()
		if d == "" {
			d = "taken"
		}
		k.Check("going back when the key is already the switch's own is refused", !x.HTTPOK && regexp.MustCompile(`already the switch`).MatchString(x.Error()), d)
		y := k.Post("/api/access/ssh-host-key", labkit.M{"action": "rotate"})
		k.Check("an unknown action is refused", !y.HTTPOK, y.Error())
		return nil
	})

	flagBack := s2.flag == s0.flag && s2.flagOK == s0.flagOK
	k.Check("the default key flag reads as before", flagBack, flagStr(s0)+" -> "+flagStr(s2))
	closing := "NOT RESTORED"
	if flagBack && s2.presented == s0.presented {
		closing = "RESTORED OK"
	} else if flagBack {
		closing = "KEY CHANGED: the flag is back, the switch now presents " + s2.presented + " (was " + s0.presented + ")"
	}
	return k.Finish(closing, true, "")
}
