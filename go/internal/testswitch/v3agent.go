package testswitch

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"hash"
	"net"
	"sync"
	"time"
)

// A small SNMPv3 agent (RFC 3412, the user-based security model of RFC
// 3414 and AES of RFC 3826), written here from the RFCs rather than from
// the SNMP library the server uses, so that the server's SNMPv3 is checked
// against a second implementation. It has one user for each pair of
// methods the app offers and answers GET, GETNEXT and GETBULK from a
// Switch. Every user's passwords are V3AuthKey and V3PrivKey.

const (
	V3AuthKey = "auth-pass-1234"
	V3PrivKey = "priv-pass-1234"
)

// V3User is a user of the agent, as the app's target names its methods.
type V3User struct {
	Username     string `json:"username"`
	AuthProtocol string `json:"authProtocol"`
	AuthKey      string `json:"authKey"`
	PrivProtocol string `json:"privProtocol"`
	PrivKey      string `json:"privKey"`
}

// V3Methods are the pairs of methods the agent has a user for.
var V3Methods = [][2]string{{"none", "none"}, {"md5", "none"}, {"sha", "none"}, {"sha", "aes128"}, {"sha224", "aes192"},
	{"sha256", "aes256"}, {"sha384", "aes192b"}, {"sha512", "aes256b"}}

type v3Hash struct {
	new func() hash.Hash
	mac int // the truncated HMAC's length
}

var v3Hashes = map[string]v3Hash{
	"md5": {md5.New, 12}, "sha": {sha1.New, 12}, "sha224": {sha256.New224, 16},
	"sha256": {sha256.New, 24}, "sha384": {sha512.New384, 32}, "sha512": {sha512.New, 48},
}

// The AES methods: key length, and how a short localized key is extended
// (Reeder: localize the key again as a password; Blumenthal: hash it).
var v3Privs = map[string]struct {
	size       int
	blumenthal bool
}{"aes128": {16, false}, "aes192": {24, false}, "aes256": {32, false}, "aes192b": {24, true}, "aes256b": {32, true}}

// passwordToKey is RFC 3414 A.2: a megabyte of the password repeated,
// hashed, then localized to the engine.
func passwordToKey(h v3Hash, password []byte, engineID []byte) []byte {
	d := h.new()
	buf := make([]byte, 0, 1048576)
	for len(buf) < 1048576 {
		buf = append(buf, password...)
	}
	d.Write(buf[:1048576])
	ku := d.Sum(nil)
	l := h.new()
	l.Write(ku)
	l.Write(engineID)
	l.Write(ku)
	return l.Sum(nil)
}

type v3UserKeys struct {
	V3User
	hash    v3Hash
	authKey []byte
	privKey []byte
}

// V3Agent is the SNMPv3 agent.
type V3Agent struct {
	Port     int
	Users    []V3User
	engineID []byte
	start    time.Time
	sw       *Switch
	keys     map[string]*v3UserKeys
	conn     *net.UDPConn
	wg       sync.WaitGroup
	mu       sync.Mutex
	salt     uint64
}

// SystemGroup is a switch with only the system group, as the SNMPv3 agent
// answers it.
func SystemGroup() *Switch {
	s := &Switch{Name: "v3"}
	s.rec = []Varbind{
		{"1.3.6.1.2.1.1.1.0", Value{Type: OctetString, Bytes: []byte("A switch on SNMPv3")}},
		{"1.3.6.1.2.1.1.2.0", Value{Type: OID, Str: "1.3.6.1.4.1.9.6.1.90.10.1"}},
		{"1.3.6.1.2.1.1.3.0", Value{Type: TimeTicks, Uint: 123456}},
		{"1.3.6.1.2.1.1.4.0", Value{Type: OctetString, Bytes: []byte("lab")}},
		{"1.3.6.1.2.1.1.5.0", Value{Type: OctetString, Bytes: []byte("v3-switch")}},
		{"1.3.6.1.2.1.1.6.0", Value{Type: OctetString, Bytes: []byte("rack 1")}},
	}
	s.Reset(nil)
	return s
}

