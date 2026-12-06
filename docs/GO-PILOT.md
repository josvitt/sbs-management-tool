# The Go pilot

`go/` is a first server written in Go: read-only routes, answering
exactly as the Node server does (five in 2.42.0; the switch settings reads
since 2.43.0; the Health collection since 2.44.0; the SNMP settings, flash
and capture lists since 2.45.0; the background collector since 2.46.0; the first writes since 2.48.0).
Since 2.47.0 it is in the release and the launcher starts it, with
`node-server.js` behind it for everything not moved yet ("Go in front",
below). Its job is to prove, as more is moved, that a Go server meets the
contract the Node server set (`api/`, `test/parity/`) on the files it
leaves (`docs/STORAGE.md`) and under the launcher (`launcher.js`,
`docs/UPDATE-PROTOCOL.md`).

## Go in front

`scripts/build-bundle.sh` builds `go/cmd/sbs-server` into the bundle's
`bin/` for Windows (x64) and Linux (x64, arm64): `sbs-server-<os>-<cpu>`.
`launcher.program` starts the one for its machine (`-app <folder>`,
`SBS_NODE` naming the Node that runs the launcher, which the updater checks
a downloaded release with). `scripts/self-check.js` runs it with `-check`
before an update is swapped in.

Since 2.67.0 the Go server answers every route alone: the launcher sets
`SBS_HYBRID=0`. Since 2.68.0 the release holds no Node server, and the
`SBS_SERVER` fallbacks are gone. The launcher also sets an old Windows
service definition to a fixed restart wait (`service-location.js`), which
`node-server.js` did before.

The hybrid arrangement below is still in the Go server and in the
repository's checks (`scripts/go-pilot-check.js` compares the two servers),
until the Node server's code is deleted.

With `SBS_NODE` set and `SBS_HYBRID` not `0` (the hybrid fallback), the Go
server (`go/internal/api/hybrid.go`):

- listens on `PORT` as before and starts `node-server.js` as its own child
  on a free loopback port, with `SBS_LAUNCHED=1`, so Node stops when its
  stdin closes. The TFTP, syslog and trap receivers are Go's (below):
  Node starts none of them when `SBS_COLLECTOR_URL` is set.
- answers the routes it has and hands every other request to Node through
  a reverse proxy: the page and its files, the updater and the rest of
  Node's routes. Since 2.62.0 the WebSocket (SSH and serial terminals) is
  Go's. The browser's Host header is
  kept, so Node's request guard sees the name the browser used; Node's own
  security headers replace Go's on what Node answers.
- runs the only collector. Node's collector (`collector.js`) is replaced by
  `collector-bridge.js` when `SBS_COLLECTOR_URL` is set: the write hold
  (`hold`, `write-started`, `write-ended`), a write's read-back
  (`after-write`, with the OIDs written), a trap's re-read (`refresh`),
  `flag-config`, `flag-settings` and `reload` are POSTs to
  `/internal/collector/*` on the Go server.
- pulls the running config for the change check itself (since 2.59.0,
  `internal/cfgcopy`) and stores it in the config history as Node's
  collector did (`internal/confighist`).
- passes on Node's exit code when Node stops on its own (75 for an update,
  so the launcher runs the update step), and on a stop closes Node's stdin
  and waits for it (10 s, then it is ended).

The `/internal` routes on both sides need `X-SBS-Internal` with a token
the Go server makes at each start (`SBS_INTERNAL_TOKEN` for Node); without
it they are a 404. Both servers listen on loopback for them, and the token
keeps another program on the PC out.

Go reads back a write by reading the panels whose last read touched a
written column again (`go/internal/collector/readback.go`), where Node
replayed the panel's recorded read with the write put in: a little more
asked of the switch, the same answer.

## What it serves

| Route | What it does |
| --- | --- |
| `GET /api/snmp/v3-options` | The SNMPv3 method lists. |
| `GET /api/mib/stats` | How many objects the MIB database holds. |
| `POST /api/ping` | The reachability probe (`collection.js probeSwitch`). |
| `POST /api/snmp/get` | GET or GETNEXT of OIDs or MIB names, each value described. |
| `POST /api/snmp/walk` | One subtree, GETBULK or GETNEXT, bounded as `boundedWalk` is. |

