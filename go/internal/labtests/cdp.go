package labtests

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// cdp-pages: the CDP pages of 2.107 (Discovery - CDP: Interface Settings,
// CDP Local Information, CDP Statistics), through the app's routes, on
// gi1/0/4. Nothing is saved and nothing restarts.
//
//  1. gi1/0/4's CDP status and its three mismatch syslog choices turned off,
//     read back (gi1/0/3 must keep its own), and put back.
//  2. What gi1/0/4 sends by CDP (CDP Local Information).
//  3. gi1/0/4's CDP counters cleared. Counters can't be put back; clearing
//     them is the page's own reset.
//
// Every setting is compared with the snapshot at the end, and anything
// still different is written back.
func init() {
	register(Test{Name: "cdp-pages", Run: runCdpPages, Minutes: 5})
}

const (
	cdIf     = "1.3.6.1.4.1.9.9.23.1.1.1.1.2"
	cdRl     = vendor + ".137"
	cdTlv    = cdRl + ".16.1"
	cdStats  = cdRl + ".19.1"
	cdPortIf = 4
)

func runCdpPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{cdIf + ".4", cdIf + ".3", cdRl + ".3.0", cdRl + ".10.0", cdRl + ".11.0", cdRl + ".13.0", cdRl + ".14.0", cdRl + ".15.0",
		"1.3.6.1.4.1.9.9.23.1.3.1.0"}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	k.Say("CDP on: " + numText(k, "1.3.6.1.4.1.9.9.23.1.3.1.0") + "; gi1/0/4 CDP: " + numText(k, cdIf+".4") +
		"; global mismatch logs voice/native/duplex: " + numText(k, cdRl+".14.0") + "/" + numText(k, cdRl+".15.0") + "/" + numText(k, cdRl+".13.0"))
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	status := func() labkit.J { return k.Post("/api/cdp/status", nil).J() }
	portOf := func(st labkit.J, ifx int) labkit.J {
		p, _ := st.G("ports").Find(func(j labkit.J) bool { return j.G("ifIndex").N() == float64(ifx) })
		return p
	}
	st := status()
	p4, p3 := portOf(st, cdPortIf), portOf(st, 3)
	if !k.Check("read the CDP ports, gi1/0/4 among them", st.G("ports").Len() > 0 && p4.G("ifIndex").N() == cdPortIf, "ports: "+st.G("ports").String()[:min(300, len(st.G("ports").String()))]) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	k.Say("  gi1/0/4 as read: " + p4.String())

	k.Section("1. gi1/0/4's CDP status and mismatch logs", func() error {
		x := k.Post("/api/cdp/interface", labkit.M{"ifIndex": cdPortIf, "enabled": false, "logVoice": false, "logNative": false, "logDuplex": false})
		k.Check("CDP and the three mismatch logs off on gi1/0/4", x.HTTPOK, detail(x))
		s := status()
		n4, n3 := portOf(s, cdPortIf), portOf(s, 3)
		k.Check("read back", n4.G("enabled").IsFalse() && n4.G("logVoice").IsFalse() && n4.G("logNative").IsFalse() && n4.G("logDuplex").IsFalse(), n4.String())
		k.Check("gi1/0/3 kept its own", n3.String() == p3.String() || (n3.G("enabled").String() == p3.G("enabled").String() &&
			n3.G("logVoice").String() == p3.G("logVoice").String() && n3.G("logNative").String() == p3.G("logNative").String() &&
			n3.G("logDuplex").String() == p3.G("logDuplex").String()), n3.String())
		k.Say("  running: " + runningWith(k, "no cdp", "cdp ", "interface GigabitEthernet1/0/4", "interface gi1/0/4"))
		y := k.Post("/api/cdp/interface", labkit.M{"ifIndex": cdPortIf, "enabled": p4.G("enabled").V, "logVoice": p4.G("logVoice").V,
			"logNative": p4.G("logNative").V, "logDuplex": p4.G("logDuplex").V})
		k.Check("put back", y.HTTPOK, detail(y))
		b := k.Post("/api/cdp/interface", labkit.M{"ifIndex": cdPortIf})
		k.Check("a change of nothing refused by the app", b.Status == 400, detail(b))
		return nil
	})
	k.Section("2. CDP Local Information", func() error {
		k.Say("  TLV row, first columns: " + firstN(rawWalkCols(k, cdTlv, cdPortIf, 2, 3, 10, 11, 12, 14, 15, 18, 19, 22, 23, 28), 20))
		x := k.Post("/api/cdp/local", labkit.M{"ifIndex": cdPortIf})
		l := x.J()
		k.Check("gi1/0/4 sends its port ID and capabilities", x.HTTPOK && l.G("portId").S() == "gi1/0/4" && l.G("capabilities").Len() > 0, detail(x))
		return nil
	})
	k.Section("3. CDP Statistics", func() error {
		k.Say("  gi1/0/4 counters before: " + portOf(status(), cdPortIf).G("stats").String())
		x := k.Post("/api/cdp/clear-counters", labkit.M{"ifIndex": cdPortIf})
		k.Check("gi1/0/4's counters cleared", x.HTTPOK, detail(x))
		after := portOf(status(), cdPortIf).G("stats")
		k.Say("  after: " + after.String())
		k.Check("gi1/0/4 sent at most a few CDP packets since", after.G("out").G("total").N() <= 3, after.String())
		return nil
	})

	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// rawWalkCols reads some columns of one row by GET, as column=value, bytes
// in hexadecimal.
func rawWalkCols(k *labkit.Kit, table string, row int, cols ...int) string {
	oids := make([]string, len(cols))
	for i, c := range cols {
		oids[i] = table + "." + strconv.Itoa(c) + "." + strconv.Itoa(row)
	}
	vbs, err := k.Get(oids...)
	if err != nil {
		return "get failed: " + err.Error()
	}
	var out []string
	for i, vb := range vbs {
		v := fmt.Sprint(vb.Value)
		if b, ok := vb.Value.([]byte); ok {
			v = fmt.Sprintf("%x", b)
		}
		out = append(out, strconv.Itoa(cols[i])+"="+v)
	}
	return strings.Join(out, " ")
}
