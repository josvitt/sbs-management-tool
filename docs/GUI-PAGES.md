# The switch's own web page, page by page (C1300, Advanced view)

Read from the lab switch C1300-24MGP-4X (192.168.98.253, firmware 4.1.9.92, a two-unit stack) on
2026-12-14, in the GUI's Advanced view, by opening every page of its menu in turn and every Add,
Edit and Details dialog a page offers (each dialog was closed again without Apply). Nothing was
changed on the switch. This is the template the app's pages follow: where each option lives, under
which section, in what order, with what label and what kind of control. `docs/GUI-COVERAGE.md`
says where each of these pages is in the app.

Values the switch showed (addresses, serial numbers, host name, times) are replaced with
placeholders such as `<ipv4>` and `<mac>`; the other values are what the lab switch had, so they
show what a field holds, not what it must hold.

## How to read a page

- `## Name` is a section heading on the page; the first one is the page title.
- `Label : value` is a read-only field. `Label :` followed by controls is a setting.
- `[☐]` checkbox, `(o)` radio button (one line per choice, in the GUI's order), `[text max64]` text box
  and its length limit, `[select: a|b|c]` drop-down with its choices, `[textarea]`, `[file]`.
- `<Apply>` a button; `<Add(icon)>`, `<Edit(icon)>`, `<Delete(icon)>`, `<Copy(icon)>` are the icon
  buttons above a table. A `~` inside the brackets means the control was greyed out at the time
  (for example Edit before a row is chosen, or a field another setting turns off).
- `TABLE columns: a | b | c` is a table's heading row; ` // ` separates a second heading row
  (sub-columns). The line after it gives how many rows it had and the controls of one row.
- `--- DIALOG via Add ---` (or Edit, Details) is the dialog that button opens, indented under it.
- "new-style page" marks the 22 pages the firmware draws with its newer page framework
  (LLDP, Green Ethernet, Smartport, some Multicast and IPv6 pages, GVRP and IPv6 ACE). They
  look and behave the same; the note is there because they load in a different frame.

Notes on this read:
- Getting Started, Dashboard, Configuration Wizards and Search are the GUI's own start pages,
  recorded as shown.
- Tables show the controls of their first row only; long port lists in drop-downs are cut to the
  first six choices with the total count (for example `GE1|...|GE6 …(26 options)`).
- An Edit dialog was opened on the first row of a table. On a table that was empty on the lab
  switch there was no row to edit, so its Edit dialog is not recorded; its Add dialog usually
  holds the same fields.

## Pages

- Getting Started
- Dashboard
- Configuration Wizards
- Search
- Status and Statistics
  - System Summary
  - CPU Utilization
  - Port Utilization
  - Interface
  - Etherlike
  - GVRP
  - 802.1x EAP
  - ACL
  - Hardware Resource Utilization
  - Health and Power
  - SPAN & RSPAN > RSPAN VLAN
  - SPAN & RSPAN > Session Destinations
  - SPAN & RSPAN > Session Sources
  - Diagnostics > Copper Test
  - Diagnostics > Optical Module Status
  - Diagnostics > Tech-Support Information
  - Onboard Packet Capture > Capture Point Settings
  - Onboard Packet Capture > Buffer File Operation
  - Onboard Packet Capture > Buffer Statistics
  - RMON > Statistics
  - RMON > History
  - RMON > Events
  - RMON > Alarms
  - sFlow > sFlow Receivers
  - sFlow > sFlow Interface Settings
  - sFlow > sFlow Statistics
  - View Log > RAM Memory
  - View Log > Flash Memory
- Administration
  - System Settings
  - IOS Configuration Conversion
  - Console Settings
  - Stack Management
  - Bluetooth Settings
  - User Accounts
  - Idle Session Timeout
  - Time Settings > System Time
  - Time Settings > SNTP Unicast
  - Time Settings > SNTP Multicast/Anycast
  - Time Settings > SNTP Authentication
  - Time Settings > Time Range
  - Time Settings > Recurring Range
  - System Log > Log Settings
  - System Log > Remote Log Servers
  - File Management > Firmware Operations
  - File Management > File Operations
  - File Management > File Directory
  - File Management > DHCP Auto Update
  - Cisco Business Dashboard Settings
  - PNP > PNP Settings
  - PNP > PNP Session
  - Reboot
  - Hardware Resources
  - Discovery - Bonjour
  - Discovery - Bonjour
  - Discovery - LLDP > Properties
  - Discovery - LLDP > Port Settings
  - Discovery - LLDP > LLDP MED Network Policy
  - Discovery - LLDP > LLDP MED Port Settings
  - Discovery - LLDP > LLDP Port Status
  - Discovery - LLDP > LLDP Local Information
  - Discovery - LLDP > LLDP Neighbor Information
  - Discovery - LLDP > LLDP Statistics
  - Discovery - LLDP > LLDP Overloading
  - Discovery - CDP > Properties
  - Discovery - CDP > Interface Settings
  - Discovery - CDP > CDP Local Information
  - Discovery - CDP > CDP Neighbor Information
  - Discovery - CDP > CDP Statistics
  - Locate Device
  - Ping
  - Traceroute
- Port Management
  - Port Settings
  - Error Recovery Settings
  - Loopback Detection Settings
  - Link Aggregation > LAG Management
  - Link Aggregation > LAG Settings
  - Link Aggregation > LACP
  - UDLD > UDLD Global Settings
  - UDLD > UDLD Interface Settings
  - UDLD > UDLD Neighbors
  - PoE > Properties
  - PoE > Settings
  - PoE > Statistics
  - Green Ethernet > Properties
  - Green Ethernet > Port Settings
- Smartport
  - Properties
  - Smartport Type Settings
  - Interface Settings
- VLAN Management
  - VLAN Settings
  - Interface Settings
  - Port to VLAN
  - Port VLAN Membership
  - VLAN Translation > VLAN Mapping
  - VLAN Translation > Protocol Handling
  - Private VLAN Settings
  - GVRP Settings
  - VLAN Groups > MAC-Based Groups
  - VLAN Groups > MAC-Based Groups to VLAN
  - VLAN Groups > Subnet-Based Groups
  - VLAN Groups > Subnet-Based Groups to VLAN
  - VLAN Groups > Protocol-Based Groups
  - VLAN Groups > Protocol-Based Groups to VLAN
  - Voice VLAN > Properties
  - Voice VLAN > Auto Voice VLAN
  - Voice VLAN > Telephony OUI
  - Voice VLAN > Telephony OUI Interface
  - Auto-Surveillance VLAN > ASV General Settings
  - Auto-Surveillance VLAN > ASV Interface Settings
  - Access Port Multicast TV VLAN > Multicast Group to VLAN
  - Access Port Multicast TV VLAN > Port Multicast VLAN Membership
  - Customer Port Multicast TV VLAN > CPE VLAN to VLAN
  - Customer Port Multicast TV VLAN > Port Multicast VLAN Membership
- Spanning Tree
  - STP Status & Global Settings
  - STP Interface Settings
  - RSTP Interface Settings
  - MSTP > MSTP Properties
  - MSTP > MSTP Instance Settings
  - MSTP > MSTP Interface Settings
  - MSTP > VLAN to MSTP Instance
  - PVST > PVST VLAN Settings
  - PVST > PVST Interface Settings
  - PVST > PVST Inconsistent Ports
- MAC Address Tables
  - Static Addresses
  - Dynamic Address Settings
  - Dynamic Addresses
  - Reserved MAC Addresses
- Multicast
  - Properties
  - MAC Group Address
  - IP Multicast Group Address
  - IPv4 Multicast Configuration > IGMP Snooping
  - IPv4 Multicast Configuration > IGMP Interface Settings
  - IPv4 Multicast Configuration > IGMP VLAN Settings
  - IPv4 Multicast Configuration > IGMP Proxy
  - IPv6 Multicast Configuration > MLD Snooping
  - IPv6 Multicast Configuration > MLD Interface Settings
  - IPv6 Multicast Configuration > MLD VLAN Settings
  - IPv6 Multicast Configuration > MLD Proxy
  - IGMP/MLD Snooping IP Multicast Group
  - Multicast Router Port
  - Forward All
  - Unregistered Multicast
- IPv4 Configuration
  - IPv4 Interface
  - IPv4 Static Routes
  - IPv4 Forwarding Table
  - RIPv2 > RIPv2 Properties
  - RIPv2 > RIPv2 Settings
  - RIPv2 > RIPv2 Statistics
  - RIPv2 > RIPv2 Peer Router Database
  - Access List > Access List Settings
  - Access List > Source IPv4 Address List
  - ARP
  - ARP Proxy
  - UDP Relay/IP Helper
  - DHCP Snooping/Relay > Properties
  - DHCP Snooping/Relay > Option 82 Settings
  - DHCP Snooping/Relay > Interface Settings
  - DHCP Snooping/Relay > DHCP Snooping Trusted Interfaces
  - DHCP Snooping/Relay > DHCP Snooping Binding Database
  - DHCP Server > Properties
  - DHCP Server > Network Pools
  - DHCP Server > Excluded Addresses
  - DHCP Server > Static Hosts
  - DHCP Server > DHCP Options
  - DHCP Server > Address Binding
- IPv6 Configuration
  - IPv6 Global Configuration
  - IPv6 Interfaces
  - IPv6 Tunnel
  - IPv6 Addresses
  - IPv6 Router Configuration > Router Advertisement
  - IPv6 Router Configuration > IPv6 Prefixes
  - IPv6 Default Router List
  - IPv6 Neighbors
  - IPv6 Prefix List
  - IPv6 Access List
  - IPv6 Routes
  - DHCPv6 Relay > Global Destinations
  - DHCPv6 Relay > Interface Settings
- General IP Configuration
  - Policy Based Routing > Route Maps
  - Policy Based Routing > Route Map Binding
  - Policy Based Routing > Policy Based Routes
  - DNS > DNS Settings
  - DNS > Search List
  - DNS > Host Mapping
  - IPDT > IP Device Tracking Mapping
  - IPDT > IP Device Tracking Settings
- Security
  - General > FIPS Properties
  - TACACS+ Client
  - RADIUS Client
  - RADIUS Server > RADIUS Server Global Settings
  - RADIUS Server > RADIUS Server Keys
  - RADIUS Server > RADIUS Server Groups
  - RADIUS Server > RADIUS Server Users
  - RADIUS Server > RADIUS Server Accounting
  - RADIUS Server > RADIUS Server Rejected Users
  - RADIUS Server > RADIUS Server Unknown NAS Entries
  - RADIUS Server > RADIUS Server Statistics
  - Dynamic Authorization Server
  - Login Settings
  - Login Protection Status
  - Key Management > Key Chain Settings
  - Key Management > Key Settings
  - Mgmt Access Method > Access Profiles
  - Mgmt Access Method > Profile Rules
  - Management Access Authentication
  - Secure Sensitive Data Management > Properties
  - Secure Sensitive Data Management > SSD Rules
  - SSL Server > SSL Server Authentication Settings
  - SSH Server > SSH User Authentication
  - SSH Server > SSH Server Authentication
  - SSH Server > SSH Server Algorithm
  - SSH Client > SSH User Authentication
  - SSH Client > SSH Server Authentication
  - SSH Client > Change User Password on SSH Server
  - SSH Client > SSH Client Algorithm
  - TCP/UDP Services
  - Storm Control > Storm Control Settings
  - Storm Control > Storm Control Statistics
  - Port Security
  - 802.1X Authentication > Properties
  - 802.1X Authentication > Port Authentication
  - 802.1X Authentication > Host and Session Authentication
  - 802.1X Authentication > Supplicant Credentials
  - 802.1X Authentication > MAC-Based Authentication Settings
  - 802.1X Authentication > Authenticated Hosts
  - 802.1X Authentication > Locked Clients
  - 802.1X Authentication > Web Authentication Customization
  - 802.1X Authentication > Authenticated Sessions
  - Denial of Service Prevention > Security Suite Settings
  - Denial of Service Prevention > SYN Protection
  - Denial of Service Prevention > Martian Addresses
  - Denial of Service Prevention > SYN Filtering
  - Denial of Service Prevention > SYN Rate Protection
  - Denial of Service Prevention > ICMP Filtering
  - Denial of Service Prevention > IP Fragments Filtering
  - IP Source Guard > Properties
  - IP Source Guard > Interface Settings
  - IP Source Guard > Binding Database
  - ARP Inspection > Properties
  - ARP Inspection > Interface Settings
  - ARP Inspection > ARP Access Control
  - ARP Inspection > ARP Access Control Rules
  - ARP Inspection > VLAN Settings
  - IPv6 First Hop Security > FHS Settings
  - IPv6 First Hop Security > RA Guard Settings
  - IPv6 First Hop Security > DHCPv6 Guard Settings
  - IPv6 First Hop Security > ND Inspection Settings
  - IPv6 First Hop Security > Neighbor Binding Settings
  - IPv6 First Hop Security > IPv6 Source Guard Settings
  - IPv6 First Hop Security > Policy Attachment (VLAN)
  - IPv6 First Hop Security > Policy Attachment (Port)
  - IPv6 First Hop Security > Neighbor Binding Table
  - IPv6 First Hop Security > Neighbor Prefix Table
  - IPv6 First Hop Security > FHS Status
  - IPv6 First Hop Security > FHS Statistics
  - Certificate Settings > CA Certificate Settings
  - Certificate Settings > CA Certificate Revocation List
- Access Control
  - MAC-Based ACL
  - MAC-Based ACE
  - IPv4-Based ACL
  - IPv4-Based ACE
  - IPv6-Based ACL
  - IPv6-Based ACE
  - ACL Binding (VLAN)
  - ACL Binding (Port)
  - IPv4 per Interface ACL
- Quality of Service
  - General > QoS Properties
  - General > Queue
  - General > CoS/802.1p to Queue
  - General > DSCP to Queue
  - General > Bandwidth
  - General > Egress Shaping Per Queue
  - General > VLAN Ingress Rate Limit
  - General > iSCSI
  - General > TCP Congestion Avoidance
  - QoS Basic Mode > Global Settings
  - QoS Basic Mode > Interface Settings
  - QoS Advanced Mode > Global Settings
  - QoS Advanced Mode > Out of Profile DSCP Mapping
  - QoS Advanced Mode > Class Mapping
  - QoS Advanced Mode > Aggregate Policer
  - QoS Advanced Mode > Policy Table
  - QoS Advanced Mode > Policy Class Maps
  - QoS Advanced Mode > Policy Binding
  - QoS Statistics > Single Policer Statistics
  - QoS Statistics > Aggregate Policer Statistics
  - QoS Statistics > Queue Statistics
- SNMP
  - Engine ID
  - Views
  - Groups
  - Users
  - Communities
  - Trap Settings
  - Notification Recipients SNMPv1,2
  - Notification Recipients SNMPv3
  - Notification Filter


## Getting Started

### Getting Started

_classic page, menu id 1730_

```text
Engine ID
This page provides easy steps to configure your device
Initial Setup
Manage Stack
Change Management Applications and Services
Change Device IP Address
Create VLAN
Configure Port Settings
Device Status
System Summary
Port Statistics
RMON Statistics
View Log
Quick Access
Change Device Password
Upgrade Device Software
Backup Device Configuration
Create MAC-Based ACL
Create IP-Based ACL
Configure QoS
Configure SPAN
Other resources :
Support | Forums | Virtual Assistant | CBD | IOS Configuration Conversion
[☐] Do not show this page on startup
```


## Dashboard

### Dashboard

_classic page, menu id 7040_

```text
## Dashboard
Customize
Resource Utilization
IFRAME>>
  0
  20
  40
  60
  80
  100
  CPU
  TCAM
  MAC Address Table
  Multicast Groups
<<IFRAME
System Health
IFRAME>>
  ## Unit 1 Unit 2
  ## Fan Status
  ## Thermometer Status
<<IFRAME
Latest Logs
IFRAME>>
  TABLE columns: Log Time | Severity | Description
    (5 rows; row: )
<<IFRAME
```


## Configuration Wizards

### Configuration Wizards

_classic page, menu id 7030_

```text
## Configuration Wizards
## Getting Started Wizard
<Launch Wizard...>
This wizard can be used to perform the initial set-up of the switch.
## VLAN Configuration Wizard
<Launch Wizard...>
This wizard can be used create and manage VLANs.
## ACL Configuration Wizard
<Launch Wizard...>
This wizard can be used create and manage ACLs.
```


## Search

### Search

_classic page, menu id 7110_

```text
## Search
Please, press Search button or Enter to search item.
```


## Status and Statistics

### Status and Statistics > System Summary

_classic page, menu id 1050_

```text
## System Summary
## System Information
Edit
System Description : Catalyst 1300 Series Managed Switch, 8-port 2.5GE, 16-port GE, PoE, 4x10G SFP+ (C1300-24MGP-4X)
System Location :
System Contact :
Host Name : <host>
System Object ID : 1.3.6.1.4.1.9.1.3246
System Uptime : <uptime>
Current Time : <time>
Base MAC Address : <mac>
Jumbo Frames : Disabled
## Software Information
Firmware Version (Active Image) : <ipv4>
Firmware MD5 Checksum (Active Image) : <md5>
Firmware Version (Non-active) : <ipv4>
Firmware MD5 Checksum (Non-active) : <md5>
## TCP/UDP Services Status
Edit
HTTP Service : Enabled
HTTPS Service : Enabled
SNMP Service : Enabled
Telnet Service : Disabled
SSH Service : Enabled
## PoE Power Information on Active Unit
Detail
Maximum Available PoE Power(W) : 375
Total PoE Power Allocated(W) : 0
PoE Power Mode : Class Limit
Unit 1(Active) : Catalyst 1300 Series Managed Switch, 8-port 2.5GE, 16-port GE, PoE, 4x10G SFP+ (C1300-24MGP-4X)
Serial Number : <serial> PID VID : C1300-24MGP-4X V01
Unit 2(Standby) : Catalyst 1300 Series Managed Switch, 8-port 2.5GE, 16-port GE, PoE, 4x10G SFP+ (C1300-24MGP-4X)
Serial Number : <serial> PID VID : C1300-24MGP-4X V01
```

### Status and Statistics > CPU Utilization

_classic page, menu id 2120_

```text
## CPU Utilization
<Apply>
<Cancel>
CPU Utilization :
[☐] Enable
Refresh Rate :
(o) No refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
CPU Input Rate :
10 (Frame/sec)
Y axis is CPU Utilization in Percentage. X axis is elapsed time (in seconds).
0 %
20 %
40 %
60 %
80 %
100 %
##
##
##
CPU Usage
```

### Status and Statistics > Port Utilization

_classic page, menu id 1290_

```text
## Port Utilization
Refresh Rate: [select: No Refresh|15 sec|30 sec|60 sec]
Port Utilization Table
<~No entry selected.>
<Refresh(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns: Interface | Tx Utilization | Rx Utilization |
  (26 rows; row: (o))
```

### Status and Statistics > Interface

_classic page, menu id 1260_

```text
## Interface
<Clear Interface Counters>
<Refresh>
<View All Interfaces Statistics>
<View Interface History Graph>
Interface :
(o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
## Receive Statistics
Total Bytes (Octets) : 24652759
Unicast Packets : 117128
Multicast Packets : 93
Broadcast Packets : 59
Packets with Errors : 0
## Transmit Statistics
Total Bytes (Octets) : 507847251
Unicast Packets : 417093
Multicast Packets : 1130
Broadcast Packets : 86
```

### Status and Statistics > Etherlike

_classic page, menu id 1270_

```text
## Etherlike
<Clear Interface Counters>
<Refresh>
<View All Interfaces Statistics>
Interface :
(o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
Frame Check Sequence (FCS) Errors : 0
Single Collision Frames : 0
Late Collisions : 0
Excessive Collisions : 0
Oversize Packets : 0
Internal MAC Receive Errors : 0
Pause Frames Received : 0
Pause Frames Transmitted : 0
```

### Status and Statistics > GVRP

_new-style page, menu id 3380_

```text
## GVRP
<~GVRP is currently disabled>
<Refresh>
<View All Interfaces Statistics>
Interface :
(o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
## Received
Join Empty : 0
Empty : 0
Leave Empty : 0
Join In : 0
Leave In : 0
Leave All : 0
## Transmitted
Join Empty : 0
Empty : 0
Leave Empty : 0
Join In : 0
Leave In : 0
Leave All : 0
## GVRP Error Statistics
Invalid Protocol ID : 0
Invalid Attribute Type : 0
Invalid Attribute Value : 0
Invalid Attribute Length : 0
Invalid Event : 0
```

### Status and Statistics > 802.1x EAP

_classic page, menu id 1280_

```text
## 802.1x EAP
<Clear Interface Counters>
<Refresh>
<View All Interfaces Statistics>
Interface :
Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
EAPOL EAP Frames Received : 0
EAPOL Start Frames Received : 0
EAPOL Logoff Frames Received : 0
EAPOL Announcement Frames Received : 0
EAPOL Announcement Request Frames Received : 0
EAPOL Invalid Frames Received : 0
EAPOL EAP Length Error Frames Received : 0
MKPDU Frames with unrecognized CKN Received : 0
MKPDU Invalid Frames Received : 0
Last EAPOL Frame Version : 0
Last EAPOL Frame Source : <mac>
EAPOL EAP Supplicant Frames Transmitted : 0
EAPOL Start Frames Transmitted : 0
EAPOL Logoff Frames Transmitted : 0
EAPOL Announcement Frames Transmitted : 0
EAPOL Announcement Request Frames Transmitted : 0
EAPOL EAP Authenticator Frames Transmitted : 2
EAPOL MKA Frames with No CKN Transmitted : 0
```

### Status and Statistics > ACL

_classic page, menu id 5330_

```text
## ACL
<Clear Counters>
<Refresh>
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
Global Trapped Packet Counter : 0 packets trapped globally due to lack of resources
Trapped Packets - Port/LAG Based :
Trapped Packets - VLAN Based :
```

### Status and Statistics > Hardware Resource Utilization

_classic page, menu id 1400_

```text
## Hardware Resource Utilization
<Hardware Resource Management>
Hardware Resources Table
TABLE columns: Unit No. | IP Entries | IPv4 Policy Based Routing | IPv6 Policy Based Routing | VLAN Mapping | ACL and QoS Rules |  // In Use | Maximum | In Use | Maximum | In Use | Maximum | In Use | Maximum | In Use | Maximum
  (2 rows; row: )
```

### Status and Statistics > Health and Power

_classic page, menu id 7060_

```text
## Health and Power
<Apply>
<Cancel>
## Power Savings
Current Green Ethernet and Port Power Savings : 63% (40.55W out of 64.06W)
Cumulative Green Ethernet and Port Power Savings : 80 Watt * Hour
Projected Annual Green Ethernet and Port Power Savings :
Current PoE Power Savings : 0 Watts
Cumulative PoE Power Savings : 0 Watt * Hour
Projected Annual PoE Power Savings : N/A
Power savings can be increased by using a Time Range to schedule data and PoE operations.
Projections are based on power savings during the last week.
Health Table
TABLE columns: Unit No. | Fan Status | Redundant Fan Status | Sensor Status | Temperature |
  (2 rows; row: )
## Dying Gasp
Dying Gasp messages are sent using configured Syslog and SNMP servers.
Dying Gasp via Syslog : [☐] Enable
Dying Gasp via SNMP : [☐] Enable
Primary Dying Gasp Method : (~o) Syslog
(~o) SNMP
```

### Status and Statistics > SPAN & RSPAN > RSPAN VLAN

_classic page, menu id 6170_

```text
## RSPAN VLAN
<Apply>
<Cancel>
A VLAN must be added to the VLAN Database using the VLAN Settings screen before it can be configured as an RSPAN VLAN.
RSPAN VLAN : [select: None|10|11|998]
```

### Status and Statistics > SPAN & RSPAN > Session Destinations

_classic page, menu id 6180_

```text
## Session Destinations
Session Destination Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Session ID Destination Type Destination Network Traffic
0 results found.
--- DIALOG via Add ---
  Session ID : [select: 1|2|3|4]
  Destination Type :
  (o) Local Interface
  (~o) Remote VLAN
  Port :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  Network Traffic :
  [☐] Enable
  <Apply>
  <Close>
```

### Status and Statistics > SPAN & RSPAN > Session Sources

_classic page, menu id 6190_

```text
## Session Sources
Session Source Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
Filter : [~☐] Session ID equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] Session ID Destination Source Interface Monitor Type
0 results found.
--- DIALOG via Add ---
  Session ID : [select: 1|2|3|4]
  Source Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) VLAN [~select: ] (o) Remote VLAN
  Monitor Type :
  (o) Rx and Tx
  (o) Rx
  (o) Tx
  <Apply>
  <Close>
```

### Status and Statistics > Diagnostics > Copper Test

_classic page, menu id 3240_

```text
## Copper Test
<Copper Test>
Select the port on which to run the copper test.
Port : Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6|GE7|GE8|GE9|GE10|GE11|GE12|GE13|GE14|GE15|GE16|TW17|TW18|TW19|TW20|TW21|TW22|TW23|TW24]
## Test Results
Last Update :
Test Results :
Distance to Fault :
Operational Port Status : Up
## Advanced Information
Cable Length : Less than 50m
Note that advanced cable test results would be accurate if 802.3 Energy Efficient Ethernet (EEE) is disabled.
802.3 Energy Efficient Ethernet (EEE) is currently enabled.
TABLE columns: Pair | Status | Channel | Polarity | Pair Skew
  (4 rows; row: )
```

### Status and Statistics > Diagnostics > Optical Module Status

_classic page, menu id 2100_

```text
## Optical Module Status
Optical Module Status Table
Filter :
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns: Port | Description | Serial Number | PID | VID | Temperature | Voltage | Current | Output Power | Input Power | Transmitter Fault | Loss of Signal | Data Ready |
  (2 rows; row: )
```

### Status and Statistics > Diagnostics > Tech-Support Information

_classic page, menu id 7460_

```text
## Tech-Support Information
Tech-Support Information : [textarea]
<Generate>
```

### Status and Statistics > Onboard Packet Capture > Capture Point Settings

_classic page, menu id 9310_

```text
## Capture Point Settings
Capture Point Settings Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
<~Operations - No entry selected.>
[☐] Name Interface Capture Direction Buffer Mode Buffer Size (MB) State
[☐] cpumon Control Plane (CPU) Both Linear 20 Inactive
--- DIALOG via Add ---
  Capture Point Name :
  [text max32]
  (0/32 characters used)
  Buffer Mode :
  (o) Linear
  (o) Circular
  Buffer Size (MB) :
  [text max2]
  (Range: 1 - 20, Default: 5)
  Interface :
  [~text]
  Capture Direction :
  (o) Both
  (o) In
  (o) Out
  <Apply>
  <Close>
```

### Status and Statistics > Onboard Packet Capture > Buffer File Operation

_classic page, menu id 9320_

```text
## Buffer File Operation
<Apply>
<Export>
Crash Capture Destination :
(o) Flash
(o) USB
## Export Capture
Capture Point Name :
[select: cpumon]
Capture File Name :
[text max160]
(0/63 characters used)
Export Destination :
(o) Flash
(o) USB
```

### Status and Statistics > Onboard Packet Capture > Buffer Statistics

_classic page, menu id 9330_

```text
## Buffer Statistics
<Clear Buffer>
<Refresh>
Capture Point Name : [select: cpumon]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
## Buffer Statistics
Buffer State : Inactive
Buffer Mode : Linear
Buffer Size (KB) : 20480
Captured Packets : 11528
Buffer Used (KB) : 3072
Packet Capture Rate per Second : 0
Packets Dropped : 0
```

### Status and Statistics > RMON > Statistics

_classic page, menu id 1430_

```text
## Statistics
<Clear Interface Counters>
<Refresh>
<Graphic View>
<View All Interfaces Statistics>
Interface :
(o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
Bytes Received : 25857949
Drop Events : 0
Packets Received : 122692
Broadcast Packets Received : 59
Multicast Packets Received : 94
CRC & Align Errors : 0
Undersize Packets : 0
Oversize Packets : 0
Fragments : 0
Jabbers : 0
Collisions : 0
Frames of 64 Bytes : 22768
Frames of 65 to 127 Bytes : 84208
Frames of 128 to 255 Bytes : 1211
Frames of 256 to 511 Bytes : 1542
Frames of 512 to 1023 Bytes : 1617
Frames of 1024 Bytes or More : 11346
```

### Status and Statistics > RMON > History

_classic page, menu id 1310_

```text
## History
<History Table>
History Control Table
TABLE columns:
[~☐] History
Entry No. Source
Interface Max No. of
Samples to Keep Sampling
Interval Owner Current Number
of Samples
  (1 rows; row: )
```

### Status and Statistics > RMON > Events

_classic page, menu id 1320_

```text
## Events
<Event Log Table>
Event Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Event Entry No. Community Description Notification Type Time Owner
0 results found.
--- DIALOG via Add ---
  Event Entry : 1
  Community :
  [text max127]
  (17/127 characters used)
  Description :
  [text max127]
  (19/127 characters used)
  Notification Type :
  (o) None
  (o) Log (Event Log Table)
  (o) Trap (SNMP Manager and Syslog Server)
  (o) Log and Trap
  Owner :
  [text max160]
  (0/160 characters used)
  <Apply>
  <Close>
```

### Status and Statistics > RMON > Alarms

_classic page, menu id 1330_

```text
## Alarms
Alarm Table
<~Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Alarm
Entry
No. Interface Counter Name Counter
Value Sample Type Rising
Threshold Rising Event Falling
Threshold Falling Event Startup Alarm Interval
(sec) Owner
0 results found.
```

### Status and Statistics > sFlow > sFlow Receivers

_classic page, menu id 7130_

```text
## sFlow Receivers
<Apply>
<Cancel>
IPv4 Source Interface : [select: Auto|VLAN 1|VLAN 998]
IPv6 Source Interface : [select: Auto|VLAN 1]
sFlow Receiver Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Receiver Index Receiver Address Port Maximum Datagram Size (Bytes)
0 results found.
--- DIALOG via Add ---
  Receiver Index : [select: 1|2|3|4|5|6|7|8]
  Server Definition :
  (o) By IP address (o) By name
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  Server IP Address/Name :
  [text max15]
  Port :
  [text max5]
  (Range: 1 - 65535, Default: 6343)
  Maximum Datagram Size :
  [text max10]
  Bytes (Range: 1 - 2147483647, Default: 1400)
  <Apply>
  <Close>
```

### Status and Statistics > sFlow > sFlow Interface Settings

_classic page, menu id 7140_

```text
## sFlow Interface Settings
sFlow Interface Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns: Entry No. | Port | Flow Sampling | Counter Sampling |  // State | Sampling Rate | Maximum Header Size (Bytes) | Receiver Index | State | Sampling Interval (Sec.) | Receiver Index
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  ## Flow Sampling
  State :
  [☐] Enable
  Sampling Rate :
  1 / [~text max10]
  (Range: 1024 - 1073741823)
  Maximum Header Size :
  [~text max3]
  Bytes (Range: 20 - 256, Default: 128)
  Receiver Index : [~select: ]
  ## Counter Sampling
  State :
  [☐] Enable
  Sampling Interval :
  [~text max5]
  sec (Range: 15 - 86400)
  Receiver Index : [~select: ]
  <Apply>
  <Close>
```

### Status and Statistics > sFlow > sFlow Statistics

_classic page, menu id 7150_

```text
## sFlow Statistics
Refresh Rate : [select: No Refresh|15 sec|30 sec|60 sec]
sFlow Statistics Table
<~No entry selected.>
<Clear All Interfaces Counters>
<Refresh(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Port | Packets Sampled | Datagrams Sent to Receiver |
  (27 rows; row: (o))
```

### Status and Statistics > View Log > RAM Memory

_classic page, menu id 1900_

```text
## RAM Memory
Alert Icon Blinking :
Enabled
<Disable Alert Icon Blinking>
Pop-Up Syslog Notifications :
Enabled
<Disable Pop-Up Syslog Notifications>
Current Logging Threshold :
Informational Edit
RAM Memory Log Table
<Proceed>
TABLE columns: Log Index | Log Time | Severity | Description
  (51 rows; row: )
```

### Status and Statistics > View Log > Flash Memory

_classic page, menu id 1910_

```text
## Flash Memory
Current Logging Threshold :
Error Edit
Flash Memory Log Table
<Proceed>
TABLE columns: Log Index | Log Time | Severity | Description
  (3 rows; row: )
```


## Administration

### Administration > System Settings

_classic page, menu id 3130_

```text
## System Settings
<Apply>
<Cancel>
## System Settings
System Description : Catalyst 1300 Series Managed Switch, 8-port 2.5GE, 16-port GE, PoE, 4x10G SFP+ (C1300-24MGP-4X)
System Location :
[text max160] (0/160 characters used)
System Contact :
[text max160] (0/160 characters used)
Host Name :
(o) Use Default
(o) User Defined [~text max58] (12/58 characters used; Default: <host>)
## Custom Banner Settings
Login Banner :
[textarea]
(0/1000 characters used)
<Preview...>
Welcome Banner :
[textarea]
(0/1000 characters used)
<Preview...>
```

### Administration > IOS Configuration Conversion

_classic page, menu id 9910_

```text
## IOS Configuration Conversion
<Go>
```

### Administration > Console Settings

_classic page, menu id 4470_

```text
## Console Settings
<Apply>
<Cancel>
Console Port Baud Rate :
(o) Auto Detection
(o) Static [~select: 9600|19200|38400|57600|115200] Bits/sec (Default: 115200)
```

### Administration > Stack Management

_classic page, menu id 7070_

```text
## Stack Management
<~Apply and Reboot>
<Cancel>
## Stack Operational Status
Stack Topology : Chain
Stack Active : Unit 1
## Unit View and Stack Port Configuration
Unit 1 (Active) - C1300-24MGP-4X
Stacking port
Network port
Active stack connection
Unit ID After Reset : [select: Auto|1|2|3|4|5|6|7|8]
Unit 1 Stack Connection Speed : Auto
```

### Administration > Bluetooth Settings

_classic page, menu id 8300_

```text
## Bluetooth Settings
<Apply>
<Cancel>
<Display Sensitive Data as Plaintext>
Bluetooth Service :
[☐] Enable
PIN :
(o) Encrypted [text]
(o) Plaintext [~text max4]
4 Digits
Bluetooth Device Name :
(o) Switch Host Name
(o) User Defined [~text max20]
(0/20 characters used)
BT Interface Description :
[text max64] (0/64 characters used)
BT IP Interface :
(o) None
(o) User Defined
BT IP Address :
[~text]
BT IP Mask :
(~o) Network Mask [~text max15]
(~o) Prefix Length [~text max2]
(Range: 8 - 30)
Dongle Present : No
State : Not Ready
```

### Administration > User Accounts

_classic page, menu id 2010_

```text
## User Accounts
<Apply>
<Cancel>
Password Recovery Service :
[☐] Enable
User Account Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] User Name User Level
[☐] jvitteto Read/Write Management Access (15)
--- DIALOG via Add ---
  For password strength requirements, refer to the user guide.
  ## New User
  User Name :
  [text max20]
  (0/20 characters used)
  <Suggest Password>
  Password :
  [password max64]
  (0/64 characters used)
  Confirm Password : [password max64]
  Password Strength Meter :
  Below Minimum
  User Level :
  (o) Read-Only CLI Access (1)
  (o) Read/Limited Write CLI Access (7)
  (o) Read/Write Management Access (15)
  <Apply>
  <Close>
```

### Administration > Idle Session Timeout

_classic page, menu id 2020_

```text
## Idle Session Timeout
<Apply>
<Cancel>
HTTP Session Timeout : [select: 1|5|10|30|Never] min
HTTPS Session Timeout : [select: 1|5|10|30|Never] min
Console Session Timeout : [select: 1|5|10|30|Never] min
Telnet Session Timeout : [select: 1|5|10|30|Never] min
SSH Session Timeout : [select: 1|5|10|30|Never] min
```

### Administration > Time Settings > System Time

_classic page, menu id 1360_

```text
## System Time
<Apply>
<Cancel>
Dynamic Time Zone and Daylight Saving Time configurations from DHCP, if received, override manual configurations.
Actual Time (From SNTP Server):
12:42:45; 2026-Dec-14; MST
Last Synchronized Server : time-a.timefreq.bldrdoc.gov Unicast , Stratum 1
## Clock Source Settings
Main Clock Source (SNTP Servers) :
[☐] Enable
Alternate Clock Source (PC via active HTTP/HTTPS sessions) :
[☐] Enable
## Manual Settings
Set the date and time manually, or click here to import them from your computer.
Date :
[~text]
YYYY-MMM-DD
Local Time :
[~text]
HH:MM:SS
## Time Zone Settings
Get Time Zone from DHCP :
[☐] Enable
Time Zone from DHCP : N \ A
Time Zone Offset : [select: UTC -12:00|UTC -11:00|UTC -10:00|UTC -9:30|UTC -9:00|UTC -8:00 …(39 options)]
Time Zone Acronym :
[text max4]
(3/4 characters used). Only letters can be included
## Daylight Savings Settings
Daylight Savings :
[☐] Enable
Time Set Offset :
[~text]
min (Range: 1 - 1440, Default: 60)
Daylight Savings Type :
(~o) USA
(~o) European
(~o) By dates
(~o) Recurring
From :
[~text] YYYY-MMM-DD [~text] HH:MM
To :
[~text] YYYY-MMM-DD [~text] HH:MM
From :
Day : [~select: Sun|Mon|Tue|Wed|Thu|Fri|Sat] Week : [~select: First|2|3|4|Last] Month : [~select: Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec] Time : [~text] HH:MM
To :
Day : [~select: Sun|Mon|Tue|Wed|Thu|Fri|Sat] Week : [~select: First|2|3|4|Last] Month : [~select: Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec] Time : [~text] HH:MM
```

### Administration > Time Settings > SNTP Unicast

_classic page, menu id 2030_

```text
## SNTP Unicast
<Apply>
<Cancel>
The Main Clock Source (SNTP Servers) must be enabled for SNTP Client Unicast to operate. Main Clock Source (SNTP Servers) is currently enabled.
SNTP Client Unicast :
[☐] Enable
IPv4 Source Interface : [select: Auto|VLAN 1|VLAN 998]
IPv6 Source Interface : [select: Auto|VLAN 1]
Unicast SNTP Server Table
<Add(icon)>
<~Delete(icon)>
<Restore Default Servers>
[☐] SNTP Server Poll Interval Authentication Key ID Stratum Level Status Last Response Offset Delay Source Interface
[☐] pool.ntp.org Enabled 0 2 Up 14.12.2026 10:55:41 2101.2392489 0 Static
[☐] time-pnp.cisco.com Enabled 0 255 Down 31.12.1899 17:0:0 0 0 Static
[☐] time-a.timefreq.bldrdoc.gov Enabled 0 1 Up 14.12.2026 12:38:6 087.9841210 0 Static
[☐] time-b.timefreq.bldrdoc.gov Enabled 0 1 Up 14.12.2026 10:55:42 2101.8332428 0 Static
[☐] time-c.timefreq.bldrdoc.gov Enabled 0 255 Down 31.12.1899 17:0:0 0 0 Static
--- DIALOG via Add ---
  Server Definition :
  (o) By IP address (o) By name
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  SNTP Server IP Address/Name :
  [text max15]
  Poll Interval :
  [☐] Enable
  Authentication :
  [~☐] Enable
  Authentication Key ID : [~select: ]
  <Apply>
  <Close>
```

### Administration > Time Settings > SNTP Multicast/Anycast

_classic page, menu id 4340_

```text
## SNTP Multicast/Anycast
<Apply>
<Cancel>
The Main Clock Source (SNTP Servers) must be enabled for SNTP Client Multicast/Anycast to operate. Main Clock Source (SNTP Servers) is currently enabled.
SNTP IPv4 Multicast Client Mode (Client Broadcast Reception) :
[☐] Enable
SNTP IPv6 Multicast Client Mode (Client Broadcast Reception) :
[☐] Enable
SNTP IPv4 Anycast Client Mode (Client Broadcast Transmission) :
[☐] Enable
SNTP IPv6 Anycast Client Mode (Client Broadcast Transmission) :
[☐] Enable
SNTP Multicast/Anycast Interface Table
<Add(icon)>
<~Delete(icon)>
[~☐] Interface
0 results found.
--- DIALOG via Add ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8] (o) VLAN [~select: 1|10|11|998]
  <Apply>
  <Close>
```

### Administration > Time Settings > SNTP Authentication

_classic page, menu id 1230_

```text
## SNTP Authentication
<Apply>
<Cancel>
SNTP Authentication :
[☐] Enable
SNTP Authentication Key Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
<~No SNTP Authentication Key exists>
[~☐] Authentication Key ID Authentication
Key (Encrypted) Trusted Key Authentication Method
0 results found.
--- DIALOG via Add ---
  Authentication Key ID : [text max10]
  (Range: 1 - 4294967295)
  Authentication Key :
  (o) User Defined (Encrypted) [~text]
  (o) User Defined (Plaintext) [text max32]
  (0/32 characters used)
  Authentication Method :
  (o) MD5
  (o) SHA1
  (o) SHA2-256
  (o) HMAC-SHA2-256
  Trusted Key :
  [☐] Enable
  <Apply>
  <Close>
```

### Administration > Time Settings > Time Range

_classic page, menu id 2640_

```text
## Time Range
<Recurring Range>
Time Range Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Time Range Name Absolute Starting Time Absolute Ending Time
0 results found.
--- DIALOG via Add ---
  Time Range Name :
  [text max32]
  (0/32 characters used)
  Absolute Starting Time :
  (o) Immediate
  (o) Date [~select: 2020|2021|2022|2023|2024|2025 …(78 options)] [~select: Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec] [~select: 01|02|03|04|05|06 …(31 options)] Time [~select: 00|01|02|03|04|05|06|07|08|09|10|11|12|13|14|15|16|17|18|19|20|21|22|23] [~select: 00|01|02|03|04|05 …(60 options)] HH:MM
  Absolute Ending Time :
  (o) Infinite
  (o) Date [~select: 2020|2021|2022|2023|2024|2025 …(78 options)] [~select: Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec] [~select: 01|02|03|04|05|06 …(31 options)] Time [~select: 00|01|02|03|04|05|06|07|08|09|10|11|12|13|14|15|16|17|18|19|20|21|22|23] [~select: 00|01|02|03|04|05 …(60 options)] HH:MM
  <Apply>
  <Close>
```

### Administration > Time Settings > Recurring Range

_classic page, menu id 3160_

```text
## Recurring Range
<Time Range>
Recurring Range Table
<~Add(icon)>
<~Delete(icon)>
Filter :
Time Range Name equals to [~select: ]
<~No Time Range exist.>
[~☐] Recurring Starting Time Recurring Ending Time
0 results found.
```

### Administration > System Log > Log Settings

_classic page, menu id 2050_

```text
## Log Settings
<Apply>
<Cancel>
Logging :
[☐] Enable
Syslog Aggregator :
[☐] Enable
Max. Aggregation Time :
[~text max4]
sec (Range: 15 - 3600, Default: 300)
Enable Flash Memory Logging Threshold :
[☐] Enable
Flash Memory Logging Threshold :
[~text max2]
percent (Range: 1 - 99)
Originator Identifier :
(o) None
(o) Hostname
(o) IPv4 Address
(o) IPv6 Address
(o) User Defined [~text max160]
(0/160 characters used)
Log Timestamp Timezone :
(o) Local Time
(o) UTC
Include Milliseconds :
[☐] Enable
Show Timezone :
[☐] Enable
## RAM Memory Logging
Emergency : [☐]
Alert : [☐]
Critical : [☐]
Error : [☐]
Warning : [☐]
Notice : [☐]
Informational : [☐]
Debug : [☐]
## Flash Memory Logging
Emergency : [☐]
Alert : [☐]
Critical : [☐]
Error : [☐]
Warning : [☐]
Notice : [☐]
Informational : [☐]
Debug : [☐]
```

### Administration > System Log > Remote Log Servers

_classic page, menu id 2060_

```text
## Remote Log Servers
<Apply>
<Cancel>
IPv4 Source Interface : [select: Auto|VLAN 1|VLAN 998]
IPv6 Source Interface : [select: Auto|VLAN 1]
Remote Log Servers Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Log Server Protocol Port Facility Description Minimum Severity
0 results found.
--- DIALOG via Add ---
  Server Definition :
  (o) By IP address (o) By name
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  Log Server IP Address/Name :
  [text max15]
  Protocol : (o) UDP (o) TCP
  Port :
  [text max5]
  (Range: 1 - 65535, Default: 514)
  Facility : [select: Local 0|Local 1|Local 2|Local 3|Local 4|Local 5|Local 6|Local 7]
  Description :
  [textarea]
  Minimum Severity : [select: Emergency|Alert|Critical|Error|Warning|Notice|Informational|Debug]
  <Apply>
  <Close>
```

### Administration > File Management > Firmware Operations

_classic page, menu id 7080_

```text
## Firmware Operations
<Apply>
<Cancel>
Active Firmware File : image_Cat1200_1300_4.1.9.92_official_key.bin
Active Firmware Version : <ipv4>
Operation Type :
(o) Update Firmware
(o) Backup Firmware
(o) Swap Image
Copy Method :
(o) HTTP/HTTPS
(o) USB
(o) TFTP
(o) SCP (File transfer via SSH)
File Name :
IFRAME>>
  [file]
<<IFRAME
```

### Administration > File Management > File Operations

_classic page, menu id 7090_

```text
## File Operations
<Apply>
<Cancel>
Operation Type :
(o) Update File
(o) Backup File
(o) Duplicate
Destination File Type :
(o) Running Configuration
(o) Startup Configuration
(~o) Mirror Configuration
(~o) Logging File
(o) Language File
(~o) Dashboard Info File
Copy Method :
(o) HTTP/HTTPS
(o) USB
(o) Internal Flash
(o) TFTP
(o) SCP (File transfer via SSH)
File Name :
IFRAME>>
  [file]
<<IFRAME
```

### Administration > File Management > File Directory

_classic page, menu id 7430_

```text
## File Directory
<Apply>
<Cancel>
Auto Mirror Configuration :
[☐] Enable
File Table
<~Del(icon)>
<Refresh(icon)>
Free Space : 163672/305484 KB
Drive :
[select: Flash|USB]
<Go>
[☐] File Name Permissions Size Last Modified Full Path
[☐] cap_cpumon_mxnmzj6k.pcap Execute 3075629 2026-Dec-14 11:59:16 cap_cpumon_mxnmzj6k.pcap
[☐] cpumon1.pcap Execute 1564961 2026-Dec-14 10:53:13 cpumon1.pcap
[☐] cpumon2.pcap Execute 1674635 2026-Dec-14 11:10:15 cpumon2.pcap
[☐] cpumon3.pcap Execute 809733 2026-Dec-14 11:19:19 cpumon3.pcap
[☐] cpumon4.pcap Execute 578377 2026-Dec-14 11:23:16 cpumon4.pcap
[~☐] system 1608 2026-Dec-14 11:25:14
```

### Administration > File Management > DHCP Auto Update

_classic page, menu id 2210_

```text
## DHCP Auto Update
<Apply>
<Cancel>
Auto Configuration Via DHCP :
[☐] Enable
Download Protocol :
(o)
Auto by File Extension
File Extension for SCP :
[text max16]
(3/16 characters used)
(o) TFTP Only
(o) SCP Only
Image Auto Update via DHCP :
[☐] Enable
Download Protocol :
(o)
Auto by File Extension
File Extension for SCP :
[text max16]
(3/16 characters used)
(o) TFTP Only
(o) SCP Only
## SSH Settings For SCP
Remote SSH Server Authentication :
Disabled
SSH Client Authentication : Use SSH Client System Credentials
Backup Server Definition :
(o) By IP address (o) By name
IP Version :
(o) Version 6 (o) Version 4
IPv6 Address Type :
(~o) Link Local (~o) Global
Link Local Interface : [~select: VLAN 1]
Backup Server IP Address/Name :
[text max15]
Backup Configuration File Name :
[text max160]
(0/160 characters used)
Backup Indirect Image File Name :
[text max160]
(0/160 characters used)
Last Auto Configuration Server IP Address :
Last Auto Configuration File Name :
Note: DHCP Auto Configuration / Image is operational only when the IP Address configuration is dynamic.
```

### Administration > Cisco Business Dashboard Settings

_classic page, menu id 7550_

```text
## Cisco Business Dashboard Settings
<Apply>
<Cancel>
<Display Sensitive Data as Encrypted>
<~A dashboard connection is not enabled>
<Clear Probe Database>
Probe Operation :
[☐] Enable
Probe Status : Inactive
Probe Version : 2.10.1.20250619
Logging Threshold : [select: Information|Debug|Warning|Error]
All Module Logging :
[☐] Enable
Call Home Logging :
[☐] Enable
Discovery Logging :
[☐] Enable
Services Logging :
[☐] Enable
System Logging :
[☐] Enable
Northbound Logging :
[☐] Enable
Southbound Logging :
[☐] Enable
Dashboard Connection :
[☐] Enable
Dashboard Status :
Disconnected
( unavailable - unavailable )
Dashboard Definition :
(o) By IP Address (o) By Name
IP Address/Name :
[text max15]
Dashboard Port :
(o) Use Default (443)
(o) User Defined
[~text max5]
(1 - 65535)
Connection Setup :
(o) Online with Web Browser (o) Offline with Access Key
Access Key ID :
[~text max24]
(0/24 characters used)
Access Key Secret :
(~o) Encrypted
[~text max200]
(~o) Plaintext
[~text max160]
(0/160 characters used)
```

### Administration > PNP > PNP Settings

_classic page, menu id 7532_

```text
## PNP Settings
<Apply>
<Cancel>
<Display Sensitive Data as Plaintext>
PNP State :
[☐] Enable
## PNP Transport
Settings Definition :
(o) Default Settings (From DHCP option 43)
(o) Manual Settings
Transport Protocol :
(~o) HTTP
(~o) HTTPS
TCP Port :
[~text max5]
(Range: 1 - 65535, Default: 80)
Server Definition :
(~o) By IP address (~o) By name
IP Version :
(~o) Version 6 (~o) Version 4
Server IPv6 Address Type :
(~o) Link Local (~o) Global
Link Local Interface : [~select: VLAN 1]
Server IP Address/Name :
[~text max158]
## PNP User
User Definition :
(o) Default Settings (From DHCP option 43)
(o) Manual Settings
User Name :
[~text max64]
(0/64 characters used)
Password :
(~o) Encrypted
[~text max200]
(~o) Plaintext
[~text max64]
(0/64 characters used)
## PNP Behavior Settings
Reconnection Interval :
(o) Use Default
(o) User Defined
[~text max7]
sec (Range: 1 - 2000000, Default: 30)
Discovery Timeout :
[text max7]
sec (Range: 1 - 2000000, Default: 60)
Timeout Exponential Factor :
[text max1]
(Range: 1 - 9, Default: 3)
Max Discovery Timeout :
[text max7]
sec (Range: 1 - 2000000, Default: 540)
Watchdog Timeout :
[text max3]
sec (Range: 1 - 180, Default: 60)
```

### Administration > PNP > PNP Session

_classic page, menu id 7531_

```text
## PNP Session
<Resume>
Administrative Status : Disabled
Operational Status : Ready
PNP Agent State : Disabled
Transport Protocol : HTTPS (Default Value)
TCP Port : 443 (Default Value)
Server IP Address : devicehelper.cisco.com (Default Value)
Username :
Password MD5 :
```

### Administration > Reboot

_classic page, menu id 1630_

```text
## Reboot
<Reboot>
<~No reboot scheduled>
<Cancel>
To reboot the stack click the 'Reboot' button.
Reboot :
(o) Immediate
(o) Date [~select: Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec] [~select: 01|02|03|04|05|06 …(31 options)] Time [~select: 00|01|02|03|04|05|06|07|08|09|10|11|12|13|14|15|16|17|18|19|20|21|22|23] [~select: 00|01|02|03|04|05 …(60 options)] HH:MM
(o) In
[~select: 00|01|02|03|04|05|06|07|08|09|10|11|12|13|14|15|16|17|18|19|20|21|22|23] Days [~select: 00|01|02|03|04|05|06|07|08|09|10|11|12|13|14|15|16|17|18|19|20|21|22|23] Hours [~select: 00|01|02|03|04|05 …(60 options)] Minutes
[☐] Restore to Factory Defaults
[☐] Clear Startup Configuration File
```

### Administration > Hardware Resources

_classic page, menu id 3300_

```text
## Hardware Resources
<Apply>
<Cancel>
Maximum IPv4 Policy Based Routes :
(o) Use Default
(o) User Defined [~text max2]
(Range: 0 - 32, Default: 12)
Maximum IPv6 Policy Based Routes :
(o) Use Default
(o) User Defined [~text max2]
(Range: 0 - 32, Default: 12)
Maximum VLAN Mapping Entries :
(o) Use Default
(o) User Defined [~text max3]
(Range: 0 - 228, Default: 0)
Hardware Based Routing : Active
```

### Administration > Discovery - Bonjour

_classic page, menu id 3110_

```text
## Discovery - Bonjour
<Apply>
<Cancel>
Discovery :
[☐] Enable
Bonjour Discovery Interface Control Table
<addButton(icon)>
<~Delete(icon)>
[☐] Interface Name IP Address
[☐] VLAN 1 <ipv4>
Note: Bonjour will only advertise on the IP interfaces configured in the Bonjour Discovery Interface Control Table.
```

### Administration > Discovery - Bonjour

_classic page, menu id 3110_

```text
## Discovery - Bonjour
<Apply>
<Cancel>
Discovery :
[☐] Enable
Bonjour Discovery Interface Control Table
<addButton(icon)>
<~Delete(icon)>
[☐] Interface Name IP Address
[☐] VLAN 1 <ipv4>
Note: Bonjour will only advertise on the IP interfaces configured in the Bonjour Discovery Interface Control Table.
```

### Administration > Discovery - LLDP > Properties

_new-style page, menu id 2220_

```text
## Properties
<Apply>
<Cancel>
## LLDP Properties
LLDP Status :
[☐] Enable
LLDP Frames Handling :
(~o) Filtering
(~o) Flooding
TLV Advertise Interval :
(o) Use Default
(o) User Defined [~text max5]
sec (Range: 5 - 32768, Default: 30)
Topology Change SNMP Notification Interval :
(o) Use Default
(o) User Defined [~text max4]
sec (Range: 5 - 3600, Default: 5)
Hold Multiplier :
(o) Use Default
(o) User Defined [~text max2]
(Range: 2 - 10, Default: 4)
Reinitializing Delay :
(o) Use Default
(o) User Defined [~text max2]
sec (Range: 1 - 10, Default: 2)
Transmit Delay :
(o) Use Default
(o) User Defined [~text max4]
sec (Range: 1 - 8192, Default: 2)
Chassis ID Advertisement :
(o) MAC Address
(o) Host Name
## LLDP-MED Properties
Fast Start Repeat Count :
[text max2]
Times (Range: 1 - 10, Default: 3)
```

### Administration > Discovery - LLDP > Port Settings

_new-style page, menu id 2230_

```text
## Port Settings
LLDP Port Setting Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Entry No. | Interface | Administrative Status | SNMP Notification | Selected Optional TLVs | Management IP Address // Mode | IP Address
  (27 rows; row: (o))
--- DIALOG via Edit ---
  ## Properties
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  Administrative Status :
  (o) Tx Only
  (o) Rx Only
  (o) Tx & Rx
  (o) Disable
  SNMP Notification :
  [☐] Enable
  Available Optional TLVs : Selected Optional TLVs :
  [select: Port Description|System Description|802.3 MAC-PHY|802.3 Link Aggregation|802.3 Maximum Frame Size (multi)]
  [select: System Name|System Capabilities|802.3 Power via MDI (multi)]
  ## Management Address Optional TLV
  Advertisement Mode :
  (o) Auto Advertise
  (o) None
  (o) Manual Advertise
  IP Address : [~select: <ipv4>]
  ## 802.1 VLAN and Protocol
  PVID :
  [☐] Enable
  Port & Protocol VLAN ID :
  [text]
  (VLAN Range; Example: 1,3,5-10)
  VLAN ID :
  [text]
  (VLAN Range; Example: 1,3,5-10)
  Protocol IDs Selected Protocol IDs
  [select: RSTP (multi)]
  [select: (multi)]
  <Apply>
  <Close>
```

### Administration > Discovery - LLDP > LLDP MED Network Policy

_new-style page, menu id 2240_

```text
## LLDP MED Network Policy
<Apply>
<Cancel>
LLDP MED Network Policy for Voice Application : [☐] Auto
LLDP MED Network Policy Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Network Policy Number Application VLAN ID VLAN Type User Priority DSCP Value
0 results found.
--- DIALOG via Add ---
  Network Policy Number : [select: 1|2|3|4|5|6 …(32 options)]
  Application : [select: Voice|Voice Signaling|Guest Voice|Guest Voice Signaling|Softphone Voice|Video Conferencing|Streaming Video|Video Signaling]
  VLAN ID : [text max4]
  (Range: 0 - 4095)
  VLAN Type :
  (o) Tagged
  (o) Untagged
  User Priority : [select: 0|1|2|3|4|5|6|7]
  DSCP Value : [select: 0|1|2|3|4|5 …(64 options)]
  <Apply>
  <Close>
```

### Administration > Discovery - LLDP > LLDP MED Port Settings

_new-style page, menu id 2250_

```text
## LLDP MED Port Settings
LLDP MED Network Policy for Voice Application is in Auto mode.
LLDP MED Port Setting Table
<~Copy(icon)>
<~Edit(icon)>
<~No entry selected.>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Entry No. | Port | LLDP MED Status | SNMP Notification | User Defined Network Policy | Location | PoE | Inventory |  // Active | Application
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  LLDP MED Status :
  [☐] Enable
  SNMP Notification :
  [☐] Enable
  Available Optional TLVs : Selected Optional TLVs :
  [select: Location|PoE-PSE|Inventory (multi)]
  [select: Network Policy (multi)]
  Available Network Policies : Selected Network Policies :
  [select: (multi)]
  [select: (multi)]
  Location Coordinate :
  [text max47]
  (16 pairs of hexadecimal characters)
  Location Civic Address :
  [text max325]
  (6-160 pairs of hexadecimal characters)
  Location ECS ELIN :
  [text max59]
  (10-25 pairs of hexadecimal characters)
  <Apply>
  <Close>
```

### Administration > Discovery - LLDP > LLDP Port Status

_new-style page, menu id 3140_

```text
## LLDP Port Status
## LLDP Port Status Global Information
Chassis ID Subtype : MAC address
Chassis ID : <mac>
System Name : <host>
System Description : Catalyst 1300 Series Managed Switch, 8-port 2.5GE, 16-port GE, PoE, 4x10G SFP+ (C1300-24MGP-4X)
Supported System Capabilities : Bridge , Router
Enabled System Capabilities : Bridge , Router
Port ID Subtype : Interface name
LLDP Port Status Table
<~No entry selected.>
<~No entry selected.>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Interface | LLDP Status | LLDP MED Status | Local PoE (Power Type, Power Source, Power Priority, Power Value) | Remote PoE (Power Type, Power Source, Power Priority, Power Value) | # of neighbors | Neighbor capability of 1st device |
  (27 rows; row: (o))
```

### Administration > Discovery - LLDP > LLDP Local Information

_new-style page, menu id 3150_

```text
## LLDP Local Information
<LLDP Port Status Table>
Interface :
Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
## Global
Chassis ID Subtype : MAC address
Chassis ID : <mac>
System Name : <host>
System Description : Catalyst 1300 Series Managed Switch, 8-port 2.5GE, 16-port GE, PoE, 4x10G SFP+ (C1300-24MGP-4X)
Supported System Capabilities : Bridge , Router
Enabled System Capabilities : Bridge , Router
Port ID Subtype : Interface name
Port ID : gi1/0/1
Port Description : GigabitEthernet1/0/1
## Management Address
IPv4 Address : <ipv4>
IPv6 Global Address : N/A
IPv6 Link Local Address : N/A
## MAC/PHY Details
Auto-Negotiation Supported : True
Auto-Negotiation Enabled : True
Auto-Negotiation Advertised Capabilities : N/A
Operational MAU Type : Dot3MauType1000BaseTFD
## 802.3 Details
802.3 Maximum Frame Size : 1522
## 802.3 Link Aggregation
Aggregation Capability : Capable
Aggregation Status : Not aggregated
Aggregation Port ID : 0
## 802.3 Energy Efficient Ethernet (EEE)
Local Tx : N/A
Local Rx : N/A
Remote Tx Echo : N/A
Remote Rx Echo : N/A
## 802.3 Power via MDI
MDI Power Support Port Class :
PSE MDI Power Support :
PSE MDI Power State :
PSE Power Pair Control Ability :
PSE Power Pair :
PSE Power Class :
Power Type :
Power Source :
Power Priority :
PD Requested Power Value : N/A
PSE Allocated Power Value : N/A
## 4-Wire Power via MDI
4-Pair PoE Supported : No
Spare Pair Detection/Classification Required : No
PD Spare Pair Desired State : Disabled
PD Spare Pair Operational State : Disabled
## MED Details
Capabilities Supported : Capabilities , Network policy , Location , Extended PSE , Inventory
Current Capabilities : Capabilities , Network policy
Device Class : Network connectivity
## Extended PSE Information
PoE Device Type : Power sourcing entity
PoE Power Source : Unknown
PoE Power Priority : Low
PoE Power Value : 25.5 Watts
## Inventory Information
Hardware Revision : V01
Firmware Revision : 2.0.18
Software Revision : <ipv4>
Serial Number : <serial>
Manufacturer Name : Cisco
Model Name : C1300-24MGP-4X
Asset ID : N/A
## Location Information
Civic : N/A
Coordinates : N/A
ECS ELIN : N/A
Network Policy Table
TABLE columns: Application Type | VLAN ID | VLAN Type | User Priority | DSCP |
  (1 rows; row: )
```

### Administration > Discovery - LLDP > LLDP Neighbor Information

_new-style page, menu id 2260_

```text
## LLDP Neighbor Information
<LLDP Port Status Table>
LLDP Neighbor Table
<~Del(icon)>
<~No entry selected.>
<Refresg(icon)>
Filter :
[☐] Local Port equals to [~select: TW1/24|GE2/3|TW2/24]
<~No filter defined.>
<~No active filter.>
[☐] Local Port Chassis ID Subtype Chassis ID Port ID Subtype Port ID System Name Time to Live
[☐] TW1/24 MAC address <mac> Interface name gi1/0/19 C1300X-24T-4X 92
[☐] GE2/3 Network address <ipv4> Local 0CD5D39E9C4E:P1 SEP0CD5D39E9C4E.internal.ciscotempe.com 131
[☐] TW2/24 MAC address <mac> Interface name gi1/0/17 C1300X-24T-4X 107
```

### Administration > Discovery - LLDP > LLDP Statistics

_new-style page, menu id 2270_

```text
## LLDP Statistics
LLDP Statistics Table
<Refresh(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns: Interface | Tx Frames | Rx Frames | Rx TLVs | Neighbor's Information Deletion Count |  // Total | Total | Discarded | Errors | Discarded | Unrecognized
  (27 rows; row: )
```

### Administration > Discovery - LLDP > LLDP Overloading

_new-style page, menu id 2280_

```text
## LLDP Overloading
LLDP Overloading Table
<~No entry selected.>
<Refresh(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Interface | Total Bytes In-Use | Available Bytes Left | Status |
  (27 rows; row: (o))
```

### Administration > Discovery - CDP > Properties

_classic page, menu id 3280_

```text
## Properties
<Apply>
<Cancel>
CDP Status :
[☐] Enable
CDP Frames Handling :
(~o) Bridging
(~o) Filtering
(~o) Flooding
CDP Voice VLAN Advertisement :
[☐] Enable
CDP Mandatory TLVs Validation :
[☐] Enable
CDP Version :
(o) Version 1
(o) Version 2
CDP Hold Time :
(o) Use Default
(o) User Defined [~text max3]
sec (Range: 10 - 255, Default: 180)
CDP Transmission Rate :
(o) Use Default
(o) User Defined [~text max3]
sec (Range: 5 - 254, Default: 60)
Device ID Format :
(o) MAC Address
(o) Serial Number
(o) Hostname
Source Interface :
(o) Use Default
(o) User Defined
Interface :
Unit [~select: 1|2] Port [~select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
Syslog Voice VLAN Mismatch :
[☐] Enable
Syslog Native VLAN Mismatch :
[☐] Enable
Syslog Duplex Mismatch :
[☐] Enable
```

### Administration > Discovery - CDP > Interface Settings

_classic page, menu id 3310_

```text
## Interface Settings
CDP Interface Settings Table
<~Copy(icon)>
<~Edit(icon)>
<~No entry selected.>
<~No entry selected.>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Entry No. | Interface | CDP Status | Reporting Conflicts with CDP Neighbors | No. of Neighbors |  |  // Voice VLAN | Native VLAN | Duplex
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  CDP Status :
  [☐] Enable
  Syslog Voice VLAN Mismatch :
  [☐] Enable
  Syslog Native VLAN Mismatch :
  [☐] Enable
  Syslog Duplex Mismatch :
  [☐] Enable
  <Apply>
  <Close>
```

### Administration > Discovery - CDP > CDP Local Information

_classic page, menu id 3390_

```text
## CDP Local Information
Interface :
Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
CDP State : Enabled
## Device ID TLV
Device ID Type : MAC address
Device ID : <mac>
## System Name TLV
System Name : <host>
## Address TLV
Address 1 : <ipv4>
Address 2 : N/A
Address 3 : N/A
## Port TLV
Port ID : gi1/0/1
## Capabilities TLV
Capabilities : Router, Switch, IGMP
## Version TLV
Version : <ipv4>
## Platform TLV
Platform : Cisco C1300-24MGP-4X (PID:C1300-24MGP-4X)-VSD
## Native VLAN TLV
Native VLAN : 10
## Full/Half Duplex TLV
Duplex : Full
## Appliance TLV
Appliance ID : N/A
Appliance VLAN ID : N/A
## Extended Trust TLV
Extended Trust : No extended trust
## CoS for Untrusted Ports TLV
CoS for Untrusted Ports : 0
## Power Available TLV
Request ID : 0
Power Management ID : 17714
Available Power : 30000 milliwatts
Management Power Level : No preference
## 4-Wire Power via MDI (UPOE) TLV
4-Pair PoE Supported : No
Spare Pair Detection/Classification Required : No
PD Spare Pair Desired State : Disabled
PD Spare Pair Operational State : Disabled
```

### Administration > Discovery - CDP > CDP Neighbor Information

_classic page, menu id 3260_

```text
## CDP Neighbor Information
CDP Neighbor Information Table
<Clear Table>
<~No entry selected.>
<Refresh(icon)>
Filter : [☐] Local interface equals to [~select: TW1/24|GE2/3|TW2/24]
<~Go>
<~Clear Filter>
TABLE columns:  | Device ID | System Name | Local Interface | Advertisement Version | Time to Live (sec) | Capabilities | Platform | Neighbor Interface
  (3 rows; row: (o))
```

### Administration > Discovery - CDP > CDP Statistics

_classic page, menu id 4330_

```text
## CDP Statistics
CDP Statistics Table
<~No entry selected.>
<No entry selected.>
<Refresh(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Interface | Packets Received | Packets Transmitted | CDP Error Statistics |  // Version 1 | Version 2 | Total | Version 1 | Version 2 | Total | Illegal Checksum | Other Errors | Neighbors Over Maximum
  (27 rows; row: (o))
```

### Administration > Locate Device

_classic page, menu id 7520_

```text
## Locate Device
<Start>
Locate this switch by flashing its port LEDs.
Duration :
[text max4]
sec (Range: 5 - 3600, Default: 60)
Unit ID : [select: All|1|2]
```

### Administration > Ping

_classic page, menu id 3220_

```text
## Ping
<Activate Ping>
<Cancel>
Host Definition :
(o) By IP address (o) By name
IP Version :
(o) Version 6 (o) Version 4
Source IP : [select: Auto|<ipv4>(VLAN 998)]
Destination IPv6 Address Type :
(~o) Link Local (~o) Global
Link Local Interface : [~select: VLAN 1]
Destination IP Address/Name :
[text max15]
Ping Interval :
(o) Use Default
(o) User Defined [~text max5]
ms (Range: 50 - 65535, Default: 2000)
Number of Pings :
(o) Use Default
(o) User Defined [~text max5]
(Range: 1 - 65535, Default: 4)
Status :
## Ping Counters and Status
Number of Sent Packets : 0
Number of Received Packets : 0
Packet Loss : 0 %
Minimum Round Trip Time : 0 ms
Maximum Round Trip Time : 0 ms
Average Round Trip Time : 0 ms
Status : N/A
```

### Administration > Traceroute

_classic page, menu id 3400_

```text
## Traceroute
<Activate Traceroute>
<Cancel>
Host Definition :
(o) By IP address (o) By name
IP Version :
(o) Version 6 (o) Version 4
Source IP : [select: ]
Host IP Address/Name :
[text max15]
TTL :
(o) Use Default
(o) User Defined [~text max3]
(Range: 1 - 255, Default: 30)
Timeout :
(o) Use Default
(o) User Defined [~text max2]
sec (Range: 1 - 60, Default: 3)
```


## Port Management

### Port Management > Port Settings

_classic page, menu id 1480_

```text
## Port Settings
<Apply>
<Cancel>
Link Flap Prevention : [☐] Enable
Jumbo Frames : [☐] Enable
Jumbo frames configuration changes will take effect after saving the configuration and rebooting the switch.
Port Settings Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns: Entry No. | Port | Port Type | Operational Status | Link Status SNMP Traps | Time Range | Port Speed | Duplex Mode | LAG | Protection State |  // Name | State
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  Port Type : 1000M-Copper
  Port Description :
  [text max64]
  (0/64 characters used)
  Administrative Status :
  (o) Up
  (o) Down
  Operational Status : Up
  Link Status SNMP Traps :
  [☐] Enable
  Time Range :
  [~☐] Enable
  Time Range Name :
  [~select: ] Edit
  Operational Time Range State : N/A
  Auto Negotiation :
  [☐] Enable
  Operational Auto Negotiation : Enabled
  Administrative Port Speed :
  (~o) 10M
  (~o) 100M
  (~o) 1000M
  Operational Port Speed : 1000M
  Administrative Duplex Mode :
  (~o) Half
  (~o) Full
  Operational Duplex Mode : Full
  Auto Advertisement :
  [☐] Max Capability
  [~☐] 10 Full
  [~☐] 100 Full
  [~☐] 10 Half
  [~☐] 100 Half
  [~☐] 1000 Full
  Operational Advertisement :
  Max Capability
  Preference Mode :
  (o) Slave
  (o) Master
  Neighbor Advertisement :
  10 Half 10 Full 100 Half 100 Full 1000 Full
  Back Pressure :
  [~☐] Enable
  Flow Control :
  (o) Enable
  (o) Disable
  MDI/MDIX :
  (o) MDIX
  (o) MDI
  (o) Auto
  Operational MDI/MDIX : MDI
  Protected Port :
  [☐] Enable
  Member in LAG :
  <Apply>
  <Close>
```

### Port Management > Error Recovery Settings

_classic page, menu id 5040_

```text
## Error Recovery Settings
<Apply>
<Cancel>
Automatic Recovery Interval :
[text max5]
sec (Range: 30 - 86400, Default: 300)
## Automatic ErrDisable Recovery
Port Security :
[☐] Enable
802.1x Single Host Violation :
[☐] Enable
ACL Deny :
[☐] Enable
STP BPDU Guard :
[☐] Enable
STP Loopback Guard :
[☐] Enable
UDLD :
[☐] Enable
Loopback Detection :
[☐] Enable
Storm Control :
[☐] Enable
Link Flap Prevention :
[☐] Enable
Suspended (errDisabled) Interface Table
<~No entry selected.>
Filter :
[~☐] Suspension Reason equals to [~select: Port Security|802.1x|ACL Deny|STP BPDU Guard|STP Loopback Guard|UDLD|Loopback Detection|Storm Control|Link Flap Prevention|PCB Overheat]
<~No filter defined.>
<~No active filter.>
[~☐] Interface Suspension Reason
0 results found.
```

### Port Management > Loopback Detection Settings

_classic page, menu id 5210_

```text
## Loopback Detection Settings
<Apply>
<Cancel>
Loopback Detection :
[☐] Enable
Detection Interval :
[text max2]
Sec (Range: 5 - 60, Default: 30)
Loopback Detection Port Setting Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Entry No. | Interface Name | Loopback Detection State |  // Administrative | Operational
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Loopback Detection State :
  [☐] Enable
  <Apply>
  <Close>
```

### Port Management > Link Aggregation > LAG Management

_classic page, menu id 1340_

```text
## LAG Management
<Apply>
<Cancel>
Load Balance Algorithm :
(o) MAC Address
(o) IP/MAC Address
LAG Management Table
TABLE columns:  //  | LAG | Name | LACP | Link State | Active Member | Standby Member |
  (8 rows; row: (o))
```

### Port Management > Link Aggregation > LAG Settings

_classic page, menu id 1500_

```text
## LAG Settings
LAG Settings Table
<~Copy(icon)>
<~Edit(icon)>
TABLE columns:  | Entry No. | LAG | Description | Type | Status | Link Status SNMP Traps | Time Range | Auto Negotiation | Speed | Flow Control | Protection State |  // Name | State
  (8 rows; row: (o))
--- DIALOG via Edit ---
  LAG : [select: 1|2|3|4|5|6|7|8] LAG Type : 2500M-Eth
  Description :
  [text max64]
  (0/64 characters used)
  Administrative Status :
  (o) Up
  (o) Down
  Operational Status : Up
  Link Status SNMP Traps :
  [☐] Enable
  Time Range :
  [☐] Enable
  Time Range Name :
  [~select: ] Edit
  Operational Time Range State : N/A
  Administrative Auto Negotiation :
  [☐] Enable
  Operational Auto Negotiation : Enabled
  Administrative Speed :
  (~o) 100M
  (~o) 1000M
  (~o) 2500M
  Operational LAG Speed : 1000M
  Administrative Advertisement :
  [☐] Max. Capability
  [~☐] 100 Full
  [~☐] 2500 Full
  [~☐] 1000 Full
  Operational Advertisement :
  Max. Capability
  Administrative Flow Control :
  (o) Enable
  (o) Disable
  Operational Flow Control : Disabled
  Protected LAG :
  [☐] Enable
  <Apply>
  <Close>
```

### Port Management > Link Aggregation > LACP

_classic page, menu id 1070_

```text
## LACP
<Apply>
<Cancel>
LACP System Priority : [text max5]
(Range: 1 - 65535, Default: 1)
LACP Interface Table
<~Copy(icon)>
<~edtBtn(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Entry No. | Port | Port Priority | LACP Timeout |
  (27 rows; row: (o))
```

### Port Management > UDLD > UDLD Global Settings

_classic page, menu id 4810_

```text
## UDLD Global Settings
<Apply>
<Cancel>
Message Time : [text max2]
Sec (Range: 1 - 90, Default: 15)
## Fiber Port Settings
Fiber Port UDLD Default State :
(o) Disabled
(o) Normal
(o) Aggressive
```

### Port Management > UDLD > UDLD Interface Settings

_classic page, menu id 4811_

```text
## UDLD Interface Settings
UDLD Interface Settings
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns: Entry No. | Port | UDLD State | Bidirectional State | Number of Neighbors |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  UDLD State :
  (o) Default
  (o) Disabled
  (o) Normal
  (o) Aggressive
  <Apply>
  <Close>
```

### Port Management > UDLD > UDLD Neighbors

_classic page, menu id 4813_

```text
## UDLD Neighbors
UDLD Neighbor Table
TABLE columns:
Filter : [~☐] Interface Name equals to [~select: ]
<~Go>
<~No active filter.>
TABLE columns: Interface Name | Neighbor Information | State | Neighbor Expiration Time (Sec.) | Neighbor Message Time (Sec.) |  // Device ID | Device MAC | Device Name | Port ID
  (1 rows; row: )
```

### Port Management > PoE > Properties

_classic page, menu id 1860_

```text
## Properties
<Apply>
<Cancel>
Power Mode :
(o) Class Limit
(o) Port Limit
Traps :
[☐] Enable
Power Trap Threshold :
[text max2]
% (Range: 1 - 99, Default: 95)
PoE Properties Table
TABLE columns: Unit No. | Nominal Power | Allocated Power | Available Power | Software Version | PSE Chipset & Hardware Revision |
  (2 rows; row: )
```

### Port Management > PoE > Settings

_classic page, menu id 1850_

```text
## Settings
PoE Setting Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Entry No. | Port | Administrative Status | Operational Status | Time Range | Priority Level | Administrative PowerAllocation (mW) | Class | Class | Force Power | Force Four Pair | Max PowerAllocation (mW) | Power (mW) | PoE Standard // Name | State
  (25 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6|GE7|GE8|GE9|GE10|GE11|GE12|GE13|GE14|GE15|GE16|TW17|TW18|TW19|TW20|TW21|TW22|TW23|TW24]
  Administrative Status :
  [☐] Enable
  Time Range :
  [~☐] Enable
  Time Range Name :
  [~select: ] Edit
  Priority Level :
  (o) Critical
  (o) High
  (o) Low
  Force Power :
  [☐] Enable
  Class :
  0
  Max Power Allocation :
  30000 mW
  Negotiated Power :
  0 mW
  Power Negotiation Protocol :
  None
  Power Consumption :
  0 mW
  <Apply>
  <Close>
```

### Port Management > PoE > Statistics

_classic page, menu id 1950_

```text
## Statistics
<Clear Event Counters>
<View All Interfaces Statistics>
<View Interface History Graph>
<Refresh>
Interface :
Unit [select: 1|2] Port [select: All ports|GE1|GE2|GE3|GE4|GE5 …(25 options)]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
## Consumption History
Average Consumption over Last Hour : 0 Watts
Average Consumption over Last Day : 0 Watts
Average Consumption over Last Week : 0 Watts
## PoE Event Counters
Overload Counter : 0
Denied Counter : 0
Absent Counter : 0
Invalid Signature Counter : 0
```

### Port Management > Green Ethernet > Properties

_new-style page, menu id 2300_

```text
## Properties
<Apply>
<Cancel>
<Reset Energy Saving Counter>
For the functions and/or parameters configured on this page to become effective,
you may have to configure the corresponding port based parameters on Port Settings page.
Energy Detect Mode :
[☐] Enable
Short Reach :
[☐] Enable
Port LEDs :
[☐] Enable
802.3 Energy Efficient Ethernet (EEE) :
[☐] Enable
```

### Port Management > Green Ethernet > Port Settings

_new-style page, menu id 2310_

```text
## Port Settings
For the functions and/or parameters configured on this page to become effective, you may have to configure the corresponding global parameters on the Properties page.
## Global Parameter Status
Energy Detect Mode : Disabled Short Reach Mode : Disabled 802.3 Energy Efficient Ethernet (EEE) Mode : Enabled
Port Setting Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Entry No. | Port | Energy Detect | Short Reach | 802.3 Energy Efficient Ethernet (EEE) |  // Administrative | Operational | Reason | Administrative | Operational | Reason | Cable Length | Administrative | Operational | LLDP Administrative | LLDP Operational | EEE Support on Remote
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  Energy Detect :
  [☐] Enable
  Short Reach :
  [☐] Enable
  802.3 Energy Efficient Ethernet (EEE) :
  [☐] Enable
  802.3 Energy Efficient Ethernet (EEE) LLDP :
  [☐] Enable
  <Apply>
  <Close>
```


## Smartport

### Smartport > Properties

_new-style page, menu id 3340_

```text
## Properties
<Apply>
<Cancel>
Telephony OUI is currently disabled. Auto Smartport and Telephony OUI are mutually exclusive.
Administrative Auto Smartport :
(o) Disable
(o) Enable
(o) Enable by Auto Voice VLAN
Operational Auto Smartport : Disabled
Auto Smartport Device Detection Method :
[☐] CDP
[☐] LLDP
Operational CDP Status : Enabled
Operational LLDP Status : Enabled
Auto Smartport Device Detection :
[☐] Host
[☐] IP Phone
[☐] IP Phone + Desktop
[☐] Switch
[☐] Router
[☐] Wireless Access Point
```

### Smartport > Smartport Type Settings

_new-style page, menu id 3370_

```text
## Smartport Type Settings
Smartport Type Setting Table
<~Edit(icon)>
<~No entry selected.>
TABLE columns:  | Smartport Type | Macro | Parameter 1 | Parameter 2 | Parameter 3 |  // Name | Type | Name | Value | Name | Value | Name | Value
  (11 rows; row: (o))
--- DIALOG via Edit ---
  Port Type : [select: Printer|Desktop|Guest|Server|Host|IP Camera|IP Phone|IP Phone + Desktop|Switch|Router|Wireless Access Point]
  Macro Name : printer
  Macro Type :
  (o) Built-in Macro
  (~o) User Defined Macro
  User Defined Macro : [~select: ]
  ## Macro Parameters
  Parameter 1 Name : $native_vlan
  Parameter 1 Value :
  [text max32]
  Parameter 1 Description : The untag VLAN which will be configured on the port
  Parameter 2 Name : N/A
  Parameter 2 Value :
  [~text max32]
  Parameter 2 Description : N/A
  Parameter 3 Name : N/A
  Parameter 3 Value :
  [~text max32]
  Parameter 3 Description : N/A
  <Apply>
  <Restore Defaults>
  <Close>
```

### Smartport > Interface Settings

_new-style page, menu id 3360_

```text
## Interface Settings
<Apply>
<Cancel>
Reapply Smartport Macro :
(o) All Switches, Routers and Wireless Access Points
(o) All Switches
(o) All Routers
(o) All Wireless Access Points
The operational Auto Smartport status is disabled.
Interface Settings Table
<~Copy(icon)>
<~Edit(icon)>
<~No entry selected.>
<~No entry selected.>
<~Table not filtered by Smartport Type Unknown>
Filter :
Interface Type equals to [select: Port of Unit 1|Port of Unit 2|LAG]
[☐] Smartport Type equals to [~select: Unknown|Default|Printer|Desktop|Guest|Server|Host|IP Camera|IP Phone|IP Phone + Desktop|Switch|Router|Wireless Access Point]
<~No filter defined.>
TABLE columns:  | Entry No. | Interface | Interface Status | Smartport Type | Smartport Application Method | Persistent Status |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Smartport Type : Default
  Smartport Application : [select: Auto Smartport|Disable|Printer|Desktop|Guest|Server|Host|IP Camera|IP Phone|IP Phone + Desktop|Switch|Router|Wireless Access Point]
  Smartport Application Method : Auto Smartport
  Persistent Status :
  [☐] Enable
  ## Macro Parameters
  Parameter 1 Name : N/A
  Parameter 1 Value :
  [~text max32]
  Parameter 1 Description : N/A
  Parameter 2 Name : N/A
  Parameter 2 Value :
  [~text max32]
  Parameter 2 Description : N/A
  Parameter 3 Name : N/A
  Parameter 3 Value :
  [~text max32]
  Parameter 3 Description : N/A
  <Apply>
  <Close>
  <~Reset action avaliable only for unknown port type>
```


## VLAN Management

### VLAN Management > VLAN Settings

_classic page, menu id 1420_

```text
## VLAN Settings
VLAN Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[☐] VLAN ID VLAN Name Originators VLAN Interface State Link Status
SNMP Traps
[☐] 1 Default Enabled Enabled
[☐] 10 data Static Enabled Enabled
[☐] 11 ip-camera Static Enabled Enabled
[☐] 998 Static Enabled Enabled
--- DIALOG via Add ---
  (o) VLAN
  VLAN ID :
  [text max4]
  (Range: 2 - 4094)
  VLAN Name :
  [text max32]
  (0/32 characters used)
  VLAN Interface State : [☐] Enable
  Link Status SNMP Traps : [☐] Enable
  (o) Range
  VLAN Range : [~text max4] - [~text max4] (Range: 2 - 4094)
  <Apply>
  <Close>
```

### VLAN Management > Interface Settings

_classic page, menu id 1450_

```text
## Interface Settings
<Apply>
<Cancel>
Global Ethertype Tagging :
(o) Dot1q - 8100
(o) Dot1ad - 88a8
(o) 9100
(o) 9200
Interface Settings Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Entry No. | Interface | Switchport Mode | Interface VLAN Mode | Ethertype Tagging | AdministrativePVID | Frame Type | Ingress Filtering | Primary VLAN | Secondary VLANs |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Switchport Mode :
  (o) Layer 2
  (o) Layer 3
  Interface VLAN Mode : [select: Access|Trunk|General|Customer|Private VLAN - Host|Private VLAN - Promiscuous|VLAN Mapping - Tunnel|VLAN Mapping - One to One]
  Ethertype Tagging :
  (o) Use Global Setting (Dot1q)
  (o) Dot1q - 8100
  (o) Dot1ad - 88a8
  (o) 9100
  (o) 9200
  Frame Type :
  (~o) Admit All
  (~o) Admit Tagged Only
  (~o) Admit Untagged Only
  Ingress Filtering :
  [~☐] Enable
  Primary VLAN : [~select: None]
  Secondary VLAN - Host : [~select: ]
  Available Secondary VLANs : Selected Secondary VLANs :
  [~select: (multi)]
  [~select: (multi)]
  Legend: I - Isolated C - Community
  <Apply>
  <Close>
```

### VLAN Management > Port to VLAN

_classic page, menu id 1470_

```text
## Port to VLAN
<Apply>
<Cancel>
VLAN Membership Table
Filter:
VLAN ID equals to [select: 1|10|11|998]
AND Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Interface Name | VLAN Mode | Membership Type | PVID |
  (27 rows; row: [select: Excluded|Untagged|Multicast TV VLAN] [~☐])
```

### VLAN Management > Port VLAN Membership

_classic page, menu id 7410_

```text
## Port VLAN Membership
F - Forbidden member T - Tagged member U - Untagged member I - Inactive VLAN P - PVID
M - Multicast TV VLAN In - Internally used VLAN G - Guest VLAN Pp - Private VLAN Primary Ps - Private VLAN Secondary
Port VLAN Membership Table
<~No entry selected.>
<~Details...>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Interface | Mode | Administrative VLANs | Operational VLANs | LAG |
  (27 rows; row: (o))
F - Forbidden member T - Tagged member U - Untagged member I - Inactive VLAN P - PVID
M - Multicast TV VLAN In - Internally used VLAN G - Guest VLAN Pp - Private VLAN Primary Ps - Private VLAN Secondary
```

### VLAN Management > VLAN Translation > VLAN Mapping

_classic page, menu id 1453_

```text
## VLAN Mapping
VLAN Mapping cannot be activated with IPv4 or IPv6 routing. IPv4 routing is currently enabled and IPv6 routing is currently disabled.
VLAN Mapping Table
<Add(icon)>
<~Del(icon)>
Filter : Mapping Type equals to
[select: One to One|Tunnel Mapping]
<Go>
[~☐] Interface Source VLAN Translated VLAN
0 results found.
--- DIALOG via Add ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Interface VLAN Mode : Access
  Mapping Type :
  (o) One to One
  (o) Tunnel Mapping
  ## One to One Translation
  Source VLAN :
  [text max4]
  (1 - 4094)
  Translated VLAN :
  [text max4]
  (1 - 4094)
  ## Tunnel Mapping
  Customer VLAN :
  (~o) Default
  (~o) VLAN List [~text]
  (VLAN Range; Example: 1,3,5-10)
  Tunneling :
  (~o) Drop
  (~o) Outer VLAN ID [~text max4]
  (1 - 4094)
  <Apply>
  <Close>
```

### VLAN Management > VLAN Translation > Protocol Handling

_classic page, menu id 1455_

```text
## Protocol Handling
<Apply>
<Cancel>
Default Tunneling CoS : [text max1]
(Range: 0 - 7, Default: 5)
In order to configure per-interface protocol handling behavior, hardware resources must be allocated to the VLAN Mapping feature.
```

### VLAN Management > Private VLAN Settings

_classic page, menu id 5200_

```text
## Private VLAN Settings
Interface membership in the Private VLANs is configured on the VLAN Interface Settings page. Use Private VLAN - Host interface mode for Community and Isolated VLANs, or Private VLAN - Promiscuous interface mode for Primary VLAN.
Private VLAN Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Primary VLAN ID Isolated VLAN ID Community VLAN Range
0 results found.
--- DIALOG via Add ---
  Primary VLAN ID : [select: 10|11|998]
  Isolated VLAN ID : [select: None|10|11|998]
  Available Community VLANs : Selected Community VLANs :
  [select: 10|11|998 (multi)]
  [select: (multi)]
  <Apply>
  <Close>
```

### VLAN Management > GVRP Settings

_classic page, menu id 1440_

```text
## GVRP Settings
<Apply>
<Cancel>
GVRP Global Status : [☐] Enable
GVRP Setting Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Entry No. | Interface | GVRP State | Dynamic VLAN Creation | GVRP Registration |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  GVRP State :
  [☐] Enable
  Dynamic VLAN Creation :
  [☐] Enable
  GVRP Registration :
  [☐] Enable
  <Apply>
  <Close>
```

### VLAN Management > VLAN Groups > MAC-Based Groups

_classic page, menu id 2340_

```text
## MAC-Based Groups
MAC-Based Group Table
<Add(icon)>
<~Delete(icon)>
[~☐] MAC Address Prefix Mask Group ID
0 results found.
--- DIALOG via Add ---
  MAC Address :
  [text max17]
  Prefix Mask :
  (o) Host(48)
  (o) Length [~text max2]
  (Range: 9 - 48)
  Group ID :
  [text max10]
  (Range: 1 - 2147483647)
  <Apply>
  <Close>
```

### VLAN Management > VLAN Groups > MAC-Based Groups to VLAN

_classic page, menu id 2360_

```text
## MAC-Based Groups to VLAN
Mapping Group to VLAN Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Interface Group ID VLAN ID
0 results found.
--- DIALOG via Add ---
  Group Type : MAC-Based
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Group ID : [~select: ]
  VLAN ID :
  [text max4]
  (Range: 1 - 4094, Default: 1)
  <Apply>
  <Close>
```

### VLAN Management > VLAN Groups > Subnet-Based Groups

_classic page, menu id 7440_

```text
## Subnet-Based Groups
Subnet-Based Group Table
<Add(icon)>
<~Delete(icon)>
[~☐] IP Address Prefix Mask Group ID
0 results found.
--- DIALOG via Add ---
  IP Address :
  [text]
  Prefix Mask :
  [text max2]
  (Range: 1 - 32)
  Group ID :
  [text max10]
  (Range: 1 - 2147483647)
  <Apply>
  <Close>
```

### VLAN Management > VLAN Groups > Subnet-Based Groups to VLAN

_classic page, menu id 7450_

```text
## Subnet-Based Groups to VLAN
Mapping Group to VLAN Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Interface Group ID VLAN ID
0 results found.
--- DIALOG via Add ---
  Group Type : Subnet-Based
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Group ID : [~select: ]
  VLAN ID :
  [text max4]
  (Range: 1 - 4094, Default: 1)
  <Apply>
  <Close>
```

### VLAN Management > VLAN Groups > Protocol-Based Groups

_classic page, menu id 2350_

```text
## Protocol-Based Groups
Protocol-Based Group Table
<Add(icon)>
<~Delete(icon)>
[~☐] Encapsulation Protocol value (Hex) Group ID
0 results found.
--- DIALOG via Add ---
  Encapsulation :
  (o) Ethernet V2
  (o) LLC-SNAP (rfc1042)
  (o) LLC
  Ethernet Type : [select: IP (0x0800)|IPX (0x8137-0x8138)|IPv6 (0x86dd)|ARP (0x0806)|User Defined]
  Protocol Value :
  [~text max4]
  (Range: 0x0600 - 0xFFFF)
  Group ID :
  [text max10]
  (Range: 1 - 2147483647)
  <Apply>
  <Close>
```

### VLAN Management > VLAN Groups > Protocol-Based Groups to VLAN

_classic page, menu id 4130_

```text
## Protocol-Based Groups to VLAN
Mapping Group to VLAN Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Interface Group ID VLAN ID
0 results found.
--- DIALOG via Add ---
  Group Type : Protocol-Based
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Group ID : [~select: ]
  VLAN ID :
  [text max4]
  (Range: 1 - 4094, Default: 1)
  <Apply>
  <Close>
```

### VLAN Management > Voice VLAN > Properties

_classic page, menu id 1770_

```text
## Properties
<Apply>
<Cancel>
Auto Smartport is currently disabled. Auto Smartport and Telephony OUI are mutually exclusive.
CoS/802.1p and DSCP values are used only for LLDP MED Network Policy and Auto Voice VLAN .
## Voice VLAN Settings
Operational Status can be affected by Auto Voice VLAN if enabled
## Administrative Status
## Operational Status
Voice VLAN ID :
[text max4] (Range: 1 - 4094, Default: 1)
Voice VLAN ID : 1
CoS/802.1p :
[select: 0|1|2|3|4|5|6|7] (Default: 5)
CoS/802.1p : 5
DSCP :
[select: 0|1|2|3|4|5 …(64 options)] (Default: 46)
DSCP : 46
## Dynamic Voice VLAN Settings
Dynamic Voice VLAN :
(o) Enable Auto Voice VLAN
(o) Enable Telephony OUI
(o) Disable
Auto Voice VLAN Activation :
(~o) Immediate
(~o) By external Voice VLAN trigger
```

### VLAN Management > Voice VLAN > Auto Voice VLAN

_classic page, menu id 3330_

```text
## Auto Voice VLAN
<Restart Auto Voice VLAN>
## Operational Status
Auto Voice VLAN Status : Disabled
Voice VLAN ID : 1
Source Type : Disabled
CoS/802.1p : 5
DSCP : 46
Root Switch MAC Address : <mac>
Switch MAC Address : <mac>
Voice VLAN ID Change Time : N/A
Voice VLAN Local Source Table
<Refresh(icon)>
TABLE columns: Interface | Source MAC Address | Source Type | Voice VLAN ID | CoS/802.1p | DSCP | Best Local Source |
  (1 rows; row: )
```

### VLAN Management > Voice VLAN > Telephony OUI

_classic page, menu id 1820_

```text
## Telephony OUI
<Apply>
<Cancel>
Telephony OUI Operational Status : Disabled
CoS/802.1p : [select: 0|1|2|3|4|5|6|7]
Remark CoS/802.1p :
[☐]
Auto Membership Aging Time :
[text] day(s) [text] hr(s) [text] min(s) (1 min - 30 days)
Telephony OUI Table
<Add(icon)>
<~Delete(icon)>
<Restore Default OUIs>
[☐] Telephony OUI Description
[☐] 00-01-e3 Siemens_AG_phone
[☐] 00-03-6b Cisco_phone
[☐] 00-09-6e Avaya
[☐] 00-0f-e2 H3C_Aolynk
[☐] 00-60-b9 Philips_and_NEC_AG_phone
[☐] 00-d0-1e Pingtel_phone
[☐] 00-e0-75 Polycom/Veritel_phone
[☐] 00-e0-bb 3Com_phone
--- DIALOG via Add ---
  Telephony OUI : [text]
  (3 Octets)
  Description :
  [text max32]
  (0/32 characters used)
  <Apply>
  <Close>
```

### VLAN Management > Voice VLAN > Telephony OUI Interface

_classic page, menu id 3320_

```text
## Telephony OUI Interface
Interface Settings Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Interface | Telephony OUI VLAN Membership | Telephony OUI QoS Mode |  // Administrative | Operational
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Telephony OUI VLAN Membership :
  [☐] Enable
  Voice VLAN QoS Mode :
  (o) All
  (o) Telephony Source MAC Address
  <Apply>
  <Close>
```

### VLAN Management > Auto-Surveillance VLAN > ASV General Settings

_classic page, menu id 7900_

```text
## ASV General Settings
<Apply>
<Cancel>
Auto Surveillance-VLAN ID :
[select: None|1|10|11|998]
CoS :
[text max1]
(Range: 0 - 7, Default: 5)
Membership Aging Time :
[text] Day(s) [text] Hour(s) [text] Min(s) (Range: 1 min – 30 days, Default: 1 day)
Surveillance Traffic Source Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Source Address/Prefix Description Active Interfaces
0 results found.
--- DIALOG via Add ---
  Source Type :
  (o) OUI Prefix
  (o) MAC Address
  Source :
  [text]
  (3 Octets)
  Description :
  [text max32]
  (0/32 characters used)
  <Apply>
  <Close>
```

### VLAN Management > Auto-Surveillance VLAN > ASV Interface Settings

_classic page, menu id 7800_

```text
## ASV Interface Settings
ASV Interface Settings Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Entry No. | Port | Surveillance VLAN Membership |  // Administrative | Operational
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Auto Surveillance VLAN Membership :
  [☐] Enable
  <Apply>
  <Close>
```

### VLAN Management > Access Port Multicast TV VLAN > Multicast Group to VLAN

_classic page, menu id 4150_

```text
## Multicast Group to VLAN
Multicast Group to VLAN Mapping Table
<Add(icon)>
<~Delete(icon)>
[~☐] Multicast TV VLAN Multicast Group Start Group End Group Size
0 results found.
An * indicates that the corresponding Multicast Group is inactive because the associated Multicast TV VLAN does not exist.
Go to the VLAN Settings page to create the VLAN.
--- DIALOG via Add ---
  Multicast TV VLAN : [select: 1|10|11|998]
  Multicast Group Start :
  [text max15]
  Group Definition :
  (o) By group size
  [text max9]
  (Range: 1 - 268435456, Default: 1)
  (o) By range
  [~text max15]
  <Apply>
  <Close>
```

### VLAN Management > Access Port Multicast TV VLAN > Port Multicast VLAN Membership

_classic page, menu id 4160_

```text
## Port Multicast VLAN Membership
<Apply>
<Cancel>
Multicast TV VLAN : [select: VLAN 1|VLAN 10|VLAN 11|VLAN 998]
Interface Type : [select: Port of Unit 1|Port of Unit 2|LAG]
Candidate Access Ports : Member Access Ports :
[select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options) (multi)]
[select: (multi)]
```

### VLAN Management > Customer Port Multicast TV VLAN > CPE VLAN to VLAN

_classic page, menu id 4010_

```text
## CPE VLAN to VLAN
Mapping CPE VLAN To VLAN Table
<Add(icon)>
<~Delete(icon)>
[~☐] CPE VLAN Multicast TV VLAN
0 results found.
An * indicates that the corresponding CPE VLAN is inactive because the associated CPE VLAN to VLAN does not exist.
Go to VLAN Settings page to create the VLAN.
--- DIALOG via Add ---
  CPE VLAN :
  [text max4]
  (Range: 1 - 4094)
  Multicast TV VLAN :
  [select: 1|10|11|998]
  <Apply>
  <Close>
```

### VLAN Management > Customer Port Multicast TV VLAN > Port Multicast VLAN Membership

_classic page, menu id 4020_

```text
## Port Multicast VLAN Membership
<Apply>
<Cancel>
Multicast TV VLAN : [~select: VLAN 1|VLAN 10|VLAN 11|VLAN 998]
Interface Type : [~select: Port of Unit 1|Port of Unit 2|LAG]
Candidate Customer Ports : Member Customer Ports :
[~select: (multi)]
[~select: (multi)]
```


## Spanning Tree

### Spanning Tree > STP Status & Global Settings

_classic page, menu id 1080_

```text
## STP Status & Global Settings
<Apply>
<Cancel>
## Global Settings
Spanning Tree State :
[☐] Enable
STP Loopback Guard :
[☐] Enable
STP Operation Mode :
(o) Classic STP
(o) Rapid STP
(o) Multiple STP
(o) Per VLAN STP
(o) Rapid Per VLAN STP
BPDU Handling :
(~o) Filtering
(~o) Flooding
Path Cost Default Values :
(o) Short
(o) Long
## Bridge Settings
Priority :
[text max5]
(Range: 0 - 61440, Default: 32768)
Hello Time :
[text max2]
sec (Range: 1 - 10, Default: 2)
Max Age :
[text max2]
sec (Range: 6 - 40, Default: 20)
Forward Delay :
[text max2]
sec (Range: 4 - 30, Default: 15)
## Designated Root
Bridge ID : 32768-<mac>
Root Bridge ID : 32768-<mac>
Root Port : 0
Root Path Cost : 0
Topology Changes Counts : 2
Last Topology Change : 7840
```

### Spanning Tree > STP Interface Settings

_classic page, menu id 1090_

```text
## STP Interface Settings
STP Interface Setting Table
<~CopyP(icon)>
<~edtBtn(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Interface | STP | Edge Port | Root Guard | BPDU Guard | BPDU Handling | Port Role | Path Cost | Priority | Port State | Designated Bridge ID | Designated Port ID | Designated Cost | Forward Transitions | LAG |
  (27 rows; row: (o) [~text max20] [~text max20] [~text max20] [~text max20] [~text max20] [~text max20] [~text max20] [~text max20])
```

### Spanning Tree > RSTP Interface Settings

_classic page, menu id 1100_

```text
## RSTP Interface Settings
RSTP Interface Setting Table
<~Copy(icon)>
<~Edit(icon)>
<~No entry selected.>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Interface | Point-to-Point Operational Status | Port Role | Mode | Fast Link Operational Status | Port Status
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Point to Point Administrative Status :
  (o) Enabled
  (o) Disabled
  (o) Auto
  Point to Point Operational Status : Enabled
  Role : Designated
  Mode : RSTP
  Fast Link Operational Status : Enabled
  Port Status : Forwarding
  <Apply>
  <Close>
```

### Spanning Tree > MSTP > MSTP Properties

_classic page, menu id 1550_

```text
## MSTP Properties
<Apply>
<Cancel>
Region Name :
[text max32]
(17/32 characters used)
Revision :
[text max5]
(Range: 0 - 65535, Default: 0)
Max Hops :
[text max2]
(Range: 1 - 40, Default: 20)
IST Master : 32768-<mac>
```

### Spanning Tree > MSTP > MSTP Instance Settings

_classic page, menu id 1610_

```text
## MSTP Instance Settings
<Apply>
<Cancel>
MSTP Instance ID : [~select: ]
Included VLAN : [~select: ]
Bridge Priority : [~text max5]
(Range: 0 - 61440, Default: 32768)
Designated Root Bridge ID :
Root Port :
Root Path Cost :
Bridge ID :
Remaining Hops :
```

### Spanning Tree > MSTP > MSTP Interface Settings

_classic page, menu id 1650_

```text
## MSTP Interface Settings
MSTP Interface Setting Table
<~Copy(icon)>
<~Edit(icon)>
Filter :
Instance equals to [~select: ]
and Interface Type equals to [~select: Port of Unit 1|Port of Unit 2|LAG]
<~Go>
TABLE columns:  | Entry No. | Interface | Interface Priority | Path Cost | Port State | Port Role | Mode | Type | Designated Bridge ID | Designated Port ID | Designated Cost | Remain Hops | Forward Transitions
  (4 rows; row: )
* - For boundary interfaces, the behavior of this parameter is determined by the configurations in STP Interface Settings .
```

### Spanning Tree > MSTP > VLAN to MSTP Instance

_classic page, menu id 1560_

```text
## VLAN to MSTP Instance
VLAN to MSTP Instance Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
TABLE columns:  | MSTP Instance ID | VLANs |
  (4 rows; row: )
Note: By default, all VLANs map to the CIST (Common and Internal Spanning Tree) with MSTP Instance ID 0.
--- DIALOG via Add ---
  MSTP Instance ID :
  [text]
  (1 - 4094)
  VLANs :
  [text]
  (Example: 1,3,5-10)
  <Apply>
  <Close>
```

### Spanning Tree > PVST > PVST VLAN Settings

_classic page, menu id 7590_

```text
## PVST VLAN Settings
PVST VLAN Table
<~Copy(icon)>
<~Edit(icon)>
<~Details>
TABLE columns:  | VLAN ID | Priority | Address | Hello Time (sec) | Max Age (sec) | Forward Delay (sec) |
  (4 rows; row: (~o))
* VLAN 1 uses the general STP parameter values.
--- DIALOG via Edit ---
  VLAN ID : [select: 10|11|998]
  Priority : [text max5]
  (Range: 0 - 61440, Default: 32768)
  Hello Time : [text max2]
  sec (Range: 1 - 10, Default: 2)
  Max Age : [text max2]
  sec (Range: 6 - 40, Default: 20)
  Forward Delay : [text max2]
  sec (Range: 4 - 30, Default: 15)
  <Apply>
  <Close>
```

### Spanning Tree > PVST > PVST Interface Settings

_classic page, menu id 7600_

```text
## PVST Interface Settings
Filter :
VLAN ID equals to [select: 1|10|11|998]
AND Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
Entry No. Interface Priority Port Cost State Role Mode Inconsistency Designated Bridge ID Designated Port ID Designated Cost Forward Transitions
1 GE1 128 2000000 Disabled Designated RPVST
2 GE2 128 2000000 Disabled Designated RPVST
3 GE3 128 2000000 Disabled Designated RPVST
4 GE4 128 2000000 Disabled Designated RPVST
5 GE5 128 2000000 Disabled Designated RPVST
6 GE6 128 2000000 Disabled Designated RPVST
7 GE7 128 2000000 Disabled Designated RPVST
8 GE8 128 2000000 Disabled Designated RPVST
9 GE9 128 2000000 Disabled Designated RPVST
10 GE10 128 2000000 Disabled Designated RPVST
11 GE11 128 2000000 Disabled Designated RPVST
12 GE12 128 2000000 Disabled Designated RPVST
13 GE13 128 2000000 Disabled Designated RPVST
14 GE14 128 2000000 Disabled Designated RPVST
15 GE15 128 2000000 Disabled Designated RPVST
16 GE16 128 2000000 Disabled Designated RPVST
17 TW17 128 2000000 Disabled Designated RPVST
18 TW18 128 2000000 Disabled Designated RPVST
19 TW19 128 2000000 Disabled Designated RPVST
20 TW20 128 2000000 Disabled Designated RPVST
21 TW21 128 2000000 Disabled Designated RPVST
22 TW22 128 2000000 Disabled Designated RPVST
23 TW23 128 2000000 Disabled Designated RPVST
24 TW24 128 2000000 Disabled Designated RPVST
25 XG3 128 2000000 Disabled Designated RPVST
26 XG4 128 2000000 Disabled Designated RPVST
[select: 10|All] per page Showing 1-26 of 26
For VLAN 1, these parameter use the Classic STP values.
```

### Spanning Tree > PVST > PVST Inconsistent Ports

_classic page, menu id 7580_

```text
## PVST Inconsistent Ports
Inconsistent Port Table
TABLE columns:  // VLAN ID | Interface Name | Inconsistency |
  (1 rows; row: )
```


## MAC Address Tables

### MAC Address Tables > Static Addresses

_classic page, menu id 1170_

```text
## Static Addresses
Static Address Table
<Add(icon)>
<~Delete(icon)>
[~☐] VLAN ID MAC Address Interface Status
0 results found.
--- DIALOG via Add ---
  VLAN ID : [select: 1|10|11|998]
  MAC Address :
  [text max17]
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Status :
  (o) Permanent
  (o) Delete on reset
  (o) Delete on timeout
  (o) Secure
  <Apply>
  <Close>
```

### MAC Address Tables > Dynamic Address Settings

_classic page, menu id 1190_

```text
## Dynamic Address Settings
<Apply>
<Cancel>
Aging Time :
[text max3]
sec (Range: 10 - 375, Default: 300)
```

### MAC Address Tables > Dynamic Addresses

_classic page, menu id 1180_

```text
## Dynamic Addresses
Dynamic Address Table
<Clear Table>
Filter :
[☐] VLAN ID equals to [~text max4]
(Range: 1 - 4094)
[☐] MAC Address equals to [~text max17]
[☐] Interface equals to
(~o) Unit [~select: 1|2] Port [~select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (~o) LAG [~select: 1|2|3|4|5|6|7|8]
<~No filter defined.>
<~No filter defined.>
TABLE columns: VLAN ID | MAC Address | Interface
  (13 rows; row: )
```

### MAC Address Tables > Reserved MAC Addresses

_classic page, menu id 2370_

```text
## Reserved MAC Addresses
Reserved MAC Address Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] MAC Address Frame Type Protocol Action
0 results found.
--- DIALOG via Add ---
  MAC Address : [select: <mac>|<mac>|<mac>|<mac>|<mac>|<mac> …(47 options)]
  Frame Type :
  (o) Ethernet V2
  (o) LLC
  (o) LLC-SNAP
  (o) All
  Action :
  (o) Bridge
  (o) Discard
  <Apply>
  <Close>
```


## Multicast

### Multicast > Properties

_new-style page, menu id 2390_

```text
## Properties
<Apply>
<Cancel>
Bridge Multicast Filtering Status :
[☐] Enable
VLAN ID : [select: 1|10|11|998]
Forwarding Method for IPv6 :
(o) MAC Group Address
(o) IP Group Address
(o) Source Specific IP Group Address
Forwarding Method for IPv4 :
(o) MAC Group Address
(o) IP Group Address
(o) Source Specific IP Group Address
```

### Multicast > MAC Group Address

_new-style page, menu id 2400_

```text
## MAC Group Address
MAC Group Address Table
<Add(icon)>
<~Del(icon)>
<~No entry selected.>
Filter :
[☐] VLAN ID equals to [~text max4]
(Range: 1 - 4094)
[☐] MAC Group Address equals to [~text max17]
<~No filter defined.>
<~No active filter.>
[~☐] VLAN ID MAC Group Address
0 results found.
--- DIALOG via Add ---
  VLAN ID : [text max4]
  (Range: 1 - 4094)
  MAC Group Address : [text max17]
  <Apply>
  <Close>
```

### Multicast > IP Multicast Group Address

_new-style page, menu id 2410_

```text
## IP Multicast Group Address
The Bridge Multicast Filtering is currently disabled.
For IP Multicast Configuration to be effective, the Bridge Multicast Filtering must be enabled.
IP Multicast Group Address Table
<~Add(icon)>
<~Del(icon)>
<~No entry selected.>
Filter :
[☐] VLAN ID equals to [~text max4]
(Range: 1 - 4094)
[☐] IP Version equals to [~select: Version 4|Version 6]
[~☐] IP Multicast Group Address equals to [~text max15]
[~☐] Source IP Address equals to [~text]
<~No filter defined.>
<~No active filter.>
[~☐] VLAN ID IP Multicast Group Address Source IP Address
0 results found.
```

### Multicast > IPv4 Multicast Configuration > IGMP Snooping

_classic page, menu id 5220_

```text
## IGMP Snooping
<Apply>
<Cancel>
<IGMP Snooping IP Multicast Group>
IGMP Snooping is only operational when Bridge Multicast Filtering is enabled. Bridge Multicast Filtering is currently disabled.
IGMP Snooping Status :
[☐] Enable
IGMP Querier Status :
[☐] Enable
IGMP Snooping Table
<~Copy(icon)>
<~Edit(icon)>
TABLE columns:  | Entry No. | VLAN ID | IGMP Snooping Status | MRouter Ports Auto Learn | Immediate Leave | Last Member Query Counter | IGMP Querier Status | IGMP Querier Election | IGMP Querier Version | Querier IP Address |  // Administrative | Operational | Administrative | Operational
  (4 rows; row: (o))
--- DIALOG via Edit ---
  VLAN ID : [select: 1|10|11|998]
  IGMP Snooping Status :
  [☐] Enable
  MRouter Ports Auto Learn :
  [☐] Enable
  Immediate Leave :
  [☐] Enable
  Last Member Query Counter :
  (o) Use Query Robustness (2)
  (o)
  User Defined
  [~text max1]
  (Range: 1 - 7)
  IGMP Querier Status :
  [☐] Enable
  IGMP Querier Election :
  [~☐] Enable
  IGMP Querier Version :
  (~o) v2
  (~o) v3
  Querier Source IP Address :
  (~o) Auto
  (~o)
  User Defined
  [~select: <ipv4>]
  <Apply>
  <Close>
```

### Multicast > IPv4 Multicast Configuration > IGMP Interface Settings

_classic page, menu id 5260_

```text
## IGMP Interface Settings
IGMP Settings Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Entry No. | Interface Name | Router IGMP Version | Query Robustness | Query Interval (sec) | Query Max Response Interval (sec) | Last Member Query Interval (msec) | Multicast TTL Threshold |  |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface Name :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Router IGMP Version
  (o) v1
  (o) v2
  (o) v3
  Query Robustness :
  [text max1]
  (Range: 1 - 7, Default: 2)
  Query Interval :
  [text max5]
  sec (Range: 30 - 18000, Default: 125)
  Query Max Response Interval :
  [text max2]
  sec (Range: 5 - 20, Default: 10)
  Last Member Query Interval :
  [text max5]
  mS (Range: 100 - 25500 in multiples of 100, Default: 1000)
  Multicast TTL Threshold :
  [text max3]
  Hops (Range: 0 - 256, Default: 0)
  <Apply>
  <Close>
```

### Multicast > IPv4 Multicast Configuration > IGMP VLAN Settings

_classic page, menu id 5270_

```text
## IGMP VLAN Settings
IGMP Settings Table
<~Copy(icon)>
<~Edit(icon)>
TABLE columns: Entry No. | Interface Name | Router IGMP Version | Query Robustness | Query Interval (sec) | Query Max Response Interval (sec) | Last Member Query Interval (msec) | Multicast TTL Threshold |  |
  (4 rows; row: (o))
--- DIALOG via Edit ---
  Interface Name : [select: VLAN 1|VLAN 10|VLAN 11|VLAN 998]
  Router IGMP Version
  (o) v1
  (o) v2
  (o) v3
  Query Robustness :
  [text max1]
  (Range: 1 - 7, Default: 2)
  Query Interval :
  [text max5]
  sec (Range: 30 - 18000, Default: 125)
  Query Max Response Interval :
  [text max2]
  sec (Range: 5 - 20, Default: 10)
  Last Member Query Interval :
  [text max5]
  mS (Range: 100 - 25500 in multiples of 100, Default: 1000)
  Multicast TTL Threshold :
  [text max3]
  Hops (Range: 0 - 256, Default: 0)
  <Apply>
  <Close>
```

### Multicast > IPv4 Multicast Configuration > IGMP Proxy

_classic page, menu id 5280_

```text
## IGMP Proxy
<Apply>
<Cancel>
IGMP Proxy is only operational if IPv4 routing is enabled. IPv4 routing is currently enabled.
## Global IGMP Proxy Settings
IGMP Multicast Routing :
[☐] Enable
Downstream Protection :
[☐] Enable
Source Specific Multicast :
[☐] Enable
SSM IPv4 Access List :
(~o) Default list
(~o) User defined access list [~select: ]
IGMP Proxy Table
<Add(icon)>
<~Del(icon)>
[~☐] Upstream Interface Downstream Interface Downstream Protection
0 results found.
IPv4 MRoute Table
TABLE columns: Source Address | Group Address | Incoming Interface | Outgoing Interfaces | Uptime | Expiry Time
  (3 rows; row: )
--- DIALOG via Add ---
  Upstream Interface :
  [select: GE1/1|GE1/2|GE1/3|GE1/4|GE1/5|GE1/6 …(64 options)]
  Downstream Interface :
  [select: GE1/1|GE1/2|GE1/3|GE1/4|GE1/5|GE1/6 …(64 options)]
  Downstream Protection :
  (o) Use global
  (o) Disable
  (o) Enable
  <Apply>
  <Close>
```

### Multicast > IPv6 Multicast Configuration > MLD Snooping

_classic page, menu id 5290_

```text
## MLD Snooping
<Apply>
<Cancel>
<MLD Snooping IP Multicast Group>
MLD Snooping is only operational when Bridge Multicast Filtering is enabled. Bridge Multicast Filtering is currently disabled.
MLD Snooping Status :
[☐] Enable
MLD Querier Status :
[☐] Enable
MLD Snooping Table
<~Copy(icon)>
<~Edit(icon)>
TABLE columns:  | Entry No. | VLAN ID | MLD Snooping Status | MRouter Ports Auto Learn | Immediate Leave | Last Member Query Counter | MLD Querier Status | MLD Querier Election | MLD Querier Version |  |  // Administrative | Operational | Administrative | Operational
  (4 rows; row: (o))
--- DIALOG via Edit ---
  VLAN ID : [select: 1|10|11|998]
  MLD Snooping Status :
  [☐] Enable
  MRouter Ports Auto Learn :
  [☐] Enable
  Immediate Leave :
  [☐] Enable
  Last Member Query Counter :
  (o) Use Query Robustness (2)
  (o)
  User Defined
  [~text max1]
  (Range: 1 - 7)
  MLD Querier Status :
  [☐] Enable
  MLD Querier Election :
  [~☐] Enable
  MLD Querier Version :
  (~o) v1
  (~o) v2
  <Apply>
  <Close>
```

### Multicast > IPv6 Multicast Configuration > MLD Interface Settings

_classic page, menu id 5300_

```text
## MLD Interface Settings
MLD Settings Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG|Tunnel]
<Go>
TABLE columns: Entry No. | Interface Name | Router MLD Version | Query Robustness | Query Interval (sec) | Query Max Response Interval (sec) | Last Member Query Interval (msec) | Multicast TTL Threshold |  |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface Name :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8] (~o) Tunnel [~select: ]
  Router MLD Version
  (o) v1
  (o) v2
  Query Robustness :
  [text max1]
  (Range: 1 - 7, Default: 2)
  Query Interval :
  [text max5]
  sec (Range: 30 - 18000, Default: 125)
  Query Max Response Interval :
  [text max2]
  sec (Range: 5 - 20, Default: 10)
  Last Member Query Interval :
  [text max5]
  mS (Range: 100 - 25500 in multiples of 100, Default: 1000)
  Multicast TTL Threshold :
  [text max3]
  Hops (Range: 0 - 256, Default: 0)
  <Apply>
  <Close>
```

### Multicast > IPv6 Multicast Configuration > MLD VLAN Settings

_classic page, menu id 5310_

```text
## MLD VLAN Settings
MLD Settings Table
<~Copy(icon)>
<~Edit(icon)>
TABLE columns: Entry No. | Interface Name | Router MLD Version | Query Robustness | Query Interval (sec) | Query Max Response Interval (sec) | Last Member Query Interval (msec) | Multicast TTL Threshold |  |
  (4 rows; row: (o))
--- DIALOG via Edit ---
  Interface Name : [select: VLAN 1|VLAN 10|VLAN 11|VLAN 998]
  Router MLD Version
  (o) v1
  (o) v2
  Query Robustness :
  [text max1]
  (Range: 1 - 7, Default: 2)
  Query Interval :
  [text max5]
  sec (Range: 30 - 18000, Default: 125)
  Query Max Response Interval :
  [text max2]
  sec (Range: 5 - 20, Default: 10)
  Last Member Query Interval :
  [text max5]
  mS (Range: 100 - 25500 in multiples of 100, Default: 1000)
  Multicast TTL Threshold :
  [text max3]
  Hops (Range: 0 - 256, Default: 0)
  <Apply>
  <Close>
```

### Multicast > IPv6 Multicast Configuration > MLD Proxy

_classic page, menu id 5320_

```text
## MLD Proxy
<Apply>
<Cancel>
MLD Proxy is only operational if IPv6 routing is enabled. IPv6 routing is currently disabled.
## Global MLD Proxy Settings
MLD Multicast Routing :
[☐] Enable
Downstream Protection :
[☐] Enable
Source Specific Multicast :
[☐] Enable
SSM IPv6 Access List :
(~o) Default list
(~o) User defined access list [~select: ]
MLD Proxy Table
<Add(icon)>
<~Del(icon)>
[~☐] Upstream Interface Downstream Interface Downstream Protection
0 results found.
IPv6 MRoute Table
TABLE columns: Source Address | Group Address | Incoming Interface | Outgoing Interfaces | Uptime | Expiry Time
  (3 rows; row: )
--- DIALOG via Add ---
  Upstream Interface :
  [select: GE1/1|GE1/2|GE1/3|GE1/4|GE1/5|GE1/6 …(64 options)]
  Downstream Interface :
  [select: GE1/1|GE1/2|GE1/3|GE1/4|GE1/5|GE1/6 …(64 options)]
  Downstream Protection :
  (o) Use global
  (o) Disable
  (o) Enable
  <Apply>
  <Close>
```

### Multicast > IGMP/MLD Snooping IP Multicast Group

_new-style page, menu id 2430_

```text
## IGMP/MLD Snooping IP Multicast Group
IGMP/MLD IP Multicast Group Table
TABLE columns:
Filter :
Dynamic IP Group Type equals to [select: IGMP|MLD]
[☐] Group Address equals to [~text max15]
[☐] Source Address equals to [~text max15]
[☐] VLAN ID equals to [~select: 1|10|11|998]
<~No filter defined.>
<~No active filter.>
TABLE columns: VLAN | Group Address | Source Address | Included Ports | Excluded Ports | Compatibility Mode
  (1 rows; row: )
```

### Multicast > Multicast Router Port

_new-style page, menu id 2440_

```text
## Multicast Router Port
<Apply>
<Cancel>
Filter :
VLAN ID equals to [select: 1|10|11|998]
AND IP Version equals to [select: Version 4|Version 6]
AND Interface Type equals to [select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
Port GE1 GE2 GE3 GE4 GE5 GE6 GE7 GE8 GE9 GE10 GE11 GE12 GE13 GE14 GE15 GE16 TW17 TW18 TW19 TW20 TW21 TW22 TW23 TW24
Static (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o)
Dynamic (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o) (~o)
Forbidden (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o)
None (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o)
Port XG3 XG4
Static (o) (o)
Dynamic (~o) (~o)
Forbidden (o) (o)
None (o) (o)
```

### Multicast > Forward All

_classic page, menu id 2450_

```text
## Forward All
<Apply>
<Cancel>
Filter :
VLAN ID equals to [select: 1|10|11|998] AND Interface Type equals to [select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
Port GE1 GE2 GE3 GE4 GE5 GE6 GE7 GE8 GE9 GE10 GE11 GE12 GE13 GE14 GE15 GE16 TW17 TW18 TW19 TW20 TW21 TW22 TW23 TW24
Static (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o)
Forbidden (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o)
None (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o)
Port XG3 XG4
Static (o) (o)
Forbidden (o) (o)
None (o) (o)
```

### Multicast > Unregistered Multicast

_classic page, menu id 2460_

```text
## Unregistered Multicast
<Apply>
<Cancel>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
Port GE1 GE2 GE3 GE4 GE5 GE6 GE7 GE8 GE9 GE10 GE11 GE12 GE13 GE14 GE15 GE16 TW17 TW18 TW19 TW20 TW21 TW22 TW23 TW24
Forwarding (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o)
Filtering (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o) (o)
Port XG3 XG4
Forwarding (o) (o)
Filtering (o) (o)
```


## IPv4 Configuration

### IPv4 Configuration > IPv4 Interface

_classic page, menu id 2500_

```text
## IPv4 Interface
<Apply>
<Cancel>
IPv4 Routing :
[☐] Enable
IPv4 Interface Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] Interface IP Address Type IP Address Mask Status
[☐] VLAN 1 DHCP <ipv4> <ipv4> Not received
[☐] VLAN 998 Static <ipv4> <ipv4> Valid
--- DIALOG via Add ---
  Interface :
  (o) Unit [~select: 1|2] Port [~select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8] (o) VLAN [select: 1|10|11|998] (o) Loopback
  IP Address Type :
  (o) Dynamic IP Address
  (o) Static IP Address
  IP Address : [~text max15]
  Mask :
  (~o) Network Mask [~text max15]
  (~o) Prefix Length [~text max2]
  (Range: 8 - 30)
  <Apply>
  <Close>
```

### IPv4 Configuration > IPv4 Static Routes

_classic page, menu id 2490_

```text
## IPv4 Static Routes
IPv4 Static Routes Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[☐] Destination IP Prefix Prefix Length Route Type Next Hop Router IP Address Metric Outgoing
Interface
[☐] <ipv4> 0 Remote <ipv4> 4 VLAN 998
--- DIALOG via Add ---
  Destination IP Prefix :
  [text max15]
  Mask :
  (o) Network Mask [text max15]
  (o) Prefix Length [~text max2]
  (Range: 0 - 32)
  Route Type :
  (o) Reject
  (o) Remote
  Next Hop Router IP Address :
  [text max15]
  Metric :
  (o) Use Default
  (o) User Defined [~text max3]
  (Range: 1 - 255, Default: 4)
  <Apply>
  <Close>
```

### IPv4 Configuration > IPv4 Forwarding Table

_classic page, menu id 2590_

```text
## IPv4 Forwarding Table
IPv4 Forwarding Table
<Refresh(icon)>
TABLE columns: Destination IP Prefix | Prefix Length | Route Type | Next Hop Router IP Address | Route Owner | Metric | Administrative Distance | Outgoing Interface
  (2 rows; row: )
```

### IPv4 Configuration > RIPv2 > RIPv2 Properties

_classic page, menu id 4210_

```text
## RIPv2 Properties
<Apply>
<Cancel>
RIP :
(o) Enable
(o) Disable
(o) Shutdown
RIP Advertisement :
[~☐] Enable
Default Route Advertisement :
[~☐] Enable
Default Metric :
[~text max2]
(Range: 1 - 15, Default: 1)
Redistribute Static Route :
[~☐] Enable
Redistribute Static Metric :
(~o) Default Metric
(~o) Transparent
(~o) User Defined Metric [~text max2]
(Range: 1 - 15, Default: 1)
Redistribute Connected Route :
[~☐] Enable
Redistribute Connected Metric :
(~o) Default Metric
(~o) Transparent
(~o) User Defined Metric [~text max2]
(Range: 1 - 15, Default: 1)
```

### IPv4 Configuration > RIPv2 > RIPv2 Settings

_classic page, menu id 4220_

```text
## RIPv2 Settings
Click Access List to configure IP access list, and click Key Chain to configure authentication key.
RIP Settings Table
<~Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] IP Address Shutdown Passive Offset Default Route
Advertisement Authentication Distribute-list In Distribute-list Out
TABLE columns: State | Metric | Mode | Key Chain | State | Access List Name | State | Access List Name
  (1 rows; row: )
An * indicates that the corresponding RIP configuration is inactive because the associated access list / key chain no longer exists.
```

### IPv4 Configuration > RIPv2 > RIPv2 Statistics

_classic page, menu id 4230_

```text
## RIPv2 Statistics
RIP Statistics Table
<Clear All Interface Counters>
TABLE columns: IP Interface | Bad Packets Received | Bad Routes Received | Update Sent |
  (1 rows; row: )
```

### IPv4 Configuration > RIPv2 > RIPv2 Peer Router Database

_classic page, menu id 4240_

```text
## RIPv2 Peer Router Database
RIPv2 Peer Router Database Table
<Clear All Interface Counters>
TABLE columns: Router IP Address | Bad Packets Received | Bad Routes Received | Last Updated
  (1 rows; row: )
```

### IPv4 Configuration > Access List > Access List Settings

_classic page, menu id 4310_

```text
## Access List Settings
<Source IPv4 Address List>
Access List Table
<Add(icon)>
<~Del(icon)>
[~☐] Name
0 results found.
--- DIALOG via Add ---
  Name :
  [text max32]
  (0/32 characters used)
  Source IPv4 Address :
  (o) Any
  (o) User defined [~text max15]
  Source IPv4 Mask :
  (~o) Network mask [~text max15]
  (~o) Prefix length [~text max2]
  Action :
  (o) Permit
  (o) Deny
  <Apply>
  <Close>
```

### IPv4 Configuration > Access List > Source IPv4 Address List

_classic page, menu id 4320_

```text
## Source IPv4 Address List
<Access List Settings>
Source IPv4 Address Table
<~Add(icon)>
<~Del(icon)>
Filter : [~☐] Access List Name equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] Access List Name
Source IPv4 Address
Action
TABLE columns: IPv4 Address | Prefix Length
  (1 rows; row: )
```

### IPv4 Configuration > ARP

_classic page, menu id 1240_

```text
## ARP
<Apply>
<Cancel>
ARP Entry Age Out :
[text max8]
sec (Range: 1 - 40000000, Default: 60000)
Clear ARP Table Entries :
(o) All
(o) Dynamic
(o) Static
(o) Normal Age Out
ARP Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
Filter : [☐] Interface equals to [~select: VLAN 998]
<~No filter defined.>
<~No active filter.>
[☐] Interface IP Address MAC Address Status
[☐] VLAN 998 <ipv4> <mac> Dynamic
--- DIALOG via Add ---
  Note that only interfaces to which an IPv4 address is assigned are available for selection.
  IP Version : Version 4
  Interface :
  (~o) Port [~select: ] (~o) LAG [~select: ] (o) VLAN [select: 1|998]
  IP Address :
  [text max15]
  MAC Address :
  [text max17]
  <Apply>
  <Close>
```

### IPv4 Configuration > ARP Proxy

_classic page, menu id 1210_

```text
## ARP Proxy
<Apply>
<Cancel>
ARP Proxy :
[☐] Enable
```

### IPv4 Configuration > UDP Relay/IP Helper

_classic page, menu id 1350_

```text
## UDP Relay/IP Helper
UDP Relay Table
TABLE columns:
[~☐] Source IP Interface UDP Destination Port Destination IP Address
  (1 rows; row: )
```

### IPv4 Configuration > DHCP Snooping/Relay > Properties

_classic page, menu id 2650_

```text
## Properties
<Apply>
<Cancel>
DHCP Relay :
[☐] Enable
## DHCP Snooping
DHCP Snooping Status :
[☐] Enable
Option 82 Pass Through :
[~☐] Enable
Verify MAC Address :
[~☐] Enable
Backup Database :
[~☐] Enable
DHCP Relay Server Table
<Add(icon)>
<~Delete(icon)>
[~☐] DHCP Server IP Address
0 results found.
--- DIALOG via Add ---
  IP Version : Version 4
  DHCP Server IP Address :
  [text max15]
  <Apply>
  <Close>
```

### IPv4 Configuration > DHCP Snooping/Relay > Option 82 Settings

_classic page, menu id 7560_

```text
## Option 82 Settings
<Apply>
<Cancel>
Option 82 Insertion :
[☐] Enable
Numeric Token Format :
(o) Hexadecimal
(o) Ascii
Circuit-ID Template :
(o) Use Default ($vlan-id$$switch-moduleid$$int-portid$)
(o) User Defined
[~textarea]
[~select: $int-abrvname$|$int-desc-16$|$int-desc-32$|$int-desc-64$|$int-ifindex$|$int-mac$|$int-name$|$int-portid$|$switch-hostname-16$|$switch-hostname-32$|$switch-hostname-58$|$switch-mac$|$switch-moduleid$|$vlan-id$|$vlan-name-16$|$vlan-name-32$]
<Preview...>
(0/160 characters used) Reserved Byte Count: 0
Remote-ID Template :
(o) Use Default ($switch-mac$)
(o) User Defined
[~textarea]
[~select: $int-abrvname$|$int-desc-16$|$int-desc-32$|$int-desc-64$|$int-ifindex$|$int-mac$|$int-name$|$int-portid$|$switch-hostname-16$|$switch-hostname-32$|$switch-hostname-58$|$switch-mac$|$switch-moduleid$|$vlan-id$|$vlan-name-16$|$vlan-name-32$]
<Preview...>
(0/160 characters used) Reserved Byte Count: 0
Total Sub-Option Payload : 14 /247
```

### IPv4 Configuration > DHCP Snooping/Relay > Interface Settings

_classic page, menu id 4120_

```text
## Interface Settings
DHCP Interfaces Table
<Add(icon)>
<~Del(icon)>
[~☐] Interface Interface IP Address DHCP Relay DHCP Snooping
0 results found.
An * indicates that the corresponding interface configuration is inactive because the associated Interface no longer exists.
--- DIALOG via Add ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8] (o) VLAN [~select: 1|10|11|998]
  DHCP Relay :
  [☐] Enable
  DHCP Snooping :
  [~☐] Enable
  <Apply>
  <Close>
```

### IPv4 Configuration > DHCP Snooping/Relay > DHCP Snooping Trusted Interfaces

_classic page, menu id 2670_

```text
## DHCP Snooping Trusted Interfaces
Trusted Interfaces Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Interface | Trusted Interface |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Trusted Interface :
  (o) Yes
  (o) No
  <Apply>
  <Close>
```

### IPv4 Configuration > DHCP Snooping/Relay > DHCP Snooping Binding Database

_classic page, menu id 2680_

```text
## DHCP Snooping Binding Database
Supported IP Format : Version 4
Binding Database Table
<Add(icon)>
<~Del(icon)>
<Clear Dynamic>
Filter :
[☐] VLAN ID equals to [~text max4]
(Range: 1 - 4094)
[☐] MAC Address equals to [~text max17]
[☐] IP Address equals to [~text max17]
[☐] Interface equals to
(~o) Unit [~select: 1|2] Port [~select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (~o) LAG [~select: 1|2|3|4|5|6|7|8]
<~No filter defined.>
<~No active filter.>
[~☐] VLAN ID MAC Address IP Address Interface Type Lease Time
IP Source Guard
TABLE columns: Status | Reason
  (1 rows; row: )
--- DIALOG via Add ---
  Supported IP Format : Version 4
  VLAN ID : [select: 1|10|11|998]
  MAC Address :
  [text max17]
  IP Address :
  [text max15]
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Type :
  (o) Dynamic (o) Static
  Lease Time :
  (o) Infinite
  (~o) User Defined [~text max10]
  sec (Range: 10 - 4294967294, Default: Infinite)
  <Apply>
  <Close>
```

### IPv4 Configuration > DHCP Server > Properties

_classic page, menu id 4490_

```text
## Properties
<Apply>
<Cancel>
DHCP Server Status : [☐] Enable
```

### IPv4 Configuration > DHCP Server > Network Pools

_classic page, menu id 4500_

```text
## Network Pools
<DHCP Server Options>
Network Pool Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
<~No entry selected.>
[~☐] Pool Name Network Mask Address Pool Start Address Pool End Lease Duration Number of Leased Addresses
0 results found.
--- DIALOG via Add ---
  Pool Name :
  [text max32]
  (0/32 characters used)
  Subnet IP Address :
  [text max15]
  Mask :
  (o)
  Network Mask [text max15]
  (o)
  Prefix Length [~text max2]
  (Range: 8 - 30)
  Address Pool Start :
  [text max15]
  Address Pool End :
  [text max15]
  Lease Duration :
  (o)
  Infinite
  (o)
  Days [text max5] Hours [select: 00|01|02|03|04|05|06|07|08|09|10|11|12|13|14|15|16|17|18|19|20|21|22|23] Minutes [select: 00|01|02|03|04|05 …(60 options)] (Default: 1 Day)
  Default Router IP Address (Option 3) :
  (o) Auto
  (o) Disable
  (o) User Defined [~text max15]
  Domain Name Server IP Address (Option 6) :
  [select: None|<ipv4>|Other] [~text max15]
  Domain Name (Option 15) :
  [text max32]
  (0/32 characters used)
  NetBIOS WINS Server IP Address (Option 44) :
  [text max15]
  NetBIOS Node Type (Option 46) :
  (o) Hybrid
  (o) Mixed
  (o) Peer-to-Peer
  (o) Broadcast
  SNTP Server IP Address (Option 4) :
  [select: None|Other] [~text max15]
  File Server IP Address (siaddr) :
  [text max15]
  File Server Host Name (sname/Option 66) :
  [text max64]
  (0/64 characters used)
  Configuration File Name (file/Option 67) :
  [text max128]
  (0/128 characters used)
  <Apply>
  <Close>
```

### IPv4 Configuration > DHCP Server > Excluded Addresses

_classic page, menu id 4510_

```text
## Excluded Addresses
Excluded Addresses Table
<Add(icon)>
<~Del(icon)>
TABLE columns:
[~☐] Start IP Address End IP Address
  (1 rows; row: )
--- DIALOG via Add ---
  Start IP Address :
  [text max15]
  End IP Address :
  [text max15]
  <Apply>
  <Close>
```

### IPv4 Configuration > DHCP Server > Static Hosts

_classic page, menu id 4520_

```text
## Static Hosts
<DHCP Server Options>
Static Host Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
<~No entry selected.>
[~☐] IP Address Host Name Network Mask Identifier Type MAC Address/Client Identifier Client Name
0 results found.
--- DIALOG via Add ---
  IP Address :
  [text max15]
  Host Name :
  [text max32]
  (0/32 characters used)
  Mask :
  (o)
  Network Mask [text max15]
  (o)
  Prefix Length [~text max2]
  (Range: 8 - 30)
  Identifier Type :
  (o)
  Client Identifier [text max65]
  (2-32 pairs of hexadecimal characters)
  (o)
  MAC Address [~text max17]
  Client Name :
  [text max32]
  (0/32 characters used)
  Default Router IP Address (Option 3) :
  (o) Auto
  (o) Disable
  (o) User Defined [~text max15]
  Domain Name Server IP Address (Option 6) :
  [select: None|<ipv4>|Other] [~text max15]
  Domain Name (Option 15) :
  [text max32]
  (0/32 characters used)
  NetBIOS WINS Server IP Address (Option 44) :
  [text max15]
  NetBIOS Node Type (Option 46) :
  (o) Hybrid
  (o) Mixed
  (o) Peer-to-Peer
  (o) Broadcast
  SNTP Server IP Address (Option 4) :
  [select: None|Other] [~text max15]
  File Server IP Address (siaddr) :
  [text max15]
  File Server Host Name (sname/Option 66) :
  [text max64]
  (0/64 characters used)
  Configuration File Name (file/Option 67) :
  [text max128]
  (0/128 characters used)
  <Apply>
  <Close>
```

### IPv4 Configuration > DHCP Server > DHCP Options

_classic page, menu id 4550_

```text
## DHCP Options
<Network Pool Table>
<Static Host Table>
DHCP Server Option Table
<~Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter :
DHCP Server Pool Name equals to [~select: ]
<~No pools exist.>
[~☐] Code Type Value Description
0 results found.
```

### IPv4 Configuration > DHCP Server > Address Binding

_classic page, menu id 4530_

```text
## Address Binding
Address Binding Table
<~Del(icon)>
Filter :
[~☐] Type equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] IP Address Address Type MAC Address/Client Identifier Lease Expiration Type State
0 results found.
```


## IPv6 Configuration

### IPv6 Configuration > IPv6 Global Configuration

_new-style page, menu id 2510_

```text
## IPv6 Global Configuration
<Apply>
<Cancel>
IPv6 Routing :
[☐] Enable
ICMPv6 Rate Limit Interval :
[text max10]
mS (Range: 0 - 2147483647, Default: 100)
ICMPv6 Rate Limit Bucket Size :
[text max3]
messages (Range: 1 - 200, Default: 10)
IPv6 Hop Limit :
[text max3]
(Range: 1 - 255, Default: 64)
## DHCPv6 Client Settings
Unique Identifier (DUID) Format :
(o) Link-Layer
(o) Enterprise Number
Enterprise Number :
[~text max10]
Identifier :
[~text max128]
(Up to 64 hexadecimal characters)
DHCPv6 Unique Identifier (DUID) : 00030001e44e2d4ac32c
```

### IPv6 Configuration > IPv6 Interfaces

_classic page, menu id 2520_

```text
## IPv6 Interfaces
<Apply>
<Cancel>
<IPv6 Address Table>
<IPv6 Tunnel>
Tunnel interfaces are created in the IPv6 Tunnel screen.
IPv6 Link Local Default Zone :
[☐] Enable
IPv6 Link Local Default Zone Interface : [~select: VLAN 1]
IPv6 Interface Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
<~No entry selected.>
<~No entry selected.>
[☐] Interface Tunnel Type DHCPv6 Client Auto Configuration DAD Attempts Send ICMPv6
Messages MLD Version IPv6 Redirects
TABLE columns: State | Rapid Commit | Reconfiguration | Minimum Information Refresh Time (Sec) | Information Refresh Time (Sec)
  (1 rows; row: [☐])
--- DIALOG via Add ---
  IPv6 Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8] (o) VLAN [~select: 1|10|11|998] (o) Loopback
  ## DHCPv6 Client
  DHCPv6 Client :
  [☐] Enable
  Rapid Commit :
  [~☐] Enable
  Minimum Information Refresh Time :
  (~o) Infinite
  (~o) User Defined [~text max10]
  sec (Range: 600 - 4294967294, Default: 86400)
  Information Refresh Time :
  (~o) Infinite
  (~o) User Defined [~text max10]
  sec (Range: 86400 - 4294967294, Default: 86400)
  IPv6 Address Auto Configuration :
  [☐] Enable
  Number of DAD Attempts :
  [text max3]
  (Range: 0 - 600, Default: 1)
  Send ICMPv6 Messages :
  [☐] Enable
  MLD Version :
  (o) 1
  (o) 2
  IPv6 Redirects :
  [☐] Enable
  <Apply>
  <Close>
--- DIALOG via Edit ---
  IPv6 Interface : [select: VLAN 1]
  Tunnel Type : N/A
  ## DHCPv6 Client
  DHCPv6 Client State :
  [☐] Enable
  Rapid Commit :
  [☐] Enable
  Minimum Information Refresh Time :
  (o) Infinite
  (o) User Defined [text max10]
  sec (Range: 600 - 4294967294, Default: 86400)
  Information Refresh Time :
  (o) Infinite
  (o) User Defined [text max10]
  sec (Range: 86400 - 4294967294, Default: 86400)
  IPv6 Address Auto Configuration :
  [☐] Enable
  Number of DAD Attempts :
  [text max3]
  (Range: 0 - 600, Default: 1)
  Send ICMPv6 Messages :
  [☐] Enable
  MLD Version :
  (o) 1
  (o) 2
  IPv6 Redirects :
  [☐] Enable
  <Apply>
  <Close>
```

### IPv6 Configuration > IPv6 Tunnel

_classic page, menu id 2540_

```text
## IPv6 Tunnel
<Apply>
<Cancel>
<Create ISATAP Tunnel>
Tunnel Number : 1
Tunnel Type : ISATAP
Source IPv4 Address :
(~o) Auto
(~o) Manual [~text max15]
(~o) Interface [~select: VLAN 1|VLAN 998]
ISATAP Router Name :
(~o) Use Default
(~o) User Defined [~text max160]
(Default: ISATAP)
## Parameters
ISATAP Solicitation Interval :
(o) Use Default
(o) User Defined [~text max4]
sec (Range: 10 - 3600, Default: 10)
ISATAP Robustness :
(o) Use Default
(o) User Defined [~text max2]
(Range: 1 - 20, Default: 3)
```

### IPv6 Configuration > IPv6 Addresses

_classic page, menu id 3210_

```text
## IPv6 Addresses
<IPv6 Interface Table>
IPv6 Address Table
<Add(icon)>
<~Del(icon)>
Filter : Interface Name equals to [select: VLAN 1]
<Go>
[~☐] Address Source IPv6 Address Type IPv6 Address Prefix Length DAD Status Preferred Lifetime Valid Lifetime Expiry Time
[~☐] System Link Local <ipv6> 64 Active N/A N/A N/A
[~☐] System Multicast ff02::1 0 Active N/A N/A N/A
[~☐] System Multicast <ipv6> 0 Active N/A N/A N/A
--- DIALOG via Add ---
  IPv6 Interface : [select: VLAN 1]
  IPv6 Address Type :
  (o) Link Local
  (o) Global
  (o) Anycast
  IPv6 Address :
  [text max45]
  Prefix Length :
  [~text max3]
  (Range: 3 - 128)
  EUI-64 :
  [~☐] Enable
  <Apply>
  <Close>
```

### IPv6 Configuration > IPv6 Router Configuration > Router Advertisement

_classic page, menu id 4680_

```text
## Router Advertisement
Router Advertisement Table
<~Edit(icon)>
TABLE columns: Interface | Suppress Router Advertisement | Router Preference | Advertisement Interval Option | Hop Limit | Managed Address Configuration Flag | Other Stateful Configuration Flag | Neighbor Solicitation Retransmissions Interval (mS) | Maximum Router Advertisement Interval (Sec) | Minimum Router Advertisement Interval (Sec) | Router Advertisement Lifetime (Sec) | Reachable Time (mS) |
  (1 rows; row: (o))
--- DIALOG via Edit ---
  Interface : [select: VLAN 1]
  Suppress Router Advertisement :
  (o) Yes
  (o) No
  Router Preference :
  (o) Low
  (o) Medium
  (o) High
  Include Advertisement Interval Option :
  [☐] Enable
  Hop Limit :
  [text max3]
  (Range: 1 - 255, Default: 64)
  Managed Address Configuration Flag :
  (o) True
  (o) False
  Other Stateful Configuration Flag :
  (o) True
  (o) False
  Neighbor Solicitation Retransmissions Interval :
  (o) Use Default
  (o) User Defined [~text max7]
  mS (Range: 1000 - 3600000, Default: 1000)
  Maximum Router Advertisement Interval :
  [text max4]
  Sec (Range: 4 - 1800, Default: 600)
  Minimum Router Advertisement Interval :
  (o) Use Default
  (o) User Defined [~text max4]
  Sec (Range: 3 - 1350, Default: 33% of Maximum Interval)
  Router Advertisement Lifetime :
  [text max4]
  Sec (Range: 0,4 - 9000, Default: 1800)
  Reachable Time :
  (o) Use Default
  (o) User Defined [~text max7]
  mS (Range: 0 - 3600000, Default: 0)
  <Apply>
  <Close>
```

### IPv6 Configuration > IPv6 Router Configuration > IPv6 Prefixes

_classic page, menu id 4690_

```text
## IPv6 Prefixes
Prefix Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter : [☐] Interface equals to [~select: VLAN 1]
<~No filter defined.>
<~No active filter.>
[☐] Interface IPv6 Prefix Prefix Length Prefix Advertisement Valid Lifetime (Sec) Preferred Lifetime (Sec) Auto Configuration Prefix Status
[☐] VLAN 1 Default N/A Enabled 2592000 604800 Enable Onlink
--- DIALOG via Add ---
  Interface : [select: VLAN 1]
  Prefix Address :
  [text max45]
  Prefix Length :
  [text max3]
  Prefix Advertisement :
  [☐] Enable
  Valid Lifetime :
  (o) Infinite
  (o) User Defined [~text max10]
  Sec (1 - 4294967294)
  Preferred Lifetime :
  (o) Infinite
  (o) User Defined [~text]
  Sec (1 - Valid-Lifetime)
  Auto Configuration :
  [☐] Enable
  Prefix Status :
  (o) Onlink
  (o) No-Onlink
  (o) Offlink
  <Apply>
  <Close>
```

### IPv6 Configuration > IPv6 Default Router List

_classic page, menu id 2530_

```text
## IPv6 Default Router List
IPv6 Default Router Table
<Add(icon)>
<~Del(icon)>
[~☐] Outgoing Interface Default Router IPv6 Address Type Metric
0 results found.
--- DIALOG via Add ---
  Next Hop Type :
  (o) Global (o) Link Local
  Outgoing Interface : [select: Auto|VLAN 1]
  Default Router IPv6 Address :
  [text max45]
  Metric :
  [text max5]
  (Range: 1 - 65535, Default: 1)
  <Apply>
  <Close>
```

### IPv6 Configuration > IPv6 Neighbors

_new-style page, menu id 2550_

```text
## IPv6 Neighbors
<Apply>
<Cancel>
Clear Table :
(o) Static Only
(o) Dynamic Only
(o) All Dynamic & Static
IPv6 Neighbor Table
<Add(icon)>
<~Edt(icon)>
<~Del(icon)>
Filter :
[☐] Interface equals to [~select: VLAN 1]
<~No filter defined.>
<~No active filter.>
[~☐] Interface IPv6 Address MAC Address Type State Router
0 results found.
--- DIALOG via Add ---
  Interface : VLAN1
  IPv6 Address :
  [text max45]
  MAC Address :
  [text max17]
  <Apply>
  <Close>
```

### IPv6 Configuration > IPv6 Prefix List

_classic page, menu id 5080_

```text
## IPv6 Prefix List
IPv6 Prefix List Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter :
[~☐] List Name equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] List Name Sequence Number Rule Type IPv6 Prefix/
Description Prefix Length
Prefix Range
TABLE columns: Greater Than | Lower Than
  (1 rows; row: )
--- DIALOG via Add ---
  List Name :
  (~o)
  Use existing list [~select: ]
  (o)
  Create new list [text max32]
  (0/32 characters used)
  Sequence Number :
  (o) Auto Numbering
  (o)
  User Defined [~text max10]
  (Range: 1 - 4294967294)
  Rule Type :
  (o) Permit
  (o) Deny
  (o) Description
  IPv6 Prefix :
  [text max45]
  Prefix Length :
  [text max3]
  (Range: 0 - 128)
  Greater Than :
  (o) No Limit
  (o)
  User Defined [~text max3]
  (Range: 1 - 128)
  Lower Than :
  (o) No Limit
  (o)
  User Defined [~text max3]
  (Range: 1 - 128)
  Description :
  [~text max80]
  (0/80 characters used)
  <Apply>
  <Close>
```

### IPv6 Configuration > IPv6 Access List

_classic page, menu id 5353_

```text
## IPv6 Access List
IPv6 Access List Table
<Add(icon)>
<~Del(icon)>
Filter : [~☐] Access List Name equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] Access List Name Source IPv6 Address Action
TABLE columns: IPv6 Address | Prefix Length
  (1 rows; row: )
--- DIALOG via Add ---
  Access List Name :
  (~o) Use existing list [~select: ]
  (o) Create new list
  [text max32]
  (0/32 characters used)
  Source IPv6 Address :
  (o) Any
  (o) User Defined [~text max45]
  Prefix length :
  [~text max3]
  (Range: 1 - 128)
  Action :
  (o) Permit
  (o) Deny
  <Apply>
  <Close>
```

### IPv6 Configuration > IPv6 Routes

_classic page, menu id 2560_

```text
## IPv6 Routes
IPv6 Forwarding Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] IPv6 Prefix Prefix Length Outgoing Interface Next Hop Metric Lifetime Route Type
0 results found.
--- DIALOG via Add ---
  IPv6 Prefix :
  [text max45]
  IPv6 Prefix Length :
  [text max3]
  (Range: 0 - 128)
  Next Hop Type :
  (o) Global (o) Link Local
  Outgoing Interface : [select: Auto|VLAN 1]
  IPv6 Address :
  [text max45]
  Metric :
  [text max5]
  (Range: 1 - 65535, Default: 1)
  <Apply>
  <Close>
```

### IPv6 Configuration > DHCPv6 Relay > Global Destinations

_classic page, menu id 4640_

```text
## Global Destinations
DHCPv6 Relay Server Table
<Add(icon)>
<~Del(icon)>
[~☐] DHCPv6 Server IP Address Destination IPv6 Interface
0 results found.
--- DIALOG via Add ---
  IPv6 Address Type :
  (o) Link Local (o) Global (o) Multicast
  DHCPv6 Server IP Address :
  [text max45]
  IPv6 Interface : [select: VLAN 1]
  <Apply>
  <Close>
```

### IPv6 Configuration > DHCPv6 Relay > Interface Settings

_classic page, menu id 4650_

```text
## Interface Settings
DHCPv6 Relay Interface Settings Table
<Add(icon)>
<~Del(icon)>
Filter : [~☐] Interface equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] Interface DHCPv6 Server IP Address Destination IPv6 Interface
0 results found.
--- DIALOG via Add ---
  Source Interface :
  (o) Unit : [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8] (o) VLAN [~select: 1|10|11|998] (o) ISATAP Tunnel
  Use Global Destinations Only:
  [☐] Enable
  IPv6 Address Type :
  (~o) Link Local (~o) Global (~o) Multicast
  DHCPv6 Server IP Address :
  [~text max45]
  Destination IPv6 Interface : [~select: VLAN 1]
  <Apply>
  <Close>
```


## General IP Configuration

### General IP Configuration > Policy Based Routing > Route Maps

_classic page, menu id 5400_

```text
## Route Maps
Route Map Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
Filter : [~☐] Route Map Name equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] Route Map Name Sequence Number Match ACL Next Hop
0 results found.
--- DIALOG via Add ---
  Route Map Name :
  (~o) Use existing map [~select: ]
  (o) Create new map [text max32]
  (0/32 characters used)
  Sequence Number :
  [text max10]
  (Range: 1 - 4294967295)
  Route Map IP Type :
  (o) IPv4 (o) IPv6
  Match ACL : [~select: ]
  IPv6 Next Hop Type :
  (~o) Global (~o) Link Local
  Interface : [~select: VLAN 1]
  Next Hop :
  [text max15]
  <Apply>
  <Close>
```

### General IP Configuration > Policy Based Routing > Route Map Binding

_classic page, menu id 5500_

```text
## Route Map Binding
Route Map Binding Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Interface Name IPv4 Route Map IPv6 Route Map
0 results found.
--- DIALOG via Add ---
  Interface : [select: VLAN 1|VLAN 998]
  Bound IPv4 Route Map : [select: [None]]
  Bound IPv6 Route Map : [select: [None]]
  <Apply>
  <Close>
```

### General IP Configuration > Policy Based Routing > Policy Based Routes

_classic page, menu id 5600_

```text
## Policy Based Routes
Policy Based Routes Table
Filter :
[~☐] Interface Name equals to [~select: ]
<~No filter defined.>
<~No active filter.>
TABLE columns: Interface Name | Route Map Name | Route Map Status | ACL Name | Next Hop | Next Hop Status |
  (1 rows; row: )
```

### General IP Configuration > DNS > DNS Settings

_classic page, menu id 1380_

```text
## DNS Settings
<Apply>
<Cancel>
DNS :
[☐] Enable
Polling Retries :
[text max2]
(Range: 0 - 16, Default: 1)
Polling Timeout :
[text max2]
Sec (Range: 1 - 60, Default: 2)
Polling Interval :
(o) Use Default
(o) User Defined [~text max4]
Sec (Range: 2 - 3600, Default: 8)
## Default Parameters
Default Domain Name :
[text max158]
(23/158 characters used)
DHCP Domain Search List : Details
DNS Server Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] DNS Server Preference Source Interface
[☐] <ipv4> 1 Static
--- DIALOG via Add ---
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  DNS Server IP Address :
  [text max15]
  Preference : [select: 1|2|3|4|5|6|7|8]
  <Apply>
  <Close>
```

### General IP Configuration > DNS > Search List

_classic page, menu id 4630_

```text
## Search List
Domain Name Search List Table
TABLE columns:  // Domain Name | Source | Interface | Preference |
  (1 rows; row: )
```

### General IP Configuration > DNS > Host Mapping

_classic page, menu id 1390_

```text
## Host Mapping
<Apply>
<Cancel>
Clear Table :
(o) Static Only
(o) Dynamic Only
(o) All Dynamic & Static
Host Mapping Table
<Add(icon)>
<~Del(icon)>
[~☐] Host Name IP Address IP Version Type Status TTL (Sec) Remaining TTL (Sec)
[~☐] pool.ntp.org <ipv4> IPv4 Dynamic OK 120 12
[~☐] pool.ntp.org <ipv4> IPv4 Dynamic OK 120 12
[~☐] pool.ntp.org <ipv4> IPv4 Dynamic OK 120 12
[~☐] pool.ntp.org <ipv4> IPv4 Dynamic OK 120 12
[~☐] time-pnp.cisco.com <ipv6> IPv6 Dynamic OK 1800 1599
[~☐] time-pnp.cisco.com <ipv6> IPv6 Dynamic OK 1800 1599
[~☐] time-pnp.cisco.com <ipv4> IPv4 Dynamic OK 1800 1587
[~☐] time-pnp.cisco.com <ipv4> IPv4 Dynamic OK 1800 1587
[~☐] time-a.timefreq.bldrdoc.gov <ipv4> IPv4 Dynamic OK 300 283
[~☐] time-b.timefreq.bldrdoc.gov <ipv4> IPv4 Dynamic OK 300 289
[~☐] time-c.timefreq.bldrdoc.gov <ipv4> IPv4 Dynamic OK 300 290
[select: 10|20|30|50] per page Showing 1-11 of 11
--- DIALOG via Add ---
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  Host Name :
  [text max158]
  (0/158 characters used)
  IP Address : [text max15]
  IP Address 2 : [text]
  IP Address 3 : [text]
  IP Address 4 : [text]
  IP Address 5 : [text]
  IP Address 6 : [text]
  IP Address 7 : [text]
  IP Address 8 : [text]
  <Apply>
  <Close>
```

### General IP Configuration > IPDT > IP Device Tracking Mapping

_classic page, menu id 9500_

```text
## IP Device Tracking Mapping
<~Clear Table>
IP Device Tracking Mapping table
Filter :
Interface Type equals to [~select: Port of Unit 1|Port of Unit 2]
Interface [~select: ]
<Go>
TABLE columns: IP Address | Mac Address | Vlan | Port | Probe Interval | State | Source
  (3 rows; row: )
```

### General IP Configuration > IPDT > IP Device Tracking Settings

_classic page, menu id 9400_

```text
## IP Device Tracking Settings
<Apply>
<Cancel>
Default Probe Count : [text max3]
(Range: 1 - 255, Default: 3)
Default Probe Interval : [text max7]
sec (Range: 30 - 1814400, Default: 30)
Probe Delay Interval : [text max3]
sec (Range: 0 - 120, Default: 0)
Auto Source IP Address Value : [text max15]
Auto Source IP Wildcard Mask : [~text max15]
(0s for matching, 1s for no matching)
Total number of interfaces enabled : 0
IP Device Tracking Settings Table
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry | Port | Administrative Status | Operational Status | Maximum Hosts | Application | Probe Count | Probe Interval
  (28 rows; row: )
```


## Security

### Security > General > FIPS Properties

_classic page, menu id 8110_

```text
## FIPS Properties
<Apply>
<Cancel>
FIPS Mode :
[☐] Enable
```

### Security > TACACS+ Client

_classic page, menu id 1670_

```text
## TACACS+ Client
<Apply>
<Cancel>
<Display Sensitive Data as Plaintext>
TACACS+ Accounting can only be enabled when RADIUS Accounting for Management Access is disabled. RADIUS Accounting for Management Access is currently Disabled.
TACACS+ Accounting :
[☐] Enable
## Use Default Parameters
Key String :
(o) Encrypted [text]
(o) Plaintext [~text max128]
(0/128 characters used)
Timeout for Reply :
[text max2]
sec (Range: 1 - 30)
Source IPv4 Interface : [select: Auto|VLAN 1|VLAN 998]
Source IPv6 Interface : [select: Auto|VLAN 1]
TACACS+ Server Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Server Priority Key
String (Encrypted) Timeout
for Reply Authentication
IP Port Single
Connection Status
0 results found.
An * indicates that the parameter is using the default global value.
--- DIALOG via Add ---
  Server Definition :
  (o) By IP address (o) By name
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  Server IP Address/Name :
  [text max15]
  Priority :
  [text max5]
  (Range: 0 - 65535)
  Key String :
  (o) Use Default
  (o) User Defined (Encrypted) [~text]
  (o) User Defined (Plaintext) [~text max128]
  (0/128 characters used)
  Timeout for Reply :
  (o) Use Default
  (o) User Defined [~text max2]
  sec (Range: 1 - 30, Default: 5)
  Authentication IP Port :
  [text max5]
  (Range: 0 - 65535, Default: 49)
  Single Connection :
  [☐] Enable
  <Apply>
  <Close>
```

### Security > RADIUS Client

_classic page, menu id 1890_

```text
## RADIUS Client
<Apply>
<Cancel>
<Display Sensitive Data as Plaintext>
RADIUS Accounting for Management Access can only be enabled when TACACS+ Accounting is disabled. TACACS+ Accounting is currently Disabled.
RADIUS Accounting :
(o) Port Based Access Control (802.1X, MAC Based, Web Authentication)
(o) Management Access
(o) Both Port Based Access Control and Management Access
(o) None
Accounting Period :
[text max5]
(Range: 0 - 65535)
## Use Default Parameters
Retries :
[text max2]
(Range: 1 - 15, Default: 3)
Timeout for Reply :
[text max2]
sec (Range: 1 - 30, Default: 3)
Dead Time :
[text max4]
min (Range: 0 - 2000, Default: 0)
Key String :
(o) Encrypted [text]
(o) Plaintext [~text max128]
(0/128 characters used)
Source IPv4 Interface : [select: Auto|VLAN 1|VLAN 998]
Source IPv6 Interface : [select: Auto|VLAN 1]
RADIUS Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Server Priority Key
String (Encrypted) Timeout
for Reply Authentication
Port Accounting
Port Retries Dead
Time Usage
Type Force Message Authenticator
0 results found.
An * indicates that the parameter is using the default global value.
--- DIALOG via Add ---
  Server Definition :
  (o) By IP address (o) By name
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  Server IP Address/Name :
  [text max15]
  Priority :
  [text max5]
  (Range: 0 - 65535)
  Key String :
  (o) Use Default
  (o) User Defined (Encrypted) [~text]
  (o) User Defined (Plaintext) [~text max128]
  (0/128 characters used)
  Timeout for Reply :
  (o) Use Default
  (o) User Defined [~text max2]
  sec (Range: 1 - 30, Default: 3)
  Authentication Port :
  [text max5]
  (Range: 0 - 65535, Default: 1812)
  Accounting Port :
  [text max5]
  (Range: 0 - 65535, Default: 1813)
  Retries :
  (o) Use Default
  (o) User Defined [~text max2]
  (Range: 1 - 15, Default: 3)
  Dead Time :
  (o) Use Default
  (o) User Defined [~text max4]
  min (Range: 0 - 2000, Default: 0)
  Usage Type :
  (o) Login
  (o) 802.1x
  (o) All
  Force Message Authenticator :
  [☐] Enable
  <Apply>
  <Close>
```

### Security > RADIUS Server > RADIUS Server Global Settings

_classic page, menu id 6310_

```text
## RADIUS Server Global Settings
<Apply>
<Cancel>
RADIUS Server Status :
[☐] Enable
Authentication Port :
[text max5]
(Range: 1 - 59999, Default: 1812)
Accounting Port :
[text max5]
(Range: 1 - 59999, Default: 1813)
## Trap Settings
RADIUS Accounting Traps :
[☐] Enable
RADIUS Authentication Failure Traps :
[☐] Enable
RADIUS Authentication Success Traps :
[☐] Enable
```

### Security > RADIUS Server > RADIUS Server Keys

_classic page, menu id 6320_

```text
## RADIUS Server Keys
<Apply>
<Cancel>
Default Key :
(o) None
(o) Keep existing default key
(o) Encrypted
[~text max128]
(o) Plaintext
[~text max128]
(0/128 characters used)
MD5 Digest :
Secret Key Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] NAS Address Secret Key's MD5
0 results found.
--- DIALOG via Add ---
  NAS Address :
  [text max128]
  (IPv4 or IPv6 Address)
  Secret Key :
  (o) Use default key
  (o) Encrypted
  [~text max128]
  (o) Plaintext
  [~text max128]
  (0/128 characters used)
  <Apply>
  <Close>
```

### Security > RADIUS Server > RADIUS Server Groups

_classic page, menu id 6330_

```text
## RADIUS Server Groups
RADIUS Server Group table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Group Name Privilege Level
Time Range
VLAN ID VLAN Name
TABLE columns: Name | State
  (1 rows; row: )
--- DIALOG via Add ---
  Group Name :
  [text max32]
  (0/32 characters used)
  Privilege Level :
  [text max2]
  (Range: 1 - 15, Default: 1)
  Time Range :
  [~☐] Enable
  Time Range Name :
  [~select: ] Edit
  VLAN :
  (o) None
  (o) VLAN ID
  [~text max4]
  (Range: 1 - 4094)
  (o) VLAN Name
  [~text max32]
  (0/32 characters used)
  <Apply>
  <Close>
```

### Security > RADIUS Server > RADIUS Server Users

_classic page, menu id 6340_

```text
## RADIUS Server Users
RADIUS User Table
<~Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter : [~☐] Group Name equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] User Name Group Name Password's MD5
0 results found.
```

### Security > RADIUS Server > RADIUS Server Accounting

_classic page, menu id 6350_

```text
## RADIUS Server Accounting
RADIUS Accounting Table
<~Details...>
<~Delete(icon)>
Filter :
[~☐] User Name equals to [~select: ]
<~No filter defined.>
<~No active filter.>
TABLE columns:  | User Name | Event Type | Authentication Method | NAS Address | User Address | Event Time
  (1 rows; row: )
```

### Security > RADIUS Server > RADIUS Server Rejected Users

_classic page, menu id 6360_

```text
## RADIUS Server Rejected Users
RADIUS Rejected Users Table
<~Details...>
<~Delete(icon)>
Filter :
[~☐] User Name equals to [~select: ]
<~No filter defined.>
<~No active filter.>
TABLE columns:  | Event Type | User Name | User Type | Reason | Time
  (1 rows; row: )
```

### Security > RADIUS Server > RADIUS Server Unknown NAS Entries

_classic page, menu id 6380_

```text
## RADIUS Server Unknown NAS Entries
RADIUS Unknown NAS Table
<~Delete(icon)>
TABLE columns: Event Type | IP Address | Time
  (1 rows; row: )
```

### Security > RADIUS Server > RADIUS Server Statistics

_classic page, menu id 6370_

```text
## RADIUS Server Statistics
<Clear Counters>
<Refresh>
Statistics Source :
(o) Global
(~o) Specific NAS [~select: ]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
Incoming Packets on Authentication Port : 0
Incoming Access-Requests from Unknown Addresses : 0
Duplicate Incoming Access-Requests : 0
Sent Access-Accepts : 0
Sent Access-Rejects : 0
Sent Access-Challenges : 0
Incoming Malformed Access-Requests : 0
Incoming Authentication-Requests with Bad Authenticator : 0
Incoming Authentication Packets with Other Mistakes : 0
Incoming Authentication Packets of Unknown Type : 0
Incoming Packets on the Accounting Port : 0
Incoming Accounting-Requests from Unknown Addresses : 0
Incoming Duplicate Accounting-Requests : 0
Accounting-Responses Sent : 0
Incoming Malformed Accounting-Requests : 0
Incoming Accounting-Requests with Bad Authenticator : 0
Incoming Accounting Packets with Other Mistakes : 0
Incoming Not Recorded Accounting-Requests : 0
Incoming Accounting Packets of Unknown Type : 0
```

### Security > Dynamic Authorization Server

_classic page, menu id 8400_

```text
## Dynamic Authorization Server
<Apply>
<Cancel>
Enforce Server Key Match :
[☐] Enable
Enforce Timestamp on Rx :
[☐] Enable
Handle Disable Port Commands :
[☐] Enable
Handle Bounce Port Commands :
[☐] Enable
Default Server Key MD5 :
(o) None
(o) Keep existing default key
(o) User Defined (Encrypted) [~text max128]
(o) User Defined (Plaintext) [~text max128]
(0/128 characters used)
Key's MD5 Digest :
Port :
[text max5]
(Range: 0 - 59999, Default: 1700)
Domain Stripping :
(o) None (o) Left to Right (o) Right to Left
Domain Delimiter :
(~o) @ (~o) - (~o) / (~o) \ (~o) # (~o) $ (~o) %
Client Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
<~No entry selected.>
[~☐] Client Address Server Key MD5 Ignore NAS Identifiers
0 results found.
--- DIALOG via Add ---
  IP Address : [text]
  (IPv4 or IPv6 Address)
  Ignore NAS Identifiers :
  [☐] Enable
  Server Key :
  (o) Use default key
  (o) User Defined (Encrypted) [~text max128]
  (o) User Defined (Plaintext) [~text max128]
  (0/128 characters used)
  <Apply>
  <Close>
```

### Security > Login Settings

_classic page, menu id 2570_

```text
## Login Settings
<Apply>
<Cancel>
Password Aging :
[☐] Enable
Password Aging Time :
[~text max3]
Days (Range: 1 - 365, Default: 180)
Recent Password Prevention :
[☐] Enable
Password History Count :
[~text max2]
(Range: 1 - 24, Default: 12)
Minimal Password Length :
[text max2]
(Range: 8 - 64, Default: 8)
Allowed Character Repetition :
[text max2]
(Range: 1 - 16, Default: 3)
Keyboard Pattern Prevention :
[☐] Enable
Minimal Number of Character Classes :
[text max1]
(Range: 1 - 4, Default: 3)
Up to four distinct character classes may be enforced for passwords:
upper case, lower case, numerical and special characters.
## Login Lockdown
Login Response Delay :
[☐] Enable
Response Delay Period :
[~text max2]
Sec (Range: 1 - 10, Default: 1)
Quiet Period Enforcement :
[☐] Enable
Quiet Period Length :
[~text max5]
Sec (Range: 1 - 65535, Default: 300)
Triggering Attempts :
[~text max3]
(Range: 1 - 100, Default: 4)
Triggering Interval :
[~text max4]
Sec (Range: 1 - 3600, Default: 60)
Quiet Period Access Profile :
[~select: console-only]
```

### Security > Login Protection Status

_classic page, menu id 7660_

```text
## Login Protection Status
<Refresh>
Quiet Mode Status : Inactive
Login Failures in Last 0 Seconds : 0
Login Failure Table
TABLE columns: Username | IP Address | Service | Count | Most Recent Attempt Time
  (2 rows; row: )
```

### Security > Key Management > Key Chain Settings

_classic page, menu id 4250_

```text
## Key Chain Settings
<Key Settings>
Key Chain Table
<Add(icon)>
<~Del(icon)>
[~☐] Key Chain
0 results found.
--- DIALOG via Add ---
  Key Chain :
  [text max32]
  (0/32 characters used)
  Key Identifier :
  [text max3]
  (Range: 1 - 255)
  Key String :
  (o) User Defined (Encrypted) [~text]
  (o) User Defined (Plaintext) [text max16]
  (0/16 characters used)
  Accept Life Time :
  (o) Always Valid
  (o) User Defined
  Start Date :
  [~text]
  YYYY-MMM-DD
  Start Time :
  [~text]
  HH:MM:SS
  End Time :
  (~o) Infinite
  (~o) Duration
  Duration :
  [~text max5]
  Days [~text]
  Hours [~text]
  Minutes [~text]
  Seconds (1 Sec - 24000 Days)
  Send Life Time :
  (o) Always Valid
  (o) User Defined
  Start Date :
  [~text]
  YYYY-MMM-DD
  Start Time :
  [~text]
  HH:MM:SS
  End Time :
  (~o) Infinite
  (~o) Duration
  Duration :
  [~text max5]
  Days [~text]
  Hours [~text]
  Minutes [~text]
  Seconds (1 Sec - 24000 Days)
  <Apply>
  <Close>
```

### Security > Key Management > Key Settings

_classic page, menu id 4260_

```text
## Key Settings
<Key Chain Settings>
Key Table
<~Add(icon)>
<~Edit(icon)>
<~Del(icon)>
<~No entry selected.>
<~No Key Chain exists>
Filter : [~☐] Key Chain equals to [~select: ]
<~No filter defined.>
<~No active filter.>
[~☐] Key Chain Key Identifier Key
String (Encrypted) Accept Life Time Status Send Life Time Status
0 results found.
```

### Security > Mgmt Access Method > Access Profiles

_classic page, menu id 1790_

```text
## Access Profiles
<Apply>
<Cancel>
<Profile Rules Table>
Active Access Profile : [select: None|Console Only]
Access Profile Table
<Add(icon)>
<~Delete(icon)>
[~☐] Access Profile Name
[~☐] Console Only
--- DIALOG via Add ---
  Access Profile Name :
  [text max32]
  (0/32 characters used)
  Rule Priority :
  [text max5]
  (Range: 1 - 65535)
  Management Method :
  (o) All
  (o) Telnet
  (o) Secure Telnet (SSH)
  (o) HTTP
  (o) Secure HTTP (HTTPS)
  (o) SNMP
  Action :
  (o) Permit
  (o) Deny
  Applies to Interface :
  (o) All (o) User Defined
  Interface :
  (~o) Unit [~select: 1|2] Port [~select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (~o) LAG [~select: 1|2|3|4|5|6|7|8] (~o) VLAN [~select: 1|10|11|998]
  Applies to Source IP Address :
  (o) All (o) User Defined
  IP Version :
  (~o) Version 6 (~o) Version 4
  IP Address :
  [~text max15]
  Mask :
  (~o)
  Network Mask [~text max15]
  (~o)
  Prefix Length [~text max2]
  (Range: 0 - 32)
  <Apply>
  <Close>
```

### Security > Mgmt Access Method > Profile Rules

_classic page, menu id 1800_

```text
## Profile Rules
<Access Profiles Table>
Profile Rule Table
<~Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
Filter : [☐] Access Profile Name equals to [~select: Console Only]
<~No filter defined.>
<~No active filter.>
[~☐] Access Profile Name Priority Management Method Action Interface Source IP Address Prefix Length
[~☐] Console Only 1 All Deny
```

### Security > Management Access Authentication

_classic page, menu id 3200_

```text
## Management Access Authentication
<Apply>
<Cancel>
Application : [select: Console|Telnet|Secure Telnet (SSH)|HTTP|Secure HTTP (HTTPS)]
Authorization :
[☐] Enable
Optional Methods :
[select: RADIUS|TACACS+|None (multi)]
Selected Methods :
[select: Local (multi)]
```

### Security > Secure Sensitive Data Management > Properties

_classic page, menu id 4360_

```text
## Properties
<Apply>
<Cancel>
<Change Local Passphrase>
## Persistent Settings
Current Local Passphrase Type : Default
Configuration File Passphrase Control :
(o) Unrestricted
(o) Restricted
Configuration File Integrity Control :
[☐] Enable
## Current Session Settings
Read Mode :
(o) Plaintext
(o) Encrypted
```

### Security > Secure Sensitive Data Management > SSD Rules

_classic page, menu id 4370_

```text
## SSD Rules
<Restore All Rules to Default>
SSD Rules Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
<~Restore To Default>
[☐] User Type User Name Channel Read Permission Default Read Mode Rule Type
[☐] Level 15 Secure XML SNMP Plaintext Only Plaintext Default
[☐] Level 15 Secure Both Encrypted Default
[☐] Level 15 Insecure Both Encrypted Default
[☐] All Secure Encrypted Only Encrypted Default
[☐] All Insecure Encrypted Only Encrypted Default
[☐] All Insecure XML SNMP Exclude Exclude Default
[select: 10|20|30|50] per page
An * indicates a modified default rule.
--- DIALOG via Add ---
  User :
  (o)
  Specific User [~text max20]
  (0/20 characters used)
  (o) Default User (cisco)
  (o) Level 15
  (o) All
  Channel :
  (~o) Secure
  (~o) Insecure
  (~o) Secure XML SNMP
  (o) Insecure XML SNMP
  Read Permission :
  (o) Exclude
  (o) Plaintext Only
  (~o) Encrypted Only
  (~o) Both (Plaintext and Encrypted)
  Default Read Mode :
  (o) Exclude
  (~o) Encrypted
  (~o) Plaintext
  <Apply>
  <Close>
```

### Security > SSL Server > SSL Server Authentication Settings

_classic page, menu id 4390_

```text
## SSL Server Authentication Settings
<Apply>
<Cancel>
SSL Active Certificate Number :
(o) 1
(o) 2
HTTPS Session Logging :
[☐] Enable
SSL Server Key Table
<~Edit(icon)>
<~No entry selected.>
<~No entry selected.>
<~No entry selected.>
<~No entry selected.>
<~Del(icon)>
[☐] Certificate ID Common Name Subject Alternative Name Organization Unit Organization Name Location State Country Valid From Valid To Certificate Source
[☐] 1 <ipv4> 2026-Dec-14 2028-Dec-13 Auto Generated
[☐] 2 <ipv4> 2026-Dec-14 2028-Dec-13 Auto Generated
```

### Security > SSH Server > SSH User Authentication

_classic page, menu id 4410_

```text
## SSH User Authentication
<Apply>
<Cancel>
SSH User Authentication by Password :
[☐] Enable
SSH Session Logging :
[☐] Enable
SSH User Authentication by Public Key :
[☐] Enable
Automatic Login :
[~☐] Enable
Bypass management authentication and authorize management access immediately if a user passes SSH authentication and is also a known user in the local User Account Table.
SSH User Authentication Table (by Public Key)
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] SSH User Name Key Type Fingerprint
0 results found.
SSH Active User Table
TABLE columns: IP Address | SSH User Name | SSH Version | Cipher | Authentication Code
  (1 rows; row: )
--- DIALOG via Add ---
  SSH User Name :
  [text max48]
  (0/48 characters used)
  Key Type :
  (o) RSA
  (o) DSA
  Public Key :
  [textarea]
  <Apply>
  <Close>
```

### Security > SSH Server > SSH Server Authentication

_classic page, menu id 4420_

```text
## SSH Server Authentication
Fingerprint
<~No entry selected.>
<~Edit(icon)>
<~Del(icon)>
<~No entry selected.>
[☐] Key Type Key Source Fingerprint
[☐] RSA Auto Generated MD5:<mac>:<mac>:<ipv6>
[☐] DSA Auto Generated MD5:<mac>:<mac>:<ipv6>
```

### Security > SSH Server > SSH Server Algorithm

_classic page, menu id 9940_

```text
## SSH Server Algorithm
<Apply>
<Cancel>
SSH Host Key Algorithm :
Available : Selected :
[select: (multi)]
[select: RSA SHA2-512|RSA SHA2-256|SSH-RSA|SSH-DSS (multi)]
SSH Encryption Algorithm :
[select: (multi)]
[select: AES-128 (CTR Mode)|AES-192 (CTR Mode)|AES-256 (CTR Mode)|ChaCha20-Poly1305|AES-128 (GCM Mode)|AES-256 (GCM Mode) (multi)]
SSH Host Mac Algorithm :
[select: (multi)]
[select: HMAC SHA2-256|HMAC SHA2-512|HMAC SHA1 (multi)]
SSH Key-Exchange Algorithm :
[select: (multi)]
[select: Diffie-Hellman Group 16 SHA512|Diffie-Hellman Group 14 SHA1 (multi)]
```

### Security > SSH Client > SSH User Authentication

_classic page, menu id 4440_

```text
## SSH User Authentication
<Apply>
<Cancel>
<Restore Default Credentials>
<Display Sensitive Data as Plaintext>
## Global Configuration
SSH User Authentication Method :
(o) By Password
(o) By RSA Public Key
(o) By DSA Public Key
## Credentials
Username :
[text max70]
(9/70 characters used)
Password :
(o) Encrypted [text]
(o) Plaintext [~text max70]
(Default Password: anonymous)
SSH User Key Table
<~No entry selected.>
<~Edit(icon)>
<~Del(icon)>
<~No entry selected.>
[☐] Key Type Key Source Fingerprint
[☐] RSA Auto Generated MD5:<mac>:<mac>:<ipv6>
[☐] DSA Auto Generated MD5:<mac>:<mac>:<ipv6>
```

### Security > SSH Client > SSH Server Authentication

_classic page, menu id 4450_

```text
## SSH Server Authentication
<Apply>
<Cancel>
SSH Server Authentication :
[☐] Enable
IPv4 Source Interface : [select: Auto|VLAN 1|VLAN 998]
IPv6 Source Interface : [select: Auto|VLAN 1]
Trusted SSH Servers Table
<Add(icon)>
<~Del(icon)>
[~☐] Server IP Address/Name Fingerprint
0 results found.
--- DIALOG via Add ---
  Server Definition :
  (o) By IP address (o) By name
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  Server IP Address/Name :
  [text max15]
  Fingerprint :
  [text max47]
  (16 pairs of hexadecimal characters)
  <Apply>
  <Close>
```

### Security > SSH Client > Change User Password on SSH Server

_classic page, menu id 4460_

```text
## Change User Password on SSH Server
<Apply>
<Cancel>
The change affects only the remote SSH server. Reconfigure the password of the local user as needed.
Server Definition :
(o) By IP address (o) By name
IP Version :
(o) Version 6 (o) Version 4
IPv6 Address Type :
(~o) Link Local (~o) Global
Link Local Interface : [~select: VLAN 1]
Server IP Address/Name :
[text max15]
Username :
[text max70]
(0/70 characters used)
Old Password :
[password max70]
(0/70 characters used)
New Password :
[password max70]
(0/70 characters used)
Confirm Password :
[password max70]
(0/70 characters used)
```

### Security > SSH Client > SSH Client Algorithm

_classic page, menu id 9950_

```text
## SSH Client Algorithm
<Apply>
<Cancel>
SSH Host Key Algorithm :
Available : Selected :
[select: (multi)]
[select: RSA SHA2-512|RSA SHA2-256|SSH-RSA|SSH-DSS (multi)]
SSH Encryption Algorithm :
[select: (multi)]
[select: AES-128 (CTR Mode)|AES-192 (CTR Mode)|AES-256 (CTR Mode)|ChaCha20-Poly1305|AES-128 (GCM Mode)|AES-256 (GCM Mode) (multi)]
SSH Host Mac Algorithm :
[select: (multi)]
[select: HMAC SHA2-256|HMAC SHA2-512|HMAC SHA1 (multi)]
SSH Key-Exchange Algorithm :
[select: (multi)]
[select: Diffie-Hellman Group 16 SHA512|Diffie-Hellman Group 14 SHA1 (multi)]
```

### Security > TCP/UDP Services

_classic page, menu id 2580_

```text
## TCP/UDP Services
<Apply>
<Cancel>
HTTP Service :
[☐] Enable
HTTPS Service :
[☐] Enable
SNMP Service :
[☐] Enable
Telnet Service :
[☐] Enable
SSH Service :
[☐] Enable
TCP Service Table
TABLE columns: Service Name | Type | Local IP Address | Local Port | Remote IP Address | Remote Port | State
  (12 rows; row: )
UDP Service Table
TABLE columns: Service Name | Type | Local IP Address | Local Port | Application Instance |
  (5 rows; row: )
```

### Security > Storm Control > Storm Control Settings

_classic page, menu id 7010_

```text
## Storm Control Settings
Storm Control Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns: Entry No. | Port | Unknown Unicast | Multicast | Broadcast |  // State | Rate Threshold | Trap | Shutdown | State | Type | Rate Threshold | Trap | Shutdown | State | Rate Threshold | Trap | Shutdown
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  ## Unknown Unicast Storm Control
  Storm Control State :
  [☐] Enable
  Rate Threshold :
  (~o) By kbits/sec
  [~text max7]
  (Range: 1 - 1000000, Default: 100000)
  (~o) By percentage
  [~text max3]
  (Range: 1 - 100)
  Trap on Storm :
  [~☐] Enable
  Shutdown on Storm :
  [~☐] Enable
  ## Multicast Storm Control
  Storm Control State :
  [☐] Enable
  Multicast Type :
  (~o) All
  (~o) Registered Multicast
  (~o) Unregistered Multicast
  Rate Threshold :
  (~o) By kbits/sec
  [~text max7]
  (Range: 1 - 1000000, Default: 100000)
  (~o) By percentage
  [~text max3]
  (Range: 1 - 100)
  Trap on Storm :
  [~☐] Enable
  Shutdown on Storm :
  [~☐] Enable
  ## Broadcast Storm Control
  Storm Control State :
  [☐] Enable
  Rate Threshold :
  (~o) By kbits/sec
  [~text max7]
  (Range: 1 - 1000000, Default: 100000)
  (~o) By percentage
  [~text max3]
  (Range: 1 - 100)
  Trap on Storm :
  [~☐] Enable
  Shutdown on Storm :
  [~☐] Enable
  <Apply>
  <Close>
```

### Security > Storm Control > Storm Control Statistics

_classic page, menu id 7020_

```text
## Storm Control Statistics
<Clear Interface Counters>
<Clear All Interfaces Counters>
<Refresh>
Interface :
Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
## Unknown Unicast Storm Control
Bytes Passed : 0
Bytes Dropped : 0
Last Drop Time : N/A
## Multicast Storm Control
Multicast Traffic Type : All
Bytes Passed : 0
Bytes Dropped : 0
Last Drop Time : N/A
## Broadcast Storm Control
Bytes Passed : 0
Bytes Dropped : 0
Last Drop Time : N/A
```

### Security > Port Security

_classic page, menu id 1830_

```text
## Port Security
Port Security Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Interface | Interface Status | Learning Mode | Max No. of Addresses Allowed | Action on Violation | Trap | Trap Frequency (sec) |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Interface Status :
  [☐] Lock
  Learning Mode :
  (o) Classic Lock
  (o) Limited Dynamic Lock
  (o) Secure Permanent
  (o) Secure Delete on Reset
  Max No. of Addresses Allowed :
  [~text max3]
  (Range: 0 - 256, Default: 1)
  Action on Violation :
  (~o) Discard
  (~o) Forward
  (~o) Shutdown
  Trap :
  [~☐] Enable
  Trap Frequency :
  [~text max7]
  sec (Range: 1 - 1000000, Default: 10)
  <Apply>
  <Close>
```

### Security > 802.1X Authentication > Properties

_classic page, menu id 1880_

```text
## Properties
<Apply>
<Cancel>
Port-Based Authentication :
[☐] Enable
Authentication Method :
(o) RADIUS, None
(o) RADIUS
(o) None
Guest VLAN :
[☐] Enable
Guest VLAN ID : [~select: 1|10|11|998]
Guest VLAN Timeout :
(o) Immediate
(o) User Defined [~text max3]
sec (Range: 30 - 180)
## Trap Settings
802.1x Authentication Failure Traps :
[☐] Enable
802.1x Authentication Success Traps :
[☐] Enable
MAC Authentication Failure Traps :
[☐] Enable
MAC Authentication Success Traps :
[☐] Enable
Supplicant Authentication Failure Traps :
[☐] Enable
Supplicant Authentication Success Traps :
[☐] Enable
Web Authentication Failure Traps :
[☐] Enable
Web Authentication Success Traps :
[☐] Enable
Web Authentication Quiet Traps :
[☐] Enable
VLAN Authentication Table
<~Edit(icon)>
TABLE columns:  | VLAN ID | VLAN Name | Authentication |
  (4 rows; row: (o))
--- DIALOG via Edit ---
  VLAN ID : [select: 1|10|11|998]
  VLAN Name :
  Authentication :
  [☐] Enable
  <Apply>
  <Close>
```

### Security > 802.1X Authentication > Port Authentication

_classic page, menu id 1740_

```text
## Port Authentication
Port Authentication Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Entry No. | Port | Current Port Control | Administrative Port Control | Control Direction | RADIUS VLAN Assignment | Guest VLAN | Open Access | AuthenticationMethod | 802.1x Based Authentication | MAC Based Authentication | Web Based Authentication | Periodic Reauthentication | Reauthentication Period | Authenticator State | Time Range | Supplicant | Maximum WBALogin Attempts | WBA SilencePeriod | Max Hosts | QuietPeriod | ResendingEAP | Max. EAPRequests | SupplicantTimeout | ServerTimeout |  // Name | State | Status | Credentials
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  Current Port Control : Authorized
  Administrative Port Control :
  (o) Force Unauthorized
  (o) Auto
  (o) Force Authorized
  Control Direction :
  (o) Both
  (o) Ingress Only
  RADIUS VLAN Assignment :
  (o) Disable
  (o) Reject
  (o) Static
  Guest VLAN :
  [☐] Enable
  Open Access :
  [☐] Enable
  802.1x Based Authentication :
  [☐] Enable
  MAC Based Authentication :
  [☐] Enable
  Web Based Authentication :
  [☐] Enable
  Periodic Reauthentication :
  [☐] Enable
  Reauthentication Period :
  [text max10]
  sec (Range: 300 - 4294967295, Default: 3600)
  Reauthenticate Now : [☐]
  Authenticator State : Force Authorized
  Time Range :
  [~☐] Enable
  Time Range Name :
  [~select: ] Edit
  Maximum WBA Login Attempts :
  (o) Infinite
  (o) User Defined [~text max2]
  (Range: 3 - 10)
  Maximum WBA Silence Period :
  (o) Infinite
  (o) User Defined [~text max5]
  sec (Range: 60 - 65535)
  Max Hosts :
  (o) Infinite
  (o) User Defined [~text max10]
  (Range: 1 - 4294967295)
  Quiet Period :
  [text max5]
  sec (Range: 10 - 65535, Default: 60)
  Resending EAP :
  [text max5]
  sec (Range: 1 - 65535, Default: 30)
  Max EAP Requests :
  [text max2]
  (Range: 1 - 10, Default: 2)
  EAP Max Retries :
  [text max2]
  (Range: 1 - 10, Default: 2)
  EAP Timeout :
  [text max5]
  sec (Range: 1 - 65535, Default: 30)
  Supplicant Timeout :
  [text max5]
  sec (Range: 1 - 65535, Default: 30)
  Server Timeout :
  [text max5]
  sec (Range: 1 - 65535, Default: 30)
  Supplicant :
  [~☐] Enable
  Credentials :
  [~select: ] Edit
  Supplicant Held Timeout :
  [text max5]
  sec (Range: 1 - 65535, Default: 60)
  <Apply>
  <Close>
```

### Security > 802.1X Authentication > Host and Session Authentication

_classic page, menu id 2620_

```text
## Host and Session Authentication
Host and Session Authentication Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2]
<Go>
TABLE columns:  | Entry No. | Port | Host Authentication | Single Host |  // Action on Violation | Traps | Trap Frequency | Number of Violations
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
  Host Authentication :
  (o) Single Host
  (o) Multiple Host (802.1X)
  (o) Multiple Sessions
  Single Host Violation Settings
  Action on Violation :
  (~o) Protect (Discard)
  (~o) Restrict (Forward)
  (~o) Shutdown
  Traps :
  [~☐] Enable
  Trap Frequency :
  [~text max7]
  sec (Range: 1 - 1000000, Default: 10)
  <Apply>
  <Close>
```

### Security > 802.1X Authentication > Supplicant Credentials

_classic page, menu id 5031_

```text
## Supplicant Credentials
Credentials Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
<~Display Sensitive Data as Plaintext>
[~☐] Name User Name Description Password (Encrypted)
0 results found.
--- DIALOG via Add ---
  Credential Name :
  [text max32]
  (0/32 characters used)
  User Name :
  [text max32]
  (0/32 characters used)
  Description :
  [text max80]
  (0/80 characters used)
  Password :
  (o) Encrypted
  [text max200]
  (o) Plaintext
  [~text max64]
  (0/64 characters used)
  <Apply>
  <Close>
```

### Security > 802.1X Authentication > MAC-Based Authentication Settings

_classic page, menu id 7540_

```text
## MAC-Based Authentication Settings
<Apply>
<Cancel>
<Display Sensitive Data as Plaintext>
MAC Authentication Type :
(o) EAP
(o) RADIUS
## Username Format
Group Size :
(o) 1
(o) 2
(o) 4
(o) 12
Group Separator :
(~o)
:
(~o)
-
(~o)
.
Case :
(o) Lowercase
(o) Uppercase
## MAC Authentication Password
Password :
(o) Use default (Username)
(o) Encrypted
[~text]
(o) Plaintext
[~text max32]
(0/32 characters used)
Password MD5 Digest :
```

### Security > 802.1X Authentication > Authenticated Hosts

_classic page, menu id 2630_

```text
## Authenticated Hosts
<Authenticated Sessions>
Authenticated Host Table
TABLE columns:  // User Name | Port | Session Time (DD:HH:MM:SS) | Authentication Method | Authentication Server | MAC Address | VLAN ID
  (1 rows; row: )
```

### Security > 802.1X Authentication > Locked Clients

_classic page, menu id 5028_

```text
## Locked Clients
Locked Client Table
<~Unlock(icon)>
[~☐] Interface MAC Address Remaining Time(Sec)
0 results found.
```

### Security > 802.1X Authentication > Web Authentication Customization

_classic page, menu id 5020_

```text
## Web Authentication Customization
<Add(icon)>
<Delete(icon)>
<Edit Login Page>
<Edit Success Page>
<Set Default Display Language>
TABLE columns: Select | Language | Default Display Language
  (1 rows; row: (o))
--- DIALOG via Add ---
  Language : [select: English (EN)|Español (ES)|Português (PT)|Français (FR)|Deutsch (DE)|Italiano (IT)|中文(简体) (ZH)|日本語 (JA)]
  Set as Default Display Language : [☐]
  <Apply>
  <Close>
```

### Security > 802.1X Authentication > Authenticated Sessions

_classic page, menu id 9100_

```text
## Authenticated Sessions
<Authenticated Hosts>
Authenticated Sessions Table
<~Details - No entry selected.>
Filter :
Unit equals to [select: 1|2] AND
Interface [~select: ]
<Go>
TABLE columns:  | Entry | Port | User Name | Mac Address | Status | Authentication Method | Common Session ID
  (3 rows; row: )
```

### Security > Denial of Service Prevention > Security Suite Settings

_classic page, menu id 1590_

```text
## Security Suite Settings
<Apply>
<Cancel>
CPU Protection Mechanism : Enabled
CPU Utilization : Details
TCP SYN Protection : Edit
DoS Prevention :
(o) Disable
(o) System-Level Prevention
(o) System-Level and Interface-Level Prevention
## Denial of Service Protection
Stacheldraht Distribution :
[~☐] Enable
Invasor Trojan :
[~☐] Enable
Back Orifice Trojan :
[~☐] Enable
Martian Addresses : Edit
SYN Filtering : Edit
SYN Rate Protection : Edit
ICMP Filtering : Edit
IP Fragmented : Edit
```

### Security > Denial of Service Prevention > SYN Protection

_classic page, menu id 4540_

```text
## SYN Protection
<Apply>
<Cancel>
Block SYN-FIN Packets :
[☐] Enable
SYN Protection Mode :
(o) Disable
(o) Report
(o) Block and Report
SYN Protection Threshold :
[text max3]
PPS (Range: 20 - 200, Default: 80)
SYN Protection Period :
[text max3]
sec (Range: 10 - 600, Default: 60)
SYN Protection Interface Table
TABLE columns:
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Interface | Current Status | Last Attack
  (27 rows; row: [☐])
```

### Security > Denial of Service Prevention > Martian Addresses

_classic page, menu id 1600_

```text
## Martian Addresses
<Apply>
<Cancel>
Reserved Martian Addresses :
[☐] Include
Martian Address Table
<Add(icon)>
<~Delete(icon)>
[~☐] IP Address Mask
0 results found.
--- DIALOG via Add ---
  IP Version : Version 4
  IP Address :
  (o)
  From Reserved List [~select: <ipv4>/8|<ipv4>/16|<ipv4>/12|<ipv4>/24|<ipv4>/16|<ipv4>/15]
  (o) New IP Address [text max15]
  Mask :
  (o) Network Mask [text max15]
  (o) Prefix Length [~text max2]
  (Range: 0 - 32)
  <Apply>
  <Close>
```

### Security > Denial of Service Prevention > SYN Filtering

_classic page, menu id 3020_

```text
## SYN Filtering
SYN Filtering Table
<Add(icon)>
<~Del(icon)>
[~☐] Interface IP Address Mask TCP Port
0 results found.
--- DIALOG via Add ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  IPv4 Address :
  (o) User Defined [text max15]
  (o) All addresses
  Network Mask :
  (o) Mask [text max15]
  (o) Prefix length [~text max2]
  (Range: 0 - 32)
  TCP Port :
  (o) Known ports [~select: HTTP|FTP-Control|FTP-Data|SSH|Telnet|SMTP]
  (o) User Defined [text max5]
  (Range: 1 - 65535)
  (o) All ports
  <Apply>
  <Close>
```

### Security > Denial of Service Prevention > SYN Rate Protection

_classic page, menu id 3030_

```text
## SYN Rate Protection
SYN Rate Protection Table
<Add(icon)>
<~Del(icon)>
[~☐] Interface IP Address Mask SYN Rate Limit (PPS)
0 results found.
--- DIALOG via Add ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  IP Address :
  (o)
  User Defined [text max15]
  (o) All addresses
  Network Mask :
  (o)
  Mask [text max15]
  (o)
  Prefix length [~text max2]
  (Range: 0 - 32)
  SYN Rate Limit :
  [text max4]
  PPS (Range: 199 - 1000)
  <Apply>
  <Close>
```

### Security > Denial of Service Prevention > ICMP Filtering

_classic page, menu id 3040_

```text
## ICMP Filtering
ICMP Filtering Table
<Add(icon)>
<~Del(icon)>
[~☐] Interface IPv4 Address Mask
0 results found.
--- DIALOG via Add ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  IP Address :
  (o) User Defined [text max15]
  (o) All addresses
  Network Mask :
  (o) Mask [text max15]
  (o) Prefix length [~text max2]
  (Range: 0 - 32)
  <Apply>
  <Close>
```

### Security > Denial of Service Prevention > IP Fragments Filtering

_classic page, menu id 3050_

```text
## IP Fragments Filtering
IP Fragments Filtering Table
<Add(icon)>
<~Del(icon)>
[~☐] Interface IPv4 Address Mask
0 results found.
--- DIALOG via Add ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  IP Address :
  (o) User Defined
  [text max15]
  (o) All addresses
  Network Mask :
  (o)
  Mask [text max15]
  (o)
  Prefix length [~text max2]
  (Range: 0 - 32)
  <Apply>
  <Close>
```

### Security > IP Source Guard > Properties

_classic page, menu id 2690_

```text
## Properties
<Apply>
<Cancel>
DHCP Snooping must be enabled for IP Source Guard to operate. DHCP Snooping is currently Disabled.
IP Source Guard Status :
[☐] Enable
```

### Security > IP Source Guard > Interface Settings

_classic page, menu id 2700_

```text
## Interface Settings
DHCP Snooping must be enabled for IP Source Guard to operate. IP Source Guard operates only on DHCP Snooping untrusted interfaces .
Interface Settings Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Interface | IP Source Guard | DHCP Snooping Trusted Interface |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  IP Source Guard :
  [☐] Enable
  <Apply>
  <Close>
```

### Security > IP Source Guard > Binding Database

_classic page, menu id 2710_

```text
## Binding Database
<Apply>
<Retry Now>
Supported IP Format : Version 4
TCAM Resources Consumed :
Insert Inactive :
(o) Retry Frequency [text max3]
sec (Range: 10 - 600, Default: 60)
(o) Never
Binding Database Table (DHCP Snooping Binding Database Table)
TABLE columns:
Filter :
[☐] VLAN ID equals to [~text max4]
(Range: 1 - 4094)
[☐] MAC Address equals to [~text max17]
[☐] IP Address equals to [~text max17]
[☐] Interface equals to
(~o) Unit [~select: 1|2] Port [~select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (~o) LAG [~select: 1|2|3|4|5|6|7|8]
<~No filter defined.>
<~No active filter.>
TABLE columns: VLAN ID | MAC Address | IP Address | Interface | Status | Type | Reason
  (1 rows; row: )
```

### Security > ARP Inspection > Properties

_classic page, menu id 3950_

```text
## Properties
<Apply>
<Cancel>
ARP Inspection also uses the DHCP Snooping Binding database if it is available.
ARP Inspection Status :
[☐] Enable
ARP Packet Validation :
[☐] Enable
Log Buffer Interval :
(o) Retry Frequency [text max5]
sec (Range: 0 - 86400, Default: 5)
(o) Never
```

### Security > ARP Inspection > Interface Settings

_classic page, menu id 3960_

```text
## Interface Settings
Interface Settings Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Interface | Trusted Interface |
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Trusted Interface :
  (o) Yes
  (o) No
  <Apply>
  <Close>
```

### Security > ARP Inspection > ARP Access Control

_classic page, menu id 3970_

```text
## ARP Access Control
<ARP Access Control Rules>
ARP Access Control Table
<Add(icon)>
<~Del(icon)>
[~☐] ARP Access Control Name
0 results found.
--- DIALOG via Add ---
  ARP Access Control Name : [text max32]
  IP Address : [text max15]
  MAC Address : [text max17]
  <Apply>
  <Close>
```

### Security > ARP Inspection > ARP Access Control Rules

_classic page, menu id 3980_

```text
## ARP Access Control Rules
<ARP Access Control>
ARP Access Control Rule Table
<~AddRule(icon)>
<~DelRule(icon)>
[~☐] ARP Access Control Name IP Address MAC Address
0 results found.
```

### Security > ARP Inspection > VLAN Settings

_classic page, menu id 3990_

```text
## VLAN Settings
<Apply>
<Cancel>
Available VLANs : Enabled VLANs :
[select: (multi)]
[select: (multi)]
VLAN Settings Table
<AddRecord(icon)>
<~Delete(icon)>
[~☐] VLAN ARP Access Control Name
0 results found.
```

### Security > IPv6 First Hop Security > FHS Settings

_classic page, menu id 5110_

```text
## FHS Settings
<Apply>
<Cancel>
<Attach Policy to VLAN>
<Attach Policy to Interface>
FHS VLAN List :
[text]
(VLAN Range; Example: 1,3,5-10)
Packet Drop Logging :
[☐] Enable
FHS Policy Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] Policy Name Policy Type Packet Drop Logging
[☐] port_default Default
[☐] vlan_default Default
--- DIALOG via Add ---
  Policy Name :
  [text max32]
  (0/32 characters used)
  Packet Drop Logging :
  (o) Inherited
  (o) Enable
  (o) Disable
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > RA Guard Settings

_classic page, menu id 5090_

```text
## RA Guard Settings
<Apply>
<Cancel>
<Attach Policy to VLAN>
<Attach Policy to Interface>
RA Guard VLAN List :
[text]
(VLAN Range; Example: 1,3,5-10)
Device Role : Host
Minimal Hop Limit :
(o) No Limit
(o)
User Defined
[~text max3]
(Range: 1 - 255)
Maximal Hop Limit :
(o) No Limit
(o)
User Defined
[~text max3]
(Range: 1 - 255)
Managed Configuration Flag :
(o) No Verification
(o) On
(o) Off
Other Configuration Flag :
(o) No Verification
(o) On
(o) Off
Minimal Router Preference :
(o) No Verification
(o) Low
(o) Medium
(o) High
Maximal Router Preference :
(o) No Verification
(o) Low
(o) Medium
(o) High
RA Guard Policy Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] Policy Name Policy Type Device Role Managed Configuration Flag Other Configuration Flag RA Address List RA Prefix List Minimal Hop Limit Maximal Hop Limit Minimal Router Preference Maximal Router Preference
[☐] port_default Default
[☐] vlan_default Default
--- DIALOG via Add ---
  Policy Name :
  [text max32]
  (0/32 characters used)
  Device Role :
  (o) Inherited
  (o) Host
  (o) Router
  Managed Configuration Flag :
  (o) Inherited
  (o) No Verification
  (o) On
  (o) Off
  Other Configuration Flag :
  (o) Inherited
  (o) No Verification
  (o) On
  (o) Off
  RA Address List :
  (o) Inherited
  (o) No Verification
  (~o)
  Match List [~select: ]
  RA Prefix List :
  (o) Inherited
  (o) No Verification
  (~o)
  Match List [~select: ]
  Minimal Hop Limit :
  (o) Inherited
  (o) No Limit
  (o)
  User Defined
  [~text max3]
  (Range: 1 - 255)
  Maximal Hop Limit :
  (o) Inherited
  (o) No Limit
  (o)
  User Defined
  [~text max3]
  (Range: 1 - 255)
  Minimal Router Preference :
  (o) Inherited
  (o) No Verification
  (o) Low
  (o) Medium
  (o) High
  Maximal Router Preference :
  (o) Inherited
  (o) No Verification
  (o) Low
  (o) Medium
  (o) High
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > DHCPv6 Guard Settings

