package labtests

import (
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// static-route-row: does a static route made the way the IPv4 Static Routes
// page makes it read back with its destination, mask and next hop? In the
// recording a new row showed as "/" with no next hop (flow audit, 15 Dec
// 2026); this checks the switch itself.
//
// It adds 198.51.100.0/24 (a documentation range, so nothing on the lab
// network uses it) via the next hop of the switch's own default route, reads
// the row's address columns, then destroys the row and checks it is gone.
// Nothing is saved.
func init() {
	register(Test{Name: "static-route-row", Run: runStaticRouteRow, Minutes: 2})
}

const srTable = vendor + ".26.17.1.1"

func runStaticRouteRow(k *labkit.Kit, a Args) int {
	_, code, ok := start(k, labkit.Spec{Objects: []string{vendor + ".1.13.0"}})
	if !ok {
		return code
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	rows, err := k.Walk(srTable + ".9")
	if err != nil {
		k.Check("read the static routes", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	nextHop := ""
	for _, r := range rows {
		idx := strings.TrimPrefix(r.OID, srTable+".9.")
		k.Say("  existing row: " + idx)
		if p := strings.Split(idx, "."); len(p) == 13 && strings.Join(p[:8], ".") == "0.0.0.0.0.0.0.0" {
			nextHop = strings.Join(p[9:], ".")
		}
	}
	if !k.Check("the default route's next hop found", nextHop != "") {
		return k.Finish("NOT STARTED", false, "-")
	}
	idx := "198.51.100.0.255.255.255.0.0." + nextHop
	made := false
	k.Section("1. Add 198.51.100.0/24 via "+nextHop+" as the page does", func() error {
		err := k.Set(snmpx.SetVB{OID: srTable + ".6." + idx, Type: 2, Value: 3},
			snmpx.SetVB{OID: srTable + ".5." + idx, Type: 2, Value: 1},
			snmpx.SetVB{OID: srTable + ".9." + idx, Type: 2, Value: 4})
		made = err == nil
		if !k.Check("the switch took it", made, errText(err)) {
			return nil
		}
		vbs, gerr := k.Get(srTable+".1."+idx, srTable+".2."+idx, srTable+".4."+idx, srTable+".8."+idx)
		if !k.Check("its columns read", gerr == nil && len(vbs) == 4, errText(gerr)) {
			return nil
		}
		for i, name := range []string{"Dest", "Mask", "NextHop", "ForwardingStatus"} {
			k.Say("  rlIpStaticRoute" + name + " = " + labkit.Str(vbs[i].Value) + " " + vbs[i].Missing)
		}
		k.Check("Dest reads 198.51.100.0", labkit.Str(vbs[0].Value) == "198.51.100.0", labkit.Str(vbs[0].Value))
		k.Check("Mask reads 255.255.255.0", labkit.Str(vbs[1].Value) == "255.255.255.0", labkit.Str(vbs[1].Value))
		k.Check("NextHop reads "+nextHop, labkit.Str(vbs[2].Value) == nextHop, labkit.Str(vbs[2].Value))
		walked, _ := k.Walk(srTable + ".1")
		seen := false
		for _, w := range walked {
			seen = seen || strings.HasSuffix(w.OID, "."+idx)
		}
		k.Check("a walk of the Dest column lists it (the page walks)", seen)
		return nil
	})
	if made {
		err := k.Set(snmpx.SetVB{OID: srTable + ".9." + idx, Type: 2, Value: 6})
		k.Check("the route destroyed", err == nil, errText(err))
	}
	left, _ := k.Get(srTable + ".9." + idx)
	gone := len(left) == 1 && left[0].Missing != ""
	k.Check("the route is gone", gone)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	if gone {
		return k.Finish("RESTORED OK", true, "")
	}
	return k.Finish("NOT RESTORED", true, "198.51.100.0/24 via "+nextHop+" is still there")
}
