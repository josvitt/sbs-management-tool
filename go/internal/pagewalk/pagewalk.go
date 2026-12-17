// Package pagewalk opens every page in the app's side menu, one after
// another, in a browser already showing the app, and lists the pages that
// failed to draw: a panel that threw while it painted ("Could not render
// this panel: ...") or an error the page did not catch. The browser tests
// walk the recording of .253 with it (e2e/every_page_test.go); the lab
// test every-page walks a live switch with it.
//
// It only clicks menu entries, which read and never write.
package pagewalk

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// Result is one walk: every page opened, by its menu name, and each
// failure as "<page>: <what it said>".
type Result struct {
	Pages  []string
	Failed []string
}

// Catch starts collecting the errors the page does not catch itself. Call
// it once the app has loaded, before Walk.
const catchJS = `(() => { if (window.__pageErrors) return true; window.__pageErrors = [];
	window.addEventListener('error', (e) => window.__pageErrors.push(String(e.message)));
	window.addEventListener('unhandledrejection', (e) => window.__pageErrors.push(String(e.reason && e.reason.message || e.reason)));
	return true; })()`

// leavesJS opens every folder of the menu (folders hold folders) and
// returns the pages: the menu's buttons that are not folders.
const leavesJS = `(() => {
	const nav = document.querySelector('nav[aria-label="Sections"]');
	if (!nav) return [];
	for (let i = 0; i < 20; i++) {
		const shut = [...nav.querySelectorAll('button[aria-expanded="false"]')];
		if (!shut.length) break;
		shut.forEach((b) => b.click());
	}
	return [...nav.querySelectorAll('button:not([aria-expanded])')];
})()`

func eval(ctx context.Context, expr string, out any) error {
	c, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	return chromedp.Run(c, chromedp.Evaluate(expr, out, func(e *runtime.EvaluateParams) *runtime.EvaluateParams {
		return e.WithAwaitPromise(true)
	}))
}

// Walk opens each page and waits settle for it to paint and for the reads
// it asks for to come back and repaint, then looks for failures. progress,
// when set, is told each page as it opens.
func Walk(ctx context.Context, settle time.Duration, progress func(i, n int, name string)) (Result, error) {
	var r Result
	if err := eval(ctx, catchJS, nil); err != nil {
		return r, err
	}
	if err := eval(ctx, leavesJS+`.map((b) => b.textContent.trim())`, &r.Pages); err != nil {
		return r, err
	}
	if len(r.Pages) == 0 {
		return r, fmt.Errorf("the side menu lists no pages")
	}
	for i, name := range r.Pages {
		if progress != nil {
			progress(i, len(r.Pages), name)
		}
		var errs []string
		err := eval(ctx, fmt.Sprintf(`(async () => {
			const b = %s[%d];
			if (!b) return ['the menu entry is gone'];
			b.click();
			await new Promise((r) => setTimeout(r, %d));
			const errs = [...document.querySelectorAll('.panel-err')]
				.filter((e) => e.offsetParent !== null && /Could not render/.test(e.textContent))
				.map((e) => e.textContent.trim());
			errs.push(...window.__pageErrors.splice(0));
			return errs;
		})()`, leavesJS, i, settle.Milliseconds()), &errs)
		if err != nil {
			return r, fmt.Errorf("%s: %w", name, err)
		}
		for _, e := range errs {
			r.Failed = append(r.Failed, name+": "+e)
		}
	}
	return r, nil
}

// Browser starts headless Chrome (SBS_CHROME, else one on the PATH).
func Browser() (context.Context, func(), error) {
	o := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	o = append(o, chromedp.NoSandbox, chromedp.WindowSize(1400, 900), chromedp.Flag("lang", "en-US"))
	if c := os.Getenv("SBS_CHROME"); c != "" {
		o = append(o, chromedp.ExecPath(c))
	}
	actx, acancel := chromedp.NewExecAllocator(context.Background(), o...)
	bctx, bcancel := chromedp.NewContext(actx)
	if err := chromedp.Run(bctx); err != nil {
		bcancel()
		acancel()
		return nil, nil, fmt.Errorf("no Chrome: set SBS_CHROME to a Chrome or Chromium program (%v)", err)
	}
	return bctx, func() { bcancel(); acancel() }, nil
}
