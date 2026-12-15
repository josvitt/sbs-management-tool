package labtests

import (
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// link-pages: the RSPAN VLAN, LLDP Overloading and UDLD Neighbors pages,
// through the app's routes. No port and no uplink is touched; nothing is
// saved and nothing restarts.
//
//  1. LLDP Overloading: the table, and gi1/0/1's TLV groups, whose sizes
//     must add up to the table's bytes in use.
//  2. UDLD Neighbors: the table, compared with a raw walk of
//     rlUdldNeighborTable.
//  3. RSPAN VLAN: a throwaway VLAN 3997 is made (no ports), set as the
//     RSPAN VLAN, read back, then None again; VLAN 1 is refused by the app
//     and so is a VLAN that does not exist (3996): the switch would take it. A change
//     straight from 3997 to a second throwaway VLAN 3998 and back. The
//     test VLANs are removed at the end.
//
// rlRspanRemoteVlan is compared with the snapshot at the end and written
// back if it differs.
func init() {
	register(Test{Name: "link-pages", Run: runLinkPages, Minutes: 3})
}

const (
	lpRspan   = vendor + ".48.73.0"
	lpUdldNbr = vendor + ".218.2"
	lpVlan    = 3997
	lpVlan2   = 3998
	lpNoVlan  = 3996
	lpOvlPort = 1
)

func runLinkPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{lpRspan}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	was, _ := k.Num(lpRspan)
	k.Sayf("rlRspanRemoteVlan before: %d", was)
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}

	k.Section("1. LLDP Overloading", func() error {
		t := k.Post("/api/lldp/overloading", nil)
		ports := t.J().G("ports")
		k.Check("the table lists the front ports", t.HTTPOK && ports.Len() > 0, detail(t))
		over := 0
		for _, p := range ports.L() {
			if p.G("overloading").IsTrue() {
				over++
			}
		}
		k.Sayf("  %d ports, %d overloading", ports.Len(), over)
		row, _ := ports.Find(func(j labkit.J) bool { return j.G("ifIndex").N() == lpOvlPort })
		k.Say("  gi1/0/1: " + row.String())
		d := k.Post("/api/lldp/overloading/port", labkit.M{"ifIndex": lpOvlPort})
		groups := d.J().G("groups")
		sum := 0.0
		for _, g := range groups.L() {
			sum += g.G("sizeBytes").N()
		}
		k.Check("gi1/0/1's TLV groups read", d.HTTPOK && groups.Len() > 0, detail(d))
		k.Say("  groups: " + groups.String())
		k.Check("the groups' sizes add up to the bytes in use", sum == row.G("inUseBytes").N(), labkit.JSON(sum)+" vs "+row.G("inUseBytes").String())
		p := k.Post("/api/lldp/overloading/port", labkit.M{"ifIndex": 1000})
		k.Check("Po1 refused as a front port", !p.HTTPOK, detail(p))
		return nil
	})

	k.Section("2. UDLD Neighbors", func() error {
		n := k.Post("/api/ports/udld/neighbours", nil)
		k.Check("the table read", n.HTTPOK && n.J().G("neighbours").IsArr(), detail(n))
		raw, err := k.Walk(lpUdldNbr)
		k.Check("raw walk of rlUdldNeighborTable", err == nil, errText(err))
		k.Sayf("  app: %d neighbours; raw walk: %d varbinds", n.J().G("neighbours").Len(), len(raw))
		for i, vb := range raw {
			if i >= 12 {
				break
			}
			k.Say("  raw " + vb.OID + " = " + labkit.JSON(vb.Value))
		}
		k.Check("the app lists a neighbour for every row the switch has", (len(raw) == 0) == (n.J().G("neighbours").Len() == 0), "")
		return nil
	})

	k.Section("3. RSPAN VLAN", func() error {
		rspan := func() labkit.J { return k.Post("/api/ports/status", nil).J().G("mirror", "rspanVlan") }
		k.Check("read as it is on the switch", rspan().N() == float64(was), rspan().String())
		made, undo, err := k.EnsureVlan(lpVlan)
		if !k.Check("VLAN 3997 made for the test", err == nil, errText(err)) {
			return nil
		}
		_ = made
		defer undo()
		x := k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": lpVlan})
		k.Check("VLAN 3997 taken as the RSPAN VLAN", x.HTTPOK, detail(x))
		k.Say("  via " + x.J().G("via").S() + ", refused before it: " + x.J().G("refused").String())
		k.Check("read back", rspan().N() == lpVlan, rspan().String())
		if n, ok := k.Num(lpRspan); ok {
			k.Sayf("  rlRspanRemoteVlan now: %d", n)
		}
		k.Say("  running: " + runningWith(k, "vlan 3997", "remote-span", " remote-span"))
		one := k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": 1})
		k.Check("VLAN 1 refused by the app", one.Status == 400, detail(one))
		made2, undo2, err := k.EnsureVlan(lpVlan2)
		if k.Check("VLAN 3998 made for the test", err == nil, errText(err)) {
			_ = made2
			z := k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": lpVlan2})
			k.Check("changed straight from 3997 to 3998", z.HTTPOK, detail(z))
			k.Say("  via " + z.J().G("via").S() + ", refused before it: " + z.J().G("refused").String())
			k.Check("read back 3998", rspan().N() == lpVlan2, rspan().String())
			back := k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": lpVlan})
			k.Check("and back to 3997", back.HTTPOK && rspan().N() == lpVlan, detail(back))
			undo2()
		}
		k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": 0})
		none := k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": lpNoVlan})
		k.Check("with none set, a VLAN that does not exist (3996) refused by the app", none.Status == 400, detail(none))
		k.Check("still none after that", rspan().N() == 0, rspan().String())
		y := k.Post("/api/ports/rspan-vlan", labkit.M{"vlan": was})
		k.Check("put back", y.HTTPOK, detail(y))
		k.Check("read back as before", rspan().N() == float64(was), rspan().String())
		return nil
	})

	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