_classic page, menu id 5120_

```text
## DHCPv6 Guard Settings
<Apply>
<Cancel>
<Attach Policy to VLAN>
<Attach Policy to Interface>
DHCPv6 Guard VLAN List :
[text]
(VLAN Range; Example: 1,3,5-10)
Device Role : Client
Minimal Preference :
(o) No Verification
(o)
User Defined
[~text max3]
(Range: 0 - 255)
Maximal Preference :
(o) No Verification
(o)
User Defined
[~text max3]
(Range: 0 - 255)
DHCPv6 Guard Policy Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] Policy Name Policy Type Device Role Match Reply Prefixes Match Server Address Minimal Preference Maximal Preference
[☐] port_default Default
[☐] vlan_default Default
--- DIALOG via Add ---
  Policy Name :
  [text max32]
  (0/32 characters used)
  Device Role :
  (o) Inherited
  (o) Client
  (o) Server
  Match Reply Prefixes :
  (o) Inherited
  (o) No Verification
  (~o)
  Match List
  [~select: ]
  Match Server Address :
  (o) Inherited
  (o) No Verification
  (~o)
  Match List
  [~select: ]
  Minimal Preference :
  (o) Inherited
  (o) No Verification
  (o)
  User Defined
  [~text max3]
  (Range: 0 - 255)
  Maximal Preference :
  (o) Inherited
  (o) No Verification
  (o)
  User Defined
  [~text max3]
  (Range: 0 - 255)
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > ND Inspection Settings

_classic page, menu id 5130_

```text
## ND Inspection Settings
<Apply>
<Cancel>
<Attach Policy to VLAN>
<Attach Policy to Interface>
ND Inspection VLAN List :
[text]
(VLAN Range; Example: 1,3,5-10)
Device Role : Host
Drop Unsecure :
[☐] Enable
Minimal Security Level :
(o) No Verification
(o)
User Defined
[~text max1]
(Range: 0 - 7, Default: 0)
Validate Source MAC :
[☐] Enable
ND Inspection Policy Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] Policy Name Policy Type Device Role Drop Unsecure Minimal Security Level Validate Source MAC
[☐] port_default Default
[☐] vlan_default Default
--- DIALOG via Add ---
  Policy Name :
  [text max32]
  (0/32 characters used)
  Device Role :
  (o) Inherited
  (o) Host
  (o) Router
  Drop Unsecure :
  (o) Inherited
  (o) Enable
  (o) Disable
  Minimal Security Level :
  (o) Inherited
  (o) No Verification
  (o)
  User Defined
  [~text max1]
  (Range: 0 - 7, Default: 0)
  Validate Source MAC :
  (o) Inherited
  (o) Enable
  (o) Disable
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > Neighbor Binding Settings

