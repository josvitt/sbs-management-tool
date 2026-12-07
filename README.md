# SBS Management Tool

A web app for managing Cisco Catalyst 1200, 1300 and 1300X business
switches. It runs on one PC and you use it in a browser at
`http://localhost:3000`. It talks to the switches over SNMP, SSH and the
serial console.

What it does:

- **One page per job, for each switch.** Each switch gets a chip in the
  strip across the top, and the menu down the left has three parts:
  - **Watch:** Health (six readings checked every 30 seconds, the front
    panel, every check the app makes, hardware and recent events), Events
    and logs, and Drops and hardware (queue and storm control drops, PoE
    on every port, the SFP modules plugged in and their readings, and how full the hardware tables
    are). **Edit checks** chooses which checks run every
    30 seconds and which wait for the full read.
  - **Configure:** System (name and time, users and access, SNMP), Ports,
    Spanning tree, VLANs (with Voice VLAN and multicast snooping), IP and
    routing (IPv4, IPv6, DNS, ARP table, DHCP relay), Security (802.1X,
    DHCP and ARP protection, IP source guard, DoS protection, access lists)
    and QoS. A setting made per port can be added to any port from a picker
    drawn like the front panel.
  - **Maintain:** configuration files and versions, firmware and flash,
    reboot, diagnostics (packet capture, port mirroring, RMON and sFlow,
    ping and traceroute), the command line and the connection.
- **Changes from the dashboard.** Ports, VLANs, IP addresses, port
  channels, spanning tree (per VLAN too), QoS, AAA servers, ACLs, SNMP,
  local users, management access rules, time servers and summer time, DHCP
  relay, IP source guard, DoS protection, loopback detection, jumbo frames,
  RMON alarms, port history and sFlow. You can also bounce PoE and shut or
  enable ports. A change that is hard to undo asks you to confirm, and a
  change that would cut the app off from the switch is locked, with the
  reason shown.
- **Configuration files.** It fetches the running and startup configs,
  shows the differences, saves running to startup, and keeps past versions
  that you can restore to startup.
- **Events.** It receives syslog and SNMP traps from the switches and shows
  them live.
- **Tools.** Find (Ctrl K) jumps to any page, setting or port. There is a
  topology map, an SSH or serial console, a `show tech-support` viewer, and
  a MIB Explorer that searches the Catalyst MIBs by name, number or
  description. You can add your own readings for any MIB object.
- Light and dark themes follow the computer, or the ◐ button.

Collection runs on the server, so closing the browser does not stop it.

## Install

