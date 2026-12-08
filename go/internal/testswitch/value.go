// Package testswitch is a recorded switch served as a real SNMP agent, for
// the tests: test/fixtures/live/<name>-agent.json answering SNMPv2c GET,
// GETNEXT, GETBULK and SET on UDP, taking writes the way .253 did (the
// hooks in hooks.go), with a control port to put it back as recorded.
//
// The browser tests, the parity cases, the API contract samples and any
// server under test use it the same way: the app is pointed at the agent
// with SBS_SNMP_REDIRECT. go/cmd/snmp-agent runs it on its own.
//
// In a recording a value's bytes are { "$buf": "<hex>" } and a 64-bit
// counter may be { "$bigint": "<n>" }; types are SNMP's BER tags.
package testswitch

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// The BER tags of the values a switch answers with.
const (
	Integer        = 0x02
	OctetString    = 0x04
	Null           = 0x05
	OID            = 0x06
	IPAddress      = 0x40
	Counter32      = 0x41
	Gauge32        = 0x42
	TimeTicks      = 0x43
	Opaque         = 0x44
	Counter64      = 0x46
	NoSuchObject   = 0x80
	NoSuchInstance = 0x81
	EndOfMibView   = 0x82
)

// Value is one object's value. Which field holds it follows Type: Int for
// Integer, Uint for Counter32, Gauge32 and TimeTicks, Bytes for
// OctetString, Opaque and Counter64 (its BER content, as recorded), Str for
// OID and IPAddress (dotted).
type Value struct {
	Type  int
	Int   int64
	Uint  uint64
	Bytes []byte
	Str   string
}

// Varbind is an object and its value.
type Varbind struct {
	OID string
	Value
}

// Num is the value as a number, for the hooks (0 when it is not one).
func (v Value) Num() int64 {
	switch v.Type {
	case Integer:
		return v.Int
	case Counter32, Gauge32, TimeTicks:
		return int64(v.Uint)
	}
	return 0
}

// IsBytes says the value is a byte string.
func (v Value) IsBytes() bool { return v.Type == OctetString || v.Type == Opaque }

// ParseRecorded reads [oid, type, value] as a recording holds it.
func ParseRecorded(raw json.RawMessage) (Varbind, error) {
	var parts []json.RawMessage
	if err := json.Unmarshal(raw, &parts); err != nil || len(parts) != 3 {
		return Varbind{}, errors.New("a varbind is [oid, type, value]: " + string(raw))
	}
	var vb Varbind
	if err := json.Unmarshal(parts[0], &vb.OID); err != nil {
		return vb, err
	}
	vb.OID = strings.TrimPrefix(vb.OID, ".")
	if err := json.Unmarshal(parts[1], &vb.Type); err != nil {
		return vb, err
	}
	v, err := decodeJSONValue(vb.Type, parts[2])
	vb.Value = v
	return vb, err
}

func decodeJSONValue(typ int, raw json.RawMessage) (Value, error) {
	v := Value{Type: typ}
	var tagged struct {
		Buf    *string `json:"$buf"`
		BigInt *string `json:"$bigint"`
	}
	if len(raw) > 0 && raw[0] == '{' {
		if err := json.Unmarshal(raw, &tagged); err != nil {
			return v, err
		}
	}
	switch {
	case tagged.Buf != nil:
		b, err := hex.DecodeString(*tagged.Buf)
		if err != nil {
			return v, err
		}
		switch typ {
		case Counter64:
			v.Bytes = b
		case Integer:
			v.Int = new(big.Int).SetBytes(b).Int64()
		case Counter32, Gauge32, TimeTicks:
			v.Uint = new(big.Int).SetBytes(b).Uint64()
		default:
			v.Bytes = b
		}
		return v, nil
	case tagged.BigInt != nil:
		n, ok := new(big.Int).SetString(*tagged.BigInt, 10)
		if !ok {
			return v, errors.New("not a number: " + *tagged.BigInt)
		}
		if typ == Counter64 {
			v.Bytes = n.Bytes()
		} else {
			v.Uint = n.Uint64()
		}
		return v, nil
	}
	var x any
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	if err := d.Decode(&x); err != nil {
		return v, err
	}
	num := func() (int64, error) {
		switch t := x.(type) {
		case json.Number:
			if i, err := t.Int64(); err == nil {
				return i, nil
			}
			f, err := t.Float64()
			return int64(f), err
		case string:
			return strconv.ParseInt(t, 10, 64)
		case nil:
			return 0, nil
		}
		return 0, fmt.Errorf("not a number: %s", raw)
	}
	switch typ {
	case Integer:
		n, err := num()
		v.Int = n
		return v, err
	case Counter32, Gauge32, TimeTicks:
		n, err := num()
		v.Uint = uint64(n)
		return v, err
	case Counter64:
		n, err := num()
		v.Bytes = big.NewInt(n).Bytes()
		return v, err
	case OID, IPAddress:
		s, _ := x.(string)
		v.Str = strings.TrimPrefix(s, ".")
		return v, nil
	case OctetString, Opaque:
		switch t := x.(type) {
		case string:
			v.Bytes = []byte(t)
		case nil:
			v.Bytes = []byte{}
		default:
			v.Bytes = []byte(fmt.Sprint(t))
		}
		return v, nil
	}
	return v, nil
}

// JSON is the value as a recording holds it.
func (v Value) JSON() any {
	switch v.Type {
	case Integer:
		return v.Int
	case Counter32, Gauge32, TimeTicks:
		return v.Uint
	case OctetString, Opaque, Counter64:
		return map[string]string{"$buf": hex.EncodeToString(v.Bytes)}
	case OID, IPAddress:
		return v.Str
	}
	return nil
}

// Recorded is [oid, type, value] as a recording holds it.
func (vb Varbind) Recorded() []any { return []any{vb.OID, vb.Type, vb.JSON()} }

// Compare orders OIDs arc by arc, as an agent walks them.
func Compare(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, _ := strconv.ParseUint(as[i], 10, 64)
		y, _ := strconv.ParseUint(bs[i], 10, 64)
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return len(as) - len(bs)
}