_classic page, menu id 5140_

```text
## Neighbor Binding Settings
<Apply>
<Cancel>
<Attach Policy to VLAN>
<Attach Policy to Interface>
Neighbor Binding VLAN List :
[text]
(VLAN Range; Example: 1,3,5-10)
Device Role : Perimeter
Neighbor Binding Lifetime :
[text max2]
min (Range: 1 - 60, Default: 5)
Neighbor Binding Logging :
[☐] Enable
Address Prefix Validation :
[☐] Enable
## Global Address Binding Configuration
Binding from NDP Messages :
(o) Any
(o) Stateless
(o) Disable
Binding from DHCPv6 Messages :
[☐] Enable
## Neighbor Binding Entry Limits
Entries per VLAN :
(o) No Limit
(o)
User Defined
[~text max5]
(Range: 0 - 65535)
Entries per Interface :
(o) No Limit
(o)
User Defined
[~text max5]
(Range: 0 - 65535)
Entries per MAC Address :
(o) No Limit
(o)
User Defined
[~text max5]
(Range: 0 - 65535)
Neighbor Binding Policy Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] Policy Name Policy Type Device Role Neighbor Binding
Logging Address Prefix
Validation
Global Address Binding Configuration
Neighbor Binding Entry Limits
TABLE columns: Binding from NDP | Binding from DHCPv6 | Per VLAN | Per Interface | Per MAC Address
  (2 rows; row: [☐])
--- DIALOG via Add ---
  Policy Name :
  [text max32]
  (0/32 characters used)
  Device Role :
  (o) Inherited
  (o) Perimeter
  (o) Internal
  Neighbor Binding Logging :
  (o) Inherited
  (o) Enable
  (o) Disable
  Address Prefix Validation :
  (o) Inherited
  (o) Enable
  (o) Disable
  ## Global Address Binding Configuration
  Inherit Address Binding Settings :
  [☐] Enable
  Binding from NDP Messages :
  (~o) Any
  (~o) Stateless
  (~o) Disable
  Binding from DHCPv6 Messages :
  [~☐] Enable
  ## Neighbor Binding Entry Limits
  Entries per VLAN :
  (o) Inherited
  (o) No Limit
  (o)
  User Defined
  [~text max5]
  (Range: 0 - 65535)
  Entries per Interface :
  (o) Inherited
  (o) No Limit
  (o)
  User Defined
  [~text max5]
  (Range: 0 - 65535)
  Entries per MAC Address :
  (o) Inherited
  (o) No Limit
  (o)
  User Defined
  [~text max5]
  (Range: 0 - 65535)
  <Apply>
  <Close>
--- DIALOG via Edit ---
  Policy Name : [select: port_default|vlan_default]
  Device Role :
  (o) Inherited
  (o) Perimeter
  (o) Internal
  Neighbor Binding Logging :
  (o) Inherited
  (o) Enable
  (o) Disable
  Address Prefix Validation :
  (o) Inherited
  (o) Enable
  (o) Disable
  ## Global Address Binding Configuration
  Inherit Address Binding Settings :
  [☐] Enable
  Binding from NDP Messages :
  (~o) Any
  (~o) Stateless
  (~o) Disable
  Binding from DHCPv6 Messages :
  [~☐] Enable
  ## Neighbor Binding Entry Limits
  Entries per VLAN :
  (o) Inherited
  (o) No Limit
  (o)
  User Defined
  [~text max5]
  (Range: 0 - 65535)
  Entries per Interface :
  (o) Inherited
  (o) No Limit
  (o)
  User Defined
  [~text max5]
  (Range: 0 - 65535)
  Entries per MAC Address :
  (o) Inherited
  (o) No Limit
  (o)
  User Defined
  [~text max5]
  (Range: 0 - 65535)
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > IPv6 Source Guard Settings

_classic page, menu id 5340_

```text
## IPv6 Source Guard Settings
<Apply>
<Cancel>
<Attach Policy to Interface>
IPv6 Source Guard VLAN List :
[text]
(VLAN Range; Example: 1,3,5-10)
Port Trust : Untrusted
IPv6 Source Guard Policy Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[☐] Policy Name Policy Type Port Trust
[☐] port_default Default
--- DIALOG via Add ---
  Policy Name :
  [text max32]
  (0/32 characters used)
  Port Trust :
  (o) Inherited
  (o) Trusted
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > Policy Attachment (VLAN)

