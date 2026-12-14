package labtests

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// mactables-pages: the MAC Address Tables pages of 2.107 (Dynamic Address
// Settings, Reserved MAC Addresses), through the app's routes. Nothing is
// saved and nothing restarts.
//
//  0. Decode (MODULE-STANDARD rule 6): reserved MAC address rows of each
//     frame type made by the switch's own configuration lines, read raw,
//     then removed the same way.
//  1. The aging time set to 120 seconds, read back, and put back.
//  2. Reserved MAC address rows of each frame type added through the app,
//     one's action changed, all deleted.
//
// The addresses used, 01:80:c2:00:00:0b to :0f, carry no protocol the lab
// switch runs. Every value is compared with the snapshot at the end, and
// anything still different is written back.
func init() {
	register(Test{Name: "mactables-pages", Run: runMacTablesPages, Minutes: 10})
}

const (
	mtAging    = "1.3.6.1.2.1.17.4.2.0"
	mtReserved = vendor + ".144.1.1"
	mtHw       = vendor + ".144.2.1"
)

// The configuration lines of section 0 and the rows section 2 adds.
var (
	mtCliLines = []string{
		// The running config's own form (4.1.9.92, 14 Dec 2026).
		"bridge multicast reserved-address 01:80:c2:00:00:0f ethernet-v2 88b5 discard",
		"bridge multicast reserved-address 01:80:c2:00:00:0e llc 4242 bridge",
		"bridge multicast reserved-address 01:80:c2:00:00:0d llc-snap 00000c2000 discard",
		"bridge multicast reserved-address 01:80:c2:00:00:0b discard",
	}
	mtAppRows = []labkit.M{
		{"mac": "01:80:c2:00:00:0f", "frameType": "ethernet-v2", "protocol": "0x88b5", "action": "discard"},
		{"mac": "01:80:c2:00:00:0e", "frameType": "llc", "protocol": "0x4242", "action": "bridge"},
		{"mac": "01:80:c2:00:00:0d", "frameType": "llc-snap", "protocol": "0x00000c2000", "action": "discard"},
		{"mac": "01:80:c2:00:00:0b", "frameType": "all", "action": "discard"},
	}
)

