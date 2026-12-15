package updater

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/appfiles"
	"github.com/josvitt/sbs-management-tool/go/internal/autostart"
)

// The start-up half of self-update (docs/UPDATE-PROTOCOL.md section 4): run by the starter before it starts the server, and
// again when the server exits 75. It finishes or undoes a swap, takes in a
// prepared release or goes back to the previous one, and counts the starts
// of a version not yet confirmed, going back after MaxUnconfirmedBoots.
//
// Every move is a rename inside the install folder, journalled first in
// updates/journal.json so a power cut part-way is undone at the next start.
// Only names a release ships are moved, never a protected one.

// MaxUnconfirmedBoots is how many starts a new version gets to be confirmed.
const MaxUnconfirmedBoots = 3

type move struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// rename is os.Rename; the tests make a move fail through it.
var rename = os.Rename

// renameRetry renames, retrying a few times: antivirus and the search
// indexer briefly hold files on Windows.
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 10; i++ {
		if err = rename(from, to); err == nil {
			return nil
		}
		if !retryable(err) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

func retryable(err error) bool {
	return errors.Is(err, os.ErrPermission) || isBusy(err)
}

// moveAll does a list of renames as one step: each journalled before it
// happens, all undone (newest first) if one fails.
func moveAll(p Paths, moves []move) error {
	done := []move{}
	save := func() error { return WriteJSON(p.Journal, map[string]any{"at": nowISO(), "done": done}) }
	for _, m := range moves {
		if !exists(m.From) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(m.To), 0o755); err != nil {
			undo(p, done)
			return err
		}
		done = append(done, m)
		if err := save(); err != nil {
			undo(p, done[:len(done)-1])
			return err
		}
		if err := renameRetry(m.From, m.To); err != nil {
			undo(p, done)
			return err
		}
	}
	Remove(p.Journal)
	return nil
}

// undo moves back what done moved, newest first; the journal stays when a
// move back fails, for a person to look at.
func undo(p Paths, done []move) {
	for i := len(done) - 1; i >= 0; i-- {
		m := done[i]
		if exists(m.To) && !exists(m.From) {
			if renameRetry(m.To, m.From) != nil {
				return
			}
		}
	}
	Remove(p.Journal)
}

