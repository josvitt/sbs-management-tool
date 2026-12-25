package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"os"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/checks"
	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/health"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
	"github.com/josvitt/sbs-management-tool/go/internal/store"
)

// The collector's wiring and its routes.

// The server-side panels: read with every full collection, or when the
// settings are read (after a change, a reboot, a Refresh, or hourly).
var (
	everyCycle = []string{"captures", "logs", "watch", "stats"}
	onSettings = []string{"snmpConfig", "flash", "maint", "system", "ports", "stp", "security", "ipv6", "qos", "dhcp", "fhs", "monitor", "access", "phonepower", "neighbours", "vlanExtras", "admin", "mactables", "cdpsettings", "vlanMore", "adminExtras", "hardware", "smartport", "ipv6cfg", "mcastGroups", "asv", "snmpfilters", "snmpengine", "iprouting", "mcastcfg", "dhcpserver", "advsec"}
)

func intsToStrings(xs []int) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = itoaInt(x)
	}
	return out
}

func itoaInt(n int) string { b, _ := json.Marshal(n); return string(b) }

// newCollector makes the collector over this install folder.
func (s *Server) newCollector() *collector.Collector {
	fetch := s.collectorFetch // the running config over the TFTP receiver (cfgcopy)
	return collector.New(collector.Deps{
		Probe: func(t map[string]any, plan *checks.Plan) *collector.Probe { return collector.RunProbe(s.MIB, t, plan) },
		Plan: func() *checks.Plan {
			p := checks.MakePlan(s.AppDir)
			return &p
		},
		BuildAlerts: func(h map[string]any) []map[string]any { return health.BuildAlerts(h) },
		Place: func(full, fresh []map[string]any, p checks.Plan) []map[string]any {
			return checks.PlaceFindings(full, fresh, p)
		},
		Collect: func(t map[string]any, o collector.CollectOpts) (map[string]any, error) {
			return health.Collect(s.MIB, t, "", health.Opts{Only: o.Only, OnlyPorts: intsToStrings(o.OnlyPorts), Known: o.Known, Reuse: o.Reuse, Stop: o.Stop, Background: true})
		},
		RequestsSent: snmpx.RequestsSent,
		ReadPorts: func(t map[string]any, ix []int) (map[string]any, error) {
			return health.ReadPortRows(s.MIB, t, ix)
		},
		LoadSwitches: func() []map[string]any {
			st, bad := s.Vault.Load()
			if bad || st == nil {
				return nil
			}
			return keepableSwitches(st.Switches)
		},
		SettingsTables: health.SettingsTables(),
		EveryCycle:     everyCycle,
		OnSettings:     onSettings,
		CollectModules: func(t map[string]any, keys []string, stop <-chan struct{}) (map[string]any, map[string][]string, error) {
			return collector.CollectModulesUntil(s.MIB, t, keys, stop)
		},
		ReadBack: func(t map[string]any, oids []string) ([]map[string]any, error) {
			return collector.ReadBack(s.MIB, t, oids)
		},
		ColumnOf:           func(oid string) string { return collector.ColumnOf(s.MIB, oid) },
		FetchConfig:        fetch,
		ScalarsFromModules: collector.ScalarsFromModules,
		History:            s.History,
		PortHistory:        s.PortHist,
		Events:             s.Events,
		SaveLast: func(key string, at time.Time, js []byte) {
			if s.LastRead == nil {
				return
			}
			if err := s.LastRead.Save(key, at, js); err != nil {
				log.Printf("[collector] Could not keep the last read: %s: %v", key, err)
			}
		},
		LoadLast: func(key string) ([]byte, time.Time) {
			if s.LastRead == nil {
				return nil, time.Time{}
			}
			return s.LastRead.Load(key)
		},
	})
}

// StartCollector runs the collector unless SBS_COLLECTOR is 0 or off (the
// bundle check, which only needs the server to answer).
func (s *Server) StartCollector() {
	if v := os.Getenv("SBS_COLLECTOR"); v == "0" || v == "off" {
		return
	}
	s.adoptOldVersions()
	s.Collector.Start(true)
}

// Shutdown stops the collector and writes the pending history.
func (s *Server) Shutdown() {
	s.Updater.Stop()
	s.StopReceivers()
	s.Collector.Stop()
	s.History.Flush()
	s.PortHist.Flush()
}

// writeBytes answers with JSON made earlier.
func writeBytes(w http.ResponseWriter, status int, b []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(b)
	_, _ = w.Write([]byte("\n"))
}

func jsonOf(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return bytes.TrimRight(b.Bytes(), "\n")
}

// numberOr is Number(x) || d for a query value.
func numberOr(x string, d float64) float64 {
	n := reads.Number(x)
	if math.IsNaN(n) || n == 0 {
		return d
	}
	return n
}

