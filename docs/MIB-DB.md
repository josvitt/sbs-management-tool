# The MIB database format

`public/mib/oid-db.json` (C1200/C1300) and `public/mib/oid-db-c1300x.json`
(C1300X) hold every object the switch's MIB set defines. The server
(`mibdb.js`) and the browser (`public/src/02-mib-db.js`) load the same files.
`public/mib/products.json` says which file a product line uses. This page is
the whole format, so any program can read the files and decode a switch's
answers the way the app does. `go/internal/mib/db_test.go` checks the files
against it.

## How the files are made

From the vendor's MIB archive, in two steps:

```bash
python3 tools-parse-mibs.py path/to/MIBs_dir                    # -> oid-map.json
python3 tools-compact-oiddb.py oid-map.json "<label>" public/mib/oid-db.json
```

The archives used are in `products.json` (`generated_from` in each file
names its own). Regenerate both files when the parser changes.

## The file

One JSON object:

| Key | What it is |
| --- | --- |
| `generated_from` | The MIB archive the file was made from. |
| `vendor_root` | The OID under which Cisco's own (CISCOSB) objects sit. |
| `fields` | The names of the positions in each entry, in order (below). |
| `enums` | Every distinct enumeration, stored once: an object from the number (as a string) to its name, e.g. `{"1": "up", "2": "down"}`. For BITS, the number is the bit's position. |
| `types` | Every distinct resolved type, stored once (below). |
| `entries` | One array per object, positions as `fields` names them. |

`fields` is `name, oid, access, syntax, description, mib, enumId, units,
typeId`. A reader takes positions by the names in `fields`, so a field added
at the end does not break it.

| Field | What it is |
| --- | --- |
| `name` | The object's name, e.g. `ifPhysAddress`. |
| `oid` | Its numeric OID, without an instance. |
| `access` | `r` read-only, `rw` read-write, `rc` read-create, `w` write-only, `n` not-accessible, `afn` accessible-for-notify, empty for a node with no access. |
| `syntax` | The whole SYNTAX clause as written in the MIB, with any inline enumeration body removed (that is in `enums`). Empty for a node that is not an object. |
| `description` | The DESCRIPTION, whitespace collapsed, cut at 180 characters. |
| `mib` | The file that defines it. |
| `enumId` | Index into `enums`, or -1. |
| `units` | The UNITS clause, or empty. |
| `typeId` | Index into `types`, or -1 for a node with no syntax. |

## Types

The parser follows each object's SYNTAX through the textual conventions it
names (a convention can be built on another) down to an SMI base type. Each
entry of `types` has, leaving out any that is empty:

| Key | What it is |
| --- | --- |
| `base` | The SMI base type: `OCTET STRING`, `OBJECT IDENTIFIER`, `INTEGER`, `Integer32`, `Unsigned32`, `Counter32`, `Counter64`, `Gauge32`, `TimeTicks`, `IpAddress`, `Opaque`, `BITS`, or `SEQUENCE` for a table or a row. |
| `tc` | The textual convention the object is declared with (the first in its chain). |
| `hint` | The nearest DISPLAY-HINT in the chain. |
| `size` | The nearest SIZE constraint, without spaces: `6`, `0..255`, `0|4|16`. |
| `encoding` | How the bytes of an `OCTET STRING` or `BITS` value are read (below). Only those two base types have one. |

## Encodings

The encoding comes from the nearest convention in the chain that the parser
knows (`ENCODING_BY_TC` in `tools-parse-mibs.py`), else from the DISPLAY-HINT,
else it is `octets`.

| Encoding | The bytes are | How the app shows them |
| --- | --- | --- |
| `text` | Characters (DisplayString, SnmpAdminString, a DNS name). UTF-8 is allowed. | The text, trailing NULs removed. Bytes that are not text (control characters) are shown as hex. |
| `mac` | A MAC address (MacAddress, PhysAddress). | `00:5E:00:53:00:01`, upper case, as value and display. |
| `ipv4` | 4 bytes, an IPv4 address. | value hex, decoded `192.0.2.1`. |
| `ipv6` | 16 bytes, an IPv6 address. | value hex, decoded `2001:db8::1` (RFC 5952). |
| `inet` | An InetAddress: what it holds is in the row's InetAddressType column. | 4 bytes as IPv4 and 16 as IPv6, as above; any other length (a DNS name) as `octets`. |
| `portlist` | A bitmap of ports: the first byte's high bit is port 1. | value hex, decoded `ports 1-4, 9` or `no ports`. |
| `datetime` | An RFC 2579 DateAndTime, 8 or 11 bytes. | value hex, decoded `2026-12-04 10:30:45` (with `.d` tenths and `+hh:mm` when present). |
| `bits` | A BITS value: bit 0 is the first byte's high bit; the names are in the object's enum. | value hex, decoded `bridge, router` or `none`. |
| `hex` | Bytes with no text form (an engine ID, a key, a VLAN bitmap). | value hex. |
| `octets` | The MIB does not say. | Guessed, as for an object outside the database: text when every byte is printable ASCII, otherwise hex. |

"value hex" is lower-case hex bytes separated by spaces (`c0 00 02 01`), and
the display is that with `  (hex)` after it, as it has always been, because
the pages read both. What the type says the bytes mean is in the extra
`decoded` field of an answer (`/api/snmp/get`, `/api/snmp/walk`, and the
collected tables). An empty value is `''`, shown as `(empty)`.

A SET (`/api/snmp/set` and every write that goes through the shared
converter, `pduOf` in `go/internal/snmpx/set.go`) that gives an OctetString as
text, for a column whose encoding is `mac`, `ipv4`, `ipv6` or `inet`, sends
the bytes the text stands for when it is a MAC (`00:00:5e:00:53:01`,
`00-00-5e-00-53-01`, `0000.5e00.5301`) or an address of that kind. Any other
text is sent as it is; `valueHex` and bytes are sent unchanged.