The switch settings reads (2.43.0), each `routes/lib/settings-route.js
readRoute` in Node: `{ target, ... }` in, one session, 400 without
`target.host`, 502 `{ error }` when the read fails.

| Route | Node read it ports (`go/internal/reads`) |
| --- | --- |
| `POST /api/system/status` | `switch-system.js readSystem` (and `switch-mgmt-acl.js readRules`): `system.go` |
| `POST /api/ports/status` | `switch-ports.js readPorts`: `ports.go` |
| `POST /api/ports/errors` | `switch-ports.js readPortErrors`: `ports.go` |
| `POST /api/stp/status` | `switch-stp.js readStp`: `stp.go` |
| `POST /api/security/status` | `switch-security.js readSecurity`: `security.go` |
| `POST /api/ipv6/status` | `switch-ipv6.js readIpv6`: `ipv6.go` |
| `POST /api/qos/status` | `switch-qos.js readQos`: `qos.go` |
| `POST /api/dhcp/status` | `switch-dhcp.js readDhcp`: `dhcp.go` |
| `POST /api/maint/status` | `switch-maint.js readMaint`: `maint.go` |
| `POST /api/access/status` | `switch-access.js readAccess`: `access.go` |
| `POST /api/phonepower/status` | `switch-phonepower.js readPhonePower`: `phonepower.go` |
| `POST /api/neighbours/status` | `switch-neighbours.js readNeighbours`: `neighbours.go` |
| `POST /api/logs/status` | `switch-logs.js readLogs`: `logs.go` |
| `POST /api/monitor/status` | `switch-monitor.js readMonitor`: `monitor.go` |
| `POST /api/monitor/history/samples` | `switch-monitor.js readHistory`: `monitor.go` |
| `POST /api/watch/status` | `switch-watch.js readWatch`: `watch.go` |
| `POST /api/diag/traceroute/read` | `switch-diag.js readTrace`: `diag.go` |

The Health collection (2.44.0):

| Route | Node code it ports |
| --- | --- |
| `POST /api/health` | `routes/health.js`, `collection.js collectHealthFor`, `health.js collect` (with `decorateDiscovered`, `buildAlerts`, `summarise`), `checks.js placeFindings`, `products.js`: `go/internal/health`, `go/internal/checks` |

`{ target, mode, only }` in. Without `only` it is the whole collection:
the scalars, every table of `TABLE_WALKS` (per-port tables by GET for the
interfaces that exist, two tables at a time, the second on a session of
its own), the spanning-tree detail of the mode in use, the decoding
(interface names, VLAN membership, bridge IDs, timers), the findings as the
Health checks are set (`checks.json`) and the summary. Each switch's last
full collection is kept, so the next one reports error counters that are
still rising. With `only`, those tables and what they need to be named.

The module reads the background collector keeps (2.45.0):

| Route | Node code it ports |
| --- | --- |
| `POST /api/snmp-config/:action`, the read actions (`access`, `recipients`, `communities`, `groups`, `users`, `views`, `target-check`) | `routes/snmp-config.js`, `snmp-config.js` (`accessCheck`, `listRecipients`, `listCommunities`, `listGroups`, `listUsers`, `listViewNames`, `checkTargetRows`, `markInUse`, `readAll`): `snmpconfig.go` |
| `POST /api/flash/list` | `routes/flash.js listFlash`: `flash.go` |
| `POST /api/opc/list` | `routes/opc.js listCaptures`, `opc.js parseCaptureList`: `opc.go` |

The `-apply` actions of `/api/snmp-config` are writes, in Go since 2.56.0
(below).

The background collector and its routes (2.46.0):

