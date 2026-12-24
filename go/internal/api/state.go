package api

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/store"
	"github.com/josvitt/sbs-management-tool/go/internal/vault"
)

// ---- routes/state.js and credentials.js: the saved switches ----

// stripTarget is the target without its
// secrets, and which of them were there.
func stripTarget(t map[string]any, saved map[string]any) map[string]any {
	target := copyMap(t)
	delete(target, "ref")
	if present(target["community"]) {
		saved["community"] = true
	}
	delete(target, "community")
	if v3, ok := target["v3"].(map[string]any); ok {
		v3 = copyMap(v3)
		if present(v3["authKey"]) {
			saved["authKey"] = true
		}
		if present(v3["privKey"]) {
			saved["privKey"] = true
		}
		delete(v3, "authKey")
		delete(v3, "privKey")
		target["v3"] = v3
	}
	return target
}

// publicState is the saved state with every
// secret removed and a saved map in its place.
func publicState(doc map[string]any) map[string]any {
	list, ok := doc["switches"].([]any)
	if !ok {
		return doc
	}
	out := copyMap(doc)
	sws := make([]any, len(list))
	for i, x := range list {
		sw, ok := x.(map[string]any)
		if !ok {
			sws[i] = x
			continue
		}
		c := copyMap(sw)
		saved := map[string]any{}
		if t, ok := sw["target"].(map[string]any); ok {
			c["target"] = stripTarget(t, saved)
		}
		if ssh, ok := sw["ssh"].(map[string]any); ok {
			ssh = copyMap(ssh)
			if present(ssh["password"]) {
				saved["sshPassword"] = true
			}
			delete(ssh, "password")
			c["ssh"] = ssh
		}
		c["saved"] = saved
		sws[i] = c
	}
	out["switches"] = sws
	return out
}

// sshHost is the host an SSH entry connects to: its own host when that is
// a name, else its switch's. Saving a password and filling it in both read
// the host here, so the two cannot disagree about which host a password is
// bound to (a host of false or 0 once meant "the switch's" to one and the
// text "false" to the other).
func sshHost(ssh, target map[string]any) string {
	h, _ := ssh["host"].(string)
	if h = strings.ToLower(strings.TrimSpace(h)); h == "" && target != nil {
		h, _ = target["host"].(string)
		h = strings.ToLower(strings.TrimSpace(h))
	}
	return h
}

