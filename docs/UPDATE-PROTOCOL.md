# The update and restart protocol

How an installed copy finds a release, takes it in, restarts into it, and
goes back when it fails, written as what each side must do and what each
file holds. `docs/SERVER-STANDARD.md` §12 says why it is built this way; this
page is the protocol itself, so a server in another language can take part
in it. The last section says how the app moved off Node, and what that
left in the bundle.

Paths are relative to the install folder. Every JSON file under `updates/`
is written whole (a temp file, fsync, rename) and read as "missing" when it
cannot be parsed. Times are ISO 8601 UTC.

## 1. A release

A release is a GitHub release of the repository (`SBS_UPDATE_REPO`, default
`josvitt/sbs-management-tool`), tagged `v<major>.<minor>.<patch>`. It carries
three files:

| File | What it is |
| --- | --- |
| `sbs-management-tool-v<version>.tar.gz` | The bundle: what is installed. |
| `sbs-management-tool-v<version>.tar.gz.sha256` | `<64 hex>  <file name>\n`: its SHA-256. |
| `sbs-management-tool.exe`, `-linux-amd64`, `-linux-arm64` | The single program, for a first install by hand (since 2.75.0; the `.zip` of the folder was dropped in 2.79.0). |

**The bundle** is a gzip'd tar with one top folder,
`sbs-management-tool-v<version>/`, holding `package.json` (the version, written from the repository's
`VERSION` file) and
the program for each machine in `bin/` (`sbs-server-windows-amd64.exe`,
`sbs-server-linux-amd64`, `sbs-server-linux-arm64`), each carrying the page,
the rules and its version; since 2.80.0 nothing else but an empty
`node_modules/.package-lock.json` for older updaters (section 6). Built by
`scripts/build-bundle.sh`, checked by `go/cmd/check-bundle`.
Only plain files and folders count: links and devices are skipped when
unpacking, and a path that is absolute, has a drive letter or climbs out
with `..` stops it. At most 100 MB downloaded and 300 MB unpacked.

**What the installed updater checks in it**, in order (each must pass or
nothing changes):

1. Its SHA-256 equals GitHub's `digest` for the file (`sha256:<hex>` in the
   release's asset list), or, when GitHub gives none, the `.sha256` file's
   first word. With neither it is refused.
2. `package.json` at the top says `"version": "<version>"`, the tag's.
3. `bin/sbs-server-<os>-<cpu>` for this machine is there, and run with
   `-check -app <unpacked folder>` it exits within 60 s and prints
   `sbs-server ok`.

Top-level names in the bundle that are protected (section 5) are deleted
from it before it goes in, so a release can never replace them.

A release with no bundle (one made by hand) is not installed: Install says
the release has nothing to install from. The release workflow always
attaches one.

## 2. Checking

Once a day, the first time two minutes after start, and when the user asks:
`GET https://api.github.com/repos/<repo>/releases/latest`, no token. The
answer is kept in `updates/latest.json`:

```json
{
  "checkedAt": "2026-12-04T10:45:12.123Z",
  "error": null,
  "latest": {
    "version": "2.37.0", "tag": "v2.37.0", "name": "v2.37.0",
    "notes": "…", "publishedAt": "…", "url": "https://github.com/…",
    "bundle": {
      "name": "sbs-management-tool-v2.37.0.tar.gz",
      "url": "https://github.com/<repo>/releases/download/v2.37.0/…",
      "size": 31457280, "digest": "sha256:…", "sha256Url": "https://github.com/…"
    }
  }
}
```

A failed check sets `error` and keeps the last `latest`. `bundle` is `null`
when the release has none whose URL starts with
`https://github.com/<repo>/releases/download/`. An update is available when
`latest.version` is newer than the running `package.json` version, compared
as three numbers. `updates/settings.json` is `{ "autoCheck": true }`; with
`false` there is no daily check. A check never installs.

## 3. Preparing (while the app runs)

On the user's Install: download, check and unpack the bundle (section 1)
into `updates/staging/<version>/`. On any failure the staging folder is
removed and nothing else changes. On success, write `updates/pending.json`
and exit with code **75**:

```json
{ "action": "install", "version": "2.37.0", "from": "2.36.0",
  "staged": "staging/2.37.0", "at": "…" }
```

`staged` is relative to `updates/`. "Go back to the previous version" writes
`{ "action": "rollback", "at": "…" }` instead, and exits with 75 the same
way; it is allowed only while `applied.json` names a backup that exists.

