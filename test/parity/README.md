# Parity cases

What the app answers, written down as data: for each request, with a
recorded switch behind the app, the exact answer it gives. The API contract
(`api/`) says what shape an answer has; these files say what it holds. A
server written in another language passes when it gives the same answers to
the same requests with the same switch behind it. Nothing here is
JavaScript except the tools that make and replay the files.

```
test/parity/<recording>/<method>-<path>.json   one case each
test/fixtures/live/<recording>-agent.json      the recorded switch
go/cmd/snmp-agent                              that switch on real SNMP
```

`switch-253` is a C1300 with the cases for every route the contract has an
example for, writes included (172). `switch-254` is a second C1300 with the
reads that need no setup (38).

## A case

```json
{
 "name": "POST /api/ping",
 "recording": "switch-253",
 "setup": { "varbinds": [], "before": [] },
 "request": { "method": "POST", "url": "/api/ping", "body": { "target": { "host": "192.0.2.10" } } },
 "expect": { "status": 200, "body": { "reachable": true, "ms": 1, "uptime": 239218000 } },
 "ignore": ["/ms"]
}
```

| Key | What it is |
| --- | --- |
| `name` | The route, as the contract names it. |
| `recording` | The recorded switch behind the app: `test/fixtures/live/<recording>-agent.json`. |
| `setup` | Optional. What to do before the request, after the switch is reset to its recording: `varbinds` to put on the switch first (see the control port below), then each `before` request in order. A `before` entry is `{ method, url, body, capture }`; `capture` copies fields of its answer into the case's request body (`{ "testId": "id" }` sets the body's `testId` to the answer's `id`). |
| `request` | `method`, `url` (with any query) and `body` (JSON, sent with `Content-Type: application/json`; none for a request without one). |
| `expect` | The answer: `status`, and `body` (the JSON answer; a text answer is a string). |
| `ignore` | Optional. JSON pointers (RFC 6901) to leave out of the comparison: times, durations, ports, anything that depends on the clock or the machine and not on the switch. `*` stands for any one key or array index. A pointer covers everything under it. |

A request body may hold `"<redacted>"` where a secret goes (a new user's
password, a RADIUS key). Send `Contract-Test-Pass-7q` in its place; the
recorded switch takes any.

## Running the cases against a server

1. Serve the recording on SNMP:
   `cd go && go run ./cmd/snmp-agent -port 1161 <recording>`. It answers SNMPv2c
   GET, GETNEXT, GETBULK and SET on 127.0.0.1:1161, any community, and takes
   writes the way the real switch did (a RowStatus creates and destroys rows,
   a read-only object answers NotWritable, a configuration save marks the
   configuration saved).
2. Start the server under test with:
   - one saved switch: address `192.0.2.10`, SNMP v2c, community `public`,
     collection interval 300 s, with no other switches, history or layouts,
     and the default Health checks;
   - its SNMP for `192.0.2.10` sent to 127.0.0.1:1161 instead (the switch's
     address appears in answers, so the server must keep calling it
     192.0.2.10).
3. Before each case: `POST http://127.0.0.1:1162/reset` with
   `{ "varbinds": [[oid, type, value], ...] }` (the case's `setup.varbinds`,
   or `[]`). That puts the switch back to its recording, with those values on
   top. Then let the server read the switch afresh, make the `before`
   requests, and make the request. `GET http://127.0.0.1:1162/sets` answers
   `{ "sets": [[oid, type, value], ...] }`, every SET the agent took since
   it was last asked (bytes as `{ "$buf": "<hex>" }`), and clears the list:
   the Go checks use it to compare the PDUs two servers send.
4. Compare: the status must be `expect.status`, and the answer must equal
   `expect.body` everywhere `ignore` does not name. A key that is missing,
   added, or holds anything else is a difference.

For this server, `go/internal/testapp/parity_test.go` does all of that
(`go/internal/testapp` runs the Go server with its SNMP going to the
agent). It is part of `go test ./...`.

## The recorded switch's file

`test/fixtures/live/<recording>-agent.json` is one JSON object whose
`varbinds` are every object the switch answered, in OID order:
`[oid, type, value]`. `type` is the SNMP type's number as net-snmp numbers
them (and as the BER tag says): 2 Integer, 4 OctetString, 5 Null, 6 OID,
64 IpAddress, 65 Counter32, 66 Gauge32, 67 TimeTicks, 68 Opaque,
70 Counter64. A value is a number, a string (an OID, an IPv4 address), or
`{ "$buf": "<hex>" }` for bytes (an OctetString, a Counter64) or
`{ "$bigint": "<decimal>" }`. The rest of the file (`digest`, `live`,
`scrubbed`) is for this server's own tests. Every address and MAC in it is a
documentation one.

## Changing an answer

After a change that is meant to change what the app answers:

```
cd go && go run ./cmd/parity-record     # both recordings, about 6 minutes
```

It replays every case twice in two runs of the app, writes the answers, and
adds to `ignore` every value that differed between the runs and every time or
duration (`at`, `ms`, `now`, `...At`). Read the diff: each changed line is an
answer that changed, which a server in another language must change with it.
A case whose status differs between the runs is left out and reported.
