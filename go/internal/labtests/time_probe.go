package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// time-probe: the time and SNTP settings of the switch's Time Settings
// pages that the app did not write yet, each written once over SNMP and
// put back, printing the objects and the running configuration's clock and
// sntp lines after each step, so the encoding can be decoded
// (MODULE-STANDARD rule 6). An SNTP authentication key is made once with a
// configuration line (the switch's own row) and once over SNMP, and its
// table read without the key value (column 2 is never read; the key in
// running is masked). A test server 192.0.2.11 (TEST-NET-1) is added with
// that key and removed. Nothing is saved.
func init() {
	register(Test{Name: "time-probe", Run: runTimeProbe, Minutes: 15,
		NotInAll: "a read-out for decoding the time and SNTP settings, not a test of the app"})
}

const (
	tpTime   = vendor + ".92.1"
	tpNtp    = vendor + ".92.2.1"
	tpSntp   = vendor + ".92.2.2"
	tpKeys   = tpSntp + ".13.1"
	tpServer = tpSntp + ".17.1"
	tpKeyID  = 4242
)

// tpTestServer is the index of 192.0.2.11 in the server table: type 1, length 4, the address.
const tpTestServer = "1.4.192.0.2.11"

func runTimeProbe(k *labkit.Kit, a Args) int {
	scalars := []struct{ n, oid string }{
		{"method", tpTime + ".5.0"}, {"dhcpZone", tpTime + ".17.0"}, {"pcClock", tpTime + ".18.0"},
		{"haveBeenSet", tpTime + ".19.0"}, {"clockStatus", tpTime + ".16.0"},
		{"pollInterval", tpNtp + ".4.0"}, {"unicast", tpSntp + ".2.0"}, {"broadcast", tpSntp + ".3.0"},
		{"anycast", tpSntp + ".4.0"}, {"poll", tpSntp + ".5.0"}, {"auth", tpSntp + ".8.0"},
		{"timeValid", tpSntp + ".9.0"}, {"port", tpSntp + ".14.0"}, {"sinceSync", tpSntp + ".20.0"},
	}
	show := func(v any) string {
		if b, ok := v.([]byte); ok {
			s := fmt.Sprintf("%x", b)
			if printable(b) && len(b) > 0 {
				s += "(" + string(b) + ")"
			}
			return s
		}
		return fmt.Sprint(v)
	}
	state := func() string {
		var out []string
		for _, s := range scalars {
			vb, err := k.Get(s.oid)
			v := "?"
			if err == nil && len(vb) == 1 {
				v = show(vb[0].Value)
			}
			out = append(out, s.n+"="+v)
		}
		return strings.Join(out, " ")
	}
	walk := func(base string, skipCol int) string {
		vbs, err := k.Walk(base)
		if err != nil {
			return "walk failed: " + err.Error()
		}
		var out []string
		for _, vb := range vbs {
			tail := strings.TrimPrefix(vb.OID, base+".")
			if skipCol > 0 && strings.HasPrefix(tail, fmt.Sprint(skipCol)+".") {
				out = append(out, tail+"=<not read>")
				continue
			}
			out = append(out, tail+"="+show(vb.Value))
		}
		if len(out) == 0 {
			return "(empty)"
		}
		return strings.Join(out, " ")
	}
	running := func() string {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			return "fetch failed: " + err.Error()
		}
		var got []string
		for _, l := range strings.Split(t, "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "clock") || strings.HasPrefix(l, "sntp") || strings.HasPrefix(l, "no sntp") || strings.HasPrefix(l, "no clock") {
				if strings.Contains(l, "authentication-key") {
					f := strings.Fields(l)
					if len(f) > 4 {
						f = f[:4]
					}
					l = strings.Join(f, " ") + " ****"
				}
				got = append(got, l)
			}
		}
		return labkit.JSON(got)
	}
	i := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: v} }
	g := func(oid string, v int64) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 66, Value: v} }
	o := func(oid string, s string) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 4, Value: []byte(s)} }
	step := func(name string, vbs ...snmpx.SetVB) error {
		err := k.Set(vbs...)
		labkit.Wait(2 * time.Second)
		k.Sayf("  %s: set %s", name, orOK(errText(err)))
		k.Say("    " + state())
		k.Say("    running: " + running())
		return err
	}
	keyCol := func(c int) string { return fmt.Sprintf("%s.%d.%d", tpKeys, c, tpKeyID) }
	srvCol := func(c int) string { return fmt.Sprintf("%s.%d.%s", tpServer, c, tpTestServer) }

	k.Say("before: " + state())
	k.Say("running before: " + running())
	k.Say("time zone table: " + walk(tpTime+".15.1", 0))
	k.Say("managed date table: " + walk(tpTime+".20.1", 0))
	k.Say("ntp config: " + walk(tpNtp, 0))
	k.Say("servers (17): " + walk(tpServer, 0))
	k.Say("keys (13): " + walk(tpKeys, 2))
	before := map[string]any{}
	for _, s := range scalars {
		if vb, err := k.Get(s.oid); err == nil && len(vb) == 1 {
			before[s.oid] = vb[0].Value
		}
	}

	k.Section("clock source", func() error {
		step("method none(1)", i(tpTime+".5.0", 1))
		step("method sntp(2)", i(tpTime+".5.0", 2))
		return nil
	})
	k.Section("clock from the browser's PC", func() error {
		step("pcClock true(1)", i(tpTime+".18.0", 1))
		step("pcClock false(2)", i(tpTime+".18.0", 2))
		return nil
	})
	k.Section("time zone from DHCP", func() error {
		step("dhcpZone true(1)", i(tpTime+".17.0", 1))
		k.Say("    time zone table: " + walk(tpTime+".15.1", 0))
		step("dhcpZone false(2)", i(tpTime+".17.0", 2))
		return nil
	})
	k.Section("unicast polling", func() error {
		step("poll false(2)", i(tpSntp+".5.0", 2))
		step("poll true(1)", i(tpSntp+".5.0", 1))
		return nil
	})
	k.Section("poll interval", func() error {
		step("interval 60", i(tpNtp+".4.0", 60))
		step("interval 86400", i(tpNtp+".4.0", 86400))
		step("interval 59 (below the CLI's range)", i(tpNtp+".4.0", 59))
		step("interval 1024", i(tpNtp+".4.0", 1024))
		return nil
	})
	for _, mode := range []struct{ n, oid string }{{"broadcast", tpSntp + ".3.0"}, {"anycast", tpSntp + ".4.0"}} {
		k.Section(mode.n+" client", func() error {
			step(mode.n+" enabled(1)", i(mode.oid, 1))
			step(mode.n+" ipv4OnlyEnabled(3)", i(mode.oid, 3))
			step(mode.n+" ipv6OnlyEnabled(4)", i(mode.oid, 4))
			step(mode.n+" disabled(2)", i(mode.oid, 2))
			return nil
		})
	}
	k.Section("authentication on", func() error {
		step("auth enabled(1)", i(tpSntp+".8.0", 1))
		step("auth disabled(2)", i(tpSntp+".8.0", 2))
		return nil
	})
	k.Section("authentication key made by a configuration line", func() error {
		err := k.MergeRunning(fmt.Sprintf("sntp authentication-key %d md5 LabOnlyKey1\nsntp trusted-key %d", tpKeyID, tpKeyID))
		labkit.Wait(2 * time.Second)
		k.Sayf("  merge: %s", orOK(errText(err)))
		k.Say("    keys: " + walk(tpKeys, 2))
		k.Say("    running: " + running())
		step("key untrusted: state disabled(2)", i(keyCol(3), 2))
		k.Say("    keys: " + walk(tpKeys, 2))
		step("key trusted: state enabled(1)", i(keyCol(3), 1))
		k.Say("    keys: " + walk(tpKeys, 2))
		step("key sha1(2)", i(keyCol(5), 2))
		k.Say("    keys: " + walk(tpKeys, 2))
		step("key destroy", i(keyCol(4), 6))
		k.Say("    keys: " + walk(tpKeys, 2))
		return nil
	})
	k.Section("authentication key made over SNMP", func() error {
		forms := []struct {
			n   string
			vbs []snmpx.SetVB
		}{
			{"value, state, md5 and createAndGo", []snmpx.SetVB{o(keyCol(2), "LabOnlyKey2"), i(keyCol(3), 1), i(keyCol(5), 1), i(keyCol(4), 4)}},
			{"value and createAndGo", []snmpx.SetVB{o(keyCol(2), "LabOnlyKey2"), i(keyCol(4), 4)}},
			{"value, md5 and createAndGo", []snmpx.SetVB{o(keyCol(2), "LabOnlyKey2"), i(keyCol(5), 1), i(keyCol(4), 4)}},
		}
		for _, f := range forms {
			err := step("form: "+f.n, f.vbs...)
			k.Say("    keys: " + walk(tpKeys, 2))
			if err == nil {
				break
			}
		}
		return nil
	})
	k.Section("a test server with the key", func() error {
		step("add 192.0.2.11 polled, key 4242, createAndGo", i(srvCol(3), 1), g(srvCol(9), tpKeyID), i(srvCol(10), 4))
		k.Say("    servers: " + walk(tpServer, 0))
		step("its key to 0", g(srvCol(9), 0))
		k.Say("    servers: " + walk(tpServer, 0))
		step("its key to 4242", g(srvCol(9), tpKeyID))
		k.Say("    servers: " + walk(tpServer, 0))
		step("not polled", i(srvCol(3), 2))
		k.Say("    servers: " + walk(tpServer, 0))
		step("remove it", i(srvCol(10), 6))
		step("remove the key", i(keyCol(4), 6))
		k.Say("    keys: " + walk(tpKeys, 2))
		return nil
	})

	// Put back every scalar as it was, then compare.
	var back []snmpx.SetVB
	for _, s := range scalars {
		if v, ok := before[s.oid]; ok && !isBytes(v) && s.n != "haveBeenSet" && s.n != "clockStatus" && s.n != "sinceSync" && s.n != "timeValid" {
			back = append(back, i(s.oid, int64(labkit.Num(v))))
		}
	}
	for _, vb := range back {
		_ = k.Set(vb)
	}
	k.Say("after: " + state())
	k.Say("running after: " + running())
	k.Say("servers after: " + walk(tpServer, 0))
	k.Say("keys after: " + walk(tpKeys, 2))
	var diff []string
	for _, vb := range back {
		got, err := k.Get(vb.OID)
		if err != nil || len(got) != 1 || int64(labkit.Num(got[0].Value)) != vb.Value.(int64) {
			diff = append(diff, vb.OID)
		}
	}
	if v, _ := k.Num(keyCol(4)); v != 0 {
		diff = append(diff, "key 4242 still there")
	}
	if v, _ := k.Num(srvCol(10)); v != 0 {
		diff = append(diff, "192.0.2.11 still there")
	}
	k.Check("every setting reads as it did before", len(diff) == 0, strings.Join(diff, " | "))
	if len(diff) == 0 {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", false, "")
}

func isBytes(v any) bool { _, ok := v.([]byte); return ok }
