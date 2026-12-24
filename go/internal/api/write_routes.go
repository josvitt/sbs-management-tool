package api

import (
	"fmt"
	"net"
	"regexp"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
	"github.com/josvitt/sbs-management-tool/go/internal/sshhost"
)

// The settings writes (routes/*.js writeRoute), one block per route file.
func (s *Server) writeRoutes() {
	s.systemWrites()
	s.stpWrites()
	s.dhcpWrites()
	s.fhsWrites()
	s.vlanExtrasWrites()
	s.vlanMoreWrites()
	s.mcastGroupWrites()
	s.logsAndClearWrites()
	s.monitorWrites()
	s.phonePowerWrites()
	s.ipv6Writes()
	s.securityWrites()
	s.qosWrites()
	s.portWrites()
	s.accessWrites()
	s.stackWrites()
	s.adminWrites()
	s.macTableWrites()
	s.cdpWrites()
	s.dhcpServerWrites()
	s.ipRoutingWrites()
	s.adminExtrasWrites()
	s.hardwareWrites()
	s.smartportWrites()
	s.ipv6ConfigWrites()
	s.asvWrites()
	s.snmpFilterWrites()
	s.snmpEngineWrites()
	s.multicastWrites()
	s.advsecWrites()
	s.refusedAccessWrites()
}

// localAddressFor is this machine's own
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
var systemUserError = regexp.MustCompile(`must|is shown only|cannot|already|only admin|would leave|not a valid|not supported|Enter a|no user called|turned down|is not a time server|stop this app|is the list in use|has no rule|no list called|could not work out its own address|Say whether|is not on the switch|is already on the switch`)

func (s *Server) systemWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("system", path, what, fn, systemUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/system/timezone", "Time zone set", func(r *R, b map[string]any) (M, error) { return r.SetTimeZone(b["offset"], b["code"]) })
	w("/api/system/summer-time", "Summer time set", func(r *R, b map[string]any) (M, error) { return r.SetSummerTime(b) })
	w("/api/system/sntp", "SNTP turned on or off", func(r *R, b map[string]any) (M, error) { return r.SetSntp(reads.Truthy(b["on"])) })
	w("/api/system/sntp/server/add", "Time server added", func(r *R, b map[string]any) (M, error) { return r.AddSntpServer(b["address"], b["keyId"]) })
	w("/api/system/sntp/server/set", "Time server changed", func(r *R, b map[string]any) (M, error) { return r.SetSntpServer(b) })
	w("/api/system/sntp/restore-defaults", "Default time servers put back", func(r *R, b map[string]any) (M, error) { return r.RestoreSntpServers() })
	w("/api/system/sntp/key/add", "SNTP authentication key added", func(r *R, b map[string]any) (M, error) { return r.AddSntpKey(b) })
	w("/api/system/sntp/key/trust", "SNTP authentication key trusted or not", func(r *R, b map[string]any) (M, error) {
		return r.SetSntpKeyTrusted(b["id"], reads.Truthy(b["trusted"]))
	})
	w("/api/system/sntp/key/delete", "SNTP authentication key removed", func(r *R, b map[string]any) (M, error) { return r.DeleteSntpKey(b["id"]) })
	w("/api/system/time", "Time setting changed", func(r *R, b map[string]any) (M, error) { return r.SetTimeSetting(b) })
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
	w("/api/system/password-recovery", "Password recovery turned on or off", func(r *R, b map[string]any) (M, error) {
		return r.SetPasswordRecovery(reads.Truthy(b["on"]))
	})
	w("/api/system/password-rules", "Password strength rules changed", func(r *R, b map[string]any) (M, error) {
		return r.SetPasswordRules(reads.PickKeys(b, "minLength", "maxRepeat", "notSequence", "minClasses"))
	})
	w("/api/system/auto-update", "DHCP auto update settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetAutoUpdateProtocol(reads.PickKeys(b, "protocol", "scpExtension", "backupServer", "backupConfigFile", "backupImageFile"))
	})
	w("/api/system/auto-provision", "Auto-provisioning turned on or off", func(r *R, b map[string]any) (M, error) {
		return r.SetAutoProvision(b["what"], reads.Truthy(b["on"]))
	})
	w("/api/system/pnp", "Plug and Play setting changed", func(r *R, b map[string]any) (M, error) { return r.SetPnp(b) })
	w("/api/system/pnp/resume", "Plug and Play resumed", func(r *R, b map[string]any) (M, error) { return r.ResumePnp() })
	w("/api/system/mgmt-acl/rule/add", "Management access rule added", func(r *R, b map[string]any) (M, error) {
		return r.AddMgmtRule(b["list"], b["rule"], appAddress(b))
	})
	w("/api/system/mgmt-acl/rule/set", "Management access rule changed", func(r *R, b map[string]any) (M, error) {
		return r.SetMgmtRule(b["list"], b["priority"], b["rule"], appAddress(b))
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

// stpUserError: the spanning tree writes' own refusals, which are the
// user's to fix (a range, the timers' rule), not the switch's.
var stpUserError = regexp.MustCompile(`must|is required|Nothing to change| is \d+ to \d+`)

// routes/stp-settings.js
func (s *Server) stpWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("stp", path, what, fn, stpUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/stp/enabled", "Spanning tree turned on or off", func(r *R, b map[string]any) (M, error) { return r.SetStpEnabled(reads.Truthy(b["on"])) })
	w("/api/stp/mode", "Spanning tree mode changed", func(r *R, b map[string]any) (M, error) { return r.SetStpMode(b["mode"]) })
	w("/api/stp/global", "Spanning tree global settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetStpGlobal(reads.PickKeys(b, "loopbackGuard", "filterBpdu", "pathCost", "helloTime", "maxAge", "forwardDelay"))
	})
	w("/api/stp/priority", "Bridge priority changed", func(r *R, b map[string]any) (M, error) { return r.SetBridgePriority(b["priority"]) })
	w("/api/stp/vlan-settings", "VLAN bridge settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetVlanStp(b["vlan"], pick(b, "priority", "helloTime", "maxAge", "forwardDelay"))
	})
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
		for _, k := range []string{"enabled", "priority", "cost", "edge", "p2p", "autoEdge", "bpduGuard", "rootGuard", "bpduHandling"} {
			if v, ok := b[k]; ok {
				p[k] = v
			}
		}
		return r.SetStpPort(b["port"], p)
	})
	// The MSTP pages (reads/mstp_write.go).
	m := func(path, what string, fn writeFn) { s.writeRoute("stp", path, what, fn, mstpUserError, nil) }
	m("/api/stp/mstp", "MSTP properties changed", func(r *R, b map[string]any) (M, error) {
		return r.SetMstpProperties(pick(b, "name", "revision", "maxHops"))
	})
	m("/api/stp/mstp/vlans", "VLANs put in an MSTP instance", func(r *R, b map[string]any) (M, error) {
		return r.MapMstpVlans(pick(b, "instance", "vlans"))
	})
	m("/api/stp/mstp/vlans/remove", "VLANs taken out of an MSTP instance", func(r *R, b map[string]any) (M, error) {
		return r.UnmapMstpVlans(pick(b, "instance", "vlans"))
	})
	m("/api/stp/mstp/instance-priority", "MSTP instance priority changed", func(r *R, b map[string]any) (M, error) {
		return r.SetMstpInstancePriority(b["instance"], b["priority"])
	})
	m("/api/stp/mstp/port", "MSTP interface settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetMstpInstancePort(pick(b, "instance", "port", "priority", "adminCost"))
	})
}

var mstpUserError = regexp.MustCompile(`must|Name a|There is no|is 0 to|Name at least`)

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

// IPv6 First Hop Security (reads/fhs_write.go).
var fhsUserError = regexp.MustCompile(`must|Name a|Name the|There is no|There is already|is more than|built-in policy|is already attached|is not attached|cannot be set`)

func (s *Server) fhsWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("fhs", path, what, fn, fhsUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/fhs/vlan", "IPv6 first hop security on a VLAN changed", func(r *R, b map[string]any) (M, error) {
		return r.SetFhsVlan(b["feature"], b["vlan"], reads.Truthy(b["on"]))
	})
	w("/api/fhs/settings", "IPv6 first hop security settings changed", func(r *R, b map[string]any) (M, error) {
		set, _ := b["set"].(map[string]any)
		return r.SetFhsSettings(set)
	})
	w("/api/fhs/clear-counters", "IPv6 first hop security counters cleared", func(r *R, b map[string]any) (M, error) {
		return r.ClearFhsCounters()
	})
	w("/api/fhs/policy", "IPv6 first hop security policy added or changed", func(r *R, b map[string]any) (M, error) {
		set, _ := b["set"].(map[string]any)
		return r.SetFhsPolicy(b["feature"], b["name"], set, reads.Truthy(b["create"]))
	})
	w("/api/fhs/policy/remove", "IPv6 first hop security policy deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteFhsPolicy(b["feature"], b["name"])
	})
	w("/api/fhs/policy/vlans", "IPv6 first hop security policy attached to VLANs", func(r *R, b map[string]any) (M, error) {
		return r.SetFhsPolicyVlans(b["feature"], b["name"], b["vlans"])
	})
	w("/api/fhs/port-policy", "IPv6 first hop security policy attached to a port", func(r *R, b map[string]any) (M, error) {
		return r.SetFhsPortPolicy(b["feature"], b["ifIndex"], b["name"], b["vlans"], reads.Truthy(b["create"]))
	})
	w("/api/fhs/port-policy/remove", "IPv6 first hop security policy detached from a port", func(r *R, b map[string]any) (M, error) {
		return r.RemoveFhsPortPolicy(b["feature"], b["ifIndex"], b["name"])
	})
	w("/api/fhs/binding", "IPv6 neighbor binding added or changed", func(r *R, b map[string]any) (M, error) { return r.SetFhsBinding(M(b)) })
	w("/api/fhs/binding/remove", "IPv6 neighbor binding deleted", func(r *R, b map[string]any) (M, error) { return r.RemoveFhsBinding(M(b)) })
	w("/api/fhs/prefix", "IPv6 neighbor prefix added or changed", func(r *R, b map[string]any) (M, error) { return r.SetFhsPrefix(M(b)) })
	w("/api/fhs/prefix/remove", "IPv6 neighbor prefix deleted", func(r *R, b map[string]any) (M, error) { return r.RemoveFhsPrefix(M(b)) })
	w("/api/fhs/clear-table", "IPv6 neighbor table cleared", func(r *R, b map[string]any) (M, error) { return r.ClearFhsTable(b["table"], b["which"]) })
}

