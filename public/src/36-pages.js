  // =================================================================
  // 36-pages.js: design v4's frame. The section list down the left (NAV)
  // and its pages (PAGES); each page's heading, jump links and fact strip;
  // the six 30-second readings and the Checks card on Health; a Ports card
  // in each category with "+ Change ports" and the front-panel picker;
  // Find (Ctrl K); the light and dark themes.
  // =================================================================

  // The section list: Watch, Configure, Maintain. Configure follows the
  // switch's own web page (Advanced view): its chapters, in its order and
  // with its names, holding the pages of each that the app has. An entry
  // with kids opens to show its pages while one of them is open (an
  // accordion). docs/GUI-COVERAGE.md lists the switch's pages and where
  // each is here, or that the app does not have it.
  const NAV = [
    { group: 'Watch', items: [
      { key: 'home', title: 'Health' },
      { key: 'activity', title: 'Events and logs' },
      { key: 'drops', title: 'Drops and hardware' },
      // The switch's Status and Statistics readings, each a page of its own
      // with the switch's name for it (45-statistics.js).
      { title: 'Statistics', kids: [['portutil', 'Port Utilization'], ['ifstats', 'Interface'], ['etherlike', 'Etherlike'], ['gvrpstats', 'GVRP'],
        ['eapstats', '802.1x EAP'], ['rmonstats', 'RMON Statistics'], ['sflowstats', 'sFlow Statistics'], ['bufstats', 'Buffer Statistics'], ['qosstats', 'QoS Statistics']] }] },
    { group: 'Configure', items: [
      { title: 'Administration', kids: [['sysset', 'System Settings'], ['console', 'Console Settings'], ['stack', 'Stack Management'], ['bluetooth', 'Bluetooth Settings'], ['users', 'User Accounts'], ['idle', 'Idle Session Timeout'],
        { title: 'Time Settings', kids: [['system', 'System Time'], ['sntpuni', 'SNTP Unicast'], ['sntpmulti', 'SNTP Multicast/Anycast'], ['sntpauth', 'SNTP Authentication'], ['timerange', 'Time Range'], ['recurring', 'Recurring Range']] },
        ['cbd', 'Cisco Business Dashboard Settings'],
        { title: 'PNP', kids: [['pnp', 'PNP Settings']] },
        ['bonjour', 'Discovery - Bonjour'],
        { title: 'Discovery - LLDP', kids: [['neighbors', 'Properties'], ['lldpport', 'Port Settings'], ['lldpmed', 'LLDP MED Network Policy'], ['lldpmedport', 'LLDP MED Port Settings'], ['lldpstatus', 'LLDP Port Status'], ['lldplocal', 'LLDP Local Information'], ['lldpnbr', 'LLDP Neighbor Information'], ['lldpstats', 'LLDP Statistics'], ['lldpovl', 'LLDP Overloading']] },
        { title: 'Discovery - CDP', kids: [['cdp', 'Properties'], ['cdpif', 'Interface Settings'], ['cdplocal', 'CDP Local Information'], ['cdpnbr', 'CDP Neighbor Information'], ['cdpstats', 'CDP Statistics']] }] },
      { title: 'Port Management', kids: [['ports', 'Port Settings'], ['errrec', 'Error Recovery Settings'], ['loopback', 'Loopback Detection Settings'],
        { title: 'Link Aggregation', kids: [['lag', 'LAG Management'], ['lacp', 'LACP']] },
        { title: 'UDLD', kids: [['udld', 'UDLD Global Settings'], ['udldport', 'UDLD Interface Settings'], ['udldnbr', 'UDLD Neighbors']] },
        { title: 'PoE', kids: [['poe', 'Properties'], ['poeset', 'Settings']] },
        { title: 'Green Ethernet', kids: [['green', 'Properties'], ['greenport', 'Port Settings']] }] },
      { title: 'Smartport', kids: [['sptprops', 'Properties'], ['spttypes', 'Smartport Type Settings'], ['sptif', 'Interface Settings']] },
      { title: 'VLAN Management', kids: [['vlans', 'VLAN Settings'], ['vlanif', 'Interface Settings'], ['vlanports', 'Port VLAN Membership'],
        { title: 'VLAN Translation', kids: [['vmap', 'VLAN Mapping'], ['vproto', 'Protocol Handling']] },
        ['pvlan', 'Private VLAN Settings'], ['gvrp', 'GVRP Settings'],
        { title: 'VLAN Groups', kids: [['vgmac', 'MAC-Based Groups'], ['vgmacmap', 'MAC-Based Groups to VLAN'], ['vgsub', 'Subnet-Based Groups'], ['vgsubmap', 'Subnet-Based Groups to VLAN'],
          ['vgproto', 'Protocol-Based Groups'], ['vgprotomap', 'Protocol-Based Groups to VLAN']] },
        { title: 'Voice VLAN', kids: [['voice', 'Properties'], ['autovoice', 'Auto Voice VLAN'], ['ouiport', 'Telephony OUI Interface']] },
        { title: 'Auto-Surveillance VLAN', kids: [['asvgen', 'ASV General Settings'], ['asvif', 'ASV Interface Settings']] },
        { title: 'Access Port Multicast TV VLAN', kids: [['tvgroups', 'Multicast Group to VLAN'], ['tvaccess', 'Port Multicast VLAN Membership']] },
        { title: 'Customer Port Multicast TV VLAN', kids: [['cpevlan', 'CPE VLAN to VLAN'], ['tvcustomer', 'Port Multicast VLAN Membership']] }] },
      { title: 'Spanning Tree', kids: [['stp', 'STP Status & Global Settings'], ['stpif', 'STP Interface Settings'],
        { title: 'MSTP', kids: [['mstpprops', 'MSTP Properties'], ['mstpinst', 'MSTP Instance Settings'], ['mstpif', 'MSTP Interface Settings'], ['mstpvlan', 'VLAN to MSTP Instance']] },
        { title: 'PVST', kids: [['pvstvlan', 'PVST VLAN Settings'], ['pvstif', 'PVST Interface Settings'], ['pvstincon', 'PVST Inconsistent Ports']] }] },
      { title: 'MAC Address Tables', kids: [['macaging', 'Dynamic Address Settings'], ['mac', 'Dynamic Addresses'], ['macreserved', 'Reserved MAC Addresses']] },
      { title: 'Multicast', kids: [['mcprops', 'Properties'], ['mcmac', 'MAC Group Address'], ['mcip', 'IP Multicast Group Address'],
        { title: 'IPv4 Multicast Configuration', kids: [['mcast', 'IGMP Snooping'], ['igmpif', 'IGMP Interface Settings'], ['igmpproxy', 'IGMP Proxy']] },
        { title: 'IPv6 Multicast Configuration', kids: [['mld', 'MLD Snooping'], ['mldif', 'MLD Interface Settings'], ['mldproxy', 'MLD Proxy']] },
        ['mcrouter', 'Multicast Router Port'], ['mcfwdall', 'Forward All'], ['mcunreg', 'Unregistered Multicast']] },
      { title: 'IPv4 Configuration', kids: [['ipv4', 'IPv4 Interface'], ['ipv4routes', 'IPv4 Static Routes'], ['ipv4fwd', 'IPv4 Forwarding Table'],
        { title: 'RIPv2', kids: [['ripprops', 'RIPv2 Properties'], ['ripset', 'RIPv2 Settings'], ['ripstats', 'RIPv2 Statistics'], ['rippeers', 'RIPv2 Peer Router Database']] },
        { title: 'Access List', kids: [['stdacl', 'Access List Settings'], ['stdaclsrc', 'Source IPv4 Address List']] },
        ['arp', 'ARP'], ['arpproxy', 'ARP Proxy'], ['udprelay', 'UDP Relay/IP Helper'],
        { title: 'DHCP Snooping/Relay', kids: [['dhcpsrv', 'Properties'], ['opt82', 'Option 82 Settings']] },
        { title: 'DHCP Server', kids: [['dhcpsprops', 'Properties'], ['dhcpspools', 'Network Pools'], ['dhcpsexcl', 'Excluded Addresses'], ['dhcpshosts', 'Static Hosts'],
          ['dhcpsopts', 'DHCP Options'], ['dhcpsbind', 'Address Binding']] }] },
      { title: 'IPv6 Configuration', kids: [['ipv6', 'IPv6 Interfaces'], ['v6tunnel', 'IPv6 Tunnel'], ['ipv6addr', 'IPv6 Addresses'],
        { title: 'IPv6 Router Configuration', kids: [['v6ra', 'Router Advertisement'], ['v6prefix', 'IPv6 Prefixes']] },
        ['v6defrtr', 'IPv6 Default Router List'], ['v6nbr', 'IPv6 Neighbors'], ['v6preflist', 'IPv6 Prefix List'], ['v6acl', 'IPv6 Access List'], ['ipv6routes', 'IPv6 Routes'],
        { title: 'DHCPv6 Relay', kids: [['v6relayg', 'Global Destinations'], ['v6relayif', 'Interface Settings']] }] },
      { title: 'General IP Configuration', kids: [
        { title: 'Policy Based Routing', kids: [['routemaps', 'Route Maps'], ['rmbind', 'Route Map Binding'], ['pbroutes', 'Policy Based Routes']] },
        { title: 'DNS', kids: [['dns', 'DNS Settings'], ['dnssearch', 'Search List'], ['dnshosts', 'Host Mapping']] },
        { title: 'IPDT', kids: [['ipdtmap', 'IP Device Tracking Mapping'], ['ipdtset', 'IP Device Tracking Settings']] }] },
      { title: 'Security', kids: [{ title: 'General', kids: [['fips', 'FIPS Properties']] }, ['tacacs', 'TACACS+ Client'], ['radius', 'RADIUS Client'],
        { title: 'RADIUS Server', kids: [['radsrvglobal', 'RADIUS Server Global Settings'], ['radsrvkeys', 'RADIUS Server Keys'],
          ['radsrvgroups', 'RADIUS Server Groups'], ['radsrvusers', 'RADIUS Server Users'], ['radsrvacct', 'RADIUS Server Accounting'],
          ['radsrvrej', 'RADIUS Server Rejected Users'], ['radsrvunk', 'RADIUS Server Unknown NAS Entries'], ['radsrvstats', 'RADIUS Server Statistics']] },
        ['das', 'Dynamic Authorization Server'],
        ['login', 'Login Settings'], ['loginprot', 'Login Protection Status'], ['who', 'Who is signed in'],
        { title: 'Key Management', kids: [['keychain', 'Key Chain Settings'], ['keysettings', 'Key Settings']] },
        { title: 'Mgmt Access Method', kids: [['mgmtaccess', 'Access Profiles'], ['mgmtrules', 'Profile Rules']] },
        ['mgmtauth', 'Management Access Authentication'],
        { title: 'Secure Sensitive Data Management', kids: [['ssdprops', 'Properties'], ['ssdrules', 'SSD Rules']] },
        { title: 'SSL Server', kids: [['ssl', 'SSL Server Authentication Settings']] },
        { title: 'SSH Server', kids: [['ssh', 'SSH User Authentication'], ['sshsrvauth', 'SSH Server Authentication'], ['sshalg', 'SSH Server Algorithm']] },
        { title: 'SSH Client', kids: [['sshcauth', 'SSH User Authentication'], ['sshcserver', 'SSH Server Authentication'],
          ['sshcpw', 'Change User Password on SSH Server'], ['sshcalg', 'SSH Client Algorithm']] },
        ['tcpudp', 'TCP/UDP Services'],
        { title: 'Storm Control', kids: [['storm', 'Storm Control Settings']] },
        ['portsec', 'Port Security'],
        { title: '802.1X Authentication', kids: [['dot1x', 'Properties'], ['dot1xport', 'Port Authentication'], ['supplicant', 'Supplicant Credentials'],
          ['dot1xhosts', 'Authenticated Hosts'], ['locked', 'Locked Clients'], ['webauth', 'Web Authentication Customization'], ['dot1xsess', 'Authenticated Sessions']] },
        { title: 'Denial of Service Prevention', kids: [['dos', 'Security Suite Settings'], ['dosmartian', 'Martian Addresses'],
          ['dossyn', 'SYN Filtering'], ['dosrate', 'SYN Rate Protection'], ['dosicmp', 'ICMP Filtering'], ['dosfrag', 'IP Fragments Filtering']] },
        { title: 'IP Source Guard', kids: [['ipsg', 'Properties'], ['ipsgif', 'Interface Settings'], ['ipsgdb', 'Binding Database']] },
        { title: 'ARP Inspection', kids: [['arpinsp', 'Properties'], ['arpif', 'Interface Settings'], ['arpacl', 'ARP Access Control'], ['arpvlan', 'VLAN Settings']] },
        { title: 'IPv6 First Hop Security', kids: [['fhs', 'FHS Settings'], ['fhsattvlan', 'Policy Attachment (VLAN)'], ['fhsattport', 'Policy Attachment (Port)'],
          ['fhsbind', 'Neighbor Binding Table'], ['fhsstatus', 'FHS Status'], ['fhsstats', 'FHS Statistics']] },
        { title: 'Certificate Settings', kids: [['cacert', 'CA Certificate Settings'], ['carevoke', 'CA Certificate Revocation List']] }] },
      { title: 'Access Control', kids: [['aclmac', 'MAC-Based ACL'], ['acl', 'IPv4-Based ACL'], ['aclv6', 'IPv6-Based ACL'], ['aclif', 'IPv4 per Interface ACL']] },
      { title: 'Quality of Service', kids: [
        { title: 'General', kids: [['qos', 'QoS Properties'], ['qoscos', 'CoS/802.1p to Queue'], ['qosdscp', 'DSCP to Queue'],
          ['qosbw', 'Bandwidth'], ['qosqshape', 'Egress Shaping Per Queue'], ['qosvlanrate', 'VLAN Ingress Rate Limit'], ['qosiscsi', 'iSCSI']] },
        { title: 'QoS Basic Mode', kids: [['qosbasic', 'Global Settings'], ['qosports', 'Interface Settings']] },
        { title: 'QoS Advanced Mode', kids: [['qosadv', 'Global Settings'], ['qosclass', 'Class Mapping'], ['qospolicer', 'Aggregate Policer'],
          ['qospolicy', 'Policy Table'], ['qospolclass', 'Policy Class Maps'], ['qosbind', 'Policy Binding']] }] },
      { title: 'SNMP', kids: [['snmpengine', 'Engine ID'], ['snmpgroups', 'Groups'], ['snmpusers', 'Users'], ['snmp', 'Communities'], ['snmpnotify', 'Notification Recipients SNMPv1,2'], ['snmpfilter', 'Notification Filter']] }] },
    { group: 'Maintain', items: [
      { title: 'Configuration', kids: [['config', 'Unsaved changes'], ['cfghist', 'Versions'], ['cfgdl', 'Backup and tech-support']] },
      { title: 'File Management', kids: [['firmware', 'Firmware Operations'], ['flash', 'File Directory'], ['autoupd', 'DHCP Auto Update']] },
      { key: 'reboot', title: 'Reboot' },
      { title: 'Diagnostics', kids: [['capture', 'Onboard Packet Capture'], ['mirror', 'SPAN & RSPAN'], ['monitor', 'RMON'], ['sflow', 'sFlow'], ['ping', 'Ping'], ['traceroute', 'Traceroute'], ['locate', 'Locate Device']] },
      { key: 'cli', title: 'Command line' },
      { key: 'connection', title: 'App Settings' }] }
  ];

  // Each page's heading: the name the section list gives it. `own` pages
  // are not cards in the grid: the command line and the sign-in form.
  const PAGES = {
    home: { title: 'Health' },
    activity: { title: 'Events and logs' },
    drops: { title: 'Drops and hardware' },
    portutil: { title: 'Port Utilization' },
    ifstats: { title: 'Interface' },
    etherlike: { title: 'Etherlike' },
    gvrpstats: { title: 'GVRP' },
    eapstats: { title: '802.1x EAP' },
    rmonstats: { title: 'RMON Statistics' },
    sflowstats: { title: 'sFlow Statistics' },
    bufstats: { title: 'Buffer Statistics' },
    qosstats: { title: 'QoS Statistics' },
    sysset: { title: 'System Settings' },
    console: { title: 'Console Settings' },
    stack: { title: 'Stack Management' },
    bluetooth: { title: 'Bluetooth Settings' },
    cbd: { title: 'Cisco Business Dashboard Settings' },
    bonjour: { title: 'Discovery - Bonjour' },
    users: { title: 'User Accounts' },
    idle: { title: 'Idle Session Timeout' },
    system: { title: 'System Time' },
    sntpuni: { title: 'SNTP Unicast' },
    sntpmulti: { title: 'SNTP Multicast/Anycast' },
    sntpauth: { title: 'SNTP Authentication' },
    timerange: { title: 'Time Range' },
    recurring: { title: 'Recurring Range' },
    neighbors: { title: 'Properties' },
    lldpport: { title: 'Port Settings' },
    lldpmed: { title: 'LLDP MED Network Policy' },
    lldpmedport: { title: 'LLDP MED Port Settings' },
    lldpstatus: { title: 'LLDP Port Status' },
    lldplocal: { title: 'LLDP Local Information' },
    lldpovl: { title: 'LLDP Overloading' },
    lldpnbr: { title: 'LLDP Neighbor Information' },
    lldpstats: { title: 'LLDP Statistics' },
    cdp: { title: 'Properties' },
    cdpif: { title: 'Interface Settings' },
    cdplocal: { title: 'CDP Local Information' },
    cdpnbr: { title: 'CDP Neighbor Information' },
    cdpstats: { title: 'CDP Statistics' },
    ports: { title: 'Port Settings' },
    errrec: { title: 'Error Recovery Settings' },
    loopback: { title: 'Loopback Detection Settings' },
    lag: { title: 'LAG Management' },
    lacp: { title: 'LACP' },
    udld: { title: 'UDLD Global Settings' },
    udldport: { title: 'UDLD Interface Settings' },
    udldnbr: { title: 'UDLD Neighbors' },
    poe: { title: 'Properties' },
    poeset: { title: 'Settings' },
    green: { title: 'Properties' },
    sptprops: { title: 'Properties' },
    spttypes: { title: 'Smartport Type Settings' },
    sptif: { title: 'Interface Settings' },
    greenport: { title: 'Port Settings' },
    vlans: { title: 'VLAN Settings' },
    vlanif: { title: 'Interface Settings' },
    vlanports: { title: 'Port VLAN Membership' },
    gvrp: { title: 'GVRP Settings' },
    vgmac: { title: 'MAC-Based Groups' },
    vgmacmap: { title: 'MAC-Based Groups to VLAN' },
    vgsub: { title: 'Subnet-Based Groups' },
    vgsubmap: { title: 'Subnet-Based Groups to VLAN' },
    vgproto: { title: 'Protocol-Based Groups' },
    vgprotomap: { title: 'Protocol-Based Groups to VLAN' },
    voice: { title: 'Properties' },
    autovoice: { title: 'Auto Voice VLAN' },
    asvgen: { title: 'ASV General Settings' },
    asvif: { title: 'ASV Interface Settings' },
    vmap: { title: 'VLAN Mapping' },
    vproto: { title: 'Protocol Handling' },
    pvlan: { title: 'Private VLAN Settings' },
    tvgroups: { title: 'Multicast Group to VLAN' },
    tvaccess: { title: 'Port Multicast VLAN Membership' },
    cpevlan: { title: 'CPE VLAN to VLAN' },
    tvcustomer: { title: 'Port Multicast VLAN Membership' },
    ouiport: { title: 'Telephony OUI Interface' },
    stp: { title: 'STP Status & Global Settings' },
    stpif: { title: 'STP Interface Settings' },
    mstpprops: { title: 'MSTP Properties' },
    mstpinst: { title: 'MSTP Instance Settings' },
    mstpif: { title: 'MSTP Interface Settings' },
    mstpvlan: { title: 'VLAN to MSTP Instance' },
    pvstvlan: { title: 'PVST VLAN Settings' },
    pvstif: { title: 'PVST Interface Settings' },
    pvstincon: { title: 'PVST Inconsistent Ports' },
    macaging: { title: 'Dynamic Address Settings' },
    mac: { title: 'Dynamic Addresses' },
    macreserved: { title: 'Reserved MAC Addresses' },
    mcast: { title: 'IGMP Snooping' },
    mld: { title: 'MLD Snooping' },
    mcprops: { title: 'Properties' },
    mcrouter: { title: 'Multicast Router Port' },
    mcfwdall: { title: 'Forward All' },
    mcunreg: { title: 'Unregistered Multicast' },
    igmpif: { title: 'IGMP Interface Settings' },
    igmpproxy: { title: 'IGMP Proxy' },
    mldif: { title: 'MLD Interface Settings' },
    mldproxy: { title: 'MLD Proxy' },
    ipv4: { title: 'IPv4 Interface' },
    ipv4routes: { title: 'IPv4 Static Routes' },
    ipv4fwd: { title: 'IPv4 Forwarding Table' },
    ripprops: { title: 'RIPv2 Properties' },
    ripset: { title: 'RIPv2 Settings' },
    ripstats: { title: 'RIPv2 Statistics' },
    rippeers: { title: 'RIPv2 Peer Router Database' },
    stdacl: { title: 'Access List Settings' },
    stdaclsrc: { title: 'Source IPv4 Address List' },
    arp: { title: 'ARP' },
    arpproxy: { title: 'ARP Proxy' },
    udprelay: { title: 'UDP Relay/IP Helper' },
    dhcpsrv: { title: 'Properties' },
    opt82: { title: 'Option 82 Settings' },
    dhcpsprops: { title: 'Properties' },
    dhcpspools: { title: 'Network Pools' },
    dhcpsexcl: { title: 'Excluded Addresses' },
    dhcpshosts: { title: 'Static Hosts' },
    dhcpsopts: { title: 'DHCP Options' },
    dhcpsbind: { title: 'Address Binding' },
    ipv6: { title: 'IPv6 Interfaces' },
    ipv6addr: { title: 'IPv6 Addresses' },
    ipv6routes: { title: 'IPv6 Routes' },
    routemaps: { title: 'Route Maps' },
    rmbind: { title: 'Route Map Binding' },
    pbroutes: { title: 'Policy Based Routes' },
    v6tunnel: { title: 'IPv6 Tunnel' },
    v6ra: { title: 'Router Advertisement' },
    v6prefix: { title: 'IPv6 Prefixes' },
    v6defrtr: { title: 'IPv6 Default Router List' },
    v6nbr: { title: 'IPv6 Neighbors' },
    v6preflist: { title: 'IPv6 Prefix List' },
    v6acl: { title: 'IPv6 Access List' },
    v6relayg: { title: 'Global Destinations' },
    v6relayif: { title: 'Interface Settings' },
    dns: { title: 'DNS Settings' },
    dnssearch: { title: 'Search List' },
    dnshosts: { title: 'Host Mapping' },
    ipdtmap: { title: 'IP Device Tracking Mapping' },
    ipdtset: { title: 'IP Device Tracking Settings' },
    tacacs: { title: 'TACACS+ Client' },
    radius: { title: 'RADIUS Client' },
    login: { title: 'Login Settings' },
    loginprot: { title: 'Login Protection Status' },
    who: { title: 'Who is signed in' },
    mgmtaccess: { title: 'Access Profiles' },
    mgmtrules: { title: 'Profile Rules' },
    mgmtauth: { title: 'Management Access Authentication' },
    ssl: { title: 'SSL Server Authentication Settings' },
    ssh: { title: 'SSH User Authentication' },
    sshsrvauth: { title: 'SSH Server Authentication' },
    sshalg: { title: 'SSH Server Algorithm' },
    tcpudp: { title: 'TCP/UDP Services' },
    storm: { title: 'Storm Control Settings' },
    portsec: { title: 'Port Security' },
    dot1x: { title: 'Properties' },
    dot1xport: { title: 'Port Authentication' },
    dot1xhosts: { title: 'Authenticated Hosts' },
    dot1xsess: { title: 'Authenticated Sessions' },
    dos: { title: 'Security Suite Settings' },
    fips: { title: 'FIPS Properties' },
    radsrvglobal: { title: 'RADIUS Server Global Settings' },
    radsrvkeys: { title: 'RADIUS Server Keys' },
    radsrvgroups: { title: 'RADIUS Server Groups' },
    radsrvusers: { title: 'RADIUS Server Users' },
    radsrvacct: { title: 'RADIUS Server Accounting' },
    radsrvrej: { title: 'RADIUS Server Rejected Users' },
    radsrvunk: { title: 'RADIUS Server Unknown NAS Entries' },
    radsrvstats: { title: 'RADIUS Server Statistics' },
    das: { title: 'Dynamic Authorization Server' },
    keychain: { title: 'Key Chain Settings' },
    keysettings: { title: 'Key Settings' },
    ssdprops: { title: 'Properties' },
    ssdrules: { title: 'SSD Rules' },
    sshcauth: { title: 'SSH User Authentication' },
    sshcserver: { title: 'SSH Server Authentication' },
    sshcpw: { title: 'Change User Password on SSH Server' },
    sshcalg: { title: 'SSH Client Algorithm' },
    supplicant: { title: 'Supplicant Credentials' },
    locked: { title: 'Locked Clients' },
    webauth: { title: 'Web Authentication Customization' },
    cacert: { title: 'CA Certificate Settings' },
    carevoke: { title: 'CA Certificate Revocation List' },
    dosmartian: { title: 'Martian Addresses' },
    dossyn: { title: 'SYN Filtering' },
    dosrate: { title: 'SYN Rate Protection' },
    dosicmp: { title: 'ICMP Filtering' },
    dosfrag: { title: 'IP Fragments Filtering' },
    ipsg: { title: 'Properties' },
    ipsgif: { title: 'Interface Settings' },
    ipsgdb: { title: 'Binding Database' },
    arpinsp: { title: 'Properties' },
    arpif: { title: 'Interface Settings' },
    arpacl: { title: 'ARP Access Control' },
    arpvlan: { title: 'VLAN Settings' },
    fhs: { title: 'FHS Settings' },
    fhsattvlan: { title: 'Policy Attachment (VLAN)' },
    fhsattport: { title: 'Policy Attachment (Port)' },
    fhsbind: { title: 'Neighbor Binding Table' },
    fhsstatus: { title: 'FHS Status' },
    fhsstats: { title: 'FHS Statistics' },
    aclmac: { title: 'MAC-Based ACL' },
    acl: { title: 'IPv4-Based ACL' },
    aclv6: { title: 'IPv6-Based ACL' },
    aclif: { title: 'IPv4 per Interface ACL' },
    mcmac: { title: 'MAC Group Address' },
    mcip: { title: 'IP Multicast Group Address' },
    qos: { title: 'QoS Properties' },
    qoscos: { title: 'CoS/802.1p to Queue' },
    qosdscp: { title: 'DSCP to Queue' },
    qosbw: { title: 'Bandwidth' },
    qosqshape: { title: 'Egress Shaping Per Queue' },
    qosvlanrate: { title: 'VLAN Ingress Rate Limit' },
    qosiscsi: { title: 'iSCSI' },
    qosbasic: { title: 'Global Settings' },
    qosports: { title: 'Interface Settings' },
    qosadv: { title: 'Global Settings' },
    qosclass: { title: 'Class Mapping' },
    qospolicer: { title: 'Aggregate Policer' },
    qospolicy: { title: 'Policy Table' },
    qospolclass: { title: 'Policy Class Maps' },
    qosbind: { title: 'Policy Binding' },
    snmpgroups: { title: 'Groups' },
    snmpusers: { title: 'Users' },
    snmp: { title: 'Communities' },
    snmpnotify: { title: 'Notification Recipients SNMPv1,2' },
    snmpfilter: { title: 'Notification Filter' },
    snmpengine: { title: 'Engine ID' },
    config: { title: 'Unsaved changes' },
    cfghist: { title: 'Versions' },
    cfgdl: { title: 'Backup and tech-support' },
    firmware: { title: 'Firmware Operations' },
    flash: { title: 'File Directory' },
    autoupd: { title: 'DHCP Auto Update' },
    pnp: { title: 'PNP Settings' },
    reboot: { title: 'Reboot' },
    capture: { title: 'Onboard Packet Capture' },
    mirror: { title: 'SPAN & RSPAN' },
    monitor: { title: 'RMON' },
    sflow: { title: 'sFlow' },
    ping: { title: 'Ping' },
    traceroute: { title: 'Traceroute' },
    locate: { title: 'Locate Device' },
    cli: { title: 'Command line', own: true },
    connection: { title: 'App Settings', own: true }
  };

  /** What a built-in card shows on the page open now (BUILTIN `pages`), or null. */
  function pageSpecOf(s, key) {
    const def = builtinDef(key);
    return (def && def.pages && def.pages[pageKey(s)]) || null;
  }

  /** The page open on a switch: its own, or Health. */
  function pageKey(s) { return s && PAGES[s.page] ? s.page : 'home'; }

  /**
   * Every page of the section list, in order, with the folders above it:
   * [{ key, title, group, item (the chapter), path (folder titles, chapter
   * first) }]. A folder's kids are pages ([key, title]) or folders of their
   * own ({ title, kids }), as the switch's own menu nests them.
   */
  function navLeaves() {
    const out = [];
    const walk = (kids, g, item, path) => {
      for (const k of kids) {
        if (Array.isArray(k)) out.push({ key: k[0], title: k[1], group: g.group, item, path });
        else walk(k.kids, g, item, path.concat(k.title));
      }
    };
    for (const g of NAV) for (const it of g.items) {
      if (it.kids) walk(it.kids, g, it, [it.title]);
      else out.push({ key: it.key, title: it.title, group: g.group, item: it, path: [] });
    }
    return out;
  }

  /** The NAV entry (and its group) a page sits under, and its place: "Port Management, PoE, Settings". */
  function navOf(page) {
    const at = navLeaves().find((x) => x.key === page);
    if (!at) return null;
    return { group: at.group, item: at.item, path: at.path, label: at.path.concat(at.title).join(', ') };
  }

  // A page name that says little on its own ("Properties") takes its
  // folder's name in a link that opens it: "Open PoE Properties".
  const BARE_PAGE_NAMES = new Set(['Properties', 'Settings', 'Global Settings']);
  /** A page's name for a link to it, away from the section list. */
  function pageName(page) {
    const P = PAGES[page];
    if (!P) return '';
    const at = navOf(page);
    return at && at.path.length && BARE_PAGE_NAMES.has(P.title) ? at.path[at.path.length - 1] + ' ' + P.title : P.title;
  }

  // ---------- the section list ----------

  /**
   * Draw the section list for the open page: groups, entries, and the pages
   * of each open entry. An entry with pages under it only opens and closes
   * (s._railOpen, by its folder path): a tap on it shows its pages and
   * leaves the page on screen alone, so looking through the menu never
   * changes what is open. Folders nest as the switch's menu does (Port
   * Management, PoE, Properties); each folder's pages sit in a group named
   * after it. The folders holding the open page open by themselves when
   * that page is shown.
   */
  function paintRail(s) {
    const rail = s.rail;
    if (!rail) return;
    const page = pageKey(s);
    const keep = rail.scrollTop;
    s._railOpen = s._railOpen || new Set();
    if (s._railPage !== page) {
      const at = navOf(page);
      if (at) at.path.forEach((_, i) => s._railOpen.add(at.path.slice(0, i + 1).join('/')));
      s._railPage = page;
    }
    clear(rail);
    // Page names only, no counts: the tab's colour, the header and the
    // unsaved bar already say the switch's state, once each.
    const item = (key, title, depth) => {
      const b = el('button', 'rail-item' + (depth ? ' sub d' + depth : ''));
      b.type = 'button';
      b.dataset.page = key;
      b.appendChild(el('span', 'rail-title', title));
      if (key === page) b.setAttribute('aria-current', 'true');
      b.addEventListener('click', () => showPage(s, key));
      return b;
    };
    const leavesOf = (kids) => kids.flatMap((k) => (Array.isArray(k) ? [k[0]] : leavesOf(k.kids)));
    const folder = (box, f, path, depth) => {
      const id = path.join('/');
      const open = s._railOpen.has(id);
      const pages = leavesOf(f.kids);
      const parent = el('button', 'rail-item' + (depth ? ' sub d' + depth : '') + (open || pages.includes(page) ? ' open' : ''));
      parent.type = 'button';
      parent.appendChild(el('span', 'rail-title', f.title));
      parent.setAttribute('aria-expanded', open ? 'true' : 'false');
      parent.dataset.folder = id;
      parent.dataset.pages = pages.join(' ');
      parent.addEventListener('click', () => {
        if (open) s._railOpen.delete(id); else s._railOpen.add(id);
        paintRail(s);
        // Keep the keyboard on the entry, and bring its pages into view
        // when they opened below the bottom of the list.
        const again = Array.from(s.rail.querySelectorAll('.rail-item[aria-expanded]')).find((b) => b.dataset.folder === id);
        if (!again) return;
        again.focus({ preventScroll: true });
        const kids = again.nextElementSibling;
        if (kids && kids.classList.contains('rail-kids') && kids.lastElementChild && kids.lastElementChild.scrollIntoView) {
          kids.lastElementChild.scrollIntoView({ block: 'nearest' }); again.scrollIntoView({ block: 'nearest' });
        }
      });
      box.appendChild(parent);
      if (!open) return;
      const list = el('div', 'rail-kids');
      list.setAttribute('role', 'group');
      list.setAttribute('aria-label', f.title);
      for (const k of f.kids) {
        if (Array.isArray(k)) list.appendChild(item(k[0], k[1], depth + 1));
        else folder(list, k, path.concat(k.title), depth + 1);
      }
      box.appendChild(list);
    };
    for (const g of NAV) {
      const sec = el('div', 'rail-group');
      sec.appendChild(el('h2', null, g.group));
      const nav = el('div', 'rail-list');
      for (const it of g.items) {
        if (!it.kids) nav.appendChild(item(it.key, it.title, 0));
        else folder(nav, it, [it.title], 0);
      }
      sec.appendChild(nav);
      rail.appendChild(sec);
    }
    rail.scrollTop = keep;
  }

  // ---------- each page's heading, jump links and fact strip ----------

  /** The heading of a page: its name and Health's own actions. */
  function buildPageHead(s, page) {
    const P = PAGES[page] || PAGES.home;
    const wrap = el('div', 'page-head');
    const head = el('div', 'sec-head');
    head.appendChild(el('h2', null, P.title));
    if (page === 'home') {
      const acts = el('div', 'sec-acts');
      acts.appendChild(headBtn('+ Add a reading', () => openPanelDialog(s), 'Read any SNMP value with the full read and show it on this page'));
      acts.appendChild(headBtn('Arrange this page', () => openArrange(s)));
      head.appendChild(acts);
    }
    wrap.appendChild(head);
    s._jump = el('nav', 'jump');
    s._jump.setAttribute('aria-label', 'On this page');
    wrap.appendChild(s._jump);
    s._strip = el('div', 'strip');
    wrap.appendChild(s._strip);
    return wrap;
  }

  /** Fill the jump links and the fact strip from what the page holds now. */
  function paintPageHead(s, page) {
    if (s._jump && s._jump.isConnected) {
      const cards = Array.from(s.grid.querySelectorAll('.cards > .card:not(.bare)'));
      const sig = cards.map((c) => c.id).join('|');
      if (sig !== s._jumpSig) {
        s._jumpSig = sig;
        clear(s._jump);
        if (cards.length > 2) {
          for (const c of cards) {
            const t = c.querySelector('.panel-title');
            const a = el('a', null, t ? t.textContent : '');
            a.href = '#' + c.id;
            a.addEventListener('click', (e) => {
              e.preventDefault();
              const calm = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
              c.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'start' });
            });
            s._jump.appendChild(a);
          }
        }
        s._jump.hidden = cards.length <= 2;
      }
    }
    if (s._strip && s._strip.isConnected) {
      let cells = [];
      try { cells = pageStrip(s, page).filter((c) => c && c[1] != null && c[1] !== ''); } catch (e) { cells = []; }
      clear(s._strip);
      for (const [k, v, small, cls] of cells) {
        const d = el('div', cls || null);
        d.appendChild(el('span', null, k));
        d.appendChild(el('b', null, String(v)));
        if (small) d.appendChild(el('small', null, small));
        s._strip.appendChild(d);
      }
      s._strip.hidden = !cells.length;
    }
  }

  /** A count and what it counts: "3 VLANs", "1 port". */
  /** Up-time from sysUpTime's hundredths of a second, as "27 days 16 h". */
  function upWords(ticks) {
    const sec = Math.floor(Number(ticks) / 100);
    if (!Number.isFinite(sec) || sec < 0) return null;
    const d = Math.floor(sec / 86400), h = Math.floor((sec % 86400) / 3600), m = Math.floor((sec % 3600) / 60);
    if (d) return d + (d === 1 ? ' day ' : ' days ') + h + ' h';
    if (h) return h + ' h ' + m + ' min';
    return m + ' min';
  }
  /** Up-time as [number, unit] in its largest whole unit: ['12', 'days'], ['5', 'h'], ['40', 'min']. */
  function uptimeNumber(ticks) {
    const sec = Math.floor(Number(ticks) / 100);
    if (ticks == null || !Number.isFinite(sec) || sec < 0) return null;
    const d = Math.floor(sec / 86400), h = Math.floor(sec / 3600);
    if (d) return [String(d), d === 1 ? 'day' : 'days'];
    if (h) return [String(h), 'h'];
    return [String(Math.floor(sec / 60)), 'min'];
  }
  function uptimeTicks(s) {
    const c = s.health && s.health.scalars && s.health.scalars.sysUpTime;
    const fromCollect = c ? Number(c.value) : NaN;
    return Number.isFinite(s.probeUptime) ? s.probeUptime : (Number.isFinite(fromCollect) ? fromCollect : null);
  }

  /**
   * The facts at the top of a page: three short readings that say how the
   * thing stands before you read the cards. Read-only: every setting is in
   * its card. A fact the switch has not reported is left out.
   */
  function pageStrip(s, page) {
    const h = s.health;
    if (!h) return [];
    const sm = h.summary || {};
    const sc = (k) => (h.scalars && h.scalars[k] ? h.scalars[k] : null);
    const num = (k) => { const c = sc(k); const n = c ? Number(c.value) : NaN; return Number.isFinite(n) ? n : null; };
    // Only pages that watch something keep a strip. A settings page shows
    // each setting in its card, so a strip there only said it twice (and
    // could disagree with the card under it); the unsaved state and the
    // up-time are in the bar and the plate on every page.
    switch (page) {
      case 'lldpnbr': case 'cdpnbr': return [['Neighbors', String(sm.neighbourCount || 0), [sm.cdpCount ? sm.cdpCount + ' by CDP' : '', sm.lldpCount ? sm.lldpCount + ' by LLDP' : ''].filter(Boolean).join(', ') || 'By CDP and LLDP'],
        ['MAC addresses learned', String(sm.macCount || 0), 'In the forwarding table']];
      case 'stp': return [['Ports forwarding', sm.stpPorts ? (sm.stpForwarding || 0) + ' of ' + sm.stpPorts : null, sm.stpBlocked ? sm.stpBlocked + ' blocked' : 'None blocked'],
        ['Topology changes', sm.stpTopologyChanges != null ? groupNum(sm.stpTopologyChanges) + ' since boot' : null, null]];
      case 'who': return [['Signed in to the switch', String(sm.mgmtSessionCount || 0), 'SSH, Telnet and web'],
        ['802.1X devices', String(sm.dot1xHostCount || 0), sm.dot1xLockedCount ? sm.dot1xLockedCount + ' locked out' : 'None locked out']];
      case 'cfghist': {
        const v = (s.cfgHist && s.cfgHist.versions) || null;
        return [['Versions kept', v ? String(v.length) : null, 'A version is kept when the configuration changes'],
          ['Newest', v && v.length ? dateTimeOf(v[0].at) : null, null]];
      }
      case 'flash': {
        const free = num('rlFileFreeSizeOfFlash'), total = num('rlFileTotalSizeOfFlash');
        return [['Flash free', sm.flashFreePct != null ? Math.round(sm.flashFreePct) + '%' : null, total ? fmtBytes(free) + ' of ' + fmtBytes(total) : null]];
      }
    }
    return [];
  }

  /**
   * A panel that sits on several pages shows on each only what that page
   * is for (BUILTIN `pages`): its parts (paintParts) and the sub-headings
   * inside them, and none of the setting rows it names in hideRows.
   * Run after every paint and reconcile, so a refresh never brings back
   * what the page leaves out.
   */
  function applyPageFilter(s, p) {
    const spec = p && p.kind === 'builtin' ? pageSpecOf(s, p.key) : null;
    if (!spec || !p._body) return;
    // A sub-heading (subHead) or a section title (.section-title) starts a
    // section; its name is the heading's own text.
    const isHead = (c) => c.classList.contains('sub-head') || c.classList.contains('section-title');
    const titleOf = (node) => {
      if (node.classList.contains('section-title')) return node.firstChild ? String(node.firstChild.textContent).trim() : '';
      const t = node.querySelector('.sub-title strong'); return t ? t.textContent.trim() : '';
    };
    const filterSections = (box, keep) => {
      // A card with no section yet (waiting, or an error) shows what it says.
      if (!Array.from(box.children).some(isHead)) { for (const c of Array.from(box.children)) c.hidden = false; return; }
      let cur = '';
      for (const c of Array.from(box.children)) {
        if (isHead(c)) cur = titleOf(c);
        const show = keep === true ? !(spec.hide || []).includes(cur) : keep.includes(cur);
        c.hidden = !show;
      }
      // One section left, named as the card: its heading would repeat the
      // card's title ("Jumbo frames" over "Jumbo frames").
      // A heading that also carries a sentence or buttons keeps those and
      // loses only its title.
      const heads = Array.from(box.children).filter((c) => isHead(c) && !c.hidden);
      for (const h of heads) { const t = h.querySelector(':scope > .sub-title'); if (t) t.hidden = false; }
      const title = String(cardTitle(s, p) || '').trim().toLowerCase();
      if (heads.length === 1 && titleOf(heads[0]).toLowerCase() === title) {
        const h = heads[0], t = h.querySelector(':scope > .sub-title');
        if (t && h.querySelector(':scope > .sub-desc, :scope > .sub-acts')) t.hidden = true;
        else h.hidden = true;
      }
    };
    if (spec.parts) {
      let cur = null;
      for (const c of Array.from(p._body.children)) {
        if (c.classList.contains('part-title')) { cur = c.textContent.trim(); c.hidden = true; continue; }
        const keep = spec.parts[cur];
        c.hidden = !keep;
        if (keep) filterSections(c, keep);
      }
    } else if (spec.sections) filterSections(p._body, spec.sections);
    else if (spec.hide) filterSections(p._body, true);
    if (spec.hideRows) for (const tr of p._body.querySelectorAll('tr')) { if (spec.hideRows.includes(String(tr._ktKey))) tr.hidden = true; }
    // A page whose part the switch is not showing now (QoS Advanced Mode
    // while the mode is Basic) says why, rather than standing empty.
    const was = p._body.querySelector(':scope > .page-empty');
    if (was) was.remove();
    if (spec.empty && p._body.children.length && Array.from(p._body.children).every((c) => c.hidden)) {
      p._body.appendChild(el('div', 'card-sub page-empty', spec.empty));
    }
  }

  // ---------- the pages' own cards ----------

  /** Built-in cards drawn here rather than in paintBuiltin's switch. */
  function paintPagePart(s, key, body, p) {
    switch (key) {
      case 'metrics': paintPulse(s, body); return true;
      case 'checks': paintChecks(s, body, p); return true;
      case 'recent': paintRecentEvents(s, body, p); return true;
      case 'stpports': case 'qosports': case 'trustports': case 'dot1xports': paintFeatureCard(s, body, p); return true;
      case 'cfgfiles': paintCfgFiles(s, body, p); return true;
      case 'backup': paintBackup(s, body, p); return true;
      case 'ping': paintPing(s, body, p); return true;
      case 'swping': paintSwitchPing(s, body); return true;
      case 'traceroute': paintTraceroute(s, body); return true;
    }
    return false;
  }

  /** The pages that are not cards in the grid: the command line and the connection. */
  function paintOwnPage(s, page) {
    if (s.renderedIds && s.renderedIds[0] === page) return;
    s.renderedIds = [page];
    clear(s.grid);
    s.grid.appendChild(buildPageHead(s, page));
    if (page === 'cli') {
      const cards = el('div', 'cards');
      const card = el('section', 'panel card');
      const head = el('div', 'panel-head');
      head.appendChild(el('h3', 'panel-title', 'Terminal'));
      card.appendChild(head);
      const body = el('div', 'panel-body');
      const ready = hasSsh(s) || hasConsole(s);
      body.appendChild(el('p', 'lead', ready
        ? 'The terminal opens over this page. Close it to come back here; the session stays open until you disconnect.'
        : 'The command line needs an SSH sign-in or a console cable, and this switch has neither set up yet. Add one on the App Settings page and the terminal opens as soon as you save it.'));
      const go = el('button', 'btn primary', ready ? 'Open the command line' : 'Set up SSH or the console');
      go.type = 'button';
      go.addEventListener('click', () => {
        if (ready) { openCli(s); return; }
        showPage(s, 'connection');
        openCli(s);   // now off the Command line page: keeps the request and points at the two cards
      });
      body.appendChild(go);
      card.appendChild(body);
      cards.appendChild(card);
      s.grid.appendChild(cards);
    }
    paintPageHead(s, page);
  }

  // ---------- Health: the six 30-second readings ----------

  /** A little line of the last readings, for a reading's corner. */
  function sparkSvg(values, w, hgt) {
    const svgNs = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(svgNs, 'svg');
    svg.setAttribute('width', w); svg.setAttribute('height', hgt);
    svg.setAttribute('viewBox', '0 0 ' + w + ' ' + hgt);
    svg.setAttribute('class', 'spark');
    svg.setAttribute('aria-hidden', 'true');
    const v = values.filter(Number.isFinite);
    if (v.length < 2) return svg;
    const max = Math.max.apply(null, v.concat([1])), min = Math.min.apply(null, v.concat([0]));
    const pts = v.map((x, i) => [(i * (w - 4) / (v.length - 1) + 2).toFixed(1), (hgt - 3 - (x - min) / ((max - min) || 1) * (hgt - 6)).toFixed(1)]);
    const path = document.createElementNS(svgNs, 'path');
    path.setAttribute('d', 'M' + pts.map((q) => q.join(',')).join('L'));
    path.setAttribute('fill', 'none'); path.setAttribute('stroke', 'currentColor'); path.setAttribute('stroke-width', '1.5');
    svg.appendChild(path);
    const dot = document.createElementNS(svgNs, 'circle');
    dot.setAttribute('cx', pts[pts.length - 1][0]); dot.setAttribute('cy', pts[pts.length - 1][1]);
    dot.setAttribute('r', '2.2'); dot.setAttribute('fill', 'currentColor');
    svg.appendChild(dot);
    return svg;
  }

  /** What the six readings say now: [key, label, value, unit, line, level, graph]. */
  function pulseReadings(s) {
    const h = s.health;
    const t = h ? healthTiles(s, h) : {};
    const last = (k) => (s.history || []).slice(-20).map((x) => x[k]);
    const unsaved = !!h && switchSaysUnsaved(s);
    const up = uptimeTicks(s);
    const out = [];
    // A number taken out of both presets is not read (checks.js).
    const off = (id) => checkPlace(id) === 'off';
    // Only when the switch stops answering: while it answers, the page itself
    // says so, and a tile reading "Yes" every time tells nothing.
    // (quiet: the Checks card still judges it; the strip leaves it out.)
    out.push({ key: 'reach', label: 'Answering', value: s.reachable === false ? 'No' : 'Yes', unit: '',
      line: s.reachable === false ? 'Not answering' : 'Answering', level: s.reachable === false ? 'crit' : '', quiet: s.reachable !== false });
    if (off('cpu')) out.push({ key: 'cpu', label: 'CPU', value: '—', line: 'Not checked' });
    else if (t.cpu) out.push({ key: 'cpu', label: 'CPU', value: String(latestOf(s.history, 'cpu') ?? t.cpu.pct), unit: '%', line: t.cpu.note,
      level: t.cpu.level === 'good' ? '' : t.cpu.level, graph: 'cpu', spark: last('cpu') });
    else out.push({ key: 'cpu', label: 'CPU', value: '—', line: 'Not reported' });
    if (off('poe')) out.push({ key: 'poe', label: 'PoE power', value: '—', line: 'Not checked' });
    else if (t.poe) out.push({ key: 'poe', label: 'PoE power', value: String(Math.round(t.poe.used)), unit: 'W',
      line: 'of ' + t.poe.budget + ' W' + (t.poe.faults.length ? ', fault on port ' + t.poe.faults.join(', ') : ''),
      level: t.poe.level === 'good' ? '' : t.poe.level, graph: 'poeW', spark: last('poeW') });
    else out.push({ key: 'poe', label: 'PoE power', value: 'None', line: 'This switch gives no power' });
    if (off('pps')) out.push({ key: 'pps', label: 'CPU input rate', value: '—', line: 'Not checked' });
    else if (t.pps) out.push({ key: 'pps', label: 'CPU input rate', value: groupNum(t.pps.now), unit: 'pps', line: t.pps.note,
      level: t.pps.level === 'good' ? '' : t.pps.level, graph: 'cpuPps', spark: last('cpuPps') });
    else out.push({ key: 'pps', label: 'CPU input rate', value: '—', line: 'Not reported' });
    out.push({ key: 'saved', label: 'Configuration', value: h ? (unsaved ? 'Unsaved' : 'Saved') : '—',
      line: unsaved ? 'Running differs from startup' : 'Running matches startup', level: '', go: 'config' });
    // A restart in the last day, in its largest whole unit. Otherwise the
    // header's "Up for" says it, and a second tile would only repeat it.
    // Information only, so it opens nothing.
    const fresh = up != null && up < 24 * 3600 * 100;
    const upNum = uptimeNumber(up);
    out.push({ key: 'uptime', label: 'Uptime', value: upNum ? upNum[0] : '—', unit: upNum ? upNum[1] : '',
      line: up == null ? 'Up-time not reported' : (fresh ? 'Restarted ' + upWords(up) + ' ago' : 'Up ' + upWords(up)),
      level: '', quiet: !fresh });
    return out;
  }

  function paintPulse(s, body) {
    if (!body) return;
    const readings = pulseReadings(s).filter((r) => !r.quiet);
    const sig = JSON.stringify(readings.map((r) => [r.value, r.unit, r.line, r.level, (r.spark || []).join(',')]));
    if (body._pulseSig === sig && body.firstChild) return;
    const changed = body._pulseSig ? JSON.parse(body._pulseSig) : null;
    body._pulseSig = sig;
    clear(body);
    const wrap = el('div', 'pulse');
    wrap.style.setProperty('--n', String(readings.length || 1));
    wrap.setAttribute('role', 'group');
    wrap.setAttribute('aria-label', 'Checked every 30 seconds');
    readings.forEach((r, i) => {
      const clickable = !!(r.graph || r.go);
      const b = el(clickable ? 'button' : 'div', 'reading' + (r.level ? ' ' + r.level : ''));
      if (clickable) {
        b.type = 'button';
        b.title = r.graph ? 'Open ' + r.label.toLowerCase() + ' over time' : 'Open ' + pageName(r.go);
        b.addEventListener('click', () => (r.graph ? openGraph(s, r.graph) : showPage(s, r.go)));
      }
      const k = el('div', 'k');
      if (r.key === 'reach') k.appendChild(el('span', 'led' + (r.level ? ' ' + r.level : '')));
      k.appendChild(document.createTextNode(r.label));
      b.appendChild(k);
      const v = el('div', 'v', r.value);
      if (r.unit) v.appendChild(el('small', null, r.unit));
      if (r.spark) v.appendChild(sparkSvg(r.spark, 60, 22));
      b.appendChild(v);
      b.appendChild(el('div', 's', r.line));
      // A reading that changed since the last paint flashes once.
      if (changed && changed[i] && changed[i][0] !== r.value) b.classList.add('tick');
      wrap.appendChild(b);
    });
    body.appendChild(wrap);
  }

  // ---------- Health: every check, with its rule and its reading ----------

  /**
   * The checks and the preset each runs in: every 30 seconds ('fast'), with
   * the full read ('full') or not at all ('off'). The server owns the list
   * and the choice (checks.js, /api/checks) and its collector runs them that
   * way; the page reads them once at start and after every change, and tags
   * nothing itself: a finding arrives with its check (`alert.check`).
   */
  // `var`, not `let`: start-up (24-init.js, an earlier file) can paint
  // Health before this file's top level has run, and a `let` is not readable
  // until then. They start undefined (not read yet), and carry no
  // initialiser, so that top level does not undo a read start-up began.
  var healthChecks;
  var healthChecksLoading;
  function loadHealthChecks() {
    if (healthChecksLoading) return healthChecksLoading;
    healthChecksLoading = getJson('/api/checks')
      .then((b) => setHealthChecks(b.checks))
      .catch((e) => appLog('warn', 'Could not read the Health checks', { message: e.message }))
      .finally(() => { healthChecksLoading = null; });
    return healthChecksLoading;
  }
  /** Take the server's list and repaint what shows it, on every open switch. */
  function setHealthChecks(list) {
    if (!Array.isArray(list)) return;
    healthChecks = list;
    for (const s of switches.values()) {
      // The state word in the tab, header and section list counts the checks.
      paintSwitchHeader(s); paintRail(s);
      for (const p of s.panels || []) {
        if (p.kind === 'builtin' && p._body && (p.key === 'checks' || p.key === 'metrics')) repaintPanel(s, p.key);
      }
    }
  }
  // Read at start, so the readings know a number taken out of both presets
  // even when the Checks card is hidden.
  loadHealthChecks();

  /** The preset check `id` runs in, or null before the list is read. */
  function checkPlace(id) {
    const c = healthChecks && healthChecks.find((x) => x.id === id);
    return c ? c.place : null;
  }

  /** The full read's cadence in words: "every 5 minutes". */
  function fullReadWords(s) {
    const sec = s.interval || DEFAULT_INTERVAL;
    const min = Math.round(sec / 60);
    return 'every ' + (min >= 1 ? nOf(min, 'minute') : sec + ' seconds');
  }

  /**
   * Every check as the Health page judges it now: { id, label, rule, value,
   * level, place }, in the order the card lists them, then anything the
   * switch flagged that no check owns. One list, so the Checks card, its
   * "need a look" count and the switch's state word in the tab and header
   * (stateWords, 33-shell.js) always count the same things. Null before the
   * list of checks is read.
   */
  function checkRows(s) {
    if (!healthChecks) return null;
    const h = s.health;
    const t = h ? healthTiles(s, h) : {};
    const sm = (h && h.summary) || {};
    const alerts = liveAlerts(s).filter((a) => a.severity !== 'ok');
    const up = uptimeTicks(s);
    const lvl = (sev) => (sev === 'critical' ? 'crit' : (sev === 'warning' || sev === 'info' ? 'warn' : ''));
    // What each check reads now: the probe's numbers as the readings show
    // them, a finding check's worst finding or what it found when it passes.
    const R = {};
    for (const r of pulseReadings(s)) R[r.key] = r;
    const withUnit = (r) => r.value + (r.unit ? (r.key === 'cpu' ? '' : ' ') + r.unit : '');
    const passing = {
      led: String(cellValue(h && h.scalars && h.scalars.rlEnvSystemLed) || '').replace(/\(\d+\)/, '') || 'Not amber',
      poeFaults: t.poe ? 'None' : 'No PoE',
      poeBudget: sm.poeBudgetW ? Math.round(((sm.poeUsedW || 0) / sm.poeBudgetW) * 100) + '%' : 'No PoE',
      cpu5: h && h.scalars && h.scalars.rlCpuUtilDuringLast5Minutes ? cellValue(h.scalars.rlCpuUtilDuringLast5Minutes) + '%' : 'OK',
      temp: sm.maxTempC != null ? sm.maxTempC + ' °C' : 'Not reported',
      psu: h ? nOf((h.psus || []).length, 'supply', 'supplies') + ' normal' : null,
      fans: h ? nOf((h.fans || []).length, 'fan') + ' normal' : null,
      flash: sm.flashFreePct != null ? Math.round(sm.flashFreePct) + '%' : 'Not reported',
      stp: sm.stpPorts ? 'Stable' : 'Not running',
      dot1x: 'None',
      portErrors: 'None growing'
    };
    const reading = (c) => {
      switch (c.id) {
        case 'reach': return [withUnit(R.reach), R.reach.level];
        case 'restart': return [up == null ? 'Not reported' : upWords(up), R.uptime.level];
        case 'cpu': return [withUnit(R.cpu), R.cpu.level];
        case 'poe': return [t.poe ? Math.round(t.poe.used) + ' W of ' + t.poe.budget + ' W' : 'No PoE', R.poe.level];
        case 'pps': return [withUnit(R.pps), R.pps.level];
        case 'saved': return [R.saved.value, R.saved.level];
        case 'clock': return t.clock ? [t.clock.word + (t.clock.note ? ', ' + t.clock.note : ''), t.clock.level === 'good' ? '' : t.clock.level] : ['Not reported', ''];
        default: {
          const mine = alerts.filter((a) => a.check === c.id);
          const worst = mine.find((a) => a.severity === 'critical') || mine[0];
          return worst ? [worst.message.replace(/\.$/, ''), lvl(worst.severity)] : [passing[c.id], ''];
        }
      }
    };
    const out = [];
    for (const place of ['fast', 'full']) {
      for (const c of healthChecks.filter((x) => x.place === place)) {
        const [value, level] = reading(c);
        // Uptime under a day says when the switch restarted, not a rule it broke.
        const note = c.id === 'restart' && level && up != null ? 'The switch restarted ' + upWords(up) + ' ago' : null;
        out.push({ id: c.id, label: c.label, rule: c.id === 'cpu' && t.cpu ? t.cpu.note : c.rule, note, value, level, place });
      }
    }
    // Anything the switch flagged that no check owns still shows.
    for (const a of alerts) {
      if (a.check || String(a.area).toLowerCase() === 'config') continue;
      out.push({ id: null, label: a.area, rule: 'Reported by the full read', value: a.message.replace(/\.$/, ''), level: lvl(a.severity), place: 'full' });
    }
    return out;
  }

  // The checks the six readings at the top of Health already show, with
  // their state and a click through to the page that fixes them. The card
  // leaves them out, so each one is said once on the page.
  const READING_CHECKS = { reach: 1, restart: 1, cpu: 1, poe: 1, pps: 1, saved: 1 };

  function paintChecks(s, body, p) {
    clear(body);
    const all = checkRows(s);
    if (!all) {
      body.appendChild(el('div', 'card-sub', 'Reading the checks…'));
      loadHealthChecks();
      return;
    }
    const rows = all.filter((r) => !READING_CHECKS[r.id]);
    const need = rows.filter((r) => r.level).length;
    // "Need a look" filters the card to the rows that do; it is the default
    // view when anything does, so the reason for a warning is the first thing
    // in the card.
    if (s.checksShowAll == null) s.checksShowAll = false;
    const showAll = s.checksShowAll || !need;
    const list = el('div', 'checks');
    for (const r of rows) {
      if (!showAll && !r.level) continue;
      const d = el('div', 'check' + (r.level ? ' ' + r.level : ''));
      d.appendChild(el('span', 'm'));
      const mid = el('div');
      mid.appendChild(el('b', null, r.label));
      // The rule says what passing looks like; beside a reading that fails
      // it, it says so, rather than reading like the state.
      mid.appendChild(el('div', 'd', r.note || (r.level ? 'Expected: ' + r.rule.charAt(0).toLowerCase() + r.rule.slice(1) : r.rule)));
      d.appendChild(mid);
      d.appendChild(el('span', 'r', r.value == null ? '—' : String(r.value)));
      const fix = checkFixPage(r);
      if (fix && r.level) {
        const go = el('button', 'link-btn check-go', 'Open ' + pageName(fix));
        go.type = 'button';
        go.addEventListener('click', () => showPage(s, fix));
        mid.appendChild(go);
      }
      list.appendChild(d);
    }
    if (list.childNodes.length) body.appendChild(list);
    const off = healthChecks.filter((x) => x.place === 'off');
    if (off.length) body.appendChild(el('div', 'card-sub', 'Not checked: ' + off.map((c) => c.label).join(', ') + '.'));
    if (p) {
      const acts = [];
      if (need) {
        acts.push(el('span', 'head-meta', nOf(need, 'needs a look', 'need a look')));
        acts.push(headBtn(showAll ? 'Show only those' : 'Show every check', () => { s.checksShowAll = !showAll; paintChecks(s, body, p); }));
      } else acts.push(el('span', 'head-meta', 'All passing'));
      acts.push(headBtn('Edit checks', () => openEditChecks(s)));
      setHeadActions(p, acts);
    }
  }

  /** The page where what a check found is changed, or null. */
  function checkFixPage(r) {
    return ({ saved: 'config', clock: 'system', led: 'activity', poeFaults: 'poeset', poeBudget: 'poe', stp: 'stp', dot1x: 'who',
      portErrors: 'ports', flash: 'flash' })[r.id] || null;
  }

  /**
   * Add and remove the checks in each preset. A change is saved on the
   * server at once (POST /api/checks) and applies to every switch from its
   * next 30-second tick.
   */
  function openEditChecks(s) {
    openTabbedPopout(s, 'Edit checks', [{ label: 'Checks', fill: (pane) => {
      pane.appendChild(el('p', 'lead', 'Choose which checks run every 30 seconds and which with the full read. ' +
        'A check you remove from both is not read and raises nothing. This applies to every switch.'));
      const list = el('div', 'arrange');
      pane.appendChild(list);
      const save = (btn, payload, failLabel) => runButtonAction(btn, {
        failLabel,
        run: () => apiPost('/api/checks', payload),
        settle: (res) => { setHealthChecks(res.body.checks); paint(); }
      });
      const move = (c, place, label) => {
        const b = actBtn(label, () => save(b, { places: { [c.id]: place } }, label + ': ' + c.label));
        return b;
      };
      const where = { fast: 'Every 30 seconds', full: 'With the full read, ' + fullReadWords(s), off: 'Not checked' };
      const paint = () => {
        clear(list);
        for (const place of ['fast', 'full', 'off']) {
          const mine = (healthChecks || []).filter((c) => c.place === place);
          if (place === 'off' && !mine.length) continue;
          list.appendChild(subHead(where[place], nOf(mine.length, 'check')).node);
          for (const c of mine) {
            const r = el('div', 'arrange-row');
            r.appendChild(el('div', 'arrange-name', c.label));
            const acts = [];
            if (c.fixed) acts.push(el('span', 'pill idle', 'Always'));
            if (!c.fixed && place !== 'fast') acts.push(move(c, 'fast', place === 'off' ? 'Add to 30 seconds' : 'Move to 30 seconds'));
            if (!c.fixed && place !== 'full') acts.push(move(c, 'full', place === 'off' ? 'Add to full read' : 'Move to full read'));
            if (!c.fixed && !c.required && place !== 'off') acts.push(move(c, 'off', 'Remove'));
            r.appendChild(actGroup(acts));
            list.appendChild(r);
          }
        }
      };
      paint();
      if (!healthChecks) loadHealthChecks().then(paint);
      const reset = el('button', 'btn danger', 'Put back the usual checks');
      reset.type = 'button';
      withConfirm(reset, (e) => save(e.currentTarget, { reset: true }, 'Put back the usual checks'),
        { danger: true, confirmText: 'Tap again to put them back', explain: 'Every check goes back to its usual preset.' });
      const foot = el('div', 'pd-foot');
      foot.appendChild(reset);
      pane.appendChild(foot);
    } }], []);
  }

  // ---------- Health: Arrange this page ----------

  /** Reorder and hide Health's cards, or put them back as they were. */
  function openArrange(s) {
    const pop = openTabbedPopout(s, 'Arrange this page', [{ label: 'Cards', fill: (pane) => {
      const list = el('div', 'arrange');
      pane.appendChild(el('p', 'lead', 'Show or hide each card on Health, and move it up or down. Settings pages keep a fixed order.'));
      pane.appendChild(list);
      const mine = () => s.panels.filter((p) => panelOnPage(p, 'home') && !(builtinDef(p.key) || {}).bare);
      const changed = () => { s.renderedIds = null; saveLayout(s); renderSwitch(s); paint(); };
      const move = (p, by) => {
        const cards = mine();
        const i = cards.indexOf(p), j = i + by;
        if (j < 0 || j >= cards.length) return;
        const a = s.panels.indexOf(cards[i]), b = s.panels.indexOf(cards[j]);
        s.panels[a] = cards[j]; s.panels[b] = cards[i];
        changed();
      };
      const paint = () => {
        clear(list);
        const cards = mine();
        cards.forEach((p, i) => {
          const r = el('div', 'arrange-row');
          const lab = el('label', 'check-label');
          const box = el('input'); box.type = 'checkbox'; box.checked = !p.hidden;
          box.addEventListener('change', () => { p.hidden = !box.checked; changed(); });
          lab.appendChild(box);
          lab.appendChild(el('span', null, p.title + (p.kind === 'oid' ? ' (added by you)' : '')));
          r.appendChild(lab);
          const up = el('button', 'ibtn', '↑'); up.type = 'button'; up.disabled = i === 0;
          up.setAttribute('aria-label', 'Move ' + p.title + ' up'); up.addEventListener('click', () => move(p, -1));
          const dn = el('button', 'ibtn', '↓'); dn.type = 'button'; dn.disabled = i === cards.length - 1;
          dn.setAttribute('aria-label', 'Move ' + p.title + ' down'); dn.addEventListener('click', () => move(p, 1));
          r.appendChild(up); r.appendChild(dn);
          list.appendChild(r);
        });
      };
      paint();
      const reset = el('button', 'btn danger', 'Reset this page');
      reset.type = 'button';
      withConfirm(reset, () => { resetLayout(s); if (pop) pop.close(); }, { danger: true, confirmText: 'Tap again to reset this page', explain: 'Readings you added are removed.' });
      const foot = el('div', 'pd-foot');
      foot.appendChild(reset);
      pane.appendChild(foot);
    } }], []);
  }

  // ---------- Ports cards in each category ----------

  // A category's Ports card: the ports using the feature (or all of them),
  // and "+ Change ports", which opens the front panel to pick any port and
  // the same change form as Ports > Every port (buildBulkForm). `lags`:
  // the switch's own page for it offers a LAG as well as a port, so the
  // port channels are listed and picked too.
  const FEATURE_CARDS = {
    stpports: { view: 'stp', lags: true, form: 'stp', has: 'With a link', inUse: (x) => x.st.up, add: 'Change ports', verb: 'Change',
      title: 'Change spanning tree on ports', lead: 'The tree as each port sees it. Change edge port, root guard, BPDU guard or BPDU handling, or turn STP off, on any port.',
      risky: 'faces another switch. Turning spanning tree off or BPDU guard on there can cut this app off.' },
    qosports: { view: 'qos', form: 'qos', lags: true, has: 'Changed from default', inUse: (x) => !!(x.qos && (x.qos.trust === false || x.qos.rateLimit || (x.qos.shaper && x.qos.shaper.on))),
      add: 'Change ports', verb: 'Change', title: 'Change QoS on ports', lead: 'Ports whose trust or rate limits differ from the switch default. Every port trusts the marks unless it is turned off here.' },
    trustports: { view: 'security', form: 'trust', lags: true, has: 'Trusted', inUse: (x) => !!(x.trust && (x.trust.dhcp || x.trust.arp)), add: 'Trust ports', verb: 'Change',
      title: 'Trust ports for DHCP and ARP', lead: 'Trust the ports toward your DHCP server and your other switches. Untrusted ports have their DHCP and ARP checked.',
      cols: ['DHCP', 'ARP', 'Plugged in'],
      cells: (s, x) => [!x.trust ? { v: 'Reading…' } : { v: x.trust.dhcp ? 'Trusted' : 'Not trusted' }, !x.trust ? { v: 'Reading…' } : { v: x.trust.arp ? 'Trusted' : 'Not trusted' }, { v: pluggedWords(x) }] },
    dot1xports: { view: 'security', form: 'dot1x', has: 'Asking', inUse: (x) => /^auto$/i.test(String((x.detail.dot1x || {}).control || '')), add: 'Add ports', verb: 'Change',
      title: 'Make ports ask devices to sign in', lead: 'Only these ports check devices with 802.1X. Every other port lets devices straight in.',
      cols: ['802.1X', 'Plugged in'],
      cells: (s, x) => { const d1 = x.detail.dot1x || {}; return [{ v: (d1.control ? (D1X_CONTROL_WORDS[d1.control] || sentenceCase(d1.control)) : '—') + (d1.status ? ', ' + String(d1.status).toLowerCase() : '') }, { v: pluggedWords(x) }]; },
      risky: 'faces another switch. If it cannot sign in, that link stops, and with it this app’s connection.' }
  };

  function paintFeatureCard(s, body, p) {
    const cfg = FEATURE_CARDS[p.key];
    if (!s._ktReconcile) clear(body);
    const h = s.health;
    if (!cfg || !h || !(h.interfaces || []).length) return;
    const view = EP_VIEWS.find((v) => v.key === cfg.view) || EP_VIEWS[0];
    if (!s._ktReconcile && s.target) for (const k of view.readers) panelEnsure(s, k);
    const E = epPorts(s);
    const ready = view.readers.every((k) => E.ready[k]);
    s._fcAll = s._fcAll || {};
    const all = !!s._fcAll[p.key];
    const every = cfg.lags ? E.list.concat(E.lags) : E.list;
    const using = ready ? every.filter(cfg.inUse) : [];
    const rows = all ? every : using;
    const shape = [ready ? 1 : 0, all ? 1 : 0, using.length, rows.length ? 1 : 0].join(':');
    if (s._ktReconcile && p._fcShape !== shape) { s._ktStructural = true; return; }
    p._fcShape = shape;
    if (!s._ktReconcile) {
      const seg = el('div', 'seg');
      [cfg.has + (ready ? ' (' + using.length + ')' : ''), cfg.lags ? 'All ports and LAGs' : 'All ports'].forEach((t, i) => {
        const b = el('button', null, t);
        b.type = 'button';
        b.setAttribute('aria-pressed', String(all === (i === 1)));
        b.addEventListener('click', () => { if (s._fcAll[p.key] !== (i === 1)) { s._fcAll[p.key] = i === 1; repaintPanel(s, p.key); } });
        seg.appendChild(b);
      });
      const add = headBtn('+ ' + cfg.add, () => openPortPicker(s, cfg));
      add.classList.add('primary');
      add.disabled = !s.target;
      setHeadActions(p, [seg, add]);
      if (cfg.lead) body.appendChild(el('p', 'lead', cfg.lead));
    }
    if (!ready) { if (!s._ktReconcile) body.appendChild(el('div', 'card-sub', 'Reading the ports’ settings…')); return; }
    if (!rows.length) {
      if (!s._ktReconcile) {
        const e = el('div', 'empty');
        e.appendChild(document.createTextNode((cfg.lags ? 'No port or LAG is ' : 'No port is ') + cfg.has.toLowerCase() + ' yet. '));
        const b = el('button', 'btn small primary', '+ ' + cfg.add);
        b.type = 'button';
        b.disabled = !s.target;
        b.addEventListener('click', () => openPortPicker(s, cfg));
        e.appendChild(b);
        body.appendChild(e);
      }
      return;
    }
    const cols = cfg.cols || epColumns(cfg.view);
    mountInto(body, s, p, 'fc:' + p.key, [cfg.lags ? 'Interface' : 'Port'].concat(cols, s.target ? [''] : []), rows.map((x) => {
      const cells = [{ v: x.name, click: { open: () => openPortDetail(s, x.detail, { focus: cfg.form }) }, tag: x.lag ? 'In ' + x.lag : undefined }]
        .concat(cfg.cells ? cfg.cells(s, x) : epCells(s, cfg.view, x));
      if (s.target) cells.push({ cellNode: actGroup([actBtn(cfg.inUse(x) ? 'Edit' : cfg.verb, () => openPortPicker(s, cfg, [x.ifx]), '', cfg.title + ': ' + x.name)]), sig: cfg.inUse(x) ? 'e' : 'a' });
      return { key: 'p:' + x.ifx, cells };
    }));
  }

  /**
   * The front-panel picker: every port drawn as it sits on the switch,
   * outlined when it already uses the feature. Pick any ports, then set
   * them with the change form below, which follows the picked ports.
   */
  function openPortPicker(s, cfg, pre) {
    const view = EP_VIEWS.find((v) => v.key === cfg.view) || EP_VIEWS[0];
    if (s.target) for (const k of view.readers) panelEnsure(s, k);
    const picked = new Set((pre || []).map(String));
    openTabbedPopout(s, cfg.title, [{ label: cfg.title, fill: (pane, close) => {
      const E = epPorts(s);
      // The port channels go in a row of their own under the front panel.
      const lags = cfg.lags ? E.lags : [];
      const pool = E.list.concat(lags);
      pane.appendChild(el('div', 'step', lags.length ? '1. Pick the ports and LAGs' : '1. Pick the ports'));
      const legend = el('div', 'pick-legend');
      for (const [cls, t] of [['has', cfg.has], ['on', 'Picked'], ['up', 'Link up']]) {
        const sp = el('span');
        sp.appendChild(el('i', 'lg-' + cls));
        sp.appendChild(document.createTextNode(t));
        legend.appendChild(sp);
      }
      pane.appendChild(legend);
      const face = el('div', 'fp-face ep-face pickgrid');
      const btns = new Map();
      const pickBtn = (x, label) => {
        const has = cfg.inUse(x);
        const b = el('button', 'fp-port ep-pick' + (x.st.fault ? ' st-fault' : (x.st.cls === 'shut' ? ' st-shut' : (x.st.up ? ' st-up' : ''))) + (has ? ' has' : ''), label);
        b.type = 'button';
        b.title = x.name + ', ' + x.st.word + (has ? ', ' + cfg.has.toLowerCase() : '');
        b.setAttribute('aria-label', x.name);
        b.addEventListener('click', () => { const k = String(x.ifx); if (picked.has(k)) picked.delete(k); else picked.add(k); paint(); });
        btns.set(String(x.ifx), b);
        return b;
      };
      for (const list of E.face.blocks) {
        const block = el('div', 'fp-block');
        for (const r of list) {
          const x = E.list.find((y) => y.r === r);
          if (!x) continue;
          const b = pickBtn(x, faceLabel(x.name));
          placeOnFace(b, x.name, list, r);
          block.appendChild(b);
        }
        face.appendChild(block);
      }
      pane.appendChild(face);
      if (lags.length) {
        const row = el('div', 'pick-lags');
        row.appendChild(el('span', 'pick-lags-label', 'LAGs'));
        for (const x of lags) row.appendChild(pickBtn(x, x.name));
        pane.appendChild(row);
      }
      const tools = el('div', 'pick-tools');
      const summary = el('span', 'grow');
      tools.appendChild(summary);
      const quick = (label, test, from) => { const b = el('button', 'btn small', label); b.type = 'button'; b.addEventListener('click', () => { (from || pool).filter(test).forEach((x) => picked.add(String(x.ifx))); paint(); }); tools.appendChild(b); };
      quick(lags.length ? 'With a link' : 'Ports with a link', (x) => x.st.up);
      if (!/^with a link$/i.test(cfg.has)) quick(cfg.has, cfg.inUse);
      quick('Copper ports', (x) => !/^te|^xe/i.test(x.name), E.list);
      const clr = el('button', 'btn small', 'Clear'); clr.type = 'button';
      clr.addEventListener('click', () => { picked.clear(); paint(); });
      tools.appendChild(clr);
      pane.appendChild(tools);
      const warn = el('div', 'warnline');
      pane.appendChild(warn);
      pane.appendChild(el('div', 'step', '2. Set them'));
      const form = el('div', 'pick-form');
      pane.appendChild(form);
      const paint = () => {
        for (const [k, b] of btns) b.setAttribute('aria-pressed', picked.has(k) ? 'true' : 'false');
        const list = pool.filter((x) => picked.has(String(x.ifx)));
        summary.textContent = list.length
          ? nOf(list.length, lags.length ? 'interface' : 'port') + ': ' + (list.length > 6 ? list.slice(0, 6).map((x) => x.name).join(', ') + ' and ' + (list.length - 6) + ' more' : list.map((x) => x.name).join(', '))
          : (lags.length ? 'Nothing picked yet. Click ports or LAGs above.' : 'No ports picked yet. Click ports above.');
        const risky = cfg.risky ? list.filter((x) => x.uplink) : [];
        warn.hidden = !risky.length;
        warn.textContent = risky.length ? risky.map((x) => x.name).join(', ') + ' ' + cfg.risky : '';
        clear(form);
        if (!list.length) { form.appendChild(el('div', 'card-sub', lags.length ? 'Pick at least one port or LAG above.' : 'Pick at least one port above.')); return; }
        buildBulkForm(s, cfg.form, list, form, close);
      };
      paint();
    } }], [], { wide: true, sub: s.sysName || s.host });
  }

  // ---------- Maintain: the configuration files ----------

  /**
   * Unsaved changes and Versions: the configuration compare (13-config.js) in
   * a card. The one Save is "Save running to startup" in the compare's own
   * notice, so the card's header carries no second one.
   */
  function paintCfgFiles(s, body, p) {
    if (s.cfgBody && s.cfgBody.parentNode !== body) { clear(body); body.appendChild(s.cfgBody); }
    setHeadActions(p, []);
  }

  /** Opening Unsaved changes or Versions: show the right view, and fetch what it needs. */
  function loadConfigPage(s) {
    if (!s.target) return;
    if (s.page === 'cfghist') {
      s.cfgView = 'history';
      loadConfigHistory(s);
      return;
    }
    if (s.page !== 'config') return;
    if (s.cfgView === 'history') s.cfgView = s.cfgDiff ? 'diff' : 'running';
    const have = s.docs && s.docs.running && s.docs.startup;
    if (!s.cfgBusy && !s.cfgSaving && (!have || s.cfgStale || switchSaysUnsaved(s))) {
      s.cfgPendingFromTool = false;
      fetchConfigs(s, true).then(() => { if (s.cfgDiff) { s.cfgView = 'diff'; repaintConfig(s); } });
    } else repaintConfig(s);
  }

  /** Backup and tech-support: download running or startup, collect and read show tech-support. */
  function paintBackup(s, body) {
    clear(body);
    const h = s.health;
    const row = (title, desc, btns) => {
      const r = el('div', 'act-row');
      const t = el('div', 'act-text');
      t.appendChild(el('b', null, title));
      t.appendChild(el('div', 'd', desc));
      r.appendChild(t);
      const a = el('div', 'act-btns');
      for (const b of btns) if (b) a.appendChild(b);
      r.appendChild(a);
      body.appendChild(r);
    };
    // A busy button keeps its own name and says why it waits in its title;
    // the row says what is being fetched, once.
    const mk = (label, fn, cls, busy, title) => {
      const b = el('button', 'btn ' + (cls || ''), label);
      b.type = 'button';
      if (title || busy) b.title = busy || title;
      if (busy || !s.target) b.disabled = true; else b.addEventListener('click', fn);
      return b;
    };
    const unsaved = !!h && switchSaysUnsaved(s);
    row('Download the configuration', unsaved
      ? 'Reads the file from the switch over TFTP and saves it on this computer. Running and startup differ, so there are two.'
      : 'Reads the file from the switch over TFTP and saves it on this computer. Running and startup are the same.', unsaved
      ? [mk('Download running-config', () => backupConfig(s, 'running'), 'primary', s.cfgBusy), mk('Download startup-config', () => backupConfig(s, 'startup'), '', s.cfgBusy)]
      : [mk('Download config', () => backupConfig(s, 'running'), 'primary', s.cfgBusy)]);
    if (s.cfgBusy) { const w = el('div', 'card-sub', s.cfgBusy); w.setAttribute('role', 'status'); body.appendChild(w); }
    row('show tech-support', 'Everything the switch can report about itself, in one long text, read over SSH. Opens in a viewer you can search.',
      [mk(s.tech ? 'Read again' : 'Read and open', () => startTechCollect(s), s.tech ? '' : 'primary', s.techBusy, 'Runs show tech-support over SSH'),
        s.tech ? mk('Open', () => openOverlay(s, 'techOverlay'), 'primary') : null]);
    if (s.techBusy) { const w = el('div', 'card-sub', s.techBusy); w.setAttribute('role', 'status'); body.appendChild(w); }
  }

  // ---------- Diagnostics: SNMP check from this PC ----------

  /** Asks an address for SNMP three times from this app's PC, with this switch's credentials (diagForm, 37-diagnostics.js). */
  function paintPing(s, body) {
    if (body.firstChild) return;
    body.appendChild(el('div', 'card-sub', 'This PC asks the address for SNMP three times, with this switch’s sign-in. Use it to see whether this app could reach another switch.'));
    diagForm(s, body, 'Check', '192.0.2.1', s._ping && s._ping.addr, (go, a, out) => {
      s._ping = { addr: a };
      runButtonAction(go, {
        failLabel: 'SNMP check', spinLabel: 'Checking…', minSpinMs: 0,
        run: async () => {
          const tries = [];
          for (let i = 1; i <= 3; i++) {
            let r;
            try { r = await apiPost('/api/ping', { target: Object.assign({}, s.target, { host: a }) }); } catch (e) { r = { ok: false, body: { error: e.message } }; }
            const b = (r && r.body) || {};
            tries.push([{ v: String(i) }, { v: b.reachable ? 'Answered' : 'No answer' + (b.error ? ': ' + b.error : '') }, { v: b.ms != null ? b.ms + ' ms' : '—', mono: true }]);
            clear(out);
            out.appendChild(plainTable(s, ['Try', 'Answer', 'Time'], tries));
          }
          return { ok: true };
        }
      });
    });
  }

  // ---------- App Settings: how often the full read runs ----------

  function initPages(s) {
    const sel = s.pane.querySelector('.f-reading');
    if (!sel) return;
    s.readingSelect = sel;
    for (const [v, t] of [[60, 'Every minute'], [300, 'Every 5 minutes'], [900, 'Every 15 minutes'], [1800, 'Every 30 minutes'], [3600, 'Every hour']]) {
      const o = el('option', null, t); o.value = String(v); sel.appendChild(o);
    }
    sel.value = String(s.interval || DEFAULT_INTERVAL);
    sel.addEventListener('change', () => {
      s.interval = Number(sel.value) || DEFAULT_INTERVAL;
      saveLayout(s);
      saveState();
      toast('The switch is now read in full ' + sel.options[sel.selectedIndex].text.toLowerCase() + '.', 'ok');
    });
  }

  /**
   * What the last full read cost, under the schedule on App Settings: "The last
   * full read took 2.2 seconds and sent 220 requests to the switch." The
   * server times each read (collector readStats); a slow switch shows here
   * instead of being guessed at.
   */
  function paintLastRead(s) {
    const hint = s.pane && s.pane.querySelector('.f-last-read');
    const r = s.health && s.health.readStats;
    if (!hint) return;
    if (!r || !Number.isFinite(r.ms)) { hint.hidden = true; return; }
    const secs = r.ms < 10000 ? (r.ms / 1000).toFixed(1) : String(Math.round(r.ms / 1000));
    hint.textContent = 'The last full read took ' + secs + ' seconds' +
      (Number.isFinite(r.requests) ? ' and sent ' + r.requests.toLocaleString() + ' requests to the switch' : '') +
      (r.settings ? ', settings included.' : '.');
    hint.hidden = false;
  }

  // ---------- Find (Ctrl K) ----------

  // The words people type for a page that its own name does not hold: the
  // command line's word, the other makers' word, the everyday word. Find
  // matches them as whole words (findMatches); they are never shown.
  const FIND_WORDS = {
    home: 'dashboard status overview',
    activity: 'syslog log server remote logging traps',
    ports: 'interface speed duplex description shutdown mtu negotiation etherlike counters',
    lag: 'port channel port-channel etherchannel lacp bundle',
    lacp: 'lacp system priority port priority timeout link aggregation',
    vlanif: 'frame type ingress filtering admit tagged untagged',
    vlanports: 'trunk access port switchport tagged untagged native',
    vlans: 'vlan database create add new',
    voice: 'phones',
    stp: 'stp rstp mstp pvst root bridge',
    mac: 'fdb forwarding database',
    ipv4: 'ip address svi management',
    ipv4routes: 'gateway',
    dhcpsrv: 'dhcp snooping relay',
    opt82: 'option 82 circuit-id remote-id',
    udprelay: 'ip helper-address udp broadcast forward',
    dhcpsprops: 'dhcp server',
    dhcpspools: 'dhcp server pool scope lease',
    dhcpsexcl: 'dhcp server excluded exclude',
    dhcpshosts: 'dhcp server reservation static',
    dhcpsopts: 'dhcp server option',
    dhcpsbind: 'dhcp server leases bindings',
    acl: 'acl ace access-list permit deny filter block',
    aclmac: 'acl ace access-list permit deny filter block mac',
    aclv6: 'acl ace access-list permit deny filter block ipv6',
    aclif: 'acl ace access-list permit deny filter interface port rules',
    pvstif: 'pvst stp spanning tree port cost priority designated',
    pvstincon: 'pvst stp spanning tree inconsistent blocked',
    fhsattvlan: 'ipv6 first hop security fhs policy attach vlan raguard ra guard dhcpv6 guard nd inspection binding',
    fhsattport: 'ipv6 first hop security fhs policy attach port interface raguard ra guard dhcpv6 guard source guard',
    fhsstatus: 'ipv6 first hop security fhs status active policy port vlan raguard',
    mcmac: 'multicast static group mac bridge',
    mcip: 'multicast static group ip igmp bridge',
    stpif: 'stp portfast bpdu guard edge port cost',
    qos: 'qos cos dscp priority queues trust',
    snmp: 'community trap traps snmpv3',
    dot1x: 'aaa nac',
    users: 'password admin account username accounts',
    system: 'clock ntp timezone date',
    errrec: 'errdisable err-disable',
    config: 'write memory copy running-config startup-config diff',
    cfghist: 'rollback history backups',
    cfgdl: 'export',
    firmware: 'upgrade update image software',
    reboot: 'restart reload factory reset defaults erase wipe clear startup',
    mirror: 'mirror mirroring monitor session rspan remote span vlan',
    lldpovl: 'lldp overload overloaded tlv frame size',
    arp: 'arp table age out aging clear entries mac ip neighbour',
    udldnbr: 'udld neighbour neighbours neighbor unidirectional',
    capture: 'pcap sniffer',
    cli: 'terminal console ssh telnet',
    connection: 'connection credentials settings preferences refresh reload'
  };

  /**
   * Find's matching, best first (lower rank is better): the label itself,
   * a label that starts with the words, a whole word of the label, the start
   * of one, a whole search word (FIND_WORDS), every typed word somewhere, then
   * the words inside a longer one ("ping" in "snooping") last.
   */
  function findMatches(all, q) {
    const norm = (t) => String(t || '').toLowerCase();
    const wordsOf = (t) => norm(t).split(/[^a-z0-9./+-]+/).filter(Boolean);
    q = norm(q).trim();
    if (!q) return all.filter((x) => !/^Port,/.test(x.where));
    const toks = wordsOf(q);
    const hits = [];
    all.forEach((x, i) => {
      const label = norm(x.label), lw = wordsOf(x.label);
      const kw = wordsOf(x.words), ww = wordsOf(x.where);
      const kwText = ' ' + kw.join(' ') + ' ';
      let rank = -1;
      if (label === q) rank = 0;
      else if (label.startsWith(q)) rank = 1;
      else if ((' ' + lw.join(' ') + ' ').includes(' ' + toks.join(' ') + ' ')) rank = 2;
      else if (toks.every((t) => lw.some((w) => w.startsWith(t)))) rank = 3;
      else if (kwText.includes(' ' + toks.join(' ') + ' ')) rank = 4;
      else if (toks.every((t) => lw.concat(kw, ww).some((w) => w.startsWith(t)))) rank = 5;
      else if ((label + ' ' + norm(x.where)).includes(q)) rank = 6;
      if (rank >= 0) hits.push({ x, rank, i });
    });
    hits.sort((a, b) => a.rank - b.rank || a.i - b.i);
    return hits.map((h) => h.x);
  }

  /** Everything Find can go to on the open switch: pages, cards, ports and VLANs. */
  function findIndex(s) {
    const out = [];
    for (const x of navLeaves()) {
      out.push({ label: x.title, where: [x.group].concat(x.path).join(', '), words: FIND_WORDS[x.key], go: () => showPage(s, x.key) });
    }
    for (const b of BUILTIN) {
      const pages = b.pages ? Object.keys(b.pages) : [b.page];
      for (const pg of pages) {
        if (!PAGES[pg]) continue;
        const t = (b.pages && b.pages[pg] && b.pages[pg].title) || b.title;
        const where = (navOf(pg) || {}).label || PAGES[pg].title;
        const go = () => { showPage(s, pg); setTimeout(() => { const c = document.getElementById('card-b_' + b.key); if (c) c.scrollIntoView({ block: 'start' }); }, 50); };
        if (t !== PAGES[pg].title) out.push({ label: t, where, words: b.words, go });
        for (const a of b.also || []) out.push({ label: a, where, go });
      }
    }
    const extra = [['Save to startup', 'config'], ['Download the configuration', 'cfgdl'], ['show tech-support', 'cfgdl'], ['Install firmware', 'firmware'],
      ['Time zone', 'system'], ['Summer time', 'system'], ['SNTP', 'sntpuni'], ['Time servers', 'sntpuni'], ['Clock source', 'system'], ['Poll interval', 'sntpuni'], ['SNTP authentication', 'sntpauth'], ['SNTP multicast and anycast', 'sntpmulti'], ['Local users', 'users'], ['Management access list', 'mgmtrules'], ['Plug and Play', 'pnp'], ['Restore a configuration', 'cfghist'], ['SSH and Telnet', 'tcpudp'], ['Communities', 'snmp'], ['Notification recipients', 'snmpnotify'], ['SNMPv3 users', 'snmpusers'], ['SNMPv3 groups', 'snmpgroups'],
      ['RADIUS', 'dot1x'], ['TACACS+', 'dot1x'], ['802.1X', 'dot1x'], ['PortFast', 'stpif'], ['BPDU guard', 'stpif'], ['Static routes', 'ipv4routes'], ['Routing table', 'ipv4fwd'], ['IPv6 routes', 'ipv6routes'], ['IPv6 addresses', 'ipv6addr'], ['ISATAP', 'v6tunnel'], ['DHCPv6 relay', 'v6relayg'], ['Neighbor discovery', 'v6nbr'], ['Default gateway', 'ipv4'],
      ['Name servers', 'dns'], ['LLDP', 'neighbors'], ['CDP', 'cdp'], ['Energy saving (EEE)', 'green'], ['Error recovery', 'errrec'], ['Loopback detection', 'loopback'], ['Jumbo frames', 'ports'], ['MAC address table', 'mac'], ['Static MAC address', 'mac'], ['Storm control', 'portsec'], ['Port lock', 'portsec'], ['Port VLAN membership', 'vlanports'],
      ['IGMP snooping', 'mcast'], ['MLD snooping', 'mld'], ['Phone makers (OUI)', 'voice'], ['Trusted ports', 'dhcpsrv'], ['ARP inspection', 'dhcpsrv'], ['DHCP snooping', 'dhcpsrv'], ['IP source guard', 'dhcpsrv'], ['DHCP relay', 'dhcpsrv'], ['DHCP servers', 'dhcpsrv'], ['SYN flood', 'dos'], ['Martian addresses', 'dosmartian'], ['RA guard', 'fhs'], ['DHCPv6 guard', 'fhs'], ['ND inspection', 'fhs'], ['Neighbor binding', 'fhs'], ['IPv6 source guard', 'fhs'],
      ['CoS to queue', 'qoscos'], ['DSCP to queue', 'qosdscp'], ['Rate limit', 'qosvlanrate'], ['Class maps', 'qosclass'], ['Policy maps', 'qospolicy'], ['Policers', 'qospolicer'], ['Reboot later', 'reboot'], ['Restore to factory defaults', 'reboot', 'factory reset wipe erase'], ['Clear startup configuration', 'reboot'], ['Wireshark capture', 'capture'], ['RMON alarms', 'monitor'], ['Port history', 'monitor'], ['sFlow', 'sflow'], ['SSH', 'connection'], ['Console cable', 'connection'],
      ['SNMP sign-in', 'connection'], ['Read everything now', 'connection'], ['How often the switch is read', 'connection'], ['PoE', 'poe'], ['Shut down a port', 'ports'],
      ['Logging levels', 'activity'], ['Log buffer', 'activity'], ['Failed sign-ins', 'who'], ['UDLD', 'udld'], ['Green Ethernet', 'green'], ['Protected ports', 'ports'],
      ['TCAM', 'drops'], ['Dropped packets', 'drops'], ['SFP modules', 'home'], ['SFP light levels', 'home'], ['Transceiver temperature', 'home'], ['PoE faults', 'home'], ['Routes in hardware', 'drops'],
      ['PoE power limit', 'poe'], ['LLDP-MED network policies', 'voice'], ['Login banners', 'sysset'], ['Sign-in lockout', 'login'], ['HTTPS certificate', 'ssl'], ['Sign-in methods', 'mgmtauth'], ['Idle timeout', 'idle'],
      ['SSH keys', 'ssh'], ['SSH host keys', 'sshsrvauth'], ['Public key sign-in', 'ssh'], ['Traceroute', 'traceroute'], ['Crash history', 'activity']];
    for (const [t, pg, words] of extra) {
      const where = (navOf(pg) || {}).label || PAGES[pg].title;
      if (!out.some((o) => o.label === t && o.where === where)) out.push({ label: t, where, words, go: () => showPage(s, pg) });
    }
    out.push({ label: 'Name, location and contact', where: 'The switch', words: 'hostname system name rename identity', go: () => editSysIdentity(s) });
    if (s.health && (s.health.interfaces || []).length) {
      try {
        for (const x of epPorts(s).list) {
          const said = String(cellValue(x.r.rlifPresentAlias) || '').trim();
          out.push({ label: x.name + (said ? '  ' + said : ''), where: 'Port, ' + x.st.word, go: () => openPortDetail(s, x.detail) });
        }
      } catch (e) { /* no ports yet */ }
      for (const v of s.health.vlans || []) out.push({ label: 'VLAN ' + vlanLabel(s, v.index), where: 'VLANs, All VLANs', go: () => showPage(s, 'vlans') });
    }
    return out;
  }

  const findEl = (() => {
    const back = el('div', 'palette');
    back.setAttribute('role', 'dialog');
    back.setAttribute('aria-label', 'Find');
    const box = el('div', 'box');
    const input = el('input');
    input.type = 'text';
    input.placeholder = 'Type a setting, a port like gi1/0/3, or a VLAN';
    input.setAttribute('autocomplete', 'off');
    input.setAttribute('aria-label', 'Find');
    const list = el('ul');
    list.setAttribute('role', 'listbox');
    box.appendChild(input);
    box.appendChild(list);
    back.appendChild(box);
    document.body.appendChild(back);
    return { back, input, list };
  })();

  function openFind() {
    // The open switch; on a tab that is not a switch yet (a new one, the
    // map), the first switch that is read, named in each result.
    const open = activeId && switches.get(activeId);
    let s = open && open.subMode === 'ready' ? open : null;
    let all = s ? findIndex(s) : [];
    if (!s) {
      s = Array.from(switches.values()).find((x) => x.subMode === 'ready' && !closedSwitches.has(x.id)) || null;
      if (s) {
        const other = s, name = other.label.textContent;
        all = findIndex(other).map((x) => Object.assign({}, x, { where: x.where + ' \u00b7 ' + name, go: () => { goToSwitch(other); x.go(); } }));
      }
    }
    let shown = [], at = 0;
    const paint = () => {
      shown = findMatches(all, findEl.input.value).slice(0, 40);
      at = Math.min(at, Math.max(0, shown.length - 1));
      clear(findEl.list);
      if (!shown.length) { findEl.list.appendChild(el('li', 'none', all.length ? 'Nothing matches. Try another word for it, or a port like gi1/0/3.' : 'Add a switch first.')); return; }
      shown.forEach((x, i) => {
        const li = el('li', i === at ? 'on' : null);
        li.setAttribute('role', 'option');
        li.appendChild(el('b', null, x.label));
        li.appendChild(el('span', null, x.where));
        li.addEventListener('click', () => pick(i));
        findEl.list.appendChild(li);
      });
    };
    const close = () => { findEl.back.classList.remove('open'); document.removeEventListener('keydown', key, true); };
    const pick = (i) => { const x = shown[i]; close(); if (x) x.go(); };
    const key = (e) => {
      if (e.key === 'Escape') { e.preventDefault(); close(); return; }
      if (e.key === 'ArrowDown') { e.preventDefault(); at = Math.min(shown.length - 1, at + 1); paint(); return; }
      if (e.key === 'ArrowUp') { e.preventDefault(); at = Math.max(0, at - 1); paint(); return; }
      if (e.key === 'Enter') { e.preventDefault(); pick(at); }
    };
    findEl.input.value = '';
    findEl.input.oninput = () => { at = 0; paint(); };
    findEl.back.onclick = (e) => { if (e.target === findEl.back) close(); };
    document.addEventListener('keydown', key, true);
    findEl.back.classList.add('open');
    paint();
    setTimeout(() => findEl.input.focus(), 0);
  }
  document.getElementById('find-open').addEventListener('click', openFind);
  document.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && String(e.key).toLowerCase() === 'k') { e.preventDefault(); openFind(); }
  });

  // ---------- light and dark ----------

  // The page follows the computer's light or dark setting until someone
  // picks one; the pick is remembered in this browser only.
  (() => {
    const root = document.documentElement;
    let saved = null;
    try { saved = localStorage.getItem('sbs-theme'); } catch (e) { saved = null; }
    if (saved === 'light' || saved === 'dark') root.dataset.theme = saved;
    document.getElementById('theme-toggle').addEventListener('click', () => {
      const dark = root.dataset.theme ? root.dataset.theme === 'dark' : !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
      root.dataset.theme = dark ? 'light' : 'dark';
      try { localStorage.setItem('sbs-theme', root.dataset.theme); } catch (e) { /* this browser keeps nothing */ }
      if (typeof topoRebuild === 'function' && topoTabActive) topoRebuild(false);
    });
  })();
