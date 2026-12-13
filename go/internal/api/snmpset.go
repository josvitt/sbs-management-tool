package api

import (
	"encoding/hex"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- POST /api/snmp/set and the port actions ----

// The type names net-snmp's ObjectType answers,
// by the type Go sends. 0: a type the app does not write (Boolean, BitString,
// Null, Opaque, Counter64, the exceptions, and a number used as a name).
var setTypes = map[string]int{
	"Integer": 2, "INTEGER": 2, "Integer32": 2,
	"Counter": 65, "Counter32": 65, "Gauge": 66, "Gauge32": 66, "Unsigned32": 66, "TimeTicks": 67,
	"OctetString": 4, "OCTET STRING": 4, "OID": 6, "OBJECT IDENTIFIER": 6, "IpAddress": 64,
	"Boolean": 0, "BitString": 0, "Null": 0, "Opaque": 0, "Counter64": 0,
	"NoSuchObject": 0, "NoSuchInstance": 0, "EndOfMibView": 0,
}

// Names every JavaScript object answers (Object.prototype): the page could
// send one as a type name; the app refuses it.
var protoNames = regexp.MustCompile(`^(__[a-zA-Z]+__|constructor|toString|toLocaleString|valueOf|hasOwnProperty|isPrototypeOf|propertyIsEnumerable|\d+)$`)

var (
	oidText  = regexp.MustCompile(`^\.?\d+(\.\d+)*$`)
	ipv4Text = regexp.MustCompile(`^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}$`)
	macColon = regexp.MustCompile(`(?i)^[0-9a-f]{2}([:-]?)[0-9a-f]{2}`)
	macDots  = regexp.MustCompile(`(?i)^[0-9a-f]{4}\.[0-9a-f]{4}\.[0-9a-f]{4}$`)
	nonHex   = regexp.MustCompile(`[^0-9a-fA-F]`)
)

// macBytes is textToOctets for 'mac': six bytes from aa:bb:..., aa-bb-...,
// aabbcc... or aabb.ccdd.eeff, or nil.
func macBytes(t string) []byte {
	var h string
	if m := macColon.FindStringSubmatch(t); m != nil {
		sep := m[1]
		re := regexp.MustCompile(`(?i)^[0-9a-f]{2}` + regexp.QuoteMeta(sep) + `[0-9a-f]{2}(` + regexp.QuoteMeta(sep) + `[0-9a-f]{2}){4}$`)
		if re.MatchString(t) {
			h = strings.NewReplacer(":", "", "-", "").Replace(t)
		}
	}
	if h == "" && macDots.MatchString(t) {
		h = strings.ReplaceAll(t, ".", "")
	}
	if h == "" {
		return nil
	}
	b, _ := hex.DecodeString(h)
	return b
}

// lateErr is a value refused only as the message is written (not an
// integer, outside 32 bits): a failed SET (502), after every varbind has mapped.
type lateErr string

func (e lateErr) Error() string { return string(e) }

// setVarbind is one varbind of the request as Go sends it; pass says the
// app does not write it (the request is refused with a 400).
func (s *Server) setVarbind(vb any) (sv snmpx.SetVB, pass bool, err error) {
	m, ok := vb.(map[string]any)
	if !ok {
		return sv, true, nil
	}
	tv, has := m["type"]
	name, isStr := tv.(string)
	if has && tv != nil && !isStr {
		return sv, true, nil
	}
	typ, known := setTypes[name]
	if !isStr || !known {
		if isStr && protoNames.MatchString(name) {
			return sv, true, nil
		}
		shown := "undefined"
		if has {
			shown = reads.String(tv)
		}
		return sv, false, reads.Fail("Unknown SNMP type: " + shown)
	}
	if typ == 0 {
		return sv, true, nil
	}
	var value any
	switch typ {
	case 2, 65, 66, 67:
		n := reads.Number(arg(m, "value"))
		lo, hi := 0.0, 4294967295.0
		if typ == 2 {
			lo, hi = -2147483648, 2147483647
		}
		if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) {
			return sv, false, lateErr("Value to write as integer " + reads.NumStr(n) + " is not an integer")
		}
		if n < lo || n > hi {
			rng := "unsigned"
			if typ == 2 {
				rng = "signed"
			}
			return sv, false, lateErr("Integer to write " + reads.NumStr(n) + " is outside the " + rng + " 32-bit range")
		}
		value = int64(n)
	case 4:
		if hv, ok := m["valueHex"]; ok {
			h := nonHex.ReplaceAllString(reads.String(hv), "")
			if len(h)%2 != 0 {
				return sv, false, reads.Fail("valueHex must have an even number of hex digits")
			}
			b, _ := hex.DecodeString(h)
			value = b
		} else if str, ok := m["value"].(string); ok {
			value = str
		} else {
			return sv, true, nil
		}
	case 6:
		str, ok := m["value"].(string)
		if !ok || !oidText.MatchString(str) {
			return sv, true, nil
		}
		value = str
	case 64:
		str, ok := m["value"].(string)
		if !ok || !ipv4Text.MatchString(str) {
			return sv, true, nil
		}
		value = str
	}
	oidIn, ok := m["oid"].(string)
	if !ok {
		return sv, true, nil
	}
	oid, err := s.MIB.Resolve(oidIn)
	if err != nil {
		return sv, false, err
	}
	if str, ok := value.(string); ok && typ == 4 {
		enc := ""
		if e, _ := s.MIB.EntryFor(oid); e != nil && e.Type != nil {
			enc = e.Type.Encoding
		}
		t := strings.TrimSpace(str)
		switch {
		case enc == "mac":
			if b := macBytes(t); b != nil {
				value = b
			}
		case (enc == "ipv4" || enc == "inet") && ipv4Text.MatchString(t):
			b := []byte{}
			for _, p := range strings.Split(t, ".") {
				n, _ := strconv.Atoi(p)
				b = append(b, byte(n))
			}
			value = b
		case (enc == "ipv6" || enc == "inet") && strings.Contains(t, ":"):
			return sv, true, nil
		}
	}
	return snmpx.SetVB{OID: oid, Type: typ, Value: value}, false, nil
}

