package api

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The pilot's routes: read-only ones, each answering as the Node route of
// the same name does (api/openapi.json, test/parity).
func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/snmp/v3-options", s.v3Options)
	s.mux.HandleFunc("GET /api/mib/stats", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.MIB.Stats()) })
	s.mux.HandleFunc("POST /api/ping", s.post(s.ping))
	s.mux.HandleFunc("POST /api/snmp/get", s.post(s.snmpGet))
	s.mux.HandleFunc("POST /api/snmp/walk", s.post(s.snmpWalk))
	s.readRoutes()
	s.moduleRoutes()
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
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	type res struct {
		st int
		v  any
	}
	ch := make(chan res, 1)
	go func() { st, v := fn(); ch <- res{st, v} }()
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

// The reachability probe (collection.js probeSwitch, no plan).
var probeOIDs = []string{"1.3.6.1.2.1.1.3.0", "1.3.6.1.4.1.9.6.1.101.1.9.0", "1.3.6.1.2.1.105.1.3.1.1.4.1",
	"1.3.6.1.4.1.9.6.1.101.1.13.0", "1.3.6.1.4.1.9.6.1.101.203.2.0"}

// POST /api/ping
func (s *Server) ping(w http.ResponseWriter, b map[string]any) {
	t, ok := targetOf(b)
	if !ok {
		fail(w, 400, "target.host is required.")
		return
	}
	tg := copyMap(t)
	tg["timeout"], tg["retries"] = 2500.0, 1.0
	started := time.Now()
	sess, err := snmpx.Open(snmpx.TargetFrom(tg))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	defer sess.Close()
	vbs, err := sess.Get(probeOIDs)
	ms := time.Since(started).Milliseconds()
	if err != nil {
		writeJSON(w, 200, map[string]any{"reachable": false, "error": err.Error(), "ms": ms})
		return
	}
	num := func(i int) any {
		if i >= len(vbs) || vbs[i].IsError() {
			return nil
		}
		switch x := vbs[i].Value.(type) {
		case int64:
			return x
		case uint64:
			return x
		}
		return nil
	}
	uptime := num(0)
	if uptime == nil {
		writeJSON(w, 200, map[string]any{"reachable": false, "error": "no answer", "ms": ms})
		return
	}
	var saved any
	if n := num(3); n != nil {
		saved = n == any(int64(1)) || n == any(uint64(1))
	}
	writeJSON(w, 200, map[string]any{"reachable": true, "ms": ms, "uptime": uptime, "cpu": num(1), "poeW": num(2),
		"configSaved": saved, "cpuPps": num(4)})
}
