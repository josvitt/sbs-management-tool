# The Go server

`go/` is the app's server, written in Go. It began as a pilot beside the
Node server (2.42.0): read-only routes first, answering exactly as the Node
server did, then the collector, the writes, the receivers and the
terminals, with `node-server.js` behind it for whatever had not moved yet.
Since 2.67.0 it answers every route alone, since 2.68.0 the release holds no
Node server, and in 2.71.0 the Node server's code was deleted from the
repository, with the hybrid arrangement in the Go server that handed
requests to it. The contract it was held to stays: `api/`, `test/parity/`,
the files it keeps (`docs/STORAGE.md`) and the launcher's protocol
(`launcher.js`, `docs/UPDATE-PROTOCOL.md`).

## How it is started

`scripts/build-bundle.sh` builds `go/cmd/sbs-server` into the bundle's
`bin/` for Windows (x64) and Linux (x64, arm64): `sbs-server-<os>-<cpu>`.
`launcher.program` starts the one for its machine (`-app <folder>`,
`SBS_NODE` naming the Node that runs the launcher, which the updater checks
a downloaded release with). `scripts/self-check.js` runs it with `-check`
before an update is swapped in. The launcher also sets an old Windows
service definition to a fixed restart wait (`service-location.js`).

A few requests the Node server took and the Go server never mapped (a
SET varbind of a form it does not write, an SNMP settings change with a
field that is not text, a unit or row index that is not a number) are
refused with a 400 that says so. A PoE power cycle on a switch whose
config was saved saves it again, as the Node server did (2.71.0).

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
of the wrong JSON kind) was handed to Node; since 2.71.0 it is refused with a 400.
`/api/port/admin` (routes/ports.js) is Go's too: the SET of
`ifAdminStatus`, 1.2 s, then the admin and oper state read back. Since
2.52.0 `/api/port/poe` as well: PoE off, on, and a power cycle (off, 3 s,
on), with the port's state read back. A power cycle on a switch whose
configuration was saved re-saves it afterwards through the copy table and
its rlCopyFinished trap; until 2.71.0 Go handed that request to Node. A
group or port number that makes no OID is refused with a 400.

Since 2.53.0 the RADIUS and TACACS+ servers (`/api/aaa/radius`,
`radius/delete`, `tacacs`, `tacacs/delete`; `api/aaa.go`, routes/aaa.js
and aaa.js): the same row index and columns, the 409 warning before a key
goes out on a session without SNMPv3 privacy, and the varbinds mapped as
`/api/snmp/set` maps them, in one SET. A port number that makes no OID, or
a key that is not text, went to Node; since 2.71.0 it is refused with a 400.

Since 2.54.0 the reboot schedule and the next boot image
(`/api/maint/reboot`, `reboot/cancel`, `next-boot`; `api/maint.go`,
routes/maint.js and switch-maint.js), and deleting a flash file
(`/api/flash/delete`, routes/flash.js). A unit number that makes no OID
went to Node; since 2.71.0 it is refused with a 400.

Since 2.55.0 the packet capture settings (`/api/opc/configure`, `action`,
`delete`; `api/opc.go`, routes/opc.js and opc.js) and removing a syslog
collector (`/api/syslog/remove`, routes/streams.js). Pointing the switch's
syslog at the app (`/api/syslog/configure`) moved with the receivers
(2.61.0); since 2.71.0 its severity must be a number from 0 to 7.

Since 2.56.0 the SNMP settings changes, every `-apply` action of
`/api/snmp-config/:action` (`status-set`, `recipient-add`, `recipient-delete`,
`community-add`, `community-modify`, `community-delete`, `group-add`,
`group-modify`, `user-delete`, `target-row-delete`; `reads/snmpconfig_write.go`,
snmp-config.js `plan*` and `applyPlan`): the same plan of SET steps, run in
turn and stopped at the first required step the switch refuses, and the same
step log. A value JavaScript would read as an object's own property (a
`toString` access mode, say), a view or name that is not text, or an inform
timeout or retry count net-snmp would refuse to write went to Node; since
2.71.0 it is refused with a 400 (`SnmpConfigNeedsNode`).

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
Since 2.72.0 the swap, the rollback and marking a new version good are Go
too: the starter (`go/internal/starter`, `sbs-server -start`, with
`go/internal/updater/swap.go`), which `server.js` runs
(docs/UPDATE-PROTOCOL.md section 4).

