# App Standard — Behavior & Visual Design

The single source of truth for how this app is built and how it looks. Backend
structure and visual structure are one system: the behavioral rules (how a panel
paints, refreshes, writes) and the visual rules (tokens, type, components) are
designed to reinforce each other, so a correctly-built module is automatically a
correctly-styled one and vice versa.

Everything here is **derived from the code that already exists** — the working
modules (VLANs, IPv4 Addressing, IP access lists, Connected, Hardware, Auth, Interfaces) and `public/styles.css`.
Nothing here is aspirational invention; it documents the real system and makes it
the rule.

**Where frontend code lives.** The browser loads one script, `public/app.js`,
which is **generated**: `go/cmd/build-app` joins the feature files in
`public/src/` (`01-core.js` … `41-phonepower.js`, in name order) inside the single
function scope they share, so every function still sees every other and nothing
is global. Edit `public/src/`, then run `cd go && go run ./cmd/build-app`;
never edit `app.js` by hand (`go test ./...` fails when the two differ). A new module goes in its own
numbered file, or the file of the feature it extends. Order matters only for
top-level statements that run while the page loads (constants read at load,
event wiring, start-up in `24-init.js`): a file may use at load time only what
an earlier file, or an earlier line of its own, declares.

---

## 0. Governing rules (apply to every change, always)

1. **Never theorize.** Decisions come from (a) this standard, (b) logs the user has
   shared, and (c) existing code already written for this app. When a cause is not
   yet known, find it in those three sources — read the MIB, read the log, read the
   working module — rather than guessing. A fix shipped on a guess is not a fix.

2. **Time is not the constraint; correctness is.** The goal is a full-featured,
   fully-optimized app. It is always acceptable to spend longer to get a thing
   right — to audit, to verify against a working module, to test — rather than ship
   something plausible.

3. **Use a helper, or create and document one.** Every change uses the applicable
   shared helper (§B8). If no helper fits, that is a signal: write the helper, use
   it, and document in this standard *why it exists and what it owns*. Never inline a
   one-off that re-implements something a helper does (or should do). The recurring
   bugs in this app came from hand-rolling instead of reusing — scroll bounce,
   spinner-finishing-early, stale scalars — every one was a helper that existed or
   should have.