// StartV3 listens on 127.0.0.1:port (0 picks one).
func StartV3(sw *Switch, port int) (*V3Agent, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		return nil, err
	}
	a := &V3Agent{Port: conn.LocalAddr().(*net.UDPAddr).Port, sw: sw, conn: conn, start: time.Now(),
		engineID: []byte{0x80, 0x00, 0x1f, 0x88, 0x80, 0x5b, 0x0e, 0x22, 0x77, 0x31, 0x9a, 0x4c, 0x01}, keys: map[string]*v3UserKeys{}}
	for _, m := range V3Methods {
		u := V3User{Username: "user-" + m[0] + "-" + m[1], AuthProtocol: m[0], AuthKey: V3AuthKey, PrivProtocol: m[1], PrivKey: V3PrivKey}
		a.Users = append(a.Users, u)
		k := &v3UserKeys{V3User: u}
		if h, ok := v3Hashes[u.AuthProtocol]; ok {
			k.hash = h
			k.authKey = passwordToKey(h, []byte(u.AuthKey), a.engineID)
			if p, ok := v3Privs[u.PrivProtocol]; ok {
				key := passwordToKey(h, []byte(u.PrivKey), a.engineID)
				for len(key) < p.size {
					if p.blumenthal {
						d := h.new()
						d.Write(key)
						key = append(key, d.Sum(nil)...)
					} else {
						key = append(key, passwordToKey(h, key, a.engineID)...)
					}
				}
				k.privKey = key[:p.size]
			}
		}
		a.keys[u.Username] = k
	}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		buf := make([]byte, 65536)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if out := a.answer(append([]byte{}, buf[:n]...)); out != nil {
				conn.WriteToUDP(out, from)
			}
		}
	}()
	return a, nil
}

// Close stops the agent.
func (a *V3Agent) Close() {
	a.conn.Close()
	a.wg.Wait()
}

const (
	flagAuth       = 1
	flagPriv       = 2
	flagReportable = 4
	pduReport      = 0xa8
)

// The usmStats counters a REPORT carries.
const (
	statsUnsupportedSecLevels = "1.3.6.1.6.3.15.1.1.1.0"
	statsNotInTimeWindows     = "1.3.6.1.6.3.15.1.1.2.0"
	statsUnknownUserNames     = "1.3.6.1.6.3.15.1.1.3.0"
	statsUnknownEngineIDs     = "1.3.6.1.6.3.15.1.1.4.0"
	statsWrongDigests         = "1.3.6.1.6.3.15.1.1.5.0"
	statsDecryptionErrors     = "1.3.6.1.6.3.15.1.1.6.0"
)

// offset is where sub (a slice of buf) starts in buf.
func offset(buf, sub []byte) int { return cap(buf) - cap(sub) }

func (a *V3Agent) boots() int64 { return 1 }
func (a *V3Agent) time() int64  { return int64(time.Since(a.start)/time.Second) + 1000 }

func (a *V3Agent) answer(msg []byte) []byte {
	top, err := readTLV(msg, 0)
	if err != nil || top.tag != 0x30 {
		return nil
	}
	parts, err := children(top.body)
	if err != nil || len(parts) != 4 || readSigned(parts[0].body) != 3 {
		return nil
	}
	global, err := children(parts[1].body)
	if err != nil || len(global) != 4 || len(global[2].body) != 1 || readSigned(global[3].body) != 3 {
		return nil
	}
	msgID := readSigned(global[0].body)
	flags := global[2].body[0]
	usmSeq, err := readTLV(parts[2].body, 0)
	if err != nil {
		return nil
	}
	usm, err := children(usmSeq.body)
	if err != nil || len(usm) != 6 {
		return nil
	}
	user := string(usm[3].body)
	authParams, privParams := usm[4].body, usm[5].body
	level := flags & (flagAuth | flagPriv)

	report := func(oid string, u *v3UserKeys, lvl byte, requestID int64) []byte {
		return a.reply(msgID, lvl, u, user, pduReport, requestID, []Varbind{{oid, Value{Type: Counter32, Uint: 1}}})
	}
	// Discovery: no engine ID yet.
	if len(usm[0].body) == 0 || string(usm[0].body) != string(a.engineID) {
		return report(statsUnknownEngineIDs, nil, 0, requestIDOf(parts[3], level))
	}
	k, ok := a.keys[user]
	if !ok {
		return report(statsUnknownUserNames, nil, 0, requestIDOf(parts[3], level))
	}
	userLevel := byte(0)
	if k.authKey != nil {
		userLevel |= flagAuth
	}
	if k.privKey != nil {
		userLevel |= flagPriv
	}
	if level != userLevel {
		return report(statsUnsupportedSecLevels, nil, 0, requestIDOf(parts[3], 0))
	}
	if level&flagAuth != 0 {
		if len(authParams) != k.hash.mac {
			return report(statsWrongDigests, nil, 0, 0)
		}
		at := offset(msg, authParams)
		zeroed := append([]byte{}, msg...)
		for i := range authParams {
			zeroed[at+i] = 0
		}
		m := hmac.New(k.hash.new, k.authKey)
		m.Write(zeroed)
		if !hmac.Equal(m.Sum(nil)[:k.hash.mac], authParams) {
			return report(statsWrongDigests, nil, 0, 0)
		}
		boots, t := readSigned(usm[1].body), readSigned(usm[2].body)
		if boots != a.boots() || t < a.time()-150 || t > a.time()+150 {
			return report(statsNotInTimeWindows, k, flagAuth, 0)
		}
	}
	scoped := parts[3]
	if level&flagPriv != 0 {
		if scoped.tag != OctetString || len(privParams) != 8 {
			return report(statsDecryptionErrors, k, flagAuth, 0)
		}
		plain := a.crypt(k, readSigned(usm[1].body), readSigned(usm[2].body), privParams, scoped.body, false)
		if scoped, err = readTLV(plain, 0); err != nil {
			return report(statsDecryptionErrors, k, flagAuth, 0)
		}
	}
	sp, err := children(scoped.body)
	if err != nil || len(sp) != 3 {
		return nil
	}
	pdu, err := children(sp[2].body)
	if err != nil || len(pdu) != 4 {
		return nil
	}
	list, err := children(pdu[3].body)
	if err != nil {
		return nil
	}
	requestID := readSigned(pdu[0].body)
	var oids []string
	for _, vb := range list {
		kv, err := children(vb.body)
		if err != nil || len(kv) != 2 {
			return nil
		}
		oids = append(oids, readOID(kv[0].body))
	}
	var out []Varbind
	switch sp[2].tag {
	case pduGet:
		out = a.sw.Get(oids)
	case pduGetNext:
		out = a.sw.GetNext(oids)
	case pduGetBulk:
		out = a.sw.GetBulk(oids, int(readSigned(pdu[1].body)), int(readSigned(pdu[2].body)))
	default:
		return nil
	}
	return a.reply(msgID, level, k, user, pduResponse, requestID, out)
}

