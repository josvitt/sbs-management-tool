package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// ---- the firmware routes of routes/maint.js, and the copies of routes/opc.js ----

const (
	minImageBytes = 1024 * 1024
	stageTTL      = 30 * time.Minute
	maxStaged     = 2
)

// maxImageBytes is SBS_MAX_IMAGE_BYTES, 128 MB: firmware for this family
// is 30 to 60 MB, and the cap only guards memory.
func maxImageBytes() int64 {
	if n, err := strconv.ParseInt(os.Getenv("SBS_MAX_IMAGE_BYTES"), 10, 64); err == nil && n > 0 {
		return n
	}
	return 128 * 1024 * 1024
}

type stagedImage struct {
	buf    []byte
	name   string
	sha256 string
	timer  *time.Timer
}

// staging holds the files the browser uploaded, the oldest first.
type staging struct {
	mu    sync.Mutex
	order []string
	m     map[string]*stagedImage
}

func (st *staging) drop(id string) {
	if s := st.m[id]; s != nil {
		s.timer.Stop()
		delete(st.m, id)
	}
	for i, x := range st.order {
		if x == id {
			st.order = append(st.order[:i], st.order[i+1:]...)
			break
		}
	}
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// stage takes a file the browser uploads.
func (st *staging) stage() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var buf []byte
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "application/octet-stream" {
			max := maxImageBytes()
			b, err := io.ReadAll(io.LimitReader(r.Body, max+1))
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			if int64(len(b)) > max {
				fail(w, 413, "request entity too large")
				return
			}
			buf = b
		}
		if len(buf) == 0 {
			fail(w, 400, "That file is empty.")
			return
		}
		name := r.URL.Query().Get("name")
		if name == "" {
			name = "image.bin"
		}
		name = unsafeFileChars.ReplaceAllString(name, "_")
		if len(name) > 120 {
			name = name[:120]
		}
		idb := make([]byte, 12)
		_, _ = rand.Read(idb)
		id := hex.EncodeToString(idb)
		sum := sha256.Sum256(buf)
		sha := hex.EncodeToString(sum[:])
		st.mu.Lock()
		for len(st.order) >= maxStaged {
			st.drop(st.order[0])
		}
		st.m[id] = &stagedImage{buf: buf, name: name, sha256: sha, timer: time.AfterFunc(stageTTL, func() {
			st.mu.Lock()
			st.drop(id)
			st.mu.Unlock()
		})}
		st.order = append(st.order, id)
		st.mu.Unlock()
		log.Printf("[maint] File staged: %s (%d bytes, sha256 %s)", name, len(buf), sha)
		writeJSON(w, 200, map[string]any{"ok": true, "id": id, "name": name, "bytes": len(buf), "sha256": sha})
	}
}

func (s *Server) firmwareRoutes() {
	st := &staging{m: map[string]*stagedImage{}}
	s.fileRoutes(st)
	// Copy a file on flash to this app over TFTP and return it.
	// Body: { target, flashFileName, tftpPort }
	s.mux.HandleFunc("POST /api/opc/fetch-flash", s.post(func(w http.ResponseWriter, b map[string]any) {
		end := s.hold(b)
		defer end()
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		name := reads.String(b["flashFileName"])
		if !reads.Truthy(b["flashFileName"]) {
			fail(w, 400, "flashFileName is required.")
			return
		}
		buf, out, err := s.copier(t, tftpPort(b)).FetchFlashFile(name, 0, 0)
		if err != nil {
			log.Printf("[opc] fetch-flash failed: %s %s", t["host"], err.Error())
			fail(w, 502, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "flashFileName": b["flashFileName"], "bytes": out["bytes"], "fileBase64": base64.StdEncoding.EncodeToString(buf)})
	}))
	// Export a stopped capture to a flash .pcap through rlCopyTable.
	// Body: { target, name, confirm }
	s.mux.HandleFunc("POST /api/copy/capture-to-flash", s.post(func(w http.ResponseWriter, b map[string]any) {
		end := s.hold(b)
		defer end()
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		if !reads.Truthy(b["name"]) {
			fail(w, 400, "name (capture name) is required.")
			return
		}
		if !reads.Truthy(b["confirm"]) {
			fail(w, 400, "Not confirmed.")
			return
		}
		// waitSeconds (1 to 600, default 600) caps how long the copy is waited for.
		wait := time.Duration(0)
		if n := reads.Number(b["waitSeconds"]); n >= 1 && n <= 600 {
			wait = time.Duration(n) * time.Second
		}
		writeJSON(w, 200, s.copier(t, -1).CopyCaptureToFlash(reads.String(b["name"]), "", 0, wait))
	}))
}