_classic page, menu id 5150_

```text
## Policy Attachment (VLAN)
FHS Policy Binding Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter :
[☐] Policy Type equals to [~select: FHS|RA Guard|DHCPv6 Guard|ND Inspection|Neighbor Binding]
<~No filter defined.>
<~No active filter.>
[~☐] Policy Type Policy Name VLAN List
0 results found.
--- DIALOG via Add ---
  Policy Type :
  (~o) FHS
  (~o) RA Guard
  (~o) DHCPv6 Guard
  (~o) ND Inspection
  (~o) Neighbor Binding
  Policy Name : [~select: ]
  VLAN List :
  [text]
  (VLAN Range; Example: 1,3,5-10)
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > Policy Attachment (Port)

_classic page, menu id 5100_

```text
## Policy Attachment (Port)
FHS Policy Binding Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter :
[☐] Policy Type equals to [~select: FHS|RA Guard|DHCPv6 Guard|ND Inspection|Neighbor Binding|IPv6 Source Guard]
<~No filter defined.>
<~No active filter.>
[~☐] Interface Policy Type Policy Name VLAN List
0 results found.
--- DIALOG via Add ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Policy Type :
  (~o) FHS
  (~o) RA Guard
  (~o) DHCPv6 Guard
  (~o) ND Inspection
  (~o) Neighbor Binding
  (~o) IPv6 Source Guard
  Policy Name : [~select: ]
  VLAN List :
  (o) All VLANs
  (o)
  User Defined
  [~text]
  (VLAN Range; Example: 1,3,5-10)
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > Neighbor Binding Table

