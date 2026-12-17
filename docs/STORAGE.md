# Files the app keeps on disk

Every file the server writes, byte for byte where it matters, so a server
written in another language can read what this one left and leave what this
one reads. Each one lives in the install folder (the folder holding
the program), and an update never touches any of them (`protected` in
`go/internal/updater/boot.go`; `docs/UPDATE-PROTOCOL.md`). `go/internal/updater/docs_test.go` holds the
code to this page.

| Name | What it is | Format | Secret |
| --- | --- | --- | --- |
| `state.enc` | The saved switches and how to reach them | encrypted JSON | yes |
| `.state-key` | The key `state.enc` and `config-history/` are encrypted with | 32 raw bytes | yes |
| `.dashboard-key` | The dashboard key every API, terminal and stream call must carry (`go/internal/dashkey`) | 64 hex characters and a newline | yes |
| `state.enc.unreadable-<time>` | A state file that could not be decrypted, kept aside | as `state.enc` | yes |
| `config-history/<host>/<id>.enc` | Each running-config a switch had | encrypted text | yes |
| `last-read/<host>_<port>.enc` | Each switch's last full read, shown at once after a restart | encrypted gzipped JSON | yes |
| `history.json` | Metric samples over time | JSON | no |
| `layouts.json` | Each switch's dashboard arrangement | JSON | no |
| `checks.json` | Which Health checks run every 30 s, with the full read, or not at all | JSON | no |
| `known-hosts.json` | SSH host keys seen, trust on first use | JSON | no |
| `logs/app.log` | What the app did | text lines | no |
| `logs/events/<host>.log` | What happened to a switch | JSON lines | no |
| `logs/traps/<host>.log`, `logs/syslog/<host>.log` | Traps and syslog messages received | JSON lines | no |
| `updates/` | The self-update's own files | `docs/UPDATE-PROTOCOL.md` | no |
| `daemon/` | The Windows service: `sbs-service.exe` and its log `sbs-service.log` (`go/internal/service`) | program, text lines | no |

Times are ISO 8601 in UTC with milliseconds (`2026-12-04T10:45:12.123Z`)
unless a field says epoch milliseconds. JSON is UTF-8.

## How a file is written

- **A whole file** (`state.enc`, `history.json`, `layouts.json`,
  `checks.json`, `known-hosts.json`, each `config-history` file) is written
  to a sibling `<name>.tmp-<pid>-<base36 time>`, flushed to disk (fsync),
  then renamed over the target (`rotate.writeFileAtomic`). A reader sees the
  old file or the new one, never half. A leftover `*.tmp-*` is debris from a
  crash: ignore it.
- **A line store** (everything under `logs/`) is appended one line at a
  time, each line ending in `\n`. When the file has reached its size cap
  before an append, it is rolled: `<file>.<keep>` is deleted, each
  `<file>.<n>` becomes `<file>.<n+1>`, and `<file>` becomes `<file>.1`. So
  `.1` is the newest rolled file and the oldest lines are in the highest
  number. Caps are per file below.
- **A host in a file name** is the switch's address as the user typed it,
  with every character outside `A-Za-z0-9._-` replaced by `_`. In
  `logs/events/` leading dots also become `_`; in `config-history/` a name
  of only dots does.
- **A missing or unreadable file** is an empty store, never a reason not to
  start. `state.enc` is the exception: see below.

## .dashboard-key (who may call the API)

64 lowercase hex characters (32 random bytes) and a newline, mode 0600,
made the first time the server starts when it is missing, empty or shorter
than 16 characters. `SBS_DASHBOARD_KEY` (16 characters or more) is used
instead when set, and nothing is written.

Every request under `/api/` and `/internal/`, and every WebSocket upgrade,
must carry the key: in the `X-SBS-Key` header (a program), or in the cookie
`sbs_key_<first 8 hex of SHA-256(key)>` (the browser). Without it the
answer is 401 with `{"error": ...}`. The page and its files are served
without it. `GET /?key=<key>` (any path but `/api/`) sets that cookie
(HttpOnly, SameSite=Strict, Path=/, 400 days) and answers 303 to the same
address without `key`; a wrong key goes on with no cookie.

A Windows service install closes the folder to everyone but administrators
and the service, so `-service install` also writes a copy of the key for
the person installing to
`%AppData%\SBS Management Tool\dashboard-key-<first 12 hex of SHA-256(lower-cased folder)>`,
the file the tray and `-link` read when the folder's own is closed to them.

## state.enc and .state-key (the vault)

