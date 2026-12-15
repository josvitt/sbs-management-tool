package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// smartport-probe: what the Smartport tables (CISCOSB-autosmartports-MIB
// rlAutoSmartportsMib, vendor .150) hold, for the Smartport pages
// (Properties, Smartport Type Settings, Interface Settings; MODULE-STANDARD
// rules 5 and 6). Read-only. Its first version also tried writes, and its
// first write, Auto Smartport on for the whole switch, put the Switch macro
// on the uplink (Po1) and cut the lab off (15 Dec 2026, docs/SWITCH-NOTES.md
// "Smartport pages"). Never turn Auto Smartport on, and never reapply the
// macros, on the lab switch.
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
	// Read-only: nothing is written back, only compared.
	now, err := k.Snapshot(spec)
	final := labkit.Differences(before, now)
	if err != nil {
		final = append(final, err.Error())
	}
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