_classic page, menu id 5170_

```text
## Neighbor Binding Table
<Apply>
<Cancel>
Clear Table :
(o) None
(o) Static Only
(o) Dynamic Only
(o) All Dynamic & Static
IPv6 Neighbor Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter :
[☐] VLAN ID equals to [~text max4]
(Range: 1 - 4094)
[☐] Interface Name equals to
(~o) Unit [~select: 1|2] Port [~select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (~o) LAG [~select: 1|2|3|4|5|6|7|8]
[☐] MAC Address equals to [~text max17]
<~No filter defined.>
<~No active filter.>
[~☐] VLAN ID IPv6 Address Interface Name MAC Address Origin State Expiry Time (Sec.) TCAM Overflow
0 results found.
--- DIALOG via Add ---
  VLAN ID : [select: VLAN 1|VLAN 10|VLAN 11|VLAN 998]
  IPv6 Address : [text max45]
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  MAC Address : [text max17]
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > Neighbor Prefix Table

_classic page, menu id 5350_

```text
## Neighbor Prefix Table
<Apply>
<Cancel>
Clear Table :
(o) None
(o) Static Only
(o) Dynamic Only
(o) All Dynamic & Static
IPv6 Neighbor Prefix Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter : [☐] VLAN ID equals to [~text max4]
(Range: 1 - 4094)
<~No filter defined.>
<~No active filter.>
[~☐] VLAN ID IPv6 Prefix Prefix Length Origin Autoconfig Expiry Time (Sec.)
0 results found.
--- DIALOG via Add ---
  VLAN ID :
  [select: 1|10|11|998]
  IPv6 Prefix :
  [text max45]
  Prefix Length :
  [text max3]
  (Range: 0 - 128)
  Autoconfig :
  [☐] Enable
  <Apply>
  <Close>
