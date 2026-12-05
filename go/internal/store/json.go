package store

import (
	"bytes"
	"encoding/json"
)

// Field is one key of an Obj.
type Field struct {
	K string
	V any
}

// Obj is a JSON object that keeps its keys in the order given, as a
// JavaScript object literal does.
type Obj []Field

// MarshalJSON writes the keys in order; a key given twice keeps its first
// place and its last value (Object.assign).
func (o Obj) MarshalJSON() ([]byte, error) {
	var order []string
	last := map[string]any{}
	for _, f := range o {
		if _, ok := last[f.K]; !ok {
			order = append(order, f.K)
		}
		last[f.K] = f.V
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range order {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		vb, err := Marshal(last[k])
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Marshal is JSON.stringify: no HTML escaping, no trailing newline.
func Marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }
