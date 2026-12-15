package labtests

import (
	"fmt"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// pvst-ports-probe: Spanning Tree > PVST > PVST Interface Settings and PVST
// Inconsistent Ports, for decoding. Read-only. rlBrgPvstOperPortTable
// answers GETs by exact index but no walk (the survey found it empty), so
// every column of the first ports in each PVST VLAN is read by GET.
func init() {
	register(Test{Name: "pvst-ports-probe", Usage: "[results folder]", Run: runPvstPortsProbe, Minutes: 3,
		NotInAll: "a read-out for decoding the PVST interface tables, not a test of the app"})
}

func runPvstPortsProbe(k *labkit.Kit, a Args) int {
	const v = "1.3.6.1.4.1.9.6.1.101.57.9"
	mode, _ := k.Num("1.3.6.1.2.1.17.2.16.0")
	k.Sayf("  dot1dStpVersion %d", mode)
	vlans, err := k.Walk("1.3.6.1.2.1.17.7.1.4.3.1.5")
	if err != nil {
		k.Check("the VLANs read", false, err.Error())
		return k.Finish("RESTORED OK", true, "-")
	}
	k.Sayf("  VLANs: %d", len(vlans))
	for n, vl := range vlans {
		if n >= 3 {
			break
		}
		id := vl.OID[strings.LastIndex(vl.OID, ".")+1:]
		show := []string{v + ".2.1.1." + id, v + ".2.1.2." + id, v + ".2.1.14." + id}
		if vb, err := k.Get(show...); err == nil {
			for _, x := range vb {
				k.Sayf("  VLAN %s %s = %v %s", id, x.OID, x.Value, x.Missing)
			}
		}
		for _, port := range []string{"1", "2", "4", "24", "1000"} {
			var oids []string
			for c := 1; c <= 16; c++ {
				oids = append(oids, v+".4.1."+itoa(c)+"."+id+"."+port)
			}
			vb, err := k.Get(oids...)
			if err != nil {
				k.Sayf("  VLAN %s port %s: %v", id, port, err)
				continue
			}
			var s []string
			for c, x := range vb {
				val := fmt.Sprint(x.Value)
				if b, ok := x.Value.([]byte); ok {
					val = fmt.Sprintf("%x", b)
				}
				if x.Missing != "" {
					val = x.Missing
				}
				s = append(s, fmt.Sprintf("%d=%s(t%d)", c+1, val, x.Type))
			}
			k.Sayf("  VLAN %s port %s: %s", id, port, strings.Join(s, " "))
		}
	}
	inc, err := k.Walk(v + ".5")
	k.Sayf("  inconsistency table: %d rows, %v", len(inc), err)
	for j, x := range inc {
		if j < 20 {
			k.Sayf("  %s = %v (type %d)", x.OID, x.Value, x.Type)
		}
	}
	adm, _ := k.Walk(v + ".3")
	k.Sayf("  rlBrgPvstPortTable: %d values", len(adm))
	k.Check("read-only read-out done", true)
	return k.Finish("RESTORED OK", true, "Read-only: nothing was changed.")
}
