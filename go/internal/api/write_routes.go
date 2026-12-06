package api

import (
	"net"
	"regexp"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// The settings writes (routes/*.js writeRoute), one block per route file.
func (s *Server) writeRoutes() {
	s.systemWrites()
	s.stpWrites()
	s.dhcpWrites()
	s.logsAndClearWrites()
	s.monitorWrites()
	s.phonePowerWrites()
}

// localAddressFor is config-fetch.js localAddressFor: this machine's own
// address towards host, or nil when it cannot be worked out.
func localAddressFor(host string) *string {
	c, err := net.Dial("udp4", net.JoinHostPort(host, "9"))
	if err != nil {
		return nil
	}
	defer c.Close()
	a, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok || a.IP == nil || a.IP.IsUnspecified() {
		return nil
	}
	s := a.IP.String()
	return &s
}

func appAddress(b map[string]any) *string {
	t, _ := targetOf(b)
	h, _ := t["host"].(string)
	return localAddressFor(h)
}

// routes/system.js
var systemUserError = regexp.MustCompile(`must|is shown only|cannot|already|only admin|would leave|not a valid|not supported|Enter a|no user called|turned down|is not a time server|stop this app|is the list in use|has no rule|no list called|could not work out its own address`)

func (s *Server) systemWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("system", path, what, fn, systemUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/system/timezone", "Time zone set", func(r *R, b map[string]any) (M, error) { return r.SetTimeZone(b["offset"], b["code"]) })
	w("/api/system/summer-time", "Summer time set", func(r *R, b map[string]any) (M, error) { return r.SetSummerTime(b) })
	w("/api/system/sntp", "SNTP turned on or off", func(r *R, b map[string]any) (M, error) { return r.SetSntp(reads.Truthy(b["on"])) })
	w("/api/system/sntp/server/add", "Time server added", func(r *R, b map[string]any) (M, error) { return r.AddSntpServer(b["address"]) })
	w("/api/system/sntp/server/delete", "Time server removed", func(r *R, b map[string]any) (M, error) { return r.RemoveSntpServer(b["address"]) })
	w("/api/system/clock", "Clock set", func(r *R, b map[string]any) (M, error) { return r.SetClock(b["local"]) })
	w("/api/system/user/privilege", "Local user privilege changed", func(r *R, b map[string]any) (M, error) {
		return r.SetUserPrivilege(b["name"], b["privilege"])
	})
	w("/api/system/user/delete", "Local user deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteUser(b["name"]) })
	w("/api/system/user/add", "Local user added", func(r *R, b map[string]any) (M, error) {
		return r.AddUser(b["name"], b["password"], b["privilege"])
	})
	w("/api/system/user/password", "Local user password changed", func(r *R, b map[string]any) (M, error) {
		return r.SetUserPassword(b["name"], b["password"])
	})
	w("/api/system/service", "Management service turned on or off", func(r *R, b map[string]any) (M, error) {
		return r.SetService(b["service"], reads.Truthy(b["on"]))
	})
	w("/api/system/auto-provision", "Auto-provisioning turned on or off", func(r *R, b map[string]any) (M, error) {
		return r.SetAutoProvision(b["what"], reads.Truthy(b["on"]))
	})
	w("/api/system/mgmt-acl/rule/add", "Management access rule added", func(r *R, b map[string]any) (M, error) {
		return r.AddMgmtRule(b["list"], b["rule"], appAddress(b))
	})
	w("/api/system/mgmt-acl/rule/delete", "Management access rule removed", func(r *R, b map[string]any) (M, error) {
		return r.DeleteMgmtRule(b["list"], b["priority"], appAddress(b))
	})
	w("/api/system/mgmt-acl/active", "Management access list put in use or out of use", func(r *R, b map[string]any) (M, error) {
		return r.SetActiveMgmtList(b["list"], appAddress(b))
	})
	w("/api/system/mgmt-acl/list/delete", "Management access list deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteMgmtList(b["list"])
	})
}

// routes/stp-settings.js
func (s *Server) stpWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("stp", path, what, fn, nil, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/stp/enabled", "Spanning tree turned on or off", func(r *R, b map[string]any) (M, error) { return r.SetStpEnabled(reads.Truthy(b["on"])) })
	w("/api/stp/mode", "Spanning tree mode changed", func(r *R, b map[string]any) (M, error) { return r.SetStpMode(b["mode"]) })
	w("/api/stp/priority", "Bridge priority changed", func(r *R, b map[string]any) (M, error) { return r.SetBridgePriority(b["priority"]) })
	w("/api/stp/vlan-priority", "VLAN bridge priority changed", func(r *R, b map[string]any) (M, error) {
		p := b["priority"]
		if p == "" {
			p = nil
		}
		return r.SetVlanPriority(b["vlan"], p)
	})
	w("/api/stp/vlan-port", "Port spanning tree settings in a VLAN changed", func(r *R, b map[string]any) (M, error) {
		var p map[string]any
		if !reads.Truthy(b["clear"]) {
			p = map[string]any{"cost": b["cost"], "priority": b["priority"]}
		}
		return r.SetVlanPort(b["vlan"], b["port"], p)
	})
	w("/api/stp/port", "Spanning tree port settings changed", func(r *R, b map[string]any) (M, error) {
		p := map[string]any{}
		for _, k := range []string{"enabled", "priority", "cost", "edge", "autoEdge", "bpduGuard"} {
			if v, ok := b[k]; ok {
				p[k] = v
			}
		}
		return r.SetStpPort(b["port"], p)
	})
}

// routes/dhcp-settings.js
func (s *Server) dhcpWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("dhcp", path, what, fn, nil, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/dhcp/relay", "DHCP relay turned on or off", func(r *R, b map[string]any) (M, error) { return r.SetDhcpRelay(reads.Truthy(b["enabled"])) })
	w("/api/dhcp/relay-server/add", "DHCP relay server added", func(r *R, b map[string]any) (M, error) { return r.AddRelayServer(b["ip"]) })
	w("/api/dhcp/relay-server/remove", "DHCP relay server removed", func(r *R, b map[string]any) (M, error) { return r.RemoveRelayServer(b["ip"]) })
	w("/api/dhcp/relay-vlan", "DHCP relay on a VLAN changed", func(r *R, b map[string]any) (M, error) {
		return r.SetRelayVlan(b["vlan"], reads.Truthy(b["on"]))
	})
}

// pick is settings-route.js pick: the keys whose value is not null.
func pick(b map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if b[k] != nil {
			out[k] = b[k]
		}
	}
	return out
}

