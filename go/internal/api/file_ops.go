package api

import (
	"log"
	"net/http"
	"strconv"

	"github.com/josvitt/sbs-management-tool/go/internal/cfgcopy"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// fileRoutes are the copies of the switch's Firmware Operations and File
// Operations pages (cfgcopy.CopyFile).
func (s *Server) fileRoutes(st *staging) {
	// What the two pages offer, as the switch's own do.
	s.mux.HandleFunc("GET /api/files/options", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{
			"files": cfgcopy.FileKinds, "methods": cfgcopy.CopyMethods, "sensitive": cfgcopy.Sensitive,
			"operations": cfgcopy.FileOperations, "firmware": cfgcopy.FirmwareOperations,
		})
	})
	// Hold a file the browser uploaded, an image or any other, until it is
	// copied or half an hour passes. The body is the raw file; ?name= is its
	// name.
	s.mux.HandleFunc("POST /api/files/stage", st.stage())
	// Make one copy. Body: { target, op, file, method, to, name, server:
	// { address, by, version, ifIndex }, login: { user, password }, sensitive,
	// id, unit }. id is a staged upload. Without login, an SCP server is
	// signed in to with the switch's own SSH client credentials; with it, the
	// login is used for this copy alone, not kept or logged. A backup to this
	// computer answers with the file itself: an image is about 65 MB.
	s.mux.HandleFunc("POST /api/files/copy", s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		str := func(m map[string]any, k string) string { v, _ := m[k].(string); return v }
		q := cfgcopy.CopyRequest{Op: str(b, "op"), File: str(b, "file"), Method: str(b, "method"), To: str(b, "to"), Name: str(b, "name"),
			Sensitive: str(b, "sensitive"), Unit: int(reads.Number(b["unit"])), OwnLogin: true}
		if q.Method == "tftp" || q.Method == "scp" {
			server, _ := b["server"].(map[string]any)
			var err error
			if q.HostKind, q.HostAddr, err = reads.HostFrom(server); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		if l, ok := b["login"].(map[string]any); ok {
			q.User, q.Password, q.OwnLogin = str(l, "user"), str(l, "password"), false
		}
		id := ""
		if q.Op == "update" && q.Method == "app" {
			id = str(b, "id")
			st.mu.Lock()
			f := st.m[id]
			st.mu.Unlock()
			if f == nil {
				fail(w, 404, "That upload has expired. Choose the file again.")
				return
			}
			if q.File == "image" && len(f.buf) < minImageBytes {
				fail(w, 400, "That file is too small to be a firmware image.")
				return
			}
			q.Buffer, q.FileName = f.buf, f.name
		}
		if err := q.Check(); err != nil {
			fail(w, 400, err.Error())
			return
		}
		end := s.hold(b)
		defer end()
		out, err := s.copier(t, tftpPort(nil)).CopyFile(q)
		if err != nil {
			log.Printf("[copy] %s of %s failed: %s %s", q.Op, q.File, t["host"], err.Error())
			fail(w, 502, err.Error())
			return
		}
		if s.Collector != nil && (q.Op == "update" && q.File == "running" || q.Op == "duplicate" && q.To == "running") {
			s.Collector.NoteChange(t["host"].(string), nil)
		}
		if id != "" {
			st.mu.Lock()
			st.drop(id)
			st.mu.Unlock()
		}
		if q.Op == "backup" && q.Method == "app" {
			h := w.Header()
			h.Set("Content-Type", "application/octet-stream")
			h.Set("Content-Length", strconv.Itoa(len(out.File)))
			h.Set("Cache-Control", "no-store")
			_, _ = w.Write(out.File)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "result": out.Info})
	}))
}
