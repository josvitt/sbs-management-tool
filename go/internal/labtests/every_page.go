package labtests

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/pagewalk"
)

// Every page in the side menu, opened in a browser on the app reading the
// live switch: no panel fails to draw and the page throws nothing. The
// browser tests walk the recording of .253 the same way
// (e2e/every_page_test.go); this walks what the switch answers today.
// Opening pages only reads, so the switch's settings read as before.
// Needs Chrome on the PC (SBS_CHROME, else one on the PATH).
func init() {
	register(Test{Name: "every-page", Minutes: 25, Run: runEveryPage})
}

func runEveryPage(k *labkit.Kit, a Args) int {
	saved := vendor + ".1.13.0"
	spec := labkit.Spec{Objects: []string{saved}}
	before, code, ok := start(k, spec)
	if !ok {
		return code
	}
	err := func() error {
		if err := k.SaveSwitch(3600); err != nil {
			return err
		}
		t0 := time.Now()
		if err := k.WaitForSnapshot(5 * time.Minute); err != nil {
			return err
		}
		k.Sayf("  the app read the switch in %s", time.Since(t0).Round(time.Second))
		browser, stop, err := pagewalk.Browser()
		if err != nil {
			return err
		}
		defer stop()
		ctx, cancel := chromedp.NewContext(browser)
		defer cancel()
		// The tab lives as long as the context of its first run: make it
		// here, with no timeout, or it closes when run's timeout ends.
		if err := chromedp.Run(ctx); err != nil {
			return err
		}
		base, _ := url.Parse(k.Base)
		run := func(actions ...chromedp.Action) error {
			c, cc := context.WithTimeout(ctx, time.Minute)
			defer cc()
			return chromedp.Run(c, actions...)
		}
		if err := run(network.Enable(), chromedp.EmulateViewport(1400, 900),
			network.SetCookie(dashkey.CookieName(k.Key), k.Key).WithURL(base.String()+"/").WithHTTPOnly(true).
				WithSameSite(network.CookieSameSiteStrict),
			chromedp.Navigate(k.Base+"/"),
			chromedp.WaitVisible(`nav[aria-label="Sections"] button`, chromedp.ByQuery)); err != nil {
			return fmt.Errorf("the app's page did not open: %w", err)
		}
		// The page's own first reads of the switch.
		time.Sleep(5 * time.Second)
		r, err := pagewalk.Walk(ctx, 2500*time.Millisecond, func(i, n int, name string) {
			if i%25 == 0 {
				k.Sayf("  page %d of %d: %s", i+1, n, name)
			}
		})
		if err != nil {
			return err
		}
		k.Check("the side menu lists the whole app", len(r.Pages) >= 200, fmt.Sprintf("%d pages", len(r.Pages)))
		k.Check("every page draws without an error", len(r.Failed) == 0, k.Hide(strings.Join(r.Failed, " | ")))
		for _, f := range r.Failed {
			k.Say("  FAILED " + k.Hide(trunc(f, 300)))
		}
		return nil
	}()
	if err != nil {
		k.Check("the walk ran", false, k.Hide(err.Error()))
	}
	after, _ := k.Snapshot(spec)
	return finishRestored(k, labkit.Differences(before, after))
}
