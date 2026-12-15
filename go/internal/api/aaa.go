package api

import (
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- RADIUS and TACACS+ servers ----

const (
	aaaRadius = "1.3.6.1.4.1.9.6.1.101.80.8.1"
	aaaTacacs = "1.3.6.1.4.1.9.6.1.101.79.40.9.1"
)

var (
	aaaIPv4  = regexp.MustCompile(`^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$`)
	aaaUsage = map[string]int{"login": 1, "802.1x": 2, "all": 3, "wireless": 4}
)

// aaaOctets is the four numbers of a dotted IPv4
// address, or nil.
func aaaOctets(ip any) []int {
	m := aaaIPv4.FindStringSubmatch(strings.TrimSpace(reads.String(ip)))
	if m == nil {
		return nil
	}
	o := make([]int, 4)
	for i := range o {
		o[i], _ = strconv.Atoi(m[i+1])
		if o[i] > 255 {
			return nil
		}
	}
	return o
}

// aaaNum is a form number, or false when it was left blank or
// is not a finite number.
func aaaNum(v any) (float64, bool) {
	if v == nil || v == "" {
		return 0, false
	}
	n := reads.Number(v)
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}

// aaaPort is Number(v) || fallback as an OID component; ok false where
// the text would not be one whole number (refused with a 400).
func aaaPort(v any, fallback int) (string, bool) {
	n := reads.Number(v)
	if math.IsNaN(n) || n == 0 {
		return strconv.Itoa(fallback), true
	}
	return wholeIndex(n)
}

// aaaIndex is the row index: 1 (ipv4), the address length and its octets,
// then the ports for RADIUS; the error is aaa.js inetIndexV4's.
func aaaIndex(ip any, ports ...string) (string, error) {
	o := aaaOctets(ip)
	if o == nil {
		return "", reads.Fail("Only IPv4 server addresses are supported here: " + reads.String(ip))
	}
	parts := []string{"1", "4"}
	for _, n := range o {
		parts = append(parts, strconv.Itoa(n))
	}
	return strings.Join(append(parts, ports...), "."), nil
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

// aaaPlan is aaa.js planRadius or planTacacs as /api/snmp/set varbinds.
func aaaPlan(b map[string]any, radius bool) ([]any, bool, error) {
	var base, idx string
	col := map[string]int{"addressType": 1, "address": 2, "useGlobalKey": 7, "key": 8, "rowStatus": 12}
	nums := []struct {
		k string
		c int
	}{{"port", 3}, {"timeout", 6}, {"priority", 11}}
	if radius {
		ap, ok1 := aaaPort(arg(b, "authPort"), 1812)
		cp, ok2 := aaaPort(arg(b, "acctPort"), 1813)
		if !ok1 || !ok2 {
			return nil, true, nil
		}
		i, err := aaaIndex(b["address"], ap, cp)
		if err != nil {
			return nil, false, err
		}
		base, idx = aaaRadius, i
		col = map[string]int{"addressType": 1, "address": 2, "useGlobalKey": 8, "key": 9, "rowStatus": 13, "usage": 14}
		nums = []struct {
			k string
			c int
		}{{"timeout", 5}, {"retries", 6}, {"deadtime", 7}, {"priority", 12}}
	} else {
		i, err := aaaIndex(b["address"])
		if err != nil {
			return nil, false, err
		}
		base, idx = aaaTacacs, i
	}
	oid := func(c int) string { return base + "." + strconv.Itoa(c) + "." + idx }
	integer := func(c int, v float64) any { return map[string]any{"oid": oid(c), "type": "Integer", "value": v} }
	vbs := []any{}
	edit := reads.Truthy(b["edit"])
	if !edit {
		o := aaaOctets(b["address"])
		vbs = append(vbs, integer(col["addressType"], 1),
			map[string]any{"oid": oid(col["address"]), "type": "OctetString", "valueHex": fmt.Sprintf("%02x%02x%02x%02x", o[0], o[1], o[2], o[3])})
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

// aaaRun maps the varbinds as /api/snmp/set does and sends them in one SET.
// pass: a varbind the app does not write; the request is refused with a 400.
func (s *Server) aaaRun(t map[string]any, list []any) (bool, error) {
	vbs := make([]snmpx.SetVB, 0, len(list))
	var late error
	for _, vb := range list {
		sv, pass, err := s.setVarbind(vb)
		if pass {
			return true, nil
		}
		if _, ok := err.(lateErr); ok && late == nil {
			late = err
		} else if err != nil {
			return false, err
		}
		vbs = append(vbs, sv)
	}
	sess, err := snmpx.Open(snmpx.TargetFrom(t))
	if err != nil {
		return false, err
	}
	defer sess.Close()
	if late != nil {
		return false, late
	}
	return false, reads.New(sess, s.MIB).SetVarbinds(vbs...)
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
			if del {
				if !reads.Truthy(b["address"]) {
					fail(w, 400, "address is required.")
					return
				}
			} else {
				if !reads.Truthy(b["address"]) || aaaOctets(b["address"]) == nil {
					fail(w, 400, "A valid IPv4 server address is required.")
					return
				}
				if warning = keyTransportWarning(t, b); warning != nil && !reads.Truthy(b["confirm"]) {
					writeJSON(w, 409, map[string]any{"warning": warning})
					return
				}
			}
			var list []any
			var pass bool
			var err error
			if del {
				list, pass, err = aaaDeletePlan(b, radius)
			} else {
				list, pass, err = aaaPlan(b, radius)
			}
			if err == nil && !pass {
				end := s.hold(b)
				defer end()
				pass, err = s.aaaRun(t, list)
			}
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
			if del {
				writeJSON(w, 200, map[string]any{"ok": true})
			} else {
				writeJSON(w, 200, map[string]any{"ok": true, "warning": warning})
			}
		})(w, r)
	}
}

// aaaDeletePlan is planRadiusDelete / planTacacsDelete.
func aaaDeletePlan(b map[string]any, radius bool) ([]any, bool, error) {
	var base, idx string
	c := 12
	if radius {
		ap, ok1 := aaaPort(arg(b, "authPort"), 1812)
		cp, ok2 := aaaPort(arg(b, "acctPort"), 1813)
		if !ok1 || !ok2 {
			return nil, true, nil
		}
		i, err := aaaIndex(b["address"], ap, cp)
		if err != nil {
			return nil, false, err
		}
		base, idx, c = aaaRadius, i, 13
	} else {
		i, err := aaaIndex(b["address"])
		if err != nil {
			return nil, false, err
		}
		base, idx = aaaTacacs, i
	}
	return []any{map[string]any{"oid": base + "." + strconv.Itoa(c) + "." + idx, "type": "Integer", "value": 6.0}}, false, nil
}
