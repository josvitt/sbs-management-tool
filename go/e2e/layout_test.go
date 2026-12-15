package e2e

import (
	"strings"
	"testing"
	"time"
)

// The frame every switch page is built on (docs/GUI-PAGES.md), checked on
// every Configure page the section list offers: within a part of a card
// (from one sub-heading to the next), the switch-wide settings come first
// and the table second, and every number box in a setting row says its
// range, as "(Range: 5 - 32768, Default: 30)" beside it.
func TestEveryConfigurePageSettingsFirstAndRanges(t *testing.T) {
	p := open(t)
	var keys []string
	// Open every folder of the Configure part of the section list, then
	// read the pages it lists.
	if err := p.eval(`(async () => {
		// The list is drawn again on each click, so it is looked up each time.
		const group = () => [...document.querySelectorAll('nav.rail .rail-group')].find((g) => g.querySelector('h2').textContent === 'Configure');
		for (let i = 0; i < 40; i++) {
			const shut = group().querySelector('.rail-item[aria-expanded="false"]');
			if (!shut) break;
			shut.click();
			await new Promise((r) => setTimeout(r, 30));
		}
		return [...group().querySelectorAll('.rail-item[data-page]')].map((b) => b.dataset.page);
	})()`, &keys); err != nil {
		t.Fatal(err)
	}
	if len(keys) < 20 {
		t.Fatalf("the section list offers only %d Configure pages: %v", len(keys), keys)
	}
	for _, key := range keys {
		var shown bool
		if err := p.eval(`(() => { const b = document.querySelector('nav.rail .rail-item[data-page="`+key+`"]'); if (b) b.click(); return !!b; })()`, &shown); err != nil || !shown {
			t.Fatalf("page %s is not in the section list (%v)", key, err)
		}
		// Let the page's cards read and paint, then check them; a card still
		// reading is looked at again until it has painted.
		p.Eventually(20*time.Second, func() {
			var bad []string
			if err := p.eval(`(() => {
				const out = [];
				const cards = [...document.querySelectorAll('section.panel.card')].filter((c) => c.offsetParent);
				for (const c of cards) if (/^(Reading|Loading|Waiting)/.test((c.querySelector('.panel-body') || c).textContent.trim())) return ['still reading'];
				for (const c of cards) {
					const title = (c.querySelector('h3') || {}).textContent || c.id;
					let part = '', table = false;
					for (const n of c.querySelectorAll('.sub-head, table')) {
						if (!n.offsetParent) continue;
						if (n.classList.contains('sub-head')) { part = n.querySelector('strong').textContent; table = false; continue; }
						if (n.closest('table') !== n) continue;
						if (!n.classList.contains('set-table')) { table = true; continue; }
						if (table) out.push(title + (part ? ' > ' + part : '') + ': settings under a table');
					}
					for (const box of c.querySelectorAll('.set-table input[type="number"]')) {
						if (!box.offsetParent) continue;
						const ctl = box.closest('.set-ctl');
						if (!ctl || !ctl.querySelector('.set-hint')) out.push(title + ': ' + (box.getAttribute('aria-label') || 'a number box') + ' has no range');
					}
				}
				return out;
			})()`, &bad); err != nil {
				p.fail("%v", err)
			}
			if len(bad) > 0 {
				p.fail("page %s: %s", key, strings.Join(bad, "; "))
			}
		})
	}
}
