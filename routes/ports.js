'use strict';

/**
 * Port actions: PoE power cycle and admin up/down.
 */

const { writeHold } = require('../write-hold');
const { setVarbinds, getInt, checkIfIndex, I } = require('../snmp-write');
const log = require('../logger');
const configFetch = require('../config-fetch');
const { copyFinishedWaiter, buildSnmpSession } = require('../snmp-core');

module.exports = function register(app) {
  // -----------------------------------------------------------------
  // Port actions
  // -----------------------------------------------------------------
  /**
   * The two changes worth making from a dashboard.
   *
   * Power-cycling a PoE port is how a wedged phone, camera or access point
   * gets rebooted -- the commonest physical-layer fix there is, and one that
   * otherwise means finding a CLI or walking to a rack. Admin shut/no-shut
   * is its companion.
   *
   * Both write to the switch, so both are deliberate: the browser confirms
   * first, and each returns the port's state afterwards so the page can show
   * what actually happened rather than assume.
   */
  const PETH_ADMIN = '1.3.6.1.2.1.105.1.1.1.3';     // pethPsePortAdminEnable
  const IF_ADMIN = '1.3.6.1.2.1.2.2.1.7';           // ifAdminStatus
  const IF_OPER = '1.3.6.1.2.1.2.2.1.8';
  const CONFIG_EQUAL_OID = '1.3.6.1.4.1.9.6.1.101.1.13.0';

  // A value the route cannot go on without: the shared getInt (snmp-write.js),
  // refusing rather than carrying on with null.
  async function mustInt(session, oid) {
    const v = await getInt(session, oid);
    if (v == null) throw new Error('no value for ' + oid);
    return v;
  }

  app.post('/api/port/poe', writeHold(), async (req, res) => {
    const { target, group, port, action } = req.body || {};
    if (!target || !target.host || port === undefined) {
      return res.status(400).json({ error: 'target.host and port are required.' });
    }
    const oid = PETH_ADMIN + '.' + (Number(group) || 1) + '.' + Number(port);
    const session = buildSnmpSession(target);
    const set = (v) => setVarbinds(session, [I(oid, v)]);
    try {
      log.info('port', 'PoE action', { host: target.host, port, action });

      /**
       * A power cycle is two writes to the port's admin state, so the switch
       * marks its configuration dirty even though the port ends up exactly
       * as it started. There is no "reset power" action to use instead --
       * rlPethPsePortReactivate only recovers ports disabled by a hardware
       * fault -- so the tidying is done here rather than explained to the
       * operator afterwards.
       *
       * Only when the configuration was already saved beforehand. If it was
       * dirty, saving would commit somebody else's pending changes, which is
       * not ours to do.
       */
      const wasSaved = await getInt(session, CONFIG_EQUAL_OID).then((v) => (v == null ? null : v === 1));

      if (action === 'off') {
        await set(2);
      } else if (action === 'on') {
        await set(1);
      } else {
        // Bounce: off, pause long enough for the powered device to notice,
        // then on. Anything shorter and some devices do not reboot at all.
        await set(2);
        await new Promise((r) => setTimeout(r, 3000));
        await set(1);
      }
      const now = await mustInt(session, oid);
      session.close();

      // Only a bounce ends where it started. Turning the power off or on is
      // a real change, left unsaved like any other change from the app.
      const bounce = action !== 'off' && action !== 'on';
      let restored = null;
      if (bounce && wasSaved === true) {
        try {
          await configFetch.copyConfig(() => buildSnmpSession(target), {
            host: target.host, from: 'running', to: 'startup', timeoutMs: 20000,
            waitForFinish: copyFinishedWaiter(target.host, 20000)
          });
          restored = true;
          log.info('port', 'Configuration re-saved after the power cycle', { host: target.host, port });
        } catch (e) {
          // Not fatal: the port was still cycled, and the dashboard will
          // simply show unsaved changes, which the comparison explains.
          restored = false;
          log.warn('port', 'Could not re-save after the power cycle', {
            host: target.host, port, message: e.message
          });
        }
      }

      log.info('port', 'PoE action complete', { host: target.host, port, action, adminEnable: now });
      res.json({ port, action, adminEnable: now, enabled: now === 1, configRestored: restored });
    } catch (e) {
      try { session.close(); } catch (x) {}
      log.error('port', 'PoE action failed', { host: target.host, port, action, message: e.message });
      res.status(502).json({ error: e.message });
    }
  });

  app.post('/api/port/admin', writeHold(), async (req, res) => {
    const { target, ifIndex, action } = req.body || {};
    if (!target || !target.host || ifIndex === undefined) {
      return res.status(400).json({ error: 'target.host and ifIndex are required.' });
    }
    if (action !== 'up' && action !== 'down') return res.status(400).json({ error: 'action must be up or down.' });
    let ifx;
    try { ifx = checkIfIndex(ifIndex); } catch (e) { return res.status(400).json({ error: e.message }); }
    const oid = IF_ADMIN + '.' + ifx;
    const session = buildSnmpSession(target);
    try {
      log.info('port', 'Admin state change', { host: target.host, ifIndex: ifx, action });
      await setVarbinds(session, [I(oid, action === 'down' ? 2 : 1)]);
      // Give the port a moment to settle before reporting where it landed.
      await new Promise((r) => setTimeout(r, 1200));
      const admin = await getInt(session, oid);
      const oper = await getInt(session, IF_OPER + '.' + ifx);
      session.close();
      log.info('port', 'Admin state changed', { host: target.host, ifIndex: ifx, admin, oper });
      res.json({ ifIndex: ifx, action, admin, oper });
    } catch (e) {
      try { session.close(); } catch (x) {}
      log.error('port', 'Admin state change failed', {
        host: target.host, ifIndex: ifx, action, message: e.message
      });
      res.status(502).json({ error: e.message });
    }
  });
};
