'use strict';
// The Windows service's install-location check and its error-log reader
// (service-location.js). Pure path logic, so it runs on any OS.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { userProfileFolder, daemonErrorTail, restartWaitXml, fixServiceRestartWait } = require('../service-location');

const env = { PUBLIC: 'C:\\Users\\Public', SystemDrive: 'C:', USERPROFILE: 'C:\\Users\\Administrator' };

test('a folder on an Administrator Desktop is inside that profile', () => {
  assert.equal(
    userProfileFolder('C:\\Users\\Administrator\\Desktop\\sbs-management-tool-1.2.0', env),
    'C:\\Users\\Administrator');
});

test('any profile under the Users folder counts, whatever the case', () => {
  assert.equal(userProfileFolder('c:\\users\\joe\\Downloads\\app', env), 'c:\\users\\joe');
  assert.equal(userProfileFolder('C:\\Users\\Public\\app', env), 'C:\\Users\\Public');
});

test('folders outside the Users folder are fine', () => {
  assert.equal(userProfileFolder('C:\\sbs-management-tool', env), null);
  assert.equal(userProfileFolder('D:\\Apps\\sbs-management-tool', env), null);
  assert.equal(userProfileFolder('C:\\UsersData\\sbs', env), null);
  assert.equal(userProfileFolder('C:\\Users', env), null);
});

test('without %PUBLIC% the Users folder comes from %SystemDrive%', () => {
  assert.equal(userProfileFolder('D:\\Users\\ops\\Desktop\\app', { SystemDrive: 'D:' }), 'D:\\Users\\ops');
  assert.equal(userProfileFolder('C:\\Users\\ops\\Desktop\\app', { SystemDrive: 'D:' }), null);
});

test('a profile kept outside the Users folder is caught through %USERPROFILE%', () => {
  const e = { PUBLIC: 'C:\\Users\\Public', USERPROFILE: 'E:\\Profiles\\admin' };
  assert.equal(userProfileFolder('E:\\Profiles\\admin\\Desktop\\app', e), 'E:\\Profiles\\admin');
});

test('daemonErrorTail returns the end of the newest daemon err log', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'sbs-svc-'));
  assert.equal(daemonErrorTail(dir), '');
  fs.mkdirSync(path.join(dir, 'daemon'));
  const old = path.join(dir, 'daemon', 'old.err.log');
  fs.writeFileSync(old, 'stale\n');
  fs.utimesSync(old, new Date(1000), new Date(1000));
  fs.writeFileSync(path.join(dir, 'daemon', 'sbsmanagementtool.err.log'),
    'line 1\r\n\r\nError: EPERM: operation not permitted, lstat \'C:\\Users\\Administrator\\Desktop\'\r\n');
  fs.writeFileSync(path.join(dir, 'daemon', 'sbsmanagementtool.out.log'), 'not this\n');
  assert.equal(daemonErrorTail(dir, 1), 'Error: EPERM: operation not permitted, lstat \'C:\\Users\\Administrator\\Desktop\'');
  assert.equal(daemonErrorTail(dir).split('\n').length, 2);
});

// The definition node-windows 1.0.0-beta.8 writes for this service (winsw.js
// generateXml with service-install.js's settings before 2.17.1).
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
