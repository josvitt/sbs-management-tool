package testswitch

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// What the switch decides itself after a SET, as .253 did it. Each hook runs
// with the store's lock held, so it uses put, remove and get.

// The switch's own answer to a save of running to startup: a copy row of
// running (2) to startup (3) set going marks the configuration saved, and
// the row finished (5).
const (
	copyTable = "1.3.6.1.4.1.9.6.1.101.87.2.1"
	savedOID  = "1.3.6.1.4.1.9.6.1.101.1.13.0"
	relayIf   = "1.3.6.1.4.1.9.6.1.101.38.28.1"
	relayList = "1.3.6.1.4.1.9.6.1.101.38.29.1"
	sshKeys   = "1.3.6.1.4.1.9.6.1.101.78.2.3.1"
	sshPrints = "1.3.6.1.4.1.9.6.1.101.78.2.5.1"
	vSSL      = "1.3.6.1.4.1.9.6.1.101.100"
	pingTable = "1.3.6.1.4.1.9.6.1.101.35.4.2.1"
	trTable   = "1.3.6.1.2.1.81.1"
)

var (
	tftpRe    = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.87\.2\.1\.(3|8)\.\d+$`)
	relayLsRe = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.38\.29\.1\.([3-6])\.1$`)
	relayRwRe = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.38\.28\.1\.3\.(\d+)$`)
	pingRe    = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.35\.4\.2\.1\.15\.(.+)$`)
	trRe      = regexp.MustCompile(`^1\.3\.6\.1\.2\.1\.81\.1\.2\.1\.27\.(.+)$`)
	copyRe    = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.87\.2\.1\.17\.(\d+)$`)
	sshKeyRe  = regexp.MustCompile(`^(\S+) ([A-Za-z0-9+/]+=*)$`)
)

// As .253 did on 3 Dec 2026: Ed25519 reported as ec (3).
var keyAlgorithm = map[string]int64{"ssh-rsa": 1, "ssh-dss": 2, "ssh-ed25519": 3}

func integer(n int64) Value  { return Value{Type: Integer, Int: n} }
func gauge(n uint64) Value   { return Value{Type: Gauge32, Uint: n} }
func counter(n uint64) Value { return Value{Type: Counter32, Uint: n} }
func octets(b []byte) Value  { return Value{Type: OctetString, Bytes: b} }
func isNum(v Value, n int64) bool {
	return (v.Type == Integer || v.Type == Counter32 || v.Type == Gauge32 || v.Type == TimeTicks) && v.Num() == n
}

// refuse: the recording sends no files, so a copy to or from TFTP (3) is
// refused at once, as a switch that cannot reach this machine would fail
// it, rather than left for the app's 90-second wait.
func refuse(vbs []Varbind) string {
	if why := fhsRefuse(vbs); why != "" {
		return why
	}
	for _, vb := range vbs {
		if tftpRe.MatchString(vb.OID) && isNum(vb.Value, 3) {
			return "InconsistentValue: the recorded switch sends no files over TFTP"
		}
		if vb.OID == ipdtAutoMask && !contiguous(vb.Value.Bytes) {
			// As .253 did on 15 Dec 2026 to 0.0.0.255.
			return "WrongValue: Error: The mask must be contiguous from the high order bit. eg 0.0.0.1 255.255.255.0"
		}
	}
	return ""
}

func afterSet(s *Switch, vbs []Varbind) {
	s.pnpAfterSet(vbs)
	s.sshKeysAfterSet(vbs)
	s.certsAfterSet(vbs)
	s.mgmdAfterSet(vbs)
	s.advsecAfterSet(vbs)
	s.fhsAfterSet(vbs)
	for _, vb := range vbs {
		if vb.OID == sntpRestore && isNum(vb.Value, 1) {
			s.restoreSntpServers()
		}
		s.relayAfterSet(vb)
		s.qosFreeAfterSet(vb)
		s.mstpAfterSet(vb)
		s.ipdtAfterSet(vb)
		s.ipAddrAfterSet(vb)
		s.smartportAfterSet(vb)
		if t := trRe.FindStringSubmatch(vb.OID); t != nil && isNum(vb.Value, 4) {
			// A traceroute, finished at once as .253 reported one to its
			// gateway: one hop, three probes answered.
			target, ok := s.get(trTable + ".2.1.4." + t[1])
			addr := octets([]byte{192, 0, 2, 254})
			if ok {
				addr = target
			}
			s.put(trTable+".3.1.1."+t[1], integer(2))
			s.put(trTable+".3.1.2."+t[1], gauge(1))
			s.put(trTable+".3.1.7."+t[1], gauge(3))
			for i, ms := range []uint64{10, 90, 30} {
				n := strconv.Itoa(i + 1)
				k := "." + t[1] + "." + n + ".1." + n
				s.put(trTable+".4.1.4"+k, integer(1))
				s.put(trTable+".4.1.5"+k, addr)
				s.put(trTable+".4.1.6"+k, gauge(ms))
				s.put(trTable+".4.1.7"+k, integer(1))
			}
		}
		if p := pingRe.FindStringSubmatch(vb.OID); p != nil && isNum(vb.Value, 4) {
			// A ping, finished at once, every echo answered in 1 to 3 ms.
			n := int64(1)
			if v, ok := s.get(pingTable + ".3." + p[1]); ok && v.Num() != 0 {
				n = v.Num()
			}
			s.put(pingTable+".8."+p[1], counter(uint64(n)))
			s.put(pingTable+".9."+p[1], counter(uint64(n)))
			s.put(pingTable+".10."+p[1], integer(1))
			s.put(pingTable+".11."+p[1], integer(2))
			s.put(pingTable+".12."+p[1], integer(3))
			s.put(pingTable+".13."+p[1], integer(1))
		}
		m := copyRe.FindStringSubmatch(vb.OID)
		if m == nil || !(isNum(vb.Value, 4) || isNum(vb.Value, 1)) {
			continue
		}
		col := func(c string) int64 {
			if v, ok := s.get(copyTable + "." + c + "." + m[1]); ok {
				return v.Num()
			}
			return -1
		}
		if col("7") == 2 && col("12") == 3 {
			s.put(copyTable+".14."+m[1], integer(5))
			s.put(savedOID, integer(1))
		}
	}
}

// DHCP relay on a VLAN: setting a VLAN's bit in the relay list makes the
// VLAN interface's relay row (ifIndex 100000 + VLAN - 1), and destroying
// that row clears the bit.
func (s *Switch) relayAfterSet(vb Varbind) {
	if l := relayLsRe.FindStringSubmatch(vb.OID); l != nil && vb.IsBytes() {
		part, _ := strconv.Atoi(l[1])
		part -= 3
		for i, by := range vb.Bytes {
			for b := 0; b < 8; b++ {
				if by&(0x80>>b) != 0 {
					s.put(relayIf+".3."+strconv.Itoa(100000+part*1024+i*8+b), integer(1))
				}
			}
		}
	}
	if r := relayRwRe.FindStringSubmatch(vb.OID); r != nil && isNum(vb.Value, 6) {
		n, _ := strconv.Atoi(r[1])
		off := n - 100000
		oid := relayList + "." + strconv.Itoa(3+off/1024) + ".1"
		if cur, ok := s.get(oid); ok && cur.IsBytes() {
			buf := append([]byte{}, cur.Bytes...)
			if i := (off % 1024) / 8; i < len(buf) {
				buf[i] &^= 0x80 >> (off % 8)
			}
			s.put(oid, octets(buf))
		}
	}
}

// SSH user keys: the switch lists a fingerprint for a user once the user's
// key fragments, joined, are a key it can read. The fingerprint table is
// made again from the fragments after every SET there.
func (s *Switch) sshKeysAfterSet(vbs []Varbind) {
	touched := false
	for _, vb := range vbs {
		if strings.HasPrefix(vb.OID, sshKeys+".") {
			touched = true
		}
	}
	if !touched {
		return
	}
	all := append([]string{}, s.sorted...)
	for _, oid := range all {
		if strings.HasPrefix(oid, sshPrints+".") {
			s.remove(oid)
		}
	}
	type frag struct {
		n    int
		text string
	}
	users := map[string][]frag{}
	var order []string
	for _, oid := range all {
		if !strings.HasPrefix(oid, sshKeys+".3.") {
			continue
		}
		parts := strings.Split(oid[len(sshKeys)+3:], ".")
		a := make([]int, len(parts))
		for i, p := range parts {
			a[i], _ = strconv.Atoi(p)
		}
		if len(a) < 2+a[0] {
			continue
		}
		ix := strings.Join(parts[:1+a[0]], ".")
		if _, ok := users[ix]; !ok {
			order = append(order, ix)
		}
		v, _ := s.get(oid)
		users[ix] = append(users[ix], frag{a[1+a[0]], string(v.Bytes)})
	}
	for _, ix := range order {
		list := users[ix]
		sort.SliceStable(list, func(i, j int) bool { return list[i].n < list[j].n })
		var joined strings.Builder
		for _, f := range list {
			joined.WriteString(f.text)
		}
		m := sshKeyRe.FindStringSubmatch(joined.String())
		if m == nil {
			continue
		}
		alg, ok := keyAlgorithm[m[1]]
		if !ok {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(m[2])
		if err != nil {
			continue
		}
		sum := md5.Sum(raw)
		h := hex.EncodeToString(sum[:])
		pairs := make([]string, 0, 16)
		for i := 0; i < len(h); i += 2 {
			pairs = append(pairs, h[i:i+2])
		}
		s.put(sshPrints+".2."+ix+".0", integer(alg))
		s.put(sshPrints+".4."+ix+".0", octets([]byte("MD5:"+strings.Join(pairs, ":"))))
	}
}

// HTTPS certificates: the export table keeps a slot's signing request
// (type 1) and certificate (type 2) as PEM in 160-character fragments from
// 0, as .253 did on 4 Dec 2026. Generation action 4 leaves a request (a
// fixed lab CSR); rlSslCertificateSave or Save2 copies the slot's import
// rows into its certificate.
func (s *Switch) putPEM(id int64, typ int, text string) {
	base := vSSL + ".2.1.4." + strconv.FormatInt(id, 10) + "." + strconv.Itoa(typ) + "."
	for _, oid := range append([]string{}, s.sorted...) {
		if strings.HasPrefix(oid, base) {
			s.remove(oid)
		}
	}
	for f, at := 0, 0; at < len(text); f, at = f+1, at+160 {
		end := at + 160
		if end > len(text) {
			end = len(text)
		}
		s.put(base+strconv.Itoa(f), octets([]byte(text[at:end])))
	}
}

func (s *Switch) certsAfterSet(vbs []Varbind) {
	for _, vb := range vbs {
		if vb.OID == vSSL+".1.1.12.1" && isNum(vb.Value, 4) {
			id := int64(1)
			if v, ok := s.get(vSSL + ".1.1.2.1"); ok && v.Num() != 0 {
				id = v.Num()
			}
			if csr, err := os.ReadFile(filepath.Join(s.root, "test", "fixtures", "certs", "sw.csr")); err == nil {
				s.putPEM(id, 1, string(csr))
			}
		}
		// Save (slot 1) or Save2 (slot 2), as .253 took Save2 = 2.
		if vb.OID == vSSL+".3.0" || vb.OID == vSSL+".9.0" {
			slot := vb.Num()
			pre := vSSL + ".6.1.4." + strconv.FormatInt(slot, 10) + ".1."
			type fr struct {
				n   int
				oid string
			}
			var frags []fr
			for _, oid := range s.sorted {
				if strings.HasPrefix(oid, pre) {
					n, _ := strconv.Atoi(oid[len(pre):])
					frags = append(frags, fr{n, oid})
				}
			}
			if len(frags) == 0 {
				continue
			}
			sort.SliceStable(frags, func(i, j int) bool { return frags[i].n < frags[j].n })
			var b strings.Builder
			for _, f := range frags {
				v, _ := s.get(f.oid)
				b.Write(v.Bytes)
			}
			s.putPEM(slot, 2, b.String())
		}
	}
}

// Cisco Plug and Play, as .253 did on 9 Dec 2026 (4.1.9.92): the static
// "next" row's admin state disable (1) with its owner static (2) in one PDU
// turns PnP off at once (both rows of both tables read disable, owner
// static, and rlPNPState disabled); disable alone is taken and changes
// nothing in force; enable (0) turns it back on, owner default, looking for
// its server again.
const (
	pnpParams = "1.3.6.1.4.1.9.6.1.101.234.1.1"
	pnpStatic = "1.3.6.1.4.1.9.6.1.101.234.6.1"
	pnpState  = "1.3.6.1.4.1.9.6.1.101.234.4.0"
)

var pnpSettingRe = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.234\.6\.1\.([2-9]|1[0-9]|2[0-7])\.1$`)

