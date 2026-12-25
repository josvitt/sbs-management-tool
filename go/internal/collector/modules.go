package collector

import (
	"sync/atomic"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// The panels whose data is a server-side view rather than health tables:
// read over one session, one after another, each by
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
	"flash":       func(r *reads.R, _ map[string]any) (any, error) { return r.ListFlash() },
	"captures":    func(r *reads.R, _ map[string]any) (any, error) { return r.ListCaptures() },
	"maint":       func(r *reads.R, _ map[string]any) (any, error) { return r.ReadMaint() },
	"system":      func(r *reads.R, _ map[string]any) (any, error) { return r.ReadSystem() },
	"ports":       func(r *reads.R, _ map[string]any) (any, error) { return r.ReadPorts() },
	"stp":         func(r *reads.R, _ map[string]any) (any, error) { return r.ReadStp() },
	"security":    func(r *reads.R, _ map[string]any) (any, error) { return r.ReadSecurity() },
	"ipv6":        func(r *reads.R, _ map[string]any) (any, error) { return r.ReadIpv6() },
	"qos":         func(r *reads.R, _ map[string]any) (any, error) { return r.ReadQos() },
	"dhcp":        func(r *reads.R, _ map[string]any) (any, error) { return r.ReadDhcp() },
	"fhs":         func(r *reads.R, _ map[string]any) (any, error) { return r.ReadFhs() },
	"monitor":     func(r *reads.R, _ map[string]any) (any, error) { return r.ReadMonitor() },
	"logs":        func(r *reads.R, _ map[string]any) (any, error) { return r.ReadLogs() },
	"watch":       func(r *reads.R, _ map[string]any) (any, error) { return r.ReadWatch() },
	"stats":       func(r *reads.R, _ map[string]any) (any, error) { return r.ReadStats() },
	"access":      func(r *reads.R, _ map[string]any) (any, error) { return r.ReadAccess() },
	"phonepower":  func(r *reads.R, _ map[string]any) (any, error) { return r.ReadPhonePower() },
	"neighbours":  func(r *reads.R, _ map[string]any) (any, error) { return r.ReadNeighbours() },
	"vlanExtras":  func(r *reads.R, _ map[string]any) (any, error) { return r.ReadVlanExtras() },
	"admin":       func(r *reads.R, _ map[string]any) (any, error) { return r.ReadAdmin() },
	"mactables":   func(r *reads.R, _ map[string]any) (any, error) { return r.ReadMacTables() },
	"cdpsettings": func(r *reads.R, _ map[string]any) (any, error) { return r.ReadCdp() },
	"vlanMore":    func(r *reads.R, _ map[string]any) (any, error) { return r.ReadVlanMore() },
	"iprouting":   func(r *reads.R, _ map[string]any) (any, error) { return r.ReadIpRouting() },
	"adminExtras": func(r *reads.R, _ map[string]any) (any, error) { return r.ReadAdminExtras() },
	"hardware":    func(r *reads.R, _ map[string]any) (any, error) { return r.ReadHardware() },
	"smartport":   func(r *reads.R, _ map[string]any) (any, error) { return r.ReadSmartport() },
	"ipv6cfg":     func(r *reads.R, _ map[string]any) (any, error) { return r.ReadIpv6Config() },
	"dhcpserver":  func(r *reads.R, _ map[string]any) (any, error) { return r.ReadDhcpServer() },
	"advsec":      func(r *reads.R, _ map[string]any) (any, error) { return r.ReadAdvsec() },
	"mcastGroups": func(r *reads.R, _ map[string]any) (any, error) { return r.ReadMcastGroups() },
	"asv":         func(r *reads.R, _ map[string]any) (any, error) { return r.ReadAsv() },
	"snmpfilters": func(r *reads.R, _ map[string]any) (any, error) { return r.ReadSnmpFilters() },
	"snmpengine":  func(r *reads.R, _ map[string]any) (any, error) { return r.ReadSnmpEngine() },
	"mcastcfg":    func(r *reads.R, _ map[string]any) (any, error) { return r.ReadMulticast() },
}

