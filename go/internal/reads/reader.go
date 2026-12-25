package reads

import (
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// R is one read over one session (a request's), with what the readers share
// in it: the list of present interfaces, read once (presentTypes).
type R struct {
	S  *snmpx.Session
	DB *mib.DB

	present    []Present
	presentSet bool
	// lagSlotsN is rlDot3adAggNumOfTrunks, read once (LagIfs).
	lagSlotsN   int
	lagSlotsSet bool
	cache       map[string]any
}

// New is a read over a session.
func New(s *snmpx.Session, db *mib.DB) *R { return &R{S: s, DB: db, cache: map[string]any{}} }

// raw is a varbind's value as net-snmp gives it: a Counter64 as its bytes.
func raw(vb snmpx.Varbind) any {
	if vb.Type == 70 {
		if n, ok := vb.Value.(uint64); ok {
			b := new(big.Int).SetUint64(n).Bytes()
			if len(b) == 0 || b[0]&0x80 != 0 {
				b = append([]byte{0}, b...)
			}
			return b
		}
	}
	return vb.Value
}

// VB is a varbind with its value as the Node reader sees it (raw from a
// GET, described from a walk).
type VB struct {
	OID   string
	Type  int
	Value any
}

// GetChunk is one GET; the values raw. A varbind error keeps Type.
func (r *R) GetChunk(oids []string) ([]VB, error) {
	vbs, err := r.S.Get(oids)
	if err != nil {
		return nil, err
	}
	out := make([]VB, len(vbs))
	for i, vb := range vbs {
		out[i] = VB{vb.OID, vb.Type, raw(vb)}
	}
	return out, nil
}

// IsErr is net-snmp isVarbindError.
func (v VB) IsErr() bool { return v.Type >= 0x80 && v.Type <= 0x82 }

// KV is one name and OID of a scalar map, in the map's order.
type KV struct{ Name, OID string }

// GetScalars is getScalars: name -> value, nil where the switch has no such
// object; chunk caps the OIDs in one GET (0: all in one).
func (r *R) GetScalars(m []KV, chunk int) (M, error) {
	size := chunk
	if size <= 0 {
		size = max(1, len(m))
	}
	out := M{}
	for i := 0; i < len(m); i += size {
		part := m[i:min(len(m), i+size)]
		oids := make([]string, len(part))
		for k, kv := range part {
			oids[k] = kv.OID
		}
		vbs, err := r.GetChunk(oids)
		if err != nil {
			return nil, err
		}
		for k, kv := range part {
			if k >= len(vbs) || vbs[k].IsErr() {
				out[kv.Name] = nil
			} else {
				out[kv.Name] = vbs[k].Value
			}
		}
	}
	return out, nil
}

// boundedWalk is boundedWalkPromise: the rows, rejected only when nothing
// came back. Values described unless raw.
func (r *R) boundedWalk(bases []string, maxRows int, isRaw bool) ([]VB, error) {
	return r.boundedWalkOpts(bases, isRaw, snmpx.WalkOpts{MaxRows: maxRows})
}

func (r *R) walkMode(base string, maxRows int, mode string) ([]VB, error) {
	return r.boundedWalkOpts([]string{base}, false, snmpx.WalkOpts{MaxRows: maxRows, Mode: mode})
}

func (r *R) boundedWalkOpts(bases []string, isRaw bool, o snmpx.WalkOpts) ([]VB, error) {
	rows, _, err := snmpx.WalkColumns(r.S, bases, o)
	if err != nil && len(rows) == 0 {
		return nil, err
	}
	out := make([]VB, len(rows))
	for i, vb := range rows {
		if isRaw {
			out[i] = VB{vb.OID, vb.Type, raw(vb)}
		} else {
			out[i] = VB{vb.OID, vb.Type, snmpx.Describe(r.DB, vb)["value"]}
		}
	}
	return out, nil
}

// WalkSubtree is switch-read.js walkSubtree (maxRows 400 unless given):
// only rows under base, values described.
func (r *R) WalkSubtree(base string, maxRows int) ([]VB, error) {
	if maxRows <= 0 {
		maxRows = 400
	}
	rows, err := r.boundedWalk([]string{base}, maxRows, false)
	if err != nil {
		return nil, err
	}
	out := rows[:0:0]
	for _, vb := range rows {
		if !vb.IsErr() && strings.HasPrefix(vb.OID, base+".") {
			out = append(out, vb)
		}
	}
	return out, nil
}

// WalkRawAll is raw values, 4000 rows, OIDs of 128 arcs at most (SNMP's own
// limit: a long view name with a long subtree passes 64, and a shorter limit
// would end the walk there), never an error (what came back).
func (r *R) WalkRawAll(base string) []VB {
	rows, _, _ := snmpx.WalkRaw(r.S, base, snmpx.WalkOpts{MaxRows: 4000, MaxOIDLength: 128})
	out := make([]VB, len(rows))
	for i, vb := range rows {
		out[i] = VB{vb.OID, vb.Type, raw(vb)}
	}
	return out
}

// WalkRawNext is a raw walk with GETNEXT (boundedWalkPromise mode next, raw).
func (r *R) WalkRawNext(base string, maxRows int) ([]VB, error) {
	rows, _, err := snmpx.WalkRaw(r.S, base, snmpx.WalkOpts{MaxRows: maxRows, Mode: "next"})
	if err != nil && len(rows) == 0 {
		return nil, err
	}
	out := make([]VB, len(rows))
	for i, vb := range rows {
		out[i] = VB{vb.OID, vb.Type, raw(vb)}
	}
	return out, nil
}

// WalkRaw is a walk with raw values (boundedWalkPromise raw: true).
func (r *R) WalkRaw(base string, maxRows int) ([]VB, error) {
	return r.boundedWalk([]string{base}, maxRows, true)
}

// Walk is a subtree, 600 rows at most.
func (r *R) Walk(base string) ([]VB, error) { return r.WalkSubtree(base, 600) }

// Row is a table row: the index arcs, the index as text, and the columns.
type Row struct {
	Index []int
	Key   string
	Cols  map[int]any
}

// Col is a column's value (nil when it has none).
func (w Row) Col(c int) any { return w.Cols[c] }

// IndexCmp orders index arcs, a missing arc first.
func IndexCmp(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		x, y := -1, -1
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x - y
		}
	}
	return 0
}

