// Package health is health.js: the Health collection of one switch (its
// scalars and tables), the names and decoding the panels read, and the
// findings and summary made from it. collection.js collectHealthFor, the one
// collection path, is Collector.Collect.
package health

// The scalars, as health.js lists them.
var systemOIDs = []string{"sysDescr.0", "sysObjectID.0", "sysName.0", "sysUpTime.0", "sysLocation.0", "sysContact.0"}

var healthScalars = []string{
	"rlEnvSystemLed.0",
	"rlCpuUtilDuringLastSecond.0", "rlCpuUtilDuringLastMinute.0", "rlCpuUtilDuringLast5Minutes.0",
	"rlSctCpuRate.0", "rlSctCpuRateEnabled.0",
	"rlFileTotalSizeOfFlash.0", "rlFileFreeSizeOfFlash.0",
	"rlRunningCDBequalToStartupCDB.0",
	"ipForwarding.0", "rlDnsClEnable.0",
	"vlanVoiceAdminState.0", "vlanVoiceOperState.0",
	"vlanVoiceAdminVid.0", "vlanVoiceOperVid.0",
	"vlanVoiceAutoAdminVpt.0", "vlanVoiceAutoAdminDscp.0",
	"vlanVoiceAutoOperVpt.0", "vlanVoiceAutoOperDscp.0",
	"vlanVoiceAutoOperSource.0", "vlanVoiceAutoOperPriority.0", "vlanVoiceAutoAgreedVlanLastChange.0",
	"vlanVoiceOUIBasedAdminPriority.0", "vlanVoiceOUIBasedAdminRemark.0",
	"vlanVoiceOUIBasedAgingTimeout.0",
	"rlAAARadiusEnabled.0", "rlAAATacacsEnabled.0",
	"rlRadiusGlobalDefaultTimeout.0", "rlRadiusGlobalDefaultRetries.0", "rlRadiusGlobalDefaultDeadtime.0", "rlRadiusGlobalDefaultSource.0",
	"rlTacacsGlobalDefaultTimeout.0", "rlTacacsGlobalDefaultSourceIpInterface.0",
	"rlAAAAccountingMngMethod.0", "rlAAAAccountingDot1xMethod.0", "rlAAAAccountingDot1xInterimUpdateInterval.0",
	"rlDot3adAggNumOfTrunks.0", "rlDot3adAggMaxPortsInTrunks.0",
	"dot1xPaeSystemAuthControl.0",
	"rldot1xGuestVlanVID.0", "rldot1xGuestVlanTimeInterval.0",
	"rldot1xMacAuthSuccessTrapEnabled.0", "rldot1xMacAuthFailureTrapEnabled.0",
	"rldot1xSupplicantSuccessTrapEnabled.0", "rldot1xSupplicantFailureTrapEnabled.0",
	"rldot1xMacWebAuthSuccessTrapEnabled.0", "rldot1xMacWebAuthFailureTrapEnabled.0",
	"rldot1xWebQuietFailureTrapEnabled.0",
	"rldot1xGuestVlanPorts.0",
	"vlanVoiceOperVid.0",
	"rldot1xMacAuthEapEnabled.0", "rldot1xMacAuthUserGroupsize.0",
	"rldot1xMacAuthUserSeparator.0", "rldot1xMacAuthUserLowercase.0",
	// The MAC authentication password, as its MD5 only.
	"rldot1xMacAuthPasswordMD5.0",
	// 802.1X Authentication Method: the two methods of the list "default".
	"rlAAAEapMethodType1." + eapDefaultList, "rlAAAEapMethodType2." + eapDefaultList,
	"rlRadiusGlobalIPv6DefaultSource.0", "rlTacacsGlobalDefaultSourceIPv6Interface.0",
}

// eapDefaultList is the index of the 802.1X method list the switch uses:
// the name "default", its length first.
const eapDefaultList = "7.100.101.102.97.117.108.116"

