package labtests

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// oid-walk-probe: a read-only walk of the switch's whole OID tree, from
// 1.0 (LLDP-MIB is 1.0.8802) to the end of its MIB view, saving every object it answers
// (walk.jsonl in the results folder, one object a line). Only GETBULK and
// GETNEXT, through snmpx, so the never-read rules (rules/never-read.json)
// keep it off the objects that have crashed a switch.
//
// Safety: SNMP_MAX_RPS caps the requests a second (--rps, default 25).
// sysUpTime is read every 100 requests and after any timeout; a drop means
// the switch restarted, and the run stops (exit 4) with the OID it had got
// to in progress.json, so nothing past it is read blindly. A rerun with the
// same results folder carries on from progress.json (--skip-to=<oid> jumps
// past a suspect).
//
// Secrets: values of the objects in walkMasked (passwords, keys,
// communities) are kept as their length only, and the community it reads
// with is taken out of every value and every index.
func init() {
	register(Test{Name: "oid-walk-probe", Run: runOIDWalkProbe, Minutes: 240,
		Usage:    "<address> <results folder> [--rps=25] [--reps=20] [--skip-to=<oid>] [--max=<objects>] [--from=<oid>]",
		NotInAll: "a read-only record of every OID the switch answers, not a test of the app",
		SNMP:     &labkit.Options{Timeout: 8 * time.Second, Retries: 1}})
}

const (
	walkSysUpTime = "1.3.6.1.2.1.1.3.0"
	walkSysDescr  = "1.3.6.1.2.1.1.1.0"
	walkSysObject = "1.3.6.1.2.1.1.2.0"
	walkUnsaved   = "1.3.6.1.4.1.9.6.1.101.1.13.0"
)

type walkProgress struct {
	Cursor  string              `json:"cursor"`
	Objects int                 `json:"objects"`
	Done    bool                `json:"done"`
	EndWhy  string              `json:"endWhy,omitempty"`
	Skipped []map[string]string `json:"skipped,omitempty"`
	Runs    []map[string]any    `json:"runs"`
}

// walkNextSibling is the first OID after every OID under oid.
func walkNextSibling(oid string) string {
	p := strings.Split(oid, ".")
	n, _ := strconv.Atoi(p[len(p)-1])
	p[len(p)-1] = strconv.Itoa(n + 1)
	return strings.Join(p, ".")
}