// GVRP Settings and the VLAN Groups pages (reads/vlanextras_write.go).
var vlanExtrasUserError = regexp.MustCompile(`must|There is no|is 1 to|is 9 to|Nothing to change|already|remove that mapping`)

func (s *Server) vlanExtrasWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("vlan-extras", path, what, fn, vlanExtrasUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	w("/api/vlan-extras/gvrp", "GVRP turned on or off", func(r *R, b map[string]any) (M, error) {
		return r.SetGvrp(reads.Truthy(b["on"]))
	})
	w("/api/vlan-extras/gvrp-port", "GVRP settings of a port changed", func(r *R, b map[string]any) (M, error) {
		set, _ := b["set"].(map[string]any)
		return r.SetGvrpPort(b["ifIndex"], set)
	})
	w("/api/vlan-extras/group/add", "VLAN group added", func(r *R, b map[string]any) (M, error) {
		return r.AddVlanGroup(pick(b, "kind", "mac", "mask", "ip", "prefix", "frame", "value", "group"))
	})
	w("/api/vlan-extras/group/remove", "VLAN group removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveVlanGroup(pick(b, "kind", "mac", "mask", "ip", "prefix", "frame", "value"))
	})
	w("/api/vlan-extras/map", "VLAN group mapped to a VLAN on a port", func(r *R, b map[string]any) (M, error) {
		return r.SetVlanGroupMap(pick(b, "kind", "ifIndex", "group", "vlan"))
	})
	w("/api/vlan-extras/map/remove", "VLAN group mapping removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveVlanGroupMap(pick(b, "kind", "ifIndex", "group"))
	})
}

// Private VLAN Settings, both Multicast TV VLAN folders and Protocol
// Handling (reads/vlanmore_write.go).
var vlanMoreUserError = regexp.MustCompile(`must|There is no|is 0 to|is 1 to|already|can have only|can't be|is not a`)

var mcastGroupUserError = regexp.MustCompile(`must|There is no|can have only|can't be|did not keep|still has`)

// The Multicast > MAC Group Address and IP Multicast Group Address writes
// (reads/mcastgroups_write.go).
func (s *Server) mcastGroupWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("mcast-groups", path, what, fn, mcastGroupUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	w("/api/mcast-groups/mac", "MAC multicast group set", func(r *R, b map[string]any) (M, error) {
		return r.SetMacGroup(pick(b, "vlan", "mac", "static", "forbidden"))
	})
	w("/api/mcast-groups/mac/remove", "MAC multicast group removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveMacGroup(pick(b, "vlan", "mac"))
	})
	w("/api/mcast-groups/ip", "IP multicast group set", func(r *R, b map[string]any) (M, error) {
		return r.SetIpGroup(pick(b, "vlan", "group", "source", "static", "forbidden"))
	})
	w("/api/mcast-groups/ip/remove", "IP multicast group removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveIpGroup(pick(b, "vlan", "group", "source"))
	})
}

func (s *Server) vlanMoreWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("vlan-more", path, what, fn, vlanMoreUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	w("/api/vlan-more/private", "Private VLAN set", func(r *R, b map[string]any) (M, error) {
		return r.SetPrivateVlan(pick(b, "primary", "isolated", "shared"))
	})
	w("/api/vlan-more/voice-oui/restore-defaults", "Default Telephony OUIs put back", func(r *R, b map[string]any) (M, error) { return r.RestoreVoiceOuis() })
	w("/api/vlan-more/private/remove", "Private VLAN removed", func(r *R, b map[string]any) (M, error) {
		return r.RemovePrivateVlan(pick(b, "primary"))
	})
	w("/api/vlan-more/port-mode", "Interface VLAN mode set", func(r *R, b map[string]any) (M, error) {
		return r.SetVlanMode(pick(b, "ifIndex", "mode", "primary", "secondaries"))
	})
	w("/api/vlan-more/tv-group/add", "Multicast groups mapped to a multicast TV VLAN", func(r *R, b map[string]any) (M, error) {
		return r.AddTvGroup(pick(b, "vlan", "start", "size", "end"))
	})
	w("/api/vlan-more/tv-group/remove", "Multicast groups unmapped from a multicast TV VLAN", func(r *R, b map[string]any) (M, error) {
		return r.RemoveTvGroup(pick(b, "vlan", "start"))
	})
	w("/api/vlan-more/tv-access", "Multicast TV VLAN of an access port set", func(r *R, b map[string]any) (M, error) {
		return r.SetAccessTvVlan(pick(b, "ifIndex", "vlan"))
	})
	w("/api/vlan-more/cpe/add", "CPE VLAN mapped to a multicast TV VLAN", func(r *R, b map[string]any) (M, error) {
		return r.AddCpeVlan(pick(b, "cpe", "vlan"))
	})
	w("/api/vlan-more/cpe/remove", "CPE VLAN mapping removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveCpeVlan(pick(b, "cpe"))
	})
	w("/api/vlan-more/tv-customer", "Multicast TV VLANs of a customer port set", func(r *R, b map[string]any) (M, error) {
		return r.SetCustomerTvVlans(pick(b, "ifIndex", "vlans"))
	})
	w("/api/vlan-more/tunnel-cos", "Default tunneling CoS set", func(r *R, b map[string]any) (M, error) {
		return r.SetTunnelCos(pick(b, "cos"))
	})
}

// arg is b[k], or reads.Undefined when the body has no such key: for the
// values a module passes to Number() without a null check first, where
// JavaScript tells undefined (NaN) from null (0).
func arg(b map[string]any, k string) any {
	if v, ok := b[k]; ok {
		return v
	}
	return reads.Undefined
}

// pick is the keys whose value is not null.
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
	s.writeRoute("logs", "/api/logs/settings", "Log settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLogSettings(pick(b, "logging", "aggregator", "aggregationSec", "flashThreshold", "origin", "originText", "timestamp", "milliseconds", "showZone"))
	}, regexp.MustCompile(`must be|is at most|Nothing to change`), nil)
	s.writeRoute("logs", "/api/syslog/servers/add", "Remote log server added", func(r *R, b map[string]any) (M, error) {
		return r.AddSyslogServer(pick(b, "server", "port", "facility", "description", "severity", "protocol"))
	}, regexp.MustCompile(`must be|is at most`), nil)
	s.writeRoute("logs", "/api/syslog/servers/edit", "Remote log server changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSyslogServer(b["index"], pick(b, "port", "facility", "description", "severity", "protocol"))
	}, regexp.MustCompile(`must be|is at most|Nothing to change`), nil)
	s.writeRoute("logs", "/api/syslog/servers/delete", "Remote log server deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteSyslogServer(b["table"], b["index"])
	}, regexp.MustCompile(`must be`), nil)
	s.writeRoute("logs", "/api/source-interface", "Source interface changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSourceIf(pick(b, "app", "version", "ifIndex"))
	}, regexp.MustCompile(`must be|ifIndex`), nil)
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
		return r.SetPoeMain(b["group"], pick(b, "mode", "legacy", "traps", "thresholdPct"))
	})
	w("/api/phonepower/voice-auto", "Voice policy mode set", func(r *R, b map[string]any) (M, error) { return r.SetVoiceAuto(reads.Truthy(b["auto"])) })
	w("/api/phonepower/policy", "Network policy made", func(r *R, b map[string]any) (M, error) { return r.AddPolicy(pick(b, policy...)) })
	w("/api/phonepower/policy/change", "Network policy changed", func(r *R, b map[string]any) (M, error) { return r.ChangePolicy(pick(b, policy...)) })
	w("/api/phonepower/policy/delete", "Network policy deleted", func(r *R, b map[string]any) (M, error) { return r.DeletePolicy(b["number"]) })
}