// requestIDOf is a plaintext scoped PDU's request ID (0 when it is
// encrypted or unreadable).
func requestIDOf(scoped node, level byte) int64 {
	if level&flagPriv != 0 || scoped.tag != 0x30 {
		return 0
	}
	sp, err := children(scoped.body)
	if err != nil || len(sp) != 3 {
		return 0
	}
	pdu, err := children(sp[2].body)
	if err != nil || len(pdu) != 4 {
		return 0
	}
	return readSigned(pdu[0].body)
}

// crypt is AES in CFB-128 with the IV of RFC 3826: boots, time, salt.
func (a *V3Agent) crypt(k *v3UserKeys, boots, t int64, salt, data []byte, encrypt bool) []byte {
	block, _ := aes.NewCipher(k.privKey)
	iv := make([]byte, 16)
	binary.BigEndian.PutUint32(iv[0:], uint32(boots))
	binary.BigEndian.PutUint32(iv[4:], uint32(t))
	copy(iv[8:], salt)
	out := make([]byte, len(data))
	if encrypt {
		cipher.NewCFBEncrypter(block, iv).XORKeyStream(out, data)
	} else {
		cipher.NewCFBDecrypter(block, iv).XORKeyStream(out, data)
	}
	return out
}

func (a *V3Agent) reply(msgID int64, level byte, k *v3UserKeys, user string, pduType byte, requestID int64, vbs []Varbind) []byte {
	var list [][]byte
	for _, vb := range vbs {
		list = append(list, tlv(0x30, tlv(OID, oidBytes(vb.OID)), encodeValue(vb.Value)))
	}
	pdu := tlv(pduType, tlv(Integer, signedBytes(requestID)), tlv(Integer, signedBytes(0)), tlv(Integer, signedBytes(0)), tlv(0x30, list...))
	scoped := tlv(0x30, tlv(OctetString, a.engineID), tlv(OctetString, nil), pdu)
	boots, t := a.boots(), a.time()
	var salt []byte
	if level&flagPriv != 0 {
		a.mu.Lock()
		a.salt++
		salt = make([]byte, 8)
		binary.BigEndian.PutUint64(salt, a.salt)
		a.mu.Unlock()
		scoped = tlv(OctetString, a.crypt(k, boots, t, salt, scoped, true))
	}
	var macLen int
	if level&flagAuth != 0 {
		macLen = k.hash.mac
	}
	usm := tlv(0x30, tlv(OctetString, a.engineID), tlv(Integer, signedBytes(boots)), tlv(Integer, signedBytes(t)),
		tlv(OctetString, []byte(user)), tlv(OctetString, make([]byte, macLen)), tlv(OctetString, salt))
	global := tlv(0x30, tlv(Integer, signedBytes(msgID)), tlv(Integer, signedBytes(65507)), tlv(OctetString, []byte{level}), tlv(Integer, signedBytes(3)))
	msg := tlv(0x30, tlv(Integer, signedBytes(3)), global, tlv(OctetString, usm), scoped)
	if macLen > 0 {
		m := hmac.New(k.hash.new, k.authKey)
		m.Write(msg)
		mac := m.Sum(nil)[:macLen]
		// The zeroed MAC field: find it after the user name in the header.
		hdr := tlv(OctetString, []byte(user))
		at := indexAfter(msg, hdr) + 2
		copy(msg[at:], mac)
	}
	return msg
}

// indexAfter is the offset just past the first occurrence of sub in b.
func indexAfter(b, sub []byte) int {
	for i := 0; i+len(sub) <= len(b); i++ {
		if string(b[i:i+len(sub)]) == string(sub) {
			return i + len(sub)
		}
	}
	return -1
}
