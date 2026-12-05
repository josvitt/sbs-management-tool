package health

import (
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// conn is the get and walk collection.js gives health.collect, over one
// session.
type conn struct {
	s    *snmpx.Session
	db   *mib.DB
	mode string
}

// get is snmpGetPromise over resolveOids: each answer described, or
// { oid, error, column } for a varbind error.
func (c *conn) get(names []string) ([]Row, error) {
	oids := make([]string, len(names))
	for i, n := range names {
		o, err := c.db.Resolve(n)
		if err != nil {
			return nil, err
		}
		oids[i] = o
	}
	vbs, err := c.s.Get(oids)
	if err != nil {
		return nil, err
	}
	out := make([]Row, len(vbs))
	for i, vb := range vbs {
		if vb.IsError() {
			var col any
			if d := c.db.Describe(vb.OID); d != "" {
				col = d
			}
			out[i] = Row{"oid": vb.OID, "error": vb.ErrorText(), "column": col}
		} else {
			out[i] = snmpx.Describe(c.db, vb)
		}
	}
	return out, nil
}

// walkOpts are the walk options a table's spec gives.
type walkOpts struct {
	MaxRows        int
	MaxRepetitions int
}

// walk is boundedWalkPromise of one subtree or columns walked together:
// the rows described, an error only when nothing came back.
func (c *conn) walk(names []string, o walkOpts) ([]Row, error) {
	oids := make([]string, len(names))
	for i, n := range names {
		r, err := c.db.Resolve(n)
		if err != nil {
			return nil, err
		}
		oids[i] = r
	}
	vbs, _, err := snmpx.WalkColumns(c.s, oids, snmpx.WalkOpts{Mode: c.mode, MaxRows: o.MaxRows, MaxRepetitions: o.MaxRepetitions})
	if err != nil && len(vbs) == 0 {
		return nil, err
	}
	out := make([]Row, len(vbs))
	for i, vb := range vbs {
		out[i] = snmpx.Describe(c.db, vb)
	}
	return out, nil
}

// pivot groups walk results into rows by index (health.js pivot).
func pivot(results []Row) []Row {
	rows := []Row{}
	at := map[string]Row{}
	for _, r := range results {
		if r == nil || truthy(r["error"]) || !truthy(r["column"]) {
			continue
		}
		idx := ""
		if v, ok := r["index"]; ok {
			idx = jsString(v)
		}
		row, ok := at[idx]
		if !ok {
			row = Row{"index": idx}
			at[idx] = row
			rows = append(rows, row)
		}
		c := Cell{"value": r["value"]}
		if d, ok := r["display"]; ok && jsString(d) != jsString(r["value"]) {
			c["display"] = d
		}
		row[jsString(r["column"])] = c
	}
	return rows
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case bool:
		return x
	}
	return true
}

func trimZero(s string) string { return strings.TrimSuffix(s, ".0") }

// GetNames is snmpGetPromise over resolveOids on a session: each answer
// described, or { oid, error, column } for a varbind error.
func GetNames(s *snmpx.Session, db *mib.DB, names []string) ([]Row, error) {
	return (&conn{s: s, db: db}).get(names)
}