// routes/ipv6-settings.js
func (s *Server) ipv6Writes() {
	w := func(path, what string, fn writeFn) { s.writeRoute("ipv6", path, what, fn, nil, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/ipv6/enabled", "IPv6 on an interface turned on or off", func(r *R, b map[string]any) (M, error) {
		return r.SetIpv6Enabled(b["ifIndex"], reads.Truthy(b["on"]))
	})
	w("/api/ipv6/autoconfig", "IPv6 autoconfig changed", func(r *R, b map[string]any) (M, error) {
		return r.SetIpv6Autoconfig(b["ifIndex"], reads.Truthy(b["on"]))
	})
	w("/api/ipv6/address/add", "IPv6 address added", func(r *R, b map[string]any) (M, error) {
		return r.AddIpv6Address(b["ifIndex"], b["address"], b["prefixLength"], reads.Truthy(b["eui64"]))
	})
	w("/api/ipv6/address/remove", "IPv6 address removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveIpv6Address(b["address"], reads.Truthy(b["eui64"]))
	})
	w("/api/ipv6/interface", "IPv6 interface settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetIpv6Interface(reads.PickKeys(b, "ifIndex", "dad", "unreachables", "redirects", "mldVersion"))
	})
	w("/api/ipv6/ll-zone", "IPv6 link-local default zone set", func(r *R, b map[string]any) (M, error) { return r.SetIpv6LLZone(b["ifIndex"]) })
	w("/api/ipv4/routing", "IPv4 routing turned on or off", func(r *R, b map[string]any) (M, error) { return r.SetIpv4Routing(reads.Truthy(b["on"])) })
	w("/api/ipv6/global", "IPv6 global settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetIpv6Global(reads.PickKeys(b, "forwarding", "icmpIntervalMs", "icmpBucket", "hopLimit", "duid", "enterprise", "identifier"))
	})
	w("/api/dns/settings", "DNS polling changed", func(r *R, b map[string]any) (M, error) {
		return r.SetDnsSettings(reads.PickKeys(b, "retries", "timeoutSec", "pollIntervalSec"))
	})
	w("/api/ipv6/dhcp-refresh", "DHCPv6 information refresh time set", func(r *R, b map[string]any) (M, error) {
		return r.SetDhcpv6Refresh(reads.PickKeys(b, "ifIndex", "refreshMinSec", "refreshSec"))
	})
	w("/api/ipv6/route/add", "IPv6 static route added", func(r *R, b map[string]any) (M, error) {
		return r.AddIpv6Route(b["dest"], arg(b, "prefixLength"), b["nextHop"], b["ifIndex"], b["cost"])
	})
	w("/api/ipv6/route/remove", "IPv6 static route removed", func(r *R, b map[string]any) (M, error) { return r.RemoveIpv6Route(b["index"]) })
	w("/api/ipv6/dns/add", "IPv6 DNS server added", func(r *R, b map[string]any) (M, error) { return r.AddIpv6DnsServer(b["address"], b["preference"]) })
	w("/api/ipv6/dns/remove", "IPv6 DNS server removed", func(r *R, b map[string]any) (M, error) { return r.RemoveIpv6DnsServer(b["index"]) })
}

// ownAddresses is this PC's own IPv4
// addresses, not the loopback ones.
func ownAddresses() []string {
	out := []string{}
	ifs, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				out = append(out, n.IP.To4().String())
			}
		}
	}
	return out
}

// routes/security-settings.js
func (s *Server) securityWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("security", path, what, fn, nil, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/security/multicast", "Multicast snooping changed", func(r *R, b map[string]any) (M, error) {
		return r.SetMulticast(pick(b, "enabled", "querier", "mld", "mldQuerier"))
	})
	w("/api/security/snoop-vlan", "Snooping on a VLAN changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSnoopVlan(b["family"], b["vlan"], pick(b, "enabled", "routerLearn", "immediateLeave", "lastMember"))
	})
	w("/api/security/querier", "IGMP snooping querier changed", func(r *R, b map[string]any) (M, error) {
		if b["family"] == "ipv6" {
			return r.SetMldQuerier(b["vlan"], pick(b, "enabled", "version", "election"))
		}
		return r.SetQuerier(b["vlan"], pick(b, "enabled", "address", "version", "election"))
	})
	w("/api/security/dhcp", "DHCP snooping changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSecDhcp(pick(b, "enabled", "verifyMac", "passThrough", "file"))
	})
	w("/api/flash/auto-mirror", "Auto mirror configuration changed", func(r *R, b map[string]any) (M, error) {
		return r.SetAutoMirror(b["on"])
	})
	w("/api/opc/crash-export", "Crash capture destination changed", func(r *R, b map[string]any) (M, error) {
		return r.SetCrashExport(b["destination"])
	})
	w("/api/security/dhcp-binding/add", "DHCP snooping binding added", func(r *R, b map[string]any) (M, error) {
		return r.AddDhcpBinding(reads.PickKeys(b, "vlan", "mac", "ip", "ifIndex", "kind", "leaseSec"))
	})
	w("/api/security/dhcp-binding/delete", "DHCP snooping binding deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteDhcpSnoopBinding(reads.PickKeys(b, "vlan", "mac"))
	})
	w("/api/security/dhcp-binding/clear", "DHCP snooping dynamic bindings cleared", func(r *R, b map[string]any) (M, error) {
		return r.ClearDhcpBindings()
	})
	w("/api/security/dhcp-vlan", "DHCP snooping on a VLAN changed", func(r *R, b map[string]any) (M, error) {
		return r.SetDhcpVlan(b["vlan"], reads.Truthy(b["on"]))
	})
	w("/api/security/dhcp-trust", "DHCP snooping trusted port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetDhcpTrust(b["ifIndex"], reads.Truthy(b["on"]))
	})
	w("/api/security/arp", "ARP inspection changed", func(r *R, b map[string]any) (M, error) {
		return r.SetArp(pick(b, "enabled", "validation", "logInterval"))
	})
	w("/api/security/arp-vlan", "ARP inspection on a VLAN changed", func(r *R, b map[string]any) (M, error) {
		var on any
		if b["on"] != nil {
			on = reads.Truthy(b["on"])
		}
		return r.SetArpVlan(b["vlan"], on, b["list"])
	})
	w("/api/security/arp-trust", "ARP inspection trusted port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetArpTrust(b["ifIndex"], reads.Truthy(b["on"]))
	})
	w("/api/security/arp-list/add", "ARP inspection list entry added", func(r *R, b map[string]any) (M, error) {
		return r.AddArpListEntry(b["name"], b["ip"], b["mac"])
	})
	// { enabled } or, for the Binding Database page, { retrySec } or { retryNow }
	w("/api/security/ipsg", "IP source guard changed", func(r *R, b map[string]any) (M, error) {
		switch {
		case b["retrySec"] != nil:
			return r.SetIpsgRetry(b["retrySec"])
		case reads.Truthy(b["retryNow"]):
			return r.RetryIpsg()
		}
		return r.SetIpsg(reads.Truthy(b["enabled"]))
	})
	w("/api/security/ipsg-port", "IP source guard on a port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetIpsgPort(b["ifIndex"], reads.Truthy(b["on"]))
	})
	w("/api/security/dos", "DoS prevention changed", func(r *R, b map[string]any) (M, error) {
		return r.SetDos(pick(b, "mode", "reservedMartian", "synFin", "synMode", "synThreshold", "synRecovery"))
	})
	w("/api/security/dos-attack", "DoS known attack changed", func(r *R, b map[string]any) (M, error) {
		return r.SetKnownAttack(b["attack"], reads.Truthy(b["on"]))
	})
	w("/api/security/martian/add", "Dropped source range added", func(r *R, b map[string]any) (M, error) {
		return r.AddMartian(b["ip"], b["mask"], ownAddresses())
	})
	w("/api/security/martian/remove", "Dropped source range removed", func(r *R, b map[string]any) (M, error) { return r.RemoveMartian(b["ip"], b["mask"]) })
	w("/api/security/dos-filter/add", "DoS filter added", func(r *R, b map[string]any) (M, error) {
		return r.AddDosFilter(pick(b, "ifIndex", "kind", "ip", "mask", "port", "rate"))
	})
	w("/api/security/dos-filter/remove", "DoS filter removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveDosFilter(pick(b, "ifIndex", "kind", "ip", "mask", "port"))
	})
	w("/api/security/arp-list/remove", "ARP inspection list entry removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveArpListEntry(b["name"], b["ip"])
	})
}