func runOIDWalkProbe(k *labkit.Kit, a Args) int {
	const readOnly = "Read only: nothing was written to the switch."
	if a.OutDir == "" {
		k.Check("a results folder was given", false, "usage: lab test oid-walk-probe <address> <results folder>")
		return k.Finish("", false, "-")
	}
	rps := a.Flags["rps"]
	if rps == "" {
		rps = "25"
	}
	os.Setenv("SNMP_MAX_RPS", rps)
	reps, _ := strconv.Atoi(a.Flags["reps"])
	if reps <= 0 || reps > 50 {
		reps = 20
	}
	maxObjects, _ := strconv.Atoi(a.Flags["max"])
	os.MkdirAll(a.OutDir, 0o755)
	progFile := filepath.Join(a.OutDir, "progress.json")
	walkFile := filepath.Join(a.OutDir, "walk.jsonl")

	var prog walkProgress
	if raw, err := os.ReadFile(progFile); err == nil {
		_ = json.Unmarshal(raw, &prog)
	}
	if prog.Cursor == "" {
		prog.Cursor = "1.0" // LLDP-MIB is under 1.0.8802
		if f := a.Flags["from"]; f != "" {
			prog.Cursor = f
		}
	}
	if s := a.Flags["skip-to"]; s != "" {
		prog.Skipped = append(prog.Skipped, map[string]string{"from": prog.Cursor, "to": s, "why": "--skip-to"})
		prog.Cursor = s
		prog.Done = false
	}
	if prog.Done {
		k.Say("The walk in " + a.OutDir + " is already finished (" + prog.EndWhy + "). Use a new folder to walk again.")
		return k.Finish("RESTORED OK", true, readOnly)
	}
	prog.EndWhy = ""
	save := func() {
		b, _ := json.MarshalIndent(prog, "", " ")
		os.WriteFile(progFile+".tmp", b, 0o644)
		os.Rename(progFile+".tmp", progFile)
	}

	s, err := k.Session()
	if !k.Check("an SNMP session opened", err == nil, errText(err)) {
		return k.Finish("RESTORED OK", false, readOnly)
	}
	defer s.Close()

	uptime := func() (int64, bool) {
		for i := 0; i < 3; i++ {
			vbs, err := s.Get([]string{walkSysUpTime})
			if err == nil && len(vbs) == 1 && !vbs[0].IsError() {
				return walkInt(vbs[0].Value), true
			}
			time.Sleep(5 * time.Second)
		}
		return 0, false
	}
	head := map[string]string{}
	if vbs, err := s.Get([]string{walkSysDescr, walkSysObject, walkUnsaved}); err == nil {
		for _, v := range vbs {
			head[v.OID] = k.Hide(walkText(v))
		}
	}
	k.Sayf("  sysDescr: %s", head[walkSysDescr])
	k.Sayf("  sysObjectID: %s", head[walkSysObject])
	k.Sayf("  unsaved changes before (1 saved, 2 unsaved): %s", head[walkUnsaved])
	up, ok := uptime()
	if !k.Check("the switch answers sysUpTime", ok) {
		return k.Finish("RESTORED OK", false, readOnly)
	}
	prog.Runs = append(prog.Runs, map[string]any{"startedAt": time.Now().UTC().Format(time.RFC3339), "from": prog.Cursor,
		"uptimeTicks": up, "sysDescr": head[walkSysDescr], "sysObjectID": head[walkSysObject], "unsavedBefore": head[walkUnsaved], "rps": rps, "reps": reps})
	save()

	f, err := os.OpenFile(walkFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if !k.Check("the walk file opened", err == nil, errText(err)) {
		return k.Finish("RESTORED OK", false, readOnly)
	}
	w := bufio.NewWriter(f)
	defer func() { w.Flush(); f.Close() }()
	flush := func() { w.Flush(); f.Sync(); save() }

	start := time.Now()
	requests, errorsInRow, objectsThisRun := 0, 0, 0
	stopCode := ""
	skip := func(from, to, why string) {
		prog.Skipped = append(prog.Skipped, map[string]string{"from": from, "to": to, "why": why})
		k.Sayf("  SKIPPED %s .. %s: %s", from, to, why)
	}
loop:
	for {
		if maxObjects > 0 && objectsThisRun >= maxObjects {
			stopCode = "max"
			break
		}
		var vbs []snmpx.Varbind
		var err error
		if errorsInRow > 0 {
			vbs, err = s.GetNext([]string{prog.Cursor})
		} else {
			vbs, err = s.GetBulk([]string{prog.Cursor}, reps)
		}
		requests++
		if err != nil {
			var se *snmpx.StatusError
			if errors.As(err, &se) || !strings.Contains(err.Error(), "timed out") {
				// The switch answered with an error status (genErr, tooBig...).
				errorsInRow++
				if errorsInRow == 1 {
					continue // once more, one object at a time
				}
				next := walkNextSibling(prog.Cursor)
				if errorsInRow > 20 {
					// Climb a level: past this whole column or group.
					p := strings.Split(prog.Cursor, ".")
					if len(p) > 8 {
						next = walkNextSibling(strings.Join(p[:len(p)-1], "."))
					}
				}
				skip(prog.Cursor, next, "GETNEXT answered "+k.Hide(err.Error()))
				prog.Cursor = next
				flush()
				continue
			}
			// A timeout: is the switch still up?
			u, alive := uptime()
			if !alive {
				k.Say("  the switch stopped answering after " + prog.Cursor + "; waiting up to 6 minutes")
				deadline := time.Now().Add(6 * time.Minute)
				for time.Now().Before(deadline) && !alive {
					time.Sleep(20 * time.Second)
					u, alive = uptime()
				}
			}
			if !alive {
				stopCode = "dead"
				prog.EndWhy = "the switch stopped answering after " + prog.Cursor
				break loop
			}
			if u < up {
				stopCode = "restart"
				prog.EndWhy = "the switch restarted while reading the object after " + prog.Cursor
				break loop
			}
			up = u
			errorsInRow++
			if errorsInRow > 2 {
				next := walkNextSibling(prog.Cursor)
				skip(prog.Cursor, next, "timed out three times, switch still up")
				prog.Cursor = next
				errorsInRow = 0
			}
			continue
		}
		errorsInRow = 0
		advanced := false
		for _, v := range vbs {
			if v.Type == snmpx.EndOfMibView {
				prog.Done = true
				prog.EndWhy = "endOfMibView"
				break loop
			}
			if snmpx.OIDCompare(v.OID, prog.Cursor) <= 0 {
				// Not increasing: step past it.
				next := walkNextSibling(prog.Cursor)
				skip(prog.Cursor, next, "the switch answered "+v.OID+", not an OID after it")
				prog.Cursor = next
				advanced = true
				break
			}
			b, _ := json.Marshal(walkLine(k, v))
			w.Write(b)
			w.WriteByte('\n')
			prog.Cursor = v.OID
			prog.Objects++
			objectsThisRun++
			advanced = true
		}
		if !advanced {
			stopCode = "empty"
			prog.EndWhy = "an empty answer after " + prog.Cursor
			break
		}
		if requests%100 == 0 {
			flush()
			u, alive := uptime()
			if !alive {
				stopCode = "dead"
				prog.EndWhy = "no sysUpTime after " + prog.Cursor
				break
			}
			if u < up {
				stopCode = "restart"
				prog.EndWhy = "the switch restarted somewhere before " + prog.Cursor
				break
			}
			up = u
		}
		if requests%2000 == 0 {
			k.Sayf("  … %d objects, at %s, %ds", prog.Objects, prog.Cursor, int(time.Since(start).Seconds()))
		}
	}
	flush()
	last := prog.Runs[len(prog.Runs)-1]
	if vbs, err := s.Get([]string{walkUnsaved}); err == nil && len(vbs) == 1 {
		k.Sayf("  unsaved changes after (1 saved, 2 unsaved): %s", walkText(vbs[0]))
		last["unsavedAfter"] = walkText(vbs[0])
	}
	last["endedAt"] = time.Now().UTC().Format(time.RFC3339)
	last["objects"] = objectsThisRun
	last["requests"] = requests
	last["stop"] = stopCode
	save()
	k.Sayf("  %d objects this run, %d in all, %d requests, %ds; skipped ranges: %d", objectsThisRun, prog.Objects, requests, int(time.Since(start).Seconds()), len(prog.Skipped))
	switch stopCode {
	case "":
		k.Check("the walk reached the end of the switch's MIB view", prog.Done, prog.EndWhy)
	case "max":
		k.Say("  stopped at --max; rerun with the same folder to carry on")
	default:
		k.Check("the switch kept answering", false, prog.EndWhy)
		k.Finish("RESTORED OK", false, readOnly+" Stopped at "+prog.Cursor+"; rerun with the same folder, with --skip-to=<oid> past a suspect.")
		return 4
	}
	return k.Finish("RESTORED OK", true, readOnly)
}

func walkInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case uint64:
		return int64(x)
	}
	return 0
}

