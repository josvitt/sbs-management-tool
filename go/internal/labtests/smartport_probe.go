package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// smartport-probe: what the Smartport tables (CISCOSB-autosmartports-MIB
// rlAutoSmartportsMib, vendor .150) hold and which writes the switch takes,
// for the Smartport pages (Properties, Smartport Type Settings, Interface
// Settings; MODULE-STANDARD rules 5 and 6). It reads everything, then tries
// each write the pages need on gi1/0/4 and on the Host and Printer types,
// reads back after each, and puts everything back by the same objects.
// Nothing is saved.
func init() {
	register(Test{Name: "smartport-probe", Run: runSmartportProbe, Minutes: 10,
		NotInAll: "a read-out for decoding the Smartport tables, not a test of the app"})
}

const (
	spBase     = vendor + ".150.1"
	spAdmin    = spBase + ".1.0"
	spOper     = spBase + ".2.0"
	spVvStatus = spBase + ".3.0"
	spVvID     = spBase + ".4.0"
	spLearn    = spBase + ".5.0"
	spTypes    = spBase + ".6.1"
	spMacroPar = spBase + ".7.1"
	spPorts    = spBase + ".8.1"
	spPortPar  = spBase + ".9.1"
	spRefresh  = spBase + ".10.1"
	spBusy     = spBase + ".11.0"
	spVoiceAdm = vendor + ".48.54.6.0"
	spPort     = 4
)

