# Server Standard — Collection & Persistence

The companion to `MODULE-STANDARD.md`. That document is the single source of
truth for the **client** (how a panel paints, refreshes, writes, and looks);
this one is the single source of truth for the **server side** — how the app
collects from switches on its own, and what it keeps on disk.

The governing rules in `MODULE-STANDARD.md §0` apply here unchanged (never
theorize; use a helper or create and document one; survey before adding and
reconcile after; an error is not evidence of impossibility; read what the
system actually has). This document is their application to the server, and,
like the module standard, it is **derived from the code that already exists** —
the collector (`go/internal/collector`), the stores (`go/internal/store`), the
collection and probe paths (`go/internal/health`, `go/internal/collector/probe.go`),
the SNMP layer (`go/internal/snmpx`), the routes (`go/internal/api`) and the
switch reads and writes (`go/internal/reads`). Nothing here is aspirational.
Where the server's code is, package by package, is in §11.

---

## 0. The core principle — collection is the server's job, not the browser's

The app must behave the same whether or not a browser is open. A browser is a
**viewer**; it never drives collection. The authoritative poll loop runs on the
server, on a wall-clock cadence, against every saved switch, and persists what
changed. Closing the tab, switching devices, or the OS throttling a background
tab's timers must not change what the app collects or when.

This is the rule the old architecture broke: a browser `setInterval` drove
collection, so a backgrounded tab (whose timers the browser clamps to ~once a
minute) stretched a 5-minute poll to 5 hours. Any future work that reintroduces
a browser-driven collection loop is a regression against this principle.

---

## 1. The one collection path — `health.Collect` (go/internal/health)

There is exactly **one** function that builds an SNMP session, walks a switch,
and keeps the per-switch rate baseline: `health.Collect(db, target, mode, opts)`.
Both the HTTP handler (`POST /api/health`) and the server-side collector call
it. This is governing rule 4 (survey/reconcile) made concrete: there is no
second, parallel poller. A change to how collection works is made in this one
place and both callers inherit it.

- It throws on a session-build failure, and when the switch does not answer
  one cheap read (`sysUpTime.0`) made before anything else: the §2 rule,
  probe first, applied to this path too. Without it, a switch filtering SNMP
  or a wrong community cost minutes of per-table timeouts and came back as a
  "complete" collection with nothing in it (seen live: about 9 minutes). Once
  that read answers, it does **not** throw because individual tables fail —
  `health.collect` is resilient and returns a partial result with those tables
  empty (see §3). The session is always closed (`finally`).
- `previous` (the per-switch `lastCollection` cache) turns error counters into
  rates; it is keyed by `host:port`.

### 1a. How a table is read — the cheapest request that gives the same rows

`health.Collect` picks the read per table from two markers in `tableWalks`
(`go/internal/health/catalog.go`), and every choice falls back to the plain walk when the switch
answers differently:

- **Named columns are walked together.** `snmpx.WalkColumns` takes a list
  of column OIDs and walks them in one GETBULK stream: each request
  carries every column still open, the open columns share `maxVarbinds`
  (40) and a tooBig reply halves it. The subtree
  boundary, `maxRows` and the no-advance guard apply **per column**, exactly as
  for one OID, and rows come back column after column. An error status on a
  combined request re-walks the open columns one at a time; without GETBULK
  (SNMPv1, `next` mode) the columns are walked in turn.
- **`perPort: 'ifIndex' | 'bridgePort'` tables are fetched for the interfaces
  that exist.** These tables answer for every slot of the ifIndex space (424
  rows on a 24-port C1300 against 40 interfaces in rlifPresentTable; see the
  live fixture). `interfaces` is read first; its indexes are GET for each
  column in batches of `getBatch` (40). Bridge-port tables use the bridge ports
  whose `dot1dBasePortIfIndex` maps to an existing interface: the mapping is
  read by GET on the ifIndexes (bridge port = ifIndex on these switches) and,
  if any answer maps elsewhere or none answers, dot1dBasePortTable is walked
  whole and its mapping used. A per-port table that answers no GET at all is
  walked. A targeted refresh (`only`) takes the interface list from this
  refresh when it reads `interfaces`, else from the last full collection
  (`previous.interfaces`), else from one walk of `rlifPresentName`.
- **`settings: true` tables are carried between full reads.** A collection
  given the previous copy (`reuse`) takes it instead of reading them and lists
  them in `data.carried`; `health.SettingsTables` gives the list. The collector
  decides when (§3).

A new table states whichever marker fits; a per-port table that is not marked
costs a walk of the whole ifIndex space every cycle.

## 2. The reachability probe — `collector.RunProbe` (go/internal/collector/probe.go)

`RunProbe(db, target, plan)` is a single-PDU GET of sysUpTime, CPU, PoE, the
config-saved flag, and cpu-pps. It never rejects; it resolves
`{ reachable, uptime, cpu, poeW, cpuPps, configSaved, ms, error?, scalars? }`. It is shared
by `POST /api/ping` and the collector. The collector passes the Health checks'
plan (§3e): `plan.probe` leaves out a number whose check is not in the
30-second preset (it comes back null), and `plan.scalars` are read in a second
GET over the same session, only once sysUpTime has answered, so a scalar a
model lacks never makes the switch look unreachable.

**Why a probe gates every collection.** `health.Collect` returns a partial even
against a dead host, so "collect failed" is *not* a reachability signal. The
probe is. And a full collection is dozens of sequential walks; firing that at a
host that isn't answering wastes a long series of timeouts. So the collector
**probes first**: unreachable → record the event and stop (one PDU spent);
reachable → run the full collection. Reboot and the config-saved flag are read
from the probe (cheap, and available even when the subsequent full collect
comes back partial).

## 3. The collector — `go/internal/collector` (the loop + change detection)

The collector owns the **loop** and the **change detection**, and owns **no
SNMP or vault wiring** — everything that touches a switch or the vault is
injected through `collector.Deps` (the probe, the collection, the config
fetch, the saved switches). This keeps the scheduler testable without a
switch (see `MODULE-STANDARD §0.2`: correctness over time — there is an
offline harness) and keeps the collector from depending on `go/internal/api`.

**Two cadences (this matters for the metric graph).** Each switch has a
self-rescheduling per-switch timer that ticks at the fast metric cadence
`METRIC_PROBE_MS` (default **30 s**). Every tick does the cheap single-PDU
`probe` — reachability, reboot, the config-saved flag, and a CPU/PoE/cpu-pps
history sample. This is the fine-grained pulse the graph needs, and it is as
cheap as the old browser ping. **Additionally**, when a switch's own interval
has elapsed (the per-switch interval, default 300 s via `COLLECT_INTERVAL_MS`),
that same tick also runs the **full collection** — every table, `buildAlerts`,
the temperature and fan-state readings, and the config gate — and refreshes the
snapshot. So metrics land every ~30 s while the heavy walk stays at 300 s.

Collapsing these into one cadence is the mistake to avoid: sampling metrics only
on the full collection makes the graph 10× coarser (the Stage-2 regression this
restores); running the full walk every 30 s breaches §B5a. Keep them split. A
switch's first tick runs a full collection immediately (`lastFullAt` is 0), and
a manual nudge forces one (`opts.full`). Ticks are staggered at startup
(`COLLECT_PACE_MS`) so N switches don't fire at once, and the in-flight guard
means a switch is never polled twice at once.

**Saved-switch changes.** `Reload()` (called from `PUT /api/state`) prunes a
removed switch's timer/snapshot/state and schedules a new switch's first tick
soon (~0.8 s) so it starts collecting promptly. The per-switch interval is read
live each tick, so an interval change takes effect on the next tick with no
rescheduling.

**Per-switch snapshot cache.** The latest result per switch
(`{ at, host, target, data?, probe?, error? }`) is held in memory and served by
`GET /api/collector/snapshot` and summarised by `GET /api/collector/status`.
This is what a browser reads instead of walking the switch itself (Stage 2).

**Settings tables are carried (`deps.settingsTables`).** A full collection
passes the last copy of the settings tables as `reuse` unless something may
have changed them: a reboot, a saved/unsaved flag flip, a config trap
(`FlagConfigChange`), a successful SNMP write from the app
(`FlagSettingsChange`, wired from `snmpx.OnSwitchWrite`), a manual
Refresh, the switch answering again after it stopped (SNMP turned off and on,
or the link down: traps sent meanwhile were lost), or an age of
`SETTINGS_MAX_AGE_MS` (default 1 hour). Each of those
bumps a per-switch generation; a full read records the generation it started
at, so a change during a collection is not lost.

