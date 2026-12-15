package streams

import (
	"log"
	"os"
	"strconv"
	"time"
	"unicode/utf8"
)

// sourceLimit is how many distinct senders a receiver
// keeps (SBS_MAX_STREAM_SOURCES, 256). UDP source addresses are trivially
// spoofed, so past the limit a message from a new source makes the receiver
// forget the source it heard from least recently, and that is logged once a
// minute.
var sourceLimit = func() int {
	if n, err := strconv.Atoi(os.Getenv("SBS_MAX_STREAM_SOURCES")); err == nil && n > 0 {
		return n
	}
	return 256
}()

// Bytes a receiver holds in memory. A count of messages alone is no bound:
// a datagram can be 64 KB, so 2000 of them from each of 256 spoofed sources
// would be tens of gigabytes.
const (
	// maxSyslogBytes is how much of one syslog datagram is kept. RFC 3164
	// allows 1024 bytes and a switch's messages are far shorter; the rest
	// is cut off before the message is parsed.
	maxSyslogBytes = 2048
	// maxTrapValueBytes is how much of one trap varbind's value is kept.
	maxTrapValueBytes = 1024
	// sourceBytes is the most one source's held messages may cost; past it
	// the oldest are dropped, whatever their count.
	sourceBytes = 1024 * 1024
)

type limiter struct {
	kind     string
	lastWarn time.Time
	dropped  int
}

func newLimiter(kind string) *limiter { return &limiter{kind: kind} }

// full says whether a message from source finds the receiver full, so that
// the source heard from least recently must be forgotten to make room;
// known says whether the receiver already holds the source, size how many
// it holds. A new source is never refused: refusing would let 256 spoofed
// addresses lock every genuine switch not yet heard out for good. Called
// under the receiver's lock.
func (l *limiter) full(known bool, size int, source string) bool {
	if known || size < sourceLimit {
		return false
	}
	l.dropped++
	if now := time.Now(); now.Sub(l.lastWarn) >= time.Minute {
		l.lastWarn = now
		log.Printf("[%s] Forgetting the quietest sources to make room for new ones: source limit reached: limit %d, forgotten %d, latest %s",
			l.kind, sourceLimit, l.dropped, source)
	}
	return true
}

// leastRecent is the key whose seen is smallest.
func leastRecent[B any](by map[string]B, seen func(B) uint64) string {
	var key string
	var low uint64
	first := true
	for k, b := range by {
		if s := seen(b); first || s < low {
			key, low, first = k, s, false
		}
	}
	return key
}

// without is order with key taken out.
func without(order []string, key string) []string {
	for i, k := range order {
		if k == key {
			return append(order[:i:i], order[i+1:]...)
		}
	}
	return order
}

// clip is s cut to at most n bytes, without splitting a character.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 {
		if r, size := utf8.DecodeLastRuneInString(s); r != utf8.RuneError || size > 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}