func runSmartportProbe(k *labkit.Kit, a Args) int {
	portCols := func(ifx int) []string {
		var o []string
		for c := 2; c <= 9; c++ {
			o = append(o, fmt.Sprintf("%s.%d.%d", spPorts, c, ifx))
		}
		return o
	}
	objs := append([]string{spAdmin, spLearn, spVoiceAdm}, portCols(spPort)...)
	spec := labkit.Spec{Objects: objs, Tables: []string{spTypes, spMacroPar}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	if t, ok := k.Text("1.3.6.1.2.1.1.1.0"); ok {
		k.Say("sysDescr: " + t)
	}
	scalars := func() {
		for _, o := range []struct{ n, oid string }{{"admin", spAdmin}, {"oper", spOper}, {"lastVoiceVlanStatus", spVvStatus}, {"lastVoiceVlanId", spVvID},
			{"learning", spLearn}, {"busy", spBusy}, {"voiceVlanAdminState", spVoiceAdm}} {
			v := "?"
			if vbs, err := k.Get(o.oid); err == nil && len(vbs) == 1 {
				v = fmt.Sprint(vbs[0].Value)
				if b, ok := vbs[0].Value.([]byte); ok {
					v = fmt.Sprintf("%x", b)
				}
				if vbs[0].Missing != "" {
					v = vbs[0].Missing
				}
			}
			k.Sayf("  %s = %s", o.n, v)
		}
	}
	port := func(ifx int) string { return rawWalkCols(k, spPorts, ifx, 2, 3, 4, 5, 6, 7, 8, 9) }
	types := func() {
		for c := 2; c <= 6; c++ {
			k.Sayf("  types col %d: %s", c, rawWalk(k, fmt.Sprintf("%s.%d", spTypes, c)))
		}
	}
	params := func() {
		k.Say("  macro params order: " + rawWalk(k, spMacroPar+".3"))
		k.Say("  macro params value: " + rawWalk(k, spMacroPar+".4"))
	}
	iface := func(when string) {
		t, err := k.FetchConfig("running", 60*time.Second)
		if err != nil {
			k.Say("  running (" + when + "): fetch failed: " + err.Error())
			return
		}
		k.Say("  running macro lines (" + when + "): " + labkit.JSON(linesStarting(t, "macro")))
		k.Say("  running gi1/0/4 (" + when + "): " + labkit.JSON(interfaceBlock(t, "gi1/0/4", "GigabitEthernet1/0/4")))
	}
	try := func(label string, vbs ...snmpx.SetVB) {
		err := k.Set(vbs...)
		k.Sayf("  %s: %s", label, orOK(errText(err)))
		labkit.Wait(2 * time.Second)
	}
	i := func(oid string, v int) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: int64(v)} }
	oct := func(oid string, b []byte) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 4, Value: b} }

	k.Section("0. as found", func() error {
		scalars()
		types()
		params()
		k.Say("  port params table: " + rawWalk(k, spPortPar))
		k.Say("  trunk refresh table: " + rawWalk(k, spRefresh))
		k.Say("  ports col 3 (type): " + firstN(rawWalk(k, spPorts+".3"), 80))
		k.Say("  ports col 2 (status): " + firstN(rawWalk(k, spPorts+".2"), 80))
		k.Say("  ports col 4 (persistency): " + firstN(rawWalk(k, spPorts+".4"), 80))
		k.Say("  ports col 6 (acquiring): " + firstN(rawWalk(k, spPorts+".6"), 80))
		for _, ifx := range []int{1, 2, 3, 4, 28, 1000} {
			k.Sayf("  port %d: %s", ifx, port(ifx))
		}
		iface("as found")
		return nil
	})
	k.Section("1. Properties", func() error {
		try("admin enabled(1)", i(spAdmin, 1))
		scalars()
		try("admin controlled(3)", i(spAdmin, 3))
		scalars()
		try("admin disabled(2)", i(spAdmin, 2))
		try("learning cdp only (80)", oct(spLearn, []byte{0x80}))
		try("learning lldp only (40)", oct(spLearn, []byte{0x40}))
		scalars()
		try("learning both (c0)", oct(spLearn, []byte{0xc0}))
		return nil
	})
	k.Section("2. Device detection (type status)", func() error {
		try("host(7) status disabled(2)", i(spTypes+".2.7", 2))
		k.Say("  types col 2: " + rawWalk(k, spTypes+".2"))
		try("host(7) status enabled(1)", i(spTypes+".2.7", 1))
		try("printer(3) status disabled(2)", i(spTypes+".2.3", 2))
		k.Say("  types col 2: " + rawWalk(k, spTypes+".2"))
		return nil
	})
	k.Section("3. Type macro parameters", func() error {
		nv := spMacroPar + ".4.3.1." + nameIdx("$native_vlan")
		no := spMacroPar + ".3.3.1." + nameIdx("$native_vlan")
		try("printer $native_vlan 11, value alone", oct(nv, []byte("11")))
		params()
		try("printer $native_vlan 12, order single(1) + value", i(no, 1), oct(nv, []byte("12")))
		params()
		hv := spMacroPar + ".4.6.1." + nameIdx("$max_hosts")
		try("server $max_hosts 20, value alone", oct(hv, []byte("20")))
		params()
		try("printer revert to default params", i(spTypes+".5.3", 1))
		try("server revert to default params", i(spTypes+".5.6", 1))
		params()
		types()
		return nil
	})
	k.Section("4. gi1/0/4", func() error {
		k.Say("  before: " + port(spPort))
		try("persistency not-persistent(2)", i(fmt.Sprintf("%s.4.%d", spPorts, spPort), 2))
		k.Say("  now: " + port(spPort))
		try("persistency persistent(1)", i(fmt.Sprintf("%s.4.%d", spPorts, spPort), 1))
		k.Say("  now: " + port(spPort))
		try("port status disabled(2)", i(fmt.Sprintf("%s.2.%d", spPorts, spPort), 2))
		k.Say("  now: " + port(spPort))
		try("port status enabled(1)", i(fmt.Sprintf("%s.2.%d", spPorts, spPort), 1))
		k.Say("  now: " + port(spPort))
		try("type printer(3)", i(fmt.Sprintf("%s.3.%d", spPorts, spPort), 3))
		k.Say("  now: " + port(spPort))
		k.Say("  port params table: " + rawWalk(k, spPortPar))
		iface("printer")
		try("type default(2)", i(fmt.Sprintf("%s.3.%d", spPorts, spPort), 2))
		k.Say("  now: " + port(spPort))
		try("type unknown(1)", i(fmt.Sprintf("%s.3.%d", spPorts, spPort), 1))
		k.Say("  now: " + port(spPort))
		try("type default(2) after unknown", i(fmt.Sprintf("%s.3.%d", spPorts, spPort), 2))
		k.Say("  now: " + port(spPort))
		// A type with parameters: the port params table rows first (order
		// single), then the type.
		pv := fmt.Sprintf("%s.4.%d.%s", spPortPar, spPort, nameIdx("$native_vlan"))
		po := fmt.Sprintf("%s.3.%d.%s", spPortPar, spPort, nameIdx("$native_vlan"))
		try("port param $native_vlan 1 (order single + value) and type printer", i(po, 1), oct(pv, []byte("1")), i(fmt.Sprintf("%s.3.%d", spPorts, spPort), 3))
		k.Say("  now: " + port(spPort))
		k.Say("  port params table: " + rawWalk(k, spPortPar))
		try("set learnt type (true)", i(fmt.Sprintf("%s.9.%d", spPorts, spPort), 1))
		k.Say("  now: " + port(spPort))
		iface("after set learnt")
		return nil
	})
	k.Section("5. Reapply (trunk refresh)", func() error {
		try("refresh switch(11) all ports", i(spRefresh+".3.11.0", 4))
		k.Say("  table: " + rawWalk(k, spRefresh))
		try("refresh default(1) all ports", i(spRefresh+".3.1.0", 4))
		k.Say("  table: " + rawWalk(k, spRefresh))
		return nil
	})
	k.Section("6. put back", func() error {
		if v, ok := before[fmt.Sprintf("%s.3.%d", spPorts, spPort)]; ok {
			n := labkit.Num(v.Value)
			if cur, _ := k.Num(fmt.Sprintf("%s.3.%d", spPorts, spPort)); float64(cur) != n {
				try("type unknown(1)", i(fmt.Sprintf("%s.3.%d", spPorts, spPort), 1))
				try(fmt.Sprintf("type back to %v", n), i(fmt.Sprintf("%s.3.%d", spPorts, spPort), int(n)))
			}
		}
		try("printer revert to default params", i(spTypes+".5.3", 1))
		try("server revert to default params", i(spTypes+".5.6", 1))
		k.Say("  now: " + port(spPort))
		iface("put back")
		return nil
	})
	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// nameIdx is a macro parameter name as the index carries it: its
// bytes, dot-separated, with no length before them (as .253 sends it).
func nameIdx(s string) string {
	parts := make([]string, len(s))
	for i := 0; i < len(s); i++ {
		parts[i] = fmt.Sprint(s[i])
	}
	return strings.Join(parts, ".")
}

// interfaceBlock is one interface's lines in a configuration: from its
// "interface <name>" line to the next "exit" or "interface".
func interfaceBlock(config string, names ...string) []string {
	var out []string
	in := false
	for _, l := range strings.Split(config, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "interface ") {
			in = false
			for _, n := range names {
				if strings.EqualFold(strings.TrimPrefix(t, "interface "), n) {
					in = true
				}
			}
			if in {
				out = append(out, t)
			}
			continue
		}
		if in {
			if t == "exit" || t == "!" {
				in = false
				continue
			}
			out = append(out, t)
		}
	}
	return out
}
