package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// iprouting-cleanup: takes out what an iprouting-probe run left on the
// switch (15 Dec 2026: the route map sbs-probe bound to VLAN 3999, the
// extended list sbs-probe-ip and VLAN 3999), without a reboot. The PBR
// binding and the route map rows are destroyed over SNMP first, then the
// rest goes by configuration lines, each line on its own so one refused
// form does not stop the others. It ends RESTORED OK when the running
// configuration holds no sbs-probe, 198.18.99 or VLAN 3999 line. Nothing
// is saved.
func init() {
	register(Test{Name: "iprouting-cleanup", Run: runIpRoutingCleanup, Minutes: 10,
		NotInAll: "puts back what an iprouting-probe run left, not a test of the app"})
}

// irLeft is the running configuration's lines that an iprouting-probe run
// made.
func irLeft(k *labkit.Kit) ([]string, error) {
	t, err := k.FetchConfig("running", 60*time.Second)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(t, "\n") {
		l = strings.TrimSpace(l)
		if strings.Contains(l, "sbs-probe") || strings.Contains(l, "198.18.99") || strings.Contains(l, "198.18.100") ||
			strings.Contains(l, "3999") {
			out = append(out, l)
		}
	}
	return out, nil
}

func runIpRoutingCleanup(k *labkit.Kit, a Args) int {
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	left, err := irLeft(k)
	if err != nil {
		k.Check("running configuration fetched", false, err.Error())
		return k.Finish("NOT RESTORED", true, "")
	}
	k.Say("  left before: " + labkit.JSON(left))
	k.Section("1. PBR and route map rows over SNMP", func() error {
		name := []byte("sbs-probe")
		for _, t := range []struct{ what, status string }{{"PBR binding", irPbr + ".1.1.5"}, {"route map", irRouteMap + ".1.1.8"}} {
			vbs, err := k.Walk(t.status)
			if err != nil {
				k.Sayf("  %s: %v", t.what, err)
				continue
			}
			for _, vb := range vbs {
				ix := strings.TrimPrefix(vb.OID, t.status+".")
				// The PBR row names its route map in column 3; a route map
				// row has the name in its index.
				hit := strings.Contains(ix, nameArcs(name))
				if t.what == "PBR binding" {
					if v, ok := k.Text(irPbr + ".1.1.3." + ix); ok && v == string(name) {
						hit = true
					}
				}
				if !hit {
					continue
				}
				e := k.Set(snmpx.SetVB{OID: vb.OID, Type: 2, Value: int64(6)})
				k.Sayf("  %s row %s destroy: %s", t.what, ix, orOK(errText(e)))
			}
		}
		return nil
	})
	k.Section("2. the rest by configuration lines", func() error {
		for _, lines := range [][]string{
			{"interface vlan " + irCliVlan, "no ip policy route-map", "exit"},
			{"interface vlan " + irCliVlan, "no ip policy route-map sbs-probe", "exit"},
			{"no route-map sbs-probe 10"},
			{"no route-map sbs-probe"},
			{"no ip access-list extended sbs-probe-ip"},
			{"no ip access-list sbs-probe-std"},
			{"no ip access-list sbs-probe-out"},
			{"no router rip"},
			{"interface vlan " + irCliVlan, "no ip address", "exit"},
			{"vlan database", "no vlan " + irCliVlan, "exit"},
		} {
			e := k.MergeRunning(strings.Join(lines, "\n"))
			k.Sayf("  %s: %s", strings.Join(lines, " / "), orOK(errText(e)))
			labkit.Wait(3 * time.Second)
		}
		return nil
	})
	left, err = irLeft(k)
	if err != nil {
		k.Check("nothing left from the probe", false, "fetch failed: "+err.Error())
	} else {
		k.Check("nothing left from the probe", len(left) == 0, labkit.JSON(left))
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	if k.Failed() > 0 {
		return k.Finish("NOT RESTORED", true, "")
	}
	return k.Finish("RESTORED OK", true, "")
}

// nameArcs is a name as the arcs of a length-first index: 9.115.98...
func nameArcs(b []byte) string {
	parts := []string{itoa(len(b))}
	for _, c := range b {
		parts = append(parts, itoa(int(c)))
	}
	return strings.Join(parts, ".")
}