**Manual refresh = `Nudge(target)`.** Polls one switch out of cycle and returns
its fresh snapshot (`POST /api/collect/now`). If a poll of that switch is
already running, it waits for it: a full collection that lands is returned as
is; after a probe-only tick it runs the full poll. The browser's "Refresh" nudges the
server to poll now; it does not walk the switch directly — the single polling
authority stays on the server.

**Trap-driven targeted refresh = `Refresh(host, parts)`.** `go/internal/streams/refresh.go`
is the one list of trap -> the part of the switch it changes: health tables
(read as a partial collection), server-side modules (`go/internal/collector/modules.go`
keys) or one part of one (`partReaders`: "system.time" for the clock traps,
"ports.security" for a port lock; the collector puts it into the module as last
read and answers with the whole module), single ports (a trap that names its port, by an ifIndex varbind or by name in
its rndErrorDesc text, e.g. "gi1/0/2", reads only that port's rows of its
`portTables`: its status and speed with one GET, `health.ReadPortRows`,
and its rows of per-port tables through `health.Collect` (`only`, `onlyPorts`,
`known`), labelled from the last collection and merged by index; a name the
switch does not have, or more than 8 ports at once, reads the tables whole),
or `full`. Every notification in the C1200/C1300 MIBs is either listed
or named there as changing nothing the app shows. The trap receiver
(`go/internal/streams`) puts the answer on the message as `refresh`, so the
live trap stream carries it to the page. The server's trap handler
(`go/internal/api/streams.go`) calls `collector.Refresh` at once, with or
without a browser open, and the read lands on the snapshot (summary and
alerts wait for the next full collection; that is why environment and stack
traps are `full`). The page asks for the same part
(`POST /api/collect/refresh`) and is given that read: requests while it waits
or runs join it, a request covered by a read in the last `TRAP_REFRESH_FLOOR_MS`
(10 s) is answered from it, so the switch is read once per change however many
pages are open. The read waits for a write hold and a running poll and sits in
`inflight` itself. A module read that also holds health scalars returns them
too (`scalarsFromModules`: Clock and time servers carries the Overview's clock
scalars).

### 3b. The client is a viewer (Stage 2 cutover)

The browser no longer walks the switch on a timer. The contract:

- **Periodic refresh** (the auto countdown) calls `syncView(s)` → `GET
  /api/collector/snapshot` and renders it. No switch contact. The page sends
  the `collectedAt` it shows as `have`; when the server still holds that
  collection it answers `{ unchanged: true, at }` and the page only updates
  reachability and the metric graph, with no download or repaint. If the tab is
  backgrounded and its timer is throttled, only the VIEW lags; the server keeps
  collecting, so data integrity never depends on the browser.
  `have` is the `collectedAt` marked `~first` for a first read's health tables
  shown before its settings (`data.firstPart`) and `~kept` for the read kept
  from before a restart (`data.restored`, `last-read/` in STORAGE.md); while
  the page shows either it asks again every 3 s. With `delta=1` a newer
  collection comes as `{ delta: true, base, data, removed }` when the server
  remembers sending `base` (its last four per switch, by a hash of each
  top-level part): `data` holds only the parts that changed, `removed` names
  the parts that went, and the page lays them over the read it holds. A page
  whose read is not `base` asks again for the whole one (`go/internal/api/snapdelta.go`).
- **Manual Refresh** and **first open** call `syncView(s, { nudge: true })` →
  `POST /api/collect/now`, so the user gets an immediate fresh poll — through
  the server, which stays the single polling authority.
- **The 30s probe** reads reachability from `GET /api/collector/status` and
  refreshes the metric graph from `GET /api/history`. It does not ping the
  switch, and the browser no longer POSTs history (the collector persists it).
- **Trap-driven refreshes go through the server** (`trapRefresh` ->
  `POST /api/collect/refresh`, §3), joining the read the server makes for the
  same trap.
- **Writes and on-demand module loads stay
  live** (`snmpSet`, `refreshTables`, `loadHealth`) — they are user/event
  initiated and must reflect at once (MODULE-STANDARD §B6); they are small,
  bounded bursts, not a periodic loop. The one-shot credential check at connect
  (`/api/ping`) also stays.
- `applyFullHealth(s, body)` is the single render path, used identically by a
  live `loadHealth` and by a snapshot `syncView`.

A future change must not reintroduce a browser-driven periodic switch walk; add
to the server collector instead.

### 3a. The SNMP cost budget still governs (MODULE-STANDARD §B5a)

Each switch still sees only its own full walk once per interval, and every
request to it — walks, GETs, SETs, the probe, from any session — passes one
per-switch spacing gate in `buildSnmpSession` (`SNMP_MAX_RPS`, default 100
requests a second), so no mix of loads can exceed the ~100 pps budget. The pacing gap paces the **server's fan-out** across switches, not
any one switch's load. Since v1.6.0 the loop collects **every** panel's data
(§3c); nothing is left for a panel to load when it opens.

### 3a-ii. Objects no request reads (`rules/never-read.json`, go/internal/snmpx)

The same gate keeps every request away from the objects whose reading has
crashed a switch, so the app's own reads, a write's read-back and the MIB
explorer are all covered without each knowing the list:

- A **GET** that names one is refused before it is sent.
- A **GETNEXT or GETBULK** that starts between an entry's `skipFrom` and
  `resumeAt` starts at `resumeAt`: the rows in between, the dangerous column
  among them, are never asked for.
- A **GETBULK** that starts under the entry's `near` and before `skipFrom`
  asks for one row a column. A GETBULK makes the switch work out the rows
  after the last one it names, and the app throwing those rows away does
  not stop the switch reading them: a bulk walk of a short table ran on into
  the next table's columns.

The list is data, `rules/never-read.json` (fields in `rules/README.md`). The
one entry today is rlSshServerAuthorizedUserPublicKeyFingerprintAlgorithm
(V.78.2.5.1.2; see SWITCH-NOTES "SSH user keys"). A new object found to crash
a switch gets an entry there and a case in `go/internal/snmpx/neverread_test.go`; a reader near
one also reads in a way that cannot reach it on its own (`readKeyFragments`
in `go/internal/reads/access.go` walks one column by GETNEXT).

### 3a-i. Every full read reports its cost

Each full read is timed by the collector, with the number of requests the
switch saw (`snmpx.RequestsSent`, counted at the per-switch gate, so the
server-side panels are included). It is logged as `Full read done`
(`{ host, ms, requests, settings }`) and put on the collection as
`readStats`; the Connection page shows the last one under the read schedule.
A slow switch is then something you can read off the page or the log, not
something to guess at.

### 3c. Server-side panels in the collection (`go/internal/collector/modules.go`)

SNMP configuration, Flash files, Packet capture and the settings panels are
server-side views, not health tables. `collector.CollectModules(db, target, keys)` reads
them over one session, one after another, with the same functions their routes
use (`snmpConfig.readAll`, `listFlash`, `listCaptures`, `readMaint`,
`readSystem`, `readPorts`, `readStp`, `readSecurity`, `readIpv6`, `readQos`,
`readDhcp`, `readMonitor`, `readLogs`, `readWatch`, `ReadStats`), and the collector attaches them to the full
collection as `snmpConfig`, `flash`, `captures`, `maint`, `system`, `ports`,
`stp`, `security`, `ipv6`, `qos`, `dhcp`, `monitor`, `logs`, `watch` and `stats` (`deps.modules`): `captures`, `logs`, `watch` (drop counters and hardware table use, which move) and `stats` (the Watch > Statistics counters) on every full collection, the rest under the
settings rule (§3), otherwise carried from the previous collection.

When the collector records the modules for a later read-back (`raw`), the list of present interfaces (`presentTypes`, read once per session and shared) is read first and its answers start every module's recording, so a reader that found the list already cached still has it when §3f replays it.