func (s *Server) collectorRoutes() {
	// Metric history.
	s.mux.HandleFunc("POST /api/history", s.post(func(w http.ResponseWriter, b map[string]any) {
		host, _ := b["host"].(string)
		if !reads.Truthy(b["host"]) {
			fail(w, 400, "host is required.")
			return
		}
		if host == "" {
			host = reads.String(b["host"])
		}
		var samples []map[string]any
		if list, ok := b["samples"].([]any); ok {
			for _, x := range list {
				if m, ok := x.(map[string]any); ok {
					samples = append(samples, m)
				} else {
					samples = append(samples, map[string]any{})
				}
			}
		}
		writeJSON(w, 200, map[string]any{"added": s.History.Append(host, samples, reads.Number)})
	}))
	s.mux.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		host := r.URL.Query().Get("host")
		if host == "" {
			fail(w, 400, "host is required.")
			return
		}
		// after: only the samples later than that time (epoch ms), for a page
		// that already holds the ones before it.
		var list store.Samples
		if after := numberOr(r.URL.Query().Get("after"), 0); after > 0 {
			list = s.History.After(host, after)
		} else {
			list = s.History.Get(host, numberOr(r.URL.Query().Get("since"), 0))
		}
		writeJSON(w, 200, store.Obj{{K: "host", V: host}, {K: "samples", V: list}})
	})
	s.mux.HandleFunc("GET /api/history/hosts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"hosts": s.History.Hosts()})
	})
	s.mux.HandleFunc("GET /api/history/ports", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		host := q.Get("host")
		if host == "" {
			fail(w, 400, "host is required.")
			return
		}
		if ix := q.Get("index"); ix != "" {
			writeJSON(w, 200, store.Obj{{K: "host", V: host}, {K: "index", V: ix},
				{K: "samples", V: s.PortHist.Get(host, ix, numberOr(q.Get("since"), 0))}})
			return
		}
		writeJSON(w, 200, store.Obj{{K: "host", V: host}, {K: "ports", V: s.PortHist.Ports(host)}})
	})
	s.mux.HandleFunc("DELETE /api/history", func(w http.ResponseWriter, r *http.Request) {
		s.History.Forget(r.URL.Query().Get("host"))
		s.PortHist.Forget(r.URL.Query().Get("host"))
		writeJSON(w, 200, map[string]any{"cleared": true})
	})

	// The collector's snapshots.
	s.mux.HandleFunc("GET /api/collector/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"switches": s.Collector.Status()})
	})
	s.mux.HandleFunc("GET /api/collector/snapshot", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		host := q.Get("host")
		if host == "" {
			fail(w, 400, "host is required.")
			return
		}
		status, out := 200, []byte(nil)
		s.Collector.SnapshotJSON(host, func(snap *collector.Snapshot) {
			if snap == nil {
				status, out = 404, jsonOf(map[string]any{"error": "No snapshot yet for " + host})
				return
			}
			have := q.Get("have")
			if have != "" && snap.Error == nil && snap.Data != nil && haveToken(snap.Data) == have {
				o := store.Obj{{K: "unchanged", V: true}, {K: "at", V: snap.At}, {K: "collectedAt", V: have}}
				if snap.Checks != nil && (!q.Has("checks") || snap.Checks["at"] != q.Get("checks")) {
					o = append(o, store.Field{K: "checks", V: snap.Checks})
				}
				out = jsonOf(o)
				return
			}
			out = s.snapshotAnswer(snap, have, q.Get("delta") == "1")
		})
		writeBytes(w, status, out)
	})
	s.mux.HandleFunc("POST /api/collect/now", s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		snap := s.Collector.Nudge(t)
		if snap == nil {
			fail(w, 503, "Collector is not running.")
			return
		}
		var status int
		var out []byte
		s.Collector.Locked(func() {
			if snap.Error != nil {
				status, out = 502, jsonOf(map[string]any{"error": *snap.Error, "snapshot": snap.Public()})
				return
			}
			status, out = 200, jsonOf(snap.Public())
		})
		writeBytes(w, status, out)
	}))
	s.mux.HandleFunc("POST /api/collect/refresh", s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		list := func(v any) []string {
			a, ok := v.([]any)
			if !ok {
				return nil
			}
			out := make([]string, len(a))
			for i, x := range a {
				if x == nil {
					out[i] = ""
				} else {
					out[i] = reads.String(x)
				}
			}
			return out
		}
		var ports []float64
		if a, ok := b["ports"].([]any); ok {
			for _, x := range a {
				ports = append(ports, reads.Number(x))
			}
		}
		host := t["host"].(string)
		res := s.Collector.Refresh(host, collector.Parts{Tables: list(b["tables"]), Modules: list(b["modules"]), Ports: ports,
			PortNames: list(b["portNames"]), PortTables: list(b["portTables"]), Full: reads.Truthy(b["full"])})
		if res == nil {
			fail(w, 404, "Nothing to re-read for "+host+".")
			return
		}
		var out []byte
		s.Collector.Locked(func() { out = jsonOf(res) })
		writeBytes(w, 200, out)
	}))

	// The event log.
	s.mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		host := q.Get("host")
		if host == "" {
			fail(w, 400, "host is required.")
			return
		}
		writeJSON(w, 200, store.Obj{{K: "host", V: host}, {K: "events", V: s.Events.Recent(host, store.RecentOpts{
			Limit: int(numberOr(q.Get("limit"), 200)), Type: q.Get("type"),
			Since: numberOr(q.Get("since"), 0), Generations: int(numberOr(q.Get("generations"), 0)),
		})}})
	})

	// The Health checks and their presets.
	s.mux.HandleFunc("GET /api/checks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"checks": checks.List(s.AppDir)})
	})
	s.mux.HandleFunc("POST /api/checks", s.post(func(w http.ResponseWriter, b map[string]any) {
		places, _ := b["places"].(map[string]any)
		list, err := checks.Update(s.AppDir, places, b["reset"] == true, func(f string, data []byte) error {
			return store.WriteFileAtomic(f, data, 0)
		})
		var ue *checks.UserError
		if errors.As(err, &ue) {
			fail(w, 400, ue.Msg)
			return
		}
		if err != nil {
			fail(w, 500, "The checks could not be saved: "+err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"checks": list})
	}))
}

// haveToken is what a page that holds data sends as "have": its collectedAt,
// marked when it is a first read's first part or the read kept from before
// a restart, so the whole read that follows (same collectedAt) is sent.
func haveToken(d map[string]any) string {
	t, _ := d["collectedAt"].(string)
	if d["firstPart"] == true {
		t += "~first"
	}
	if d["restored"] != nil {
		t += "~kept"
	}
	return t
}
