// Package store is how the server's own files reach disk and the
// stores built on it: the metric history and the event log.
package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Defaults of rotate.js.
const (
	DefaultMaxBytes = 5 * 1024 * 1024
	DefaultKeep     = 5
)

// appendMu keeps a rotation from interleaving with another append (Node's
// appends are synchronous, so one process never interleaves them).
var appendMu sync.Mutex

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// RotateIfNeeded is rotateIfNeeded: at maxBytes, file becomes file.1, .1
// becomes .2, and the oldest beyond keep is dropped.
func RotateIfNeeded(file string, maxBytes int64, keep int) {
	fi, err := os.Stat(file)
	if err != nil || fi.Size() < maxBytes {
		return
	}
	oldest := fmt.Sprintf("%s.%d", file, keep)
	if exists(oldest) {
		if os.Remove(oldest) != nil {
			return
		}
	}
	for i := keep - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", file, i)
		if exists(src) {
			if os.Rename(src, fmt.Sprintf("%s.%d", file, i+1)) != nil {
				return
			}
		}
	}
	_ = os.Rename(file, file+".1")
}

// AppendLine is appendLine: one line onto a rotating store, best effort.
func AppendLine(file, line string, maxBytes int64, keep int) bool {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	if keep <= 0 {
		keep = DefaultKeep
	}
	appendMu.Lock()
	defer appendMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
		return false
	}
	RotateIfNeeded(file, maxBytes, keep)
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return false
	}
	defer f.Close()
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	_, err = f.WriteString(line)
	return err == nil
}

// maxGenerations bounds the rotated files ReadLines looks for.
const maxGenerations = 100

// ReadLines is readLines: the last limit lines (default 500), the rotated
// generations first when asked, oldest first.
func ReadLines(file string, limit, generations int) []string {
	if limit <= 0 {
		limit = 500
	}
	// A caller may pass a count it was given; no store keeps more than
	// maxGenerations, and the loop below would build a name for each one.
	generations = min(generations, maxGenerations)
	var files []string
	for i := generations; i >= 1; i-- {
		files = append(files, fmt.Sprintf("%s.%d", file, i))
	}
	files = append(files, file)
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, ln := range strings.Split(string(b), "\n") {
			if ln != "" {
				out = append(out, ln)
			}
		}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// WriteFileAtomic is writeFileAtomic: a sibling temp file, flushed, then
// renamed over the target. Returns the error; the temp file is removed.
func WriteFileAtomic(file string, data []byte, mode os.FileMode) error {
	tmp := fmt.Sprintf("%s.tmp-%d-%s", file, os.Getpid(), strings.ToLower(fmt.Sprintf("%x", time.Now().UnixMilli())))
	if mode == 0 {
		mode = 0o666
	}
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, file)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// TrimDir deletes the oldest files directly in dir, by modification time,
// until what is left is at most maxBytes, and answers how many it deleted.
// It is for a folder of per-source logs whose sources a sender chooses (a
// UDP source address is easily forged), where AppendLine bounds each file
// but not how many there are. Best-effort, like AppendLine.
func TrimDir(dir string, maxBytes int64) int {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	type file struct {
		path string
		size int64
		mod  time.Time
	}
	var files []file
	var total int64
	for _, e := range ents {
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, file{filepath.Join(dir, e.Name()), info.Size(), info.ModTime()})
		total += info.Size()
	}
	if total <= maxBytes {
		return 0
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	n := 0
	for _, f := range files {
		if total <= maxBytes {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
			n++
		}
	}
	return n
}
