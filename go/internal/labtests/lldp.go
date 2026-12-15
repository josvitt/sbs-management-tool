package labtests

import (
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// lldp-pages: the LLDP pages (Discovery - LLDP: LLDP MED Port Settings,
// LLDP Port Status, LLDP Local Information), through the app's routes, on
// gi1/0/4. Nothing is saved and nothing restarts.
//
//  1. gi1/0/4's LLDP MED SNMP notification turned the other way, read back
//     (gi1/0/3 must keep its own), and put back.
//  2. LLDP MED off on gi1/0/4 and back, as the page's LLDP MED Status box does.
//  3. LLDP Port Status for every port.
//  4. LLDP Local Information for gi1/0/4.
//
// Every setting is compared with the snapshot at the end, and anything
// still different is written back.
func init() {
	register(Test{Name: "lldp-pages", Run: runLldpPages, Minutes: 5})
}

const llPort = 4

func runLldpPages(k *labkit.Kit, a Args) int {
	notify4, notify3 := reads.LldpMedPorts+".3.4", reads.LldpMedPorts+".3.3"
	spec := labkit.Spec{Objects: []string{notify4, notify3, reads.LldpMedPorts + ".2.4", reads.LldpPorts + ".2.4"}}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	k.Say("gi1/0/4 MED notification: " + numText(k, notify4) + "; gi1/0/3: " + numText(k, notify3) + "; gi1/0/4 MED TLVs: " + k.Hex(reads.LldpMedPorts+".2.4"))

	k.Section("1. LLDP MED SNMP notification on gi1/0/4", func() error {
		was, _ := k.Num(notify4)
		was3, _ := k.Num(notify3)
		want := was != 1
		x := k.Post("/api/lldp/med-notify", labkit.M{"ifIndex": llPort, "on": want})
		k.Check("the switch took it ("+onOff(want)+")", x.HTTPOK, detail(x))
		if x.HTTPOK {
			k.Say("  via " + via(x))
		}
		now, _ := k.Num(notify4)
		k.Check("it reads back", (now == 1) == want, numText(k, notify4))
		now3, _ := k.Num(notify3)
		k.Check("gi1/0/3 kept its own", now3 == was3, numText(k, notify3))
		k.Say("  running: " + runningWith(k, "lldp med notifications", "interface GigabitEthernet1/0/4", "interface gi1/0/4"))
		y := k.Post("/api/lldp/med-notify", labkit.M{"ifIndex": llPort, "on": was == 1})
		back, _ := k.Num(notify4)
		k.Check("put back", y.HTTPOK && back == was, detail(y))
		z := k.Post("/api/lldp/med-notify", labkit.M{"ifIndex": llPort, "on": "yes"})
		k.Check("a word other than true or false refused by the app", z.Status == 400, detail(z))
		return nil
	})

	k.Section("2. LLDP MED Status off on gi1/0/4, and back", func() error {
		st := k.Post("/api/ports/status", nil).J()
		row, _ := st.G("lldp", "ports").Find(func(j labkit.J) bool { return j.G("port").N() == llPort })
		was := names(row.G("sends", "med").V)
		k.Say("  gi1/0/4 sends by LLDP-MED: " + labkit.JSON(was))
		if len(was) == 0 {
			k.Say("  LLDP MED is already off on gi1/0/4, skipped")
			return nil
		}
		x := k.Post("/api/ports/lldp-tlvs", labkit.M{"ifIndex": llPort, "med": []any{}})
		k.Check("LLDP MED off", x.HTTPOK, detail(x))
		k.Check("it reads back as nothing sent", k.Hex(reads.LldpMedPorts+".2.4") == "00" || k.Hex(reads.LldpMedPorts+".2.4") == "0000", k.Hex(reads.LldpMedPorts+".2.4"))
		y := k.Post("/api/ports/lldp-tlvs", labkit.M{"ifIndex": llPort, "med": anyList(was)})
		k.Check("put back", y.HTTPOK, detail(y))
		return nil
	})

	k.Section("3. LLDP Port Status", func() error {
		x := k.Post("/api/lldp/status", nil)
		s := x.J()
		k.Check("every port read", x.HTTPOK && s.G("ports").Len() >= 24, detail(x))
		k.Say("  global: " + s.G("global").String())
		for _, p := range s.G("ports").L() {
			if p.G("neighbours").N() > 0 {
				k.Say("  with a neighbour: " + p.String())
			}
		}
		p4, _ := s.G("ports").Find(func(j labkit.J) bool { return j.G("ifIndex").N() == llPort })
		k.Say("  gi1/0/4: " + p4.String())
		return nil
	})

	k.Section("4. LLDP Local Information for gi1/0/4", func() error {
		x := k.Post("/api/lldp/local", labkit.M{"ifIndex": llPort})
		l := x.J()
		k.Check("gi1/0/4 sends its port ID", x.HTTPOK && l.G("portId").S() == "gi1/0/4", detail(x))
		k.Check("the management address is read", l.G("management").String() != "" && l.G("management").String() != "null", l.G("management").String())
		k.Say("  MED: " + l.G("med").String() + "; policies: " + l.G("policies").String())
		k.Say("  macPhy: " + l.G("macPhy").String() + "; eee: " + l.G("eee").String() + "; pse: " + l.G("pse").String())
		b := k.Post("/api/lldp/local", labkit.M{"ifIndex": 4000})
		k.Check("a port that isn't there refused", !b.HTTPOK, detail(b))
		return nil
	})

	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
