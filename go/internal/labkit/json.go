package labkit

import "encoding/json"

// J is a JSON value from an answer, read leniently as JavaScript would: a
// missing key is undefined (J{nil}), never an error.
type J struct{ V any }

// G walks into objects by key, and into lists by "0", "1", ...
func (j J) G(keys ...string) J {
	v := j.V
	for _, k := range keys {
		switch x := v.(type) {
		case map[string]any:
			v = x[k]
		case []any:
			i := -1
			for n, c := range k {
				if c < '0' || c > '9' {
					i = -1
					break
				}
				if n == 0 {
					i = 0
				}
				i = i*10 + int(c-'0')
			}
			if i >= 0 && i < len(x) {
				v = x[i]
			} else {
				v = nil
			}
		default:
			v = nil
		}
	}
	return J{v}
}

// S is the value as text (strings as they are, the rest as JSON, "" for undefined).
func (j J) S() string { return Str(j.V) }

// N is the value as a number.
func (j J) N() float64 { return Num(j.V) }

// I is the value as an int.
func (j J) I() int { return int(Num(j.V)) }

// B is JavaScript truthiness.
func (j J) B() bool { return Truthy(j.V) }

// Nil says the value is null or undefined.
func (j J) Nil() bool { return j.V == nil }

// IsTrue is === true.
func (j J) IsTrue() bool { b, ok := j.V.(bool); return ok && b }

// IsFalse is === false.
func (j J) IsFalse() bool { b, ok := j.V.(bool); return ok && !b }

// IsArr says the value is a list.
func (j J) IsArr() bool { _, ok := j.V.([]any); return ok }

// L is the value as a list (nil when it is not one).
func (j J) L() []J {
	a, _ := j.V.([]any)
	out := make([]J, len(a))
	for i, v := range a {
		out[i] = J{v}
	}
	return out
}

// Len is the length of a list or a string.
func (j J) Len() int {
	switch x := j.V.(type) {
	case []any:
		return len(x)
	case string:
		return len([]rune(x))
	case map[string]any:
		return len(x)
	}
	return 0
}

// Keys are an object's keys.
func (j J) Keys() []string {
	m, _ := j.V.(map[string]any)
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Find is the first element of a list for which f holds.
func (j J) Find(f func(J) bool) (J, bool) {
	for _, e := range j.L() {
		if f(e) {
			return e, true
		}
	}
	return J{}, false
}

// Some says f holds for an element.
func (j J) Some(f func(J) bool) bool { _, ok := j.Find(f); return ok }

// Every says f holds for every element.
func (j J) Every(f func(J) bool) bool {
	for _, e := range j.L() {
		if !f(e) {
			return false
		}
	}
	return true
}

// Eq compares as JSON (numbers as numbers).
func (j J) Eq(v any) bool {
	a, _ := json.Marshal(j.V)
	b, _ := json.Marshal(v)
	if string(a) == string(b) {
		return true
	}
	if _, ok := j.V.(float64); ok {
		return Num(v) == j.N() && isNumber(v)
	}
	return false
}

func isNumber(v any) bool {
	switch v.(type) {
	case int, int64, float64, uint64:
		return true
	}
	return false
}

// String is the value as JSON.
func (j J) String() string { return JSON(j.V) }

// J is the reply as a J.
func (r Reply) J(keys ...string) J { return J{map[string]any(r.M)}.G(keys...) }