// WalkColumns is some columns of a table,
// walked together, as rows in index order (values described).
func (r *R) WalkColumns(table string, cols []int) ([]Row, error) {
	bases := make([]string, len(cols))
	for i, c := range cols {
		bases[i] = table + "." + strconv.Itoa(c)
	}
	vbs, err := r.boundedWalk(bases, 600, false)
	if err != nil {
		vbs = nil
		if len(bases) > 1 {
			for _, b := range bases {
				rows, err := r.Walk(b)
				if err == nil {
					vbs = append(vbs, rows...)
				}
			}
		}
	}
	return rowsOf(vbs, bases, cols), nil
}

// walkRows is WalkColumns asking for one row a request, for a short table
// before one that is slow to answer.
func (r *R) walkRows(table string, cols []int) ([]Row, error) {
	bases := make([]string, len(cols))
	for i, c := range cols {
		bases[i] = table + "." + strconv.Itoa(c)
	}
	vbs, err := r.boundedWalkOpts(bases, false, snmpx.WalkOpts{MaxRows: 600, MaxRepetitions: 1})
	if err != nil {
		return nil, err
	}
	return rowsOf(vbs, bases, cols), nil
}

func rowsOf(vbs []VB, bases []string, cols []int) []Row {
	byKey := map[string]*Row{}
	var order []string
	for _, vb := range vbs {
		if vb.IsErr() {
			continue
		}
		at := -1
		for i, b := range bases {
			if strings.HasPrefix(vb.OID, b+".") {
				at = i
				break
			}
		}
		if at < 0 {
			continue
		}
		key := vb.OID[len(bases[at])+1:]
		row, ok := byKey[key]
		if !ok {
			row = &Row{Index: Ints(key), Key: key, Cols: map[int]any{}}
			byKey[key] = row
			order = append(order, key)
		}
		row.Cols[cols[at]] = vb.Value
	}
	out := make([]Row, len(order))
	for i, k := range order {
		out[i] = *byKey[k]
	}
	sort.SliceStable(out, func(i, j int) bool { return IndexCmp(out[i].Index, out[j].Index) < 0 })
	return out
}

// GetRows is getRows: some columns of the rows at the given keys, by GET,
// 30 varbinds a request (raw values); the rows that answered, in key order.
func (r *R) GetRows(table string, cols []int, keys []string) ([]Row, error) {
	var oids []string
	for _, k := range keys {
		for _, c := range cols {
			oids = append(oids, table+"."+strconv.Itoa(c)+"."+k)
		}
	}
	got := map[string]map[int]any{}
	for i := 0; i < len(oids); i += 30 {
		vbs, err := r.GetChunk(oids[i:min(len(oids), i+30)])
		if err != nil {
			return nil, err
		}
		for _, vb := range vbs {
			if vb.IsErr() || vb.Value == nil || len(vb.OID) <= len(table) {
				continue
			}
			rest := vb.OID[len(table)+1:]
			dot := strings.Index(rest, ".")
			var c int
			var key string
			if dot < 0 {
				// rest.slice(0, -1) and rest.slice(0): JavaScript's odd split of an OID with no index.
				c = int(Number(rest[:max(0, len(rest)-1)]))
				key = rest
			} else {
				c, _ = strconv.Atoi(rest[:dot])
				key = rest[dot+1:]
			}
			if got[key] == nil {
				got[key] = map[int]any{}
			}
			got[key][c] = vb.Value
		}
	}
	var out []Row
	for _, k := range keys {
		if c, ok := got[k]; ok {
			out = append(out, Row{Index: Ints(k), Key: k, Cols: c})
		}
	}
	return out, nil
}

