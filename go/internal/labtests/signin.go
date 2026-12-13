package labtests

import (
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// The sign-in settings: the idle timeouts, password expiry and the delay
// after a failed sign-in. Each is set to a test value through the app's
// route, read back, and put back. The web session limits are left out: .253
// refused every value. First the sign-in methods are read with the app's
// reader (shown only; it never asks for the line password or its salt).
// Last, two values the app refuses must not reach the switch. Nothing is
// saved to startup.
func init() {
	register(Test{Name: "signin", Run: runSignin})
}

func runSignin(k *labkit.Kit, a Args) int {
	// The test value of each setting: within the app's limits, and harmless
	// for the moment it is on (365 days of password expiry, the longest).
	try := []struct {
		key   string
		value int64
	}{{"consoleIdleSec", 1800}, {"sshIdleSec", 1200}, {"telnetIdleSec", 1200}, {"webIdleSec", 1200}, {"webHttpsIdleSec", 1200},
		{"passwordDays", 365}, {"delaySec", 2}, {"passwordHistory", 5}}
	oidOf := map[string]string{}
	var oids []string
	for _, kv := range reads.SignIn() {
		oidOf[kv.Name] = kv.OID
		oids = append(oids, kv.OID)
	}
	spec := labkit.Spec{Objects: oids}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	var shown []string
	for _, kv := range reads.SignIn() {
		v := "(none)"
		if b, ok := before[kv.OID]; ok {
			v = labkit.Enc(b.Value)
		}
		shown = append(shown, kv.Name+" "+v)
	}
	k.Say("read before: " + strings.Join(shown, ", "))

	k.Section("the sign-in methods, read with the app’s reader", func() error {
		r, done, err := k.Reader()
		if err != nil {
			return err
		}
		defer done()
		m, err := r.SignInMethods()
		if err != nil {
			return err
		}
		j := labkit.J{V: m}
		entry := func(e labkit.J) string {
			if e.Nil() {
				return "?"
			}
			l := e.G("list").S()
			if l == "" {
				l = "-"
			}
			return l + " = " + strings.Join(names(e.G("methods").V), ", ")
		}
		for _, w := range j.G("ways").L() {
			k.Say("  " + w.G("way").S() + ": sign in " + entry(w.G("signIn")) + "; enable " + entry(w.G("enable")))
		}
		k.Say("  command rows: " + strconv.Itoa(j.G("commands").Len()))
		k.Check("every way in has a sign-in list", j.G("ways").Len() > 0 && j.G("ways").Every(func(w labkit.J) bool { return w.G("signIn", "list").B() }))
		return nil
	})

	for _, t := range try {
		oid := oidOf[t.key]
		b, okb := before[oid]
		if !okb {
			k.Say("---- " + t.key + ": the switch did not answer it, skipped")
			continue
		}
		v := strconv.FormatInt(t.value, 10)
		k.Section(t.key+" to "+v+" and back", func() error {
			was, _ := strconv.ParseInt(labkit.Enc(b.Value), 10, 64)
			r := k.Post("/api/access/signin", labkit.M{"setting": t.key, "value": t.value})
			d := r.Error()
			if d == "" {
				d = "via " + via(r)
			}
			k.Check("the switch took "+t.key+" "+v, r.HTTPOK, d)
			n, _ := k.Num(oid)
			k.Check("it reads back "+v, n == t.value)
			back := k.Post("/api/access/signin", labkit.M{"setting": t.key, "value": was})
			n, _ = k.Num(oid)
			k.Check("set back to "+strconv.FormatInt(was, 10), back.HTTPOK && n == was, back.Error())
			return nil
		})
	}

	k.Section("values the app refuses never reach the switch", func() error {
		x := k.Post("/api/access/signin", labkit.M{"setting": "sshIdleSec", "value": 30})
		k.Check("an SSH idle time of 30 s is refused", !x.HTTPOK, x.Error())
		y := k.Post("/api/access/signin", labkit.M{"setting": "delaySec", "value": 11})
		k.Check("a delay of 11 s is refused", !y.HTTPOK, y.Error())
		return nil
	})

	k.Restored(k.PutBackChanged(before, spec))
	return k.Finish("", true, "")
}
