package reads

import (
	"strconv"
	"strings"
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
func (r *R) LogNewest(before, limit int) (int, L, error) {
	cols := seq(1, 12)
	out := L{}
	newest, prev := -1, -1
	for len(out) < limit {
		oids := make([]string, len(cols))
		for i, c := range cols {
			oids[i] = logT + "." + strconv.Itoa(c)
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
			base := logT + "." + strconv.Itoa(cols[i]) + "."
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
