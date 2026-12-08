package labtests

import (
	"regexp"
	"strconv"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// The switch log and the port error detail. The one write is which
// severities the switch keeps in memory and in flash; both are put back
// exactly as they were read. Nothing is saved to startup and nothing
// restarts.
//
//  1. Read the log through the app's own route: levels, counts, messages,
//     failed sign-ins, unexpected restarts.
//  2. Memory and flash levels set to other values in one PDU, read back
//     through the route and straight from the switch, then put back.
//  3. gi1/0/4's error detail and queues read through the route (read only).
func init() {
	register(Test{Name: "logs", Run: runLogs})
}

const syslogMIB = vendor + ".82.2"

var logTimeRE = regexp.MustCompile(`^(\d{1,2})-([A-Za-z]{3})-(\d{4}) (\d{1,2}):(\d{2}):(\d{2})`)

// logTime is a switch log time ("03-Dec-2026 10:45:12") as a time, zero when it is not one.
func logTime(s string) time.Time {
	m := logTimeRE.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}
	}
	t, err := time.Parse("2-Jan-2006 15:04:05", m[1]+"-"+m[2]+"-"+m[3]+" "+m[4]+":"+m[5]+":"+m[6])
	if err != nil {
		return time.Time{}
	}
	return t
}

func runLogs(k *labkit.Kit, a Args) int {
	const port = 4
	other := func(now any) string {
		if now == "warning" {
			return "notice"
		}
		return "warning"
	}
	k.RefuseIfAppRunning("")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	spec := labkit.Spec{Objects: []string{syslogMIB + ".4.0", syslogMIB + ".3.0", syslogMIB + ".2.0"}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the levels from the switch", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}

	// ---- 1. read
	r0 := k.Post("/api/logs/status", nil)
	levels := labkit.Obj(r0.M["levels"])
	entries := labkit.Arr(r0.M["entries"])
	if !k.Check("read the switch log", r0.HTTPOK && len(levels) > 0 && r0.M["entries"] != nil, r0.Error()) {
		return k.Finish("", true, "")
	}
	k.Say("  levels " + labkit.JSON(levels) + "; counts " + labkit.JSON(r0.M["counts"]) + "; " + strconv.Itoa(len(entries)) + " message(s); " +
		strconv.Itoa(len(labkit.Arr(r0.M["failedSignins"]))) + " failed sign-in row(s)")
	if len(entries) > 0 {
		e := labkit.Obj(entries[0])
		k.Say("  newest: " + labkit.Str(e["time"]) + " " + labkit.Str(e["severity"]) + " " + labkit.Str(e["app"]) + " " + labkit.Str(e["mnemonic"]))
	}
	newestFirst := len(entries) < 2 || !logTime(labkit.Str(labkit.Obj(entries[0])["time"])).Before(logTime(labkit.Str(labkit.Obj(entries[len(entries)-1])["time"])))
	k.Check("the messages are newest first", newestFirst)
	every := true
	for _, e := range entries {
		m := labkit.Obj(e)
		if !labkit.Truthy(m["time"]) || !labkit.Truthy(m["severity"]) || !labkit.Truthy(m["text"]) {
			every = false
		}
	}
	k.Check("every message has a time, a severity and text", every)
	restarts := labkit.Obj(r0.M["restarts"])
	k.Check("the unexpected restarts are read", restarts["entries"] != nil, labkit.JSON(r0.M["restarts"]))
	re := labkit.Arr(restarts["entries"])
	line := "  unexpected restarts: pending " + labkit.Str(restarts["pending"]) + ", " + strconv.Itoa(len(re)) + " row(s)"
	if len(re) > 0 {
		line += "; newest " + labkit.Str(labkit.Obj(re[0])["time"]) + " " + labkit.Str(labkit.Obj(re[0])["text"])
	}
	k.Say(line)

	// ---- 2. levels
	k.Section("memory and flash levels", func() error {
		want := labkit.M{"buffer": other(levels["buffer"]), "flash": other(levels["flash"])}
		same := func(r labkit.Reply, w labkit.M) bool {
			l := labkit.Obj(r.M["levels"])
			return l["buffer"] == w["buffer"] && l["flash"] == w["flash"]
		}
		r1 := k.Post("/api/logs/levels", want)
		k.Check("levels set to "+labkit.JSON(want), r1.HTTPOK && same(r1, want), r1.Error(), labkit.JSON(r1.M["levels"]))
		r2 := k.Post("/api/logs/status", nil)
		k.Check("the status read shows them", r2.HTTPOK && same(r2, want), labkit.JSON(r2.M["levels"]))
		back := labkit.M{"buffer": levels["buffer"], "flash": levels["flash"]}
		r3 := k.Post("/api/logs/levels", back)
		k.Check("levels put back through the route", r3.HTTPOK && same(r3, back), r3.Error(), labkit.JSON(r3.M["levels"]))
		r4 := k.Post("/api/logs/levels", labkit.M{"buffer": "loud"})
		k.Check("an unknown level is refused with 400", r4.Status == 400, r4.Error())
		return nil
	})

	// ---- 3. port errors (read only)
	k.Section("gi1/0/"+strconv.Itoa(port)+" error detail and queues", func() error {
		e := k.Post("/api/ports/errors", labkit.M{"ifIndex": port})
		k.Check("read the error detail", e.HTTPOK && e.M["errors"] != nil && e.M["queues"] != nil, e.Error())
		k.Say("  errors " + labkit.JSON(e.M["errors"]) + "; queues " + labkit.JSON(e.M["queues"]))
		return nil
	})

	// ---- put back
	k.Restored(k.PutBackChanged(before, spec))
	return k.Finish("", true, "")
}