```

### Security > IPv6 First Hop Security > FHS Status

_classic page, menu id 5180_

```text
## FHS Status
Filter :
Interface Type equals to [select: Port of Unit 1|Port of Unit 2|LAG] AND Interface Name equals to [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] AND VLAN ID equals to [select: 1|10|11|998]
<Go>
## FHS Status
FHS State on Current VLAN : Disabled
Packet Drop Logging : Disabled (From default configuration)
## RA Guard Status
RA Guard State on Current VLAN : Disabled
Device Role : Host (From default configuration)
Managed Configuration Flag : No Verification (From default configuration)
Other Configuration Flag : No Verification (From default configuration)
RA Address List : No Verification (From default configuration)
RA Prefix List : No Verification (From default configuration)
Miminal Hop Limit : No Verification (From default configuration)
Maximal Hop Limit : No Verification (From default configuration)
Minimal Router Preference : No Verification (From default configuration)
Maximal Router Preference : No Verification (From default configuration)
## DHCPv6 Guard Status
DHCPv6 Guard State on Current VLAN : Disabled
Device Role : Client (From default configuration)
Match Reply Prefixes : No Verification (From default configuration)
Match Server Address : No Verification (From default configuration)
Minimal Preference : No Verification (From default configuration)
Maximal Preference : No Verification (From default configuration)
## ND Inspection Status
ND Inspection State on Current VLAN : Disabled
Device Role : Host (From default configuration)
Drop Unsecure : Disabled (From default configuration)
Minimal Security Level : No Verification (From default configuration)
Validate Source MAC : Disabled (From default configuration)
## Neighbor Binding Status
Neighbor Binding State on Current VLAN : Disabled
Device Role : Perimeter (From default configuration)
Logging Binding : Disabled (From default configuration)
Address Prefix Validation : Disabled (From default configuration)
Global Address Configuration : Any NDP (From default configuration)
Max Entries per VLAN : Unlimited (From default configuration)
Max Entries per Interface : Unlimited (From default configuration)
Max Entries per MAC Address : Unlimited (From default configuration)
## IPv6 Source Guard Status
IPv6 Source Guard State on Current VLAN : Disabled
Port Trust : Untrusted (From default configuration)
```

### Security > IPv6 First Hop Security > FHS Statistics

_classic page, menu id 5160_

```text
## FHS Statistics
<Clear Interface Counters>
<Clear All Interfaces Counters>
<Clear Global Counters>
<Refresh>
Refresh Rate :
(o) No Refresh
(o) 15 sec
(o) 30 sec
(o) 60 sec
## Global Overflow Counters
Neighbor Binding Table : 0
Neighbor Prefix Table : 0
TCAM : 0
## Interface Statistics
Interface :
(o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
## NDP Messages
## Received
RA : 0
REDIR : 0
NS : 0
NA : 0
RS : 0
## Dropped
RA : 0
REDIR : 0
NS : 0
NA : 0
RS : 0
## DHCPv6 Messages
## Received
ADV : 0
REP : 0
REC : 0
REL-REP : 0
LEAS-REP : 0
RLS : 0
DEC : 0
## Dropped
ADV : 0
REP : 0
REC : 0
REL-REP : 0
LEAS-REP : 0
RLS : 0
DEC : 0
FHS Dropped Message Table
TABLE columns:  // Feature | Count | Reason
  (1 rows; row: )
```

### Security > Certificate Settings > CA Certificate Settings

_classic page, menu id 7640_

```text
## CA Certificate Settings
CA Certificate Table
<Add(icon)>
<~Only a single entry can be processed at a time.>
<~Del(icon)>
[☐] Type equals to [~select: signer|Static|Dynamic]
[☐] Owner equals to [~text max160]
[☐] CA Type equals to [~select: Intermediate|Root|N/A]
<~No filter defined.>
<~No active filter.>
[☐] Certificate Name Type CA Type Owner Valid From Valid To Status
[☐] signer signer N/A signer 2147-Sep-30 17:58:11 2169-Dec-25 21:28:02 Valid
[☐] CiscoCoreEmbedded_6 Dynamic Root pnp 2152-Sep-15 20:26:44 2235-Sep-16 20:26:44 Valid
[☐] CiscoCoreEmbedded_7 Dynamic Root pnp 2152-Jul-28 23:28:16 2172-Jul-28 23:28:16 Valid
[☐] CiscoCoreEmbedded_8 Dynamic Root pnp 2149-May-11 07:44:00 2235-Oct-15 15:52:23 Valid
[☐] CiscoCoreEmbedded_9 Dynamic Root pnp 2154-Sep-26 14:27:56 2186-Sep-26 14:27:56 Valid
[☐] CiscoCoreEmbedded_10 Dynamic Root pnp 2154-May-24 16:20:11 2184-May-24 16:20:11 Valid
[☐] CiscoCoreEmbedded_11 Dynamic Root pnp 2159-Sep-29 18:37:53 2235-Sep-30 18:37:53 Valid
[☐] CiscoCoreEmbedded_12 Dynamic Root pnp 2156-Oct-10 23:28:16 2176-Oct-24 15:28:16 Valid
[☐] CiscoCoreEmbedded_13 Dynamic Root pnp 2152-Jul-28 23:28:16 2172-Jul-28 23:28:16 Valid
[☐] CiscoCoreEmbedded_14 Dynamic Root pnp 2151-Jul-01 23:28:16 2176-Jul-01 23:28:16 Valid
[☐] CiscoCoreEmbedded_15 Dynamic Root pnp 2148-Dec-19 12:28:34 2173-Dec-19 12:28:34 Valid
[☐] CiscoCoreEmbedded_16 Dynamic Root pnp 2161-Aug-21 17:25:41 2235-Aug-22 17:25:41 Valid
[☐] CiscoCoreEmbedded_17 Dynamic Root pnp 2151-Jul-01 23:28:16 2174-Feb-22 23:28:16 Valid
[☐] CiscoCoreEmbedded_18 Dynamic Root pnp 2146-Dec-02 08:06:19 2176-Dec-02 08:06:19 Valid
[☐] CiscoCoreEmbedded_19 Dynamic Root pnp 2151-Jul-01 23:28:16 2176-Jul-01 23:28:16 Valid
[☐] CiscoCoreEmbedded_20 Dynamic Root pnp 2149-Jul-06 19:17:03 2174-Jul-06 19:17:03 Valid
[☐] CiscoCoreEmbedded_21 Dynamic Root pnp 2155-May-19 17:24:03 2186-May-19 17:24:03 Valid
[☐] CiscoCoreEmbedded_22 Dynamic Root pnp 2146-Mar-09 23:28:16 2174-Feb-24 23:28:15 Valid
[☐] CiscoCoreEmbedded_23 Dynamic Root pnp 2150-Aug-15 21:15:12 2170-Aug-15 21:15:12 Valid
[☐] CiscoCoreDownloaded_0 Dynamic Root pnp 2149-Sep-07 11:28:16 2174-Feb-21 11:28:16 Valid
[☐] CiscoCoreDownloaded_1 Dynamic Root pnp 2148-Dec-19 23:28:16 2174-Feb-25 02:42:23 Valid
[☐] CiscoCoreDownloaded_2 Dynamic Root pnp 2150-Feb-22 17:21:48 2170-Feb-22 17:21:48 Valid
[☐] CiscoCoreDownloaded_3 Dynamic Root pnp 2142-Dec-16 23:28:16 2167-Dec-16 23:28:16 Valid
[☐] CiscoCoreDownloaded_4 Dynamic Root pnp 2153-Jul-02 18:47:45 2235-Jul-03 18:47:45 Valid
[☐] CiscoCoreDownloaded_5 Dynamic Root pnp 2149-Sep-07 11:28:16 2174-Feb-21 11:28:16 Valid
[☐] CiscoCoreDownloaded_6 Dynamic Root pnp 2152-Jul-28 23:28:16 2172-Jul-28 23:28:16 Valid
[☐] CiscoCoreDownloaded_7 Dynamic Root pnp 2160-Jan-05 16:40:06 2236-Jan-06 16:40:06 Valid
[☐] CiscoCoreDownloaded_8 Dynamic Root pnp 2152-Sep-15 20:26:44 2235-Sep-16 20:26:44 Valid
[☐] CiscoCoreDownloaded_9 Dynamic Root pnp 2157-Feb-20 23:28:16 2182-Feb-20 23:28:15 Valid
[☐] CiscoCoreDownloaded_10 Dynamic Root pnp 2152-Jul-28 23:28:16 2172-Jul-28 23:28:16 Valid
[☐] CiscoCoreDownloaded_11 Dynamic Root pnp 2149-May-11 07:44:00 2235-Oct-15 15:52:23 Valid
[☐] CiscoCoreDownloaded_12 Dynamic Root pnp 2154-May-24 16:20:11 2184-May-24 16:20:11 Valid
[☐] CiscoCoreDownloaded_13 Dynamic Root pnp 2154-Sep-26 14:27:56 2186-Sep-26 14:27:56 Valid
[☐] CiscoCoreDownloaded_14 Dynamic Root pnp 2149-Sep-07 11:28:16 2174-Feb-21 11:28:16 Valid
[☐] CiscoCoreDownloaded_15 Dynamic Root pnp 2159-Sep-29 18:37:53 2235-Sep-30 18:37:53 Valid
[☐] CiscoCoreDownloaded_16 Dynamic Root pnp 2156-Oct-10 23:28:16 2176-Oct-24 15:28:16 Valid
[☐] CiscoCoreDownloaded_17 Dynamic Root pnp 2152-Jul-28 23:28:16 2172-Jul-28 23:28:16 Valid
[☐] CiscoCoreDownloaded_18 Dynamic Root pnp 2151-Jul-01 23:28:16 2176-Jul-01 23:28:16 Valid
[☐] CiscoCoreDownloaded_19 Dynamic Root pnp 2161-Jun-07 19:35:57 2235-Jun-08 19:35:57 Valid
[☐] CiscoCoreDownloaded_20 Dynamic Root pnp 2148-Dec-19 12:28:34 2173-Dec-19 12:28:34 Valid
[☐] CiscoCoreDownloaded_21 Dynamic Root pnp 2161-Aug-21 17:25:41 2235-Aug-22 17:25:41 Valid
[☐] CiscoCoreDownloaded_22 Dynamic Root pnp 2151-Jul-01 23:28:16 2174-Feb-22 23:28:16 Valid
[☐] CiscoCoreDownloaded_23 Dynamic Root pnp 2146-Dec-02 08:06:19 2176-Dec-02 08:06:19 Valid
[☐] CiscoCoreDownloaded_24 Dynamic Root pnp 2151-Jul-01 23:28:16 2176-Jul-01 23:28:16 Valid
[☐] CiscoCoreDownloaded_25 Dynamic Root pnp 2149-Jul-06 19:17:03 2174-Jul-06 19:17:03 Valid
[☐] CiscoCoreDownloaded_26 Dynamic Root pnp 2155-May-19 17:24:03 2186-May-19 17:24:03 Valid
[☐] CiscoCoreDownloaded_27 Dynamic Root pnp 2146-Mar-09 23:28:16 2174-Feb-24 23:28:15 Valid
[☐] CiscoCoreDownloaded_28 Dynamic Root pnp 2150-Aug-15 21:15:12 2170-Aug-15 21:15:12 Valid
[☐] CiscoCoreDownloaded_29 Dynamic Root pnp 2142-Dec-31 17:55:16 2167-Dec-31 17:51:49 Valid
[☐] CiscoCoreDownloaded_30 Dynamic Root pnp 2152-Jul-28 23:28:16 2172-Jul-28 23:28:16 Valid
[select: 10|20|30|50] per page Showing 1-50 of 62
--- DIALOG via Add ---
  When entering the certificate, it must contain the “BEGIN” and “END” markers.
  Certificate Name :
  [text max160]
  (0/160 characters used)
  CA Type :
  (o) Root
  (o) Intermediate
  Certificate :
  [textarea]
  <Apply>
  <Close>
```

### Security > Certificate Settings > CA Certificate Revocation List

_classic page, menu id 7650_

```text
## CA Certificate Revocation List
Revoked CA Certificate Table
<Add(icon)>
<~Delete(icon)>
[~☐] Issuer Serial Number
0 results found.
--- DIALOG via Add ---
  Issuer :
  [text max160]
  (0/160 characters used)
  Serial Number :
  [text max40]
  (2-40 hexadecimal characters)
  <Apply>
  <Close>
```


## Access Control

### Access Control > MAC-Based ACL

_classic page, menu id 2760_

```text
## MAC-Based ACL
<MAC-Based ACE Table>
MAC-Based ACL Table
<Add(icon)>
<~Del(icon)>
[~☐] ACL Name Originators
0 results found.
--- DIALOG via Add ---
  ACL Name : [text max32]
  (0/32 characters used)
  <Apply>
  <Close>
```

### Access Control > MAC-Based ACE

_classic page, menu id 3070_

```text
## MAC-Based ACE
<MAC-Based ACL Table>
MAC-Based ACE Table
<~AddRule(icon)>
<~Edit(icon)>
<~DelRule(icon)>
Filter : ACL Name equals to
[~select: ]
<~No MAC-Based ACLs exist.>
[~☐] Priority Action Logging
Time Range
Destination
Source
VLAN ID 802.1p 802.1p Mask Ethertype
TABLE columns: Name | State | MAC Address | Wildcard Mask | MAC Address | Wildcard Mask
  (1 rows; row: )
```

### Access Control > IPv4-Based ACL

_classic page, menu id 2770_

```text
## IPv4-Based ACL
<IPv4-Based ACE Table>
IPv4-Based ACL Table
<Add(icon)>
<~Del(icon)>
[~☐] ACL Name Originators
0 results found.
--- DIALOG via Add ---
  ACL Name : [text max32]
  (0/32 characters used)
  <Apply>
  <Close>
```

### Access Control > IPv4-Based ACE

_classic page, menu id 3060_

```text
## IPv4-Based ACE
<IPv4-Based ACL Table>
IPv4-Based ACE Table
<~Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter : ACL Name equals to
[~select: ]
<~No IP-Based ACLs exist.>
[~☐] Priority Action Logging
Time Range
Protocol
Source IP Address
Destination IP Address
Source Port Destination Port Flag Set DSCP IP Precedence ICMP Type ICMP Code IGMP Type
TABLE columns: Name | State | IP Address | Wildcard Mask | IP Address | Wildcard Mask
  (1 rows; row: )
Flag Set presents the flag types in the following order: Urg, Ack, Psh, Rst, Syn, Fin. Set is represented as 1, unset as 0 and don't care as 'x'.
```

### Access Control > IPv6-Based ACL

_classic page, menu id 2780_

```text
## IPv6-Based ACL
<IPv6-Based ACE Table>
IPv6-Based ACL Table
<Add(icon)>
<~Del(icon)>
[~☐] ACL Name Originators
0 results found.
--- DIALOG via Add ---
  ACL Name : [text max32]
  (0/32 characters used)
  <Apply>
  <Close>
```

### Access Control > IPv6-Based ACE

_new-style page, menu id 3080_

```text
## IPv6-Based ACE
<IPv6-Based ACL Table>
IPv6-Based ACE Table
<~Add(icon)>
<~Edit(icon)>
<~Del(icon)>
Filter : ACL Name equals to
[~select: ]
<~No IP-Based ACLs exist.>
[~☐] Priority Action Logging
Time Range
Protocol
Source
Destination
Source Port Destination Port Flow Label Flag Set DSCP IP Precedence ICMP Type ICMP Code
TABLE columns: Name | State | IP Address | Prefix | IP Address | Prefix
  (1 rows; row: )
```

### Access Control > ACL Binding (VLAN)

_classic page, menu id 5190_

```text
## ACL Binding (VLAN)
ACL Binding Table
<~Copy(icon)>
<~Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] VLAN ID MAC ACL IPv4 ACL IPv6 ACL Default Action
0 results found.
```

### Access Control > ACL Binding (Port)

_classic page, menu id 2790_

```text
## ACL Binding (Port)
A port can be bound with either a policy or an ACL, but not both.
The default action is to discard (Deny Any) all the packets that do not meet the rules in an ACL. You can override the default
action of an ACL to forward those packets by configuring Permit Any on the desired ports.
ACL Binding Table
<~Copy(icon)>
<~Edit(icon)>
<~Delete(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
[☐] Entry No. Interface
Input ACL
Output ACL
TABLE columns: MAC ACL | IPv4 ACL | IPv6 ACL | Default Action | MAC ACL | IPv4 ACL | IPv6 ACL | Default Action
  (27 rows; row: [☐])
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  ## Input ACL
  [~☐] MAC-Based ACL :
  [~select: ]
  [~☐] IPv4-Based ACL :
  [~select: ]
  [~☐] IPv6-Based ACL :
  [~select: ]
  Default Action :
  (~o) Deny Any
  (~o) Permit Any
  ## Output ACL
  [~☐] MAC-Based ACL :
  [~select: ]
  [~☐] IPv4-Based ACL :
  [~select: ]
  [~☐] IPv6-Based ACL :
  [~select: ]
  Default Action :
  (~o) Deny Any
  (~o) Permit Any
  <Apply>
  <Close>
```

### Access Control > IPv4 per Interface ACL

_classic page, menu id 9200_

```text
## IPv4 per Interface ACL
<Authenticated Sessions Table>
IPv4 per interface ACL table
Filter :
Unit equals to [select: 1|2] AND
Interface [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
<Go>
TABLE columns: ACL Name | Priority | Action | Logging | Time Range | Protocol | Source | Destination | Source Port | Destination Port | Flag Set | DSCP | IP Precedence | ICMP Type | ICMP Code | IGMP Type // Name | State | IP Address | Prefix | IP Address | Prefix
  (3 rows; row: )
```


## Quality of Service

### Quality of Service > General > QoS Properties

_classic page, menu id 1130_

```text
## QoS Properties
<Apply>
<Cancel>
QoS Mode :
(o) Disable
(o) Basic
(o) Advanced
Interface CoS Configuration Table
<~Copy(icon)>
<~Edit(icon)>
<~No entry selected.>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
[☐] Entry No. Interface Default CoS
[☐] 1 GE1 0
[☐] 2 GE2 0
[☐] 3 GE3 0
[☐] 4 GE4 0
[☐] 5 GE5 0
[☐] 6 GE6 0
[☐] 7 GE7 0
[☐] 8 GE8 0
[☐] 9 GE9 0
[☐] 10 GE10 0
[☐] 11 GE11 0
[☐] 12 GE12 0
[☐] 13 GE13 0
[☐] 14 GE14 0
[☐] 15 GE15 0
[☐] 16 GE16 0
[☐] 17 TW17 0
[☐] 18 TW18 0
[☐] 19 TW19 0
[☐] 20 TW20 0
[☐] 21 TW21 0
[☐] 22 TW22 0
[☐] 23 TW23 0
[☐] 24 TW24 0
[☐] 25 XG3 0
[☐] 26 XG4 0
[select: 10|All] per page Showing 1-26 of 26
```

### Quality of Service > General > Queue

_classic page, menu id 1140_

```text
## Queue
<Apply>
<Cancel>
TABLE columns: Queue | Scheduling Method |  // Strict Priority | WRR | WRR Weight | % of WRR Bandwidth
  (8 rows; row: (o) (o) [~text])
Queue 1 has the lowest priority, queue 8 has the highest priority.
```

### Quality of Service > General > CoS/802.1p to Queue

_classic page, menu id 1150_

```text
## CoS/802.1p to Queue
<Apply>
<Cancel>
<Restore Defaults>
CoS/802.1p to Queue Table
TABLE columns: 802.1p | Output Queue |
  (8 rows; row: [select: 1|2|3|4|5|6|7|8])
Queue 1 has the lowest priority, queue 8 has the highest priority.
```

### Quality of Service > General > DSCP to Queue

_classic page, menu id 1160_

```text
## DSCP to Queue
<Apply>
<Cancel>
<Restore Defaults>
DSCP to Queue Table
TABLE columns: Ingress DSCP | Output Queue
  (16 rows; row: [select: 1|2|3|4|5|6|7|8])
TABLE columns: Ingress DSCP | Output Queue
  (16 rows; row: [select: 1|2|3|4|5|6|7|8])
TABLE columns: Ingress DSCP | Output Queue
  (16 rows; row: [select: 1|2|3|4|5|6|7|8])
TABLE columns: Ingress DSCP | Output Queue
  (16 rows; row: [select: 1|2|3|4|5|6|7|8])
Queue 1 has the lowest priority, queue 8 has the highest priority.
```

### Quality of Service > General > Bandwidth

_classic page, menu id 1870_

```text
## Bandwidth
Bandwidth Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns: Entry No. | Interface | Ingress Rate Limit | Egress Shaping Rates |  // Status | Rate Limit (KBits/sec) | % | CBS (Bytes) | Status | CIR (KBits/sec) | CBS (Bytes)
  (27 rows; row: (o))
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Ingress Rate Limit :
  [☐] Enable
  Ingress Rate Limit :
  [~text max8]
  KBits/sec (Range: 100 - 10000000, Default: 100)
  Ingress Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 3000 - 19173960, Default: 128000)
  Egress Shaping Rate :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max8]
  KBits/sec (Range: 64 - 10000000, Default: 64)
  Egress Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940, Default: 128000)
  <Apply>
  <Close>
