package testswitch

import (
	"errors"
	"math/big"
	"strconv"
	"strings"
)

// The BER of SNMPv1 and v2c messages (RFC 3416), the small part an agent
// needs: a message is SEQUENCE { version, community, PDU }.

// PDU types.
const (
	pduGet      = 0xa0
	pduGetNext  = 0xa1
	pduResponse = 0xa2
	pduSet      = 0xa3
	pduGetBulk  = 0xa5
)

// Error statuses (RFC 3416), by the names a refusal starts with.
var errorStatus = map[string]int{
	"NoError": 0, "TooBig": 1, "NoSuchName": 2, "BadValue": 3, "ReadOnly": 4, "GenErr": 5,
	"NoAccess": 6, "WrongType": 7, "WrongLength": 8, "WrongEncoding": 9, "WrongValue": 10,
	"NoCreation": 11, "InconsistentValue": 12, "ResourceUnavailable": 13, "CommitFailed": 14,
	"UndoFailed": 15, "AuthorizationError": 16, "NotWritable": 17, "InconsistentName": 18,
}

func lengthBytes(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	var out []byte
	for x := n; x > 0; x >>= 8 {
		out = append([]byte{byte(x)}, out...)
	}
	return append([]byte{0x80 | byte(len(out))}, out...)
}

func tlv(tag byte, body ...[]byte) []byte {
	n := 0
	for _, b := range body {
		n += len(b)
	}
	out := append([]byte{tag}, lengthBytes(n)...)
	for _, b := range body {
		out = append(out, b...)
	}
	return out
}

func signedBytes(n int64) []byte {
	var out []byte
	for {
		b := byte(n)
		out = append([]byte{b}, out...)
		n >>= 8
		if (n == 0 && b&0x80 == 0) || (n == -1 && b&0x80 != 0) {
			return out
		}
	}
}

func unsignedBytes(n uint64) []byte {
	var out []byte
	for {
		out = append([]byte{byte(n)}, out...)
		n >>= 8
		if n == 0 {
			break
		}
	}
	if out[0]&0x80 != 0 {
		out = append([]byte{0}, out...)
	}
	return out
}

func oidBytes(oid string) []byte {
	var arcs []uint64
	for _, a := range strings.Split(strings.TrimPrefix(oid, "."), ".") {
		n, _ := strconv.ParseUint(a, 10, 64)
		arcs = append(arcs, n)
	}
	for len(arcs) < 2 {
		arcs = append(arcs, 0)
	}
	var out []byte
	push := func(n uint64) {
		b := []byte{byte(n & 0x7f)}
		for n >>= 7; n > 0; n >>= 7 {
			b = append([]byte{byte(n&0x7f) | 0x80}, b...)
		}
		out = append(out, b...)
	}
	push(arcs[0]*40 + arcs[1])
	for _, a := range arcs[2:] {
		push(a)
	}
	return out
}

func encodeValue(v Value) []byte {
	switch v.Type {
	case Integer:
		return tlv(Integer, signedBytes(v.Int))
	case OctetString, Opaque:
		return tlv(byte(v.Type), v.Bytes)
	case Null:
		return tlv(Null)
	case OID:
		return tlv(OID, oidBytes(v.Str))
	case IPAddress:
		var b []byte
		for _, p := range strings.Split(v.Str, ".") {
			n, _ := strconv.Atoi(p)
			b = append(b, byte(n))
		}
		return tlv(IPAddress, b)
	case Counter32, Gauge32, TimeTicks:
		return tlv(byte(v.Type), unsignedBytes(v.Uint))
	case Counter64:
		n := new(big.Int).SetBytes(v.Bytes)
		b := n.Bytes()
		if len(b) == 0 || b[0]&0x80 != 0 {
			b = append([]byte{0}, b...)
		}
		return tlv(Counter64, b)
	case NoSuchObject, NoSuchInstance, EndOfMibView:
		return tlv(byte(v.Type))
	}
	return tlv(Null)
}

type node struct {
	tag  byte
	body []byte
	end  int
}

var errShort = errors.New("not SNMP")

