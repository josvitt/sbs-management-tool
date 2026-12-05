/**
 * SBS Management Tool: what the service, start.bat and `npm start` run.
 *
 * First, before anything else loads, it finishes (or undoes) a self-update
 * (update-boot.js). When that changed the app's files, the server.js now on
 * disk is started in this same process (update-boot.js startAgain), since
 * only update-boot.js is loaded; exiting instead would wait for the service
 * to start the app again.
 *
 * Then the launcher (launcher.js) starts the server program, node-server.js,
 * as a child process and stays with it: it stops it, starts it again after
 * an update, and marks an updated version good once it answers. A release
 * whose server is written in another language keeps this file and changes
 * only which program the launcher starts (docs/UPDATE-PROTOCOL.md section 6).
 *
 * Run with:  start.bat  (Windows)  or  npm install && npm start
 * Then open: http://localhost:3000
 */

const updateBoot = require('./update-boot');
const bootResult = updateBoot.run();
if (bootResult === updateBoot.RESTART) {
  if (updateBoot.startAgain(__filename)) return;
  process.exit(bootResult);
}

require('./launcher').main({ appDir: __dirname, mainFile: __filename });