func (s *Switch) pnpAfterSet(vbs []Varbind) {
	admin, owner := int64(-1), int64(-1)
	for _, vb := range vbs {
		// A setting on row 1 (next): the switch shows it on row 2 and in
		// both rows of the table in force at once (as .253 did between
		// sessions). Owner delete (5) is the default again: owner default
		// (1), and a transport owner delete empties the server.
		if m := pnpSettingRe.FindStringSubmatch(vb.OID); m != nil && m[1] != "13" {
			col, _ := strconv.Atoi(m[1])
			v := vb.Value
			if col%2 == 0 && col != 2 && isNum(v, 5) {
				v = integer(1)
				if col == 4 {
					s.put(pnpStatic+".2.1", integer(0))
					s.put(pnpStatic+".2.2", integer(0))
					s.put(pnpStatic+".3.1", octets(nil))
					s.put(pnpStatic+".3.2", octets(nil))
				}
				if col == 12 {
					s.put(pnpStatic+".11.1", octets(nil))
					s.put(pnpStatic+".11.2", octets(nil))
				}
			}
			s.put(pnpStatic+"."+m[1]+".1", v)
			s.put(pnpStatic+"."+m[1]+".2", v)
			s.put(pnpParams+"."+m[1]+".1", v)
			s.put(pnpParams+"."+m[1]+".2", v)
		}
		switch vb.OID {
		case pnpStatic + ".28.1":
			admin = vb.Value.Num()
		case pnpStatic + ".29.1":
			owner = vb.Value.Num()
		}
	}
	put := func(a, o, st int64) {
		for _, t := range []string{pnpParams, pnpStatic} {
			for _, row := range []string{".1", ".2"} {
				s.put(t+".28"+row, integer(a))
				s.put(t+".29"+row, integer(o))
			}
		}
		s.put(pnpState, integer(st))
	}
	switch {
	case admin == 1 && owner == 2:
		put(1, 2, 5)
	case admin == 0:
		put(0, 1, 1)
	}
}

