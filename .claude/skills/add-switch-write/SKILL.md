---
name: add-switch-write
description: Use when adding or changing any SNMP write to a Cisco C1200/C1300 switch in the SBS Management Tool, or when a switch refuses a write and you are about to call it unsupported.
---

# Add a switch write (SBS Management Tool)

Every setting this app changes on a switch goes over SNMP (no CLI writes, decision D4).
This is the routine every shipped write followed. Run it as a pre-flight checklist,
before the first attempt (MODULE-STANDARD rule 7), not after a failure.

Read first, every time: `docs/MODULE-STANDARD.md` §0 (rules 1 to 8) and §B6–§B8,
`docs/SERVER-STANDARD.md` §3d and §11, and the matching section of `docs/SWITCH-NOTES.md`.

## 1. Survey (rule 4)

- Grep for the MIB table and for an existing module in the same area
  (`go/internal/reads/<module>.go` and `<module>_write.go`, `go/internal/api/*.go`,
  `public/src/NN-*.js`). Reuse or extend before adding.
- Check `docs/SWITCH-NOTES.md` for what is already known: refused forms, odd
  encodings, tables that misreport success.
- If the existing code violates the standard, conform it in its own commit first.

## 2. Read the source of truth (rules 5 and 6)

- Read the real MIB object: SYNTAX, MAX-ACCESS, INDEX and the entry DESCRIPTION
  (`public/mib/oid-db.json` gives the OID and access; the official MIB archive gives
  the text). The MIB says what the files define, not what the switch implements.
- Find a row **the switch made itself** (set it once in the switch's web UI or CLI on
  the test switch, then walk it) and decode its index and values byte for byte.
  Encode the write to match that row, not the spec or memory.
- Use the shared index helpers (in the page: `ipToOidIndex`, `dnsNameIndexToStr`, ...;
  on the server: `reads.NameIndex`, ...).
  Never hand-roll index math.

## 3. Write it with the shared helpers

- Server side: `go/internal/reads/write.go` (`SetVarbinds`, `TryForms`, `Int`,
  `RowStatusIs`, the `Row*` RowStatus values, the `I` `G` `OCT` builders). `TryForms`
  tries each way of making the change, reads it back, undoes a failed form, and
  reports which form worked and which were refused. Use `trustReadBack` only where
  the switch is known to answer an error to a write it carried out (the local user
  table), and say so in SWITCH-NOTES.
- Every varbind goes through `snmpx.SetVB` (go/internal/snmpx/set.go). Every write
  route is a `writeRoute` (go/internal/api/writes.go), which takes the write hold so
  the collector never reads during a write.
- Browser side: `snmpSet` / `snmpSetResult`, every button via `runButtonAction`
  (a confirm via `withConfirm`), `markConfigDirty(s)` in `onApplied`, `settle` returns
  the refresh promise.
- RowStatus creates send the mandatory columns and `createAndGo(4)` in one PDU.
  Multi-row changes leave nothing half-made: a failed later step removes what earlier
  steps created. Deletes use `rowStatusDelete`, gated if the row can't be deleted.
- Lock (don't just confirm) any write that could cut the app's own path to the switch
  (management SVI, its VLAN, the default route, the uplink).

## 4. Prove it offline

- Add a Go test beside the write (`go/internal/...`, against a recorded switch from
  `go/internal/testswitch` or a page-script test in `go/internal/pagetest/js/`),
  seeded with the switch-made rows from step 2. Assert the exact SET plan, the undo on a refused step,
  and that the read-back decides.
- `cd go && go test ./...` and `go run ./cmd/build-app` must pass. For a panel, check it in a browser against
  `go run ./cmd/test-app` at 1600 px and 390 px wide.

## 5. Prove it on the switch (needs Joe's typed approval each time)

- Write or extend a lab test in `go/internal/labtests/<area>.go`, modelled on the
  existing ones: run the app's own routes on 127.0.0.1 (or `labkit.LoadPageWrites`
  for the browser's code), record the state first, make each write, read it back, put
  everything back, compare, and end with `RESTORED OK` or `NOT RESTORED`.
- Community from `SBS_COMM`, never written to the results. Test port gi1/0/4 on
  192.168.98.253 unless Joe says otherwise. Never save the config (no `rlCopy` to
  startup). Announce any reboot first.
- Log which form the switch took (`via`) and the refusals before it.

## 6. Never call it unsupported from an error

A refusal means that attempt failed. Before writing "not writable" anywhere, list
every form tried, the MIB evidence, and a comparison with a write that works. If the
MIB says it should work and the switch refuses, write exactly that: "the MIB supports
this; the switch refuses it; cause unknown". Record it in SWITCH-NOTES with the
firmware version and date, and show the setting read-only with the reason.

## 7. Ship it

- Add the findings to `docs/SWITCH-NOTES.md` (what was proven, on which firmware, date).
- Bump `VERSION`, add `release-notes/v<version>.md` in
  plain language (what changed for Joe, then "Under the hood").
- One pull request per feature. Every merge to main is published as a GitHub release.
