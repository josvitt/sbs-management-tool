package collector

import (
	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The panels whose data is a server-side view rather than health tables
// (module-collection.js): read over one session, one after another, each by
// the same function its route uses. A module that fails is
// { ok: false, error } and does not stop the others.

type reader func(r *reads.R, target map[string]any) (any, error)

var readers = map[string]reader{
	"snmpConfig": func(r *reads.R, t map[string]any) (any, error) {
		meta := reads.SnmpMeta{Version: t["version"], Community: t["community"]}
		if v3, ok := t["v3"].(map[string]any); ok {
			meta.User = v3["username"]
		}
		return r.ReadSnmpConfig(meta), nil
	},
	"flash":      func(r *reads.R, _ map[string]any) (any, error) { return r.ListFlash() },
	"captures":   func(r *reads.R, _ map[string]any) (any, error) { return r.ListCaptures() },
	"maint":      func(r *reads.R, _ map[string]any) (any, error) { return r.ReadMaint() },
	"system":     func(r *reads.R, _ map[string]any) (any, error) { return r.ReadSystem() },
	"ports":      func(r *reads.R, _ map[string]any) (any, error) { return r.ReadPorts() },
	"stp":        func(r *reads.R, _ map[string]any) (any, error) { return r.ReadStp() },
	"security":   func(r *reads.R, _ map[string]any) (any, error) { return r.ReadSecurity() },
	"ipv6":       func(r *reads.R, _ map[string]any) (any, error) { return r.ReadIpv6() },
	"qos":        func(r *reads.R, _ map[string]any) (any, error) { return r.ReadQos() },
	"dhcp":       func(r *reads.R, _ map[string]any) (any, error) { return r.ReadDhcp() },
	"monitor":    func(r *reads.R, _ map[string]any) (any, error) { return r.ReadMonitor() },
	"logs":       func(r *reads.R, _ map[string]any) (any, error) { return r.ReadLogs() },
	"watch":      func(r *reads.R, _ map[string]any) (any, error) { return r.ReadWatch() },
	"access":     func(r *reads.R, _ map[string]any) (any, error) { return r.ReadAccess() },
	"phonepower": func(r *reads.R, _ map[string]any) (any, error) { return r.ReadPhonePower() },
	"neighbours": func(r *reads.R, _ map[string]any) (any, error) { return r.ReadNeighbours() },
}

// One part of a module, read on its own for a trap ("module.part").
var partReaders = map[string]reader{
	"system.time":    func(r *reads.R, _ map[string]any) (any, error) { return r.ReadTime() },
	"ports.security": func(r *reads.R, _ map[string]any) (any, error) { return r.ReadPortSecurity() },
}

func readerOf(k string) reader {
	if f, ok := readers[k]; ok {
		return f
	}
	return partReaders[k]
}

// CollectModules is collectModulesFor: the modules (or parts) named, over
// one session. The present interfaces are read first, once, for every
// reader that needs them.
func CollectModules(db *mib.DB, target map[string]any, keys []string) (map[string]any, error) {
	out := map[string]any{}
	var want []string
	for _, k := range keys {
		if readerOf(k) != nil {
			want = append(want, k)
		}
	}
	if len(want) == 0 {
		return out, nil
	}
	s, err := snmpx.Open(snmpx.TargetFrom(target))
	if err != nil {
		return nil, err
	}
	defer s.Close()
	r := reads.New(s, db)
	_, _ = r.PresentTypes()
	for _, k := range want {
		v, err := readerOf(k)(r, target)
		if err != nil {
			out[k] = map[string]any{"ok": false, "error": err.Error()}
		} else {
			out[k] = v
		}
	}
	return out, nil
}

// ScalarsFromModules is scalarsFromModules: the clock scalars a System
// read (or its time part) also holds.
func ScalarsFromModules(got map[string]any) map[string]any {
	var sys any = got["system"]
	if sys == nil {
		if t, ok := got["system.time"]; ok && t != nil {
			sys = reads.M{"time": t}
		}
	}
	if sys == nil || failed(sys) {
		return map[string]any{}
	}
	return reads.ClockScalars(sys)
}

// failed is (v.ok === false || v.error).
func failed(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	if m["ok"] == false {
		return true
	}
	return reads.Truthy(m["error"])
}
