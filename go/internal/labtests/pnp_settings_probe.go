package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// pnp-settings-probe: each Plug and Play setting of the switch's PNP
// Settings page written over SNMP on the static table's "next" row, the
// way off was proven (the value with its owner static, 2, in one PDU), then
// put back to the default (owner default, 1). After each step it prints
// that setting's columns in both tables and the running configuration's
// pnp lines, so the encoding can be decoded (MODULE-STANDARD rule 6).
// The PnP password (column 13) is written once with a throwaway value and
// never read; its line in running is masked. Nothing is saved.
func init() {
	register(Test{Name: "pnp-settings-probe", Usage: "[--revert | --verify | --off | --reads | --dhcp]", Run: runPnpSettingsProbe, Minutes: 25,
		NotInAll: "a read-out for decoding the Plug and Play settings, not a test of the app"})
}

func runPnpSettingsProbe(k *labkit.Kit, a Args) int {
	row := func(col string) string { return pnpStatic + "." + col + ".1" }
	i := func(col string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: row(col), Type: 2, Value: v} }
	g := func(col string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: row(col), Type: 66, Value: v} }
	o := func(col string, b []byte) snmpx.SetVB { return snmpx.SetVB{OID: row(col), Type: 4, Value: b} }
	cols := func(cs ...string) string {
		var out []string
		for _, t := range []struct{ n, oid string }{{"params", pnpParams}, {"static", pnpStatic}} {
			for _, c := range cs {
				for _, r := range []string{"1", "2"} {
					vb, err := k.Get(t.oid + "." + c + "." + r)
					v := "?"
					if err == nil && len(vb) == 1 {
						v = fmt.Sprint(vb[0].Value)
						if b, ok := vb[0].Value.([]byte); ok {
							v = fmt.Sprintf("%x", b)
							if printable(b) {
								v += "(" + string(b) + ")"
							}
						}
					}
					out = append(out, t.n+"."+c+"."+r+"="+v)
				}
			}
		}
		st, _ := k.Num(pnpState)
		return strings.Join(out, " ") + fmt.Sprintf(" state=%d", st)
	}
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
		return labkit.JSON(got)
	}
	step := func(name string, show []string, vbs ...snmpx.SetVB) {
		err := k.Set(vbs...)
		labkit.Wait(2 * time.Second)
		k.Sayf("  %s: set %s", name, orOK(errText(err)))
		k.Say("    " + cols(show...))
		k.Say("    running: " + running())
	}

	if a.Flag("dhcp") {
		// PnP off right after DHCP auto-update or auto-config is turned off
		// and on again (the autoprov test's order), watched for 20 s.
		watch := func(label string) {
			for n := 0; n <= 4; n++ {
				k.Say("  " + label + fmt.Sprintf(" +%ds: ", n*5) + cols("28", "29"))
				if n < 4 {
					labkit.Wait(5 * time.Second)
				}
			}
		}
		toggle := func(oid string) {
			k.Set(snmpx.SetVB{OID: oid, Type: 2, Value: int64(2)})
			k.Set(snmpx.SetVB{OID: oid, Type: 2, Value: int64(1)})
		}
		k.Say("as found: " + cols("28", "29"))
		for _, c := range []struct{ name, oid string }{{"auto-update", vendor + ".76.17.0"}, {"auto-config", vendor + ".76.9.0"}, {"nothing", ""}} {
			k.Say("---- after " + c.name + " off and on")
			if c.oid != "" {
				toggle(c.oid)
			}
			err := k.Set(i("28", 1), i("29", 2))
			k.Say("  off: " + orOK(errText(err)))
			watch("off")
			k.Set(i("28", 0))
			labkit.Wait(3 * time.Second)
			k.Say("  on: " + cols("28", "29"))
		}
		return k.Finish("RESTORED OK", true, "Compared with the backup by the lab run.")
	}
	if a.Flag("reads") {
		// Which read after off turns it back on (the app's status read did, 9 Dec).
		off := func() {
			err := k.Set(i("28", 1), i("29", 2))
			k.Say("off: " + orOK(errText(err)) + " -> " + cols("28"))
		}
		try := func(label string, oids ...string) {
			off()
			_, err := k.Get(oids...)
			k.Say("  after GET " + label + " " + orOK(errText(err)) + ": " + cols("28"))
		}
		try("timer remainder", vendor+".234.5.0")
		try("not-ready reason", vendor+".234.3.0")
		for _, c := range []string{"2", "3", "5", "7", "9", "11", "12", "14", "15", "16", "17", "18", "19", "20", "21", "22", "26", "27"} {
			try("static "+c+".1", row(c))
		}
		off()
		if err := k.StartApp(); err != nil {
			k.Say("app: " + err.Error())
		}
		k.Say("  after starting the app: " + cols("28"))
		r := k.Post("/api/system/status", nil)
		k.Say("  after the app's status read: " + r.J("autoProvision").G("pnp", "on").String() + " " + cols("28"))
		k.Set(i("28", 0))
		k.Say("on: " + cols("28"))
		return k.Finish("RESTORED OK", true, "Compared with the backup by the lab run.")
	}
	if a.Flag("off") {
		// Off while it looks for its server (discovery), as seen on 9 Dec:
		// which rows say off, and when.
		watch := func(label string) {
			for n := 0; n <= 12; n++ {
				k.Say("  " + label + fmt.Sprintf(" +%ds: ", n*5) + cols("28", "29"))
				if n < 12 {
					labkit.Wait(5 * time.Second)
				}
			}
		}
		k.Say("as found: " + cols("28", "29"))
		k.Say("running: " + running())
		err := k.Set(i("28", 1), i("29", 2))
		k.Say("off: " + orOK(errText(err)))
		watch("off")
		k.Say("running: " + running())
		err = k.Set(i("28", 0))
		k.Say("on: " + orOK(errText(err)))
		watch("on")
		k.Say("running: " + running())
		return k.Finish("RESTORED OK", true, "Compared with the backup by the lab run.")
	}
	if a.Flag("verify") {
		all := []string{"2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "14", "15", "16", "17", "18", "19", "20", "21", "22", "26", "27"}
		k.Say("as found: " + cols(all...))
		k.Say("running: " + running())
		pnpDefault := []snmpx.SetVB{i("2", 16), o("3", []byte("pnpserver")), i("4", 5), i("5", 0), i("6", 5), g("7", 80), i("8", 5), g("9", 443), i("10", 5)}
		k.Say("---- transport")
		step("T0 default value + owner delete (from whatever is left)", []string{"2", "3", "4", "5", "6", "7", "8", "9", "10"}, pnpDefault...)
		step("T1 https by name, port 8443", []string{"2", "3", "4", "5", "6", "9", "10"}, i("5", 1), i("6", 2), g("9", 8443), i("10", 2), i("2", 16), o("3", []byte("pnp.example.test")), i("4", 2))
		step("T2 default value + owner delete", []string{"2", "3", "4", "5", "6", "7", "8", "9", "10"}, pnpDefault...)
		step("T3 http by IPv6 link local fe80::10 on VLAN 1 (ipv6z)", []string{"2", "3", "4"}, i("5", 0), i("6", 2), i("2", 4), o("3", []byte{0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x10, 0, 1, 0x86, 0xa0}), i("4", 2))
		step("T4 default value + owner delete", []string{"2", "3", "4", "5", "6"}, pnpDefault...)
		k.Say("---- timers")
		step("B1 all four timers manual", []string{"15", "16", "17", "18", "19", "20", "26", "27"}, g("15", 90), i("16", 2), g("17", 4), i("18", 2), g("19", 600), i("20", 2), g("26", 90), i("27", 2))
		step("B2 all four default value + owner delete", []string{"15", "16", "17", "18", "19", "20", "26", "27"}, g("15", 60), i("16", 5), g("17", 3), i("18", 5), g("19", 540), i("20", 5), g("26", 60), i("27", 5))
		step("B3 reconnect 45 manual", []string{"21", "22"}, g("21", 45), i("22", 2))
		step("B4 reconnect default value + owner delete", []string{"21", "22"}, g("21", 30), i("22", 5))
		k.Say("---- user: the switch's own row (oracle, merged into running in this lab only)")
		err := k.MergeRunning("pnp device username sbsprobe password Probe-Only-1")
		k.Say("  merge: " + orOK(errText(err)))
		labkit.Wait(3 * time.Second)
		k.Say("    " + cols("11", "12", "14"))
		k.Say("    running: " + running())
		err = k.MergeRunning("no pnp device")
		k.Say("  merge no pnp device: " + orOK(errText(err)))
		labkit.Wait(3 * time.Second)
		k.Say("    " + cols("11", "12", "14"))
		k.Say("    running: " + running())
		step("U1 name + password + owners static (SNMP)", []string{"11", "12", "14"}, o("11", []byte("sbsprobe")), i("12", 2), o("13", []byte("Probe-Only-1")), i("14", 2))
		step("U2 empty + owners delete", []string{"11", "12", "14"}, o("11", []byte{}), i("12", 5), o("13", []byte{}), i("14", 5))
		k.Say("as left: " + cols(all...))
		k.Say("running: " + running())
		return k.Finish("RESTORED OK", true, "Compared with the backup by the lab run.")
	}
	if a.Flag("revert") {
		k.Say("as found: " + cols("2", "3", "4", "11", "12", "14", "21", "22"))
		k.Say("running: " + running())
		set45 := func() { step("set reconnect 45, owner static", []string{"21", "22"}, g("21", 45), i("22", 2)) }
		k.Say("---- reconnect interval: ways back to the default")
		set45()
		step("R1 owner delete (5) alone", []string{"21", "22"}, i("22", 5))
		set45()
		step("R2 value 30 alone", []string{"21", "22"}, g("21", 30))
		set45()
		step("R3 value 30 + owner default", []string{"21", "22"}, g("21", 30), i("22", 1))
		step("set 50, owner static (after a revert)", []string{"21", "22"}, g("21", 50), i("22", 2))
		step("R4 owner default alone", []string{"21", "22"}, i("22", 1))
		step("R5 value 30 + owner delete", []string{"21", "22"}, g("21", 30), i("22", 5))
		k.Say("---- server: ways back to the default")
		step("set IPv4 192.0.2.10, owner static", []string{"2", "3", "4"}, i("2", 1), o("3", []byte{192, 0, 2, 10}), i("4", 2))
		step("S1 owner delete (5) alone", []string{"2", "3", "4"}, i("4", 5))
		step("set IPv4 192.0.2.11, owner static", []string{"2", "3", "4"}, i("2", 1), o("3", []byte{192, 0, 2, 11}), i("4", 2))
		step("S2 owner default alone", []string{"2", "3", "4"}, i("4", 1))
		k.Say("---- user name and password")
		step("U1 name alone, owner static", []string{"11", "12", "14"}, o("11", []byte("sbsprobe")), i("12", 2))
		step("U2 password alone, owner static", []string{"11", "12", "14"}, o("13", []byte("Probe-Only-1")), i("14", 2))
		step("U3 name, password, owners in one PDU (password first)", []string{"11", "12", "14"}, o("13", []byte("Probe-Only-1")), i("14", 2), o("11", []byte("sbsprobe")), i("12", 2))
		step("U4 owners delete", []string{"11", "12", "14"}, i("12", 5), i("14", 5))
		step("U5 owners default, empty values", []string{"11", "12", "14"}, o("11", []byte{}), i("12", 1), o("13", []byte{}), i("14", 1))
		k.Say("as left: " + cols("2", "3", "4", "11", "12", "14", "21", "22"))
		k.Say("running: " + running())
		return k.Finish("RESTORED OK", true, "Compared with the backup by the lab run.")
	}
	k.Say("as found: " + cols("2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "14", "15", "16", "17", "18", "19", "20", "21", "22", "26", "27", "28", "29"))
	k.Say("running: " + running())

	type setting struct {
		name  string
		show  []string
		forms [][]snmpx.SetVB
		back  [][]snmpx.SetVB
	}
	settings := []setting{
		{"transport: http, server by IPv4 192.0.2.10, port 8080", []string{"2", "3", "4", "5", "6", "7", "8"},
			[][]snmpx.SetVB{
				{i("5", 0), i("6", 2), g("7", 8080), i("8", 2), i("2", 1), o("3", []byte{192, 0, 2, 10}), i("4", 2)},
			},
			[][]snmpx.SetVB{{i("4", 1), i("6", 1), i("8", 1)}, {i("2", 16), o("3", []byte("pnpserver")), i("4", 1), i("5", 0), i("6", 1), g("7", 80), i("8", 1)}}},
		{"transport: https, server by name pnp.example.test, port 8443", []string{"2", "3", "4", "5", "6", "9", "10"},
			[][]snmpx.SetVB{
				{i("5", 1), i("6", 2), g("9", 8443), i("10", 2), i("2", 16), o("3", []byte("pnp.example.test")), i("4", 2)},
			},
			[][]snmpx.SetVB{{i("4", 1), i("6", 1), i("10", 1)}, {i("2", 16), o("3", []byte("pnpserver")), i("4", 1), i("5", 0), i("6", 1), g("9", 443), i("10", 1)}}},
		{"transport: server by IPv6 global 2001:db8::10", []string{"2", "3", "4"},
			[][]snmpx.SetVB{
				{i("2", 2), o("3", []byte{0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x10}), i("4", 2)},
			},
			[][]snmpx.SetVB{{i("4", 1)}, {i("2", 16), o("3", []byte("pnpserver")), i("4", 1)}}},
		{"user: name sbsprobe, password (throwaway)", []string{"11", "12", "14"},
			[][]snmpx.SetVB{
				{o("11", []byte("sbsprobe")), i("12", 2), o("13", []byte("Probe-Only-1")), i("14", 2)},
				{o("11", []byte("sbsprobe")), i("12", 2)},
			},
			[][]snmpx.SetVB{{i("12", 1), i("14", 1)}, {o("11", []byte{}), i("12", 1), o("13", []byte{}), i("14", 1)}}},
		{"reconnect interval 45", []string{"21", "22"},
			[][]snmpx.SetVB{{g("21", 45), i("22", 2)}, {i("21", 45), i("22", 2)}},
			[][]snmpx.SetVB{{i("22", 1)}, {g("21", 30), i("22", 1)}}},
		{"discovery timeout 90", []string{"15", "16"},
			[][]snmpx.SetVB{{g("15", 90), i("16", 2)}, {i("15", 90), i("16", 2)}},
			[][]snmpx.SetVB{{i("16", 1)}, {g("15", 60), i("16", 1)}}},
		{"exponential factor 4", []string{"17", "18"},
			[][]snmpx.SetVB{{g("17", 4), i("18", 2)}, {i("17", 4), i("18", 2)}},
			[][]snmpx.SetVB{{i("18", 1)}, {g("17", 3), i("18", 1)}}},
		{"max discovery timeout 600", []string{"19", "20"},
			[][]snmpx.SetVB{{g("19", 600), i("20", 2)}, {i("19", 600), i("20", 2)}},
			[][]snmpx.SetVB{{i("20", 1)}, {g("19", 540), i("20", 1)}}},
		{"watchdog timeout 90", []string{"26", "27"},
			[][]snmpx.SetVB{{g("26", 90), i("27", 2)}, {i("26", 90), i("27", 2)}},
			[][]snmpx.SetVB{{i("27", 1)}, {g("26", 60), i("27", 1)}}},
	}
	for _, s := range settings {
		k.Say("---- " + s.name)
		for n, f := range s.forms {
			step(fmt.Sprintf("form %d", n+1), s.show, f...)
		}
		for n, b := range s.back {
			step(fmt.Sprintf("back %d", n+1), s.show, b...)
		}
	}
	k.Say("---- the session table and timers (read only)")
	for _, oid := range []string{vendor + ".234.2.0", vendor + ".234.3.0", pnpState, vendor + ".234.5.0"} {
		v, ok := k.Num(oid)
		k.Sayf("  %s = %d (%v)", oid, v, ok)
	}
	k.Say("as left: " + cols("2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "14", "15", "16", "17", "18", "19", "20", "21", "22", "26", "27", "28", "29"))
	k.Say("running: " + running())
	return k.Finish("RESTORED OK", true, "Compared with the backup by the lab run.")
}

func orOK(s string) string {
	if s == "" {
		return "ok"
	}
	return s
}