4. **Survey before adding; reconcile after.** No code is added in isolation. Before
   writing a new function, refresh path, table render, write flow, or data shape,
   FIRST search the codebase for what already exists in that space, and decide
   deliberately among three outcomes — never defaulting to the first:
   (a) **reuse** an existing helper as-is;
   (b) **extend** an existing helper so it covers the new case too (preferred over a
       new parallel thing — one generalized tool beats two similar ones);
   (c) **add** a new helper *only* when (a) and (b genuinely do not fit, and then
       document why in this standard.
   Adding is the last resort, not the first move. A new thing that duplicates or
   parallels existing code is a defect even if it works — `routingRefresh` was first
   written as a parallel reimplementation of `refreshTables` and had to be collapsed
   into it; that round-trip is the cost of adding-before-surveying.

   The survey is not one-directional. New code changes the context of old code: when
   an addition reveals that existing code was doing a thing the long way, or
   inconsistently, or would now duplicate the new helper, the existing code is
   updated in the same change to match — the codebase is left MORE consistent than
   before, never with a new pattern bolted alongside an old one. "It works and I
   didn't touch the old code" is not success if the old code should now use the new
   helper. Concretely, every change answers, in the commit's reasoning:
   - What existing code occupies this space? (search first — grep the helpers, read
     the working module, check §B8.)
   - Does this duplicate or parallel any of it? If so, stop and reuse/extend instead.
   - Does adding this mean existing code *should* now change to use it? If so, change
     it in the same pass.
   - Is the codebase more uniform after this change than before? If not, it is not done.

   **Conform-first, as its own commit.** When a new feature must be built on top of
   existing code that violates the standard (e.g. a write editor that predates
   `runButtonAction` and hand-rolls its button lifecycle), do NOT add the feature to
   the non-conformant code — that entrenches the violation and leaves the module
   split between two patterns. Instead: (1) conform the existing code as an isolated,
   separately-verified change, then (2) build the feature on the now-conformant base.
   Bundling the conversion and the feature into one blob makes both untestable and
   hides which change broke what. The interfaces-settings editor was converted to
   `runButtonAction` on its own before the Voice VLAN per-port toggle was added to it,
   exactly so the conversion could be verified against the existing speed/duplex edits
   before new behavior rode on top. The extra round-trip is the cost of not shipping a
   feature welded to a standard violation.

5. **An error is not evidence of impossibility.** A rejection from the switch (or
   any tool) tells you *this specific attempt failed*, never *this cannot be done*.
   Before concluding a negative ("the firmware does not support X", "this isn't
   writable", "the table is read-only"), the authoritative source must be exhausted:
   read the actual MIB object (SYNTAX, MAX-ACCESS, the entry DESCRIPTION, the INDEX),
   not the compiled summary; compare against a case that *works* (the host-map delete
   worked on the same firmware the sbelt delete failed on — that alone disproved a
   blanket "firmware can't delete"); and, when the source says the action should
   work but it does not, say exactly that — "the MIB supports this; the switch
   rejects it; cause unknown" — rather than inventing a limitation. In this project
   "firmware limit" was asserted twice from a `CommitFailed` error before the MIB was
   ever read; both times it was wrong until a probe or a re-read corrected it. A
   negative conclusion is a claim that needs the same evidence as a positive one.

6. **Read what the system actually has before encoding what you think it wants.**
   When a write targets a structure with an index, a format, or an encoding, and a
   real instance of that structure exists (a row the switch created, a working
   example, a file on disk), read and decode THAT first and match it exactly —
   before hand-rolling the format from a spec or from memory. The DNS index was
   guessed as flat ASCII for several rounds and rejected every time; one look at a
   switch-created row showed it was DNS wire format, and matching the real bytes
   fixed it immediately. The authoritative format is the one the system is already
   using, not the one the documentation implies.

7. **Apply the rules before the first attempt, not after it fails.** The failure
   mode these rules keep catching is not ignorance of the rule — it is applying it
   reactively: shipping a plausible first attempt, then doing the survey / the MIB
   read / the helper-reuse only when a log comes back wrong. Rules 1–6 are a
   pre-flight checklist, not a debugging procedure. Before writing a change, run
   them: Is there a helper (3)? Have I surveyed for duplication and reconciled
   existing code (4)? Am I about to conclude a negative without exhausting the source
   (5)? Is there a real instance whose format I should match (6)? The cost of the
   checklist is minutes; the cost of skipping it has been most of this project's
   rounds. "It compiled and looks right" is the start of verification, not the end.

8. **Conformance is audited across the whole app, not just per change.** Per-change
   conformance (rule 4) is necessary but not sufficient: it only touches code a
   change happens to visit, so non-conformant code that no feature touches persists
   indefinitely — which is exactly how 11 write buttons kept the pre-`runButtonAction`
   lifecycle long after the Standard named `runButtonAction` the rule, and how a 12th
   write button (the Clear-counters button, which hand-rolled its lifecycle with
   `flashButtonOk` directly rather than `beginApply`, so a `beginApply`-only grep
   missed it) went uncounted until a whole-app sweep found it. So conformance is also
   a *standing, whole-app* check, run as its own task (not folded into a feature):
   grep every write button's lifecycle — searching for ALL the markers (`beginApply`,
   `flashButtonOk`, manual `disabled = true` on a write), not just one — plus every
   panel's load/refresh mechanism and every table's render path against the Standard,
   and list the deviations. A claim that the app "conforms
   to the Standard" means this sweep was actually run and its deviations fixed or
   logged — not that the modules in active development look right. When the Standard
   changes, the sweep re-runs against the new rule.

---

# PART A — VISUAL DESIGN

Design v4 (v2.0). It replaces the dark console of v3 with a light and a dark
theme, a section list down the left and one page at a time. The v3 token names
stay as aliases of the v4 ones, so a module written against them keeps working,
but new code uses the names below.

## A1. Philosophy

A calm instrument for reading switch state and acting on it without mistakes.
Light by default and dark when the computer asks for it (or the ◐ button in the
top bar picks one). One blue accent says "act here or you are here"; status is
green, amber and red only. IBM Plex Sans is the interface face, Archivo the
display face for page and switch names, and IBM Plex Mono is used only where the
content is code, data or an OID.

The look follows the structure: the switch strip across the top, the section
list down the left (Watch, Configure, Maintain), and on the right the switch's
plate (name with its pencil, state, facts, Read everything now), the bars that
say something is off, then one page. A page is a heading with one sentence, an
optional strip of facts, and cards. Because every module is built from the same
behavioral parts (§B), it inherits the same visual parts for free.

## A2. Tokens (the only colors/dimensions a module may use)

All of them are defined on `:root` in `styles.css`, once for light and again for
dark (under `prefers-color-scheme: dark` unless `data-theme="light"`, and under
`data-theme="dark"`). A module **never** hard-codes a hex value or a pixel
dimension that a token covers.

Surfaces and lines:
- `--chassis`: the page behind the cards, the section list.
- `--sheet`: a card, the top bar, a popout.
- `--sheet-2`: controls, wells and content nested in a card.
- `--rule`, `--rule-2`: row rules and borders; the border of a button or input.

Text: `--ink` (primary), `--ink-2` (values, descriptions), `--ink-3` (labels, notes).

Accent and status. **Each color carries one meaning. Do not use a color against its meaning.**
- `--cobalt` (with `--cobalt-soft`, `--on-cobalt`): **act here or you are here**:
  the primary button, the open page in the section list, the picked port, focus
  rings. It is never a status.
- `--ok` (with `--ok-soft`): **healthy, on, up**.
- `--warn-c` (with `--warn-soft`): **warning**, including the unsaved-changes bar.
- `--crit` (with `--crit-soft`): **danger and critical**, including destructive
  buttons and the not-answering bar.
- `--port-off`: a port with no link.
- The v3 names (`--bg`, `--panel`, `--text`, `--accent`, `--green`, `--red`,
  `--warn`, `--port-*` …) map onto these and must not be given values of their own.
- The parallel `--t-*` palette stays scoped to the topology view.

Type, shape and chrome:
- `--font-ui` (IBM Plex Sans), `--font-display` (Archivo), `--font-code` (IBM
  Plex Mono). All three are self-hosted in `public/vendor/fonts`, because the CSP
  allows only same-origin fonts.
- `--r-s: 4px` (buttons, inputs, ports), `--r-m: 8px` (cards, popouts, strips).
- `--rail-w`: the width of the section list.
- `--scrim`, `--shadow`: behind and under a popout.

## A3. Typography scale (use these sizes; do not introduce new ones)

- **12px**: the smallest size. Labels, table headers, tags, notes and counts.
- **13px**: table cells, small buttons, facts.
- **14px**: body base, the section list, buttons, inputs.
- **15–16px**: sub-headings and card titles.
- **24–28px** Archivo: the page heading. **34px** Archivo: the switch name.
- Larger is reserved for headline figures (the readings on Health).

Nothing is smaller than 12px. All text is **sentence case and untracked**: no
uppercase transforms and no letter-spacing. Weight is 400 for text, 500 for
controls, 600 for titles; Archivo headings are 800 and condensed.

**Values are words, not SNMP codes.** A displayed enum reads `up`, `true`, `green`,
`celsius`, never `up (1)`. `enumWord(cell)` (01-core.js) drops the code. The code
stays in the cell's tooltip and in the MIB Explorer.

## A4. Spacing & shape

- **Spacing** is on a 4px scale (4, 8, 12, 16, 20, 24, 28).
- **Radius**: `999px` (tags and jump links), `--r-s` and `--r-m`. There are no other radii.
- **Controls** are at least 32px tall, 36px in forms.
- **Card padding**: the card head and `.panel-body` own it (20px at the sides).
  A module does not add its own outer padding, and sub-headings and setting rows
  line up with it rather than bleeding to the card's edge.

## A5. Component vocabulary (build modules from these — do not invent new markup)

Each one maps to a CSS class that already exists. A module composes these. If a
needed component does not exist, add it to `styles.css` as a reusable class (and
note it here), never as inline styles on a one-off node.

- **Switch strip** (`header.fleet`, 03-tabs.js): "All switches" (the map), a chip
  per switch with its state, "+ Add switch", Find (Ctrl K), MIB Explorer,
  Updates and the theme button. There is no log view in the page: `appLog`
  writes to the browser console and to the server's `app.log`.
- **Section list** (`nav.rail`, `paintRail` in 36-pages.js): `NAV` lists the
  sections and their pages. A section with pages opens to show them while one is
  open. Folders nest as the switch's menu does: a folder's kids are pages
  (`[key, title]`) or folders (`{ title, kids }`), so each page of the switch's
  menu is one page here, under the same folders and name (Port Management, PoE,
  Settings). A page whose part the switch's mode leaves out names why
  (`empty` in the card's `pages`), rather than standing blank. Health shows its warning count and Configuration "Unsaved". A new module
  goes on an existing page (`page` in `BUILTIN`), and only adds a page to `NAV`
  and `PAGES` for a reason. Configure is the switch's own web page (Advanced
  view): its chapters in its order, and each page under the name and in the
  chapter the switch gives it (docs/GUI-COVERAGE.md, checked by
  go/internal/pagetest/js/pages.test.js). A new feature goes on the page the switch has it on, and
  the coverage file says so; a part of a card that belongs on another page
  shows there through the card's `pages` (its sections or parts), not a copy.
- **Plate** (`.shead.plate`, 33-shell.js): the switch name with a pencil
  (`.ibtn`) for name, location and contact, the state tag, the facts (`dl.facts`:
  Model, Address, Firmware, Up for, Location), when it was read and "Read
  everything now". A module never adds to it.
- **Bars** (`.sbar.unsaved`, `.sbar.stale`): one line across the page under the
  plate, for a state that affects everything below it. They are painted by
  `paintShell(s)` only. The unsaved bar hides on the Configuration page, which
  is where it leads.
- **Page head** (`.sec-head`, `buildPageHead`): the page's title (`PAGES`)
  and no description under it, its jump links when it has more than two cards, and its
  fact strip (`.strip`, `pageStrip`): three or four facts, a warning one tinted.
  Only a page that watches something has a strip (What is plugged in,
  Spanning tree, Who is signed in, Versions, Files on flash), and only with
  facts no card on the page shows. A settings page has none: a strip that
  repeats the card under it says a thing twice, and the two copies can
  disagree. The unsaved state and the up-time are the bar's and the plate's.
- **Card** (`section.panel.card`, `buildPanel`): a titled card on the page's
  12-column grid, full width or `size: 'half'`. `bare` drops the card chrome
  (the readings on Health). `untitled` (on the built-in, or on one of its
  `pages`) keeps the title for screen readers only: the header shows just
  the card's own actions, and is not drawn when it has none (Checks on
  Health; the compare on Unsaved changes). A built-in can show on more than
  one page with `pages: { page: { title, untitled, sections | parts | hide |
  hideRows } }`, which `applyPageFilter` applies after every paint.
- **Feature ports card** (`FEATURE_CARDS`, `paintFeatureCard`): each category's
  Ports card lists the ports using that feature, with "In use / All ports" and
  "+ Add ports" (or "+ Change ports"). That and a row's Edit open the
  front-panel picker (`openPortPicker`): pick ports on a face drawn like the
  switch, then one change for all of them, sent through `buildBulkForm` and
  `bulkRun`. A port that faces another switch gets a warning line.
- **Setting row** (`.set-table`, 34-settings.js): a switch-wide setting is a row
  with its name and one line on what it does on the left, and its control right
  beside it, where the fixed-width label column ends (on a phone, under the
  label), never pushed to the card's far edge: `settingRow(key, title, desc, control)` mounted with
  `mountSettings(container, s, p, id, rows)`, so a write reconciles it in place. A
  setting that is on or off takes `toggleCell(on, run, { danger, label })`, a
  switch (`.sw-toggle`, `role="switch"`, text On or Off) that applies at once; a
  danger setting asks twice to turn off. A choice from a list takes
  `selectSet(options, current, apply)`, whose Set stays off until the choice
  differs. Never a "Setting | Now | Turn on/off" table.