func (s *Server) snmpSet(w http.ResponseWriter, r *http.Request) {
	s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		list, _ := b["varbinds"].([]any)
		if !ok || len(list) == 0 {
			fail(w, 400, "target.host and a non-empty varbinds array are required.")
			return
		}
		sess, err := snmpx.Open(snmpx.TargetFrom(t))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		vbs := make([]snmpx.SetVB, 0, len(list))
		var late error
		for _, vb := range list {
			sv, pass, err := s.setVarbind(vb)
			if pass {
				sess.Close()
				fail(w, 400, "This SET is not one the app can make: a value is not of a form it takes.")
				return
			}
			if _, ok := err.(lateErr); ok {
				if late == nil {
					late = err
				}
				continue
			}
			if err != nil {
				sess.Close()
				fail(w, 400, err.Error())
				return
			}
			vbs = append(vbs, sv)
		}
		// The hold ends when the SET does, not when the handler returns: a
		// SET still running after the 504 keeps the collector off the switch.
		end := s.hold(b)
		if late != nil {
			end()
			sess.Close()
			log.Printf("[snmp] set failed: %s %s", t["host"], late.Error())
			fail(w, 502, late.Error())
			return
		}
		types := make([]string, len(vbs))
		for i, v := range vbs {
			types[i] = v.OID
		}
		log.Printf("[snmp] SET request: %s %s", t["host"], strings.Join(types, " "))
		withDeadlineOf(w, setDeadline, func() (int, any) {
			defer end()
			defer sess.Close()
			out, err := sess.Set(vbs)
			if err != nil {
				log.Printf("[snmp] set failed: %s %s", t["host"], err.Error())
				return 502, map[string]any{"error": err.Error()}
			}
			results := make([]snmpx.Described, len(out))
			for i, vb := range out {
				if vb.IsError() {
					results[i] = snmpx.Annotate(s.MIB, vb.OID, vb.ErrorText())
				} else {
					results[i] = snmpx.Describe(s.MIB, vb)
				}
			}
			return 200, map[string]any{"results": results}
		})
	})(w, r)
}

const (
	ifAdminOID = "1.3.6.1.2.1.2.2.1.7"
	ifOperOID  = "1.3.6.1.2.1.2.2.1.8"
)

