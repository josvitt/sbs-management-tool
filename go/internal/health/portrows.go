package health

import (
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// One port's status and speed, read after a link trap that names it
// (collection.js readPortRows).

type portCol struct{ Name, OID string }

var (
	portCols = []portCol{
		{"rlifPresentAdminStatus", "1.3.6.1.4.1.9.6.1.101.54.43.1.7"},
		{"rlifPresentOperStatus", "1.3.6.1.4.1.9.6.1.101.54.43.1.8"},
		{"rlifPresentHighSpeed", "1.3.6.1.4.1.9.6.1.101.54.43.1.37"},
	}
	portColsIfMib = []portCol{
		{"rlifPresentAdminStatus", "1.3.6.1.2.1.2.2.1.7"},
		{"rlifPresentOperStatus", "1.3.6.1.2.1.2.2.1.8"},
		{"rlifPresentHighSpeed", "1.3.6.1.2.1.31.1.1.1.15"},
	}
)

// ReadPortRows is readPortRows: { ifIndex: { column: { value, display? } } }
// for the ports named; a port the switch does not know is left out.
func ReadPortRows(db *mib.DB, target map[string]any, ifIndexes []int) (map[string]any, error) {
	seen := map[int]bool{}
	var ports []int
	for _, n := range ifIndexes {
		if n > 0 && !seen[n] {
			seen[n] = true
			ports = append(ports, n)
		}
	}
	if len(ports) == 0 {
		return map[string]any{}, nil
	}
	s, err := snmpx.Open(snmpx.TargetFrom(target))
	if err != nil {
		return nil, err
	}
	defer s.Close()
	c := &conn{s: s, db: db}
	out, err := c.readPortCols(ports, portCols)
	if err != nil {
		return nil, err
	}
	if len(out) > 0 {
		return out, nil
	}
	return c.readPortCols(ports, portColsIfMib)
}

func (c *conn) readPortCols(ports []int, cols []portCol) (map[string]any, error) {
	byCol := map[string]string{}
	var oids []string
	for _, ix := range ports {
		for _, col := range cols {
			oids = append(oids, col.OID+"."+itoa(ix))
		}
	}
	for _, col := range cols {
		byCol[col.OID] = col.Name
	}
	rows, err := c.get(oids)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for _, r := range rows {
		if r == nil || r["error"] != nil {
			continue
		}
		oid, _ := r["oid"].(string)
		at := strings.LastIndex(oid, ".")
		name, ok := byCol[oid[:max(at, 0)]]
		if !ok || at < 0 {
			continue
		}
		ix := oid[at+1:]
		row, _ := out[ix].(map[string]any)
		if row == nil {
			row = map[string]any{}
			out[ix] = row
		}
		if d, ok := r["display"].(string); ok {
			row[name] = cell(r["value"], d)
		} else {
			row[name] = cell(r["value"])
		}
	}
	return out, nil
}