// routes/qos-settings.js
func (s *Server) qosWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("qos", path, what, fn, nil, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/qos/mode", "QoS mode changed", func(r *R, b map[string]any) (M, error) { return r.SetQosMode(b["mode"]) })
	w("/api/qos/trust", "QoS trust changed", func(r *R, b map[string]any) (M, error) { return r.SetQosTrust(b["trust"]) })
	w("/api/qos/schedule", "Queue scheduling changed", func(r *R, b map[string]any) (M, error) { return r.SetQosSchedule(b["queues"]) })
	w("/api/qos/port-cos", "Default CoS on a port changed", func(r *R, b map[string]any) (M, error) { return r.SetQosPortCos(b["ifIndex"], b["cos"]) })
	w("/api/qos/port-trust", "QoS trust on a port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetQosPortTrust(b["ifIndex"], reads.Truthy(b["on"]))
	})
	w("/api/qos/port-shaper", "Port shaper changed", func(r *R, b map[string]any) (M, error) {
		return r.SetQosPortShaper(b["ifIndex"], arg(b, "cir"), b["cbs"])
	})
	w("/api/qos/rate-limit", "Port rate limit changed", func(r *R, b map[string]any) (M, error) {
		return r.SetQosRateLimit(b["ifIndex"], arg(b, "rate"), b["burst"])
	})
	w("/api/qos/queue-shaper", "Queue shaper changed", func(r *R, b map[string]any) (M, error) {
		return r.SetQosQueueShaper(b["ifIndex"], arg(b, "queue"), arg(b, "cir"), b["cbs"])
	})
	w("/api/qos/cos-map", "CoS queue map changed", func(r *R, b map[string]any) (M, error) { return r.SetCosQueue(arg(b, "cos"), arg(b, "queue")) })
	w("/api/qos/dscp-map", "DSCP queue map changed", func(r *R, b map[string]any) (M, error) { return r.SetDscpQueue(arg(b, "dscp"), arg(b, "queue")) })
	w("/api/qos/dscp-override", "Override ingress DSCP changed", func(r *R, b map[string]any) (M, error) { return r.SetQosDscpOverride(reads.Truthy(b["on"])) })
	w("/api/qos/dscp-remap", "DSCP map changed", func(r *R, b map[string]any) (M, error) {
		return r.SetQosDscpRemap(b["map"], arg(b, "dscp"), b["to"], b["exceed"])
	})
	w("/api/qos/iscsi", "iSCSI QoS turned on or off", func(r *R, b map[string]any) (M, error) { return r.SetIscsi(reads.Truthy(b["on"])) })
	w("/api/qos/iscsi/profile", "iSCSI QoS settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetIscsiProfile(arg(b, "vpt"), arg(b, "dscp"), arg(b, "queue"))
	})
	w("/api/qos/iscsi/flow/add", "iSCSI target added", func(r *R, b map[string]any) (M, error) { return r.AddIscsiFlow(arg(b, "port"), b["address"]) })
	w("/api/qos/iscsi/flow/remove", "iSCSI target removed", func(r *R, b map[string]any) (M, error) { return r.RemoveIscsiFlow(arg(b, "port"), b["address"]) })
	w("/api/qos/iscsi/flow/restore-defaults", "Default iSCSI targets put back", func(r *R, b map[string]any) (M, error) { return r.RestoreIscsiFlows() })
	w("/api/qos/tcp-congestion", "TCP congestion avoidance changed (from the next restart)", func(r *R, b map[string]any) (M, error) {
		return r.SetTcpCongestion(reads.Truthy(b["on"]))
	})
	w("/api/qos/vlan-rate", "VLAN ingress rate limit changed", func(r *R, b map[string]any) (M, error) {
		return r.SetVlanRate(arg(b, "vlan"), arg(b, "cir"), arg(b, "cbs"))
	})
	w("/api/qos/ports-trusted", "Advanced mode port default changed", func(r *R, b map[string]any) (M, error) { return r.SetQosPortsTrusted(reads.Truthy(b["on"])) })
	w("/api/qos/policer/add", "Aggregate policer added", func(r *R, b map[string]any) (M, error) {
		return r.AddQosPolicer(b["name"], arg(b, "cir"), arg(b, "cbs"), b["exceed"])
	})
	w("/api/qos/policer/delete", "Aggregate policer deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteQosPolicer(arg(b, "index")) })
	w("/api/qos/class/add", "Class map added", func(r *R, b map[string]any) (M, error) { return r.AddQosClass(b["name"], b["acls"], b["matchAll"]) })
	w("/api/qos/class/delete", "Class map deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteQosClass(arg(b, "index")) })
	w("/api/qos/policy/add", "Policy map added", func(r *R, b map[string]any) (M, error) { return r.AddQosPolicy(b["name"]) })
	w("/api/qos/policy/delete", "Policy map deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteQosPolicy(arg(b, "index")) })
	w("/api/qos/policy/class", "Class map in a policy map set", func(r *R, b map[string]any) (M, error) {
		return r.SetQosPolicyClass(arg(b, "policy"), arg(b, "class"), b["action"], arg(b, "value"), b["policer"])
	})
	w("/api/qos/policy/class/remove", "Class map taken out of a policy map", func(r *R, b map[string]any) (M, error) {
		return r.RemoveQosPolicyClass(arg(b, "policy"), arg(b, "class"))
	})
	w("/api/qos/policy/bind", "Policy map on a port changed", func(r *R, b map[string]any) (M, error) { return r.BindQosPolicy(arg(b, "port"), arg(b, "policy")) })
	w("/api/qos/restore-map", "QoS map put back to defaults", func(r *R, b map[string]any) (M, error) { return r.RestoreQosMap(b["map"]) })
}

// routes/port-features.js
var portsUserError = regexp.MustCompile(`must|Say on as|cannot|already|is required|is in use|Nothing to change|Name what to send|Unknown|Choose|is not in session|only port in the session|already in the session|is 0 to|is 1 to|is 30 to| is \d+ to \d+|There is no|in milliwatts|The test is|loopback check interval|is too long|10 to 25 digits|16 bytes`)

func (s *Server) portWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("ports", path, what, fn, portsUserError, nil) }
	type M = reads.M
	type R = reads.R
	on := func(b map[string]any) bool { return reads.Truthy(b["on"]) }
	w("/api/ports/poe", "PoE settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetPoe(b["group"], b["port"], reads.PickKeys(b, "admin", "priority", "limitMw", "forceOn", "timeRange"))
	})
	w("/api/ports/security", "Port security changed", func(r *R, b map[string]any) (M, error) {
		return r.SetPortSecurity(b["ifIndex"], reads.PickKeys(b, "locked", "mode", "maxMacs", "action", "trap", "trapFreqSec"))
	})
	w("/api/ports/storm", "Storm control changed", func(r *R, b map[string]any) (M, error) {
		return r.SetStorm(b["ifIndex"], b["traffic"], b["rate"], reads.PickKeys(b, "unit", "action"))
	})
	w("/api/ports/errdisable/interval", "Errdisable recovery interval set", func(r *R, b map[string]any) (M, error) {
		return r.SetErrdisableInterval(arg(b, "seconds"))
	})
	w("/api/ports/errdisable/cause", "Errdisable recovery cause changed", func(r *R, b map[string]any) (M, error) {
		return r.SetErrdisableCause(b["cause"], on(b))
	})
	w("/api/ports/global", "Port feature turned on or off", func(r *R, b map[string]any) (M, error) {
		return r.SetGlobal(b["feature"], on(b))
	})
	w("/api/ports/cdp", "CDP properties changed", func(r *R, b map[string]any) (M, error) {
		return r.SetCdpGlobal(reads.PickKeys(b, "frames", "voiceAdvert", "validateTlvs", "version", "holdTime", "txRate", "deviceIdFormat", "sourceIfIndex", "logVoice", "logNative", "logDuplex"))
	})
	w("/api/ports/lldp", "LLDP properties changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLldpGlobal(reads.PickKeys(b, "frames", "chassisId", "txInterval", "notifyInterval", "holdMultiplier", "reinitDelay", "txDelay", "medFastStart"))
	})
	w("/api/ports/discovery", "Port LLDP, CDP or EEE changed", func(r *R, b map[string]any) (M, error) {
		out := M{}
		merge := func(m M, err error) error {
			if err != nil {
				return err
			}
			for k, v := range m {
				out[k] = v
			}
			return nil
		}
		if b["lldp"] != nil {
			if err := merge(r.SetLldpPort(b["ifIndex"], b["lldp"])); err != nil {
				return nil, err
			}
		}
		if b["cdp"] != nil {
			if err := merge(r.SetCdpPort(b["ifIndex"], reads.Truthy(b["cdp"]))); err != nil {
				return nil, err
			}
		}
		if b["eee"] != nil {
			if err := merge(r.SetEeePort(b["ifIndex"], reads.Truthy(b["eee"]))); err != nil {
				return nil, err
			}
		}
		if x := reads.PickKeys(b, "lldpNotify", "lldpMgmt", "eeeLldp"); len(x) > 0 {
			if err := merge(r.SetLldpPortExtras(b["ifIndex"], x)); err != nil {
				return nil, err
			}
		}
		if len(out) == 0 {
			return nil, reads.Fail("Nothing to change.")
		}
		return out, nil
	})
	w("/api/ports/dot1x", "Port authentication changed", func(r *R, b map[string]any) (M, error) {
		return r.SetDot1xPort(reads.PickKeys(b, "ifIndex", "direction", "openAccess", "reauth", "reauthSec", "maxLogins", "silenceSec", "maxHosts", "quietSec", "txSec", "maxReq", "suppSec", "serverSec",
			"eapRetries", "eapTimeoutSec", "heldSec", "credential", "violation", "violationTrap", "violationTrapSec", "reauthNow", "timeRange"))
	})
	w("/api/lldp/med-notify", "LLDP MED SNMP notification on a port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLldpMedNotify(b["ifIndex"], b["on"])
	})
	w("/api/ports/lldp-tlvs", "What LLDP sends on a port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLldpTlvs(b["ifIndex"], M(pick(b, "basic", "dot3", "med")))
	})
	w("/api/ports/lldp-dot1", "What LLDP sends from 802.1 on a port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLldpDot1(b["ifIndex"], M(pick(b, "pvid", "vlans", "protocols")))
	})
	w("/api/ports/lldp-location", "Phone location on a port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLldpLocation(b["ifIndex"], b["kind"], b["value"], keyOrder(b, "value"))
	})
	w("/api/ports/mirror/add", "Mirroring session added", func(r *R, b map[string]any) (M, error) {
		return r.AddMirror(arg(b, "session"), arg(b, "dest"), b["sources"], M{"remote": b["remote"], "network": b["network"]})
	})
	w("/api/ports/mirror/source/add", "Port added to a mirroring session", func(r *R, b map[string]any) (M, error) {
		return r.AddMirrorSource(arg(b, "session"), b)
	})
	w("/api/ports/mirror/source/remove", "Port taken out of a mirroring session", func(r *R, b map[string]any) (M, error) {
		return r.RemoveMirrorSource(arg(b, "session"), b)
	})
	w("/api/ports/mirror/remove", "Mirroring session removed", func(r *R, b map[string]any) (M, error) {
		return r.RemoveMirror(arg(b, "session"))
	})
	w("/api/ports/rspan-vlan", "RSPAN VLAN changed", func(r *R, b map[string]any) (M, error) { return r.SetRspanVlan(b["vlan"]) })
	w("/api/ports/loopback", "Loopback detection changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLoopback(reads.PickKeys(b, "on", "intervalSec"))
	})
	w("/api/ports/loopback/port", "Port loopback detection changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLoopbackPort(b["ifIndex"], on(b))
	})
	w("/api/ports/jumbo", "Jumbo frames set for the next restart", func(r *R, b map[string]any) (M, error) { return r.SetJumbo(on(b)) })
	w("/api/ports/link-flap", "Link flap prevention changed", func(r *R, b map[string]any) (M, error) { return r.SetLinkFlap(on(b)) })
	w("/api/ports/lag-balance", "Port channel load balance changed", func(r *R, b map[string]any) (M, error) { return r.SetLagBalance(b["by"]) })
	w("/api/ports/time-range", "Port time range changed", func(r *R, b map[string]any) (M, error) {
		return r.SetPortTimeRange(reads.PickKeys(b, "ifIndex", "name"))
	})
	w("/api/ports/protected", "Protected port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetProtectedPort(b["ifIndex"], on(b))
	})
	w("/api/ports/udld", "UDLD changed", func(r *R, b map[string]any) (M, error) {
		return r.SetUdld(reads.PickKeys(b, "mode", "messageTimeSec"))
	})
	w("/api/ports/udld/port", "Port UDLD changed", func(r *R, b map[string]any) (M, error) {
		return r.SetUdldPort(b["ifIndex"], b["mode"])
	})
	w("/api/ports/vlan-if", "VLAN interface settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetVlanPortFrames(reads.PickKeys(b, "ifIndex", "frames", "ingressFilter", "ethertype"))
	})
	w("/api/ports/global-ethertype", "Global Ethertype Tagging changed", func(r *R, b map[string]any) (M, error) {
		return r.SetGlobalEthertype(b["ethertype"])
	})
	w("/api/ports/lacp", "LACP settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetLacp(reads.PickKeys(b, "systemPriority", "ifIndex", "priority", "timeout"))
	})
	w("/api/ports/green", "Green Ethernet changed", func(r *R, b map[string]any) (M, error) {
		return r.SetGreen(reads.PickKeys(b, "energyDetect", "shortReach", "portLeds", "resetSaved"))
	})
	w("/api/ports/green/port", "Port Green Ethernet changed", func(r *R, b map[string]any) (M, error) {
		return r.SetGreenPort(b["ifIndex"], b["kind"], on(b))
	})
	w("/api/ports/cable-test", "Cable test run", func(r *R, b map[string]any) (M, error) {
		return r.CableTest(b["ifIndex"], b["kind"])
	})
}

