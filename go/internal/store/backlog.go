package store

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"
)

// wholeEvery is how often a history's whole file is written while samples
// keep coming. In between, new samples only go to its backlog.
const wholeEvery = time.Hour

// backlog is what a history holds that its whole file does not yet: one
// JSON line per sample, appended under logs/history/. Writing a month of
// samples again for each new one costs gigabytes a day; a line costs a
// line. The history's lock covers lines, wholeAt and forgot; its write
// lock covers the file.
type backlog struct {
	file    string
	lines   []byte
	wholeAt time.Time
	forgot  bool // samples were dropped: the whole file must say so now
}

func newBacklog(appDir, name string) backlog {
	return backlog{file: filepath.Join(appDir, "logs", "history", name)}
}

// add queues one line.
func (l *backlog) add(b []byte) { l.lines = append(append(l.lines, b...), '\n') }

// due says whether the whole file is to be written now.
func (l *backlog) due(now time.Time) bool { return l.forgot || now.Sub(l.wholeAt) >= wholeEvery }

// write appends lines to the file.
func (l *backlog) write(lines []byte) error {
	if len(lines) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(l.file), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(l.file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(lines)
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

// clear drops the file: the whole file holds its samples.
func (l *backlog) clear() {
	if err := os.Remove(l.file); err != nil && !os.IsNotExist(err) {
		log.Printf("[history] Could not remove %s: %v", filepath.Base(l.file), err)
	}
}

// replay gives each line's values to f. A line a power cut left unfinished
// is skipped. The next write is a whole one when there were any, so nothing
// is ever appended behind an unfinished line. An empty backlog starts the
// hour now.
func (l *backlog) replay(now time.Time, f func(v []json.RawMessage)) {
	b, err := os.ReadFile(l.file)
	if err != nil || len(b) == 0 {
		l.wholeAt = now
		return
	}
	for _, line := range bytes.Split(b, []byte("\n")) {
		var v []json.RawMessage
		if json.Unmarshal(line, &v) == nil {
			f(v)
		}
	}
}
