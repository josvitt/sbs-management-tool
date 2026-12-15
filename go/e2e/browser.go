// Package e2e is the browser tests: the real app (internal/testapp, the Go
// server with a recorded switch behind it) in Chromium, driven over the
// DevTools protocol (chromedp, pure Go). This file is the small driver the
// tests use: locators that find elements by role and accessible name, by
// text or by CSS, actions that click and type as a person
// would, and assertions that wait until they hold.
package e2e

import (
	"context"
	_ "embed"
	b64 "encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/josvitt/sbs-management-tool/go/internal/dashkey"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

//go:embed locate.js
var locateJS string

// Timeout is how long an assertion or an action waits by default.
const Timeout = 10 * time.Second

// Re is a JavaScript regular expression, for a name or a text.
type Re struct{ Source, Flags string }

// R is a regular expression (JavaScript syntax).
func R(source string) Re { return Re{Source: source} }

// RI is a case-insensitive regular expression.
func RI(source string) Re { return Re{Source: source, Flags: "i"} }

// textSpec is a string (a case-insensitive substring unless exact) or a Re.
func textSpec(v any, exact bool) map[string]any {
	switch x := v.(type) {
	case Re:
		return map[string]any{"re": map[string]string{"source": x.Source, "flags": x.Flags}}
	case string:
		return map[string]any{"text": x, "exact": exact}
	}
	panic(fmt.Sprintf("a text is a string or an e2e.Re, not %T", v))
}

func show(v any) string {
	if r, ok := v.(Re); ok {
		return "/" + r.Source + "/" + r.Flags
	}
	return fmt.Sprintf("%q", v)
}

// Opt narrows a locator.
type Opt func(*opts)

type opts struct {
	name      any
	exact     bool
	level     int
	hasText   any
	hasNot    any
	has       *Locator
	hasNotLoc *Locator
	hidden    bool
}

// Name is the accessible name (a string, a substring unless Exact, or a Re).
func Name(v any) Opt { return func(o *opts) { o.name = v } }

// Exact makes a string name or text match whole and case-sensitively.
func Exact() Opt { return func(o *opts) { o.exact = true } }

// Level is a heading's level.
func Level(n int) Opt { return func(o *opts) { o.level = n } }

// HasText keeps elements whose text holds v (Filter).
func HasText(v any) Opt { return func(o *opts) { o.hasText = v } }

// HasNotText keeps elements whose text does not hold v (Filter).
func HasNotText(v any) Opt { return func(o *opts) { o.hasNot = v } }

// Has keeps elements that hold a match of l, a locator from the page (Filter).
func Has(l Locator) Opt { return func(o *opts) { o.has = &l } }

// HasNot keeps elements that hold no match of l (Filter).
func HasNot(l Locator) Opt { return func(o *opts) { o.hasNotLoc = &l } }

// IncludeHidden finds elements hidden from assistive technology too.
func IncludeHidden() Opt { return func(o *opts) { o.hidden = true } }

func collect(list []Opt) opts {
	var o opts
	for _, f := range list {
		f(&o)
	}
	return o
}

// Page is one browser tab on the app.
type Page struct {
	t       testing.TB
	ctx     context.Context
	base    string
	timeout time.Duration
	trying  int

	mu     sync.Mutex
	routes []route
}

// Locator finds elements, lazily: every action and assertion looks again.
type Locator struct {
	p     *Page
	steps []map[string]any
	desc  string
	wait  time.Duration
}

func (p *Page) root() Locator { return Locator{p: p} }

// GetByRole finds elements by ARIA role (and Name, Exact, Level).
func (p *Page) GetByRole(role string, o ...Opt) Locator { return p.root().GetByRole(role, o...) }

// GetByText finds the elements whose own text matches.
func (p *Page) GetByText(v any, o ...Opt) Locator { return p.root().GetByText(v, o...) }

// Locator finds elements by CSS selector.
func (p *Page) Locator(css string, o ...Opt) Locator { return p.root().Locator(css, o...) }

func (l Locator) with(step map[string]any, desc string) Locator {
	steps := append(append([]map[string]any{}, l.steps...), step)
	d := desc
	if l.desc != "" {
		d = l.desc + "." + desc
	}
	return Locator{p: l.p, steps: steps, desc: d, wait: l.wait}
}

// GetByRole finds elements by role inside l's.
func (l Locator) GetByRole(role string, list ...Opt) Locator {
	o := collect(list)
	step := map[string]any{"k": "role", "role": role, "includeHidden": o.hidden}
	desc := "role=" + role
	if o.name != nil {
		n := textSpec(o.name, o.exact)
		step["name"] = n
		desc += " name=" + show(o.name)
	}
	if o.level > 0 {
		step["level"] = o.level
		desc += fmt.Sprintf(" level=%d", o.level)
	}
	l = l.with(step, "getByRole("+desc+")")
	return l.filterWith(o)
}

// GetByText finds elements by text inside l's.
func (l Locator) GetByText(v any, list ...Opt) Locator {
	o := collect(list)
	step := textSpec(v, o.exact)
	step["k"] = "text"
	return l.with(step, "getByText("+show(v)+")")
}

// Locator finds elements by CSS inside l's (".." is the parent).
func (l Locator) Locator(css string, list ...Opt) Locator {
	if css == ".." {
		return l.with(map[string]any{"k": "parent"}, "parent")
	}
	return l.with(map[string]any{"k": "css", "css": css}, "locator("+css+")").filterWith(collect(list))
}

func (l Locator) filterWith(o opts) Locator {
	if o.hasText == nil && o.hasNot == nil && o.has == nil && o.hasNotLoc == nil {
		return l
	}
	step := map[string]any{"k": "filter"}
	var d []string
	if o.hasText != nil {
		step["hasText"] = textSpec(o.hasText, false)
		d = append(d, "hasText="+show(o.hasText))
	}
	if o.hasNot != nil {
		step["hasNotText"] = textSpec(o.hasNot, false)
		d = append(d, "hasNotText="+show(o.hasNot))
	}
	if o.has != nil {
		step["has"] = o.has.steps
		d = append(d, "has="+o.has.desc)
	}
	if o.hasNotLoc != nil {
		step["hasNot"] = o.hasNotLoc.steps
		d = append(d, "hasNot="+o.hasNotLoc.desc)
	}
	return l.with(step, "filter("+strings.Join(d, " ")+")")
}

// Filter keeps the elements that pass HasText, HasNotText, Has or HasNot.
func (l Locator) Filter(o ...Opt) Locator { return l.filterWith(collect(o)) }

// Nth is the n-th match from 0 (negative from the end).
func (l Locator) Nth(n int) Locator {
	return l.with(map[string]any{"k": "nth", "n": n}, fmt.Sprintf("nth(%d)", n))
}

// First is the first match.
func (l Locator) First() Locator { return l.Nth(0) }

// Last is the last match.
func (l Locator) Last() Locator { return l.Nth(-1) }

// Within makes l's actions and assertions wait d instead of the default.
func (l Locator) Within(d time.Duration) Locator { l.wait = d; return l }

func (l Locator) String() string { return l.desc }

// ---- running script in the page ----

func (p *Page) eval(expr string, out any) error {
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	return chromedp.Run(ctx, chromedp.Evaluate(locateJS+";"+expr, out, func(e *runtime.EvaluateParams) *runtime.EvaluateParams {
		return e.WithAwaitPromise(true)
	}))
}

func jsArg(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

type state struct {
	Count    int               `json:"count"`
	Visible  bool              `json:"visible"`
	Text     string            `json:"text"`
	Value    string            `json:"value"`
	Checked  bool              `json:"checked"`
	Disabled bool              `json:"disabled"`
	Focused  bool              `json:"focused"`
	Class    string            `json:"class"`
	Name     string            `json:"name"`
	Attrs    map[string]string `json:"attrs"`
	Found    []string          `json:"found"`
}

// state is what the page holds for l now: how many match, and the one
// match's properties when there is exactly one.
func (l Locator) state() (state, error) {
	var s state
	err := l.p.eval(`(() => {
		const els = __sbs.resolve(`+jsArg(l.steps)+`);
		const out = { count: els.length, found: els.slice(0, 5).map(__sbs.describe) };
		if (els.length !== 1) return out;
		const el = els[0];
		out.visible = __sbs.visible(el);
		out.text = __sbs.norm(el.textContent);
		out.value = 'value' in el ? String(el.value) : '';
		out.checked = !!el.checked || el.getAttribute('aria-checked') === 'true';
		out.disabled = !!el.disabled || el.getAttribute('aria-disabled') === 'true' || !!el.closest('fieldset[disabled]');
		out.focused = document.activeElement === el;
		out.class = el.getAttribute('class') || '';
		out.name = __sbs.name(el);
		out.attrs = {};
		for (const a of el.attributes) out.attrs[a.name] = a.value;
		return out;
	})()`, &s)
	return s, err
}

// ---- failing ----

type retry struct{ msg string }

func (p *Page) fail(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if p.trying > 0 {
		panic(retry{msg})
	}
	p.t.Helper()
	p.t.Fatal(msg)
}

// Eventually runs fn until it passes (every assertion in it holding), up
// to timeout: for a check that needs an action repeated, such as opening a
// popup again until it shows a value the server has read back.
func (p *Page) Eventually(timeout time.Duration, fn func()) {
	p.t.Helper()
	end := time.Now().Add(timeout)
	last := ""
	for {
		ok := func() (ok bool) {
			p.trying++
			defer func() {
				p.trying--
				if r := recover(); r != nil {
					rt, isRetry := r.(retry)
					if !isRetry {
						panic(r)
					}
					last = rt.msg
					ok = false
				}
			}()
			fn()
			return true
		}()
		if ok {
			return
		}
		if time.Now().After(end) {
			p.t.Fatalf("did not pass in %v: %s", timeout, last)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (l Locator) timeout() time.Duration {
	if l.wait > 0 {
		return l.wait
	}
	return l.p.timeout
}

// until polls l's state until ok says it holds, or fails with what it saw.
func (l Locator) until(what string, ok func(state) bool) {
	l.p.t.Helper()
	end := time.Now().Add(l.timeout())
	var s state
	var err error
	for {
		s, err = l.state()
		if err == nil && ok(s) {
			return
		}
		if time.Now().After(end) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		l.p.fail("%s: %s: %v", l.desc, what, err)
		return
	}
	got := fmt.Sprintf("%d match", s.Count)
	if s.Count == 1 {
		got = fmt.Sprintf("visible=%v text=%.120q value=%q checked=%v class=%q", s.Visible, s.Text, s.Value, s.Checked, s.Class)
	} else if s.Count > 1 {
		got = fmt.Sprintf("%d matches: %s", s.Count, strings.Join(s.Found, ", "))
	}
	l.p.fail("%s: expected %s, got %s", l.desc, what, got)
}

// ---- assertions ----

// ToBeVisible: exactly one match, and it is visible.
func (l Locator) ToBeVisible() {
	l.p.t.Helper()
	l.until("to be visible", func(s state) bool { return s.Count == 1 && s.Visible })
}

// ToBeHidden: no match, or one that is not visible.
func (l Locator) ToBeHidden() {
	l.p.t.Helper()
	l.until("to be hidden", func(s state) bool { return s.Count == 0 || (s.Count == 1 && !s.Visible) })
}

// ToHaveCount: n matches.
func (l Locator) ToHaveCount(n int) {
	l.p.t.Helper()
	l.until(fmt.Sprintf("%d matches", n), func(s state) bool { return s.Count == n })
}

func textMatches(v any, got string, whole bool) bool {
	switch x := v.(type) {
	case Re:
		src := x.Source
		if strings.Contains(x.Flags, "i") {
			src = "(?i)" + src
		}
		re, err := regexp.Compile(src)
		return err == nil && re.MatchString(got)
	case string:
		want := strings.Join(strings.Fields(x), " ")
		if whole {
			return got == want
		}
		return strings.Contains(got, want)
	}
	return false
}

// ToContainText: the one match's text holds v.
func (l Locator) ToContainText(v any) {
	l.p.t.Helper()
	l.until("text containing "+show(v), func(s state) bool { return s.Count == 1 && textMatches(v, s.Text, false) })
}

// NotToContainText: the one match's text does not hold v.
func (l Locator) NotToContainText(v any) {
	l.p.t.Helper()
	l.until("text without "+show(v), func(s state) bool { return s.Count == 1 && !textMatches(v, s.Text, false) })
}

// ToHaveText: the one match's text is v (a Re: matches it).
func (l Locator) ToHaveText(v any) {
	l.p.t.Helper()
	l.until("text "+show(v), func(s state) bool { return s.Count == 1 && textMatches(v, s.Text, true) })
}

// ToHaveValue: the one match's value is v (a string, or a Re it matches).
func (l Locator) ToHaveValue(v any) {
	l.p.t.Helper()
	l.until("value "+show(v), func(s state) bool {
		if str, ok := v.(string); ok {
			return s.Count == 1 && s.Value == str
		}
		return s.Count == 1 && textMatches(v, s.Value, false)
	})
}

// ToBeChecked: the one match is checked.
func (l Locator) ToBeChecked() {
	l.p.t.Helper()
	l.until("to be checked", func(s state) bool { return s.Count == 1 && s.Checked })
}

// NotToBeChecked: the one match is not checked.
func (l Locator) NotToBeChecked() {
	l.p.t.Helper()
	l.until("not to be checked", func(s state) bool { return s.Count == 1 && !s.Checked })
}

// ToBeDisabled: the one match is disabled.
func (l Locator) ToBeDisabled() {
	l.p.t.Helper()
	l.until("to be disabled", func(s state) bool { return s.Count == 1 && s.Disabled })
}

// ToBeEnabled: the one match is not disabled.
func (l Locator) ToBeEnabled() {
	l.p.t.Helper()
	l.until("to be enabled", func(s state) bool { return s.Count == 1 && !s.Disabled })
}

// ToBeFocused: the one match has the focus.
func (l Locator) ToBeFocused() {
	l.p.t.Helper()
	l.until("to be focused", func(s state) bool { return s.Count == 1 && s.Focused })
}

// ToHaveClass: the one match's class attribute matches re.
func (l Locator) ToHaveClass(re Re) {
	l.p.t.Helper()
	l.until("class "+show(re), func(s state) bool { return s.Count == 1 && textMatches(re, s.Class, false) })
}

// ToHaveAttribute: the one match's attribute is v (a string, or a Re).
func (l Locator) ToHaveAttribute(name string, v any) {
	l.p.t.Helper()
	l.until("attribute "+name+"="+show(v), func(s state) bool {
		a, ok := s.Attrs[name]
		return s.Count == 1 && ok && textMatches(v, a, true)
	})
}

// ToHaveAccessibleName: the one match's accessible name is v.
func (l Locator) ToHaveAccessibleName(v any) {
	l.p.t.Helper()
	l.until("accessible name "+show(v), func(s state) bool { return s.Count == 1 && textMatches(v, s.Name, true) })
}

// ---- reading ----

// Count is how many match now.
func (l Locator) Count() int {
	l.p.t.Helper()
	s, err := l.state()
	if err != nil {
		l.p.fail("%s: %v", l.desc, err)
	}
	return s.Count
}

// All is a locator for each match now.
func (l Locator) All() []Locator {
	l.p.t.Helper()
	n := l.Count()
	out := make([]Locator, n)
	for i := range out {
		out[i] = l.Nth(i)
	}
	return out
}

// Box is an element's place on the page, in CSS pixels.
type Box struct{ X, Y, Width, Height float64 }

// BoundingBox is the one match's box, once it is visible.
func (l Locator) BoundingBox() Box {
	l.p.t.Helper()
	l.ToBeVisible()
	var b Box
	if err := l.p.eval(`(() => { const r = __sbs.resolve(`+jsArg(l.steps)+`)[0].getBoundingClientRect();
		return { X: r.x + scrollX, Y: r.y + scrollY, Width: r.width, Height: r.height }; })()`, &b); err != nil {
		l.p.fail("%s: %v", l.desc, err)
	}
	return b
}

// Attr is the one match's attribute ("" when it has none).
func (l Locator) Attr(name string) string {
	l.p.t.Helper()
	l.until("one match", func(s state) bool { return s.Count == 1 })
	s, _ := l.state()
	return s.Attrs[name]
}

// TextContent is the one match's text, whitespace folded.
func (l Locator) TextContent() string {
	l.p.t.Helper()
	l.until("one match", func(s state) bool { return s.Count == 1 })
	s, _ := l.state()
	return s.Text
}

// ---- actions ----

// point waits until l is one visible, enabled element that a click at its
// middle would reach, scrolled into view, and gives that point.
func (l Locator) point() (float64, float64) {
	l.p.t.Helper()
	end := time.Now().Add(l.timeout())
	var last struct {
		Count int      `json:"count"`
		Why   string   `json:"why"`
		X     float64  `json:"x"`
		Y     float64  `json:"y"`
		Found []string `json:"found"`
	}
	for {
		err := l.p.eval(`(async () => {
			const els = __sbs.resolve(`+jsArg(l.steps)+`);
			const out = { count: els.length, found: els.slice(0, 5).map(__sbs.describe) };
			if (els.length !== 1) return Object.assign(out, { why: els.length ? 'more than one match' : 'no match' });
			const el = els[0];
			if (!__sbs.visible(el)) return Object.assign(out, { why: 'not visible' });
			if (el.disabled || el.closest('fieldset[disabled]')) return Object.assign(out, { why: 'disabled' });
			el.scrollIntoView({ block: 'center', inline: 'center' });
			const a = el.getBoundingClientRect();
			await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
			const r = el.getBoundingClientRect();
			if (a.x !== r.x || a.y !== r.y || a.width !== r.width || a.height !== r.height) return Object.assign(out, { why: 'still moving' });
			const x = r.x + r.width / 2, y = r.y + r.height / 2;
			const hit = document.elementFromPoint(x, y);
			if (!hit || !(hit === el || el.contains(hit) || (el.tagName === 'LABEL' && el.control === hit) || (hit.tagName === 'LABEL' && hit.control === el))) {
				return Object.assign(out, { why: 'covered by ' + (hit ? __sbs.describe(hit) : 'nothing') });
			}
			return Object.assign(out, { x, y, why: '' });
		})()`, &last)
		if err == nil && last.Why == "" {
			return last.X, last.Y
		}
		if err != nil {
			last.Why = err.Error()
		}
		if time.Now().After(end) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	extra := ""
	if last.Count > 1 {
		extra = ": " + strings.Join(last.Found, ", ")
	}
	l.p.fail("%s: cannot act on it: %s%s", l.desc, last.Why, extra)
	return 0, 0
}

func (p *Page) run(actions ...chromedp.Action) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	if err := chromedp.Run(ctx, actions...); err != nil {
		p.fail("%v", err)
	}
}

// Click clicks the middle of the one match with the mouse.
func (l Locator) Click() {
	l.p.t.Helper()
	x, y := l.point()
	l.p.run(chromedp.MouseClickXY(math.Round(x), math.Round(y)))
}

// Fill focuses the one match and types v in place of what it held.
func (l Locator) Fill(v string) {
	l.p.t.Helper()
	l.point()
	var ok bool
	if err := l.p.eval(`(() => { const el = __sbs.resolve(`+jsArg(l.steps)+`)[0]; el.focus();
		if (typeof el.select === 'function') el.select();
		if (el.value !== '' && `+jsArg(v)+` === '') { el.value = ''; el.dispatchEvent(new Event('input', { bubbles: true })); }
		return document.activeElement === el; })()`, &ok); err != nil || !ok {
		l.p.fail("%s: cannot focus it to fill (%v)", l.desc, err)
	}
	if v != "" {
		l.p.run(chromedp.ActionFunc(func(ctx context.Context) error { return input.InsertText(v).Do(ctx) }))
	}
}

// Check ticks the one match (a checkbox or switch) when it is not ticked.
func (l Locator) Check() {
	l.p.t.Helper()
	if s, err := l.state(); err == nil && s.Count == 1 && s.Checked {
		return
	}
	l.Click()
	l.ToBeChecked()
}

// Uncheck clears the one match when it is ticked.
func (l Locator) Uncheck() {
	l.p.t.Helper()
	if s, err := l.state(); err == nil && s.Count == 1 && !s.Checked {
		return
	}
	l.Click()
	l.NotToBeChecked()
}

// SelectOption picks the option whose value or label is v in the one
// match (a select), as a person picking it would.
func (l Locator) SelectOption(v string) {
	l.p.t.Helper()
	l.point()
	var why string
	if err := l.p.eval(`(() => { const el = __sbs.resolve(`+jsArg(l.steps)+`)[0]; const v = `+jsArg(v)+`;
		if (el.tagName !== 'SELECT') return 'not a select';
		const o = Array.from(el.options).find((x) => x.value === v) || Array.from(el.options).find((x) => __sbs.norm(x.label) === v);
		if (!o) return 'no option ' + v;
		if (o.disabled) return 'option ' + v + ' is disabled';
		el.focus(); el.value = o.value;
		el.dispatchEvent(new Event('input', { bubbles: true }));
		el.dispatchEvent(new Event('change', { bubbles: true }));
		return ''; })()`, &why); err != nil || why != "" {
		l.p.fail("%s: cannot select %q: %s %v", l.desc, v, why, err)
	}
}

var keys = map[string]string{"Enter": kb.Enter, "Escape": kb.Escape, "Tab": kb.Tab, "Backspace": kb.Backspace,
	"ArrowDown": kb.ArrowDown, "ArrowUp": kb.ArrowUp, "ArrowLeft": kb.ArrowLeft, "ArrowRight": kb.ArrowRight}

// Press focuses the one match and presses a key ("Enter", "Escape", ...).
func (l Locator) Press(key string) {
	l.p.t.Helper()
	l.point()
	if err := l.p.eval(`__sbs.resolve(`+jsArg(l.steps)+`)[0].focus()`, nil); err != nil {
		l.p.fail("%s: %v", l.desc, err)
	}
	l.p.Press(key)
}

// Press presses a key, or a chord such as "Control+k", where the focus is.
func (p *Page) Press(key string) {
	p.t.Helper()
	parts := strings.Split(key, "+")
	k := parts[len(parts)-1]
	var mods []input.Modifier
	for _, m := range parts[:len(parts)-1] {
		switch m {
		case "Control":
			mods = append(mods, input.ModifierCtrl)
		case "Shift":
			mods = append(mods, input.ModifierShift)
		case "Alt":
			mods = append(mods, input.ModifierAlt)
		case "Meta":
			mods = append(mods, input.ModifierMeta)
		}
	}
	if named, ok := keys[k]; ok {
		k = named
	}
	p.run(chromedp.KeyEvent(k, chromedp.KeyModifiers(mods...)))
}

// ---- navigation ----

// Goto opens path on the app.
func (p *Page) Goto(path string) {
	p.t.Helper()
	p.run(chromedp.Navigate(p.base + path))
}

// Reload loads the page again.
func (p *Page) Reload() {
	p.t.Helper()
	p.run(chromedp.Reload())
}

// ---- answering requests in place of the server ----

// Reply is what a route answers: a JSON body, or Abort to fail the request
// as a refused connection, or Continue to let it through to the server.
type Reply struct {
	JSON     any
	Status   int
	Abort    bool
	Continue bool
}

type route struct {
	re *regexp.Regexp
	fn func() Reply
}

// Route answers every request whose URL path ends with suffix with fn's
// reply. The newest route for a URL wins.
func (p *Page) Route(suffix string, fn func() Reply) {
	p.t.Helper()
	p.mu.Lock()
	first := len(p.routes) == 0
	p.routes = append([]route{{regexp.MustCompile(regexp.QuoteMeta(suffix) + `(\?|$)`), fn}}, p.routes...)
	p.mu.Unlock()
	if first {
		chromedp.ListenTarget(p.ctx, func(ev any) {
			e, ok := ev.(*fetch.EventRequestPaused)
			if !ok {
				return
			}
			go p.answer(e)
		})
	}
	p.run(fetch.Enable().WithPatterns([]*fetch.RequestPattern{{URLPattern: "*"}}))
}

func (p *Page) answer(e *fetch.EventRequestPaused) {
	p.mu.Lock()
	var fn func() Reply
	for _, r := range p.routes {
		if r.re.MatchString(e.Request.URL) {
			fn = r.fn
			break
		}
	}
	p.mu.Unlock()
	c := chromedp.FromContext(p.ctx)
	ctx := cdp.WithExecutor(p.ctx, c.Target)
	if fn == nil {
		_ = fetch.ContinueRequest(e.RequestID).Do(ctx)
		return
	}
	r := fn()
	switch {
	case r.Continue:
		_ = fetch.ContinueRequest(e.RequestID).Do(ctx)
	case r.Abort:
		_ = fetch.FailRequest(e.RequestID, network.ErrorReasonConnectionRefused).Do(ctx)
	default:
		body, _ := json.Marshal(r.JSON)
		st := r.Status
		if st == 0 {
			st = 200
		}
		_ = fetch.FulfillRequest(e.RequestID, int64(st)).
			WithResponseHeaders([]*fetch.HeaderEntry{{Name: "Content-Type", Value: "application/json"}}).
			WithBody(b64s(body)).Do(ctx)
	}
}

// WaitForResponse runs act and waits until a response whose URL holds
// part arrives.
func (p *Page) WaitForResponse(part string, act func()) {
	p.t.Helper()
	got := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(p.ctx)
	defer cancel()
	chromedp.ListenTarget(ctx, func(ev any) {
		if e, ok := ev.(*network.EventResponseReceived); ok && strings.Contains(e.Response.URL, part) {
			select {
			case got <- struct{}{}:
			default:
			}
		}
	})
	act()
	select {
	case <-got:
	case <-time.After(p.timeout):
		p.fail("no response from %s in %v", part, p.timeout)
	}
}

// ---- the browser ----

var errNoChrome = errors.New("no Chrome: set SBS_CHROME to a Chrome or Chromium program")

// NewBrowser starts headless Chrome (SBS_CHROME, else one on the PATH).
func NewBrowser() (context.Context, func(), error) {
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
		return nil, nil, fmt.Errorf("%w (%v)", errNoChrome, err)
	}
	return bctx, func() { bcancel(); acancel() }, nil
}

// NewPage opens a tab on base for one test, closed when the test ends,
// with the cookie that holds the app's dashboard key (internal/dashkey).
// With no key, the browser's cookies are cleared (the tests run one at a
// time, and the next NewPage sets the cookie again).
func NewPage(t testing.TB, browser context.Context, base, key string) *Page {
	t.Helper()
	ctx, cancel := chromedp.NewContext(browser)
	t.Cleanup(cancel)
	p := &Page{t: t, ctx: ctx, base: base, timeout: Timeout}
	// The tab is made on the first run, with no timeout: it lives as long
	// as that run's context.
	if err := chromedp.Run(ctx); err != nil {
		t.Fatal(err)
	}
	p.run(network.Enable(), chromedp.EmulateViewport(1400, 900), page.Enable())
	if key == "" {
		p.run(network.ClearBrowserCookies())
	} else {
		// The cookie the tray's link leaves (internal/dashkey).
		p.run(network.SetCookie(dashkey.CookieName(key), key).WithURL(base + "/").WithHTTPOnly(true).
			WithSameSite(network.CookieSameSiteStrict))
	}
	return p
}

func b64s(b []byte) string { return b64.StdEncoding.EncodeToString(b) }
