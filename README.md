# SBS Management Tool

A web app for managing Cisco Catalyst 1200, 1300 and 1300X business
switches. It runs on one PC and you use it in a browser at
`http://localhost:3000`. It talks to the switches over SNMP, SSH and the
serial console.

What it does:

- **One page per job, for each switch.** Each switch gets a chip in the
  strip across the top, and the menu down the left has three parts:
  - **Watch:** Health (six readings checked every 30 seconds, the front
    panel, PoE on every port, every check the app makes, hardware with the
    SFP modules plugged in and their readings, and recent events), Events
    and logs, and Drops and hardware (queue and storm control drops and how
    full the hardware tables are). **Edit checks** chooses which checks run every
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

The app is one program, **`sbs-management-tool.exe`**. Nothing else needs to
be installed on the PC: no Node, no npm and no runtime of any kind.

1. Download **`sbs-management-tool.exe`** from the
   [Releases page](https://github.com/josvitt/sbs-management-tool/releases/latest).
2. Put it in a folder of its own **outside `C:\Users`**, for example
   `C:\sbs-management-tool`. Not on the Desktop or in Documents or Downloads:
   the service can't open those folders.
3. Double-click it.

The first time it starts, the app makes its folder private to you and the
PC's administrators, so other people signed in to the same PC can't read
your saved switch passwords or swap the program. If someone else's files
are already in the folder, the app says which and doesn't start. Delete
any you don't recognise, or start again in a new folder.

The dashboard opens in your browser. No window stays open: the app runs in
the background with a small **sbs** icon in the notification area, by the
clock (it may be under the **^** arrow; drag it onto the taskbar to keep it
in view). Click the icon to open the dashboard, or right-click it for:

- **Open the dashboard**
- **Open the logs folder**
- **Show notifications**, ticked to show a Windows notification when a
  switch stops answering or answers again, restarts, or reports a critical
  problem (and when that clears). Click a notification to open the dashboard.
- **Start when I sign in**, to start the app each time you sign in to
  Windows
- **Install as a Windows service...**, see below
- **Quit**, to stop the app

Double-clicking the program again while it runs just opens the dashboard.
Your switches, logs and history are kept in the same folder as the program.

**On Linux**, download `sbs-management-tool-linux-amd64` (or `-arm64` on
Arm), rename it `sbs-management-tool`, make it executable
(`chmod +x sbs-management-tool`) and run it. The dashboard opens in your
browser, and the address to open it with is printed in the terminal.

**From the source:** clone the repository, install [Go](https://go.dev/dl/)
and build the server once:

```
cd go
go build -ldflags "-H windowsgui" -o ../bin/sbs-server-windows-amd64.exe ./cmd/sbs-server
```

(`-H windowsgui` makes it a program with no command window. On Linux, leave
it out and use `-o ../bin/sbs-server-linux-amd64`.) Then run
`bin\sbs-server-windows-amd64.exe` (or `bin/sbs-server-linux-amd64 -run` on
Linux): a build of the source reads the page from `public/` beside it.

## Run it as a service (recommended)

A service keeps collecting from your switches with no browser open, and it
starts again after a reboot, before anyone signs in.

**Windows**

1. Make sure the program is in a folder **outside `C:\Users`**, for example
   `C:\sbs-management-tool`. If it isn't, the installer stops and tells you
   to move it.
2. Right-click the **sbs** icon by the clock and choose **Install as a
   Windows service...**. Windows asks for administrator permission; the
   icon goes away once the service runs, and a message says how it went.

   Or open a command prompt **as administrator** and run
   `start /wait C:\sbs-management-tool\sbs-management-tool.exe install-service`.
3. The dashboard opens in your browser once the service runs. Add your
   switches there. Later, double-click the program to open the dashboard
   again. If you installed from the command prompt, open the address it
   printed.

The service is called "SBS Management Tool". It runs with no window under
Windows' limited **LocalService** account.

**Notifications with the service.** The service has no desktop, so
installing it also sets up a small **sbs** icon by the clock for the person
who installed it. It starts each time they sign in and shows the service's
Windows notifications (a switch not answering or answering again, a
restart, a critical problem and when it clears). Right-click it to open the
dashboard, turn **Show notifications** off, or quit it until the next
sign-in. Removing the service removes the icon too. Another person on the
same PC who wants notifications installs the service again while signed in
as themselves.

**Installing the service makes its folder private.** Only administrators and
the service itself can open it, because it holds your saved switch
passwords, the key that encrypts them and your configuration backups. To
look at the logs, open the folder as an administrator: Windows offers a
**Continue** button that gives your account access. Installing also makes
Administrators the owner of everything in the folder. It refuses to install
while the folder holds files that belong to another account, and lists
them. The service can't be installed in a folder inside `C:\Users`, even
with `SBS_SERVICE_ACCOUNT=LocalSystem`.

To remove the service, run
`start /wait C:\sbs-management-tool\sbs-management-tool.exe uninstall-service` as
administrator. Uninstalling makes the folder private to the account that
removed the service and to administrators. Your switches, history and logs
stay.

**Linux:** use the `sbs-management-tool.service` systemd unit. The comments
at the top of that file give the setup steps.

Pick one way of running it, either the service or the program with its icon
by the clock, and keep to it. Saved switches belong to the account that saved
them.

## Updates

The **Updates** button (top right) shows the installed version and the
newest release with its notes. The app checks once a day and shows a green
**NEW** badge when a release is out. A version is only released after its
tests pass, and the app never installs one on its own: you click
**Install**.

Updates come from this public repository, so **no GitHub account or token
is needed**. GitHub allows about 60 update checks an hour from one internet
address, which is plenty: the app checks once a day.

**Install** downloads the new version, checks it against the checksum GitHub
keeps for it and checks that it starts, then replaces the program and
restarts the app. Your saved switches, logs, history and layouts are kept.
If the new version doesn't start properly, the app goes back to the old one
by itself. While it works, the Updates window shows each step, how far the
download has got, the time so far and roughly how long is left, and a log
you can open. You can close the window and come back; after the restart the
page reloads and shows the result. After an update you can also choose
**Go back** until the next update.

The PC needs to reach `api.github.com`, `github.com` and
`release-assets.githubusercontent.com` (older setups:
`objects.githubusercontent.com`).

The service restarts the app after an update, and so does the app running
with its icon by the clock.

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
- **Only the dashboard can use the app.** The app makes a secret key the
  first time it starts (`.dashboard-key`). The icon by the clock opens the
  dashboard with it, and the browser keeps it, so other programs and other
  people signed in to the same PC can't use the app. If the page says
  "Open the dashboard from the app", open it from the icon by the clock, or
  run the program with `-link` and open the address it prints (as
  administrator for a Windows service).
- **There is no HTTPS.** If you open the dashboard to other PCs with
  `SBS_BIND=0.0.0.0`, open it there with the address `-link` prints (with
  this PC's name or address in place of `localhost`). The key then crosses
  the network unencrypted, so do this only on a network you trust.
- **Saved credentials only go to the switch they were saved for.** If you
  change a saved switch's address, type its community or keys again.
- **Saved credentials are encrypted** in `state.enc`. The key is kept in
  `.state-key` in the same folder. This protects a copied or backed-up folder,
  but not someone who can already log in to this PC. For stronger protection,
  set `SBS_PASSPHRASE`. The key then comes from the passphrase and is never
  written to disk, but you must supply the passphrase every time the app
  starts.
- **Other websites and DNS tricks are blocked.** A page from another site
  can't call the app. The dashboard opens by IP address, `localhost`, this
  computer's name, or that name under a local-only domain such as `.local`
  or `.lan`. If you open it by any other name, such as your company's own
  domain, add that name to `SBS_ALLOWED_HOSTS`.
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
| `SBS_DASHBOARD_KEY` | | Use this dashboard key (16 characters or more) instead of `.dashboard-key` |
| `SBS_PASSPHRASE` | | Derive the vault key from a passphrase instead of `.state-key` (`SWITCH_CONSOLE_PASSPHRASE` also works) |
| `TFTP_PORT`, `SYSLOG_PORT`, `TRAP_PORT` | 69, 514, 162 | Receiver ports |
| `SNMP_MAX_RPS` | 100 | Most SNMP requests per second sent to one switch |
| `SESSION_IDLE_MS` | 300000 | Close an idle SSH or console session after this long |
| `SBS_CONFIG_HISTORY_KEEP` | 50 | Config versions kept per switch |
| `SBS_STREAM_LOG_MAX_MB` | 1024 | Most disk space `logs/syslog` and `logs/traps` may each use |

Collection timing and other tuning settings are described in
[docs/SERVER-STANDARD.md](docs/SERVER-STANDARD.md).

## Files it keeps

All of these are in the app folder. None of them are replaced by an update.

| File | Contents |
| --- | --- |
| `state.enc`, `.state-key` | Saved switches and credentials (encrypted) |
| `.dashboard-key` | The key the dashboard opens with |
| `config-history/` | Past running configs (encrypted) |
| `history.json` | Metric history for the graphs |
| `layouts.json` | Dashboard layout per switch |
| `checks.json` | Which Health checks run every 30 seconds and which with the full read |
| `known-hosts.json` | Trusted SSH host keys |
| `logs/` | The app log (connections and errors only, never session content), the event log, and received syslog and traps |
| `updates/` | Update settings, downloads and the previous version |

## Development

The app is written in Go (`go/`) and the browser code in plain JavaScript
(`public/`). Working on it needs only [Go](https://go.dev/dl/): nothing in the
repository uses Node or npm.

- `cd go && go build ./cmd/sbs-server` builds the server; `go test ./...`
  runs its tests.
- The browser code is in `public/src/`, one file per feature.
  `cd go && go run ./cmd/build-app` joins it into `public/app.js`, which the
  page loads (`go test ./...` fails while the two differ).
- `scripts/build-bundle.sh` builds what a release carries, and
  `go run ./cmd/check-bundle` checks it.
- The tests include a replay of a real C1300-24MGP-4X with private details
  removed (`test/fixtures/live/`), and the page scripts' own tests, which run
  in Go's JavaScript engine (`go/internal/pagetest/`). GitHub runs them on
  every push and pull request.
- `cd go && go run ./cmd/test-app` runs the app against that recorded
  switch, to try a page in a browser.
- `cd go && go test ./e2e/` runs the browser tests (`go/e2e/`): the real
  app in Chrome or Chromium against the same recorded switch, with each flow
  clicked through to its end. It uses the Chrome it finds, or the one
  `SBS_CHROME` names. GitHub runs them too.
- The lab program (`go/cmd/lab`, `lab list` names its tests) runs
  supervised tests against a real switch. Each one records the switch's
  state, makes its writes through the app's own code, reads them back and
  puts everything back. They never save the configuration. They share
  `go/internal/labkit`, and `docs/SWITCH-NOTES.md` says what each one
  proved.
- **Live tests on the lab switch, unattended:** the **Live switch tests**
  workflow runs them on 192.168.98.253 from a self-hosted runner in the lab,
  backs the switch up first and puts it back afterwards
  (`lab backup`, `lab run`, `lab restore`). Setup and safety:
  [docs/LAB-RUNNER.md](docs/LAB-RUNNER.md).
- **Releases:** every merge to `main` is published as a GitHub release,
  but only once its tests pass. In the pull request, bump the version in
  `VERSION` and add `release-notes/v<version>.md` in plain language.
  Without them, the release takes the next patch number and builds its
  notes from the pull request titles.

## Other documents

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) is the short map: how the
  program starts, where the code is, and how it is checked.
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
