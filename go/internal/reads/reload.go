package reads

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The reboot the switch has scheduled, and scheduling and cancelling one:
// everything the app knows of rlRebootDelay and rlScheduledReload
// (CISCOSB-MNG-MIB) is here.
//
// rlScheduledReload takes "athhmmddMM" (a time and a day) and is pending
// until its commit is set: true schedules it, false drops it. One neither
// committed nor dropped locks the object, so every path here does one of
// the two. An empty value committed cancels what was scheduled.
const (
	reloadValue    = maintMng + ".15.0" // rlScheduledReload
	reloadPending  = maintMng + ".16.0" // rlScheduledReloadPendingDate
	reloadApproved = maintMng + ".17.0" // rlScheduledReloadApprovedDate
	reloadCommit   = maintMng + ".18.0" // rlScheduledReloadCommit
)

// MaxRebootSecs is the longest wait the switch's Reboot page offers: 23
// days, 23 hours and 59 minutes.
const MaxRebootSecs = 23*86400 + 23*3600 + 59*60

// inhhhmmathhmmssddMMYYYYw, the switch's words for a scheduled date.
var reloadDateRe = regexp.MustCompile(`^in(\d{3})(\d{2})at(\d{2})(\d{2})(\d{2})(\d{2})(\d{2})(\d{4})\d?$`)

// parseReload is the date in rlScheduledReload's pending or approved text,
// on the switch's own clock, and the wait it gives beside it.
func parseReload(s string) (at time.Time, wait time.Duration, ok bool) {
	m := reloadDateRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return time.Time{}, 0, false
	}
	n := make([]int, len(m))
	for i := 1; i < len(m); i++ {
		n[i], _ = strconv.Atoi(m[i])
	}
	at, ok = calendarDate(n[8], n[7], n[6], n[3], n[4], n[5])
	return at, time.Duration(n[1])*time.Hour + time.Duration(n[2])*time.Minute, ok
}

// calendarDate is a date and time that exists (no 31 Feb), as plain wall
// clock time.
func calendarDate(y, mo, d, h, mi, s int) (time.Time, bool) {
	t := time.Date(y, time.Month(mo), d, h, mi, s, 0, time.UTC)
	ok := t.Year() == y && int(t.Month()) == mo && t.Day() == d && t.Hour() == h && t.Minute() == mi && t.Second() == s
	return t, ok
}

const wallTime = "2006-01-02 15:04:05"

func clockTime(vb VB) (time.Time, bool) {
	t, err := time.Parse(wallTime, switchDateTime(Text(vb.Value)))
	return t, err == nil && !vb.IsErr()
}

// reloadTexts is the pending and the approved date, "" where there is none.
func (r *R) reloadTexts() (pending, approved string, err error) {
	vbs, err := r.GetChunk([]string{reloadPending, reloadApproved})
	if err != nil {
		return "", "", err
	}
	return textAt(vbs, 0), textAt(vbs, 1), nil
}

func textAt(vbs []VB, i int) string {
	if i >= len(vbs) || vbs[i].IsErr() {
		return ""
	}
	return Text(vbs[i].Value)
}

// RebootsLeft names what is scheduled, or asked for and not committed, in
// either object; "" is nothing.
func (r *R) RebootsLeft() (string, error) {
	pending, approved, err := r.reloadTexts()
	if err != nil {
		return "", err
	}
	ticks, set, _, err := r.delayTicks()
	if err != nil {
		return "", err
	}
	var left []string
	if pending != "" {
		left = append(left, fmt.Sprintf("pending %q", pending))
	}
	if approved != "" {
		left = append(left, fmt.Sprintf("approved %q", approved))
	}
	if set {
		left = append(left, "in "+NumStr(math.Floor(ticks/100+0.5))+" s")
	}
	return strings.Join(left, ", "), nil
}

// delayTicks is rlRebootDelay in hundredths of a second, and whether a
// reboot is set there.
func (r *R) delayTicks() (ticks float64, set, readable bool, err error) {
	vbs, err := r.GetChunk([]string{rebootDelay})
	if err != nil {
		return 0, false, false, err
	}
	ticks, set, readable = delayOf(vbs)
	return ticks, set, readable, nil
}

func delayOf(vbs []VB) (ticks float64, set, readable bool) {
	if len(vbs) == 0 || vbs[0].IsErr() {
		return 0, false, false
	}
	t := Number(vbs[0].Value)
	return t, !math.IsNaN(t) && !math.IsInf(t, 0) && t != noReboot, true
}

