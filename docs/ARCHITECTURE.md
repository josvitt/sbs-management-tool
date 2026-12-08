# How the app is built

The app is one Go program, `sbs-management-tool` (`go/cmd/sbs-server`). It
serves the page from `public/`, talks to the switches over SNMP, SSH and the
serial console, runs the background collector, and receives syslog, traps and
TFTP transfers. Nothing on the PC needs Node or any other runtime.

`docs/SERVER-STANDARD.md` says how the server must behave and where each
concern lives (§11 lists the packages); `docs/MODULE-STANDARD.md` does the same
for the page. This page is the short map.

## How it is started

`scripts/build-bundle.sh` builds `go/cmd/sbs-server` for Windows (x64) and
Linux (x64, arm64). Each program carries the page, the rules and its version
inside it (`go/internal/appfiles`, the `bundled` build tag), so it runs alone:
these are the single-file downloads, and the same programs go in the update
bundle's `bin/`. A program uses the files on disk instead whenever its folder
has `public/`, so a copy of the source runs as it is.

- **A double-click** on Windows runs it with `-tray` (`go/internal/desktop`):
  the app from the program's own folder, with an icon by the clock and the
  dashboard opened. On Linux `-tray` is `-run -open`.
- **The Windows service** (`go/internal/service`), **the tray** and **the
  systemd unit** run the program with `-start`: the starter
  (`go/internal/starter`), which runs it again as the server, applies a
  prepared update before the next server starts, and starts the new
  version after one.
- **The updater** (`go/internal/updater`) runs a downloaded release's program
  with `-check` before it is swapped in (`docs/UPDATE-PROTOCOL.md`).

It runs from an install folder (its working folder, or `-app <folder>`) and
keeps its files there (`docs/STORAGE.md`). `SBS_SNMP_REDIRECT=<host>=<addr>:<port>`
sends a switch's SNMP elsewhere under the same name (the recorded switch in
the tests).

## Layout

```
go/cmd/sbs-server      the program
go/cmd/build-app       builds public/app.js from public/src/
go/cmd/check-bundle    checks a release bundle as the PC uses it
go/cmd/lab             the live switch tests (docs/LAB-RUNNER.md)
go/cmd/test-app        the app against a recorded switch, as the tests run it
go/cmd/snmp-agent      a recorded switch as a real SNMP agent on UDP
go/cmd/parity-record   writes the parity cases (test/parity/)
go/cmd/api-contract    checks answers against api/openapi.json
go/internal/...        the server's packages (SERVER-STANDARD §11)
go/e2e                 the browser tests (Chrome, driven with chromedp)
public/src             the page's parts; public/app.js is built from them
public/mib             the MIB databases and the product registry (docs/MIB-DB.md)
rules                  what the server must and must not read (rules/README.md)
api                    the API contract (api/README.md)
test/fixtures/live     the recorded switches the tests answer from
test/parity            the recorded answers the server is held to
```

## The routes

Every route the server answers is in `api/openapi.json`, and the terminal's
WebSocket in `api/websocket.json`; the tests fail when a route is added or
removed without the contract changing with it. Each route's code is in
`go/internal/api/<feature>.go`, and the switch reads and writes behind it in
`go/internal/reads/<module>.go` and `<module>_write.go`.

## How it is checked

- **Its own tests, in CI** (`Go server` job): `gofmt`, `go vet` and
  `go test`, which also checks that `public/app.js` matches `public/src/`,
  runs the page scripts' own tests in Go's JavaScript engine
  (`go/internal/pagetest`), and checks the vault and config history against
  `docs/STORAGE.md`.
- **The parity cases and the API contract** (`go test ./...`):
  `go/internal/testapp` runs the server with each recorded switch on real
  SNMP (`go/internal/testswitch`), replays every case under `test/parity/`,
  checks the routes and answers against `api/`, and reads an SNMPv3 agent
  written from the RFCs (`testswitch.StartV3`) with every pair of methods.
- **The browser tests, in CI** (`Browser tests` job): `go/e2e` against the
  server and a recorded switch; every answer is then checked against the
  API contract.
- **The Windows service, in CI** (`Windows service` job): installed for
  real, updated, stopped, started and removed (`go/internal/wincheck`).
- **The bundle, in CI** on Linux and Windows: `go/cmd/check-bundle` unpacks
  it with the updater's reader, runs the program with `-check`, starts it
  as the starter would and checks it answers and stops.
- **Live, on the lab runner**: every switch test (`go/internal/labtests`,
  `docs/LAB-RUNNER.md`) makes its changes through the real server and puts
  the switch back afterwards.

```
cd go && go build -o sbs-server ./cmd/sbs-server && go test ./...
```
