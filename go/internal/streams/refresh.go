package streams

import (
	"regexp"
	"strconv"
	"strings"
)

// ---- which part of the switch a trap says changed ----
//
// A trap is a trigger, never the value: it decides when to re-read, and
// what. The list is trap-refresh.js RULES, rule for rule; the first rule that
// matches wins. Its comments there say why each rule reads what it reads.

// Refresh is what a trap makes stale.
type Refresh struct {
	What       string   `json:"what"`
	Tables     []string `json:"tables"`
	Modules    []string `json:"modules"`
	Ports      []int    `json:"ports"`
	PortNames  []string `json:"portNames"`
	PortTables []string `json:"portTables"`
	Full       bool     `json:"full"`
}

type refreshRule struct {
	what                        string
	names, oids                 []string
	tables, portTables, modules []string
	full                        bool
}

var (
	stpPortTables = []string{"interfaces", "stpPorts", "stpExtPorts"}
	stpTables     = []string{"pvstInconsistencies", "stpxInconsistencies"}
	sessionTables = []string{"mgmtSessions", "sshSessions", "telnetSessions"}
	dot1xTables   = []string{"dot1xHosts", "dot1xLocked"}
)

func clockOIDs() []string {
	out := []string{}
	for _, n := range []string{"288", "289", "290", "291", "292"} {
		out = append(out, "1.3.6.1.4.1.9.6.1.101.0."+n)
	}
	return out
}

