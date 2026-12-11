package labtests

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// oid-set-probe: for each object in a list (--targets=<file>, a JSON array
// of {"o": instance OID, "n": name}), reads it, SETs the value it already
// has (same type, same bytes, one object a PDU) and reads it again, to see
// which writable objects the switch takes a SET of. A value that reads
// differently afterwards is set back at once. The list leaves out anything
// that could restart, reset or cut off the switch (made by the MIB
// viewer's build, oidlab.py). sysUpTime is read after every SET; if the
// switch stops answering or restarts, the run stops (exit 4) naming the
// object. Results go to set.jsonl in the results folder. Never saves.
func init() {
	register(Test{Name: "oid-set-probe", Run: runOIDSetProbe, Minutes: 180,
		Usage:    "<address> <results folder> --targets=<file> [--rps=10] [--from=<n>]",
		NotInAll: "writes every listed object's own value back, to learn which the switch takes; not a test of the app",
		SNMP:     &labkit.Options{Timeout: 8 * time.Second, Retries: 0}})
}

type setTarget struct {
	O string `json:"o"`
	N string `json:"n"`
}

func runOIDSetProbe(k *labkit.Kit, a Args) int {
	rps := a.Flags["rps"]
	if rps == "" {
		rps = "10"
	}
	os.Setenv("SNMP_MAX_RPS", rps)
	var targets []setTarget
	raw, err := os.ReadFile(a.Flags["targets"])
	if err == nil {
		err = json.Unmarshal(raw, &targets)
	}
	if !k.Check("the targets file was read", err == nil && a.OutDir != "", errText(err)) {
		return k.Finish("", false, "-")
	}
	from := 0
	if v := a.Flags["from"]; v != "" {
		from = int(labkit.Num(v))
	}
	os.MkdirAll(a.OutDir, 0o755)
	f, err := os.OpenFile(filepath.Join(a.OutDir, "set.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if !k.Check("the results file opened", err == nil, errText(err)) {
		return k.Finish("", false, "-")
	}
	w := bufio.NewWriter(f)
	defer func() { w.Flush(); f.Close() }()
	write := func(line map[string]any) {
		b, _ := json.Marshal(line)
		w.Write(b)
		w.WriteByte('\n')
		w.Flush()
	}
	s, err := k.Session()
	if !k.Check("an SNMP session opened", err == nil, errText(err)) {
		return k.Finish("NOT RESTORED", false, "-")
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
	read := func(o string) (snmpx.Varbind, error) {
		vbs, err := s.Get([]string{o})
		if err != nil {
			return snmpx.Varbind{}, err
		}
		if len(vbs) != 1 {
			return snmpx.Varbind{}, errors.New("no answer")
		}
		return vbs[0], nil
	}
	up, ok := uptime()
	if !k.Check("the switch answers sysUpTime", ok) {
		return k.Finish("RESTORED OK", false, "Nothing was written.")
	}
	if v, ok := k.Num(walkUnsaved); ok {
		k.Sayf("  unsaved changes before (1 saved, 2 unsaved): %d", v)
	}
	counts := map[string]int{}
	var notBack []string
	setVB := func(o string, v snmpx.Varbind) snmpx.SetVB {
		val := v.Value
		if u, ok := val.(uint64); ok {
			val = int64(u)
		}
		return snmpx.SetVB{OID: o, Type: v.Type, Value: val}
	}
	for i := from; i < len(targets); i++ {
		t := targets[i]
		line := map[string]any{"i": i, "o": t.O, "n": t.N}
		before, err := read(t.O)
		switch {
		case err != nil:
			line["r"], line["err"] = "unread", k.Hide(err.Error())
		case before.IsError():
			line["r"] = "missing"
		case before.Type != 2 && before.Type != 4 && before.Type != 6 && before.Type != 64 && before.Type != 65 && before.Type != 66 && before.Type != 67:
			line["r"], line["t"] = "type not settable here", snmpx.TypeName(before.Type)
		default:
			line["t"] = snmpx.TypeName(before.Type)
			line["before"] = k.Hide(labkit.Enc(before.Value))
			got, err := s.Set([]snmpx.SetVB{setVB(t.O, before)})
			if err == nil {
				for _, v := range got {
					if v.IsError() {
						err = errors.New(v.ErrorText())
					}
				}
			}
			if err != nil {
				line["r"], line["err"] = "refused", k.Hide(err.Error())
				var se *snmpx.StatusError
				if errors.As(err, &se) && se.SwitchSays != "" {
					line["says"] = k.Hide(se.SwitchSays)
				}
			} else {
				line["r"] = "accepted"
			}
			u, alive := uptime()
			if !alive {
				k.Say("  the switch stopped answering after the SET of " + t.N + " (" + t.O + "); waiting up to 6 minutes")
				deadline := time.Now().Add(6 * time.Minute)
				for time.Now().Before(deadline) && !alive {
					time.Sleep(20 * time.Second)
					u, alive = uptime()
				}
			}
			if !alive || u < up {
				line["r"] = "switch restarted or stopped answering"
				write(line)
				k.Check("the switch kept answering", false, "after the SET of "+t.N+" ("+t.O+"), item "+labkit.Str(i))
				k.Finish("NOT RESTORED", false, "Stopped at item "+labkit.Str(i)+". Nothing was saved to startup.")
				return 4
			}
			up = u
			after, err := read(t.O)
			if err == nil && !after.IsError() && labkit.Enc(after.Value) != labkit.Enc(before.Value) {
				line["after"] = k.Hide(labkit.Enc(after.Value))
				if _, err := s.Set([]snmpx.SetVB{setVB(t.O, before)}); err != nil {
					line["putBack"] = "refused: " + k.Hide(err.Error())
				}
				again, err := read(t.O)
				if err == nil && labkit.Enc(again.Value) == labkit.Enc(before.Value) {
					line["putBack"] = "ok"
				} else {
					notBack = append(notBack, t.N+" ("+t.O+")")
					if line["putBack"] == nil {
						line["putBack"] = "differs"
					}
				}
			}
		}
		counts[labkit.Str(line["r"])]++
		write(line)
		if (i+1)%200 == 0 {
			k.Sayf("  … %d of %d: %s", i+1, len(targets), labkit.JSON(counts))
		}
	}
	k.Sayf("  %d objects: %s", len(targets)-from, labkit.JSON(counts))
	if v, ok := k.Num(walkUnsaved); ok {
		k.Sayf("  unsaved changes after (1 saved, 2 unsaved): %d", v)
	}
	if len(notBack) > 0 {
		for _, n := range notBack {
			k.Say("  NOT PUT BACK: " + n)
		}
		return k.Finish("NOT RESTORED", false, labkit.PutBacks)
	}
	return k.Finish("RESTORED OK", true, labkit.PutBacks)
}
