package api

import (
	"net/http"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/snmpx"
)

// readRoute is POST path, a read over one
// session, 400 without target.host, 502 { error } when the read fails.
func (s *Server) readRoute(path string, fn func(r *reads.R, b map[string]any) (any, error)) {
	s.mux.HandleFunc("POST "+path, s.post(func(w http.ResponseWriter, b map[string]any) {
		t, ok := targetOf(b)
		if !ok {
			fail(w, 400, "target.host is required.")
			return
		}
		sess, err := snmpx.Open(snmpx.TargetFrom(t))
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		defer sess.Close()
		out, err := fn(reads.New(sess, s.MIB), b)
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		writeJSON(w, 200, out)
	}))
}

// The switch settings reads (routes/*.js readRoute).
func (s *Server) readRoutes() {
	s.readRoute("/api/ports/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadPorts() })
	s.readRoute("/api/system/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadSystem() })
	s.readRoute("/api/stp/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadStp() })
	s.readRoute("/api/security/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadSecurity() })
	s.readRoute("/api/ipv6/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadIpv6() })
	s.readRoute("/api/qos/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadQos() })
	s.readRoute("/api/dhcp/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadDhcp() })
	s.readRoute("/api/fhs/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadFhs() })
	s.readRoute("/api/fhs/active", func(r *reads.R, b map[string]any) (any, error) { return r.ReadFhsActive(b["ifIndex"], b["vlan"]) })
	s.readRoute("/api/maint/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadMaint() })
	s.readRoute("/api/access/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadAccess() })
	s.readRoute("/api/phonepower/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadPhonePower() })
	s.readRoute("/api/admin/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadAdmin() })
	s.readRoute("/api/mac-tables/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadMacTables() })
	s.readRoute("/api/ip-routing/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadIpRouting() })
	s.readRoute("/api/ipv6-config/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadIpv6Config() })
	s.readRoute("/api/dhcp-server/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadDhcpServer() })
	s.readRoute("/api/multicast/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadMulticast() })
	s.readRoute("/api/cdp/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadCdp() })
	s.readRoute("/api/admin-extras/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadAdminExtras() })
	s.readRoute("/api/smartport/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadSmartport() })
	s.readRoute("/api/asv/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadAsv() })
	s.readRoute("/api/snmp/filters", func(r *reads.R, b map[string]any) (any, error) { return r.ReadSnmpFilters() })
	s.readRoute("/api/snmp/engine", func(r *reads.R, b map[string]any) (any, error) { return r.ReadSnmpEngine() })
	s.readRoute("/api/advsec/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadAdvsec() })
	s.readRoute("/api/advsec/ca-certificates", func(r *reads.R, b map[string]any) (any, error) { return r.ReadCaCertificates() })
	s.readRoute("/api/cdp/local", func(r *reads.R, b map[string]any) (any, error) { return r.ReadCdpLocal(b["ifIndex"]) })
	s.readRoute("/api/lldp/overloading", func(r *reads.R, b map[string]any) (any, error) { return r.ReadLldpOverloading() })
	s.readRoute("/api/lldp/overloading/port", func(r *reads.R, b map[string]any) (any, error) { return r.ReadLldpOverloadingPort(b["ifIndex"]) })
	s.readRoute("/api/ports/udld/neighbours", func(r *reads.R, b map[string]any) (any, error) { return r.ReadUdldNeighbours() })
	s.readRoute("/api/lldp/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadLldpStatus() })
	s.readRoute("/api/lldp/statistics", func(r *reads.R, b map[string]any) (any, error) { return r.ReadLldpStatistics() })
	s.readRoute("/api/lldp/local", func(r *reads.R, b map[string]any) (any, error) { return r.ReadLldpLocal(b["ifIndex"]) })
	s.readRoute("/api/neighbours/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadNeighbours() })
	s.readRoute("/api/vlan-extras/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadVlanExtras() })
	s.readRoute("/api/stp/pvst-ports", func(r *reads.R, b map[string]any) (any, error) { return r.ReadPvstPorts(b["vlan"]) })
	s.readRoute("/api/mcast-groups/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadMcastGroups() })
	s.readRoute("/api/vlan-more/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadVlanMore() })
	s.readRoute("/api/logs/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadLogs() })
	s.readRoute("/api/monitor/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadMonitor() })
	s.readRoute("/api/monitor/history/samples", func(r *reads.R, b map[string]any) (any, error) { return r.ReadHistory(b["index"]) })
	s.readRoute("/api/watch/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadWatch() })
	s.readRoute("/api/stats/status", func(r *reads.R, b map[string]any) (any, error) { return r.ReadStats() })
	s.readRoute("/api/diag/traceroute/read", func(r *reads.R, b map[string]any) (any, error) { return r.ReadTrace(b["test"]) })
	s.readRoute("/api/ports/errors", func(r *reads.R, b map[string]any) (any, error) { return r.ReadPortErrors(b["ifIndex"]) })
}