var RefreshRules = []refreshRule{
	{what: "restart", names: []string{"coldStart", "warmStart"},
		oids: []string{"1.3.6.1.6.3.1.1.5.1", "1.3.6.1.6.3.1.1.5.2"}, full: true},
	{what: "stack", names: []string{"rlStackStateChange", "rlStackUnitRemoved", "rlStackBackupUnitRemoved", "rlStackControllerSwitchover",
		"rlStackConfigChangedRingChain", "rlStackLinkChange", "rlStackUnitDifferentSwVersion", "rlStackDuplicateUnitNotJoin",
		"rlStackVersionUpgradeTrap", "rlStackVersionDowngradeTrap", "rlHotSwapTrap"}, full: true},
	{what: "environment", names: []string{"rlEnvMonFanStateChange", "rlEnvMonPowerSupplyStateChange", "rlEnvMonTemperatureRisingAlarm",
		"rlRedundantFanStateChange"}, full: true},
	{what: "clock", names: []string{"rlSystemClockUpdate", "rlSystemClockOperationalSourceChanged", "rlSystemClockSummerTimeUpdate",
		"rlSystemClockTimeZoneUpdate", "rlSystemClockSourceListUpdate"}, oids: clockOIDs(), modules: []string{"system.time"}},
	// A link that goes down or comes back can be one the switch suspended
	// or let out of suspension, so Error Recovery's list of suspended ports
	// (a few small reads) is read with it.
	{what: "link", names: []string{"linkUp", "linkDown", "mainLinkUp", "rlPortSuspended", "loopbackDetectionPortSuspended",
		"bpduGuardPortSuspended", "sfpPortPresent", "sfpPortNotPresent", "sfpPortLoss", "sfpPortNotLoss", "sfpPortNonCompliant"},
		oids: []string{"1.3.6.1.6.3.1.1.5.3", "1.3.6.1.6.3.1.1.5.4"}, portTables: []string{"interfaces"}, modules: []string{"ports.errdisable"}},
	{what: "spanning-tree", names: []string{"newRoot", "topologyChange", "rldot1dStpPortStateForwarding", "rldot1dStpPortStateNotForwarding",
		"stpLoopbackDetection", "stpLoopbackDetectionResolved",
		"rlBrgPvstInconsistencyEnterStateTrap", "rlBrgPvstInconsistencyExitStateTrap"},
		oids:       []string{"1.3.6.1.2.1.17.0.1", "1.3.6.1.2.1.17.0.2", "1.3.6.1.6.3.1.2.1.1", "1.3.6.1.6.3.1.2.1.2"},
		portTables: stpPortTables, tables: stpTables},
	{what: "poe", names: []string{"pethPsePortOnOffNotification", "pethMainPowerUsageOnNotification", "pethMainPowerUsageOffNotification",
		"pseInrushPort", "pseOverloadPort", "poePowerNegotiationInfo", "poePowerNegotiation4Wire", "poePowerHWFail",
		"poePowerNegotiationExpiredInfo", "poeNonPOEDetected", "poePowerPortHWFail", "poeSSInvalidSignature",
		"poeDSInvalidSignature", "poeDeniedPower", "poeBTPortDetectSS", "poeBTPortDetectDS", "poeBTPortOnChannel",
		"poeBTPowerDemoted"}, tables: []string{"poe", "poePorts"}, modules: []string{"ports.poe", "phonepower"}},
	{what: "802.1x", names: []string{"rldot1xPortStatusAuthorizedTrap", "rldot1xPortStatusUnauthorizedTrap", "rldot1xSupplicantMacAuthorizedTrap",
		"rldot1xSupplicantMacUnauthorizedTrap", "rldot1xSupplicantLoggedOutTrap", "rldot1xSupplicantQuietPeriodTrap",
		"rldot1xSupplicantPortAuthorizedTrap", "rldot1xSupplicantPortUnauthorizedTrap",
		"rldot1xSupplicantPortAuthenticatedUnauthorizedTrap", "rldot1xCredentialTrap",
		"rlCoADisconnectSession", "rlCoADisconnectMultiSession", "rlCoAReauthenticateSession", "rlCoABouncePort",
		"rlCoADisablePort"}, tables: dot1xTables, portTables: []string{"dot1xPortCfg"}},
	{what: "802.1x-port", names: []string{"rldot1xPortControlModeNotAutoTrap"},
		portTables: []string{"dot1xPortCfg", "dot1xHostMode", "dot1xPortMethod"}},
	{what: "sessions", names: []string{"rlSshConnectionSetupSuccess", "rlSshConnectionTerminated", "rlHttpsServerConnectionSetupSuccess",
		"rlHttpsServerConnectionTerminated", "rlHttpsServerUserAuthenticated", "rlAAAUserLocked",
		"rlAAAloginQuietModeOn", "rlAAAloginQuietModeOff", "authenticationFailure"},
		oids: []string{"1.3.6.1.6.3.1.1.5.5"}, tables: sessionTables},
	{what: "port-security", names: []string{"rlLockPortTrap", "swIfTablePortLock", "swIfTablePortUnLock"},
		modules: []string{"ports.security"}},
	{what: "port-channel", names: []string{"rlTrunkPortAddedTrap", "rlTrunkPortRemovedTrap", "rlTrunkPortNotCapableTrap"},
		tables: []string{"lagAgg", "lagMembers", "lagPortKey", "interfaces"}},
	{what: "vlans", names: []string{"vlanDynVlanAdded", "vlanDynVlanRemoved", "vlanDynPortAdded", "vlanDynPortRemoved",
		"vlanDynamicToStatic", "vlanStaticToDynamic"}, tables: []string{"vlans", "vlansCurrent"}},
	{what: "neighbours", names: []string{"lldpRemTablesChange", "lldpV2RemTablesChange", "lldpXMedTopologyChangeDetected"},
		tables: []string{"lldp", "lldpMed"}, modules: []string{"neighbours"}},
	{what: "cdp-neighbours", names: []string{"rlCdpLogMismatchDuplexTrap", "rlCdpLogMismatchNativeVlanTrap", "rlCdpLogMismatchVoiceVlanTrap"},
		tables: []string{"cdp"}},
	// IPv6 First Hop Security's neighbor binding table changed.
	{what: "first-hop-security", names: []string{"rlNbrBindingIntegrityEntryAddedTrap", "rlNbrBindingIntegrityEntryDeletedTrap",
		"rlNbrBindingIntegrityEntryStateChangeTrap", "rlNbrBindingIntegrityEntryAnchorChangeTrap"}, modules: []string{"fhs"}},
	{what: "inventory", names: []string{"entConfigChange", "rlPhysicalDescriptionChanged"},
		tables: []string{"inventory", "stack"}},
	{what: "firmware", names: []string{"rlCopySWFinished", "rlCopySWToUnits", "rlImageLogChanges"},
		modules: []string{"maint", "flash"}},
}

