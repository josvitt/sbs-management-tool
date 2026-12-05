# The Go pilot

`go/` is a first server written in Go: read-only routes, answering
exactly as the Node server does (five in 2.42.0; the switch settings reads
since 2.43.0; the Health collection since 2.44.0; the SNMP settings, flash
and capture lists since 2.45.0; the background collector since 2.46.0). It is a pilot, not a release: no bundle
carries it (`scripts/build-bundle.sh` leaves `go/` out), and installed copies keep
running `node-server.js`. Its job is to prove, before more is moved, that a
Go server can meet the contract the Node server set (`api/`, `test/parity/`)
on the files it leaves (`docs/STORAGE.md`) and under the launcher
(`launcher.js`, `docs/UPDATE-PROTOCOL.md`).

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

The `-apply` actions of `/api/snmp-config` are writes and answer 501 until
the writes move.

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
switch's full collection (`HoldForWrite`, `WriteStarted`, for when the
writes move). Not yet: the running-config change gate (it needs the TFTP
receiver) and the read-back after a write. `SBS_COLLECTOR=0` leaves it off.

The Node modules are written against net-snmp's loosely typed values (a
number, a Buffer, a string, null) and lean on JavaScript's conversions:
`Number(buffer)`, `String(undefined)`, `map[n] || String(v)`, a walked
value that is display text. `reads/js.go` gives those conversions their
JavaScript meaning, and `reads/reader.go` has the shared helpers
(`getScalars`, `walkColumns`, `getRows`, `presentTypes`), so each module is
ported line by line and reads the same objects in the same order.

Every other `/api` path is a 404. Around them it does what every Node
request gets: the request guard (Host and Origin, `request-guard.js`), the
security headers, the 100 kB JSON body limit, and a request's missing
community filled in from the saved switch at the same address
(`credentials.js resolveTarget`), read from `state.enc` with `.state-key`
or `SBS_PASSPHRASE`. Requests to a switch go through the same gate: the
never-read rules (`rules/never-read.json`) and `SNMP_MAX_RPS`.

Not in the pilot: SNMPv3 (a v3 target is refused), writes, WebSockets,
logging to `logs/`.

## Layout

```
go/cmd/sbs-server      the program: PORT, SBS_BIND, stops when stdin closes under the launcher
go/internal/api        the HTTP server, guard, headers, credentials, the routes
go/internal/reads      the switch settings reads, one file per switch-*.js module
go/internal/health     the Health collection (health.js, collection.js, products.js)
go/internal/checks     the Health checks and their presets (checks.js)
go/internal/collector  the background collector, the probe, the server-side panels (collector.js, module-collection.js)
go/internal/store      history.json, the event log, rotation and atomic writes (history.js, events.js, rotate.js)
go/internal/snmpx      sessions, the gate, the walk (one subtree or columns together), value formatting
go/internal/mib        public/mib/oid-db.json (docs/MIB-DB.md)
go/internal/vault      state.enc, read only
```

It runs from an install folder (its working folder, or `-app <folder>`)
and reads `public/mib/oid-db.json`, `rules/never-read.json` and the vault
there. `SBS_SNMP_REDIRECT=<host>=<addr>:<port>` sends a switch's SNMP
elsewhere under the same name (the recorded switch in the checks).

## How it is checked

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
  out. A Health collection's time, and the time since the last one, differ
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
