# The API contract

What the app's server takes and answers, written down as data. The browser UI
is the only client. These files let any server, this one or one written later
in another language, be checked against the same promises, with the same
tests, before the UI is pointed at it.

| File | What it is |
| --- | --- |
| `openapi.json` | Every HTTP route (OpenAPI 3.1): method and path, whether it writes to a switch (`x-writes-switch`), the request's JSON schema, the answer's JSON schema, and one example request (`x-example`). |
| `examples.json` | Example requests for the writes no browser test makes, and the setup an example needs. |
| `websocket.json` | The terminal's WebSocket (JSON Schema): every frame the page sends and every frame the server sends. |

## What the contract promises

- **Every route is listed, and nothing else.** The test fails when a route
  is added or removed without the contract changing with it.
- **The answer's shape.** A described answer (`"x-verified": true`) gives the
  JSON type of every field and the fields every answer had (`required`). It
  never forbids an extra field: adding a field is not a contract change;
  removing a field, or changing its type, is.
- **Refusals and failures** answer `{ "error": "..." }`: a 4xx when the
  request is wrong, a 5xx when the switch or the app could not do it.
- **A request's target** names a saved switch by address (`{ "host": ... }`,
  and `ref`); its secrets stay on the server, which fills them in. Secrets
  never appear in these files: a target's are left out, any other secret is
  `<redacted>`.
- **Writes.** `x-writes-switch: true` marks a route that changes a switch.
  The app pauses collection around it and reads back what it wrote
  (docs/SERVER-STANDARD.md §3d).

## How it is made and checked

The schemas are drafted from real answers, not written by hand:

```
cd go
go run ./cmd/api-contract samples                       # browser tests + every read route +
                                                        # every write in examples.json, against
                                                        # the recorded switch; keeps each
                                                        # answer in api-samples.jsonl
go run ./cmd/api-contract draft ../api-samples.jsonl    # redraft openapi.json from them
go run ./cmd/api-contract check ../api-samples.jsonl    # check them against openapi.json
```

Every sample comes from the real server answering from a recording of a
C1300 (`test/fixtures/live/switch-253-agent.json`, through
`go/internal/testapp`, which runs the Go server in a copy of the app in a
temp folder with the recorded switch behind it on real SNMP).
Nothing here talks to a real switch.

`go/internal/testapp/contract_test.go` (part of `go test ./...`):

1. the routes the Go server registers (`sbs-server -routes`) are exactly
   the operations in `openapi.json` (`POST /api/log`, the page's error
   report, aside);
2. `openapi.json` is OpenAPI 3.1 and every schema compiles (the checker,
   `go/internal/contract`, takes the part of JSON Schema 2020-12 the
   contract uses and refuses any other keyword);
3. every `x-example` is replayed against the real server on the recorded
   switch, from the recording as recorded (plus its setup): the status must
   be the example's and the answer must fit the schema;
4. every frame type `go/internal/terminal` sends or handles is in
   `websocket.json`, and real frames (a capture with no session, a console
   that cannot open, SSH to a port nothing listens on) fit it.

CI's browser-test job also checks every answer the 76 browser tests get
against `openapi.json`.

## Not described yet

178 of 206 operations have a described answer. These 28 do not
(`"x-verified": false`), because no test or example reaches a successful
answer on the recorded switch:

- **Reach beyond the recording:** the updater (`/api/update/check`,
  `install`, `rollback` ask GitHub), TFTP transfers (`/api/config/fetch`,
  `/api/opc/fetch-flash`, `/api/copy/capture-to-flash`,
  `/api/firmware/stage`, `/api/firmware/install`), and the SSH host key
  (`/api/access/ssh-host-key` reads the key over SSH).
- **The recording cannot do it:** a new HTTPS certificate
  (`/api/access/certificate`), the cable test, sFlow sampling (the recorded
  switch has no samplers), IPv6 DNS servers, and removing an IPv6 route.
- **Need a state no example sets up yet:** packet capture (`/api/opc/*`),
  flash file delete, restoring a stored configuration, a stored
  configuration version, removing a syslog collector,
  `/api/collect/refresh`.
- **Streams** (`/api/traps/stream`, `/api/syslog/stream`) are Server-Sent
  Events, not JSON.

Their routes are still listed and their refusals still checked. Each one
needs either a browser test or an entry in `examples.json`.

## Changing the API

Add a browser test or an `examples.json` entry that calls the route, then
run `api-contract samples` and `draft` as above, and commit the redrafted
`openapi.json` with the change. Read the diff: a field that disappeared or
changed type is a change every client (and any other server) must follow.
An operation marked `"x-hand-written": true` is never redrafted.

## For a server in another language

Point the same checks at it: replay each `x-example` (with its `before` and
`varbinds` setup) against it on the same recording and validate the answers
with any JSON Schema 2020-12 validator. That proves the shape of every
described answer, not the values; the values are in the parity cases
(`test/parity/README.md`): each request with its exact expected answer, the
recorded switch served on real SNMP by `go/cmd/snmp-agent`.