var (
	ruleByName = map[string]*refreshRule{}
	ruleByOID  = map[string]*refreshRule{}
)

func init() {
	for i := range RefreshRules {
		r := &RefreshRules[i]
		// A later rule takes a name or OID over, as Map.set does.
		for _, n := range r.names {
			ruleByName[strings.ToLower(n)] = r
		}
		for _, o := range r.oids {
			ruleByOID[o] = r
		}
	}
}

const (
	ifEntry        = "1.3.6.1.2.1.2.2.1."
	stpTrapIfIndex = "1.3.6.1.4.1.9.6.1.101.57.2."
)

var (
	portNameRe   = regexp.MustCompile(`(?i)\b((?:gi|te|fa|tw|fo|hu|xe)\d+/\d+/\d+|po\d+)\b`)
	digitsRe     = regexp.MustCompile(`^\d+$`)
	stpVrblRe    = regexp.MustCompile(`^rldot1dStpTrapVrblifIndex\b`)
	ifIndexRe    = regexp.MustCompile(`(?i)ifIndex`)
	errorDescRe  = regexp.MustCompile(`^rndErrorDesc\b`)
	leadingIntRe = regexp.MustCompile(`^\s*[+-]?\d+`)
	instanceRe   = regexp.MustCompile(`\.\d+$`)
)

// parseInt is JavaScript's parseInt(v, 10), and whether it gave a number.
func parseInt(s string) (int, bool) {
	m := leadingIntRe.FindString(s)
	if m == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(m))
	return n, err == nil
}

// TrapPorts is the ifIndexes and port names a
// trap is about, each once, in the order found.
func TrapPorts(m Trap) ([]int, []string) {
	ifs := []int{}
	names := []string{}
	seenIf := map[int]bool{}
	seenName := map[string]bool{}
	addIf := func(n int) {
		if !seenIf[n] {
			seenIf[n] = true
			ifs = append(ifs, n)
		}
	}
	for _, vb := range m.Varbinds {
		switch {
		case strings.HasPrefix(vb.OID, ifEntry):
			parts := strings.Split(vb.OID[len(ifEntry):], ".")
			col, ix := parts[0], ""
			if len(parts) > 1 {
				ix = parts[1]
			}
			v, ok := parseInt(vb.Value)
			if col == "1" && ok && v > 0 {
				addIf(v)
			} else if (col == "1" || col == "2" || col == "7" || col == "8") && digitsRe.MatchString(ix) {
				n, _ := strconv.Atoi(ix)
				addIf(n)
			}
		case stpVrblRe.MatchString(vb.Name) || (strings.HasPrefix(vb.OID, stpTrapIfIndex) && ifIndexRe.MatchString(vb.Name)):
			if v, ok := parseInt(vb.Value); ok && v > 0 {
				addIf(v)
			}
		case errorDescRe.MatchString(vb.Name) || vb.OID == "1.3.6.1.4.1.9.6.1.101.2.3.1.0":
			for _, mm := range portNameRe.FindAllStringSubmatch(vb.Value, -1) {
				n := strings.ToLower(mm[1])
				if !seenName[n] {
					seenName[n] = true
					names = append(names, n)
				}
			}
		}
	}
	return ifs, names
}

func clone(a []string) []string { return append([]string{}, a...) }

// RefreshFor is what a trap makes stale, or nil
// when it concerns nothing the app shows.
func RefreshFor(m Trap) *Refresh {
	name := strings.ToLower(instanceRe.ReplaceAllString(m.Name, ""))
	var rule *refreshRule
	if m.OID != nil {
		rule = ruleByOID[*m.OID]
	}
	if rule == nil {
		rule = ruleByName[name]
	}
	if rule == nil {
		return nil
	}
	portTables := clone(rule.portTables)
	ifs, names := []int{}, []string{}
	if len(portTables) > 0 {
		ifs, names = TrapPorts(m)
	}
	named := len(ifs) > 0 || len(names) > 0
	r := &Refresh{What: rule.what, Tables: clone(rule.tables), Modules: clone(rule.modules),
		Ports: []int{}, PortNames: []string{}, PortTables: []string{}, Full: rule.full}
	if named {
		r.Ports, r.PortNames, r.PortTables = ifs, names, portTables
	} else {
		r.Tables = append(r.Tables, portTables...)
	}
	return r
}

