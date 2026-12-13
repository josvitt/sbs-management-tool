package labtests

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// fhs-probe: IPv6 First Hop Security (CISCOSB-IPV6FHS-MIB, rlIpv6Fhs,
// vendor .215) as the switch answers it. Prints the switch-wide settings of
// each of the six features, the VLANs each is turned on for, every policy
// row with its columns, the policy attachments made by hand (port and
// VLAN), the neighbor binding and prefix tables, the error counters and how
// the per-port counters are indexed. Addresses and MACs are masked.
//
// --on turns each feature on for one VLAN (--vlan=N, default 1) through the
// switch's own VLAN-list bitmap, waits for the switch to fill its tables,
// prints what appeared (active policies, bindings, counters that moved, the
// running configuration's first-hop lines), then puts every list back and
// checks it. Nothing is saved.
func init() {
	register(Test{Name: "fhs-probe", Usage: "[--on] [--vlan=N] [--wait=S]", Run: runFhsProbe, Minutes: 15,
		NotInAll: "a read-out for decoding IPv6 first hop security, not a test of the app"})
}

const fhsBase = vendor + ".215"

// fhsFeatures are the six feature groups: their sub-identifier and name.
var fhsFeatures = []struct {
	n    string
	name string
}{{"1", "first hop security"}, {"2", "ND inspection"}, {"3", "RA guard"}, {"4", "neighbor binding"}, {"5", "DHCPv6 guard"}, {"6", "source guard"}}

// fhsVlansOf is the VLANs set in four 1024-VLAN bitmaps.
func fhsVlansOf(parts [][]byte) []int {
	var out []int
	for p, b := range parts {
		for i, x := range b {
			for k := 0; k < 8; k++ {
				if x&(0x80>>k) != 0 {
					out = append(out, p*1024+i*8+k+1)
				}
			}
		}
	}
	return out
}

// fhsIndexText shows an index: an IMPLIED or length-prefixed name in
// quotes, the rest as numbers.
func fhsIndexText(idx string) string {
	parts := strings.Split(idx, ".")
	var b []byte
	for _, p := range parts {
		var n int
		fmt.Sscan(p, &n)
		if n < 32 || n > 126 {
			return idx
		}
		b = append(b, byte(n))
	}
	return "\"" + string(b) + "\""
}

