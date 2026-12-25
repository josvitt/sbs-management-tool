package health

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// collection.js collectHealthFor: the one collection path.

var (
	lastMu         sync.Mutex
	lastCollection = map[string]*Previous{}
)

// Collect runs one collection of a switch: a cheap GET of sysUpTime first,
// then health.collect over the session (and a second one for the second
// table worker). A full collection is kept to turn the next one's error
// counters into a rate.
func Collect(db *mib.DB, target map[string]any, mode string, o Opts) (map[string]any, error) {
	t := snmpx.TargetFrom(target)
	s, err := snmpx.Open(t)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	s.Stop = o.Stop
	s.Background = o.Background
	if o.Background {
		s.Silent = new(atomic.Int32)
	}
	c := &conn{s: s, db: db, mode: mode}
	if _, err := c.get([]string{"sysUpTime.0"}); err != nil {
		return nil, errors.New("The switch did not answer SNMP (" + err.Error() + "). " +
			"Check the community or v3 credentials, and that the switch allows SNMP from this computer.")
	}
	key := switchKey(t)
	lastMu.Lock()
	o.Previous = lastCollection[key]
	lastMu.Unlock()
	k := &collector{c: c, key: key, o: o, extra: func() (*conn, error) {
		s2, err := snmpx.Open(t)
		if err != nil {
			return nil, err
		}
		s2.Stop = o.Stop
		s2.Background = o.Background
		s2.Silent = s.Silent
		return &conn{s: s2, db: db, mode: mode}, nil
	}}
	data := k.collect()
	if s.Stopped() {
		return nil, snmpx.ErrStopped
	}
	if s.GoneSilent() {
		return nil, snmpx.ErrSilent
	}
	if data["partial"] != true {
		prev := &Previous{At: time.Now(), Stp: k.stpHist}
		for _, r := range rowsOf(data, "interfaces") {
			p := PrevIf{Index: indexOf(r)}
			if c := cellOf(r, "rlifPresentInErrors"); c != nil {
				p.InErrors = jsNumber(c["value"])
			}
			if c := cellOf(r, "rlifPresentOutErrors"); c != nil {
				p.OutErrors = jsNumber(c["value"])
			}
			if c := cellOf(r, "rlifPresentHCInOctets"); c != nil {
				p.InOctets = jsNumber(c["value"])
			}
			if c := cellOf(r, "rlifPresentHCOutOctets"); c != nil {
				p.OutOctets = jsNumber(c["value"])
			}
			prev.Interfaces = append(prev.Interfaces, p)
		}
		lastMu.Lock()
		lastCollection[key] = prev
		lastMu.Unlock()
	}
	return data, nil
}

// StringList is a JSON array of strings (nil when it is not one).
func StringList(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, x := range list {
		out = append(out, jsString(x))
	}
	return out
}

// ClientError says whether a collection error is the caller's (400).
func ClientError(msg string) bool {
	m := strings.ToLower(msg)
	for _, w := range []string{"required", "snmpv3", "password", "username"} {
		if strings.Contains(m, w) {
			return true
		}
	}
	return false
}