func walkText(v snmpx.Varbind) string {
	if v.IsError() {
		return v.ErrorText()
	}
	if b, ok := v.Value.([]byte); ok {
		return strings.TrimRight(string(b), "\x00")
	}
	return fmt.Sprint(v.Value)
}

// walkMaskedFor is the masked object oid is under, or "".
func walkMaskedFor(oid string) string {
	p := strings.Split(oid, ".")
	for i := len(p); i > 6; i-- {
		if n, ok := walkMasked[strings.Join(p[:i], ".")]; ok {
			return n
		}
	}
	return ""
}

func walkLine(k *labkit.Kit, v snmpx.Varbind) map[string]any {
	oid := v.OID
	if c := k.Community; c != "" {
		arcs := make([]string, len(c))
		for i := 0; i < len(c); i++ {
			arcs[i] = strconv.Itoa(int(c[i]))
		}
		oid = strings.ReplaceAll(oid, "."+strings.Join(arcs, "."), ".<C>")
	}
	line := map[string]any{"o": oid, "t": snmpx.TypeName(v.Type)}
	if walkMaskedFor(v.OID) != "" {
		if b, ok := v.Value.([]byte); ok {
			line["m"] = len(b)
		} else {
			line["m"] = -1
		}
		return line
	}
	switch x := v.Value.(type) {
	case []byte:
		if k.Community != "" && strings.Contains(string(x), k.Community) {
			line["m"] = len(x)
			line["c"] = true
			return line
		}
		line["x"] = hex.EncodeToString(x)
		t := strings.TrimRight(string(x), "\x00")
		printable := len(t) > 0
		for i := 0; i < len(t); i++ {
			c := t[i]
			if (c < 32 || c > 126) && c != '\n' && c != '\r' && c != '\t' {
				printable = false
				break
			}
		}
		if printable {
			line["s"] = t
		}
	case string:
		if k.Community != "" {
			x = strings.ReplaceAll(x, k.Community, "<C>")
		}
		line["v"] = x
	case uint64:
		if x < 1<<53 {
			line["v"] = x
		} else {
			line["v"] = strconv.FormatUint(x, 10)
		}
	default:
		line["v"] = x
	}
	return line
}

