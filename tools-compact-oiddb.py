#!/usr/bin/env python3
"""
Compact tools-parse-mibs.py's oid-map.json into the oid-db.json the app loads.

Two-step pipeline (the second step was previously undocumented):
  python3 tools-parse-mibs.py   path/to/MIBs_dir      # -> oid-map.json
  python3 tools-compact-oiddb.py oid-map.json "<label>" public/mib/oid-db.json

The app DB is a compact columnar form: a fields header, a deduplicated enums
array, and one positional row per object. This script reproduces exactly the
format mibdb.js / public/app.js parse:
  - access words are shortened (read-only -> r, read-write -> rw, read-create
    -> rc, not-accessible -> n, accessible-for-notify -> afn)
  - syntax is the whole SYNTAX clause, with any inline enumeration body
    ("INTEGER { up(1)... }") stripped (the enum is stored separately)
  - description is capped at 180 chars
  - identical enumerations are stored once and referenced by index (enumId)
  - each object's resolved type (its SMI base type, the textual convention it
    is declared with, the DISPLAY-HINT and SIZE that apply, and the encoding
    its bytes are read with) is stored once per distinct type in `types` and
    referenced by index (typeId). docs/MIB-DB.md describes every field.

Verified: run on the 4.1.9.85 C1300 set it is functionally identical to the
shipped oid-db.json (same names, OIDs, access codes and resolved enums).

Per-product DBs are produced by pointing the parser at each product's MIB set
(see products.json): C1200 and C1300 share one set; C1300X has its own.
"""

import json
import sys

ACCESS = {'read-only': 'r', 'read-write': 'rw', 'read-create': 'rc',
          'not-accessible': 'n', 'accessible-for-notify': 'afn', 'write-only': 'w'}


def norm_syntax(s):
    s = s or ''
    if '{' in s:
        # drop the inline enum body, keep any constraint after it
        head, rest = s.split('{', 1)
        s = head.rstrip() + (' ' + rest.split('}', 1)[1].strip() if '}' in rest else '')
    return s.strip()


TYPE_KEYS = ('base', 'tc', 'size', 'hint', 'encoding')


def main():
    if len(sys.argv) < 4:
        print('usage: tools-compact-oiddb.py <oid-map.json> "<label>" <out oid-db.json>')
        sys.exit(2)
    src, label, out = sys.argv[1], sys.argv[2], sys.argv[3]
    d = json.load(open(src))

    enums = []
    idx = {}

    def enum_id(e):
        if not e:
            return -1
        k = json.dumps(e, sort_keys=True)
        if k not in idx:
            idx[k] = len(enums)
            enums.append(e)
        return idx[k]

    types = []
    tidx = {}

    def type_id(t):
        if not t or not t.get('base'):
            return -1
        t = {k: t[k] for k in TYPE_KEYS if t.get(k)}
        k = json.dumps(t, sort_keys=True)
        if k not in tidx:
            tidx[k] = len(types)
            types.append(t)
        return tidx[k]

    entries = []
    for name in sorted(d.keys(), key=lambda s: s.lower()):
        e = d[name]
        entries.append([
            name, e['oid'],
            ACCESS.get(e.get('access', ''), e.get('access', '')),
            norm_syntax(e.get('syntax', '')),
            (e.get('description', '') or '')[:180],
            e.get('mib', ''),
            enum_id(e.get('enum')),
            e.get('units', ''),
            type_id(e.get('type')),
        ])

    obj = {
        'generated_from': label,
        'vendor_root': '1.3.6.1.4.1.9.6.1.101',
        'fields': ['name', 'oid', 'access', 'syntax', 'description', 'mib', 'enumId', 'units', 'typeId'],
        'enums': enums,
        'types': types,
        'entries': entries,
    }
    with open(out, 'w') as f:
        json.dump(obj, f, separators=(',', ':'))
    print(f'Wrote {out}: {len(entries)} entries, {len(enums)} enums, {len(types)} types')


if __name__ == '__main__':
    main()