// routes/access.js
var accessUserError = regexp.MustCompile(`must be|is \d+ to \d+|\(off\) or \d+ to \d+|is shown only|Enter a|two letters|at most|is the one HTTPS uses|Paste the public key|private key|cut off|already has a key|has no key|ECDSA key|Paste the certificate|not a certificate the app|different key|Nothing to change|Keep at least one|Unknown SSH algorithm|listed once|kind must be|Turn SSH on first|already the switch's own|has no DSA host key|presents a different key`)

func (s *Server) accessWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("access", path, what, fn, accessUserError, nil) }
	// Making a key takes the switch seconds: one try, a long wait.
	long := map[string]any{"timeout": 30000.0, "retries": 0.0}
	wl := func(path, what string, fn writeFn) { s.writeRoute("access", path, what, fn, accessUserError, long) }
	type M = reads.M
	type R = reads.R
	w("/api/access/banner", "Banner set", func(r *R, b map[string]any) (M, error) { return r.SetBannerText(b["banner"], b["text"]) })
	w("/api/access/banner/show", "Banner shown or hidden", func(r *R, b map[string]any) (M, error) {
		return r.SetBannerShown(b["banner"], b["way"], reads.Truthy(b["on"]))
	})
	w("/api/access/lockout", "Sign-in lockout set", func(r *R, b map[string]any) (M, error) {
		p := M{"on": reads.Truthy(b["on"]), "attempts": arg(b, "attempts"), "withinSec": arg(b, "withinSec"), "blockSec": arg(b, "blockSec")}
		if v, ok := b["accessList"]; ok {
			p["accessList"] = v
		}
		return r.SetLockout(p)
	})
	w("/api/access/signin", "Sign-in setting set", func(r *R, b map[string]any) (M, error) { return r.SetSignInSetting(b["setting"], arg(b, "value")) })
	w("/api/access/methods", "Sign-in methods set", func(r *R, b map[string]any) (M, error) {
		return r.SetSignInMethods(b["way"], b["methods"], b["authorization"])
	})
	// The accounting settings of the RADIUS and TACACS+ client pages.
	s.writeRoute("aaa", "/api/aaa/accounting", "Accounting setting set", func(r *R, b map[string]any) (M, error) {
		return r.SetAccounting(b["setting"], b["value"])
	}, accessUserError, nil)
	// Use Default Parameters on the same two pages.
	s.writeRoute("aaa", "/api/aaa/defaults", "Sign-in server defaults set", func(r *R, b map[string]any) (M, error) {
		return r.SetAaaDefaults(b["kind"], pick(b, "retries", "timeoutSec", "deadtimeMin", "key", "source", "source6"))
	}, accessUserError, nil)
	w("/api/access/lockout/end", "Sign-in block ended", func(r *R, b map[string]any) (M, error) { return r.EndBlock() })
	wl("/api/access/certificate", "HTTPS certificate made", func(r *R, b map[string]any) (M, error) {
		return r.GenerateCertificate(M(pick(b, "id", "commonName", "organization", "unit", "locality", "state", "country", "days", "keyBits", "inUse")))
	})
	wl("/api/access/certificate/request", "Certificate signing request made", func(r *R, b map[string]any) (M, error) {
		return r.MakeCertificateRequest(M(pick(b, "id", "commonName", "organization", "unit", "locality", "state", "country")))
	})
	wl("/api/access/certificate/import", "Signed certificate installed", func(r *R, b map[string]any) (M, error) {
		return r.ImportCertificate(M(pick(b, "id", "certificate", "inUse")))
	})
	// { action: 'new' | 'default' }: a new RSA host key, or back to the
	// switch's own; the app then reads the presented key over SSH (no
	// sign-in) and trusts it (known-hosts.json).
	wl("/api/access/ssh-host-key", "SSH host key replaced", func(r *R, b map[string]any) (M, error) {
		t, _ := b["target"].(map[string]any)
		file := sshhost.File(s.AppDir)
		return r.ReplaceSshHostKey(b["action"], t["host"], reads.HostKeys{
			Presented:  func(h string, p int) (string, error) { return sshhost.Presented(h, p, 0) },
			Remembered: func(h string, p int) string { return sshhost.Remembered(file, h, p) },
			Trust:      func(h string, p int, fp string) error { return sshhost.Trust(file, h, p, fp) },
			Sleep:      time.Sleep, EveryMs: 2000, ForMs: 60000,
		})
	})
	// { action: 'new' | 'default' }: a new DSA host key, or back to the
	// switch's own (SSH Server Authentication); the fingerprint decides.
	wl("/api/access/ssh-dsa-key", "SSH DSA host key replaced", func(r *R, b map[string]any) (M, error) {
		return r.ReplaceSshDsaKey(b["action"], time.Sleep, 2000, 60000)
	})
	w("/api/access/ssh-algorithms", "SSH server algorithms set", func(r *R, b map[string]any) (M, error) { return r.SetSshAlgorithms(b["kind"], b["list"]) })
	w("/api/access/ssh-key", "SSH key added", func(r *R, b map[string]any) (M, error) { return r.AddSshKey(b["user"], b["key"]) })
	w("/api/access/ssh-key/delete", "SSH key deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteSshKey(b["user"]) })
	w("/api/access/https-certificate", "HTTPS certificate chosen", func(r *R, b map[string]any) (M, error) { return r.SetHttpsCertificate(b["certificate"]) })
	w("/api/access/ssh-key/option", "SSH key sign-in set", func(r *R, b map[string]any) (M, error) {
		return r.SetSshKeyOption(b["option"], reads.Truthy(b["on"]))
	})
}

// The stack's own actions (reads/stack_write.go).
func (s *Server) stackWrites() {
	ue := regexp.MustCompile(`must|There is no unit|is not a stack|already|cannot stack on|numbered automatically`)
	w := func(path, what string, fn writeFn) { s.writeRoute("stack", path, what, fn, ue, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/stack/locate", "Stack unit lights flashed", func(r *R, b map[string]any) (M, error) { return r.LocateUnit(b["unit"], b["seconds"]) })
	w("/api/stack/reload-unit", "Stack unit restarted", func(r *R, b map[string]any) (M, error) { return r.ReloadUnit(b["unit"]) })
	w("/api/stack/make-active", "Stack unit made active", func(r *R, b map[string]any) (M, error) { return r.MakeActive(b["unit"]) })
	w("/api/stack/ports", "Stack ports chosen", func(r *R, b map[string]any) (M, error) { return r.SetStackPorts(b["unit"], b["ports"]) })
	w("/api/stack/renumber", "Stack unit renumbered", func(r *R, b map[string]any) (M, error) { return r.RenumberUnit(b["unit"], b["to"]) })
}

// The Administration pages: System Settings, Console Settings and the time
// ranges (reads/admin_write.go).
var adminUserError = regexp.MustCompile(`must|Name a|There is no|already|is more than|is not on`)

func (s *Server) adminWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("admin", path, what, fn, adminUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/admin/console", "Console speed set", func(r *R, b map[string]any) (M, error) { return r.SetConsole(reads.Truthy(b["auto"]), b["baud"]) })
	w("/api/admin/system", "System settings set", func(r *R, b map[string]any) (M, error) {
		return r.SetSystemSettings(pick(b, "location", "contact", "hostName", "hostDefault"))
	})
	w("/api/admin/time-range", "Time range made", func(r *R, b map[string]any) (M, error) { return r.SetTimeRange(pick(b, "name", "start", "end"), false) })
	w("/api/admin/time-range/change", "Time range changed", func(r *R, b map[string]any) (M, error) { return r.SetTimeRange(pick(b, "name", "start", "end"), true) })
	w("/api/admin/time-range/delete", "Time range deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteTimeRange(b["name"]) })
	w("/api/admin/recurring", "Recurring range added", func(r *R, b map[string]any) (M, error) {
		return r.AddRecurring(pick(b, "name", "days", "startDay", "startTime", "endDay", "endTime"))
	})
	w("/api/admin/recurring/delete", "Recurring range deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteRecurring(pick(b, "name", "key")) })
}

// The CDP pages: Interface Settings and CDP Statistics (reads/cdp_write.go).
var cdpUserError = regexp.MustCompile(`Name a|outside|must`)

func (s *Server) cdpWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("cdpsettings", path, what, fn, cdpUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/cdp/interface", "CDP interface settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetCdpInterface(pick(b, "ifIndex", "enabled", "logVoice", "logNative", "logDuplex"))
	})
	w("/api/cdp/clear-counters", "CDP counters cleared", func(r *R, b map[string]any) (M, error) { return r.ClearCdpCounters(b["ifIndex"]) })
}

// The Smartport pages: Properties, Smartport Type Settings and Interface
// Settings (reads/smartport_write.go).
var smartportUserError = regexp.MustCompile(`Name a|must|has no`)

func (s *Server) smartportWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("smartport", path, what, fn, smartportUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	w("/api/smartport/properties", "Smartport properties changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSmartportProperties(pick(b, "admin", "learning", "detect"))
	})
	w("/api/smartport/type", "Smartport type settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSmartportType(pick(b, "type", "params", "restore"))
	})
	w("/api/smartport/interface", "Smartport interface settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSmartportInterface(pick(b, "ifIndex", "application", "persistent"))
	})
	w("/api/smartport/reapply", "Smartport macros reapplied", func(r *R, b map[string]any) (M, error) { return r.ReapplySmartport(b["which"]) })
}