- **Number setting** (`numberSet`, 34-settings.js): a whole number is
  `numberSet(current, min, max, apply, label, { unit, dflt, preset })`: the
  box, its unit, Set, then the switch's own hint, `(Range: 5 - 32768,
  Default: 30)` (`rangeHint`, `.set-hint`), as the switch's web page prints
  it beside every number box. `dflt` is the switch's default from
  docs/GUI-PAGES.md; leave it out where the switch names none. The
  description says what the setting does, not its range: the hint says that.
  A number box in a popout form is `numberField(label, numberBox(value, min,
  max, label), dflt)`, the same hint under it.
- **Timer pair** (`numberSet`'s `preset`): where the switch offers "Use
  Default" or "User Defined" (or "No Limit", "No Verification",
  "Immediate"), the row has the same pair, a `.seg` of two buttons, and the
  box is greyed until User Defined is picked. `preset: { label, value }`;
  value null is the setting's "none", sent as null. `useDefault: true` is
  the "Use Default" preset worth `dflt`.
- **Settings first, table second**: within a part of a card (one sub-heading
  to the next), the switch-wide setting rows come before the table, as on
  every page of the switch's own. go/e2e/layout_test.go walks every Configure
  page and fails on setting rows under a table, or a number box in a setting
  row without its range.
- **Port Settings edit form** (`portSettingsForm`, 35-every-port.js): the
  ports picked on the face or in the table open the switch's Port Settings
  Edit dialog: its fields in its order with its labels (`PORT_EDIT_FIELDS`),
  each starting at "Leave as it is", with the Operational lines under their
  settings when one port is picked.
- **Hidden until on** (`offNote`, `gateMoved`, 34-settings.js): when settings
  only work while a feature is on (a switch-wide toggle, or a mode that can be
  Off), they are not drawn while it is off: not greyed out, not "Not used
  while off". The feature's own control stays, and one muted line under it
  takes their place, `offNote(lead, kept)`: how to see them ("Turn on 802.1X
  to set its guest VLAN, MAC authentication and traps") and, after "Kept for
  when it is on:", what among them the switch still holds that is not its
  default (a guest VLAN, 3 time servers, a changed limit), so hiding never
  hides a surprise. The same goes for a mode's own parts (QoS: the DSCP
  override map is basic mode's, class maps advanced mode's) and for a
  feature turned on per VLAN (IPv6 first hop security: a check's settings
  show while it is on for at least one VLAN). Call `gateMoved(s, p, name,
  [on, kept])` before mounting, so turning the feature on or off repaints the
  card. Two things stay visible while it is off: what must be set up before
  it is turned on, or turning it on would cut something off (ARP
  inspection's fixed-address lists, SNTP authentication keys, SSH keys), and
  per-port or per-VLAN settings that also work without it (spanning tree's
  ports, for BPDU guard). Today: DoS prevention, 802.1X, the SNTP client,
  Plug and Play, QoS mode and iSCSI, IPv6 first hop security, DHCP snooping,
  ARP inspection, DHCP relay, the IGMP snooping querier, spanning tree, UDLD,
  loopback detection, SSH key sign-in, summer time and the voice VLAN's OUI
  mode.
- **Sub-heading** (`.sub-head`): a part of a card, `subHead(title, note, actions)`:
  the name, an explanation as a sentence on its own line (or a short count
  beside it) and, right after the name, its actions (`headBtn('+ Add server', fn)`).
  The eye never crosses the card to find a control.
- **Card header actions**: `setHeadActions(p, nodes)` puts a card's main action
  or a short fact in its header, right after the card's title (only refresh and
  fold stay at the far right); `setHeadTag(p, text, cls)` puts a state tag there.
- **Every port** (`.ep-face` / `.ep-bar`, 35-every-port.js): one view per
  page, named by the page (BUILTIN `pages` `view`: Port Settings, PoE, Port VLAN
  Membership, Port Security). Ports are picked on the face or by ticking rows;
  both share one set. What can cut a link asks twice.
- **A card on several pages** (BUILTIN `pages`, `pageSpecOf(s, key)`): each page
  shows only the sections it names (`sections`, by sub-heading or section title),
  the `parts` of a two-module card, minus `hideRows`; a card still waiting shows
  its waiting line. A painter reads the page's spec through `pageSpecOf`.
- **Cell tag**: a cell `{ v, tag }` adds a small tag after the value ("In Po1").
- **Part title**: `el('div','part-title', title)`, one level above a sub-heading.
  It marks a part of a panel that holds two modules (`paintParts`).
- **Status tag**: `el('span','pill '+variant, label)` where variant is
  `good|warn|crit|idle`. `.tag.ok|warn|crit` is the same look for the frame. The
  color is the meaning (A2).
- **Note / subtext**: `el('div','card-sub', text)`, muted, for empty states and
  secondary info.
- **Data table**: always via `mountKeyedTable` (§B3). Never hand-build a `<table>`.
- **Add control**: `addControl(label, onClick)`, a `.tbl-add-btn` in a `.tbl-add` row.
- **Row action**: `actGroup([...])` + `actBtnConfirm(label, fn, variant, title)`.
- **Buttons**: `.btn` is neutral. `.btn.primary` (cobalt) is the one action a
  form or bar exists for. `.btn-danger` is destructive and `.btn.quiet` a
  low-weight tool. A button is as wide as its label.
- **Popout**: `openTabbedPopout(s, title, tabs, timers, { sub, wide })` is the
  only popout. It opens in the middle of the screen over a scrim, with a Close
  button that takes focus, and **Esc** closes it. Its tab strip shows only with
  two or more tabs. Inside it, group fields with `formSection(title)` and lay
  them out with `field(label, control)`. Errors go on a red `.sw-err` line under
  the button. The graph explorer (`openGraph`) is a centred popout too.
- **Readings** (`.pulse` / `.reading`, Health): the six 30-second readings, each
  a value with a small graph that opens the graph explorer.
- **Checks** (`.cadence` + `.checks` / `.check`, Health): every check in the
  preset it runs in, from the server's list (`healthChecks`, `/api/checks`,
  SERVER-STANDARD §3e). Edit checks (`openEditChecks`) moves a check between
  the presets or out of both, one tap each, and puts them back with a two-tap
  reset, like Arrange this page.
- **Front panel port** (`.fp-port` + `up|poe|shut|fault|uplink`): one port as on
  the switch. Used by the Front panel, Every port and the picker.
- **Update progress** (`.update-bar` / `.update-steps` / `.update-log`,
  25-updates.js): a run's steps with a mark each (✓, spinner, ✕, ○), a note
  on the right (how far, or how long it took), a bar that fills by
  `transform`, the time so far and left, and the log in a `<details>`.
  Built once (`buildUpdateProgress`) and painted in place every second
  (`paintUpdateProgress`), so an open log keeps its scroll.
- **Change flash**: `flashValue(node)` adds `.value-changed` so that a value that
  just changed is felt.

## A6. Motion & feedback

Motion exists only to confirm change, never to decorate:
- Controls change color over `--dur-micro` on `--ease-out`. Only color, opacity
  and transform are animated. Nothing animates width, height, top or left, and
  nothing uses `transition: all`.
- A value that changed flashes once (`value-settle`, 1.7s).
- A button action spins, shows ✓ Done briefly, then reverts. `runButtonAction`
  (§B6) owns this entirely.
- **Reduced motion**: under `prefers-reduced-motion: reduce` there is no rise, no
  press scale and no flash, and spinners stop turning. Color feedback stays.

## A6a. Keyboard focus

Every control shows the same focus ring when reached by keyboard:
`outline: 2px solid var(--cobalt); outline-offset: 2px`, set once in
`styles.css`. A module never sets `outline: none` without that ring taking its
place. Mouse clicks show no ring. Find (Ctrl K or ⌘ K) reaches any page, setting
or port from the keyboard.

## A7. Layout & scroll

- The switch page is a grid: the section list (`--rail-w`) and the page column
  (`.main-col`). One page shows at a time (`showPage`); `renderSwitch` builds its
  cards in `BUILTIN` order, except Health, whose cards can be reordered and
  hidden with "Arrange this page".
- The Command line and Connection pages are not cards: Command line opens the
  terminal, Connection shows the sign-in form and how often the switch is read.
- The page scrolls in `.main-col`. **Scroll position is sacred**: any repaint
  preserves it (§B5). Only opening a page scrolls it to the top. A module never
  calls `scrollIntoView` except for a jump link, and never sets `scrollTop`.
- Wide content (tables, the front panel) scrolls within its own container. The
  page never scrolls sideways, down to 390px wide. Below 760px the section list
  becomes a row that scrolls sideways above the page, and half-width cards go
  full width.
- Every color works in both themes because it is a token. Never write a value
  that only suits one of them.

---

# PART B — BEHAVIOR

The behavioral rules. Because the visual components (Part A) are produced *by* these
helpers, following Part B yields correct visuals automatically.

## B1. Module families

There are three, by how their data is sourced. All of them obey the same VISUAL rules
(Part A) and the same WRITE rules (§B6) — those are universal. They differ only in
the data/refresh mechanism (§B4–§B5). §B2–§B3 (keyed paint + `mountKeyedTable`)
apply fully to every family: no panel rebuilds itself.

**Where a panel sits: one page of the section list.** A switch has one page per
entry in `NAV` (36-pages.js): Health, Events and logs, Drops and hardware, and Statistics (the GUI's Status and Statistics readings, one page each, read by the `stats` module) under Watch; the
switch web page's chapters under Configure (Administration, Port Management, VLAN
Management, Spanning Tree, Multicast, IPv4 Configuration, IPv6 Configuration,
General IP Configuration, Security, Access Control, Quality of Service, SNMP),
most with pages of their own; and Configuration, File Management, Reboot,
Diagnostics, Command line and Connection under Maintain. Every
`BUILTIN` entry names its `page`, and may show on more pages with `pages`;
`renderSwitch` draws one page (`s.page`, set by `showPage`). A status view and the
settings behind it sit on the same page as separate cards (The tree right now /
Settings), and a category whose feature is set per port has a Ports card
(`FEATURE_CARDS`) that can add any port.

**One panel, two modules: `paintParts`.** When two modules describe one subject (IPv4
and IPv6 addressing; firmware and the files on flash), they are one panel whose body
is the modules' paints one under the other, each in its own container under a
`.part-title` (`paintParts(s, body, p, [[title, paint], ...])` in
`11-panel-bodies.js`). Each paint follows §B2 inside its part exactly as it would as a
panel. A module painted as a part names its host panel in `PART_OF`
(`16-flash-capture.js`): its loader reconciles that panel, and that panel's Refresh
re-runs it. The part keeps its own module key for its state and routes; it has no
`BUILTIN` entry and no `KEYED_PANELS` entry of its own.

**(a) Health-data panels** — render from tables in the periodic SNMP walk (summary,
metrics, hardware, interfaces, auth, aaa, connected, stp). A `case` in `paintBuiltin`.
Read-mostly; any writes follow §B6. When the layout itself depends on the data (stp:
one block per VLAN or MST instance, each with a table or a note), the paint keeps a
signature of that shape on the panel and sets `s._ktStructural` when a reconcile
pass sees a different one; text that changes with each walk (facts, counts, notes)
lives in nodes built once and refilled in place.

**(b) Keyed write modules** — data from health tables (`go/internal/health/catalog.go`) (some `onDemand`), refresh
via `refreshTables`, tables via `mountKeyedTable`, reconcile in place. Dedicated
paint fn dispatched before the switch. **routing (the IPv4 part of IP addressing), vlans,
acl.** This is the preferred
pattern for any NEW interactive module, and §B2–§B6 describe it in full.

**(b2) Keyed panels with a server-side reader** — **snmpcfg, flash, capture**, and the
settings panels in `SERVER_PANELS` (**maint, system, portfeatures, stpsettings,
security, ipv6, qos, dhcp**, and **rmon** and **sflow**, which share the `monitor`
reader through `SHARES_READER`; the switch log and failed sign-ins share `logs`, and
the Drops and hardware cards share `watch`; Health's Hardware, a health-data panel, also draws its SFP modules section from `watch` through `ALSO_READS`, which repaints it when that reader lands and has its Refresh re-read it). The settings panels qualify under test 1 below for their
writes rather than their reads: each write is server logic over several PDUs (the
forms `tryForms` tries in turn, an undo when a step is refused, a TFTP copy), which
the browser's single `snmpSet` cannot do. They share one loader, one write path and
one "wait for the data" helper: `panelLoad(s, key)`, `panelWrite` /
`panelWriteAll(key, btn, s, ...)`, `panelLoaded(s, key, pane, build)` and
`panelEnsure(s, key)`; a new settings panel adds a `SERVER_PANELS` row (its state,
status URL, collection field and words) and writes nothing of its own. Since
v1.6.0 their data rides the server collection like every other panel's
(SERVER-STANDARD §3c: `go/internal/collector/modules.go`, carried on the snapshot as
`snmpConfig` / `flash` / `captures`, handed to the panel by
`adoptCollectedModules`), so they open from the snapshot with no load on open. What
follows describes their loader, which remains for a panel Refresh and a write's
targeted re-read. Rendered exactly like
family (b): a `paintXPanel(s, body, p)` that follows §B2, `mountInto` tables with
stable keys, counts and notes in stable nodes, registered in `KEYED_PANELS`, and
reconciled in place after a load or a write. The only difference is where the rows
come from: the module's own loader (`snmpLoad`) reads a server endpoint
(`/api/snmp-config`) instead of health tables, keeps the replies on the session
(`s._snmp.data`), and calls `reconcilePanelInPlace` (falling back to `repaintPanel`)
when they land. Its `PANEL_TABLE_DEPS` entry is `[]` so no table refresh repaints it,
and `refreshPanel` re-runs its loader for the panel's Refresh button. Flash files
(`flashLoad`, `/api/flash/list`) and Packet capture (`captureLoad`, `/api/opc/list`)
follow the same pattern with one read each: the server decodes the switch's file
table and joins the capture configuration and status tables (test 1 below), and
both modules' actions are server operations (TFTP download, the copy engine). A
running capture re-reads its list every 15 s while the panel is open; the timer
stops when no capture is active.

**When a module may have its own loader — the two tests.** A module gets its own
loader only if it meets AT LEAST ONE of these, and the choice is documented:
1. **Computed/server-side data.** The data is not a flat SNMP table the client can
   walk — it is a computed view that joins many tables or runs a probe/check on the
   server (snmpcfg's VACM model: a "community" row is synthesized from the Cisco
   community table + VACM security-to-group + access + view tree; plus an
   access-level probe and a target-integrity check — imperative diagnostics, not
   reads). A client-side join of flat walks does NOT qualify — see the ACL note.
2. ~~Periodic cost too high for the health timer.~~ **Retired in v1.6.0.** The
   per-switch gate (§B5a) caps every burst at the budget, and measured loads are
   small (snmpcfg ≈ 20 requests in one pass), so cost decides a module's cadence
   (every cycle, or the `settings` rule), never that it loads on open.

Its loader (used for a panel Refresh, or against an older snapshot without the module's data) still behaves like an on-demand load (§B4): once per visit, with
an in-flight guard and a 30-second timestamp, "Waiting for data…" until the first
reply (the first data arriving is structural), and the server reads run one after
another, not in parallel. **A write re-reads only the sections it changed** and then
reconciles (`snmpRefresh(s, ['communities'])`), never the whole module: a whole-module
reload on a single create/delete was the old failure mode (6 serial fetches for one
community change). A change in what the credential may do (full / read-only /
limited) changes the panel's layout, so it is structural too.

**ACL is NOT a module with its own loader — it is a keyed panel (b).** Its three tables
(`QOS_ACL.name/aceTidx/tuple`) are plain `getbulk` walks, its join is purely
client-side, and its load costs ~6 PDUs (~12-packet burst — negligible). It fails
both tests: the data is flat-walkable and the cost is trivial. So ACL's
tables are declared in `go/internal/health/catalog.go` (raw + onDemand, §B4), its join is one function
(`aclModel(h)`) that the paint, the write paths and the port/VLAN binding editor all
read, and its paint follows §B2 like VLANs: `mountInto` tables keyed by
`ace:<acl>.<rule>`, per-list rule counts and the Delete-ACL lock refreshed in place,
and `PANEL_TABLES.acl` so the panel's Refresh re-reads only its own tables. Having multiple tables/sections in one panel is NOT a reason
for a module of its own: routing and vlans are keyed panels with 5+ tables each. The only
criteria are the two tests above.

A handful of read-only, one-shot or live-append display tables outside the panels —
the tech-support parse output, the OID results grid, the syslog stream, the dot1x
trap matrix, the config history list (`plainTable`) — deliberately stay simple;
nothing reconciles them.

Obligations for every module, whatever its family: VISUAL rules (Part A) in full;
WRITE rules (§B6) in full (`snmpSet`/`snmpSetResult` or the module's one write
helper, `runButtonAction`, `markConfigDirty`, shared index helpers); a write's
`settle` returns the promise of the re-read so the spinner holds.

## B2. The paint function contract

Signature `paintXPanel(s, body, p)` — always take `p` if the module has keyed tables
(`mountKeyedTable` needs it).

Observe the reconcile guard `s._ktReconcile`:
- **false** (full paint): clear the body, build all scaffolding (section titles,
  add-controls, static text, and the stable containers for any scalar-driven
  status — see below).
- **true** (in-place reconcile): do NOT clear, do NOT rebuild scaffolding. Only
  re-mount keyed tables (they diff themselves) and refresh the **contents** of the
  stable scalar containers.

Concentrate the guard: build a `section()`/`scaffold()` helper and an
`emptyNote()` helper and call those, rather than sprinkling `if (!s._ktReconcile)`
across the function. (A module using the guard a dozen times is scattering
scaffolding and will drift; VLANs uses it ~3 times.)

**Scalar-driven status that can change (pills, toggles whose label depends on a
scalar):** build the container ONCE under the guard, keep a handle on `p`
(`p._xStatus`), and refresh its contents on EVERY pass (including reconcile) in
place. Do NOT rebuild it (that is a structural change → forces a full repaint →
scroll jump), and do NOT leave it reconcile-skipped (then it never updates after a
write). This is the pattern that fixed the routing L3/DNS status pills.

Skeleton:

```js
function paintXPanel(s, body, p) {
  if (!s._ktReconcile) clear(body);
  const h = s.health;
  if (!h) { if (!s._ktReconcile) body.appendChild(el('div','card-sub','Waiting for data…')); return; }

  if (!s._ktReconcile) ensureXLoaded(s);            // §B4, on-demand modules only

  const dv = (c, fb) => (c == null ? (fb !== undefined ? fb : '')
    : (c.display != null ? c.display : (c.value !== undefined ? c.value : c)));

  const section = (title, note, addLabel, onAdd) => {
    if (s._ktReconcile) return;
    const st = el('div','section-title', title);
    if (note) st.appendChild(el('span','st-note', note));
    body.appendChild(st);
    if (addLabel && s.target) body.appendChild(addControl(addLabel, onAdd));
  };
  const emptyNote = (msg) => { if (!s._ktReconcile) body.appendChild(el('div','card-sub', msg)); };

  // scalar-driven status: stable container built once, contents refreshed always
  if (!s._ktReconcile) { section('Status'); p._xStatus = el('div','card-sub'); body.appendChild(p._xStatus); }
  if (p._xStatus) { clear(p._xStatus); p._xStatus.appendChild(el('span','pill '+(ok?'good':'idle'), ok?'ON':'OFF')); }

  // a data section:
  section('Things', rows.length + ' items', 'Add thing', () => openThingForm(s));
  if (rows.length) body.appendChild(mountKeyedTable(s, p, 'things', COLS, rows, opts));
  else emptyNote('No things.');
}
```

## B3. Tables — always `mountKeyedTable`

Never hand-build a `<table>`. `mountKeyedTable(s, p, id, cols, rows, opts)`:
- `id` stable per table; `rows` are `{ key, cells }` with a stable `key`.
- cells: `{ v }` text · `{ cellNode }` built node (action group) · `{ pill:true, v }`
  status pill. Action cells carry a `sig` so the diff distinguishes them.
- `opts.pageSize` paginates; the engine preserves the current page across reconciles.
- Reconcile-aware: called identically on full paint and reconcile.

**Placement — ALWAYS place a keyed table with `mountInto(container, s, p, id, cols,
rows, opts)`, never `container.appendChild(mountKeyedTable(...))`.**
On a reconcile, `mountKeyedTable` reconciles the existing table node in place and
returns it; re-appending that already-attached node MOVES it to the end of the
container. A panel with more than one keyed table that does a non-structural in-place
reconcile (same table set, same columns, only row data changed) therefore piles every
table at the bottom, detached from its section title — the routing-panel "tables jump
to the bottom" bug. `mountInto` appends only when the node is not already in the
container, leaving an in-place-reconciled node where it sits; for a single-table panel
it is a harmless no-op append.

This rule is universal (not "multi-table only") because the vulnerability is easy to
misjudge: the condition is *(keyed panel) × (>1 table) × (a non-structural reconcile
fires)*, and the last two are not obvious at the call site. `interfaces` looks
single-table (`ports`) but also mounts `channels`; `auth`'s session tables reconcile
in place even though its radius/tacacs tables are in `PANEL_FULL_REPAINT_TABLES`;
`hardware` and `connected` are multi-table and only *looked* safe because their data
rarely changes. Using `mountInto` everywhere removes the judgment call — a table is
always placed correctly regardless of how its panel reconciles. All keyed panels in
the app use it.

## B4. On-demand loading (tables NOT in the periodic walk)

Large/rare tables are marked `onDemand` in `go/internal/health/catalog.go` and loaded once per visit via
a guarded helper (the Connected/MAC pattern):

```js
function ensureXLoaded(s) {
  if (s._xFetching || !s.target) return;
  if (Date.now() - (s._xFetchedAt || 0) < 30000) return;   // once per visit
  s._xFetching = true;
  xRefresh(s).then(() => { s._xFetching = false; }, () => { s._xFetching = false; });
}
```
Guard with BOTH an in-flight flag and a 30s timestamp (without the timestamp an
empty result re-fetches every repaint and thrashes the switch). The fetch goes
through the module refresh (§B5), never a bespoke `fetch`.

**Raw table mode — for a panel that joins several subtrees itself.** A normal health
table is *pivoted* into one row per index with named columns. A panel that builds its
rows by joining multiple subtrees with pointer indirection (the ACL panel: header →
ACEs → tuple values) reads the *un-pivoted* walk rows instead (`{ index, column,
value, display }`). Declare such a table with `raw: true` (and `oid`, or `oids` for a
list of subtrees to walk and concatenate); `health.Collect` then returns the raw walk rows
and the panel's existing join reads them unchanged. This is how ACL became a keyed
panel (B1b) without rewriting its join: its three tables (`aclNames/aclAces/
aclTuples`) are `raw` + `onDemand`. A panel whose first load is still pending shows
"Waiting for data…" (not an empty-state note) until its table key exists in
`s.health`, and treats that first arrival as a structural change on a reconcile
pass; `applyFullHealth` carries an on-demand table forward, empty or not, once it
has been read. Use `raw` only
when a panel genuinely joins subtrees itself; a single flat table uses the normal
pivoted form.

## B5. Refresh — ALWAYS delegate to `refreshTables`

A module NEVER hand-rolls its data refresh. Wrap `refreshTables(s, tables)` — the one
canonical path — which provides, for free: scroll preservation (`scrollKeeper`),
defer-when-busy (coalesces against an in-flight walk/write), in-place reconcile of
every panel whose `PANEL_TABLE_DEPS` include a changed table (scroll-preserving
`repaintPanel` fallback), and a promise that resolves only after the UI reflects the
change (so a button can spin until then).

```js
const X_TABLES = ['tableA','tableB', 'scalars'];   // include 'scalars' if any
                                                    // status reads from a scalar
