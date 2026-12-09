package labtests

import (
	"fmt"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// sfp-probe: looks for the SFP modules' Cisco product ID (the PID `show
// inventory` prints, such as SFP-10G-SR) anywhere the switch answers over
// SNMP. It prints the parts list (rlComponentMapperTable) in full, the
// ifName of each module's port, and every object under mib-2 and the
// enterprises tree whose value holds the PID, the module's description
// ("SFP-10GBase") or a module's serial number. Read only.
func init() {
	register(Test{Name: "sfp-probe", Run: runSfpProbe, Minutes: 40,
		NotInAll: "a read-out for finding the SFP product ID, not a test of the app"})
}

func runSfpProbe(k *labkit.Kit, a Args) int {
	parts := vendor + ".243.1.1"
	rows, err := k.Walk(parts)
	k.Check("walk rlComponentMapperTable", err == nil, errText(err))
	var serials []string
	ports := map[string]bool{}
	for _, r := range rows {
		rest := strings.TrimPrefix(r.OID, parts+".")
		k.Sayf("  parts %s = %s", rest, valueWords(r.Value))
		f := strings.Split(rest, ".")
		if len(f) == 4 && f[2] == "5" {
			ports[f[3]] = true
			if f[0] == "10" {
				if b, ok := r.Value.([]byte); ok && strings.TrimSpace(string(b)) != "" {
					serials = append(serials, strings.TrimSpace(string(b)))
				}
			}
		}
	}
	for p := range ports {
		v, err := k.Get("1.3.6.1.2.1.31.1.1.1.1."+p, "1.3.6.1.2.1.2.2.1.2."+p)
		if err == nil {
			for _, x := range v {
				k.Sayf("  port %s: %s = %s%s", p, x.OID, valueWords(x.Value), x.Missing)
			}
		}
	}
	needles := append([]string{"SFP-10G", "SFP-1", "GLC-", "10GBASE", "PID"}, serials...)
	k.Sayf("  looking for: %s", strings.Join(needles, ", "))
	for _, base := range []string{"1.3.6.1.2.1", "1.3.6.1.4.1"} {
		s, err := k.Session()
		if !k.Check("open a session", err == nil, errText(err)) {
			break
		}
		all, _, err := snmpx.WalkRaw(s, base, snmpx.WalkOpts{MaxRows: 2000000})
		s.Close()
		k.Check(fmt.Sprintf("walk %s (%d objects)", base, len(all)), err == nil, errText(err))
		hits := 0
		for _, v := range all {
			b, ok := v.Value.([]byte)
			if !ok {
				continue
			}
			up := strings.ToUpper(string(b))
			for _, n := range needles {
				if strings.Contains(up, strings.ToUpper(n)) {
					k.Sayf("  hit %s = %s", v.OID, valueWords(v.Value))
					hits++
					break
				}
			}
		}
		k.Sayf("  %s: %d hits", base, hits)
	}
	return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
}

func valueWords(v any) string {
	if b, ok := v.([]byte); ok {
		w := fmt.Sprintf("hex %x", b)
		if printable(b) {
			w += " (" + string(b) + ")"
		}
		return w
	}
	return fmt.Sprint(v)
}