The switch modules behind them (`go/internal/reads`) share their SNMP
plumbing: writes go through `go/internal/reads/write.go` (`SetVarbinds`, the
varbind builders, `TryForms`, and the `CheckVlan` / `CheckIfIndex` input
checks), reads through `go/internal/reads/reader.go` (`GetChunk`,
`GetScalars`, `WalkSubtree`, `WalkColumns`) and the value converters in
`js.go`, and their routes through
`go/internal/api/reads.go` and `writes.go` (`readRoute`, `writeRoute` with
the write hold). A module does not keep its own
copy of any of these.
`snmpConfig.readAll` walks each of its nine tables once and builds all six lists
from them. The browser hands them to the panels (`adoptCollectedModules`); a live
read a panel made after that collection (a write's re-read, the 15 s capture
counter while a capture runs) is kept. A full collection is marked
`complete: true`, which tells the panels nothing is left to load on open.

### 3d. Writes hold the collection (`go/internal/api/writes.go`, `collector.HoldForWrite`)

This firmware has crashed when a full multi-table read lands on top of a
config-touching SET, and one change from the dashboard is several SETs in a
row. The browser's `writeBusy` flag only stops the browser's own refreshes, so
the server holds its own collection too:

- Every route that writes to a switch takes the write hold (`writeRoute`
  does it; for snmp-config, only the `*-apply` actions). Before the route
  runs, it calls `collector.HoldForWrite(host)`.
- That holds the switch's **full** collection until `WRITE_QUIET_MS` (15 s)
  after the latest write, and waits (at most `WRITE_WAIT_MAX_MS`, 30 s) for a
  poll of that switch that is already running. The cheap 30 s probe still runs,
  so reachability and the metric graph keep going.
- The hold stands for as long as the route is still working
  (`collector.WriteStarted`, ended when the response finishes or the
  connection closes, capped at `WRITE_ACTIVE_MAX_MS`, 30 min), and
  `WRITE_QUIET_MS` after it. A firmware push, a config restore or a capture
  export takes minutes; a hold timed only from the start ran out 15 s in.
- A route that has the switch copy a file (config fetch, pcap fetch) is a
  write too: the copy is a SET on rlCopyTable.