var stpScalars = []string{
	"dot1dStpProtocolSpecification.0", "dot1dStpVersion.0", "dot1dStpPriority.0",
	"dot1dStpDesignatedRoot.0", "dot1dStpRootCost.0", "dot1dStpRootPort.0",
	"dot1dStpTopChanges.0", "dot1dStpTimeSinceTopologyChange.0",
	"dot1dStpMaxAge.0", "dot1dStpHelloTime.0", "dot1dStpForwardDelay.0",
	"dot1dBaseBridgeAddress.0",
}

var clockScalars = []string{"rlClockStatus.0", "rlSntpUnicastAdminState.0", "rlSntpTimeSinceLastSync.0"}

var optionalScalars = map[string]bool{"rlClockStatus": true, "rlSntpUnicastAdminState": true, "rlSntpTimeSinceLastSync": true,
	"rldot1xMacAuthPasswordMD5": true, "rlAAAEapMethodType1." + eapDefaultList: true, "rlAAAEapMethodType2." + eapDefaultList: true,
	"rlRadiusGlobalIPv6DefaultSource": true, "rlTacacsGlobalDefaultSourceIPv6Interface": true}

// sysObjectID (System Summary's System Object ID) is left out by some
// recordings; its absence is not a failed read either.
var optionalSystem = map[string]bool{"sysObjectID": true}

var mstpScalars = []string{"rldot1sMstpConfigurationName.0", "rldot1sMstpConfigurationDigest.0", "rldot1sMstpDesignatedMaxHopes.0"}

// spec is one TABLE_WALKS entry.
type spec struct {
	Key            string
	OID            string
	Columns        []string
	PerPort        string // "ifIndex" | "bridgePort"
	Settings       bool
	Raw            bool
	MaxRows        int
	MaxRepetitions int
}

