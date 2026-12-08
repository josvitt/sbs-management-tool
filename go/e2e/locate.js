// The browser tests' locator engine (browser.go): finds elements the way a
// person names them, by role and accessible name, by text, or by CSS, as
// a chain of steps. A small part of WAI-ARIA's roles and of the accessible
// name computation (accname 1.2): what the app's pages use.
(() => {
  if (window.__sbs) return;
  const norm = (s) => String(s == null ? '' : s).replace(/[\s ]+/g, ' ').trim();

  function hiddenForAria(el) {
    for (let e = el; e && e.nodeType === 1; e = e.parentElement) {
      if (e.getAttribute('aria-hidden') === 'true') return true;
      if (e.hidden && e.tagName !== 'DETAILS') return true;
    }
    if (!el.isConnected) return true;
    // An option has no box of its own: it shows as its list does.
    if (el.tagName === 'OPTION' || el.tagName === 'OPTGROUP') {
      const sel = el.closest('select, datalist');
      if (sel) return sel.tagName === 'DATALIST' || hiddenForAria(sel);
    }
    const st = getComputedStyle(el);
    if (st.visibility === 'hidden' || st.visibility === 'collapse') return true;
    if (typeof el.checkVisibility === 'function' && !el.checkVisibility()) {
      // display: contents has no box but its children show.
      return st.display !== 'contents';
    }
    return false;
  }

  function visible(el) {
    if (!el.isConnected) return false;
    const st = getComputedStyle(el);
    if (st.visibility !== 'visible') return false;
    if (st.display === 'contents') {
      for (const c of el.children) if (visible(c)) return true;
      return false;
    }
    const r = el.getBoundingClientRect();
    if (!(r.width > 0 && r.height > 0)) return false;
    if (typeof el.checkVisibility === 'function' && !el.checkVisibility()) return false;
    return true;
  }

  const inputRoles = { button: 'button', submit: 'button', reset: 'button', image: 'button', checkbox: 'checkbox',
    radio: 'radio', range: 'slider', number: 'spinbutton', search: 'searchbox', email: 'textbox', tel: 'textbox',
    text: 'textbox', url: 'textbox', password: 'textbox', '': 'textbox' };

  function role(el) {
    const explicit = (el.getAttribute('role') || '').trim().split(/\s+/)[0];
    if (explicit && explicit !== 'none' && explicit !== 'presentation') return explicit;
    if (explicit) return null;
    const t = el.tagName.toLowerCase();
    switch (t) {
      case 'a': case 'area': return el.hasAttribute('href') ? 'link' : null;
      case 'button': return 'button';
      case 'input': {
        const type = (el.getAttribute('type') || '').toLowerCase();
        if (type === 'hidden') return null;
        if ((type === '' || ['text', 'search', 'tel', 'url', 'email'].includes(type)) && el.hasAttribute('list')) return 'combobox';
        return inputRoles[type] || 'textbox';
      }
      case 'textarea': return 'textbox';
      case 'select': return el.multiple || el.size > 1 ? 'listbox' : 'combobox';
      case 'option': return 'option';
      case 'optgroup': return 'group';
      case 'h1': case 'h2': case 'h3': case 'h4': case 'h5': case 'h6': return 'heading';
      case 'dialog': return 'dialog';
      case 'table': return 'table';
      case 'tr': return 'row';
      case 'td': return el.closest('table') && el.closest('table').getAttribute('role') === 'grid' ? 'gridcell' : 'cell';
      case 'th': return el.getAttribute('scope') === 'row' ? 'rowheader' : 'columnheader';
      case 'thead': case 'tbody': case 'tfoot': return 'rowgroup';
      case 'nav': return 'navigation';
      case 'main': return 'main';
      case 'aside': return 'complementary';
      case 'header': return el.closest('article,aside,main,nav,section') ? null : 'banner';
      case 'footer': return el.closest('article,aside,main,nav,section') ? null : 'contentinfo';
      case 'section': return el.hasAttribute('aria-label') || el.hasAttribute('aria-labelledby') ? 'region' : null;
      case 'form': return 'form';
      case 'fieldset': case 'details': return 'group';
      case 'dt': return 'term';
      case 'dd': return 'definition';
      case 'ul': case 'ol': case 'menu': return 'list';
      case 'li': return 'listitem';
      case 'img': return el.getAttribute('alt') === '' ? null : 'img';
      case 'progress': return 'progressbar';
      case 'meter': return 'meter';
      case 'output': return 'status';
      case 'hr': return 'separator';
      case 'article': return 'article';
      case 'figure': return 'figure';
      case 'p': return 'paragraph';
      case 'summary': return null;
    }
    return null;
  }

  // Roles whose name comes from what they hold.
  const fromContent = new Set(['button', 'cell', 'checkbox', 'columnheader', 'gridcell', 'heading', 'link', 'menuitem',
    'menuitemcheckbox', 'menuitemradio', 'option', 'radio', 'row', 'rowheader', 'switch', 'tab', 'tooltip', 'treeitem']);

  function textOf(node, seen, inside) {
    if (node.nodeType === 3) return node.nodeValue;
    if (node.nodeType !== 1) return '';
    const el = node;
    if (seen.has(el)) return '';
    seen.add(el);
    if (['SCRIPT', 'STYLE', 'TEMPLATE', 'NOSCRIPT'].includes(el.tagName)) return '';
    if (inside && hiddenForAria(el)) return '';
    // A control inside a name gives its value, before any label of its own.
    if (inside) {
      const r = role(el);
      if (r === 'textbox' || r === 'searchbox' || r === 'spinbutton') return ' ' + (el.value || '') + ' ';
      if (r === 'combobox' && el.tagName === 'SELECT') return ' ' + Array.from(el.selectedOptions).map((o) => o.textContent).join(' ') + ' ';
    }
    const label = el.getAttribute('aria-label');
    if (inside && label && label.trim()) return ' ' + label + ' ';
    if (el.tagName === 'IMG') return ' ' + (el.getAttribute('alt') || '') + ' ';
    let out = '';
    for (const c of el.childNodes) out += textOf(c, seen, true);
    const st = inside ? getComputedStyle(el) : null;
    if (st && st.display !== 'inline') out = ' ' + out + ' ';
    return out;
  }

  function labelsOf(el) {
    const out = [];
    if (el.labels) for (const l of el.labels) out.push(l);
    return out;
  }

  function name(el) {
    const by = el.getAttribute('aria-labelledby');
    if (by) {
      const parts = by.split(/\s+/).map((id) => document.getElementById(id)).filter(Boolean);
      if (parts.length) return norm(parts.map((p) => textOf(p, new Set(), false)).join(' '));
    }
    const label = el.getAttribute('aria-label');
    if (label && label.trim()) return norm(label);
    const r = role(el);
    const t = el.tagName;
    if (t === 'INPUT' || t === 'TEXTAREA' || t === 'SELECT' || t === 'METER' || t === 'PROGRESS' || t === 'OUTPUT') {
      const ls = labelsOf(el);
      if (ls.length) return norm(ls.map((l) => textOf(l, new Set([el]), false)).join(' '));
      if (t === 'INPUT' && ['button', 'submit', 'reset'].includes(el.type)) return norm(el.value || (el.type === 'submit' ? 'Submit' : el.type === 'reset' ? 'Reset' : ''));
      if (el.title) return norm(el.title);
      if (el.placeholder) return norm(el.placeholder);
      return '';
    }
    if (t === 'FIELDSET') {
      const lg = el.querySelector(':scope > legend');
      if (lg) return norm(textOf(lg, new Set(), false));
    }
    if (t === 'TABLE') {
      const cap = el.querySelector(':scope > caption');
      if (cap) return norm(textOf(cap, new Set(), false));
    }
    if (t === 'FIGURE') {
      const cap = el.querySelector(':scope > figcaption');
      if (cap) return norm(textOf(cap, new Set(), false));
    }
    if (t === 'IMG') return norm(el.getAttribute('alt') || el.title);
    if (r && fromContent.has(r)) {
      const n = norm(textOf(el, new Set(), false));
      if (n) return n;
    }
    if (t === 'DETAILS') {
      const s = el.querySelector(':scope > summary');
      if (s) return norm(textOf(s, new Set(), false));
    }
    return norm(el.title || '');
  }

  function matcher(spec) {
    if (spec.re) {
      const re = new RegExp(spec.re.source, spec.re.flags);
      return (s) => re.test(s);
    }
    const want = norm(spec.text);
    if (spec.exact) return (s) => s === want;
    const low = want.toLowerCase();
    return (s) => s.toLowerCase().includes(low);
  }

  function all(root) {
    return Array.from((root.nodeType === 9 ? root : root).querySelectorAll('*'));
  }

  function byRole(root, step) {
    const m = step.name ? matcher(step.name) : null;
    return all(root).filter((el) => {
      if (role(el) !== step.role) return false;
      if (!step.includeHidden && hiddenForAria(el)) return false;
      if (step.level && !(/^H[1-6]$/.test(el.tagName) ? Number(el.tagName[1]) === step.level : Number(el.getAttribute('aria-level')) === step.level)) return false;
      if (m && !m(name(el))) return false;
      return true;
    });
  }

  // getByText: the elements whose text matches and none of whose child
  // elements' text matches on its own.
  function byText(root, step) {
    const m = matcher(step);
    const text = (el) => norm(el.tagName === 'INPUT' && ['button', 'submit', 'reset'].includes(el.type) ? el.value : el.textContent);
    const hits = all(root).filter((el) => !['SCRIPT', 'STYLE', 'TEMPLATE', 'HEAD', 'TITLE', 'NOSCRIPT'].includes(el.tagName) && m(text(el)));
    const set = new Set(hits);
    return hits.filter((el) => !Array.from(el.children).some((c) => set.has(c) || Array.from(c.querySelectorAll('*')).some((d) => set.has(d))));
  }

  function hasText(el, spec) {
    return matcher(spec)(norm(el.textContent));
  }

  function resolve(steps, roots) {
    let cur = roots || [document];
    for (const step of steps) {
      let next = [];
      const add = (list) => { for (const e of list) if (!next.includes(e)) next.push(e); };
      switch (step.k) {
        case 'css': for (const r of cur) add(Array.from(r.querySelectorAll(step.css))); break;
        case 'role': for (const r of cur) add(byRole(r, step)); break;
        case 'text': for (const r of cur) add(byText(r, step)); break;
        case 'parent': for (const r of cur) if (r.parentElement) add([r.parentElement]); break;
        case 'nth': {
          const i = step.n < 0 ? cur.length + step.n : step.n;
          next = i >= 0 && i < cur.length ? [cur[i]] : [];
          break;
        }
        case 'filter':
          next = cur.filter((el) => {
            if (step.hasText && !hasText(el, step.hasText)) return false;
            if (step.hasNotText && hasText(el, step.hasNotText)) return false;
            if (step.has && !resolve(step.has, [el]).length) return false;
            if (step.hasNot && resolve(step.hasNot, [el]).length) return false;
            if (step.visible !== undefined && visible(el) !== step.visible) return false;
            return true;
          });
          break;
        default: throw new Error('unknown step ' + step.k);
      }
      if (step.k !== 'nth' && step.k !== 'filter') next.sort((a, b) => (a === b ? 0 : a.compareDocumentPosition(b) & 2 ? 1 : -1));
      cur = next;
    }
    return cur.filter((e) => e.nodeType === 1);
  }

  function describe(el) {
    const r = role(el);
    return '<' + el.tagName.toLowerCase() + (el.id ? '#' + el.id : '') + '>' + (r ? ' ' + r : '') + ' "' + name(el).slice(0, 60) + '"';
  }

  window.__sbs = { resolve, visible, name, role, norm, describe, hiddenForAria };
})();
