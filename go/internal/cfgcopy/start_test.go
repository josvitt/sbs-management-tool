package cfgcopy

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// fakeSwitch answers a starter's SETs and GETs from scripted errors, on a
// clock that only its sleeps move.
type fakeSwitch struct {
	setErrs []error // one per SET, in order; nil past the end
	sets    int
	getErr  func(at time.Duration) error
	clock   time.Duration
	trap    chan struct{}
	trapAt  time.Duration // close trap once the clock passes it (0: never)
}

func (f *fakeSwitch) starter() starter {
	t0 := time.Unix(0, 0)
	if f.trap == nil {
		f.trap = make(chan struct{})
	}
	return starter{
		set: func(...snmpx.SetVB) error {
			f.sets++
			if f.sets <= len(f.setErrs) {
				return f.setErrs[f.sets-1]
			}
			return nil
		},
		get: func(string) (any, error) {
			if f.getErr == nil {
				return nil, errors.New("NoSuchInstance")
			}
			return 1, f.getErr(f.clock)
		},
		sleep: func(d time.Duration) {
			f.clock += d
			if f.trapAt > 0 && f.clock >= f.trapAt && !fired(f.trap) {
				close(f.trap)
			}
		},
		now:  func() time.Time { return t0.Add(f.clock) },
		trap: f.trap,
	}
}

var (
	timedOut = errors.New("Request timed out")
	busy     = errors.New("WrongValue: 1.3.6.1.4.1.9.6.1.101.87.2.1.3.707 The switch says: “The copy utility is being used by NMS.”")
	noAccess = errors.New("NoAccess: 1.3.6.1.4.1.9.6.1.101.87.2.1.3.707")
)

// Joe's log of 10 Dec 2026: the stack took the first SET and went silent for
// 30 s while it saved, then sent rlCopyFinished. The save must be waited
// out, not retried with the other forms.
func TestAnUnansweredSetOnASilentStackIsWaitedOutNotRetried(t *testing.T) {
	f := &fakeSwitch{setErrs: []error{timedOut}, trapAt: 30 * time.Second,
		getErr: func(at time.Duration) error {
			if at < 30*time.Second {
				return timedOut
			}
			return errors.New("NoSuchInstance")
		}}
	form, err := f.starter().start(684, nil)
	if err != nil || form != "single-PDU createAndGo" || f.sets != 1 {
		t.Fatalf("form %q err %v sets %d", form, err, f.sets)
	}
}

func TestAnUnansweredSetWithTheRowThereStarted(t *testing.T) {
	f := &fakeSwitch{setErrs: []error{timedOut}, getErr: func(time.Duration) error { return nil }}
	if form, err := f.starter().start(1, nil); err != nil || form != "single-PDU createAndGo" || f.sets != 1 {
		t.Fatalf("form %q err %v sets %d", form, err, f.sets)
	}
}

// A SET lost on the way: the switch answers at once, no row, no trap. The
// next form is tried.
func TestAnUnansweredSetTheSwitchNeverTookTriesTheNextForm(t *testing.T) {
	f := &fakeSwitch{setErrs: []error{timedOut}}
	form, err := f.starter().start(1, nil)
	if err != nil || form != "createAndGo then populate" {
		t.Fatalf("form %q err %v", form, err)
	}
}

func TestASwitchSilentToTheEndIsTakenToBeCopying(t *testing.T) {
	f := &fakeSwitch{setErrs: []error{timedOut}, getErr: func(time.Duration) error { return timedOut }}
	if form, err := f.starter().start(1, nil); err != nil || form != "single-PDU createAndGo" || f.sets != 1 || f.clock < 3*time.Minute {
		t.Fatalf("form %q err %v sets %d clock %v", form, err, f.sets, f.clock)
	}
}

// The save's own flag says done while the switch still has no row to show.
func TestDoneDecidesAnUnansweredSet(t *testing.T) {
	f := &fakeSwitch{setErrs: []error{timedOut}}
	st := f.starter()
	yes := true
	st.done = func() *bool { return &yes }
	if form, err := st.start(1, nil); err != nil || form != "single-PDU createAndGo" || f.sets != 1 {
		t.Fatalf("form %q err %v sets %d", form, err, f.sets)
	}
}

// "The copy utility is being used by NMS": the same form again once the
// other copy is done, never the next form.
func TestABusyCopyUtilityIsWaitedFor(t *testing.T) {
	f := &fakeSwitch{setErrs: []error{busy, busy, busy}}
	form, err := f.starter().start(1, nil)
	if err != nil || form != "single-PDU createAndGo" || f.sets != 4 || f.clock != 9*time.Second {
		t.Fatalf("form %q err %v sets %d clock %v", form, err, f.sets, f.clock)
	}
}

func TestABusyCopyUtilityGivesUpAsBusyNotReadOnly(t *testing.T) {
	errs := make([]error, 100)
	for i := range errs {
		errs[i] = busy
	}
	f := &fakeSwitch{setErrs: errs}
	_, err := f.starter().start(1, nil)
	if !isBusy(err) || f.clock < 2*time.Minute {
		t.Fatalf("err %v clock %v", err, f.clock)
	}
	msg := refusal(err).Error()
	if strings.Contains(msg, "read-only") || !strings.Contains(msg, "busy with another copy") {
		t.Fatal(msg)
	}
}

