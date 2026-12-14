package labtests

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/josvitt/sbs-management-tool/go/internal/health"
	"github.com/josvitt/sbs-management-tool/go/internal/labkit"
	"github.com/josvitt/sbs-management-tool/go/internal/mib"
)

// trimmed-reads-probe: the reads that skip what the switch leaves empty
// still find everything. The Drops and hardware read (/api/watch/status)
// names each optical module with its vendor, model and serial, now that it
// reads the model and serial for module rows only; a full collection has
// port-mode, bridge-port, 802.1X and LACP rows for every port and port
// channel, now that it asks for ports and port channels only. Read only.
func init() {
	register(Test{Name: "trimmed-reads-probe", Run: runTrimmedReadsProbe, Minutes: 3,
		NotInAll: "a read-only check of the trimmed reads"})
}

func runTrimmedReadsProbe(k *labkit.Kit, a Args) int {
	const saved = "1.3.6.1.4.1.9.6.1.101.1.13.0"
	before, _ := k.Get(saved)
	if len(before) > 0 {
		k.Sayf("  unsaved before: %s (1 saved, 2 unsaved)", valueWords(before[0].Value))
	}
	if !k.Check("start the app", k.StartApp() == nil) {
		return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
	}
	defer k.Stop()

	w := k.Post("/api/watch/status", nil)
	k.Check("read Drops and hardware", w.HTTPOK, w.Error())
	sfp := w.J("sfp")
	modules := 0
	for _, s := range sfp.L() {
		m := s.G("module")
		if m.Nil() {
			continue
		}
		modules++
		k.Sayf("  module ifIndex %d (%s): vendor %q, model %q, serial set %v", s.G("ifIndex").I(), s.G("port").S(),
			m.G("vendor").S(), m.G("kind").S(), !m.G("serial").Nil())
		k.Check(fmt.Sprintf("module at ifIndex %d has vendor, model and serial", s.G("ifIndex").I()),
			!m.G("vendor").Nil() && !m.G("kind").Nil() && !m.G("serial").Nil())
	}
	k.Check("at least one module found", modules > 0, fmt.Sprintf("%d modules", modules))

	db := mib.Load(filepath.Join(k.Root, "public", "mib", "oid-db.json"))
	h, err := health.Collect(db, map[string]any(k.TargetJSON()), "", health.Opts{})
	if k.Check("full collection", err == nil, errText(err)) {
		// The collection's interface rows leave the type out by the time
		// they are returned, so the types are read from the switch.
		var want []string
		types, err := k.Walk("1.3.6.1.4.1.9.6.1.101.54.43.1.3")
		k.Check("walk rlifPresentType", err == nil && len(types) > 0, errText(err))
		for _, v := range types {
			i := v.OID[strings.LastIndex(v.OID, ".")+1:]
			t := labkit.Num(v.Value)
			n := 0
			fmt.Sscan(i, &n)
			if (t == 6 && n > 0 && n < 1000) || t == 161 {
				want = append(want, i)
			}
		}
		k.Sayf("  %d ports and port channels present", len(want))
		k.Check("found the ports", len(want) > 0)
		for _, key := range []string{"portModes", "portAccessVlan", "portL2L3", "bridgePorts", "dot1xPortCfg", "lagPortKey"} {
			have := map[string]bool{}
			for _, r := range asRows(h[key]) {
				have[fmt.Sprint(r["index"])] = true
			}
			var missing []string
			for _, i := range want {
				// 802.1X and LACP have no port-channel rows.
				if !have[i] && !(strings.HasPrefix(i, "10") && len(i) == 4 && (key == "dot1xPortCfg" || key == "lagPortKey")) {
					missing = append(missing, i)
				}
			}
			k.Check(fmt.Sprintf("%s has a row for every port (%d rows)", key, len(have)), len(missing) == 0, strings.Join(missing, " "))
		}
	}
	after, _ := k.Get(saved)
	if len(after) > 0 {
		k.Sayf("  unsaved after: %s", valueWords(after[0].Value))
	}
	return k.Finish("RESTORED OK", true, "Read only: nothing was written to the switch.")
}

func asRows(v any) []map[string]any {
	var out []map[string]any
	switch l := v.(type) {
	case []map[string]any:
		out = l
	case []any:
		for _, r := range l {
			if m, ok := r.(map[string]any); ok {
				out = append(out, m)
			}
		}
	}
	return out
}
