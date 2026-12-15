package labtests

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// keys-engine-probe: what the switch's SSH Server Authentication, SNMP
// Engine ID and Secure Sensitive Data pages read from and take
// (MODULE-STANDARD rules 5 and 6).
//
//  1. SSH server host keys (CISCOSB-ssh, .78.2): the fingerprint table
//     (.2), the public key fragments (.1), the default key flag (.105) and
//     whether the key pair export table (.8) answers. Private key text is
//     never printed: only fragment counts, lengths and header lines. When
//     the DSA pair exports in full, the DSA key is made new (.104 = dsa)
//     and the exported pair imported back, to learn whether a key can be
//     put back. The RSA key is never touched.
//  2. The local engine ID (rlSnmpEngineID .98.1.3, state .98.1.9,
//     snmpEngineID) and the remote engine table (.98.1.6). The local ID is
//     changed (user defined, none, default) only when the switch has no
//     SNMPv3 user, and put back.
//  3. Secure Sensitive Data (.209) over SNMPv2c and over SNMPv3 authPriv,
//     with a throwaway v3 group and user made and taken out by the
//     switch's own configuration lines.
//
// Nothing is saved. Management access, the RSA host key and the community
// are never changed.
func init() {
	register(Test{Name: "keys-engine-probe", Run: runKeysEngineProbe, Minutes: 15,
		NotInAll: "a read-out for decoding the SSH host key, engine ID and SSD pages, not a test of the app"})
}

const (
	kepSsh      = vendor + ".78.2"
	kepFlag     = kepSsh + ".105.0"
	kepRegen    = kepSsh + ".104.0"
	kepDelSelf  = kepSsh + ".106.0"
	kepExport   = kepSsh + ".8.1.4"
	kepEngine   = vendor + ".98.1.3.0"
	kepEngState = vendor + ".98.1.9.0"
	kepSnmpEng  = "1.3.6.1.6.3.10.2.1.1.0"
	kepBoots    = "1.3.6.1.6.3.10.2.1.2.0"
	kepRemote   = vendor + ".98.1.6.1"
	kepUsmName  = "1.3.6.1.6.3.15.1.2.2.1.3"
	kepSsd      = vendor + ".209"
	kepV3User   = "sbsprobe"
)