// tableWalks is TABLE_WALKS, in its order.
var tableWalks = []spec{
	{Key: "psus", OID: "rlEnvMonSupplyStatusTable"},
	{Key: "fans", OID: "rlEnvMonFanStatusTable"},
	{Key: "fanData", OID: "rlEnvFanDataTable"},
	{Key: "sensors", OID: "entPhySensorTable"},
	{Key: "stack", OID: "rlPhdStackTable"},
	{Key: "poe", OID: "pethMainPseTable"},
	{Key: "poePorts", OID: "pethPsePortTable", Columns: []string{
		"pethPsePortAdminEnable", "pethPsePortDetectionStatus", "pethPsePortPowerClassifications",
		"pethPsePortPowerPriority", "pethPsePortPowerDeniedCounter"}},
	{Key: "interfaces", OID: "rlifPresentTable", Columns: []string{
		"rlifPresentName", "rlifPresentDescr", "rlifPresentAlias", "rlifPresentAdminStatus",
		"rlifPresentOperStatus", "rlifPresentHighSpeed", "rlifPresentInErrors", "rlifPresentOutErrors",
		"rlifPresentPhysAddress", "rlifPresentMtu", "rlifPresentType", "rlifPresentLastChange",
		"rlifPresentHCInOctets", "rlifPresentHCOutOctets"}},
	{Key: "portModes", PerPort: "ifIndex", OID: "vlanPortModeTable", MaxRows: 1000, Columns: []string{"vlanPortModeState"}},
	{Key: "portAccessVlan", PerPort: "ifIndex", OID: "vlanAccessPortModeTable", MaxRows: 1000, Columns: []string{"vlanAccessPortModeVlanId"}},
	{Key: "portNativeVlan", PerPort: "ifIndex", OID: "vlanTrunkPortModeTable", MaxRows: 1000, Columns: []string{"vlanTrunkPortModeNativeVlanId"}},
	{Key: "portL2L3", PerPort: "ifIndex", OID: "vlanSwitchPortModeTable", MaxRows: 1000, Columns: []string{"vlanSwitchPortModeCategory"}},
	{Key: "inventory", Settings: true, OID: "entPhysicalTable", MaxRows: 2000, Columns: []string{
		"entPhysicalDescr", "entPhysicalClass", "entPhysicalName", "entPhysicalHardwareRev",
		"entPhysicalSoftwareRev", "entPhysicalSerialNum", "entPhysicalModelName"}},
	{Key: "vlans", OID: "dot1qVlanStaticTable", MaxRows: 4096, Columns: []string{
		"dot1qVlanStaticName", "dot1qVlanStaticEgressPorts", "dot1qVlanStaticUntaggedPorts"}},
	{Key: "voiceOUI", Settings: true, OID: "vlanVoiceOUIBasedTable", MaxRows: 128, Columns: []string{
		"vlanVoiceOUIBasedDescription", "vlanVoiceOUIBasedEntryRowStatus"}},
	// Telephony OUI Interface: each port's part in the OUI voice VLAN.
	{Key: "voicePorts", Settings: true, PerPort: "ifIndex", OID: "vlanVoiceOUIBasedPortTable", MaxRows: 1000, Columns: []string{
		"vlanVoiceOUIBasedPortEnable", "vlanVoiceOUIBasedPortSecure", "vlanVoiceOUIBasedPortQosMode",
		"vlanVoiceOUIBasedPortCurrentMembership"}},
	{Key: "voiceLocalSrc", OID: "vlanVoiceUcDeviceTable", MaxRows: 256, Columns: []string{
		"vlanVoiceUcDeviceType", "vlanVoiceUcDeviceMacAddress", "vlanVoiceUcDeviceInterface",
		"vlanVoiceUcDeviceVid", "vlanVoiceUcDeviceVpt", "vlanVoiceUcDeviceDscp", "vlanVoiceUcDeviceIsBest"}},
	{Key: "cdp", OID: "cdpCacheTable", MaxRows: 1000, Columns: []string{
		"cdpCacheAddress", "cdpCacheDeviceId", "cdpCacheDevicePort", "cdpCachePlatform", "cdpCacheCapabilities",
		// CDP Neighbor Information's Time to Live and CDP version: the
		// vendor's rlCdpCacheTable, indexed as cdpCacheTable.
		"rlCdpCacheTimeToLive", "rlCdpCacheCdpVersion",
		// And its Advertisement Version and System Name.
		"cdpCacheVersion", "cdpCacheSysName"}},
	{Key: "lldp", OID: "lldpRemTable", MaxRows: 1000, Columns: []string{
		"lldpRemChassisIdSubtype", "lldpRemChassisId", "lldpRemPortIdSubtype", "lldpRemPortId", "lldpRemPortDesc", "lldpRemSysName",
		"lldpRemSysCapSupported", "lldpRemSysCapEnabled",
		// LLDP Neighbor Information's Time to Live: the vendor's
		// rlLldpRemTtlTable, indexed as lldpRemTable.
		"rlLldpRemTtl"}},
	{Key: "lldpMed", OID: "lldpXMedRemInventoryTable", MaxRows: 1000, Columns: []string{
		"lldpXMedRemHardwareRev", "lldpXMedRemFirmwareRev", "lldpXMedRemSoftwareRev",
		"lldpXMedRemSerialNum", "lldpXMedRemMfgName", "lldpXMedRemModelName"}},
	{Key: "macTable", OID: "dot1qTpFdbTable", MaxRows: 8000, MaxRepetitions: 40, Columns: []string{
		"dot1qTpFdbPort", "dot1qTpFdbStatus"}},
	{Key: "arpTable", OID: "ipNetToMediaTable", MaxRows: 4000, MaxRepetitions: 40, Columns: []string{
		"ipNetToMediaPhysAddress", "ipNetToMediaType"}},
	{Key: "sviAddrs", OID: "rsIpAddrTable", MaxRows: 256, Columns: []string{
		"rsIpAdEntIfIndex", "rsIpAdEntNetMask", "rsIpAdEntOwner"}},
	{Key: "routeTable", OID: "ipCidrRouteTable", MaxRows: 4000, Columns: []string{
		"ipCidrRouteDest", "ipCidrRouteMask", "ipCidrRouteNextHop",
		"ipCidrRouteIfIndex", "ipCidrRouteType", "ipCidrRouteProto", "ipCidrRouteStatus",
		// IPv4 Forwarding Table's Metric column.
		"ipCidrRouteMetric1"}},
	// The administrative distance per route source (row 1 IPv4, row 2 IPv6),
	// for the forwarding table's Administrative Distance column.
	{Key: "routeDistance", OID: "rlInetRoutingDistanceTable", MaxRows: 4, Columns: []string{
		"rlInetRoutingDistanceConnected", "rlInetRoutingDistanceStatic", "rlInetRoutingDistanceRip",
		"rlInetRoutingDistanceOspfInternal", "rlInetRoutingDistanceOspfExternal"}},
	{Key: "staticRoutes", Settings: true, OID: "rlIpStaticRouteTable", MaxRows: 1000, Columns: []string{
		"rlIpStaticRouteDest", "rlIpStaticRouteMask", "rlIpStaticRouteNextHop",
		"rlIpStaticRouteType", "rlIpStaticRouteMetric", "rlIpStaticRouteOwner",
		"rlIpStaticRouteForwardingStatus"}},
	{Key: "dnsDomains", Settings: true, OID: "rlDnsClDomainNameTable", MaxRows: 64, Columns: []string{"rlDnsClDomainNameOwner"}},
	{Key: "dnsDomainsV2", Settings: true, OID: "rlDnsClv2DomainNameTable", MaxRows: 64, Columns: []string{"rlDnsClv2DomainNameRowStatus"}},
	{Key: "dnsServersV2", Settings: true, OID: "rlDnsClv2ServersTable", MaxRows: 64, Columns: []string{"rlDnsClv2ServersRowStatus"}},
	{Key: "dnsHosts", Settings: true, OID: "rlDnsClNamesTable", MaxRows: 256, Columns: []string{"rlDnsClNamesIndex", "rlDnsClNamesAddr"}},
	// Host Mapping Table: every name the switch knows, set by hand or looked
	// up. Name, source, state, address kind and number are the row's index.
	{Key: "dnsHostsInet", Settings: true, OID: "rlDnsClNamesInetTable", MaxRows: 256, Columns: []string{"rlDnsClNamesInetAddrType", "rlDnsClNamesInetAddr"}},
	{Key: "dnsCache", OID: "rlDnsClv2UnifiedCacheTable", MaxRows: 500, Columns: []string{
		"rlDnsClv2UnifiedCacheInetAddrType", "rlDnsClv2UnifiedCacheInetAddr", "rlDnsClv2UnifiedCacheTTL", "rlDnsClv2UnifiedCacheRemainingTTL"}},
	{Key: "aclNames", Raw: true, MaxRows: 2000, OID: "1.3.6.1.4.1.9.6.1.101.88.7.1"},
	{Key: "aclAces", Raw: true, MaxRows: 4000, OID: "1.3.6.1.4.1.9.6.1.101.88.31"},
	{Key: "aclTuples", Raw: true, MaxRows: 4000, OID: "1.3.6.1.4.1.9.6.1.101.88.5"},
	{Key: "bridgePorts", PerPort: "ifIndex", OID: "dot1dBasePortTable", MaxRows: 1000, Columns: []string{"dot1dBasePortIfIndex"}},
	{Key: "vlansCurrent", OID: "dot1qVlanCurrentTable", MaxRows: 4096, Columns: []string{
		"dot1qVlanCurrentEgressPorts", "dot1qVlanCurrentUntaggedPorts"}},
	{Key: "mgmtSessions", OID: "rlSecSdMngSessionsTable", MaxRows: 100},
	{Key: "sshSessions", OID: "rlSshServerSessionInetTable", MaxRows: 100},
	{Key: "telnetSessions", OID: "rlTelnetUsersTable", MaxRows: 100},
	{Key: "dot1xHosts", OID: "rldot1xAuthMultiSessionStatsTable", MaxRows: 2000, Columns: []string{
		"rldot1xAuthMultiSessionId", "rldot1xAuthMultiSessionTime", "rldot1xAuthMultiSessionUserName",
		"rldot1xAuthMultiSessionRadiusAttrVlan", "rlDot1xAuthMultiSessionMethodType"}},
	{Key: "dot1xLocked", OID: "rldot1xLockedCientsTable", MaxRows: 500},
	{Key: "dot1xPortCfg", PerPort: "ifIndex", OID: "dot1xAuthConfigTable", MaxRows: 1000, Columns: []string{
		"dot1xAuthAuthControlledPortControl", "dot1xAuthAuthControlledPortStatus"}},
	{Key: "dot1xPortMethod", PerPort: "ifIndex", OID: "rldot1xAuthenticationPortTable", MaxRows: 1000, Columns: []string{
		"rldot1xAuthenticationPortMethod"}},
	{Key: "dot1xHostMode", PerPort: "ifIndex", OID: "swIfTable", MaxRows: 1000, Columns: []string{"swIfHostMode"}},
	{Key: "lagCreation", Settings: true, OID: "rlDot3adAggCreationTable", MaxRows: 128, Columns: []string{
		"rlDot3adAggCreationTrunk", "rlDot3adAggCreationLacp"}},
	{Key: "lagAgg", OID: "dot3adAggTable", MaxRows: 128, Columns: []string{
		"dot3adAggActorAdminKey", "dot3adAggActorOperKey", "dot3adAggAggregateOrIndividual",
		"dot3adAggActorSystemID"}},
	{Key: "lagMembers", OID: "dot3adAggPortListTable", MaxRows: 128, Columns: []string{"dot3adAggPortListPorts"}},
	{Key: "lagPortKey", PerPort: "ifIndex", OID: "dot3adAggPortTable", MaxRows: 1000, Columns: []string{
		"dot3adAggPortActorAdminKey", "dot3adAggPortSelectedAggID", "dot3adAggPortAttachedAggID",
		"dot3adAggPortActorAdminState"}},
	{Key: "dot1xHostStats", OID: "rldot1xAuthMultiStatsTable", MaxRows: 2000, Columns: []string{
		"rldot1xAuthMultiEapolFramesRx", "rldot1xAuthMultiEapolFramesTx",
		"rldot1xAuthMultiEapolStartFramesRx", "rldot1xAuthMultiEapolLogoffFramesRx",
		"rldot1xAuthMultiInvalidEapolFramesRx"}},
	{Key: "dot1xHostDiag", OID: "rldot1xAuthMultiDiagTable", MaxRows: 2000, Columns: []string{
		"rldot1xAuthMultiAuthSuccessWhileAuthenticating", "rldot1xAuthMultiAuthFailWhileAuthenticating",
		"rldot1xAuthMultiBackendAuthSuccesses", "rldot1xAuthMultiBackendAccessChallenges"}},
	{Key: "dot1xHostSession", OID: "rldot1xAuthMultiSessionStatsTable", MaxRows: 2000, Columns: []string{
		"rldot1xAuthMultiSessionOctetsRx", "rldot1xAuthMultiSessionOctetsTx",
		"rldot1xAuthMultiSessionFramesRx", "rldot1xAuthMultiSessionFramesTx",
		"rldot1xAuthMultiSessionId", "rldot1xAuthMultiSessionSourceIpAddress",
		"rldot1xAuthMultiSessionReauthTimeRemain", "rldot1xAuthMultiSessionRadiusAttrVlan",
		"rldot1xAuthMultiSessionRadiusAttrFilterId", "rldot1xAuthMultiSessionAcctSessionId"}},
	{Key: "radiusServers", Settings: true, OID: "rlRadiusServerInetTable", MaxRows: 64, Columns: []string{
		"rlRadiusServerInetAddress", "rlRadiusServerInetAuthPortNumber", "rlRadiusServerInetAcctPortNumber",
		"rlRadiusServerInetTimeout", "rlRadiusServerInetRetries", "rlRadiusServerInetDeadtime",
		"rlRadiusServerInetPriority", "rlRadiusServerInetUsage", "rlRadiusServerInetUseGlobalDefaultKey",
		"rlRadiusServerInetKey", "rlRadiusServerInetSource", "rlRadiusServerInetMessageAuthForceValidation"}},
	{Key: "radiusStats", OID: "radiusAuthServerTable", MaxRows: 64, Columns: []string{
		"radiusAuthServerAddress", "radiusAuthClientServerPortNumber", "radiusAuthClientRoundTripTime",
		"radiusAuthClientAccessRequests", "radiusAuthClientAccessRetransmissions", "radiusAuthClientAccessAccepts",
		"radiusAuthClientAccessRejects", "radiusAuthClientAccessChallenges", "radiusAuthClientMalformedAccessResponses",
		"radiusAuthClientBadAuthenticators", "radiusAuthClientPendingRequests", "radiusAuthClientTimeouts",
		"radiusAuthClientUnknownTypes", "radiusAuthClientPacketsDropped"}},
	{Key: "tacacsServers", Settings: true, OID: "rlTacacsServerInetTable", MaxRows: 64, Columns: []string{
		"rlTacacsServerInetAddress", "rlTacacsServerInetPortNumber", "rlTacacsServerInetConnectionType",
		"rlTacacsServerInetConnectionStatus", "rlTacacsServerInetTimeout", "rlTacacsServerInetPriority",
		"rlTacacsServerInetUseGlobalDefaultKey", "rlTacacsServerInetKey"}},
	{Key: "stpPorts", PerPort: "bridgePort", OID: "dot1dStpPortTable", MaxRows: 1000, Columns: []string{
		"dot1dStpPortState", "dot1dStpPortEnable", "dot1dStpPortPathCost", "dot1dStpPortPriority",
		"dot1dStpPortDesignatedBridge", "dot1dStpPortDesignatedPort",
		"dot1dStpPortForwardTransitions"}},
	{Key: "stpExtPorts", PerPort: "bridgePort", OID: "dot1dStpExtPortTable", MaxRows: 1000, Columns: []string{
		"dot1dStpPortOperEdgePort", "dot1dStpPortOperPointToPoint"}},
	{Key: "pvstVlans", OID: "rlBrgPvstOperVlanTable", MaxRows: 4096},
	{Key: "mstpInstances", OID: "rldot1sMstpInstanceTable", MaxRows: 200},
}

