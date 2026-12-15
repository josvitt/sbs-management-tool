package labtests

import (
	"fmt"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// advsec-probe: what the switch's advanced Security pages read from, for
// building them (MODULE-STANDARD rules 5 and 6): RADIUS Server
// (CISCOSB-RADIUSSRV, vendor .226, and RADIUS-AUTH/ACC-SERVER-MIB),
// Dynamic Authorization Server (vendor .247), Key Management (.86),
// Secure Sensitive Data (.209), SSH Client (.78.3), Certificate Settings
// (.100.13/.14), FIPS (.100.17), Supplicant Credentials and Locked Clients
// (.95) and Web Authentication Customization (.230, .103).
//
// It reads every table as found (secret columns are never read), then makes
// one row of each kind with the switch's own configuration lines, reads the
// row the switch made, and takes it out again the same way (by RowStatus
// when a line leaves it). Nothing is saved. Management sign-in, SNMP and
// FIPS mode are never touched.
func init() {
	register(Test{Name: "advsec-probe", Run: runAdvsecProbe, Minutes: 15,
		NotInAll: "a read-out for decoding the advanced Security tables, not a test of the app"})
}

const (
	asRad      = vendor + ".226"
	asCoA      = vendor + ".247"
	asKey      = vendor + ".86"
	asSsd      = vendor + ".209"
	asSshC     = vendor + ".78.3"
	asSsl      = vendor + ".100"
	asDot1x    = vendor + ".95"
	asWba      = vendor + ".230"
	asLoc      = vendor + ".103"
	asSrcSel   = vendor + ".26.35.1"
	asAuthServ = "1.3.6.1.2.1.67.1.1.1.1"
	asAccServ  = "1.3.6.1.2.1.67.2.1.1.1"
)

// asTable is a table and the columns that hold no secret.
type asTable struct {
	name, entry string
	cols        []int
	status      int // its RowStatus column, 0 when it has none
}

var asTables = []asTable{
	{"RADIUS server groups", asRad + ".9.1", []int{2, 3, 4, 5, 6, 7, 8}, 8},
	{"RADIUS server users", asRad + ".10.1", []int{3, 4, 5}, 5},
	{"RADIUS server NAS keys", asRad + ".11.1", []int{4, 5, 6}, 5},
	{"RADIUS server rejected users", asRad + ".17.1", []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, 0},
	{"RADIUS server accounting", asRad + ".18.1", []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, 0},
	{"RADIUS server unknown NAS", asRad + ".19.1", []int{2, 3, 4, 5, 9}, 0},
	{"RADIUS server clear-client table", asRad + ".16.1", []int{1, 2, 3}, 0},
	{"RADIUS auth server per client", asAuthServ + ".16.1", []int{2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14}, 0},
	{"CoA clients", asCoA + ".1.1", []int{4, 5, 6, 7}, 6},
	{"CoA client counters", asCoA + ".2.1", []int{1, 2, 3, 6, 7, 10, 14, 15}, 0},
	{"key chain keys", asKey + ".2.1", []int{3, 5, 6, 7, 8, 9, 10, 11}, 11},
	{"MD5 key chain keys", asKey + ".1.1", []int{4, 5, 6, 7, 8, 9, 10}, 10},
	{"SSD rules", asSsd + ".1.1", []int{4, 5, 6, 7, 8}, 8},
	{"SSD sessions", asSsd + ".2.1", []int{1, 2, 4}, 0},
	{"SSH client self key fingerprints", asSshC + ".4.1", []int{3}, 0},
	{"SSH client trusted servers", asSshC + ".10.1", []int{4}, 4},
	{"SSH client password changes", asSshC + ".7.1", []int{6, 7}, 0},
	{"CA certificate revocations", asSsl + ".14.1", []int{3}, 3},
	{"supplicant credentials (pending)", asDot1x + ".32.1", []int{2, 3, 5}, 5},
	{"supplicant credentials (active)", asDot1x + ".33.1", []int{1, 2, 4}, 0},
	{"locked clients", asDot1x + ".28.1", []int{3, 4}, 4},
	{"web auth auxiliary", asWba + ".1.1", []int{2, 5}, 0},
	{"web auth image info", asWba + ".4.1", []int{2, 3}, 0},
	{"languages", asLoc + ".10.1", []int{2, 3, 5}, 0},
	{"source interface selection", asSrcSel, []int{2, 3}, 0},
}

var asScalars = []struct{ n, oid string }{
	{"radServEnable", asRad + ".1.0"}, {"radServAcctPort", asRad + ".2.0"}, {"radServAuthPort", asRad + ".3.0"},
	{"radServDefaultKeyMD5", asRad + ".5.0"}, {"radServTrapAcct", asRad + ".6.0"}, {"radServTrapAuthFail", asRad + ".7.0"},
	{"radServTrapAuthOK", asRad + ".8.0"}, {"radServClearAcct", asRad + ".12.0"},
	{"coaClear", asCoA + ".3.0"}, {"coaPort", asCoA + ".4.0"}, {"coaKeyDigest", asCoA + ".6.0"}, {"coaIgnoreServerKey", asCoA + ".7.0"},
	{"coaTimestampDrop", asCoA + ".8.0"}, {"coaStripMethod", asCoA + ".9.0"}, {"coaStripDelimiter", asCoA + ".10.0"},
	{"coaIgnoreDisablePort", asCoA + ".11.0"}, {"coaIgnoreBouncePort", asCoA + ".12.0"},
	{"ssdSessionControl", asSsd + ".3.0"}, {"ssdCurrentSession", asSsd + ".4.0"}, {"ssdFilePassphraseControl", asSsd + ".6.0"},
	{"ssdFileIntegrity", asSsd + ".7.0"}, {"ssdFileIndicator", asSsd + ".10.0"},
	{"sshClientAuthMethod", asSshC + ".5.0"}, {"sshClientServerAuth", asSshC + ".11.0"}, {"sshClientDefaultKey", asSshC + ".12.0"},
	{"sshClientMac", asSshC + ".13.0"}, {"sshClientEnc", asSshC + ".14.0"}, {"sshClientKex", asSshC + ".15.0"}, {"sshClientHostkey", asSshC + ".16.0"},
	{"fipsMode", asSsl + ".17.0"},
	{"supplicantActivate", asDot1x + ".31.0"},
	{"wbaImageClear", asWba + ".5.0"}, {"wbaDataClear", asWba + ".6.0"}, {"wbaImageDone", asWba + ".7.0"},
	{"activeLanguage", asLoc + ".8.0"}, {"loginLanguage", asLoc + ".9.0"},
}

func runAdvsecProbe(k *labkit.Kit, a Args) int {
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	k.Say("sysDescr: " + textOr(k, "1.3.6.1.2.1.1.1.0"))
	scalars := func() {
		var oids []string
		for _, s := range asScalars {
			oids = append(oids, s.oid)
		}
		for i := 0; i < len(oids); i += 8 {
			end := min(i+8, len(oids))
			vbs, err := k.Get(oids[i:end]...)
			if err != nil {
				k.Say("  get failed: " + err.Error())
				continue
			}
			for j, vb := range vbs {
				k.Sayf("  %s = %s", asScalars[i+j].n, asShow(vb))
			}
		}
		k.Say("  RADIUS auth server: " + firstN(rawWalk(k, asAuthServ), 20))
		k.Say("  RADIUS acct server: " + firstN(rawWalk(k, asAccServ), 20))
	}
	table := func(t asTable) string {
		var parts []string
		for _, c := range t.cols {
			vbs, err := k.Walk(fmt.Sprintf("%s.%d", t.entry, c))
			if err != nil {
				return "walk failed: " + err.Error()
			}
			for i, vb := range vbs {
				if i >= 12 {
					parts = append(parts, "…")
					break
				}
				parts = append(parts, strings.TrimPrefix(vb.OID, t.entry+".")+"="+asShow(vb))
			}
		}
		if len(parts) == 0 {
			return "(empty)"
		}
		return strings.Join(parts, " ")
	}
	readAll := func(when string) {
		k.Say("---- " + when)
		scalars()
		for _, t := range asTables {
			k.Sayf("  %s: %s", t.name, table(t))
		}
		k.Say("  CA certificates (first rows): " + firstN(rawWalkColsN(k, asSsl+".13.1", 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 16, 17), 40))
	}
	readAll("as found")

	type make struct {
		name, add, undo string
		tables          []int // indexes into asTables
		match           string
	}
	makes := []make{
		{"RADIUS server group, user and NAS key",
			"radius server group sbslabgrp\nprivilege-level 3\nexit\nradius server user username sbslabusr group sbslabgrp unencrypted-password sbslabpw1\nradius server nas secret key sbslabkey 192.0.2.10",
			"no radius server user username sbslabusr\nno radius server group sbslabgrp\nno radius server nas secret 192.0.2.10", []int{0, 1, 2}, ""},
		{"CoA client",
			"aaa server radius dynamic-author\nclient 192.0.2.11 server-key sbslabkey\nexit",
			"aaa server radius dynamic-author\nno client 192.0.2.11\nexit", []int{8, 9}, ""},
		{"key chain",
			"key chain sbslabkc\nkey 7\nkey-string sbslabks\nexit\nexit",
			"no key chain sbslabkc", []int{10, 11}, ""},
		{"supplicant credential",
			"dot1x credentials sbslabcred\nusername sbslabu\npassword sbslabpw\ndescription sbslab probe\nexit",
			"no dot1x credentials sbslabcred", []int{18, 19}, ""},
		{"trusted SSH server",
			"ip ssh-client server fingerprint 192.0.2.12 00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff",
			"no ip ssh-client server fingerprint 192.0.2.12", []int{15}, ""},
	}
	for _, m := range makes {
		k.Section("make: "+m.name, func() error {
			err := k.MergeRunning(m.add)
			k.Say("  merge: " + orOK(errText(err)))
			time.Sleep(2 * time.Second)
			for _, ti := range m.tables {
				k.Sayf("  %s: %s", asTables[ti].name, table(asTables[ti]))
			}
			k.Say("  running: " + runningWith(k, "radius server", "aaa server", "client", "key chain", "key ", "dot1x credentials", "ip ssh-client", "privilege-level", "description"))
			err = k.MergeRunning(m.undo)
			k.Say("  undo merge: " + orOK(errText(err)))
			time.Sleep(2 * time.Second)
			for _, ti := range m.tables {
				left := table(asTables[ti])
				k.Sayf("  after undo, %s: %s", asTables[ti].name, left)
			}
			return nil
		})
	}

	k.Section("make by SNMP: CA certificate revocation", func() error {
		issuer, serial := "CN=sbslab", "0a0b0c"
		ix := lenIx(issuer) + "." + lenIx(serial)
		st := asSsl + ".14.1.3." + ix
		err := k.Set(snmpx.SetVB{OID: st, Type: 2, Value: int64(4)})
		k.Say("  status createAndGo alone: " + orOK(errText(err)))
		if err != nil {
			err = k.Set(snmpx.SetVB{OID: asSsl + ".14.1.1." + ix, Type: 4, Value: []byte(issuer)}, snmpx.SetVB{OID: asSsl + ".14.1.2." + ix, Type: 4, Value: []byte(serial)},
				snmpx.SetVB{OID: st, Type: 2, Value: int64(4)})
			k.Say("  with the index columns: " + orOK(errText(err)))
		}
		k.Say("  revocations: " + table(asTables[17]))
		k.Say("  running: " + runningWith(k, "crypto", "revok"))
		err = k.Set(snmpx.SetVB{OID: st, Type: 2, Value: int64(6)})
		k.Say("  destroy: " + orOK(errText(err)))
		k.Say("  revocations after: " + table(asTables[17]))
		return nil
	})

	left := asCleanup(k)
	readAll("at the end")
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	k.Check("nothing of the probe's left behind", left == 0, fmt.Sprint(left, " rows removed by RowStatus"))
	if left == 0 {
		return k.Finish("RESTORED OK", true, "")
	}
	return finishRestored(k, nil)
}

// asOurs says whether a row index holds the probe's names or addresses.
func asOurs(ix string) bool {
	for _, s := range []string{"sbslab", "CN=sbslab"} {
		if strings.Contains(ix, asciiIx(s)) {
			return true
		}
	}
	return strings.Contains(ix, "192.0.2.1")
}

// asciiIx is a string as OID sub-identifiers, without its length.
func asciiIx(s string) string {
	var p []string
	for _, c := range []byte(s) {
		p = append(p, fmt.Sprint(c))
	}
	return strings.Join(p, ".")
}

// lenIx is a string as an OID index with its length first.
func lenIx(s string) string { return fmt.Sprint(len(s)) + "." + asciiIx(s) }

func asShow(vb labkit.VB) string {
	if vb.Missing != "" {
		return vb.Missing
	}
	if b, ok := vb.Value.([]byte); ok {
		v := fmt.Sprintf("%x", b)
		if printable(b) {
			v += "(" + string(b) + ")"
		}
		return v
	}
	return fmt.Sprint(vb.Value)
}

func textOr(k *labkit.Kit, oid string) string {
	if s, ok := k.Text(oid); ok {
		return s
	}
	return "?"
}

// rawWalkColsN is the first n rows of some columns of a table.
func rawWalkColsN(k *labkit.Kit, entry string, n int, cols ...int) string {
	var out []string
	for _, c := range cols {
		vbs, err := k.Walk(fmt.Sprintf("%s.%d", entry, c))
		if err != nil {
			return "walk failed: " + err.Error()
		}
		for i, vb := range vbs {
			if i >= n {
				break
			}
			out = append(out, strings.TrimPrefix(vb.OID, entry+".")+"="+asShow(vb))
		}
	}
	return strings.Join(out, " ")
}

// asCleanup destroys, by its RowStatus, every row of the advanced Security
// tables that holds the lab's names or addresses, and says how many.
func asCleanup(k *labkit.Kit) int {
	left := 0
	for _, t := range asTables {
		if t.status == 0 {
			continue
		}
		vbs, err := k.Walk(fmt.Sprintf("%s.%d", t.entry, t.status))
		if err != nil {
			continue
		}
		for _, vb := range vbs {
			ix := strings.TrimPrefix(vb.OID, fmt.Sprintf("%s.%d.", t.entry, t.status))
			if !asOurs(ix) {
				continue
			}
			left++
			err := k.Set(snmpx.SetVB{OID: vb.OID, Type: 2, Value: int64(6)})
			k.Sayf("  %s row %s left behind, destroyed: %s", t.name, ix, orOK(errText(err)))
		}
	}
	return left
}
