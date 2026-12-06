// Package reads is the switch settings reads (switch-*.js read functions)
// in Go: each answers what its Node module answers, so the same panels
// show the same thing whichever server runs.
//
// The Node modules are written against net-snmp's values, which carry
// JavaScript's loose types (a number, a Buffer, a string, null). The helpers
// here give those conversions their JavaScript meaning (Number, String,
// the num/truth/text/named helpers of switch-read.js), so each module can be
// ported line by line.
package reads

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// M is a JavaScript object in an answer.
type M = map[string]any

// L is a JavaScript array in an answer.
type L = []any

func jsTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == 0xFEFF })
}

// strNumber is Number(string).
func strNumber(s string) float64 {
	s = jsTrim(s)
	if s == "" {
		return 0
	}
	switch s {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(s) > 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X' || s[1] == 'o' || s[1] == 'O' || s[1] == 'b' || s[1] == 'B') {
		base := map[byte]int{'x': 16, 'X': 16, 'o': 8, 'O': 8, 'b': 2, 'B': 2}[s[1]]
		if n, err := strconv.ParseUint(s[2:], base, 64); err == nil {
			return float64(n)
		}
		return math.NaN()
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') {
			return math.NaN()
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return f
}

// UndefinedT is JavaScript's undefined where a module tells it from null:
// Number gives NaN, String "undefined", and it is falsy. A route passes
// Undefined (api arg) for a missing body key only where that matters.
type UndefinedT struct{}

// Undefined is the one UndefinedT.
var Undefined any = UndefinedT{}

// Number is JavaScript's Number(v) for the values net-snmp and the described
// walk give (nil is null: 0).
func Number(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	case float64:
		return x
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		return strNumber(x)
	case []byte:
		return strNumber(snmpx.JSUTF8(x))
	}
	return math.NaN()
}

// NumStr is a JavaScript number as String(n) writes it.
func NumStr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	a := math.Abs(f)
	if a >= 1e21 || a < 1e-6 {
		s := strconv.FormatFloat(f, 'e', -1, 64)
		// Go writes 1e+21 and 1e-07; JavaScript 1e+21 and 1e-7.
		if i := strings.Index(s, "e"); i >= 0 {
			exp := s[i+1:]
			sign := exp[0]
			digits := strings.TrimLeft(exp[1:], "0")
			if digits == "" {
				digits = "0"
			}
			s = s[:i+1] + string(sign) + digits
		}
		return s
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// String is JavaScript's String(v).
func String(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case []byte:
		return snmpx.JSUTF8(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return NumStr(x)
	case UndefinedT:
		return "undefined"
	}
	return ""
}

// jnum is a number for an answer: null for NaN or an infinity (as
// JSON.stringify writes them).
func jnum(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return f
}

// Num is switch-read.js num: a number, or null when not answered.
func Num(v any) any {
	if v == nil {
		return nil
	}
	return jnum(Number(v))
}

// Truth is a TruthValue (1 true, 2 false), or null when not answered.
func Truth(v any) any {
	if v == nil {
		return nil
	}
	return Number(v) == 1
}

// Text is an OctetString as text, without trailing NULs or spaces.
func Text(v any) string {
	var s string
	switch x := v.(type) {
	case nil:
		s = ""
	default:
		s = String(x)
	}
	return jsTrim(strings.TrimRight(s, "\x00"))
}

// Named is named(map, v): the map's name for the number, else String(v);
// null when not answered.
func Named(m map[int]string, v any) any {
	if v == nil {
		return nil
	}
	n := Number(v)
	if n == math.Trunc(n) && !math.IsInf(n, 0) {
		if s, ok := m[int(n)]; ok && s != "" {
			return s
		}
	}
	return String(v)
}

// NamedOrNil is `map[Number(v)] || null`.
func NamedOrNil(m map[int]string, v any) any {
	n := Number(v)
	if n == math.Trunc(n) && !math.IsInf(n, 0) {
		if s, ok := m[int(n)]; ok && s != "" {
			return s
		}
	}
	return nil
}

// Is12 is `v == null ? null : Number(v) === 1`.
func Is12(v any) any { return Truth(v) }

// Eq is Number(v) === n.
func Eq(v any, n float64) bool { return Number(v) == n }

// Bytes is the value when it is a Buffer.
func Bytes(v any) ([]byte, bool) {
	b, ok := v.([]byte)
	return b, ok
}

// Or returns a when it is "truthy" in JavaScript, else b.
func Or(a, b any) any {
	if Truthy(a) {
		return a
	}
	return b
}

// Truthy is JavaScript truthiness.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil, UndefinedT:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	case int64:
		return x != 0
	case uint64:
		return x != 0
	}
	return true
}

// Ints are an OID's arcs from a dotted string (Number of each).
func Ints(s string) []int {
	if s == "" {
		return []int{0}
	}
	parts := strings.Split(s, ".")
	out := make([]int, len(parts))
	for i, p := range parts {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}

// At is index[i], or -1 when the index is shorter (undefined).
func At(ix []int, i int) int {
	if i < len(ix) {
		return ix[i]
	}
	return -1
}

func itoa(n int) string { return strconv.Itoa(n) }