| Route | Node code it ports |
| --- | --- |
| `GET /api/collector/status`, `GET /api/collector/snapshot` (with `have` and `checks`), `POST /api/collect/now`, `POST /api/collect/refresh` | `collector.js`, `routes/monitoring.js`: `go/internal/collector` |
| `GET`, `POST`, `DELETE /api/history`, `GET /api/history/hosts` | `history.js`: `go/internal/store/history.go` |
| `GET /api/events` | `events.js`, `rotate.js`: `go/internal/store` |
| `GET`, `POST /api/checks` | `checks.js list`, `update`, `routes/checks.js`: `go/internal/checks` |
| `POST /api/ping` | `collection.js probeSwitch`: `collector/probe.go`, shared with the collector |

The collector runs as Node's does: every 30 seconds a probe of each saved
switch (reachability, a restart, the saved flag, a metric sample into
`history.json`), and when the switch's interval is due a full collection
with every server-side panel (`module-collection.js collectModulesFor`:
`collector/modules.go`), the findings as the Health checks are set, and the
events (`logs/events/<host>.log`). Between full reads, checks moved to the
30-second preset are judged from the probe and a partial read. A Refresh
and a trap's partial re-read join a read already running; a write holds the
switch's full collection (`HoldForWrite`, `WriteStarted`), and its
OIDs are read back after it (since 2.47.0, with the running-config change
gate, "Go in front"). `SBS_COLLECTOR=0` leaves it off.

The Node modules are written against net-snmp's loosely typed values (a
number, a Buffer, a string, null) and lean on JavaScript's conversions:
`Number(buffer)`, `String(undefined)`, `map[n] || String(v)`, a walked
value that is display text. `reads/js.go` gives those conversions their
JavaScript meaning, and `reads/reader.go` has the shared helpers
(`getScalars`, `walkColumns`, `getRows`, `presentTypes`), so each module is
ported line by line and reads the same objects in the same order.

Every other `/api` path is a 404 when Go runs alone, and Node's to answer
when it runs behind ("Go in front"). Around them it does what every Node
request gets: the request guard (Host and Origin, `request-guard.js`), the
security headers, the 100 kB JSON body limit, and a request's missing
community filled in from the saved switch at the same address
(`credentials.js resolveTarget`), read from `state.enc` with `.state-key`
or `SBS_PASSPHRASE`. Requests to a switch go through the same gate: the
never-read rules (`rules/never-read.json`) and `SNMP_MAX_RPS`.

The writes (2.48.0), each `routes/lib/settings-route.js writeRoute` in
Node: `{ target, ... }` in, one session, the switch's full collection held
(`write-hold.js`) until the answer is sent, 400 without `target.host` or
when the message names a bad value (the route file's `USER_ERROR`), 502
otherwise, `{ ok: true, ... }` on success. Every SET goes through
`snmpx.Session.Set` (`go/internal/snmpx/set.go`, `snmp-write.js` and
`snmp-core.js` in Node): the gate, the refusal the switch already holds
read before a switch's first SET and its own words added to an error
status ("The switch says: …"), then the written OIDs reported to the
collector, which reads them back. `go/internal/reads/write.go` has the
shared helpers (`setVarbinds`, `I`, `G`, `OCT`, `ROW`, `tryForms`,
`checkVlan`).

| Routes | Node writes they port (`go/internal/reads`) |
| --- | --- |
| `/api/system/timezone`, `summer-time`, `sntp`, `sntp/server/add`, `sntp/server/delete`, `clock`, `user/add`, `user/delete`, `user/privilege`, `user/password`, `service`, `auto-provision` | `switch-system.js`: `system_write.go` |
| `/api/system/mgmt-acl/rule/add`, `rule/delete`, `active`, `list/delete` | `switch-mgmt-acl.js` (with the lock-out guard): `mgmtacl_write.go` |
| `/api/stp/enabled`, `mode`, `priority`, `vlan-priority`, `vlan-port`, `port` | `switch-stp.js`: `stp_write.go` |
| `/api/dhcp/relay`, `relay-server/add`, `relay-server/remove`, `relay-vlan`; `/api/logs/levels`; `/api/clear/counters`, `/api/clear/macs` | `switch-dhcp.js`, `switch-logs.js`, `switch-clear.js`: `dhcp_write.go` |
| `/api/monitor/alarm/add`, `alarm/remove`, `history/add`, `history/remove`, `sflow/receiver`, `sflow/receiver/remove`, `sflow/port`, `sflow/port/stop` | `switch-monitor.js`: `monitor_write.go` |
| `/api/phonepower/poe`, `voice-auto`, `policy`, `policy/change`, `policy/delete` | `switch-phonepower.js`: `phonepower_write.go` |
| `/api/ipv6/enabled`, `autoconfig`, `address/add`, `address/remove`, `route/add`, `route/remove`, `dns/add`, `dns/remove` | `switch-ipv6.js`: `ipv6_write.go` |
| `/api/security/multicast`, `snoop-vlan`, `querier`, `dhcp`, `dhcp-vlan`, `dhcp-trust`, `arp`, `arp-vlan`, `arp-trust`, `arp-list/add`, `arp-list/remove`, `ipsg`, `ipsg-port`, `dos`, `dos-attack`, `martian/add`, `martian/remove` | `switch-security.js`: `security_write.go` |
| `/api/qos/mode`, `trust`, `port-trust`, `port-shaper`, `rate-limit`, `queue-shaper`, `cos-map`, `dscp-map`, `restore-map` | `switch-qos.js` (with `switch-ports.js setStorm`): `qos_write.go`, `ports_write.go` |
| `/api/ports/poe`, `security`, `storm`, `errdisable/interval`, `errdisable/cause`, `global`, `discovery`, `lldp-tlvs`, `lldp-location`, `mirror/add`, `mirror/source/add`, `mirror/source/remove`, `mirror/remove`, `loopback`, `loopback/port`, `jumbo`, `protected`, `udld`, `udld/port`, `green`, `green/port`, `cable-test` | `switch-ports.js`: `ports_write.go` |
| `/api/access/banner`, `banner/show`, `lockout`, `lockout/end`, `signin`, `certificate`, `certificate/request`, `certificate/import`, `ssh-algorithms`, `ssh-key`, `ssh-key/delete`, `ssh-key/option` | `switch-access.js`: `access_write.go` (a certificate Go cannot read is refused in Go's words, not OpenSSL's) |

A body value a module passes to `Number()` with no null check first is
`reads.Undefined` when the body leaves it out (`api/write_routes.go arg`),
so it is NaN there as in JavaScript, not the 0 that null gives. A civic
address (`/api/ports/lldp-location`) is sent in the order the page wrote
its parts: Go's maps forget that order, so `api/web.go keyOrder` reads it
from the request's own JSON.

Since 2.51.0 Go answers `/api/snmp/set` (`api/snmpset.go`, routes/snmp.js
with `mapSetVarbinds`): the integer, counter, gauge, time-ticks, string,
OID and address types, with `valueHex`, and a string to an OID the MIB
says holds a MAC or an IPv4 address turned into its bytes
(`textToOctets`). A value net-snmp refuses only as it writes the message
(not an integer, outside 32 bits) is a 502 with net-snmp's own words, after
every varbind has mapped, as Node answers it. A varbind Go does not map
(Boolean, BitString, Null, Opaque, Counter64, an IPv6 text address, a value
of the wrong JSON kind) sends the request, as it came, to Node behind Go.
`/api/port/admin` (routes/ports.js) is Go's too: the SET of
`ifAdminStatus`, 1.2 s, then the admin and oper state read back. Since
2.52.0 `/api/port/poe` as well: PoE off, on, and a power cycle (off, 3 s,
on), with the port's state read back. A power cycle on a switch whose
configuration was saved re-saves it afterwards through the copy table and
its rlCopyFinished trap, which are Node's: Go reads the saved flag first
and hands that request, as it came, to Node, before anything is written.
So does a group or port number that makes no OID.

Since 2.53.0 the RADIUS and TACACS+ servers (`/api/aaa/radius`,
`radius/delete`, `tacacs`, `tacacs/delete`; `api/aaa.go`, routes/aaa.js
and aaa.js): the same row index and columns, the 409 warning before a key
goes out on a session without SNMPv3 privacy, and the varbinds mapped as
`/api/snmp/set` maps them, in one SET. A port number that makes no OID, or
a key that is not text, goes to Node as it came.

Since 2.54.0 the reboot schedule and the next boot image
(`/api/maint/reboot`, `reboot/cancel`, `next-boot`; `api/maint.go`,
routes/maint.js and switch-maint.js), and deleting a flash file
(`/api/flash/delete`, routes/flash.js). A unit number that makes no OID
goes to Node as it came.

Since 2.55.0 the packet capture settings (`/api/opc/configure`, `action`,
`delete`; `api/opc.go`, routes/opc.js and opc.js) and removing a syslog
collector (`/api/syslog/remove`, routes/streams.js). Pointing the switch's
syslog at the app (`/api/syslog/configure`) stays Node's: the syslog
receiver it names is Node's.

Since 2.56.0 the SNMP settings changes, every `-apply` action of
`/api/snmp-config/:action` (`status-set`, `recipient-add`, `recipient-delete`,
`community-add`, `community-modify`, `community-delete`, `group-add`,
`group-modify`, `user-delete`, `target-row-delete`; `reads/snmpconfig_write.go`,
snmp-config.js `plan*` and `applyPlan`): the same plan of SET steps, run in
turn and stopped at the first required step the switch refuses, and the same
step log. A value JavaScript would read as an object's own property (a
`toString` access mode, say), a view or name that is not text, or an inform
timeout or retry count net-snmp would refuse to write goes to Node as it
came (`SnmpConfigNeedsNode`).