// modeWalks is MODE_WALKS: walked only in the matching spanning-tree mode.
var modeWalks = map[string][]spec{
	"mstp": {},
	"pvst": {
		{Key: "pvstInconsistencies", OID: "rlBrgPvstInconsistencyPortTable", MaxRows: 500},
		{Key: "stpxInconsistencies", OID: "stpxInconsistencyTable", MaxRows: 500},
	},
}

// SettingsTables are the tables the collector may carry between full reads.
func SettingsTables() []string {
	var out []string
	for _, s := range tableWalks {
		if s.Settings {
			out = append(out, s.Key)
		}
	}
	return out
}

func tableSpec(key string) spec {
	for _, s := range tableWalks {
		if s.Key == key {
			return s
		}
	}
	return spec{}
}

// ifMibFallback is IF_MIB_FALLBACK, in its order.
var ifMibFallback = []struct{ Col, OID string }{
	{"rlifPresentName", "1.3.6.1.2.1.31.1.1.1.1"},
	{"rlifPresentDescr", "1.3.6.1.2.1.2.2.1.2"},
	{"rlifPresentAdminStatus", "1.3.6.1.2.1.2.2.1.7"},
	{"rlifPresentOperStatus", "1.3.6.1.2.1.2.2.1.8"},
	{"rlifPresentHighSpeed", "1.3.6.1.2.1.31.1.1.1.15"},
	{"rlifPresentInErrors", "1.3.6.1.2.1.2.2.1.14"},
	{"rlifPresentOutErrors", "1.3.6.1.2.1.2.2.1.20"},
	// ifLastChange: the C1300X (4.10) leaves rlifPresentTable empty, and the
	// port's Last change is this on it.
	{"rlifPresentLastChange", "1.3.6.1.2.1.2.2.1.9"},
	{"rlifPresentHCInOctets", "1.3.6.1.2.1.31.1.1.1.6"},
	{"rlifPresentHCOutOctets", "1.3.6.1.2.1.31.1.1.1.10"},
}