**Encryption.** AES-256-GCM. The file is

```
iv (12 bytes) | auth tag (16 bytes) | ciphertext
```

and the plaintext is the JSON below, UTF-8. A new 12-byte random IV every
write.

**The key**, 32 bytes, comes from one of two places:

- `SBS_PASSPHRASE` (or the older name `SWITCH_CONSOLE_PASSPHRASE`) set: the
  key is `scrypt(passphrase, salt, 32, N=16384, r=8, p=1)` where `salt` is
  the first 16 bytes of `SHA-256("switch-console-v1")`. The salt is a
  constant and must never change. Nothing is written.
- Otherwise `.state-key`: its first 32 bytes. When it is missing (or
  shorter), 32 random bytes are written to it first (mode 0600), before
  anything is encrypted under them.

**When it will not decrypt** (a wrong key or passphrase, a cut-off file),
the app starts with no saved switches and says why. Before it next saves,
it renames the old file to `state.enc.unreadable-<time>`, with `<time>` the
ISO time with `:` and `.` replaced by `-`, so the only copy is never
overwritten.

**The plaintext:**

```json
{
  "switches": [
    {
      "id": "9f2c4e1a7b3d5c60",
      "host": "192.0.2.10",
      "target": {
        "host": "192.0.2.10", "port": 161, "version": "2c",
        "community": "public"
      },
      "interval": 300,
      "productOverride": null,
      "ssh": { "host": "192.0.2.10", "port": 22, "username": "admin", "password": "…" },
      "console": { "path": "COM3", "baudRate": 115200 }
    }
  ],
  "activeId": "9f2c4e1a7b3d5c60",
  "savedAt": "2026-12-04T10:45:12.123Z"
}
```

| Field | What it is |
| --- | --- |
| `switches[].id` | 16 hex characters, random, given when the switch is first saved. |
| `host` | The address shown for the switch. |
| `target` | SNMP: `host`, `port` (161), `version` (`"1"`, `"2c"` or `"3"`). v1/v2c carry `community`. v3 carries `v3`: `{ username, authProtocol, authKey, privProtocol, privKey }`. Every saved switch has one with a `host`: a tab with no SNMP details (one used only for a console session, say) is not saved, and a switch (`host:port`) is saved once (`keepable`, go/internal/api/state.go). A file written before that rule is served without those entries, and the next save drops them. |
| `interval` | Seconds between full reads (the collector's cadence for this switch). |
| `productOverride` | A product line from `public/mib/products.json` chosen by hand, or `null` to detect it. |
| `ssh` | `{ host, port, username, password }`, or `null`. |
| `console` | `{ path, baudRate }` of the serial port, or `null`. |
| `activeId` | The switch that was open, or `null`. |

The secrets are `target.community`, `target.v3.authKey`,
`target.v3.privKey` and `ssh.password`. They never leave the server: the
API answers without them (`credentials.publicState`). The other fields of a
switch are kept as the browser sent them.

## config-history/

One file per stored version: `config-history/<host>/<id>.enc`, encrypted
exactly as `state.enc` (same key, same layout) and holding the running-config
as UTF-8 text. Folders are mode 0700, files 0600.

`<id>` is `<time>-<hash>`:

- `<time>`: the UTC time as `YYYYMMDDTHHMMSSmmmZ` (`20261125T104512123Z`).
  A version stored within the same millisecond as the newest one gets the
  newest one's time plus 1 ms, so ids sort by time.
- `<hash>`: the first 12 hex characters of the SHA-256 of the text.

A version is stored only when its hash differs from the newest one's. Only
the newest 50 (`SBS_CONFIG_HISTORY_KEEP`) per switch are kept; storing one
deletes the rest. A file whose name does not match
`^\d{8}T\d{9}Z-[0-9a-f]{12}\.enc$` is not a version. `SBS_CONFIG_HISTORY_DIR`
moves the folder.

Written by `go/internal/confighist`.

## last-read/

One file per saved switch: `last-read/<host>_<port>.enc` (the collector's
key `host:port`, made file-safe as above), written after each full read and
deleted when the switch is removed. Encrypted exactly as `state.enc` (same
key, same layout); the plain text is the read's time as 8 bytes (big-endian
epoch milliseconds) followed by the read's JSON gzipped, the `data` of
`GET /api/collector/snapshot`. Folder mode 0700, files 0600.

At start each saved switch's snapshot is this read, with
`data.restored = { at }` added, until the first full read of the run
replaces it. It is only shown: nothing is merged with it or read back into
it, and the first full read reads every setting again. A missing, damaged
or foreign file is no read.