func runKeysEngineProbe(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{kepEngState, kepSnmpEng}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	k.Say("sysDescr: " + textOr(k, "1.3.6.1.2.1.1.1.0"))
	try := func(what string, vbs ...snmpx.SetVB) bool {
		err := k.Set(vbs...)
		k.Sayf("  %s: %s", what, orOK(errText(err)))
		return err == nil
	}
	runBefore, err := k.FetchConfig("running", 60*time.Second)
	if err != nil {
		k.Say("running before: fetch failed: " + err.Error())
	}
	k.Say("running, as found: " + labkit.JSON(linesStarting(runBefore, "snmp-server engine", "snmp-server user", "snmp-server group", "ssd", "ip ssh", "crypto", "passphrase", "file-")))

	// ---- 1. SSH host keys ----
	var dsaPair []kepFrag
	k.Section("1. SSH server host keys", func() error {
		k.Say("  default key flag: " + rawGet(k, kepFlag))
		k.Say("  fingerprints: " + rawWalk(k, kepSsh+".2.1.3"))
		if vbs, err := k.Walk(kepSsh + ".1.1.3"); err != nil {
			k.Say("  public key fragments: " + err.Error())
		} else {
			per := map[string]int{}
			for _, vb := range vbs {
				ix := strings.Split(strings.TrimPrefix(vb.OID, kepSsh+".1.1.3."), ".")
				per[ix[0]]++
			}
			k.Say("  public key fragments per algorithm: " + labkit.JSON(per))
			if len(vbs) > 0 {
				k.Say("  first fragment: " + firstN(asShow(vbs[0]), 120))
			}
		}
		frags, err := kepExportRead(k)
		if err != nil {
			k.Say("  key pair export: " + err.Error())
			return nil
		}
		k.Sayf("  key pair export rows: %d", len(frags))
		for _, f := range frags {
			line := fmt.Sprintf("    %s length %d", f.index, len(f.text))
			if h := kepHeader(f.text); h != "" {
				line += " header " + strconv.Quote(h)
			}
			k.Say(line)
			if strings.HasPrefix(f.index, "2.") {
				dsaPair = append(dsaPair, f)
			}
		}
		return nil
	})
	if len(dsaPair) >= 2 && kepHeader(dsaPair[len(dsaPair)-1].text) != "" {
		k.Section("1b. DSA key made new, then the exported pair imported back", func() error {
			fp0 := rawWalk(k, kepSsh+".2.1.3.2")
			flag0 := rawGet(k, kepFlag)
			k.Say("  DSA fingerprints before: " + fp0 + "; flag " + flag0)
			if !try("regenerate dsa (2)", snmpx.SetVB{OID: kepRegen, Type: 2, Value: int64(2)}) {
				return nil
			}
			labkit.Wait(5e9)
			fp1 := rawWalk(k, kepSsh+".2.1.3.2")
			k.Say("  DSA fingerprints after regenerate: " + fp1 + "; flag " + rawGet(k, kepFlag))
			k.Check("regenerate changed the DSA fingerprint", fp1 != fp0)
			okAll := true
			for i, f := range dsaPair {
				err := k.Set(snmpx.SetVB{OID: kepExport + "." + f.index, Type: 4, Value: []byte(f.text)})
				if err != nil {
					k.Sayf("  import fragment %d of %d (%s): %s", i+1, len(dsaPair), f.index, errText(err))
					okAll = false
					break
				}
			}
			k.Sayf("  import, one fragment per SET: %v", okAll)
			if !okAll {
				vbs := []snmpx.SetVB{}
				for _, f := range dsaPair {
					vbs = append(vbs, snmpx.SetVB{OID: kepExport + "." + f.index, Type: 4, Value: []byte(f.text)})
				}
				try("import, every fragment in one PDU", vbs...)
			}
			labkit.Wait(3e9)
			fp2 := rawWalk(k, kepSsh+".2.1.3.2")
			k.Say("  DSA fingerprints after import: " + fp2 + "; flag " + rawGet(k, kepFlag))
			k.Check("the imported pair brought the DSA key back", fp2 == fp0, fp2)
			if fp2 != fp0 {
				try("delete self key dsa (2), back to an automatic key", snmpx.SetVB{OID: kepDelSelf, Type: 2, Value: int64(2)})
				labkit.Wait(5e9)
				k.Say("  DSA after delete: " + rawWalk(k, kepSsh+".2.1.3.2") + "; flag " + rawGet(k, kepFlag))
			}
			return nil
		})
	}

	// ---- 2. engine ID ----
	users := 0
	state0, _ := k.Num(kepEngState)
	var eng0 []byte
	if vbs, err := k.Get(kepSnmpEng); err == nil && len(vbs) == 1 {
		eng0, _ = vbs[0].Value.([]byte)
	}
	k.Section("2. engine ID", func() error {
		k.Say("  rlSnmpEngineID / state / snmpEngineID / boots: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng, kepBoots))
		if vbs, err := k.Walk(kepUsmName); err == nil {
			users = len(vbs)
			names := []string{}
			for _, vb := range vbs {
				names = append(names, asShow(vb))
			}
			k.Sayf("  SNMPv3 users: %d %s", users, strings.Join(names, ", "))
		}
		k.Say("  remote engine table: " + rawWalk(k, kepRemote))
		// A remote engine ID by SNMP, then one by the CLI to compare.
		ix := "1.4.192.0.2.50"
		id, _ := hex.DecodeString("80000009047362736c616231")
		try("remote 192.0.2.50 createAndGo with engine ID", snmpx.SetVB{OID: kepRemote + ".3." + ix, Type: 4, Value: id},
			snmpx.SetVB{OID: kepRemote + ".4." + ix, Type: 2, Value: int64(4)})
		k.Say("  remote engine table: " + rawWalk(k, kepRemote))
		err := k.MergeRunning("snmp-server engineID remote 192.0.2.51 80000009047362736c616232")
		k.Say("  CLI remote 192.0.2.51: " + orOK(errText(err)))
		k.Say("  remote engine table: " + rawWalk(k, kepRemote))
		if t, err := k.FetchConfig("running", 60*time.Second); err == nil {
			k.Say("  running engine lines: " + labkit.JSON(linesStarting(t, "snmp-server engine")))
		}
		if vbs, err := k.Walk(kepRemote + ".4"); err == nil {
			for _, vb := range vbs {
				if strings.Contains(vb.OID, ".192.0.2.5") {
					try("destroy "+strings.TrimPrefix(vb.OID, kepRemote+".4."), snmpx.SetVB{OID: vb.OID, Type: 2, Value: int64(6)})
				}
			}
		}
		k.Say("  remote engine table after: " + rawWalk(k, kepRemote))
		if users > 0 {
			k.Say("  the switch has SNMPv3 users: the local engine ID is left alone")
			return nil
		}
		ours, _ := hex.DecodeString("80000009047362736c6162")
		try("local engine ID user defined 80000009047362736c6162", snmpx.SetVB{OID: kepEngine, Type: 4, Value: ours})
		k.Say("    now: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		try("local engine ID empty (none?)", snmpx.SetVB{OID: kepEngine, Type: 4, Value: []byte{}})
		k.Say("    now: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		try("local engine ID 0000000000 (default)", snmpx.SetVB{OID: kepEngine, Type: 4, Value: make([]byte, 5)})
		k.Say("    now: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		switch state0 {
		case 3:
			try("local engine ID back to "+fmt.Sprintf("%x", eng0), snmpx.SetVB{OID: kepEngine, Type: 4, Value: eng0})
		case 1:
			// SNMP refuses an empty value (WrongLength): the CLI line puts none back.
			k.Say("  put back by CLI: " + orOK(errText(k.MergeRunning("no snmp-server engineid local"))))
		}
		if t, err := k.FetchConfig("running", 60*time.Second); err == nil {
			k.Say("  running engine lines now: " + labkit.JSON(linesStarting(t, "snmp-server engine")))
		}
		return nil
	})

	// ---- 3. SSD ----
	k.Section("3. Secure Sensitive Data", func() error {
		k.Say("  v2c scalars .3-.10: " + rawGet(k, kepSsd+".3.0", kepSsd+".4.0", kepSsd+".6.0", kepSsd+".7.0", kepSsd+".10.0"))
		k.Say("  v2c rules: " + firstN(rawWalk(k, kepSsd+".1.1"), 400))
		k.Say("  v2c sessions: " + firstN(rawWalk(k, kepSsd+".2.1"), 300))
		if users > 0 {
			k.Say("  (the switch has SNMPv3 users already; a throwaway one is still made)")
		}
		authPw, privPw := kepRandom(), kepRandom()
		made := false
		forms := []string{
			"snmp-server user " + kepV3User + " " + kepV3User + " v3 auth sha256 " + authPw + " priv aes128 " + privPw,
			"snmp-server user " + kepV3User + " " + kepV3User + " v3 auth sha " + authPw + " priv aes128 " + privPw,
			"snmp-server user " + kepV3User + " " + kepV3User + " v3 auth sha " + authPw + " priv " + privPw,
		}
		authOf := []gosnmp.SnmpV3AuthProtocol{gosnmp.SHA256, gosnmp.SHA, gosnmp.SHA}
		privOf := []gosnmp.SnmpV3PrivProtocol{gosnmp.AES, gosnmp.AES, gosnmp.DES}
		used := -1
		err := k.MergeRunning("snmp-server group " + kepV3User + " v3 priv read Default write Default")
		k.Say("  group by CLI: " + orOK(errText(err)))
		for i, f := range forms {
			err := k.MergeRunning(f)
			n := kepUserCount(k)
			k.Sayf("  user form %d: %s; users now %d", i+1, orOK(errText(err)), n)
			if n > users {
				made, used = true, i
				break
			}
		}
		if made {
			labkit.Wait(2e9)
			g := &gosnmp.GoSNMP{Target: k.Host, Port: 161, Version: gosnmp.Version3, Timeout: 5 * time.Second, Retries: 1,
				SecurityModel: gosnmp.UserSecurityModel, MsgFlags: gosnmp.AuthPriv,
				SecurityParameters: &gosnmp.UsmSecurityParameters{UserName: kepV3User, AuthenticationProtocol: authOf[used],
					AuthenticationPassphrase: authPw, PrivacyProtocol: privOf[used], PrivacyPassphrase: privPw}}
			if err := g.Connect(); err != nil {
				k.Say("  v3 connect: " + err.Error())
			} else {
				get := func(oids ...string) string {
					p, err := g.Get(oids)
					if err != nil {
						return "get failed: " + err.Error()
					}
					out := []string{}
					for _, v := range p.Variables {
						out = append(out, strings.TrimPrefix(v.Name, "."+kepSsd+".")+"="+kepShow(v))
					}
					return strings.Join(out, " ")
				}
				k.Say("  v3 sysName: " + get("1.3.6.1.2.1.1.5.0"))
				k.Say("  v3 scalars .3,.4,.6,.7,.10: " + get(kepSsd+".3.0", kepSsd+".4.0", kepSsd+".6.0", kepSsd+".7.0", kepSsd+".10.0"))
				rows := []string{}
				_ = g.Walk(kepSsd+".1.1", func(v gosnmp.SnmpPDU) error {
					if len(rows) < 80 {
						rows = append(rows, strings.TrimPrefix(v.Name, "."+kepSsd+".1.1.")+"="+kepShow(v))
					}
					return nil
				})
				k.Say("  v3 rules: " + strings.Join(rows, " "))
				sess := []string{}
				_ = g.Walk(kepSsd+".2.1", func(v gosnmp.SnmpPDU) error {
					sess = append(sess, strings.TrimPrefix(v.Name, "."+kepSsd+".2.1.")+"="+kepShow(v))
					return nil
				})
				k.Say("  v3 sessions: " + strings.Join(sess, " "))
				// The integrity control set to its own value, to learn whether v3 may write it.
				if p, err := g.Get([]string{kepSsd + ".7.0"}); err == nil && len(p.Variables) == 1 && p.Variables[0].Type == gosnmp.Integer {
					v := p.Variables[0].Value
					r, err := g.Set([]gosnmp.SnmpPDU{{Name: kepSsd + ".7.0", Type: gosnmp.Integer, Value: v}})
					st := ""
					if err != nil {
						st = err.Error()
					} else if r.Error != gosnmp.NoError {
						st = r.Error.String()
					}
					k.Say("  v3 SET integrity to its own value: " + orOK(st))
				}
				g.Conn.Close()
			}
		}
		err = k.MergeRunning("no snmp-server user " + kepV3User + "\nno snmp-server group " + kepV3User + " v3 priv")
		k.Say("  user and group taken out: " + orOK(errText(err)))
		k.Check("the throwaway SNMPv3 user is gone", kepUserCount(k) == users)
		return nil
	})

	final := k.PutBackChanged(before, spec)
	if end, err := k.FetchConfig("running", 60*time.Second); err == nil && runBefore != "" {
		gone, added := configOnly(runBefore, end), configOnly(end, runBefore)
		k.Check("running configuration as found", len(gone) == 0 && len(added) == 0, "gone "+labkit.JSON(gone)+" new "+labkit.JSON(added))
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}

type kepFrag struct{ index, text string }

// kepExportRead is the key pair export table, read by GETNEXT as the MIB
// says, kept in memory only.
func kepExportRead(k *labkit.Kit) ([]kepFrag, error) {
	vbs, err := k.Walk(kepExport)
	if err != nil {
		return nil, err
	}
	out := []kepFrag{}
	for _, vb := range vbs {
		b, _ := vb.Value.([]byte)
		out = append(out, kepFrag{strings.TrimPrefix(vb.OID, kepExport+"."), string(b)})
	}
	return out, nil
}

// kepHeader is a fragment's armour lines ("---- BEGIN ..."), the only
// part of a key pair ever printed.
func kepHeader(t string) string {
	hs := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(t, "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "---") || strings.HasPrefix(strings.ToLower(l), "comment") {
			hs = append(hs, firstN(l, 60))
		}
	}
	return strings.Join(hs, " | ")
}

func kepUserCount(k *labkit.Kit) int {
	vbs, err := k.Walk(kepUsmName)
	if err != nil {
		return -1
	}
	return len(vbs)
}

func kepRandom() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "Sbs" + hex.EncodeToString(b)
}

func kepShow(v gosnmp.SnmpPDU) string {
	switch x := v.Value.(type) {
	case []byte:
		s := fmt.Sprintf("%x", x)
		if printable(x) && len(x) > 0 {
			s += "(" + string(x) + ")"
		}
		return s
	case nil:
		return v.Type.String()
	}
	return fmt.Sprint(v.Value)
}

// keys-engine-probe2: the forms the first read-out left open. Whether
// rlSnmpEngineID = 0000000001 (what the switch reads with no local engine
// ID) sets the "none" state, and why the throwaway SNMPv3 user was not
// made (the running lines after each CLI form, counted, never printed).
// The local engine ID is put back with "no snmp-server engineid local"
// when it was none, as the first read-out's hand put-back did. Nothing is
// saved.
func init() {
	register(Test{Name: "keys-engine-probe2", Run: runKeysEngineProbe2, Minutes: 10,
		NotInAll: "a read-out for the engine ID's none form and SNMPv3 user lines, not a test of the app"})
}

func runKeysEngineProbe2(k *labkit.Kit, a Args) int {
	spec := labkit.Spec{Objects: []string{kepEngState, kepSnmpEng}}
	before, err := k.Snapshot(spec)
	if err != nil {
		k.Check("read the switch before the test", false, err.Error())
		return k.Finish("NOT STARTED", false, "-")
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved before: %v (1 saved, 2 unsaved)", n)
	}
	try := func(what string, vbs ...snmpx.SetVB) bool {
		err := k.Set(vbs...)
		k.Sayf("  %s: %s", what, orOK(errText(err)))
		return err == nil
	}
	runBefore, _ := k.FetchConfig("running", 60*time.Second)
	state0, _ := k.Num(kepEngState)
	var eng0 []byte
	if vbs, err := k.Get(kepEngine); err == nil && len(vbs) == 1 {
		eng0, _ = vbs[0].Value.([]byte)
	}
	k.Section("1. local engine ID forms", func() error {
		k.Say("  as found: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		one, _ := hex.DecodeString("0000000001")
		try("0000000001", snmpx.SetVB{OID: kepEngine, Type: 4, Value: one})
		k.Say("    now: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		try("0000000000 (default)", snmpx.SetVB{OID: kepEngine, Type: 4, Value: make([]byte, 5)})
		k.Say("    now: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		try("one byte 00", snmpx.SetVB{OID: kepEngine, Type: 4, Value: []byte{0}})
		k.Say("    now: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		ff, _ := hex.DecodeString("ffffffffff")
		try("ffffffffff", snmpx.SetVB{OID: kepEngine, Type: 4, Value: ff})
		k.Say("    now: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		if t, err := k.FetchConfig("running", 60*time.Second); err == nil {
			k.Say("  running engine lines: " + labkit.JSON(linesStarting(t, "snmp-server engine")))
		}
		switch state0 {
		case 1:
			k.Say("  put back by CLI: " + orOK(errText(k.MergeRunning("no snmp-server engineid local"))))
		case 2:
			try("put back to default", snmpx.SetVB{OID: kepEngine, Type: 4, Value: make([]byte, 5)})
		case 3:
			try("put back", snmpx.SetVB{OID: kepEngine, Type: 4, Value: eng0})
		}
		labkit.Wait(2e9)
		k.Say("  after put-back: " + rawGet(k, kepEngine, kepEngState, kepSnmpEng))
		return nil
	})
	k.Section("2. SNMPv3 group and user by CLI", func() error {
		count := func(t, prefix string) int {
			n := 0
			for _, l := range strings.Split(t, "\n") {
				if strings.HasPrefix(strings.TrimSpace(l), prefix) {
					n++
				}
			}
			return n
		}
		pw := kepRandom()
		lines := []string{
			"snmp-server group " + kepV3User + " v3 priv read Default",
			"snmp-server user " + kepV3User + " " + kepV3User + " v3 auth sha " + pw + " priv " + pw,
			"snmp-server user " + kepV3User + " " + kepV3User + " v3 auth sha256 " + pw + " priv aes128 " + pw,
		}
		for i, l := range lines {
			err := k.MergeRunning(l)
			labkit.Wait(3e9)
			t, ferr := k.FetchConfig("running", 60*time.Second)
			if ferr != nil {
				k.Sayf("  line %d: %s; fetch failed", i+1, orOK(errText(err)))
				continue
			}
			k.Sayf("  line %d: %s; running has %d group line(s) and %d user line(s) for it; v3 users %d", i+1, orOK(errText(err)),
				count(t, "snmp-server group "+kepV3User), count(t, "snmp-server user "+kepV3User), kepUserCount(k))
			k.Say("    group lines: " + labkit.JSON(linesStarting(t, "snmp-server group")))
		}
		err := k.MergeRunning("no snmp-server user " + kepV3User + "\nno snmp-server group " + kepV3User + " v3 priv")
		k.Say("  taken out: " + orOK(errText(err)))
		return nil
	})
	final := k.PutBackChanged(before, spec)
	if end, err := k.FetchConfig("running", 60*time.Second); err == nil && runBefore != "" {
		gone, added := configOnly(runBefore, end), configOnly(end, runBefore)
		k.Check("running configuration as found", len(gone) == 0 && len(added) == 0, "gone "+labkit.JSON(gone)+" new "+labkit.JSON(added))
	}
	if n, ok := k.Num(vendor + ".1.13.0"); ok {
		k.Sayf("unsaved after: %v", n)
	}
	return finishRestored(k, final)
}