### Single-file installs (since 2.75.0)

A folder with the program beside the data (`sbs-management-tool.exe`, no
`bin/` program: the single-file download) updates from the same bundle.
After the checks of section 1 pass on the whole staged release, the
updater keeps only the program for this machine, renamed to the install's
name, and `package.json` (`keepSingle`), so the swap replaces those two and
parks them in `updates/backup/<version>/` to go back to. The program carries
the page, the rules and its version (`go/internal/appfiles`, the `bundled`
build) and writes that version to `package.json` at start, so the version
logic is the same as a folder install's. Nothing in the install folder may
run from the program's own file while it is swapped: a double-click hands
over to `daemon/sbs-run.exe`, the service runs `daemon/sbs-service.exe`,
and both run the starter from `updates/run/`.

### Folder installs become single-file installs (since 2.78.0)

On Windows, a folder install (a program in `bin/`) prepares its update as
a single-file install does (`keepSingle`, named `sbs-management-tool.exe`)
when nothing in it still needs the folder: no `daemon/sbs-service.exe`, or
one whose `-version` is 2.75.0 or later. `pending.json` then also carries:

```json
{ "convert": true, "leaving": ["bin", "public", "start.bat", "server.js", "node_modules", "…"] }
```

`leaving` is every top-level name of the folder layout that is there
(`folderNames` in `go/internal/updater/convert.go`; never a protected
name, never a file the person added). The swap moves them out with the
other leaving names (section 4), so `applied.json`'s `leaving` holds them
and a rollback brings the whole folder back. After an install or rollback
swap the starter points the sign-in start (`HKCU\...\Run`, when it is on
for this folder) at the program now on disk. A starter that does not know
`leaving` ignores it, so the field is only written by 2.78.0 and later,
whose own starter does the swap.

## 4. Restarting

Exit code 75 means "start me again". Whatever runs the app starts it again
after it: the Windows service (since 2.73.0 `daemon\sbs-service.exe`,
`go/internal/service`, which runs the starter itself: at once on 75, after
5 s otherwise), systemd (`Restart=on-failure`), and the tray's host (`-tray`,
since 2.77.0; on 75 only, at once). Each runs the program of the version on
disk: the single program, or the one in `bin/` in a folder install.

**At start, before the server starts** (the starter's update step,
`go/internal/updater/swap.go` `StartUp`),
in this order:

1. **An unfinished swap.** If `updates/journal.json` exists, undo the renames
   it lists, newest first, delete `pending.json`, write `status.json`
   (`install-failed`), and restart. If a rename back fails, leave the
   journal for a person and carry on as is.
2. **`pending.json`**: delete it, then do what it says.
   - `install`: swap the staged release in (below), write `applied.json`,
     `manifest.json` and `status.json` (`installed`), delete `staging/`,
     restart.
   - `rollback`: swap the backup back in (below), restore the previous
     `manifest.json`, delete `applied.json` and `backup/`, write
     `status.json` (`rolled-back`), restart.
   - On a failure: `status.json` (`install-failed` or `rollback-failed`),
     delete `staging/`, carry on as the version that is there.
3. **A version not yet confirmed.** If `applied.json` has
   `"confirmed": false`, add one to `boots`. When that makes it 4 (three
   starts went by without the version being confirmed), roll back as above
   with the reason "did not stay running" and restart.

