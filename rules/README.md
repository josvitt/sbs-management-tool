# Rules as data

The rules the server applies to what it reads from a switch, kept as JSON so
a server written in another language reads the same files instead of copying
code. Nothing here is the user's data: the folder ships with every release
and an update replaces it.

| File | What it holds | Read by |
| --- | --- | --- |
| `never-read.json` | Objects no request may read, because reading them has crashed a switch. | `go/internal/snmpx` (the per-switch gate) |
| `proven-reads.json` | For each product line, the objects proven safe to read there, and the ones the app reads without proof yet. | A record; `go/internal/snmpx/provenreads_test.go` checks it |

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
`go/internal/snmpx/neverread_test.go` and a note in `docs/SWITCH-NOTES.md`.

## proven-reads.json

`products` holds one entry per product line that has a recording:

| Key | What it is |
| --- | --- |
| `evidence` | The read-only recordings it comes from: `recording` (its file), `recordedAt`, `model` and `firmware` (null where the recording scrubbed them), `varbinds`. |
| `objects` | `[name, oid]` for each object a switch of the line answered while the app read it, in OID order: reading these is proven safe on the line. `oid` is a scalar or a column of the line's own MIB database. Where that database does not define the object the switch answered for, the entry is the one instance answered (`switch001.210.1.0`), named from the nearest branch. |
| `notProven` | `[name, oid]` for each object the app reads on the line that no recording holds an answer for: an empty table answers nothing, and a read added after the recording has none in it. These are not known to be unsafe, only not proven. |

A Node tool, `scripts/proven-reads.js`, wrote the file: it named every
varbind of each recording in `test/fixtures/live` by the line's MIB
database, then replayed the app's own collection against the recording and
listed each read that started at no proven object, under one or above one.
That tool and the recorder (`scripts/record-switch.js`) were removed with
the rest of Node in 2.84.0; the last commit that has them is
[04e42b4](https://github.com/josvitt/sbs-management-tool/tree/04e42b4342179595feb523f5addc080f18c71bd0/scripts).
The file is now a record kept by hand: a new read goes in `notProven` in the
same pull request. `go/internal/snmpx/provenreads_test.go` fails if either
list holds an object `never-read.json` forbids, or names a recording that is
not in the repository.

## products.json (`public/mib/`)

| Key | What it is |
| --- | --- |
| `default` | The line assumed when nothing else says. |
| `products[].line`, `label` | The line's id (`C1300X`) and name. |
| `db` | Its MIB database, relative to `public/` (format: `docs/MIB-DB.md`). |
| `match` | Strings that identify the line in a model string; the longest that matches wins, so `C1300X` beats `C1300`. |
| `features` | What the line's MIB proves it has (`ospf`, `ptp`). |
| `models` | Optional. Each PoE model's datasheet PoE budget (`poeWatts`) and PoE port count (`poePorts`): the budget a switch is held to when it reports none, and the smallest of them is the floor below which a power source is a placeholder (`health.js`). |