func readTLV(buf []byte, at int) (node, error) {
	if at+2 > len(buf) {
		return node{}, errShort
	}
	tag := buf[at]
	n := int(buf[at+1])
	p := at + 2
	if n&0x80 != 0 {
		k := n & 0x7f
		if k > 4 || p+k > len(buf) {
			return node{}, errShort
		}
		n = 0
		for i := 0; i < k; i++ {
			n = n<<8 | int(buf[p+i])
		}
		p += k
	}
	if p+n > len(buf) {
		return node{}, errShort
	}
	return node{tag, buf[p : p+n], p + n}, nil
}

func children(body []byte) ([]node, error) {
	var out []node
	for at := 0; at < len(body); {
		t, err := readTLV(body, at)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
		at = t.end
	}
	return out, nil
}

func readSigned(b []byte) int64 {
	var v int64
	for _, x := range b {
		v = v<<8 | int64(x)
	}
	if len(b) > 0 && len(b) < 8 && b[0]&0x80 != 0 {
		v -= 1 << (8 * uint(len(b)))
	}
	return v
}

func readUnsigned(b []byte) uint64 {
	var v uint64
	for _, x := range b {
		v = v<<8 | uint64(x)
	}
	return v
}

func readOID(b []byte) string {
	var arcs []uint64
	var n uint64
	for _, x := range b {
		n = n<<7 | uint64(x&0x7f)
		if x&0x80 == 0 {
			arcs = append(arcs, n)
			n = 0
		}
	}
	if len(arcs) == 0 {
		return ""
	}
	first := arcs[0]
	top := first / 40
	if top > 2 {
		top = 2
	}
	parts := []string{strconv.FormatUint(top, 10), strconv.FormatUint(first-40*top, 10)}
	for _, a := range arcs[1:] {
		parts = append(parts, strconv.FormatUint(a, 10))
	}
	return strings.Join(parts, ".")
}

func decodeValue(t node) Value {
	switch t.tag {
	case Integer:
		return Value{Type: Integer, Int: readSigned(t.body)}
	case OctetString, Opaque:
		return Value{Type: int(t.tag), Bytes: append([]byte{}, t.body...)}
	case Null:
		return Value{Type: Null}
	case OID:
		return Value{Type: OID, Str: readOID(t.body)}
	case IPAddress:
		var p []string
		for _, x := range t.body {
			p = append(p, strconv.Itoa(int(x)))
		}
		return Value{Type: IPAddress, Str: strings.Join(p, ".")}
	case Counter32, Gauge32, TimeTicks:
		return Value{Type: int(t.tag), Uint: readUnsigned(t.body)}
	case Counter64:
		return Value{Type: Counter64, Bytes: append([]byte{}, t.body...)}
	}
	return Value{Type: int(t.tag)}
}

// message is a decoded request: for GETBULK, a and b are non-repeaters and
// max-repetitions; otherwise error status and index.
type message struct {
	version   int64
	community []byte
	pduType   byte
	requestID int64
	a, b      int64
	varbinds  []Varbind
}

func decodeMessage(buf []byte) (*message, error) {
	top, err := readTLV(buf, 0)
	if err != nil || top.tag != 0x30 {
		return nil, errShort
	}
	parts, err := children(top.body)
	if err != nil || len(parts) != 3 {
		return nil, errShort
	}
	pdu, err := children(parts[2].body)
	if err != nil || len(pdu) != 4 {
		return nil, errShort
	}
	list, err := children(pdu[3].body)
	if err != nil {
		return nil, err
	}
	m := &message{version: readSigned(parts[0].body), community: parts[1].body, pduType: parts[2].tag,
		requestID: readSigned(pdu[0].body), a: readSigned(pdu[1].body), b: readSigned(pdu[2].body)}
	for _, vb := range list {
		kv, err := children(vb.body)
		if err != nil || len(kv) != 2 {
			return nil, errShort
		}
		m.varbinds = append(m.varbinds, Varbind{OID: readOID(kv[0].body), Value: decodeValue(kv[1])})
	}
	return m, nil
}

func encodeResponse(req *message, status, index int, vbs []Varbind) []byte {
	var list [][]byte
	for _, vb := range vbs {
		list = append(list, tlv(0x30, tlv(OID, oidBytes(vb.OID)), encodeValue(vb.Value)))
	}
	pdu := tlv(pduResponse, tlv(Integer, signedBytes(req.requestID)), tlv(Integer, signedBytes(int64(status))),
		tlv(Integer, signedBytes(int64(index))), tlv(0x30, list...))
	return tlv(0x30, tlv(Integer, signedBytes(req.version)), tlv(OctetString, req.community), pdu)
}
