# Rules as data

The rules the server applies to what it reads from a switch, kept as JSON so
a server written in another language reads the same files instead of copying
code. Nothing here is the user's data: the folder ships with every release
and an update replaces it.

| File | What it holds | Read by |
| --- | --- | --- |
| `never-read.json` | Objects no request may read, because reading them has crashed a switch. | `snmp-core.js` (the per-switch gate) |
| `proven-reads.json` | For each product line, the objects proven safe to read there, and the ones the app reads without proof yet. | `test/proven-reads.test.js` |

The product registry (lines, MIB files, model matching, MIB-proven features
and each PoE model's datasheet budget) is `public/mib/products.json`, beside
the MIB files, because the browser fetches it too. Its fields are below.

## never-read.json

`rules` is a list. Each entry:

| Key | What it is |
| --- | --- |
| `name` | The object's MIB name. |
| `column` | Its OID. A GET that names it, or anything under it, is refused before it is sent. |
| `skipFrom`, `resumeAt` | A GETNEXT or GETBULK that would start at or after `skipFrom` and before `resumeAt` starts at `resumeAt` instead, so nothing in between (the column among it) is asked for. |
| `near` | A GETBULK that starts under `near` and before `skipFrom` asks for one row a column: with more, the switch works out the rows that follow, and an empty table lets them run on into the column. |
| `seen` | Where it was found: `switch` (model), `firmware`, `date`. |
| `why` | What happened, in words. |

OIDs are dotted decimal without a leading dot; "before" and "after" are
SNMP order (arc by arc, numerically). A new entry gets a case in
`test/never-read.test.js` and a note in `docs/SWITCH-NOTES.md`.

## proven-reads.json

`products` holds one entry per product line that has a recording:

| Key | What it is |
| --- | --- |
| `evidence` | The read-only recordings it comes from: `recording` (its file), `recordedAt`, `model` and `firmware` (null where the recording scrubbed them), `varbinds`. |
| `objects` | `[name, oid]` for each object a switch of the line answered while the app read it, in OID order: reading these is proven safe on the line. `oid` is a scalar or a column of the line's own MIB database. Where that database does not define the object the switch answered for, the entry is the one instance answered (`switch001.210.1.0`), named from the nearest branch. |
| `notProven` | `[name, oid]` for each object the app reads on the line that no recording holds an answer for: an empty table answers nothing, and a read added after the recording has none in it. These are not known to be unsafe, only not proven. |

`node scripts/proven-reads.js` writes the file: it names every varbind of
each recording in `test/fixtures/live` by the line's MIB database, then
replays the app's own collection against the recording and lists each read
that starts at no proven object, under one or above one. The test fails when
the file is out of date, so a new read the app makes shows up in the diff,
in `notProven` until a recording proves it. It also fails if either list
holds an object `never-read.json` forbids. A new read-only recording
(`scripts/record-switch.js`) moves reads from `notProven` to `objects`.

## products.json (`public/mib/`)

| Key | What it is |
| --- | --- |
| `default` | The line assumed when nothing else says. |
| `products[].line`, `label` | The line's id (`C1300X`) and name. |
| `db` | Its MIB database, relative to `public/` (format: `docs/MIB-DB.md`). |
| `match` | Strings that identify the line in a model string; the longest that matches wins, so `C1300X` beats `C1300`. |
| `features` | What the line's MIB proves it has (`ospf`, `ptp`). |
| `models` | Optional. Each PoE model's datasheet PoE budget (`poeWatts`) and PoE port count (`poePorts`): the budget a switch is held to when it reports none, and the smallest of them is the floor below which a power source is a placeholder (`health.js`). |