"Restart" is the starter exiting 75, after which what runs it (the service,
the tray's host, systemd) starts the new version's starter.

**Confirming.** Once the new version has been serving for 60 seconds and
`package.json` says the version `applied.json` names, set
`"confirmed": true` and `"confirmedAt"` in it. The starter does this: it asks the server's port over HTTP
every 2 s until anything answers, then marks the version good if the same
server process is still running 60 s later.

### The starter

The service, the tray's host and systemd run the starter, the program
itself with `-start` (`go/internal/starter`): on Windows from a copy in
`updates/run/`, since the swap renames `bin/` (or replaces the single
program) and Windows refuses that while the program runs. The starter does the steps above
and then starts the server program as a child process in the install
folder:

- **Started with** `SBS_LAUNCHED=1` in its environment, stdin a pipe from
  the starter, stdout and stderr the starter's. The service and the tray's
  host start the starter the same way.
- **Stopping.** The server stops (saving what it holds) when its stdin
  reaches end of file. On a stop (SIGINT, SIGTERM, or its own stdin closing)
  the starter closes the server's and ends it if it has not exited 10 s
  later. If the starter is killed, nothing may keep running: on Windows the
  server is in the starter's job object, ended with it; elsewhere the pipe
  closes, which is a stop.
- **Exit codes.** 75 from the server: the starter runs the start-up steps
  above again; when they changed the files it exits 75 and what runs it
  starts the new version's starter, otherwise the starter starts the server
  again (at most 5 times, then it exits 75). Any other code is the
  starter's exit code.
- **The program** is the single program, or in a folder install
  `bin/sbs-server-<os>-<cpu>`; the starter is the same program with
  `-start`.

### The swap

Moves are renames inside the install folder. Before each, the list of moves
done so far, this one included, is written to `updates/journal.json`
(`{ "at", "done": [{ "from", "to" }] }`); after the last, the journal is
deleted. If a move fails, the ones done are undone, newest first, and the
error stands.

- **Install.** Arriving: every top-level name in the staged folder.
  Leaving: the arriving names plus the names `manifest.json` lists (so a
  file the last release had and this one dropped goes too), each only if it
  exists and is not protected. Earlier `backup/` and `failed/` are deleted
  first, so one version is kept to go back to. Leaving names move to
  `updates/backup/<from version>/`, then arriving names move in.
- **Rollback.** What the update brought in moves to
  `updates/failed/<version>/`; everything in the backup moves back.

### The files

`updates/applied.json`, the last install, while it can be rolled back:

```json
{
  "version": "2.37.0", "from": "2.36.0", "at": "…",
  "backup": "backup/2.36.0",
  "leaving": ["…"], "arriving": ["…"],
  "previousManifest": { "version": "2.36.0", "names": ["…"] },
  "boots": 1, "confirmed": false, "confirmedAt": "…"
}
```

`updates/manifest.json`, what the installed release shipped:
`{ "version", "names": [top-level names] }`.

`updates/status.json`, what the last update step came to, for the Updates
window: `{ "at", "kind", "version"?, "from"?, "message"? }`, `kind` one of
`installed`, `rolled-back`, `install-failed`, `rollback-failed`.

`updates/last-run.json` and `updates/timings.json` are the Updates window's
progress: the steps (`download`, `unpack`, `verify`, `selfcheck`,
`restart`; before 2.80.0 also `dependencies`) with their times, and how long each took last time.
The version that starts after the restart ends the `restart` step: done
when it is the version the run installed, failed otherwise. They are
estimates only; a server that ignores them still updates correctly.

## 5. What an update never touches

These top-level names in the install folder are never moved, replaced or
deleted by an update, and are removed from a release before it goes in:

```
state.enc  state.enc.*  .state-key  logs  history.json  layouts.json
checks.json  known-hosts.json  config-history  updates  daemon  .npm  .git
```

and any name containing `.tmp-`. They are the user's data
(`docs/STORAGE.md`), the self-update's own files, and the Windows service
wrapper. A new store needs a new name here, in `protected` in
`go/internal/updater/boot.go` and in this list together (`go/internal/updater/docs_test.go` checks they agree).

## 6. How the app moved off Node

The app began as a Node server. 2.47.0 shipped the Go server beside it in
`bin/`, with a Node launcher (`server.js`, `launcher.js`) that started it,
2.67.0 let it answer every route alone, 2.71.0 deleted the Node server's
code, 2.72.0 moved the start-up steps of section 4 into the Go starter,
2.73.0 replaced node-windows' Windows service with the Go one, and 2.75.0
added the single program. Throughout, each release had to pass the checks
of the updater already installed, which was the Node one until 2.71.0.

Since 2.80.0 nothing the app runs, builds or ships uses Node: the bundle
holds only `package.json` and the programs, and the launcher, the `.bat`
helpers, node-windows and the updater's Node paths (an `npm ci` fallback,
`scripts/self-check.js`) are gone. What that leaves:

- **Updaters of 2.79.0 and earlier** also require
  `node_modules/.package-lock.json` to exist and list `packages`, so the
  bundle carries an empty one. It can go once no copy older than 2.80.0 is
  left. Those updaters then run `bin/`'s program with `-check`, as now.
- **A Windows service installed before 2.73.0, or a systemd unit set up
  before 2.74.0, runs `node server.js`**, which no release has any more.
  Such an install must have its service installed again
  (`sbs-management-tool.exe install-service`, or the unit file in the
  repository) before it updates to 2.80.0.
- **A folder install** (`bin/`) still updates: the bundle's `bin/` replaces
  its own, and on Windows it becomes the single program (section 3).