// Keys are ints as text.
func Keys(ns []int) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = strconv.Itoa(n)
	}
	return out
}

// Present is a present interface and its rlifPresentType.
type Present struct {
	IfIndex int
	Type    float64
}

const (
	V           = "1.3.6.1.4.1.9.6.1.101"
	presentType = V + ".54.43.1.3"
	ifEntry     = "1.3.6.1.2.1.2.2.1"
)

// PresentTypes is presentTypes: every present interface, read once per
// read (a failed read is tried again by the next reader).
func (r *R) PresentTypes() ([]Present, error) {
	if r.presentSet {
		return r.present, nil
	}
	vbs, err := r.Walk(presentType)
	var list []Present
	if err == nil {
		for _, vb := range vbs {
			list = append(list, Present{IfIndex: int(Number(vb.OID[len(presentType)+1:])), Type: Number(vb.Value)})
		}
	}
	if len(list) == 0 {
		rows, err := r.WalkColumns(ifEntry, []int{3, 8})
		if err != nil {
			return nil, err
		}
		for _, w := range rows {
			if w.Cols[3] != nil && Number(w.Cols[8]) != 6 {
				list = append(list, Present{IfIndex: w.Index[0], Type: Number(w.Cols[3])})
			}
		}
	}
	r.present, r.presentSet = list, true
	return list, nil
}

// PresentPorts is presentPorts: the front-panel Ethernet ports' ifIndexes.
func (r *R) PresentPorts() ([]int, error) {
	list, err := r.PresentTypes()
	if err != nil {
		return nil, err
	}
	out := []int{}
	for _, p := range list {
		if p.Type == 6 && p.IfIndex < 1000 {
			out = append(out, p.IfIndex)
		}
	}
	sort.Ints(out)
	return out, nil
}

// lagSlots is how many port channels the switch has
// (rlDot3adAggNumOfTrunks, 8 on a C1300), read once.
const lagSlots = V + ".65.3.0"

// LagBase is the first port channel's ifIndex on these switches.
const LagBase = 1000

// LagIfs are every port channel the switch has, used or not: ifIndex
// 1000 on for rlDot3adAggNumOfTrunks of them, and any the switch lists as
// present (rlifPresentType 161). The switch's web page offers them all
// where it says "LAG", so a channel can be set up before it has members.
func (r *R) LagIfs() ([]int, error) {
	list, err := r.PresentTypes()
	if err != nil {
		return nil, err
	}
	if !r.lagSlotsSet {
		r.lagSlotsSet = true
		if n := r.Int(lagSlots); n != nil && *n > 0 && *n <= 100 {
			r.lagSlotsN = int(*n)
		}
	}
	seen := map[int]bool{}
	out := []int{}
	add := func(i int) {
		if !seen[i] {
			seen[i] = true
			out = append(out, i)
		}
	}
	for i := 0; i < r.lagSlotsN; i++ {
		add(LagBase + i)
	}
	for _, p := range list {
		if p.Type == 161 {
			add(p.IfIndex)
		}
	}
	sort.Ints(out)
	return out, nil
}

// PortsAndLags are the front-panel Ethernet ports, then every port
// channel (LagIfs): the interfaces the switch's web page offers where it
// says "Port" or "LAG".
func (r *R) PortsAndLags() ([]int, error) {
	ports, err := r.PresentPorts()
	if err != nil {
		return nil, err
	}
	lags, err := r.LagIfs()
	if err != nil {
		return nil, err
	}
	return append(ports, lags...), nil
}

// perPort is a table with a row for every ifIndex the switch could have, for
// the ports and port channels it does have: GETs of their rows, a tenth of
// the time of the walk. A row's index is the ifIndex between before and
// after. It is walked when there is no list of ports, or no row for the
// first of them (an empty table).
func (r *R) perPort(table string, cols []int, before, after string) ([]Row, error) {
	ifs, err := r.PortsAndLags()
	if err != nil || len(ifs) == 0 {
		return r.WalkColumns(table, cols)
	}
	keys := make([]string, len(ifs))
	for i, n := range ifs {
		keys[i] = before + strconv.Itoa(n) + after
	}
	first, err := r.GetRows(table, cols, keys[:1])
	if err != nil || len(first) == 0 {
		return r.WalkColumns(table, cols)
	}
	rest, err := r.GetRows(table, cols, keys[1:])
	return append(first, rest...), err
}

// Ifs are ints as answer values.
func Ifs(ns []int) L {
	out := make(L, len(ns))
	for i, n := range ns {
		out[i] = n
	}
	return out
}