function xRefresh(s) {
  if (!s.target) return Promise.resolve();
  s._xFetchedAt = Date.now();                       // keep ensureXLoaded from double-firing
  return refreshTables(s, X_TABLES);
}
```
Register the module: add it to `KEYED_PANELS` (reconcile in place) and to
`PANEL_TABLE_DEPS` (so `refreshTables` knows to reconcile it, including `scalars` if
any status is scalar-driven). Do NOT call `reflowTallPanels` from a refresh —
`refreshTables` handles layout; an extra reflow fights scroll preservation. (Reflow
belongs only in the one-shot on-demand loader's first populate, as Connected does.)

**If a status reads from a scalar, `X_TABLES` MUST include `'scalars'`** — otherwise
the write succeeds but the UI never re-reads the scalar and the status goes stale
(the DNS-toggle bug).

## B5a. The SNMP cost budget (pps)

The app must not raise the switch's CPU input rate by more than **~100 pps**. Every
periodic walk and every panel load spends SNMP PDUs against that budget, so what goes
on the periodic timer is a cost decision, not just a correctness one.

- **Enforced per switch.** Every session (`snmpx.Open`) sends through
  one spacing gate per switch (`SNMP_MAX_RPS`, default 100 requests a second),
  shared by walks, GETs, SETs and the probe. The estimates below decide what is
  worth sending; the gate guarantees the ceiling whatever is sent, and it alone
  sets the pace. Lower `SNMP_MAX_RPS` for a switch that needs gentler traffic.
- **Every read's cost is tested.** `go/internal/api/budget_test.go` replays each
  recorded switch (`test/fixtures/live/*-agent.json`) and fails when a full
  collection or the settings read sends more requests, or makes the switch
  send more values, than its ceiling. A feature that genuinely needs more
  raises the ceiling in the same change and says why in its release notes.
- **Values are the time.** The lab switch spends about 1 ms on each value it
  sends and well under that on a request (16 Dec 2026, `perf-probe`): a GET of
  one value 1 ms, a GETBULK of 10 values 13 ms, of 40 values 41 ms. Reading over
  two or four sessions at once is no faster (it answers one at a time). So a
  read is made cheaper by asking for fewer values, not fewer requests: each walk
  asks for one row first (`snmpx.WalkRaw`, `WalkColumns`), so an empty or short
  table does not bring back the next table's rows.
- **The collector's reads go last.** Its sessions are `Background`
  (`snmpx.Session`): each request waits while a page's read or a write runs on
  the same switch, and a write stops a running collection at its next request
  (`Stop`, `collector.HoldForWrite`).
- **Module readers walk named columns together.** `WalkColumns`
  (`go/internal/reads/reader.go`) carries every column in one GETBULK stream, like
  the health collection; a reader never walks its columns one at a time. The list of
  present interfaces is read once per session (`PresentTypes`) and shared by
  every reader that needs it.
- **Averaged vs burst.** Averaged over the refresh interval (default 300s) almost
  anything is cheap. The constraint is the **burst**: a load fires all its PDUs in a
  ~1–2s window, and that spike is what approaches the budget. Estimate a load as
  `walks × PDUs-per-walk × 2 (req+resp)` landing in ~2s. A flat table of a few rows is
  ~1 PDU; a getbulk over a 400-port table is several. Measured (v1.6.0): ACL ≈ 6,
  route table ≈ 3, capture list ≈ 2–5, MAC table ≈ 10–55 (300–2,000 entries),
  Flash files ≈ 5, SNMP configuration ≈ 20 in one pass (it was 19 walks / ~35 when
  each list read its own tables) — against ~140 for a whole full collection. The
  old "snmpcfg ≈ a ~100 pps burst" estimate predates the gate and is withdrawn.
- **Every panel rides the collection; cadence is the cost lever (§B1).** Since the
  gate caps every burst, a panel's cost decides only HOW OFTEN its data is read, not
  whether it is on the snapshot: cheap or fast-changing data every full collection;
  configuration-like data under the `settings` rule (re-read after a change, a
  reboot, a Refresh, or hourly). A panel never loads on open.
- **Per-port tables are `perPort`, settings are `settings`** (SERVER-STANDARD
  §1a). A table with one row per port is marked `perPort` so it is fetched for
  the interfaces that exist, not walked across the whole ifIndex space; a table
  of configuration is marked `settings` so the collector carries it between
  reads. Named columns are always walked together.
- **`onDemand` is a last resort.** No table uses it since v1.6.0. A table only
  belongs there if even the `settings` cadence would be too costly, and that is a
  measured, documented decision.
- **Writes re-read the minimum.** A write settles by refreshing only the affected
  table(s)/section (§B5, §B6), never the whole panel or a full re-walk — both for
  snappy UX and to keep write-time PDU bursts small.

## B6. Writes

- **Every SNMP write** → `snmpSet(s, vb)` (throws) or `snmpSetResult(s, vb)`
  (returns `{ok,body}`). Never a bespoke `fetch` to `/api/snmp/set`. One varbind or
  an array, sent as one atomic PDU.
- **Every write button** → `runButtonAction(btn, spec)`. It owns spinner → run →
  check `ok` → `onApplied` → `settle` (awaited) → ✓ Done / fail+restore, plus the
  minimum-visible-spin floor so a fast write still registers. `settle` MUST return
  the refresh promise so the spinner holds until the UI updates:

  ```js
  runButtonAction(btn, {
    failLabel: 'Delete route',
    run:       () => rowStatusDelete(s, STATUS_OID + '.' + index),
    ok:        (res) => res && res.ok && !(res.body && res.body.error),
    onApplied: () => markConfigDirty(s),
    settle:    () => xRefresh(s),          // returns the promise — not Promise.resolve(x())
  });
  ```
  The old hand-rolled lifecycle — `beginApply` / `flashButtonOk` / `resetApply` — is
  **deprecated and must not be used in new or edited code**; it predates
  `runButtonAction` and reimplements the same spinner/done/revert without the minSpin
  floor or a consistent settle. A write button that still uses it is a conformance
  deviation (rule 8). **Compose with a confirm** the established way — a two-tap
  confirm wraps a handler that calls `runButtonAction`:
  `withConfirm(btn, (e) => runButtonAction(e.currentTarget, { … }))` (what
  `actBtnConfirm` does, and the interface-settings editor). A multi-field
  editor's `run` performs the whole ordered batch and returns `{ ok, failures }`; its
  `settle` does the computed re-read; detailed per-field errors may go to the form's
  own message line via `error` rather than a toast.
- **Row deletes** → `rowStatusDelete(s, statusOid)` — tries `destroy(6)`, falls back
  to `notInService(2)`→`destroy(6)`. **But first decide whether the row is
  deletable at all**, and gate the control rather than offering an action the switch
  will always reject. Two established cases:
  (a) a switch-owned row (a DHCP-learned DNS server, per its Owner column) is
      removed by changing DHCP, not SNMP;
  (b) the DNS-server (sbelt) table on this C1300 firmware rejects *every* documented
      delete path — direct `destroy`, `notInService`→`destroy`, clear-name+destroy,
      the Ext-owner teardown, and the standard-table destroy all return
      `CommitFailed` — even though the MIB says the row is deletable and the add path
      works. This was established by a delete-probe that tried each variant (rule 5:
      the negative was proven, not assumed), after reading both CISCOSB-dnscl.mib and
      rfc1612.mib. Both cases show a 🔒 with a reason instead of a Delete button.
  (c) the SNMP community or SNMPv3 user the app is connected with: the server
      flags it `inUse` (it knows the resolved credential, including a saved
      switch's) and the panel shows `🔒 in use` instead of Delete.
- **Protect connectivity-critical writes.** A write that could sever the app's own
  SNMP path to the switch is locked, not merely confirmed — the same protection the
  management SVI/VLAN already has (`isManagementIf`). This covers deleting the
  default route or a route whose network contains the management IP
  (`routeDeleteRisk`), and by extension any future write that would tear down the
  interface, VLAN, or address carrying `s.target.host`. Lock the control with a
  visible reason rather than letting the user cut themselves off; a write the app
  cannot recover from is worse than a write the switch rejects. The routed-port
  mode follows this: a routed port holding the management address cannot be
  turned back into a switchport, and a port flagged as the uplink cannot be made
  routed (`buildSwitchportEditor`), each locked with the reason shown.
- **RowStatus creates** set the mandatory columns and `createAndGo(4)` in ONE PDU (a
  bare RowStatus set returns InconsistentValue).
- **Multi-row writes leave nothing half-made.** When one change spans several rows
  that point at each other (an ACL rule = tuple rows + the ACE that points at them),
  a failed later step removes the rows the earlier steps created; a delete also
  removes the pointed-at rows that nothing else still references; and a replace
  keeps the old pointed-at rows until the new row is in, so the old row can be put
  back at its own index if the new one is refused (`createQosAce`, `editQosAce`,
  `deleteQosAce` in 14-acl.js). A replace keeps the row's index when order matters.
- **`markConfigDirty(s)`** in `onApplied` for any running-config change, so the
  unsaved badge/banner update.
- **Index encoding** uses the shared helper matched to the MIB index type:
  - plain `IpAddress` index → `ipToOidIndex(ip)`
  - `InetAddress` index → `ipv4IndexV4(ip)` / `nameserverIndex(ip)`;
    decode with `inetIndexToIp(idx)`
  - `DnsNameAsIndex` (Cisco DNS tables) → `dnsNameIndex(name)` /
    `dnsNameIndexParse(idx)` — DNS wire format (`<total-len>.<label-len><label>…0`),
    NOT flat ASCII. Verified against switch-created rows; a flat-ASCII encoding is
    rejected with NotWritable/NoCreation. Prefer the row's own `r.index` for a
    delete (authoritative) over re-encoding.
  - `InetAddress` column VALUE → `ipv4ToHex` / `hexToIpv4`
  Never hand-roll index math.

## B7. Registration checklist for a new module

1. `go/internal/health/catalog.go` (`tableWalks`): add table walk(s); mark per-port ones `perPort` and configuration
   `settings` (SERVER-STANDARD §1a); include any companion
   table needed to classify rows (e.g. an Owner table that says static vs dynamic).
2. `BUILTIN` panel list (`public/src/04-health.js`): `{ key, title, page, group?, span, h, needs }`
   (§B1 "Where a panel sits"). A module that belongs with an existing panel's subject
   is a part of it (`paintParts`, `PART_OF`), not a new entry.
3. `paintBuiltin`: `if (key === 'x') { paintXPanel(s, body, p); return; }`.
4. `KEYED_PANELS.add('x')`.
5. `PANEL_TABLE_DEPS.x = [ ...tables..., 'scalars'? ]`.
6. Paint per §B2–§B3; loader per §B4; refresh per §B5; writes per §B6. Visuals come
   from the helpers (Part A) automatically.
7. Reuse index/enum helpers; never hand-roll.

## B8. Shared helpers index (the toolbox a module is built from)

| Concern | Helper |
|---|---|
| Full data refresh (scroll-safe, defer-safe) | `refreshTables(s, tables)` |
| Preserve scroll around a manual repaint | `scrollKeeper(s)` |
| Repaint one panel (scroll-preserved) | `repaintPanel(s, key)` |
| Reconcile one panel's keyed tables in place | `reconcilePanelInPlace(s, p)` |
| Build/diff a data table | `mountKeyedTable(s, p, id, cols, rows, opts)` |
| Place a table (multi-table panels) | `mountInto(container, s, p, id, cols, rows, opts)` |
| A one-shot table outside the panels (config history) | `plainTable(s, cols, rows)` |
| Load / re-read a module with its own loader (b2) | `snmpLoad(s)`, `snmpRefresh(s, sections)`, `flashLoad(s, highlight)`, `captureLoad(s)`; a settings panel: `panelLoad(s, key)` (`SERVER_PANELS`) |
| Load a settings panel once on a full paint | `panelEnsure(s, key)` |
| Write from a settings panel (button lifecycle, unsaved mark, re-read) | `panelWrite(key, btn, s, url, payload, failLabel, onApplied)`, several in a row `panelWriteAll(key, btn, s, [[url, payload], ...], ...)` |
| Build a popout tab from a settings panel's data | `panelLoaded(s, key, pane, build)` |
| A read-only card drawn from a settings reader: its data, or a note on why there is none yet (no SNMP, waiting, an error), with the shape change made structural | `readerReady(s, body, p, key, what)` (16-flash-capture.js). The switch log, failed sign-ins, open connections, neighbour checks and the Drops and hardware cards use it |
| One port's 802.3bt pair set in words / its counted faults / whether pair set B is in use | `poeBtPairWords(x)` / `poeBtFaults(bt)` / `poeBtInUse(x)` (28-port-features.js): the popout's PoE tab and the PoE card on Health agree |
| A file on the switch's flash, as bytes / as a download | `flashFetch(s, fileName)` / `flashDownload(s, fileName)` (16-flash-capture.js), over `/api/opc/fetch-flash` (`FetchFlashFile`, go/internal/cfgcopy). Flash files and the crash report on Unexpected restarts use them |
| POST to this app's server (never throws) / reconcile a b2 panel | `sidePost(url, payload)` / `sideRepaint(s, key)` |
| A setting that may not be reported: words, pill cell, select | `onOffWord(v)`, `onOffCell(v)`, `onOffSelect(on, yes, no)` |
| One panel made of two modules | `paintParts(s, body, p, [[title, paint], ...])` + `PART_OF` |
| One popout tab made of several modules' tabs | `stackedTab(label, [tab, ...])`; a part whose sections carry their own titles says `sub: ''` |
| Some of one port's per-port settings, as a popout tab | `portFeaturesTab(s, ifx, label, parts, quiet)` (28-port-features.js). The parts: `portsec`, `storm`, `discovery`, `lldpsends`, `location`, `loopback`, `protected`, `udld`, `green`, `eee`, `cable`. Each sits on the popout tab of the switch chapter that has it |
| A port's popout | `openPortDetail(s, detail, opts)` (06-panels.js). The tabs follow the switch's chapters: Port, PoE, Green Ethernet, VLANs, Discovery, Spanning tree, Security, QoS, ACL, Diagnostics. A Configure page's port table passes `focus` (its Every port view or feature card form) and gets only that page's settings (`PORT_FOCUS`); Health and Find open the whole popout |
| Server: a SET that rejects on any varbind error, varbind builders, a string index | `go/internal/reads`: `SetVarbinds`, `I` `G` `OCT` (write.go), `NameIndex(str)` (diag.go; length-prefixed, for a string index that is not IMPLIED: capture points, management access lists, traceroute tests), `TryForms` (`trustReadBack` for a table that refuses a SET it carried out, such as the local users) |
| Server: a VLAN id or ifIndex from the browser | `go/internal/reads`: `CheckVlan(vlan)` (write.go, 1 to 4094), `CheckIfIndex(ifIndex, frontPanel)` (ports.go; `frontPanel`: below 1000, no port channels or VLANs) |
| Server: GET, named scalars, a bounded subtree walk, value converters | `go/internal/reads/reader.go`: `GetChunk`, `GetScalars(map, chunk)`, `WalkSubtree(base, maxRows)`, `WalkColumns(table, cols)`; converters `Num` `Truth` `Text` (js.go) |
| Server: a settings route (target check, one session, write hold, 400 vs 502) | `go/internal/api/reads.go`, `writes.go`: `readRoute`, `writeRoute(tag, path, what, fn, userError, session)`; `session` (`{ timeout, retries }`) is for a write the switch is slow to answer and must not get twice (a new HTTPS key: 30 s, no retry) |
| One tab per switch: a target's key, the tab that already has it, going to a tab (reopening one put away) | `switchKey(target)`, `findSwitchFor(target, except)`, `goToSwitch(sw)` (03-tabs.js). Adding a switch that has a tab goes to it (`sendToExistingTab`, from `startHealth`/`proceedHealth`); the topology's Open/Go to buttons use `goToSwitch`; `saveState` keys on `switchKey` |
| A text input / a select from `[{label, value}]` | `textInput(value, placeholder)`, `selectInput(options, value)` |
| ~~Old button lifecycle — REMOVED~~ | `beginApply` / `resetApply` deleted (no callers); `flashButtonOk` is now internal to `runButtonAction` only → always use `runButtonAction` |
| Wrap existing cell arrays as keyed rows | `keyedRowsFrom(cells, rows, keyFn)` |
| Write SNMP (throws) | `snmpSet(s, vb)` |
| Write SNMP (returns {ok,body}) | `snmpSetResult(s, vb)` |
| Delete a RowStatus row (with fallback) | `rowStatusDelete(s, statusOid)` |
| Button lifecycle (spinner→run→settle→done) | `runButtonAction(btn, spec)` |
| Show a line diff (`diffLines` result) | `diffPre(diff)` → `<pre class="diff">` |
| Read-only GET of an app API (throws on error) | `getJson(url)` |
| App-level window (not per switch) | a `.dialog-card` in its own overlay, like `#panel-dialog` and `#update-dialog` (25-updates.js) |
| Flash a changed value | `flashValue(node)` / `flashValues(nodes)` |
| The Health checks and their presets / the preset one check runs in | `loadHealthChecks()`, `setHealthChecks(list)` / `checkPlace(id)` (36-pages.js) |
| The 30-second judgement the snapshot carries between full reads | `applyChecks(s, checks)` (04-health.js) |
| Mark running-config dirty | `markConfigDirty(s)` |
| Section title + optional add-control | the module's `section()` (per §B2) |
| Add-control button | `addControl(label, onClick)` |
| Row action group / confirm button | `actGroup([...])`, `actBtnConfirm(...)` |
| Status pill | `el('span','pill '+variant, label)` |
| Modal form | `openTabbedPopout(s, title, tabs, [])`, `formSection`, `field` |
| Two-tap confirm only when the click is drastic | `withConfirm(btn, run, { when, confirmText, explain })`: `when()` false runs on the first tap; `confirmText` may be a function naming what goes; `explain` is the consequence in words, shown under the armed button and announced (never only in a `title`, which touch and keyboard users never see). `actBtnConfirm(label, fn, variant, title, { confirmText, explain })` passes them on. Shutting down a port that faces another switch uses it |
| What an armed button says | Always "Tap again to <what happens>", never a bare question. `withConfirm` makes it from the button's own label (`tapAgainText`: "Delete" arms as "Tap again to delete"); a `confirmText` starts the same way ("Tap again to overwrite startup"). The consequence is never on the button: it goes in `explain` |
| An error from a button press | `toast(message, 'error')` says it in place: a `.sw-err` line with `role="alert"` under the row of buttons that was just pressed (`sayErrorHere`), which stays until the next button press. It floats at the bottom-right only when that button is gone (the dialog closed). A form that already writes its own `.sw-err` line under the buttons is left alone. Never tell an error with a notice that times out |
| A label tied to its control | `field(label, control)` ties them (for/id) so the label names the control and a click on it goes there; `tieLabel(label, control)` does it for markup built another way (the per-switch template). A control with no visible label gets `aria-label`. A placeholder is an example, never the name |
| Pick several of a list | `checkPick(options, selected, groupLabel)` returns `{ node, values() }`: a group of tick boxes (`.ch-members`). Never `select[multiple]`, which needs Ctrl held and drops every choice on a slip |
| Pick one of a few, each perhaps with its own input | `radioPick(options, value, groupLabel)` (options `{ label, value, extra }`) returns `{ node, value(), onChange(fn) }`: radio buttons (`.radio-list`); an option's `extra` input is enabled only while it is picked. Use it where the switch's own page has radios (Use Default / User Defined); a `<select>` for a longer list |
| A sentence that names another page | Follow it with `openPageLink(s, key, close)` ("Open <page title>", `.link-btn`), and name the page as the section list does (`PAGES[key].title`) |
| One port's state changed | `portRowChanged(s, ifIndex)` (04-health.js): patches the port's row, redraws the front panel and tells the port's open popout (`s._portWatch`). `refreshOnePort` ends in it; `adoptPortAdmin(s, ifIndex, body)` shows a shut down or turn on from the write's own answer first |
| Which clicks take two taps | Every delete; a write that replaces something in place (overwrite startup, change an existing address, rebuild a channel's members, configure the switch's logging); a port setting that can drop the link (speed/duplex, switchport mode, 802.1X port control); a key sent without SNMPv3 privacy. Add, create, rename and other saves take one tap. A two-tap button arms in place (`withConfirm`); never a separate Yes/Cancel row |
| IPv4 address of an L3 interface (VLAN SVI or routed port) | `buildSviEditor(s, iface, ifIndex, pane, done)` in `15-ipv4-addressing.js`, `iface` = `vlanIface(vlan)` or `l3Iface(s, ifIndex)`; one editor, one management lock. Every interface address is set in the IP addressing panel only (`openIpv4Editor`, `openIpv4AddForm`), never in a VLAN or port popout |
| Remove one interface's address / DHCP client (reports failure) | `removeIfAddress(s, ifIndex, cur, dhcpOn)`; `teardownSvi(s, ifIndex)` is the best-effort teardown before a VLAN delete or a switch back to switchport |
| The switch's ports from a collection (port list, PoE, VLANs, mode, L2/L3, 802.1X, uplinks) / one port's popout detail | `derivePorts(s, h)` / `portDetail(D, r, poe)` (11-panel-bodies.js). Interfaces and the Front panel both use them. A port faces another switch (`D.uplinks`) only for a CDP/LLDP neighbour whose `kind` is switch or router (`lldpKind`/`cdpKind` in go/internal/health, from its capabilities), or the spanning-tree root port |
| A collected cell's text (`display`, else `value`) | `cellValue(c, fallback)` |
| The switch page's frame: header, unsaved bar, not-answering bar | `paintShell(s)` (33-shell.js), called from `applyHealthState` and `paintReachability` |
| The state in words ("OK", "1 fault", "Not answering") | `stateWords(s)`: it counts `checkRows(s)`, so the tab, the header and "N need a look" agree |
| Every Health check as judged now (`{ id, label, rule, value, level, place }`) / the page that fixes one | `checkRows(s)` / `checkFixPage(row)` (36-pages.js). The six readings at the top of Health (`READING_CHECKS`) are never listed in the Checks card: the readings show their own state |
| Whether a PoE status is a fault / it in words | `poeFaultAt(status, linkUp)` / `poeStatusWords(detection, linkUp)` (33-shell.js): a "fault" counts only with no link, as the server's health collection judges it, so the front panel, the PoE reading, Every port and the server agree. `portLinkUp(s, ifIndex)` for a port's link |
| A front-panel port's look / its key | `faceClass(st, uplink)` / `faceLegend()` (33-shell.js): Health and Ports draw the face with them |
| The spanning-tree mode in words | `stpModeWords(s, fallback)` (29-stp-settings.js): the configured mode the Mode select shows, else the detected family |
| Open a page / the section list / a page's head and fact strip | `showPage(s, page)` (03-tabs.js), `paintRail(s)`, `buildPageHead(s, page)` / `pageStrip(s, page)` (36-pages.js) |
| A tag in a panel's header | `setHeadTag(p, text, cls)` |
| A category's Ports card / the front-panel picker | `paintFeatureCard(s, body, p)` / `openPortPicker(s, cfg, pre)` (36-pages.js) |
| A setting row, its switch, a list of them | `settingRow(key, title, desc, control)`, `toggleCell(on, run, opts)` / `toggleSwitch(on, run, opts)`, `mountSettings(container, s, p, id, rows)` |
| Settings hidden while their feature is off (A5) | `offNote(lead, kept)`, `gateMoved(s, p, name, sig)` |
| A choice from a list with its Set button | `selectSet(options, current, apply, label)`; the switch's radio choices: `choiceSet(options, current, apply, label, opts)`; its tick boxes under one label: `checksSet(options, current, apply, label, opts)`. `opts.confirm` makes Set ask twice |
| A whole number with Set, its range and default, or the switch's Use Default / User Defined pair | `numberSet(current, min, max, apply, label, { unit, dflt, preset, useDefault })` |
| The switch's "(Range: a - b, Default: d)" hint | `rangeHint(min, max, dflt)`; in a form, `numberField(label, numberBox(...), dflt)` |
| A heading inside a card, a header button, actions in a card's header | `subHead(title, note, actions)`, `headBtn(label, fn, title)`, `setHeadActions(p, nodes)` |
| A VLAN as tables show it ("999  guest") / a phrase in sentence case | `vlanLabel(s, vid)` / `sentenceCase(t)` |
| A count with its noun ("1 port", "3 ports"; never "port(s)") | `nOf(n, one, many)` (01-core.js); `n` may be a formatted number |
| A time / a date and time, 24-hour ("16:30", "1 Dec 2026, 16:30") | `timeOf(t, secs)` / `dateTimeOf(t)` (01-core.js). Never `toLocaleString` or `toLocaleTimeString` directly: they follow the browser's 12- or 24-hour habit, so two screens disagree |
| A camelCase value from the switch in words ("internalRedundant" as "Internal redundant") | `camelWords(v)` (01-core.js); `cellsOf(..., { words })` applies it to a column |
| A panel drawn from another panel's reader (Multicast snooping from security) | `SHARES_READER` (16-flash-capture.js): the reader's load repaints both |
| A value in the fixed-width face in a keyed table | `{ v, mono: true }` |
| The user IPv4 addresses (static/dhcp rows of rsIpAddrTable) | `ipv4Addresses(s)` |
| IpAddress index ↔ | `ipToOidIndex` |
| InetAddress index ↔ | `ipv4IndexV4` / `nameserverIndex` / `inetIndexToIp` |
| DnsName index ↔ | `dnsNameIndex` / `dnsNameIndexParse` |
| InetAddress value ↔ | `ipv4ToHex` / `hexToIpv4` |

When a change needs something not in this table, add the helper and add its row here
(governing rule 3).