- A manual Refresh (`Nudge`) during a hold waits for the hold to end, then reads.
- A write never waits for the background config pull (§4's change gate). That pull
  can sit for 90 s on a file that never arrives (a firewall on the server's UDP 69),
  so `HoldForWrite` drops it: the pull's `giveUp` channel closes, `cfgcopy.FetchConfig`
  removes its copy row and answers `ErrGaveUp`, and the pull is owed again at the next
  full read after the hold. No pull starts during a hold. A config fetch the user asked
  for (backup, compare) is never dropped.
- A new write route takes the hold too (use `writeRoute`). `go/internal/collector`'s tests cover it.

### 3e. The Health checks' presets (`go/internal/checks`, `checks.json`)

Every check the app makes runs in one of two presets that are the
collector's two cadences: **every 30 seconds** (`fast`, each
tick) and **with the full read** (`full`, the switch's interval). The user
moves checks between them, or takes one out of both (`off`), from Edit checks
on Health's Checks card (the card itself lists the checks the six readings
above it do not show, with no preset headings); the choice is app-wide and kept in `checks.json` (only what
differs from the usual preset), written through `store.WriteFileAtomic`.
`go/internal/checks` is the ONE list: each check's label, rule, usual preset, and what
it needs. Its usual presets are the behaviour before 2.2.0.

- **Probe checks** (CPU, PoE power, CPU input rate, Configuration saved) are
  numbers the probe reads. In `fast` the probe reads them; in `full` they are
  sampled into the metric history from the full read (`rlCpuUtilDuringLast5Minutes`,
  `summary.poeUsedW`, `rlSctCpuRate`, and the saved flag feeds the config gate
  from there, §5); `off` reads nothing. Answering and Uptime are `fixed`
  (sysUpTime is the probe); Configuration saved is `required` (the config
  gate and the unsaved bar depend on it), so it can move but not go off.
- **Finding checks** own the findings `buildAlerts` makes (`owns`; the page no
  longer matches findings itself). In `fast`, each tick between full reads
  runs `fastChecks`: the probe reads their scalars (`plan.scalars`) and one
  partial read through `collectHealthFor({ only })` brings their tables
  (`plan.tables`; skipped while a write holds the switch, §3d); both go on the
  data the snapshot carries, and `buildAlerts` judges it again. Port errors in
  `fast` keep their own baseline (`state.errBase`) so the rate is per tick.
- **Placing the findings** is `checks.placeFindings(fullAlerts, fresh, plan)`,
  used by the collector and `POST /api/health`: a `full` check keeps the full
  read's findings, a `fast` one this tick's, an `off` one none; each is tagged
  `check: <id>`, and a finding no check owns stays with the full read. The
  event log (§4) is diffed on the placed list, so a `fast` check's finding is
  raised or cleared within a tick and an `off` check raises nothing.
- **The page** reads `GET /api/checks` and changes presets with
  `POST /api/checks { places: { id: place }, reset? }` (a fixed or required
  check refused with 400). Between full reads the snapshot carries the
  latest 30-second judgement as `snap.checks = { at, alerts, scalars, tables }`;
  `GET /api/collector/snapshot` adds it to the short `unchanged` answer when
  the page's `checks` (its `at`) is older, so the card follows every tick
  without downloading the whole collection. The probe's saved flag is used to
  judge but never written to the data: the page keeps its own rule for that
  flag after a write.

### 3f. A write is read back, and only what it wrote (`collector.afterWrite`, `module-collection.readBack`)

A page shows the snapshot when it opens, and a write changes what the
snapshot should show. Flagging the settings for the next full collection
alone left a reload, or another window, showing the value from before the
write for up to the switch's interval. So every successful SET is read back
at once, as cheaply as the switch allows:

- `onSwitchWrite(fn(host, varbinds))` hands the collector the varbinds sent.
  `afterWrite` flags the settings as before and gathers the OIDs; one second
  (`WRITE_READBACK_DELAY_MS`) after the last SET of a burst it calls
  `readBack`.
- `readBack` makes **one GET of the written OIDs** and nothing else. Its
  answers patch the health tables and scalars holding those columns and
  indexes, in the shape `health.collect` keeps them.
- A module's data is not raw varbinds, so the module is **worked out again by
  its own reader**, replayed against what the switch answered for its last
  read (`collectModulesFor` keeps it per module in `st.moduleRaw`: the
  varbinds, and every request asked) with the write and the GET's answers put
  in (`recordedAgent`, writable). The replay asks the switch nothing. If the
  reader asks for anything its last read did not (rows added or removed move
  a walk's requests, a mode change sends it to other tables), the replay
  cannot answer for the switch and the module is read again through
  `refresh(host, { modules })` instead. A changed value costs one GET; an
  added or removed row costs that module's read.
- The next full collection still re-reads the settings and stays the
  authority. `go/internal/collector/readback_test.go` counts the switch's requests.

## 4. The event log — `go/internal/store/events.go`

An **event** records what changed and when — distinct from `app.log` (what the
*app* did) and from the metric history (numbers over time). It is what a
returning operator reads to see what happened while no browser was open.

Storage: one rotating JSONL file per switch under `logs/events/<host>.log` via
the shared `rotate` helper. API: `record(host, event)` and
`recent(host, { limit, type, since, generations })`; served by `GET /api/events`.

Event types the collector emits:

| type | when | key fields |
|---|---|---|
| `reachability` | probe fails / recovers | `state: down\|up`, `error?` |
| `reboot` | sysUpTime went backwards | `fromTicks`, `toTicks` |
| `alert` | a `buildAlerts` alert appears / disappears | `state: raised\|cleared`, `severity`, `area`, `message`, `initial` (true on a raise from the switch's first judgement since the app started: it was there already) |
| `config-change` | gated running-config content diff (see §5) | `hash`, `previousHash`, `bytes`, `version` (the config-history id, when stored) |

**Alert identity must be churn-free.** Alert messages carry live numbers
("CPU at 85%"), so raised/cleared is diffed on a **signature** that blanks the
numbers (`area + '|' + message.replace(/\d+(\.\d+)?/g,'#')`), kept per switch in
`state.alertSigs`. Without this, every cycle would clear-and-raise the same
ongoing alert as its number ticked. A new feature that adds alerts inherits this
automatically; do not diff on the raw message.

### 4a. Windows notifications (`go/internal/notify`)

Every recorded event is offered to the notification feed (`Events.OnRecord`).
It keeps, in memory, the latest 100 worth a notification: a switch not
answering and answering again, a restart, and a critical alert raised (not
`initial`) or cleared. Warnings stay on the dashboard. A restart asked for from
the app (`POST /api/maint/reboot`) holds back the not-answering and
answering-again pair for 15 minutes from when it is due; a cancel lifts that.

The icon by the clock (`go/internal/desktop`, `-tray-run`) asks
`GET /api/notifications?boot=&after=` every 15 seconds with the dashboard key
and shows each batch as one Windows notification (`notify.Summary`); a click
opens the dashboard. "Show notifications" in its menu turns them off for that
user (HKCU `Software\SBS Management Tool`, `Notifications-<folder key>`). The
server shows nothing itself. A service has no desktop, so `-service install`
also copies the program to the installing person's
`%LocalAppData%\SBS Management Tool\notify-<folder key>.exe` and starts it
at their sign-in with `-notify` (HKCU Run `SBSManagementToolNotify-<folder
key>`): an icon that polls the same route with the person's copy of the
dashboard key. It stays quiet while `-tray-run` runs for the folder, and
ends when its sign-in start is gone; `-service uninstall` removes both. The
copy is not updated with the app, so the route keeps its shape.

## 5. Gated config content-diff (the expensive-pull rule)

A running-config pull is **not** a cheap read: `go/internal/cfgcopy` drives an
`rlCopyTable` row that TFTPs the whole config to the app's embedded server and
waits for completion — seconds, and a flash/CPU operation on the switch. Pulling
it every cycle would breach §B5a on its own. So the pull is **gated**:

- **Cheap per-cycle signals decide whether to pull:** the config-saved flag
  (`rlRunningCDBequalToStartupCDB`, read on the ~30s probe) flipping in either
  direction (the fast probe sets `configTripPending` on a flip); a reboot; or no
  baseline hash yet.
- **The pull + SHA-256 decide whether content changed:** on a trip, fetch the
  running-config, hash it, compare to the stored hash, emit `config-change` on a
  difference, and store the new hash. A min-gap (`CONFIG_PULL_MIN_GAP_MS`,
  default 60 s) debounces a flapping flag so repeated trips don't repeatedly
  TFTP.

**No config-change trap or OID exists on this platform (evidenced, §0.5).** The
full C1200/1300 MIB set was searched: the only config-state objects are
`rlRunningCDBequalToStartupCDB` (the saved/unsaved TruthValue we use) and
`rlStartupCDBChanged` (whether *startup* changed across the last two reboots —
not a live running signal). There is **no** running-config change counter,
timestamp, or notification — unlike enterprise IOS (CISCO-CONFIG-MAN-MIB:
`ccmHistoryRunningLastChanged`, `ccmCLIRunningConfigChanged`). The only
config-related traps are `rlCopyFinished`/`rlCopyFailed`, which fire on ANY copy
— **including the app's own config pulls** — so they are deliberately NOT used as
a change signal: keying on them makes every pull re-arm the gate and pull again
every interval forever (`trapSuggestsConfigChange` matches only a genuine
running-config-changed notification, which this platform never sends).

**Known blind spot, stated plainly:** a change made *and saved* entirely within
one ~30s probe gap leaves the saved flag unsaved→saved across that gap and can be
missed; an edit left unsaved, or one that straddles a probe, is caught. Closing
the save-within-30s case would need either a genuine config-change trap (absent
here) or distinguishing the app's own copy traps from an external
running→startup save by the copy index — a possible future enhancement.

**Every pull is also a history version.** `maybeConfigDiff` offers each pulled
text, the first baseline included, to the config history
(`go/internal/confighist`, injected through `collector.Deps`), and a hand fetch of the running-config through
`/api/config/fetch` does the same. The history stores a version only when the
text differs from its newest one, so it costs no extra pull: it rides on the
gate above and inherits its blind spot.

## 6. Persistence helpers

Every file the server keeps, and its exact format, is in `docs/STORAGE.md`
(held to the code by the tests of `go/internal/updater`, `go/internal/vault`
and `go/internal/confighist`). A new store, or a change
to what one holds, changes that page in the same pull request.

- **`store.WriteFileAtomic(file, data, mode)`** — the ONE way a
  whole-file store reaches disk (`state.enc`, `history.json`,
  `layouts.json`, `checks.json`): temp file, fsync, rename, so a crash mid-write can never
  leave a truncated file. Unlike `AppendLine` it returns its error; callers report the
  failure in their own words. A new whole-file store uses it, never a bare
  `os.WriteFile`.
- **`store.AppendLine`** (`go/internal/store/rotate.go`) — the ONE size-capped append-with-rotation helper. `<file>`
  rolls to `<file>.1` … `<file>.<keep>` at `maxBytes`. Every on-disk store uses
  it; nothing re-implements rotation (§0.3). Appends are synchronous and
  best-effort — a logging store must never crash the app.
- **`go/internal/confighist`** — encrypted running-config versions, one file per
  version under `config-history/<host>/<time>-<hash>.enc`
  (`SBS_CONFIG_HISTORY_DIR` moves it), written through `writeFileAtomic` and
  encrypted with the vault's own `vault.Encrypt`/`vault.Decrypt` (a config holds
  community strings and password hashes). `Record(host, text)` skips a text
  equal to the newest version; only the newest `SBS_CONFIG_HISTORY_KEEP`
  (default 50) are kept per switch. `Get` accepts only ids it listed itself.
  Read by `GET /api/config/history?host=` and
  `GET /api/config/history/version?host=&id=`; nothing there talks to a switch.
- **`go/internal/applog`** — redacts credential fields (`SECRET_KEY`: passwords,
  passphrases, `community`, `key`, `authKey`/`privKey`, secrets, tokens) at
  **any depth** before a line is written, so a caller can log a whole target.
  SET requests log OID and type only, never the value. A new credential field
  name is added to `SECRET_KEY`, not redacted at the call site.
- **`go/internal/applog`** — `app.log` rotates through `store`
  (`LOG_MAX_BYTES`, `LOG_KEEP`).
- **`go/internal/streams/limit.go`** — the ONE cap on how many distinct senders the
  unsolicited receivers keep (`SBS_MAX_STREAM_SOURCES`, default 256), and on
  what they hold. Both the syslog and the trap receiver go through it; past the
  limit a NEW source makes the receiver forget the source it heard from least
  recently (logged once a minute), so spoofed addresses cannot lock a genuine
  switch out. Memory is bounded in bytes as well as in messages: a syslog
  datagram is kept to its first 2 KB, a trap varbind's OID, name and value to
  1 KB each, and one source's held messages to 1 MB, the oldest dropped first.
- **traps / syslog** — received notifications are persisted to rotating per-host
  stores under `logs/traps/<host>.log` and `logs/syslog/<host>.log` by an
  always-on subscriber in `go/internal/api/streams.go`, in addition to the in-memory ring buffers
  and SSE streams (which are unchanged). Each folder is kept to
  `SBS_STREAM_LOG_MAX_MB` (1024) by `store.TrimDir`, the files changed
  longest ago deleted first: rotation bounds a file, not how many sources
  (forged addresses) there are.
- **`go/internal/applog`** — one `log.Printf` is one line: a newline or other
  control character in its text (often a switch's or a UDP packet's) is
  written escaped (`\n`, `\x1b`), so it cannot add a line of its own.
- **`go/internal/store/history.go`** — the time-series gained `temp` (max sensor °C, from
  `summary.maxTempC`) and `fan` (worst fan-state code: 0 unknown · 1 ok ·
  2 warning · 3 critical, from `fans[].rlEnvMonFanState`) alongside
  `cpu`/`poeW`/`cpuPps`. The store is key-agnostic, so only the allowed-key list
  changed; thinning/retention are unchanged.

## 7. Credentials across reboot (the unattended requirement)

Collection with no human present requires the vault to decrypt itself at boot,
so the deployment uses **on-disk key mode** (`.state-key`), not a passphrase
(which cannot be typed unattended). The trade is stated in `go/internal/vault`: anyone
who can read both vault files on the host can decrypt the stored switch
credentials. Both files live in the install directory (beside the program), so
they survive a reboot and a service launch. The KDF salt is a fixed constant and
**must never change** (see `go/internal/vault`) or existing state becomes unreadable.

**An unreadable vault is never overwritten.** If `state.enc` cannot be
decrypted (wrong or missing key file), the UI starts fresh; the next save
first renames the old file to `state.enc.unreadable-<time>`, so it can be
recovered once the right `.state-key` is back.

Packaging: `.state-key` and `state.enc` are machine-local secrets and are
**never** included in a distributed build (they regenerate on first run).

## 8. Adding a new server-side collected thing — checklist

1. Does the data ride the existing full walk (families a/b)? Then it is already
   collected; read it from the snapshot. Only add a walk if genuinely missing,
   and weigh it against §B5a.
2. New periodic SNMP cost goes through **`collectHealthFor`**, never a new
   poller. A heavy/rare pull is gated by a cheap signal (the §5 pattern), never
   run every cycle.
3. A new persisted record is either an **event** (`events.record`) or a
   **metric** (`history.append`) — not a new bespoke file. Any new on-disk store
   rotates via **`rotate`**.
4. A new change-detection comparison keeps its "previous" in the collector's
   per-switch `state`, and uses a churn-free signature if the compared text
   carries live numbers (§4).
5. Document the addition here (§0.3).

## 9. Running as a service (unattended deployment)

The collector runs with no browser; to run with no logged-in user either, the
app installs as a service.

**Windows** (`sbs-management-tool.exe install-service`, which is
`-service install`, `go/internal/service`):

- The install copies the program to `daemon\sbs-service.exe` (`daemon/` is
  protected, so no update moves it) and registers that copy as the service
  `SBSManagementTool` ("SBS Management Tool"): automatic start, recovery
  "restart after 5 s" on every failure, run as **LocalService**. Windows has
  no privileged ports, so LocalService binds the receivers' UDP ports (traps
  162, syslog 514, TFTP 69) and 3000 like any account; what it lacks is
  LocalSystem's control of the whole machine. The install then locks the
  install folder (`service.LockFolder`, `icacls` by SID): inheritance off,
  Administrators and SYSTEM full control, LocalService modify, nobody else,
  and every file already in it reset to that, with Administrators made the
  owner of everything (an owner can always change an object's
  permissions), so another person signed in to the PC can neither read the
  vault key, `state.enc` or config backups nor replace the program the
  service runs. Install refuses, before it changes anything, a folder that
  holds anything owned by an account other than the installer,
  Administrators, SYSTEM, LocalService or TrustedInstaller
  (`foreignOwned`), and any folder inside a user profile, LocalSystem
  included. Uninstall makes the folder private to the uninstalling account,
  Administrators and SYSTEM (`privateTo`).
- **Outside the service** (`service.PrivateFolder`, run by the tray,
  a double-click and `-run`): the first start from a folder outside the
  person's own profile makes it private to that person, Administrators and
  SYSTEM, after the same owner check (refused with the list of files). A
  folder already private (protected DACL) is left alone. A failure to set
  permissions (a FAT drive) is logged, and the app runs on.
  `SBS_SERVICE_ACCOUNT=LocalSystem` keeps LocalSystem. `PORT` and
  `SBS_BIND` set when installing go into the service's environment.
- **What the service runs** (`-service run`, `service.Host`): the starter of
  the version on disk, copied to `updates/run/` (the swap replaces the
  program, which Windows refuses while it runs), with `SBS_LAUNCHED=1`
  and a stdin pipe, in a job object that ends it with the service. When the
  starter exits 75 the files changed and the new version's starter runs at
  once (after 3 quick ones in a row, after 5 s); after any other exit it runs
  again after 5 s. A stop closes the starter's stdin and waits 20 s. The
  starter's output goes to `daemon\sbs-service.log` (moved to `.old` past
  10 MB). The copy in `daemon/` is the one from install time, so it does
  only this; everything that changes with a version is in the starter.
