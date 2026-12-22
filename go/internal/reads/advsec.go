package reads

import (
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// The advanced Security pages (the switch's Security chapter): RADIUS
// Server (CISCOSB-RADIUSSRV, vendor .226, and RADIUS-AUTH-SERVER-MIB /
// RADIUS-ACC-SERVER-MIB for its statistics), Dynamic Authorization Server
// (CISCOSB-RADIUS-COA, .247), Key Management (CISCOSB-DIGITALKEYMANAGE,
// .86), Secure Sensitive Data (CISCOSB-SECSD, .209), SSH Client
// (CISCOSB-SSH .78.3, and the source address selection table .26.35),
// FIPS (.100.17), Certificate Settings (.100.13, .100.14), Supplicant
// Credentials and Locked Clients (CISCOSB-DOT1X, .95) and Web
// Authentication Customization (CISCOSB-WBA, .230). A secret column (a
// key, a password) is never read: only its MD5 digest where the switch
// keeps one. docs/SWITCH-NOTES.md, "Advanced Security pages", says what was
// proven.

const (
	radServ      = V + ".226"
	radServGroup = radServ + ".9.1"  // INDEX { name }
	radServUser  = radServ + ".10.1" // INDEX { name }
	radServNas   = radServ + ".11.1" // INDEX { InetAddressType, InetAddress }
	radServRej   = radServ + ".17.1" // INDEX { serial }
	radServAcct  = radServ + ".18.1" // INDEX { serial }
	radServUnk   = radServ + ".19.1" // INDEX { serial }
	radAuthServ  = "1.3.6.1.2.1.67.1.1.1.1"
	radAccServ   = "1.3.6.1.2.1.67.2.1.1.1"
	coa          = V + ".247"
	coaClient    = coa + ".1.1"  // INDEX { InetAddressType, InetAddress }
	keyChainMng  = V + ".86.2.1" // INDEX { chain name, key id }
	secSd        = V + ".209"
	sshClient    = V + ".78.3"
	sshTrusted   = sshClient + ".10.1" // INDEX { type, address, fingerprint }
	sshPwChange  = sshClient + ".7.1"  // INDEX { type, address }
	srcSelect    = V + ".26.35.1"      // INDEX IMPLIED { application }
	fipsModeOID  = V + ".100.17.0"
	caDisplay    = V + ".100.13.1" // INDEX { type, owner, name }
	caRevoke     = V + ".100.14.1" // INDEX { issuer, serial }
	suppPending  = V + ".95.32.1"  // INDEX { name }
	suppActive   = V + ".95.33.1"  // INDEX { name }
	suppActivate = V + ".95.31.0"
	lockedTable  = V + ".95.28.1" // INDEX { port, MAC }
	unauthVlans  = V + ".95.7.1"  // rldot1xUnAuthenticatedVlanTable, INDEX { VLAN }: a row = no 802.1X on that VLAN
	unauthVlanOK = V + ".95.6.0"  // rldot1xUnAuthenticatedVlanSupported
	wbaImageInfo = V + ".230.4.1"
	wbaData      = V + ".230.3.1"
)

var (
	coaStripWords   = map[int]string{0: "none", 1: "left-to-right", 2: "right-to-left"}
	CoaDelimiters   = map[int]string{1: "@", 2: "-", 3: "/", 4: "\\", 5: "#", 6: "$", 7: "%"}
	acctEventWords  = map[int]string{2: "Reboot", 3: "Date/Time Changed", 4: "Start", 5: "Stop"}
	acctAuthWords   = map[int]string{0: "None", 1: "RADIUS", 2: "Local", 3: "Remote"}
	rejEventWords   = map[int]string{2: "Reboot", 3: "Date/Time Changed", 4: "Rejected"}
	rejUserWords    = map[int]string{0: "None", 1: "802.1X", 2: "Login"}
	rejReasonWords  = map[int]string{1: "Unknown user", 2: "Illegal password", 3: "Not allowed time", 4: "EAP method not supported", 5: "Privilege level not allowed"}
	unkNasWords     = map[int]string{2: "Reboot", 3: "Date/Time Changed", 4: "Unknown NAS"}
	termReasonWords = map[int]string{1: "User request", 2: "Lost carrier", 3: "Lost service", 4: "Idle timeout", 5: "Session timeout", 6: "Admin reset",
		7: "Admin reboot", 8: "Port error", 9: "NAS error", 10: "NAS request", 11: "NAS reboot", 12: "Port unneeded", 13: "Port preempted",
		14: "Port suspended", 15: "Service unavailable", 16: "Callback", 17: "User error", 18: "Host request"}
	sshClientMethods = map[int]string{1: "rsa", 2: "dsa", 3: "password", 4: "ec"}
	sshClientAlgs    = []KV{{"mac", sshClient + ".13.0"}, {"enc", sshClient + ".14.0"}, {"kex", sshClient + ".15.0"}, {"hostkey", sshClient + ".16.0"}}
	caTypeWords      = map[int]string{1: "signer", 2: "Static", 3: "Dynamic"}
	ssdUserWords     = map[int]string{1: "user", 2: "Default User", 3: "Level 15", 4: "All"}
	ssdChannelWords  = map[int]string{1: "Secure XML SNMP", 2: "Secure", 3: "Insecure", 4: "Insecure XML SNMP"}
	ssdReadWords     = map[int]string{1: "Exclude", 2: "Encrypted", 3: "Plaintext"}
	ssdPermitWords   = map[int]string{1: "Exclude", 2: "Encrypted Only", 3: "Plaintext Only", 4: "Both"}
)

// parseInetIndex reads an InetAddressType and a length-prefixed InetAddress out
// of an index at i: the address as text, its type and where it ends.
func parseInetIndex(ix []int, i int) (string, int, int, bool) {
	if i+1 >= len(ix) {
		return "", 0, i, false
	}
	t, n := ix[i], ix[i+1]
	if i+2+n > len(ix) {
		return "", 0, i, false
	}
	b := make([]byte, n)
	for j := range b {
		b[j] = byte(ix[i+2+j])
	}
	return inetBytesText(t, b), t, i + 2 + n, true
}

// inetBytesText is an InetAddress as text: IPv4, IPv6 (zone dropped) or a name.
func inetBytesText(t int, b []byte) string {
	switch {
	case (t == 1 && len(b) == 4) || (t == 2 && len(b) == 16):
		return net.IP(b).String()
	case t == 4 && len(b) == 20:
		return net.IP(b[:16]).String()
	case t == 16:
		return string(b)
	}
	return strings.ToUpper(hex.EncodeToString(b))
}

// md5Text is an MD5 digest the switch keeps for a secret, as hexadecimal,
// or "" when there is none.
func md5Text(v any) string {
	b := BytesOf(v)
	if len(b) == 0 {
		return ""
	}
	if printable(b) {
		return string(b)
	}
	return hex.EncodeToString(b)
}

// impliedIndex is a string as its bytes alone, with no length first: the
// RADIUS server's group and user tables are indexed so on .253 (4.1.9.92),
// though their MIB does not say IMPLIED. Given a length first, the switch
// takes the length byte as the name's first character.
func impliedIndex(s string) string { return joinInts(bytesToInts([]byte(s)), ".") }

func printable(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return len(b) > 0
}

// dateAndTime is an SNMP DateAndTime as "YYYY-MM-DD HH:MM:SS", "" for the
// all-zero start of time and "infinite" for the all-ones end.
func dateAndTime(v any) string {
	b := BytesOf(v)
	if len(b) < 7 {
		return ""
	}
	allFF, allZero := true, true
	for _, x := range b[:7] {
		allFF = allFF && x == 0xff
		allZero = allZero && x == 0
	}
	switch {
	case allFF:
		return "infinite"
	case allZero:
		return ""
	}
	y := int(b[0])<<8 | int(b[1])
	return fmt.Sprintf("%04d-%02d-%02d %02d:%02d:%02d", y, b[2], b[3], b[4], b[5], b[6])
}

// switchTime is a DateAndTime or a text stamp the RADIUS server logs keep.
func switchTime(v any) string {
	if t := dateAndTime(v); t != "" && t != "infinite" {
		return t
	}
	return Text(v)
}

func intOr0(v any) int { return int(Number(v)) }

func (r *R) readRadiusServer() M {
	s, _ := r.GetScalars([]KV{{"on", radServ + ".1.0"}, {"acct", radServ + ".2.0"}, {"auth", radServ + ".3.0"}, {"md5", radServ + ".5.0"},
		{"tAcct", radServ + ".6.0"}, {"tFail", radServ + ".7.0"}, {"tOK", radServ + ".8.0"}}, 0)
	out := M{"enabled": Truth(s["on"]), "authPort": Num(s["auth"]), "acctPort": Num(s["acct"]), "defaultKeyMd5": md5Text(s["md5"]),
		"traps": M{"accounting": Truth(s["tAcct"]), "authFailure": Truth(s["tFail"]), "authSuccess": Truth(s["tOK"])}}
	nas := L{}
	rows, _ := r.WalkColumns(radServNas, []int{4, 5, 6})
	for _, w := range rows {
		addr, _, _, ok := parseInetIndex(w.Index, 0)
		if !ok {
			continue
		}
		nas = append(nas, M{"key": w.Key, "address": addr, "keyMd5": md5Text(w.Cols[4]), "useDefault": Truthy(Truth(w.Cols[6]))})
	}
	groups := L{}
	rows, _ = r.WalkColumns(radServGroup, []int{2, 3, 6, 7, 8})
	for _, w := range rows {
		name := string(intsToBytes(w.Index))
		g := M{"key": w.Key, "name": name, "privilege": Num(w.Cols[6]), "timeRange": Text(w.Cols[7]), "vlan": nil, "vlanName": Text(w.Cols[3])}
		if v := intOr0(w.Cols[2]); v > 0 {
			g["vlan"] = v
		}
		groups = append(groups, g)
	}
	users := L{}
	rows, _ = r.WalkColumns(radServUser, []int{3, 4, 5})
	for _, w := range rows {
		name := string(intsToBytes(w.Index))
		users = append(users, M{"key": w.Key, "name": name, "group": Text(w.Cols[4]), "passwordMd5": md5Text(w.Cols[3])})
	}
	acct := L{}
	rows, _ = r.WalkColumns(radServAcct, []int{2, 3, 4, 5, 7, 8, 9, 10, 11, 12})
	for _, w := range rows {
		acct = append(acct, M{"key": w.Key, "user": Text(w.Cols[2]), "event": Named(acctEventWords, w.Cols[4]), "method": Named(acctAuthWords, w.Cols[3]),
			"nas": inetBytesText(intOr0(w.Cols[8]), BytesOf(w.Cols[9])), "nasPort": Num(w.Cols[10]), "userAddress": Text(w.Cols[11]),
			"time": switchTime(w.Cols[5]), "sessionSec": Num(w.Cols[7]), "termination": NamedOrNil(termReasonWords, w.Cols[12])})
	}
	rej := L{}
	rows, _ = r.WalkColumns(radServRej, []int{2, 3, 4, 5, 7, 8, 9, 10, 11})
	for _, w := range rows {
		rej = append(rej, M{"key": w.Key, "event": Named(rejEventWords, w.Cols[4]), "user": Text(w.Cols[2]), "userType": Named(rejUserWords, w.Cols[3]),
			"reason": NamedOrNil(rejReasonWords, w.Cols[11]), "time": switchTime(w.Cols[5]), "nas": inetBytesText(intOr0(w.Cols[7]), BytesOf(w.Cols[8])),
			"nasPort": Num(w.Cols[9]), "userAddress": Text(w.Cols[10])})
	}
	unk := L{}
	rows, _ = r.WalkColumns(radServUnk, []int{2, 3, 5, 9})
	for _, w := range rows {
		unk = append(unk, M{"key": w.Key, "event": Named(unkNasWords, w.Cols[2]), "address": inetBytesText(intOr0(w.Cols[5]), BytesOf(w.Cols[9])), "time": switchTime(w.Cols[3])})
	}
	out["nas"], out["groups"], out["users"], out["accounting"], out["rejected"], out["unknownNas"] = nas, groups, users, acct, rej, unk
	return out
}

// RadiusServerStatNames are the RADIUS server's counters, in the switch's
// page order: RADIUS-AUTH-SERVER-MIB (.67.1.1.1.1) then RADIUS-ACC-SERVER-MIB
// (.67.2.1.1.1), by sub-identifier.
var RadiusServerStatNames = []struct {
	Name, Base string
	Sub        int
}{
	{"authRequests", radAuthServ, 5}, {"authUnknownAddresses", radAuthServ, 6}, {"authDuplicates", radAuthServ, 7},
	{"accepts", radAuthServ, 8}, {"rejects", radAuthServ, 9}, {"challenges", radAuthServ, 10},
	{"authMalformed", radAuthServ, 11}, {"authBadAuthenticators", radAuthServ, 12}, {"authDropped", radAuthServ, 13},
	{"authUnknownTypes", radAuthServ, 14},
	{"acctRequests", radAccServ, 5}, {"acctUnknownAddresses", radAccServ, 6}, {"acctDuplicates", radAccServ, 7},
	{"acctResponses", radAccServ, 8}, {"acctMalformed", radAccServ, 9}, {"acctBadAuthenticators", radAccServ, 10},
	{"acctDropped", radAccServ, 11}, {"acctNoRecord", radAccServ, 12}, {"acctUnknownTypes", radAccServ, 13},
}

func (r *R) readRadiusStats() M {
	var kv []KV
	for _, n := range RadiusServerStatNames {
		kv = append(kv, KV{n.Name, n.Base + "." + strconv.Itoa(n.Sub) + ".0"})
	}
	s, _ := r.GetScalars(kv, 0)
	out := M{}
	for _, n := range RadiusServerStatNames {
		out[n.Name] = Num(s[n.Name])
	}
	return out
}

func (r *R) readDas() M {
	s, _ := r.GetScalars([]KV{{"port", coa + ".4.0"}, {"md5", coa + ".6.0"}, {"ignoreKey", coa + ".7.0"}, {"stamp", coa + ".8.0"},
		{"strip", coa + ".9.0"}, {"delim", coa + ".10.0"}, {"ignoreDisable", coa + ".11.0"}, {"ignoreBounce", coa + ".12.0"}}, 0)
	not := func(v any) any {
		if v == nil {
			return nil
		}
		return !Truthy(Truth(v))
	}
	clients := L{}
	rows, _ := r.WalkColumns(coaClient, []int{4, 6, 7})
	for _, w := range rows {
		addr, _, _, ok := parseInetIndex(w.Index, 0)
		if !ok {
			continue
		}
		clients = append(clients, M{"key": w.Key, "address": addr, "keyMd5": md5Text(w.Cols[4]), "ignoreNasId": Truthy(Truth(w.Cols[7]))})
	}
	return M{"enforceServerKey": not(s["ignoreKey"]), "enforceTimestamp": Truth(s["stamp"]), "handleDisablePort": not(s["ignoreDisable"]),
		"handleBouncePort": not(s["ignoreBounce"]), "defaultKeyMd5": md5Text(s["md5"]), "port": Num(s["port"]),
		"stripping": NamedOrNil(coaStripWords, s["strip"]), "delimiter": NamedOrNil(CoaDelimiters, s["delim"]), "clients": clients}
}

func (r *R) readKeyChains() L {
	out := L{}
	rows, _ := r.WalkColumns(keyChainMng, []int{5, 6, 7, 8, 9, 10, 11})
	for _, w := range rows {
		name, at, ok := lenString(w.Index, 0)
		if !ok || at >= len(w.Index) {
			continue
		}
		out = append(out, M{"key": w.Key, "chain": name, "id": w.Index[at],
			"accept": M{"start": dateAndTime(w.Cols[5]), "end": dateAndTime(w.Cols[8]), "valid": Truthy(Truth(w.Cols[9]))},
			"send":   M{"start": dateAndTime(w.Cols[6]), "end": dateAndTime(w.Cols[7]), "valid": Truthy(Truth(w.Cols[10]))}})
	}
	return out
}

func (r *R) readSshClient() M {
	kv := append([]KV{{"user", sshClient + ".1.0"}, {"method", sshClient + ".5.0"}, {"serverAuth", sshClient + ".11.0"}, {"defaultKey", sshClient + ".12.0"}}, sshClientAlgs...)
	s, _ := r.GetScalars(kv, 0)
	algs := M{}
	for _, a := range sshAlgorithms {
		if b, ok := s[a.kind].([]byte); ok {
			list := L{}
			for _, n := range b {
				if name, ok := a.names[int(n)]; ok {
					list = append(list, name)
				}
			}
			algs[a.kind] = list
		} else {
			algs[a.kind] = nil
		}
	}
	keys := L{}
	fp, _ := r.WalkColumns(sshClient+".4.1", []int{3})
	byAlg := map[int]M{}
	for _, w := range fp {
		if len(w.Index) != 2 {
			continue
		}
		k, ok := byAlg[w.Index[0]]
		if !ok {
			k = M{"type": strings.ToUpper(sshKeyAlgorithm[w.Index[0]]), "md5": "", "bubbleBabble": ""}
			byAlg[w.Index[0]] = k
			keys = append(keys, k)
		}
		if w.Index[1] == 0 {
			k["md5"] = Text(w.Cols[3])
		} else {
			k["bubbleBabble"] = Text(w.Cols[3])
		}
	}
	def := Number(s["defaultKey"])
	for _, k := range keys {
		m := k.(M)
		m["source"] = "User Defined"
		if def == 99 || (def == 3 && (m["type"] == "RSA" || m["type"] == "DSA")) || (def == 1 && m["type"] == "RSA") || (def == 2 && m["type"] == "DSA") || (def == 4 && m["type"] == "EC") {
			m["source"] = "Auto Generated"
		}
	}
	trusted := L{}
	rows, _ := r.WalkColumns(sshTrusted, []int{4})
	for _, w := range rows {
		addr, _, at, ok := parseInetIndex(w.Index, 0)
		if !ok {
			continue
		}
		// The MD5 fingerprint, a length and 16 bytes.
		var f []string
		if at < len(w.Index) {
			for _, x := range w.Index[at+1:] {
				f = append(f, fmt.Sprintf("%02x", x))
			}
		}
		trusted = append(trusted, M{"key": w.Key, "address": addr, "fingerprint": strings.Join(f, ":")})
	}
	src := M{"v4": nil, "v6": nil}
	if rows, err := r.GetRows(srcSelect, []int{2, 3}, []string{"115.115.104"}); err == nil && len(rows) == 1 {
		src["v4"], src["v6"] = Num(rows[0].Cols[2]), Num(rows[0].Cols[3])
	}
	return M{"username": Text(s["user"]), "method": NamedOrNil(sshClientMethods, s["method"]), "keys": keys,
		"serverAuth": s["serverAuth"] != nil && Number(s["serverAuth"]) == 1, "algorithms": algs, "trusted": trusted, "source": src}
}

func (r *R) readSupplicants() L {
	out := L{}
	rows, _ := r.WalkColumns(suppActive, []int{1, 2, 4})
	for _, w := range rows {
		name, _, ok := lenString(w.Index, 0)
		if !ok {
			continue
		}
		out = append(out, M{"key": w.Key, "name": name, "username": Text(w.Cols[2]), "description": Text(w.Cols[1]), "passwordMd5": md5Text(w.Cols[4])})
	}
	return out
}

func (r *R) readLocked() L {
	out := L{}
	rows, _ := r.WalkColumns(lockedTable, []int{3})
	for _, w := range rows {
		if len(w.Index) != 7 {
			continue
		}
		out = append(out, M{"key": w.Key, "ifIndex": w.Index[0], "mac": macOfInts(w.Index[1:]), "remainingSec": Num(w.Cols[3])})
	}
	return out
}

func (r *R) readRevocations() L {
	out := L{}
	rows, _ := r.WalkColumns(caRevoke, []int{3})
	for _, w := range rows {
		issuer, at, ok := lenString(w.Index, 0)
		if !ok {
			continue
		}
		serial, _, ok := lenString(w.Index, at)
		if !ok {
			continue
		}
		out = append(out, M{"key": w.Key, "issuer": issuer, "serial": serial})
	}
	return out
}

func (r *R) readSsd() M {
	rules := L{}
	rows, _ := r.WalkColumns(secSd+".1.1", []int{4, 5, 6, 8})
	for _, w := range rows {
		if len(w.Index) < 2 {
			continue
		}
		name, at, ok := lenString(w.Index, 1)
		if !ok || at >= len(w.Index) {
			continue
		}
		user := Named(ssdUserWords, w.Index[0])
		if w.Index[0] == 1 {
			user = name
		}
		rules = append(rules, M{"key": w.Key, "user": user, "channel": Named(ssdChannelWords, w.Index[at]),
			"permission": Named(ssdPermitWords, w.Cols[5]), "readMode": Named(ssdReadWords, w.Cols[4]), "isDefault": Truthy(Truth(w.Cols[6]))})
	}
	s, _ := r.GetScalars([]KV{{"pass", secSd + ".6.0"}, {"integrity", secSd + ".7.0"}, {"session", secSd + ".3.0"}}, 0)
	shared := s["pass"] != nil || s["integrity"] != nil || len(rules) > 0
	out := M{"shared": shared, "rules": rules}
	if shared {
		out["passphraseControl"] = NamedOrNil(map[int]string{1: "restricted", 2: "unrestricted"}, s["pass"])
		out["integrity"] = Truth(s["integrity"])
	}
	return out
}

func (r *R) readWba() M {
	images, _ := r.WalkColumns(wbaImageInfo, []int{2, 3})
	data, _ := r.WalkColumns(wbaData, []int{3})
	list := L{}
	for _, w := range images {
		list = append(list, M{"name": Text(w.Cols[2]), "size": Num(w.Cols[3])})
	}
	return M{"images": list, "customText": len(data) > 0}
}

// ReadAdvsec is the advanced Security pages' reader.
// readUnauthVlans is the VLAN Authentication Table's exceptions: the VLANs
// where 802.1X does not ask (Authentication off). Every other VLAN asks.
// Nil when the switch does not have the table.
func (r *R) readUnauthVlans(supported any) any {
	if supported != nil && Number(supported) != 1 {
		return nil
	}
	out := L{}
	rows, _ := r.WalkColumns(unauthVlans, []int{1})
	for _, w := range rows {
		if len(w.Index) == 1 && Number(w.Cols[1]) == RowActive {
			out = append(out, w.Index[0])
		}
	}
	return out
}

func (r *R) ReadAdvsec() (any, error) {
	fips, _ := r.GetScalars([]KV{{"fips", fipsModeOID}, {"unauthOK", unauthVlanOK}}, 0)
	return M{"radiusServer": r.readRadiusServer(), "radiusStats": r.readRadiusStats(), "das": r.readDas(),
		"keyChains": r.readKeyChains(), "sshClient": r.readSshClient(), "supplicants": r.readSupplicants(),
		"locked": r.readLocked(), "vlansNoAuth": r.readUnauthVlans(fips["unauthOK"]), "revocations": r.readRevocations(), "ssd": r.readSsd(), "wba": r.readWba(),
		"fips": NamedOrNil(map[int]string{1: "enabled", 2: "disabled"}, fips["fips"])}, nil
}

// ReadCaCertificates is the CA Certificate Settings table, read when the
// page is shown: each certificate's name, type, owner, CA type, validity
// and status (60 or so rows on a C1300).
func (r *R) ReadCaCertificates() (any, error) {
	rows, err := r.WalkColumns(caDisplay, []int{8, 9, 10, 11, 17})
	if err != nil {
		return nil, err
	}
	out := L{}
	for _, w := range rows {
		if len(w.Index) < 2 {
			continue
		}
		owner, at, ok := lenString(w.Index, 1)
		if !ok {
			continue
		}
		name, _, ok := lenString(w.Index, at)
		if !ok {
			continue
		}
		ca := "N/A"
		switch Number(w.Cols[17]) {
		case 1:
			ca = "Intermediate"
		case 2:
			if w.Index[0] != 1 {
				ca = "Root"
			}
		}
		status := "Valid"
		if Number(w.Cols[10]) != 1 {
			status = "Not valid"
			if why := NamedOrNil(certInvalid, w.Cols[11]); why != nil {
				status = "Not valid: " + why.(string)
			}
		}
		out = append(out, M{"key": w.Key, "name": name, "type": Named(caTypeWords, w.Index[0]), "owner": owner, "caType": ca,
			"validFrom": certStamp(Text(w.Cols[8])), "validTo": certStamp(Text(w.Cols[9])), "status": status})
	}
	return M{"certificates": out}, nil
}

// certStamp is a certificate time as the switch sends it (DDMMYYYYhhmmss)
// as "YYYY-MM-DD hh:mm:ss".
func certStamp(s string) string {
	if len(s) != 14 {
		return s
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return s
		}
	}
	return s[4:8] + "-" + s[2:4] + "-" + s[0:2] + " " + s[8:10] + ":" + s[10:12] + ":" + s[12:14]
}