// routes/switch-logs.js and routes/clear.js
func (s *Server) logsAndClearWrites() {
	type M = reads.M
	type R = reads.R
	s.writeRoute("logs", "/api/logs/levels", "Switch log levels set", func(r *R, b map[string]any) (M, error) {
		return r.SetLogLevels(pick(b, "buffer", "flash"))
	}, regexp.MustCompile(`must be one of|Nothing to change`), nil)
	clearErr := regexp.MustCompile(`must be|Name the ports`)
	s.writeRoute("clear", "/api/clear/counters", "Counters cleared", func(r *R, b map[string]any) (M, error) {
		return r.ClearCounters(b["what"], pick(b, "ifIndex", "ports"))
	}, clearErr, nil)
	s.writeRoute("clear", "/api/clear/macs", "MAC addresses cleared", func(r *R, b map[string]any) (M, error) { return r.ClearPortMacs(b["ifIndex"]) }, clearErr, nil)
}

// routes/traffic-monitor.js
func (s *Server) monitorWrites() {
	ue := regexp.MustCompile(`must|is required|Nothing to change| is -?\d+ to |There is no|Unknown object|is not set up|Choose|no free`)
	w := func(path, what string, fn writeFn) { s.writeRoute("monitor", path, what, fn, ue, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/monitor/alarm/add", "RMON alarm added", func(r *R, b map[string]any) (M, error) { return r.AddAlarm(b) })
	w("/api/monitor/alarm/remove", "RMON alarm removed", func(r *R, b map[string]any) (M, error) { return r.RemoveAlarm(b["index"]) })
	w("/api/monitor/history/add", "RMON port history added", func(r *R, b map[string]any) (M, error) { return r.AddHistory(b) })
	w("/api/monitor/history/remove", "RMON port history removed", func(r *R, b map[string]any) (M, error) { return r.RemoveHistory(b["index"]) })
	w("/api/monitor/sflow/receiver", "sFlow collector set", func(r *R, b map[string]any) (M, error) { return r.SetReceiver(b) })
	w("/api/monitor/sflow/receiver/remove", "sFlow collector removed", func(r *R, b map[string]any) (M, error) { return r.RemoveReceiver(b["index"]) })
	w("/api/monitor/sflow/port", "sFlow sampling set", func(r *R, b map[string]any) (M, error) { return r.SetPortSampling(b) })
	w("/api/monitor/sflow/port/stop", "sFlow sampling stopped", func(r *R, b map[string]any) (M, error) { return r.StopPortSampling(b["ifIndex"]) })
}

// routes/phonepower.js
func (s *Server) phonePowerWrites() {
	ue := regexp.MustCompile(`must be|turned off|is \d+ to \d+|already exists|does not exist|Nothing to change`)
	w := func(path, what string, fn writeFn) { s.writeRoute("phonepower", path, what, fn, ue, nil) }
	type M = reads.M
	type R = reads.R
	policy := []string{"number", "app", "vlan", "priority", "dscp", "tagged", "ports"}
	w("/api/phonepower/poe", "PoE settings set", func(r *R, b map[string]any) (M, error) {
		return r.SetPoeMain(b["group"], pick(b, "mode", "legacy", "thresholdPct"))
	})
	w("/api/phonepower/voice-auto", "Voice policy mode set", func(r *R, b map[string]any) (M, error) { return r.SetVoiceAuto(reads.Truthy(b["auto"])) })
	w("/api/phonepower/policy", "Network policy made", func(r *R, b map[string]any) (M, error) { return r.AddPolicy(pick(b, policy...)) })
	w("/api/phonepower/policy/change", "Network policy changed", func(r *R, b map[string]any) (M, error) { return r.ChangePolicy(pick(b, policy...)) })
	w("/api/phonepower/policy/delete", "Network policy deleted", func(r *R, b map[string]any) (M, error) { return r.DeletePolicy(b["number"]) })
}
