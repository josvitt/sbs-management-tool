# The Go pilot

`go/` is a first server written in Go: five read-only routes, answering
exactly as the Node server does. It is a pilot, not a release: no bundle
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

Every other `/api` path is a 404. Around them it does what every Node
request gets: the request guard (Host and Origin, `request-guard.js`), the
security headers, the 100 kB JSON body limit, and a request's missing
community filled in from the saved switch at the same address
(`credentials.js resolveTarget`), read from `state.enc` with `.state-key`
or `SBS_PASSPHRASE`. Requests to a switch go through the same gate: the
never-read rules (`rules/never-read.json`) and `SNMP_MAX_RPS`.

Not in the pilot: SNMPv3 (a v3 target is answered 400), writes, the
collector, WebSockets, logging to `logs/`.

## Layout

```
go/cmd/sbs-server      the program: PORT, SBS_BIND, stops when stdin closes under the launcher
go/internal/api        the HTTP server, guard, headers, credentials, the routes
go/internal/snmpx      sessions, the gate, the walk, value formatting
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
  against the pilot, then sends a wider set of requests
  (`scripts/lib/go-pilot.js requests`: names, GETNEXT, walks of the system
  group, interface, entity, VLAN, address and LLDP tables, errors, the
  never-read refusal, a foreign Host and Origin) to the pilot and to the
  Node server and compares the answers. The one difference it leaves out is
  in the recordings, not the servers: their scrubbing put documentation
  addresses into OID values (`198.18.…`), which BER cannot carry, and the
  two decode those bytes differently.
- **Live, on the lab runner**: `scripts/switch-test-go-pilot.js` (test name
  `go-pilot`) builds the pilot, saves the lab switch in one install folder's
  vault, starts `node-server.js` and the pilot side by side from it, and
  sends both servers the same requests. Answers must match except what moves
  between two reads (counter and time values, the probe's CPU, PoE and
  uptime). Read only.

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