// The Auto-Surveillance VLAN pages: ASV General Settings and ASV Interface
// Settings (reads/asv_write.go).
var asvUserError = regexp.MustCompile(`must|Name |There is no|already|An OUI|full`)

func (s *Server) asvWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("asv", path, what, fn, asvUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/asv/settings", "Auto-Surveillance VLAN settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetAsvSettings(pick(b, "vlan", "cos", "aging"))
	})
	w("/api/asv/source", "Surveillance traffic source added", func(r *R, b map[string]any) (M, error) {
		return r.AddAsvSource(pick(b, "type", "source", "description"))
	})
	w("/api/asv/source/change", "Surveillance traffic source changed", func(r *R, b map[string]any) (M, error) {
		return r.SetAsvSourceDescription(pick(b, "key", "description"))
	})
	w("/api/asv/source/delete", "Surveillance traffic source deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteAsvSource(pick(b, "key")) })
	w("/api/asv/interface", "Auto Surveillance VLAN membership changed", func(r *R, b map[string]any) (M, error) {
		return r.SetAsvInterface(pick(b, "ifIndex", "enabled"))
	})
}

// SNMP > Engine ID (reads/snmpengine_write.go).
var snmpEngineUserError = regexp.MustCompile(`must|Enter|There is no|already has|cannot be|not taken|does not take|cut it off`)

func (s *Server) snmpEngineWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("snmpengine", path, what, fn, snmpEngineUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	w("/api/snmp/engine/local", "Local engine ID set", func(r *R, b map[string]any) (M, error) {
		t, _ := targetOf(b)
		return r.SetLocalEngineID(b["mode"], b["engineId"], t != nil && fmt.Sprint(t["version"]) == "3")
	})
	w("/api/snmp/engine/remote", "Remote engine ID added", func(r *R, b map[string]any) (M, error) {
		return r.AddRemoteEngine(pick(b, "address", "engineId"))
	})
	w("/api/snmp/engine/remote/change", "Remote engine ID changed", func(r *R, b map[string]any) (M, error) {
		return r.SetRemoteEngine(pick(b, "key", "engineId"))
	})
	w("/api/snmp/engine/remote/delete", "Remote engine ID deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteRemoteEngine(pick(b, "key"))
	})
}

// SNMP > Notification Filter (reads/snmpfilter.go).
var snmpFilterUserError = regexp.MustCompile(`must|There is no|already|too long`)

func (s *Server) snmpFilterWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("snmpfilters", path, what, fn, snmpFilterUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	w("/api/snmp/filter", "Notification filter added", func(r *R, b map[string]any) (M, error) {
		return r.AddSnmpFilter(pick(b, "name", "subtree", "included"))
	})
	w("/api/snmp/filter/change", "Notification filter changed", func(r *R, b map[string]any) (M, error) { return r.SetSnmpFilter(pick(b, "key", "included")) })
	w("/api/snmp/filter/delete", "Notification filter deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteSnmpFilter(pick(b, "key")) })
}

// The MAC Address Tables pages: Dynamic Address Settings and Reserved MAC
// Addresses (reads/mactables_write.go).
var macTableUserError = regexp.MustCompile(`must|There is no|already`)

func (s *Server) macTableWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("mactables", path, what, fn, macTableUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/mac-tables/aging", "Aging time set", func(r *R, b map[string]any) (M, error) { return r.SetAgingTime(b["seconds"]) })
	w("/api/mac-tables/reserved", "Reserved MAC address added", func(r *R, b map[string]any) (M, error) {
		return r.AddReserved(pick(b, "mac", "frameType", "protocol", "action"))
	})
	w("/api/mac-tables/reserved/change", "Reserved MAC address changed", func(r *R, b map[string]any) (M, error) {
		return r.SetReservedAction(pick(b, "mac", "frameType", "protocol", "action"))
	})
	w("/api/mac-tables/reserved/delete", "Reserved MAC address deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteReserved(pick(b, "mac", "frameType", "protocol"))
	})
}

// The DHCP Server pages, Option 82 Settings and UDP Relay/IP Helper
// (reads/dhcpserver_write.go).
var dhcpServerUserError = regexp.MustCompile(`must|There is no|already|Give |not bound|belongs to|is not excluded|Name a|relayed by|cannot be configured|must be of type`)

func (s *Server) dhcpServerWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("dhcpserver", path, what, fn, dhcpServerUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	poolKeys := []string{"name", "subnet", "mask", "start", "end", "lease", "router", "routerIp", "dns", "domain", "netbios", "nodeType", "timeServer", "nextServer", "nextServerName", "bootfile"}
	hostKeys := []string{"name", "ip", "mask", "idType", "id", "clientName", "router", "routerIp", "dns", "domain", "netbios", "nodeType", "timeServer", "nextServer", "nextServerName", "bootfile"}
	w("/api/dhcp-server/enable", "DHCP server turned on or off", func(r *R, b map[string]any) (M, error) { return r.SetDhcpServerEnabled(reads.Truthy(b["enabled"])) })
	w("/api/dhcp-server/pool", "DHCP network pool added", func(r *R, b map[string]any) (M, error) { return r.SetDhcpPool(pool(b, poolKeys), false) })
	w("/api/dhcp-server/pool/change", "DHCP network pool changed", func(r *R, b map[string]any) (M, error) { return r.SetDhcpPool(pool(b, poolKeys), true) })
	w("/api/dhcp-server/pool/delete", "DHCP network pool deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteDhcpPool(b["name"]) })
	w("/api/dhcp-server/excluded", "DHCP excluded range added", func(r *R, b map[string]any) (M, error) { return r.AddDhcpExcluded(pick(b, "start", "end")) })
	w("/api/dhcp-server/excluded/delete", "DHCP excluded range deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteDhcpExcluded(pick(b, "start", "end")) })
	w("/api/dhcp-server/host", "DHCP static host added", func(r *R, b map[string]any) (M, error) { return r.SetDhcpHost(pick(b, hostKeys...), false) })
	w("/api/dhcp-server/host/change", "DHCP static host changed", func(r *R, b map[string]any) (M, error) { return r.SetDhcpHost(pick(b, hostKeys...), true) })
	w("/api/dhcp-server/host/delete", "DHCP static host deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteDhcpHost(b["name"]) })
	w("/api/dhcp-server/option", "DHCP option added", func(r *R, b map[string]any) (M, error) {
		return r.AddDhcpOption(pick(b, "pool", "code", "type", "value", "description"))
	})
	w("/api/dhcp-server/option/delete", "DHCP option deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteDhcpOption(pick(b, "pool", "code")) })
	w("/api/dhcp-server/binding/delete", "DHCP address binding deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteDhcpBinding(b["ip"]) })
	w("/api/dhcp-server/option82", "Option 82 settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetOption82(pick(b, "insertion", "tokenFormat", "circuitId", "remoteId"))
	})
	w("/api/udp-relay", "UDP relay added", func(r *R, b map[string]any) (M, error) {
		return r.AddUdpRelay(pick(b, "source", "port", "destination"))
	})
	w("/api/udp-relay/delete", "UDP relay deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteUdpRelay(pick(b, "source", "port", "destination"))
	})
}

// pool is pick, keeping a lease of null (infinite) as given.
func pool(b map[string]any, keys []string) map[string]any {
	out := pick(b, keys...)
	if v, ok := b["lease"]; ok {
		out["lease"] = v
	}
	return out
}

// The Multicast pages: Properties, Multicast Router Port, Forward All,
// Unregistered Multicast, IGMP and MLD Interface Settings and Proxy
// (reads/multicast_write.go, reads/multicast_router_write.go).
var multicastUserError = regexp.MustCompile(`must|There is no|already|Say whether|Name a`)

func (s *Server) multicastWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("mcastcfg", path, what, fn, multicastUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/multicast/bridge-filtering", "Bridge multicast filtering changed", func(r *R, b map[string]any) (M, error) {
		return r.SetBridgeFiltering(b["enabled"])
	})
	w("/api/multicast/forwarding", "Multicast forwarding method changed", func(r *R, b map[string]any) (M, error) {
		return r.SetForwardingMethod(pick(b, "vlan", "family", "method"))
	})
	w("/api/multicast/router-port", "Multicast router port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetRouterPort(pick(b, "vlan", "family", "ifIndex", "state"))
	})
	w("/api/multicast/forward-all", "Forward All port changed", func(r *R, b map[string]any) (M, error) {
		return r.SetForwardAll(pick(b, "vlan", "ifIndex", "state"))
	})
	w("/api/multicast/unregistered", "Unregistered multicast changed", func(r *R, b map[string]any) (M, error) {
		return r.SetUnregistered(pick(b, "ifIndex", "mode"))
	})
	w("/api/multicast/interface", "IGMP/MLD interface settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetMcInterface(pick(b, "family", "ifIndex", "version", "robustness", "queryInterval", "maxResponse", "lastMemberInterval", "ttlThreshold"))
	})
	w("/api/multicast/proxy-routing", "Proxy multicast routing changed", func(r *R, b map[string]any) (M, error) {
		return r.SetMcProxyRouting(pick(b, "family", "enabled"))
	})
	w("/api/multicast/proxy-global", "Proxy settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetMcProxyGlobal(pick(b, "family", "downstreamProtection", "ssm", "accessList"))
	})
	w("/api/multicast/proxy", "Proxy downstream interface added", func(r *R, b map[string]any) (M, error) {
		return r.AddMcProxy(pick(b, "family", "upstream", "downstream", "protection"))
	})
	w("/api/multicast/proxy/delete", "Proxy downstream interface removed", func(r *R, b map[string]any) (M, error) {
		return r.DeleteMcProxy(pick(b, "family", "downstream"))
	})
}

