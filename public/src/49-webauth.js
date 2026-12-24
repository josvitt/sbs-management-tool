  // =================================================================
  // 49-webauth.js: the switch's Security > 802.1X Authentication > Web
  // Authentication Customization page: the languages of the page a device
  // signs in on, which one it opens in, and their texts. Drawn from the
  // `advsec` reader (reads/webauth.go). The texts keep the switch's own
  // names for them (LangugageLabel is its spelling).
  // =================================================================

  // The languages of the switch's Add window, in its order.
  const WBA_LANGUAGES = [[1, 'English (EN)'], [2, 'Espa\u00f1ol (ES)'], [3, 'Portugu\u00eas (PT)'], [4, 'Fran\u00e7ais (FR)'], [5, 'Deutsch (DE)'], [6, 'Italiano (IT)'],
    [7, '\u4e2d\u6587(\u7b80\u4f53) (ZH)'], [8, '\u65e5\u672c\u8a9e (JA)']];
  // The switch's edit windows, part by part: [title, fields]. A field is
  // [key, label, kind, characters]: kind line, lines (a box of several),
  // on (Enable) or logo. The lengths are the switch's page's (reads.wbaFields).
  const WBA_LOGIN = [
    ['Logo Image and Application Text', [['LogoMode', 'Logo Image', 'logo'], ['ApplicationText', 'Application Text', 'line', 64], ['WindowTitle', 'Window Title Text', 'line', 64]]],
    ['Welcome, Instructional Message and Field Labels', [['WelcomeMessage', 'Welcome Message', 'line', 64], ['InstructionalText', 'Instructional Message', 'lines', 1000],
      ['DisplayUsernameTextbox', 'Username Textbox', 'on'], ['UsernameLabel', 'Username Textbox Label', 'line', 64], ['DisplayPasswordTextbox', 'Password Textbox', 'on'], ['PasswordLabel', 'Password Textbox Label', 'line', 64],
      ['DisplayLanguageDropdown', 'Language Selection', 'on'], ['LangugageLabel', 'Language Dropdown Label', 'line', 64], ['ButtonLogInCaption', 'Login Button Label', 'line', 20], ['LogInProgress', 'Login Progress Label', 'line', 64]]],
    ['Terms and Conditions', [['DisplayTerms', 'Terms and Conditions', 'on'], ['TermsOfUse', 'Terms and Conditions Message', 'lines', 200], ['TermsOfUseText', 'Terms and Conditions Content', 'lines', 10000]]],
    ['Copyright', [['DisplayCopyright', 'Copyright', 'on'], ['CopyrightText', 'Copyright Text', 'lines', 200]]],
    ['Failure Messages', [['InvalidUsername', 'Invalid User Credentials', 'lines', 200], ['Service', 'Service Not Available', 'lines', 200]]]];
  const WBA_SUCCESS = [['Success Message', [['SuccessMsg', 'Success Message', 'lines', 1000]]]];

  const wbaName = (l) => l.name + (l.abbr ? ' (' + l.abbr + ')' : '');

  // One field's control: { node, value() }, value as the server takes it.
  function wbaControl([, label, kind, max], was) {
    if (kind === 'on') { const b = enableBox(was === 1, label); return { node: b.node, value: () => (b.on() ? 1 : 0) }; }
    if (kind === 'logo') {
      const own = [{ value: '0', label: 'None' }, { value: '1', label: 'Default' }];
      // A picture uploaded on the switch's page can be kept, not chosen.
      const pick = radioPick(was > 1 ? own.concat({ value: String(was), label: 'Uploaded picture' }) : own, String(was), label);
      return { node: pick.node, value: () => Number(pick.value()) };
    }
    const box = kind === 'lines' ? el('textarea', 'set-lines') : textInput(was);
    if (kind === 'lines') { box.rows = max > 1000 ? 8 : 3; box.value = was; }
    box.maxLength = max; box.setAttribute('aria-label', label);
    return { node: box, value: () => box.value };
  }

  // Edit Login Page and Edit Success Page: only what was changed is sent.
  function wbaTextsTab(s, lang, page) {
    return asFormTab(s, page === 'login' ? 'Login Page' : 'Success Page', wbaName(lang), (form, pane) => {
      const was = lang.texts || {};
      const all = [];
      (page === 'login' ? WBA_LOGIN : WBA_SUCCESS).forEach(([title, fields]) => {
        const sec = formSection(title);
        for (const f of fields) {
          const c = wbaControl(f, was[f[0]]);
          all.push([f[0], c]);
          sec.body.appendChild(field(f[1], c.node));
        }
        form.appendChild(sec.sec);
      });
      form.classList.add('acl-stack');
      return () => {
        const texts = {};
        for (const [k, c] of all) if (c.value() !== was[k]) texts[k] = c.value();
        if (!Object.keys(texts).length) { closePopoutOf(pane)(); return null; }
        if ('ButtonLogInCaption' in texts && !texts.ButtonLogInCaption.trim()) { toast('The login button needs a label.', 'error'); return null; }
        return { url: '/api/advsec/web-auth/texts', payload: { language: lang.number, page, texts }, label: 'Change the ' + page + ' page' };
      };
    }, page === 'login' ? 'Words between [[ and ]] in the terms message become the link that opens their content. A new logo picture is uploaded on the switch\u2019s own web page.'
      : 'Words between [[ and ]] become a link back to where the device was going.');
  }

  function wbaAddTab(s, list) {
    return asFormTab(s, 'Language', 'New language', (form) => {
      const have = new Set(list.map((l) => l.number));
      const free = WBA_LANGUAGES.filter(([n]) => !have.has(n));
      const lang = selectInput(free.map(([n, label]) => ({ value: String(n), label })), free.length ? String(free[0][0]) : '');
      form.appendChild(field('Language', lang));
      const dflt = enableBox(false, 'Set as Default Display Language');
      form.appendChild(field('Set as Default Display Language', dflt.node));
      return () => ({ url: '/api/advsec/web-auth', payload: { language: Number(lang.value), isDefault: dflt.on() }, label: 'Add a language' });
    }, 'It starts with the English texts: translate them with Edit Login Page and Edit Success Page.');
  }

  function paintWebAuthPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = asData(s, body, p, 'the web authentication pages');
    if (!d) return;
    const w = d.wba || {};
    const list = w.languages;
    const full = !!list && (list.length >= WBA_LANGUAGES.length || (w.maxLanguages > 0 && list.length >= w.maxLanguages));
    const imgs = w.images || [];
    p._wbaList = list || [];
    if (gateMoved(s, p, 'wba', [!!list, full])) return;
    if (!list) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not answer with its web authentication languages.')); return; }
    if (!s._ktReconcile) {
      body.appendChild(subHead('Languages', full ? 'No room for another language' : '',
        s.target && !full ? [headBtn('+ Add language', () => asOpen(s, 'Add language', wbaAddTab(s, p._wbaList)))] : []).node);
    }
    mountInto(body, s, p, 'wba:langs', ['Language', 'Default Display Language', ''], list.map((l) => {
      const others = list.length > 1;
      const acts = [];
      if (l.readable) {
        acts.push(actBtn('Edit Login Page', () => asOpen(s, 'Login page in ' + wbaName(l), wbaTextsTab(s, l, 'login')), null, 'Change the texts of the page a device signs in on'),
          actBtn('Edit Success Page', () => asOpen(s, 'Success page in ' + wbaName(l), wbaTextsTab(s, l, 'success')), null, 'Change the text shown after signing in'));
        if (!l.isDefault) acts.push(actBtn('Set Default Display Language', (e) => asWrite(s, e.currentTarget, '/api/advsec/web-auth/default', { language: l.number }, 'Set the default language'), null, 'Open the login page in this language'));
      }
      if (w.custom && !(l.isDefault && others)) {
        acts.push(actBtnConfirm('Delete', (e) => asWrite(s, e.currentTarget, '/api/advsec/web-auth/delete', { language: l.number }, 'Delete ' + l.name), 'danger', 'Delete this language and its texts',
          { explain: others ? 'Its texts are lost.' : 'Its texts are lost, and the switch shows its own English again.' }));
      } else if (w.custom) {
        const no = actBtn('Delete', () => {}, 'danger', 'Make another language the default first.');
        no.disabled = true;
        acts.push(no);
      }
      return { key: 'wba:' + l.number, cells: [{ v: wbaName(l) + (l.readable ? '' : ' - its texts cannot be read; delete it and add it again') }, { v: l.isDefault ? 'Yes' : 'No' },
        { cellNode: actGroup(acts), sig: JSON.stringify([l, others, w.custom]) }] };
    }));
    mountSettings(body, s, p, 'wba:rows', [
      settingRow('imgs', 'Logo Picture', 'Uploaded on the switch\u2019s own web page.', { v: imgs.length ? imgs.map((x) => x.name).join(', ') : 'None' })
    ]);
  }