func fhsMaskedValue(v any) string {
	if b, ok := v.([]byte); ok {
		switch len(b) {
		case 6, 16:
			return fmt.Sprintf("<%d bytes, masked>", len(b))
		}
		if printable(b) {
			return fmt.Sprintf("%q", string(b))
		}
		if len(b) > 0 && allZero(b) {
			return fmt.Sprintf("<%d zero bytes>", len(b))
		}
		return fmt.Sprintf("%x", b)
	}
	return fmt.Sprint(v)
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

func runFhsProbe(k *labkit.Kit, a Args) int {
	const saved = "1.3.6.1.4.1.9.6.1.101.1.13.0"
	if st, ok := k.Num(saved); ok {
		k.Sayf("unsaved state before: %d (1 = saved, 2 = unsaved changes)", st)
	}
	// Switch-wide settings.
	scalars := []struct{ oid, name string }{
		{"1.9", "rlFirstHopSecLogDrop"}, {"1.10", "rlFirstHopSecClearCounters"}, {"1.12", "rlFirstHopSecClearErrorCounters"},
		{"2.8", "rlNdInspectionValidateSrcMac"}, {"2.9", "rlNdInspectionDropUnsecured"}, {"2.10", "rlNdInspectionSecLevelMin"},
		{"3.8", "rlRaGuardHopLimitMin"}, {"3.9", "rlRaGuardHopLimitMax"}, {"3.10", "rlRaGuardManagedConfigFlag"},
		{"3.11", "rlRaGuardOtherConfigFlag"}, {"3.12", "rlRaGuardRouterPrefMin"}, {"3.13", "rlRaGuardRouterPrefMax"},
		{"4.10", "rlNbrBindingIntegrityBindingLifetime"}, {"4.11", "rlNbrBindingIntegrityLogBinding"},
		{"4.12", "rlNbrBindingIntegrityMaxEntriesVlanLimit"}, {"4.13", "rlNbrBindingIntegrityMaxEntriesInterfaceLimit"},
		{"4.14", "rlNbrBindingIntegrityMaxEntriesMacLimit"}, {"4.15", "rlNbrBindingIntegrityEntriesNum"},
		{"4.16", "rlNbrBindingIntegrityPrefixValidation"}, {"4.17", "rlNbrBindingIntegrityAddressConfig"},
		{"4.21", "rlNbrBindingIntegrityPrefixEntriesNum"}, {"5.8", "rlDhcpGuardPrefMin"}, {"5.9", "rlDhcpGuardPrefMax"},
	}
	k.Say("Switch-wide settings:")
	for _, s := range scalars {
		vb, err := k.Get(fhsBase + "." + s.oid + ".0")
		if k.Check("read "+s.name, err == nil && len(vb) == 1, errText(err)) {
			k.Sayf("  %s = %s %s", s.name, fhsMaskedValue(vb[0].Value), vb[0].Missing)
		}
	}
	enabled := func() map[string][]int {
		out := map[string][]int{}
		for _, f := range fhsFeatures {
			var parts [][]byte
			for c := 2; c <= 5; c++ {
				vb, err := k.Get(fhsBase + "." + f.n + ".6.1." + itoa(c) + ".1")
				if err != nil || len(vb) != 1 {
					parts = append(parts, nil)
					continue
				}
				b, _ := vb[0].Value.([]byte)
				if c == 2 {
					k.Sayf("  %s list column %d is %d bytes", f.name, c, len(b))
				}
				parts = append(parts, b)
			}
			out[f.n] = fhsVlansOf(parts)
		}
		return out
	}
	k.Say("Turned on for VLANs:")
	before := enabled()
	for _, f := range fhsFeatures {
		k.Sayf("  %s: %v", f.name, before[f.n])
	}

	walk := func(label, oid string, limit int) int {
		vbs, err := k.Walk(oid)
		if !k.Check("walk "+label, err == nil, errText(err)) {
			return 0
		}
		for i, v := range vbs {
			if i >= limit {
				k.Sayf("  ... %d more", len(vbs)-limit)
				break
			}
			rest := strings.TrimPrefix(v.OID, oid+".")
			col, idx, _ := strings.Cut(rest, ".")
			k.Sayf("  %s col %s index %s = %s", label, col, fhsIndexText(idx), fhsMaskedValue(v.Value))
		}
		return len(vbs)
	}
	k.Say("Policies, hand-made attachments and VLAN policy lists:")
	for _, f := range fhsFeatures {
		walk(f.name+" policies", fhsBase+"."+f.n+".1.1", 60)
		walk(f.name+" port attachments", fhsBase+"."+f.n+".2.1", 40)
		walk(f.name+" VLAN attachments", fhsBase+"."+f.n+".4.1", 40)
		walk(f.name+" policy VLAN lists", fhsBase+"."+f.n+".5.1", 20)
		// The read-only attachment view: one column, a few rows, to see the index.
		walk(f.name+" attachment view (col 3)", fhsBase+"."+f.n+".3.1.3", 4)
	}
	k.Say("Neighbor binding and prefix tables:")
	walk("bindings", fhsBase+".4.7.1", 120)
	walk("prefixes", fhsBase+".4.18.1", 60)
	walk("binding clear row", fhsBase+".4.8.1", 20)
	walk("error counters", fhsBase+".1.11.1", 10)
	n := walk("per-port counters (RA received)", fhsBase+".1.8.1.2", 3)
	k.Sayf("  the per-port counter table has %d rows", n)

	if !a.Flag("on") {
		if st, ok := k.Num(saved); ok {
			k.Sayf("unsaved state after: %d", st)
		}
		return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
	}

	vlan := 1
	if v, ok := a.Flags["vlan"]; ok {
		fmt.Sscan(v, &vlan)
	}
	wait := 45
	if v, ok := a.Flags["wait"]; ok {
		fmt.Sscan(v, &wait)
	}
	part, off := (vlan-1)/1024, (vlan-1)%1024
	byt, mask := off/8, byte(0x80>>(off%8))
	lists := map[string]labkit.Snapshot{}
	var order []string
	for _, f := range fhsFeatures {
		oid := fhsBase + "." + f.n + ".6.1." + itoa(2+part) + ".1"
		snap, err := k.Snapshot(labkit.Spec{Objects: []string{oid}})
		if !k.Check("record the "+f.name+" VLAN list", err == nil && snap[oid].Value != nil, errText(err)) {
			continue
		}
		lists[oid] = snap
		order = append(order, oid)
		cur, _ := snap[oid].Value.([]byte)
		next := make([]byte, 128)
		copy(next, cur)
		next[byt] |= mask
		err = k.Set(snmpx.SetVB{OID: oid, Type: 4, Value: next})
		k.Check("turn "+f.name+" on for VLAN "+itoa(vlan)+" (its list, "+itoa(len(cur))+" bytes before, 128 written)", err == nil, errText(err))
	}
	after := enabled()
	for _, f := range fhsFeatures {
		k.Sayf("  %s now on for VLANs %v", f.name, after[f.n])
	}
	k.Sayf("waiting %d s for the switch to learn bindings ...", wait)
	labkit.Wait(time.Duration(wait) * time.Second)
	walk("bindings", fhsBase+".4.7.1", 120)
	walk("prefixes", fhsBase+".4.18.1", 60)
	for _, f := range fhsFeatures {
		walk(f.name+" active policy", fhsBase+"."+f.n+".7.1", 30)
	}
	for _, s := range []string{"4.15", "4.21"} {
		if v, ok := k.Num(fhsBase + "." + s + ".0"); ok {
			k.Sayf("  %s.0 = %d", s, v)
		}
	}
	// Counters that moved, by column and port.
	counts, err := k.Walk(fhsBase + ".1.8.1")
	if k.Check("walk the per-port counters", err == nil, errText(err)) {
		moved := map[string][]string{}
		for _, v := range counts {
			if fmt.Sprint(v.Value) == "0" {
				continue
			}
			rest := strings.TrimPrefix(v.OID, fhsBase+".1.8.1.")
			col, idx, _ := strings.Cut(rest, ".")
			moved[col] = append(moved[col], idx+"="+fmt.Sprint(v.Value))
		}
		var cols []string
		for c := range moved {
			cols = append(cols, c)
		}
		sort.Strings(cols)
		for _, c := range cols {
			k.Sayf("  counter column %s: %s", c, strings.Join(moved[c], " "))
		}
		k.Sayf("  %d counter values read, %d columns moved", len(counts), len(cols))
	}
	if t, err := k.FetchConfig("running", 60*time.Second); err == nil {
		k.Say("running configuration, first hop lines:")
		for _, l := range strings.Split(t, "\n") {
			tl := strings.TrimSpace(l)
			if strings.Contains(tl, "first hop") || strings.Contains(tl, "nd inspection") || strings.Contains(tl, "ra guard") ||
				strings.Contains(tl, "neighbor binding") || strings.Contains(tl, "dhcp guard") || strings.Contains(tl, "source guard") ||
				strings.HasPrefix(tl, "interface vlan") || strings.HasPrefix(tl, "vlan ") {
				k.Say("  " + labkit.MaskLine(tl))
			}
		}
	} else {
		k.Say("running configuration not fetched: " + err.Error())
	}

	// Put back, last first.
	var refused []string
	for i := len(order) - 1; i >= 0; i-- {
		refused = append(refused, k.PutBack(lists[order[i]], order[i])...)
	}
	k.Check("every VLAN list put back", len(refused) == 0, strings.Join(refused, "; "))
	final := enabled()
	same := true
	for _, f := range fhsFeatures {
		if fmt.Sprint(final[f.n]) != fmt.Sprint(before[f.n]) {
			same = false
			k.Sayf("  %s: was %v, now %v", f.name, before[f.n], final[f.n])
		}
	}
	if st, ok := k.Num(saved); ok {
		k.Sayf("unsaved state after: %d", st)
	}
	if same {
		return k.Finish("RESTORED OK", true, "Each VLAN list is as it was.")
	}
	return k.Finish("NOT RESTORED", false, "A VLAN list differs from before the probe.")
}