// The IPv4 routing pages: RIPv2, Access List, ARP Proxy, Policy Based
// Routing and IPDT (reads/iprouting_write.go).
var ipRoutingUserError = regexp.MustCompile(`must|Name a|Name the|There is no|already|is not on|Give the|takes no|does not change`)

func (s *Server) ipRoutingWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("iprouting", path, what, fn, ipRoutingUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	w("/api/rip/properties", "RIP properties set", func(r *R, b map[string]any) (M, error) {
		return r.SetRipProperties(pick(b, "state", "advertise", "defaultRoute", "defaultMetric", "static", "connected"))
	})
	ripIf := func(b map[string]any) map[string]any {
		return pick(b, "ip", "shutdown", "passive", "offset", "defaultRoute", "auth", "in", "out")
	}
	w("/api/rip/interface", "RIP turned on for an interface", func(r *R, b map[string]any) (M, error) { return r.AddRipInterface(ripIf(b)) })
	w("/api/rip/interface/change", "RIP interface settings changed", func(r *R, b map[string]any) (M, error) { return r.SetRipInterface(ripIf(b)) })
	w("/api/rip/interface/delete", "RIP turned off for an interface", func(r *R, b map[string]any) (M, error) { return r.DeleteRipInterface(b["ip"]) })
	w("/api/rip/clear-statistics", "RIP counters cleared", func(r *R, b map[string]any) (M, error) { return r.ClearRipStatistics() })
	w("/api/arp-proxy", "ARP proxy set", func(r *R, b map[string]any) (M, error) { return r.SetArpProxy(b["on"]) })
	w("/api/arp/age", "ARP entry age out set", func(r *R, b map[string]any) (M, error) { return r.SetArpAge(b["ageSec"]) })
	w("/api/arp/clear", "ARP table entries cleared", func(r *R, b map[string]any) (M, error) { return r.ClearArp(b["what"]) })
	w("/api/access-list/rule", "Access list rule added", func(r *R, b map[string]any) (M, error) {
		return r.AddAccessRule(pick(b, "name", "action", "source"))
	})
	w("/api/access-list/delete", "Access list rule deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteAccessRule(pick(b, "name", "index"))
	})
	w("/api/route-map", "Route map added", func(r *R, b map[string]any) (M, error) {
		return r.AddRouteMap(pick(b, "name", "seq", "acl", "nextHop"))
	})
	w("/api/route-map/delete", "Route map deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteRouteMap(pick(b, "name", "seq")) })
	w("/api/route-map/binding", "Route map binding set", func(r *R, b map[string]any) (M, error) {
		return r.SetRouteMapBinding(pick(b, "ifIndex", "ipv4", "ipv6"))
	})
	w("/api/ipdt", "IP device tracking set", func(r *R, b map[string]any) (M, error) {
		p := pick(b, "probeCount", "probeInterval", "probeDelay")
		if v, ok := b["autoSource"]; ok {
			p["autoSource"] = v
		}
		return r.SetIpdt(p)
	})
	w("/api/ipdt/port", "IP device tracking port set", func(r *R, b map[string]any) (M, error) {
		return r.SetIpdtPort(pick(b, "ifIndex", "enabled", "maxHosts", "probeCount", "probeInterval"))
	})
	w("/api/ipdt/clear", "IP device tracking table cleared", func(r *R, b map[string]any) (M, error) { return r.ClearIpdt(b["ifIndex"]) })
}

// The Hardware Resources and Health and Power pages (reads/hardware.go).
func (s *Server) hardwareWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("hardware", path, what, fn, regexp.MustCompile(`must|Nothing to change`), nil)
	}
	w("/api/hardware/limits", "Hardware resources changed", func(r *reads.R, b map[string]any) (reads.M, error) {
		return r.SetHardwareLimits(reads.PickKeys(b, "ipv4Policy", "ipv6Policy", "vlanMapping"))
	})
	// The limits only last through a restart when the startup configuration
	// has their line, so the two go together, as on the switch's own page.
	s.mux.HandleFunc("POST /api/hardware/limits/restart", s.post(s.maintRoute("Restart with new hardware resources", func(b map[string]any, r *reads.R) (reads.M, error) {
		line, err := r.HardwareLimitsLine()
		if err != nil {
			return nil, err
		}
		t, _ := targetOf(b)
		if _, err := s.copier(t, tftpPort(b)).SetStartupLine(reads.HardwareLimitsPrefix, line, -1); err != nil {
			return nil, err
		}
		return s.expectReboot(scheduleReboot)(b, r)
	})))
	w("/api/hardware/dying-gasp", "Dying Gasp changed", func(r *reads.R, b map[string]any) (reads.M, error) {
		return r.SetDyingGasp(reads.PickKeys(b, "syslog", "snmp", "primary"))
	})
}

// The Bluetooth Settings, Cisco Business Dashboard Settings and Discovery -
// Bonjour pages (reads/adminextras_write.go).
var adminExtrasUserError = regexp.MustCompile(`must|Name a|There is no|already|is more than`)

func (s *Server) adminExtrasWrites() {
	w := func(path, what string, fn writeFn) {
		s.writeRoute("adminExtras", path, what, fn, adminExtrasUserError, nil)
	}
	type M = reads.M
	type R = reads.R
	w("/api/bluetooth", "Bluetooth settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetBluetooth(reads.PickKeys(b, "service", "deviceName", "description", "address", "pin"))
	})
	w("/api/dashboard", "Dashboard settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetDashboard(reads.PickKeys(b, "probe", "logLevel", "logModules", "port", "address", "key", "connection"))
	})
	w("/api/dashboard/clear-probe", "Probe database cleared", func(r *R, b map[string]any) (M, error) { return r.ClearProbeDatabase() })
	w("/api/bonjour", "Bonjour discovery changed", func(r *R, b map[string]any) (M, error) { return r.SetBonjour(b["enabled"]) })
	w("/api/bonjour/interface", "Bonjour interface added", func(r *R, b map[string]any) (M, error) { return r.AddBonjourInterface(b["ifIndex"]) })
	w("/api/bonjour/interface/delete", "Bonjour interface deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteBonjourInterface(b["ifIndex"]) })
}

// The IPv6 Configuration pages: IPv6 Tunnel, Router Advertisement, IPv6
// Prefixes, IPv6 Default Router List, IPv6 Neighbors, IPv6 Prefix List,
// IPv6 Access List and DHCPv6 Relay (reads/ipv6cfg_write.go).
var ipv6ConfigUserError = regexp.MustCompile(`must|Name a|Name the|There is no|already|needs|Nothing to change|cannot be|always there`)

