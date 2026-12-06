// Package applog is logger.js: every log line, to the console and to
// logs/app.log (rotated: LOG_MAX_BYTES, 10 MB, and LOG_KEEP, 5), as
//
//	[2026-12-06T19:43:49.253Z] [INFO] [source] message {"meta":"..."}
//
// The Go server's own lines are log.Printf("[source] message"): Setup
// sends the standard logger here, so each becomes such a line.
package applog

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/store"
)

var (
	mu       sync.Mutex
	file     string
	console  io.Writer = os.Stdout
	maxBytes int64     = 10 * 1024 * 1024
	keep               = 5
)

// secretKey is logger.js SECRET_KEY: field names whose values never reach
// a log line.
var secretKey = regexp.MustCompile(`(?i)pass(word|phrase)?|secret|token|community|^key$|^(auth|priv)Key$`)

// Setup sends the log to logs/app.log in appDir, and the standard logger
// through it.
func Setup(appDir string) {
	mu.Lock()
	file = filepath.Join(appDir, "logs", "app.log")
	if n, err := strconv.ParseInt(os.Getenv("LOG_MAX_BYTES"), 10, 64); err == nil && n > 0 {
		maxBytes = n
	}
	if n, err := strconv.Atoi(os.Getenv("LOG_KEEP")); err == nil && n > 0 {
		keep = n
	}
	mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(file), 0o777)
}

// Writer is the standard logger's output: each "[source] message" line
// written as an INFO line.
type Writer struct{}

var tagRe = regexp.MustCompile(`^\[([^\]]+)\] ?`)

func (Writer) Write(p []byte) (int, error) {
	for _, ln := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		source, msg := "server", ln
		if m := tagRe.FindStringSubmatch(ln); m != nil {
			source, msg = m[1], ln[len(m[0]):]
		}
		write(format("INFO", source, msg, nil))
	}
	return len(p), nil
}

// Redact is logger.js redact: secret fields' values replaced, at any depth.
func Redact(meta any) any { return redact(meta, 0) }

func redact(meta any, depth int) any {
	if depth > 8 {
		return "[…]"
	}
	switch m := meta.(type) {
	case map[string]any:
		out := make(map[string]any, len(m))
		for k, v := range m {
			if secretKey.MatchString(k) && v != nil && v != "" {
				out[k] = "[REDACTED]"
			} else {
				out[k] = redact(v, depth+1)
			}
		}
		return out
	case []any:
		out := make([]any, len(m))
		for i, v := range m {
			out[i] = redact(v, depth+1)
		}
		return out
	}
	return meta
}

func format(level, source, message string, meta any) string {
	ts := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	metaStr := ""
	if m, ok := Redact(meta).(map[string]any); ok && len(m) > 0 {
		b, _ := json.Marshal(m)
		metaStr = " " + string(b)
	} else if l, ok := Redact(meta).([]any); ok && len(l) > 0 {
		b, _ := json.Marshal(l)
		metaStr = " " + string(b)
	}
	return "[" + ts + "] [" + level + "] [" + source + "] " + message + metaStr
}

func write(line string) {
	mu.Lock()
	f, c, mb, k := file, console, maxBytes, keep
	mu.Unlock()
	_, _ = io.WriteString(c, line+"\n")
	if f != "" && !store.AppendLine(f, line, mb, k) {
		_, _ = io.WriteString(os.Stderr, "[logger] Failed to write to "+f+"\n")
	}
}

// Log is log.info / warn / error: level is info, warn or error.
func Log(level, source, message string, meta any) {
	write(format(strings.ToUpper(level), source, message, meta))
}
