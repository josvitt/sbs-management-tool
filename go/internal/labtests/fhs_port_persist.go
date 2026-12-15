package labtests

import (
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// fhs-port-persist: does an IPv6 first hop security port attachment made
// over SNMP survive a save and a reboot? On .253 such attachments never show
// in the running config (fhs-attach-probe, 15 Dec 2026). This test SAVES TO
// STARTUP and REBOOTS, so it runs only on a switch whose running config is
// already saved, and puts startup back to the copy read at the start.
//
//  1. Stops unless running and startup are equal (--save-first saves running
//     to startup first, for a switch whose owner chose to keep its unsaved
//     changes); reads startup.
//  2. Makes policy sbslab in RA guard and DHCPv6 guard and attaches each to
//     the port (--port, default ifIndex 4) for all VLANs, through the app.
//  3. Reads running and startup for the attach-policy lines, saves, reads
//     startup again.
//  4. Reboots, waits, and reads the port attachments and running again.
//  5. Removes what it made, saves, and checks startup is the copy from 1.
func init() {
	register(Test{Name: "fhs-port-persist", Usage: "[--port=4] [--save-first]", Minutes: 25,
		NotInAll: "saves to startup and reboots the switch",
		SNMP:     &labkit.Options{Timeout: 8 * time.Second, Retries: 1}, Run: runFhsPortPersist})
}

func runFhsPortPersist(k *labkit.Kit, a Args) int {
	port := 4
	if v, ok := a.Flags["port"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 999 {
			k.Say("--port takes an ifIndex from 1 to 999")
			return 2
		}
		port = n
	}
	const savedOID, uptimeOID = "1.3.6.1.4.1.9.6.1.101.1.13.0", "1.3.6.1.2.1.1.3.0"
	st, ok := k.Num(savedOID)
	k.Sayf("unsaved state before: %d (1 = saved, 2 = unsaved changes)", st)
	if ok && st == 2 && a.Flag("save-first") {
		err := k.Copy(func(c *cfgcopy.Copier) error { _, err := c.CopyConfig("running", "startup", 1, 0); return err })
		k.Check("--save-first: save the switch's own unsaved changes to startup", err == nil, errText(err))
		st, ok = k.Num(savedOID)
		k.Sayf("unsaved state after that save: %d", st)
	}
	if !ok || st != 1 {
		k.Say("STOPPED: running has unsaved changes (or the state did not read); a save and reboot would change startup or lose them.")
		return k.Finish("NOT STARTED", false, "-")
	}
	if vb, err := k.Get("1.3.6.1.2.1.31.1.1.1.1." + itoa(port)); err == nil && len(vb) == 1 {
		name := labkit.Str(vb[0].Value)
		if b, isBytes := vb[0].Value.([]byte); isBytes {
			name = string(b)
		}
		k.Say("  port: ifIndex " + itoa(port) + " = " + name)
	}
	// The config copies need TFTP from the switch to this PC. Without it the
	// test still answers the question over SNMP, and puts startup back by
	// removing what it made and saving (startup equalled running before).
	startup0, err := k.FetchConfig("startup", 60*time.Second)
	haveText := err == nil
	if !haveText {
		k.Say("  startup could not be read over TFTP (" + errText(err) + "); going on over SNMP only")
	}
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	features := []string{"raGuard", "dhcpGuard"}
	attached := func() map[string]bool {
		r := k.Post("/api/fhs/status", nil)
		got := map[string]bool{}
		for _, f := range features {
			got[f] = r.J("portAttachments").Some(func(x labkit.J) bool {
				return x.G("feature").S() == f && x.G("policy").S() == "sbslab" && x.G("ifIndex").I() == port
			})
		}
		return got
	}
	lines := func(kind string) []string {
		if !haveText {
			return []string{"not read: no TFTP from this switch"}
		}
		t, err := k.FetchConfig(kind, 60*time.Second)
		if err != nil {
			return []string{"fetch failed: " + err.Error()}
		}
		return linesStarting(t, "interface", "ipv6 nd raguard", "ipv6 dhcp guard")
	}
	has := func(ls []string, want string) bool {
		for _, l := range ls {
			if strings.Contains(l, want) {
				return true
			}
		}
		return false
	}
	save := func(label string) {
		err := k.Copy(func(c *cfgcopy.Copier) error { _, err := c.CopyConfig("running", "startup", 1, 0); return err })
		k.Check(label, err == nil, errText(err))
	}

	// ---- 2. make and attach
	for _, f := range features {
		r := k.Post("/api/fhs/policy", labkit.M{"feature": f, "name": "sbslab", "set": labkit.M{}, "create": true})
		k.Check(f+": add policy sbslab", r.HTTPOK, r.Error())
		r = k.Post("/api/fhs/port-policy", labkit.M{"feature": f, "ifIndex": port, "name": "sbslab", "vlans": "all", "create": true})
		k.Check(f+": attach sbslab to the port (via "+r.J("via").S()+")", r.HTTPOK && attached()[f], r.Error())
	}

	// ---- 3. running, save, startup
	run1 := lines("running")
	k.Say("  running before the save: " + labkit.JSON(run1))
	if haveText {
		k.Sayf("  running shows the RA guard port attachment: %v", has(run1, "ipv6 nd raguard attach-policy sbslab"))
		k.Sayf("  running shows the DHCPv6 guard port attachment: %v", has(run1, "ipv6 dhcp guard attach-policy sbslab"))
	}
	save("save running to startup")
	start1 := lines("startup")
	k.Say("  startup after the save: " + labkit.JSON(start1))

	// ---- 4. reboot
	up0 := labkit.Num(func() any { v, _ := k.Get(uptimeOID); return firstValue(v) }())
	r := k.Post("/api/maint/reboot", labkit.M{"seconds": 0})
	if k.Check("reboot now", r.HTTPOK, r.Error()) {
		k.Say("  Waiting for the switch to go down and come back (up to 12 minutes).")
		t0 := time.Now()
		down, back := false, false
		for time.Since(t0) < 12*time.Minute {
			labkit.Wait(10 * time.Second)
			v, err := k.Get(uptimeOID)
			up := firstValue(v)
			if err != nil || up == nil {
				down = true
				continue
			}
			if down || labkit.Num(up) < up0 {
				back = true
				break
			}
		}
		k.Check("the switch came back", back, itoa(int(time.Since(t0)/time.Second))+" s")
		if back {
			labkit.Wait(30 * time.Second)
			got := attached()
			k.Say("  after the reboot, port attachments: " + labkit.JSON(got))
			for _, f := range features {
				why := "still attached"
				if !got[f] {
					why = "gone"
				}
				k.Check(f+": the port attachment survived the save and reboot", got[f], why)
			}
			k.Say("  running after the reboot: " + labkit.JSON(lines("running")))
		}
	}

	// ---- 5. put back
	for _, f := range features {
		if attached()[f] {
			r := k.Post("/api/fhs/port-policy/remove", labkit.M{"feature": f, "ifIndex": port, "name": "sbslab"})
			k.Check(f+": remove the port attachment", r.HTTPOK, r.Error())
		}
		r := k.Post("/api/fhs/policy/remove", labkit.M{"feature": f, "name": "sbslab"})
		k.Check(f+": delete policy sbslab", r.HTTPOK, r.Error())
	}
	save("save the put-back to startup")
	left := attached()
	r2 := k.Post("/api/fhs/status", nil)
	same := !left["raGuard"] && !left["dhcpGuard"] && !r2.J("policies").Some(func(x labkit.J) bool { return x.G("name").S() == "sbslab" })
	if haveText {
		startup2, err := k.FetchConfig("startup", 60*time.Second)
		if same = same && err == nil && cfgcopy.SameConfig(startup2, startup0); !same && err == nil {
			for _, l := range diffSummary(startup0, startup2) {
				k.Say(l)
			}
		}
	}
	st2, _ := k.Num(savedOID)
	k.Sayf("unsaved state after: %d", st2)
	if same && st2 == 1 {
		if haveText {
			return k.Finish("RESTORED OK", true, "Startup is the copy read at the start, and running is saved.")
		}
		return k.Finish("RESTORED OK", true, "Nothing the test made is left, and running is saved (startup was not read: no TFTP).")
	}
	return k.Finish("NOT RESTORED", false, "Startup differs from the copy read at the start.")
}

// firstValue is the one varbind's value, nil if it has none.
func firstValue(v []labkit.VB) any {
	if len(v) != 1 || v[0].Missing != "" {
		return nil
	}
	return v[0].Value
}
