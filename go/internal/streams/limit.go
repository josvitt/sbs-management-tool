package streams

import (
	"log"
	"os"
	"strconv"
	"time"
)

// sourceLimit is source-limit.js LIMIT: how many distinct senders a receiver
// keeps (SBS_MAX_STREAM_SOURCES, 256). UDP source addresses are trivially
// spoofed, so past the limit a message from a source not already known is
// dropped, and that is logged once a minute.
var sourceLimit = func() int {
	if n, err := strconv.Atoi(os.Getenv("SBS_MAX_STREAM_SOURCES")); err == nil && n > 0 {
		return n
	}
	return 256
}()

type limiter struct {
	kind     string
	lastWarn time.Time
	dropped  int
}

func newLimiter(kind string) *limiter { return &limiter{kind: kind} }

// admit says whether a message from source may be kept; known says whether
// the receiver already holds the source, size how many it holds. Called
// under the receiver's lock.
func (l *limiter) admit(known bool, size int, source string) bool {
	if known || size < sourceLimit {
		return true
	}
	l.dropped++
	if now := time.Now(); now.Sub(l.lastWarn) >= time.Minute {
		l.lastWarn = now
		log.Printf("[%s] Dropping messages from new sources: source limit reached: limit %d, dropped %d, latest %s",
			l.kind, sourceLimit, l.dropped, source)
	}
	return false
}
