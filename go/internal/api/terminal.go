package api

import (
	"log"
	"net/http"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/sshhost"
	"github.com/josvitt/sbs-management-tool/go/internal/terminal"
)

// ---- routes/terminal.js: SSH and console terminals, and their routes ----
//
// The WebSocket (any upgrade request) carries one terminal session per
// browser tab (go/internal/terminal). The request guard has run on it
// already in ServeHTTP.

// resolveSsh is credentials.js resolveSsh: a connect without a password
// takes the saved switch's, when the host, port and user name match.
func (s *Server) resolveSsh(msg map[string]any) map[string]any {
	if present(msg["password"]) {
		return msg
	}
	st, unreadable := s.Vault.Load()
	if st == nil || unreadable {
		return msg
	}
	host := strings.ToLower(strings.TrimSpace(reads.String(msg["host"])))
	port := numOr(msg["port"], 22)
	user := reads.String(msg["username"])
	match := func(sw map[string]any) bool {
		ssh, _ := sw["ssh"].(map[string]any)
		if ssh == nil || !present(ssh["password"]) || reads.String(ssh["username"]) != user {
			return false
		}
		h := ssh["host"]
		if !present(h) {
			if t, ok := sw["target"].(map[string]any); ok {
				h = t["host"]
			}
		}
		return strings.ToLower(strings.TrimSpace(reads.String(h))) == host && numOr(ssh["port"], 22) == port
	}
	var hit map[string]any
	if ref := msg["ref"]; present(ref) {
		for _, sw := range st.Switches {
			if sw != nil && sw["id"] == ref && match(sw) {
				hit = sw
				break
			}
		}
	}
	if hit == nil {
		for _, sw := range st.Switches {
			if sw != nil && match(sw) {
				hit = sw
				break
			}
		}
	}
	if hit == nil {
		return msg
	}
	out := copyMap(msg)
	out["password"] = hit["ssh"].(map[string]any)["password"]
	return out
}

func (s *Server) terminalRoutes() {
	s.Terminals = terminal.NewHub(sshhost.File(s.AppDir))
	s.Terminals.Resolve = s.resolveSsh

	// "Trust the new key": the explicit step after the page showed the user
	// the old and new fingerprints.
	s.mux.HandleFunc("POST /api/ssh/trust-key", s.post(func(w http.ResponseWriter, b map[string]any) {
		if !reads.Truthy(b["host"]) {
			fail(w, 400, "host is required.")
			return
		}
		host := reads.String(b["host"])
		port := int(numOr(b["port"], 22))
		fp := reads.String(b["fingerprint"])
		if err := sshhost.Trust(sshhost.File(s.AppDir), host, port, fp); err != nil {
			fail(w, 400, err.Error())
			return
		}
		log.Printf("[ssh] New SSH host key trusted by the user: %s port %d, %s", host, port, fp)
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	s.mux.HandleFunc("GET /api/serial/ports", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"baudRates": terminal.BaudRates}
		for k, v := range terminal.ListPorts() {
			out[k] = v
		}
		writeJSON(w, 200, out)
	})
	s.mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.Terminals.Sessions())
	})
}