// readReboot is the reboot the switch has scheduled, whichever object it
// was set with: whether there is one, in how long, its date and time on the
// switch's clock, and that clock now (for the Reboot page's Date).
func (r *R) readReboot() (M, error) {
	out := M{"scheduled": false, "inSeconds": nil, "at": nil, "now": nil, "readable": false}
	vbs, err := r.GetChunk([]string{rebootDelay, reloadApproved, sysTime + ".4.0"})
	if err != nil {
		return nil, err
	}
	ticks, set, readable := delayOf(vbs)
	out["readable"] = readable
	var now time.Time
	clock := false
	if len(vbs) > 2 {
		now, clock = clockTime(vbs[2])
	}
	if clock {
		out["now"] = now.Format(wallTime)
	}
	if set {
		secs := jsRound(ticks / 100)
		out["scheduled"], out["inSeconds"] = true, secs
		if clock {
			out["at"] = now.Add(time.Duration(secs) * time.Second).Format(wallTime)
		}
	}
	if at, wait, ok := parseReload(textAt(vbs, 1)); ok {
		if clock {
			wait = at.Sub(now)
		}
		secs := math.Max(0, jsRound(wait.Seconds()))
		// Both set: the switch restarts at the earlier of the two.
		if !set || secs < Number(out["inSeconds"]) {
			out["inSeconds"], out["at"] = secs, at.Format(wallTime)
		}
		out["scheduled"], out["readable"] = true, true
	}
	return out, nil
}

// RebootDate is the Reboot page's Date: the next time the switch's clock
// reads this month, day, hour and minute, and how long until then. A date
// more than the page's longest wait away is refused, a past one with it.
func RebootDate(now time.Time, at map[string]any) (time.Time, error) {
	whole := func(k string, lo, hi int) (int, error) {
		n := Number(at[k])
		if at[k] == nil || !isWhole(n) || n < float64(lo) || n > float64(hi) {
			return 0, Fail(fmt.Sprintf("The %s must be %d to %d.", k, lo, hi))
		}
		return int(n), nil
	}
	var v [4]int
	for i, f := range []struct {
		name   string
		lo, hi int
	}{{"month", 1, 12}, {"day", 1, 31}, {"hour", 0, 23}, {"minute", 0, 59}} {
		n, err := whole(f.name, f.lo, f.hi)
		if err != nil {
			return time.Time{}, err
		}
		v[i] = n
	}
	for y := now.Year(); y <= now.Year()+1; y++ {
		t, ok := calendarDate(y, v[0], v[1], v[2], v[3], 0)
		if ok && t.After(now) {
			if t.Sub(now) > MaxRebootSecs*time.Second {
				break
			}
			return t, nil
		}
	}
	return time.Time{}, Fail(fmt.Sprintf("Choose a date and time within the next 24 days. The switch's clock says %s.", now.Format("2 Jan 2006, 15:04")))
}

// RebootGone is a new reboot that failed after the one scheduled before it
// was cancelled.
type RebootGone struct{ Err error }

func (e *RebootGone) Error() string {
	return strings.TrimRight(e.Err.Error(), ".") + ". The reboot scheduled before was cancelled."
}

func (e *RebootGone) Unwrap() error { return e.Err }

// ScheduleRebootAt restarts the switch on a date and time of its own clock.
func (r *R) ScheduleRebootAt(date map[string]any) (M, error) {
	was, err := r.readReboot()
	if err != nil {
		return nil, err
	}
	now, err := time.Parse(wallTime, String(was["now"]))
	if err != nil {
		return nil, Fail("The switch does not say what time it is, so a date cannot be used. Choose In instead.")
	}
	at, err := RebootDate(now, date)
	if err != nil {
		return nil, err
	}
	if _, err := r.CancelReboot(); err != nil {
		return nil, err
	}
	if err := r.commitReload("at"+at.Format("15040201"), at); err != nil {
		if was["scheduled"] == true {
			err = &RebootGone{err}
		}
		return nil, err
	}
	return M{"via": "rlScheduledReload", "inSeconds": at.Sub(now).Seconds(), "at": at.Format(wallTime)}, nil
}

// inUse is the switch's refusal of a value while an earlier one is neither
// committed nor dropped: "Service is currently in use by another user".
var inUse = regexp.MustCompile(`(?i)currently in use|commit ?failed`)