// ---- which part of the switch a syslog message says changed ----
//
// A switch pointed at the app's syslog but not its trap receiver still
// says what changed, in words: "%LINK-W-Down: gi1/0/5". The message's
// facility (the first part of its mnemonic) picks the same re-read a trap
// of that kind gets, and the ports it names narrow it. Like a trap, the
// message only decides when to re-read, never the value.

type syslogRule struct {
	facilities []string
	rule       string         // the trap rule (or logRules rule) whose re-read it gets
	words      *regexp.Regexp // the message must match, when set
	mnemonics  *regexp.Regexp // the mnemonic (after FACILITY-S-) must match, when set
}

// logRules are re-reads no trap asks for: only a syslog message or a row in
// the switch's own log says these changed. The kinds are .253's own (lab
// read-out log-survey, 19 Dec 2026).
var logRules = []refreshRule{
	// "%QOS_CLI-I-NETACLCHANGED: IP ACL '...' has been created", and
	// NETACLIFCHANGED when one is applied to a port: the access lists and
	// the QoS module that holds where each is applied.
	{what: "acl", tables: []string{"aclNames", "aclAces", "aclTuples"}, modules: []string{"qos"}},
	// "%RADIUS-I-RADIUSCREATION: RADIUS client - RADIUS server address ... has been added"
	{what: "aaa-servers", tables: []string{"radiusServers", "tacacsServers"}},
	// "%SYSLOG-N-NEWSYSLOGSERVER", NOSYSLOGSERVER, LOGGINGCNSL, LOGGINGFILE:
	// remote log servers and log levels, in the logs module.
	{what: "log-settings", modules: []string{"logs"}},
	// "%FILE-I-DELETE: File Delete - URL flash://...", and a copy to flash.
	{what: "flash-files", modules: []string{"flash"}},
	// "%BUFCAP-I-ENABLE: Capture Point dai enabled"
	{what: "captures", modules: []string{"captures"}},
}

var syslogRules = []syslogRule{
	// "%LINK-W-Down:  gi1/0/5", "%LINK-I-Up:  gi1/0/5". A VLAN's own
	// interface coming up names no port and is left out.
	{facilities: []string{"LINK"}, rule: "link", words: regexp.MustCompile(`(?i)\b(gi|te|fa|tw|fo|hu|xe)\d+/\d+/\d+|\bpo\d+`)},
	{facilities: []string{"STP", "MSTP", "PVST", "RSTP"}, rule: "spanning-tree"},
	{facilities: []string{"TRUNK", "LACP", "LAG"}, rule: "port-channel"},
	{facilities: []string{"POE", "PSE", "POWER"}, rule: "poe"},
	{facilities: []string{"LLDP"}, rule: "neighbours"},
	{facilities: []string{"CDP"}, rule: "cdp-neighbours"},
	{facilities: []string{"DOT1X", "SEC", "MACAUTH", "WEBAUTH"}, rule: "802.1x"},
	{facilities: []string{"AAA"}, rule: "sessions"},
	{facilities: []string{"LOCK", "PORTSEC", "SWIF"}, rule: "port-security"},
	{facilities: []string{"TIMEMANAGE", "CLKS", "CLK", "SNTP"}, rule: "clock"},
	{facilities: []string{"VLAN", "GVRP"}, rule: "vlans"},
	// "%Entity-I-SEND-ENT-CONF-CHANGE-TRAP: entity configuration change trap."
	{facilities: []string{"ENTITY"}, rule: "inventory"},
	{facilities: []string{"QOS_CLI", "ACL"}, rule: "acl"},
	{facilities: []string{"RADIUS", "TACACS"}, rule: "aaa-servers"},
	// Not "%SYSLOG-N-LOGGING: Logging started."
	{facilities: []string{"SYSLOG"}, rule: "log-settings", mnemonics: regexp.MustCompile(`^(NEWSYSLOGSERVER|NOSYSLOGSERVER|LOGGING[A-Z]+)$`)},
	// "%COPY-N-ACTIVE: Active-Image path changed", "%COPY-D-TRAP: The copy
	// image operation was completed successfully". The app's own config
	// pulls log COPY-I-FILECPY to tftp:// and COPY-N-TRAP all day: nothing.
	{facilities: []string{"COPY"}, rule: "firmware", words: regexp.MustCompile(`(?i)image`)},
	{facilities: []string{"COPY"}, rule: "flash-files", words: regexp.MustCompile(`(?i)destination URL flash:`)},
	{facilities: []string{"FILE"}, rule: "flash-files"},
	{facilities: []string{"BUFCAP"}, rule: "captures"},
	// A stack's units joining: "%CSCDLAG-I-UP: Stack port te1 operational
	// status is UP", "%DSYNCH-I-SYNCH_SUCCEEDED", "%MLDP-I-CONNECT".
	{facilities: []string{"CSCDLAG", "DSYNCH", "MLDP"}, rule: "stack"},
	// "%INIT-I-Startup: Warm Startup"
	{facilities: []string{"INIT"}, rule: "restart", mnemonics: regexp.MustCompile(`^Startup$`)},
}