Since 2.57.0 replacing the switch's SSH host key (`/api/access/ssh-host-key`;
`reads/access_write.go` `ReplaceSshHostKey`, `internal/sshhost`): the key
the switch presents is read over SSH before any sign-in (ssh-hostkey.js),
offering the algorithms of ssh-algorithms.js in their order, and the new
one is written to `known-hosts.json` as known-hosts.js writes it. Node's
known-hosts.js reads the file again when it changed, so the app's terminal,
still Node's, takes the new key at once.

Since 2.58.0 the TFTP receiver (`go/internal/tftp`, a port of tftp.js) is
the Go server's: it holds UDP 69 (or `TFTP_PORT`). Node's tftp.js is
replaced by `tftp-bridge.js` when `SBS_COLLECTOR_URL` is set, so the
transfers Node still starts reach it over `/internal/tftp/*` with the
token: `start`, `expect` (the file is the answer's body), `forget`,
`offer` (the file is the request's body; `name`, `ttlMs` in the query),
`served` (answers once a client read the whole offer), `was-served`,
`withdraw`, `status`.

Since 2.59.0 the configuration copies (`go/internal/cfgcopy`, a port of
config-fetch.js fetchConfig and copyConfig and switch-maint.js pushFile and
restoreStartup) and the config history (`go/internal/confighist`, the same
encrypted files config-history.js writes, with the vault's key):
`/api/config/fetch`, `/api/config/sync`, `/api/config/restore`,
`/api/config/history`, `/api/config/history/version` and `/api/tftp/status`.
A copy is done when its row says so (or, saving running, when
rlRunningCDBequalToStartupCDB does), or, since 2.61.0, when the switch's
rlCopyFinished trap reaches the Go server's trap receiver, whichever comes
first (config-fetch.js awaitCopyCompletion).

Since 2.60.0 the other copies too: `/api/firmware/stage` and
`/api/firmware/install` (the image held in memory as routes/maint.js holds
it, then `PushFile`), `/api/opc/fetch-flash` (`FetchFlashFile`) and
`/api/copy/capture-to-flash` (`CopyCaptureToFlash`). No Node route moves a
file over TFTP any more; `tftp-bridge.js` stays for the Node server's own
use until it leaves the bundle.

Since 2.61.0 the syslog and trap receivers (`go/internal/streams`, ports
of syslog.js, traps.js, trap-refresh.js and source-limit.js) and their
routes (`go/internal/api/streams.go`, routes/streams.js): UDP 514 and 162
(`SYSLOG_PORT`, `TRAP_PORT`), `/api/syslog/status`, `stream`, `messages`,
`collectors` and `configure` (`reads/syslog_write.go`, syslog-config.js),
`/api/traps/status`, `stream` and `messages`. Each message is kept under
`logs/syslog/` and `logs/traps/` as Node kept it, a trap that names a part
of the switch has the Go collector re-read that part, and the streams are
server-sent events as before. Informs are answered; SNMPv3 traps are not
read (net-snmp's receiver, with no users, did not read them either). Every
switch write is now the Go server's.

Since 2.62.0 the terminals (`go/internal/terminal`, a port of
routes/terminal.js and serial.js; `go/internal/api/terminal.go`): the
WebSocket the page opens for each SSH or console session (any upgrade
request, after the request guard), with the same frames (api/websocket.json),
the show tech-support capture, the five-minute idle close and the console
port bookkeeping; and `/api/sessions`, `/api/serial/ports` and
`/api/ssh/trust-key`. SSH uses x/crypto/ssh with the algorithms of
ssh-algorithms.js in their order and known-hosts.json as known-hosts.js keeps
it (trust on first use, a changed key refused); a switch that asks for the
password by keyboard-interactive is given it. The console uses
go.bug.st/serial (pure Go on Windows and Linux).

Since 2.63.0 ping and traceroute run from the switch (`/api/diag/ping`,
`/api/diag/traceroute/start` and `stop`; `reads/diag_write.go`,
switch-diag.js, with a traceroute the page left behind removed
`TRACE_CLEANUP_MS` after it started, 3 minutes), a capture's counters
(`/api/opc/status`), and the local routes: the saved switches
(`GET`, `PUT`, `DELETE /api/state`; `api/state.go`, routes/state.js and
credentials.js `publicState` and `mergeForSave`, written by
`internal/vault` as vault.js writes `state.enc`) and the dashboard layouts
(`GET`, `PUT`, `DELETE /api/layout/:host`, `layouts.json`).

Since 2.64.0 the updater (`go/internal/updater`, a port of updater.js,
update-progress.js, targz.js and update-boot.js's file helpers;
`api/update.go`, routes/update.js): `/api/update/status`, `check`,
`install`, `rollback` and `settings`, the daily check, and the same files
under `updates/` (`latest.json`, `settings.json`, `last-run.json`,
`timings.json`, `pending.json`). A release is downloaded, its SHA-256
checked, unpacked into `updates/staging/<version>/` and checked with the
new release's own `node scripts/self-check.js` (`SBS_NODE`; without Node,
its Go server with `-check`); then the Go server stops Node and exits 75.
The swap and the rollback stay in update-boot.js, which the launcher runs
before anything else (docs/UPDATE-PROTOCOL.md), and the launcher still
marks a new version good. Node's updater does not start when
`SBS_COLLECTOR_URL` is set.

Since 2.65.0 the page and its files (`api/static.go`, web.js): `public/`
as express.static serves it (index.html for a folder, a weak ETag, dotfiles
left out), the text files gzipped at once and Brotli-compressed in the
background, each kept with its own ETag and `Cache-Control: no-cache`, and
API answers of 8 KB or more gzipped for a browser that takes it. The app's
log is Go's too (`go/internal/applog`, logger.js): every line to the
console and `logs/app.log` (rotated as before), and `POST /api/log` puts
the page's errors there, secrets redacted. Node behind answers only what
the Go server does not.

SNMPv3 since 2.47.0 (`go/internal/snmpx/v3.go`: every method the Node server offers, AES-192 and
AES-256 with Cisco's key extension or Blumenthal's). Every route the page uses is now the Go
server's; what is left of Node is taking it out of the bundle.

## Layout

```
go/cmd/sbs-server      the program: PORT, SBS_BIND, stops when stdin closes under the launcher
go/internal/api        the HTTP server, guard, headers, credentials, the routes, Node behind (hybrid.go)
go/internal/terminal   the SSH and console terminals over the WebSocket (routes/terminal.js, serial.js)
go/internal/streams    the syslog and trap receivers (syslog.js, traps.js, trap-refresh.js)
go/internal/reads      the switch settings reads, one file per switch-*.js module, its writes in <module>_write.go
go/internal/health     the Health collection (health.js, collection.js, products.js)
go/internal/checks     the Health checks and their presets (checks.js)
go/internal/collector  the background collector, the probe, the server-side panels (collector.js, module-collection.js)
go/internal/store      history.json, the event log, rotation and atomic writes (history.js, events.js, rotate.js)
go/internal/snmpx      sessions, the gate, the walk (one subtree or columns together), value formatting
go/internal/mib        public/mib/oid-db.json (docs/MIB-DB.md)
go/internal/vault      state.enc (vault.js)
go/internal/applog     the app's log, logs/app.log (logger.js)
go/internal/updater    self-update: check, download, prepare (updater.js, update-progress.js, targz.js)
```

It runs from an install folder (its working folder, or `-app <folder>`)
and reads `public/mib/oid-db.json`, `rules/never-read.json` and the vault
there. `SBS_SNMP_REDIRECT=<host>=<addr>:<port>` sends a switch's SNMP
elsewhere under the same name (the recorded switch in the checks).

## How it is checked

- **The browser tests on the Go server alone, in CI** (`Browser tests (Go
  server alone)` job): `E2E_SERVER=go npm run test:e2e` runs every
  Playwright test against the Go server with no Node server behind it
  (`test/e2e/support/serve-go.js`), answering SNMP from the recorded
  switch through `scripts/snmp-agent.js`. Its reset uses two hooks the Go
  server offers only with `SBS_TEST_TOKEN` set: `settle` (a save the last
  test left running finishes first) and `flag-settings`.
- **Offline, in CI** (`Go pilot` job): `go vet`, `go test`, then
  `node scripts/go-pilot-check.js`. With each recorded switch on real SNMP
  (`scripts/snmp-agent.js`) it replays every parity case of the five routes
  against the pilot (a case whose setup calls a route Go does not serve
  yet, such as a traceroute read after its start, waits for that route),
  then sends a wider set of requests (`scripts/lib/go-pilot.js requests`:
  names, GETNEXT, walks of the system group, interface, entity, VLAN,
  address and LLDP tables, errors, the never-read refusal, a foreign Host
  and Origin, every settings read, the whole Health collection and five
  partial ones, the SNMP settings, flash and capture lists, a Refresh, the
  snapshot, the collector's status and a trap re-read) to the pilot and
  to the Node server and compares the answers. Before the cases and the
  comparison each server has the switch saved and read afresh, as the Node
  test app's reset does. An OID value whose first
  encoded number is 80 or more (the recordings' scrubbing put documentation
  addresses, `198.18.…`, into some) is decoded as net-snmp does, so those
  match too.
- **The writes, offline, in CI**: every parity case of a moved write
  route is run on the Go server, then on the Node server from the same
  recording, and the SET PDUs each sent (the agent's `/sets`) must be the
  same, in the same order, as well as the answers. Then a wider set of
  write requests (`scripts/lib/go-pilot.js writeRequests`: each variant
  of each route, the values each must refuse, and writes the recorded
  switch refuses) is sent to both servers the same way.
  `GO_PILOT_CASES=<regex>` runs only the cases whose route matches, and
  `GO_PILOT_WRITES=1` with it the matching write requests.
- **The writes, live**: each panel's switch test run with `@go`
  (`system@go`, `stp@go`, …, `docs/LAB-RUNNER.md`) makes its changes
  through the Go server with Node behind it, and `go-front` checks a write
  Go makes is read back by its collector.
- **Live, on the lab runner**: `scripts/switch-test-go-pilot.js` (test name
  `go-pilot`) builds the pilot, saves the lab switch in one install folder's
  vault, starts `node-server.js` and the pilot side by side from it, and
  sends both servers the same requests. Answers must match except what moves
  between two reads (counter and time values, the probe's CPU, PoE and
  uptime). A settings read is asked of Node, Go, then Node again, and a
  difference that also shows between the two Node answers is the switch
  moving, not the port; one that is left is asked again, three times in
  all, before it counts. An SFP module's analog readings (bias, light
  levels, temperature, supply) wander too fast even for that and are left
  out. Flash free space moves while the switch writes its logs and is left
  out. So does the MAC address table in a collection, where a device is
  learned or ages out between the two reads. A Health collection's time, and the time since the last one, differ
  by nature and are left out too, and so is its CPU input rate
  (`rlSctCpuRate`, packets a second reaching the switch's CPU, like the
  probe's): the collections are that traffic. Both collectors are held
  off (`COLLECT_INITIAL_DELAY_MS`), so the switch is read only when a
  request asks; a Refresh (a full collection with every panel) is compared
  the same way, without flash free space. The snapshot is compared offline
  only: live, each server's is its own last read, taken at another moment.
  Temperatures move a degree now and then, and a switch looking for its
  Plug and Play server switches between "pnpserver" and Cisco's cloud, so
  those are left out live too. Read only.
- **The bundle, in CI** on Linux and Windows: `scripts/check-bundle.js` runs
  `scripts/start-check.js` in the unpacked bundle, which starts the program
  the launcher would, checks the page and `/api/state` come from Node
  through Go and the `/internal` routes refuse a caller without the token,
  then closes its stdin and checks both servers stopped.
- **SNMPv3, offline**: `scripts/go-pilot-check.js` also starts a v3 agent
  (`scripts/lib/v3-agent.js`, net-snmp's, with one user for each pair of
  methods) and sends both servers the same v3 reads and the v3 targets they
  must refuse; the answers must match and Go must read the agent with
  every pair.
- **Go in front, live**: `scripts/switch-test-go-front.js` (test name
  `go-front`) puts the built server in an install folder's `bin/` with the
  lab switch saved, checks the launcher picks it, starts it as the launcher
  does, waits for the Go collector's first full read and for the running
  config it pulls through the Go server's TFTP receiver (UDP 69) to reach the config
  history, writes the time zone through Go and waits for its collector to
  read it back onto its snapshot, puts it back, and stops.
- **The receivers, live**: `scripts/switch-test-receivers.js` (test name
  `receivers`) starts the Go server in front the same way, with its
  receivers on UDP 514 and 162, points the lab switch's syslog and a v2c
  trap recipient at it, changes the time zone, and checks the syslog
  message and the clock trap arrive, the trap stream carries it, the Go
  collector re-reads the clock and both are kept under `logs/`; then puts
  everything back.
- **The terminal, live**: `scripts/switch-test-terminal.js` (test name
  `terminal`) starts the Go server in front the same way, adds a throwaway
  local user through it, signs in over the page's WebSocket (host key
  remembered on first use, then found again), captures show version and
  show clock as the tech-support button does, checks a wrong password is
  refused, and deletes the user.
- **The WebSocket, offline**: `scripts/go-pilot-check.js` opens the same
  sessions on both servers as test/api-contract.test.js does; the frames
  must be Node's, in Node's order, and fit api/websocket.json.

```
cd go && go build -o sbs-server ./cmd/sbs-server
node scripts/go-pilot-check.js go/sbs-server
```

## What it showed

- On the lab switch (C1300, 5 Dec 2026, run 47553651096) all 23 live
  checks passed: every answer matched Node's, walks included (ifTable 9,024
  rows, ifXTable 8,145, LLDP local data 1,254), at the same speed under the
  same 20-requests-a-second gate.

- The Go server read the vault the Node server writes, with the same key.
- Value formatting (counters, time spans, speeds, enums, MACs, port lists,
  addresses, text against bytes) needed care in three places to match:
  JavaScript's `toFixed` rounds a tie up where Go's would round to even,
  bad UTF-8 must turn into replacement characters as Node's decoding does,
  and net-snmp's error texts ("Request timed out", "NoSuchName: <oid>") are
  not gosnmp's.
- Everything else matched the recorded answers byte for byte.
