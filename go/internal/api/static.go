package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
	"github.com/josvitt/sbs-management-tool/go/internal/applog"
)

// ---- web.js: the page and its files, compressed ----
//
// The files under public/ as express.static serves them (index.html for a
// folder, a weak ETag of size and time, dotfiles ignored), and the text
// files compressed once and kept: gzip at once, Brotli built in the
// background and used from then on, each with its own ETag and
// Cache-Control: no-cache, so a reload is a handful of 304s.

var compressible = regexp.MustCompile(`(?i)\.(json|js|css|html|svg|map)$`)
var takesBrRe = regexp.MustCompile(`\bbr\b`)
var takesGzipRe = regexp.MustCompile(`\bgzip\b`)

type asset struct {
	typ, etag  string
	gzip, br   []byte
	brBuilding bool
}

type staticFiles struct {
	root  fs.FS // the app's files (appfiles.FS); the page is public/ in it
	mu    sync.Mutex
	cache map[string]*asset
}

func newStatic(root fs.FS) *staticFiles {
	return &staticFiles{root: root, cache: map[string]*asset{}}
}

// typeOf is express.static.mime.lookup: the type by extension.
func typeOf(file string) string {
	switch strings.ToLower(path.Ext(file)) {
	case ".js":
		return "application/javascript"
	case ".json", ".map":
		return "application/json"
	case ".html":
		return "text/html"
	case ".css":
		return "text/css"
	case ".svg":
		return "image/svg+xml"
	}
	if t := mime.TypeByExtension(path.Ext(file)); t != "" {
		return strings.Split(t, ";")[0]
	}
	return "application/octet-stream"
}

// withCharset is send's Content-Type: text types with charset=UTF-8.
func withCharset(t string) string {
	if strings.HasPrefix(t, "text/") || t == "application/javascript" || t == "application/json" {
		return t + "; charset=UTF-8"
	}
	return t
}

// resolve maps a URL path to a file under public/, or "" (a dotfile,
// which express.static ignores). path.Clean of a rooted path never leaves
// the root.
func (sf *staticFiles) resolve(urlPath string) string {
	clean := path.Clean("/" + urlPath)
	for _, part := range strings.Split(clean, "/") {
		if strings.HasPrefix(part, ".") {
			return ""
		}
	}
	return strings.TrimSuffix("public"+clean, "/")
}

// serve answers r from public/ and says whether it did.
func (sf *staticFiles) serve(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	file := sf.resolve(r.URL.Path)
	if file == "" {
		return false
	}
	st, err := fs.Stat(sf.root, file)
	if err != nil {
		return false
	}
	if st.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			// express.static redirects a folder to its name with a slash.
			loc := r.URL.Path + "/"
			if r.URL.RawQuery != "" {
				loc += "?" + r.URL.RawQuery
			}
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			w.Header().Set("Location", loc)
			w.WriteHeader(http.StatusMovedPermanently)
			fmt.Fprintf(w, "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<title>Redirecting</title>\n</head>\n<body>\n<pre>Redirecting to %s</pre>\n</body>\n</html>\n", html.EscapeString(loc))
			return true
		}
		file = file + "/index.html"
		if st, err = fs.Stat(sf.root, file); err != nil || st.IsDir() {
			return false
		}
	}
	if compressible.MatchString(file) && sf.compressed(w, r, file) {
		return true
	}
	f, err := sf.root.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		return false
	}
	h := w.Header()
	h.Set("Cache-Control", "public, max-age=0")
	h.Set("ETag", fmt.Sprintf(`W/"%x-%x"`, st.Size(), st.ModTime().UnixMilli()))
	h.Set("Content-Type", withCharset(typeOf(file)))
	h.Set("Accept-Ranges", "bytes")
	http.ServeContent(w, r, file, st.ModTime(), rs)
	return true
}