Written by `go/internal/lastread`.

## history.json

```json
{
  "savedAt": "2026-12-04T10:45:12.123Z",
  "series": {
    "192.0.2.10": [
      { "t": 1764845112123, "cpu": 7, "poeW": 41.5, "cpuPps": 120, "temp": 48, "fan": 1 }
    ]
  }
}
```

One array per switch, oldest first. `t` is epoch milliseconds. Every other
key is optional and a number: `cpu` (percent), `poeW` (watts drawn),
`cpuPps` (packets a second sent to the CPU), `temp` (the highest sensor, °C),
`fan` (the worst fan: 0 unknown or none, 1 normal, 2 warning, 3 critical).
A sample has `t` and at least one of them.

A sample is added only when it is later than the newest one. The series is
then thinned by age: every sample from the last 7 days; older than that, a
sample is kept when it is at least 5 minutes after the last one kept, and
beyond 30 days at least an hour after. Samples are written at most every 20
seconds, and when the app stops.

## layouts.json

```json
{
  "192.0.2.10": {
    "panels": ["…"],
    "refresh": {},
    "console": { "path": "COM3", "baudRate": 115200 },
    "savedAt": "2026-12-04T10:45:12.123Z"
  }
}
```

A layouts.json that is not valid JSON is moved aside to
`layouts.json.unreadable-<time>` (logged), not overwritten by the next save.

Keyed by the switch's host. `panels` and `refresh` are the browser's own
and the server keeps them as sent (`PUT /api/layout/:host`). `console` is
`{ path, baudRate }` (115200 when none was given) or `null`. Written with two
spaces of indent.

## checks.json

```json
{
  "places": { "cpu": "full", "stp": "off" }
}
```

Only the checks moved from their usual preset are listed. A check is
`"fast"` (every collector tick, about 30 s), `"full"` (with the full read)
or `"off"`. The checks, their usual preset and which ones may not move or
be turned off are in `go/internal/checks`; an entry the list does not allow
is ignored when read. `SBS_CHECKS_FILE` moves the file.

## known-hosts.json

```json
{
  "192.0.2.10:22": {
    "fingerprint": "SHA256:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU",
    "firstSeen": "2026-12-01T09:00:00.000Z",
    "trustedAt": "2026-12-03T14:00:00.000Z"
  }
}
```

Keyed by `<host>:<port>`, the host in lower case. `fingerprint` is
`SHA256:` and the base64 of the SHA-256 of the raw host key, padding
removed, as OpenSSH prints it. `trustedAt` is there only once the user
accepted a changed key. A key not in the file is remembered on first
connection; a different key for a known host is refused until the user
trusts it. `SBS_KNOWN_HOSTS_FILE` moves the file. `go/internal/sshhost`
reads and writes it.

## logs/

**`logs/app.log`**, capped at 10 MB a file (`LOG_MAX_BYTES`), 5 rolled
files kept (`LOG_KEEP`). One line per entry:

```
[2026-12-04T10:45:12.123Z] [INFO] [collector] Full read done {"host":"192.0.2.10","ms":5230}
```

Level is `INFO`, `WARN` or `ERROR`; then the part of the app; the message;
and, when there is any, the details as one JSON object. The value of any key
that names a secret (matching
`pass(word|phrase)?|secret|token|community|^key$|^(auth|priv)Key$`, case
ignored, at any depth) is written as `"[REDACTED]"`.

**`logs/events/<host>.log`**, capped at 5 MB, 10 rolled files kept. One
JSON object a line, `{ at, host, type, ... }`:

| `type` | Other fields |
| --- | --- |
| `alert` | `state` (`raised` or `cleared`), `severity`, `area`, `message` |
| `reachability` | `state` (`down` or `up`); `error` when down |
| `reboot` | `fromTicks`, `toTicks` (sysUpTime before and after, hundredths of a second) |
| `config-change` | `hash`, `previousHash`, `bytes`; `version` (the `config-history` id) when stored |

**`logs/traps/<host>.log` and `logs/syslog/<host>.log`**, capped at 5 MB,
10 rolled files kept. One message a line, as JSON, in the shape the API
serves it (`/api/traps/messages`, `/api/syslog/messages` in `api/openapi.json`). `<host>` is
the address the message came from. That address is the packet's own and
easily forged, so each folder as a whole is also kept to 1 GB
(`SBS_STREAM_LOG_MAX_MB`): past it, the files changed longest ago are deleted,
when the receivers start and at most once a minute while messages arrive.