var ifMibList = []string{"rlifPresentName", "rlifPresentDescr", "rlifPresentOperStatus"}

// The per-port spanning-tree columns, fetched by instance (PVST/MSTP_PORT_COLUMNS).
var pvstPortColumns = []int{4, 5, 6, 7, 14, 15, 16}

const pvstPortBase = "1.3.6.1.4.1.9.6.1.101.57.9.4.1"

var mstpPortColumns = []int{3, 4, 6, 9, 13, 14, 15}

const mstpPortBase = "1.3.6.1.4.1.9.6.1.101.57.6.2.1"

const (
	maxPortInstances = 1200
	getBatch         = 40
)

var ifaceColumns = []string{
	"rlifPresentName", "rlifPresentDescr", "rlifPresentAdminStatus",
	"rlifPresentOperStatus", "rlifPresentHighSpeed", "rlifPresentLastChange",
	"rlifPresentInErrors", "rlifPresentOutErrors",
	"rlifPresentInDiscards", "rlifPresentOutDiscards",
	"rlifPresentHCInOctets", "rlifPresentHCOutOctets",
}

// Thresholds for the findings.
const (
	cpuWarn       = 80.0
	flashFreeWarn = 10.0
	tempWarn      = 65.0
	tempCrit      = 80.0
	poeUsageWarn  = 90.0
)

