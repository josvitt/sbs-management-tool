package labtests

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// oid-get-probe: a read-only GET of each OID in a list (a JSON array of
// OIDs, --targets=<file>), to tell the objects a walk did not meet apart:
// noSuchObject (not in this firmware), noSuchInstance (there, but no such
// row or no value), a value (there, but GETNEXT skips it), or an error.
// Results go to get.jsonl in the results folder (as oid-walk-probe's lines,
// plus "e" for an error). Ten OIDs a GET, one at a time after an error.
// sysUpTime is read every 100 requests; a drop stops the run (exit 4).
func init() {
	register(Test{Name: "oid-get-probe", Run: runOIDGetProbe, Minutes: 120,
		Usage:    "<address> <results folder> --targets=<file> [--rps=25]",
		NotInAll: "a read-only check of which MIB objects the firmware has, not a test of the app",
		SNMP:     &labkit.Options{Timeout: 8 * time.Second, Retries: 1}})
}

func runOIDGetProbe(k *labkit.Kit, a Args) int {
	const readOnly = "Read only: nothing was written to the switch."
	rps := a.Flags["rps"]
	if rps == "" {
		rps = "25"
	}
	os.Setenv("SNMP_MAX_RPS", rps)
	var targets []string
	raw, err := os.ReadFile(a.Flags["targets"])
	if err == nil {
		err = json.Unmarshal(raw, &targets)
	}
	if !k.Check("the targets file was read", err == nil && a.OutDir != "", errText(err)) {
		return k.Finish("", false, "-")
	}
	os.MkdirAll(a.OutDir, 0o755)
	f, err := os.Create(filepath.Join(a.OutDir, "get.jsonl"))
	if !k.Check("the results file opened", err == nil, errText(err)) {
		return k.Finish("", false, "-")
	}
	w := bufio.NewWriter(f)
	defer func() { w.Flush(); f.Close() }()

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
	up, ok := uptime()
	if !k.Check("the switch answers sysUpTime", ok) {
		return k.Finish("RESTORED OK", false, readOnly)
	}
	if v, ok := k.Num(walkUnsaved); ok {
		k.Sayf("  unsaved changes before (1 saved, 2 unsaved): %d", v)
	}
	write := func(line map[string]any) {
		b, _ := json.Marshal(line)
		w.Write(b)
		w.WriteByte('\n')
	}
	one := func(vb snmpx.Varbind) {
		line := walkLine(k, vb)
		if vb.IsError() {
			delete(line, "v")
			line["e"] = snmpx.TypeName(vb.Type)
		}
		write(line)
	}
	requests := 0
	counts := map[string]int{}
	start := time.Now()
	for i := 0; i < len(targets); i += 10 {
		batch := targets[i:min(i+10, len(targets))]
		vbs, err := s.Get(batch)
		requests++
		if err == nil && len(vbs) == len(batch) {
			for j, vb := range vbs {
				vb.OID = batch[j]
				one(vb)
				counts[snmpx.TypeName(vb.Type)]++
			}
		} else {
			for _, o := range batch {
				vbs, err := s.Get([]string{o})
				requests++
				if err != nil || len(vbs) != 1 {
					write(map[string]any{"o": o, "e": k.Hide(errText(err))})
					counts["error"]++
					continue
				}
				vbs[0].OID = o
				one(vbs[0])
				counts[snmpx.TypeName(vbs[0].Type)]++
			}
		}
		if (i/10)%10 == 9 {
			w.Flush()
			u, alive := uptime()
			if !alive || u < up {
				k.Check("the switch kept answering", false, "stopped or restarted near "+batch[0])
				k.Finish("RESTORED OK", false, readOnly)
				return 4
			}
			up = u
		}
	}
	w.Flush()
	k.Sayf("  %d OIDs, %d requests, %ds: %s", len(targets), requests, int(time.Since(start).Seconds()), labkit.JSON(counts))
	if v, ok := k.Num(walkUnsaved); ok {
		k.Sayf("  unsaved changes after (1 saved, 2 unsaved): %d", v)
	}
	return k.Finish("RESTORED OK", true, readOnly)
}