func (s *Server) ipv6ConfigWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("ipv6cfg", path, what, fn, ipv6ConfigUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/ipv6-config/tunnel", "ISATAP tunnel created", func(r *R, b map[string]any) (M, error) {
		return r.CreateIsatapTunnel(pick(b, "source", "address", "sourceIfIndex"))
	})
	w("/api/ipv6-config/tunnel/change", "ISATAP tunnel changed", func(r *R, b map[string]any) (M, error) {
		return r.SetIsatapTunnel(pick(b, "source", "address", "sourceIfIndex", "routerName", "solicitationInterval", "robustness"))
	})
	w("/api/ipv6-config/tunnel/delete", "ISATAP tunnel deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteIsatapTunnel() })
	w("/api/ipv6-config/router-advert", "Router advertisement changed", func(r *R, b map[string]any) (M, error) {
		return r.SetRouterAdvert(pick(b, "ifIndex", "suppress", "preference", "intervalOption", "hopLimit", "managed", "other",
			"nsInterval", "maxInterval", "minInterval", "lifetime", "reachable"))
	})
	pf := func(b map[string]any) map[string]any {
		return pick(b, "ifIndex", "isDefault", "prefix", "length", "advertise", "valid", "preferred", "autoconfig", "status")
	}
	w("/api/ipv6-config/prefix", "IPv6 prefix added", func(r *R, b map[string]any) (M, error) { return r.AddRaPrefix(pf(b)) })
	w("/api/ipv6-config/prefix/change", "IPv6 prefix changed", func(r *R, b map[string]any) (M, error) { return r.ChangeRaPrefix(pf(b)) })
	w("/api/ipv6-config/prefix/delete", "IPv6 prefix deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteRaPrefix(pf(b)) })
	w("/api/ipv6-config/default-router", "IPv6 default router added", func(r *R, b map[string]any) (M, error) {
		return r.AddIpv6DefaultRouter(pick(b, "ifIndex", "address", "metric"))
	})
	w("/api/ipv6-config/default-router/delete", "IPv6 default router deleted", func(r *R, b map[string]any) (M, error) { return r.RemoveIpv6Route(b["key"]) })
	w("/api/ipv6-config/neighbor", "IPv6 neighbor added", func(r *R, b map[string]any) (M, error) {
		return r.AddIpv6Neighbor(pick(b, "ifIndex", "address", "mac"))
	})
	w("/api/ipv6-config/neighbor/delete", "IPv6 neighbor deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteIpv6Neighbor(b["key"]) })
	w("/api/ipv6-config/neighbor/clear", "IPv6 neighbor table cleared", func(r *R, b map[string]any) (M, error) { return r.ClearIpv6Neighbors(b["scope"]) })
	pl := func(b map[string]any) map[string]any {
		return pick(b, "name", "seq", "action", "prefix", "length", "ge", "le")
	}
	w("/api/ipv6-config/prefix-list", "IPv6 prefix list rule added", func(r *R, b map[string]any) (M, error) { return r.SetPrefixListRule(pl(b), false) })
	w("/api/ipv6-config/prefix-list/change", "IPv6 prefix list rule changed", func(r *R, b map[string]any) (M, error) { return r.SetPrefixListRule(pl(b), true) })
	w("/api/ipv6-config/prefix-list/description", "IPv6 prefix list description set", func(r *R, b map[string]any) (M, error) {
		return r.SetPrefixListDescription(pick(b, "name", "description"))
	})
	w("/api/ipv6-config/prefix-list/delete", "IPv6 prefix list entry deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeletePrefixListEntries(pick(b, "name", "seq"))
	})
	w("/api/ipv6-config/access-list", "IPv6 access list rule added", func(r *R, b map[string]any) (M, error) {
		return r.AddIpv6AccessRule(pick(b, "name", "any", "prefix", "length", "action"))
	})
	w("/api/ipv6-config/access-list/delete", "IPv6 access list rule deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteIpv6AccessRules(pick(b, "name", "ace"))
	})
	w("/api/ipv6-config/relay/global", "DHCPv6 relay destination added", func(r *R, b map[string]any) (M, error) {
		return r.AddRelayGlobal(pick(b, "address", "outIfIndex"))
	})
	w("/api/ipv6-config/relay/global/delete", "DHCPv6 relay destination deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteRelayGlobal(b["key"]) })
	w("/api/ipv6-config/relay/interface", "DHCPv6 relay interface added", func(r *R, b map[string]any) (M, error) {
		return r.AddRelayInterface(pick(b, "ifIndex", "globalOnly", "address", "outIfIndex"))
	})
	w("/api/ipv6-config/relay/interface/delete", "DHCPv6 relay interface deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteRelayInterface(pick(b, "ifIndex", "key"))
	})
}

// The advanced Security pages: RADIUS Server, Dynamic Authorization Server,
// Key Management, SSH Client, Supplicant Credentials and the CA
// Certificate Revocation List (reads/advsec_write.go).
var advsecUserError = regexp.MustCompile(`Name a|must|Give |needs|no such|There is no|not both|kind must|what must|Paste the|not a certificate`)

func (s *Server) advsecWrites() {
	w := func(path, what string, fn writeFn) { s.writeRoute("advsec", path, what, fn, advsecUserError, nil) }
	type M = reads.M
	type R = reads.R
	w("/api/advsec/locked/unlock", "Locked client unlocked", func(r *R, b map[string]any) (M, error) {
		return r.UnlockClient(pick(b, "ifIndex", "mac"))
	})
	w("/api/advsec/ca-certificate", "CA certificate added", func(r *R, b map[string]any) (M, error) {
		return r.AddCaCertificate(pick(b, "name", "caType", "certificate"))
	})
	w("/api/advsec/ca-certificate/delete", "CA certificate deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteCaCertificate(pick(b, "type", "owner", "name"))
	})
	w("/api/advsec/vlan-auth", "802.1X VLAN authentication set", func(r *R, b map[string]any) (M, error) {
		return r.SetVlanAuth(pick(b, "vlan", "on"))
	})
	w("/api/advsec/radius-server", "RADIUS server settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetRadiusServerGlobal(pick(b, "enabled", "authPort", "acctPort", "trapAccounting", "trapAuthFailure", "trapAuthSuccess"))
	})
	w("/api/advsec/radius-server/default-key", "RADIUS server default key changed", func(r *R, b map[string]any) (M, error) {
		return r.SetRadiusServerDefaultKey(pick(b, "key", "none"))
	})
	w("/api/advsec/radius-server/nas", "RADIUS server NAS key set", func(r *R, b map[string]any) (M, error) {
		return r.SetRadiusServerNas(pick(b, "address", "key", "useDefault"))
	})
	w("/api/advsec/radius-server/nas/delete", "RADIUS server NAS key deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteRadiusServerNas(pick(b, "address"))
	})
	w("/api/advsec/radius-server/group", "RADIUS server group set", func(r *R, b map[string]any) (M, error) {
		return r.SetRadiusServerGroup(pickAll(b, "name", "privilege", "timeRange", "vlan", "vlanName"))
	})
	w("/api/advsec/radius-server/group/delete", "RADIUS server group deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteRadiusServerGroup(pick(b, "name"))
	})
	w("/api/advsec/radius-server/user", "RADIUS server user set", func(r *R, b map[string]any) (M, error) {
		return r.SetRadiusServerUser(pick(b, "name", "group", "password"))
	})
	w("/api/advsec/radius-server/user/delete", "RADIUS server user deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteRadiusServerUser(pick(b, "name"))
	})
	w("/api/advsec/radius-server/clear", "RADIUS server log or counters cleared", func(r *R, b map[string]any) (M, error) { return r.ClearRadiusServer(b["what"], b["address"]) })
	w("/api/advsec/das", "Dynamic Authorization Server settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetDas(pickAll(b, "enforceServerKey", "enforceTimestamp", "handleDisablePort", "handleBouncePort", "port", "stripping", "delimiter", "key", "noKey"))
	})
	w("/api/advsec/das/client", "Dynamic Authorization client set", func(r *R, b map[string]any) (M, error) {
		return r.SetDasClient(pick(b, "address", "key", "ignoreNasId"))
	})
	w("/api/advsec/das/client/delete", "Dynamic Authorization client deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteDasClient(pick(b, "address"))
	})
	w("/api/advsec/key", "Key chain key set", func(r *R, b map[string]any) (M, error) {
		return r.AddKey(pick(b, "chain", "id", "keyString", "accept", "send"))
	})
	w("/api/advsec/key/delete", "Key chain key deleted", func(r *R, b map[string]any) (M, error) { return r.DeleteKey(pick(b, "chain", "id")) })
	w("/api/advsec/ssh-client", "SSH client settings changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSshClient(pick(b, "method", "username", "password"))
	})
	w("/api/advsec/ssh-client/restore-defaults", "Default SSH client credentials put back", func(r *R, b map[string]any) (M, error) { return r.RestoreSshClientCredentials() })
	w("/api/advsec/ssh-client/server-auth", "SSH client server authentication changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSshClientServerAuth(pick(b, "enabled", "sourceV4", "sourceV6"))
	})
	w("/api/advsec/ssh-client/trusted", "Trusted SSH server added", func(r *R, b map[string]any) (M, error) {
		return r.AddSshTrustedServer(b["address"], b["fingerprint"])
	})
	w("/api/advsec/ssh-client/trusted/delete", "Trusted SSH server deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteSshTrustedServer(b["address"], b["fingerprint"])
	})
	w("/api/advsec/ssh-client/algorithms", "SSH client algorithms changed", func(r *R, b map[string]any) (M, error) {
		return r.SetSshClientAlgorithms(b["kind"], b["list"])
	})
	w("/api/advsec/ssh-client/change-password", "Password change on an SSH server asked", func(r *R, b map[string]any) (M, error) {
		return r.ChangeSshServerPassword(pick(b, "address", "username", "oldPassword", "newPassword"))
	})
	w("/api/advsec/supplicant", "Supplicant credential set", func(r *R, b map[string]any) (M, error) {
		return r.SetSupplicant(pick(b, "name", "username", "description", "password"))
	})
	w("/api/advsec/supplicant/delete", "Supplicant credential deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteSupplicant(pick(b, "name"))
	})
	w("/api/advsec/revocation", "CA certificate revoked", func(r *R, b map[string]any) (M, error) {
		return r.AddRevocation(pick(b, "issuer", "serial"))
	})
	w("/api/advsec/revocation/delete", "CA certificate revocation deleted", func(r *R, b map[string]any) (M, error) {
		return r.DeleteRevocation(pick(b, "issuer", "serial"))
	})
}

// pickAll is pick, but a key given as null or "" is kept (it means
// "clear this").
func pickAll(b map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, k := range keys {
		if v, ok := b[k]; ok {
			out[k] = v
		}
	}
	return out
}