// decorationDeps is DECORATION_DEPS.
var decorationDeps = map[string][]string{
	"cdp":          {"interfaces"},
	"lldp":         {"interfaces", "lldpMed"},
	"vlans":        {"interfaces", "vlansCurrent"},
	"vlansCurrent": {"interfaces", "vlans"},
	"macTable":     {"interfaces", "bridgePorts"},
	"arpTable":     {"interfaces", "bridgePorts", "macTable"},
	"stpPorts":     {"interfaces", "bridgePorts", "stpExtPorts"},
	"mstpPorts":    {"interfaces", "bridgePorts"},
	"pvstPorts":    {"interfaces", "bridgePorts"},
}

var timerScalars = []string{"dot1dStpMaxAge", "dot1dStpHelloTime", "dot1dStpForwardDelay",
	"dot1dStpBridgeMaxAge", "dot1dStpBridgeHelloTime", "dot1dStpBridgeForwardDelay"}

var timerColumnsSeconds = []string{
	"rlBrgPvstOperVlanMaxAge", "rlBrgPvstOperVlanHelloTime", "rlBrgPvstOperVlanForwardDelay",
	"rlBrgPvstOperVlanRootMaxAge", "rlBrgPvstOperVlanRootHelloTime", "rlBrgPvstOperVlanRootForwardDelay",
	"rldot1sMstpInstanceMaxAge", "rldot1sMstpInstanceHelloTime", "rldot1sMstpInstanceForwardDelay",
	"rldot1sMstpInstanceHoldTime",
}