// sshKey is host:port:username of an SSH entry.
func sshKey(ssh, target map[string]any) string {
	host := sshHost(ssh, target)
	user := ""
	if reads.Truthy(ssh["username"]) {
		user = reads.String(ssh["username"])
	}
	port := reads.Number(ssh["port"])
	if math.IsNaN(port) || port == 0 {
		port = 22
	}
	return host + ":" + reads.String(port) + ":" + user
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// mergeForSave is the switches to store, with
// stored secrets kept where none was sent, and only for the address they
// were saved for.
func mergeForSave(incoming []any, stored *vault.State) []any {
	out := make([]any, len(incoming))
	for i, x := range incoming {
		sw, ok := x.(map[string]any)
		if !ok {
			out[i] = x
			continue
		}
		id, _ := sw["id"].(string)
		if !reads.Truthy(sw["id"]) {
			id = ""
		}
		t, _ := sw["target"].(map[string]any)
		prior := findSaved(stored, id, snmpKey(t))
		o := copyMap(sw)
		switch {
		case reads.Truthy(sw["id"]):
		case prior != nil && reads.Truthy(prior["id"]):
			o["id"] = prior["id"]
		default:
			o["id"] = newID()
		}
		delete(o, "saved")
		var priorT map[string]any
		if prior != nil {
			priorT, _ = prior["target"].(map[string]any)
		}
		if t != nil {
			nt := copyMap(t)
			delete(nt, "ref")
			if priorT != nil && snmpKey(priorT) == snmpKey(nt) {
				nt = fillTarget(nt, priorT)
			}
			o["target"] = nt
		}
		if ssh, ok := o["ssh"].(map[string]any); ok && prior != nil {
			if pssh, ok := prior["ssh"].(map[string]any); ok && !present(ssh["password"]) && present(pssh["password"]) &&
				sshKey(ssh, t) == sshKey(pssh, priorT) {
				ssh = copyMap(ssh)
				ssh["password"] = pssh["password"]
				o["ssh"] = ssh
			}
		}
		out[i] = o
	}
	return out
}

// mergeSwitches is the stored switches with the changed ones put in their
// place (or added at the end) and the removed ones (an id or an snmpKey)
// left out. The rest stay as stored.
func mergeSwitches(stored, changed, removed []any) []any {
	idOf := func(x any) (string, string) {
		sw, _ := x.(map[string]any)
		id, _ := sw["id"].(string)
		t, _ := sw["target"].(map[string]any)
		return id, snmpKey(t)
	}
	gone := map[string]bool{}
	for _, x := range removed {
		if s, ok := x.(string); ok && s != "" {
			gone[s] = true
		}
	}
	out := make([]any, 0, len(stored)+len(changed))
	placed := make([]bool, len(changed))
next:
	for _, x := range stored {
		id, key := idOf(x)
		if gone[id] || gone[key] {
			continue
		}
		for i, c := range changed {
			cid, ckey := idOf(c)
			if (id != "" && id == cid) || (key != "" && key == ckey) {
				if !placed[i] {
					placed[i] = true
					out = append(out, c)
				}
				continue next
			}
		}
		out = append(out, x)
	}
	for i, c := range changed {
		if !placed[i] {
			out = append(out, c)
		}
	}
	return out
}

// keepable is the switches worth saving: each needs an SNMP target with a
// host, and a switch (snmpKey) is saved once, the first time it is listed.
// A tab that never got SNMP details is not a switch to bring back, and a
// second entry for one switch would come back as a second tab for it.
func keepable(list []any) []any {
	out := make([]any, 0, len(list))
	seen := map[string]bool{}
	for _, x := range list {
		sw, ok := x.(map[string]any)
		if !ok {
			continue
		}
		t, _ := sw["target"].(map[string]any)
		k := snmpKey(t)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, sw)
	}
	return out
}

// keepableSwitches is keepable for the vault's typed list: the collector
// polls the same switches, with the same entry for each, that the page
// restores.
func keepableSwitches(list []map[string]any) []map[string]any {
	in := make([]any, len(list))
	for i, sw := range list {
		in[i] = sw
	}
	out := []map[string]any{}
	for _, x := range keepable(in) {
		out = append(out, x.(map[string]any))
	}
	return out
}

