/**
 * SBS Management Tool: what the service, start.bat and `npm start` run.
 *
 * It starts the Go starter (launcher.js), which runs the self-update's
 * start-up step, starts the server and stays with it (go/internal/starter,
 * docs/UPDATE-PROTOCOL.md section 4). When the starter has changed the
 * app's files it exits 75, and the server.js now on disk takes over in this
 * same process.
 *
 * Run with:  start.bat  (Windows)  or  npm install && npm start
 * Then open: http://localhost:3000
 */

require('./launcher').main({ appDir: __dirname, mainFile: __filename });