var (
	syslogRuleByFacility = map[string][]*syslogRule{}
	ruleByWhat           = map[string]*refreshRule{}
)

func init() {
	for i := range RefreshRules {
		r := &RefreshRules[i]
		if _, dup := ruleByWhat[r.what]; !dup {
			ruleByWhat[r.what] = r
		}
	}
	for i := range logRules {
		r := &logRules[i]
		if _, dup := ruleByWhat[r.what]; dup {
			panic("log rule repeats a trap rule: " + r.what)
		}
		ruleByWhat[r.what] = r
	}
	for i := range syslogRules {
		sr := &syslogRules[i]
		if ruleByWhat[sr.rule] == nil {
			panic("syslog rule names no trap rule: " + sr.rule)
		}
		for _, f := range sr.facilities {
			syslogRuleByFacility[f] = append(syslogRuleByFacility[f], sr)
		}
	}
}

// SyslogRefreshFor is what a syslog message makes stale, or nil when it
// concerns nothing the app shows.
func SyslogRefreshFor(e Entry) *Refresh {
	if e.FacilityMnemonic == nil {
		return nil
	}
	fac := strings.ToUpper(*e.FacilityMnemonic)
	// The mnemonic alone: syslog gives FACILITY-S-MNEMONIC.
	mn := ""
	if e.Mnemonic != nil {
		mn = *e.Mnemonic
		if len(mn) > len(fac)+3 && strings.EqualFold(mn[:len(fac)+1], fac+"-") && mn[len(fac)+2] == '-' {
			mn = mn[len(fac)+3:]
		}
	}
	var sr *syslogRule
	for _, c := range syslogRuleByFacility[fac] {
		if (c.words == nil || c.words.MatchString(e.Message)) && (c.mnemonics == nil || c.mnemonics.MatchString(mn)) {
			sr = c
			break
		}
	}
	if sr == nil {
		return nil
	}
	rule := ruleByWhat[sr.rule]
	r := &Refresh{What: rule.what, Tables: clone(rule.tables), Modules: clone(rule.modules),
		Ports: []int{}, PortNames: []string{}, PortTables: []string{}, Full: rule.full}
	names := []string{}
	if len(rule.portTables) > 0 {
		seen := map[string]bool{}
		for _, mm := range portNameRe.FindAllStringSubmatch(e.Message, -1) {
			n := strings.ToLower(mm[1])
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	if len(names) > 0 {
		r.PortNames, r.PortTables = names, clone(rule.portTables)
	} else {
		r.Tables = append(r.Tables, rule.portTables...)
	}
	return r
}
