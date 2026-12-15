package labtests

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// stack-save: saving running to startup through the app's route, as the
// page's Save button does, on a stack (Joe's log of 10 Dec 2026: a stack of
// two stops answering while it saves, and the app used to retry, collide
// with its own copy and blame read-only credentials). It
//
//  1. makes running differ from startup (the contact, sysContact);
//  2. saves through POST /api/config/sync, with the page's next fetch of
//     running sent two seconds later, as the page does: the save must
//     succeed, the switch must say startup equals running, and the fetch
//     must wait for the save and then succeed;
//  3. puts the contact back and saves again, the switch saying saved.
//
// It saves the configuration (twice), so it runs only when named. It ends
// with the contact and the saved state as they were: RESTORED OK or NOT
// RESTORED.
func init() {
	register(Test{Name: "stack-save", Minutes: 20, Run: runStackSave,
		NotInAll: "saves running to startup, so it runs only when named"})
}

const savedFlagOID = vendor + ".1.13.0" // rlRunningCDBequalToStartupCDB

func runStackSave(k *labkit.Kit, a Args) int {
	k.RefuseIfAppRunning("")
	units, _ := k.Walk(vendor + ".53.4.1.1") // rlPhdStackUnit
	k.Sayf("The switch has %d unit(s).", len(units))
	cv, err := k.Get(sysContact)
	if !k.Check("read the contact", err == nil && len(cv) == 1, errText(err)) {
		return k.Finish("NOT STARTED", false, "-")
	}
	contact := cv[0].Value
	savedAtStart, _ := k.Num(savedFlagOID)
	k.Sayf("Saved at the start: %v", savedAtStart == 1)
	if err := k.StartApp(); err != nil {
		k.Check("the app started", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}

	shown := len(k.App.Output())
	save := func(label string, withFetch bool) {
		var wg sync.WaitGroup
		var fetch labkit.Reply
		var fetchTook time.Duration
		if withFetch {
			wg.Add(1)
			go func() {
				defer wg.Done()
				time.Sleep(2 * time.Second)
				t0 := time.Now()
				fetch = k.Post("/api/config/fetch", labkit.M{"kind": "running"})
				fetchTook = time.Since(t0)
			}()
		}
		t0 := time.Now()
		r := k.Post("/api/config/sync", labkit.M{"from": "running", "to": "startup"})
		took := time.Since(t0)
		k.Sayf("  %s: %.1f s, shape %q, method %q, via %q, state %q", label, took.Seconds(),
			labkit.Str(r.M["shape"]), labkit.Str(r.M["method"]), labkit.Str(r.M["via"]), labkit.Str(r.M["state"]))
		// The app's own account of the copies (no credentials in these lines).
		out := k.App.Output()
		for _, l := range strings.Split(out[shown:], "\n") {
			if strings.Contains(l, "[config]") {
				k.Say("    app: " + strings.TrimSpace(l))
			}
		}
		shown = len(out)
		k.Check(label+": the app says saved", r.HTTPOK && r.Error() == "", r.Error())
		k.Check(label+": no read-only blame", !strings.Contains(r.Error(), "read-only"), r.Error())
		n, ok := k.Num(savedFlagOID)
		k.Check(label+": the switch says startup equals running", ok && n == 1, fmt.Sprint(n))
		if withFetch {
			wg.Wait()
			k.Sayf("  the fetch sent during the save took %.1f s", fetchTook.Seconds())
			k.Check(label+": the fetch sent during the save succeeds", fetch.HTTPOK && fetch.Error() == "" && labkit.Str(fetch.M["text"]) != "", fetch.Error())
		}
	}

	k.Section("1. Running made different from startup", func() error {
		mark := "stack-save " + time.Now().UTC().Format("150405")
		if err := k.Set(snmpx.SetVB{OID: sysContact, Type: 4, Value: mark}); err != nil {
			return err
		}
		time.Sleep(2 * time.Second)
		n, ok := k.Num(savedFlagOID)
		k.Check("the switch says unsaved", ok && n != 1, fmt.Sprint(n))
		return nil
	})
	k.Section("2. Save, with a fetch sent during it", func() error {
		save("save", true)
		return nil
	})
	k.Section("3. The contact put back and saved again", func() error {
		if err := k.Set(snmpx.SetVB{OID: sysContact, Type: 4, Value: contact}); err != nil {
			return err
		}
		time.Sleep(2 * time.Second)
		save("save again", false)
		return nil
	})
	k.Stop()

	cv, err = k.Get(sysContact)
	backContact := err == nil && len(cv) == 1 && fmt.Sprint(cv[0].Value) == fmt.Sprint(contact)
	n, _ := k.Num(savedFlagOID)
	var final []string
	if !backContact {
		final = append(final, "the contact")
	}
	if savedAtStart == 1 && n != 1 {
		final = append(final, "the saved state")
	}
	ok := k.Restored(final)
	closing := "RESTORED OK"
	if !ok {
		closing = "NOT RESTORED"
	}
	return k.Finish(closing, ok, "Saved running to startup twice; the contact is as it was.")
}