// setReload sets a value, which is then pending. One left open before (its
// answer lost, or another program's; an empty one shows nowhere) is dropped
// and the value sent once more.
func (r *R) setReload(value string) error {
	err := r.SetVarbinds(OCT(reloadValue, value))
	if err != nil && inUse.MatchString(err.Error()) {
		r.dropReload()
		err = r.SetVarbinds(OCT(reloadValue, value))
	}
	return err
}

// dropReload drops the pending value; with none the switch refuses it.
func (r *R) dropReload() { _ = r.SetVarbinds(I(reloadCommit, 2)) }

// commitReload sets a value, checks that the switch understood the date
// meant, and only then commits it. Anything else drops it again.
func (r *R) commitReload(value string, want time.Time) (err error) {
	defer func() {
		if err == nil {
			return
		}
		// Dropped, and cancelled if the commit did land.
		r.dropReload()
		if _, e := r.CancelReboot(); e != nil {
			err = Fail(err.Error() + " Check under Scheduled reboot that the switch has none: " + e.Error())
		}
	}()
	if err := r.setReload(value); err != nil {
		return err
	}
	same := func(s string) bool {
		at, _, ok := parseReload(s)
		return ok && at.Truncate(time.Minute).Equal(want.Truncate(time.Minute))
	}
	pending, _, err := r.reloadTexts()
	if err != nil {
		return err
	}
	if !same(pending) {
		return Fail(fmt.Sprintf("The switch read the date differently (%q), so nothing was scheduled.", pending))
	}
	if err := r.SetVarbinds(I(reloadCommit, 1)); err != nil {
		return err
	}
	_, approved, err := r.reloadTexts()
	if err != nil {
		return err
	}
	if !same(approved) {
		return Fail(fmt.Sprintf("The switch did not keep the date (it says %q).", approved))
	}
	return nil
}

// RebootIn restarts the switch in this many seconds (at least 2). A date
// set before is cancelled; "now" (0) does not wait for that to be known.
func (r *R) RebootIn(secs float64) (M, error) {
	if secs > MaxRebootSecs {
		return nil, Fail("A reboot can be scheduled at most 23 days, 23 hours and 59 minutes ahead.")
	}
	ticks := math.Max(secs, 2) * 100
	_, approved, err := r.reloadTexts()
	if err != nil && secs > 0 {
		return nil, err
	}
	if approved != "" {
		if _, err := r.CancelReboot(); err != nil {
			return nil, err
		}
	}
	if err := r.SetVarbinds(snmpx.SetVB{OID: rebootDelay, Type: 67, Value: int64(ticks)}); err != nil {
		if approved != "" {
			err = &RebootGone{err}
		}
		return nil, err
	}
	return M{"via": "rlRebootDelay", "inSeconds": ticks / 100}, nil
}

// CancelReboot calls off the scheduled reboot, whichever object holds it,
// and checks that both say none.
func (r *R) CancelReboot() (M, error) {
	pending, approved, err := r.reloadTexts()
	if err != nil {
		return nil, err
	}
	// The delay's own timer first, so a refusal below leaves less to happen.
	if err := r.SetVarbinds(snmpx.SetVB{OID: rebootDelay, Type: 67, Value: int64(noReboot)}); err != nil {
		return nil, err
	}
	if pending != "" {
		if err := r.SetVarbinds(I(reloadCommit, 2)); err != nil {
			return nil, err
		}
	}
	var refused error
	if approved != "" {
		if refused = r.setReload(""); refused == nil {
			refused = r.SetVarbinds(I(reloadCommit, 1))
		}
		if refused != nil {
			// The value may be pending all the same (only its answer lost),
			// which would lock the object; what the switch says below decides.
			r.dropReload()
		}
	}
	ticks, set, _, err := r.delayTicks()
	if err != nil {
		return nil, err
	}
	if set {
		return nil, Fail("The switch still reports a reboot in " + NumStr(math.Floor(ticks/100+0.5)) + " s.")
	}
	if _, approved, err = r.reloadTexts(); err != nil {
		return nil, err
	}
	if approved != "" {
		if refused != nil {
			return nil, refused
		}
		return nil, Fail(fmt.Sprintf("The switch still reports a scheduled reboot (%q).", approved))
	}
	return M{"cancelled": true}, nil
}
