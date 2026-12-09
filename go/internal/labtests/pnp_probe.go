package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// pnp-probe: finds a way to turn Cisco Plug and Play off that the switch
// keeps. It prints the PnP tables (never column 13, the PnP password),
// tries each SNMP form of the write on the static table and reads back the
// state in force after each, then turns PnP off the way the switch's own
// configuration does ("no pnp enable", merged into running over TFTP) and
// prints the tables again, so the switch-made row can be decoded
// (MODULE-STANDARD rule 6). Everything is put back; nothing is saved.
func init() {
	register(Test{Name: "pnp-probe", Run: runPnpProbe, Minutes: 15,
		NotInAll: "a read-out for decoding the Plug and Play tables, not a test of the app"})
}

const (
	pnpParams = vendor + ".234.1.1"
	pnpStatic = vendor + ".234.6.1"
	pnpResume = vendor + ".234.2.0"
	pnpState  = vendor + ".234.4.0"
)

func runPnpProbe(k *labkit.Kit, a Args) int {
	show := func(title string) {
		k.Say("  -- " + title)
		for _, t := range []struct{ name, oid string }{{"params", pnpParams}, {"static", pnpStatic}} {
			rows, err := k.Walk(t.oid)
			if err != nil {
				k.Say("    walk " + t.name + ": " + err.Error())
				continue
			}
			var line []string
			for _, r := range rows {
				rest := strings.TrimPrefix(r.OID, t.oid+".")
				if strings.HasPrefix(rest, "13.") {
					continue // the PnP password
				}
				v := fmt.Sprint(r.Value)
				if b, ok := r.Value.([]byte); ok {
					v = fmt.Sprintf("%x", b)
					if printable(b) {
						v += "(" + string(b) + ")"
					}
				}
				line = append(line, rest+"="+v)
			}
			k.Sayf("    %s: %s", t.name, strings.Join(line, " "))
		}
		st, _ := k.Num(pnpState)
		k.Sayf("    rlPNPState=%d", st)
	}
	state := func() string {
		inForce, _ := k.Num(pnpParams + ".28.2")
		s1, _ := k.Num(pnpStatic + ".28.1")
		s2, _ := k.Num(pnpStatic + ".28.2")
		st, _ := k.Num(pnpState)
		return fmt.Sprintf("inForce=%d static.next=%d static.current=%d state=%d", inForce, s1, s2, st)
	}
	off := func() bool {
		v, _ := k.Num(pnpParams + ".28.2")
		st, _ := k.Num(pnpState)
		return v == 1 || st == 5
	}
	i := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: v} }
	running := func() string {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			return "fetch failed: " + err.Error()
		}
		var got []string
		for _, l := range strings.Split(t, "\n") {
			l = strings.TrimSpace(l)
			if strings.Contains(l, "pnp") {
				if j := strings.Index(l, "password"); j >= 0 {
					l = l[:j] + "password ****"
				}
				got = append(got, l)
			}
		}
		return "running pnp lines: " + labkit.JSON(got)
	}
	enable := func() {
		k.Set(i(pnpStatic+".28.1", 0))
		if off() {
			k.MergeRunning("pnp enable")
		}
		labkit.Wait(3 * time.Second)
	}

	show("as found")
	k.Say("  " + state())
	k.Say("  " + running())
	if !k.Check("PnP is on to start with", !off(), state()) {
		return k.Finish("NOT STARTED", false, "-")
	}

	forms := []struct {
		name string
		vbs  []snmpx.SetVB
	}{
		{"next: admin disable + owner static", []snmpx.SetVB{i(pnpStatic+".28.1", 1), i(pnpStatic+".29.1", 2)}},
		{"next: admin disable + rowStatus active", []snmpx.SetVB{i(pnpStatic+".28.1", 1), i(pnpStatic+".30.1", 1)}},
		{"next: admin disable + owner static + rowStatus active", []snmpx.SetVB{i(pnpStatic+".28.1", 1), i(pnpStatic+".29.1", 2), i(pnpStatic+".30.1", 1)}},
		{"current: admin disable + rowStatus active", []snmpx.SetVB{i(pnpStatic+".28.2", 1), i(pnpStatic+".30.2", 1)}},
		{"current: admin disable + owner static + rowStatus active", []snmpx.SetVB{i(pnpStatic+".28.2", 1), i(pnpStatic+".29.2", 2), i(pnpStatic+".30.2", 1)}},
		{"both rows: admin disable", []snmpx.SetVB{i(pnpStatic+".28.1", 1), i(pnpStatic+".28.2", 1)}},
		{"next: admin disable, then resume on", nil},
		{"params current: owner static (its only writable column)", []snmpx.SetVB{i(pnpParams+".29.2", 2)}},
	}
	for _, f := range forms {
		k.Say("---- " + f.name)
		var err error
		if f.vbs == nil {
			err = k.Set(i(pnpStatic+".28.1", 1))
			if err == nil {
				err = k.Set(i(pnpResume, 1))
			}
		} else {
			err = k.Set(f.vbs...)
		}
		k.Say("  set: " + errText(err))
		k.Say("  at once: " + state())
		labkit.Wait(5 * time.Second)
		k.Say("  after 5 s: " + state())
		if off() {
			k.Say("  TURNED OFF by this form")
			show("after " + f.name)
		}
		enable()
		k.Say("  put back: " + state())
	}

	k.Section("the switch's own way: no pnp enable", func() error {
		err := k.MergeRunning("no pnp enable")
		k.Check("merge 'no pnp enable' into running", err == nil, errText(err))
		labkit.Wait(3 * time.Second)
		k.Check("PnP reads off", off(), state())
		show("after no pnp enable")
		k.Say("  " + running())
		return nil
	})

	k.Section("SNMP back on from off (static next enable)", func() error {
		err := k.Set(i(pnpStatic+".28.1", 0))
		labkit.Wait(3 * time.Second)
		k.Say("  set: " + errText(err) + " -> " + state())
		return nil
	})
	enable()
	show("put back")
	if k.Check("PnP is on again", !off(), state()) {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", false, "")
}