Since 2.65.0 the page and its files (`api/static.go`, web.js): `public/`
as express.static serves it (index.html for a folder, a weak ETag, dotfiles
left out), the text files gzipped at once and Brotli-compressed in the
background, each kept with its own ETag and `Cache-Control: no-cache`, and
API answers of 8 KB or more gzipped for a browser that takes it. The app's
log is Go's too (`go/internal/applog`, logger.js): every line to the
console and `logs/app.log` (rotated as before), and `POST /api/log` puts
the page's errors there, secrets redacted.

SNMPv3 since 2.47.0 (`go/internal/snmpx/v3.go`: every method the Node server offers, AES-192 and
AES-256 with Cisco's key extension or Blumenthal's). Every route the page uses is now the Go
server's. Since 2.74.0 nothing on the PC needs Node: the Windows service
(2.73.0), `start.bat` (`-run`; `-tray` since 2.77.0) and the systemd unit (`-start`) run the
program in `bin/`. Node is left only for services installed before 2.73.0,
which run `server.js` through node-windows until `install-service.bat` is
run again, so every release still carries `server.js`, `launcher.js` and
node-windows.

Since 2.75.0 every release's programs carry the page (`public/`), the rules
and their version inside them (`go/internal/appfiles`, built with the
`bundled` tag by `scripts/build-bundle.sh`), and each release also offers
them alone: `sbs-management-tool.exe` and `sbs-management-tool-linux-*`.
A program uses the files on disk whenever its folder has `public/`, so the
folder download and a copy of the source work as before; with no
arguments (a double-click) a bundled program runs the app from its own
folder and opens the dashboard.

## Layout

```
go/cmd/sbs-server      the program: PORT, SBS_BIND, stops when stdin closes under the launcher
go/internal/api        the HTTP server, guard, headers, credentials, the routes, the browser tests' hooks (testhooks.go)
go/internal/terminal   the SSH and console terminals over the WebSocket
go/internal/streams    the syslog and trap receivers
go/internal/reads      the switch settings reads, one file per switch-*.js module, its writes in <module>_write.go
go/internal/health     the Health collection
go/internal/checks     the Health checks and their presets
go/internal/collector  the background collector, the probe, the server-side panels
go/internal/store      history.json, the event log, rotation and atomic writes
go/internal/snmpx      sessions, the gate, the walk (one subtree or columns together), value formatting
go/internal/mib        public/mib/oid-db.json (docs/MIB-DB.md)
go/internal/vault      state.enc
go/internal/confighist the config history
go/internal/cfgcopy    config copies and fetches over the switch's copy table and TFTP
go/internal/tftp       the TFTP receiver
go/internal/applog     the app's log, logs/app.log
go/internal/updater    self-update: check, download, prepare
```

It runs from an install folder (its working folder, or `-app <folder>`)
and reads `public/mib/oid-db.json`, `rules/never-read.json` and the vault
there. `SBS_SNMP_REDIRECT=<host>=<addr>:<port>` sends a switch's SNMP
elsewhere under the same name (the recorded switch in the checks).

## How it is checked

- **Its own tests, in CI** (`Go server` job): `go vet` and `go test`,
  including the vault and config history against `docs/STORAGE.md` with a
  file Node's crypto wrote.
- **The parity cases and the API contract, in CI** (`npm test`):
  `test/parity.test.js` replays every case under `test/parity/` against the
  Go server with each recorded switch on real SNMP
  (`test/e2e/support/serve-go.js`, `scripts/snmp-agent.js`), and
  `test/api-contract.test.js` checks its routes and answers against
  `api/openapi.json` and `api/websocket.json`. `test/snmpv3.test.js` reads a
  v3 agent (`scripts/lib/v3-agent.js`) with every pair of methods and checks
  the targets it must refuse.
- **The browser tests, in CI**: every Playwright test against the Go
  server (`test/e2e/support/serve-go.js`). Its reset uses two hooks the Go
  server offers only with `SBS_TEST_TOKEN` set: `settle` (a save the last
  test left running finishes first) and `flag-settings`.
- **The bundle, in CI** on Linux and Windows: `scripts/check-bundle.js` runs
  `scripts/start-check.js` in the unpacked bundle, which starts the program
  the launcher would, checks it answers, then closes its stdin and checks
  it stopped.
- **Live, on the lab runner**: every switch test (`docs/LAB-RUNNER.md`)
  makes its changes through the Go server (`scripts/lib/switch-test-kit.js`
  `startApp`). `go-front` checks the launcher picks the built server, its
  collector's first read, the config history and a write read back;
  `receivers` the syslog and trap receivers; `terminal` the SSH terminal
  over the page's WebSocket.

```
cd go && go build -o sbs-server ./cmd/sbs-server && go test ./...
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
