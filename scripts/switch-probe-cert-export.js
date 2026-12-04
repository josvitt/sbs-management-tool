'use strict';

/**
 * Read-only probe for v2.27 (installing a CA-signed HTTPS certificate). It
 * learns how the switch splits a certificate into fragments, so the import
 * can be written to match a value the switch made itself.
 *
 * rlSslCertificateExportTable (V.100.2.1, index id . type . fragment): it GETs
 * types 1 (certificate request, PEM) and 2 (certificate, PEM) for
 * certificates 1 and 2, fragment 0 (if there is one) and 1 up to the first missing one. Type 3 and
 * type 4 (certificate and private key, PKCS#12) are never asked for, and no
 * walk runs over the table, so no request goes near a key. For each fragment
 * it prints the length, whether it holds BEGIN/END lines and line breaks, and
 * its first and last 24 characters (public certificate text only).
 *
 * It also reads rlSslCertificateSave (.3), rlSslCertificateSaveFormat (.4),
 * rlSslCertificateSave2 (.9) and the first id in rlSslCertificateImportTable
 * (a GETNEXT on column 1 only, never the text column).
 *
 *   SBS_COMM=<community> node scripts/switch-probe-cert-export.js <address> [results folder]
 *
 * Nothing is written to the switch.
 */

process.env.SNMP_MAX_RPS = process.env.SNMP_MAX_RPS || '20';
const snmp = require('net-snmp');
const { createKit } = require('./lib/switch-test-kit');

const args = process.argv.slice(2).filter((a) => !a.startsWith('--'));
const host = args[0];
const community = process.env.SBS_COMM;
if (!host || !community) {
  console.error('Usage: SBS_COMM=<community> node scripts/switch-probe-cert-export.js <address> [results folder]');
  process.exit(2);
}
const kit = createKit({ name: 'cert-export', host, community, outDir: args[1] || null });
const { say } = kit;
const V = '1.3.6.1.4.1.9.6.1.101';
const EXPORT_TEXT = V + '.100.2.1.4';
const IMPORT_ID = V + '.100.6.1.1';
const TYPES = { 1: 'certificate request (PEM)', 2: 'certificate (PEM)' };

const show = (s) => JSON.stringify(s).slice(1, -1);

async function main() {
  for (const [oid, name] of [[V + '.100.3.0', 'rlSslCertificateSave'], [V + '.100.4.0', 'rlSslCertificateSaveFormat'], [V + '.100.9.0', 'rlSslCertificateSave2']]) {
    const [r] = await kit.get([oid]);
    say(name + ': ' + (r.error ? r.error : String(r.value)));
  }
  const s = kit.session();
  const next = await new Promise((res) => s.getNext([IMPORT_ID], (e, v) => { s.close(); res(e ? e.message : v[0]); }));
  if (typeof next === 'string') say('import table: ' + next);
  else if (snmp.isVarbindError(next) || !String(next.oid).startsWith(IMPORT_ID + '.')) say('import table: empty');
  else say('import table: first row ' + String(next.oid).slice(IMPORT_ID.length + 1) + ' (id ' + next.value + ')');

  for (const id of [1, 2]) {
    for (const type of Object.keys(TYPES)) {
      say('---- certificate ' + id + ', ' + TYPES[type]);
      let total = 0;
      for (let f = 0; f <= 40; f++) {
        const [r] = await kit.get([EXPORT_TEXT + '.' + id + '.' + type + '.' + f]);
        if (r.error || r.value == null) { if (f === 0) continue; say('  fragment ' + f + ': ' + (r.error || 'none') + (f === 1 ? '' : ' (end)')); break; }
        const t = Buffer.isBuffer(r.value) ? r.value.toString('latin1') : String(r.value);
        total += t.length;
        say('  fragment ' + f + ': ' + t.length + ' chars' + (/BEGIN/.test(t) ? ', has BEGIN' : '') + (/END/.test(t) ? ', has END' : '') +
          ', ' + (t.match(/\n/g) || []).length + ' line breaks' + (/\r/.test(t) ? ' (CRLF)' : '') + ', starts "' + show(t.slice(0, 24)) + '", ends "' + show(t.slice(-24)) + '"');
      }
      say('  total ' + total + ' chars');
    }
  }
  return kit.finish(null, { note: 'Nothing was written to the switch.' });
}

main().catch((e) => { console.error('Stopped: ' + e.message); process.exit(1); });
