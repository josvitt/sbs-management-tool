// Package mib reads the MIB database (public/mib/oid-db.json,
// docs/MIB-DB.md), as mibdb.js does: names to OIDs and OIDs to names and
// definitions.
package mib

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
)

// Type is an object's resolved type (docs/MIB-DB.md).
type Type struct {
	Base     string `json:"base"`
	TC       string `json:"tc"`
	Hint     string `json:"hint"`
	Encoding string `json:"encoding"`
}

// Entry is one object of the database.
type Entry struct {
	Name, OID, Access, Syntax, Description, Module, Units string
	Enum                                                  map[string]string
	Type                                                  *Type
}

// DB is the loaded database. A database that failed to load is empty and
// says why in Stats.
type DB struct {
	byName     map[string]*Entry // lowercase name -> entry (the last one wins, as in mibdb.js)
	byOID      map[string]string // oid -> name (the first one wins)
	byOIDEntry map[string]*Entry // oid -> entry (the last one wins)
	maxArcs    int               // the most arcs any known OID has
	count      int
	loadErr    string
}

// Load reads the database file. It never fails: an unreadable file gives an
// empty database whose Stats carry the error.
func Load(path string) *DB {
	raw, err := os.ReadFile(path)
	return parse(raw, err)
}

// LoadFrom is Load of name in fsys (the app's files, appfiles.FS).
func LoadFrom(fsys fs.FS, name string) *DB {
	raw, err := fs.ReadFile(fsys, name)
	return parse(raw, err)
}

func parse(raw []byte, err error) *DB {
	db := &DB{byName: map[string]*Entry{}, byOID: map[string]string{}, byOIDEntry: map[string]*Entry{}}
	if err != nil {
		db.loadErr = err.Error()
		return db
	}
	var file struct {
		Enums   []map[string]string `json:"enums"`
		Types   []*Type             `json:"types"`
		Entries [][]json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		db.loadErr = err.Error()
		return db
	}
	str := func(m json.RawMessage) string { var s string; _ = json.Unmarshal(m, &s); return s }
	num := func(m json.RawMessage) int {
		var n float64 = -1
		if json.Unmarshal(m, &n) != nil {
			return -1
		}
		return int(n)
	}
	for _, row := range file.Entries {
		if len(row) < 6 {
			continue
		}
		e := &Entry{Name: str(row[0]), OID: str(row[1]), Access: str(row[2]), Syntax: str(row[3]), Description: str(row[4]), Module: str(row[5])}
		if len(row) > 6 {
			if i := num(row[6]); i >= 0 && i < len(file.Enums) && file.Enums[i] != nil {
				e.Enum = file.Enums[i]
			}
		}
		if len(row) > 7 {
			e.Units = str(row[7])
		}
		if len(row) > 8 {
			if i := num(row[8]); i >= 0 && i < len(file.Types) && file.Types[i] != nil {
				e.Type = file.Types[i]
			}
		}
		db.count++
		db.byName[strings.ToLower(e.Name)] = e
		if _, ok := db.byOID[e.OID]; !ok {
			db.byOID[e.OID] = e.Name
		}
		db.byOIDEntry[e.OID] = e
		db.maxArcs = max(db.maxArcs, strings.Count(e.OID, ".")+1)
	}
	return db
}

// Stats is GET /api/mib/stats: { count, loadError }.
func (db *DB) Stats() map[string]any {
	var le any
	if db.loadErr != "" {
		le = db.loadErr
	}
	return map[string]any{"count": db.count, "loadError": le}
}

var numericOID = regexp.MustCompile(`^\.?\d+(\.\d+)*$`)
var namedOID = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*)((?:\.\d+)*)$`)

// Resolve turns a numeric OID or a MIB name (with any instance suffix) into
// a numeric OID.
func (db *DB) Resolve(input string) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", fmt.Errorf("Empty OID")
	}
	s = strings.TrimPrefix(s, ".")
	if numericOID.MatchString(s) {
		return s, nil
	}
	m := namedOID.FindStringSubmatch(s)
	if m == nil {
		return "", fmt.Errorf("Not a valid OID or MIB name: %q", input)
	}
	e := db.byName[strings.ToLower(m[1])]
	if e == nil {
		return "", fmt.Errorf("Unknown MIB name: %q", m[1])
	}
	return e.OID + m[2], nil
}

// Describe names an OID by its longest known prefix ("ifDescr.3"), or "".
func (db *DB) Describe(oid string) string {
	if oid == "" {
		return ""
	}
	parts := strings.Split(strings.TrimPrefix(oid, "."), ".")
	// No known OID is longer than maxArcs, so a longer prefix is not looked
	// up: the OID may come from a trap, and trying every prefix of a long
	// one costs time in the square of its length.
	for n := min(len(parts), db.maxArcs); n > 0; n-- {
		if name, ok := db.byOID[strings.Join(parts[:n], ".")]; ok {
			if n < len(parts) {
				return name + "." + strings.Join(parts[n:], ".")
			}
			return name
		}
	}
	return ""
}

// EntryFor is the definition an OID falls under, and its instance suffix.
func (db *DB) EntryFor(oid string) (*Entry, string) {
	oid = strings.TrimPrefix(oid, ".")
	end, arcs := len(oid), strings.Count(oid, ".")+1
	for ; arcs > db.maxArcs && end > 0; arcs-- {
		end = strings.LastIndexByte(oid[:end], '.')
	}
	for end > 0 {
		if e, ok := db.byOIDEntry[oid[:end]]; ok {
			if end == len(oid) {
				return e, ""
			}
			return e, oid[end+1:]
		}
		end = strings.LastIndexByte(oid[:end], '.')
	}
	return nil, ""
}
