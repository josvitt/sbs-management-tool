package snmpx

import (
	"fmt"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
)

// Walk limits, as snmp-core.js WALK_DEFAULTS.
const (
	maxRepetitions = 10
	maxRows        = 10000
	maxOIDLength   = 128
	maxVarbinds    = 40
	// maxWalkBytes stops one subtree's walk once its values hold this
	// much. A row count alone is no bound: each value can be up to a
	// datagram long, and a broken or hostile agent can answer every row so.
	maxWalkBytes = 16 << 20
)

// varbindBytes is about what a varbind holds.
func varbindBytes(vb Varbind) int {
	n := 64 + len(vb.OID)
	switch v := vb.Value.(type) {
	case []byte:
		n += len(v)
	case string:
		n += len(v)
	}
	return n
}

// WalkOpts are boundedWalk's options: mode "next" walks with GETNEXT, and
// MaxRows (0: 10000) stops a long walk.
type WalkOpts struct {
	Mode           string
	MaxRows        int
	MaxOIDLength   int
	MaxRepetitions int
	// After starts WalkRaw past this OID rather than at the subtree's first row.
	After string
}

func (o WalkOpts) oidLength() int {
	if o.MaxOIDLength > 0 {
		return o.MaxOIDLength
	}
	return maxOIDLength
}

func (o WalkOpts) rows() int {
	if o.MaxRows > 0 {
		return o.MaxRows
	}
	return maxRows
}

func truncNote(depth bool, rows int) string {
	if depth {
		return "Stopped: OID depth exceeded the safety limit."
	}
	return fmt.Sprintf("Stopped after %d rows.", rows)
}

// take applies the walk's rules to one varbind of one column (takeVarbind):
// "next" when it was kept and the column goes on, "end", or "truncated" with
// the note.
func take(vb Varbind, base, current string, o WalkOpts, rows *[]Varbind, size *int) (string, string) {
	if vb.Type == EndOfMibView || vb.Type == NoSuchObject || vb.Type == NoSuchInstance {
		return "end", ""
	}
	if vb.OID != base && !strings.HasPrefix(vb.OID, base+".") {
		return "end", ""
	}
	if OIDCompare(vb.OID, current) <= 0 {
		return "end", ""
	}
	if strings.Count(vb.OID, ".")+1 > o.oidLength() {
		return "truncated", truncNote(true, 0)
	}
	*rows = append(*rows, vb)
	if len(*rows) >= o.rows() {
		return "truncated", truncNote(false, o.rows())
	}
	if *size += varbindBytes(vb); *size >= maxWalkBytes {
		return "truncated", fmt.Sprintf("Stopped after %d rows: the answers passed %d MB.", len(*rows), maxWalkBytes>>20)
	}
	return "next", ""
}

// WalkRaw is boundedWalk of one subtree, the varbinds as the switch sent
// them: GETBULK (GETNEXT for SNMPv1 or mode "next"), stopping at the first
// row outside the subtree, at a row that does not move forward, or at the
// safety limits. It returns the rows read, a truncation note or "", and the
// error that ended it.
func WalkRaw(s *Session, base string, o WalkOpts) ([]Varbind, string, error) {
	useBulk := o.Mode != "next" && !s.V1()
	var results []Varbind
	size := 0
	current := base
	if o.After != "" {
		current = o.After
	}
	reps := maxRepetitions
	if o.MaxRepetitions > 0 {
		reps = o.MaxRepetitions
	}
	// The first request asks for one row: the switch spends about 1 ms on
	// each value it sends, and a full first request of an empty or short
	// table comes back with the next table's rows, read for nothing
	// (16 Dec 2026, .253: a third of a full read's values).
	first := true
	for {
		var vbs []Varbind
		var err error
		if useBulk {
			n := reps
			if first {
				n = 1
			}
			first = false
			vbs, err = s.GetBulk([]string{current}, n)
		} else {
			vbs, err = s.GetNext([]string{current})
		}
		if err != nil {
			if se, ok := err.(*StatusError); ok && se.Status == 1 && reps > 1 {
				reps = max(1, reps/2)
				continue
			}
			return results, "", err
		}
		if len(vbs) == 0 {
			return results, "", nil
		}
		for _, vb := range vbs {
			res, note := take(vb, base, current, o, &results, &size)
			if res == "next" {
				current = vb.OID
				continue
			}
			return results, note, nil
		}
	}
}

// Walk is WalkRaw with each row described for the UI.
func Walk(s *Session, db *mib.DB, base, mode string) ([]Described, any, error) {
	rows, note, err := WalkRaw(s, base, WalkOpts{Mode: mode})
	out := make([]Described, len(rows))
	for i, vb := range rows {
		out[i] = Describe(db, vb)
	}
	var truncated any
	if note != "" {
		truncated = note
	}
	return out, truncated, err
}

// WalkColumns is boundedWalk of several columns walked together: each
// GETBULK carries every column still open, each column stops at its own
// boundary, and the rows come back column after column. An error status
// from the switch walks the open columns one at a time from their start.
// Without GETBULK the columns are walked one after another.
func WalkColumns(s *Session, bases []string, o WalkOpts) ([]Varbind, string, error) {
	if len(bases) == 1 {
		return WalkRaw(s, bases[0], o)
	}
	if o.Mode == "next" || s.V1() {
		var all []Varbind
		note := ""
		var lastErr error
		anyOK := false
		for _, b := range bases {
			rows, n, err := WalkRaw(s, b, o)
			if err != nil && len(rows) == 0 {
				lastErr = err
			} else {
				anyOK = true
			}
			all = append(all, rows...)
			if n != "" {
				note = n
			}
		}
		if anyOK || lastErr == nil {
			return all, note, nil
		}
		return all, note, lastErr
	}
	type col struct {
		base, current string
		rows          []Varbind
		size          int
		open          bool
	}
	cols := make([]*col, len(bases))
	for i, b := range bases {
		cols[i] = &col{base: b, current: b, open: true}
	}
	gather := func() []Varbind {
		var all []Varbind
		for _, c := range cols {
			all = append(all, c.rows...)
		}
		return all
	}
	budget := maxVarbinds
	note := ""
	first := true // one row of each column first (WalkRaw)
	for {
		var open []*col
		for _, c := range cols {
			if c.open {
				open = append(open, c)
			}
		}
		if len(open) == 0 {
			return gather(), note, nil
		}
		reps := max(1, budget/len(open))
		if first {
			reps = 1
			first = false
		}
		if o.MaxRepetitions > 0 {
			reps = min(reps, o.MaxRepetitions)
		}
		oids := make([]string, len(open))
		for i, c := range open {
			oids[i] = c.current
		}
		vbs, err := s.GetBulk(oids, reps)
		if err != nil {
			se, isStatus := err.(*StatusError)
			if isStatus && se.Status == 1 && reps > 1 {
				budget = max(len(open), budget/2)
				continue
			}
			if isStatus {
				for _, c := range open {
					rows, n, _ := WalkRaw(s, c.base, o)
					c.rows = rows
					if n != "" {
						note = n
					}
					c.open = false
				}
				return gather(), note, nil
			}
			return gather(), note, err
		}
		if len(vbs) == 0 {
			return gather(), note, nil
		}
		// The answer interleaves the columns, one repetition after another.
		for j, c := range open {
			for k := j; k < len(vbs); k += len(open) {
				vb := vbs[k]
				res, n := take(vb, c.base, c.current, o, &c.rows, &c.size)
				if res == "next" {
					c.current = vb.OID
					continue
				}
				if res == "truncated" {
					note = n
				}
				c.open = false
				break
			}
		}
	}
}
