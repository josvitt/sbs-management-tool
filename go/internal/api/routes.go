package api

import (
	"context"
	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"log"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The read-only routes (api/openapi.json, test/parity).
func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/snmp/v3-options", s.v3Options)
	s.mux.HandleFunc("GET /api/mib/stats", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.MIB.Stats()) })
	s.mux.HandleFunc("POST /api/ping", s.post(s.ping))
	s.mux.HandleFunc("POST /api/snmp/get", s.post(s.snmpGet))
	s.mux.HandleFunc("POST /api/snmp/walk", s.post(s.snmpWalk))
	s.mux.HandleFunc("POST /api/snmp/set", s.snmpSet)
	s.mux.HandleFunc("POST /api/port/admin", s.post(s.portAdmin))
	s.mux.HandleFunc("POST /api/port/poe", s.portPoe)
	s.mux.HandleFunc("POST /api/aaa/radius", s.aaaWrite(true, false))
	s.mux.HandleFunc("POST /api/aaa/radius/delete", s.aaaWrite(true, true))
	s.mux.HandleFunc("POST /api/aaa/tacacs", s.aaaWrite(false, false))
	s.mux.HandleFunc("POST /api/aaa/tacacs/delete", s.aaaWrite(false, true))
	s.mux.HandleFunc("POST /api/maint/reboot", s.post(s.maintRoute("Reboot requested", s.expectReboot(scheduleReboot))))
	s.mux.HandleFunc("POST /api/maint/reboot/cancel", s.post(s.maintRoute("Scheduled reboot cancelled", s.unexpectReboot(cancelReboot))))
	s.mux.HandleFunc("POST /api/maint/next-boot", s.nextBoot)
	s.mux.HandleFunc("POST /api/flash/delete", s.post(s.flashDelete))
	s.mux.HandleFunc("POST /api/opc/configure", s.opcWrite("configure"))
	s.mux.HandleFunc("POST /api/opc/action", s.opcWrite("action"))
	s.mux.HandleFunc("POST /api/opc/delete", s.opcWrite("delete"))
	s.mux.HandleFunc("POST /api/syslog/remove", s.syslogRemove)
	s.readRoutes()
	s.moduleRoutes()
	s.writeRoutes()
	s.collectorRoutes()
	s.notificationRoutes()
	s.configRoutes()
	s.firmwareRoutes()
	s.streamRoutes()
	s.terminalRoutes()
	s.diagRoutes()
	s.stateRoutes()
	s.layoutRoutes()
	s.updateRoutes()
	s.clientLogRoute()
	s.mux.HandleFunc("POST /api/health", s.post(s.healthRoute))
}

type handler func(w http.ResponseWriter, b map[string]any)

// post reads the body and fills in saved credentials before the route.
func (s *Server) post(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, ok := body(w, r)
		if !ok {
			return
		}
		if !s.withCredentials(b, func(st int, m string) { fail(w, st, m) }) {
			return
		}
		log.Printf("[http] %s %s", r.Method, r.URL.Path)
		h(w, b)
	}
}

type choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func (s *Server) v3Options(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"auth": []choice{{"none", "None"}, {"md5", "MD5"}, {"sha", "SHA (SHA-1)"}, {"sha224", "SHA-224"},
			{"sha256", "SHA-256"}, {"sha384", "SHA-384"}, {"sha512", "SHA-512"}},
		"priv": []choice{{"none", "None"}, {"aes128", "AES-128"}, {"aes192", "AES-192"}, {"aes256", "AES-256"},
			{"aes192b", "AES-192 (Blumenthal key extension)"}, {"aes256b", "AES-256 (Blumenthal key extension)"}},
	})
}

func targetOf(b map[string]any) (map[string]any, bool) {
	t, ok := b["target"].(map[string]any)
	if !ok {
		return nil, false
	}
	h, _ := t["host"].(string)
	return t, h != ""
}

// withDeadline runs fn, or answers 504 when the switch takes longer than
// snmpResponder's 12 s.
func withDeadline(w http.ResponseWriter, fn func() (int, any)) {
	withDeadlineOf(w, readDeadline, fn)
}