// rlSntpRestoreDefaultServers: every server added by hand removed and the
// switch's own put back, which on .253 are the recording's servers.
const sntpRestore = "1.3.6.1.4.1.9.6.1.101.92.2.2.19.0"

var sntpServerTables = []string{"1.3.6.1.4.1.9.6.1.101.92.2.2.17.1.", "1.3.6.1.4.1.9.6.1.101.92.2.2.18.1."}

func (s *Switch) restoreSntpServers() {
	under := func(oid string) bool {
		for _, t := range sntpServerTables {
			if strings.HasPrefix(oid, t) {
				return true
			}
		}
		return false
	}
	recorded := map[string]Value{}
	for _, vb := range s.rec {
		if under(vb.OID) {
			recorded[vb.OID] = vb.Value
		}
	}
	var gone []string
	for _, oid := range s.sorted {
		if _, ok := recorded[oid]; under(oid) && !ok {
			gone = append(gone, oid)
		}
	}
	for _, oid := range gone {
		s.remove(oid)
	}
	for oid, v := range recorded {
		s.put(oid, v)
	}
}

// qosFreeRe is a QoS row made with createAndGo: the ACL (7, status .4),
// class map (9, .13), policer (10, .8) or policy map (11, .3) table. As
// .253 did, the free index for that table (rlQosFreeIndexesTable) moves on
// past the new row.
var qosFreeRe = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.88\.(7\.1\.4|9\.1\.13|10\.1\.8|11\.1\.3)\.(\d+)$`)

var qosFreeTable = map[string]string{"7.1.4": "4", "9.1.13": "5", "10.1.8": "7", "11.1.3": "6"}

func (s *Switch) qosFreeAfterSet(vb Varbind) {
	m := qosFreeRe.FindStringSubmatch(vb.OID)
	if m == nil || !isNum(vb.Value, 4) {
		return
	}
	ix, _ := strconv.ParseInt(m[2], 10, 64)
	oid := "1.3.6.1.4.1.9.6.1.101.88.25.1.2." + qosFreeTable[m[1]]
	if v, ok := s.get(oid); ok && v.Num() <= ix {
		s.put(oid, integer(ix+1))
	}
}

// IP device tracking on a port, as .253 did it on 15 Dec 2026: a probe
// count (column 4) or interval (6) of -1 takes the global value and clears
// the column after it ("user defined", 2); any other value sets it (1).
const (
	ipdtRoot     = "1.3.6.1.4.1.9.6.1.101.251"
	ipdtAutoMask = ipdtRoot + ".5.1.5.1"
)

var ipdtPortRe = regexp.MustCompile(`^1\.3\.6\.1\.4\.1\.9\.6\.1\.101\.251\.6\.1\.([46])\.(\d+)$`)

func (s *Switch) ipdtAfterSet(vb Varbind) {
	m := ipdtPortRe.FindStringSubmatch(vb.OID)
	if m == nil {
		return
	}
	set, global := "5", ipdtRoot+".2.0"
	if m[1] == "6" {
		set, global = "7", ipdtRoot+".3.0"
	}
	if vb.Value.Num() == -1 {
		if g, ok := s.get(global); ok {
			s.put(vb.OID, integer(g.Num()))
		}
		s.put(ipdtRoot+".6.1."+set+"."+m[2], integer(2))
		return
	}
	s.put(ipdtRoot+".6.1."+set+"."+m[2], integer(1))
}

// contiguous: a network mask whose ones all come first (255.255.255.0).
func contiguous(b []byte) bool {
	zero := false
	for _, x := range b {
		for i := 7; i >= 0; i-- {
			if x&(1<<i) == 0 {
				zero = true
			} else if zero {
				return false
			}
		}
	}
	return len(b) == 4
}

// rsIpAdEntStatus (CISCOSB-ip, rsIpAddressTable) set to invalid(2) takes
// the address away: .253 lists no row for it afterwards (admin-extras-probe,
// 15 Dec 2026, the Bluetooth interface's address).
const ipAdStatus = "1.3.6.1.4.1.9.6.1.101.26.1.1.6."

func (s *Switch) ipAddrAfterSet(vb Varbind) {
	if !strings.HasPrefix(vb.OID, ipAdStatus) || !isNum(vb.Value, 2) {
		return
	}
	ip := strings.TrimPrefix(vb.OID, ipAdStatus)
	for c := 1; c <= 12; c++ {
		s.remove("1.3.6.1.4.1.9.6.1.101.26.1.1." + strconv.Itoa(c) + "." + ip)
	}
}

// Keys and passwords of the advanced Security pages: the switch keeps a
// key's MD5 digest (shown as 32 hex characters) in the column next to it,
// as .253 did on 15 Dec 2026, and never shows the key back. A password
// change on a remote SSH server fails at once: the recording reaches none. Supplicant
// credentials are made in the pending table; activating (rldot1xSupplicant
// CredentialActivateConfiguration = 1) makes the active table its copy.
var digestOf = []struct{ key, digest string }{
	{"1.3.6.1.4.1.9.6.1.101.226.4.0", "1.3.6.1.4.1.9.6.1.101.226.5.0"},
	{"1.3.6.1.4.1.9.6.1.101.247.5.0", "1.3.6.1.4.1.9.6.1.101.247.6.0"},
	{"1.3.6.1.4.1.9.6.1.101.226.10.1.2.", "1.3.6.1.4.1.9.6.1.101.226.10.1.3."},
	{"1.3.6.1.4.1.9.6.1.101.226.11.1.3.", "1.3.6.1.4.1.9.6.1.101.226.11.1.4."},
	{"1.3.6.1.4.1.9.6.1.101.247.1.1.3.", "1.3.6.1.4.1.9.6.1.101.247.1.1.4."},
}

const (
	suppPending  = "1.3.6.1.4.1.9.6.1.101.95.32.1."
	suppActive   = "1.3.6.1.4.1.9.6.1.101.95.33.1."
	suppActivate = "1.3.6.1.4.1.9.6.1.101.95.31.0"
	sshPwChange  = "1.3.6.1.4.1.9.6.1.101.78.3.7.1."
)

func (s *Switch) advsecAfterSet(vbs []Varbind) {
	for _, vb := range vbs {
		for _, d := range digestOf {
			if vb.OID != d.key && !(strings.HasSuffix(d.key, ".") && strings.HasPrefix(vb.OID, d.key)) {
				continue
			}
			s.remove(vb.OID)
			dig := d.digest + strings.TrimPrefix(vb.OID, d.key)
			if len(vb.Value.Bytes) == 0 {
				s.put(dig, octets(nil))
			} else {
				sum := md5.Sum(vb.Value.Bytes)
				s.put(dig, octets([]byte(hex.EncodeToString(sum[:]))))
			}
		}
		if strings.HasPrefix(vb.OID, sshPwChange+"5.") {
			// A password change on a remote SSH server: the recording
			// reaches no server, so the switch's answer is failed (3).
			ix := strings.TrimPrefix(vb.OID, sshPwChange+"5.")
			s.remove(sshPwChange + "4." + ix)
			s.remove(vb.OID)
			s.put(sshPwChange+"6."+ix, integer(3))
			s.put(sshPwChange+"7."+ix, octets([]byte("SSH connection to the server failed")))
		}
		if vb.OID == suppActivate && isNum(vb.Value, 1) {
			for _, oid := range append([]string{}, s.sorted...) {
				if strings.HasPrefix(oid, suppActive) {
					s.remove(oid)
				}
			}
			for _, oid := range append([]string{}, s.sorted...) {
				if !strings.HasPrefix(oid, suppPending+"5.") {
					continue
				}
				ix := strings.TrimPrefix(oid, suppPending+"5.")
				for from, to := range map[string]string{"2": "1", "3": "2"} {
					if v, ok := s.get(suppPending + from + "." + ix); ok {
						s.put(suppActive+to+"."+ix, v)
					}
				}
				if v, ok := s.get(suppPending + "4." + ix); ok && len(v.Bytes) > 0 {
					sum := md5.Sum(v.Bytes)
					s.put(suppActive+"4."+ix, octets([]byte(hex.EncodeToString(sum[:]))))
				}
			}
		}
	}
}