- **The install folder must be outside `C:\Users`.** LocalService gets
  rights on the app folder only, not the folders above it, and a profile
  (`C:\Users\<name>`, with its Desktop, Documents, Downloads) is open only
  to its owner, Administrators and SYSTEM (1.2.0 installed on the Desktop
  failed that way). `service.UserProfileFolder` owns the check: the install stops
  before changing anything and names the move (`C:\sbs-management-tool`),
  rather than widening rights on someone's profile.
  `SBS_SERVICE_ACCOUNT=LocalSystem` skips it.
- After starting the service the install waits up to 30 s for the dashboard
  to answer on `PORT`, and when it does not, prints the tail of
  `daemon\sbs-service.log`, and exits 1, so it never says "running" for a
  service that is not. Installing and removing the service need
  Administrator, and say so.
- **The desktop run, with no window** (`-tray`, `go/internal/desktop`,
  since 2.77.0). The Windows program is built windowed (`-H windowsgui`,
  checked by `go/cmd/check-bundle`), so Windows opens no command window
  for it. A double-click of the single program (or of `bin\`'s, which runs
  `bin\`'s parent) and the sign-in start run it with `-tray`:
  when the dashboard already answers (the tray or the service runs) it only
  opens it; otherwise it copies itself to `daemon\sbs-run.exe` and starts
  that with `-tray-run`. That copy holds a per-folder lock (one tray per
  install folder), runs the same host as the service (`service.Host`,
  `Copy`, `Interactive`: restarting on 75 only), writes the starter's output
  and its own lines to `daemon\sbs-run.log` (10 MB, then `.old`), and shows
  the icon (white rounded square, thin black border, "sbs";
  `scripts/make-icon.py`, built into the program from
  `go/cmd/sbs-server/rsrc_windows_amd64.syso`). Its menu: Open the
  dashboard (also a click on the icon), Open the logs folder, Start when I
  sign in (`HKCU\...\Run`, the program of the version on disk with `-tray`,
  no browser), Install as a Windows service (stops the app here, runs
  `-service install` elevated through UAC, ends the tray and the sign-in
  start on success, starts the app again otherwise) and Quit (closes the
  starter's stdin, as the service's stop does). When the server stops on
  its own, a message box shows the log's last lines and the tray ends.
  Run from a command prompt with other flags, the program writes to that
  prompt (`AttachConsole`); with none (the elevated install), `-service
  install` and `uninstall` show what they said in a message box. Programs
  it runs (`icacls`, the starter, the updater's children) get
  `CREATE_NO_WINDOW`. `-run` (the host in a terminal, ending on Ctrl+C) is
  kept for Linux and for a prompt.

**The single-file program** (`sbs-management-tool.exe`, since 2.75.0)
installs the same service from its tray menu (Install as a Windows
service) or with `start /wait sbs-management-tool.exe -service install` from
an administrator prompt (`start /wait`: a windowed program does not hold the
prompt otherwise); the service then runs it as the server (the
starter falls back to the program beside the data when there is no `bin/`).
Since 2.78.0 the program also takes words in place of those flags
(`subcommand` in `go/cmd/sbs-server`): `install-service`,
`uninstall-service`, `version` and `help`, so
`start /wait sbs-management-tool.exe install-service` installs the service


**Folder installs** (a program in `bin/`, `docs/UPDATE-PROTOCOL.md` §3)
update as folders: the bundle's `bin/` replaces their own. After a swap
or a rollback that changes the program, the sign-in start of the user the
swap runs as is pointed at the new one (`internal/autostart` `Repoint`).

**Linux**: `sbs-management-tool.service` (systemd) is the equivalent — headless,
boot-start, restart-on-failure — running as a dedicated `sbs` system account
with only `CAP_NET_BIND_SERVICE` (ambient and bounding set), `NoNewPrivileges`,
`ProtectSystem=strict` with the app directory as its one writable path, and
`dialout` for USB-serial consoles. Checked: as `sbs` with only that
capability, the receivers bind UDP 69/162/514 and the vault writes its 0600
files; without it, binding 69 fails with EACCES. The unit's comments give the
`useradd`/`chown` steps, and the high-port alternative.

**Credentials workflow (important).** Credentials are entered through the **web
UI against the running service**, never by editing files. The service process
(LocalService on Windows, `sbs` on Linux) then owns the vault key and `state.enc` in the install
directory, so there is no file-ownership split between an interactive user run
and the service. Combined with on-disk key mode (§7), this is what lets
collection start automatically after a reboot with no human present. Pick one
run mode (service **or** interactive) and stay with it; switching means the
other identity may not be able to read a vault the first one wrote.

**Install location.** The program's folder (or `-app`, or the unit's
`WorkingDirectory`) is the app directory, so any stable folder works — but on Windows
not one inside `C:\Users` (Desktop, Documents, Downloads): the LocalService
account cannot reach it, and the installer refuses it (above). All app files are relative to the app
directory, so the service and an interactive run resolve the same vault, history and logs.

## 10. Products & MIB sets (per-product support)

The app supports three switch lines, and they are **not** the same at the MIB
level — so "what does this product support" is answered from the MIB where the
MIB expresses it, and from the switch at runtime where it does not.

**What the MIBs actually say** (compared directly, `tools-parse-mibs.py` →
`tools-compact-oiddb.py`):

- **C1200 and C1300 ship a byte-identical MIB set** (`MIBs_Cat1200_1300`). The
  MIB cannot tell them apart; their difference (PoE, routing scale, …) is
  datasheet/runtime, not MIB.
- **C1300X has its own, newer set**: it adds **OSPF/OSPFv3** (~840 OIDs) and
  **PTP** (~11), and **renumbers the 802.3bt PoE table** (`rlPethPseBtPort*`
  moved `…101.151` → `…101.108`). Every one of the ~360 OID names the app
  currently uses is present and identically numbered in all three, so today's
  features work everywhere; the renumbering only matters if a future feature
  uses the BT-PoE table, which is why resolution is product-aware.

**The registry** `public/mib/products.json` is the single source of truth (read
by the browser and by `go/internal/health/products.go` on the server): each line's label, its MIB
DB file, the model-string `match` prefixes (tested most-specific-first so
`C1300X` beats `C1300`), the MIB-proven `features` (ospf/ptp = C1300X only),
and each PoE model's datasheet budget and PoE port count (`models`, read by
`go/internal/health` through `modelPoe()`). Its fields are in `rules/README.md`.

**Per-product MIB DBs.** `public/mib/oid-db.json` is the C1200/C1300 set (kept
as-is); `public/mib/oid-db-c1300x.json` is the C1300X set, generated by the same
two-step pipeline. The MIB Explorer picks the DB by product; a browser never
mixes two products' OIDs. The regeneration commands and the parser's known traps are
in `SWITCH-NOTES.md` (MIB databases); the file format, and how an OCTET STRING
is read by its type, is in `docs/MIB-DB.md`. A value is decoded by the
`encoding` its type gives, never by guessing, except for an object outside the
database or one its MIB leaves as a bare OCTET STRING.

**Detection + override.** `products.detect(strings)` identifies the line from
the switch's model strings (sysDescr, stack product id, inventory model name);
`collect()` sets `health.product = { line, label, features, detected }`. The
old `detectModel` is C1300-only and stays for the PoE datasheet lookup, but the
product line comes from `products.detect`, which covers all three. A per-switch
manual override (chosen design) supplies the line when detection returns null.

**Gating is hybrid (the MIB can't do it alone).** Because the MIB is a family
superset (it lists OIDs a given C1200 may not actually run) and can't separate
C1200 from C1300, feature support is decided two ways, and both are wired into
the ONE visibility check (`renderSwitch`'s panel filter), not a parallel path:

- **Runtime half (already the model):** each built-in panel's existing `needs(s)`
  predicate hides it when its data is absent (no PoE ports, no VLANs, no
  neighbours, …). That is real per-unit evidence and needs nothing new.
- **MIB half (added):** a panel may declare a `mibFeature` (e.g. `ospf`, `ptp`);
  `productSupports(s, def)` shows it only on a product whose registry `features`
  prove that capability. A panel with no `mibFeature` is common to all three
  lines and always passes the MIB gate. No current panel is OSPF/PTP, so nothing
  is hidden today — correct, since every current module uses the common OID set
  — and the gate is ready for a product-specific module (an OSPF panel) to be
  added C1300X-only just by tagging it.

**Defined-in-MIB is not populated-by-device (prefer-then-fallback).** The
clearest live example: the C1300X MIB *defines* the vendor `rlifPresentTable`
per-port counters, but the 4.10.3.26 firmware returns `noSuchInstance` for them
(confirmed on the wire) and populates the standard `ifXTable`/`ifTable` counters
instead. So where an OID may be unimplemented on some line, the reader lists its
variants in preference order and uses the first the switch actually answers
(`PORT_COUNTERS` in `public/src/06-panels.js`): vendor first (C1200/C1300), standard
next (C1300X). This is the runtime half of the hybrid applied at the OID level —
no product branching; the switch decides.

**Effective product + override.** `effectiveProduct(s)` is the manual override
if set, else the detected line, else the registry default. The per-switch
override is a control in the Details panel, persisted in saved state
(`productOverride`), and it drives both the feature gate and the Explorer
default. The Details panel also surfaces the line and its MIB-proven features,
so "C1300X supports OSPF/PTP; C1200/C1300 do not" is visible, not just internal.

## 11. Shared request and SNMP paths (the server's own helpers)

**Where server code lives.** `go/cmd/sbs-server/main.go` only wires things
together: it reads the flags (service, tray, `-start`, `-check`), starts the
server and listens. Everything else is a package under `go/internal/`:

| Package | What it holds |
|---|---|
| `api` | The HTTP server: the guard and headers (`web.go`), every route, one file per feature (`<feature>.go`, writes in `write_routes.go`), saved secrets (`credentials.go`, `state.go`). |
| `snmpx` | SNMP primitives: sessions, the per-switch gate, GET/GETNEXT/GETBULK/SET, the walks, SNMPv3, the never-read rules, value formatting. |
| `health` | The one collection path (`Collect`), the table list (`catalog.go`), the product registry (`products.go`). |
| `collector` | The loop, the probe, change detection, the server-side panels (`modules.go`), targeted refresh and read-back. |
| `reads` | The switch modules: one file per module's reads, its writes in `<module>_write.go`. |
| `checks` | The Health checks and their presets. |
| `store` | The event log, the metric history, rotation and atomic writes. |
| `streams` | The syslog and trap receivers, the source cap, the trap-to-refresh rules. |
| `terminal`, `sshhost` | SSH and serial terminals; SSH host keys. |
| `vault`, `confighist` | The encrypted saved state; the encrypted config history. |
| `tftp`, `cfgcopy` | The TFTP receiver; config copies over rlCopyTable. |
| `mib` | The MIB database. |
| `updater`, `starter`, `service`, `desktop`, `autostart`, `appfiles` | Self-update, the starter, the Windows service, the tray, the sign-in start, the files the program carries. |
| `applog` | `logs/app.log`, with credentials redacted. |

A new feature's routes go in their own `go/internal/api/<feature>.go`, its
switch reads and writes in `go/internal/reads`, and they use the helpers
below; nothing new is added to `main.go`.

The server-side counterparts of `MODULE-STANDARD §B8`. Each is the one place
its concern lives; a new route or caller uses it rather than re-implementing it.

| Concern | Helper | Why it exists |
|---|---|---|
| Where the dashboard listens | `SBS_BIND` (go/cmd/sbs-server) | `127.0.0.1` by default: only the PC the app runs on can open it (the owner's choice, in place of a sign-in). `SBS_BIND=0.0.0.0` re-opens LAN access and logs a warning. The UDP receivers are separate sockets and always listen on every interface. |
| Browser security headers | `csp` and `ServeHTTP` (go/internal/api/web.go) | Sets CSP (`script-src 'self'`, inline style attributes allowed, connections only back to the page's host), `frame-ancestors 'none'`/X-Frame-Options, nosniff, no referrer. A page change that needs an inline script or another origin changes this policy here, deliberately. |
| Who may call the server | `refusal`, `isAllowedHost` (go/internal/api/web.go) | Runs before every HTTP request and on the WebSocket upgrade. It does NOT decide which machine connects (`SBS_BIND` does); it refuses a browser request whose `Origin` is another site, and any `Host` that is not an IP, `localhost`, this computer's name (alone, or under a domain kept for local use: `.local`, `.lan`, `.home`, `.home.arpa`, `.internal`, `.localdomain`), or a name in `SBS_ALLOWED_HOSTS` (DNS rebinding). Never a prefix match: `<name>.attacker.example` can be pointed at 127.0.0.1 by its owner. |
| The dashboard key | `keyGate` (go/internal/api/web.go), `go/internal/dashkey` | Runs after the guard. Every `/api/` and `/internal/` request and every WebSocket upgrade must carry the install's key (`.dashboard-key`, docs/STORAGE.md) in the `X-SBS-Key` header or the dashboard's cookie, or gets 401: another program, or another person signed in to the same PC, cannot use the server. The tray, `-run -open` and `-link` open `/?key=…` (`service.DashboardURL`), which becomes the cookie. A new client of the API (a test, a lab program) sends the header; testapp and labkit do it for you. |
| No full read during a write | `writeRoute` (go/internal/api/writes.go) → `collector.HoldForWrite` | Every write route takes it, so the collector never starts a full collection of a switch while a change is being written to it (§3d). |
| JSON varbinds → an SNMP SET | `snmpx.SetVB` and `pduOf` (go/internal/snmpx/set.go) | Every SET path (the `/api/snmp/set` route, snmp-config's bundle, the OPC/AAA/flash step runners) converts through it: numeric types, `valueHex` → bytes with an even-length check. |
| Why the switch refused a SET | `withSwitchReason` (go/internal/snmpx/set.go, every SET) | After a SET the switch answers with an error status, one GET of `rsDiagnosticsTable` row 0xFFFFFFFF (`DIAG_LAST`) adds the switch's own words to the error (`error.switchSays`, and " The switch says: “…”" on the message), so every write route shows them with no code of its own. The first SET to a switch reads the id it already holds, and an id is never reported twice, so a refusal never borrows an older one's text. A timeout reads nothing. |
| Walking a subtree | `snmpx.WalkRaw`, `snmpx.WalkColumns`, `snmpx.Walk` (go/internal/snmpx/walk.go) | The ONE walk: subtree boundary, advance check, pacing (§B5a), row/depth caps (`WalkOpts`), each request bounded by the session's timeout. `WalkRaw` returns untouched varbinds (snmp-config); `Walk` returns them described from the MIB. |
| SNMPv3 security level | `v3Security` (go/internal/snmpx/v3.go) | One derivation of auth/priv method and level, used to build the session and to judge whether a shared key would travel in cleartext, so the two cannot disagree. |
| Saved secrets | `publicState`, `mergeForSave` (go/internal/api/state.go), `resolveTarget`, `withCredentials` (credentials.go), `resolveSsh` (terminal.go) | Community strings, v3 keys and SSH passwords of a saved switch never leave the server. `GET /api/state` returns them removed, with a `saved` flag and a switch `id`; `PUT /api/state` keeps a stored secret the browser sent back empty; `withCredentials` fills a request's `target` from the saved switch (`target.ref` = id, else host:port) before any route sees it, and the terminal does the same for the SSH password. A secret the user types always wins. A new route that takes a body `target` inherits this; a new secret field is added here. |
| SSH host keys | `sshhost.Check`, `sshhost.Trust` (go/internal/sshhost) | Trust on first use: the terminal's `hostVerifier` remembers a new switch's key (known-hosts.json), accepts it again, and refuses a different one; the page shows both fingerprints and the only way on is `POST /api/ssh/trust-key` behind a two-tap confirm. |
| A snapshot leaving the server | `Snapshot.Public` (go/internal/collector) | The collector keeps the full target to poll with; responses carry it through `RedactTarget`. |
| Unpacking a release archive | `updater.ExtractTarGz(gz, dest, strip)` (go/internal/updater/targz.go) | The app must not need a tar program. Plain files and folders only; links skipped; an absolute or `..` path stops it. |

Offline tests for these and the persistence helpers are Go tests beside
the code (`cd go && go test ./...`). A new control gets a test
that is red when the control is removed, paired with a test that the
legitimate request still passes.

**Browser tests** (`go/e2e/`, `cd go && go test ./e2e/`, Chrome driven with
chromedp; `SBS_CHROME` names the Chrome to use) click through the real pages.
`go/e2e/browser.go` finds elements the way a person does (by role and
accessible name, by text) and waits for each check to hold. `go/cmd/test-app`
(`go/internal/testapp`) runs the Go server from a copy of the app folder (the
app writes its vault, history and logs next to itself) and answers SNMP from a
recording in `test/fixtures/live/` (`go/internal/testswitch`, a real agent on
UDP): one store every session shares, where a SET is carried out as an agent
would (RowStatus create and destroy, NotWritable on a read-only object), so a
write reads back. Hooks stand in for the switch's own behaviour: a save of
running to startup sets the saved flag, a copy over TFTP is refused at once
(the recording sends no files), and pings, traceroutes, DHCP relay, SSH keys
and certificates answer as .253 did. Every test starts
from the recording again (`open(t, varbinds...)`, which resets the switch and
the app), optionally with values on top, so no test depends on another. A new page or flow gets a test there; a write it makes should read
back, not just return.

## 12. Self-update from GitHub releases

The protocol itself (what a release must contain, every file under
`updates/`, the start-up order, and how the app moved off Node) is
`docs/UPDATE-PROTOCOL.md`. This section says why it is built this way.
The code is `go/internal/updater` (the updater, the swap, the progress) and
`go/internal/starter`.

The app updates itself from the repository's releases (every merge to main
publishes one, `.github/workflows/release.yml`, once CI has passed on that
commit, so a merge that fails its tests is never offered to an install). It
is split in two because Windows will not replace a program while it runs:
the running server prepares the update, and the starter swaps it in before
the next server starts.

- **What a release carries.** The single program for each machine
  (`sbs-management-tool.exe`, `-linux-amd64`, `-linux-arm64`), a first
  install by hand, and the bundle installed copies update from,
  `sbs-management-tool-v<version>.tar.gz` with its `.sha256`: `package.json`
  and the same programs in `bin/`. `scripts/build-bundle.sh` builds them from the commit, not the
  working tree; each program carries the page, the rules and its version
  (the `bundled` build). `go/cmd/check-bundle` checks a bundle the way the
  PC uses it (SHA-256, unpacked by the updater's own reader with nothing
  skipped, version, only the expected files, `-check`, the program answers
  and stops when its stdin closes, the Windows program is windowed with its
  icon); CI runs it on Linux and on Windows for every pull request.
  `release.yml` builds and checks the bundle in a job that can write
  nothing, and publishes it from a second job that runs only git and gh,
  only when the commit it tags has the same git tree the bundle was built
  from, as a draft that is published once the files are attached.
- **The updater (while running)** checks `releases/latest` once a day
  (`settings.json` `autoCheck`, never an install) and records the release's
  bundle (`BundleAsset`: the file of that exact version, only at
  `https://github.com/<repo>/releases/download/`, with GitHub's `digest`).
  On a click it prepares the release under `updates/staging/<version>/`:
  download the bundle (github.com redirects to GitHub's file host; only a
  GitHub host is followed; no token is sent, the repository is public),
  check its SHA-256 against GitHub's `digest` for the file (or the
  `.sha256` file beside it when GitHub gives none; with neither it is not
  installed), `ExtractTarGz`, check its `package.json` version, then run its
  program for this machine with `-check` (it must start in the staged folder
  and say `sbs-server ok`). A single-file install keeps only that program
  and `package.json` (`keepSingle`); a folder install takes the whole
  release. A release with no bundle is refused. Only then `pending.json` is
  written and the server exits with **75**. Any failure removes the staging
  folder and changes nothing. The SHA-256 proves the file is the one GitHub
  holds for the release; it is not a code signature.