```

### Quality of Service > General > Egress Shaping Per Queue

_classic page, menu id 3120_

```text
## Egress Shaping Per Queue
Egress Shaping Per Queue Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Interface | Queue 1 Egress Shaping | Queue 2 Egress Shaping | Queue 3 Egress Shaping | Queue 4 Egress Shaping | Queue 5 Egress Shaping | Queue 6 Egress Shaping | Queue 7 Egress Shaping | Queue 8 Egress Shaping |  // Status | CIR (Kbits/sec) | CBS (Bytes) | Status | CIR (Kbits/sec) | CBS (Bytes) | Status | CIR (Kbits/sec) | CBS (Bytes) | Status | CIR (Kbits/sec) | CBS (Bytes) | Status | CIR (Kbits/sec) | CBS (Bytes) | Status | CIR (Kbits/sec) | CBS (Bytes) | Status | CIR (Kbits/sec) | CBS (Bytes) | Status | CIR (Kbits/sec) | CBS (Bytes)
  (27 rows; row: (o) [~text])
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  Queue 1 :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max7]
  kbits/sec (Range: 64 - 1000000)
  Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940)
  Queue 2 :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max7]
  kbits/sec (Range: 64 - 1000000)
  Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940)
  Queue 3 :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max7]
  kbits/sec (Range: 64 - 1000000)
  Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940)
  Queue 4 :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max7]
  kbits/sec (Range: 64 - 1000000)
  Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940)
  Queue 5 :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max7]
  kbits/sec (Range: 64 - 1000000)
  Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940)
  Queue 6 :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max7]
  kbits/sec (Range: 64 - 1000000)
  Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940)
  Queue 7 :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max7]
  kbits/sec (Range: 64 - 1000000)
  Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940)
  Queue 8 :
  [☐] Enable
  Committed Information Rate (CIR) :
  [~text max7]
  kbits/sec (Range: 64 - 1000000)
  Committed Burst Size (CBS) :
  [~text max8]
  Bytes (Range: 4096 - 16670940)
  <Apply>
  <Close>
