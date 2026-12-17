package testswitch

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
)

// Switch is a recorded switch that takes writes: one store of varbinds,
// the recording's until a SET changes it. Read-only objects (by the MIB)
// refuse a SET with NotWritable; a RowStatus of createAndGo (4) or
// createAndWait (5) stores the row as active (1) or notInService (2), and
// destroy (6) removes every column of that row. refuse and afterSet
// (hooks.go) stand in for what the switch decides itself.
type Switch struct {
	Name string
	// Values counts the values the switch has sent in answer to reads: a
	// real switch spends about 1 ms on each (docs/SWITCH-NOTES.md).
	Values atomic.Int64
	root   string
	rec    []Varbind
	db     *mib.DB

	mu     sync.Mutex
	store  map[string]Value
	sorted []string
	sets   [][]Varbind
	sent   []string

	// Refuse, when set, is asked about every SET before the switch's own
	// rules: a non-empty answer refuses it with that error, as a switch
	// refuses what a test needs refused.
	Refuse func(vbs []Varbind) string
}

// Root is the repository's folder: the nearest one up from here that holds
// test/fixtures/live/.
func Root() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, "test", "fixtures", "live")); err == nil && st.IsDir() {
			return dir, nil
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", errors.New("test/fixtures/live/ was not found above this folder")
		}
		dir = up
	}
}