- **The starter (`sbs-server -start`, `go/internal/starter`)** finishes it
  before the server starts (`go/internal/updater/swap.go`): the names the
  release ships, plus whatever the previous release shipped
  (`manifest.json`), move to `updates/backup/<old>/`; the staged names move
  in. Each rename is journaled first (`journal.json`), so a crash mid-swap
  is undone at the next start, and any failed rename undoes the ones before
  it. When that changed the files the starter exits 75, and what runs it
  (the service, the tray's host, systemd) starts the new version's starter.
  The starter runs the server with a pipe on its stdin (`SBS_LAUNCHED=1`);
  a stop closes it, which is the server's signal to flush and exit (killed
  after 10 s). On Windows the server is in the starter's job object, so a
  killed starter never leaves it holding port 3000. It starts the server
  again after a 75 with nothing to install (at most 5 times); any other
  exit code is passed on. It exits 1 saying how to build the program when
  it is missing (a copy of the source).
- **Rollback.** `applied.json` counts starts until the starter
  (`updater.Confirm`) marks the version good: the server answered HTTP and
  then kept running for a minute. After
  `MaxUnconfirmedBoots` (3) starts without that, it swaps the backup back.
  The user can also go back by hand until the next update; only one backup
  is kept.
- **Never touched (`protected`)**: `state.enc`, `state.enc.*`, `.state-key`,
  `logs/`, `history.json`, `layouts.json`, `checks.json`, `known-hosts.json`,
  `config-history/`, `daemon/` (the service's program), `updates/`.
  A store must live at one of these names in the install folder, never
  inside a code folder (§6). A new store adds its name here, in
  `docs/UPDATE-PROTOCOL.md` §5 and in `docs/STORAGE.md`.
- **Restart.** An update exits once, with 75, when it is prepared. Exit
  code 75 is restarted by the Go service (at once; 5 s after any other
  exit) and systemd (`Restart=on-failure`); the tray (`-tray`) runs
  `service.Host` interactive, which restarts on 75 only.
- **The Updates window during the restart.** The self-check ends within a
  second, often between two of the window's one-second polls, so the last
  answer before the app goes away can still show `selfcheck` running. While
  the app does not answer, the window shows the run as restarting
  (`restartingView` in `25-updates.js`): any step still running is shown
  done and the wait is counted on `restart`. It waits up to 10 minutes for
  the app to come back.
- **No token.** The repository is public, so checks and downloads go
  without one; GitHub's limit of 60 unauthenticated calls an hour per address
  is far above one check a day. Versions before 2.2.0 could keep an optional
  token in `updates/token.enc`; the updater removes that file at start.
  `SBS_UPDATE_REPO` still names another repository.
- **Progress (`go/internal/updater/progress.go`).** `POST
  /api/update/install` answers at once; the preparation runs in the
  background (`Settled` ends when it does). Each step (`download`,
  `unpack`, `verify`, `selfcheck`, `restart`) is begun and ended on one
  run, which carries a fraction and detail where the step can tell (bytes
  downloaded, against the bundle's size when the reply gives no length) and
  a log of the newest 400 lines. `Status()` serves it as `progress` with
  `estimate` (`{ elapsedMs, remainingMs, fraction, slow }`) and the server's
  `now`. The estimate uses each step's duration from the last update on
  this machine (`updates/timings.json`, with the download's size) or
  `DefaultMs` before the first. The run is written to
  `updates/last-run.json` at each step boundary; the version that starts
  after the restart finishes its `restart` step (`finishRestart`), done when
  it is the version installed, failed otherwise, and times it.
- **Routes** (`go/internal/api/update.go`): `GET /api/update/status`,
  `POST /api/update/check | install | rollback | settings`, all behind
  the request guard like every route. Install refuses with 409 when there is
  nothing newer, the release has no bundle, or an update is already running.

## 13. The API contract (`api/`)

The HTTP API and the terminal's WebSocket are written down as data, so any
server (this one, or one written later in another language) can be checked
against the same files. `api/README.md` says what each file promises.

- **`api/openapi.json`** (OpenAPI 3.1): an operation for **every route the
  server registers** (`sbs-server -routes` lists them), with
  `x-writes-switch` (the route holds the collector for a write), the request's schema,
  the answer's schema, and one example request. It is drafted from real
  answers, not written by hand: `go run ./cmd/api-contract samples` (in
  `go/`) runs the browser tests and a sweep of every read route and every
  write in `api/examples.json` against the recorded switch
  (`go/internal/testapp`), keeping each answer; `api-contract draft`
  redrafts the file from them. A drafted schema promises the JSON types and the keys every
  sample had; it never forbids an extra key, so **adding a field is not a
  contract change, and removing or retyping one is**. Secrets never reach a
  sample: a target's are dropped, any other is `<redacted>`.
- **`api/examples.json`**: example bodies for the writes no browser test
  makes, and the setup an example needs (requests to make first, values the
  recorded switch holds).
- **`api/websocket.json`** (JSON Schema): every frame the page sends and the
  server sends, written by hand from `go/internal/terminal`.
- **The checks.** `go/internal/testapp/contract_test.go` fails when a route has no
  operation or an operation has no route, when a route that writes is not
  marked so, when a frame type in terminal.go is missing from
  websocket.json, and when any example, replayed against the real server on
  the recorded switch, answers differently or outside its schema; it also
  checks real WebSocket frames. CI's browser-test job checks every answer the
  browser tests get against the contract (`api-contract check`).
- **A new route, or a changed answer:** add a browser test or an entry in
  `api/examples.json` that calls it, run `api-contract samples` and
  `api-contract draft`, and commit the redrafted `api/openapi.json` with the
  change. An operation with `"x-verified": false` has no described answer
  yet; `api/README.md` lists them.

## 14. Parity cases (`test/parity/`)

The contract (§13) gives an answer's shape; the parity cases give its
values. Each file is one request and the exact answer this server gives with
a recorded switch behind it, as JSON, so a server in another language is
held to the same answers. `test/parity/README.md` is the whole format and
how to run the cases against any server.

- **The switch behind it is real SNMP.** `go/internal/testswitch` serves a
  recording (`test/fixtures/live/<name>-agent.json`) as an SNMPv2c agent on
  UDP (`go/cmd/snmp-agent` runs it on its own, with a control port that
  resets it). It takes writes the way the real switch did: the hooks for what
  the switch decides itself live in `testswitch/hooks.go`, shared with the
  browser tests' app, so both answer the same. `go/internal/testapp` starts
  the agent and sends the Go server's SNMP there.
- **The check.** `go/internal/testapp/parity_test.go` (in `go test ./...`) replays every case
  against the real server, switch on real SNMP, and fails on any value that
  differs, bar what the case's `ignore` names (times, durations, ports).
- **A change that changes an answer:** run `go run ./cmd/parity-record` (in `go/`)
  and commit the rewritten cases with the change; the diff is the list of
  answers that changed. A route with an example in the contract gets a case
  on its own.

## 15. Rules as data (`rules/`)

What the server must and must not read from a switch is JSON, not code, so a
server in another language reads the same files. `rules/README.md` gives
every field.

- **`rules/never-read.json`**: the objects no request reads (§3a-ii).
  `go/internal/snmpx` loads it; nothing else holds the list.
- **`rules/proven-reads.json`**: per product line, the objects a real switch
  of that line answered while the app read it (`objects`, proven safe there),
  and the objects the app reads on that line that no recording answers yet
  (`notProven`). It was first derived from the read-only recordings in
  `test/fixtures/live` and is now a record kept by hand.
  `go/internal/snmpx/provenreads_test.go` fails when it lists anything
  `never-read.json` forbids or names a recording that is not here.
- **A new read** goes in `notProven` for every line, by hand, in the same
  pull request. A read-only recording of a switch of that line is what
  moves it to `objects`.
- **The PoE models** (datasheet budget and PoE port count) are in
  `public/mib/products.json` under each line's `models` (§10), beside the
  rest of the product registry the browser also reads.

The lists record evidence; they do not gate requests. The app still reads
what it reads on any line; `notProven` says where that rests on the MIB
alone and not on a switch of the line having answered.

## 16. Types

The shapes the server passes around are Go types: `snmpx.Target` and the
varbind types in `go/internal/snmpx`, `mib.DB` in `go/internal/mib`.

## 17. The Go server (`go/`)

The server is Go (`go/`; the routes it serves are listed in
`docs/ARCHITECTURE.md`). The live switch tests are the Go lab program
(`go/cmd/lab`), and the repository's version is in `VERSION`.

A change to a route's answer is made in `go/` (`go/internal/reads` holds
the reads, one file per module, and the writes beside them in
`<module>_write.go`), with its parity cases (`test/parity/`,
`go run ./cmd/parity-record`) and the contract (`api/`) brought along. A write
is run live through the Go server by its switch test
(`docs/LAB-RUNNER.md`).