// POST /api/port/admin: a port up or down, and where it landed.
func (s *Server) portAdmin(w http.ResponseWriter, b map[string]any) {
	end := s.hold(b)
	defer end()
	t, ok := targetOf(b)
	ifIndex, has := b["ifIndex"]
	if !ok || !has {
		fail(w, 400, "target.host and ifIndex are required.")
		return
	}
	action := b["action"]
	if action != "up" && action != "down" {
		fail(w, 400, "action must be up or down.")
		return
	}
	ifx, err := reads.CheckIfIndex(ifIndex, false)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	host := t["host"].(string)
	out, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) {
		v := 1
		if action == "down" {
			v = 2
		}
		if err := r.SetVarbinds(reads.I(ifAdminOID+"."+strconv.Itoa(ifx), v)); err != nil {
			return nil, err
		}
		time.Sleep(1200 * time.Millisecond)
		return reads.M{"ifIndex": ifx, "action": action, "admin": r.GetInt(ifAdminOID + "." + strconv.Itoa(ifx)), "oper": r.GetInt(ifOperOID + "." + strconv.Itoa(ifx))}, nil
	})
	if err != nil {
		log.Printf("[port] Admin state change failed: %s %d %s", host, ifx, err.Error())
		fail(w, 502, err.Error())
		return
	}
	log.Printf("[port] Admin state changed: %s %d", host, ifx)
	writeJSON(w, 200, out)
}

const (
	pethAdminOID   = "1.3.6.1.2.1.105.1.1.1.3"
	configEqualOID = "1.3.6.1.4.1.9.6.1.101.1.13.0"
)

// wholeIndex is a body value Number() turns into a whole number of 0 or
// more, as its OID text; ok false where the OID would not be one.
func wholeIndex(v any) (string, bool) {
	n := reads.Number(v)
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n != math.Trunc(n) || n > 4294967295 {
		return "", false
	}
	return strconv.FormatInt(int64(n), 10), true
}

// POST /api/port/poe: a port's PoE on, off, or power-cycled (bounce). A
// bounce on a switch whose config was saved re-saves it afterwards. A group
// or port number that does not make an OID is refused.
func (s *Server) portPoe(w http.ResponseWriter, r *http.Request) {
	s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		port, has := b["port"]
		if !ok || !has {
			fail(w, 400, "target.host and port are required.")
			return
		}
		g := reads.Number(arg(b, "group"))
		if math.IsNaN(g) || g == 0 {
			g = 1
		}
		gs, okG := wholeIndex(g)
		ps, okP := wholeIndex(port)
		action := b["action"]
		bounce := action != "off" && action != "on"
		sess, err := snmpx.Open(snmpx.TargetFrom(t))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		rd := reads.New(sess, s.MIB)
		var wasSaved any
		if okG && okP {
			if v := rd.Int(configEqualOID); v != nil {
				wasSaved = *v == 1
			}
		}
		if !okG || !okP {
			sess.Close()
			fail(w, 400, "group and port must be whole numbers.")
			return
		}
		end := s.hold(b)
		defer end()
		defer sess.Close()
		host := t["host"].(string)
		oid := pethAdminOID + "." + gs + "." + ps
		log.Printf("[port] PoE action: %s %s %s", host, reads.String(port), reads.String(action))
		set := func(v int) error { return rd.SetVarbinds(reads.I(oid, v)) }
		switch {
		case action == "off":
			err = set(2)
		case action == "on":
			err = set(1)
		default:
			if err = set(2); err == nil {
				time.Sleep(3 * time.Second)
				err = set(1)
			}
		}
		var now *float64
		if err == nil {
			if now = rd.Int(oid); now == nil {
				err = reads.Fail("no value for " + oid)
			}
		}
		if err != nil {
			log.Printf("[port] PoE action failed: %s %s %s", host, reads.String(port), err.Error())
			fail(w, 502, err.Error())
			return
		}
		// A bounce ends where it started, but its two writes mark the
		// configuration unsaved: when it was saved before, it is saved again.
		// Turning the power off or on is a real change, left unsaved like any
		// other change from the app; and a config that was already unsaved
		// holds someone else's changes, which are not this action's to save.
		var restored any
		if bounce && wasSaved == true {
			if _, err := s.copier(t, -1).CopyConfig("running", "startup", 0, 0); err != nil {
				restored = false
				log.Printf("[port] Could not re-save after the power cycle: %s %s %s", host, reads.String(port), err.Error())
			} else {
				restored = true
				log.Printf("[port] Configuration re-saved after the power cycle: %s %s", host, reads.String(port))
			}
		}
		log.Printf("[port] PoE action complete: %s %s", host, reads.String(port))
		out := reads.M{"port": port, "adminEnable": *now, "enabled": *now == 1, "configRestored": restored}
		if _, ok := b["action"]; ok {
			out["action"] = action
		}
		writeJSON(w, 200, out)
	})(w, r)
}
