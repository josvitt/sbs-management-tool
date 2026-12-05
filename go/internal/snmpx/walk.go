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
)

// Walk is boundedWalk for one subtree: GETBULK (GETNEXT for SNMPv1 or mode
// "next"), stopping at the first row outside the subtree, at a row that does
// not move forward, or at the safety limits. It returns the rows read, a
// truncation note or nil, and the error that ended it.
func Walk(s *Session, db *mib.DB, base, mode string) ([]Described, any, error) {
	useBulk := mode != "next" && !s.V1()
	var results []Described
	current := base
	reps := maxRepetitions
	for {
		var vbs []Varbind
		var err error
		if useBulk {
			vbs, err = s.GetBulk([]string{current}, reps)
		} else {
			vbs, err = s.GetNext([]string{current})
		}
		if err != nil {
			if se, ok := err.(*StatusError); ok && se.Status == 1 && reps > 1 {
				reps = max(1, reps/2)
				continue
			}
			return results, nil, err
		}
		if len(vbs) == 0 {
			return results, nil, nil
		}
		for _, vb := range vbs {
			if vb.Type == EndOfMibView || vb.Type == NoSuchObject || vb.Type == NoSuchInstance {
				return results, nil, nil
			}
			if vb.OID != base && !strings.HasPrefix(vb.OID, base+".") {
				return results, nil, nil
			}
			if OIDCompare(vb.OID, current) <= 0 {
				return results, nil, nil
			}
			if len(strings.Split(vb.OID, ".")) > maxOIDLength {
				return results, "Stopped: OID depth exceeded the safety limit.", nil
			}
			results = append(results, Describe(db, vb))
			if len(results) >= maxRows {
				return results, fmt.Sprintf("Stopped after %d rows.", maxRows), nil
			}
			current = vb.OID
		}
	}
}