func topNames(dir string) []string {
	out := []string{}
	es, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range es {
		if !IsProtected(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

func swapIn(p Paths, fromDir, parkDir string, leaving, arriving []string) error {
	moves := []move{}
	for _, n := range leaving {
		moves = append(moves, move{filepath.Join(p.App, n), filepath.Join(parkDir, n)})
	}
	for _, n := range arriving {
		moves = append(moves, move{filepath.Join(fromDir, n), filepath.Join(p.App, n)})
	}
	return moveAll(p, moves)
}

func strs(v any) []string {
	out := []string{}
	if l, ok := v.([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func install(p Paths, pending map[string]any, log func(string)) (map[string]any, error) {
	staged, version, from := str(pending["staged"]), str(pending["version"]), str(pending["from"])
	fromDir := filepath.Join(p.Dir, staged)
	if staged == "" || !exists(filepath.Join(fromDir, "package.json")) {
		return nil, errors.New("the prepared copy of " + version + " is missing")
	}
	arriving := topNames(fromDir)
	previous := ReadJSON(p.Manifest)
	seen := map[string]bool{}
	leaving := []string{}
	cands := append(append([]string{}, arriving...), strs(previous["names"])...)
	for _, n := range cands {
		if seen[n] {
			continue
		}
		seen[n] = true
		if !IsProtected(n) && exists(filepath.Join(p.App, n)) {
			leaving = append(leaving, n)
		}
	}
	// Only the version just before this one is kept to roll back to. The
	// older backup goes once this install is recorded, not before: a swap
	// that fails and is undone leaves updates/applied.json pointing at it.
	Remove(p.Failed)
	if from == "" {
		from = "previous"
	}
	parkDir := filepath.Join(p.Backup, from)
	Remove(parkDir)
	if err := swapIn(p, fromDir, parkDir, leaving, arriving); err != nil {
		return nil, err
	}
	rel, _ := filepath.Rel(p.Dir, parkDir)
	var prev any
	if previous != nil {
		prev = previous
	}
	if err := WriteJSON(p.Applied, map[string]any{
		"version": version, "from": pending["from"], "at": nowISO(),
		"backup": filepath.ToSlash(rel), "leaving": leaving, "arriving": arriving,
		"previousManifest": prev, "boots": 0, "confirmed": false,
	}); err != nil {
		return nil, err
	}
	if es, err := os.ReadDir(p.Backup); err == nil {
		for _, e := range es {
			if e.Name() != filepath.Base(parkDir) {
				Remove(filepath.Join(p.Backup, e.Name()))
			}
		}
	}
	if err := WriteJSON(p.Manifest, map[string]any{"version": version, "names": arriving}); err != nil {
		return nil, err
	}
	Remove(p.Staging)
	log("Installed " + version + " (was " + str(pending["from"]) + ")")
	repointAutostart(p.App, log)
	return map[string]any{"kind": "installed", "version": version, "from": pending["from"]}, nil
}

func rollback(p Paths, applied map[string]any, reason string, log func(string)) (map[string]any, error) {
	backup := str(applied["backup"])
	parkFrom := filepath.Join(p.Dir, filepath.FromSlash(backup))
	if backup == "" || !exists(parkFrom) {
		return nil, errors.New("the backup of " + str(applied["from"]) + " is missing")
	}
	version := str(applied["version"])
	failedDir := filepath.Join(p.Failed, version)
	leaving := []string{}
	for _, n := range strs(applied["arriving"]) {
		if !IsProtected(n) && exists(filepath.Join(p.App, n)) {
			leaving = append(leaving, n)
		}
	}
	if err := swapIn(p, parkFrom, failedDir, leaving, topNames(parkFrom)); err != nil {
		return nil, err
	}
	Remove(p.Applied)
	if pm, ok := applied["previousManifest"].(map[string]any); ok {
		_ = WriteJSON(p.Manifest, pm)
	} else {
		Remove(p.Manifest)
	}
	Remove(p.Backup)
	repointAutostart(p.App, log)
	log("Rolled back from " + version + " to " + str(applied["from"]) + ": " + reason)
	return map[string]any{"kind": "rolled-back", "version": applied["from"], "from": version, "message": reason}, nil
}

// StartUp is the update step at start: Restart when
// it changed the app's files, otherwise 0. A failure is written to
// updates/status.json for the Updates window and the version there carries
// on.
func StartUp(appDir string, log func(string)) int {
	p := PathsOf(appDir)
	if !exists(p.Dir) {
		return 0
	}
	status := func(s map[string]any) {
		out := map[string]any{"at": nowISO()}
		for k, v := range s {
			out[k] = v
		}
		_ = WriteJSON(p.Status, out)
	}

	// A swap the last run did not finish (power cut, killed process): undo it.
	if j := ReadJSON(p.Journal); j != nil {
		if l, ok := j["done"].([]any); ok {
			done := []move{}
			for _, x := range l {
				if m, ok := x.(map[string]any); ok {
					done = append(done, move{str(m["from"]), str(m["to"])})
				}
			}
			undo(p, done)
			Remove(p.Pending)
			if exists(p.Journal) {
				status(map[string]any{"kind": "install-failed", "message": "An update was interrupted part-way and could not be fully undone; see updates/journal.json."})
				return 0
			}
			status(map[string]any{"kind": "install-failed", "message": "An update was interrupted part-way and was undone."})
			log("Undid an interrupted update")
			return Restart
		}
	}

	if pending := ReadJSON(p.Pending); pending != nil {
		Remove(p.Pending)
		action := str(pending["action"])
		var out map[string]any
		var err error
		switch action {
		case "install":
			out, err = install(p, pending, log)
		case "rollback":
			applied := ReadJSON(p.Applied)
			if applied == nil {
				err = errors.New("there is no earlier version to go back to")
			} else {
				out, err = rollback(p, applied, "you asked to go back", log)
			}
		default:
			return 0
		}
		if err != nil {
			kind := "install-failed"
			if action == "rollback" {
				kind = "rollback-failed"
			}
			status(map[string]any{"kind": kind, "version": pending["version"], "message": err.Error()})
			log("Update step failed: " + err.Error())
			Remove(p.Staging)
			return 0
		}
		status(out)
		return Restart
	}

	if applied := ReadJSON(p.Applied); applied != nil && applied["confirmed"] != true {
		boots := 0
		if n, ok := applied["boots"].(float64); ok {
			boots = int(n)
		}
		boots++
		applied["boots"] = boots
		if boots > MaxUnconfirmedBoots {
			out, err := rollback(p, applied, "version "+str(applied["version"])+" did not stay running", log)
			if err != nil {
				status(map[string]any{"kind": "rollback-failed", "version": applied["version"], "message": err.Error()})
				return 0
			}
			status(out)
			return Restart
		}
		_ = WriteJSON(p.Applied, applied)
	}
	return 0
}

// Confirm marks the version on disk good in updates/applied.json when it is
// the one the last update installed and is not marked yet; true when it
// marked it.
func Confirm(appDir string, log func(string)) bool {
	p := PathsOf(appDir)
	a := ReadJSON(p.Applied)
	if a == nil || a["confirmed"] == true {
		return false
	}
	pkg := ReadJSON(filepath.Join(appDir, "package.json"))
	if pkg == nil || pkg["version"] == nil || pkg["version"] != a["version"] {
		return false
	}
	a["confirmed"] = true
	a["confirmedAt"] = nowISO()
	if WriteJSON(p.Applied, a) != nil {
		return false
	}
	log("Updated version " + str(a["version"]) + " is running normally (from " + str(a["from"]) + ")")
	return true
}

// repointAutostart points this user's sign-in start, when it is on, at the
// program of the version now on disk (bin\'s, else the single program).
func repointAutostart(app string, log func(string)) {
	prog := filepath.Join(app, "bin", ProgramName(runtime.GOOS, runtime.GOARCH))
	if !exists(prog) {
		prog = filepath.Join(app, appfiles.SingleName())
	}
	if exists(prog) && autostart.Repoint(app, prog) {
		log("The sign-in start now runs " + prog)
	}
}
