package labtests

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
)

// start refuses to run beside the app on this PC, starts the app and takes
// the snapshot to put back. ok is false (and the run finished) when it could not.
func start(k *labkit.Kit, spec labkit.Spec) (labkit.Snapshot, int, bool) {
	k.RefuseIfAppRunning("")
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return nil, k.Finish("NOT STARTED", false, "-"), false
	}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return nil, k.Finish("NOT STARTED", false, "-"), false
	}
	return before, 0, true
}

// via is how a write was taken, as the routes say: "taken as: x; refused before: a; b".
func via(r labkit.Reply) string {
	s := r.J("via").S()
	if s == "" {
		s = "?"
	}
	if ref := r.J("refused"); ref.Len() > 0 {
		var parts []string
		for _, x := range ref.L() {
			parts = append(parts, x.S())
		}
		s += "; refused before: " + strings.Join(parts, "; ")
	}
	return s
}

// detail is a reply's error, or the whole reply.
func detail(r labkit.Reply) string {
	if e := r.Error(); e != "" {
		return e
	}
	return labkit.JSON(r.M)
}

// today is the date as YYYY-MM-DD (UTC).
func today() string { return time.Now().UTC().Format("2006-01-02") }

// onOff is "on" or "off".
func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func itoa(n int) string { return strconv.Itoa(n) }

// portArg is an optional port ifIndex given as the first argument after
// the address (def when there is none); the results folder then follows it.
func portArg(k *labkit.Kit, a Args, def int) int {
	if len(a.Pos) == 0 {
		return def
	}
	n, err := strconv.Atoi(a.Pos[0])
	if err != nil || n < 0 {
		return def
	}
	k.OutDir = ""
	if len(a.Pos) > 1 {
		k.OutDir = a.Pos[1]
	}
	return n
}

// jsonInto decodes a JSON object answer.
func jsonInto(raw []byte, m *labkit.M) error { return json.Unmarshal(raw, m) }