func runMacTablesPages(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{mtAging}, Tables: []string{mtReserved}}
	k.RefuseIfAppRunning("")
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	if v, ok := k.Num(mtAging); ok {
		k.Sayf("aging time: %v", v)
	}
	beforeRows := rawWalk(k, mtReserved)
	k.Say("reserved rows: " + beforeRows)
	k.Say("hardware actions (first 12): " + firstN(rawWalk(k, mtHw), 12))

	k.Section("0. reserved MAC addresses made by configuration lines", func() error {
		err := k.MergeRunning(strings.Join(mtCliLines, "\n"))
		labkit.Wait(2 * time.Second)
		k.Sayf("  merge: %s", orOK(errText(err)))
		k.Say("  rows: " + rawWalk(k, mtReserved))
		k.Say("  running: " + runningWith(k, "bridge multicast reserved-address"))
		var undo []string
		for _, l := range mtCliLines {
			f := strings.Fields(l)
			undo = append(undo, "no "+strings.Join(f[:len(f)-1], " "))
		}
		err = k.MergeRunning(strings.Join(undo, "\n"))
		labkit.Wait(2 * time.Second)
		k.Sayf("  removed: %s; rows now %s", orOK(errText(err)), rawWalk(k, mtReserved))
		return nil
	})

	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	st := k.Post("/api/mac-tables/status", nil)
	if !k.Check("read the MAC address table settings", st.HTTPOK && st.J("reserved").IsArr(), st.Error()) {
		return finishRestored(k, k.PutBackChanged(before, spec))
	}
	k.Say("  as read: aging " + st.J("aging").String() + ", reserved " + st.J("reserved").String())

	k.Section("1. aging time", func() error {
		was := st.J("aging").G("seconds").V
		x := k.Post("/api/mac-tables/aging", labkit.M{"seconds": 120})
		k.Check("aging time 120", x.HTTPOK, detail(x))
		v, _ := k.Num(mtAging)
		k.Sayf("  taken as: %s; now %v; running %s", via(x), v, runningLines(k, "mac address-table aging-time"))
		y := k.Post("/api/mac-tables/aging", labkit.M{"seconds": was})
		k.Check("aging time put back", y.HTTPOK, detail(y))
		bad := k.Post("/api/mac-tables/aging", labkit.M{"seconds": 9})
		k.Check("9 seconds refused by the app", bad.Status == 400, detail(bad))
		return nil
	})

	k.Section("2. reserved MAC addresses through the app", func() error {
		for _, row := range mtAppRows {
			x := k.Post("/api/mac-tables/reserved", row)
			k.Check("added "+row["mac"].(string)+" "+row["frameType"].(string), x.HTTPOK, detail(x))
			k.Say("  taken as: " + via(x))
		}
		k.Say("  rows: " + rawWalk(k, mtReserved))
		k.Say("  running: " + runningWith(k, "bridge multicast reserved-address"))
		s := k.Post("/api/mac-tables/status", nil)
		k.Say("  as read: " + s.J("reserved").String())
		for _, row := range mtAppRows {
			found := s.J("reserved").Some(func(j labkit.J) bool {
				return j.G("mac").S() == row["mac"] && j.G("frameType").S() == row["frameType"] && j.G("action").S() == row["action"] &&
					(row["protocol"] == nil || j.G("protocol").S() == row["protocol"])
			})
			k.Check("read back "+row["mac"].(string), found, s.J("reserved").String())
		}
		ch := labkit.M{}
		for key, v := range mtAppRows[0] {
			ch[key] = v
		}
		ch["action"] = "bridge"
		c := k.Post("/api/mac-tables/reserved/change", ch)
		k.Check("action changed to bridge", c.HTTPOK, detail(c))
		k.Say("  running: " + runningWith(k, "bridge multicast reserved-address"))
		for _, row := range mtAppRows {
			d := k.Post("/api/mac-tables/reserved/delete", row)
			k.Check("deleted "+row["mac"].(string), d.HTTPOK, detail(d))
		}
		k.Say("  rows now: " + rawWalk(k, mtReserved))
		return nil
	})

	// Put back: a test row left behind goes by its configuration line.
	if rows := rawWalk(k, mtReserved); rows != beforeRows {
		var undo []string
		for _, l := range mtCliLines {
			f := strings.Fields(l)
			undo = append(undo, "no "+strings.Join(f[:len(f)-1], " "))
		}
		err := k.MergeRunning(strings.Join(undo, "\n"))
		k.Sayf("  rows left behind (%s), removed: %s", rows, orOK(errText(err)))
	}
	final := k.PutBackChanged(before, spec)
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

// firstN is the first n space-separated items of s.
func firstN(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = append(f[:n], "…")
	}
	return strings.Join(f, " ")
}

// runningWith are the running config's lines that start with one of the
// prefixes, secrets left out (linesStarting).
func runningWith(k *labkit.Kit, prefixes ...string) string {
	t, err := k.FetchConfig("running", 60*time.Second)
	if err != nil {
		return "fetch failed: " + err.Error()
	}
	return labkit.JSON(linesStarting(t, prefixes...))
}

// linesStarting is the configuration lines that start with one of the
// prefixes (leading spaces ignored). A line that could carry a secret is
// never kept, whatever it starts with.
func linesStarting(config string, prefixes ...string) []string {
	got := []string{}
	for _, l := range strings.Split(config, "\n") {
		l = strings.TrimSpace(l)
		low := strings.ToLower(l)
		if strings.Contains(low, "password") || strings.Contains(low, "secret") || strings.Contains(low, "key") ||
			strings.Contains(low, "community") || strings.HasPrefix(low, "username") || strings.Contains(low, "encrypted") {
			continue
		}
		for _, p := range prefixes {
			if strings.HasPrefix(l, p) {
				got = append(got, l)
				break
			}
		}
	}
	return got
}