**The quickest way (Windows):** download **`sbs-management-tool.exe`** from
the [Releases page](https://github.com/josvitt/sbs-management-tool/releases/latest),
put it in a folder of its own outside `C:\Users` (for example
`C:\sbs-management-tool`), and double-click it. That one file is the whole
app: it opens the dashboard in your browser, and its window stays open while
it runs. It keeps your switches, logs and history in that folder, and the
Updates button replaces the file itself. To run it as a service instead,
open a command prompt as administrator and run
`C:\sbs-management-tool\sbs-management-tool.exe -service install`. On Linux the
same file is `sbs-management-tool-linux-amd64` (or `-arm64`): rename it
`sbs-management-tool`, make it executable and run it.

**Or the folder download**, with the batch files below:

1. Download the newest release from the
   [Releases page](https://github.com/josvitt/sbs-management-tool/releases/latest):
   **`sbs-management-tool-v<version>.zip`** (not *Source code*), and unpack
   it. It comes with everything it needs, so nothing is installed from the
   internet. (Or clone the repository with
   `git clone https://github.com/josvitt/sbs-management-tool.git`, install
   [Go](https://go.dev/dl/) and run `npm install && npm run build:server`
   once: a copy of the source has no server program built.)
2. Double-click **`start.bat`**. Node is not needed (since 2.74.0).

Your browser opens the dashboard. A console window titled "SBS Management Tool
Server" stays open while the app runs. Close it, or press Ctrl+C, to stop
the app.

Not on Windows? Unpack the release and run `bin/sbs-server-linux-amd64 -run`
(`-arm64` on Arm), then open `http://localhost:3000`.

## Run it as a service (recommended)

A service keeps collecting from your switches with no browser open, and it
starts again after a reboot, before anyone logs in.

**Windows**

1. Put the app folder **outside `C:\Users`**, for example
   `C:\sbs-management-tool`. It cannot go on the Desktop or in Documents or
   Downloads. The service's account cannot open those folders, so the
   installer stops and tells you to move it.
2. Right-click **`install-service.bat`** and choose *Run as administrator*.
3. Open the dashboard with **`open-ui.bat`** (or `http://localhost:3000`)
   and add your switches there.

The service is called "SBS Management Tool". It runs with no window under
Windows' limited **LocalService** account, and it does not need Node. To
remove it, run **`uninstall-service.bat`** as administrator.

Installing the service makes its folder private: only administrators and the
service can open it, because it holds your saved switch passwords. To look at
its logs, open the folder as an administrator. Uninstalling gives the folder
its usual permissions back.

Installed the service before 2.73.0? That one runs through Node. It keeps
working, and the Updates window asks you to run **`install-service.bat`** as
administrator once to move to the new one. Your saved switches, history and
logs are kept.

**Linux:** use the `sbs-management-tool.service` systemd unit. The comments
at the top of that file give the setup steps.

Pick one way of running it, either the service or `start.bat`, and keep to
it. Saved switches belong to the account that saved them.

## Updates

The **Updates** button (top right) shows the installed version and the
newest release with its notes. The app checks once a day and shows a green
**NEW** badge when a release is out. A version is only released after its
tests pass, and the app never installs one on its own: you click
**Install**.

Updates come from this public repository, so **no GitHub account or token
is needed**. GitHub allows about 60 update checks an hour from one internet
address, which is plenty: the app checks once a day.

**Install** downloads and checks the new version first, then restarts the
app. Your saved switches, logs, history and layouts are kept. If the new
version doesn't start properly, the app goes back to the old one by itself.
Each release comes with its dependencies already in it, so nothing is
installed with npm on your PC, and the download is checked against the
checksum GitHub keeps for it. While it works, the Updates window shows each
step (download, unpack, check, check the dependencies, check the new version
loads, restart), how far the download has got, the time so far and roughly
how long is left, and a log you can open. You can close the window and come back;
after the restart the page reloads and shows the result.
After an update you can also choose **Go back** until the next update. The
PC needs to reach `api.github.com`, `github.com` and
`release-assets.githubusercontent.com` (older setups:
`objects.githubusercontent.com`); it no longer needs `registry.npmjs.org`.

When the app runs as a service, the service restarts it. `start.bat` and
`-run` also restart it.

## Pointing your switches at it

The app has its own receivers, so you don't need to install anything else.

| Receiver | Port (UDP) | Used for |
| --- | --- | --- |
| TFTP | 69 | fetching and backing up configs |
| Syslog | 514 | the Events panel |
| SNMP traps | 162 | the Events panel, and quicker refreshes |

The Events panel can set up syslog on a switch for you. For traps, run
`snmp-server host <this PC's address> traps version 2c <community>` on the
switch. Fetching configs needs an SNMP community or user with write access.
On Linux, ports below 1024 need the systemd unit's permission or root.

## Security

- **Only this PC can open the dashboard.** The web server listens on
  `localhost` only. The receivers above listen on every network interface,
  because the switches have to reach them.
- **There is no sign-in and no HTTPS.** If you open the dashboard to other
  PCs with `SBS_BIND=0.0.0.0`, anyone who can reach port 3000 can use it,
  see the saved switches and change their configuration.
- **Saved credentials only go to the switch they were saved for.** If you
  change a saved switch's address, type its community or keys again.
- **Saved credentials are encrypted** in `state.enc`. The key is kept in
  `.state-key` in the same folder. This protects a copied or backed-up folder,
  but not someone who can already log in to this PC. For stronger protection,
  set `SBS_PASSPHRASE`. The key then comes from the passphrase and is never
  written to disk, but you must supply the passphrase every time the app
  starts.
- **Other websites and DNS tricks are blocked.** A page from another site
  can't call the app. If you open the dashboard by a DNS alias, add the
  alias to `SBS_ALLOWED_HOSTS`.
- **SSH host keys are checked.** If a switch's key changes, the app refuses
  to connect until you confirm the new key in Settings.
- **Passwords are kept out of the logs.**

## Settings

You don't need to change any of these. Set them as environment variables.

| Variable | Default | What it does |
| --- | --- | --- |
| `PORT` | 3000 | Dashboard port |
| `SBS_BIND` | `127.0.0.1` | Address the dashboard listens on |
| `SBS_ALLOWED_HOSTS` | | Extra host names allowed to open the dashboard, comma-separated |
| `SBS_PASSPHRASE` | | Derive the vault key from a passphrase instead of `.state-key` (`SWITCH_CONSOLE_PASSPHRASE` also works) |
| `TFTP_PORT`, `SYSLOG_PORT`, `TRAP_PORT` | 69, 514, 162 | Receiver ports |
| `SNMP_MAX_RPS` | 100 | Most SNMP requests per second sent to one switch |
| `SNMP_PACE_MS` | 0 | Pause between requests when reading a table, for a switch that needs gentler traffic |
| `SESSION_IDLE_MS` | 300000 | Close an idle SSH or console session after this long |
| `SBS_CONFIG_HISTORY_KEEP` | 50 | Config versions kept per switch |

Collection timing and other tuning settings are described in
[docs/SERVER-STANDARD.md](docs/SERVER-STANDARD.md).

## Files it keeps

All of these are in the app folder. None of them are replaced by an update.

| File | Contents |
| --- | --- |
| `state.enc`, `.state-key` | Saved switches and credentials (encrypted) |
| `config-history/` | Past running configs (encrypted) |
| `history.json` | Metric history for the graphs |
| `layouts.json` | Dashboard layout per switch |
| `checks.json` | Which Health checks run every 30 seconds and which with the full read |
| `known-hosts.json` | Trusted SSH host keys |
| `logs/` | The app log (connections and errors only, never session content), the event log, and received syslog and traps |
| `updates/` | Update settings, downloads and the previous version |

## Development

- The browser code is in `public/src/`, one file per feature.
  `npm run build` joins it into `public/app.js`, which the page loads.
- `npm test` runs the tests. They include a replay of a real
  C1300-24MGP-4X with private details removed (`test/fixtures/live/`).
  GitHub runs them on every push and pull request.
- `npm run test:e2e` runs the browser tests (`test/e2e/`, Playwright):
  the real app in Chromium against the same recorded switch, with each flow
  clicked through to its end. The first time, run
  `npx playwright install chromium`. GitHub runs them too.
- `scripts/switch-test-*.js` are supervised tests against a real switch.
  Each one records the switch's state, makes its writes through the app's
  own code, reads them back and puts everything back. They never save the
  configuration. They share `scripts/lib/switch-test-kit.js`, and
  `docs/SWITCH-NOTES.md` says what each one proved.
- **Live tests on the lab switch, unattended:** the **Live switch tests**
  workflow runs them on 192.168.98.253 from a self-hosted runner in the lab,
  backs the switch up first and puts it back afterwards
  (`scripts/lab-guard.js`, `scripts/lab-run.js`). Setup and safety:
  [docs/LAB-RUNNER.md](docs/LAB-RUNNER.md).
- **Releases:** every merge to `main` is published as a GitHub release,
  but only once its tests pass. In the pull request, bump `version` in
  `package.json` and add `release-notes/v<version>.md` in plain language.
  Without them, the release takes the next patch number and builds its
  notes from the pull request titles.

## Other documents

- [docs/SERVER-STANDARD.md](docs/SERVER-STANDARD.md) covers how the server
  works: collection, events, storage, the service, product support, shared
  helpers and self-update.
- [docs/MODULE-STANDARD.md](docs/MODULE-STANDARD.md) covers how the dashboard
  panels are built: visual design, behaviour and the shared helpers.
- [docs/SWITCH-NOTES.md](docs/SWITCH-NOTES.md) covers how the Catalyst
  switches behave over SNMP and the CLI, and how the code handles that.
- [docs/LAB-RUNNER.md](docs/LAB-RUNNER.md) covers the lab runner: how the
  live switch tests run unattended, and how to set the runner up.
- `release-notes/` has what changed in each version.
