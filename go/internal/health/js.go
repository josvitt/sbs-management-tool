package health

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// Row is a pivoted table row: "index" (text) and a cell per column, plus
// what the decoration adds. Cell is { value, display? }.
type (
	Row  = map[string]any
	Cell = map[string]any
)

var (
	jsNumber = reads.Number
	jsString = reads.String
	numStr   = reads.NumStr
)

// cell is health.js cell(): display only when it says more than the value.
func cell(value any, display ...string) Cell {
	if len(display) > 0 && display[0] != jsString(value) {
		return Cell{"value": value, "display": display[0]}
	}
	return Cell{"value": value}
}

// cellOf is a row's cell for a column, or nil.
func cellOf(row Row, col string) Cell {
	if row == nil {
		return nil
	}
	c, _ := row[col].(Cell)
	return c
}

// val is health.js val(): the cell's value; ok false when undefined.
func val(row Row, col string) (any, bool) {
	c := cellOf(row, col)
	if c == nil {
		return nil, false
	}
	v, ok := c["value"]
	return v, ok
}

// valOr is val, nil when undefined.
func valOr(row Row, col string) any {
	v, _ := val(row, col)
	return v
}

// disp is health.js disp(): display, else String(value); ok false when the
// cell is not there.
func disp(row Row, col string) (string, bool) {
	c := cellOf(row, col)
	if c == nil {
		return "", false
	}
	if d, ok := c["display"]; ok {
		return jsString(d), true
	}
	return jsString(c["value"]), true
}

// dispOr is `disp(...) || ”`.
func dispOr(row Row, col string) string {
	s, _ := disp(row, col)
	return s
}

// dispText is a disp() as string concatenation writes it ("undefined").
func dispText(row Row, col string) string {
	if s, ok := disp(row, col); ok {
		return s
	}
	return "undefined"
}

func indexOf(row Row) string { return jsString(row["index"]) }

func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// jsonNum is a number for an answer (null when not finite).
func jsonNum(f float64) any {
	if !finite(f) {
		return nil
	}
	return f
}

// parseInt is parseInt(String(v), 10); ok false for NaN.
func parseInt(v any) (int, bool) {
	s := strings.TrimLeftFunc(jsString(v), func(r rune) bool { return unicode.IsSpace(r) || r == 0xFEFF })
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(s[:i])
	if err != nil {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}

// jsRound is Math.round.
func jsRound(f float64) float64 { return math.Floor(f + 0.5) }

// toFixed is Number.prototype.toFixed (a tie goes to the larger number).
func toFixed(f float64, digits int) string {
	if !finite(f) {
		return numStr(f)
	}
	if math.Abs(f) >= 1e21 {
		return numStr(f)
	}
	neg := f < 0
	exact := new(big.Float).SetPrec(2000).SetFloat64(math.Abs(f))
	scale := new(big.Float).SetPrec(2000).SetFloat64(math.Pow(10, float64(digits)))
	exact.Mul(exact, scale)
	exact.Add(exact, new(big.Float).SetPrec(2000).SetFloat64(0.5))
	n, _ := exact.Int(nil)
	s := n.String()
	if digits > 0 {
		for len(s) <= digits {
			s = "0" + s
		}
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if neg && strings.Trim(s, "0.") != "" {
		s = "-" + s
	}
	return s
}

// groupDigits is "4812" -> "4,812".
func groupDigits(n float64) string {
	s := numStr(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	intPart, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := b.String()
	if frac != "" {
		out += "." + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

// latin1 is Buffer.from(s, 'latin1'): each UTF-16 unit's low byte.
func latin1(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, len(units))
	for i, u := range units {
		out[i] = byte(u)
	}
	return out
}

// Collators for localeCompare with options (not safe for two at once).
var (
	collMu      sync.Mutex
	collNumBase = collate.New(language.Und, collate.Numeric, collate.Loose)
	collNum     = collate.New(language.Und, collate.Numeric)
	collPlain   = collate.New(language.Und)
)

func compareWith(c *collate.Collator, a, b string) int {
	collMu.Lock()
	defer collMu.Unlock()
	return c.CompareString(a, b)
}

// orderedSet is a JavaScript Set of strings: insertion order.
type orderedSet struct {
	list []string
	has  map[string]bool
}

func newSet() *orderedSet { return &orderedSet{has: map[string]bool{}} }

func (s *orderedSet) add(k string) {
	if !s.has[k] {
		s.has[k] = true
		s.list = append(s.list, k)
	}
}

func (s *orderedSet) del(k string) {
	if !s.has[k] {
		return
	}
	delete(s.has, k)
	for i, x := range s.list {
		if x == k {
			s.list = append(s.list[:i], s.list[i+1:]...)
			break
		}
	}
}

func (s *orderedSet) size() int { return len(s.list) }

// re is a compiled pattern, kept.
func re(p string) *regexp.Regexp { return regexp.MustCompile(p) }