// Load reads test/fixtures/live/<name>-agent.json under root.
func Load(root, name string) (*Switch, error) {
	raw, err := os.ReadFile(filepath.Join(root, "test", "fixtures", "live", name+"-agent.json"))
	if err != nil {
		return nil, err
	}
	var file struct {
		Varbinds []json.RawMessage `json:"varbinds"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	s := &Switch{Name: name, root: root, db: mib.Load(filepath.Join(root, "public", "mib", "oid-db.json"))}
	for _, r := range file.Varbinds {
		vb, err := ParseRecorded(r)
		if err != nil {
			return nil, err
		}
		s.rec = append(s.rec, vb)
	}
	s.Reset(nil)
	return s, nil
}

// Reset puts the recording back, with extra put on top.
func (s *Switch) Reset(extra []Varbind) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store = map[string]Value{}
	for _, vb := range s.rec {
		s.store[vb.OID] = vb.Value
	}
	s.sorted = make([]string, 0, len(s.store))
	for oid := range s.store {
		s.sorted = append(s.sorted, oid)
	}
	sort.Slice(s.sorted, func(i, j int) bool { return Compare(s.sorted[i], s.sorted[j]) < 0 })
	s.sets = nil
	s.sent = nil
	for _, vb := range extra {
		s.put(vb.OID, vb.Value)
	}
}

// pos is the index of the first OID greater than oid.
func (s *Switch) pos(oid string) int {
	return sort.Search(len(s.sorted), func(i int) bool { return Compare(s.sorted[i], oid) > 0 })
}

func (s *Switch) put(oid string, v Value) {
	if _, ok := s.store[oid]; !ok {
		i := s.pos(oid)
		s.sorted = append(s.sorted, "")
		copy(s.sorted[i+1:], s.sorted[i:])
		s.sorted[i] = oid
	}
	s.store[oid] = v
}

func (s *Switch) remove(oid string) {
	if _, ok := s.store[oid]; !ok {
		return
	}
	delete(s.store, oid)
	if i := s.pos(oid) - 1; i >= 0 && s.sorted[i] == oid {
		s.sorted = append(s.sorted[:i], s.sorted[i+1:]...)
	}
}

func (s *Switch) get(oid string) (Value, bool) {
	v, ok := s.store[oid]
	return v, ok
}

func (s *Switch) after(oid string) Varbind {
	if i := s.pos(oid); i < len(s.sorted) {
		return Varbind{s.sorted[i], s.store[s.sorted[i]]}
	}
	return Varbind{oid, Value{Type: EndOfMibView}}
}

// Varbinds is the store as it is now, in OID order.
func (s *Switch) Varbinds() []Varbind {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Varbind, len(s.sorted))
	for i, oid := range s.sorted {
		out[i] = Varbind{oid, s.store[oid]}
	}
	return out
}

// Get answers a GET.
func (s *Switch) Get(oids []string) []Varbind {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Varbind, len(oids))
	for i, oid := range oids {
		if v, ok := s.store[oid]; ok {
			out[i] = Varbind{oid, v}
		} else {
			out[i] = Varbind{oid, Value{Type: NoSuchInstance}}
		}
	}
	s.note(out)
	return out
}

// GetNext answers a GETNEXT.
func (s *Switch) GetNext(oids []string) []Varbind {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Varbind, len(oids))
	for i, oid := range oids {
		out[i] = s.after(oid)
	}
	s.note(out)
	return out
}

// GetBulk answers a GETBULK: the non-repeaters, then the repeaters row by
// row (a column that ended repeats its end).
func (s *Switch) GetBulk(oids []string, nonRepeaters, maxRepetitions int) []Varbind {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Varbind
	if nonRepeaters < 0 {
		nonRepeaters = 0
	}
	for i := 0; i < nonRepeaters && i < len(oids); i++ {
		out = append(out, s.after(oids[i]))
	}
	var cols [][]Varbind
	rows := 0
	for i := nonRepeaters; i < len(oids); i++ {
		var col []Varbind
		cur := oids[i]
		for r := 0; r < maxRepetitions; r++ {
			vb := s.after(cur)
			col = append(col, vb)
			if vb.Type == EndOfMibView {
				break
			}
			cur = vb.OID
		}
		if len(col) > rows {
			rows = len(col)
		}
		cols = append(cols, col)
	}
	for r := 0; r < rows; r++ {
		for _, c := range cols {
			if r < len(c) {
				out = append(out, c[r])
			} else {
				out = append(out, c[len(c)-1])
			}
		}
	}
	s.note(out)
	return out
}

// note keeps the OIDs of a read's answer for TakeSent (s.mu held).
func (s *Switch) note(vbs []Varbind) {
	for _, vb := range vbs {
		s.sent = append(s.sent, vb.OID)
	}
}

// TakeSent is the OID of every varbind the switch answered to a read
// (GET, GETNEXT, GETBULK) since the last call, in order: what a read cost.
func (s *Switch) TakeSent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.sent
	s.sent = nil
	return out
}

var writableAccess = regexp.MustCompile(`w|c`)

// Set carries out a SET, or refuses it with an error whose message starts
// with the error status's name ("NotWritable: <oid>").
func (s *Switch) Set(vbs []Varbind) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sets = append(s.sets, append([]Varbind{}, vbs...))
	if s.Refuse != nil {
		if why := s.Refuse(vbs); why != "" {
			return errors.New(why)
		}
	}
	if why := refuse(vbs); why != "" {
		return errors.New(why)
	}
	if why := s.refuseMstp(vbs); why != "" {
		return errors.New(why)
	}
	if why := s.refuseSmartport(vbs); why != "" {
		return errors.New(why)
	}
	type step struct {
		vb    Varbind
		entry *mib.Entry
		index string
	}
	plan := make([]step, len(vbs))
	for i, vb := range vbs {
		e, ix := s.db.EntryFor(vb.OID)
		plan[i] = step{vb, e, ix}
		if e != nil && e.Access != "" && !writableAccess.MatchString(e.Access) {
			return errors.New("NotWritable: " + vb.OID)
		}
	}
	for _, p := range plan {
		rowStatus := p.entry != nil && p.entry.Syntax == "RowStatus" && p.vb.Type == Integer
		switch {
		case rowStatus && p.vb.Int == 6:
			entry := p.entry.OID[:strings.LastIndex(p.entry.OID, ".")]
			tail := "." + p.index
			var gone []string
			for _, oid := range s.sorted {
				if strings.HasPrefix(oid, entry+".") && strings.HasSuffix(oid, tail) && len(oid) >= len(entry)+1+len(tail) &&
					!strings.Contains(oid[len(entry)+1:len(oid)-len(tail)], ".") {
					gone = append(gone, oid)
				}
			}
			for _, oid := range gone {
				s.remove(oid)
			}
		case rowStatus && (p.vb.Int == 4 || p.vb.Int == 5):
			v := p.vb.Value
			v.Int = map[int64]int64{4: 1, 5: 2}[p.vb.Int]
			s.put(p.vb.OID, v)
		default:
			s.put(p.vb.OID, p.vb.Value)
		}
	}
	afterSet(s, vbs)
	return nil
}

// TakeSets is every SET received since the last call, in order.
func (s *Switch) TakeSets() [][]Varbind {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.sets
	s.sets = nil
	return out
}