// walkMasked are the objects whose values are kept as their length only
// (names from the C1200/C1300 4.1.9.85 and C1300X 4.10.3.26 MIB sets that
// hold a password, key, secret or community).
var walkMasked = map[string]string{
	"1.3.111.2.802.1.1.15.1.6.1.1.7":      "ieee8021XKayMkaKeyServerPriority",
	"1.3.111.2.802.1.1.15.1.6.1.1.8":      "ieee8021XKayMkaKeyServerSCI",
	"1.3.6.1.2.1.14.7.1.16":               "ospfIfAuthKey",
	"1.3.6.1.2.1.14.9.1.9":                "ospfVirtIfAuthKey",
	"1.3.6.1.2.1.16.9.1.1.4":              "eventCommunity",
	"1.3.6.1.2.1.23.3.1.4":                "rip2IfConfAuthKey",
	"1.3.6.1.2.1.47.1.2.1.1.4":            "entLogicalCommunity",
	"1.3.6.1.4.1.9.6.1.101.100.1.1.11":    "rlSslCertificateGenerationPassphrase",
	"1.3.6.1.4.1.9.6.1.101.100.5":         "rlSslImportedPKCS12CertificatePassphrase",
	"1.3.6.1.4.1.9.6.1.101.100.8.1.5":     "rlSslImportExportSelfKeyFragmentText",
	"1.3.6.1.4.1.9.6.1.101.140.1.1.5":     "rlSmartPortsMacroKeywords",
	"1.3.6.1.4.1.9.6.1.101.2.7.2.1.2":     "rndCommunityString",
	"1.3.6.1.4.1.9.6.1.101.2.7.2.1.7":     "rndCommunityOwner",
	"1.3.6.1.4.1.9.6.1.101.206.1":         "rlDebugCapabilitiesPassword",
	"1.3.6.1.4.1.9.6.1.101.209.5":         "rlSecSdPassPhrase",
	"1.3.6.1.4.1.9.6.1.101.210.10.1.10":   "rlOspfVirtIfAuthKey",
	"1.3.6.1.4.1.9.6.1.101.210.10.1.21":   "rlOspfVirtIfMd5DigestAuthKey",
	"1.3.6.1.4.1.9.6.1.101.210.8.1.17":    "rlOspfIfAuthKey",
	"1.3.6.1.4.1.9.6.1.101.210.8.1.36":    "rlOspfIfMd5DigestAuthKey",
	"1.3.6.1.4.1.9.6.1.101.226.10.1.2":    "rlRadiusServUserPassword",
	"1.3.6.1.4.1.9.6.1.101.226.10.1.3":    "rlRadiusServUserPasswordMD5",
	"1.3.6.1.4.1.9.6.1.101.226.11.1.3":    "rlRadiusServClientInetKey",
	"1.3.6.1.4.1.9.6.1.101.226.11.1.4":    "rlRadiusServClientInetKeyMD5",
	"1.3.6.1.4.1.9.6.1.101.226.4":         "rlRadiusServDefaultKey",
	"1.3.6.1.4.1.9.6.1.101.226.5":         "rlRadiusServDefaultKeyMD5",
	"1.3.6.1.4.1.9.6.1.101.230.1.1.6":     "rlWBAPassword",
	"1.3.6.1.4.1.9.6.1.101.234.1.1.13":    "rlPNPPassword",
	"1.3.6.1.4.1.9.6.1.101.234.6.1.13":    "rlPNPStaticPassword",
	"1.3.6.1.4.1.9.6.1.101.235.3.1.7":     "rlFinditManagerSecret",
	"1.3.6.1.4.1.9.6.1.101.247.1.1.3":     "rlRadiusCoAClientInetKey",
	"1.3.6.1.4.1.9.6.1.101.247.1.1.4":     "rlRadiusCoAClientInetKeyDigest",
	"1.3.6.1.4.1.9.6.1.101.247.5":         "rlRadiusCoAGlobalKey",
	"1.3.6.1.4.1.9.6.1.101.247.6":         "rlRadiusCoAGlobalKeyDigest",
	"1.3.6.1.4.1.9.6.1.101.26.11":         "rsTelnetPassword",
	"1.3.6.1.4.1.9.6.1.101.35.2.3.1.2":    "rndMonitoredElementCommunity",
	"1.3.6.1.4.1.9.6.1.101.38.47.1.11":    "rlDhcpSrvConfParamsCommunity",
	"1.3.6.1.4.1.9.6.1.101.52.2":          "rlCliPassword",
	"1.3.6.1.4.1.9.6.1.101.58.2":          "rlTelnetPassword",
	"1.3.6.1.4.1.9.6.1.101.66.3.1.2":      "rlEmWebSecurityPassword",
	"1.3.6.1.4.1.9.6.1.101.69.1":          "rlTerminalDebugModePassword",
	"1.3.6.1.4.1.9.6.1.101.78.2.1.1.3":    "rlSshServerHostPublicKeyFragmentText",
	"1.3.6.1.4.1.9.6.1.101.78.2.113":      "rlSshServerAlgorithmsHostkey",
	"1.3.6.1.4.1.9.6.1.101.78.2.3.1.3":    "rlSshServerAuthorizedUserPublicKeyFragmentText",
	"1.3.6.1.4.1.9.6.1.101.78.2.8.1.4":    "rlSshServerImportExportSelfKeyFragmentText",
	"1.3.6.1.4.1.9.6.1.101.78.3.16":       "rlSshClientAlgorithmsHostkey",
	"1.3.6.1.4.1.9.6.1.101.78.3.3.1.3":    "rlSshClientSelfPublicKeyFragmentText",
	"1.3.6.1.4.1.9.6.1.101.78.3.6":        "rlSshClientPassword",
	"1.3.6.1.4.1.9.6.1.101.78.3.7.1.3":    "rlSshClientPasswordChangeUsername",
	"1.3.6.1.4.1.9.6.1.101.78.3.7.1.4":    "rlSshClientPasswordChangeOldPassword",
	"1.3.6.1.4.1.9.6.1.101.78.3.7.1.5":    "rlSshClientPasswordChangeNewPassword",
	"1.3.6.1.4.1.9.6.1.101.78.3.7.1.7":    "rlSshClientPasswordChangeFailureReason",
	"1.3.6.1.4.1.9.6.1.101.78.3.9.1.4":    "rlSshClientImportExportSelfKeyFragmentText",
	"1.3.6.1.4.1.9.6.1.101.79.16.1.19":    "rlAAALinePassword",
	"1.3.6.1.4.1.9.6.1.101.79.16.1.24":    "rlAAALinePasswordExpieryDate",
	"1.3.6.1.4.1.9.6.1.101.79.16.1.25":    "rlAAALinePasswordSalt",
	"1.3.6.1.4.1.9.6.1.101.79.16.1.27":    "rlAAALinePasswordCreationDate",
	"1.3.6.1.4.1.9.6.1.101.79.17.1.2":     "rlAAALocalUserPassword",
	"1.3.6.1.4.1.9.6.1.101.79.17.1.8":     "rlAAALocalPasswordExpieryDate",
	"1.3.6.1.4.1.9.6.1.101.79.17.1.9":     "rlAAALocalPasswordCreationDate",
	"1.3.6.1.4.1.9.6.1.101.79.18":         "rlAAASystemPasswordlevel1",
	"1.3.6.1.4.1.9.6.1.101.79.19":         "rlAAASystemPasswordlevel2",
	"1.3.6.1.4.1.9.6.1.101.79.20":         "rlAAASystemPasswordlevel3",
	"1.3.6.1.4.1.9.6.1.101.79.21":         "rlAAASystemPasswordlevel4",
	"1.3.6.1.4.1.9.6.1.101.79.22":         "rlAAASystemPasswordlevel5",
	"1.3.6.1.4.1.9.6.1.101.79.23":         "rlAAASystemPasswordlevel6",
	"1.3.6.1.4.1.9.6.1.101.79.24":         "rlAAASystemPasswordlevel7",
	"1.3.6.1.4.1.9.6.1.101.79.25":         "rlAAASystemPasswordlevel8",
	"1.3.6.1.4.1.9.6.1.101.79.26":         "rlAAASystemPasswordlevel9",
	"1.3.6.1.4.1.9.6.1.101.79.27":         "rlAAASystemPasswordlevel10",
	"1.3.6.1.4.1.9.6.1.101.79.28":         "rlAAASystemPasswordlevel11",
	"1.3.6.1.4.1.9.6.1.101.79.29":         "rlAAASystemPasswordlevel12",
	"1.3.6.1.4.1.9.6.1.101.79.30":         "rlAAASystemPasswordlevel13",
	"1.3.6.1.4.1.9.6.1.101.79.31":         "rlAAASystemPasswordlevel14",
	"1.3.6.1.4.1.9.6.1.101.79.32":         "rlAAASystemPasswordlevel15",
	"1.3.6.1.4.1.9.6.1.101.79.40.3":       "rlTacacsGlobalDefaultKey",
	"1.3.6.1.4.1.9.6.1.101.79.40.7.1.7":   "rlTacacsServerKey",
	"1.3.6.1.4.1.9.6.1.101.79.40.9.1.8":   "rlTacacsServerInetKey",
	"1.3.6.1.4.1.9.6.1.101.79.47.1.8":     "rlAAALinePassLoginDateTime",
	"1.3.6.1.4.1.9.6.1.101.79.49.1.5":     "rlAAASysPassStatPasswordExpieryDate",
	"1.3.6.1.4.1.9.6.1.101.79.49.1.6":     "rlAAASysPassStatPasswordCreationDate",
	"1.3.6.1.4.1.9.6.1.101.79.54.1.2":     "rlAAASystemPasswordVerificationOldPassword",
	"1.3.6.1.4.1.9.6.1.101.79.54.1.3":     "rlAAASystemPasswordSettingNewPassword",
	"1.3.6.1.4.1.9.6.1.101.79.54.1.4":     "rlAAASystemPasswordConfirmNewPassword",
	"1.3.6.1.4.1.9.6.1.101.79.59.1.10":    "rlAAALinePassLoginHistInetDateTime",
	"1.3.6.1.4.1.9.6.1.101.79.59.1.7":     "rlAAALinePassLoginHistInetRemoteInetAddress",
	"1.3.6.1.4.1.9.6.1.101.79.59.1.9":     "rlAAALinePassLoginHistInetLocalInetAddress",
	"1.3.6.1.4.1.9.6.1.101.79.68.1.2":     "rlAAALocalUserVerificationOldPassword",
	"1.3.6.1.4.1.9.6.1.101.79.68.1.3":     "rlAAALocalUserSettingNewPassword",
	"1.3.6.1.4.1.9.6.1.101.79.68.1.4":     "rlAAALocalUserConfirmNewPassword",
	"1.3.6.1.4.1.9.6.1.101.79.69":         "rlAAACreationDateSystemPasswordLevel15",
	"1.3.6.1.4.1.9.6.1.101.79.71.1.1":     "rlAAAPasswordComplexityExcludeKeywordName",
	"1.3.6.1.4.1.9.6.1.101.79.72.1.2":     "rlAAASysPassAttributePassword",
	"1.3.6.1.4.1.9.6.1.101.79.72.1.3":     "rlAAASysPassAttributeSalt",
	"1.3.6.1.4.1.9.6.1.101.79.73.1.4":     "rlAAALinePasswordVerificationOldPassword",
	"1.3.6.1.4.1.9.6.1.101.79.73.1.5":     "rlAAALinePasswordSettingNewPassword",
	"1.3.6.1.4.1.9.6.1.101.79.73.1.6":     "rlAAALinePasswordConfirmNewPassword",
	"1.3.6.1.4.1.9.6.1.101.79.74":         "rlAAAPasswordGeneratePassword",
	"1.3.6.1.4.1.9.6.1.101.79.76.1.3":     "rlAAAPasswordHistoryLocalUserEncPassword",
	"1.3.6.1.4.1.9.6.1.101.79.76.1.4":     "rlAAAPasswordHistoryLocalUserSalt",
	"1.3.6.1.4.1.9.6.1.101.79.77.1.2":     "rlAAAPasswordHistorySystemPasswordEncPassword",
	"1.3.6.1.4.1.9.6.1.101.79.77.1.3":     "rlAAAPasswordHistorySystemPasswordSalt",
	"1.3.6.1.4.1.9.6.1.101.79.78.1.5":     "rlAAAPasswordHistoryLinePasswordEncPassword",
	"1.3.6.1.4.1.9.6.1.101.79.78.1.6":     "rlAAAPasswordHistoryLinePasswordSalt",
	"1.3.6.1.4.1.9.6.1.101.80.5":          "rlRadiusGlobalDefaultKey",
	"1.3.6.1.4.1.9.6.1.101.80.7.1.8":      "rlRadiusServerKey",
	"1.3.6.1.4.1.9.6.1.101.80.8.1.9":      "rlRadiusServerInetKey",
	"1.3.6.1.4.1.9.6.1.101.86.1.1.3":      "rlMD5KeyChainKey",
	"1.3.6.1.4.1.9.6.1.101.86.1.1.4":      "rlMD5KeyChainKeyStartAccept",
	"1.3.6.1.4.1.9.6.1.101.86.1.1.5":      "rlMD5KeyChainKeyStartGenerate",
	"1.3.6.1.4.1.9.6.1.101.86.1.1.6":      "rlMD5KeyChainKeyStopGenerate",
	"1.3.6.1.4.1.9.6.1.101.86.1.1.7":      "rlMD5KeyChainKeyStopAccept",
	"1.3.6.1.4.1.9.6.1.101.86.2.1.4":      "rlKeyChainMngKey",
	"1.3.6.1.4.1.9.6.1.101.86.2.1.5":      "rlKeyChainMngKeyStartAccept",
	"1.3.6.1.4.1.9.6.1.101.86.2.1.6":      "rlKeyChainMngKeyStartGenerate",
	"1.3.6.1.4.1.9.6.1.101.86.2.1.7":      "rlKeyChainMngKeyStopGenerate",
	"1.3.6.1.4.1.9.6.1.101.86.2.1.8":      "rlKeyChainMngKeyStopAccept",
	"1.3.6.1.4.1.9.6.1.101.92.2.2.13.1.2": "rlSntpAuthenticationKeyValue",
	"1.3.6.1.4.1.9.6.1.101.95.32.1.1":     "rldot1xSupplicantCredentialName",
	"1.3.6.1.4.1.9.6.1.101.95.32.1.2":     "rldot1xSupplicantCredentialPendingDescription",
	"1.3.6.1.4.1.9.6.1.101.95.32.1.3":     "rldot1xSupplicantCredentialPendingUsername",
	"1.3.6.1.4.1.9.6.1.101.95.32.1.4":     "rldot1xSupplicantCredentialPendingPassword",
	"1.3.6.1.4.1.9.6.1.101.95.33.1.1":     "rldot1xSupplicantCredentialDescription",
	"1.3.6.1.4.1.9.6.1.101.95.33.1.2":     "rldot1xSupplicantCredentialUsername",
	"1.3.6.1.4.1.9.6.1.101.95.33.1.3":     "rldot1xSupplicantCredentialPassword",
	"1.3.6.1.4.1.9.6.1.101.95.33.1.4":     "rldot1xSupplicantCredentialPasswordMD5",
	"1.3.6.1.4.1.9.6.1.101.95.34.1.1":     "rldot1xSupplicantConfigurationCredentialName",
	"1.3.6.1.4.1.9.6.1.101.95.39":         "rldot1xMacAuthPassword",
	"1.3.6.1.4.1.9.6.1.101.95.41":         "rldot1xMacAuthPasswordMD5",
	"1.3.6.1.4.1.9.6.1.101.98.1.8.1.1":    "rlUsmUserAuthPassword",
	"1.3.6.1.4.1.9.6.1.101.98.1.8.1.2":    "rlUsmUserPrivPassword",
	"1.3.6.1.4.1.9.6.1.101.98.5.1.11":     "rndCommunityInetAltAddr",
	"1.3.6.1.4.1.9.6.1.101.98.5.1.8":      "rndCommunityInetOwner",
	"1.3.6.1.4.1.9.6.1.101.98.8.1.1.3":    "rlSnmpClientAgentsCommunity",
	"1.3.6.1.4.1.9.6.1.101.98.8.1.1.7":    "rlSnmpClientAgentsAuthKey",
	"1.3.6.1.4.1.9.6.1.101.98.8.1.1.8":    "rlSnmpClientAgentsPrivKey",
	"1.3.6.1.6.3.18.1.1.1.2":              "snmpCommunityName",
	"1.3.6.1.6.3.18.1.1.1.3":              "snmpCommunitySecurityName",
	"1.3.6.1.6.3.18.1.1.1.4":              "snmpCommunityContextEngineID",
	"1.3.6.1.6.3.18.1.1.1.5":              "snmpCommunityContextName",
	"1.3.6.1.6.3.18.1.1.1.6":              "snmpCommunityTransportTag",
}
