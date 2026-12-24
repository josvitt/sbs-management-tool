  // =================================================================
  // 04-health.js: The Health page: target form, auto-refresh, saved state and layout, the reachability probe, trap-driven refreshes and the table refresh engine.
  // =================================================================

  // =================================================================
  // Health
  // =================================================================
  // =================================================================
  // Health dashboard
  // =================================================================
  // The page is a grid of panels. Some are built in (they render whatever
  // SNMP health and a tech-support capture provide); the rest are added by
  // the user and hold any OID they care about. Panels can be reordered,
  // resized, removed and individually excluded from auto-refresh, and the
  // arrangement is stored per host on the server so it survives a reload.

  const GRID_COLS = 12;
  // A full health walk is ~44 tables; at 30s it was a periodic spike every half
  // minute. 60s halves that while keeping the dashboard current - the user can
  // still choose a shorter interval if they want faster updates.
  const DEFAULT_INTERVAL = 300;

  // Built-in panels. `needs` decides whether a panel has anything to show:
  // a switch with no capture should not display an empty VLAN panel.
  // Design v4: every built-in panel is a card on one page of the section
  // list (NAV, 36-pages.js), or on several when `pages` names them; there a
  // page shows only the parts and sub-headings it lists (pageFilter). Keys
  // stay as they were (routing, maint, ...) so saved layouts keep their place.
  // A Watch card is named after the switch's own page it shows (Status and
  // Statistics, mostly), so Find finds it by the name a switch user knows.
  // `also` names more of the switch's pages it shows, which Find goes to it
  // for; `words` are its older names, which Find still matches.
  const BUILTIN = [
    // ---- Watch: Health ----
    // The six 30-second readings: drawn bare at the top of Health (36-pages.js).
    { key: 'metrics', title: 'Readings', page: 'home', bare: true, also: ['CPU Utilization', 'CPU Input Rate'], needs: () => true },
    // Every port as it sits on the switch, coloured by state (33-shell.js).
    { key: 'frontpanel', title: 'Front panel', page: 'home',
      needs: (s) => s.health && s.health.interfaces.length },
    // What each PoE port draws and the faults it has counted, under the
    // front panel (39-drops.js). Key kept from when it sat on Drops and
    // hardware; restoreLayout moves it here.
    { key: 'poedetail', title: 'PoE Statistics', page: 'home', words: 'poe', needs: (s) => !!(s.health && (s.health.poePorts || []).length) },
    // Every check the readings above it do not already show, with its rule
    // and its reading (36-pages.js). It shows no title: its header holds only
    // its state and Edit checks; the title stays for screen readers.
    { key: 'checks', title: 'Checks', page: 'home', untitled: true, needs: () => true },
    // The box itself: inventory, supplies, fans, sensors, the SFP modules
    // plugged in (Optical Module Status, from the watch reader, 39-drops.js)
    // and the stack.
    { key: 'hardware', title: 'Health and Power', page: 'home', size: 'half',
      also: ['System Summary', 'Firmware MD5 Checksum', 'Optical Module Status'], words: 'hardware',
      needs: (s) => s.health && (s.health.psus.length || s.health.fans.length ||
        s.health.sensors.length || s.health.stack.length || s.health.inventory.length ||
        sfpRows(s).length) },
    { key: 'recent', title: 'Recent events', page: 'home', size: 'half', needs: () => true },
    // ---- Watch: Events and logs ----
    { key: 'events', title: 'Events', page: 'activity', needs: () => true },
    // The switch's own log, read with every full collection (38-switch-log.js).
    { key: 'swlog', title: 'View Log', page: 'activity',
      also: ['RAM Memory', 'Flash Memory'], words: 'switch log', needs: () => true },
    // Administration > System Log, from the same reader.
    { key: 'logset', title: 'Log Settings', page: 'logset', untitled: true, words: 'syslog aggregator originator', needs: () => true },
    { key: 'logservers', title: 'Remote Log Servers', page: 'logsrv', untitled: true, words: 'syslog server', needs: () => true },
    // Why and when it last restarted on its own, from the same reader.
    { key: 'restarts', title: 'Unexpected restarts', page: 'activity', needs: () => true },
    // ---- Watch: Drops and hardware (39-drops.js) ----
    { key: 'qdrops', title: 'Queue Statistics', page: 'drops', words: 'queue drops', needs: () => true },
    { key: 'stormdrops', title: 'Storm Control Statistics', page: 'drops', words: 'storm control drops', size: 'half', needs: () => true },
    { key: 'tcam', title: 'Hardware Resource Utilization', page: 'drops', words: 'hardware tables', size: 'half', needs: () => true },
    // ---- Watch: Statistics (45-statistics.js), one page per page of the
    // switch's Status and Statistics, each card named as the switch names it ----
    { key: 'portutil', title: 'Port Utilization', page: 'portutil', untitled: true, needs: () => true },
    { key: 'ifstats', title: 'Interface', page: 'ifstats', untitled: true, needs: () => true },
    { key: 'etherlike', title: 'Etherlike', page: 'etherlike', untitled: true, needs: () => true },
    { key: 'gvrpstats', title: 'GVRP', page: 'gvrpstats', untitled: true, needs: () => true },
    { key: 'eapstats', title: '802.1x EAP', page: 'eapstats', untitled: true, needs: () => true },
    { key: 'acldenies', title: 'ACL', page: 'aclstats', untitled: true, needs: () => true },
    { key: 'optical', title: 'Optical Module Status', page: 'optical', untitled: true, needs: () => true },
    { key: 'rmonstats', title: 'RMON Statistics', page: 'rmonstats', untitled: true, needs: () => true },
    { key: 'sflowstats', title: 'sFlow Statistics', page: 'sflowstats', untitled: true, needs: () => true },
    { key: 'bufstats', title: 'Buffer Statistics', page: 'bufstats', untitled: true, needs: () => true },
    { key: 'poestats', title: 'PoE Statistics', page: 'poestats', untitled: true, needs: () => true },
    { key: 'singlepol', title: 'Single Policer Statistics', page: 'qosstats', needs: () => true },
    { key: 'aggpol', title: 'Aggregate Policer Statistics', page: 'qosstats', needs: () => true },
    { key: 'healthpower', title: 'Health and Power', page: 'healthpower', needs: () => true },

    // ---- Configure (the switch's own chapters: 36-pages.js NAV) ----
    // ---- Administration ----
    // One reader (27-system.js), shown a part at a time: local users on User
    // Accounts, the clock and SNTP on Time Settings, the management access
    // list on Security, Mgmt Access Method, the services on TCP/UDP Services
    // and auto-provisioning on File Management, DHCP Auto Update.
    // The stack, laid out as the switch's own Stack Management page (43-stack.js).
    // System Settings, Console Settings, Time Range and Recurring Range, from
    // the admin reader (45-admin.js).
    { key: 'sysset', title: 'System Settings', page: 'sysset', needs: () => true },
    { key: 'consoleset', title: 'Console Settings', page: 'console', needs: () => true },
    { key: 'timerange', title: 'Time Range', page: 'timerange', untitled: true, needs: () => true },
    { key: 'recurring', title: 'Recurring Range', page: 'recurring', untitled: true, needs: () => true },
    // MAC Address Tables: the aging time and the reserved addresses (46-mactables.js).
    { key: 'macaging', title: 'Dynamic Address Settings', page: 'macaging', needs: () => true },
    { key: 'macreserved', title: 'Reserved MAC Addresses', page: 'macreserved', untitled: true, needs: () => true },
    // Discovery - CDP: Interface Settings, CDP Local Information and CDP Statistics (48-cdp.js).
    // Discovery - LLDP: LLDP MED Port Settings, LLDP Port Status and LLDP Local Information (49-lldp.js).
    { key: 'lldpmedport', title: 'LLDP MED Port Settings', page: 'lldpmedport', untitled: true, needs: () => true },
    { key: 'lldpstatus', title: 'LLDP Port Status', page: 'lldpstatus', untitled: true, needs: () => true },
    { key: 'lldplocal', title: 'LLDP Local Information', page: 'lldplocal', untitled: true, needs: () => true },
    { key: 'lldpstatistics', title: 'LLDP Statistics Table', page: 'lldpstats', needs: () => true },
    // LLDP Overloading and UDLD Neighbors, read when shown (51-link-pages.js).
    { key: 'lldpovl', title: 'LLDP Overloading Table', page: 'lldpovl', needs: () => true },
    { key: 'udldnbr', title: 'UDLD Neighbor Table', page: 'udldnbr', needs: () => true },
    { key: 'cdpif', title: 'CDP Interface Settings Table', page: 'cdpif', untitled: true, needs: () => true },
    { key: 'cdplocal', title: 'CDP Local Information', page: 'cdplocal', untitled: true, needs: () => true },
    { key: 'cdpstats', title: 'CDP Statistics', page: 'cdpstats', untitled: true, needs: () => true },
    // Bluetooth Settings, Cisco Business Dashboard Settings and Discovery -
    // Bonjour, from the adminextras reader (49-admin-extras.js).
    { key: 'bluetooth', title: 'Bluetooth Settings', page: 'bluetooth', needs: () => true },
    { key: 'cbd', title: 'Cisco Business Dashboard Settings', page: 'cbd', needs: () => true },
    { key: 'bonjour', title: 'Discovery - Bonjour', page: 'bonjour', needs: () => true },
    // Hardware Resources, from the hardware reader (45-hardware.js).
    { key: 'hwres', title: 'Hardware Resources', page: 'hwres', needs: () => true },
    // Smartport: Properties, Smartport Type Settings and Interface Settings (50-smartport.js).
    { key: 'sptprops', title: 'Properties', page: 'sptprops', untitled: true, needs: () => true },
    { key: 'spttypes', title: 'Smartport Type Settings', page: 'spttypes', untitled: true, needs: () => true },
    { key: 'sptif', title: 'Interface Settings', page: 'sptif', untitled: true, needs: () => true },
    { key: 'stackmgmt', title: 'Stack Management', page: 'stack', untitled: true, needs: () => true },
    { key: 'system', title: 'Clock and time servers', page: 'system', needs: () => true,
      pages: { system: { title: 'System Time', sections: ['', 'Clock Source Settings', 'Manual Settings', 'Time Zone Settings', 'Daylight Savings Settings'] },
        sntpuni: { title: 'SNTP Unicast', sections: ['SNTP Unicast', 'Unicast SNTP Server Table'] },
        sntpmulti: { title: 'SNTP Multicast/Anycast', sections: ['SNTP Multicast/Anycast'] },
        sntpauth: { title: 'SNTP Authentication', sections: ['SNTP Authentication', 'SNTP Authentication Key Table'] },
        users: { title: 'User Accounts', sections: ['User Accounts', 'User Account Table'] },
        mgmtaccess: { title: 'Access Profiles', sections: ['Access Profiles', 'Access Profile Table'] },
        mgmtrules: { title: 'Profile Rules', sections: ['Profile Rule Table'] },
        tcpudp: { title: 'TCP/UDP Services', sections: ['TCP/UDP Services'] },
        autoupd: { title: 'DHCP Auto Update', sections: ['DHCP Auto Update'] },
        pnp: { title: 'PNP Settings', sections: ['PNP Settings'] },
        pnpsession: { title: 'PNP Session', sections: ['PNP Session'] } } },
    // Sign-in lockout, timeouts, sign-in methods, login banners, the HTTPS
    // certificates and the SSH server (40-access.js), each on the page the
    // switch's own web page has it on.
    { key: 'access', title: 'Sign-in and HTTPS', page: 'login', needs: () => true,
      pages: { login: { title: 'Login Settings', sections: ['Login Settings', 'Login Lockdown'] },
        sysset: { title: 'Custom Banner Settings', sections: ['Custom Banner Settings'] },
        idle: { title: 'Idle Session Timeout', sections: ['Idle Session Timeout'] },
        mgmtauth: { title: 'Management Access Authentication', sections: ['Management Access Authentication'] },
        who: { title: 'Sign-in methods', sections: ['Sign-in methods'], last: true },
        ssl: { title: 'SSL Server Authentication Settings', sections: ['SSL Server Authentication Settings', 'SSL Server Key Table'] },
        ssh: { title: 'SSH User Authentication', sections: ['SSH User Authentication', 'SSH User Authentication Table (by Public Key)', 'SSH Active User Table'] },
        sshsrvauth: { title: 'SSH Server Authentication', sections: ['SSH Server Authentication'] },
        sshalg: { title: 'SSH Server Algorithm', sections: ['SSH Server Algorithm'] } } },
    // SNMP, one reader (17-snmp-config.js), each part on the switch's page for it.
    { key: 'snmpcfg', title: 'SNMP', page: 'snmp', needs: () => true,
      pages: { snmpviews: { title: 'Views', sections: ['View Table'] }, snmpgroups: { title: 'Groups', sections: ['Group Table'] },
        snmpusers: { title: 'Users', sections: ['User Table'] },
        snmp: { title: 'Communities', sections: ['Community Table'] },
        snmptraps: { title: 'Trap Settings', sections: ['Trap Settings'] },
        snmpnotify: { title: 'Notification Recipients SNMPv1,2', sections: ['Broken notification recipients', 'Notification Recipients SNMPv1,2', 'Notification Recipient Table'] },
        snmpnotify3: { title: 'Notification Recipients SNMPv3', sections: ['Notification Recipients SNMPv3', 'Notification Recipient Table SNMPv3'] } } },
    // SNMP > Notification Filter, a reader of its own (49-snmp-filter.js).
    { key: 'snmpfilter', title: 'Notification Filter', page: 'snmpfilter', untitled: true, needs: () => true },
    // SNMP > Engine ID, a reader of its own (49-snmp-engine.js).
    { key: 'snmpengine', title: 'Engine ID', page: 'snmpengine', untitled: true, needs: () => true },
    // The switch-wide port defaults (28-port-features.js), one sub-heading
    // for each page of the switch's that holds them: LLDP and CDP here, the
    // rest under Port Management. Jumbo frames sit on Port Settings, as on
    // the switch.
    { key: 'portfeatures', title: 'Port defaults', page: 'neighbors', needs: () => true,
      pages: { neighbors: { title: 'Properties', sections: ['LLDP Properties'] },
        cdp: { title: 'Properties', sections: ['CDP Properties'] },
        errrec: { title: 'Error Recovery Settings', sections: ['', 'Automatic ErrDisable Recovery', 'Suspended (errDisabled) Interface Table'] },
        loopback: { title: 'Loopback Detection Settings', sections: ['Loopback Detection Settings', 'Loopback Detection Port Setting Table'] },
        lacp: { title: 'LACP', sections: ['LACP', 'LACP Interface Table'] },
        vlanif: { title: 'Interface Settings', sections: ['Interface Settings', 'Interface Settings Table'], empty: 'This switch did not report its ports’ frame types and ingress filtering.' },
        udld: { title: 'UDLD Global Settings', sections: ['UDLD Global Settings', 'Fiber Port Settings'] },
        green: { title: 'Properties', sections: ['Green Ethernet Properties'] },
        ports: { title: 'Port Settings', sections: ['Port Settings'] },
        lag: { title: 'LAG Management', sections: ['LAG Management'] } } },
    // LLDP-MED network policies (41-phonepower.js).
    { key: 'medpolicy', title: 'LLDP MED Network Policy', page: 'lldpmed', needs: () => true },
    // Who the switch sees on its ports: LLDP and CDP neighbours on both
    // Discovery pages, and the MAC table on MAC Address Tables.
    { key: 'connected', title: 'Devices on the ports', page: 'neighbors',
      needs: (s) => s.health && (s.health.cdp.length || s.health.lldp.length || s.health.macTable.length),
      pages: { lldpnbr: { title: 'LLDP Neighbor Information', proto: 'lldp' },
        cdpnbr: { title: 'CDP Neighbor Information', proto: 'cdp' },
        macstatic: { title: 'Static Addresses', sections: ['Static Address Table'], view: 'static' },
        mac: { title: 'Dynamic Addresses', sections: ['Dynamic Address Table'], view: 'dynamic' } } },
    // What each end of a link told the other over LLDP (42-neighbours.js).
    { key: 'nbchecks', title: 'Neighbour checks', page: 'lldpstats', needs: () => true },

    // ---- Port Management, and the per-port tables elsewhere ----
    // The switch-wide PoE settings (41-phonepower.js), before the
    // per-port Settings, as the switch's PoE menu has them.
    { key: 'poemain', title: 'Properties', page: 'poe', needs: (s) => !!(s.health && (s.health.poePorts || []).length) },
    // Every port, with a picker drawn like the front panel for changing
    // several ports at once (35-every-port.js). Each page that has it shows
    // one view: what the switch's own page of that name shows per port.
    { key: 'everyport', title: 'Ports', page: 'ports',
      needs: (s) => s.health && s.health.interfaces.length,
      pages: { ports: { title: 'Port Settings Table', view: 'status' },
        poeset: { title: 'PoE Setting Table', view: 'poe' },
        vlanports: { title: 'Port VLAN Membership', view: 'vlans' },
        portsec: { title: 'Port Security', view: 'security' },
        storm: { title: 'Storm Control Settings', view: 'storm' },
        lldpport: { title: 'LLDP Port Setting Table', view: 'lldp' },
        udldport: { title: 'UDLD Interface Settings', view: 'udld' },
        greenport: { title: 'Port Settings', view: 'green' },
        ouiport: { title: 'Telephony OUI Interface', view: 'oui' } } },
    { key: 'lagset', title: 'LAG Settings', page: 'lagset', view: 'lag',
      needs: (s) => s.health && s.health.interfaces.length },
    { key: 'portchannels', title: 'LAG Management Table', page: 'lag',
      needs: (s) => s.health && s.health.interfaces.length },

    // ---- Spanning Tree ----
    { key: 'stpsettings', title: 'Global Settings', page: 'stp', needs: () => true,
      pages: { stp: { sections: ['', 'Bridge Settings'] },
        pvstvlan: { title: 'PVST VLAN Settings', sections: ['PVST VLAN Table'], empty: 'Bridge priority per VLAN is set here while the STP operation mode is Per VLAN STP or Rapid Per VLAN STP.' } } },
    { key: 'stpports', title: 'STP Interface Settings', page: 'stpif',
      needs: (s) => s.health && s.health.interfaces.length,
      pages: { stpif: { title: 'STP Interface Settings', view: 'stp' }, rstpif: { title: 'RSTP Interface Settings', view: 'rstp' } } },
    // The running tree, as each switch and port sees it now.
    { key: 'stp', title: 'Designated Root', page: 'stp',
      needs: (s) => s.health && (s.health.stpPorts.length || s.health.stpMode !== 'unknown') },
    // MSTP: the region, the instances, their ports and their VLANs (47-mstp.js).
    { key: 'mstpprops', title: 'MSTP Properties', page: 'mstpprops', needs: () => true },
    { key: 'mstpinst', title: 'MSTP Instance Settings', page: 'mstpinst', untitled: true, needs: () => true },
    { key: 'mstpif', title: 'MSTP Interface Settings', page: 'mstpif', untitled: true, needs: () => true },
    { key: 'mstpvlan', title: 'VLAN to MSTP Instance', page: 'mstpvlan', untitled: true, needs: () => true },
    // PVST: each port in one VLAN, and the ports PVST blocked (47-pvst.js).
    { key: 'pvstif', title: 'PVST Interface Settings', page: 'pvstif', untitled: true, needs: () => true },
    { key: 'pvstincon', title: 'Inconsistent Port Table', page: 'pvstincon', needs: () => true },

    // ---- VLAN Management ----
    { key: 'vlans', title: 'VLAN Table', page: 'vlans',
      needs: (s) => s.health && s.health.vlans.length },
    // GVRP Settings and the VLAN Groups pages (46-vlan-extras.js), read by
    // the server-side `vlanextras` reader.
    { key: 'gvrp', title: 'GVRP Settings', page: 'gvrp', needs: () => true },
    { key: 'vgmac', title: 'MAC-Based Group Table', page: 'vgmac', needs: () => true },
    { key: 'vgmacmap', title: 'Mapping Group to VLAN Table', page: 'vgmacmap', needs: () => true },
    { key: 'vgsub', title: 'Subnet-Based Group Table', page: 'vgsub', needs: () => true },
    { key: 'vgsubmap', title: 'Mapping Group to VLAN Table', page: 'vgsubmap', needs: () => true },
    { key: 'vgproto', title: 'Protocol-Based Group Table', page: 'vgproto', needs: () => true },
    { key: 'vgprotomap', title: 'Mapping Group to VLAN Table', page: 'vgprotomap', needs: () => true },
    // VLAN Translation, Private VLAN Settings and both Multicast TV VLAN
    // folders (47-vlan-more.js), read by the server-side `vlanmore` reader.
    { key: 'vmap', title: 'VLAN Mapping Table', page: 'vmap', needs: () => true },
    { key: 'vproto', title: 'Protocol Handling', page: 'vproto', needs: () => true },
    { key: 'pvlan', title: 'Private VLAN Table', page: 'pvlan', needs: () => true },
    { key: 'tvgroups', title: 'Multicast Group to VLAN Mapping Table', page: 'tvgroups', needs: () => true },
    { key: 'tvaccess', title: 'Access Port Multicast VLAN Membership', page: 'tvaccess', needs: () => true },
    { key: 'cpevlan', title: 'Mapping CPE VLAN To VLAN Table', page: 'cpevlan', needs: () => true },
    { key: 'tvcustomer', title: 'Customer Port Multicast VLAN Membership', page: 'tvcustomer', needs: () => true },
    { key: 'voice', title: 'Properties', page: 'voice',
      needs: (s) => s.health && s.health.scalars && s.health.scalars.vlanVoiceAdminState,
      pages: { voice: { title: 'Properties', hide: ['Telephony OUI', 'Telephony OUI Table'] },
        voiceoui: { title: 'Telephony OUI', sections: ['Telephony OUI', 'Telephony OUI Table'], empty: 'Shown while Dynamic voice VLAN is set to Enable Telephony OUI on Voice VLAN, Properties.' } } },
    // Auto Voice VLAN, read with the voice settings (08-vlans.js).
    { key: 'autovoice', title: 'Auto Voice VLAN', page: 'autovoice', untitled: true, needs: () => true },
    // Auto-Surveillance VLAN: ASV General Settings and ASV Interface Settings (49-asv.js).
    { key: 'asvgen', title: 'ASV General Settings', page: 'asvgen', needs: () => true },
    { key: 'asvif', title: 'ASV Interface Settings', page: 'asvif', untitled: true, needs: () => true },
    // ---- Multicast ----
    // One reader; each page leaves out the other protocol's switch-wide rows.
    // The static multicast groups (49-mcast-groups.js).
    { key: 'mcmac', title: 'MAC Group Address Table', page: 'mcmac', needs: () => true },
    { key: 'mcip', title: 'IP Multicast Group Address Table', page: 'mcip', needs: () => true },
    { key: 'multicast', title: 'IGMP and MLD Snooping', page: 'mcast', needs: () => true,
      pages: { mcast: { title: 'IGMP Snooping', view: 'IGMP' }, mld: { title: 'MLD Snooping', view: 'MLD' },
        mcgroups: { title: 'IGMP/MLD Snooping IP Multicast Group', view: 'groups' } } },
    // Properties, Multicast Router Port, Forward All and Unregistered
    // Multicast, from the `mcastcfg` reader (49-multicast.js).
    { key: 'mcprops', title: 'Properties', page: 'mcprops', untitled: true, needs: () => true },
    { key: 'mcrouter', title: 'Multicast Router Port', page: 'mcrouter', untitled: true, needs: () => true },
    { key: 'mcfwdall', title: 'Forward All', page: 'mcfwdall', untitled: true, needs: () => true },
    { key: 'mcunreg', title: 'Unregistered Multicast', page: 'mcunreg', untitled: true, needs: () => true },
    { key: 'igmpif', title: 'IGMP Interface Settings', page: 'igmpif', needs: () => true,
      pages: { igmpif: { untitled: true }, igmpvlan: { untitled: true, view: 'vlan' } } },
    { key: 'igmpproxy', title: 'IGMP Proxy', page: 'igmpproxy', untitled: true, needs: () => true },
    { key: 'mldif', title: 'MLD Interface Settings', page: 'mldif', needs: () => true,
      pages: { mldif: { untitled: true }, mldvlan: { untitled: true, view: 'vlan' } } },
    { key: 'mldproxy', title: 'MLD Proxy', page: 'mldproxy', untitled: true, needs: () => true },

    // ---- IPv4 Configuration, IPv6 Configuration, General IP Configuration ----
    // One panel, two parts (IPv4 from 15-ipv4-addressing.js, IPv6 from
    // 31-ipv6-addressing.js); each page shows its own sub-headings.
    { key: 'routing', title: 'IPv4', page: 'ipv4', needs: () => true,
      pages: {
        ipv4: { title: 'IPv4 Interface', parts: { IPv4: ['', 'IPv4 Interface Table'] }, hideRows: ['dns'] },
        ipv4routes: { title: 'IPv4 Static Routes', parts: { IPv4: ['IPv4 Static Routes Table'] } },
        ipv4fwd: { title: 'IPv4 Forwarding Table', parts: { IPv4: ['IPv4 Forwarding Table'] } },
        v6global: { title: 'IPv6 Global Configuration', parts: { IPv6: ['', 'IPv6 Global Configuration'] } },
        ipv6: { title: 'IPv6 Interfaces', parts: { IPv6: ['IPv6 Interface Table'] } },
        ipv6addr: { title: 'IPv6 Addresses', parts: { IPv6: ['IPv6 Address Table'] } },
        ipv6routes: { title: 'IPv6 Routes', parts: { IPv6: ['IPv6 Forwarding Table'] } },
        dns: { title: 'DNS Settings', parts: { IPv4: ['', 'DNS Server Table'] }, hideRows: ['routing'] },
        dnssearch: { title: 'Search List', parts: { IPv4: ['Domain Name Search List Table'] } },
        dnshosts: { title: 'Host Mapping', parts: { IPv4: ['Clear Table', 'Host Mapping Table'] } } } },
    // The IPv6 Configuration pages beyond interfaces, addresses and routes
    // (49-ipv6-config.js), read by the server-side `ipv6cfg` reader.
    { key: 'v6tunnel', title: 'IPv6 Tunnel', page: 'v6tunnel', needs: () => true },
    { key: 'v6ra', title: 'Router Advertisement', page: 'v6ra', needs: () => true },
    { key: 'v6prefix', title: 'IPv6 Prefixes', page: 'v6prefix', needs: () => true },
    { key: 'v6defrtr', title: 'IPv6 Default Router List', page: 'v6defrtr', needs: () => true },
    { key: 'v6nbr', title: 'IPv6 Neighbors', page: 'v6nbr', needs: () => true },
    { key: 'v6preflist', title: 'IPv6 Prefix List', page: 'v6preflist', needs: () => true },
    { key: 'v6acl', title: 'IPv6 Access List', page: 'v6acl', needs: () => true },
    { key: 'v6relayg', title: 'Global Destinations', page: 'v6relayg', needs: () => true },
    { key: 'v6relayif', title: 'Interface Settings', page: 'v6relayif', needs: () => true },
    // Which MAC answers for each IPv4 address, and on which port (37-diagnostics.js).
    { key: 'arpset', title: 'ARP', page: 'arp', needs: () => true },
    { key: 'arp', title: 'ARP Table', page: 'arp', needs: () => true },
    // The IPv4 routing pages, one card each, from the iprouting reader (49-iprouting.js).
    { key: 'ripprops', title: 'RIPv2 Properties', page: 'ripprops', needs: () => true },
    { key: 'ripset', title: 'RIPv2 Settings', page: 'ripset', untitled: true, needs: () => true },
    { key: 'ripstats', title: 'RIPv2 Statistics', page: 'ripstats', untitled: true, needs: () => true },
    { key: 'rippeers', title: 'RIPv2 Peer Router Database', page: 'rippeers', untitled: true, needs: () => true },
    { key: 'stdacl', title: 'Access List Settings', page: 'stdacl', untitled: true, needs: () => true },
    { key: 'stdaclsrc', title: 'Source IPv4 Address List', page: 'stdaclsrc', untitled: true, needs: () => true },
    { key: 'arpproxy', title: 'ARP Proxy', page: 'arpproxy', needs: () => true },
    { key: 'routemaps', title: 'Route Maps', page: 'routemaps', untitled: true, needs: () => true },
    { key: 'rmbind', title: 'Route Map Binding', page: 'rmbind', untitled: true, needs: () => true },
    { key: 'pbroutes', title: 'Policy Based Routes', page: 'pbroutes', untitled: true, needs: () => true },
    { key: 'ipdtmap', title: 'IP Device Tracking Mapping', page: 'ipdtmap', untitled: true, needs: () => true },
    { key: 'ipdtset', title: 'IP Device Tracking Settings', page: 'ipdtset', needs: () => true },
    // DHCP relay, read by the server-side `dhcp` reader (37-dhcp-dos.js),
    // with DHCP snooping, its trusted ports and bindings: the switch's own
    // page puts them together. ARP inspection and IP source guard ride the
    // same card for now.
    { key: 'dhcp', title: 'DHCP Relay', page: 'dhcpsrv', needs: () => true },
    // DHCP Snooping/Relay's Option 82 Settings, UDP Relay/IP Helper and the
    // DHCP Server pages, from the dhcpserver reader (49-dhcp-server.js).
    { key: 'opt82', title: 'Option 82 Settings', page: 'opt82', needs: () => true },
    { key: 'udprelay', title: 'UDP Relay/IP Helper', page: 'udprelay', untitled: true, needs: () => true },
    { key: 'dhcpsprops', title: 'Properties', page: 'dhcpsprops', needs: () => true },
    { key: 'dhcpspools', title: 'Network Pools', page: 'dhcpspools', untitled: true, needs: () => true },
    { key: 'dhcpsexcl', title: 'Excluded Addresses', page: 'dhcpsexcl', untitled: true, needs: () => true },
    { key: 'dhcpshosts', title: 'Static Hosts', page: 'dhcpshosts', untitled: true, needs: () => true },
    { key: 'dhcpsopts', title: 'DHCP Options', page: 'dhcpsopts', untitled: true, needs: () => true },
    { key: 'dhcpsbind', title: 'Address Binding', page: 'dhcpsbind', untitled: true, needs: () => true },

    // ---- Security ----
    // 802.1X's switch-wide settings, and the RADIUS and TACACS+ servers
    // with accounting (09-aaa.js), each on the switch's page for it.
    { key: 'aaa', title: '802.1X and sign-in servers', page: 'dot1x', needs: () => true,
      pages: { dot1x: { title: 'Properties', sections: ['', 'Trap Settings'] },
        dot1xmac: { title: 'MAC-Based Authentication Settings', sections: ['MAC-Based Authentication Settings', 'Username Format', 'MAC Authentication Password'], empty: 'Shown while 802.1X is on. Turn on port-based authentication on 802.1X Authentication, Properties.' },
        tacacs: { title: 'TACACS+ Client', sections: ['TACACS+ Client', 'TACACS+ Server Table'] },
        radius: { title: 'RADIUS Client', sections: ['RADIUS Client', 'RADIUS Table'] } } },
    // The devices signed in on the ports, as on Who is signed in (11-panel-bodies.js).
    { key: 'dot1xhosts', title: 'Authenticated Hosts', page: 'dot1xhosts', needs: () => true,
      pages: { dot1xhosts: { title: 'Authenticated Hosts', view: 'hosts' }, dot1xsess: { title: 'Authenticated Sessions', view: 'sessions' } } },
    { key: 'dot1xports', title: 'Port Authentication', page: 'dot1xport',
      needs: (s) => s.health && s.health.interfaces.length,
      pages: { dot1xport: { title: 'Port Authentication', view: 'dot1x' }, dot1xhost: { title: 'Host and Session Authentication', view: 'dot1xhost' } } },
    // DHCP snooping, ARP inspection and IP source guard: one reader
    // (30-switch-security.js), each part on the switch's page for it.
    { key: 'security', title: 'DHCP Snooping', page: 'dhcpsrv', needs: () => true,
      pages: { dhcpsrv: { title: 'DHCP Snooping', sections: ['', 'DHCP Relay Server Table'] },
        dhcpif: { title: 'Interface Settings', sections: ['DHCP Interfaces Table'] },
        dhcpdb: { title: 'DHCP Snooping Binding Database', sections: ['Binding Database Table'] },
        arpinsp: { title: 'ARP Inspection Properties', sections: ['ARP Inspection Properties'] },
        arpacl: { title: 'ARP Access Control', sections: ['ARP Access Control Table'] },
        arpaclrule: { title: 'ARP Access Control Rules', sections: ['ARP Access Control Rule Table'] },
        arpvlan: { title: 'VLAN Settings', sections: ['VLAN Settings Table'] },
        ipsg: { title: 'IP Source Guard Properties', sections: ['IP Source Guard Properties'] },
        ipsgdb: { title: 'IP Source Guard Binding Database', sections: ['IP Source Guard Binding Database'] } } },
    { key: 'trustports', title: 'DHCP Snooping Trusted Interfaces', page: 'dhcptrust',
      needs: (s) => s.health && s.health.interfaces.length,
      pages: { dhcptrust: { title: 'DHCP Snooping Trusted Interfaces', view: 'dhcptrust' },
        arpif: { title: 'Interface Settings', view: 'arptrust' }, ipsgif: { title: 'Interface Settings', view: 'ipsgport' } } },
    // DoS prevention, drawn from the security reader (37-dhcp-dos.js).
    { key: 'dos', title: 'Denial of Service Prevention', page: 'dos', needs: () => true,
      pages: { dos: { title: 'Security Suite Settings', hide: ['Martian Addresses', 'SYN Protection'] },
        dossynp: { title: 'SYN Protection', sections: ['SYN Protection'], empty: 'Shown while DoS prevention is on. Choose its mode on Security Suite Settings.' },
        dosmartian: { title: 'Martian Addresses', sections: ['Martian Addresses'] } } },
    // The per-port DoS filters, one GUI page each, from the same reader (45-dos-filters.js).
    { key: 'dossyn', title: 'SYN Filtering Table', page: 'dossyn', needs: () => true },
    { key: 'dosrate', title: 'SYN Rate Protection Table', page: 'dosrate', needs: () => true },
    { key: 'dosicmp', title: 'ICMP Filtering Table', page: 'dosicmp', needs: () => true },
    { key: 'dosfrag', title: 'IP Fragments Filtering Table', page: 'dosfrag', needs: () => true },
    // IPv6 First Hop Security, read by the server-side `fhs` reader (44-fhs.js):
    // the settings of each feature, its policies, the binding tables, the counters.
    { key: 'fhs', title: 'FHS Settings', page: 'fhs', needs: () => true,
      pages: { fhs: { title: 'FHS Settings', view: 'fhs' },
        fhsra: { title: 'RA Guard Settings', view: 'raGuard' },
        fhsdhcp: { title: 'DHCPv6 Guard Settings', view: 'dhcpGuard' },
        fhsnd: { title: 'ND Inspection Settings', view: 'ndInspection' },
        fhsnb: { title: 'Neighbor Binding Settings', view: 'binding' },
        fhssg: { title: 'IPv6 Source Guard Settings', view: 'sourceGuard' } } },
    { key: 'fhspol', title: 'FHS Policy Table', page: 'fhs', needs: () => true,
      pages: { fhs: { title: 'FHS Policy Table', view: 'fhs' },
        fhsra: { title: 'RA Guard Policy Table', view: 'raGuard' },
        fhsdhcp: { title: 'DHCPv6 Guard Policy Table', view: 'dhcpGuard' },
        fhsnd: { title: 'ND Inspection Policy Table', view: 'ndInspection' },
        fhsnb: { title: 'Neighbor Binding Policy Table', view: 'binding' },
        fhssg: { title: 'IPv6 Source Guard Policy Table', view: 'sourceGuard' } } },
    { key: 'fhsattvlan', title: 'FHS Policy Binding Table', page: 'fhsattvlan', untitled: true, needs: () => true },
    { key: 'fhsattport', title: 'FHS Policy Binding Table', page: 'fhsattport', untitled: true, needs: () => true },
    { key: 'fhsbind', title: 'Neighbor Binding Table', page: 'fhsbind', needs: () => true,
      pages: { fhsbind: {}, fhsprefix: { title: 'Neighbor Prefix Table', view: 'prefix' } } },
    { key: 'fhsstatus', title: 'FHS Status', page: 'fhsstatus', untitled: true, needs: () => true },
    { key: 'fhsstats', title: 'FHS Statistics', page: 'fhsstats', needs: () => true },
    // RADIUS Server, Dynamic Authorization Server, Key Management, SSD, SSH
    // Client, FIPS, the 802.1X extras and Certificate Settings (49-advsec.js),
    // all read by the server-side `advsec` reader.
    { key: 'fips', title: 'FIPS Properties', page: 'fips', needs: () => true },
    { key: 'radsrvglobal', title: 'RADIUS Server Global Settings', page: 'radsrvglobal', needs: () => true },
    { key: 'radsrvkeys', title: 'RADIUS Server Keys', page: 'radsrvkeys', needs: () => true },
    { key: 'radsrvgroups', title: 'RADIUS Server Groups', page: 'radsrvgroups', needs: () => true },
    { key: 'radsrvusers', title: 'RADIUS Server Users', page: 'radsrvusers', needs: () => true },
    { key: 'radsrvacct', title: 'RADIUS Server Accounting', page: 'radsrvacct', needs: () => true },
    { key: 'radsrvrej', title: 'RADIUS Server Rejected Users', page: 'radsrvrej', needs: () => true },
    { key: 'radsrvunk', title: 'RADIUS Server Unknown NAS Entries', page: 'radsrvunk', needs: () => true },
    { key: 'radsrvstats', title: 'RADIUS Server Statistics', page: 'radsrvstats', needs: () => true },
    { key: 'das', title: 'Dynamic Authorization Server', page: 'das', needs: () => true },
    { key: 'keychain', title: 'Key Chain Settings', page: 'keychain', needs: () => true },
    { key: 'keysettings', title: 'Key Settings', page: 'keysettings', needs: () => true },
    { key: 'ssdprops', title: 'Properties', page: 'ssdprops', needs: () => true },
    { key: 'ssdrules', title: 'SSD Rules', page: 'ssdrules', needs: () => true },
    { key: 'sshcauth', title: 'SSH User Authentication', page: 'sshcauth', needs: () => true },
    { key: 'sshcserver', title: 'SSH Server Authentication', page: 'sshcserver', needs: () => true },
    { key: 'sshcpw', title: 'Change User Password on SSH Server', page: 'sshcpw', needs: () => true },
    { key: 'sshcalg', title: 'SSH Client Algorithm', page: 'sshcalg', needs: () => true },
    { key: 'supplicant', title: 'Supplicant Credentials', page: 'supplicant', needs: () => true },
    { key: 'locked', title: 'Locked Clients', page: 'locked', needs: () => true },
    { key: 'webauth', title: 'Web Authentication Customization', page: 'webauth', needs: () => true },
    { key: 'cacert', title: 'CA Certificate Settings', page: 'cacert', needs: () => true },
    { key: 'carevoke', title: 'CA Certificate Revocation List', page: 'carevoke', needs: () => true },
    { key: 'd1xvlan', title: 'VLAN Authentication', page: 'dot1x', needs: () => true },
    // ---- Access Control ----
    // One card, one page for each kind of list (14-acl.js reads `family`).
    { key: 'acl', title: 'Access lists', page: 'acl', needs: () => true,
      pages: { aclmac: { title: 'MAC-Based ACL', family: 'mac' }, acl: { title: 'IPv4-Based ACL', family: 'ip' }, aclv6: { title: 'IPv6-Based ACL', family: 'ipv6' } } },
    // The rules of each kind of list, and where the lists are bound (14-acl.js).
    { key: 'ace', title: 'Access list rules', page: 'ace', needs: () => true,
      pages: { acemac: { title: 'MAC-Based ACE Table', family: 'mac' }, ace: { title: 'IPv4-Based ACE Table', family: 'ip' }, acev6: { title: 'IPv6-Based ACE Table', family: 'ipv6' } } },
    { key: 'aclbind', title: 'ACL Binding', page: 'aclbindvlan', needs: () => true,
      pages: { aclbindvlan: { title: 'ACL Binding (VLAN) Table', view: 'vlan' }, aclbindport: { title: 'ACL Binding (Port) Table', view: 'port' } } },
    // What the deny rules dropped, from the Drops reader (39-drops.js).
    // The IPv4 rules in force on one port (49-acl-if.js).
    { key: 'aclif', title: 'IPv4 per interface ACL table', page: 'aclif', needs: () => true },
    // Who is on the switch now: this app's sessions, the switch's management
    // sessions and the 802.1X hosts.
    { key: 'auth', title: 'Signed in now', page: 'who', needs: () => true },
    // The sign-ins the switch refused, from the switch log's reader (38-switch-log.js).
    // Also the switch's own Login Protection Status page.
    { key: 'signins', title: 'Failed sign-ins', page: 'who', needs: () => true,
      pages: { who: {}, loginprot: { title: 'Login Protection Status' } } },
    // What the switch has open: connections and listening ports (38-switch-log.js).
    { key: 'conns', title: 'Open connections', page: 'who', needs: () => true,
      pages: { tcpudp: { title: 'TCP Service Table', view: 'tables' } } },

    // ---- Quality of Service ----
    // One reader (32-qos.js); each of the switch's QoS pages shows its part.
    // A part the switch's mode leaves out says why on its page.
    { key: 'qos', title: 'Settings and queues', page: 'qos', needs: () => true,
      pages: { qos: { title: 'QoS Properties', sections: ['QoS Properties'] },
        qosqueue: { title: 'Queue', sections: ['Queue'], empty: 'Shown while QoS is on. Change the mode on QoS Properties.' },
        qostcp: { title: 'TCP Congestion Avoidance', sections: ['TCP Congestion Avoidance'] },
        qoscos: { title: 'CoS/802.1p to Queue', sections: ['CoS/802.1p to Queue'], empty: 'Shown while QoS is on. Change the mode on QoS Properties.' },
        qosdscp: { title: 'DSCP to Queue', sections: ['DSCP to Queue'], empty: 'Shown while QoS is on. Change the mode on QoS Properties.' },
        qosvlanrate: { title: 'VLAN Ingress Rate Limit', sections: ['VLAN Ingress Rate Limit Table'] },
        qosiscsi: { title: 'iSCSI', sections: ['iSCSI', 'iSCSI Flow Table'] },
        qosbasic: { title: 'Global Settings', sections: ['Global Settings', 'DSCP Override Table'], empty: 'The trust mode and DSCP override are set here while the QoS mode is Basic. Change the mode on QoS Properties.' },
        qosadv: { title: 'Global Settings', sections: ['QoS Advanced Mode'], empty: 'Shown while the QoS mode is Advanced. Change the mode on QoS Properties.' },
        qosoop: { title: 'Out of Profile DSCP Mapping', sections: ['Out of Profile DSCP Mapping'], empty: 'Shown while the QoS mode is Advanced. Change the mode on QoS Properties.' },
        qosclass: { title: 'Class Mapping', sections: ['Class Mapping Table'], empty: 'Shown while the QoS mode is Advanced. Change the mode on QoS Properties.' },
        qospolicer: { title: 'Aggregate Policer', sections: ['Aggregate Policer Table'], empty: 'Shown while the QoS mode is Advanced. Change the mode on QoS Properties.' },
        qospolicy: { title: 'Policy Table', sections: ['Policy Table'], empty: 'Shown while the QoS mode is Advanced. Change the mode on QoS Properties.' },
        qospolclass: { title: 'Policy Class Maps', sections: ['Policy Class Map Table'], empty: 'Shown while the QoS mode is Advanced. Change the mode on QoS Properties.' },
        qosbind: { title: 'Policy Binding', sections: ['Policy Binding Table'], empty: 'Shown while the QoS mode is Advanced. Change the mode on QoS Properties.' } } },
    // Bandwidth and Egress Shaping Per Queue, from the same reader (49-bandwidth.js).
    { key: 'qosbw', title: 'Bandwidth', page: 'qosbw', untitled: true, needs: () => true },
    { key: 'qosqshape', title: 'Egress Shaping Per Queue', page: 'qosqshape', untitled: true, needs: () => true },
    { key: 'qosports', title: 'Interface Settings', page: 'qosports',
      needs: (s) => s.health && s.health.interfaces.length,
      pages: { qosports: { title: 'QoS Interface Setting Table', view: 'qos' }, qos: { title: 'Interface CoS Configuration Table', view: 'defcos' } } },

    // ---- Maintain ----
    // The configuration files: compare, versions and backup (13-config.js).
    // On Unsaved changes the card shows no title: the page title says it.
    { key: 'cfgfiles', title: 'Running compared with startup', page: 'config', needs: () => true,
      pages: { config: { untitled: true }, cfghist: { title: 'Versions' } } },
    { key: 'backup', title: 'Backup and tech-support', page: 'cfgdl', needs: () => true },
    // Firmware: the images and installing one (26-maint.js, key 'maint').
    { key: 'maint', title: 'Firmware Operations', page: 'firmware', needs: () => true },
    { key: 'fileops', title: 'File Operations', page: 'fileops', needs: () => true },
    { key: 'flash', title: 'File Directory', page: 'flash', needs: () => true },
    // Reboot is read with the firmware (the maint reader) but is its own page.
    { key: 'reboot', title: 'Reboot', page: 'reboot', needs: () => true },
    // Packet capture: driven by writes rather than the health poll.
    { key: 'capture', title: 'Capture Point Settings', page: 'capture', needs: () => true,
      pages: { capture: { title: 'Capture Point Settings', sections: ['Capture Point Settings Table'] }, capbuf: { title: 'Buffer File Operation', sections: ['Buffer File Operation', 'Export Capture'] } } },
    // The RSPAN VLAN, then the port mirroring sessions, both read with the
    // port defaults (51-link-pages.js, 28-port-features.js).
    { key: 'rspan', title: 'RSPAN VLAN', page: 'rspanvlan', needs: () => true },
    { key: 'mirror', title: 'Session Destinations', page: 'mirror', needs: () => true,
      pages: { mirror: { title: 'Session Destinations', sections: ['Session Destination Table'] }, mirrorsrc: { title: 'Session Sources', sections: ['Session Source Table'] } } },
    // RMON and sFlow, one reader (37-monitor.js, switch-monitor.js), each on
    // its own page as on the switch.
    { key: 'rmon', title: 'Alarms', page: 'monitor', needs: () => true,
      pages: { rmonhist: { title: 'History', sections: ['History Control Table'] }, rmonev: { title: 'Events', sections: ['Event Table', 'Event Log Table'] }, monitor: { title: 'Alarms', sections: ['Alarm Table'] } } },
    { key: 'sflow', title: 'sFlow Receivers', page: 'sflow', needs: () => true,
      pages: { sflow: { title: 'sFlow Receivers', sections: ['', 'sFlow Receiver Table'] }, sflowif: { title: 'sFlow Interface Settings', sections: ['', 'sFlow Interface Table'] } } },
    // Ping run by the switch itself (37-diagnostics.js), and the SNMP check
    // run from this app's PC (36-pages.js).
    { key: 'swping', title: 'Ping from the switch', page: 'ping', needs: () => true },
    { key: 'traceroute', title: 'Traceroute from the switch', page: 'traceroute', needs: () => true },
    { key: 'ping', title: 'SNMP check from this PC', page: 'ping', needs: () => true },
    // Blink a unit's lights to find it in the rack (43-stack.js).
    { key: 'locate', title: 'Locate Device', page: 'locate', untitled: true, needs: () => true }
  ];

  // The page a panel sits on. Custom OID panels are Overview's.
  const panelPage = (p) => { const d = p.kind === 'builtin' ? builtinDef(p.key) : null; return (d && d.page) || 'home'; };
  /** Whether a panel is a card on a page: its own page, or one its `pages` names. */
  const panelOnPage = (p, page) => {
    const d = p.kind === 'builtin' ? builtinDef(p.key) : null;
    if (!d) return page === 'home';
    return d.pages ? Object.prototype.hasOwnProperty.call(d.pages, page) : d.page === page;
  };

  const builtinDef = (key) => BUILTIN.find((b) => b.key === key);

  // Which health tables each panel actually shows, so one panel can be
  // refreshed without re-walking the whole switch. Overview, metrics and
  // findings describe the box as a whole, so they need a full collection.
  const PANEL_TABLES = {
    hardware: ['psus', 'fans', 'sensors', 'stack', 'inventory'],
    interfaces: ['interfaces', 'poe', 'poePorts', 'vlans', 'vlansCurrent', 'portModes', 'portL2L3', 'dot1xPortCfg', 'dot1xHostMode', 'dot1xPortMethod',
      'lagCreation', 'lagAgg', 'lagMembers', 'lagPortKey'],
    everyport: ['interfaces', 'poe', 'vlans', 'vlansCurrent', 'portModes', 'portL2L3', 'portAccessVlan', 'portNativeVlan', 'dot1xPortCfg', 'dot1xHostMode', 'voicePorts'],
    portchannels: ['interfaces', 'lagCreation', 'lagAgg', 'lagMembers', 'lagPortKey', 'portModes'],
    connected: ['cdp', 'lldp', 'lldpMed', 'bridgePorts', 'macTable'],
    arp: ['arpTable', 'macTable', 'interfaces', 'bridgePorts', 'vlans'],
    auth: ['mgmtSessions', 'sshSessions', 'telnetSessions', 'dot1xHosts', 'dot1xLocked',
      'dot1xHostStats', 'dot1xHostDiag', 'dot1xHostSession', 'vlans'],
    aaa: ['radiusServers', 'radiusStats', 'tacacsServers'],
    stp: ['stpPorts', 'stpExtPorts', 'mstpPorts', 'mstpInstances',
          'pvstPorts', 'pvstVlans', 'pvstInconsistencies', 'stpxInconsistencies'],
    // The panel's Refresh re-reads its own on-demand tables, not the whole switch.
    acl: ['aclNames', 'aclAces', 'aclTuples'],
    voice: ['voiceOUI', 'voiceLocalSrc', 'scalars'],
    dot1xhosts: ['dot1xHosts', 'dot1xLocked', 'dot1xHostStats', 'dot1xHostDiag', 'dot1xHostSession', 'interfaces']
  };
  // Design v4 draws every card open; only Health can hide a card (Arrange
  // this page). The layout generation a saved layout was made under
  // (restoreLayout): 3 is the v3 Overview (v1.19), 4 the rebuilt
  // Configuration (v1.20), 5 the section list (v2.0), 6 PoE on Health
  // under the front panel (v2.92).
  const LAYOUT_V = 6;

  function defaultPanels() {
    return BUILTIN.map((b) => ({
      id: 'b:' + b.key, kind: 'builtin', key: b.key,
      title: b.title, span: b.span, h: b.h,
      collapsed: false
    }));
  }

  /** Health's cards back in their first order, none hidden, readings added by hand removed (Arrange this page). */
  function resetLayout(s) {
    if (!s.host) return;
    s.panels = defaultPanels();
    s.renderedIds = null;
    fetch('/api/layout/' + encodeURIComponent(s.host), { method: 'DELETE' }).catch(() => {});
    appLog('info', 'Dashboard layout reset', { host: s.host });
    renderSwitch(s);
  }

  function initHealth(s) {
    s.panels = defaultPanels();
    s.interval = DEFAULT_INTERVAL;

    fillV3Menus(s);
    s.versionInput.addEventListener('change', () => updateVersionFields(s));
    s.v3Auth.addEventListener('change', () => updateVersionFields(s));
    s.v3Priv.addEventListener('change', () => updateVersionFields(s));
    updateVersionFields(s);
    s.targetForm.addEventListener('submit', (e) => { e.preventDefault(); startHealth(s); });
    s.refreshBtn.addEventListener('click', () => refreshAll(s));

    // The auto-refresh checkbox and interval input were removed from the UI;
    // their listeners are wired only when the elements exist, so the dashboard
    // keeps working as a manual Refresh-now view.
    if (s.intervalInput) {
      s.intervalInput.addEventListener('change', () => {
        const v = Math.max(5, Math.min(3600, parseInt(s.intervalInput.value, 10) || DEFAULT_INTERVAL));
        s.interval = v;
        s.intervalInput.value = v;
        saveLayout(s);
        // This now sets the SERVER's poll rate for this switch, so persist it to
        // state (the collector reloads per-switch intervals on a state change).
        saveState();
        if (s.autoTimer) startAuto(s);
      });
    }
    if (s.autoInput) {
      s.autoInput.addEventListener('change', () => {
        if (s.autoInput.checked) startAuto(s); else stopAuto(s);
      });
    }
  }

  // ---------- auto-refresh ----------
  /**
   * A one-second tick rather than one long timer, so the label can count
   * down: a silent gap gives no clue whether the page is live or stale.
   */
  function startAuto(s) {
    stopAuto(s, true);
    s.autoLeft = s.interval;
    paintAuto(s);
    s.autoTimer = setInterval(() => {
      s.autoLeft -= 1;
      if (s.autoLeft <= 0) { s.autoLeft = s.interval; refreshAll(s, true); }
      paintAuto(s);
    }, 1000);
    appLog('info', 'Auto-refresh on', {
      host: s.host, everySeconds: s.interval, panels: s.panels.length
    });
  }
  function stopAuto(s, keepChecked) {
    if (s.autoTimer) { clearInterval(s.autoTimer); s.autoTimer = null; }
    if (s.autoInput && !keepChecked) s.autoInput.checked = false;
    s.autoLeft = null;
    paintAuto(s);
  }
  function paintAuto(s) {
    if (!s.autoLabelEl) return;
    s.autoLabelEl.textContent = s.autoLeft == null ? 'Auto-refresh' : 'Refreshing in ' + s.autoLeft + 's';
  }

  /**
   * Refresh only what the user has asked for. `auto` restricts the work to
   * panels still marked for refresh -- the point of the per-panel toggle is
   * that an expensive walk can be left out of the loop while still being
   * refreshable by hand.
   */
  /** Refresh everything. Individual panels have their own button. */
  function refreshAll(s, auto) {
    if (!s.target) return;
    if (s.autoTimer) startAuto(s);   // any refresh restarts the countdown
    if (s.panels.some((p) => p.kind === 'builtin')) {
      // The browser no longer walks the switch on a timer - the server-side
      // collector owns periodic collection (SERVER-STANDARD §0). A periodic
      // refresh (auto) re-reads the server's latest snapshot; a manual Refresh
      // (auto=false) nudges the server to poll now, then shows the result.
      // Writes and on-demand loads still read the switch live - that is
      // user-initiated and must reflect at once (MODULE-STANDARD §B6).
      syncView(s, { nudge: !auto });
    }
    for (const p of s.panels) if (p.kind === 'oid') loadPanelData(s, p);
  }

  // The v3 menus come from the server so the two cannot drift apart: the
  // list of protocols the UI offers is exactly the list it can build a
  // session for.
  const V3_MENUS = { loaded: null };
  function loadV3Menus() {
    if (!V3_MENUS.loaded) {
      V3_MENUS.loaded = fetch('/api/snmp/v3-options')
        .then((r) => r.json())
        .catch(() => ({
          auth: [{ value: 'none', label: 'None' }, { value: 'sha', label: 'SHA' }],
          priv: [{ value: 'none', label: 'None' }, { value: 'aes128', label: 'AES-128' }]
        }));
    }
    return V3_MENUS.loaded;
  }

  function fillV3Menus(s) {
    loadV3Menus().then((menus) => {
      const fill = (sel, items, preferred) => {
        clear(sel);
        for (const it of items) {
          const o = document.createElement('option');
          o.value = it.value; o.textContent = it.label;
          sel.appendChild(o);
        }
        if (items.some((i) => i.value === preferred)) sel.value = preferred;
      };
      // A restored switch's methods were put on the form before the menus
      // had any options, so they did not stick: choose them now, or Save and
      // connect would send SHA / AES-128 in place of what was saved.
      const v3 = (s.target && s.target.v3) || {};
      fill(s.v3Auth, menus.auth, v3.authProtocol || 'sha');
      fill(s.v3Priv, menus.priv, v3.privProtocol || 'aes128');
      updateVersionFields(s);
    });
  }

  function updateVersionFields(s) {
    const v3 = s.versionInput.value === '3';
    s.communityField.classList.toggle('hidden', v3);
    s.v3Fields.classList.toggle('visible', v3);
    paintTransportNote(s);
    if (!v3) return;

    // Password fields only matter when the matching method is in use, and
    // the security level follows from the two choices rather than being a
    // third thing to get wrong.
    const auth = s.v3Auth.value !== 'none';
    const priv = s.v3Priv.value !== 'none';
    s.v3AuthKeyField.style.display = auth ? '' : 'none';
    s.v3PrivKeyField.style.display = priv ? '' : 'none';

    if (priv && !auth) {
      s.v3Level.textContent = 'Privacy requires authentication \u2014 choose an authentication method, or set privacy to None.';
      s.v3Level.style.color = 'var(--red)';
    } else {
      s.v3Level.textContent = 'Security level: ' +
        (auth && priv ? 'authPriv' : (auth ? 'authNoPriv' : 'noAuthNoPriv'));
      s.v3Level.style.color = '';
    }
  }
  /**
   * Say, where the credentials are chosen, what an SNMP write exposes. v1 and
   * v2c send the community string and every value written in the clear, and
   * so does v3 without privacy; anyone capturing the traffic between this PC
   * and the switch reads them. Stated once here rather than as a prompt on
   * every write, so it informs the choice without getting in the way of it.
   */
  function paintTransportNote(s) {
    if (!s.transportNote) return;
    const v3 = s.versionInput.value === '3';
    const priv = v3 && s.v3Priv && s.v3Priv.value !== 'none';
    s.transportNote.textContent = priv ? '' : (v3
      ? '\u26A0 Without privacy, values written to the switch travel unencrypted.'
      : '\u26A0 v' + s.versionInput.value + ' sends the community string and every value written unencrypted. SNMPv3 with privacy encrypts them.');
    s.transportNote.style.display = priv ? 'none' : '';
  }

  function buildTarget(s) {
    const t = {
      host: s.hostInput.value.trim(),
      port: parseInt(s.portInput.value, 10) || 161,
      version: s.versionInput.value
    };
    // A saved switch's secrets stay on the server (credentials.js): a field
    // left blank while it says "saved" is sent empty, and the server fills it
    // in from the switch named by `ref`.
    const saved = s.savedSecrets || {};
    if (s.savedId) t.ref = s.savedId;
    if (t.version === '3') {
      t.v3 = {
        username: s.v3User.value,
        authProtocol: s.v3Auth.value, authKey: s.v3AuthKey.value,
        privProtocol: s.v3Priv.value, privKey: s.v3PrivKey.value
      };
    } else if (s.communityInput.value || !saved.community) {
      t.community = s.communityInput.value || 'public';
    }
    return t;
  }

  function startHealth(s) {
    const t = buildTarget(s);
    if (!t.host) { showErr(s.targetError, 'Host is required.'); return; }
    showErr(s.targetError, '');
    if (sendToExistingTab(s, t)) return;
    // Verify the credentials are accepted before committing to the switch: one
    // SNMP GET of sysUpTime with the entered credentials. A bad community or
    // wrong v3 auth fails here, so the user gets an immediate, clear error
    // instead of an empty dashboard that silently never populates.
    const collectBtn = s.collectBtn;
    if (collectBtn) { collectBtn.disabled = true; collectBtn.dataset.label = collectBtn.textContent; collectBtn.textContent = 'Checking\u2026'; }
    fetch('/api/ping', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ target: t, explain: true }) })
      .then((r) => r.json())
      .then((res) => {
        if (collectBtn) { collectBtn.disabled = false; if (collectBtn.dataset.label) collectBtn.textContent = collectBtn.dataset.label; }
        if (!res || !res.reachable) {
          // The server says which part to fix: the v3 user or passwords, SNMP
          // on a switch that is there, or the address (signin_reason.go).
          showErr(s.targetError, res && res.reason ? res.reason : 'The switch did not answer with these credentials' +
            (res && res.error ? ' (' + res.error + ')' : '') + '. Check the host, SNMP version, and community or v3 settings.');
          return;
        }
        proceedHealth(s, t);
      })
      .catch((e) => {
        if (collectBtn) { collectBtn.disabled = false; if (collectBtn.dataset.label) collectBtn.textContent = collectBtn.dataset.label; }
        showErr(s.targetError, 'Could not reach the local server to verify credentials: ' + e.message);
      });
  }

  // Commit to the switch once its credentials are verified.
  function proceedHealth(s, t) {
    // Checked again: another tab may have added the same switch while this
    // one was waiting for its answer.
    if (sendToExistingTab(s, t)) return;
    s.target = t; s.host = t.host;
    s.sshHost.value = t.host;
    setTab(s, 'connecting', t.host);
    setSubtabMode(s, 'ready');
    startProbe(s);
    // The graphs start with whatever was recorded before, so a freshly
    // opened tab is not a blank hour.
    loadHistory(s);
    // Traps drive refreshes, so the stream opens with the switch rather
    // than with the panel: a linkDown while the Events panel is folded is
    // exactly the one that should still update the dashboard.
    startTrapStream(s);
    startSyslogStream(s);
    saveState();
    repaintConfig(s);
    startSyslogStream(s);
    loadSyslog(s);
    // First view: read the server's latest snapshot - no switch traffic. The
    // server owns the recurring collection, so opening a switch just displays
    // what it already has; syncView falls back to a one-off poll only if the
    // collector has no snapshot for this switch yet (e.g. just added). A manual
    // Refresh is the way to force a fresh poll.
    restoreLayout(s).then(() => syncView(s).then(() => { if (!s.autoTimer) startAuto(s); }).catch(() => { if (!s.autoTimer) startAuto(s); }));
  }

  // ---------- layout persistence ----------
  /**
   * Everything needed to put the app back as it was: which switches were
   * open and how to reach them. Saved whenever that set changes rather
   * than on a timer, so closing the browser mid-thought loses nothing.
   *
   * Credentials are part of it -- an app that restores your switches but
   * then asks for the community string has not restored anything. They are
   * encrypted at rest; see the note in Settings for what that means.
   */
  let stateSaveTimer = null;
  function saveState() {
    if (stateSaveTimer) clearTimeout(stateSaveTimer);
    // Adding a switch fires several of these in a row; one write will do.
    stateSaveTimer = setTimeout(() => {
      const list = [];
      const keys = new Set();
      for (const sw of allSwitches()) {
        if (sw.forgotten) continue;
        // Only a switch the app can reach over SNMP is remembered. A tab
        // that never got that far (a console session on a new tab, say)
        // was only ever a sign-in form, and opening it again next time
        // would just be a blank tab that will not go away.
        const key = switchKey(sw.target);
        if (!key || keys.has(key)) continue;
        keys.add(key);
        list.push({
          id: sw.savedId || undefined,
          host: sw.host || null,
          target: sw.target || null,
          // The per-switch poll interval drives the server's collector cadence
          // for this switch (SERVER-STANDARD §3), so it is saved with the switch.
          interval: Number(sw.interval) || null,
          // Manual product-line override (null = auto-detect). Decides the MIB
          // set and feature gating for this switch.
          productOverride: sw.productOverride || null,
          ssh: sw.sshUser && sw.sshUser.value ? {
            host: sw.sshHost.value || sw.host, port: Number(sw.sshPort.value) || 22,
            username: sw.sshUser.value, password: sw.sshPass.value
          } : null,
          console: sw.consoleTarget || null
        });
      }
      fetch('/api/state', {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ switches: list, activeId })
      }).catch((e) => appLog('warn', 'Could not save state', { message: e.message }));
    }, 400);
  }

  /**
   * Say plainly how credentials are kept. Somebody deciding whether to let
   * an app store a community string deserves the actual answer, not the
   * word "securely".
   */
  // The product card on the Settings page: shows the detected line and its
  // MIB-proven capabilities, and lets the user override the line (auto-detect
  // can be wrong or absent). The override is persisted and drives feature
  // gating and the MIB Explorer default. productPaint() is re-run whenever the
  // detected product changes (a health collection arrives).
  function initProductCard(s) {
    const paint = () => {
      if (!s.productSelect) return;
      if (PRODUCTS && !s.productSelect.options.length) {
        const auto = document.createElement('option');
        auto.value = ''; auto.textContent = 'Auto-detect';
        s.productSelect.appendChild(auto);
        for (const p of PRODUCTS.products) {
          const o = document.createElement('option');
          o.value = p.line; o.textContent = p.label; s.productSelect.appendChild(o);
        }
      }
      const detected = s.product && s.product.line;
      if (s.productSelect.options.length) {
        s.productSelect.options[0].textContent = 'Auto-detect' + (detected ? ' (' + detected + ')' : '');
      }
      s.productSelect.value = s.productOverride || '';
      const eff = effectiveProduct(s);
      if (s.productNote) {
        s.productNote.textContent = eff
          ? (eff.label + (s.productOverride ? ' — set manually' : (detected ? ' — detected from the switch' : ' — default')) + '.')
          : 'Product not detected yet — connect to the switch, or set it below.';
      }
    };
    s.productPaint = paint;
    if (s.productSelect) {
      s.productSelect.addEventListener('change', () => {
        s.productOverride = s.productSelect.value || null;
        appLog('info', 'Product line set', { host: s.host, product: effectiveProductLine(s), override: !!s.productOverride });
        saveState();
        paint();
        renderSwitch(s);   // re-evaluate panel visibility for the chosen product
      });
    }
    loadProducts().then(paint);
  }

  function initStorageCard(s) {
    const paint = () => {
      if (!s.storageNote) return;
      const info = storageInfo || {};
      s.storageNote.textContent = info.passphrase
        ? 'Switches and credentials are encrypted with a key derived from ' +
          'SBS_PASSPHRASE, which is never written to disk. Without that ' +
          'passphrase the saved file cannot be read.'
        : 'Switches and credentials are encrypted (AES-256-GCM) in state.enc, with the ' +
          'key in .state-key beside it, both readable only by your account. That protects ' +
          'them from backups, syncing and copied folders \u2014 not from someone already ' +
          'logged in as you. Set SBS_PASSPHRASE to require a passphrase instead.';
    };
    paint();
    s.storagePaint = paint;
    // Forget *this* switch: the card lives on a switch's settings page, so
    // clearing every saved switch from it would be a surprise.
    s.forgetBtn.addEventListener('click', () => {
      s.forgotten = true;
      saveState();
      appLog('info', 'Switch forgotten', { host: s.host });
      s.storageNote.textContent = s.host + ' will not be restored next time. It stays open ' +
        'now; using it again saves it again.';
      // A moment later the note goes back to describing the storage, so
      // the page does not sit on a stale confirmation.
      setTimeout(() => { s.forgotten = false; paint(); }, 8000);
    });
  }

  /**
   * The page was opened without the dashboard key (go/internal/dashkey):
   * every API call is refused, so say how to open it with the key instead
   * of showing an app that cannot do anything.
   */
  function showLockedOut() {
    const main = document.querySelector('main');
    if (!main) return;
    clear(main);
    const box = el('div', 'empty-state locked-out');
    box.setAttribute('role', 'alert');
    box.appendChild(el('h1', '', 'Open the dashboard from the app'));
    box.appendChild(el('p', '', 'This browser does not have the app\'s key yet, so the dashboard cannot load. ' +
      'Open it from the SBS Management Tool icon by the clock (Open the dashboard), or double-click the program again.'));
    box.appendChild(el('p', '', 'On a server, or for another computer: run the program with -link and open the address it prints.'));
    main.appendChild(box);
    const add = document.getElementById('new-switch');
    if (add) add.disabled = true;
  }

  /** Put back what was open last time. Resolves to 'locked' with no key. */
  function restoreState() {
    return fetch('/api/state').then((r) => {
      if (r.status === 401) return null;
      return r.json();
    }).then((body) => {
      if (body === null) {
        showLockedOut();
        return 'locked';
      }
      storageInfo = body.storage || null;
      for (const sw of switches.values()) if (sw.storagePaint) sw.storagePaint();
      if (body.unreadable) {
        appLog('warn', 'Saved state could not be decrypted; starting fresh', {});
        return false;
      }
      const saved = body.state;
      if (!saved || !Array.isArray(saved.switches) || !saved.switches.length) return false;
      // The server serves only switches with SNMP details, each once
      // (keepable, go/internal/api/state.go).
      for (const entry of saved.switches) {
        const sw = createSwitch();
        if (entry.ssh) {
          sw.sshHost.value = entry.ssh.host || '';
          sw.sshPort.value = entry.ssh.port || 22;
          sw.sshUser.value = entry.ssh.username || '';
          sw.sshEverConnected = !!entry.ssh.username;
        }
        sw.savedId = entry.id || null;
        sw.savedSecrets = entry.saved || {};
        showSavedSecrets(sw);
        if (entry.console) sw.consoleTarget = entry.console;
        sw.target = entry.target;
        sw.host = entry.host || entry.target.host;
        applyTargetToForm(sw, entry.target);
        setTab(sw, '', sw.host);
        // createSwitch has already run initHealth. Running it again wired a
        // second Save and connect handler, so changing a saved switch's
        // community or keys checked and saved everything twice.
        // The per-switch interval drives the server's poll rate for this
        // switch, so restore it from saved state (overriding the default
        // initHealth set) and reflect it in the control.
        if (Number.isFinite(entry.interval)) {
          sw.interval = entry.interval;
          if (sw.intervalInput) sw.intervalInput.value = entry.interval;
        }
        if (entry.productOverride) { sw.productOverride = entry.productOverride; if (sw.productPaint) sw.productPaint(); }
        setSubtabMode(sw, 'ready');
        startProbe(sw);
        // Reopen = display the server's last poll (no SNMP); syncView
        // auto-polls only if there is no snapshot for this switch yet.
        restoreLayout(sw).then(() => syncView(sw).then(() => { if (!sw.autoTimer) startAuto(sw); }).catch(() => { if (!sw.autoTimer) startAuto(sw); }));
      }
      appLog('info', 'Restored the previous session', { switches: saved.switches.length });
      return true;
    }).catch((e) => {
      appLog('warn', 'Could not read saved state', { message: e.message });
      return false;
    });
  }

  /** Put a saved target back on the SNMP form, so Settings shows it. */
  function applyTargetToForm(s, target) {
    s.hostInput.value = target.host || '';
    s.portInput.value = target.port || 161;
    s.versionInput.value = target.version || '2c';
    if (target.community) s.communityInput.value = target.community;
    if (target.v3) {
      s.v3User.value = target.v3.username || '';
      if (target.v3.authProtocol) s.v3Auth.value = target.v3.authProtocol;
      if (target.v3.authKey) s.v3AuthKey.value = target.v3.authKey;
      if (target.v3.privProtocol) s.v3Priv.value = target.v3.privProtocol;
      if (target.v3.privKey) s.v3PrivKey.value = target.v3.privKey;
    }
    updateVersionFields(s);
  }

  /**
   * The server never sends a saved secret back (credentials.js), so each
   * secret field of a restored switch is left empty and says so. Typing in
   * it replaces the saved value; leaving it blank keeps it.
   */
  function showSavedSecrets(s) {
    const saved = s.savedSecrets || {};
    const mark = (input, has) => {
      if (!input || !has) return;
      input.value = '';
      input.placeholder = 'saved \u2014 leave blank to keep';
      input.required = false;
    };
    mark(s.communityInput, saved.community);
    mark(s.v3AuthKey, saved.authKey);
    mark(s.v3PrivKey, saved.privKey);
    mark(s.sshPass, saved.sshPassword);
  }

  let storageInfo = null;

  function saveLayout(s) {
    if (!s.host) return;
    const panels = s.panels.map((p) => ({
      id: p.id, kind: p.kind, key: p.key, title: p.title,
      oid: p.oid, op: p.op, span: p.span, h: p.h, collapsed: false, hidden: !!p.hidden,
      // Saved under the v3 layout (v1.19): see restoreLayout.
      v: LAYOUT_V
    }));
    fetch('/api/layout/' + encodeURIComponent(s.host), {
      method: 'PUT', headers: { 'Content-Type': 'application/json' },
      // The console port belongs to the switch, not to the app: which
      // cable goes to which device is exactly the thing worth remembering
      // per switch rather than globally.
      body: JSON.stringify({
        panels,
        refresh: { interval: s.interval, on: !!s.autoTimer },
        console: s.consoleTarget || null
      })
    }).catch((e) => appLog('warn', 'Could not save layout', { message: e.message }));
  }

  function restoreLayout(s) {
    if (!s.host) return Promise.resolve();
    return fetch('/api/layout/' + encodeURIComponent(s.host))
      .then((r) => r.json())
      .then((body) => {
        const l = body && body.layout;
        if (!l) return;
        if (l.console && l.console.path) {
          s.consoleTarget = l.console;
          applyConsoleChoice(s);
        }
        if (!Array.isArray(l.panels) || !l.panels.length) return;
        // Drop panels this version no longer knows about, so a layout
        // saved before Configuration moved to its own page does not
        // resurrect an empty box.
        s.panels = l.panels.filter((pn) => pn.kind !== 'builtin' || builtinDef(pn.key));
        // A built-in's title is the app's, not the layout's: a renamed panel
        // shows its new name.
        for (const pn of s.panels) if (pn.kind === 'builtin') pn.title = builtinDef(pn.key).title;
        // Design v4 (v2.0) has no folded cards: a layout from before it
        // opens every card, keeping its order and anything added by hand.
        for (const pn of s.panels) pn.collapsed = false;
        // A layout saved before a panel existed would otherwise hide it
        // forever. Anything missing is inserted where it belongs in the
        // default order rather than dumped at the end.
        const have = new Set(s.panels.filter((pn) => pn.kind === 'builtin').map((pn) => pn.key));
        BUILTIN.forEach((b, i) => {
          if (have.has(b.key)) return;
          const fresh = { id: 'b:' + b.key, kind: 'builtin', key: b.key, title: b.title,
            span: b.span, h: b.h, collapsed: false };
          // Sit it after the last default-order panel that precedes it.
          let at = s.panels.length;
          for (let j = 0; j < s.panels.length; j++) {
            const idx = BUILTIN.findIndex((x) => x.key === s.panels[j].key);
            if (idx >= 0 && idx > i) { at = j; break; }
          }
          s.panels.splice(at, 0, fresh);
          appLog('info', 'Added a panel that postdates the saved layout',
            { host: s.host, panel: b.title });
        });
        // Before v2.92 PoE sat on Drops and hardware: a layout saved then
        // has it after Health's own cards. Put it under the front panel once;
        // a layout saved since keeps wherever it was arranged.
        if (s.panels.some((pn) => pn.kind === 'builtin' && (pn.v || 0) < 6)) {
          const i = s.panels.findIndex((pn) => pn.key === 'poedetail');
          const f = s.panels.findIndex((pn) => pn.key === 'frontpanel');
          if (i >= 0 && f >= 0) {
            const [poe] = s.panels.splice(i, 1);
            s.panels.splice(s.panels.findIndex((pn) => pn.key === 'frontpanel') + 1, 0, poe);
          }
        }
        if (l.refresh && l.refresh.interval) {
          s.interval = l.refresh.interval;
          if (s.intervalInput) s.intervalInput.value = l.refresh.interval;
        }
        appLog('info', 'Restored saved dashboard layout', { host: s.host, panels: s.panels.length });
      })
      .catch(() => { /* no saved layout is fine */ });
  }

  // ---------- data ----------
  /**
   * One spinner, in the middle of the page. It floats over whatever is
   * already there rather than replacing it, so a refresh does not blank
   * the dashboard you were reading, and there is nothing to read from it
   * beyond "working".
   */
  /**
   * Read everything now (App Settings, under Reading) while a full read runs:
   * greyed out and saying so, since the page's spinner is on Health.
   */
  function readBusy(s, on) {
    const b = s.refreshBtn;
    if (!b) return;
    b.disabled = on;
    b.textContent = on ? 'Reading\u2026' : 'Read everything now';
  }

  function showSpinner(s, on) {
    const host = s.views.overview;
    if (!host) return;
    let el_ = host.querySelector('.poll-spinner');
    if (on) {
      if (!el_) {
        el_ = el('div', 'poll-spinner');
        el_.appendChild(el('div', 'spinner'));
        host.appendChild(el_);
      }
    } else if (el_) {
      el_.remove();
    }
  }

  /**
   * A quiet reachability check, separate from the health poll. One GET of
   * sysUpTime every 30 seconds is about as small as SNMP gets, so it can
   * run regardless of whether auto-refresh is on -- the question "is this
   * switch still there" should not cost a full collection to answer.
   *
   * The uptime it returns doubles as a reboot detector: an uptime lower
   * than the last one means the switch restarted between probes.
   */
  const PROBE_MS = 30000;

  /**
   * Every reading the app takes becomes a point on the graphs, whether it
   * came from the 30-second probe or from a full collection. A refresh you
   * asked for is as real a sample as one taken on a timer, and dropping it
   * would leave visible gaps in the line.
   *
   * An hour is kept. At one point per probe that is 120 samples; manual
   * refreshes add more, so the cap is generous and the window is trimmed
   * by time rather than by count.
   */
  /**
   * How much history the browser holds. The graphs read from this, so it
   * has to be long enough for the longest range on offer -- trimming to an
   * hour would quietly discard the week that was just fetched, and the
   * graph would draw a day while its label claimed a week.
   *
   * Bounded by count as well as by age: a switch left open for a month
   * should not grow an array without limit.
   */
  const HISTORY_MS = 8 * 24 * 60 * 60 * 1000;
  const HISTORY_MAX = 25000;

  // History is persisted by the server-side collector now (SERVER-STANDARD §6),
  // so the browser no longer batches or POSTs samples - it reads history back
  // with loadHistory. recordSample keeps only an in-memory point for an instant
  // graph update after a live write-settle walk.

  /** Seed the graphs from what was recorded before this tab existed.
   *  windowMs semantics: a positive number is a lookback window; 0 means
   *  "all history" (no cutoff); undefined/null means "use the default 24h".
   *  These must stay distinct — collapsing 0 into the default is what made
   *  "All" quietly request only 24 hours, so it showed less than "7 days". */
  function loadHistory(s, windowMs) {
    if (!s.host) return Promise.resolve();
    const since = (windowMs === 0)
      ? 0
      : (Number.isFinite(windowMs) && windowMs > 0 ? windowMs : 24 * 60 * 60 * 1000);
    return fetch('/api/history?host=' + encodeURIComponent(s.host) + '&since=' + since)
      .then((r) => r.json())
      .then((body) => {
        const kept = (body.samples || []).filter((x) => Number.isFinite(x.t));
        if (!kept.length) return;
        // Anything already sampled in this tab wins: it is the same data
        // and merging duplicates would draw the same minute twice.
        const newest = kept[kept.length - 1].t;
        const mine = (s.history || []).filter((x) => x.t > newest);
        s.history = kept.concat(mine);
        repaintPanel(s, 'metrics');
      })
      .catch(() => { /* graphs simply start from now */ });
  }

  function recordSample(s, values) {
    const num = (v) => (v === null || v === undefined || v === '' ? null : Number(v));
    const sample = {
      t: Date.now(),
      cpu: num(values.cpu), poeW: num(values.poeW), cpuPps: num(values.cpuPps)
    };
    if (sample.cpu === null && sample.poeW === null && sample.cpuPps === null) return;
    s.history = s.history || [];
    // A collection and a probe can land within a moment of each other;
    // two points at the same instant say nothing the first did not.
    const last = s.history[s.history.length - 1];
    if (last && sample.t - last.t < 1000) s.history.pop();
    s.history.push(sample);
    // No POST: the server-side collector persists history now. This local push
    // only gives the graph an instant point after a live write-settle walk;
    // loadHistory reconciles it against the server's store.
    const cutoff = sample.t - HISTORY_MS;
    while (s.history.length && (s.history[0].t < cutoff || s.history.length > HISTORY_MAX)) {
      s.history.shift();
    }
    repaintPanel(s, 'metrics');
  }

  function startProbe(s) {
    stopProbe(s);
    if (!s.target) return;
    s.probeTimer = setInterval(() => probeOnce(s), PROBE_MS);
  }

  function stopProbe(s) {
    if (s.probeTimer) { clearInterval(s.probeTimer); s.probeTimer = null; }
  }

  function probeOnce(s) {
    if (!s.target || s.probing) return;
    // Hold the reachability probe too while a write is in flight, so nothing
    // adds frames while the switch is busy writing its configuration.
    if (s.writeBusy) return;
    s.probing = true;
    // Reachability comes from the SERVER's view - it polls the switch; the
    // browser no longer pings it. Reboot is detected and logged server-side
    // (an event), so the browser only reacts to the up/down transition here.
    fetch('/api/collector/status')
      .then((r) => r.json())
      .then((body) => {
        s.probing = false;
        const row = (body.switches || []).find((x) => x.host === s.host);
        if (!row) { paintReachability(s); return; }
        const was = s.reachable;
        s.reachable = !!row.reachable;
        s.probeMs = row.probeMs != null ? row.probeMs : s.probeMs;
        s.probeUptime = row.uptime != null ? row.uptime : s.probeUptime;
        s.probeAt = row.at || Date.now();
        repaintPanel(s, 'metrics');
        if (was === false && s.reachable) {
          appLog('info', 'Switch is answering again', { host: s.host });
          syncView(s);   // repaint from the now-fresh snapshot
        } else if (was !== false && !s.reachable) {
          appLog('warn', 'Switch stopped answering SNMP', { host: s.host, error: row.error });
        }
        paintReachability(s);
      })
      .catch(() => { s.probing = false; });
    // Keep the metric graph current from the server's authoritative history.
    loadHistory(s, s.graphRange);
  }

  /** Unreachable overrides the health verdict: stale data is not health. */
  function paintReachability(s) {
    if (!s.subtabs) return;
    if (s.reachable === false) {
      subDot(s, 'overview', 'err');
      subTint(s, 'overview', 'critical');
      setTab(s, 'critical');
      if (s.healthStatus) s.healthStatus.textContent = 'Not answering SNMP';
      paintShell(s);
    } else if (s.health) {
      applyHealthState(s, overallSeverity(s));
    }
  }

  /**
   * Traps: what the switch chose to interrupt us about. Same shape as the
   * syslog panel -- a live list that fills as things happen -- because it
   * answers the same kind of question and there is no reason for it to
   * look different.
   */
  /** Live delivery, so a trap appears the moment the switch sends it. */
  function startTrapStream(s) {
    if (s.trapStream || !s.host) return;
    try {
      s.trapStream = new EventSource('/api/traps/stream?host=' + encodeURIComponent(s.host));
    } catch (e) { return; }
    s.trapStream.onmessage = (ev) => {
      let m;
      try { m = JSON.parse(ev.data); } catch (e) { return; }

      // Keep the held copy current, not just the table. The trap-driven
      // refresh repaints the panel a moment later, and a repaint from a
      // stale copy would erase the very trap that caused it.
      if (s.traps && Array.isArray(s.traps.messages)) {
        s.traps.messages.unshift(m);
        s.traps.total = (s.traps.total || 0) + 1;
        if (s.traps.messages.length > 300) s.traps.messages.pop();
      }
      // Traps are off by default in the Events view. The held copy above is
      // kept current regardless (so the count is right and ticking Traps on
      // shows them immediately), but a live row is only inserted into the table
      // when traps are actually being shown - otherwise a hidden trap would pop
      // in and then vanish on the next repaint.
      // The list pages (30 a page), so a shown trap repaints it rather than
      // slipping a row into the page on screen.
      const showTraps = !s.eventSources || s.eventSources.trap;
      if (showTraps && s.traps) repaintSyslog(s);
      // A trap is the switch saying something changed; act on it regardless of
      // whether it is shown.
      onTrap(s, m);
    };
  }

  /**
   * A trap says something changed. Use it as a *trigger* to re-read the
   * part of the switch it concerns, not as the value itself.
   *
   * The distinction matters. A trap is UDP with no retransmission, and it
   * only arrives at all if the switch has been configured to send it, so a
   * counter maintained from traps drifts silently the moment one is
   * dropped and is simply absent on a switch nobody has configured. Polling
   * stays the source of truth; traps decide *when* to poll, which is where
   * the saving is -- the dashboard reacts in a second instead of waiting
   * out the refresh interval, and the interval itself can be long because
   * anything urgent announces itself.
   *
   * Which part a trap concerns is decided once, on the server
   * (trap-refresh.js), and arrives on the trap as `refresh`: health tables,
   * server-side panels, or everything. The server re-reads that part for the
   * same trap; the page asks for that read (/api/collect/refresh), so the
   * switch is read once however many pages are open, and the snapshot is
   * current for the next one to open.
   *
   * Refreshes are coalesced: a switch reloading sends a burst of linkUps
   * and re-reading the interface table once at the end is enough.
   */
  function onTrap(s, m) {
    const r = m && m.refresh;
    if (!r || !s.target) return;
    const tables = r.tables || [], modules = r.modules || [], ports = r.ports || [];
    const portNames = r.portNames || [], portTables = r.portTables || [];
    // When the app just made an interface change itself, the resulting port
    // bounce (and its link / 802.1X / spanning-tree traps) is expected and the
    // editor does its own targeted re-read. Don't add a reactive one on top.
    if (!r.full && (tables.length || portTables.length) && s._ifWriteUntil && Date.now() < s._ifWriteUntil) return;
    if (r.full) {
      appLog('info', 'Trap reports a change to the whole switch; re-reading everything', { host: s.host, trap: m.name });
    }
    scheduleTrapRefresh(s, { full: !!r.full, tables, modules, ports, portNames, portTables });
  }

  // A flapping link must not turn into a collection per flap. The server
  // keeps the same floor; asking a little after it starts its own read means
  // the page joins that read rather than queueing another.
  const TRAP_REFRESH_FLOOR_MS = 10000;
  const TRAP_REFRESH_DELAY_MS = 2500;

  function scheduleTrapRefresh(s, part) {
    const p = s.trapPending = s.trapPending ||
      { full: false, tables: new Set(), modules: new Set(), ports: new Set(), portNames: new Set(), portTables: new Set() };
    if (part.full) p.full = true;
    for (const k of ['tables', 'modules', 'ports', 'portNames', 'portTables']) for (const v of part[k] || []) p[k].add(v);
    if (s.trapRefreshTimer) return;
    const since = Date.now() - (s.lastTrapRefresh || 0);
    const wait = Math.max(TRAP_REFRESH_DELAY_MS, TRAP_REFRESH_FLOOR_MS - since);
    s.trapRefreshTimer = setTimeout(() => {
      s.trapRefreshTimer = null;
      s.lastTrapRefresh = Date.now();
      const part = { tables: Array.from(p.tables), modules: Array.from(p.modules), ports: Array.from(p.ports),
        portNames: Array.from(p.portNames), portTables: Array.from(p.portTables) };
      const full = p.full;
      s.trapPending = null;
      appLog('info', 'Refreshed after a trap', { host: s.host,
        scope: full ? 'everything' : part.tables.concat(part.modules, part.portTables.map((t) => t + ' for ' +
          part.ports.concat(part.portNames).join('/'))).join(', ') });
      trapRefresh(s, full ? { full: true } : part);
    }, wait);
  }

  // Ask the server for its re-read of the part a trap named and show it.
  function trapRefresh(s, part) {
    return fetch('/api/collect/refresh', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(Object.assign({ target: s.target }, part)) })
      .then((r) => r.json())
      .then((b) => {
        if (!b || b.error) return;
        if (b.full) { if (b.data) applyFullHealth(s, b.data); return; }
        const keys = (b.keys || []).slice();
        if (s.health) for (const k of keys) s.health[k] = b.tables[k];
        // Single ports (a link trap that named its port): patch those rows.
        let portsChanged = false;
        if (s.health && Array.isArray(s.health.interfaces) && keys.indexOf('interfaces') < 0) {
          for (const [ix, cols] of Object.entries(b.ports || {})) {
            const row = s.health.interfaces.find((x) => String(x.index) === String(ix));
            if (row) { Object.assign(row, cols); portsChanged = true; }
          }
        }
        if (portsChanged) keys.push('interfaces');
        // Rows of per-port tables read for the named ports: replace those rows.
        if (s.health) {
          for (const [k, rows] of Object.entries(b.rows || {})) {
            const held = Array.isArray(s.health[k]) ? s.health[k].slice() : [];
            for (const r of rows) {
              const i = held.findIndex((x) => String(x.index) === String(r.index));
              if (i >= 0) held[i] = r; else held.push(r);
            }
            s.health[k] = held;
            if (keys.indexOf(k) < 0) keys.push(k);
          }
        }
        if (keys.length && s.health) applyPartialHealth(s, keys);
        if (b.modules && Object.keys(b.modules).length) modulesApply(s, b.modules, b.scalars);
      })
      .catch(() => {});
  }

  // Re-read just ONE interface's row (admin/oper status and operational speed)
  // with a handful of GETs, update it in s.health.interfaces, and repaint the
  // interfaces panel. Used after the app changes one port (speed/duplex/auto-
  // neg/admin/PoE) so the table reflects the new state without re-walking every
  // port. The port may renegotiate for a moment, so this is normally called a
  // couple of seconds after the change.
  const RLIF_COLS = {
    rlifPresentAdminStatus: '1.3.6.1.4.1.9.6.1.101.54.43.1.7',
    rlifPresentOperStatus: '1.3.6.1.4.1.9.6.1.101.54.43.1.8',
    rlifPresentHighSpeed: '1.3.6.1.4.1.9.6.1.101.54.43.1.37'
  };
  function refreshOnePort(s, ifIndex, reactive) {
    if (!s.target || ifIndex === null || ifIndex === undefined) return Promise.resolve();
    // A reactive (trap-driven) read is skipped while a write is in progress, so
    // an unrelated port's link trap can't fire a GET mid-write. Deliberate
    // post-edit re-reads pass reactive=false and always run.
    if (reactive && s.writeBusy) return Promise.resolve();
    const oids = Object.values(RLIF_COLS).map((o) => o + '.' + ifIndex);
    return apiPost('/api/snmp/get', { target: s.target, oids })
      .then(({ body }) => {
        if (!body || body.error || !s.health || !Array.isArray(s.health.interfaces)) return;
        const row = s.health.interfaces.find((x) => String(x.index) === String(ifIndex));
        if (!row) return;
        const wanted = new Set(Object.keys(RLIF_COLS));
        let changed = false;
        for (const vb of (body.results || [])) {
          if (vb.error) continue;
          // Prefer the resolved column name from the server; fall back to the
          // OID's second-to-last arc mapped through RLIF_COLS.
          let name = vb.column;
          if (!name || !wanted.has(name)) {
            const parts = String(vb.oid || '').split('.');
            const colOid = parts.slice(0, -1).join('.');
            name = Object.keys(RLIF_COLS).find((k) => RLIF_COLS[k] === colOid);
          }
          if (!name || !wanted.has(name)) continue;
          row[name] = (vb.display !== undefined && vb.display !== null && vb.display !== String(vb.value))
            ? { value: vb.value, display: vb.display } : { value: vb.value };
          changed = true;
        }
        if (changed) portRowChanged(s, ifIndex);
      })
      .catch(() => {});
  }

  // One port's row in s.health.interfaces changed: show it everywhere the
  // port is drawn. The keyed interfaces panel patches only that row (the shut
  // button flips in place), the front panel is redrawn, and whoever is
  // watching the port (its open popout, s._portWatch) is told.
  function portRowChanged(s, ifIndex) {
    const ip = s.panels && s.panels.find((x) => x.kind === 'builtin' && x.key === 'interfaces' && x._body);
    if (!ip || !reconcilePanelInPlace(s, ip)) repaintPanel(s, 'interfaces');
    repaintPanel(s, 'frontpanel');
    for (const fn of Array.from(s._portWatch || [])) { try { fn(ifIndex); } catch (e) { /* a closed popout */ } }
  }

  // The switch just answered a shut down or turn on (/api/port/admin: admin
  // 1 up, 2 down, and the link it reports): show that at once, before the
  // re-read that follows, so the button and the front panel never lag the write.
  function adoptPortAdmin(s, ifIndex, body) {
    const row = s.health && Array.isArray(s.health.interfaces) && s.health.interfaces.find((x) => String(x.index) === String(ifIndex));
    if (!row || !body || (body.admin !== 1 && body.admin !== 2)) return;
    row.rlifPresentAdminStatus = { value: body.admin, display: body.admin === 1 ? 'up' : 'down' };
    if (body.admin === 2) row.rlifPresentOperStatus = { value: 2, display: 'down' };
    portRowChanged(s, ifIndex);
  }

  // Re-read specific SCALAR objects (by name -> base OID, instance .0) with a
  // single batched GET and update s.health.scalars in place. Targeted panel
  // refreshes skip scalars, so any setting stored as a scalar must be re-read
  // this way after a write. Light (one GET) and exact. Reusable for any future
  // scalar-based settings.
  // Call after any config-changing write. Immediately re-reads the cheap
  // running-vs-startup scalar so the "unsaved" badge updates at once (rather
  // than waiting for the next health poll), and - if the config comparison
  // overlay is open - auto-refreshes the line diff so the panel shows what
  // changed. The expensive TFTP diff is only pulled when the overlay is open,
  // and debounced so a burst of changes triggers one refresh, not many.
  // Call this after EVERY successful configuration change, from any module.
  // Pass the control(s) the user changed (a single node, or an array) and they
  // are highlighted so the change is felt; omit them if there is no on-screen
  // control to highlight (e.g. a row that vanishes). This one call is the single
  // place that (a) flips the "unsaved" badge and (b) runs the changed-field
  // highlight - so any new or existing module gets BOTH behaviours consistently
  // just by calling markConfigDirty(s, theChangedControls) on success.
  // Repaint the panels that show the "Config saved" badge. The badge card lives
  // in the METRICS panel (the summary panel also reads the scalar for its
  // identical-configs logic), so both must repaint for the badge to flip
  // instantly - repainting only 'summary'/'health' left the visible badge stale
  // until the next full poll (now 300s), which is why it felt slow.
  function repaintConfigBadge(s) {
    for (const key of ['metrics', 'summary']) {
      const p = s.panels && s.panels.find((x) => x.kind === 'builtin' && x.key === key && x._body);
      if (p) repaintPanel(s, key);
    }
    // The saved-config scalar feeds the overall severity (via liveAlerts), so the
    // Attention tab/hero badge must re-evaluate too - otherwise a save clears the
    // summary banner but leaves "Attention" stuck with nothing to explain it.
    if (s.health) applyHealthState(s, overallSeverity(s));
  }

  function markConfigDirty(s, changed) {
    if (!s || !s.target) return;
    // Highlight the changed control(s). Accepts a node, an array, or nothing.
    if (changed) { if (Array.isArray(changed)) flashValues(changed); else flashValue(changed); }
    const repaintBadge = () => repaintConfigBadge(s);
    // A change we just made means running now differs from startup, full stop -
    // so flip the badge to "unsaved" immediately and treat that as AUTHORITATIVE.
    // We deliberately do NOT follow up with a background scalar read: on this
    // firmware the rlRunningCDBequalToStartupCDB flag updates at different speeds
    // for different setting types (fast for interface settings, lagging for
    // 802.1X), so a confirming read could momentarily return "saved" and revert
    // the badge - exactly the inconsistency seen. The badge stays "unsaved"
    // until a save (which sets it back optimistically), which is always correct:
    // a write cannot leave running identical to startup.
    if (s.health && s.health.scalars) {
      s.health.scalars.rlRunningCDBequalToStartupCDB = { value: 2, display: 'false', oid: '1.3.6.1.4.1.9.6.1.101.1.13.0' };
      repaintBadge();
    }
    // The line-by-line diff requires pulling BOTH full configs over TFTP, which
    // is a copy operation on the switch - the single most CPU-heavy thing we can
    // ask of it. Doing that automatically on every change (even debounced) was
    // the dominant load. So we do NOT auto-fetch here. If the config comparison
    // overlay is open, mark its current diff as stale and show a one-click
    // "refresh" affordance; the user pulls the fresh diff only when they want it.
    if (s.cfgOverlay && s.cfgOverlay.classList.contains('open')) {
      s.cfgStale = true;
      repaintConfig(s);
    }
  }

  function refreshScalars(s, nameToOid) {
    const names = Object.keys(nameToOid || {});
    if (!s.target || !names.length) return Promise.resolve();
    const oids = names.map((n) => nameToOid[n] + '.0');
    return apiPost('/api/snmp/get', { target: s.target, oids })
      .then(({ body }) => {
        if (!body || body.error || !s.health) return;
        s.health.scalars = s.health.scalars || {};
        // Map each returned varbind back to its scalar NAME via the OID.
        const oidToName = {};
        for (const n of names) oidToName[nameToOid[n]] = n;
        for (const vb of (body.results || [])) {
          if (vb.error) continue;
          const base = String(vb.oid || '').replace(/\.0$/, '');
          const name = oidToName[base] || vb.column;
          if (!name) continue;
          // Always keep a display string: some panels read .display directly,
          // so dropping it (when display equals the raw value) left them blank.
          const disp = (vb.display !== undefined && vb.display !== null) ? vb.display : String(vb.value);
          s.health.scalars[name] = { value: vb.value, display: disp };
        }
      })
      .catch(() => {});
  }

  // Light re-read of just the port-channel (LAG) tables, merged into s.health,
  // then repaint the interfaces panel. Returns the total member count across
  // all channels (so a caller can tell whether a channel has re-formed). Keeps
  // the switch load minimal - only the small LAG tables are walked.
  function refreshLagTables(s) {
    const tables = ['lagCreation', 'lagAgg', 'lagMembers', 'lagPortKey'];
    return fetch('/api/health', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: s.target, only: tables }) })
      .then((r) => r.json())
      .then((body) => {
        if (!body || body.error) return 0;
        for (const key of body.keys || []) if (s.health) s.health[key] = body[key];
        const ip = s.panels.find((p) => p.kind === 'builtin' && p.key === 'portchannels');
        // Preserve the page scroll position across the repaint so a channel
        // change does not jump the user to the top of the panel.
        const restoreLag = scrollKeeper(s);
        // Reconcile in place (keyed) so a channel change patches only the rows
        // that changed - no teardown, no scroll jump; fall back to full repaint.
        if (ip && ip._body) { if (!reconcilePanelInPlace(s, ip)) repaintPanel(s, 'portchannels'); }
        restoreLag();
        // Count CONFIGURED members across all channels: ports whose actor admin
        // key points at a real aggregator (not their own ifIndex / 0). This
        // reflects configured membership even when a member link is down (the
        // active bitmap would miss those).
        let total = 0;
        const dvv = (c) => (c && (c.display !== undefined && c.display !== null && c.display !== '') ? c.display : (c && c.value !== undefined ? c.value : ''));
        for (const r of (s.health && s.health.lagPortKey) || []) {
          const k = String(dvv(r.dot3adAggPortActorAdminKey) || '').replace(/[,\s]/g, '');
          if (k && k !== '0' && k !== String(r.index)) total++;
        }
        return total;
      })
      .catch(() => 0);
  }

  // Walk only the named tables and merge into s.health, then repaint affected
  // panels. Used by trap-driven refreshes that need just a couple of tables.
  // Which built-in panels depend on which health tables, so a targeted refresh
  // repaints only the panels that actually changed - avoids reflowing (and
  // visually jolting) unrelated panels on every small update.
  const PANEL_TABLE_DEPS = {
    interfaces: ['interfaces', 'poe', 'lagAgg', 'lagMembers', 'lagCreation', 'lagPortKey', 'bridgePorts', 'dot1xPortCfg', 'dot1xPortMethod', 'dot1xHostMode', 'vlans', 'vlansCurrent', 'portModes', 'portL2L3', 'portAccessVlan', 'portNativeVlan', 'sviAddrs'],
    vlans: ['vlans', 'vlansCurrent', 'interfaces', 'sviAddrs', 'portModes', 'portL2L3'],
    voice: ['voiceOUI', 'voiceLocalSrc', 'scalars'],
    everyport: ['interfaces', 'poe', 'vlans', 'vlansCurrent', 'portModes', 'portL2L3', 'portAccessVlan', 'portNativeVlan', 'dot1xPortCfg', 'dot1xPortMethod', 'dot1xHostMode', 'lagPortKey', 'voicePorts'],
    portchannels: ['interfaces', 'lagAgg', 'lagMembers', 'lagCreation', 'lagPortKey', 'portModes', 'portAccessVlan', 'portNativeVlan', 'scalars'],
    summary: ['vlans', 'interfaces', 'sviAddrs', 'scalars', 'poe'],
    auth: ['mgmtSessions', 'sshSessions', 'telnetSessions', 'dot1xHosts', 'dot1xLocked'],
    aaa: ['radius', 'tacacs', 'radiusServers', 'radiusStats', 'tacacsServers', 'scalars'],
    connected: ['macTable', 'interfaces', 'bridgePorts', 'dot1xHosts'],
    arp: ['arpTable', 'macTable', 'interfaces', 'vlans'],
    stp: ['stpPorts', 'stpExtPorts', 'interfaces', 'bridgePorts', 'mstpPorts', 'mstpInstances',
          'pvstPorts', 'pvstVlans', 'pvstInconsistencies', 'stpxInconsistencies'],
    // IPv4 tables, and the interfaces the IPv6 part names.
    routing: ['sviAddrs', 'interfaces', 'vlans', 'portL2L3', 'routeTable', 'staticRoutes', 'dnsDomains', 'dnsDomainsV2', 'dnsServersV2', 'dnsHosts', 'dnsHostsInet', 'dnsCache', 'scalars'],
    acl: ['aclNames', 'aclAces', 'aclTuples'],
    // SNMP configuration, Flash files and Packet capture have their own
    // loaders (17-snmp-config.js, 16-flash-capture.js); no health table feeds
    // them, so a table refresh never repaints them.
    snmpcfg: [],
    capture: [],
    // Firmware has its own loaders too; the saved-state scalar
    // drives its "unsaved changes" warning, so a scalar refresh reconciles it.
    maint: [],
    fileops: [],
    flash: [],
    reboot: ['scalars'],
    // System has its own loader (27-system.js); no health table feeds it.
    system: [],
    // Port features has its own loader (28-port-features.js); its port names
    // come from the interfaces table.
    portfeatures: ['interfaces', 'portL2L3', 'portModes'],
    stpsettings: ['interfaces'],
    security: ['interfaces'],
    qos: ['interfaces'],
    dhcp: ['vlans'],
    dos: ['interfaces'],
    dossyn: ['interfaces'],
    dosrate: ['interfaces'],
    dosicmp: ['interfaces'],
    dosfrag: ['interfaces'],
    gvrp: ['interfaces'],
    vgmac: [],
    vgmacmap: ['interfaces'],
    vgsub: [],
    vgsubmap: ['interfaces'],
    vgproto: [],
    vgprotomap: ['interfaces'],
    vmap: ['interfaces'],
    vproto: [],
    pvlan: ['interfaces'],
    tvgroups: [],
    tvaccess: ['interfaces'],
    cpevlan: [],
    tvcustomer: ['interfaces'],
    v6tunnel: ['interfaces', 'vlans', 'sviAddrs'],
    v6ra: ['interfaces', 'vlans'],
    v6prefix: ['interfaces', 'vlans', 'portL2L3'],
    v6defrtr: ['interfaces', 'vlans', 'portL2L3'],
    v6nbr: ['interfaces', 'vlans', 'portL2L3'],
    v6preflist: [],
    v6acl: [],
    v6relayg: ['interfaces', 'vlans', 'portL2L3'],
    v6relayif: ['interfaces', 'vlans', 'portL2L3'],
    fhs: ['vlans'],
    fhspol: ['interfaces', 'vlans'],
    fhsattvlan: ['vlans'],
    fhsattport: ['interfaces', 'vlans'],
    fhsbind: ['interfaces'],
    fhsstatus: ['interfaces', 'vlans'],
    fhsstats: ['interfaces'],
    rmon: ['interfaces'],
    sflow: ['interfaces'],
    swlog: [],
    logset: [],
    logservers: [],
    restarts: [],
    signins: [],
    conns: [],
    nbchecks: ['lldp', 'interfaces'],
    stackmgmt: ['stack', 'interfaces'],
    locate: ['stack'],
    acldenies: ['interfaces', 'vlans'],
    aclif: ['aclNames', 'aclAces', 'aclTuples', 'interfaces'],
    mcmac: ['interfaces'],
    mcip: ['interfaces'],
    qdrops: [],
    stormdrops: [],
    tcam: [],
    poedetail: [],
    poemain: [],
    medpolicy: [],
    access: [],
    portutil: ['interfaces', 'portUtilization'],
    ifstats: ['interfaces'],
    etherlike: ['interfaces'],
    gvrpstats: ['interfaces'],
    eapstats: ['interfaces'],
    poestats: ['interfaces'],
    optical: ['interfaces'],
    rmonstats: ['interfaces'],
    sflowstats: ['interfaces'],
    bufstats: [],
    singlepol: ['interfaces'],
    aggpol: [],
    sysset: ['scalars'],
    consoleset: [],
    timerange: [],
    recurring: [],
    macaging: [],
    macreserved: [],
    lldpmedport: [],
    lldpstatus: ['lldp'],
    lldplocal: [],
    lldpstatistics: [],
    lldpovl: [],
    udldnbr: [],
    rspan: [],
    cdpif: ['cdp'],
    cdplocal: [],
    cdpstats: [],
    sptprops: [],
    spttypes: [],
    sptif: ['interfaces'],
    mstpprops: [],
    mstpinst: [],
    mstpif: [],
    mstpvlan: [],
    ripprops: [],
    ripset: [],
    ripstats: [],
    rippeers: [],
    stdacl: [],
    stdaclsrc: [],
    arpproxy: [],
    arpset: [],
    routemaps: [],
    rmbind: [],
    pbroutes: [],
    ipdtmap: [],
    ipdtset: [],
    pvstif: ['pvstVlans', 'pvstInconsistencies', 'vlans', 'interfaces'],
    pvstincon: ['pvstInconsistencies', 'interfaces'],
    bluetooth: [],
    cbd: [],
    bonjour: ['sviAddrs', 'interfaces'],
    hwres: [],
    healthpower: [],
    autovoice: ['voiceLocalSrc', 'scalars'],
    asvgen: ['vlans'],
    asvif: [],
    qosbw: ['interfaces'],
    qosqshape: [],
    snmpfilter: [],
    snmpengine: [],
    mcprops: [],
    mcrouter: ['interfaces'],
    mcfwdall: ['interfaces'],
    mcunreg: ['interfaces'],
    igmpif: ['interfaces'],
    mldif: ['interfaces'],
    igmpproxy: ['interfaces'],
    mldproxy: ['interfaces'],
    opt82: [],
    udprelay: ['sviAddrs'],
    dhcpsprops: [],
    dhcpspools: [],
    dhcpsexcl: [],
    dhcpshosts: [],
    dhcpsopts: [],
    dhcpsbind: [],
    fips: [],
    radsrvglobal: [],
    radsrvkeys: [],
    radsrvgroups: [],
    radsrvusers: [],
    radsrvacct: [],
    radsrvrej: [],
    radsrvunk: [],
    radsrvstats: [],
    das: [],
    keychain: [],
    keysettings: [],
    ssdprops: [],
    ssdrules: [],
    sshcauth: [],
    sshcserver: [],
    sshcpw: [],
    sshcalg: [],
    supplicant: [],
    locked: [],
    webauth: [],
    cacert: [],
    carevoke: [],
    d1xvlan: []
  };
  function panelDependsOn(key, changedTables) {
    const deps = PANEL_TABLE_DEPS[key];
    if (!deps) return true;   // unknown/other panel: repaint to be safe
    // A panel always depends on the tables it shows (PANEL_TABLES): a trap's
    // re-read of the LLDP table must repaint the neighbour pages even where
    // the list above leaves it out.
    const shown = PANEL_TABLES[key] || [];
    return changedTables.some((t) => deps.indexOf(t) !== -1 || shown.indexOf(t) !== -1);
  }

  // Views that live OUTSIDE the panel grid (overlays, badges) but still derive
  // their content from health data, and so must be re-rendered when that data
  // changes - otherwise a message driven by a value (e.g. the config overlay's
  // "differs from startup" banner, driven by the saved-state scalar) stays stuck
  // showing an old state after the value updates. Each reconciler declares which
  // health keys it depends on and how to re-render; reconcileViews() runs the
  // ones whose data changed. Register new state-driven views here rather than
  // scattering repaint calls, so every such message refreshes consistently.
  const VIEW_RECONCILERS = [
    {
      // The config comparison: its badge and the overlay's unsaved/differs
      // banner both read rlRunningCDBequalToStartupCDB and the fetched files.
      keys: ['scalars'],
      run: (s) => { repaintConfigBadge(s); if (s.cfgOverlay && s.cfgOverlay.classList.contains('open')) repaintConfig(s); }
    }
  ];
  // Run every reconciler whose declared keys intersect the changed set. Pass
  // changedKeys = null to run them all (e.g. after a full collection).
  function reconcileViews(s, changedKeys) {
    const all = !changedKeys;
    const changed = new Set(changedKeys || []);
    for (const rec of VIEW_RECONCILERS) {
      if (all || rec.keys.some((k) => changed.has(k))) {
        try { rec.run(s); } catch (e) { /* a view error must not break the refresh */ }
      }
    }
  }

  function refreshTables(s, tables) {
    if (!s.target || !tables.length) return Promise.resolve();
    // Don't run a partial walk on top of a full collection or a config write -
    // two walks hitting the same agent at once adds to the switch's CPU input
    // rate. Defer briefly and retry; the full collection will refresh these
    // tables anyway, so a short wait is harmless. The returned promise resolves
    // when the deferred walk (and its repaint) finish, so a caller can wait for
    // the UI to actually reflect the change.
    if (s._healthInFlight || s.writeBusy) {
      if (!s._deferredTables) s._deferredTables = new Set();
      for (const t of tables) s._deferredTables.add(t);
      if (!s._deferredWaiters) s._deferredWaiters = [];
      const waiter = new Promise((res) => s._deferredWaiters.push(res));
      if (!s._deferTimer) {
        s._deferTimer = setTimeout(() => {
          s._deferTimer = null;
          const pending = s._deferredTables ? Array.from(s._deferredTables) : [];
          s._deferredTables = null;
          const waiters = s._deferredWaiters || []; s._deferredWaiters = null;
          const done = pending.length ? refreshTables(s, pending) : Promise.resolve();
          done.then(() => { for (const w of waiters) w(); });
        }, 1500);
      }
      return waiter;
    }
    return fetch('/api/health', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: s.target, only: tables }) })
      .then((r) => r.json())
      .then((body) => {
        if (!body || body.error) return;
        const changed = body.keys || [];
        for (const key of changed) {
          if (!s.health) continue;
          if (key === 'scalars') {
            // Merge scalars (the partial read only covers the health batch) so
            // we don't drop the system scalars, and feed the metrics graph. The
            // view reconcilers below refresh anything that reads these scalars.
            s.health.scalars = Object.assign({}, s.health.scalars, body.scalars || {});
            const cpuCell = s.health.scalars.rlCpuUtilDuringLast5Minutes;
            recordSample(s, {
              cpu: cpuCell ? (cpuCell.value !== undefined ? cpuCell.value : cpuCell.display) : null,
              poeW: body.summary && body.summary.poeUsedW,
              cpuPps: body.summary && body.summary.cpuInputPps
            });
          } else {
            s.health[key] = body[key];
          }
        }
        applyPartialHealth(s, changed);
      })
      .catch(() => {});
  }

  // Repaint what a partial read changed (`changed`: the health keys it
  // replaced), from a table refresh or the server's re-read after a trap.
  function applyPartialHealth(s, changed) {
    // Repaint panels whose data changed. A converted panel reconciles its
    // keyed tables in place (no teardown, no reflow, no scroll move); an
    // unconverted one does a full repaint, so we still preserve the page
    // scroll position for those as a fallback.
    const restoreRt = scrollKeeper(s);
    for (const p of s.panels) {
      if (p.kind !== 'builtin' || !p._body || !panelDependsOn(p.key, changed)) continue;
      const forceFull = (PANEL_FULL_REPAINT_TABLES[p.key] || []).some((t) => changed.indexOf(t) !== -1);
      if (forceFull || !reconcilePanelInPlace(s, p)) repaintPanel(s, p.key);
    }
    restoreRt();
    // Reconcile non-panel views (overlays, badges) whose data just changed,
    // so their state-driven messages reflect the new values.
    reconcileViews(s, changed);
  }

  /** The sessions this app is holding, for the authentication panel. */
  function loadSessions(s) {
    return fetch('/api/sessions')
      .then((r) => r.json())
      .then((body) => {
        s.appSessions = body.sessions || [];
        repaintPanel(s, 'auth');
      })
      .catch(() => {});
  }

  // Apply a full health object (from a live walk OR the server snapshot) to the
  // dashboard: carry forward on-demand tables, store it, and repaint. The one
  // place that turns a health payload into rendered panels, so a live load and
  // a snapshot read render identically.
  function applyFullHealth(s, body) {
    // On-demand tables (MAC table, the ACL panel's three raw tables) are not in
    // the regular poll, so a fresh full health has them empty. Carry the last
    // fetched copy forward rather than wiping it - otherwise an open panel that
    // needs it would re-fetch on every update ("ACL/MAC reloads on every open").
    // An empty list that was actually read is carried too (a switch with no
    // ACLs), so the panel does not fall back to "Waiting for data".
    // A complete collection (v1.6.0+) holds these tables itself, empty or not.
    if (s.health && !body.complete) {
      for (const k of ['macTable', 'aclNames', 'aclAces', 'aclTuples']) {
        if ((!body[k] || !body[k].length) && Array.isArray(s.health[k]) && (s.health[k].length || !Array.isArray(body[k]))) body[k] = s.health[k];
      }
    }
    // A read the server's collector did not time (a direct live walk) keeps
    // the last timed read's figures for Connection.
    if (!body.readStats && s.health && s.health.readStats) body.readStats = s.health.readStats;
    s.health = body;
    adoptCollectedModules(s, body);
    // The server-detected product line (C1200 / C1300 / C1300X) drives the MIB
    // Explorer default and feature gating. Keep a prior value if a refresh
    // comes back without one.
    if (body.product && body.product.line) { s.product = body.product; if (s.productPaint) s.productPaint(); }
    paintTopoButton();
    const named = body.scalars && body.scalars.sysName;
    s.sysName = named
      ? String(named.display !== undefined && named.display !== null ? named.display : named.value).trim()
      : '';
    renderSwitch(s);
    reconcileViews(s, null);   // a full collection refreshed everything
    paintLastRead(s);
    loadSessions(s);
  }

  // The server-side panels (SNMP configuration, Flash files, Packet capture)
  // arrive with a full collection (SERVER-STANDARD §3c). Hand each to its
  // panel's state so it renders from the snapshot like every other panel and
  // does not load on open (`collected`). A live read the panel made after this
  // collection (a write's re-read) is newer and is kept.
  function adoptCollectedModules(s, body) {
    const at = Date.parse(body.collectedAt) || Date.now();
    const take = (key, data, after) => {
      if (data === undefined || data === null) return;
      const st = s[key] = s[key] || {};
      if (st.loading || (st.liveAt || 0) > at) return;
      st.data = data;
      st.collected = true;
      st.fetchedAt = Date.now();
      if (after) after(st);
    };
    take('_snmp', body.snmpConfig, (st) => {
      const a = st.data.access || {};
      st.editable = !!(a.ok && a.level === 'full');
    });
    take('_flash', body.flash && !body.flash.error ? body.flash : (body.flash ? { error: body.flash.error } : undefined));
    take('_capture', body.captures && !body.captures.error ? body.captures : (body.captures ? { error: body.captures.error } : undefined), (st) => {
      st.anyActive = !st.data.error && (st.data.captures || []).some((c) => c.stateText === 'active');
    });
    for (const def of Object.values(SERVER_PANELS)) {
      const d = body[def.collected];
      take(def.state, d && !d.error ? d : (d ? { error: d.error } : undefined));
    }
  }

  // Viewer sync: show the server's latest snapshot WITHOUT the browser walking
  // the switch. opts.nudge asks the server to poll now first (manual Refresh /
  // first open); otherwise the cached snapshot is read. Metric history is read
  // from the server's store (loadHistory), not sampled by the browser.
  // A snapshot that is not yet this run's whole read: the reading kept from
  // before a restart (restored), or a first read's health tables shown
  // before its settings (firstPart). The page looks again every few seconds
  // until the whole read lands, rather than at the next auto-refresh.
  const unfinished = (h) => !!(h && (h.restored || h.firstPart));
  // What the page has, for the snapshot route's "have": a first part and
  // the whole read share their collectedAt.
  const haveToken = (h) => h.collectedAt + (h.firstPart ? '~first' : '') + (h.restored ? '~kept' : '');
  function followSoon(s) {
    if (s._follow || !s.host) return;
    s._followN = (s._followN || 0) + 1;
    if (s._followN > 40) { s._followN = 0; return; }   // about 2 minutes, then the usual cadence
    s._follow = setTimeout(() => { s._follow = null; syncView(s); }, 3000);
  }
  function syncView(s, opts) {
    if (!s.host) return Promise.resolve();
    const nudge = !!(opts && opts.nudge);
    if (nudge && s.refreshBtn) { showSpinner(s, true); readBusy(s, true); }
    const req = nudge
      ? fetch('/api/collect/now', { method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ target: s.target }) })
          .then((r) => r.json().then((b) => ({ at: b && b.at, data: b && b.data, error: b && b.error, checks: b && b.checks })))
      : fetch('/api/collector/snapshot?host=' + encodeURIComponent(s.host) +
          (!(opts && opts.whole) && s.health && s.health.collectedAt ? '&have=' + encodeURIComponent(haveToken(s.health)) + '&delta=1' : '') +
          (s._checksAt ? '&checks=' + encodeURIComponent(s._checksAt) : ''))
          .then((r) => (r.status === 404 ? { none: true } : r.json()));
    return req.then((res) => {
      if (nudge && s.refreshBtn) { showSpinner(s, false); readBusy(s, false); }
      if (res.none) {
        // No snapshot yet (switch just added / collector hasn't polled). Nudge
        // once to populate; if a nudge already came back empty, wait a cycle.
        // Look again in a few seconds as well: the health tables of a first
        // read arrive before the nudge's whole read does.
        if (!nudge) followSoon(s);
        return nudge ? undefined : syncView(s, { nudge: true });
      }
      if (res.unchanged) {
        // The server still holds the collection this page shows: nothing to
        // download or repaint. The switch answered its last probe, and the
        // metric graph moves every 30 s, so those still update.
        const wasDown = s.reachable === false;
        s.reachable = true;
        if (wasDown) paintReachability(s);
        s.snapshotAt = res.at || Date.now();
        if (res.checks) applyChecks(s, res.checks);
        loadHistory(s, s.graphRange);
        if (unfinished(s.health)) followSoon(s);
        return;
      }
      if (res.delta) {
        // Only the parts of the newer read that changed since the read this
        // page holds (base): put them on a copy of it. When the page no
        // longer holds that read, ask again for the whole one.
        if (!s.health || haveToken(s.health) !== res.base) return syncView(s, { whole: true });
        const whole = Object.assign({}, s.health, res.data);
        for (const k of res.removed || []) delete whole[k];
        res.data = whole;
      }
      if (res.error && !res.data) {
        s.reachable = false;
        appLog('warn', 'Switch not answering (server view)', { host: s.host, error: res.error });
        paintReachability(s);
        return;
      }
      if (res.data) {
        s.reachable = true;
        s._checksAt = res.checks ? res.checks.at : null;
        applyFullHealth(s, res.data);
        s.snapshotAt = res.at || Date.now();
        loadHistory(s, s.graphRange);
        if (unfinished(res.data)) followSoon(s);
        else s._followN = 0;
      }
    }).catch((e) => {
      if (nudge && s.refreshBtn) { showSpinner(s, false); readBusy(s, false); }
      appLog('error', 'View sync failed', { host: s.host, message: e.message });
    });
  }

  // The server judged the checks set to run every 30 seconds again since the
  // full read this page shows (collector fastChecks): take the findings, and
  // the scalars and tables those checks read, and repaint what shows them.
  function applyChecks(s, c) {
    s._checksAt = c.at;
    if (!s.health) return;
    const changed = ['alerts'];
    if (Array.isArray(c.alerts)) s.health.alerts = c.alerts;
    if (c.scalars && Object.keys(c.scalars).length) {
      s.health.scalars = Object.assign({}, s.health.scalars, c.scalars);
      changed.push('scalars');
    }
    for (const [k, rows] of Object.entries(c.tables || {})) {
      if (!Array.isArray(rows)) continue;
      s.health[k] = rows;
      changed.push(k);
    }
    applyPartialHealth(s, changed);
    applyHealthState(s, overallSeverity(s));
  }

  function loadHealth(s, quiet) {
    if (!s.target) return Promise.resolve();
    // Never walk the switch while a config copy/save or an SNMP write is in
    // flight. A config copy is CPU-heavy on the switch, and piling a full
    // multi-table health walk on top of it can destabilise a fragile agent
    // (observed as a crash after a community add + config save). The caller's
    // own completion handlers refresh health once the write finishes.
    if (s.writeBusy) { if (!quiet) showSpinner(s, false); return Promise.resolve(); }
    // Coalesce REACTIVE (quiet) full loads so a burst of triggers - several
    // traps during a port-channel change, a config save, the auto-timer all
    // landing close together - doesn't run the whole-switch walk over and over.
    // A quiet load is skipped if one is already in flight, or finished within
    // the last 12s. User-initiated loads (quiet=false) always run.
    if (quiet) {
      if (s._healthInFlight) return Promise.resolve();
      if (s._lastFullHealth && Date.now() - s._lastFullHealth < 12000) return Promise.resolve();
    }
    s._healthInFlight = true;
    subDot(s, 'overview', 'busy');
    if (!quiet) showSpinner(s, true);
    readBusy(s, true);
    if (!s.health) {
      clear(s.grid);
    }
    return fetch('/api/health', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: s.target })
    })
      .then((r) => r.json().then((b) => ({ ok: r.ok, body: b })))
      .then(({ ok, body }) => {
        readBusy(s, false);
        showSpinner(s, false);
        if (!ok || body.error) {
          const m = (body && body.error) || 'it gave no answer.';
          appLog('error', 'Health collection failed', { host: s.host, message: m });
          setTab(s, 'critical', s.host);
          subDot(s, 'overview', 'err');
          subTint(s, 'overview', 'critical');
          s.healthStatus.textContent = 'Could not read the switch: ' + plainError(m);
          if (!s.health) { clear(s.grid); s.grid.appendChild(el('div', 'empty-state', 'Could not read the switch: ' + plainError(m))); }
          return;
        }
        // Render exactly as a snapshot read does. History is the server's job
        // now (the collector records every poll), so a live walk no longer
        // samples into the graph here - loadHistory reads it back from the
        // server's store.
        applyFullHealth(s, body);
      })
      .catch((e) => {
        readBusy(s, false);
        showSpinner(s, false);
        appLog('error', 'Health request failed', { host: s.host, message: e.message });
        subDot(s, 'overview', 'err');
        s.healthStatus.textContent = 'Could not read the switch: ' + plainError(e.message);
      })
      .finally(() => { s._healthInFlight = false; s._lastFullHealth = Date.now(); });
  }

  /** Refresh one panel: its OID, its tables, or the whole switch. */
  function refreshPanel(s, p, btn) {
    if (!s.target) return;
    if (p.kind === 'oid') { loadPanelData(s, p); return; }
    // Syslog comes from the receiver in this app, not from the switch.
    if (p.key === 'events') { loadEvents(s, p); return; }
    if (p.key === 'auth') { loadSessions(s); }
    // The server-side panels (SNMP configuration, Flash files, Packet capture
    // and the SERVER_PANELS settings panels) re-run their own loaders (server
    // endpoints, not health tables) and reconcile in place.
    // A panel with parts (PART_OF) re-reads them too.
    for (const [part, host] of Object.entries(PART_OF)) {
      if (host !== p.key) continue;
      if (SERVER_PANELS[part]) panelLoad(s, part); else if (part === 'flash') flashLoad(s);
    }
    for (const k of ALSO_READS[p.key] || []) panelLoad(s, k);
    // A panel that shares readers re-reads each of them (only those its
    // view shows, for Every port).
    const readerKeys = ['everyport', 'lagset', 'stpports', 'qosports', 'trustports', 'dot1xports'].includes(p.key) ? epView(s, p).readers : (SHARES_READER[p.key] || [p.key]);
    // A shared reader is a settings reader, or the flash listing (the crash
    // report on Unexpected restarts).
    const loadReader = (x, k) => (SERVER_PANELS[k] ? panelLoad(x, k) : flashLoad(x));
    const ownLoader = { snmpcfg: snmpLoad, flash: flashLoad, capture: captureLoad }[p.key] ||
      (readerKeys.length && readerKeys.every((k) => SERVER_PANELS[k] || k === 'flash') ? (x) => Promise.all(readerKeys.map((k) => loadReader(x, k))) : null);
    if (ownLoader) {
      if (btn) { btn.disabled = true; btn.classList.add('spin'); }
      ownLoader(s).catch(() => {}).then(() => { if (btn) { btn.disabled = false; btn.classList.remove('spin'); } });
      return;
    }

    const tables = PANEL_TABLES[p.key];
    if (!tables) { loadHealth(s); return; }   // whole-switch panel

    if (btn) { btn.disabled = true; btn.classList.add('spin'); }
    appLog('info', 'Refreshing panel', { host: s.host, panel: p.title, tables: tables.join(',') });
    fetch('/api/health', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ target: s.target, only: tables })
    })
      .then((r) => r.json().then((b) => ({ ok: r.ok, body: b })))
      .then(({ ok, body }) => {
        if (btn) { btn.disabled = false; btn.classList.remove('spin'); }
        if (!ok || body.error) {
          appLog('error', 'Panel refresh failed', { host: s.host, panel: p.title, message: body.error });
          return;
        }
        // Merge only what was asked for; the rest of the page keeps the
        // values from its last full collection.
        for (const key of body.keys || []) s.health[key] = body[key];
        const keep = p._body ? p._body.scrollTop : 0;
        paintPanelBody(s, p);
        if (p._body) p._body.scrollTop = keep;
      })
      .catch((e) => {
        if (btn) { btn.disabled = false; btn.classList.remove('spin'); }
        appLog('error', 'Panel refresh failed', { host: s.host, panel: p.title, message: e.message });
      });
  }

  function loadPanelData(s, panel) {
    if (!s.target || panel.kind !== 'oid') return;
    panel.loading = true;
    paintPanelBody(s, panel);
    const path = panel.op === 'walk' ? '/api/snmp/walk' : '/api/snmp/get';
    const payload = panel.op === 'walk' ? { oid: panel.oid } : { oids: [panel.oid] };
    fetch(path, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(Object.assign({ target: s.target }, payload))
    })
      .then((r) => r.json().then((b) => ({ ok: r.ok, body: b })))
      .then(({ ok, body }) => {
        panel.loading = false;
        if (!ok || body.error) {
          panel.error = body.error || 'request failed';
          panel.results = null;
        } else {
          panel.error = null;
          panel.results = body.results;
          panel.at = new Date();
        }
        paintPanelBody(s, panel);
      })
      .catch((e) => {
        panel.loading = false; panel.error = e.message; panel.results = null;
        paintPanelBody(s, panel);
      });
  }
