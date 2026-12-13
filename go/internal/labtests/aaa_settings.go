package labtests

import (
	"fmt"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// aaa-settings: the AAA and password settings of 2.105 through the app's
// own routes. Password recovery is turned to the other state and back;
// management and 802.1X accounting are set to each method the app offers
// and back; the 802.1X interim update is set to 30 minutes and back. Each
// is read back from the switch. The system reader is then asked for the
// local users' password dates and the access reader for command
// authorization on the console. Nothing is saved to startup. Turning
// accounting on with no server only means no record is sent; signing in
// is not affected, and SNMP (this app) never is.
func init() {
	register(Test{Name: "aaa-settings", Run: runAaaSettings})
}

func runAaaSettings(k *labkit.Kit, a Args) int {
	recovery := vendor + ".79.70.0"
	acct := reads.AccountingOIDs()
	oids := []string{recovery, acct["management"], acct["dot1x"], acct["interim"]}
	spec := labkit.Spec{Objects: oids}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	var shown []string
	for _, o := range oids {
		v := "(none)"
		if b, ok := before[o]; ok {
			v = labkit.Enc(b.Value)
		}
		shown = append(shown, o[len(vendor)+1:]+"="+v)
	}
	k.Say("read before: " + strings.Join(shown, ", "))

	k.Section("password recovery to the other state and back", func() error {
		was, ok := k.Num(recovery)
		if !ok {
			k.Say("  the switch did not answer it, skipped")
			return nil
		}
		on := was == 2 // false(2): recovery is on
		r := k.Post("/api/system/password-recovery", labkit.M{"on": !on})
		d := r.Error()
		if d == "" {
			d = "via " + via(r)
		}
		k.Check(fmt.Sprintf("the switch took password recovery %v", !on), r.HTTPOK, d)
		k.Say("  the switch held other writes for " + labkit.Enc(r.J("settledSec").V) + " s after it")
		n, _ := k.Num(recovery)
		k.Check("it reads back", (n == 2) == !on)
		back := k.Post("/api/system/password-recovery", labkit.M{"on": on})
		n, _ = k.Num(recovery)
		k.Check("set back", back.HTTPOK && n == was, back.Error())
		k.Say("  and for " + labkit.Enc(back.J("settledSec").V) + " s after the set-back")
		return nil
	})

	method := map[string]int64{"none": 1, "radius": 2, "tacacs": 3}
	name := map[int64]string{1: "none", 2: "radius", 3: "tacacs"}
	for _, t := range []struct {
		setting string
		values  []string
	}{{"management", []string{"radius", "tacacs", "none"}}, {"dot1x", []string{"radius", "none"}}} {
		oid := acct[t.setting]
		k.Section(t.setting+" accounting through each method and back", func() error {
			was, ok := k.Num(oid)
			if !ok {
				k.Say("  the switch did not answer it, skipped")
				return nil
			}
			for _, v := range t.values {
				r := k.Post("/api/aaa/accounting", labkit.M{"setting": t.setting, "value": v})
				d := r.Error()
				if d == "" {
					d = "via " + via(r)
				}
				k.Check("the switch took "+v, r.HTTPOK, d)
				n, _ := k.Num(oid)
				k.Check("it reads back "+v, n == method[v])
			}
			back := k.Post("/api/aaa/accounting", labkit.M{"setting": t.setting, "value": name[was]})
			n, _ := k.Num(oid)
			k.Check("set back to "+name[was], back.HTTPOK && n == was, back.Error())
			return nil
		})
	}

	k.Section("802.1X interim updates to 30 minutes and back", func() error {
		oid := acct["interim"]
		was, ok := k.Num(oid)
		if !ok {
			k.Say("  the switch did not answer it, skipped")
			return nil
		}
		r := k.Post("/api/aaa/accounting", labkit.M{"setting": "interim", "value": 30})
		d := r.Error()
		if d == "" {
			d = "via " + via(r)
		}
		k.Check("the switch took 30", r.HTTPOK, d)
		n, _ := k.Num(oid)
		k.Check("it reads back 30", n == 30)
		back := k.Post("/api/aaa/accounting", labkit.M{"setting": "interim", "value": was})
		n, _ = k.Num(oid)
		k.Check(fmt.Sprintf("set back to %d", was), back.HTTPOK && n == was, back.Error())
		return nil
	})

	k.Section("values the app refuses never reach the switch", func() error {
		x := k.Post("/api/aaa/accounting", labkit.M{"setting": "dot1x", "value": "tacacs"})
		k.Check("802.1X accounting to TACACS+ is refused", !x.HTTPOK, x.Error())
		y := k.Post("/api/aaa/accounting", labkit.M{"setting": "interim", "value": 70000})
		k.Check("an interim of 70000 minutes is refused", !y.HTTPOK, y.Error())
		return nil
	})

	k.Section("the readers: password dates and command authorization", func() error {
		r, done, err := k.Reader()
		if err != nil {
			return err
		}
		defer done()
		sys, err := r.ReadSystem()
		if err != nil {
			return err
		}
		users := labkit.J{V: sys}.G("users")
		n, dated := 0, 0
		for _, u := range users.G("list").L() {
			n++
			if s := u.G("passwordSet").S(); len(s) == 10 && s[4] == '-' {
				dated++
			}
		}
		k.Check("every local user has a password date, as yyyy-mm-dd", n > 0 && dated == n, fmt.Sprintf("%d of %d", dated, n))
		k.Say("  password recovery on: " + labkit.Enc(users.G("passwordRecovery").V) + "; not the old password: " + labkit.Enc(users.G("rules", "notOld").V))
		acc, err := r.ReadAccess()
		if err != nil {
			return err
		}
		m := labkit.J{V: acc}.G("methods")
		k.Check("command authorization on the console is reported", !m.G("authorizeConsole").Nil() && !m.G("authorizeConfig").Nil())
		return nil
	})

	k.Restored(k.PutBackChanged(before, spec))
	return k.Finish("", true, "")
}