```

### Quality of Service > General > VLAN Ingress Rate Limit

_classic page, menu id 2830_

```text
## VLAN Ingress Rate Limit
VLAN Ingress Rate Limit Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] VLAN ID CIR CBS
0 results found.
--- DIALOG via Add ---
  VLAN ID : [select: 1|10|11|998]
  Committed Information Rate (CIR) :
  [text max8]
  kBits/sec (Range: 3 - 57982058, Default: 3)
  Committed Burst Size (CBS) :
  [text max8]
  Bytes (Range: 3000 - 19173960, Default: 3000)
  <Apply>
  <Close>
```

### Quality of Service > General > iSCSI

_classic page, menu id 3500_

```text
## iSCSI
<Apply>
<Cancel>
iSCSI Status :
[☐] Enable
## Quality of Service Settings
VPT Assignment :
(o) Unchanged
(o) Reassigned [~text max1]
(Range: 0 - 7)
DSCP Assignment :
(o) Unchanged
(o) Reassigned [~text max2]
(Range: 0 - 63)
Queue Assignment :
[text max1]
(Range: 1 - 8, Default: 7)
iSCSI Flow Table
<Add(icon)>
<~Del(icon)>
<Restore Default Flows>
[☐] TCP Port Target IP Address Flow Type
[☐] 860 Any Default
[☐] 3260 Any Default
--- DIALOG via Add ---
  TCP Port :
  [text max5]
  (Range: 1 - 65535)
  Target IP Address :
  (o) Any
  (o) User Defined [~text max15]
  <Apply>
  <Close>
```

### Quality of Service > General > TCP Congestion Avoidance

_classic page, menu id 2820_

```text
## TCP Congestion Avoidance
<Apply>
<Cancel>
TCP Congestion Avoidance :
[☐] Enable
```

### Quality of Service > QoS Basic Mode > Global Settings

_classic page, menu id 1120_

```text
## Global Settings
<DSCP Override Table>
<Apply>
<Cancel>
Trust Mode :
(o) CoS/802.1p
(o) DSCP
(o) CoS/802.1p-DSCP
Override Ingress DSCP :
[☐] Enable
```

### Quality of Service > QoS Basic Mode > Interface Settings

_classic page, menu id 3100_

```text
## Interface Settings
QoS Interface Setting Table
<~Copy(icon)>
<~Edit(icon)>
Filter : Interface Type equals to
[select: Port of Unit 1|Port of Unit 2|LAG]
<Go>
TABLE columns:  | Entry No. | Port | QoS State |
  (27 rows; row: (o) [~text])
--- DIALOG via Edit ---
  Interface :
  (o) Unit [select: 1|2] Port [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)] (o) LAG [~select: 1|2|3|4|5|6|7|8]
  QoS State :
  [☐] Enable
  <Apply>
  <Close>
```

### Quality of Service > QoS Advanced Mode > Global Settings

_classic page, menu id 3230_

```text
## Global Settings
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Advanced Mode > Out of Profile DSCP Mapping

_classic page, menu id 2840_

```text
## Out of Profile DSCP Mapping
<Apply>
<Cancel>
<Restore Defaults>
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Advanced Mode > Class Mapping

_classic page, menu id 2850_

```text
## Class Mapping
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Advanced Mode > Aggregate Policer

_classic page, menu id 2860_

```text
## Aggregate Policer
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Advanced Mode > Policy Table

_classic page, menu id 2870_

```text
## Policy Table
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Advanced Mode > Policy Class Maps

_classic page, menu id 3170_

```text
## Policy Class Maps
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Advanced Mode > Policy Binding

_classic page, menu id 2880_

```text
## Policy Binding
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Statistics > Single Policer Statistics

_classic page, menu id 2890_

```text
## Single Policer Statistics
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Statistics > Aggregate Policer Statistics

_classic page, menu id 2900_

```text
## Aggregate Policer Statistics
The device is currently not in CoS/QoS Advanced mode.
```

### Quality of Service > QoS Statistics > Queue Statistics

_classic page, menu id 2910_

```text
## Queue Statistics
Refresh Rate : [select: No Refresh|15 sec|30 sec|60 sec]
Queue Statistics Table
<Clear Interface Counters>
<Clear All Interface Counters>
<Refresh(icon)>
Filter : Unit ID equals to [select: Port of Unit 1|Port of Unit 2] AND Interface Name equals to [select: GE1|GE2|GE3|GE4|GE5|GE6 …(26 options)]
<Go>
TABLE columns: Queue | Transmitted Packets | Tail Dropped Packets | Transmitted Bytes | Tail Dropped Bytes |
  (8 rows; row: )
```


## SNMP

### SNMP > Engine ID

_classic page, menu id 2930_

```text
## Engine ID
<Apply>
<Cancel>
Local Engine ID :
(o) Use Default
(o) None
(o) User Defined [~text max64]
(0/64 hexadecimal characters used)
Remote Engine ID Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] IP Address Engine ID
0 results found.
--- DIALOG via Add ---
  Server Definition :
  (o) By IP address (o) By name
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  Server IP Address/Name :
  [text max15]
  Engine ID :
  [text max64]
  (0/64 hexadecimal characters used)
  <Apply>
  <Close>
```

### SNMP > Views

_classic page, menu id 2940_

```text
## Views
View Table
<Add(icon)>
<~Delete(icon)>
Filter : [☐] View Name equals to [~select: Default|DefaultSuper]
<~No filter defined.>
<~No active filter.>
[~☐] View Name Object ID Subtree Object ID Subtree View
[~☐] Default 1 Included
[~☐] Default 1.3.6.<ipv4> Excluded
[~☐] Default 1.3.6.<ipv4> Excluded
[~☐] Default 1.3.6.<ipv4> Excluded
[~☐] Default 1.3.6.1.6.<ipv4> Excluded
[~☐] Default 1.3.6.1.6.<ipv4> Excluded
[~☐] Default 1.3.6.1.6.<ipv4> Excluded
[~☐] Default 1.3.6.1.4.1.9.6.<ipv4> Excluded
[~☐] Default 1.3.6.1.4.1.9.6.1.<ipv4> Excluded
[~☐] DefaultSuper 1 Included
--- DIALOG via Add ---
  View Name :
  [text max30]
  (0/30 characters used)
  Object ID Subtree :
  (o) Select from list : [select: system|interfaces|ip|icmp|tcp|udp|transmission|snmp|rmon|dot1dBridge|rip2|ifMIB|dns|entityMIB|radiusMIB|traceRouteMIB|powerEthernetMIB|ipMcastMIB|mgmdStdMIB]
  (o) User Defined : [~text max69]
  [☐] Include in view
  <Apply>
  <Close>
```

### SNMP > Groups

_classic page, menu id 2960_

```text
## Groups
For group configuration to become effective, you may have to configure the corresponding parameters on the Views page.
Group Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] Group Name Security Model
No Authentication Views
Authentication Views
Privacy Views
TABLE columns: Read | Write | Notify | Read | Write | Notify | Read | Write | Notify
  (1 rows; row: )
An * indicates that the corresponding group configuration is inactive because the associated view no longer exists.
--- DIALOG via Add ---
  Group Name :
  [text max30]
  (0/30 characters used)
  Security Model :
  (o) SNMPv1
  (o) SNMPv2
  (o) SNMPv3
  TABLE columns: Enable | Security Level | View
    (3 rows; row: [☐] [~☐] [~select: Default|DefaultSuper] [~☐] [~select: Default|DefaultSuper] [~☐] [~select: Default|DefaultSuper])
  <Apply>
  <Close>
```

### SNMP > Users

_classic page, menu id 2950_

```text
## Users
The SNMP service is currently enabled.
User Table
<~Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[~☐] User Name Group Name Engine ID IP Address Authentication Method Privacy Method
0 results found.
[select: 10|20|30|50] per page
An * indicates that the corresponding user configuration is inactive because the associated group no longer exists.
```

### SNMP > Communities

_classic page, menu id 2970_

```text
## Communities
The SNMP service is currently enabled.
Community Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
[☐] SNMP Management Station Community Type Community String Access Mode View Name Group Name
[☐] All Basic cTempeSU SNMP Admin DefaultSuper
[☐] All Basic newcomm SNMP Admin DefaultSuper
[select: 10|20|30|50] per page
An * indicates that the corresponding community configuration is inactive because the associated group/view no longer exists.
--- DIALOG via Add ---
  SNMP Management Station :
  (o) All (o) User Defined
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  IP Address :
  [text max15]
  Community String :
  [text max20]
  (0/20 characters used)
  (o) Basic
  Access Mode
  (o) Read Only
  (o) Read Write
  (o) SNMP Admin
  View Name [select: Default|DefaultSuper]
  (~o) Advanced
  Group Name [~select: ]
  <Apply>
  <Close>
```

### SNMP > Trap Settings

_classic page, menu id 2980_

```text
## Trap Settings
<Apply>
<Cancel>
SNMP Notifications :
[☐] Enable
Authentication Notifications :
[☐] Enable
```

### SNMP > Notification Recipients SNMPv1,2

_classic page, menu id 2990_

```text
## Notification Recipients SNMPv1,2
<Apply>
<Cancel>
For notification recipient configuration to become effective, you may have to configure the corresponding parameters on the Communities pages.
Informs IPv4 Source Interface : [select: Auto|VLAN 1|VLAN 998]
Traps IPv4 Source Interface : [select: Auto|VLAN 1|VLAN 998]
Informs IPv6 Source Interface : [select: Auto|VLAN 1]
Traps IPv6 Source Interface : [select: Auto|VLAN 1]
Notification Recipient Table
<Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Recipients IP UDP Port Notification Type Timeout Retries Community String Notification Version Filter Name
0 results found.
An * indicates that the corresponding notification recipient configuration is inactive because the associated community/filter no longer exists.
--- DIALOG via Add ---
  Server Definition :
  (o) By IP address (o) By name
  IP Version :
  (o) Version 6 (o) Version 4
  IPv6 Address Type :
  (~o) Link Local (~o) Global
  Link Local Interface : [~select: VLAN 1]
  Recipient IP Address/Name :
  [text max15]
  UDP Port :
  [text max5]
  (Range: 1 - 65535, Default: 162)
  Notification Type :
  (o) Traps
  (o) Informs
  Timeout :
  [~text max3]
  sec (Range: 1 - 300, Default: 15)
  Retries :
  [~text max3]
  (Range: 0 - 255, Default: 3)
  Community String : [select: cTempeSU|newcomm]
  Notification Version :
  (o) SNMPv1
  (o) SNMPv2
  Notification Filter :
  [~☐] Enable
  Filter Name : [~select: ]
  <Apply>
  <Close>
```

### SNMP > Notification Recipients SNMPv3

_classic page, menu id 2991_

```text
## Notification Recipients SNMPv3
<Apply>
<Cancel>
For notification recipient configuration to become effective, you may have to configure the corresponding parameters on the Users pages.
Informs IPv4 Source Interface : [select: Auto|VLAN 1|VLAN 998]
Traps IPv4 Source Interface : [select: Auto|VLAN 1|VLAN 998]
Informs IPv6 Source Interface : [select: Auto|VLAN 1]
Traps IPv6 Source Interface : [select: Auto|VLAN 1]
Notification Recipient Table
<~Add(icon)>
<~Edit(icon)>
<~Del(icon)>
[~☐] Recipients IP UDP Port Notification Type Timeout Retries User Name Security Level Filter Name
0 results found.
An * indicates that the corresponding notification recipient configuration is inactive because the associated user/filter no longer exists.
```

### SNMP > Notification Filter

_classic page, menu id 3000_

```text
## Notification Filter
Notification Filter Table
<Add(icon)>
<~Edit(icon)>
<~Delete(icon)>
Filter : [~☐] Filter Name equals to [~select: ]
<~No entries exist.>
<~No entries exist.>
[~☐] Filter Name Object ID Subtree Object ID Subtree Filter
0 results found.
--- DIALOG via Add ---
  Filter Name :
  [text max30]
  (0/30 characters used)
  Object ID Subtree :
  (o) Select from List : [select: system|interfaces|ip|icmp|tcp|udp|transmission|snmp|rmon|dot1dBridge|rip2|ifMIB|dns|entityMIB|radiusMIB|traceRouteMIB|powerEthernetMIB|ipMcastMIB|mgmdStdMIB]
  (o) Object ID : [~text max69]
  [☐] Include in filter
  <Apply>
  <Close>
```

