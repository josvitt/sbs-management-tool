  // =================================================================
  // 27-passwords.js: Suggest Password and the Password Strength Meter of
  // the switch's User Accounts page, against the password rules read from
  // the switch (reads/system.go: users.rules). The rules are the ones the
  // app's server checks before it sends a password (checkPassword,
  // reads/system_write.go); a password is made here, in the browser, and
  // never logged or kept.
  // =================================================================

  const PW_CLASSES = ['abcdefghijkmnpqrstuvwxyz', 'ABCDEFGHJKLMNPQRSTUVWXYZ', '23456789', '%*+-=_'];   // no look-alikes (l, I, 1, O, 0)
  const PW_KINDS = [/[a-z]/, /[A-Z]/, /[0-9]/, /[^A-Za-z0-9]/];
  const PW_RUNS = ['abcdefghijklmnopqrstuvwxyz', '01234567890', 'qwertyuiop', 'asdfghjkl', 'zxcvbnm'];
  const PW_MAX = 64;

  // Why the switch would turn a password down, or '' when its rules allow it.
  function passwordProblem(pw, name, rules) {
    const r = rules || {}, low = pw.toLowerCase(), back = (t) => t.split('').reverse().join('');
    const min = Math.max(1, Number(r.minLength) || 0);
    if (!/^[\x21-\x7e]*$/.test(pw)) return 'letters, digits and symbols only, without spaces';
    if (pw.length > PW_MAX) return 'at most ' + PW_MAX + ' characters';
    if (pw.length < min) return 'at least ' + nOf(min, 'character');
    if (!r.complexity) return '';
    if (r.minClasses && PW_KINDS.filter((k) => k.test(pw)).length < r.minClasses) return 'at least ' + r.minClasses + ' of: lowercase, capitals, digits and symbols';
    if (r.maxRepeat && new RegExp('(.)\\1{' + r.maxRepeat + '}').test(pw)) return 'no character more than ' + r.maxRepeat + ' times in a row';
    if (r.notUserName && name && [name.toLowerCase(), back(name.toLowerCase())].includes(low)) return 'not the user name';
    if (r.notMaker && /cisco|ocsic/.test(low.replace(/[1|!]/g, 'i').replace(/0/g, 'o').replace(/\$/g, 's'))) return 'not containing cisco, even as C!sc0';
    if (r.notSequence) {
      for (let i = 0; i + 4 <= low.length; i++) {
        const four = low.slice(i, i + 4);
        if (PW_RUNS.some((q) => q.includes(four) || q.includes(back(four)))) return 'no runs such as ' + pw.slice(i, i + 4);
      }
    }
    const word = (r.excluded || []).find((w) => low.includes(String(w).toLowerCase()));
    return word ? 'not containing ' + word : '';
  }

  // The meter as the switch's own page counts it (password/change_user.htm):
  // a point a character, and one more each time the kind of character changes.
  // The bars fill from 10 points, two points a bar, ten bars at most; above
  // five it is Strong. The page's text for the lowest step reads Below Minimum
  // on the switch; Weak and Strong are Cisco's words for the other two.
  const PW_STEPS = ['Below Minimum', 'Weak', 'Strong'];
  const PW_BARS = 10;
  function passwordStrength(pw, name, rules) {
    const why = passwordProblem(pw, name, rules);
    if (!pw || why) return { step: 0, bars: 0, word: PW_STEPS[0], why };
    const kinds = Array.from(pw, (c) => PW_KINDS.findIndex((k) => k.test(c)));
    const points = kinds.reduce((n, k, i) => n + (i && k !== kinds[i - 1] ? 2 : 1), 0);
    const bars = Math.max(0, Math.min(PW_BARS, Math.floor(points / 2) - 4));
    const step = bars > PW_BARS / 2 ? 2 : bars ? 1 : 0;
    return { step, bars, word: PW_STEPS[step], why: '' };
  }

  // One of n, each as likely as the next, from the browser's secure source.
  function secureBelow(n) {
    const top = 256 - (256 % n), b = new Uint8Array(1);
    do crypto.getRandomValues(b); while (b[0] >= top);
    return b[0] % n;
  }
  // A password the switch's rules allow and its meter calls Strong: 16
  // characters, or its minimum when that is more, with every kind in it.
  function suggestPassword(name, rules) {
    const size = Math.min(PW_MAX, Math.max(16, Number((rules || {}).minLength) || 0));
    const all = PW_CLASSES.join('');
    for (let tries = 0; tries < 200; tries++) {
      const out = PW_CLASSES.map((c) => c[secureBelow(c.length)]);
      while (out.length < size) out.push(all[secureBelow(all.length)]);
      for (let i = out.length - 1; i > 0; i--) { const j = secureBelow(i + 1); [out[i], out[j]] = [out[j], out[i]]; }
      // A letter or digit first: the command line reads some symbols its own way.
      const at = out.findIndex((c) => /[A-Za-z0-9]/.test(c));
      [out[0], out[at]] = [out[at], out[0]];
      const pw = out.join('');
      if (passwordStrength(pw, name, rules).word === 'Strong') return pw;
    }
    return '';
  }

  /**
   * The password fields of the switch's User Accounts windows, for
   * fieldsDialog: Suggest Password, Password, Confirm Password and the
   * Password Strength Meter. nameOf() is the user name typed; unchanged:
   * empty boxes leave the password as it is. Returns { rows, input, again,
   * reset() }.
   */
  function passwordFields(s, nameOf, unchanged) {
    const rules = () => ((s._system.data || {}).users || {}).rules;
    const pw = passwordBox(''), again = passwordBox('');
    for (const b of [pw, again]) b.input.maxLength = PW_MAX;
    pw.input.setAttribute('aria-label', 'Password'); again.input.setAttribute('aria-label', 'Confirm password');
    if (unchanged) pw.input.placeholder = '(unchanged)';
    const suggest = el('button', 'btn btn-small', 'Suggest password'); suggest.type = 'button';
    const note = el('span', 'set-hint', '');
    const act = el('div', 'pw-suggest');
    act.appendChild(suggest); act.appendChild(note);
    const meter = el('div', 'pw-meter'), bar = el('span', 'pw-steps'), word = el('span', 'pw-word');
    for (let i = 0; i < PW_BARS; i++) bar.appendChild(el('i'));
    bar.setAttribute('aria-hidden', 'true');
    word.setAttribute('role', 'status');
    meter.appendChild(bar); meter.appendChild(word);
    let made = '';
    const paint = () => {
      const v = pw.input.value;
      const m = passwordStrength(v, nameOf(), rules());
      meter.className = 'pw-meter pw-' + m.step;
      Array.from(bar.children).forEach((x, i) => { x.className = i < m.bars ? 'on' : ''; });
      word.textContent = unchanged && !v ? 'Unchanged' : m.word + (m.why ? ': ' + m.why : '');
      note.textContent = made && v === made ? 'Save this password now: it is not shown again after Apply.' : 'Makes one that meets the switch\u2019s rules.';
    };
    pw.input.addEventListener('input', paint);
    suggest.addEventListener('click', () => {
      made = suggestPassword(nameOf(), rules());
      if (!made) { toast('No password could be made that meets the switch\u2019s rules. Type one instead.', 'error'); return; }
      pw.input.value = again.input.value = made;
      pw.show(true); again.show(false);
      paint();
      pw.input.focus(); pw.input.select();
    });
    const reset = () => { made = ''; pw.input.value = again.input.value = ''; pw.show(false); again.show(false); paint(); };
    paint();
    return { rows: [['', act], ['Password', pw.row, passwordRulesWords(rules())], ['Confirm password', again.row], ['Password strength meter', meter]],
      input: pw.input, again: again.input, paint, reset };
  }