// readDeadline is snmpResponder's 12 s. setDeadline is a SET's: the same,
// plus the time snmpx.Session.Set keeps resending a SET the switch refuses
// while its configuration database is locked (snmpx.LockedWait). Without
// that the page was told "did not reply in time" at 12 s while the SET was
// still being resent and could yet land (.253, 13 Dec 2026).
var (
	readDeadline = 12 * time.Second
	setDeadline  = readDeadline + snmpx.LockedWait
)

func withDeadlineOf(w http.ResponseWriter, d time.Duration, fn func() (int, any)) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	type res struct {
		st int
		v  any
	}
	ch := make(chan res, 1)
	go func() {
		// A panic here is on no request's own goroutine, so net/http would
		// not catch it and the whole app would end.
		defer func() {
			if e := recover(); e != nil {
				log.Printf("[server] A read failed: %v\n%s", e, debug.Stack())
				ch <- res{500, map[string]any{"error": "The app could not read the switch's answer."}}
			}
		}()
		st, v := fn()
		ch <- res{st, v}
	}()
	select {
	case x := <-ch:
		writeJSON(w, x.st, x.v)
	case <-ctx.Done():
		fail(w, 504, "The switch did not reply in time.")
	}
}

// POST /api/snmp/get: GET (or GETNEXT with next) of OIDs or MIB names.
func (s *Server) snmpGet(w http.ResponseWriter, b map[string]any) {
	t, ok := targetOf(b)
	list, _ := b["oids"].([]any)
	if !ok || len(list) == 0 {
		fail(w, 400, "target.host and a non-empty oids array are required.")
		return
	}
	oids := make([]string, len(list))
	for i, o := range list {
		str, _ := o.(string)
		resolved, err := s.MIB.Resolve(str)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		oids[i] = resolved
	}
	sess, err := snmpx.Open(snmpx.TargetFrom(t))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	next, _ := b["next"].(bool)
	withDeadline(w, func() (int, any) {
		defer sess.Close()
		var vbs []snmpx.Varbind
		if next {
			vbs, err = sess.GetNext(oids)
		} else {
			vbs, err = sess.Get(oids)
		}
		if err != nil {
			return 502, map[string]any{"error": err.Error()}
		}
		results := make([]snmpx.Described, len(vbs))
		for i, vb := range vbs {
			if vb.IsError() {
				results[i] = snmpx.Annotate(s.MIB, vb.OID, vb.ErrorText())
			} else {
				results[i] = snmpx.Describe(s.MIB, vb)
			}
		}
		return 200, map[string]any{"results": results}
	})
}

// POST /api/snmp/walk: one subtree.
func (s *Server) snmpWalk(w http.ResponseWriter, b map[string]any) {
	t, ok := targetOf(b)
	oid, _ := b["oid"].(string)
	if !ok || oid == "" {
		fail(w, 400, "target.host and oid are required.")
		return
	}
	base, err := s.MIB.Resolve(oid)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	sess, err := snmpx.Open(snmpx.TargetFrom(t))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	defer sess.Close()
	mode, _ := b["mode"].(string)
	rows, truncated, err := snmpx.Walk(sess, s.MIB, base, mode)
	if rows == nil {
		rows = []snmpx.Described{}
	}
	if err != nil {
		writeJSON(w, 502, map[string]any{"error": err.Error(), "results": rows})
		return
	}
	writeJSON(w, 200, map[string]any{"results": rows, "truncated": truncated})
}

// POST /api/ping: the probe with no plan. A
// session that cannot be built (a credential problem) is a 400.
func (s *Server) ping(w http.ResponseWriter, b map[string]any) {
	t, ok := targetOf(b)
	if !ok {
		fail(w, 400, "target.host is required.")
		return
	}
	p := collector.RunProbe(s.MIB, t, nil)
	if !p.Reachable && p.Ms == 0 && p.Error != "" {
		if b["explain"] == true {
			host, _ := t["host"].(string)
			writeJSON(w, 400, map[string]any{"error": p.Error, "reason": signInReason(host, t["version"], p.Error)})
			return
		}
		fail(w, 400, p.Error)
		return
	}
	out := p.JSON()
	// The add-switch form says why in words (signin_reason.go).
	if !p.Reachable && b["explain"] == true {
		host, _ := t["host"].(string)
		out["reason"] = signInReason(host, t["version"], p.Error)
	}
	writeJSON(w, 200, out)
}
