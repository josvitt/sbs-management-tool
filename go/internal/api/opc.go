package api

import (
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- Onboard Packet Capture writes (routes/opc.js, opc.js) and removing a
// syslog collector (routes/streams.js, syslog-config.js) ----

const opcCP = "1.3.6.1.4.1.9.6.1.101.248"

var (
	opcBufferType = map[string]float64{"linear": 1, "circular": 2}
	opcFilterType = map[string]float64{"none": 0, "any": 1, "acl": 2}
	opcDirection  = map[string]float64{"none": 0, "in": 1, "out": 2, "both": 3}
	opcAction     = map[string]float64{"start": 1, "stop": 2, "export": 3, "clear": 4}
	opcCtrlPlane  = ".2147483646"
	oidTail       = regexp.MustCompile(`^\d+(\.\d+)*$`)
)

// opcLookup is a JS object lookup with `|| fallback`: pass where the key is
// a name every JavaScript object answers (Node then answers).
func opcLookup(m map[string]float64, v any, fallback float64) (float64, bool) {
	k := reads.String(v)
	if protoNames.MatchString(k) {
		return 0, true
	}
	if n, ok := m[k]; ok && n != 0 {
		return n, false
	}
	return fallback, false
}

func opcVB(oid, typ string, v any) any { return map[string]any{"oid": oid, "type": typ, "value": v} }

// isFiniteNumber is Number.isFinite: a JSON number only, not text.
func isFiniteNumber(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// opcConfigure is planCreateCapture, then the control-plane binding (or
// for an existing capture, its direction), as two SETs.
func opcConfigure(b map[string]any) ([][]any, bool) {
	i := reads.NameIndex(reads.String(b["name"]))
	col := func(c int) string { return opcCP + ".1.1." + strconv.Itoa(c) + "." + i }
	bt, p1 := opcLookup(opcBufferType, b["bufferType"], 1)
	ft, p2 := opcLookup(opcFilterType, b["filter"], 1)
	if p1 || p2 {
		return nil, true
	}
	g1 := []any{opcVB(col(2), "Integer", bt), opcVB(col(8), "Integer", ft)}
	if v, ok := isFiniteNumber(b["bufferSizeMb"]); ok && v > 0 {
		g1 = append(g1, opcVB(col(3), "Gauge", v))
	}
	if b["filter"] == "acl" && reads.Truthy(b["aclName"]) {
		g1 = append(g1, opcVB(col(9), "OctetString", b["aclName"]))
	}
	for _, f := range []struct {
		k string
		c int
	}{{"limitDurationSec", 10}, {"limitPackets", 11}, {"limitMaxLen", 12}} {
		if v, ok := isFiniteNumber(b[f.k]); ok {
			g1 = append(g1, opcVB(col(f.c), "Gauge", v))
		}
	}
	existing := reads.Truthy(b["existing"])
	if !existing {
		g1 = append(g1, opcVB(col(14), "Integer", 4.0))
	}
	dir := b["direction"]
	if !existing && !reads.Truthy(dir) {
		dir = "both"
	}
	d, p3 := opcLookup(opcDirection, dir, 3)
	if p3 {
		return nil, true
	}
	ifx := i + opcCtrlPlane
	g2 := []any{opcVB(opcCP+".2.1.3."+ifx, "Integer", d)}
	if !existing {
		g2 = append(g2, opcVB(opcCP+".2.1.4."+ifx, "Integer", 4.0))
	}
	return [][]any{g1, g2}, false
}

// opcSets maps each group as /api/snmp/set does, then sends them in turn,
// stopping at the first error. ignore: every group is sent and its error
// dropped (opc/delete). pass: a group only Node maps.
func (s *Server) opcSets(t map[string]any, groups [][]any, ignore bool) (bool, error) {
	mapped := make([][]snmpx.SetVB, len(groups))
	lates := make([]error, len(groups))
	for gi, g := range groups {
		for _, vb := range g {
			sv, pass, err := s.setVarbind(vb)
			if pass {
				return true, nil
			}
			if _, ok := err.(lateErr); ok {
				if lates[gi] == nil {
					lates[gi] = err
				}
			} else if err != nil {
				return false, err
			}
			mapped[gi] = append(mapped[gi], sv)
		}
	}
	sess, err := snmpx.Open(snmpx.TargetFrom(t))
	if err != nil {
		return false, err
	}
	defer sess.Close()
	r := reads.New(sess, s.MIB)
	for gi, vbs := range mapped {
		err := lates[gi]
		if err == nil {
			err = r.SetVarbinds(vbs...)
		}
		if err != nil && !ignore {
			return false, err
		}
	}
	return false, nil
}

// opcWrite is POST /api/opc/configure, /api/opc/action and /api/opc/delete.
func (s *Server) opcWrite(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.post(func(w http.ResponseWriter, b map[string]any) {
			raw, _ := b[rawBodyKey].([]byte)
			t, ok := targetOf(b)
			if !ok {
				fail(w, 400, "target.host is required.")
				return
			}
			var groups [][]any
			pass := false
			switch kind {
			case "configure":
				if !reads.Truthy(b["name"]) {
					fail(w, 400, "A capture name is required.")
					return
				}
				groups, pass = opcConfigure(b)
			case "action":
				a := reads.String(b["action"])
				if protoNames.MatchString(a) {
					pass = true
					break
				}
				n, known := opcAction[a]
				if !reads.Truthy(b["name"]) || !known {
					fail(w, 400, "name and a valid action are required.")
					return
				}
				groups = [][]any{{opcVB(opcCP+".3.1.4."+reads.NameIndex(reads.String(b["name"])), "Integer", n)}}
			case "delete":
				if !reads.Truthy(b["name"]) {
					fail(w, 400, "name is required.")
					return
				}
				i := reads.NameIndex(reads.String(b["name"]))
				for _, o := range []string{".3.1.5." + i, ".2.1.4." + i + opcCtrlPlane, ".1.1.14." + i} {
					groups = append(groups, []any{opcVB(opcCP+o, "Integer", 6.0)})
				}
			}
			var err error
			if !pass {
				end := s.hold(b)
				defer end()
				pass, err = s.opcSets(t, groups, kind == "delete")
			}
			if pass {
				if !s.handOn(w, r, raw) {
					fail(w, 400, "This capture change needs the Node server, which is not running.")
				}
				return
			}
			if err != nil {
				if kind != "delete" {
					log.Printf("[opc] %s failed: %s %s", kind, t["host"], err.Error())
				}
				fail(w, 502, err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true})
		})(w, r)
	}
}

// syslogTables: syslog-config.js TABLES, the entry and RowStatus column.
var syslogTables = []struct{ name, entry, rowStatus string }{
	{"snmpSyslogCollectorTable", "1.3.6.1.4.1.9.6.1.101.82.1.2.4.1", "9"},
	{"rlsnmpSyslogCollectorTable", "1.3.6.1.4.1.9.6.1.101.82.2.22.1", "4"},
	{"rlRegisteredLogsSyslogCollectorTable", "1.3.6.1.4.1.9.6.1.101.82.2.30.1", "5"},
}

// syslogRemove is POST /api/syslog/remove: the collector row destroyed.
// An index that is not OID text goes to Node as it came.
func (s *Server) syslogRemove(w http.ResponseWriter, r *http.Request) {
	s.post(func(w http.ResponseWriter, b map[string]any) {
		raw, _ := b[rawBodyKey].([]byte)
		t, ok := targetOf(b)
		index, has := b["index"]
		if !ok || !has {
			fail(w, 400, "target.host and index are required.")
			return
		}
		tail := reads.String(index)
		if !oidTail.MatchString(tail) {
			if !s.handOn(w, r, raw) {
				fail(w, 400, "This index needs the Node server, which is not running.")
			}
			return
		}
		table := syslogTables[0]
		if name, ok := b["table"].(string); ok {
			for _, tb := range syslogTables {
				if tb.name == name {
					table = tb
				}
			}
		}
		end := s.hold(b)
		defer end()
		_, err := s.withWriteSession(t, func(rd *reads.R) (reads.M, error) {
			return nil, rd.SetVarbinds(reads.I(table.entry+"."+table.rowStatus+"."+tail, 6))
		})
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"removed": index, "table": table.name})
	})(w, r)
}
