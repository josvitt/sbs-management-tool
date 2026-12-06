package streams

import (
	"regexp"
	"strconv"
	"strings"
)

// ---- trap-refresh.js: which part of the switch a trap says changed ----
//
// A trap is a trigger, never the value: it decides when to re-read, and
// what. The list is trap-refresh.js RULES, rule for rule; the first rule that
// matches wins. Its comments there say why each rule reads what it reads.

// Refresh is what a trap makes stale (trap-refresh.js refreshFor).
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

// RefreshRules is trap-refresh.js RULES.
var RefreshRules = []refreshRule{
	{what: "restart", names: []string{"coldStart", "warmStart"},
		oids: []string{"1.3.6.1.6.3.1.1.5.1", "1.3.6.1.6.3.1.1.5.2"}, full: true},
	{what: "stack", names: []string{"rlStackStateChange", "rlStackUnitRemoved", "rlStackBackupUnitRemoved", "rlStackControllerSwitchover",
		"rlStackConfigChangedRingChain", "rlStackLinkChange", "rlHotSwapTrap"}, full: true},
	{what: "environment", names: []string{"rlEnvMonFanStateChange", "rlEnvMonPowerSupplyStateChange", "rlEnvMonTemperatureRisingAlarm",
		"rlRedundantFanStateChange"}, full: true},
	{what: "clock", names: []string{"rlSystemClockUpdate", "rlSystemClockOperationalSourceChanged", "rlSystemClockSummerTimeUpdate",
		"rlSystemClockTimeZoneUpdate", "rlSystemClockSourceListUpdate"}, oids: clockOIDs(), modules: []string{"system.time"}},
	{what: "link", names: []string{"linkUp", "linkDown", "mainLinkUp", "rlPortSuspended", "loopbackDetectionPortSuspended",
		"sfpPortPresent", "sfpPortNotPresent", "sfpPortLoss", "sfpPortNotLoss", "sfpPortNonCompliant"},
		oids: []string{"1.3.6.1.6.3.1.1.5.3", "1.3.6.1.6.3.1.1.5.4"}, portTables: []string{"interfaces"}},
	{what: "spanning-tree", names: []string{"newRoot", "topologyChange", "rldot1dStpPortStateForwarding", "rldot1dStpPortStateNotForwarding",
		"stpLoopbackDetection", "stpLoopbackDetectionResolved", "bpduGuardPortSuspended",
		"rlBrgPvstInconsistencyEnterStateTrap", "rlBrgPvstInconsistencyExitStateTrap"},
		oids:       []string{"1.3.6.1.2.1.17.0.1", "1.3.6.1.2.1.17.0.2", "1.3.6.1.6.3.1.2.1.1", "1.3.6.1.6.3.1.2.1.2"},
		portTables: stpPortTables, tables: stpTables},
	{what: "poe", names: []string{"pethPsePortOnOffNotification", "pethMainPowerUsageOnNotification", "pethMainPowerUsageOffNotification",
		"pseInrushPort", "pseOverloadPort", "poePowerNegotiationInfo", "poePowerNegotiation4Wire", "poePowerHWFail",
		"poePowerNegotiationExpiredInfo", "poeNonPOEDetected", "poePowerPortHWFail", "poeSSInvalidSignature",
		"poeDSInvalidSignature", "poeDeniedPower", "poeBTPortDetectSS", "poeBTPortDetectDS", "poeBTPortOnChannel",
		"poeBTPowerDemoted"}, tables: []string{"poe", "poePorts"}},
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
		tables: []string{"lldp"}},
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

// TrapPorts is trap-refresh.js trapPorts: the ifIndexes and port names a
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

// RefreshFor is trap-refresh.js refreshFor: what a trap makes stale, or nil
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
