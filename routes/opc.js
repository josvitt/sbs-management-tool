'use strict';

/**
 * Onboard Packet Capture: configure, run, export and fetch captures.
 */

const { writeHold } = require('../write-hold');
const snmp = require('net-snmp');
const log = require('../logger');
const configFetch = require('../config-fetch');
const opc = require('../opc');
const { copyFinishedWaiter, buildSnmpSession, describeVarbind, redactTarget, snmpResponder, mapSetVarbinds, snmpSetPromise } = require('../snmp-core');
const { boundedWalkPromise } = require('../collection');

// The capture points on the switch, parsed. Shared by POST /api/opc/list and
// the server collector (SERVER-STANDARD §3).
async function listCaptures(session) {
  const rows = await boundedWalkPromise(session, opc.WALK.capturePoint, 'getbulk', { maxRows: 2000 });
  // Reduce to {oid, value} using decoded display where it differs.
  const simple = rows.map((vb) => {
    const d = describeVarbind(vb);
    return { oid: vb.oid, value: (d.display !== undefined && d.display !== null && d.display !== String(d.value)) ? d.display : d.value };
  });
  return { ok: true, captures: opc.parseCaptureList(simple) };
}

module.exports = function register(app) {
  // -----------------------------------------------------------------
  // Onboard Packet Capture (OPC)
  // -----------------------------------------------------------------


  // Run a sequence of varbind groups as separate SETs, in order, over one
  // session. Returns on the first failure (attributable to its group).
  async function runOpcSteps(target, groups) {
    const session = buildSnmpSession(target);
    try {
      for (const g of groups) {
        if (!g.varbinds || !g.varbinds.length) continue;
        await snmpSetPromise(session, mapSetVarbinds(g.varbinds));
      }
    } finally {
      try { session.close(); } catch (e) { /* ignore */ }
    }
  }

  // Configure (create) the capture point + bind the control plane. Body:
  // { target, name, bufferType, bufferSizeMb, filter, aclName, direction,
  //   limitDurationSec, limitPackets, limitMaxLen }
  app.post('/api/opc/configure', writeHold(), async (req, res) => {
    const b = req.body || {};
    if (!b.target || !b.target.host) return res.status(400).json({ error: 'target.host is required.' });
    if (!b.name) return res.status(400).json({ error: 'A capture name is required.' });
    try {
      const steps = [{ varbinds: opc.planCreateCapture(b) }];
      // For a new capture, bind the control plane. The action row is NOT created
      // here: its columns are written (and the row created implicitly) at export
      // time, which is the form the switch accepts. For a reconfigure the rows
      // already exist, so only the direction is updated.
      if (!b.existing) {
        steps.push({ varbinds: opc.planBindControlPlane(b.name, b.direction || 'both') });
      } else {
        // Only update the direction on the existing control-plane row.
        steps.push({ varbinds: [{ oid: opc.OID.ifDirection + '.' + opc.ifIndex(b.name, opc.CONTROL_PLANE_IFINDEX),
          type: 'Integer', value: opc.DIRECTION[b.direction] || opc.DIRECTION.both }] });
      }
      await runOpcSteps(b.target, steps);
      res.json({ ok: true });
    } catch (e) {
      log.error('opc', 'configure failed', { target: redactTarget(b.target), message: e.message });
      res.status(502).json({ error: e.message });
    }
  });

  // List existing capture points. Body: { target }
  app.post('/api/opc/list', async (req, res) => {
    const b = req.body || {};
    if (!b.target || !b.target.host) return res.status(400).json({ error: 'target.host is required.' });
    const session = buildSnmpSession(b.target);
    try {
      res.json(await listCaptures(session));
    } catch (e) {
      res.status(502).json({ error: e.message });
    } finally {
      try { session.close(); } catch (e) {}
    }
  });

  // Start / stop / clear. Body: { target, name, action: 'start'|'stop'|'clear' }
  // rlOpcAction lives in rlOpcActionTable, and that row must exist before the
  // action column can be SET (otherwise the switch returns CommitFailed). The
  // action row is NOT created with the capture point — it is created on demand —
  // so every start/stop/export first ensures the row exists. Creating a row that
  // already exists is refused, which is fine: we ignore that and proceed.
  app.post('/api/opc/action', writeHold(), async (req, res) => {
    const b = req.body || {};
    if (!b.target || !b.target.host) return res.status(400).json({ error: 'target.host is required.' });
    if (!b.name || !opc.ACTION[b.action]) return res.status(400).json({ error: 'name and a valid action are required.' });
    try {
      // rlOpcAction is one column whose write creates/uses the action row
      // implicitly, so it is set on its own in a single PDU.
      await runOpcSteps(b.target, [{ varbinds: opc.planAction(b.name, b.action) }]);
      res.json({ ok: true });
    } catch (e) {
      log.error('opc', 'action failed', { target: redactTarget(b.target), action: b.action, message: e.message });
      res.status(502).json({ error: e.message });
    }
  });

  // Live status of a capture point. Body: { target, name }
  app.post('/api/opc/status', async (req, res) => {
    const b = req.body || {};
    if (!b.target || !b.target.host) return res.status(400).json({ error: 'target.host is required.' });
    if (!b.name) return res.status(400).json({ error: 'name is required.' });
    const session = buildSnmpSession(b.target);
    const responder = snmpResponder(res, session, 'opc-status', 10000);
    const so = opc.statusOids(b.name);
    const names = Object.keys(so);
    session.get(names.map((k) => so[k]), (error, varbinds) => {
      if (error) return responder.fail(502, error.message);
      const out = {};
      varbinds.forEach((vb, i) => {
        out[names[i]] = snmp.isVarbindError(vb) ? null : vb.value;
      });
      // Decode state 1=active 2=inactive.
      out.stateText = out.state === 1 ? 'active' : (out.state === 2 ? 'inactive' : null);
      responder.ok(out);
    });
  });

  // Delete the capture point. Body: { target, name }
  app.post('/api/opc/delete', writeHold(), async (req, res) => {
    const b = req.body || {};
    if (!b.target || !b.target.host) return res.status(400).json({ error: 'target.host is required.' });
    if (!b.name) return res.status(400).json({ error: 'name is required.' });
    try {
      // Each destroy is attempted independently: a missing companion row should
      // not block removing the capture point itself.
      const session = buildSnmpSession(b.target);
      for (const vb of opc.planDeleteCapture(b.name)) {
        try { await snmpSetPromise(session, mapSetVarbinds([vb])); } catch (e) { /* ignore */ }
      }
      try { session.close(); } catch (e) {}
      res.json({ ok: true });
    } catch (e) {
      res.status(502).json({ error: e.message });
    }
  });

  // Copy a file on flash (a .pcap after the export below, the crash report
  // fatal_txt, any file in the Flash files list) to this app over TFTP and
  // return it. Body: { target, flashFileName, tftpPort }
  app.post('/api/opc/fetch-flash', writeHold(), async (req, res) => {
    const b = req.body || {};
    if (!b.target || !b.target.host) return res.status(400).json({ error: 'target.host is required.' });
    if (!b.flashFileName) return res.status(400).json({ error: 'flashFileName is required.' });
    try {
      const result = await configFetch.fetchFlashFile(() => buildSnmpSession(b.target), {
        host: b.target.host, flashFileName: b.flashFileName,
        tftpPort: b.tftpPort || Number(process.env.TFTP_PORT) || undefined
      });
      res.json({ ok: true, flashFileName: b.flashFileName, bytes: result.bytes, fileBase64: result.buf.toString('base64') });
    } catch (e) {
      log.error('opc', 'fetch-flash failed', { target: redactTarget(b.target), message: e.message });
      res.status(502).json({ error: e.message });
    }
  });


  // -----------------------------------------------------------------
  // Export a stopped capture to a flash .pcap through rlCopyTable (source
  // capture://), the path proven not to crash the switch. The OPC export
  // action (rlOpcAction = export) crashed the control plane and is not used.
  // Body: { target, name, confirm }
  app.post('/api/copy/capture-to-flash', writeHold(), async (req, res) => {
    const b = req.body || {};
    if (!b.target || !b.target.host) return res.status(400).json({ error: 'target.host is required.' });
    if (!b.name) return res.status(400).json({ error: 'name (capture name) is required.' });
    if (!b.confirm) return res.status(400).json({ error: 'Not confirmed.' });
    try {
      const result = await configFetch.copyCaptureToFlash(() => buildSnmpSession(b.target), {
        host: b.target.host, captureName: b.name,
        // Event-driven completion: await the switch's rlCopyFinished trap rather
        // than guessing with a timer. Polling remains a backstop inside the copy.
        waitForFinish: copyFinishedWaiter(b.target.host)
      });
      res.json(result);
    } catch (e) {
      log.error('opc', 'copy-capture-to-flash failed', { target: redactTarget(b.target), message: e.message });
      res.status(502).json({ error: e.message });
    }
  });
};

module.exports.listCaptures = listCaptures;
