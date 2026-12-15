  // =================================================================
  // 41-phonepower.js: PoE settings (Drops and hardware) and Network
  // policies for phones (Voice VLAN): two cards drawn from one reader.
  // =================================================================

  // A server-side reader with no panel of its own (SERVER_PANELS
  // `phonepower`, SHARES_READER). The data rides every settings read as
  // `phonepower` (module-collection.js, switch-phonepower.js).
  //
  // s._phonepower = { data, fetchedAt, loading, liveAt, collected }
  // data = { poe: [{ group, mode: 'port'|'class'|'max', disconnect, legacy,
  //   inrushTest, guardBandW, temperatureC, powerW, status, usedW,
  //   thresholdPct }], voiceAuto, policies: [{ number, app, vlan, priority,
  //   dscp, unknown, tagged, active, ports: [ifIndex] }], advertised:
  //   [{ port, app, vlan, priority, dscp, unknown, tagged }] }

  // The switch's Power Mode choices in its order; Maximum is one more the MIB has.
  const POE_MODES = [
    ['class', 'Class limit', 'Each port may draw what its device’s class allows.'],
    ['port', 'Port limit', 'Each port may draw up to its own limit.'],
    ['max', 'Maximum', 'Each port may draw the most its PoE type allows.']
  ];
  const MED_APPS = [['voice', 'Voice'], ['voiceSignaling', 'Voice signaling'], ['guestVoice', 'Guest voice'],
    ['guestVoiceSignaling', 'Guest voice signaling'], ['softPhoneVoice', 'Softphone voice'], ['videoconferencing', 'Video conferencing'],
    ['streamingVideo', 'Streaming video'], ['videoSignaling', 'Video signaling']];
  const medApp = (a) => (MED_APPS.find((x) => x[0] === a) || [a, a || 'Unknown'])[1];

  // The front ports, by ifIndex, with their names.
  function frontPorts(s) {
    return ((s.health && s.health.interfaces) || [])
      .map((r) => Number(r.index)).filter((i) => i > 0 && i < 1000)
      .sort((a, b) => a - b).map((i) => ({ ifx: i, name: portNameOf(s, i) }));
  }
  const portWords = (s, list) => (list && list.length ? list.map((i) => portNameOf(s, i)).join(', ') : 'None');

  // The policy form: app, VLAN, priority, DSCP, tagged and the ports.
  function policyTab(s, pol, number) {
    return { label: 'Policy', fill: (pane) => {
      // While the voice policy follows the voice VLAN, the switch takes no voice policy made by hand.
      const auto = !!((s._phonepower || {}).data || {}).voiceAuto;
      const apps = MED_APPS.filter(([a]) => !(auto && a === 'voice' && !(pol && pol.app === 'voice')));
      const x = pol || { app: apps[0][0], vlan: 0, priority: 5, dscp: 46, tagged: true, ports: [] };
      const sec = formSection(pol ? 'Policy ' + pol.number : 'New policy ' + number);
      const app = selectInput(apps.map(([value, label]) => ({ value, label })), x.app);
      app.setAttribute('aria-label', 'Application');
      const vlan = numberBox(x.vlan, 0, 4094, 'VLAN');
      // The switch's Add dialog: VLAN Type as radio buttons, User Priority
      // and DSCP Value as lists of their values.
      const span = (n) => Array.from({ length: n }, (_, k) => ({ label: String(k), value: String(k) }));
      const pri = selectInput(span(8), String(x.priority));
      const dscp = selectInput(span(64), String(x.dscp));
      const tagged = choicePick([{ label: 'Tagged', value: '1' }, { label: 'Untagged', value: '0' }], x.tagged ? '1' : '0', 'VLAN type');
      sec.body.appendChild(field('Application', app));
      sec.body.appendChild(field('VLAN ID (0 for the port’s own)', vlan));
      sec.body.appendChild(field('VLAN type', tagged.node));
      sec.body.appendChild(field('User priority', pri));
      sec.body.appendChild(field('DSCP value', dscp));
      pane.appendChild(sec.sec);
      const ps = formSection('Ports that advertise it');
      const grid = el('div', 'med-ports');
      const boxes = frontPorts(s).map((fp) => {
        const lab = el('label', 'med-port');
        const cb = el('input'); cb.type = 'checkbox'; cb.value = String(fp.ifx); cb.checked = (x.ports || []).includes(fp.ifx);
        lab.appendChild(cb); lab.appendChild(document.createTextNode(' ' + fp.name));
        grid.appendChild(lab);
        return cb;
      });
      ps.body.appendChild(grid);
      pane.appendChild(ps.sec);
      const { actions, apply } = applyActions(pol ? 'Change policy' : 'Make policy');
      apply.addEventListener('click', (e) => panelWrite('phonepower', e.currentTarget, s,
        pol ? '/api/phonepower/policy/change' : '/api/phonepower/policy',
        { number: pol ? pol.number : number, app: app.value, vlan: Number(vlan.value), priority: Number(pri.value), dscp: Number(dscp.value),
          tagged: tagged.value() === '1', ports: boxes.filter((b) => b.checked).map((b) => Number(b.value)) },
        pol ? 'Change policy ' + pol.number : 'Make a network policy', closePopoutOf(pane)));
      pane.appendChild(actions);
      if (auto) pane.appendChild(el('div', 'card-sub', 'Voice is not offered while the voice policy comes from the voice VLAN. Turn that off first to make one here.'));
      pane.appendChild(el('div', 'card-sub', 'A phone that hears this policy over LLDP-MED puts that kind of traffic on the VLAN with that priority. ' +
        'Untagged: the phone ignores the VLAN and priority and uses only the DSCP value.'));
    } };
  }

  function paintPoeMainPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'phonepower', 'the PoE settings');
    if (!d) return;
    const groups = d.poe || [];
    if (!groups.length) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'The switch did not report its PoE settings.')); return; }
    groups.forEach((g) => {
      const many = groups.length > 1;
      if (!s._ktReconcile) {
        body.appendChild(subHead(many ? 'PoE unit ' + g.group : 'Power budget',
          (g.usedW != null && g.powerW ? g.usedW + ' W of ' + g.powerW + ' W in use' : '') + (g.temperatureC != null ? ', ' + g.temperatureC + ' °C' : '')).node);
      }
      const write = (body2, label) => (btn) => panelWrite('phonepower', btn, s, '/api/phonepower/poe', Object.assign({ group: g.group }, body2), label);
      const rows = [
        settingRow('mode', 'Power mode', (POE_MODES.find((m) => m[0] === g.mode) || [0, 0, 'How the switch decides how much power a port may draw.'])[2],
          g.mode == null ? { v: 'Not reported' } : { cellNode: choiceSet(POE_MODES.map(([value, label]) => ({ value, label })), g.mode,
            (v, btn) => write({ mode: v }, 'Set the PoE power mode')(btn), 'Power mode'), sig: 'mode:' + g.mode }),
        settingRow('traps', 'Traps', 'Sends an SNMP notice when a port starts or stops giving power, and when the power trap threshold is crossed.',
          toggleCell(g.traps, write({ traps: !g.traps }, (g.traps ? 'Turn off' : 'Turn on') + ' PoE traps'), { label: 'Traps' })),
        settingRow('threshold', 'Power trap threshold', 'The share of the power budget in use at which the switch logs a warning.',
          g.thresholdPct == null ? { v: 'Not reported' } : { cellNode: numberSet(g.thresholdPct, 1, 99, (n, btn) => write({ thresholdPct: n }, 'Set the power trap threshold')(btn), 'Power trap threshold, percent', { unit: '%', dflt: 95 }), sig: 'th:' + g.thresholdPct }),
        settingRow('legacy', 'Legacy devices', 'Power devices made before the PoE standard. Off powers only standard devices.',
          toggleCell(g.legacy, write({ legacy: !g.legacy }, (g.legacy ? 'Stop' : 'Start') + ' powering legacy devices'), { label: 'Legacy devices' }))
      ];
      mountSettings(body, s, p, 'poemain:' + g.group, rows);
      if (!s._ktReconcile) {
        body.appendChild(el('div', 'card-sub', 'When the budget runs out, the switch ' + (g.disconnect === 'lowest-priority' ? 'cuts the lowest-priority port' : 'refuses power to the next port that asks') +
          (g.guardBandW ? '; it keeps ' + g.guardBandW + ' W in reserve' : '') + '.'));
      }
    });
    // The PoE Properties Table: one row per unit, as the switch lists them.
    if (!s._ktReconcile) body.appendChild(subHead('PoE Properties Table', '').node);
    mountInto(body, s, p, 'poemain:units', ['Unit no.', 'Nominal power', 'Power in use', 'Available power', 'Software version', 'PSE chipset & hardware revision'], groups.map((g) => ({
      key: 'pu:' + g.group,
      cells: [{ v: String(g.group) }, { v: g.powerW == null ? '\u2014' : g.powerW + ' W' }, { v: g.usedW == null ? '\u2014' : g.usedW + ' W' },
        { v: g.powerW == null || g.usedW == null ? '\u2014' : Math.max(0, g.powerW - g.usedW) + ' W' },
        { v: g.swVersion || '\u2014', mono: true }, { v: g.hwVersion || '\u2014', mono: true }]
    })));
  }

  function paintMedPolicyPanel(s, body, p) {
    if (!s._ktReconcile) clear(body);
    const d = readerReady(s, body, p, 'phonepower', 'the phone network policies');
    if (!d) return;
    const pols = d.policies || [];
    const next = (() => { let n = 1; const have = new Set(pols.map((x) => x.number)); while (have.has(n)) n++; return n; })();
    mountSettings(body, s, p, 'med:auto', [settingRow('auto', 'LLDP MED network policy for voice application',
      'On: the switch tells phones the voice VLAN’s settings by itself. Off: phones hear only the voice policies made below.',
      toggleCell(d.voiceAuto, (btn) => panelWrite('phonepower', btn, s, '/api/phonepower/voice-auto', { auto: !d.voiceAuto },
        d.voiceAuto ? 'Stop the automatic voice policy' : 'Start the automatic voice policy'), { label: 'LLDP MED network policy for voice application, auto' }))]);
    if (!s._ktReconcile) {
      body.appendChild(subHead('LLDP MED Network Policy Table', '',
        s.target && next <= 32 ? [headBtn('+ Add policy', () => openTabbedPopout(s, 'Network policy', [policyTab(s, null, next)], []))] : []).node);
    }
    // The table stays mounted when empty, and the note beside it updates in
    // place, so a write that adds the first policy or deletes the last one
    // reconciles without a full repaint.
    {
      mountInto(body, s, p, 'med:policies', ['Network policy number', 'Application', 'VLAN ID', 'VLAN type', 'User priority', 'DSCP value', 'Ports', ''], pols.map((x) => ({
        key: 'pol:' + x.number,
        cells: [{ v: String(x.number) }, { v: medApp(x.app) }, { v: x.vlan ? String(x.vlan) : 'Port’s own', mono: !!x.vlan },
          { v: x.tagged ? 'Tagged' : 'Untagged' }, { v: String(x.priority) }, { v: String(x.dscp) }, { v: portWords(s, x.ports) },
          { cellNode: actGroup([
            actBtn('Edit', () => openTabbedPopout(s, 'Network policy ' + x.number, [policyTab(s, x)], []), null, 'Change this policy'),
            actBtnConfirm('Delete', (e) => panelWrite('phonepower', e.currentTarget, s, '/api/phonepower/policy/delete', { number: x.number }, 'Delete policy ' + x.number), 'danger',
              'Delete this policy', { explain: 'Phones on its ports stop hearing it.' })]), sig: 'pol:' + JSON.stringify(x) }]
      })));
    }
    if (!s._ktReconcile) { p._medNone = el('div', 'card-sub', ''); body.appendChild(p._medNone); }
    if (p._medNone) {
      p._medNone.textContent = 'None. ' + (d.voiceAuto ? 'The voice policy comes from the voice VLAN.' : 'Phones hear no voice policy.');
      p._medNone.hidden = pols.length > 0;
    }

    const adv = d.advertised || [];
    if (!s._ktReconcile) body.appendChild(subHead('What ports tell phones now', adv.length ? nOf(adv.length, 'port', 'ports') : 'nothing').node);
    if (adv.length) {
      mountInto(body, s, p, 'med:advertised', ['Port', 'Application', 'VLAN', 'Priority', 'DSCP', 'Tagged'], adv.map((a) => ({
        key: 'adv:' + a.port + ':' + a.app,
        cells: [{ v: portNameOf(s, a.port), mono: true }, { v: medApp(a.app) },
          { v: a.unknown ? 'Unknown' : (a.vlan ? String(a.vlan) : 'Port’s own'), mono: !!a.vlan && !a.unknown },
          { v: a.unknown ? '' : String(a.priority) }, { v: a.unknown ? '' : String(a.dscp) }, { v: a.tagged ? 'Yes' : 'No' }]
      })));
    } else if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'No port sends a network policy. A port sends one once LLDP-MED hears a phone there.'));
  }