func nowISO() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func (s *Server) stateRoutes() {
	// One save at a time: a merge reads the stored list and writes it back.
	var saving sync.Mutex
	// The switches you had open, and what it takes to reach them; never the
	// secrets themselves.
	s.mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		st, bad := s.Vault.Load()
		var state any
		if st != nil && !bad {
			// A list saved before keepable existed may still hold a tab with
			// no SNMP details or a second entry for one switch: not served.
			doc := st.Doc
			if list, ok := doc["switches"].([]any); ok {
				doc = copyMap(doc)
				doc["switches"] = keepable(list)
			}
			state = publicState(doc)
		}
		writeJSON(w, 200, map[string]any{"state": state, "unreadable": bad, "storage": s.Vault.Describe()})
	})
	// With merge, switches holds only those that changed, removed names the
	// ones to forget, and every other saved switch stays: two windows open on
	// the app do not undo each other. Without it the list replaces the saved
	// one.
	s.mux.HandleFunc("PUT /api/state", func(w http.ResponseWriter, r *http.Request) {
		b, ok := body(w, r)
		if !ok {
			return
		}
		list, ok := b["switches"].([]any)
		if !ok {
			fail(w, 400, "switches must be an array.")
			return
		}
		saving.Lock()
		defer saving.Unlock()
		stored, bad := s.Vault.Load()
		if bad {
			stored = nil
		}
		next := mergeForSave(keepable(list), stored)
		ids := make([]any, len(next))
		for i, x := range next {
			ids[i] = x.(map[string]any)["id"]
		}
		if b["merge"] == true {
			var have []any
			if stored != nil {
				have, _ = stored.Doc["switches"].([]any)
			}
			removed, _ := b["removed"].([]any)
			next = keepable(mergeSwitches(have, next, removed))
		}
		active := b["activeId"]
		if !reads.Truthy(active) {
			active = nil
		}
		saved := s.Vault.Save(map[string]any{"switches": next, "activeId": active, "savedAt": nowISO()})
		// The collector polls whatever is saved; it picks up an add or a
		// removal at once rather than at the next cycle.
		if s.Collector != nil {
			s.Collector.Reload()
		}
		writeJSON(w, 200, map[string]any{"saved": saved, "ids": ids, "storage": s.Vault.Describe()})
	})
	s.mux.HandleFunc("DELETE /api/state", func(w http.ResponseWriter, r *http.Request) {
		s.Vault.Clear()
		writeJSON(w, 200, map[string]any{"cleared": true})
	})
}

// ---- per-switch dashboard layouts (layouts.json) ----

type layouts struct {
	mu   sync.Mutex
	file string
	all  map[string]any
}

func (l *layouts) load() map[string]any {
	if l.all != nil {
		return l.all
	}
	l.all = map[string]any{}
	if raw, err := os.ReadFile(l.file); err == nil {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			// Moved aside, not overwritten by the next save, as state.enc is:
			// the other switches' layouts can still be got back from it.
			kept := l.file + ".unreadable-" + strings.NewReplacer(":", "-", ".", "-").Replace(nowISO())
			if os.Rename(l.file, kept) == nil {
				log.Printf("[layout] Kept the unreadable layouts.json instead of overwriting it: %s", kept)
			} else {
				log.Printf("[layout] layouts.json is unreadable: %s", err.Error())
			}
		} else if m != nil {
			l.all = m
		}
	}
	return l.all
}

func (l *layouts) save() {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(l.all)
	if err == nil {
		err = store.WriteFileAtomic(l.file, bytes.TrimRight(buf.Bytes(), "\n"), 0)
	}
	if err != nil {
		log.Printf("[layout] Could not write layouts.json: %s", err.Error())
	}
}

func (s *Server) layoutRoutes() {
	// In the install folder beside state.enc.
	l := &layouts{file: filepath.Join(s.AppDir, "layouts.json")}

	s.mux.HandleFunc("GET /api/layout/{host}", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		v := l.load()[r.PathValue("host")]
		l.mu.Unlock()
		writeJSON(w, 200, map[string]any{"layout": v})
	})
	s.mux.HandleFunc("PUT /api/layout/{host}", func(w http.ResponseWriter, r *http.Request) {
		b, ok := body(w, r)
		if !ok {
			return
		}
		panels, ok := b["panels"].([]any)
		if !ok {
			fail(w, 400, "panels array required")
			return
		}
		refresh := b["refresh"]
		if !reads.Truthy(refresh) {
			refresh = map[string]any{}
		}
		var console any
		if c, ok := b["console"].(map[string]any); ok && reads.Truthy(c["path"]) {
			baud := reads.Number(c["baudRate"])
			if math.IsNaN(baud) || baud == 0 {
				baud = 115200
			}
			console = map[string]any{"path": reads.String(c["path"]), "baudRate": baud}
		}
		l.mu.Lock()
		l.load()[r.PathValue("host")] = map[string]any{"panels": panels, "refresh": refresh, "console": console, "savedAt": nowISO()}
		l.save()
		l.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	s.mux.HandleFunc("DELETE /api/layout/{host}", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		delete(l.load(), r.PathValue("host"))
		l.save()
		l.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