func TestOnlyAnAccessRefusalBlamesTheCredentials(t *testing.T) {
	if m := refusal(noAccess).Error(); !strings.Contains(m, "read-only") {
		t.Fatal(m)
	}
	if m := refusal(errors.New("InconsistentValue: x The switch says: “Incompleteness error”")).Error(); strings.Contains(m, "read-only") {
		t.Fatal(m)
	}
	if m := refusal(timedOut).Error(); !strings.Contains(m, "did not answer") {
		t.Fatal(m)
	}
}

func TestEveryFormRefusedReturnsTheLastRefusal(t *testing.T) {
	f := &fakeSwitch{setErrs: []error{noAccess, noAccess, noAccess}}
	st := f.starter()
	if _, err := st.start(1, nil); err != noAccess || f.sets != 3 {
		t.Fatalf("err %v sets %d", err, f.sets)
	}
	f = &fakeSwitch{setErrs: []error{noAccess}}
	st = f.starter()
	st.single = true
	if _, err := st.start(1, nil); err != noAccess || f.sets != 1 {
		t.Fatalf("single: err %v sets %d", err, f.sets)
	}
}

// One copy per switch at a time: a second waits for the first.
func TestOneCopyPerSwitchAtATime(t *testing.T) {
	rel, err := claim("192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	other, err := claim("192.0.2.2")
	if err != nil {
		t.Fatal(err)
	}
	other()
	got := make(chan time.Time, 1)
	go func() {
		r2, err := claim("192.0.2.1")
		if err == nil {
			got <- time.Now()
			r2()
		}
	}()
	time.Sleep(100 * time.Millisecond)
	freed := time.Now()
	rel()
	rel() // twice is harmless
	select {
	case at := <-got:
		if at.Before(freed) {
			t.Fatal("the second copy did not wait")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the second copy never started")
	}
	old := slotWait
	slotWait = 50 * time.Millisecond
	defer func() { slotWait = old }()
	r3, _ := claim("192.0.2.3")
	defer r3()
	if _, err := claim("192.0.2.3"); err == nil || !strings.Contains(err.Error(), "still running") {
		t.Fatal(err)
	}
}

// The save's flag decides; a trap (one per unit on a stack) only says to look.
func TestAwaitTheTrapAloneDoesNotSaveWhenTheFlagSaysNo(t *testing.T) {
	trap := make(chan struct{})
	close(trap)
	no := false
	d := AwaitCopyCompletion(AwaitOpts{Saved: func() *bool { return &no }, Trap: trap, Ceiling: time.Second, Poll: 10 * time.Millisecond, TrapGrace: 100 * time.Millisecond})
	if d.Finished {
		t.Fatalf("%+v", d)
	}
	n := 0
	yes := true
	d = AwaitCopyCompletion(AwaitOpts{Saved: func() *bool {
		n++
		if n > 3 {
			return &yes
		}
		return &no
	}, Trap: trap, Ceiling: time.Second, Poll: 10 * time.Millisecond})
	if !d.Finished || d.Via != "predicate" {
		t.Fatalf("%+v", d)
	}
}

// A switch that sent the trap and never answers the flag after (still
// silent) is taken at its word.
func TestAwaitATrapFromASilentSwitchCounts(t *testing.T) {
	trap := make(chan struct{})
	close(trap)
	d := AwaitCopyCompletion(AwaitOpts{Saved: func() *bool { return nil }, Trap: trap, Ceiling: 100 * time.Millisecond, Poll: 10 * time.Millisecond})
	if !d.Finished || d.Via != "trap" {
		t.Fatalf("%+v", d)
	}
	d = AwaitCopyCompletion(AwaitOpts{Saved: func() *bool { return nil }, Ceiling: 50 * time.Millisecond, Poll: 10 * time.Millisecond})
	if d.Finished {
		t.Fatalf("no trap, no flag: %+v", d)
	}
}

// The lab run of 10 Dec 2026: the stack went silent, answered with the row
// already gone, and read "not saved" for a while before "saved".
func TestASaveThatReadsDoneLateStillCounts(t *testing.T) {
	f := &fakeSwitch{setErrs: []error{timedOut}}
	st := f.starter()
	st.done = func() *bool {
		v := f.clock >= 12*time.Second
		return &v
	}
	if form, err := st.start(1, nil); err != nil || form != "single-PDU createAndGo" || f.sets != 1 {
		t.Fatalf("form %q err %v sets %d", form, err, f.sets)
	}
	f = &fakeSwitch{setErrs: []error{timedOut}}
	st = f.starter()
	no := false
	st.done = func() *bool { return &no }
	if form, err := st.start(1, nil); err != nil || form != "createAndGo then populate" || f.clock < 20*time.Second {
		t.Fatalf("never done: form %q err %v clock %v", form, err, f.clock)
	}
}
