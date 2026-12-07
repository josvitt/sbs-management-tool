# The update and restart protocol

How an installed copy finds a release, takes it in, restarts into it, and
goes back when it fails, written as what each side must do and what each
file holds. `docs/SERVER-STANDARD.md` §12 says why it is built this way; this
page is the protocol itself, so a server in another language can take part
in it. The last section says what that means for the first release that is
not the Node server.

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
`sbs-management-tool-v<version>/`, holding the app (`git archive` of the
tagged commit) and its production `node_modules`, installed and complete.
Only plain files and folders count: links and devices are skipped when
unpacking, and a path that is absolute, has a drive letter or climbs out
with `..` stops it. At most 100 MB downloaded and 300 MB unpacked.

**What the installed updater checks in it**, in order (each must pass or
nothing changes):

1. Its SHA-256 equals GitHub's `digest` for the file (`sha256:<hex>` in the
   release's asset list), or, when GitHub gives none, the `.sha256` file's
   first word. With neither it is refused.
2. `package.json` at the top says `"version": "<version>"`, the tag's.
3. `node_modules/.package-lock.json` exists and lists `packages`.
4. `node scripts/self-check.js`, run with the installed app's own `node`
   from inside the unpacked folder, exits within 60 s and prints
   `self-check ok`.

Top-level names in the bundle that are protected (section 5) are deleted
from it before it goes in, so a release can never replace them.

A release with no bundle (one made by hand) falls back to GitHub's source
archive and `npm ci --omit=dev` in the unpacked folder; the release
workflow never makes one.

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
when nothing in it still needs the folder: no node-windows service
(`daemon/sbsmanagementtool.xml`), and no `daemon/sbs-service.exe` or one
whose `-version` is 2.75.0 or later. `pending.json` then also carries:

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
5 s otherwise; before that node-windows' wrapper, after any exit, waiting a
fixed 5 s), systemd (`Restart=on-failure`), and the tray's host (`-tray`, since
2.77.0; `start.bat`'s `-run` before; on 75 only, at once; `scripts/run.js`
before 2.74.0). The node-windows wrapper runs `node server.js` in the install folder; the
others run the program in `bin/`.

**At start, before the server starts** (the starter's update step,
`go/internal/updater/swap.go` `StartUp`; `update-boot.js` before 2.72.0),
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

"Restart" is the starter exiting 75, after which the launcher starts the
new `server.js` in the same process (at most 3 times in one process, then
it exits 75 itself).

**Confirming.** Once the new version has been serving for 60 seconds and
`package.json` says the version `applied.json` names, set
`"confirmed": true` and `"confirmedAt"` in it. The starter does this (the
Node launcher from 2.41.0 to 2.71.0): it asks the server's port over HTTP
every 2 s until anything answers, then marks the version good if the same
server process is still running 60 s later.

### The launcher and the starter (since 2.72.0)

`server.js` runs the launcher (`launcher.js`), which runs the starter, the
Go server's own program with `-start` (`go/internal/starter`): on Windows
from a copy in `updates/run/`, since the swap renames `bin/` and Windows
refuses that while a program in it runs. The starter does the steps above
and then starts the server program as a child process in the install
folder:

- **Started with** `SBS_LAUNCHED=1` in its environment, stdin a pipe from
  the starter, stdout and stderr the starter's. The starter is started the
  same way by the launcher.
- **Stopping.** The server stops (saving what it holds) when its stdin
  reaches end of file. The launcher closes the starter's on SIGINT or
  SIGTERM; the starter then closes the server's and ends it if it has not
  exited 10 s later. If the launcher is killed, nothing may keep running: on
  Windows the launcher's children are in libuv's job object and the
  server is in the starter's, each ended with its parent; elsewhere the
  pipes close, which is a stop.
- **Exit codes.** 75 from the server: the starter runs the start-up steps
  above again; when they changed the files it exits 75 and the launcher
  starts the new `server.js` in its own process (`startAgain`), otherwise
  the starter starts the server again (at most 5 times, then it exits 75).
  Any other code is the starter's exit code, and the launcher's.
- **The program** is the Go server built for the machine,
  `bin/sbs-server-<os>-<cpu>` (`launcher.program`, section 6); the starter
  is the same program with `-start`.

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
progress: the steps (`download`, `unpack`, `verify`, `dependencies`,
`selfcheck`, `restart`) with their times, and how long each took last time.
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
`go/internal/updater/boot.go` and in this list together (`test/storage-spec.test.js` checks they agree).

## 6. Handing over to a server in another language

Every installed copy runs the Node updater above, and it is that updater,
not the new release, that decides whether a release goes in. So the first
release whose server is not Node must still pass section 1 and start under
section 4, or the copies in the field cannot take it:

- **The service starts `node server.js`.** A Windows service installed
  before 2.73.0 (node-windows' `daemon/` wrapper) and a systemd unit set up
  before 2.74.0 do, and neither is replaced by an update (`daemon/` is protected; the unit file is
  outside the folder). So the release must have a `server.js` that Node can
  run. Since 2.41.0 it is the launcher above, which already starts the
  server as a separate program, so a release in another language changes
  only `launcher.program` and ships its program; the start, stop, restart
  and confirm path it uses has then run on every installed copy.
- **The swap is done by the old copy, everything after by the new one.**
  The version being replaced swaps the release in and then loads the new
  `server.js`. From then on, every start runs the new release's own
  bootstrap: it must do all of section 4 with these files, counting the
  starts and rolling back an unconfirmed version, and it must depend on
  nothing the release could break. Keeping `update-boot.js` as it is, run
  by the Node `server.js` before it starts the new program, does that.
- **The checks of section 1 still apply.** The release needs a
  `package.json` with its version, a `node_modules/.package-lock.json` that
  lists packages (node-windows must stay, since the Windows service runs
  `node_modules/node-windows/lib/wrapper.js` from the install folder), and a
  `scripts/self-check.js` that prints `self-check ok` once it has checked
  the new server will start (for a program, that it is there and runs on
  this machine).
- **The protected files stay where they are** and in their formats
  (`docs/STORAGE.md`): the new server reads `state.enc` with the same key.
- **Something must confirm the new version.** The launcher does (since
  2.41.0), once the server answers HTTP on its port and keeps running for
  60 s, so the new server only has to answer, or the bootstrap rolls it back
  on the fourth start.
- **The new server must stop when its stdin closes**, and exit 75 to be
  started again after it prepares an update.

2.47.0 is that release: it ships the Go server built for Windows and Linux
in `bin/`, `launcher.program` starts it with `node-server.js` behind it, and
`scripts/self-check.js` runs it (`-check`) before the swap, so a copy whose
machine cannot run it keeps the version it has. 2.67.0 started it alone.
Since 2.68.0 the release holds only what the PC runs (`ship` in
`scripts/build-bundle.sh`): the launcher's files, the Go server in `bin/`,
the page, and in `node_modules` only node-windows. Its
`scripts/self-check.js` checks the launcher's files load, the program runs
(`-check`), node-windows is there, and the page's script is the built one.

Since 2.72.0 the start-up steps of section 4, restarting the server and
confirming a new version are Go too: `server.js` runs the starter
(`sbs-server -start`), and `update-boot.js` is gone. The copies in the field
take 2.72.0 the old way: their Node launcher swaps it in and loads the new
`server.js`, which runs the starter, which counts the start and confirms
the version. A copy that goes back to an earlier release gets that
release's own `server.js`, `update-boot.js` and launcher back with it.
