'use strict';
// The old (node-windows) Windows service's restart wait (service-location.js).
// Pure text and file logic, so it runs on any OS.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { restartWaitXml, fixServiceRestartWait } = require('../service-location');


// The definition node-windows 1.0.0-beta.8 writes for this service (winsw.js
// generateXml with the install settings used before 2.17.1).
const SERVICE_XML = [
  '<service>',
  '\t<id>sbsmanagementtool.exe</id>',
  '\t<name>SBS Management Tool</name>',
  '\t<executable>C:\\Program Files\\nodejs\\node.exe</executable>',
  '\t<argument>C:\\sbs\\node_modules\\node-windows\\lib\\wrapper.js</argument>',
  '\t<argument>--file</argument>',
  '\t<argument>C:\\sbs\\server.js</argument>',
  '\t<argument>--grow</argument>',
  '\t<argument>0.5</argument>',
  '\t<argument>--wait</argument>',
  '\t<argument>2</argument>',
  '\t<argument>--maxrestarts</argument>',
  '\t<argument>20</argument>',
  '\t<logmode>rotate</logmode>',
  '</service>'
].join('\r\n');

test('the service restart wait is set to a fixed 5 s, and only the wait changes', () => {
  const out = restartWaitXml(SERVICE_XML);
  assert.match(out, /<argument>--grow<\/argument>\r\n\t<argument>0<\/argument>/);
  assert.match(out, /<argument>--wait<\/argument>\r\n\t<argument>5<\/argument>/);
  assert.equal(out.replace('<argument>0</argument>', '<argument>0.5</argument>').replace('<argument>5</argument>', '<argument>2</argument>'), SERVICE_XML);
  assert.equal(restartWaitXml(out), null, 'already set');
  assert.equal(restartWaitXml('<service><argument>--grow</argument><argument>1</argument></service>'), null, 'not node-windows');
});

test('fixServiceRestartWait rewrites the daemon definition once and leaves other files alone', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-svc-'));
  assert.deepEqual(fixServiceRestartWait(dir), [], 'no daemon folder');
  fs.mkdirSync(path.join(dir, 'daemon'));
  const xml = path.join(dir, 'daemon', 'sbsmanagementtool.xml');
  fs.writeFileSync(xml, SERVICE_XML);
  fs.writeFileSync(path.join(dir, 'daemon', 'sbsmanagementtool.out.log'), '--grow 0.5');
  assert.deepEqual(fixServiceRestartWait(dir), [xml]);
  assert.match(fs.readFileSync(xml, 'utf8'), /--wait<\/argument>\r\n\t<argument>5</);
  assert.deepEqual(fixServiceRestartWait(dir), [], 'nothing left to change');
  assert.equal(fs.readFileSync(path.join(dir, 'daemon', 'sbsmanagementtool.out.log'), 'utf8'), '--grow 0.5');
  assert.deepEqual(fs.readdirSync(path.join(dir, 'daemon')).sort(), ['sbsmanagementtool.out.log', 'sbsmanagementtool.xml']);
});
