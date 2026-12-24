package reads

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- the write helpers ----
//
// The writes live beside the reads they share helpers with: a module's
// write file (system_write.go beside system.go) is its switch-*.js write
// functions, line by line. Nothing here saves the configuration.

// SetVarbinds is setVarbinds: one SET, refused on any varbind error.
func (r *R) SetVarbinds(vbs ...snmpx.SetVB) error {
	got, err := r.S.Set(vbs)
	if err != nil {
		return err
	}
	for _, vb := range got {
		if vb.IsError() {
			return errors.New(vb.ErrorText())
		}
	}
	return nil
}

// SetVBAlias is a varbind to set.
type SetVBAlias = snmpx.SetVB

// I, G and OCT are snmp-write.js I, G and OCT: an Integer, a Gauge, an
// OctetString (bytes, or text as UTF-8).
func I(oid string, v int) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 2, Value: int64(v)} }
func G(oid string, v int) snmpx.SetVB { return snmpx.SetVB{OID: oid, Type: 66, Value: int64(v)} }
func OCT(oid string, v any) snmpx.SetVB {
	switch x := v.(type) {
	case []byte:
		return snmpx.SetVB{OID: oid, Type: 4, Value: x}
	case string:
		return snmpx.SetVB{OID: oid, Type: 4, Value: []byte(x)}
	}
	return snmpx.SetVB{OID: oid, Type: 4, Value: []byte(String(v))}
}

// RowStatus values.
const (
	RowActive        = 1
	RowNotInService  = 2
	RowCreateAndGo   = 4
	RowCreateAndWait = 5
	RowDestroy       = 6
)

// Int is getInt: Number(value), or nil.
func (r *R) Int(oid string) *float64 {
	vb := r.GetOne(oid)
	if vb == nil {
		return nil
	}
	n := Number(vb.Value)
	return &n
}

// RowThere says whether the row whose status is oid is there. An error is a
// switch that did not answer, which Int cannot tell from a row that is gone.
func (r *R) RowThere(oid string) (bool, error) {
	vbs, err := r.GetChunk([]string{oid})
	if err != nil {
		return false, err
	}
	return len(vbs) > 0 && !vbs[0].IsErr(), nil
}

// destroyRow takes a row out and goes by what the switch then has: the
// answer to the SET can be lost, and the row gone all the same. known is
// false when the switch does not say.
func (r *R) destroyRow(status string) (gone, known bool, why string) {
	err := r.SetVarbinds(I(status, RowDestroy))
	if err != nil {
		why = err.Error()
	}
	there, readErr := r.RowThere(status)
	if readErr != nil {
		if why == "" {
			why = readErr.Error()
		}
		return false, false, why
	}
	if there && why == "" {
		why = "it is still there after removing it"
	}
	return !there, true, why
}

// IntIs says whether p holds n (getInt(...) === n).
func IntIs(p *float64, n float64) bool { return p != nil && *p == n }

// There is whether the switch holds an object. Unlike Int it tells one that is
// not there from a read that got no answer, which is an error.
func (r *R) There(oid string) (bool, error) {
	vbs, err := r.GetChunk([]string{oid})
	var se *snmpx.StatusError
	if errors.As(err, &se) {
		if se.Status == 2 { // noSuchName, an SNMPv1 agent's "not there"
			return false, nil
		}
		return false, err
	}
	if err != nil {
		return false, Fail("The switch did not answer (" + err.Error() + ").")
	}
	return len(vbs) > 0 && !vbs[0].IsErr(), nil
}

// ErrNotKnown is a change whose outcome no answer told.
var ErrNotKnown = errors.New("It is not known whether the row is gone. Refresh the page.")

// Destroy deletes a row by its RowStatus. The table decides, not the answer to
// the SET, which may be lost although the row is gone. When the table does not
// answer either, the error is ErrNotKnown.
func (r *R) Destroy(statusOID string) error { return r.destroySeenBy(statusOID, statusOID) }

// destroySeenBy is Destroy, the row looked for by another of its columns.
func (r *R) destroySeenBy(statusOID, col string) error {
	err := r.SetVarbinds(I(statusOID, RowDestroy))
	there, unread := r.There(col)
	switch {
	case unread != nil:
		return fmt.Errorf("%w %w", unread, ErrNotKnown)
	case !there:
		return nil
	case err != nil:
		return err
	}
	return Fail("The switch took the change, but it does not read back.")
}

// RowStatusIs is rowStatusIs.
func (r *R) RowStatusIs(oid string, want float64) bool { return IntIs(r.Int(oid), want) }

// Form is one way of making a change: a name and its PDUs, sent in turn.
type Form struct {
	Name  string
	Steps [][]snmpx.SetVB
}

// Tried is what tryForms resolves: the form taken, the ones refused before
// it, and (with ReadBackAfterRefusal) what the switch answered to the form
// it in fact carried out.
type Tried struct {
	Via      string
	Refused  []string
	Answered string
}

// M is the result as the Node module returns it ({ via, refused[, answered] }).
func (t Tried) M() M {
	out := M{"via": t.Via, "refused": strs(t.Refused)}
	if t.Answered != "" {
		out["answered"] = t.Answered
	}
	return out
}

func strs(s []string) L {
	out := L{}
	for _, x := range s {
		out = append(out, x)
	}
	return out
}

// TryForms is tryForms: each form in turn until one reads back; a form that
// fails is undone (undo may be nil) before the next. readsBack's error
// counts as the form failing. With trustReadBack the read-back decides,
// not the switch's answer (readBackAfterRefusal).
func (r *R) TryForms(forms []Form, readsBack func() (bool, error), undo func(), trustReadBack bool) (Tried, error) {
	refused := []string{}
	for _, f := range forms {
		answered := ""
		err := func() error {
			for _, step := range f.Steps {
				if err := r.SetVarbinds(step...); err != nil {
					if !trustReadBack {
						return err
					}
					answered = err.Error()
					break
				}
			}
			ok, err := readsBack()
			if err != nil {
				return err
			}
			if !ok {
				if answered != "" {
					return errors.New(answered)
				}
				return errors.New("the change does not read back")
			}
			return nil
		}()
		if err == nil {
			return Tried{Via: f.Name, Refused: refused, Answered: answered}, nil
		}
		refused = append(refused, f.Name+": "+err.Error())
		if undo != nil {
			func() {
				defer func() { _ = recover() }()
				undo()
			}()
		}
	}
	return Tried{}, errors.New("The switch refused every form (" + strings.Join(refused, "; ") + ").")
}

// UndoPDU is an undo of one PDU, its failure ignored (tryForms with an array).
func (r *R) UndoPDU(vbs ...snmpx.SetVB) func() {
	return func() { _ = r.SetVarbinds(vbs...) }
}

// CheckVlan is checkVlan: a whole number 1 to 4094.
func CheckVlan(v any) (int, error) {
	n := Number(v)
	if !isWhole(n) || n < 1 || n > 4094 {
		return 0, errors.New("vlan must be 1 to 4094.")
	}
	return int(n), nil
}

// isWhole is Number.isInteger.
func isWhole(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) && n == math.Trunc(n) }

// Fail is an Error with this text (new Error(msg)).
func Fail(msg string) error { return errors.New(msg) }