// One part of a module, read on its own for a trap ("module.part").
var partReaders = map[string]reader{
	"system.time":      func(r *reads.R, _ map[string]any) (any, error) { return r.ReadTime() },
	"ports.security":   func(r *reads.R, _ map[string]any) (any, error) { return r.ReadPortSecurity() },
	"ports.errdisable": func(r *reads.R, _ map[string]any) (any, error) { return r.ReadPortErrdisable() },
	"ports.poe":        func(r *reads.R, _ map[string]any) (any, error) { return r.ReadPortPoe() },
}

func readerOf(k string) reader {
	if f, ok := readers[k]; ok {
		return f
	}
	return partReaders[k]
}

// CollectModules is collectModulesFor: the modules (or parts) named, over
// one session. The present interfaces are read first, once, for every
// reader that needs them. cols, for each whole module that read cleanly, is
// the MIB columns (and scalars) its read touched: a write to one of them
// is read again (the read-back after a write).
func CollectModules(db *mib.DB, target map[string]any, keys []string) (out map[string]any, cols map[string][]string, err error) {
	return collectModules(db, target, keys, nil, false)
}

// CollectModulesUntil is CollectModules as the collector runs it: in the
// background (a page's read or a write on the switch goes first), and
// ending when stop closes, the modules not yet read left out and err
// snmpx.ErrStopped, or when the switch stops answering, err snmpx.ErrSilent.
func CollectModulesUntil(db *mib.DB, target map[string]any, keys []string, stop <-chan struct{}) (out map[string]any, cols map[string][]string, err error) {
	return collectModules(db, target, keys, stop, true)
}

func collectModules(db *mib.DB, target map[string]any, keys []string, stop <-chan struct{}, background bool) (out map[string]any, cols map[string][]string, err error) {
	out = map[string]any{}
	cols = map[string][]string{}
	var want []string
	for _, k := range keys {
		if readerOf(k) != nil {
			want = append(want, k)
		}
	}
	if len(want) == 0 {
		return out, cols, nil
	}
	s, err := snmpx.Open(snmpx.TargetFrom(target))
	if err != nil {
		return nil, nil, err
	}
	defer s.Close()
	s.Stop = stop
	s.Background = background
	if background {
		s.Silent = new(atomic.Int32)
	}
	r := reads.New(s, db)
	var seen map[string]bool
	s.Seen = func(oid string) {
		if seen != nil {
			if c := ColumnOf(db, oid); c != "" {
				seen[c] = true
			}
		}
	}
	_, _ = r.PresentTypes()
	for _, k := range want {
		if s.Stopped() {
			return out, cols, snmpx.ErrStopped
		}
		seen = map[string]bool{}
		v, err := readerOf(k)(r, target)
		if s.GoneSilent() {
			return out, cols, snmpx.ErrSilent
		}
		if s.Stopped() {
			// Cut off part-way: what it read is not the module.
			return out, cols, snmpx.ErrStopped
		}
		if err != nil {
			out[k] = map[string]any{"ok": false, "error": err.Error()}
		} else {
			out[k] = v
			if readers[k] != nil && !failed(v) {
				list := make([]string, 0, len(seen))
				for c := range seen {
					list = append(list, c)
				}
				cols[k] = list
			}
		}
	}
	seen = nil
	return out, cols, nil
}

// ColumnOf is the MIB column (or scalar) an OID is an instance of, "" when
// the MIB does not know it.
func ColumnOf(db *mib.DB, oid string) string {
	if e, _ := db.EntryFor(oid); e != nil {
		return e.OID
	}
	return ""
}

// ReadBack is the GET of what a write set: each answer described, varbind
// errors left out (module-collection.js readBack's cells).
func ReadBack(db *mib.DB, target map[string]any, oids []string) ([]map[string]any, error) {
	s, err := snmpx.Open(snmpx.TargetFrom(target))
	if err != nil {
		return nil, err
	}
	defer s.Close()
	vbs, err := s.Get(oids)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, vb := range vbs {
		if !vb.IsError() {
			out = append(out, snmpx.Describe(db, vb))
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
