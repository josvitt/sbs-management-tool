package reads

import (
	"reflect"
	"strconv"
	"strings"
	"sync"
)

// The switch's own log, read from its newest end (the log watch). The
// switch numbers its rows downward from 2147483647: on .253 on 19 Dec 2026
// the log held 758 rows, indexes 2147482519 to 2147483593, and a time zone
// change added rows at 2147482511 and up. So the newest row is the table's
// first, and a switch with nothing new costs one GETNEXT.

// LogNewest is the index of the log's newest row (-1 for an empty log)
// and the rows newer than before, newest first, at most limit of them, in
// the shape readEntries gives (index, counter, time, app, severity,
// mnemonic, text). With before below 0 it reads the newest row alone.
func (r *R) LogNewest(before, limit int) (int, L, error) { return r.logNewest(logT, before, limit) }

func (r *R) logNewest(table string, before, limit int) (int, L, error) {
	cols := seq(1, 12)
	out := L{}
	newest, prev := -1, -1
	for len(out) < limit {
		oids := make([]string, len(cols))
		for i, c := range cols {
			oids[i] = table + "." + strconv.Itoa(c)
			if prev >= 0 {
				oids[i] += "." + strconv.Itoa(prev)
			}
		}
		vbs, err := r.S.GetNext(oids)
		if err != nil {
			return newest, out, err
		}
		if len(vbs) != len(cols) {
			break
		}
		next := -1
		var msg strings.Builder
		row := M{}
		for i, vb := range vbs {
			base := table + "." + strconv.Itoa(cols[i]) + "."
			if vb.Type >= 0x80 || !strings.HasPrefix(vb.OID, base) {
				if i == 0 {
					break // past the table's last row
				}
				continue
			}
			ix, err := strconv.Atoi(vb.OID[len(base):])
			if err != nil {
				continue
			}
			if i == 0 {
				next = ix
			} else if ix != next {
				continue // a column with a hole: that column of the row is missing
			}
			v := raw(vb)
			switch c := cols[i]; {
			case c == 1:
				row["counter"] = Num(v)
			case c == 2:
				row["time"] = Text(v)
			case c == 3:
				row["app"] = Text(v)
			case c == 4:
				row["severity"] = Named(severity, v)
			case c == 5:
				row["mnemonic"] = Text(v)
			default:
				msg.WriteString(Text(v))
			}
		}
		if next < 0 || next <= prev {
			break // the end of the table, or an agent that went backwards
		}
		if newest < 0 {
			newest = next
		}
		if before < 0 || next >= before {
			break // the newest row alone, or the rows from here were seen before
		}
		row["index"] = next
		row["text"] = jsTrim(crlfRe.ReplaceAllString(msg.String(), " "))
		out = append(out, row)
		prev = next
	}
	return newest, out, nil
}

// logKeep is the most rows of a log a read answers (WalkColumns' limit).
const logKeep = 600

// logsRead is each switch's logs as last read, by switch and table. A row
// never changes once written, so a read asks only for the rows since: on
// .253 the 600 rows took 4.3 s each time, and what is new 15 ms.
var (
	logsReadMu sync.Mutex
	logsRead   = map[string]L{}
)

// readEntries is a log's rows, newest first: the ones read before and the
// new ones, or all of them when the log is not the one read before (it was
// cleared, the switch restarted, or more came than logNews).
func (r *R) readEntries(table string) L {
	key := r.S.Key() + " " + table
	logsReadMu.Lock()
	old := logsRead[key]
	logsReadMu.Unlock()
	out, ok := r.logSince(table, old)
	if !ok {
		out = r.walkLog(table)
	}
	logsReadMu.Lock()
	logsRead[key] = out
	logsReadMu.Unlock()
	return out
}

// logNews is the most new rows read one at a time; with more, the walk is
// as quick.
const logNews = 60

// logSince is old with the rows logged since, false when it cannot tell.
func (r *R) logSince(table string, old L) (L, bool) {
	if len(old) == 0 {
		return nil, false
	}
	known, _ := old[0].(M)
	at, _ := known["index"].(int)
	// Up to and with the newest row known: a log that was cleared can have
	// come back to the same number with another row.
	_, rows, err := r.logNewest(table, at+1, logNews)
	if err != nil || len(rows) == 0 || !reflect.DeepEqual(rows[len(rows)-1], old[0]) {
		return nil, false
	}
	if len(rows) == 1 {
		return old, true
	}
	out := append(rows, old[1:]...)
	out = out[:min(len(out), logKeep)]
	// A full log drops its oldest rows as new ones come.
	last := out[max(0, len(out)-30):]
	oids := make([]string, len(last))
	for i, x := range last {
		oids[i] = table + ".1." + strconv.Itoa(x.(M)["index"].(int))
	}
	vbs, err := r.GetChunk(oids)
	if err != nil || len(vbs) != len(oids) || vbs[0].IsErr() {
		return nil, false
	}
	for n := len(vbs); vbs[n-1].IsErr(); n-- {
		out = out[:len(out)-1]
	}
	return out, true
}
