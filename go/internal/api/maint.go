package api

import (
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// ---- reboot and the next boot image (routes/maint.js, switch-maint.js) ----

const (
	rebootDelayOID = "1.3.6.1.4.1.9.6.1.101.1.10.0" // rlRebootDelay (TimeTicks)
	rndActionOID   = "1.3.6.1.4.1.9.6.1.101.1.2.0"  // rndAction
	noReboot       = 4294967295
	activeImageT   = "1.3.6.1.4.1.9.6.1.101.2.13.1.1"
)

var timedOut = regexp.MustCompile(`(?i)timed? ?out`)

// maintRoute is a routes/maint.js write: needTarget's 400, the write hold,
// one session, { ok: true, ...result } or 502 with the error.
func (s *Server) maintRoute(what string, fn func(b map[string]any, r *reads.R) (reads.M, error)) handler {
	return func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		end := s.hold(b)
		defer end()
		out, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) { return fn(b, r) })
		host := t["host"].(string)
		if err != nil {
			log.Printf("[maint] %s failed: %s %s", what, host, err.Error())
			fail(w, 502, err.Error())
			return
		}
		log.Printf("[maint] %s: %s", what, host)
		res := reads.M{"ok": true}
		for k, v := range out {
			res[k] = v
		}
		writeJSON(w, 200, res)
	}
}

// scheduleReboot: rlRebootDelay in seconds (at least 2), or for "now" on a
// switch that refuses it, rndAction reset, whose answer may never come.
func scheduleReboot(b map[string]any, r *reads.R) (reads.M, error) {
	n := reads.Number(arg(b, "seconds"))
	if math.IsNaN(n) {
		n = 0
	}
	secs := math.Max(0, math.Floor(n))
	if secs > 24*3600 {
		return nil, reads.Fail("A reboot can be scheduled at most 24 hours ahead.")
	}
	ticks := math.Max(secs, 2) * 100
	err := r.SetVarbinds(snmpx.SetVB{OID: rebootDelayOID, Type: 67, Value: int64(ticks)})
	if err == nil {
		return reads.M{"via": "rlRebootDelay", "inSeconds": ticks / 100}, nil
	}
	if secs > 0 {
		return nil, err
	}
	log.Printf("[maint] rlRebootDelay refused; rebooting with rndAction reset: %s", err.Error())
	if e2 := r.SetVarbinds(reads.I(rndActionOID, 1)); e2 != nil && !timedOut.MatchString(e2.Error()) {
		return nil, e2
	}
	return reads.M{"via": "rndAction", "inSeconds": 0}, nil
}

// cancelReboot sets rlRebootDelay to "none" and checks it took.
func cancelReboot(_ map[string]any, r *reads.R) (reads.M, error) {
	if err := r.SetVarbinds(snmpx.SetVB{OID: rebootDelayOID, Type: 67, Value: int64(noReboot)}); err != nil {
		return nil, err
	}
	vbs, err := r.GetChunk([]string{rebootDelayOID})
	if err != nil {
		return nil, err
	}
	if len(vbs) > 0 && !vbs[0].IsErr() {
		if v := reads.Number(vbs[0].Value); v != noReboot {
			return nil, reads.Fail("The switch still reports a reboot in " + reads.NumStr(math.Floor(v/100+0.5)) + " s.")
		}
	}
	return reads.M{"cancelled": true}, nil
}

// setNextBoot: the image a unit boots next.
func setNextBoot(b map[string]any, r *reads.R) (reads.M, error) {
	image := b["image"]
	v := 0
	switch image {
	case "image1":
		v = 1
	case "image2":
		v = 2
	default:
		return nil, reads.Fail("image must be image1 or image2.")
	}
	u := reads.Number(arg(b, "unit"))
	if math.IsNaN(u) || u == 0 {
		u = 1
	}
	if err := r.SetVarbinds(reads.I(activeImageT+".3."+strconv.FormatInt(int64(u), 10), v)); err != nil {
		return nil, err
	}
	return reads.M{"unit": u, "nextBoot": image}, nil
}

// nextBoot is POST /api/maint/next-boot; a unit number that makes no OID
// goes to Node as it came.
func (s *Server) nextBoot(w http.ResponseWriter, r *http.Request) {
	s.post(func(w http.ResponseWriter, b map[string]any) {
		u := reads.Number(arg(b, "unit"))
		if _, ok := wholeIndex(u); !ok && !math.IsNaN(u) {
			if _, has := targetOf(b); has {
				raw, _ := b[rawBodyKey].([]byte)
				if !s.handOn(w, r, raw) {
					fail(w, 400, "This unit number needs the Node server, which is not running.")
				}
				return
			}
		}
		s.maintRoute("Next boot image set", setNextBoot)(w, b)
	})(w, r)
}

// flashDelete is POST /api/flash/delete (routes/flash.js): rlFileRowStatus
// destroy, indexed by the file name's bytes (latin1, as Node's Buffer).
func (s *Server) flashDelete(w http.ResponseWriter, b map[string]any) {
	t, ok := targetOf(b)
	if !ok {
		fail(w, 400, "target.host is required.")
		return
	}
	if !reads.Truthy(b["fileName"]) {
		fail(w, 400, "fileName is required.")
		return
	}
	end := s.hold(b)
	defer end()
	units := utf16.Encode([]rune(reads.String(b["fileName"])))
	parts := make([]string, len(units))
	for i, u := range units {
		parts[i] = strconv.Itoa(int(u & 0xff))
	}
	oid := "1.3.6.1.4.1.9.6.1.101.96.2.1.6." + strings.Join(parts, ".")
	host := t["host"].(string)
	_, err := s.withWriteSession(t, func(r *reads.R) (reads.M, error) { return nil, r.SetVarbinds(reads.I(oid, 6)) })
	if err != nil {
		log.Printf("[flash] delete failed: %s %s", host, err.Error())
		fail(w, 502, err.Error())
		return
	}
	log.Printf("[flash] file deleted: %s %s", host, reads.String(b["fileName"]))
	writeJSON(w, 200, reads.M{"ok": true, "fileName": b["fileName"]})
}