// compressed is web.js's asset compression: false when the browser takes
// neither encoding (the plain file is served instead).
func (sf *staticFiles) compressed(w http.ResponseWriter, r *http.Request, file string) bool {
	accepts := r.Header.Get("Accept-Encoding")
	takesBr, takesGzip := takesBrRe.MatchString(accepts), takesGzipRe.MatchString(accepts)
	if !takesBr && !takesGzip {
		return false
	}
	sf.mu.Lock()
	a := sf.cache[file]
	sf.mu.Unlock()
	if a == nil {
		raw, err := fs.ReadFile(sf.root, file)
		if err != nil {
			return false
		}
		var gz bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&gz, 6)
		_, _ = zw.Write(raw)
		_ = zw.Close()
		sum := sha1.Sum(raw)
		a = &asset{typ: typeOf(file), gzip: gz.Bytes(), etag: `"` + base64.StdEncoding.EncodeToString(sum[:])[:22] + `"`}
		sf.mu.Lock()
		if c := sf.cache[file]; c != nil {
			a = c
		} else {
			sf.cache[file] = a
			saved := 0
			if len(raw) > 0 {
				saved = int(100 - float64(100*gz.Len())/float64(len(raw)) + 0.5)
			}
			log.Printf("[http] Compressed asset %s: %d to %d bytes, %d%% saved", r.URL.Path, len(raw), gz.Len(), saved)
		}
		if a.br == nil && !a.brBuilding {
			a.brBuilding = true
			go func(a *asset, raw []byte) {
				var b bytes.Buffer
				bw := brotli.NewWriterLevel(&b, 11)
				_, err := bw.Write(raw)
				if err == nil {
					err = bw.Close()
				}
				sf.mu.Lock()
				defer sf.mu.Unlock()
				a.brBuilding = false
				if err != nil {
					log.Printf("[http] Brotli compression failed; serving gzip: %s", err.Error())
					return
				}
				a.br = b.Bytes()
			}(a, raw)
		}
		sf.mu.Unlock()
	}
	sf.mu.Lock()
	br, gzBody, typ, etag := a.br, a.gzip, a.typ, a.etag
	sf.mu.Unlock()
	useBr := takesBr && br != nil
	if !useBr && !takesGzip {
		return false
	}
	body, enc := gzBody, "gzip"
	if useBr {
		body, enc = br, "br"
		etag = strings.TrimSuffix(etag, `"`) + `-br"`
	}
	h := w.Header()
	h.Set("Content-Encoding", enc)
	// res.set adds the charset to a text type, as send does.
	h.Set("Content-Type", withCharset(typ))
	h.Set("Vary", "Accept-Encoding")
	h.Set("ETag", etag)
	h.Set("Cache-Control", "no-cache")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return true
	}
	h.Set("Content-Length", fmt.Sprint(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return true
}

// notFound is Express's final 404.
func notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	fmt.Fprintf(w, "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n<title>Error</title>\n</head>\n<body>\n<pre>Cannot %s %s</pre>\n</body>\n</html>\n",
		html.EscapeString(r.Method), html.EscapeString(r.URL.Path))
}

// ---- web.js: API answers of 8 KB or more gzipped for a browser that takes it ----

type gzipJSON struct {
	http.ResponseWriter
	status    int
	buffering bool
	buf       bytes.Buffer
	wrote     bool
}

func (g *gzipJSON) WriteHeader(code int) {
	if g.wrote {
		return
	}
	g.wrote = true
	h := g.Header()
	if strings.HasPrefix(h.Get("Content-Type"), "application/json") && h.Get("Content-Encoding") == "" && code != http.StatusNoContent && code != http.StatusNotModified {
		g.status, g.buffering = code, true
		return
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipJSON) Write(p []byte) (int, error) {
	if !g.wrote {
		g.WriteHeader(http.StatusOK)
	}
	if g.buffering {
		return g.buf.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

func (g *gzipJSON) Flush() {
	if g.buffering {
		return
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipJSON) Unwrap() http.ResponseWriter { return g.ResponseWriter }

// finish sends what was held: gzipped when 8 KB or more.
func (g *gzipJSON) finish() {
	if !g.buffering {
		return
	}
	body := g.buf.Bytes()
	if len(body) >= 8192 {
		var gz bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&gz, 6)
		_, _ = zw.Write(body)
		_ = zw.Close()
		h := g.Header()
		h.Set("Content-Type", "application/json; charset=utf-8")
		h.Set("Content-Encoding", "gzip")
		h.Set("Vary", "Accept-Encoding")
		h.Del("Content-Length")
		body = gz.Bytes()
	}
	g.ResponseWriter.WriteHeader(g.status)
	_, _ = g.ResponseWriter.Write(body)
}

// ---- web.js /api/log: the page's errors in the app's log ----

func (s *Server) clientLogRoute() {
	s.mux.HandleFunc("POST /api/log", func(w http.ResponseWriter, r *http.Request) {
		b, ok := body(w, r)
		if !ok {
			return
		}
		level, _ := b["level"].(string)
		switch level {
		case "info", "warn", "error":
		default:
			level = "error"
		}
		msg, _ := b["message"].(string)
		if !present(b["message"]) {
			msg = "(no message)"
		} else if msg == "" {
			msg = fmt.Sprint(b["message"])
		}
		applog.Log(level, "client", msg, b["meta"])
		w.WriteHeader(http.StatusNoContent)
	})
}
