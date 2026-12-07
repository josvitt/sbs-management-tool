package api

import (
	"github.com/josvitt/sbs-management-tool/go/internal/service"
	"net/http"
	"os"

	"github.com/josvitt/sbs-management-tool/go/internal/updater"
)

// ---- routes/update.js: the Updates window (internal/updater) ----

// updateRoutes makes the updater and its routes. A prepared update or a
// rollback ends the server with exit code 75 (Restart), which the launcher
// takes as "run the update step, then start me again".
func (s *Server) updateRoutes() {
	s.restart = make(chan int, 1)
	s.Updater = updater.New(updater.Deps{
		AppDir: s.AppDir,
		Node:   os.Getenv("SBS_NODE"),
		// Under the launcher, the launcher marks an updated version good.
		ConfirmHere: os.Getenv("SBS_LAUNCHED") != "1",
		Restart: func() {
			select {
			case s.restart <- updater.Restart:
			default:
			}
		},
	})
	s.mux.HandleFunc("GET /api/update/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, s.updateStatus())
	})
	s.mux.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Updater.Check()
		if err != nil {
			fail(w, 409, err.Error())
			return
		}
		writeJSON(w, 200, out)
	})
	// Answers at once with the status: the download, preparation and
	// restart go on in the background and show in the status (progress).
	s.mux.HandleFunc("POST /api/update/install", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Updater.Install()
		if err != nil {
			fail(w, 409, err.Error())
			return
		}
		writeJSON(w, 200, out)
	})
	s.mux.HandleFunc("POST /api/update/rollback", func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Updater.RequestRollback()
		if err != nil {
			fail(w, 409, err.Error())
			return
		}
		writeJSON(w, 200, out)
	})
	s.mux.HandleFunc("POST /api/update/settings", func(w http.ResponseWriter, r *http.Request) {
		b, ok := body(w, r)
		if !ok {
			return
		}
		if _, err := s.Updater.SaveSettings(b); err != nil {
			fail(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, s.updateStatus())
	})
}

// StartUpdater runs the daily check (it never installs on its own) and,
// after an update, finishes the run the restart ended.
func (s *Server) StartUpdater() { s.Updater.Start() }

// RestartRequested delivers 75 when an update is prepared or a rollback
// asked for: the server then stops and exits with it.
func (s *Server) RestartRequested() <-chan int { return s.restart }

// updateStatus is the updater's status and whether this folder still runs
// under node-windows' service, which needs Node: the Updates window then
// asks for install-service.bat to be run once.
func (s *Server) updateStatus() map[string]any {
	st := s.Updater.Status()
	st["serviceReinstall"] = service.NeedsReinstall(s.AppDir)
	return st
}
