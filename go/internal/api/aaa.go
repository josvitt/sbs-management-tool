package api

import (
	"encoding/hex"
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- RADIUS and TACACS+ servers ----

const (
	aaaRadius = "1.3.6.1.4.1.9.6.1.101.80.8.1"
	aaaTacacs = "1.3.6.1.4.1.9.6.1.101.79.40.9.1"
)

var aaaUsage = map[string]int{"login": 1, "802.1x": 2, "all": 3, "wireless": 4}

// aaaNum is a form number, or false when it was left blank or
// is not a finite number.
func aaaNum(v any) (float64, bool) {
	if v == nil || v == "" {
		return 0, false
	}
	n := reads.Number(v)
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}

// aaaPort is a port as an OID component, fallback when none is given; ok false where
// the text would not be one whole number (refused with a 400).
func aaaPort(v any, fallback int) (string, bool) {
	n := reads.Number(v)
	if v == nil || v == "" || math.IsNaN(n) {
		return strconv.Itoa(fallback), true
	}
	return wholeIndex(n)
}

// aaaRow is a server's row: its table, its index and its RowStatus column.
// RADIUS adds its ports to the index. ok false: a port the app does not take.
func aaaRow(b map[string]any, a reads.ServerAddr, radius bool) (base, idx string, status int, ok bool) {
	if !radius {
		return aaaTacacs, a.Index(), 12, true
	}
	ap, ok1 := aaaPort(arg(b, "authPort"), 1812)
	cp, ok2 := aaaPort(arg(b, "acctPort"), 1813)
	return aaaRadius, a.Index() + "." + ap + "." + cp, 13, ok1 && ok2
}

// keyTransportWarning: a per-server key on a session that is not SNMPv3
// with privacy. The caller has to confirm it.
func keyTransportWarning(t map[string]any, b map[string]any) any {
	key, has := b["key"]
	if reads.Truthy(b["useGlobalKey"]) || !has || key == nil || key == "" {
		return nil
	}
	if v3, ok := t["v3"].(map[string]any); ok && reads.String(t["version"]) == "3" {
		if level, err := snmpx.V3Level(v3); err == nil && level == "authPriv" {
			return nil
		}
	}
	return "The shared key will be sent in cleartext because this session is not SNMPv3 with privacy (authPriv). Anyone capturing the traffic could read it."
}

// aaaRanges are the numbers of a server's row. 0 for the timeout and the
// retries, and 2001 for the dead time, stand for the switch-wide default.
var aaaRanges = map[string]struct {
	word string
	max  float64
}{"priority": {"The priority", 65535}, "timeout": {"The timeout for reply", 30}, "retries": {"The retries", 15}, "deadtime": {"The dead time", 2001}, "port": {"The authentication port", 65535}}

func aaaCheck(b map[string]any, radius bool) error {
	auth, ok1 := aaaNum(b["authPort"])
	acct, ok2 := aaaNum(b["acctPort"])
	if radius && ok1 && ok2 && auth == 0 && acct == 0 { // the MIB's rule, and the switch's page's
		return reads.Fail("The authentication and accounting ports must not both be 0.")
	}
	for _, k := range []string{"priority", "timeout", "retries", "deadtime", "port"} {
		if v, ok := aaaNum(b[k]); ok && (v < 0 || v > aaaRanges[k].max || v != math.Trunc(v)) {
			return reads.Fail(aaaRanges[k].word + " must be a whole number from 0 to " + strconv.Itoa(int(aaaRanges[k].max)) + ".")
		}
	}
	if key, ok := b["key"].(string); ok {
		if len(key) > 128 {
			return reads.Fail("The key string must be at most 128 characters.")
		}
		for _, c := range []byte(key) {
			if c < 0x20 || c > 0x7e {
				return reads.Fail("The key string must be printable characters only.")
			}
		}
	}
	return nil
}

// aaaPlan is a server added or changed as /api/snmp/set varbinds.
func aaaPlan(b map[string]any, a reads.ServerAddr, radius bool) ([]any, bool, error) {
	base, idx, status, ok := aaaRow(b, a, radius)
	if !ok {
		return nil, true, nil
	}
	col := map[string]int{"addressType": 1, "address": 2, "useGlobalKey": 7, "key": 8, "rowStatus": status}
	nums := []struct {
		k string
		c int
	}{{"port", 3}, {"timeout", 6}, {"priority", 11}}
	if radius {
		col = map[string]int{"addressType": 1, "address": 2, "useGlobalKey": 8, "key": 9, "rowStatus": status, "usage": 14}
		nums = []struct {
			k string
			c int
		}{{"timeout", 5}, {"retries", 6}, {"deadtime", 7}, {"priority", 12}}
	}
	oid := func(c int) string { return base + "." + strconv.Itoa(c) + "." + idx }
	integer := func(c int, v float64) any { return map[string]any{"oid": oid(c), "type": "Integer", "value": v} }
	vbs := []any{}
	edit := reads.Truthy(b["edit"])
	if !edit {
		vbs = append(vbs, integer(col["addressType"], float64(a.Kind)),
			map[string]any{"oid": oid(col["address"]), "type": "OctetString", "valueHex": hex.EncodeToString(a.Bytes)})
	}
	for _, n := range nums {
		if v, ok := aaaNum(b[n.k]); ok {
			vbs = append(vbs, integer(n.c, v))
		}
	}
	if radius && reads.Truthy(b["usage"]) {
		u := strings.ToLower(reads.String(b["usage"]))
		if protoNames.MatchString(u) {
			return nil, true, nil
		}
		if v, ok := aaaUsage[u]; ok {
			vbs = append(vbs, integer(col["usage"], float64(v)))
		}
	}
	// Force Message Authenticator (RADIUS, TruthValue) and Single
	// Connection (TACACS+, rlTacacsSingleConnection 0, per session 1).
	if v, has := b["forceMsgAuth"]; radius && has && v != nil {
		vbs = append(vbs, integer(15, map[bool]float64{true: 1, false: 2}[reads.Truthy(v)]))
	}
	if v, has := b["singleConnection"]; !radius && has && v != nil {
		vbs = append(vbs, integer(4, map[bool]float64{true: 0, false: 1}[reads.Truthy(v)]))
	}
	if reads.Truthy(b["useGlobalKey"]) {
		vbs = append(vbs, integer(col["useGlobalKey"], 1))
	} else if key, has := b["key"]; has && key != nil && key != "" {
		vbs = append(vbs, integer(col["useGlobalKey"], 2), map[string]any{"oid": oid(col["key"]), "type": "OctetString", "value": key})
	}
	rs := 4.0
	if edit {
		rs = 1
	}
	return append(vbs, integer(col["rowStatus"], rs)), false, nil
}

// aaaVarbinds maps a plan as /api/snmp/set does. pass: a varbind the app
// does not write; the request is refused with a 400.
func (s *Server) aaaVarbinds(list []any) (vbs []snmpx.SetVB, pass bool, err error) {
	for _, vb := range list {
		sv, pass, e := s.setVarbind(vb)
		if pass {
			return nil, true, nil
		}
		if e != nil && err == nil {
			err = e
		}
		vbs = append(vbs, sv)
	}
	return vbs, false, err
}

// aaaSend adds, changes or deletes a server's row in one SET and reads it back.
func (s *Server) aaaSend(t, b map[string]any, a reads.ServerAddr, radius, del bool) (pass bool, err error) {
	base, idx, col, ok := aaaRow(b, a, radius)
	if !ok {
		return true, nil
	}
	status := base + "." + strconv.Itoa(col) + "." + idx
	destroy := reads.I(status, reads.RowDestroy)
	vbs := []snmpx.SetVB{destroy}
	if !del {
		list, pass, err := aaaPlan(b, a, radius)
		if pass || err != nil {
			return pass, err
		}
		if vbs, pass, err = s.aaaVarbinds(list); pass || err != nil {
			return pass, err
		}
	}
	sess, err := snmpx.Open(snmpx.TargetFrom(t))
	if err != nil {
		return false, err
	}
	defer sess.Close()
	r := reads.New(sess, s.MIB)
	edit := reads.Truthy(b["edit"])
	if from, ok := b["from"].(map[string]any); radius && !del && edit && ok {
		_, was, _, ok := aaaRow(from, a, true)
		if !ok {
			return true, nil
		}
		if was != idx {
			return false, aaaMove(r, base, was, idx, a, vbs)
		}
	}
	there, err := r.There(status)
	if radius && !del && !edit && err == nil && !there {
		// The switch keeps one row an address, whatever its ports.
		rows, e := r.Walk(base + "." + strconv.Itoa(col) + "." + a.Index())
		if there, err = len(rows) > 0, e; there {
			return false, reads.Fail("This server is already in the table, with other ports. Edit it instead.")
		}
	}
	switch {
	case err != nil:
		return false, err
	case del && !there:
		return false, nil
	case del:
		return false, r.Destroy(status)
	case !del && edit && !there:
		return false, reads.Fail("This server is no longer on the switch. Refresh the page.")
	case !del && !edit && there:
		return false, reads.Fail("This server is already in the table. Edit it instead.")
	}
	err = r.SetVarbinds(vbs...)
	if edit {
		if err == nil {
			if there, err = r.There(status); err == nil && !there {
				err = reads.Fail("The switch took the change, but it does not read back.")
			}
		}
		return false, err
	}
	if err == nil && !r.RowStatusIs(status, reads.RowActive) {
		err = reads.Fail("The switch took the server, but it does not read back.")
	}
	return false, aaaUndo(r, status, err)
}

// aaaUndo takes back a row whose making ended in err, and returns err.
func aaaUndo(r *reads.R, status string, err error) error {
	if err != nil && r.Destroy(status) != nil {
		return reads.Fail(err.Error() + " The new row may still be in the table. Refresh the page.")
	}
	return err
}

// aaaPause is the wait before a switch that did not answer is asked again.
var aaaPause = time.Second

// aaaHas is whether a row is in the table, asked up to three times.
func aaaHas(r *reads.R, status string) (there bool, err error) {
	for i := 0; i < 3; i++ {
		if i > 0 {
			time.Sleep(aaaPause)
		}
		if there, err = r.There(status); err == nil {
			break
		}
	}
	return there, err
}

// aaaMake makes a row in one SET. The table decides: the row may be active
// although the answer got lost. there and unread are what it last showed.
func aaaMake(r *reads.R, status string, vbs []snmpx.SetVB) (there bool, unread, err error) {
	err = r.SetVarbinds(vbs...)
	if there, unread = aaaHas(r, status); unread != nil {
		return false, unread, unread
	}
	if there && r.RowStatusIs(status, reads.RowActive) {
		return true, nil, nil
	}
	if err == nil {
		err = reads.Fail("The switch took the server, but it does not read back.")
	}
	return there, nil, err
}

// aaaUnknown is a change of ports the switch went silent in.
func aaaUnknown(err error) error {
	return reads.Fail(err.Error() + " The server's ports were being changed, so it is not known whether the server is in the table, or with which ports. Refresh the page, and add the server again if it is missing.")
}

// aaaMove gives a RADIUS server other ports. They are part of its row's index,
// and the switch keeps one row an address whatever its ports ("RADIUS server
// address already exists.", .253, 24 Dec 2026). So the old row goes first, then
// the new one is made with the old one's settings under the changed ones. When
// that fails the old one is made again. The switch does not give a key back, so
// a server with one of its own needs it typed again. Everything that can be
// checked is checked before the old row goes.
func aaaMove(r *reads.R, base, was, idx string, a reads.ServerAddr, change []snmpx.SetVB) error {
	at := func(c int, ix string) string { return base + "." + strconv.Itoa(c) + "." + ix }
	if there, err := r.There(at(13, was)); err != nil {
		return err
	} else if !there {
		return reads.Fail("This server is no longer on the switch. Refresh the page.")
	}
	// Timeout, retries, dead time, priority, usage, message authenticator;
	// then whether it uses the default key. Its source address (10, 11) is
	// left to the switch: neither its page nor its command line has one a
	// server, and the switch fills it in (255.255.255.255 on a new row).
	cols := []int{5, 6, 7, 12, 14, 15, 8}
	oids := make([]string, len(cols))
	for i, c := range cols {
		oids[i] = at(c, was)
	}
	got, err := r.GetChunk(oids)
	if err != nil {
		return err
	}
	if len(got) != len(cols) {
		return reads.Fail("The switch did not give all of the server's settings, so its ports were not changed.")
	}
	sent := map[string]snmpx.SetVB{}
	for _, vb := range change {
		sent[vb.OID] = vb
	}
	row := func(ix string) []snmpx.SetVB {
		return []snmpx.SetVB{reads.I(at(1, ix), a.Kind), reads.OCT(at(2, ix), a.Bytes)}
	}
	made, back := row(idx), row(was)
	for i, c := range cols[:6] {
		if got[i].IsErr() {
			continue
		}
		n := int(reads.Number(got[i].Value))
		back = append(back, reads.I(at(c, was), n))
		if _, ok := sent[at(c, idx)]; !ok {
			made = append(made, reads.I(at(c, idx), n))
		}
	}
	key, typed := sent[at(9, idx)]
	ownKey := got[6].IsErr() || reads.Number(got[6].Value) != 1
	switch _, picked := sent[at(8, idx)]; {
	case !ownKey:
		back = append(back, reads.I(at(8, was), 1))
		if !picked {
			made = append(made, reads.I(at(8, idx), 1))
		}
	case typed:
		key.OID = at(9, was)
		back = append(back, reads.I(at(8, was), 2), key)
	case picked:
		// Without its key the old row could not be made again.
		return reads.Fail("This server has a key string of its own, which the switch does not give back. Set the key string to Use Default first, then change the ports.")
	default:
		return reads.Fail("To change the ports the key string must be typed again: the switch does not give it back.")
	}
	// The change ends in the row status, here of a row to be made.
	made = append(append(made, change[:len(change)-1]...), reads.I(at(13, idx), reads.RowCreateAndGo))
	back = append(back, reads.I(at(13, was), reads.RowCreateAndGo))

	if err := r.Destroy(at(13, was)); err != nil {
		if !errors.Is(err, reads.ErrNotKnown) {
			return err
		}
		there, unread := aaaHas(r, at(13, was))
		if unread != nil {
			return aaaUnknown(unread)
		}
		if there {
			return reads.Fail("The switch did not take the change of ports. The server is as it was.")
		}
	}
	there, unread, err := aaaMake(r, at(13, idx), made)
	if err == nil {
		return nil
	}
	if unread != nil {
		return aaaUnknown(unread)
	}
	if there { // made, but not active: it would keep the old one out
		if e := r.Destroy(at(13, idx)); e != nil {
			return reads.Fail(err.Error() + " The server is in the table with the new ports, but not active, and could not be taken away: " + e.Error())
		}
	}
	_, unread, failed := aaaMake(r, at(13, was), back)
	switch {
	case unread != nil:
		return reads.Fail(err.Error() + " The server was then to be put back with the ports it had, but the switch stopped answering. Refresh the page, and add the server again if it is missing.")
	case failed != nil:
		return reads.Fail(err.Error() + " The server could not be put back with the ports it had either (" + failed.Error() + "), so it is no longer active on the switch. Add it again.")
	case ownKey:
		return reads.Fail(err.Error() + " The server was put back with the ports and settings it had, and the key string typed now.")
	}
	return reads.Fail(err.Error() + " The server was put back with the ports and settings it had.")
}

// aaaWrite is POST /api/aaa/radius and /api/aaa/tacacs, and their deletes.
func (s *Server) aaaWrite(radius, del bool) http.HandlerFunc {
	what := "TACACS"
	if radius {
		what = "RADIUS"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		s.post(func(w http.ResponseWriter, b map[string]any) {
			t, ok := targetOf(b)
			if !ok {
				fail(w, 400, "target.host is required.")
				return
			}
			var warning any
			if del && !reads.Truthy(b["address"]) {
				fail(w, 400, "address is required.")
				return
			}
			addr, err := reads.ParseServerAddr(b["address"], !del && !reads.Truthy(b["edit"]))
			if err == nil && !del {
				err = aaaCheck(b, radius)
			}
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			if !del {
				if warning = keyTransportWarning(t, b); warning != nil && !reads.Truthy(b["confirm"]) {
					writeJSON(w, 409, map[string]any{"warning": warning})
					return
				}
			}
			end := s.hold(b)
			pass, err := s.aaaSend(t, b, addr, radius, del)
			end()
			if pass {
				fail(w, 400, "This "+what+" change is not one the app can make: a value is not of a form it takes.")
				return
			}
			host := t["host"].(string)
			if err != nil {
				if !del {
					log.Printf("[aaa] %s write failed: %s %s", what, host, err.Error())
				}
				fail(w, 502, err.Error())
				return
			}
			done := "deleted"
			if !del {
				done = "added"
				if reads.Truthy(b["edit"]) {
					done = "edited"
				}
			}
			log.Printf("[aaa] %s server %s: %s %s", what, done, host, reads.String(b["address"]))
			out := map[string]any{"ok": true}
			if !del {
				out["warning"] = warning
			}
			writeJSON(w, 200, out)
		})(w, r)
	}
}
