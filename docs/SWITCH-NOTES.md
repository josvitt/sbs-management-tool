# Switch Notes — How Catalyst 1200/1300 behaves, and what the code does about it

These are facts about the switches (SNMP agent, MIBs, CLI) that the code relies
on. Most were found on a real switch rather than a mock. Each one names the
file that handles it, so you can check it before you change that code.

How the server and the panels are built is in `SERVER-STANDARD.md` and
`MODULE-STANDARD.md`. This document covers only switch behaviour.

The one-off probe scripts cited below (`scripts/probe-*.js`,
`scripts/watch-snmpv3-user.js`) found these facts and were then removed from
the repository in v2.10.1. They are kept in the
[v2.10.0 tag](https://github.com/josvitt/sbs-management-tool/tree/v2.10.0/scripts).
The `scripts/switch-test-*.js` scripts cited below were the supervised
regression tests to run on a real switch, built on the shared kit
`scripts/lib/switch-test-kit.js`. In 2.84.0 they became the Go lab program
(`go/cmd/lab`, one test in `go/internal/labtests` for each, same name
without `switch-test-`), and the Node scripts, the remaining probes
(`scripts/switch-probe-*.js`) and the recording tools (`record-switch.js`,
`redigest-recordings.js`, `replay-server.js`, `proven-reads.js`) were
removed. The last commit that has them all is
[04e42b4](https://github.com/josvitt/sbs-management-tool/tree/04e42b4342179595feb523f5addc080f18c71bd0/scripts).

## SNMP walks

- **Walks are bounded in our own code** (`boundedWalk`, `snmp-core.js`).
  net-snmp's own walk asks GETBULK for 20 repetitions. At the end of a subtree
  the agent keeps producing successors past it, into unrelated objects, and
  Catalyst firmware can then log
  `%SNMP-D-MAXOIDSINKEYREACHED: too many oids in key for variable NN`.
  `boundedWalk` uses 10 repetitions, discards anything outside the base OID
  and stops there. It also caps rows and OID depth, and stops an agent that
  does not advance. Several columns can share one GETBULK stream, with the
  boundary and caps applied to each column (`SERVER-STANDARD.md` §1a). `mode: 'next'` (on `/api/snmp/walk`) walks one GETNEXT at
  a time, which never reads past the boundary.
- **A walk returns a table column by column.** So a row cap cuts off whole
  columns, not the last rows. This is why the spanning-tree per-port state is
  fetched by exact instance and never walked (below).
- **Counter64 arrives as a raw big-endian buffer** from net-snmp. It is always
  decoded as a number. A "printable text" check would turn some counters
  into strings like `2xY`.

## Interfaces and VLANs

- **Use `rlifPresentTable`, not `ifTable`.** Since firmware 4.1.9.85 it lists
  only interfaces that are physically present. `ifTable` also lists stack
  slots with no unit fitted. Interfaces reporting `notPresent(6)` are dropped
  wherever they come from.
- **A VLAN interface is listed among the ports,** named after its VLAN id.
  It is folded into that VLAN's row rather than shown as a port.
- **VLAN membership comes from `dot1qVlanCurrentTable`** (the operational
  view). The static table is read only for names: switches fill Current even
  when Static is sparse. Membership is a `PortList` bitmap per VLAN. It is
  inverted into per-port Untagged and Tagged columns, and tagged is worked
  out as egress minus untagged, which is what `show vlan` prints.
- **Different tables use different indexes.** CDP is indexed by ifIndex,
  LLDP by `timeMark.localPort.index`, and the forwarding database by
  `vlan.mac` with a *bridge port* number. All are resolved to interface
  names. A MAC in an index is read from its last six sub-identifiers, so it
  works whether or not the agent puts a length prefix first.
- **A C1300X may not answer `rlifPresentTable` at all** (the recorded
  C1300X 24GE+4SFP28 returned nothing for it). The interface list is then
  rebuilt from IF-MIB, which lists the whole stack's ifIndex space (451
  entries, 416 of them notPresent with one unit fitted). Since v2.12.0 that
  list is built *before* the per-port tables, from ifName and ifOperStatus
  walked together, and the other columns are read by GET for the ports that
  exist. Before, every per-port table was walked across all 424 slots: about
  1,000 requests a read instead of about 325.
  The settings readers (Port features, Spanning tree, QoS) take their port
  list from IF-MIB too since v2.12.2 (`ifType`, with notPresent left out),
  and so does the re-read after a link trap. Before, they found no ports on a
  C1300X and every port's popup said the switch reported nothing.
- **C1300X firmware may not fill the vendor per-port counters** its MIB
  defines. The reader tries the vendor columns first and falls back to the
  standard `ifXTable`/`ifTable` ones (`SERVER-STANDARD.md` §10).

## VLANs, voice VLAN, port channels and port settings (`08-vlans.js`, `10-port-channels.js`, `07-ports.js`)

Proven on a C1300-24MGP-4X (4.1.9.92), gi1/0/4, 2 Dec 2026, with
`scripts/switch-test-vlans.js`:

- **A VLAN is created and deleted through its bit in the static VLAN list**
  (`rldot1qVlanStaticList*`, written back at the full 128 bytes), in the
  first and the last 1024-block alike. Its name is `dot1qVlanStaticName`.
- **Two VLANs cannot share a name.** Renaming one to another's name is
  refused with WrongValue, so the app checks the names first and says so.
- **Creating a VLAN makes its interface,** named after the VLAN id, even
  with no address. A delete finds it, so the management-VLAN lock and the
  SVI teardown run before the bit is cleared.
- **Voice VLAN:** CoS, DSCP, the VLAN, the phone-maker CoS, rewrite and
  aging are plain scalars. The mode changes through Off between two
  active modes. A phone maker is one PDU (description and createAndGo). A
  port's own voice VLAN is one PDU: VlanIndex as Gauge, secure off, QoS
  mode, then Enable.
- **Port channel:** a port joins with its actor state and key in one SET
  (state 00 static, a2 LACP, key = the channel's ifIndex), and leaves with
  state 22 and key 0. Joining and leaving leaves its VLAN settings alone.
- **Port settings:** the description (`ifAlias`), MDI/MDIX, and a fixed
  speed (100 and 1000) with full duplex once auto-negotiation is off are
  all accepted and read back. **Flow control takes on (1) and off (2), and
  refuses auto-negotiation (3) with WrongValue,** although the MIB defines
  it. Cause unknown; every port on the test switch reads off. The editor
  offers auto-negotiation only on a port that already holds it.

### GVRP and VLAN groups (`reads/vlanextras.go`, `46-vlan-extras.js`)

Proven on .253 (C1300-24MGP-4X, 4.1.9.92) by `vlan-extras-probe` on 14 Dec 2026,
gi1/0/4, every change put back (RESTORED OK):

- **GVRP:** the switch-wide status is `dot1qGvrpStatus` (1 on, 2 off). Per port,
  the GUI's GVRP State is `dot1qPortGvrpStatus` (`17.7.1.4.5.1.4`), Dynamic VLAN
  Creation is off when `dot1qPortRestrictedVlanRegistration` (`.7`) is true (1),
  and GVRP Registration is off when `rlPortGvrpRegistrationModeForbidden`
  (`V.64.8.1.1`) is true (1). The CLI lines `gvrp enable`,
  `gvrp vlan-creation-forbid` and `gvrp registration-forbid` set exactly these
  three, and their `no` forms put them back to 2. All three take a plain SNMP SET.
  They are indexed by the bridge port, which is the ifIndex here (the survey
  read 424 rows: 8 units of 52 ports and 8 LAGs).
- **MAC-based groups** (`vlanMacBaseVlanGroupTable`, `V.48.45.1`): index the six
  MAC bytes and the mask length (9 to 48); the group number (col 3) and
  createAndGo (col 4) in one PDU make the row. Running shows
  `map mac 00:00:5e:00:53:00 48 macs-group 7` under `vlan database`.
- **Subnet-based groups** (`vlanSubnetRangeTable`, `V.48.49.1`): index the
  address and the prefix length; same columns. `map subnet 192.0.2.0 24 subnets-group 8`.
- **Protocol-based groups** (`dot1vProtocolGroupTable`, `17.7.1.5.1.1`): index
  the frame type (1 Ethernet II) and the protocol value **as a length-prefixed
  string** (0x0800 is `1.2.8.0`); the same index without the length is refused
  with NoCreation ("Invalid object instance id"). `map protocol 0800 ethernet protocols-group 9`.
- **Groups to VLAN:** each kind's port table (`V.48.46.1` MAC, `V.48.50.1`
  subnet, `17.7.1.5.2.1` protocol) is indexed by the bridge port and the group,
  col 2 the VLAN, col 3 RowStatus; the VLAN and createAndGo in one PDU. **The MAC
  table refuses the VLAN as an Integer (WrongType) and takes it as Gauge32**
  (it reads back as type 66); the other two take an Integer. Running shows
  `switchport general map macs-group 7 vlan 1` under the interface.
- destroy (6) on the status column removes any of these rows. The probe removed
  the mappings before the groups.
- The `vlan-extras` lab test (same day, 28 of 28 checks, RESTORED OK) also made
  LLC-SNAP (rfc1042, frame 2) 0x86dd and LLC (frame 5) 0xaaaa protocol groups the
  same way, and changed a mapping's VLAN with a plain SET of col 2 on the active row.

### Private VLAN, Multicast TV VLAN and VLAN Translation (`reads/vlanmore.go`, `47-vlan-more.js`)

Proven on .253 (C1300-24MGP-4X, 4.1.9.92) by `vlan-more-probe` on 14 Dec 2026,
test VLANs 3001 to 3004 and gi1/0/4, every change put back (11 of 11 checks,
RESTORED OK). Each row was made once with config lines, walked, removed, then
made again over SNMP:

- **Private VLANs** (`vlanPrivateTable`, `V.48.59.1`, by VLAN): col 2 the type
  (1 primary, 2 isolated, 3 community) and createAndGo (col 4) in one PDU make
  the row; col 3 reads back the primary (Gauge32). Each association is
  `vlanPrivateMapTable` (`V.48.60.1`, indexed primary.secondary), createAndGo
  on col 7 alone; its port lists (cols 3 to 6) read as 126 zero octets. Running
  shows `private-vlan primary`, `private-vlan isolated`, `private-vlan community`
  and `private-vlan association add 3002-3003` under `interface vlan N`. Destroy
  the associations, then the rows.
- **Multicast TV groups:** the older `rlIgmpSnoopMulticastTvTable` (`V.55.2.10.1`,
  indexed by the TV VLAN and the first group's four bytes) takes the count (col 4,
  Integer) and createAndGo (col 3) in one PDU; status alone makes a count of 1.
  Running shows `ip igmp snooping vlan 3001 multicast-tv 239.255.0.17 count 2`.
  **The newer `rlIgmpMldSnoopMulticastTvTable` (`V.55.5.6.1`) refuses with
  NotWritable, "Set function was not bound"**; the MIB lists it read-create.
- **An access port's multicast TV VLAN** is `vlanAccessPortModeMcstTvVlanId`
  (`V.48.62.1.2`, by ifIndex), a plain SET as Gauge32, 0 for none; the CLI's
  `switchport access multicast-tv vlan 3001` sets the same object.
- **CPE VLAN to VLAN** is `vlanTriplePlayTable` (`V.48.51.1`, by the CPE VLAN):
  the TV VLAN (col 2, Gauge32) and createAndGo (col 3) in one PDU. Running shows
  `ip igmp snooping map cpe vlan 3004 multicast-tv vlan 3001`.
- **Customer ports:** `switchport mode customer` reads 15 in `vlanPortModeState`
  (access is 11). A customer port's TV VLANs show as its bit in
  `vlanTriplePlayMulticastTvMulticastTvPortList` (`V.48.52.1.2`, by VLAN; port 1
  the top bit of the first octet). `rlPortVlanTriplePlayMulticastTvList`
  (`V.48.71.1`) has no instance for the port and refuses SETs ("not bound").
- **VLAN Translation:** `rsMaxVlanMapping` is 0 on .253 (no TCAM room), so no
  mapping can be made; the GUI also says VLAN Mapping can't be on with IPv4
  routing. Protocol Handling's Default Tunneling CoS is `vlanMappingCosValue`
  (`V.48.79.0`, default 5), a plain SET; running shows
  `switchport vlan-mapping tunnel l2protocol cos 3` while it is not 5.
- Every config-line merge in these runs answered "did not finish in 30 s" and
  still took effect, so the lab tests decide by reading the objects.

## RADIUS, TACACS+, 802.1X, SNMP communities and syslog (`aaa.js`, `09-aaa.js`, `07-ports.js`, `snmp-config.js`, `syslog-config.js`)

Proven on the same switch, 2 Dec 2026, with `scripts/switch-test-aaa.js`
(all 37 checks, restored exactly):

- **RADIUS and TACACS+ servers** are created with createAndGo, edited with
  active, and removed with destroy, with their own key or the global one.
  The TACACS+ port is a column, not part of the index.
- **802.1X for the switch:** the guest VLAN (Gauge), its timeout, and the
  trap and MAC-authentication settings as one SET of nine varbinds.
- **802.1X on a port:** port control, devices on the port (set through
  force-authorized), the sign-in methods, and the port's bit in the
  guest-VLAN port list.
- **SNMP community:** the five-step add makes a community that reads and
  cannot write (a SET with it gets no answer, a timeout); read-write lets it
  write; the delete leaves every SNMP table exactly as before.
- **Syslog:** the collector is taken by `snmpSyslogCollectorTable` in one
  PDU (createAndGo, UDP port as Unsigned32).

## Routed ports, addresses and routes (`07-ports.js`, `15-ipv4-addressing.js`)

Proven on a C1300 (gi1/0/4, 25 Nov 2026, `scripts/switch-test.js`):

- **"no switchport" is `vlanSwitchPortModeCategory` = 2** and switchport is 1.
  The switch refuses an address on the port (InconsistentValue) for about
  2 seconds after the category changes, so writes that follow it wait 2.5 s.
- **An address is one `rsIpAddrTable` PDU:** status active(1), ifIndex and
  mask. invalid(2) removes it. The DHCP client is `rlDhcpClActionStatus`:
  createAndGo(4) on, destroy(6) off.
- **A static route's type is `rlIpStaticRouteType` remote(3).** That MIB
  numbers the types reject(1), local(2), remote(3), not like the standard
  `ipCidrRouteType`. The switch refuses 4 with WrongValue. A route through a
  next hop on a port with no link is accepted.
- **Nameservers are added in `rlDnsResConfigSbeltInetTable` and deleted from
  the DNS client v2 servers table,** whose row the switch makes for each one.

## Reboot and firmware (`switch-maint.js`, `26-maint.js`)

Proven on a C1300 (25 Nov 2026, firmware 4.1.9.92, `scripts/switch-test-maint.js`):

- **A reboot is `rlRebootDelay` (TimeTicks).** Setting 360000 schedules one in
  an hour, and reading it back gives the time left. Setting 4294967295 cancels
  it, and that is also what it reads when nothing is scheduled.
  `rlManualReboot` is not a control: it is read-only and says whether the
  last restart was orderly.
- **The next boot image is `rndActiveSoftwareFileAfterReset.<unit>`**,
  image1(1) or image2(2). It reads back at once. The running one is
  `rndActiveSoftwareFile.<unit>`, read-only.
- **The switch pulls a file from the app with an `rlCopyTable` row:** source
  tftp(3) with the app's address and a file name, source type other(1),
  destination local(1) on unit 1 with the file type, `createAndGo` in one PDU.
  The row is gone when the copy ends.
- **A configuration copied into startup this way loses its `!` separator
  lines and an empty `aaa server radius dynamic-author` block, and nothing
  else** (test of 2 Dec 2026, `scripts/probe-half-built.js --only=restore`,
  Joe's OK). Startup copied back into itself, the same text with CRLF line
  ends, and a running configuration copied into startup all lost exactly
  those lines; copying the result in again lost nothing more. Every setting
  line arrived as sent. The app's restore (v2.9.0) reads startup back after
  the copy, ignores separators and names any other line that differs. The
  test left .253's startup without that empty block (running still has it;
  a save puts it back, since a save is a copy inside the switch).
- **The images are listed in `rndImageInfoTable`, one row per unit,** with a
  name, version and build date and time column for each slot. The name is a
  full path such as `flash://system/images/<file>.bin`.
- **A firmware install is the same copy with file type image(8).** A 65.7 MB
  image took 121 s. The switch writes it to the slot it is not running,
  stores it under the TFTP file name it was offered, and makes that slot
  the next boot image by itself.
- **The switch refuses a configuration copied in that holds a login banner**
  (6 Dec 2026, firmware 4.1.9.92, `scripts/switch-probe-restore.js`). It
  writes a banner as `banner motd ^C`, the text, and `^C` on its own line
  (^C the control character 0x03), but when that same startup is copied
  back over TFTP it stops reading at the banner's block with the TFTP
  error "Closed by application", and the copy row never reports a result.
  Written on one line between `%`, between `^C` typed as two characters,
  or between `#` it is refused the same way; the same file without the
  banner is taken. The app's restore leaves banners out and names them
  (`switch-maint.js withoutBanners`); the lab guard puts startup back by
  saving running when running is the backup.
- **Reading startup back over TFTP can stall right after a copy into it.**
  Twice the upload sat at uploadInProgress until the app gave up; a later
  read worked.

## System settings (`switch-system.js`, `27-system.js`)

Read from a C1300 (25 Nov 2026, firmware 4.1.9.92):

- **Never read the local user table in bulk.** `rlAAALocalUserTable`
  (101.79.17.1) keeps the password hash in column 2 and its salt in column
  10, right after the name. A GETBULK on the name column runs on into them.
  The app walks the privilege column (3) one GETNEXT at a time, which stops
  on the row status column (4), and reads name, lock state and failed
  logins with a GET per user. The index is the name, length first.
- **SNTP servers are indexed by address type, length and address**
  (`rlSntpConfigServerInetTable`, 101.92.2.2.17.1). Host names are type
  dns(16), so the switch's defaults read as `16.12.pool.ntp.org` and so on.
  Status (column 6) can say down(4) for every server while the clock says
  synchronizedBySntp: `rlSntpTimeSinceLastSync` tells how stale it is.
- **The server the clock follows** is row 2 of `rlSntpNtpConfigSrvTable`
  (101.92.2.1.16.1; row 1 is the primary polled server): column 2 address
  type, 3 address, 6 sync type (none 1, unicast 2), 7 stratum. On .253
  (4.1.9.92, 4 Dec 2026) both rows were time-b.timefreq.bldrdoc.gov (type
  16, a name), unicast, stratum 1, and `rlSntpNtpConfigSysStratum` (.3.0)
  read 3. The IpAddress scalars of the same group (.5, .9) read 0.0.0.0 for
  a server set by name, so the table is read instead.
- **The time zone reads as `00:00`, without a sign,** in `rlTimeZone`.
  The clock (`rndTimeSyncManagedDateTime`) reads as ddmmyyhhmmss.
- **Written and read back over SNMP (25 Nov 2026, `scripts/switch-test-system.js`):**
  the time zone (`rlTimeZone` "+01:30" reads back "01:30", with
  `rlTimeZoneCode`), the clock (`rndTimeSyncManagedDateTime`, then
  `rlClockStatus` reads manuallySet), SNTP on and off
  (`rlSntpUnicastAdminState`), Telnet on and off, and a user's privilege
  (column 3) and deletion (column 4 destroy).
- **Adding an SNTP server takes one form: `polled`, the key and createAndGo
  in one PDU** (probe of 1 Dec 2026, 4.1.9.92, `scripts/probe-sntp-snmpv3.js`,
  every row read back and removed). In `rlSntpConfigServerInetTable` the row
  is taken with column 3 polled (1, or 2 for not polled), column 9
  `rlSntpServerInetKeyIdentifier` as Unsigned32 0 and column 10 createAndGo,
  whatever their order in the PDU, for an IPv4 address (type 1, length 4)
  and a host name (type 16). It then reads active and shows in
  `rlSntpAllServerInetTable` (index source static 1, ifIndex 1, preference 0,
  then the address). Refused: createAndGo alone and createAndWait then
  active (InconsistentValue), the columns with createAndWait
  (ResourceUnavailable), the key as an Integer (WrongType) and an IPv4 index
  without its length byte (NoCreation). So the earlier "no form was taken"
  was the missing key column. A createAndGo in the older IPv4 table (12)
  is also taken and shows in table 17 as well. Destroy removes a row.
  `addSntpServer` sends the one form and reads the row back; IPv6 servers
  (type 2) are not offered until a switch-made one is seen.
- **The rest of Time Settings is one SET each** (probe `time-probe`, 13 Dec
  2026, 4.1.9.92, every write read back, the running configuration fetched
  after each, then put back, RESTORED OK). `rlTimeSyncMethod` (92.1.5) none(1)
  is `no clock source sntp`, sntp(2) the default.
  `rlAutomaticClockSetFromPCEnabled` (92.1.18) true is `clock source browser`.
  `rlDhcpTimezoneOptionEnabled` (92.1.17) true is `clock dhcp timezone`; the
  zone it learns is row 2 (dynamic) of `rlTimeZoneTable` (92.1.15.1), empty on
  .253. `rlSntpUnicastPollState` (92.2.2.5) false is `no sntp unicast client
  poll`. `rlSntpNtpConfigPollInterval` (92.2.1.4) took 60, 86400 and also 59,
  below the CLI's range, so the app keeps to 60 to 86400. It has no CLI line
  of its own: the running configuration shows it as `snmp-server set
  rlSntpNtpConfigPollInterval rlSntpNtpConfigPollInterval 600` (lab test
  `time`, 13 Dec 2026).
  `rlSntpBroadcastAdminState` and `rlSntpAnycastAdminState` (92.2.2.3, .4):
  enabled(1) is `sntp broadcast|anycast client enable both`,
  ipv4OnlyEnabled(3) `... ipv4`, ipv6OnlyEnabled(4) `... ipv6`, disabled(2)
  no line. `rlSntpAuthenticationState` (92.2.2.8) enabled is `sntp
  authenticate`.
- **SNTP authentication keys** (`rlSntpAuthenticationTable`, 92.2.2.13.1,
  index the key number): a key made by the configuration line `sntp
  authentication-key 4242 md5 ...` reads column 3 (state, enabled 1 is
  trusted) 1, 4 (row status) 1, 5 (algorithm, md5 1 sha1 2 sha2-256 3
  hmac-sha2-256 4) 1. Over SNMP the key, state, algorithm and createAndGo in
  one PDU make the same row; state and algorithm change with one SET; destroy
  removes it. A key made over SNMP shows in the running configuration only
  as a `!` line, never as `sntp authentication-key`. Column 2, the key, is
  never read. A server's key is column 9 of
  the server table (Unsigned32, 0 none), taken in the create PDU or alone on
  an active row: `sntp server 192.0.2.11 poll key 4242`; column 3 not polled
  drops `poll`.
- **Server stats in `rlSntpConfigServerInetTable`**: column 5 last response
  and 11 last request are NTP timestamps (8 bytes, seconds since 1900, 32.32,
  zero for never); 7 offset is 8 bytes 32.32, read as signed; 8 delay is 4
  bytes signed 16.16 and reads negative at times (ffff8d2b, -0.45 s) on a
  server that answers. `rlSntpRestoreDefaultServers` (92.2.2.19) true removes
  the servers made by hand and puts the defaults back.
- **Users are added and passwords changed over SNMP, but the switch answers
  CommitFailed when it has done it** (probe of 1 Dec 2026, 4.1.9.92, a strong
  random password, a sign-in over SSH as the check). A createAndGo of
  `rlAAALocalUserTable` with the password as "$" and the clear text, the
  privilege and the row status in one PDU answers CommitFailed, and the user
  is there and signs in with that password. Same for a password change
  through `rlAAALocalUserPasswordVerificationAndSettingTable` (101.79.68:
  name, old, new, confirm). So `addUser` and `setUserPassword` decide by
  reading back (`tryForms` with `readBackAfterRefusal`): the row with its
  privilege, and a stored password (column 2, one GET for that user) that is
  there, or that differs from before for a change (each write gets a new salt).
  The earlier "refused in every form" was this misreported success, likely
  with a password the complexity rules turned down.
- **What the switch stores:** column 2 reads as "#" and base64 of a 64-byte
  hash, column 10 a 12-byte salt, column 11 SHA512(2). Writing that "#" form
  back is refused (WrongValue), as is "#" and 32 hex digits (MD5) or 40
  (SHA-1). createAndWait is refused (InconsistentValue).
- **The password rules:** `rlAAAMinPasswordLength` (79.42, 8 here) and
  `rlAAAPasswordComplexity*` (79.61 on, 79.62 three classes, 79.64 no
  character more than 3 times, 79.65 not the user name, 79.66 not the maker's
  name). The app checks a new password against them before writing.
- **Two more rules, found when the switch answered WrongValue on the
  password** (1 Dec 2026): `rlAAAPasswordComplexityNotSequentialQwerty`
  (79.88) refuses a run such as 0123 (`Tqmr0123!` was refused), and the
  manufacturer's-name rule counts look-alike characters (`C!sc0482` was
  refused). There is also an excluded-words table (79.71, index the word).
  The app checks all three, and reads a WrongValue on the password column as
  "the switch turned this password down", not as a failed write.
- **The management access list (`rlMngInfListInetTable`, 89.6.1) is written
  as the switch writes it** (probe of 2 Dec 2026). Rows made from
  configuration lines, decoded: index list name (length first) and
  priority (the switch numbered them 1, 2, 3 ...); .3 IfIndex Unsigned32 0;
  .4 address type 1 or 2; .5 the address bytes (all zero for any address);
  .6 the IPv4 mask, 255.255.255.255 when there is none and for IPv6; .7
  service 0 any, 1 telnet, 2 snmp, 3 http, 4 https, 5 ssh; .8 action 0
  permit, 1 deny; .10 prefix length, 32 when there is none (also for
  IPv4: `mask 255.255.255.0` reads 24); .11 the port's IfIndex, 0 for any.
  Rebuilding all five kinds (IPv4 with a mask, a single IPv4 address, IPv6
  with a prefix, a port, a port and an address) under another name with
  every column and createAndGo in one PDU worked first time and read back
  identically; destroy removes a rule and a list is gone with its last
  rule. A permit-any row sent with mask 0.0.0.0 is refused (WrongValue on
  .6): the switch's own form is 255.255.255.255 and prefix 32. IPv4 rules
  are mirrored into the older `rlMngInfListTable` (89.4). The switch has a
  list of its own, `console-only` (deny everything), which the app does
  not offer to delete.
- **Putting a management access list in use is two SETs** (probe and
  switch test of 2 Dec 2026): the list's name in `rlMngInfListInetName`
  (89.3.0), then `rlMngInfEnable` (89.2.0) 1. Taking it out of use is an
  empty name, then enable 2; the switch may leave enable at 1, which with
  no name does nothing. The app refuses any change to the list in use that
  would stop its own address reaching the switch over SNMP (first match
  wins, no match denies, a rule bound to a port does not count), and the
  switch test schedules a safety reboot before putting a list in use.
- **Summer time is `rlDaylightSavingTime{Mode,Start,End,Offset,Code}`
  (92.1.8-.12), each written in its own SET, mode first** (probe and switch
  test of 2 Dec 2026). The start and end are the text "WW DD MM hh:mm":
  week 1-4 or 6 for the last, day 1-7 with Sunday 1, month 1-12. Mode 1 is
  a recurring rule (the EU and US rules are recurring rules with their own
  dates: last Sunday of March to last Sunday of October at 01:00, and
  second Sunday of March to first Sunday of November at 02:00), 2 set
  dates, 3 off. Sent in one PDU the switch refuses the lot. The own rule written as "02 01 04
  01:30" to "06 07 09 23:15", offset 45, read back in the switch's own
  configuration as `clock summer-time TST recurring 2 sun apr 01:30 last
  sat sep 23:15 45`. A one-off date rule is not offered: the switch did
  not take it from a configuration line either, so there is no row of its
  own to encode from.
- **The SSH server's switches are enable(1)/disable(2), not TruthValue;**
  Telnet, HTTP and HTTPS are TruthValue.

## Spanning tree (`health.js`)

- **`dot1dStpVersion` can't be trusted on its own.** Firmware reports `rstp`
  while actually running Rapid-PVST, and some builds don't implement the
  object at all. So the small per-instance tables (`rlBrgPvstOperVlanTable`,
  `rldot1sMstpInstanceTable`) are always walked. If they are populated, that
  mode is in use, whatever the scalar says. The scalar only breaks ties and
  names plain STP/RSTP. When the two disagree, the panel says so.
- **Under Rapid-PVST, `dot1dStpPortTable` shows every port disabled.** It is
  shown only when the switch runs plain STP or RSTP.
- **Per-port state is fetched by exact instance in batched GETs, not walked.**
  It is indexed by instance and bridge port. On one real switch that was
  980 varbinds instead of 33,920. The fetch is capped at 1,200 instances, and
  anything beyond that is reported as missing.
- **Ghost ports.** A C1300 answers for every bridge port in its ifIndex space,
  about 424 of them with roughly 50 real interfaces. Since v1.5.0, per-port
  tables everywhere are read only for interfaces that exist, for the same
  reason. Rows are kept only for
  interfaces in `rlifPresentTable` that have a state or role.
- **A port's role alone is not enough.** Disabled ports, and slots that don't
  exist, can still report "designated". Whether a port is participating is
  decided by its state.
- **The two families of timers use different units.** BRIDGE-MIB timers are
  in hundredths of a second (`Timeout`). The vendor per-VLAN and per-instance
  timers are in whole seconds.
- **Bridge IDs** are a 2-byte priority followed by the MAC. The low 12 bits of
  the priority carry the VLAN or instance (`32769 = 32768 + 1`). To match a
  root bridge to a neighbour's chassis id, compare only the last 6 bytes.

## Fetching configuration (`config-fetch.js`, `tftp.js`)

- **No MIB object returns the config as text.** The app creates an
  `rlCopyTable` row that makes the switch upload the file to the app's
  built-in TFTP server. This needs SNMP write access.
- **Row creation differs by firmware.** Three RowStatus forms are tried in
  order: single-PDU `createAndGo`, then `createAndGo` and populate, then
  `createAndWait`, populate and `active`. The syslog collector write uses the
  same forms.
- **A stack goes silent while it saves** (.253, two C1300 units, 4.1.9.92,
  Joe's log of 10 Dec 2026). The SET that starts `copy running-config
  startup-config` timed out, the switch answered nothing for about 30 s,
  then sent `rlCopyFinished` twice (one for each unit, it seems) and the
  save had happened. Retrying the other row forms during the silence got
  `InconsistentValue` ("Incompleteness error: variable ...17 missing") and
  then `WrongValue`/`ResourceUnavailable` with the switch saying "The copy
  utility is being used by NMS." That answer means busy, not read-only.
  Since v2.102.0 (`cfgcopy` `starter`): an unanswered SET is waited out
  (the row there, the trap, or the saved flag says it started; only a
  switch that answers with none of them gets the next form); "being used"
  is retried every 3 s for up to 2 minutes; the app runs one copy per
  switch at a time (a page fetch sent during a save waits for it); a save
  may take 120 s; and only an answer such as `NoAccess` or `NotWritable`
  is blamed on read-only credentials. A trap alone does not mark a save
  done: the saved flag decides, and the trap counts only when the switch
  never answers the flag. Lab test `stack-save`.
- **The address the switch uploads to is worked out per request** from the
  route to that switch (`localAddressFor`). A fixed address is wrong on a PC
  with more than one network.
- **A switch that routes for the PC's network sends from its address there.**
  Lab .254 (C1300X-24T-4X) is the gateway of the lab PC's network
  (192.168.10.1/24 among its interfaces), so its TFTP copies to the PC come
  from 192.168.10.1, not from 192.168.98.254, the address the app manages it
  by. A Windows Firewall rule that lets in UDP 69 from 192.168.98.254 alone
  drops them, and the copy sits at uploadInProgress (`tftp-path-probe`,
  15 Dec 2026). .253 has one address and reaches the PC through .254, so its
  copies come from 192.168.98.253. When a copy fails, the app reads
  `ipAddrTable` and names the switch's address on the PC's network
  (`cfgcopy.SendsFrom`) in the error, for the firewall rule.
- **The switch always uses UDP 69.** `TFTP_PORT` moves the receiver, but the
  switch can't be told to use another port. TFTP is cleartext and has no
  authentication, and a config contains secrets. So a received file is only
  written to disk encrypted, as a config-history version. File names can't
  be guessed, and the size and number of uploads are capped.
- **Diffs read from the saved config outwards.** `+` means running but not
  saved, which a reload would lose. A change inside an indented block prints
  the whole block, so you can see which interface it belongs to. The
  longest-common-subsequence diff trims the common start and end first. On a
  16,000-line pair that took it from 4.6 s to 5 ms.

## Syslog collector setup (`syslog-config.js`)

- **The firmware has three collector tables:** `snmpSyslogCollectorTable`
  (IETF draft), `rlsnmpSyslogCollectorTable` and
  `rlRegisteredLogsSyslogCollectorTable`. Which ones a build implements
  varies. All three are read, and a write is tried against each in turn. If
  you read only one, a switch that uses another looks unconfigured and then
  refuses the write.
- **The UDP port column is `Unsigned32`, not `INTEGER`.** Sending INTEGER
  gets `WrongType` on that one OID, which looks like a permissions problem.
  If a build refuses Unsigned32, the write is retried with INTEGER.
- **A new row takes the lowest free index** (1 to 8) in that table, so an
  existing row is never overwritten.

## Traps (`traps.js`)

- **Traps decide *when* to poll. They never replace polling.** Traps are UDP
  with no retransmission, and they arrive only if the switch was set up to
  send them, so a count kept from traps drifts. A trap triggers a re-read
  instead. Refreshes are combined and kept at least 10 seconds apart, so a
  flapping link can't cause a collection per flap.
- **Each trap re-reads only what it changed** (`trap-refresh.js`). For
  example `rlSystemClockOperationalSourceChanged` (%TIMEMANAGE-N-CLOCKSRCUPDATE,
  "Operational clock source changed from RTC to SNTP") re-reads Clock and time
  servers, so the time servers' status follows within seconds. A link trap
  that names its port (linkUp and linkDown carry its ifIndex) reads only that
  port's status and speed; a burst for more than 8 ports reads the table. A restart, a
  stack change and fan, power or temperature traps re-read everything.
- **Most vendor traps say which port only in their text.** On a C1300 the
  CISCOSB traps bind `rndErrorDesc` and `rndErrorSeverity`, and the port is in
  the text: `%SEC-I-PORTAUTHORIZED: Port gi1/0/2 is Authorized`,
  `... was rejected on port gi1/0/2 ...`, `%STP-W-PORTSTATUS: gi1/0/3 of vlan
  10: STP status Forwarding` (this one also binds `rldot1dStpTrapVrblifIndex`).
  `trap-refresh.js` reads the port name from the text and the collector finds
  its ifIndex in the interfaces it holds. linkUp and linkDown bind `ifIndex`.
- **The clock-source trap can carry a time zone change**:
  `rlSystemClockOperationalSourceChanged` was seen with
  `%TIMEMANAGE-N-TZONEUPDATE` as well as `%TIMEMANAGE-N-CLOCKSRCUPDATE`.
- **A RADIUS server that does not answer makes a trap a minute**:
  `rldot1xSupplicantMacUnauthorizedTrap` for the same phone every ~70 s.
  Each one reads the 802.1X sessions and that one port's status.
- **Copy traps are deliberately ignored** (`rlCopyFinished`/`rlCopyFailed`):
  they fire on the app's own config pulls too.
- **A trap sent while SNMP was turned off on the switch is never heard.** When
  the switch answers again, the next full collection re-reads its settings
  rather than carrying the copy from before the gap. The app's receiver needs
  nothing set up again: it listens all the time. If traps stop after SNMP is
  turned back on, check the switch still lists this computer under
  Notification recipients.
- **A trap recipient needs a group mapping made before its rows, or no trap
  is sent** (.253, 4.1.9.92, 17 Dec 2026). The switch accepts a complete
  standard chain (snmpTargetAddr, snmpTargetParams, snmpNotify, snmpCommunity
  rows, all active) and sends nothing to it, not even an enabled
  authenticationFailure: no packet leaves the switch. A diff of 152,486 OIDs
  around `snmp-server host <ip> traps version 2c <c>` found, besides those
  rows, `rlTargetAddrMagicUsedInIndex` = "" (rlTargetAddrExtTable,
  1.3.6.1.4.1.9.6.1.101.98.1.5.1.1), `snmpTargetAddrTMask` = "" and
  `snmpTargetAddrMMS` = 484, and a vacmSecurityToGroupTable row mapping
  (securityModel 2, "TR-"+the 4 address bytes) to `v1v2SuperGroup`. The
  mapping is what matters, and only when it exists before the target row:
  made after, the switch takes it and still sends nothing. The app writes the
  mapping first, then the other rows, and removes it last on delete. The
  `no snmp-server host <ip>` line removes every row.

## SNMPv3 (`snmp-crypto.js`)

- **net-snmp has no AES-192.** `snmp-crypto.js` adds it to the library's
  algorithm table at startup, and fails loudly if a library update changes
  those internals.
- **AES-192 and AES-256 need a longer key than SHA-1 produces, and there are
  two ways to extend it.** Reeder (used by Cisco) and Blumenthal (used by
  other vendors) don't work with each other. A mismatch looks exactly like a
  wrong password. Plain **AES-192/256** use Reeder. The Blumenthal versions
  are offered as separate choices.
- **DES is hidden on Node builds whose OpenSSL 3 has dropped it.** Otherwise
  it fails mid-request with "digital envelope routines::unsupported".
  `/api/snmp/v3-options` serves the list the server can actually use.
- **The security level comes from the auth and privacy choices**
  (`v3SecurityOf`). Privacy without authentication is refused.
- **Creating an SNMPv3 user over SNMP: no form taken yet** (two probe
  rounds of 1 Dec 2026, 4.1.9.92, `scripts/probe-sntp-snmpv3.js`, every
  attempt read back and the switch left as it was). In `usmUserTable`,
  indexed by the local engine ID and the name, with the passwords in
  Cisco's `rlUsmUserExtTable` (101.98.1.8.1, .1 auth, .2 privacy, which
  reads "" for the switch-made user): createAndGo and createAndWait, with
  and without the storage type, passwords in the same or a later PDU,
  noAuthNoPriv, authNoPriv, SHA and SHA-256, with the user mapped to a group
  first or in the same PDU, all answer InconsistentValue (on the first
  varbind, or on a password column when no protocol column is sent).
  Clone-from the switch-made user answers WrongValue (createAndWait) or
  InconsistentName (createAndGo). Making a group (`vacmAccessTable`, three
  levels) and mapping a name to it (`vacmSecurityToGroupTable`) are taken.
  Over v2c the switch-made user's `vacmSecurityToGroupTable` row did not
  show (the view hid it; see below). A user made on the switch's web page (recorded with
  `scripts/watch-snmpv3-user.js`) adds only its `usmUserTable` row (SHA-256
  10.1.1.5 although the page says SHA, AES, cloneFrom 0.0, nonVolatile,
  active), its two `rlUsmUserExtTable` columns (reading "") and a
  `vacmSecurityToGroupTable` row to "G_<group>": the switch names groups
  with a G_ prefix. A third round matched that exactly (a G_ group mapped
  first, or the switch-made G_TestGroup; SHA-256 or SHA; one PDU or split;
  createAndGo or createAndWait): still InconsistentValue on
  `usmUserAuthProtocol`. The MIB supports this; the switch refuses it over
  SNMPv2c. **Over SNMPv3 too** (a user whose group has DefaultSuper as
  read and write view): the group and the mappings are taken, every user
  row is refused the same way. So it is not the SNMP version, the access
  or the group. Clone-from over SNMPv3 with DefaultSuper (round 5, `--clone`:
  the RFC 3414 order createAndWait then cloneFrom then active, cloneFrom
  with createAndGo, with the storage type, with Cisco's password columns
  in the same or a later PDU) is refused on `usmUserStatus` itself
  (InconsistentValue; WrongValue for createAndWait sent with cloneFrom), and
  a cloneFrom pointing at the row status column is InconsistentName. The
  MIB supports creating a user (every column read-create, and Cisco's
  password columns exist for it); 4.1.9.92 refuses creating a
  `usmUserTable` row in all 40 forms tried; cause unknown. The app lists and deletes SNMPv3 users
  and says to add them on the switch's web page.
- **Over SNMPv3 with DefaultSuper, `rlUsmUserExtTable` returns every
  SNMPv3 user's passwords in clear text** (columns 1 and 2; over v2c they
  read ""). The app never reads that table, recordings are made over v2c,
  and the probe and the watcher print only the length. Keep DefaultSuper
  for admins only.
- **The view decides what SNMP shows of users and groups.** Over v2c the
  community's view hid the switch-made user's `vacmSecurityToGroupTable`
  row, which reads "G_TestGroup" over v3 with DefaultSuper; the Default
  view hides USM and VACM altogether, so a v3 user with it can sign in but
  reads none of them and every write there is NoAccess.

## CLI and console (`routes/terminal.js`, `serial.js`, `public/tech-parse.js`)

- **Capturing `show tech-support`.** Paging is turned off first with
  `terminal datadump`, so the capture doesn't stop at a `More:` prompt. The
  output itself contains prompts, so the capture ends when the prompt
  reappears *after* the output goes quiet. If it goes quiet with no prompt,
  it returns what it has and says why.
- **Parsing a capture.** A table's dashed rule looks like a section banner,
  so a section name must contain a letter. `show vlan` and
  `show cdp neighbors` wrap long rows onto lines with an empty first column.
  Those lines are joined back to the row above.
- **Backspace on a console.** A terminal sends DEL (0x7f). A raw console line
  erases on BS (0x08), and Cisco accepts both, so DEL is translated to BS.
- **Close sessions like a person would.** Send `exit` so the switch logs a
  clean logout. Dropping the socket leaves the VTY line held until the
  switch's own timeout.
- **`serialport` is optional.** Without its prebuilt binaries the console
  feature is turned off and says why, and the rest of the app still runs.
  Listing ports on Linux needs `udevadm`.
- **Legacy SSH algorithms** are kept as fallbacks after the modern ones
  (`LEGACY_ALGORITHMS`), because some small-business firmware supports only
  older ones.
- **Writing config by driving the CLI is unreliable.** A console may be
  sitting at `User Name:`, not a prompt. Some devices treat CRLF as two key
  presses. The app reads switches over SNMP and leaves typing config to a
  person watching the output.

## Port features (`switch-ports.js`, `28-port-features.js`)

Proven on a C1300-24MGP-4X (4.1.9.92), with `scripts/switch-test-ports.js`
on an empty port, each change put back.

- **Most per-port tables carry a row for all 416 possible ifIndexes**
  (swIfTable, lldpPortConfigTable, cdpInterfaceTable, rlEeePortTable). A
  walk of five swIfTable columns took 523 requests and 25 s. The present
  front-panel ports come from `rlifPresentType` (type 6, ifIndex under 1000;
  1800 is the out-of-band port) and their rows are read by GET.
- **Storm control lives in `rlStormCtrlRateLimCfgTable` (V.77.12),** indexed
  ifIndex.traffic (broadcast 1, multicast all 4, unknown unicast 5). The
  older `rlStormCtrlTable` (V.77.8) is empty. Every switch-made row reads
  rate 0, unit 1, action 1. A rate of 10000 written to the rate column
  (Unsigned32) shows on the switch's web page as "10000 kbits/sec", so unit 1
  is kb/s. Only the rate is written; 0 turns it off.
- **PoE:** `pethPsePortAdminEnable`, `pethPsePortPowerPriority` and
  `rlPethPsePortPowerLimit` (mW) take a SET together.
- **Port security:** `swIfLockLimitationMode`, `swIfLockMaxMacAddresses` and
  `swIfLockAdminStatus` take a SET together.
- **LLDP, CDP and EEE per port, CDP for the switch, errdisable recovery
  causes and interval:** plain SETs of the column, proven.
- **Cable test:** `rlPhyTestSetType` = 2 (cable status, TDR) on a port with
  no link gave a result in about 30 s (`cableStatus`, units alaskaPhyStatus).
  On a linked gigabit port the results table also holds a VCT length
  (`cableLength`, units alaskaPhyLength, 0 to 4 meaning under 50 m to over
  140 m) and pair results that read `failed`, from earlier tests.
- **Mirroring:** the switch-made destination row reads ifIndex, span(1),
  monitor-only(1), RSPAN VLAN 1, active; its sources are indexed session,
  port(1), ifIndex with direction both(3). A new destination row (session 2)
  was refused with InconsistentValue on the row status in createAndGo and in
  createAndWait on the first run. On the second run `addMirror`, which now
  tries five forms in turn, made session 2 (port 5 to port 4), and it read
  back as the switch-made row does (RSPAN VLAN 1). Which form the switch
  took was not logged on that run; `addMirror` now returns it as `via`, with
  the refusals before it. Adding a port to an existing session (createAndGo
  on the source row with its direction) and taking it out (destroy) are
  proven, as is removing a session (sources, then the destination).
- **Loopback detection** (probed 2 Dec 2026 on .253, 4.1.9.92,
  `scripts/probe-monitoring.js`) is rlLbd (V.127): enable (.1, 1 on / 2 off),
  interval (.2, seconds, the CLI takes 5 to 60) and mode (.3, read 3,
  broadcast MAC address; 1 and 2 were taken, 4 refused with WrongValue, so
  the app shows it and never writes it). The port table (V.127.4.1) has a row
  for all 424 ifIndexes; column 1 is admin (1 on / 2 off), column 2 the state.
  Each plain SET shows in running at once: `loopback-detection interval 45`,
  `loopback-detection enable`, and `loopback-detection enable` under the
  interface.
- **Jumbo frames** are rlJumboFrames (V.91): current (.1) and after reset
  (.2), both 1 on / 2 off. Setting after reset to 1 puts `port jumbo-frame`
  in running at once, while current stays 2 and ifMtu stays 1500 until the
  switch restarts. The app writes only after reset and says a restart is
  needed; it never restarts for this.

## Spanning tree (`switch-stp.js`, `29-stp-settings.js`)

Proven on a C1300-24MGP-4X (4.1.9.92) running Rapid PVST+, with
`scripts/switch-test-stp.js` on an empty port, each change put back.

- **Every bridge table carries a row for each possible port:** 424 rows in
  dot1dBasePortTable, dot1dStpPortTable, dot1dStpExtPortTable,
  rldot1dStpPortTable and rldot1dStpPortBpduGuardTable (bridge ports 1 to
  416 and 1000 to 1007). A walk of them took 750 requests and 34 s. The
  present ports come from `rlifPresentType` (Ethernet under 1000, port
  channels type 161) and their rows are read by GET. A bridge port's number
  is its ifIndex.
- **Plain SETs of the column, proven:** `rldot1dStpEnable`,
  `dot1dStpVersion` (rstp 2 and rpvst 8, each way), `dot1dStpPriority`,
  `dot1dStpPortPriority`, `dot1dStpPortEnable`, `dot1dStpPortAdminPathCost`
  (0 is automatic), `dot1dStpPortAdminEdgePort` (PortFast),
  `rldot1dStpPortAutoEdgePort` (on by default) and
  `rldot1dStpPortBpduGuardEnable`. Each is sent as its own SET, so a refusal
  names its column.
- **Per VLAN: VLAN 1's rows mirror the switch's own settings and are
  read-only; every other VLAN's rows are written as the switch takes
  them** (probes of 1 and 2 Dec 2026, `scripts/probe-half-built.js
  --only=pvst2,pvst3`). `rlBrgPvstVlanTable` (VLAN; .2 hello, .3 forward
  delay, .4 max age, .5 priority, .6 row status) and `rlBrgPvstPortTable`
  (VLAN, bridge port = ifIndex; .3 cost, .4 priority, .5 row status) are
  empty until something is set. Set on the switch's web page, VLAN 1's
  priority and gi1/0/4's cost in VLAN 1 went into the configuration as the
  whole-switch `spanning-tree priority 36864` and the port's own
  `spanning-tree cost 4`, and appeared as VLAN 1 rows that refuse every
  write (NotWritable on the columns, WrongValue on notInService, WrongType
  for Gauge, NotWritable on destroy). So VLAN 1 is set with
  `dot1dStpPriority` and the port's own cost and priority. For VLAN 10:
  the priority and createAndGo in one PDU makes the row (read as
  `spanning-tree vlan 10 priority 36864`; the timers may be sent too, as
  the switch fills them); the priority column alone changes it; destroy
  removes it. A port: cost, priority and createAndGo in one PDU (read as
  `spanning-tree vlan 10 cost 8` and `... port-priority 64` under the
  interface); the cost alone changes in place; destroy removes it.
  **Destroy leaves the port's priority running in that VLAN at the removed
  value** (64 read on until a reload), while the cost goes back; so the app
  sets the priority back to 128 before it destroys the row. Sending the
  VLAN index column (.1) with createAndGo is refused (NotWritable).
  Proven through the app's routes with `scripts/switch-test-stp.js
  --vlan-only` (2 Dec 2026, all 13 checks): VLAN 10's priority made,
  changed and cleared; gi1/0/4's cost and priority in VLAN 10 made, each
  changed in place, and cleared, after which its priority running in
  VLAN 10 read 128 again (it read 64, left by the probe, at the start).
- **MSTP instances:** not tried (.253 runs PVST, so there was no switch-made
  `rldot1sMstpInstanceTable` row to encode from).

## Access lists (`14-acl.js`)

Encoded from rules the switch made itself from the CLI on .253 (sbs-ref-ip,
sbs-ref-v6, sbs-ref-mac) and .254 (DMZ, ISE-PREAUTH), read from the
recordings, and written back by `scripts/switch-test-acl.js`.

- **Three tables.** rlQosAclTable (88.7: name, type mac 1 / ip 2 / ipv6 3),
  rlQosAceTidxTable (88.31: action, type, eleven Tuple pointers in columns
  5 to 12 and 17 to 19) and rlQosTupleTable (88.5: type, Value1 INTEGER,
  Value2 octets). A rule is its tuples plus an ACE row pointing at them.
- **Each match has its own Tuple slot, and it depends on the rule type.**
  TCP and UDP: 1 protocol, 2 source, 3 source port or range start, 4
  destination, 5 destination port or range start, 6 source range end, 7
  destination range end, 8 TCP flags. ICMP has no ports, so its destination
  moves up: 3 destination, 4 type, 5 code. A plain IP or IPv6 rule: 1
  protocol number, 2 source, 4 destination. MAC: 1 source, 2 destination, 3
  VLAN. The app writes the same slots, and a failed edit puts a rule back in
  the slots it was read from.
- **Value encodings.** Protocol: one byte and ff (`2fff` is 47; ICMP for
  IPv6 is `3aff`). Addresses: value then wildcard, 1 bits ignored, for IPv4
  (4 + 4 bytes), IPv6 (16 + 16) and MAC (6 + 6). One port: Value1 is the
  port and Value2 `0000`. Ranges, ICMP type and code, and VLAN: Value1 is
  the number and Value2 is empty. TCP flags: value byte, then a don't-care
  byte.
- **Rule types.** ip 1, tcp 2, udp 3, icmp 7; ipv6 9, ipv6 tcp 10, ipv6 udp
  11, ipv6 icmp 13; mac 5. A rule naming a protocol number is a plain rule
  (type 1 or 9) with a protocol tuple.
- **Value1 reads with a thousands separator** in the display ("8,000"), so
  the app reads the raw number.
- **Binding.** rlQosIfPolicyTable: `rlQosIfAclIn`/`Out` hold an IPv4 or MAC
  list, `rlQosIfIpv6AclIn`/`Out` an IPv6 list. On .253 an IPv4 and an IPv6
  list bound together, and a MAC list bound alone (rlQosIfAclIn by itself).
  A MAC list sent in place of the IPv4 list, in the same SET that cleared
  the IPv6 column, was refused (WrongValue on rlQosIfAclIn); the panel then
  says to clear the port first and bind the MAC list on its own.
- **Proven** by `scripts/switch-test-acl.js` on .253, 32 of 32: every rule
  kind added, read back and edited, the bindings, and the lists deleted with
  no tuples left behind.
- **Not offered:** an Ethernet type on a MAC rule (the sample line was not
  taken by the switch, so there is no switch-made row to encode from), DSCP,
  IP precedence, CoS, and offset rules.

## Switching security (`switch-security.js`, `30-switch-security.js`)

Encoded from the settings made from the CLI on .253 for a test VLAN 999
(IGMP snooping and its querier, DHCP snooping, ARP inspection with the list
sbs-ref-arp, port gi1/0/4 trusted for both), read from the recording.

- **The snooping tables hold a row for every VLAN number.**
  rlIgmpSnoopQuerierVlanTable (55.2.12, indexed by VLAN) and
  rlIgmpMldSnoopVlanTable (55.5.5, indexed by address type 1 IPv4 / 2 IPv6
  and VLAN) answer for VLANs 1 to 4094 whether the VLAN exists or not. A walk
  stopped at the 600-row cap before VLAN 999 and took 860 requests, so the
  app reads them by GET for the VLANs in dot1qVlanStaticTable. The legacy
  rlIgmpSnoopVlanTable (55.2.7) and rlIgmpSnoopMembershipTable (55.2.11) are
  empty on a C1300; the 55.5 tables replace them.
- **Snooping and the querier are plain column SETs** on those rows:
  rlIgmpMldSnoopVlanEnable, RouterLearn and IsImmediateLeave; the querier's
  AdminEnable, AdminAddr (255.255.255.255 means the switch's own address on
  the VLAN), AdminVersionNumber (2 or 3) and ElectionEnable. Switch-wide:
  rlIgmpSnoopEnable, rlIgmpSnoopQuerierEnable and rlMldSnoopEnable.
- **DHCP snooping and ARP inspection keep a row only for what is set.** A
  VLAN with DHCP snooping on is a row in rlIpDhcpSnoopEnableVlanTable
  (112.1.12); a trusted port is a row in rlIpDhcpSnoopTrustedPortTable
  (112.1.13) and rlIpArpInspectTrustedPortTable (112.3.7). A VLAN with ARP
  inspection is a row in rlIpArpInspectEnableVlanTable (112.3.6) carrying
  the assigned list name. The app makes these rows with createAndGo and
  removes them with destroy, as the MIB says. An empty list name is refused
  (WrongLength on rlIpArpInspectAssignedListName), so the app clears a
  VLAN's list by destroying the row and making it again without one.
- **ARP lists** (rlIpArpInspectListTable, 112.3.5) are indexed by the list
  name as length and bytes, then the IP address; the MAC is an octet string
  column. A list exists while it has an entry.
- **The MAC check and the packet check are enable 1 / disable 2**, not
  TruthValue (rlIpDhcpSnoopVerifyMacAddress, rlIpDhcpSnoopFileEnable,
  rlIpArpInspectValidation). rlIpArpInspectLogInterval is Unsigned32, 0 to
  86400 seconds.
- **A static DHCP binding was not taken from the CLI.** Three forms of
  `ip dhcp snooping binding` (MAC with colons and with dots, expiry infinite
  and 3600) gave "Wrong number of parameters". The panel shows the bindings
  the switch learns and does not add them.
- **Walked octet strings arrive as hex text** ("10 00 00 00",
  "00:00:5E:00:53:23"); the reader turns them back into bytes for port lists
  and MACs.
- **Proven** by `scripts/switch-test-security.js` on .253, 43 of 43: every
  setting above changed on VLAN 999 and port 4 and put back, ARP list
  entries added and removed, and DHCP snooping and ARP inspection turned off
  and on for the switch.

## DHCP relay and server (`switch-dhcp.js`, `37-dhcp-dos.js`)

Encoded from two probe runs on .253 (`scripts/probe-dhcp-security.js`, 2 Dec
2026): CLI lines merged into running over TFTP, the SNMP tables snapshotted
before and after, then the same values written over SNMP and compared.
rsDHCP is V.38 (V = 1.3.6.1.4.1.9.6.1.101).

- **Relay:** rlDhcpRelayEnable (38.25, TruthValue) flips both ways. Servers
  are rlDhcpRelayNextServerTable (38.27.1, indexed by the server's address):
  SecThreshold (Unsigned32 0) and RowStatus createAndGo in one PDU makes one;
  destroy removes it.
- **Relay per VLAN** is a row in rlDhcpRelayInterfaceTable (38.28.1) indexed
  by the VLAN interface's ifIndex, 100000 + VLAN - 1 on a C1300 (VLAN 11 is
  100010). The switch also keeps four 1024-bit VLAN lists at 38.29.1.3 to .6,
  index 1 (MSB of byte 0 is VLAN 1). Setting a VLAN's bit makes its interface
  row; destroying the row clears the bit. The app sets the bit (read, modify,
  write back) and checks both, and destroys the row to turn relay off.
- **The server and relay never run together.** rlDhcpSrvEnable (38.30) = 1
  answers WrongValue while relay is on, with or without pools; with relay off it
  is taken. The app leaves the DHCP server out (Joe's choice, v2.10.0): with
  pools refused over SNMP it could only half work.
- **Fixed addresses (host pools) work over SNMP.** rlDhcpSrvIpAddrTable
  (38.45.1, indexed by the address): IpAddr, NetMask, Identifier (the MAC),
  IdentifierType 1 (physAddr), ClnHostName '', Mechanism 1 (manual),
  PoolName, ConfParamsName '', OptionParamsName '' and RowStatus createAndGo,
  in one PDU, reads back the same as the CLI-made row except AgeTime (a
  counter). Destroy removes it.
- **Network pools and excluded ranges do not.** rlDhcpSrvConfParamsTable
  (38.47.1, indexed by the pool name) refuses every form: the Name column
  gives WrongValue, createAndWait CommitFailed, and createAndGo alone makes a
  row whose router, DNS and domain columns then answer WrongValue.
  rlDhcpSrvDynamicTable (38.46.1, the excluded range "from-to" as its name)
  refuses ProbeEnable with WrongValue and every RowStatus form with
  InconsistentValue. Make them on the CLI.
  The network pool's own address and mask are in neither table.

## IP source guard and DoS prevention (`switch-security.js`, `37-dhcp-dos.js`)

- **IP source guard** (rlIpSourceGuard, V.112.2): Enable .2.0 (1 / 2) flips
  both ways. A port is a row in .5.1 (ifIndex; RowStatus .2) made with
  createAndGo and removed with destroy. Bindings in use are .6.1, indexed
  ifIndex, IP (4 arcs), VLAN, with MAC .3, Type .4, Status .5 and FailReason
  .6. The app locks turning it on for a port that faces another switch or a
  router.
- **DoS prevention** (rlSecuritySuite, V.120): GlobalEnable .1 (3 off,
  1 switch-wide rules, 4 per-port rules, 2 all), DenySynFinTcp .9 (1 deny),
  SynProtectionMode .10 (1 off, 2 report, 3 block), threshold .11 and recovery
  .12 all set and read back. A known attack is .2.1.2.{1,2,3} (Stacheldraht,
  Invasor, Back Orifice); turning one on fills its row in the details table
  itself. A dropped source range is a row in .6.1 indexed IP and mask,
  createAndGo and destroy; the switch fills the "all martians" table itself.
  The app refuses a range that holds one of the PC's own addresses.
- **Some DoS writes need DoS prevention on.** With GlobalEnable at 3 (off),
  ReservedMartianAddresses (.4), a known attack's Enable and a new martian
  row all answer GeneralError (probe run 2 and the write test, 2 Dec 2026);
  removing a martian row is taken. With it on they are taken. The app says
  so before trying, and the page locks those controls while it is off.
- **Write test** (`scripts/switch-test-dhcp-security.js`, 2 Dec 2026): all 34
  checks passed on .253 and it ended as it started; nothing saved to startup.
- **"no security-suite deny syn-fin" in a merged file turns the check off**
  rather than putting it back to the default (run 1 left it at 2; run 2 set it
  back to 1 over SNMP). Undo switch-wide DoS values over SNMP, not with CLI
  "no" lines.
- **Per-port rules** made from the CLI in "switch-wide rules only" mode
  created nothing. The per-port SYN protection state table (.13) has a row for
  ifIndex 1 to 416 and 1000 to 1007; the app never walks it.
- **Per-port filters** (the GUI's SYN Filtering, ICMP Filtering, IP Fragments
  Filtering and SYN Rate Protection pages; dos-filters-probe and the
  dos-filters lab test, .253, 4.1.9.92, 14 Dec 2026, both RESTORED OK). With
  GlobalEnable at 2 (all rules):
  - A filter is a row of rlSecuritySuiteDenyTypesTable (.8.1) indexed
    ifIndex, type (1 SYN, 2 ICMP echo request, 3 fragments), address (4
    arcs), mask (4 arcs), TCP port; RowStatus .6, createAndGo (4) alone in
    the PDU, destroy (6) to remove. "All addresses" is 0.0.0.0 / 0.0.0.0. The
    port is 0 for ICMP and fragments, and 0 is "all ports" for SYN: running
    shows it as `security-suite deny syn add any any`. Port 65553 (the MIB's
    "all ports") is taken too but makes a separate row that running shows
    as port 65553, so the app sends 0.
  - A SYN rate limit is a row of rlSecuritySuiteDoSSynAttackTable (.7.1)
    indexed ifIndex, address, mask; the rate (.4) and createAndGo (.6) in one
    PDU are taken. A row made from the CLI (`security-suite dos syn-attack
    300 192.0.2.20 255.255.255.255` under the interface) has the same index
    and values.
  - Running writes the deny rules with `add` (`security-suite deny icmp add
    192.0.2.0 255.255.255.0`); the same lines without `add`, merged over
    TFTP, made nothing.
  - The app refuses a filter while the mode is off or switch-wide rules only,
    before anything is sent: the GUI shows these pages only with
    System-Level and Interface-Level Prevention.

## IPv6 addressing (`switch-ipv6.js`, `31-ipv6-addressing.js`)

Encoded from the settings made from the CLI on .253 for VLAN 999 (ifIndex
100998): `ipv6 enable`, `ipv6 address 2001:db8:999::1/64`, `ipv6 address
autoconfig`, `ipv6 route 2001:db8:998::/48 2001:db8:999::fe` and `ip
name-server 2001:db8:999::53`, read from the recording.

- **Addresses live in rlIpAddressTable (V.26.36.1).** The index is address
  type, length and bytes, then the origin (2 manual, 5 link-layer) and an
  empty general-prefix name (length 0). A link-local address is type 4,
  length 20, with the zone (the ifIndex) as its last four bytes. Columns:
  IfIndex (.5), ExtdType 1 unicast (.6), RowStatus (.11), ExtdPrefixLength
  (.13, Gauge). ipAddressTable (4.34) shows the same rows read-only; its
  prefix column reads "0.0".
- **IPv6 on is seen by the link-local address.** ipv6InterfaceEnableStatus
  (4.30.1.5) reads down(2) on both VLAN 1 and VLAN 999 although both have
  IPv6 on; VLAN 1 has it on by default. So the app shows an interface as on
  when it has a link-local address, and checks a change the same way.
- **Autoconfig is rlipv6InterfaceAutoconfigEnable** (V.26.20.1.2, enable 1 /
  disable 2). rlDhcpv6ClientStatelessAdminStatus (V.214.2.3.1.3) mirrors it
  read-only: 3 autoconfig on VLAN 999, 4 autoconfig and DHCPv6 on VLAN 1.
- **Static routes are rlInetStaticRouteTable (V.26.28.1)**, which also holds
  the IPv4 default route (type 1). The index is the destination (type,
  length, bytes), the prefix length, the next hop (type, length, bytes) and
  the interface the next hop is reached through. Columns: PathCost (.7,
  Gauge), Type 4 remote (.8), RowStatus (.10), ForwardingStatus (.11, 1 in
  use, 2 not: the sample's next hop does not answer). inetCidrRouteTable is
  empty.
- **DNS servers are listed in rlDnsClv2ServersTable (V.93.15.1)**, indexed
  by source (1 static), interface, preference, then the address and "0.1";
  RowStatus is .8. They are added through rlDnsResConfigSbeltInetTable
  (V.93.9.1), name ".", preference 0 and createAndGo in one PDU, as the IPv4
  panel adds one.
- **Forms tried:** each add tries the ways of making the row in turn and
  reports the one the switch took. On .253 an address, a static route and a
  DNS server each went in with the first form.
- **A second address in the same /64 is refused** by every form (WrongValue
  on createAndGo, InconsistentValue on createAndWait). An address in another
  prefix goes in.
- **IPv6 off needs autoconfig off first.** With autoconfig on, the switch
  refuses ipv6InterfaceEnableStatus down and destroying the link-local row
  (both WrongValue), as "ipv6 address autoconfig" keeps IPv6 on. With
  autoconfig off, ipv6InterfaceEnableStatus down takes, and the link-local
  address goes. Up then brings it back. The app tries the forms in that
  order and puts autoconfig back if IPv6 stays on.
- **Removing an interface's last global address drops the static routes
  through it**; the switch test puts them back.
- **Proven** by `scripts/switch-test-ipv6.js` on .253, 19 of 19: autoconfig
  off and on, an address added and removed, a static route and a default
  route added and removed, a DNS server added and removed, IPv6 off and on
  for VLAN 999, and everything put back.

## QoS (`switch-qos.js`, `32-qos.js`)

Encoded from the settings made from the CLI on .253 for gi1/0/4 (ifIndex 4):
`rate-limit 64000`, `traffic-shape 64000`, `traffic-shape queue 3 64000`,
`wrr-queue cos-map 7 5` and `qos map dscp-queue 10 to 6`, read from the
recording.

- **The mode and trust are rlQosModeGlobalCfgTable (V.88.46.1)**, one row,
  index 1: GlobalQoSMode (.2, disable 1 / basic 2 / advance 3),
  BasicGlobalTrustMode (.3) and AdvcGlobalTrustMode (.4) (cos 1 / dscp 2 /
  cos-dscp 3). The older scalars rlQosCliQosMode (V.88.1) and
  rlQosCliBasicModeCfg (V.88.2) do not answer on .253. .253 runs basic mode,
  trusting DSCP.
- **Per port is rlQosIfPolicyTable (V.88.13.1)**, index ifIndex.2, a row
  for every possible ifIndex (424 on .253), so the app GETs the present
  ports. TrustActive (.5) and PortShaperStatus (.6) are disable 1 /
  enable 2. `traffic-shape 64000` set .6 = 2, CirPortShaper (.7) = 64000
  and CbsPortShaper (.8) = 128000.
- **`rate-limit` is not in the QoS table.** rlQosPortRateLimitStatus (.17)
  stayed disable on gi1/0/4. The rate went to rlStormCtrlRateLimCfgTable
  (V.77.12.1) with traffic type 6, `all`: Rate (.2) = 64000. The app reads
  and writes the port rate limit there, and the Port features storm control
  summary leaves that row out.
- **Queue shapers are a profile the port points to.** `traffic-shape queue
  3 64000` made rlQosQueueShapeProfileTable (V.88.23.1) row 1 with CIR
  (.2, .4 … .16) and CBS (.3, .5 … .17) for queues 1 to 8: CIR 0 for the
  queues not shaped, CBS 128000 for all, RowStatus .18 = 1. The port's
  rlQosQueueShapeProfilePointer (.11) became 1. A port with no queue shaper
  points to 0. The app makes a new row the same way for such a port, and
  sets the pointer back to 0 and removes the row when its last queue is
  turned off.
- **The maps are rlQosCosQueueTable (V.88.17.1) and rlQosDscpQueueTable
  (V.88.18.1)**: .2 is the queue (1 to 8) for each CoS (0 to 7) or DSCP (0
  to 63). The defaults are read from V.88.29.1 and V.88.33.1. `qos map
  dscp-queue 10 to 6` set DSCP 10 to queue 6 (default 2). `wrr-queue
  cos-map 7 5` left CoS 5 on queue 7, which is already its default.
- **Scheduling** is rlQosQueueProfileTable (V.88.22.1), one profile named
  "default": every queue is type ef (strict priority) on .253. The app shows
  it and does not change it.
- **Forms tried:** the mode, trust and port shaper each try a second form
  (with the row made active, or the rate before the status); a new queue
  shaper tries createAndGo with every queue, createAndGo with the shaped
  queue only, then createAndWait.
- **A port's row can be left half-made, and then refuses every write.**
  On .253 (C1300-24MGP-4X, 4.1.9.92), 2 Dec 2026, rlQosIfPolicyMapStatus
  (.13) read createAndGo (4) for gi1/0/4 and gi1/0/5, the two ports earlier
  shaper tests had changed; every other row read active (1). On gi1/0/4
  TrustActive 2 (its value already) and 1 were both refused with
  WrongValue, while gi1/0/3 (active) took 2. TrustActive with RowStatus
  active (1) in the same PDU was accepted, the row then read active, and a
  plain write worked again. QoS was basic, no policy or ACL was bound and
  the port was in no channel. The cause of the 4 is unknown. Every write to
  this table now has a second form with RowStatus active, and port trust is
  not written when it already has the value. gi1/0/5 (a member of Po1) read
  4 too. Live test (`switch-test-qos.js --port=5 --port2=6 --trust-only`,
  3 Dec 2026): plain TrustActive was refused with WrongValue, the form with
  RowStatus active was taken, the row then read active (1), the put-back
  took the plain form, and everything matched the start. So a channel member
  takes the active form like any other port.
- **Proven** by `scripts/switch-test-qos.js` on .253, 21 of 21: the trust
  mode changed and back, advanced mode and back, port trust off and on, the
  rate limit, port shaper and queue 3 shaper on gi1/0/4 changed and put
  back, a new shape profile made for queue 5 on gi1/0/5 and removed, CoS 5
  and DSCP 10 moved and put back (CoS with "Put back the defaults"), and
  the end state matched the start. Every write took its first form.

- **DSCP override and out of profile DSCP** (13 Dec 2026, .253, 4.1.9.92,
  `qos-acl-probe` and `qos-maps`). `qos map dscp-mutation 10 to 12` set
  rlQosDscpMutationTable (V.88.15.1) .2.10 = 12, and `qos dscp-mutation`
  (Override ingress DSCP) set rlQosDscpMutationEnable (V.88.46.1.6) to true
  (1, false 2). Both tables have a row for every DSCP 0 to 63, each mapping
  to itself by default. The out of profile table is rlQosDscpRemarkTable
  (V.88.16.1): .2 the new DSCP when a policer's violate action remarks, .3
  when its exceed action does. The switch refuses an out of profile value
  in another queue with ResourceUnavailable, "The re-mapped dscp must be
  mapped to the same queue as the mapped dscp" (10 to 8, queue 6 to queue
  1); `qos map policed-dscp 10 to 8` was dropped from the merge for the same
  reason. The app checks the DSCP to queue map first and the page offers
  only values in the same queue. Override ingress DSCP is taken only in
  basic mode with the trust on DSCP (the MIB says so); the app says so
  rather than sending it otherwise.
- **iSCSI** is CISCOSB-qosappl (V.232.1). rlIscsiQosEnable (.1.0, true 1 /
  false 2); `iscsi enable` set it to 1. rlIscsiQosFlowTable (.2.1) has the
  two default targets, TCP 860 and 3260 at any address, indexed
  <port>.<flow type 1 ipv4>.<address type 1>.<4>.<a.b.c.d> with only the
  RowStatus (.5) readable. The app adds a target with createAndGo on .5 and
  removes it with destroy. rlIscsiQosProfileTable (.3.1) row 1 holds VPT
  (.2), DSCP (.3) and queue (.4), 0, 0 and 7 on .253; one PDU of all three
  is taken. `qos-maps` set them to 5, 40 and 8, added 198.18.99.5:3270,
  turned iSCSI on and back, and put everything back.
- **ACL binding and rule space.** Binding an ACL to gi1/0/4
  (`service-acl input`) filled rlQosAclBoundIfTable (V.88.53.1) for that
  ACL with the port list and VLAN lists, and rlQosIfAclIn (V.88.13.1.14.4.2)
  with the ACL index. The classifier use (V.88.36) went from 86 to 96 rules
  on unit 1; it counts rules differently from the TCAM pool the app shows
  under Drops and hardware (122 of 938), so the app keeps the TCAM view.
- **TCP congestion avoidance** is CISCOSB-wrandomtaildrop (V.146):
  CurrentStatus (.1.0, read only) and StatusAfterReset (.2.0). The MIB's
  enumeration is right: 0 is enabled, 1 disabled. `qos wrr-queue wrtd` set
  StatusAfterReset from 1 to 0 and left CurrentStatus 1 (13 Dec 2026, .253,
  4.1.9.92); the change takes effect at the next reboot.
- **VLAN ingress rate limit** is rlPolicyVlanConfigurationTable
  (V.59.6.8.1), index the VLAN: .2 on (TruthValue), .3 CIR, .4 CBS, .5
  RowStatus. Empty on .253. The CLI forms `rate-limit 3999 1000`,
  `rate-limit 3999 2000 burst 3000` and `rate-limit 3000` under `interface
  vlan 3999` all left running and the table unchanged (13 Dec 2026).
- **Advanced mode rows** (`qos-acl-probe`, 13 Dec 2026, .253, 4.1.9.92).
  Each name gets the index rlQosFreeIndexesTable (V.88.25.1.2.<table>; 4
  ACL, 5 class map, 6 policy map, 7 policer) names, which then moves on.
  A class map (V.88.9.1) carries its matches as ACL indexes (Match1 .7,
  Match2 .8, Match3 .14; Type .3 1 match-all, 2 match-any) and also the
  action given to it inside its policy map: `set queue 3` wrote Action .4 =
  4 and MarkValue .5 = 3, `set dscp 10` Action 3 and 10, and `police
  aggregate` the policer's index in Policer .6. A `police` line inside the
  class makes a single policer named Policer-cm-<class index> instead. An
  aggregate policer (V.88.10.1) is Type .3 = 2, CIR .4 (kb/s), CBS .5
  (bytes), Action .6 (1 none, 2 drop, 3 remark). A policy map (V.88.11.1) is
  the name and status; the class joins it through
  rlQosPolicyClassPriorityRefTable (V.88.39.1, index priority then a second
  number that was the class and the policy map index both times; .2 class,
  .3 policy map). `service-policy input` sets rlQosIfPolicyMapPointerIn
  (V.88.13.1.3.<ifIndex>.2) and IsBoundToInterface (.88.11.1.4) reads 1.
  `qos statistics aggregate-policer` made a row in V.88.35.3.
- **Advanced mode tables need advanced mode.** In basic mode .253 refuses
  every write to the policer, class map and policy map tables with
  ResourceUnavailable ("Cannot access policer table while system is not in
  QoS advance mode", the same for class-map and policy-map), and turning on
  the trust of ports with no policy map (V.88.46.1.5) with WrongValue
  ("Advanced port default trust state can be enabled, only in qos advanced
  mode"); turning it off is taken. Reads work in either mode. The app
  refuses first with that reason and shows the forms only in advanced mode
  (`qos-advanced`, 13 Dec 2026, 4.1.9.92).
- **VLAN rate limit over SNMP.** createAndGo of .2 true, .3, .4 and .5 in one
  PDU made the row on .253, a plain SET of .2 to .4 changed it, and destroy
  removed it. Running shows it only as a `snmp-server set
  rlPolicyVlanConfigurationTable ...` line, so the CLI has no command of its
  own for it, and the unit (the MIB says bits a second; the GUI says kb/s)
  is not proven. The app writes the value as given in kb/s.

## RMON and sFlow (`switch-monitor.js`, `37-monitor.js`)

Probed 2 Dec 2026 on .253 (C1300, 4.1.9.92) with
`scripts/probe-monitoring.js`, which first made each kind of row from the CLI
so the encoding follows a switch-made row, then tried the SNMP forms and put
everything back.

- **RMON tables** (RFC 2819): etherStats has a row for all 424 ifIndexes.
  history control, alarm, event and log start empty. The rlRmon quota is 50
  buckets (300 at most), and the log keeps 300 entries at most.
- **Creating a row:** createRequest(2), then the columns, then valid(1),
  as three SETs, works for event, alarm and history control. `createEntry`
  tries that first, then createRequest with the columns and valid, then
  columns with valid. Deleting is invalid(4), for rows made either way.
- **Editing a valid alarm is refused** (InconsistentValue on the column).
  Setting underCreation(3), then the column, then valid works. The app
  removes and re-adds instead of editing.
- **Events:** a CLI-made event reads community "Default Community". An SNMP
  event with no community shows `community ""` in running. The app does not
  send a community (its events only log).
- **History index:** a history row made over SNMP shows in running under its
  interface without its number, for example `rmon collection stats owner
  sbs-management-tool buckets 5 interval 30` (probe, and the live test on
  2 Dec 2026). The row still has its index over SNMP, reads its samples and
  is removed by that index; only the CLI listing leaves it out.
- **sFlow receivers** (sFlowRcvrTable, 8 rows): a free row reads owner '',
  timeout 0, max datagram 1400, address type 1, address 0.0.0.0, port 6343,
  version 5. A CLI-made receiver reads owner "local" and timeout 2147483647.
  Setting owner and timeout, then the rest, works.
- **Freeing a receiver:** setting the owner to '' is refused (WrongValue).
  The app tries, in order: timeout 0; owner '' with timeout 0; address 0.0.0.0
  then owner ''; owner ''. It reads back an empty owner. In the live test
  (`scripts/switch-test-monitor.js`, 2 Dec 2026) timeout 0 alone was refused
  (WrongValue), and owner '' with timeout 0 in one PDU freed the row.
- **Live test, 2 Dec 2026:** alarm, event and history rows were made with
  createRequest, columns, valid. Collector 8 was set with owner and timeout
  first, then the rest. Sampling gi1/0/4 at 4096 with counters every 30 s
  showed in running, and stopping and removing cleared it.
- **ResourceUnavailable:** during that run the switch answered
  ResourceUnavailable to two loopback detection writes that work at other
  times, while another program on the PC held the TFTP port. A busy copy is
  the likely cause; it was not proven.
- **Samplers and pollers** (sFlowFsTable, sFlowCpTable) have rows for 416
  ifIndexes. The index is the data source OID with its length first, then the
  instance, for example `11.1.3.6.1.2.1.2.2.1.1.4.1` for gi1/0/4. The default
  header size is 128. Setting the receiver and rate (FS), or the receiver and
  interval (CP), in one PDU works and shows as `sflow flow-sampling N R` and
  `sflow counters-sampling N R`. Receiver 0 stops them.
- **sFlow statistics** are rlsFlowStatisticsTable (V.147.1.1), column 1 the
  data source, the same length-prefixed index.
- **A walk returns an OctetString as text,** hex with spaces when it isn't
  printable, so the receiver address is read by GET for the exact bytes.

## Port actions (`routes/ports.js`)

- **A PoE bounce makes the config "unsaved".** The bounce is two writes to
  the port's admin state, so the switch marks its config changed even though
  the port ends as it started. `rlPethPsePortReactivate` only recovers ports
  shut down by a hardware fault. So if the config was saved before the
  bounce, the app saves it again afterwards. If it was already unsaved, the
  app leaves it alone.

## ARP, ping and traceroute (`health.js` arpTable, `switch-diag.js`, `37-diagnostics.js`)

Read and tried on .253 (C1300-24MGP-4X, firmware 4.1.9.92) on 2 Dec 2026
(`scripts/probe-ping-trace.js`).

- **ARP is ipNetToMediaTable**, indexed ifIndex.a.b.c.d, the MAC as 6 raw
  bytes, type dynamic(3). ipNetToPhysicalTable is empty on this firmware.
  A VLAN interface's ifIndex is 100000 + VLAN - 1 and its rlifPresentName
  is the VLAN number; the port comes from the MAC table (VLAN + MAC).
- **Ping is rsPingInetTable** (CISCOSB-application), indexed
  InetAddressType.length.address (`1.4.a.b.c.d`). Count, size, timeout (ms)
  and createAndGo in one PDU start it; rsPingTable (IpAddress index) takes
  the same form. rsPingInetCompletionStatus reads incomplete(10) while the
  echoes go out (about one a second), then ok(1), or timeout(2) when any
  went unanswered; min/avg/max are milliseconds. The row stays until it is
  destroyed. The standard DISMAN-PING-MIB (mib-2 80) answers nothing.
- **Traceroute is the standard traceRouteCtlTable** (DISMAN-TRACEROUTE-MIB,
  mib-2 81; traceRouteMaxConcurrentRequests reads 10). Target, timeout (s),
  probes a hop, max TTL, adminStatus enabled and createAndGo in one PDU
  start it, indexed owner.testName (each length-prefixed). The results
  row's operStatus goes from 1 to 2 when it is done; a trace to the gateway
  took 2 s, 8 hops toward 8.8.8.8 with one hop silent took 18 s.
- **The switch files the test under an owner of its own:** 32 bytes, 11
  printable characters then NULs, whatever owner was sent; it may be the
  community the request used. A walk shows the rows under that owner; a GET
  by the index the app sent still answers. So the app reads every row by
  GET and never walks these tables or shows their index.
- **There is no traceRouteHopsTable**; GETNEXT into it lands in mib-2 105.
  Each probe is a row of traceRouteProbeHistoryTable, index
  owner.test.history.hop.probe, history counting every probe of the run
  from 1 ((hop - 1) x probes + probe). Columns: 4 address type (0 when no
  reply), 5 address, 6 round trip in ms (the timeout when no reply),
  7 status (1 responseReceived), 8 last return code, 9 time.
- **None of it is configuration.** The saved flag (rlRunningCDBequalToStartupCDB)
  did not change over the test, and `snmp-core` tells no write listener
  about a SET made only of these rows (`TEST_TABLES`).

## Switch log, LLDP-MED, PoE 802.3bt and port errors (`switch-logs.js`, `switch-ports.js`, `38-switch-log.js`)

Read on .253 (C1300-24MGP-4X, 4.1.9.92), 2 Dec 2026, with GET and GETNEXT only.

- **Log levels** are rlSyslogMinLogTo{Console,File,Cache}Severity
  (V.82.2.2.0, .3.0, .4.0): emergency 0 to debug 7, and 8 (notActive) keeps
  nothing there. .253 keeps info (6) in memory and on the console and error
  (3) in flash. The app sets memory and flash only, both in one PDU, and reads
  them back. Live test (`scripts/switch-test-logs.js`, 2 Dec 2026): memory
  and flash set to warning in one PDU, read back, put back to info and
  error, an unknown level refused by the route; all 9 checks passed, RESTORED OK.
  Run again on 3 Dec 2026 with the restart read added: 10 of 10, RESTORED OK.
- **The log** is rlSyslogLogTable (V.82.2.8.1). Its index is a running number
  that falls as messages arrive, so ascending index is newest first. On this
  firmware the whole message is in Text1 (column 6), ending in CR LF, and
  Text2 to Text7 are empty. .253 held 73 messages.
- **Counts per severity** are one row of rlSyslogCountersPerSeverityTable
  (V.82.2.21.1, index 1, columns 2 to 9), counted since the switch started:
  974 info and 19 notice. These counters leave out messages the log lists:
  .253 held 64 alert and 7 emergency messages (mostly TFTP, "%TFTP-A-TftpRxERROR",
  severity 1 in the row and A in the text) while counting none of either.
  Cause unknown. The app counts the listed messages itself and shows the
  switch's counters on a line of their own.
- **Failed sign-ins** are rlAAALoginFailedAttemptsUserTable (V.79.86.1). The
  index is insertion number, user name as length and characters, address type,
  address as length and bytes, service (3 SSH, 4 HTTPS). Columns 6 (last
  failure) and 7 (attempts). The address in the index means the recording
  scrubber parses this index (NAME_IP_INDEXED).
- **LLDP-MED inventory** (lldpXMedRemInventoryTable) answered for the phones on
  ports 1 and 2 (a CP-8845 and a DP-9841): hardware, firmware, software,
  serial, maker and model. Serial and asset ID are scrubbed from recordings.
- **PoE 802.3bt** is rlPethPseBtPortTable (V.151.1.1), one row per PoE port
  (24 on .253): pair set A from column 2, pair set B from column 11, the
  method in column 19, status text in columns 20 and 21.
- **PoE allocated by negotiation** is rlPethPsePortTable (V.108.1.1)
  column 17 (rlPethPsePortNegotiationAllocatedPower, mW) and column 18 (the
  protocol: 0 none, 1 CDP, 2 LLDP, 3 and 4 the same expired). Read on .253
  on 9 Dec 2026 by the lab test `poe-alloc-probe`: the one powered device
  (a phone on port 53) read 6700 mW by CDP, with an operational limit
  (column 9) of 7000 mW from its class 2; every other port read 0 and 0.
  Health's PoE card shows column 17 as Allocated, and the operational limit
  "by class" for a port delivering power with no negotiation.
- **Port errors** are dot3StatsTable (1.3.6.1.2.1.10.7.2.1), answered as
  Counter64, all zero on .253. Column 2 (alignment errors) does not answer.
- **Queue statistics** are V.233.2.1, indexed ifIndex.queue(1 to 8).1, Counter64
  columns 4 to 7. All drops were zero on .253.
- **Unexpected restarts** are rlSyslogUnexpectedRestartTable (V.82.2.26.1),
  with the same columns as the log table (1 counter, 2 time, 3 app, 4
  severity, 5 mnemonic, 6 to 12 text), so `readEntries` reads either table.
  rlSyslogUnexpectedRestartOccured (V.82.2.27.0, TruthValue) says one
  happened and has not been cleared; rlSyslogUnexpectedRestartClear
  (V.82.2.28.0) would delete the rows, and the app does not set it. The table
  was empty on .253 on 2 Dec 2026, so the row layout in the tests is the
  MIB's, not one the switch made; an empty table can mean no crash or no
  support, which only a crash would tell apart. Read again on 3 Dec 2026:
  no rows, and the flag did not answer.
- **A crash on .253 left that list empty and wrote `flash://fatal_txt`.**
  On 3 Dec 2026 (4.1.9.92) the SNMP task's fatal error (see SSH user keys)
  restarted the switch; afterwards rlSyslogUnexpectedRestartTable still had
  no rows, and a 716-byte file fatal_txt was on flash with the fatal error
  text. So the Unexpected restarts card also looks for a file whose name
  starts with "fatal" in the flash listing it already has, and reads it on
  request with the same TFTP copy as the Flash files Download
  (`fetchFlashFile`). That download checked every file as a pcap until
  v2.19.2, so fatal_txt failed with "not a valid pcap (header 4f535453)".
- **Open connections and listening ports** (read on .253, 4.1.9.92, 4 Dec
  2026, read only). `rlTcpSessionTable` (1.3.6.1.2.1.6.16.1, under the
  standard tcp group although it is Cisco's) is indexed by local type,
  length, address, port, then remote type, length, address, port; column 7
  is the tcpConnState number (listen 2, established 5) and column 8 the
  application, 12 bytes padded with NULs ("SSH", "HTTP", "HTTPS",
  "CWA HTTP", "CWA HTTPS"), which the shared walk shows as spaced hex.
  Listeners have the any address and remote port 0. With no SSH or web
  session open, all ten rows were listeners (22, 80, 443, 40003, 40004 on
  IPv4 and IPv6). Column 7 is writable (deleteTCB would cut a connection);
  the app never writes it. `rlUdpSessionTable` (V.42.3.1, index local type,
  length, address, port, application instance) listed 67 DHCP, 123 (no
  name), 161 SNMP on IPv4, and 546 (no name), 1700 CoAServer, 5353
  "VSDP,Bonjour" on IPv6.
- **SNMP refusals.** `snmpInBadCommunityNames` / `Uses` / `snmpInASNParseErrs`
  (1.3.6.1.2.1.11.4 to .6) and `usmStats` (1.3.6.1.6.3.15.1.1.1 to .6)
  all answer; every one read 0 on 4 Dec 2026. They count from the restart.
- **Why a SET was refused** (`rsDiagnosticsTable`, V.29.4.1). The row at
  index 4294967295 (0xFFFFFFFF) is the last refused request: column 1 its
  request id, column 2 a code, column 4 the text. On 4 Dec 2026 it read
  938680, 6, "Protocol is not enabled on the interface." The app reads it
  after any SET the switch refuses with an error status (snmp-core.js).

## Protected ports, UDLD and Green Ethernet (`switch-ports.js`, `28-port-features.js`)

Walked read-only on .253 (C1300-24MGP-4X, 4.1.9.92), 2 Dec 2026. Every row
below is one the switch made itself (defaults); the writes set the same
INTEGER columns.

- **Protected ports** are rlProtectedPortsTable (V.132.1.1, index ifIndex,
  424 rows): column 1 is not-protected 1 or protected 2, column 2 the
  community (0 on every row). Every port read not protected.
  rlProtectedPortsStatusTable (V.132.2.1) gives each port's egress PortList.
- **UDLD** is rlUdldPortTable (V.218.1.1, index ifIndex, 416 rows; there is
  no column 1 to read): column 2 admin (normal 1, aggressive 2, disabled 3,
  default 4), 3 oper, 4 default configuration, 5 state (idle 2 everywhere),
  6 neighbours (0). The switch-wide mode V.218.3.0 read disabled (3) and the
  message time V.218.4.0 15 s. The neighbour table (V.218.2) was empty.
- **Green Ethernet** scalars: energy detect V.134.1.0 and short reach
  V.134.2.0 both off (2); the ports use V.134.3.0 = 12,373 mW, and V.134.4.0
  = 32,033 mW is the most they could use without Green Ethernet (not a
  measured saving); V.134.5.0 is the saving meter in Wh (0). The port table
  V.134.8.1 is indexed ifIndex.kind (energy detect 1, short reach 2) and has
  rows for the copper ports 1 to 24 and the 10G ports 49 to 52 only: column
  2 admin, 3 oper, 4 why it is not running (8 unknown on every energy detect
  row; 7 link down on short reach for 4 to 24, 2 not copper on 49 to 52),
  5 cable length. Short reach read admin on for ports 17 to 24 although it is
  off switch-wide, and running on port 24 (cable under 50 m).
- **Live test, 2 Dec 2026** (`scripts/switch-test-port-guard.js`, gi1/0/4,
  which was admin down before the test): protected on and off, port UDLD
  normal then aggressive then back to default, port energy detect on and
  off, switch-wide UDLD normal with a 30 s message time, and switch-wide
  energy detect and short reach on, were all taken, read back and put back;
  RESTORED OK. With UDLD aggressive the port's state read shutdown (6),
  with no neighbour, and went back to idle with the default.
- **Short reach on gi1/0/4 was refused**: setting rlGreenEthPortAdminState
  .2.4.2 to true answered GeneralError, while short reach was off
  switch-wide and the port was admin down; setting it to false was taken.
  The MIB says the column is read-write, and ports 17 to 24 hold true. A
  second run the same day (17:48 local) turned short reach on switch-wide
  first (taken) and tried the port again: the same GeneralError on .2.4.2.
  So the MIB supports this; the switch refuses it on gi1/0/4; cause unknown.
  Not yet tried on a port that is up. The app keeps the control and, on this
  refusal, says so in plain words instead of showing only the error.
- **EEE** (V.149) walks to more than 4,000 rows; the app reads only the
  columns it uses.

## Banners, sign-in lockout and HTTPS certificates (`switch-access.js`, `40-access.js`)

Walked read-only on .253 (C1300-24MGP-4X, 4.1.9.92), 3 Dec 2026. MIB text
from CISCOSB-BANNER-MIB, CISCOSB-AAA and CISCOSB-SSL (the indexes below
are the MIB's; the C1300 MIB set in `public/mib/oid-db.json` has the OIDs).

- **Banners** are rlBannerMessageTable (V.133.1.1, index type.section, type
  MOTD 1, login 2, exec 3; section 1 to 13 of up to 160 octets, 2,000 in
  all) and rlBannerManageTable (V.133.2.1, index type: SSH 1, Telnet 2,
  console 3, EnabledStatus). The MIB says a section cannot be overwritten:
  a banner is cleared with rlBannerMessageClear (V.133.3.0 = the type) and
  written again. On .253 the message table was empty and every banner was
  shown on all three ways in. The text is read with a raw walk: the shared
  walk shows text with anything but printable ASCII and CR LF as hex.
- **Sign-in lockout** is the switch's quiet mode (`login block-for`):
  rlAAALoginFailedAttemptsQuietTable (V.79.85.1, one row, index 1): 2 the
  window (0 to 3600 s), 3 the failures (0 to 100), 4 the block (0 to
  65535 s), 5 and 6 what is left of the window and the failures in it (read
  only), 7 on (TruthValue). .253 read 0, 0, 0 and false. V.79.81.0 names the
  management access list the switch applies during a block ('console-only'),
  V.79.82.0 says whether it is blocking (2, no) and V.79.84.0 = true ends a
  block. The per-user lockout, rlAAAMaxNumLogAttmpts (V.79.50.0), did not
  answer at all, so the app does not offer it.
- **HTTPS certificates**: rlSslCertificateChainDisplayTable (V.100.16.1,
  index id.0) listed certificates 1 and 2, both self-signed RSA 2048 with
  the same subject, valid from 23 Oct 2162 to 22 Oct 2164 (the switch writes
  the dates DDMMYYYYHHmmSS; its clock was evidently wrong when it made
  them). HTTPS uses certificate 1 (rlEmWebHttpsActiveCertificateId,
  V.66.26.0). A new certificate is made through
  rlSslCertificateGenerationTable (V.100.1.1, index 1 always): 2 which
  certificate, 3 to 8 the subject, 9 days, 10 RSA bits, 12 the action
  (1 = new RSA key and self-signed certificate). Its column 11 is the key's
  passphrase: the app never reads that row. The export and key tables
  (V.100.2, V.100.8) are never walked either.

Live-tested on .253 (4.1.9.92), 3 Dec 2026, with `scripts/switch-test-access.js`
(13 checks, RESTORED OK, nothing saved to startup):

- A 235-character login banner over two sections was taken in **one PDU**
  after the clear and read back the same, with CR LF line ends. Hiding it on
  Telnet and showing it again worked; clearing alone put it back to empty.
- The lockout went on (50 failures in 10 s, 10 s block) in **one PDU** with
  SamplingEnable last, read back on, and went off with **all off in one PDU**.
- A new certificate in slot 2 (the spare) took **one PDU** with the action
  last and about 7 s: a new serial, valid 9 Jan 2163 to 8 Jan 2165 by the
  switch's clock, 2048-bit. HTTPS stayed on certificate 1. Slot 2's old key
  is gone, as expected.

### SSH user keys (`switch-access.js`, `40-access.js`)

From CISCOSB-SSH-MIB (rlSsh, V.78.2). Read-only walk of .253 on 2 Dec 2026:
both tables empty (no keys installed), so no switch-made row exists to copy.

- **Keys** are rlSshServerAuthorizedUsersPublicKeyTable (V.78.2.3.1, index
  user name as length + characters, then fragment id): 3 FragmentText ("a
  part of the readable text entry for the user's public key"), 4
  FragmentStatus (RowStatus; "a user is deleted if it has no remaining
  fragments"). The user name is DisplayString 1 to 48.
- **Fingerprints** are rlSshServerAuthorizedUsersPublicKeyFingerprintTable
  (V.78.2.5.1, index user name as length + characters, then digest format
  hex 0 / bubble-babble 1): 2 algorithm (rsa1 0, rsa 1, dsa 2, ec 3, none
  999), 4 the fingerprint. The switch fills it; the app takes a fingerprint
  row as the proof the switch read the key. The MIB's algorithm list has no
  Ed25519.
- **Switches**: rlSshServerEnablePublicKeyAuthentication (V.78.2.103.0) and
  rlSshServerEnablePublicKeyAuthAutoLogin (V.78.2.107.0, a user whose key
  matched and who is in the local user list is signed in without a
  password), both enable 1 / disable 2.
- **Live test** (`scripts/switch-test-access.js --only=ssh`, .253,
  4.1.9.92, 3 Dec 2026): the switch reads a key whose fragments hold the
  key line ("ssh-rsa AAAA…", comment left off) in up to 160 characters,
  **numbered from 0**, made with createAndGo **in one PDU**. A 2048-bit RSA
  key took 3 fragments, an Ed25519 key 1. The same text numbered from 1,
  one per SET or in one PDU, and the base64 alone, all made rows the switch
  kept but never fingerprinted. A walk of the table shows column 1 (the
  user name) and 2 (the fragment id) as well. The fingerprint reads
  "MD5:48:ce:…" (the key's own MD5, with the prefix) and bubble-babble
  "xosib-…"; Ed25519 is reported as algorithm ec (3), though the MIB lists
  no Ed25519. Deleting destroyed every fragment in one PDU and removed the
  fingerprint. Key sign-in and auto-login each turned on and back off.
- **Reading the fingerprint algorithm of an ECDSA key crashes the switch.**
  With a P-256 key's fragments in place, the app's read-back walked the
  fingerprint table, and the switch logged "SNMP Package: SnmpCen Routine:
  24 Location: 10 Error: Bad value returned by application: Range error:
  variable = 1953, field = rlSshServerAuthorizedUserPublicKeyFingerprintAlgorithm,
  value = 880428628 ***** FATAL ERROR ****** Reporting Task: SNMP" and
  restarted; SNMP was silent for about four minutes. So the app never reads
  column 2 of the fingerprint table (the key's type comes from its own
  text), and the live test walks column 4 only. ECDSA keys stay refused:
  whether the switch takes one when column 2 is left alone is not tested.
- **A GETBULK can read column 2 without naming it** (review of 3 Dec 2026,
  from the MIB's order, not seen on a switch). In the switch's order the key
  table's last column (.3.1.4) is followed by the fingerprint table's user
  name (.5.1.1) and then column 2; there is no .4 table. A GETBULK asks the
  switch for up to 20 rows after the last one it names, so v2.19.0 to
  v2.25.0, which walked the key table's columns 3 and 4 in bulk, had the
  switch read column 2 on every read of a short key table, and adding a key
  read it too; the app threw those rows away, but the switch had worked
  them out. A walk from the MIB explorer could do the same. From v2.25.1
  the key table is walked one row a request (GETNEXT), column 3 only, and
  snmp-core's NEVER_READ guard (SERVER-STANDARD §3a-ii) moves every
  GETNEXT or GETBULK that could reach column 2 past it and refuses a GET of
  it. So a switch with an ECDSA key added from its command line is no
  longer read into a crash by the app. The explorer then shows no rows for
  the key table's status column or the fingerprint table's columns 1 to 3.

## PoE settings and LLDP-MED network policies (`switch-phonepower.js`, `41-phonepower.js`)

Walked read-only on .253 (C1300-24MGP-4X, 4.1.9.92), 3 Dec 2026. MIB text
from CISCOSB-POE-MIB, POWER-ETHERNET-MIB, CISCOSB-LLDP-MIB and
LLDP-EXT-MED-MIB.

- **PoE**: rlPethMainPseTable (V.108.2.1, index PSE group) has a row for
  groups 1 to 8; only group 1 has PoE (HwType 7, poeBT), the rest are
  nonPoe (4) and the app leaves them out. Group 1: guard band 2 W, power
  management mode 5 (classlimit; the enum is portlimit 0, classlimit 5,
  maxlimit 6), disconnect 1 (nextport), 49 °C, inrush test and legacy
  detection 0 (both "enabled 0, disabled 1": legacy on). pethMainPseTable
  (1.3.6.1.2.1.105.1.3.1.1) gives 375 W, on, 13 W used and the usage
  threshold 95 % (read-write, 1 to 99).
- **Network policies**: the container table rlLldpXMedLocMediaPolicyContainerTable
  (V.110.1.2.1.1, index policy number 1 to 32768; app type, VLAN, priority,
  DSCP, unknown, tagged, a PortList of ports, RowStatus) was empty.
  rlLldpXMedNetPolVoiceUpdateMode (V.110.1.2.2.0) was 1, auto: the voice
  policy follows the voice VLAN. What ports send now is the standard
  lldpXMedLocMediaPolicyTable (1.0.8802.1.1.2.1.5.1.1.2.1.1, index port,
  then the app type as a 2-octet BITS string: voice is 0x40 0x00). Ports 23
  and 24 sent voice on VLAN 11, priority 5, DSCP 46, tagged (unknown 2).
  lldpXMedPortConfigTable answers for 416 port numbers, so the app does not
  walk it.
- There is no switch-made policy row to copy, so a new one is written from
  the MIB: every column and createAndGo in one PDU first, then
  createAndWait, the columns and active. The PortList is MSB-first, octet 0
  bit 0x80 = port 1, only as long as the highest port needs.

Live-tested on .253 (4.1.9.92), 3 Dec 2026, first run of
`scripts/switch-test-phonepower.js` (RESTORED OK, 2 checks failed):

- The usage threshold (95 to 90 and back), legacy detection (off and back)
  and the power management mode (class limit to port limit and back) each
  took **one PDU** and read back. The voice update mode went manual and
  back to auto by one SET each.
- **Policy 32768 was refused in every form**: createAndGo with every
  column (wrongValue on the app type column), createAndWait alone
  (inconsistentValue on RowStatus) and createAndGo alone (the same). Cisco's
  CLI gives the policy number as 1 to 32 (`lldp med network-policy`), so
  the index, not the encoding, is the likely cause; the MIB's 1..32768 is
  what the files define, not what the switch takes. Cisco's LLDP-MED notes
  also say a voice policy cannot be made by hand while the voice policy is
  automatic, and that run asked for a voice policy with it automatic. The
  app now allows 1 to 32 and refuses a hand-made voice policy while voice
  is automatic, both before any SET.

Second run, the same day (NOT RESTORED: policy 32 left on gi1/0/4):

- PoE and the voice mode as before, each in one PDU.
- Policy 32 (video conferencing, VLAN 0, priority 4, DSCP 34, untagged,
  gi1/0/4) was taken by **createAndGo with every column in one PDU** and
  read back exactly, ports 0x10.
- Changing it was refused with **genErr** in one PDU (error index on the
  Ports column) and column by column (on AppType, set to the value it
  already had). A plain **destroy was refused with genErr** too. The row
  had a port; the app now tries, in turn, the plain form, the ports taken
  off first, and notInService first, and logs which one the switch took.

Third run, the same day: **15 of 15 checks, RESTORED OK**, nothing saved to
startup.

- Policy 32 left by the second run was deleted by **ports off (an empty
  PortList), then destroy**; a plain destroy was refused with genErr first.
- A new policy 32 was made by createAndGo with every column in one PDU.
- Its change (VLAN 4000, tagged) was refused with genErr in one PDU and
  with notInService first (error index on Ports both times), and taken as
  **ports off, the values, then the ports**.
- Its delete again took **ports off, then destroy**.
- So on this firmware a policy on a port is changed or deleted only with
  its ports taken off first. The app now tries that form first for a
  policy that has ports, and keeps the others as fallbacks.

## Neighbour checks (`switch-neighbours.js`, `42-neighbours.js`)

Read on .253 (C1300-24MGP-4X, 4.1.9.92), 4 Dec 2026, read only.

- **LLDP port numbers are ifIndexes**, as health.js already assumes, and
  the local extension tables (`lldpXdot3LocPortTable`,
  `lldpXdot3LocMaxFrameSizeTable`, `lldpXdot1LocTable`, `lldpStats*`,
  `rlEeePortLldpLocalTable`) answer for every one of the 416 ifIndexes, so
  the app reads them by GET for the ports it needs, never by walk.
- **What the phones sent.** Both phones (gi1/0/1, gi1/0/2) sent the 802.3
  MAC/PHY TLV (autoneg on, advertised 0x6c01 = 10 and 100 half and full
  plus 1000 full, MAU 30 = 1000BASE-T full), the LLDP-MED capabilities
  (0xcc, class 3), the extended power TLV (asked 6.0 W and 6.4 W, in
  tenths of a watt) and the 802.3 v2 power TLV (`lldpV2Xdot3RemPowerTable`,
  1.3.111.2.802.3.1.5.1.3.2, index timeMark, ifIndex, destination MAC index,
  remIndex: requested and allocated the same). No neighbour sent a PVID,
  a maximum frame size or the EEE TLV (`rlEeePortLldpRemoteTable` empty).
- **This end on gi1/0/1 had speed negotiation off** (`lldpXdot3LocPortAutoNegEnabled`
  2) while the phone had it on: the first real mismatch the card shows.
- **Phone policies.** `lldpXMedRemMediaPolicyTable` is indexed
  timeMark.port.remIndex then the application BITS as length 2 and two
  bytes: voice is 64.0, voice signalling 32.0. The phone on gi1/0/1
  reported both with VLAN 0, untagged and `Unknown` true (it has no policy
  for them), priority 5 / DSCP 46 and 3 / 24.
- **EEE** `rlEeePortLldpLocalTable` columns 1 to 4 read 17 (microseconds)
  on the linked ports, 0 elsewhere. **Pause** (`dot3PauseTable`) was off
  (oper mode 1) on every port with no pause frames.
- The test recording files the phones' rows under remIndex 9 and 10, the
  numbers its own `lldpRemTable` gives them (the walk had 5 and 6).
- **LACP** (`dot3adAggPortStatsTable`, `dot3adAggPortDebugTable`,
  `rlDot3adAggPortLacpTable` V.65.8): all empty on .253, which has no LACP
  channel. The app reads the IEEE tables by member ifIndex as the MIB lays
  them out; no row the switch made has been seen yet.
- **Access list denies** (`rlQosDenyAceStatisticsTable` V.88.42.1): a row
  per ifIndex slot (425), all 0, and `...OtherFlowCounter` (.43.0) 0. The
  per-rule counts (`rlQosAclCounterTable` V.88.24) were empty: the MIB
  says a rule is counted only when its accounting (`rlQosAceAccount`,
  `rlQosAceTidxAccount`) is enabled.
- **Per-rule counts: the MIB supports them; .253 did not fill the table;
  cause unknown.** `scripts/switch-probe-acl-counters.js`, three runs on .253
  (4.1.9.92), 4 Dec 2026. `rlQosAceTidxAccount` (V.88.31.1.13) is
  BinaryStatus disable 1 / enable 2, and every rule read 1. On a working
  rule the column alone took 2 and read back 2, the rule staying active. A
  createAndGo carrying accounting (status last, or status first, at the
  next number or +20) was answered without error but left no row; a rule
  the panel made and then the column alone did read 2. The list (permit ip
  any any, plus permit tcp to 443, both counting) bound to gi1/0/1 for input
  (link up, live traffic, input default permit while bound) for 20 seconds:
  `rlQosAclCounterTable` (V.88.24) walked empty and a GET of
  `.1.4.<ifIndex>.<acl>.<ace>` answered nothing for either rule. Not tried:
  a log action (deny-log, permit-log), an output binding, a VLAN binding,
  or checking the switch's own web page or CLI for counts. Until one of
  those shows counts, the app does not offer per-rule counts.
- **A half-made port row refuses an ACL binding too.** On the same run,
  gi1/0/4's `rlQosIfPolicyMapStatus` (.13) read createAndGo (4), as in the
  QoS notes, and `rlQosIfAclIn` alone answered WrongValue; with RowStatus
  active (1) in the same SET it was taken and the row then read active.
  gi1/0/1 (active) took the plain form. The panel's Apply binding now sends
  the plain SET and, on a refusal, the same SET with the row made active
  (v2.28.1).

## Reset buttons (`switch-clear.js`, `routes/clear.js`)

Every clear object answered a GET on .253 (4.1.9.92), 4 Dec 2026:
`rlInterfaceQueueStatisticsClear` (V.233.1.0) 0, `rlStormCtrlClearCountersTable`
(V.77.14.1, row 1) traffic 1 and port 1, `rlPethPseCountersClear` (V.108.6.0)
268435455 (0x0FFFFFFF, the MIB's "every PoE port"), `rlLldpClearPortStatistics`
(V.110.1.1.8.0) an empty PortList, `rlQosDenyAceStatisticsClearIfCounters`
(V.88.44.0) 0, `rlIfClearPortMacAddresses` (V.54.17.0) 0. The storm control
row has no "all ports" value, so the app clears it one port at a time with
traffic all (6).

Set on .253 (4.1.9.92), 4 Dec 2026, `scripts/switch-test-clear.js` on gi1/0/4:
the switch took every clear (queues, storm control, LLDP, access list denies,
PoE, the port's MAC addresses) and the port's admin and PoE settings read as
before. gi1/0/4 had no traffic, no LLDP frames and no learned addresses, so
every counter read 0 before and after. The same test on the live port
gi1/0/1 the same day: queue packets sent 18672 -> 0, LLDP frames sent 445 -> 0,
learned addresses 1 -> 0 (relearned as soon as the device sent again); storm
control and access list denies were 0 before. So the clears do reset the
counters the cards read. A SET of `rlIfClearPortMacAddresses` with ifIndex 999999 was
refused with wrongValue, and the switch's last-error row gave no reason text.

## Sign-in settings (`switch-access.js`, v2.23)

Read on .253 (4.1.9.92), 4 Dec 2026: console idle 0 (never), SSH and
Telnet idle 600 s (`rlLCliSshTimeout` V.74.6, `rlLCliTelnetTimeout` V.74.7,
Unsigned32), web idle 600 s over HTTP and HTTPS (V.66.7, V.66.29), web
session limits 0 (V.66.31, V.66.32), password expiry 0 (V.79.67), delay
after a failed sign-in 0 (V.79.79, and .80 the delay in force).

The app sets each with one SET of its own type (Gauge for the V.74 three,
Integer for the rest) and reads it back. It refuses an idle time under a
minute, though the MIB allows it: a session that signs out that fast locks
the operator out of fixing it.

Set on .253 (4.1.9.92), 4 Dec 2026, `scripts/switch-test-signin.js`: the
console, SSH, Telnet and both web idle times, password expiry (365 days)
and the sign-in delay (2 s) each took one SET, read back and were put back.
The web session limits did not: every SET of `rlEmWebMaxHardTimeout`
(V.66.31) and `rlEmWebMaxHttpsHardTimeout` (V.66.32) answered commitFailed,
"Committing variable ... failed", for 1, 24, 3600 and 86400, alone; with the
idle time in the same PDU it answered undoFailed on the idle time and
nothing changed (`scripts/switch-probe-web-limit.js`). The MIB supports
the write; the switch refuses it; cause unknown. The app shows both limits
read only.

Sign-in methods, read only. `rlAAALineTable` (V.79.16.1) has one row per
way in, index port type (network 1, console 2), ifIndex 0, service (telnet 1,
http 2, ssh 3, https 4, debug 7); column 4 names the method list for
signing in (level 1), column 18 for enable (level 15). On .253: console
`login_c_default`/`enable_c_default`, SSH `login_SSH`/`enable_SSH`, Telnet
`login_n_default`/`enable_n_default`, web `http` and `https`. In
`rlAAAMethodListTable` (V.79.15.1) every sign-in list tries local users (3),
the console and Telnet enable lists the enable password (2), and
`enable_SSH` "succeed" (6): enable over SSH asks for nothing. Command
authorization (`rlAAACommandsLineTable` V.79.94) is "succeed" at levels 1, 7
and 15; command accounting goes to TACACS+ (5).

Column 19 of the line table is the line password and column 25 its salt.
The reader walks column 4 only (ten rows of read-ahead land in column 5)
and asks for column 18 by GET, row by row, so no request comes near them.
A test checks it.

### Passwords and accounting (v2.105)

Read on .253 (C1300-24MGP-4X, 4.1.9.92), 13 Dec 2026, lab probe
`aaa-password-probe` (read only; with `--aging` password expiry turned to
365 days for a moment and back):

- `rlAAAPasswordHistory` (V.79.75, 0..24): 0, off. The app sets it as the
  sign-in setting `passwordHistory`, 1 to 24 or 0.
- `rlAAAPasswordComplexityNotOldPasswordEnabled` (V.79.63, TruthValue): 1.
  It only applies with password complexity on, so the app names it in the
  password rules only then.
- `rlAAAPasswordRecoveryDisable` (V.79.70, TruthValue): 2, false, so password
  recovery from the console at boot works and keeps the configuration. True
  makes a recovery erase the configuration (CLI `no service
  password-recovery`). The app shows "Password recovery" on, the inverse.
  Changing it once, then setting it back a second later, both took.
- `rlAAAAccountingMngMethod` (V.79.55) and `rlAAAAccountingDot1xMethod`
  (V.79.56), `RlAAAAccountingMethod` none(1), radius(2), tacacs(3): both 1.
  `rlAAAAccountingDot1xInterimUpdateInterval` (V.79.89, minutes, 0 off): 0.
  The app offers RADIUS or none for 802.1X, as the switch's RADIUS client
  page does.
- `rlAAACommandsAuthorizationConsoleEnable` and
  `...ConfigContextEnable` (V.79.91, .92, TruthValue): both 2, false. Shown
  under the sign-in methods only where command authorization asks a server.
- `rlAAALocalUserTable` (V.79.17.1) column 9, the date the user's password
  was set, is an OCTET STRING "08-Dec-2026"; column 8, its expiry date, is
  empty until password expiry is on, then the set date plus the expiry days
  ("08-Dec-2027" with 365 days); column 7 then holds the days. The app shows
  both as yyyy-mm-dd. Columns 2, 10 and 11 (password, salt, hash) are never
  read.
- Password expiry changes only the local users: the enable passwords
  (`rlAAASysPassStatTable` V.79.49, 15 levels) and the line passwords
  (`rlAAALineTable` columns 21 to 27) kept 0 days and empty dates. Neither
  is shown.
- **"Configuration data-base could not be locked".** In the first two lab
  runs of `aaa-settings` and `signin` (13 Dec 2026) .253 answered
  ResourceUnavailable with that reason to a SET that works at other times:
  once after a password recovery change, once after some eight AAA writes
  inside a second (the delay, the history, the interim update). Lab tests
  of other threads were writing to .253 at the same time, one of them
  copying its configuration, which likely held the database. It held for a
  few seconds and nothing was changed; the same SET a little later took, and
  a third run with nothing else writing met no lock.
  Busy, not refused: every SET (`snmpx.Session.Set`) now sends a PDU so
  refused again, once a second, for up to about 30 seconds.
- Also answered, not used: the RADIUS and TACACS+ default source addresses
  (V.80.6, .80.9, V.79.40.6, .40.8, all zero), `rlAAARetries` 3, and the
  older non-Inet server tables (V.80.7, V.79.40.7), which answer only with a
  server set and duplicate the Inet tables the app uses.

## Auto-provisioning (`switch-system.js`, v2.24)

Read on .253 (4.1.9.92), 3 Dec 2026, as it left the factory: DHCP option 67
(`rlDhcpClOption67Enable` V.76.9) enable, DHCP auto-update
(`rlDhcpClAutoUpdateEnabled` V.76.17) true, both last-try statuses noData;
Cisco Plug and Play enabled (`rlPNPParamsTable` V.234.1.1 row 2, column 28
= 0) and in discovery (`rlPNPState` V.234.4 = 1), its server the name
"pnpserver" (type dns 16). Row 1 of each PnP table is "next", row 2
"current". Column 13 of both PnP tables is the PnP password: never read.

Set on .253 (4.1.9.92), 4 Dec 2026, `scripts/switch-test-autoprov.js`:
option 67 and auto-update each took one SET to off, read back, and were put
back on.

Plug and Play on and off (v2.93), proven on .253 (4.1.9.92, two-unit stack),
9 Dec 2026, with the lab probe `pnp-probe`: the only
writable admin state is in the static table (V.234.6.1 column 28, enable 0 /
disable 1, owner column 29, `RlOwnerType` default 1 / static 2).
- **Off**: row 1 (next) column 28 = 1 **with** column 29 = 2 (owner static)
  in one PDU. Taken at once: both rows of both tables read disable, owner
  static, `rlPNPState` disabled (5), still so 5 s later, and running shows
  `no pnp enable`. This is exactly the row the switch's own `no pnp enable`
  leaves (merged into running in the same probe, as the oracle).
- Refused or ignored: column 28 = 1 alone on row 1 (taken, nothing changes:
  the 4 Dec finding); adding rowStatus active (1) to either form (taken,
  the static row reads disable, nothing in force changes); anything on row 2
  (current): wrongValue; `rlPNPResume` = 1 during discovery: commitFailed;
  `rlPNPAdminStateOwner` (V.234.1.1.29) notWritable.
- **On**: row 1 column 28 = 0 alone. PnP goes back to discovery (1) at once
  and the owner columns read default (1) again.
The 4 Dec note that the switch "does not keep it" was the missing owner.
On and off waits for the look in progress: while `rlPNPState` is discovery
(1), the off write lands at once in the static table, in
`rlPNPParamsTable` row 1 (next) and in running (`no pnp enable`), but row 2
(current) and `rlPNPState` follow only when that look ends: 0 to more than
20 s on .253 (9 Dec, `pnp-settings-probe --dhcp`). Between sessions it is
immediate. So the app reads on and off from row 1 and shows "Turning off"
until row 2 agrees.

The other Plug and Play settings (the PNP Settings page), proven on
.253 (4.1.9.92, two-unit stack), 9 Dec 2026, with the lab probe
`pnp-settings-probe` (and `--revert`, `--verify`), all on the static table's
row 1 (next); the switch copies each to row 2 and to `rlPNPParamsTable` at once
(a timer's row 2 in force only after the session ends):
- **Set by hand**: the value **with its owner column static (2)** in one PDU.
  Unsigned32 columns (ports, timers) take Gauge32 only (Integer: wrongType).
  Running then shows the switch's own command: `pnp transport http|https
  <server> [port <n>]`, `pnp discovery timeout <t> <factor> <max>`,
  `pnp reconnect interval <s>`, `pnp watchdog timeout <s>`.
- **Back to the default** (from DHCP option 43): the default value **with
  its owner delete (5)** in one PDU. The owner then reads default (1), the
  value reads the default and the running line is gone. Owner delete alone
  resets the table but leaves running as it was; the value alone clears
  running but leaves the owner static; any PDU with owner default (1) is
  taken and ignored by the table while its value still reaches running. So
  only value + owner delete leaves the two agreeing.
- **Transport**: protocol column 5 (http 0, https 1), its port (7 HTTP or 9
  HTTPS) and owners 6, 8 or 10; the server is columns 2 and 3 as an
  InetAddress: ipv4 (1), ipv6 (2), ipv6z (4: the 16 bytes and the VLAN
  interface's ifIndex, 100000 + VLAN - 1, shown as `fe80::10%vlan1`) or dns
  (16). Default: dns "pnpserver", http, 80 and 443, each owner delete; the
  static row then reads type 0 and an empty address (owner column 4 keeps
  reading static, so the app tells set-by-hand from the type).
- **User**: name column 11 with owner 12, password column 13 with owner 14
  (written, never read). The switch's own `pnp device username ... password
  ...` (merged into running in the probe as the oracle) leaves exactly the
  row the SNMP write does, and neither shows a line in the running
  configuration. Default: empty values with owners delete, as `no pnp
  device` leaves it.
- `rlPNPTimerRemainder` (V.234.5) counts down the seconds to the next look
  while PnP waits; the app shows it.

## What LLDP sends (`switch-ports.js`, v2.25)

Per port number (the ifIndex), each BITS with bit 0 the MSB of the first
byte: `lldpPortConfigTLVsTxEnable` (1.0.8802.1.1.2.1.1.6.1 column 4: port
description, system name, system description, capabilities),
`lldpXdot3PortConfigTLVsTxEnable` (1.0.8802.1.1.2.1.5.4623.1.1.1.1.1:
MAC/PHY, power, link aggregation, max frame size) and
`lldpXMedPortConfigTLVsTxEnable` (1.0.8802.1.1.2.1.5.1.1.1.2.1 column 2;
the C1300 MIB puts LLDP-MED here, not under the TIA arc 4795; column 1 is
what the port supports).

Read on .253 (4.1.9.92), 3 and 4 Dec 2026, gi1/0/4: basic 0x50 (system name
and capabilities; a walk of the buildout never reached this column, a GET
does), 802.3 0x40 (power), LLDP-MED supported 0xf4, sent 0xc0 (capabilities
and network policy). Set on .253, 4 Dec 2026, `scripts/switch-test-lldp-tlvs.js`: the basic set
adding system description, 802.3 to MAC/PHY, power and max frame size, and
LLDP-MED adding location, each in one PDU, read back and put back (12
checks passed, RESTORED OK).

## Phone location (`switch-ports.js`, v2.26)

`lldpXMedLocLocationTable` (1.0.8802.1.1.2.1.5.1.1.2.9.1), index port number
(the ifIndex) then LocationSubtype (coordinateBased 2, civicAddress 3, elin
4); column 2 `lldpXMedLocLocationInfo`, read-write OCTET STRING 0..256, no
RowStatus. Empty on .253 (4.1.9.92) on 4 Dec 2026: nothing set, so there was
no switch-made row to copy. The bytes follow ANSI/TIA-1057 and RFC 4776: a
civic address is LCI length, what (2, the client), the 2-letter country code,
then type/length/value parts; an ELIN is the digits as ASCII; a coordinate is
the 16-byte RFC 3825 LCI. The app reads the column with a raw walk (a described
walk would turn the binary civic bytes to text), clears a kind with an empty
string, and puts the old value back if a write does not read back.
Set on .253, 4 Dec 2026, `scripts/switch-test-lldp-location.js` on gi1/0/4:
a civic address, an ELIN and a coordinate LCI each took one SET and read back
byte for byte; an empty string cleared each, and a cleared kind has no row
at all (a GET answers noSuchInstance). 12 checks passed, RESTORED OK.

## Installing a CA-signed certificate (`switch-access.js`, v2.27)

Read on .253 (4.1.9.92), 4 Dec 2026, `scripts/switch-probe-cert-export.js`
(GETs only): rlSslCertificateExportTable (V.100.2.1, index id . type .
fragment) keeps each slot's certificate (type 2) as the PEM text itself,
BEGIN and END lines included, 64-character lines with LF, cut every 160
characters into fragments numbered **from 0** (certificate 1: 8 fragments,
1164 characters). No signing request (type 1) existed. The import table
(rlSslCertificateImportTable, V.100.6.1, index id . format . fragment) held
one row, 1.1.0. rlSslCertificateSave (V.100.3.0) read 1,
rlSslCertificateSaveFormat (V.100.4.0) 1 (x509) and rlSslCertificateSave2
(V.100.9.0) 2. Type 4 (certificate and private key) is never asked for and
the export table is never walked.

The app writes an import the same way: the PEM in 160-character fragments
from 0, text and createAndGo **one fragment per SET** (all of them in one PDU
answered tooBig, and so did a GET of eight export fragments, so certificates
are read one fragment a GET). Then SaveFormat 1 and the slot's save object.
A signing request is generation action 4 (generateCertificateRequest) with
the slot and the subject, read back from type 1; certificate 2 was unchanged
by it. A certificate for another key than the slot holds is refused before
anything is sent.

Tested on .253, 4 Dec 2026, spare certificate 2 only:
- `scripts/switch-test-cert-import.js` (first run): the request worked
  (993 characters), generation action 2 signed a fresh certificate for the
  same key, the fragments went in, but **rlSslCertificateSave = 2 answered
  commitFailed** ("Committing variable ...100.3 failed").
- `scripts/switch-probe-cert-save.js`: with a certificate for slot 2's key
  signed by a throwaway CA, Save = 2 again answered commitFailed, and
  **SaveFormat 1 then rlSslCertificateSave2 (V.100.9.0) = 2 installed it**.
  The self-signed certificate that was there went back the same way. So
  Save2 is slot 2's save; the app uses Save for slot 1 (it read 1 where
  Save2 read 2) with Save2 as the fallback. Slot 1 is not tested, since
  HTTPS uses it.
- `scripts/switch-test-cert-import.js` (second run, the app's own routes):
  request, a fresh certificate for the same key, then the one before it
  installed back through `/api/access/certificate/import` via "a fragment
  per SET, then format and Save2" and read back byte for byte. 11 checks
  passed, RESTORED OK.

## SSH server security (v2.28)

Read on .253 (4.1.9.92), 4 Dec 2026, `scripts/switch-probe-ssh-server.js`
(one GET per scalar, V.78.2.101 to .113; nothing under the key tables):
port 22, SSH on (1), public key sign-in off (2), RegenerateHostKey and
DeleteSelfKey read 999 (no action), DefaultKeyFlag 99 (all keys are the
switch's own default ones), public key auto-login off (2), password sign-in
on (1), SSH logging off (2). The algorithm lists are octet strings, one
octet per algorithm in order of preference: MAC 02 03 01, encryption
01 02 03 04 05 06, key exchange 01 02, host key 04 03 02 01. The octet values
are textual conventions in CISCOSB-ssh.mib (MIBs_Cat1200_1300_4.1.9.85; the
compacted oid-db.json does not keep them):
- RlSshAlgorithmMac: hmac-sha1 1, hmac-sha2-256 2, hmac-sha2-512 3
- RlSshAlgorithmEnc: aes128-ctr 1, aes192-ctr 2, aes256-ctr 3,
  chacha20-poly1305 4, aes128-gcm 5, aes256-gcm 6 (the last three are the
  @openssh.com names)
- RlSshAlgorithmKex: diffie-hellman-group16-sha512 1,
  diffie-hellman-group14-sha1 2
- RlSshAlgorithmHostkey: ssh-dss 1, ssh-rsa 2, rsa-sha2-256 3, rsa-sha2-512 4
- RlSshPublicKeyAlgorithm (RegenerateHostKey, DeleteSelfKey): rsa1 0, rsa 1,
  dsa 2, ec 3, none 999

So .253 offers MAC hmac-sha2-256, hmac-sha2-512, hmac-sha1; every cipher in
number order; key exchange group16-sha512 then group14-sha1; host key
signatures rsa-sha2-512, rsa-sha2-256, ssh-rsa, ssh-dss.

Writing a list (v2.28, `setSshAlgorithms`): one SET of the octet string to
the kind's scalar (.110 MAC, .111 encryption, .112 key exchange, .113 host
key), read back by GET. The app refuses an empty list, unknown names, a name
twice, and a list with nothing its own terminal (`ssh-algorithms.js`) speaks,
so turning off old algorithms can never lock the app's terminal out.
`scripts/switch-test-ssh-algorithms.js` drops hmac-sha1 and ssh-dss and puts
them back.

**RSA host key (v2.29, `replaceSshHostKey`).** rlSshServerRegenerateHostKey
(.104) = rsa (1) makes a new RSA host key; rlSshServerDeleteSelfKey (.106) =
rsa drops a key made on request so the switch uses one of its own again.
rlSshServerDefaultKeyFlag (.105) says which keys are the switch's own: rsa 1,
dsa 2, rsa-dsa 3, ec 4, all 99, none 100 (the app read 3 and 4 the other way
round before v2.29). Each change is one SET, never retried; the old key
cannot be brought back. The app reads the presented key by opening an SSH
connection and closing it in the key exchange, before any sign-in
(`ssh-hostkey.js`), every 2 seconds for up to 60 until it changes, and then
trusts it in known-hosts.js. It refuses first if SSH is off, or if the key
presented is not the one the app already trusts. No key table is read over
SNMP. `scripts/switch-test-ssh-host-key.js` makes a new key and goes back,
and records whether the switch's own key afterwards is the one it had before.
- **Proven** on .253 (4.1.9.92), 4 Dec 2026, 10 of 10: Regenerate = rsa took
  8 seconds to answer and the new key was presented at once; the flag went
  from 99 (all) to 2 (dsa: only the DSA key is still the switch's own).
  DeleteSelfKey = rsa took 9 seconds; the flag went back to 99, and the
  switch presented a NEW key of its own, not the one it had before. So
  neither step can bring a key back; the old one is gone either way.

## SSH Server Authentication and Engine ID (`reads/access.go`, `reads/snmpengine.go`)

Proven on .253 (C1300-24MGP-4X, 4.1.9.92) on 15 Dec 2026 with
`keys-engine-probe`, `keys-engine-probe2` and `keys-engine-pages`.

- Host keys: rlSshServerHostPublicKeyFingerprintTable (`…78.2.2.1`, INDEX
  key algorithm (1 rsa, 2 dsa) and digest format (0 MD5 hex "MD5:..", 1
  bubble babble)) reads over SNMPv2c; the public key fragments (`.78.2.1`)
  too. The key pair export table (`.78.2.8`) lists 17 RSA and 12 DSA rows,
  each of length 0 over SNMPv2c, so a key can't be saved and put back.
  Key Source comes from rlSshServerDefaultKeyFlag (rsa 1, dsa 2, both 3
  or 99). The DSA key is changed like the RSA one (`.104`/`.106` = dsa 2),
  and the fingerprint read back decides.
- Local engine ID (rlSnmpEngineID `…98.1.3.0`, state `.98.1.9.0`: none 1,
  default 2, user 3). .253 had none (reads 00 00 00 00 01). Five zero bytes
  set the default (8000000903 + MAC, running "snmp-server engineid local
  default"); 00 00 00 00 01 sets none; any other 5 to 32 bytes set a user
  ID. Refused: an empty or one-byte value (WrongLength), all ff
  (WrongValue). The app refuses the change when it reaches the switch over
  SNMPv3 itself.
- Remote engine IDs (rlInet2EngineIdTable `…98.1.6.1`, INDEX InetAddressType
  and the address with its length): ID (`.3`) and createAndGo (`.4`) in
  one PDU, IPv4 and IPv6 (running "snmp-server engineid remote <addr>
  <hex>"); destroy removes it. A new ID on an existing row is refused
  ("SNMP IP to engine id mapping already exists"), so a change destroys
  the row and makes it again. The described walk of column 3 came back
  empty on .253, so the reader walks the whole entry raw.

## MIB databases

`public/mib/oid-db.json` (C1200/C1300) and `oid-db-c1300x.json` (C1300X) are
generated from the official MIB archives. `public/mib/products.json` chooses
which file each product line uses. Both the browser and the server load the
same files. To regenerate one for a new firmware:

```bash
# 1. Parse a MIB set into a name -> OID map
python3 tools-parse-mibs.py path/to/MIBs_Cat1200_1300_x.y.z          # -> oid-map.json
# 2. Compact it into the database the app loads
python3 tools-compact-oiddb.py oid-map.json "C1300_MIBs_vX" public/mib/oid-db.json
```

The format of the files, each object's resolved type and the encodings that
say how its bytes are read, is in `docs/MIB-DB.md`.

The parser handles two traps in the MIB files:

- Inside a `SEQUENCE`, a column can be declared as `foo OBJECT IDENTIFIER,`.
  That looks like an assignment and used to swallow the next definition. A
  bare OID assignment must therefore have `::=` straight after `IDENTIFIER`.
- `DESCRIPTION` text sometimes contains an example assignment (rfc2668's
  `ifMauType`). String literals are blanked before assignments are matched.

The MIB says what the *files* define, not what a switch implements. An
unimplemented object comes back as `noSuchObject` or `noSuchInstance`.

## Drops and hardware (`switch-watch.js`, `39-drops.js`)

Read on .253 (C1300-24MGP-4X, 4.1.9.92), 3 Dec 2026, with GET, GETNEXT and
GETBULK only (`dump-tables-r3.js`, then `record-watch-r3.js` for exactly
what the reader asks).

- **Queue statistics** (V.233.2.1) have rows for the 28 present ports only
  (ifIndex 1 to 24 and 49 to 52), 8 queues each, drop precedence 1. So
  columns 4 (TxPackets) and 6 (DroppedPackets) are walked together: 224
  rows. Every drop read 0. V.233.1.0 read 0.
- **Storm control drops** are rlStormCtrlRateLimOperTable (V.77.13.1), indexed
  ifIndex.traffic (1 to 6, as the configuration table V.77.12.1). Like the
  configuration table it has a row for every one of the 416 ifIndex slots
  (a whole walk passes 4,000 rows), so the reader GETs column 2 (DropCnt,
  bytes, Counter64) for the present ports, and column 3 (LastDropTime,
  "ddmmyyyyhhmmss" by the MIB) only for a row that dropped. Every count read 0,
  so no drop time has been seen yet.
- **SFP readings** are rlPhyTestGetTable (V.90.1.2.1) rows of test types 5 to
  9 (temperature, supply, bias current, light sent, light received), with
  units in column 4 and the module's own alarm in column 5. A walk of the
  table does not list a module's rows, but a GET of them answers. On 3 Dec
  2026 .253 had a cabled SFP-10G-SR in te1/0/1. A walk of V.90 gave only the
  copper cable-test rows of ports 1 to 3. A GET of 49.5 to 49.9 answered 37
  (degree, 7), 3298500 (microVolt, 8), 3326 (microAmper, 10), -2315 and
  -9868 (milidbm, 17), each with alarm 2, matching `show fiber-ports
  optical-transceiver` (37 C, 3.25 V, 3.32 mA, 0.58 and 0.10 mW). A GETNEXT
  from .3.48 also lands on .3.49.5. Types 10, 11, 12 and 25 answered 1, 0, 0
  and 2 (units 2, alarm 1). The CLI said LOS No, but which value means what
  is not yet known, so they are not read. te1/0/2, with no module, answered
  noSuchInstance. The reader therefore GETs types 5 to 9 for each module the
  parts list below names whenever the walk gave it no readings.
- **SFP modules plugged in** are rlComponentMapperTable (V.243.1.1), the
  switch's own parts list, indexed unit.type.index. An SFP is type 5 with the
  port's ifIndex as the index, and has a row only while one is in. On 3 Dec
  2026 .253 had a Cisco SFP-10G-SR in te1/0/1 with no cable (`show
  inventory`: PID SFP-10G-SR, VID V03, SN AVA1727A59E). Over SNMP that
  module was row 1.5.49: column 4 VendorID "CISCO-AVAGO", column 5 DeviceID
  "10G BASE-SR", column 10 SerialNumber "AVA1727A59E", each padded with
  spaces. Column 9 (ProductNumber) was 7 raw bytes and column 11 (PartNumber)
  4 raw bytes, neither of them text, and the PID and VID that `show inventory`
  prints are nowhere over SNMP. The other sources say nothing about the
  module. ENTITY-MIB's te1/0/1 port row (class 10) is empty beyond its name,
  with no entity for the module. swIfTransceiverType (V.43.1.1.7) is 2 on
  all four te ports, filled or not. MAU-MIB has no rows for them.
  rlPhyTestGetTable has no rows for ifIndex 49 to 52 (`show fiber-ports
  optical-transceiver` printed N/A for each). ifOperStatus is down(2), the
  same as an empty port.
- **SFP modules on a stack, and the PID** (9 Dec 2026, `lab sfp-probe`, read
  only). .253 as a stack had a Cisco SFP-10G-SR in te1/0/1 (row 1.5.49) and
  in te2/0/1 (row 2.5.101), both ports in use for stacking. Stacking ports are
  not in rlifPresentTable, so the page's port list cannot name them; IF-MIB
  ifName (te1/0/1, te2/0/1) can, so the reader GETs it for each module's port.
  ProductNumber (column 9) and PartNumber (column 11) differ between the two
  identical modules (66b40c6d558fac / 07b0eeb6919de5, 0b8f8996 / 31cd02e0),
  so neither holds the PID. A walk of mib-2 (89,557 objects) found no value
  holding "SFP-10G", "GLC-", the PID or a serial number. A walk of
  enterprises (149,706 objects) found none either, though it also missed the
  serial numbers the parts list holds, so that walk ended early. The PID
  `show inventory` prints is still not found over SNMP.
- **Hardware tables** are rlSysmngTcamAllocationsTable (V.204.1.1.1), indexed
  by the profile name (length-prefixed) and the pool (router 1, iscsi 2,
  voip 3, misc 4): tcam0/misc 122 in use of 938 (36 set by configuration),
  tcam1/router 8 of 132 (36 kept at least). rlSysmngResourceTable
  (V.204.2.1.1, by route type 1 to 9): IPv4 8 of 896 routes, IPv6 0 of 224,
  non-IP 36 of 938. Columns 8 to 11 are next hops (991 at most, 2 in use) and
  are not shown. rlSysmngResourcePerUnitTable (V.204.5) repeats the same per
  unit and is not read.

## Stacks (`go/internal/health/stack.go`, `33-shell.js`, `11-panel-bodies.js`, v2.87)

Read-only recording of .253 as a stack of two C1300-24MGP-4X on firmware
4.1.9.92, 8 Dec 2026 (the lab test `stack-record`, kept as
`test/fixtures/live/switch-stack-agent.json`):

- Every unit has 52 ifIndexes: unit 1 is 1-52, unit 2 is 53-104 (gi2/0/1 is
  53, te2/0/1 is 101). IF-MIB lists all eight possible units (up to 416);
  `rlifPresentTable` keeps the absent units' rows as notPresent, and the
  collection drops them as before. A port's bridge port is still its
  ifIndex, so every port list bitmap works unchanged.
- The ports in use for stacking are not in `rlifPresentTable` at all
  (te1/0/1-2 and te2/0/1-2 here), so they never show as ports. IF-MIB
  `ifName` still names them.
- `rlPhdStackTable` has one row per fitted unit (product, software, MAC).
  `rlPhdModuleTable` gives each unit's role (`rlPhdModuleRole`: 2 controller,
  the active unit; 3 backup, the standby) and first ifIndex. Its first index
  arc was 1 for both units, so the unit is taken from the starting port's
  name.
- `rlCascadeTable` (by ifIndex) gives each stacking port's state (the MIB's
  CascadePortState: 3 active, 2 down), speed and the unit and port at the
  other end: te1/0/1 to te2/0/1 at 10G here. `rlStackTopology.0` is 1, chain.
- `rlPhdUnitEnvParamTable` (by unit) gives each unit's temperature with its
  own warning and critical thresholds (74/79 °C on unit 1, 112/116 °C on
  unit 2), its supply, fan and uptime. `rlEnvMonFanStatusTable` and
  `rlEnvMonSupplyStatusTable` name their rows per unit (fan1_unit2).
- entPhysical indexes carry the unit in their top bits (unit << 26):
  sensors 68420481-5 are unit 1's, 135529345-9 unit 2's.
- PoE: `pethMainPseTable` has a row per possible unit (8); the two real ones
  are 375 W each, so the budget shown is 750 W. `pethPsePortTable` is indexed
  unit.ifIndex (2.53 is gi2/0/1).
- Firmware: `rndImageInfoTable` and `rndActiveSoftwareFileTable` answer for
  unit 1 only on the stack; the units share one image.

### More stack reads and the stack's actions (`reads/stack_write.go`, v2.88)

Same stack and firmware, 8 Dec 2026 (the read-only recording and the lab
test `stack-actions`):

- Reads: `rlPhdUnitGenParamTable` (by unit) gives the serial, hardware
  version and boot version (2.0.18 on both units);
  `rlPhdUnitEnvParamFan1Speed` is the fan in rpm (2250 and 2025), not a data
  rate as the formatter reads the name; `rlPhdUnitStackPortTable` (unit.ifIndex)
  lists the ports that can stack (te N/0/1-4); `rlStackActiveUnitIdAfterReset`
  (by the unit's number now) is its number after its next restart.
- Flash a unit's lights: `rlPhdPhyLedStackUnit`, `rlPhdPhyLedPattern` 1
  (blink) and `rlPhdPhyLedTimeout` (2-60 s) in one PDU. The switch takes it;
  `rlPhdPhyLedTimeRemaining` reads the seconds left and is 0 once they run out.
- Renumber: `rlStackActiveUnitIdAfterReset.2` = 8 was taken and read back,
  then put back to 2. It was not left in place across a restart.
- Restart one unit: `rlPhdStackReloadUnit` = 2 restarted unit 2 only. The
  stack kept answering through the active unit, and unit 2 was back as
  standby after about 90 s.
- Make a unit active: `rlPhdForceControllerUnit` = 2. The switch stopped
  answering for parts of the next 6 minutes (unit 1 restarted) and settled
  with unit 2 active and unit 1 standby. Moving it back to unit 1 took about
  2 minutes. Nothing was lost from the running configuration.
- `rlIfClearStackPortsCounters` (`.101.54.16.0`, TruthValue, read-write in
  the MIB) is refused: NotWritable, "Set function was not bound to variable".
  Tried with the value 1 (true) only, the one value that asks for the clear.
  The MIB supports it; this firmware has no setter for it. The app does not
  offer it; `stack-actions` tries it each run and says whether that changed.
  The stacking ports' IF-MIB counters read 0 octets in, so they carry no
  traffic counts to clear.
- Stack order: built in v2.98, see below.

### Stack ports and automatic numbering (v2.89)

Same stack and firmware, 8 Dec 2026 (the lab test `stack-probe`, after Joe
chose te1 and te3 for both units in the switch's web page):

- `rlCascadeAdminIndexList` (`rlCascadeAdminTable`, by unit; "after reset"
  in the MIB) read 00000000000003000000000000000000 with te1 and te2 chosen,
  and 00000000000005000000000000000000 with te1 and te3. It is a bit map of
  the unit's own port numbers, the lowest bit of each byte first: port p is
  bit p-1 (te1 is port 49, bit 48, byte 6 bit 0). Unit 2 uses the same bits
  for its own te1 to te4 (ifIndex 101 to 104), so the ifIndex is the unit's
  first ifIndex (`rlPhdModuleStartingPort`) plus the bit.
  `rlCascadeSupportedPortList` in the same table is an ordinary PortList
  (highest bit first, by ifIndex): f0 in byte 6 on unit 1, 0f in byte 12 on
  unit 2.
- `rlCascadeAdminUnitId` 0 means every unit, by the MIB; the app sets each
  unit's row instead, all in one PDU.
- `rlStackActiveUnitIdAfterReset` took 0 and read it back: 0 is the auto
  setting in the MIB's range (0..255). Joe: unit numbers must all be
  different, or all auto; two units on one number do not form a stack.
- The locator's lights are green (Joe, at the switch). The app only sets the
  pattern (blink); there is no colour object to set.

### Stack order (v2.98)

Same stack, firmware 4.1.9.92, 9 Dec 2026 (lab tests `stack-probe --order`
and `stack-actions`, section 3d):

- `rlPhdStackOrderTopUnit` (`.101.53.16.0`) and `rlPhdStackOrderBottomUnit`
  (`.101.53.17.0`) read 0 and 0 (not set). Setting top 2 and bottom 1 is
  accepted, together in one PDU or one at a time, and reads back; 0 and 0
  put back is accepted too. The app reads them into `stackOrder`: a top
  unit set on the switch starts the stack picture, which otherwise follows
  the stack cables (v2.99). Since v2.99 the app does not set them (Joe: not
  needed). The one-off lab probe that tried them (`stack-probe --order`)
  was removed in the 15 Dec 2026 cleanup; it is in git history.
- Setting them changes nothing else that SNMP shows: `rlPhdStackOrderTable`
  (`.53.6`) stays empty and `rlPhdStackOrderPermutation` (`.53.18.0`) stays
  `01 02 ff 00`.
- `rlPhdStackReorder` (`.53.7.0`) = 1 and a write of the permutation
  (`02 01 ff 00`) are both refused: NotWritable, "Set function was not bound
  to variable". The MIB has them read-write; this firmware has no setter.
  The app does not use them.


## PoE power over time on a stack (`collector/probe.go`, v2.103)

`pethMainPseTable` has one row per PSE group, and a stack has a group for each
unit: the recorded two-unit stack (.253, 4.1.9.92) answers eight rows, groups
1 and 2 at 375 W and groups 3 to 8 at 1 W with oper status faulty(3) and 0 W
drawn (the units not fitted; `dropSmallPse` already leaves them out of the
budget). The 30-second probe used to GET `pethMainPseConsumptionPower.1` only,
so on a stack the history counted unit 1 alone every 30 s and both units at
each full read (which adds every row), and the PoE graph jumped between the
two. The probe now walks the column (one GETBULK, at most 8 rows) and records
the total. The read-only lab probe `poe-total-probe` checked it on the switch
(removed in the 15 Dec 2026 cleanup; it is in git history).

## IPv6 first hop security (`reads/fhs.go`, `44-fhs.js`, v2.105)

`CISCOSB-IPV6FHS-MIB` (`rlIpv6Fhs`, `1.3.6.1.4.1.9.6.1.101.215`), proven on .253
(C1300-24MGP-4X, 4.1.9.92) on 13 Dec 2026 with `fhs-probe` and the `fhs` lab
test (43 of 43 checks, RESTORED OK).

- Groups: 1 first hop security, 2 ND inspection, 3 RA guard, 4 neighbor binding
  integrity, 5 DHCPv6 guard, 6 IPv6 source guard. In each, `.6.1` row 1 holds the
  VLANs the feature is on for, as four 128-byte bit lists (columns 2 to 5: VLANs
  1-1024, 1025-2048, 2049-3072, 3073-4094). Writing the whole list back with one
  bit changed is taken, and reads back. With a feature on, the running config
  shows it under `interface vlan N`.
- One GET of all 24 lists is too big for the switch's answer (`tooBig`). The app
  reads one feature (four lists) per GET.
- Built-in policies: `port_default` and `vlan_default` in each feature (source
  guard: `port_default` only); `vlan_default`'s VLAN lists are all ones. Writing a
  policy's own VLAN list back is refused with "Policy port_default cannot be
  attached". (Policies and VLAN attachments are editable since the change below.)
- Switch-wide settings (each set in its own PDU, read back): -1 is "inherit" and
  only appears in policies; -2 is "no limit" for the binding limits and the
  minimum ND security level and the DHCPv6 preference range. RA guard hop limits
  use 0 for off; RA flags 0 off, 1 must be off, 2 must be on; router preference
  0 off, 1 low, 2 medium, 3 high. The app refuses a minimum above its maximum
  before sending anything, and raises the maximum first when both go up.
- `.1.10` (clear the per-port counters, 0 = all ports) and `.1.12` (clear the
  error counters, true) are taken. The per-port counters (`.1.8`, 41 columns,
  one row per port) are read only while a feature is on, and only for present ports.
- With RA guard, ND inspection and neighbor binding on for VLAN 1 for 30 s, no
  bindings appeared in `.4.7`: the lab has no IPv6 hosts on that VLAN, so the
  binding and prefix tables are proven empty, not proven with rows.

### Policies, attachments and FHS Status (`fhs_attach_write.go`, `fhs_active.go`)

Proven on .253 (4.1.9.92) on 15 Dec 2026 with `fhs-attach-probe` (phases 1 and 2,
RESTORED OK, unsaved 2 before and after, pre-existing) on gi1/0/4 (ifIndex 4) and a
throwaway VLAN 3990.

- Policy tables `.N.1` are indexed by the name as IMPLIED octets (no length byte).
  RowStatus is column 3 (FHS, source guard), 6 (ND), 13 (RA), 7 (binding), 9
  (DHCPv6). `createAndGo` alone makes a policy in every feature; the settings can
  ride in the same PDU. Deleting a policy that is attached to a VLAN is accepted.
- A policy's VLAN lists (`.N.5`, four 128-byte lists) and the per-VLAN rows
  (`.N.4`, index VLAN, column 2 the name) are one record: setting `.5` makes the
  `.4` row and clears that VLAN from `vlan_default`'s lists. A VLAN takes one
  policy per feature: attaching a second policy to it moves the VLAN. VLAN
  attachments show in the running config under `interface vlan N`.
- Port attachments `.N.2` are indexed ifIndex then the IMPLIED name, with four VLAN
  lists (columns 3-6) and RowStatus 7. `createAndGo` alone covers every VLAN: parts
  1-3 all ones, part 4 all ones ending `fc` (VLANs 4095 and 4096 clear). Lists and
  `createAndGo` in one PDU are taken; `createAndWait` with the lists is refused
  (WrongValue), then lists and `active` are taken. A built-in policy on a port is
  refused ("Policy vlan_default cannot be attached").
- **A port attachment made over SNMP does not show in the running config text**
  on .253, in all five forms tried (one PDU; create alone; create then lists;
  createAndWait, lists, active; and with a VLAN attachment present), though the
  switch applies it (the active table shows the port policy). A CLI-made one does
  show there, with the same SNMP row bytes. **It is still kept:** `fhs-port-persist`
  on .254 (15 Dec 2026) attached RA guard and DHCPv6 guard policies to gi1/0/4
  over SNMP, saved, rebooted (back in 166 s), and both attachments were still
  there; the test then removed them and saved (RESTORED OK). TFTP from .254 to the
  lab PC did not arrive (its copies come from 192.168.10.1, see "Fetching
  configuration"), so .254's config text was not read. The app keeps port
  attachments editable with no warning.
- FHS Status reads the active tables `.N.7` (neighbor binding: `.4.9`; `.4.7` is the
  binding table), index ifIndex.VLAN: column 3 the port policy, 4 the VLAN policy,
  then value and "from" pairs (1 default, 2 global, 3 VLAN policy, 4 port policy).

## STP global and bridge settings, LLDP Properties and Port Settings link fields

Proven on .253 (C1300-24MGP-4X, 4.1.9.92) on 14 Dec 2026 with the
`page-settings` lab test (45 of 45 checks, RESTORED OK, nothing saved, no reboot). The running
config had unsaved changes before the test (pre-existing) and after.

- STP global (`rlStp` `.57.2`): `.25` loopback guard and `.21` BPDU handling
  while STP is off (TruthValue: 1 filtering, 2 flooding) are taken and read back.
  `dot1dStpPathCostDefault` (`17.2.18`: 1 short, 2 long) is taken.
- Bridge timers (`17.2.12` max age, `.13` hello, `.14` forward delay) are in
  hundredths of a second. The app holds the 802.1D rule
  2 x (forward delay - 1) >= max age >= 2 x (hello + 1) itself, against the
  current values, before sending (a max age of 40 is stopped by the app; what
  the switch answers to it was not tried). All changed timers go in one PDU:
  max age 18 with forward delay 14, from 20 and 16, is taken in one PDU.
- STP per port (`rlStpPort` `.57.2.13.1`, indexed by bridge port): column 9 root
  guard (TruthValue) and column 4 BPDU handling (0 flooding, 1 filtering,
  2 use global) are taken.
- LLDP (`lldpConfig` 1.0.8802.1.1.2.1.1): `.1` TLV advertise interval 5-32768,
  `.2` hold multiplier 2-10, `.3` reinit delay 1-10, `.4` transmit delay 1-8192,
  `.5` notification interval 5-3600. The app stops a transmit delay above a
  quarter of the advertise interval before sending (802.1AB rule; the switch's
  own answer was not tried). Interval 40 with delay 10 is taken in one PDU. `rlLldp`
  `.110.1.1.3` frames handling while LLDP is off (1 filtering, 2 flooding),
  `.110.1.1.5` chassis ID (4 MAC address, 7 host name) and
  `lldpXMedFastStartRepeatCount` (Unsigned32, 1-10) are taken.
- Port Settings link fields (`swIfTable` `.43.1.1`, by ifIndex):
  - `.45` preference mode (1 master, 2 slave) and `ifLinkUpDownTrapEnable`
    (1 on, 2 off) are taken.
  - `.40` auto advertisement is a 3-byte bit list (bit 0 = default / max
    capability, then 10 half, 10 full, 100 half, 100 full, 1000 full, ...). The
    switch's own value on a port is `bd0000` (default plus every speed the port
    has, `.46` = `3d0000`). Writing `800000` (default alone) is taken and reads
    back as `bd0000`. A single speed (`050000`) is taken and reads back as sent.
    `.41` (operational advertisement) reads `400000` (unknown) while the link is down.
  - `.5` back pressure (1 on, 2 off): refused with GeneralError while EEE is on
    for the port ("EEE Enable prevents executing BackPressure Enable"). With
    EEE off on the port, back pressure 1 and back to 2 are taken. The app
    locks the field with that reason while the port's EEE is on.

## Statistics under Watch (`reads/stats.go`, `health/collect.go`, `45-statistics.js`)

From the full OID survey of .253 (C1300-24MGP-4X, 4.1.9.92, 11 to 13 Dec 2026),
read with GET and GETNEXT only. These are the switch web page's Status and
Statistics readings and its QoS Statistics; the app shows each on its own page
under Watch > Statistics, named as the switch names it.

- **Port Utilization** is not a table on the switch. The app works it out from
  ifHCInOctets and ifHCOutOctets (ifXTable 6 and 10, read in the interfaces walk as
  rlifPresent columns 28 and 32) of two full reads: change in bytes × 8 over the
  seconds between them, over ifHighSpeed. A counter that went back, or a port with
  no speed, shows no value.
- The `statistics` lab test (14 Dec 2026) read /api/stats/status against direct
  GETs of ifHCInOctets, ifHCInUcastPkts, ifHCOutOctets and etherStatsPkts: each
  app value was at or just below the switch's own. .253 then listed 52 ports and
  Po1 (53 interface rows), and Port Utilization came back for 54 interfaces.
- **Interface** is ifXTable columns 6 to 13 (64-bit octets and unicast,
  multicast and broadcast packets, in and out). Every table here answers for the
  whole ifIndex space (424 rows), so the reader GETs the present ports and Po1 to
  Po8 (ifIndex 1000 up) instead of walking.
- **Etherlike** is dot3StatsTable columns 3, 4, 8, 9, 13 and 16 with
  dot3PauseTable 3 and 4 (pause frames in and out).
- **RMON Statistics**: etherStatsTable (RMON-MIB) has one row per interface,
  indexed by the ifIndex itself; column 2 (the data source) is ifIndex.N. The
  reader keeps a row only when that holds.
- **802.1x EAP** is ieee8021XEapolStatsTable (1.3.111.2.802.1.1.15.1.5.1.1),
  one row per port, read only while dot1xPaeSystemAuthControl.0 is 1. The last
  frame's source (column 12) reads all zeros when no frame came; the app shows
  nothing then.
- **GVRP** is rlPortGvrpStatisticsTable (V.64.4.1, columns 1 to 6 received, 7 to
  12 sent) and rlPortGvrpErrorStatisticsTable (V.64.5.1), by bridge port. Both
  are empty while dot1qGvrpStatus.0 is 2 (off, as on .253), so the reader skips
  them and the page says GVRP is off. The `statistics` lab test (14 Dec 2026)
  turned GVRP on, then also dot1qPortGvrpStatus for port 1: both tables stayed
  empty (no GVRP neighbour in the lab), so the rows are Empty, not proven.
- **sFlow Statistics**: rlSflowInterfaceStatisticsTable (V.147.1.1) has 416 rows,
  index 11.ifIndex OID.port. The reader GETs columns 2 and 3 (packets sampled,
  datagrams sent) for the present ports only. The sFlow pane under Monitor uses
  the same read.
- **Buffer Statistics** come from the capture points the app already reads: the
  buffer size is in MB and the used size in KB, so 20 MB shows as 20,480 KB, as
  the switch's page does.
- **QoS Statistics**: rlQosSinglePolicerStatisticsTable (V.88.35.2.1, by ifIndex
  and policer) and rlQosAggregatePolicerStatisticsTable (V.88.35.3.1) are empty in
  basic QoS mode; the switch's page then says the device is not in advanced mode,
  and so does the app. Rows with counters are not proven yet (rule 5).

## Administration pages (`reads/admin.go`, `45-admin.js`)

System Settings, Console Settings, Time Range and Recurring Range, proven on .253
(C1300-24MGP-4X, 4.1.9.92) on 14 Dec 2026 with the `admin-pages` lab test (17 of
17 checks, RESTORED OK, nothing saved).

- Console (`CISCOSB-rs232`): `rlRs232AutoBaudRateStatusAfterReset` (`.104.3.0`, 1 on,
  2 off) and `rlRs232BaudRate` (`.104.4.0`, 3 9600, 4 19200, 5 38400, 6 57600,
  7 115200). Off and a speed in one PDU is taken; running then shows
  `line console` / `speed 9600`. Auto back on is one varbind.
- Location and contact: `sysLocation` and `sysContact`, one PDU each.
- Host name: `sysName` set by hand is taken, and the switch keeps it in
  `rlSysNameTable` row 3.1 (static). The switch holds that static row even for
  its default name (`rlDefaultSysName`, `.1.21.0`, "switch" and the last three
  bytes of its MAC address), so the app calls the name user defined only when it
  differs from the default. Destroying row 3.1 empties the table and `sysName`
  but leaves `hostname <name>` in the running config, so the page's Use Default
  sets `sysName` to the default name instead, which running then shows.
- Time ranges (`CISCOSB-tbi`, `.145`): `rlTBITimeRangeTable` is indexed by the
  name (IMPLIED, no length byte); the absolute start and end are text
  `"MM DD YY HH:MM"` (year 0-99 for 2000-2099), empty for immediate and infinite.
  createAndGo with the start and end in one PDU is taken; changing both to empty
  is one PDU. `rlTBIPeriodicTable` is indexed by the name, the weekday list
  (BITS, Monday 0x80 to Sunday 0x02, one byte), the start and the end, each with
  a length byte. The start and end are `"D HH:MM"`: D 1 Monday to 7 Sunday for
  `periodic mon 08:00 to fri 17:30` (with an empty list, written as one zero
  byte), or 0 with the days in the list for `periodic list 09:00 to 12:00 sat sun`
  (list 0x06). A row is made by createAndGo on its RowStatus (column 5) alone and
  deleted by destroy; deleting the time range takes its recurring ranges.
- A configuration-line merge over TFTP reports "did not finish in 30 s" on this
  firmware although the switch fetched and applied the file.

## MAC Address Tables pages (`reads/mactables.go`, `46-mactables.js`)

Dynamic Address Settings and Reserved MAC Addresses, proven on .253
(C1300-24MGP-4X, 4.1.9.92) on 14 Dec 2026 with the `mactables-pages` lab test (18
of 18 checks, RESTORED OK, nothing saved).

- Aging time: `dot1dTpAgingTime` (BRIDGE-MIB), with the range the switch reports
  in `rldot1dTpAgingTimeMin`/`Max` (`.57.7.1.0`/`.2.0`, 10 and 375). One varbind;
  running shows `mac address-table aging-time 120`.
- Reserved MAC addresses (`CISCOSB-SpecialBpdu-MIB`, `rlSpecialBpduTable`,
  `.144.1.1`): the index is the MAC address (6 bytes), the encapsulation (1 all,
  2 Ethernet V2, 3 LLC, 4 LLC-SNAP) and the protocol id as five bytes with no
  length byte. A two-byte EtherType or LLC DSAP/SSAP goes in the first two of the
  five (`2.136.181.0.0.0` for 0x88b5); in the last two the switch answers
  "The protocol ID is out of range". A SNAP id fills all five; "all" is five zeros.
  createAndGo with the action (column 4, 1 bridge, 2 discard) in one PDU is
  taken; createAndGo alone is refused ("Incompleteness error ... missing").
  The action changes alone; destroy deletes. Running shows
  `bridge multicast reserved-address 01:80:c2:00:00:0f ethernet-v2 88b5 discard`.
- `rlSpecialBpduHwTable` (`.144.2.1`) answers for 01:80:c2:00:00:00 to :2f with
  the hardware's action (1 forward, 2 drop, 3 trap); the app doesn't show it.
- A merge of `bridge reserved-address 0180.c200.000f ...` lines (the older CLI
  form) made no rows.

## MSTP pages (`reads/mstp.go`, `47-mstp.js`)

MSTP Properties, Instance Settings, Interface Settings and VLAN to MSTP Instance,
proven on .253 (C1300-24MGP-4X, 4.1.9.92) on 14 Dec 2026 with the `mstp-pages`
lab test (15 of 15 checks, RESTORED OK, nothing saved), after two `mstp-probe`
runs. Everything is in `rldot1sMstp` (CISCOSB-bridgemibobjects, `.57.6`).

- Two configurations, active and pending. The region name (`.11.0`), revision
  (`.12.0`) and each VLAN's group (`rldot1sMstpPendingGroup`, `.6.1.3.<vid>`) are
  set in the pending one; `rldot1sMstpPendingAction` (`.13.0`) 1 copies pending to
  active, 2 active to pending. The switch answers the SET at once and copies a
  moment later, so the app waits until the active and pending digests (`.16.0`,
  `.17.0`) are equal before the next step. Max hops (`.3.0`) is set directly.
- An instance is a row of `rldot1sMstpSwInstanceTable` (`.18.1`, indexed by the
  instance's number, 1 to 4094): createAndGo on its status (column 3) alone makes
  it, and column 2 reads the internal number the switch gave it (1 for the first,
  whatever its number). The instance (`.1.1`), instance port (`.2.1`) and
  instance VLAN (`.15.1`, db 1 active, 2 pending) tables then hold rows under the
  instance's **number**, not the internal one; their SwId column reads 0.
- A VLAN's group is the instance's number: a group with no instance of that number
  is refused ("MSTP instance 1 does not exist"), and so is group 0 while no
  instance exists ("Wrong MSTP instance number 0, valid instance: 1-16"). With
  the instance there, pending group 0 and a copy take the VLAN back to the CIST.
- Destroying an instance is refused while the active configuration still maps a
  VLAN to it ("MSTP instance 5 has associated Vlans"); after the copy it is taken,
  and the instance's rows and its port settings go with it.
- `rldot1sMstpInstancePriority` (`.1.1.12.<number>`) and the instance port
  priority (`.2.1.3`) and admin path cost (`.2.1.12`) are writable. Under the
  internal number the priority answers NotWritable ("Get function was not bound
  to variable ...57.2.2"), because that row doesn't exist.
- The instance port table has a row for each of the 424 bridge port numbers; the
  app reads only the ports the switch has.
- Running shows `spanning-tree mst instance 5`, and under
  `spanning-tree mst configuration` the lines `name …`, `revision …` and
  `instance 5 vlan 11`, but only while the mode is MST (an instance line stays in
  other modes).

## CDP pages (`reads/cdp.go`, `48-cdp.js`)

Interface Settings, CDP Local Information and CDP Statistics, proven on .253
(C1300-24MGP-4X, 4.1.9.92) on 14 Dec 2026 with the `cdp-pages` lab test on
gi1/0/4 (10 of 10 checks, RESTORED OK, unsaved 2 before and after, nothing saved).

- A port's CDP is `cdpInterfaceEnable` (CISCO-CDP-MIB `.1.1.1.1.2.<ifIndex>`,
  1 on, 2 off). The three "Syslog mismatch" choices are port lists in rlCdp
  (`…101.137`): `.3.0` duplex, `.10.0` voice VLAN, `.11.0` native VLAN, one bit
  per ifIndex (bit 1 of byte 0 is port 1). The app flips one bit and writes the
  whole list back; the read-back decides.
- The global switches for the same three logs are `.13.0`, `.14.0` and `.15.0`;
  the pages only show them.
- What the switch sends by CDP on a port is `rlCdpTlvTable` (`.16.1`, by
  ifIndex), read one port at a time when the page asks. The addresses are
  InetAddress with their type in the column before. On .253 the third address
  is not IPv4 and came through as raw bytes (most likely IPv6), so the app
  formats each address by its type and length (IPv4, IPv6, zoned) and shows
  anything else as hex.
- Per-port counters are `rlCdpInterfaceCountersTable` (`.19.1`): v1, v2 and
  total in and out, illegal checksum, other errors and "max neighbours
  exceeded". `rlCdpCountersClear` (`.5.0`) = 1 clears every port;
  `rlCdpInterfaceCountersClear` (`.20.0`) = an ifIndex clears that one port.
- Running shows `no cdp enable` and `no cdp log mismatch duplex|native|voip`
  under the interface for the settings that differ from the default.

## DHCP Server, Option 82 and UDP Relay pages (`reads/dhcpserver.go`, `49-dhcp-server.js`)

Decoded on .253 (C1300-24MGP-4X, 4.1.9.92) on 15 Dec 2026 with the
`dhcpsrv-probe` and `dhcp-server-pages` lab tests, all in 198.51.100.0/24
(a documentation range) so nothing was handed out on the lab network.

- The DHCP server lives in rsDHCP (`…101.38`): `rlDhcpSrvEnable` `.30.0`,
  `rlDhcpSrvExists` `.31.0`, `rlDhcpSrvMaxNumOfClients` `.33.0` (1024 on .253).
  Turning it on is refused while any interface is a DHCP client: "DHCP server
  cannot be configured. To enable the DHCP server, remove DHCP clients on all
  interfaces." The lab's management address comes by DHCP, so the test only
  proves the refusal reaches the page; it never changes the client.
- Every table here is indexed by a name, length-prefixed (`NameIndex`).
  The switch answers GETNEXT on these tables out of OID order (a walk of the
  pool table after a CLI change returned one excluded range's first column
  and missed a pool), so the app reads them with `looseRows`: a GETNEXT chain
  that keeps every row it has not seen and stops on a repeat, then a GET of
  the columns.
- Network pools are `rlDhcpSrvDynamicTable` (`.46.1`): 2 from, 3 to, 4 mask,
  5 lease (Gauge32 seconds, 4294967295 is infinite), 9 the options row's name,
  10 RowStatus, 13 addresses in use. createAndGo works with the range in the
  same PDU.
- An excluded range is a row of the same table named
  `<start>-<end>`, lease 0 and mask 255.255.255.255; that is how the CLI's
  `ip dhcp excluded-address` shows over SNMP. The app makes them the same way,
  and running then shows `ip dhcp excluded-address <start> <end>`.
- A pool's or host's options are `rlDhcpSrvConfParamsTable` (`.47.1`) under the
  same name: 2 next server, 3 its name, 4 boot file, 5 routers, 6 time
  servers, 7 DNS, 8 domain, 9 NetBIOS servers, 10 node type (1 b, 2 p, 4 m,
  8 h; 8 is the default), 14 RowStatus, 15 auto default router (1 on). The
  address lists are text with `;` between. The row must be made (createAndGo
  alone) before its pool or host, and its routers are refused ("Pool name X
  is not exist") until the pool or host exists, so the app makes the row,
  then the pool, then sets the options; if the options fail a new pool goes
  again with its row. A CLI-made pool with a router still reads auto default
  router 1.
- Static hosts and bindings are `rlDhcpSrvIpAddrTable` (`.45.1`, index the
  address): mechanism (col 6) 1 static, 2 automatic, 3 dynamic; a static host
  has its name in col 8 (pool) and col 9 (options row), identifier type 1 MAC
  (col 3, 6 bytes) or 2 client identifier, lease col 11, state col 12, age
  col 7. Changing a host's address makes the new row before the old one goes.
- Pool options are `rlDhcpSrvOptionParamsTable` (`.57.1`, index name then
  code): 3 type (1 boolean, 2 integer, 3 ASCII, 4 IP, 5 hex, 6 IP list),
  4 value as text, 5 description, 6 RowStatus. The switch fixes the type of
  the well-known codes (`dsrvCodeTypes`, from the survey); option 150 must be
  an IP list ("code 150 must be from other type"), and the page offers only
  the allowed type.
- UDP relay is `rsUdpRelayTable` (`…101.42.1.1`, index port, source, then
  destination). "All IP interfaces" is the source 255.255.255.255. Only
  createAndGo with `rsUdpRelayUserInfo` (col 5) = 0 in the same PDU is taken.
  Running shows `ip helper-address all <dest> <port>`; `no ip helper-address
  all <dest> <port>` did not remove it on 4.1.9.92, destroying the row does.
  Ports 67 and 68 belong to DHCP Relay and the app refuses them.
- Option 82: `rlIpDhcpOpt82InsertionEnable` (`…101.112.1.8.0`) and row 1 of
  `rlIpDhcpOpt82SuboptionConfigTable` (`.112.5.2.1`): 2 and 4 the circuit-ID
  and remote-ID payload lengths (the switch works them out), 3 and 5 the
  templates (`$int-ifindex$$vlan-id$` and the like), 6 numeric token format
  1 hex, 2 ASCII. Running shows `ip dhcp information option …` lines.

## Multicast pages (`reads/multicast.go`, `multicast_router.go`, `49-multicast.js`)

Properties, Multicast Router Port, Forward All, Unregistered Multicast, IGMP
and MLD Interface Settings and IGMP and MLD Proxy. Decoded on .253
(C1300-24MGP-4X, 4.1.9.92) on 15 Dec 2026 with the `multicast-probe` read-out,
all over SNMP, put back each time.

- Bridge Multicast Filtering Status is `rlMacMulticastEnable` (`…101.55.1.0`,
  1 on, 2 off); running shows `bridge multicast filtering`.
- Each VLAN's forwarding method is `rlBrgMulticastInetManagerTable`
  (`…101.117.2.1`, INDEX {1 IPv4 | 2 IPv6, VLAN}), column 3: 1 MAC group,
  2 IP group, 3 source specific IP group. A plain SET works; running shows
  `bridge multicast mode ipv4-group` under the VLAN and
  `bridge multicast ipv6 mode ip-src-group`. Column 4 (in use) reads 3 on every
  VLAN while filtering is off, so the pages don't show it. The older table
  `…117.1.1` mirrors IPv4.
- Multicast router ports are `rlIgmpMldSnoopVlanTable` (`…101.55.5.5.1`, same
  index): column 10 learned, 11 static, 12 forbidden. The switch sends empty
  lists; a one-byte SET is taken and reads back 126 bytes. A port leaves one
  list before it joins the other.
- Forward All is `dot1qForwardAllTable` (Q-BRIDGE `…17.7.1.2.4.1`, by VLAN):
  column 1 every Forward All port (read-only, a static port shows there too),
  2 static, 3 forbidden.
- Unregistered Multicast is `rlMacMulticastUnregFilterEnable`
  (`…101.55.4.1.0`): one 126-byte port list, a bit set for Filtering.
- The IGMP and MLD router settings are MGMD-STD-MIB's
  `mgmdRouterInterfaceTable` (`1.3.6.1.2.1.185.1.2.1`, INDEX {ifIndex,
  1 IGMP | 2 MLD}). The switch has rows only for an interface whose settings
  were set (CLI `ip igmp …` lines make them too); every other interface runs
  the defaults. createAndGo alone makes a row with the defaults: query interval
  125 s (column 4), version 3 (6), max response 100 tenths (7), no proxy (12),
  robustness 2 (14), last member interval 10 tenths (15). Each column takes a
  Gauge SET. The version is RFC 5519's: an MLD row's 2 is MLDv1 and 3 MLDv2.
  Destroy (6) removes the row. The app makes the row first when the interface
  has none and destroys it again if the settings are refused.
- The proxy is on while `rlIpmRouterEnable` (`…101.46.1.0`; MLD
  `rlIpmv6RouterEnable` `.46.8.0`) is 3 (igmp-proxy; 1 off, 2 PIM). A
  downstream interface is a router row whose column 12 names the upstream
  ifIndex: createAndGo with column 12 in one PDU works, 12 = 0 takes it out.
  Its Downstream Protection is `rlMgmdInterfaceExtTable` (`…101.225.1.1`, same
  index) column 18: -1 use global, 1 enabled, 2 disabled; it reads -1 again
  once the upstream is cleared.
- Not in 4.1.9.92's agent (noSuchObject): the global Downstream Protection and
  SSM settings (`…225.2` to `.5`), the Multicast TTL Threshold and the IPv4
  and IPv6 MRoute tables. The pages say so instead of showing them.
- A VLAN's ifIndex is 99999 + the VLAN ID (VLAN 1 is 100000), as elsewhere.

## IPv4 routing pages (`reads/iprouting.go`, `49-iprouting.js`)

RIPv2, Access List, ARP Proxy, Policy Based Routing and IPDT. Seen on .253
(C1300-24MGP-4X, 4.1.9.92) by `iprouting-probe` on 15 Dec 2026, and in the
OID survey of 11-12 Dec 2026.

- As found: RIP off (`rsRipEnable` 2), ARP proxy off (`rsArpProxy` 2),
  `ipLeakStaticToRip` 2, IPDT on globally (`.251.1` 1) with probe count 3,
  interval 30 s, delay 0, `rsMaxIpv4PbrRoutes` 12. The RIP, standard access
  list, route map, PBR, IPDT auto source and IPDT mapping tables were empty.
  `rlIpStdAclFreeAceIndex` was 18 on 11 Dec and 21 on 15 Dec.
- IPDT globals (`.251.2`, `.3`, `.4`) each take a plain SET (5, 90, 7 tried) and
  read back.
- IPDT per port (`.251.6.1`, ifIndex): enabled (col 2, TruthValue), maximum hosts
  (3), probe count (4) and interval (6) went in one PDU and read back, with the
  "user defined" columns 5 and 7 turning to 1. Writing -1 to count and interval
  puts the port back on the global values: the switch then reads back the
  global value itself in 4 and 6 (not -1) and 2 in 5 and 7. Columns 4 and 6
  hold the effective value, so the app shows "global" from 5 and 7.
- IPDT auto source (`.251.5.1`, row 1): a createAndGo with 198.18.99.5 and
  0.0.0.255 is refused, WrongValue on the mask column: "The mask must be
  contiguous from the high order bit. eg 0.0.0.1 255.255.255.0". The GUI calls
  the field a wildcard mask, but the switch takes a network mask
  (255.255.255.0). The app refuses a non-contiguous mask before the switch.
  The address is a fallback host part: 198.18.99.5 / 255.255.255.0 made the row
  and read back as 0.0.0.5 (column 3 00000005), shown in the running config as
  `ip device tracking probe auto-source fallback 0.0.0.5 255.255.255.0
  override`; 0.0.0.1 read back as 0.0.0.1. The app sends only the bits outside
  the mask and the page says so.
- ARP proxy: `rsArpProxy` 1 (on) and 2 (off) both take a plain SET.
- Rows the switch made from its own command line (15 Dec 2026, VLAN 3999 with
  198.18.99.1/24). The C1300 CLI's standard list is one line a rule,
  `ip access-list NAME {permit|deny} {a.b.c.d[/len] | any}` (no wildcard
  form); a route map is `route-map NAME [SEQ]` (no permit or deny word); RIP
  filtering is `ip rip distribute-list access NAME {in|out}`. The forms
  `ip access-list NAME` + sub-mode rules and `route-map NAME permit 10` are
  refused, as is `no ip policy route-map NAME` (use it without the name).
- Standard list (`rlIpStdAclTable` .207.1.1, index name length first, then
  the rule number): `permit 198.18.99.0/24` read class 2 (IPv4), type 1,
  address c6126300, length 24, destination class 1 (any), destination
  length 32, action 2, status 1. `deny 198.18.98.7` read length 32, action 1.
  `deny any` read class 1, type 1, address 00000000, length 0. Rule numbers
  come from one counter for every list (`rlIpStdAclFreeAceIndex` went 21 to
  25 for four rules) and give the rules' order.
- Route map (`rlRouteMapPbrTable` .227.1.1, index name, sequence, address
  type 1): type 1, the extended list's name, next hop type 1 and address
  (c6126302), next hop ifIndex 0, status 1. The PBR binding
  (`rlPBRTable` .228.1.1, index ifIndex 103998 = VLAN 3999, type 1) named the
  route map and read status 3 (interface down: VLAN 3999 had no port up). The
  policy route (`rlPBRInfoTable` .228.2.1, index type, ifIndex, route map
  name, sequence) named the list, the next hop and next hop status 3.
- RIP: `network 198.18.99.1` made the rip2IfConf row at 198.18.99.1 (auth 1
  none, key empty, receive 2) and the rsRip2 row (admin status 1). `ip rip
  passive-interface` reads as rip2IfConfSend 1 (doNotSend); `ip rip offset 3`
  as rsRip2 column 2 = 3; `ip rip default-information originate 2` as rsRip2
  column 9 = 3 (enabled) with rip2IfConfDefaultMetric 2; the distribute
  lists as columns 5 and 6 = 2 (access list) with the names in 7 and 8.
  `default-information originate` set rlRip2GlobalDefInfOriginate to 2 and
  `default-metric 3` set rlRip2RedistDefaultMetric to 3. rip2IfStat's only
  row was indexed by another of the switch's addresses (192.168.98.253), not
  the RIP interface; the app shows the rows as the switch indexes them.
- RIP redistribution: `redistribute static metric transparent` and
  `redistribute connected metric 5` changed none of rlRip2RedistConnected,
  ...ConnectedTransparent, ...ConnectedMetric, ...StaticTransparent or
  ipLeakStaticToRip. A SET of each of those was taken and read back, but the
  running configuration did not change (it showed `redistribute connected
  metric 3` throughout). A SET of rlRip2RedistDefaultMetric to 9 failed with
  CommitFailed while RIP was on. The MIB supports these; the switch neither
  reports nor applies them over SNMP; cause unknown. The app shows the
  default metric read-only and redistribution as not reported.
- RIP put-back order: with RIP already off, a SET of
  rlRip2GlobalDefInfOriginate back to 1 was refused ("SSD: Access is not
  allowed, Permit Access on current management channel is lower then
  plaintext"). The app changes RIP's state last when it turns RIP off, and
  that order put both back.

## LLDP pages (`reads/lldp.go`, `49-lldp.js`)

LLDP MED Port Settings, LLDP Port Status and LLDP Local Information.
Proven on .253 (C1300-24MGP-4X, 4.1.9.92) on 15 Dec 2026 with the `lldp-pages`
lab test on gi1/0/4 (13 of 13 checks, RESTORED OK, unsaved 2 before and after,
nothing saved). The SNMP notification took one SET; LLDP MED off and back took
one PDU each.

- LLDP MED Status and the optional TLVs (Network Policy, Location, PoE-PSE,
  Inventory) are bits of `lldpXMedPortConfigTLVsTxEnable` (`.5.1.1.1.2.1.2`),
  written through the existing `/api/ports/lldp-tlvs` route. Turning LLDP MED off
  is writing no bits at all. The SNMP Notification choice is
  `lldpXMedPortConfigNotifEnable` (`.5.1.1.1.2.1.3.<ifIndex>`, 1 on, 2 off),
  one SET; the read-back decides.
- Which network policies a port sends is the policy's own port list (PoE and
  phone settings), so the page changes it through `/api/phonepower/policy/change`.
  The Network Policy TLV stays as it was unless the picked policies change:
  on .253 gi1/0/4 sends it (TLV bits `c0`) with no policy listing the port.
- `lldpLocManAddrTable` is empty on .253. The management address the switch
  advertises is in CISCOSB `rlLldpV2` (`…101.110.1.7.1.1.4`), under the port,
  indexed by address subtype, length and bytes; the app shows IPv4, IPv6 global
  and IPv6 link-local from it.
- The switch's GUI shows only the first byte of the system capabilities
  (`lldpLocSysCapSupported`/`Enabled`), so the page does too: Bridge and Router.
- The neighbour table `lldpRemTable` is indexed timeMark.localPort.remIndex;
  the port is the middle number, not the last. Remote PoE comes from
  `lldpXMedRemXPoEDeviceType` (`.5.1.1.3.5.1`) and the PD table (`.5.1.1.3.7.1`).
- EEE for LLDP is `rlEeePortLldp` (`…101.149.4.1`, columns 2, 3, 5, 6), shown
  only when the port's EEE is operating. 4-wire power is `rlLldpLoc4WirePower`
  (`…101.110.1.5.1.1`). Link aggregation and MDI power are the 802.3 extension
  tables (`.5.4623.1.2.3.1`, `.5.4623.1.2.2.1`).

## Bluetooth, Dashboard and Bonjour pages (`reads/adminextras.go`, `49-admin-extras.js`)

Bluetooth Settings, Cisco Business Dashboard Settings and Discovery - Bonjour,
read out on .253 (C1300-24MGP-4X, 4.1.9.92) on 15 Dec 2026 with the
`admin-extras-probe`, `admin-extras-forms-probe` and `admin-extras-cbd-probe`
read-outs (RESTORED OK, unsaved 2 before and after, nothing saved).

- Bluetooth is one row of rlBlthIfTable (`…101.246.1.1`), ifIndex 1800
  ("interface bluetooth 0"). "Bluetooth Service" is that ifIndex's
  `ifAdminStatus` (`shutdown` under the interface), the "BT Interface
  Description" its `ifAlias`, and the device name `rlBlthDeviceName` (col 3,
  "" for the host name; `bluetooth device-name` in running). Col 5 is 1 when a
  dongle is plugged in, col 7 the state (0 not ready, 1 discoverable,
  2 connected, 3 shut down).
- The PIN (col 2) takes any value (4321, 12345, abcd and "" were all accepted)
  and never answers a read, and nothing shows it in running. The app only
  sends 4 digits, as the switch's GUI asks, and never shows it.
- The BT IP address is an rsIpAddressTable row (`…101.26.1.1`, by address):
  status (col 6) 1 with ifIndex 1800 (col 2) and the mask (col 3) in one PDU
  makes it (`ip address 192.0.2.77 255.255.255.0` under the interface);
  status 2 takes it away.
- The probe is `rlFinditState` (`…101.235.1.0`, 1 on, 2 off; `cbd probe
  enable`). `rlFinditOperState` (`.2.0`) has no instance while the probe is
  off. The probe's version is col 8 of the `.3.1` row 1. Clear Probe Database
  (`rlFinditProbeMemoryClear` `.7.0` = 1) is refused with CommitFailed while
  the probe runs, as the CLI guide says (`clear cbd probe database` only with
  the probe off).
- The logging threshold is `rlSyslogFindItLogLevel` (`…101.82.2.24.0`: 0 info,
  1 debug, 2 warning, 3 error; `logging cbd level debug`); the modules are
  `rlSyslogFindItLogModule` (`.82.2.25.0`, Unsigned32 bits: 1 call-home,
  2 discovery, 4 northbound, 8 services, 16 southbound, 32 system; 0 is
  `logging cbd module none`).
- The dashboard port is col 5 of the `.3.1` row 1 (443 by default; `cbd
  address … port 8443`). The connection switch (col 9) is refused with
  GeneralError ("make sure … dashboard address and key") until the address,
  key, organization and network are set, as the CLI guide says.
- Bonjour is `rlBonjourPublish` (`…101.114.1.0`, 1 on, 2 off; `no bonjour
  enable`). The interface control table is `.4.1` with a RowStatus in col 2
  by ifIndex; createAndGo makes a row and destroy takes it out (`bonjour
  interface range vlan 1,998`).
- The dashboard address (col 4 of the `.3.1` row 1) is raw bytes: 4 bytes for
  an IPv4 address (`0a141e28` for `cbd address 10.20.30.40`), the name in ASCII
  for `cbd address cbd.example.com`; empty after `no cbd address`. Writing
  those same bytes back over SNMP is refused with InconsistentValue ("out of
  range or of unsupported IP address type"), and so were seven other forms
  (`admin-extras-forms-probe`). The MIB supports this; the switch refuses it;
  cause unknown. The page shows the address read-only and names the command.
- `cbd key id … secret …` fills the key ID (col 6, ASCII hex); the secret
  (col 7) never reads back and the key is not in running. The page shows only
  whether a key ID is set. With the address and key set by command, the
  connection switch (col 9) works over SNMP (`cbd connection enable`).
- Proven through the app's routes with the `admin-extras-pages` lab test on
  15 Dec 2026 (20 of 20 checks, RESTORED OK, unsaved 2 before and after):
  every write took one PDU with no refusals.

## Smartport pages (`reads/smartport.go`, `50-smartport.js`)

Properties, Smartport Type Settings and Interface Settings, from
CISCOSB-autosmartports-MIB `rlAutoSmartportsMib` (`…101.150.1`). Read on .253
(C1300-24MGP-4X, 4.1.9.92) on 15 Dec 2026 with `smartport-probe`.

**Never turn Auto Smartport on on the lab switch.** `rlAutoSmartPortAdminStatus`
(`.1.0`: 1 enabled, 2 disabled, 3 controlled, the page's "Enable by Auto Voice
VLAN") = 1 made the switch apply the Switch macro at once to Po1, whose learnt
type (`.8.1.5.1000`) is Switch because the uplink's neighbour says so over
CDP/LLDP. The uplink's configuration changed and the lab lost the switch for
about five minutes, until Joe put the uplink back by hand. The app asks twice,
with that warning, before it changes this setting or reapplies the macros.

- `.2.0` operational status (1 on, 2 off); `.5.0` the detection methods, BITS
  `c0` = CDP (`80`) and LLDP (`40`); `.11.0` busy.
- `rlAutoSmartPortTypesTable` (`.6.1`, by type 1 to 13: unknown, default,
  printer, desktop, guest, server, host, ip camera, ip phone, ip phone +
  desktop, switch, router, ap). Column 2 is the type's status: on .253 the
  six types Properties can tick (host, ip phone, ip phone + desktop, switch,
  router, ap) read 1 (detected) or 2 (not: host and router), the others 3
  (default). Column 3 is the macro's name (`printer` … `ap`), column 6 1 for
  built-in. Columns 4 and 5 (revert macro, revert parameters) read 2; 5 = 1 is
  Restore Defaults and was taken.
- `rlAutoSmartPortMacrosParamTable` (`.7.1`): index type . macro type (1
  built-in) . the parameter name's bytes, **with no length before them**
  (`3.1.36.110.97…` is printer's `$native_vlan`). Column 4 is the value as
  text (`1`, `10`), column 3 the order (3, middle, on every row). Built-in
  parameters: `$native_vlan` on every type (1), `$max_hosts` (10) on desktop,
  server, host and both phone types, `$voice_vlan` (1) on the phone types.
  A value write could not be tried (the switch was cut off at the time).
- `rlAutoSmartPortPortsTable` (`.8.1`) has a row for all 424 ifIndexes; the app
  reads the present ports and LAGs only. Column 2 the port's Auto Smartport
  (1 on, the default), 3 its type, 4 persistence (1 persistent on every port),
  5 the learnt type, 6 how the type came (1 default, 2 configuration, 3
  persistency, 4 learning), 7 the last macro run, 8 the failed command number.
- On gi1/0/4: column 3 = 3 (printer) ran the printer macro and set column 6 to
  2 and column 7 to `printer`. Column 3 = 2 (default) is refused ("Only unknown
  type can be changed to default manually") and = 1 is refused ("Smart port
  type Unknown is not user configurable"). Going back is
  `rlAutoSmartPortSetLearntPortType` (column 9) = 1: the type became the learnt
  type (default), column 6 went back to 1 and column 7 to `no_printer`.
  The switch answers SetLearnt before the `no_printer` macro has run: for
  about a second column 6 still reads 2, and a write to column 2 then is
  refused ResourceUnavailable (lab run, 15 Dec 2026). The app waits up to
  10 s for column 6 to leave 2 and writes column 2 only when it is not 1.
  Column 2 = 2 then 1 was taken (column 6 became 4). Column 4 = 2 was refused:
  "SSD: Access is not allowed, Permit Access on current management channel is
  lower then plaintext" (over SNMPv2c; the cause is the switch's secure
  sensitive data rules, not the MIB). Column 4 = 1 was taken.
- `rlAutoSmartPortParamsTable` (`.9.1`) is empty and its value column answers
  NotWritable, so the app sets no per-port parameters.
- Reapply is `rlAutoSmartTrunkRefreshTable` (`.10.1`, index type . ifIndex):
  createAndGo on `.3.11.0` and `.3.1.0` (switch, and all three types, every
  port) was taken and the row is gone at once.
## IPv6 Configuration pages (`reads/ipv6cfg.go`, `49-ipv6-config.js`)

Proven on .253 (C1300-24MGP-4X, 4.1.9.92) by `ipv6cfg-probe` on 15 Dec 2026
(every change put back, RESTORED OK), then through the app's own routes by
`ipv6cfg-pages` (third run: 70 of 70 checks, RESTORED OK). One walk reads every table's columns (2000 rows at most) and
one GET reads the ISATAP scalars.

- **ISATAP tunnel** is tunnel 1, ifIndex 3000, in `rlTunnelTable`
  (`V.122.11.1.1`): createAndGo (col 5) with the type 13 (ISATAP, col 1) and
  the source (col 2: 1 manual, 2 auto, 3 an interface, whose ifIndex is col 3).
  A manual source is the standard `tunnelIfLocalInetAddress`
  (`1.3.6.1.2.1.10.131.1.1.1.1.8/.9`). The switch makes the ISATAP row
  (`V.122.12.1.1.1`, router name col 1, "ISATAP") itself: createAndGo on it is
  WrongValue, so the name is a plain SET. Solicitation interval and robustness
  are the scalars `V.122.12.1.11.0` and `.12.0` (Gauge32). **Leaving a manual
  source needs the manual address back to 0.0.0.0 in the same PDU, and leaving
  an interface source needs col 3 back to 0** ("Tunnel local address should be
  zero if it's not manually configured", "Tunnel local interface index should
  be zero if address source is not interface"). Remove the ISATAP
  row, then the tunnel (the CLI needs `no tunnel mode ipv6ip` first).
- **Router advertisement** is the standard `ipv6RouterAdvertTable` (`4.39.1`):
  col 2 send (suppress is its opposite), 3 max, 4 min, 5 managed, 6 other,
  8 reachable, 9 retransmit, 10 hop limit, 11 lifetime. **The hop limit reads
  back 64 until `rlIpv6RouterAdvertTable` col 3 (user configured) is 1**, sent
  in the same PDU. Preference and the interval option are cols 2 and 1 of
  `rlIpv6RouterAdvertTable` (`V.129.7.1`). **Send the max and min together, in
  one PDU after the rest**: a min sent in its own PDU read back as a third of
  the max. The min is at most 0.75 x max.
- **Prefixes** are `rlIpv6RaPrefixTable` (`V.129.6.1`), index
  ifIndex.type.addrType.16.bytes.length; the Default row (type 1, all zeros,
  length 0) is always there. createAndGo on col 12 with the columns in the
  same PDU works. Lifetimes 4294967295 are Infinite.
- **Default routers** the switch is given are `::/0` routes in
  `rlInetStaticRouteTable`: a link-local next hop needs type ipv6z (4), length
  20 and the zone (the ifIndex) in the index. A global next hop must be on a
  subnet the switch has ("Only a directly connected router can be defined as
  the gateway"). They don't show in
  `ipDefaultRouterTable`, which lists only the learnt ones (Dynamic).
- **Neighbors:** `ipNetToPhysicalTable` (`4.35.1`), createAndGo with the MAC
  (col 4) and type static (col 6, 4). A link-local address needs the ipv6z
  index ("Link local address must have an IPv6z type"); leaving out the type
  is InconsistentValue. Clear Table is `V.129.10.1.2.0` (1 all, 2 dynamic,
  3 static).
- **Prefix lists:** `rlIpPrefListTable` (`V.212.1.1`), index
  2.name(length+bytes).seq: cols 4 entry type (1 rule, 2 description), 6
  bytes, 7 length, 8 action (2 permit, 1 deny), 9 ge, 10 le, 11 description,
  13 status. The info table gives the next free sequence number (`.5`).
- **IPv6 access lists** are standard ACEs in `rlIpStdAclTable` (`V.207.1.1`)
  at the free index `rlIpStdAclFreeAceIndex` (`V.207.2.0`): source class 4
  (prefix) or 3 (any), type 2, bytes, length (Gauge32), destination class 3,
  action col 11, status col 12. The name table stays empty. **Any is the prefix
  ::/0 (class 4, length 0)**: class any (3) is refused alone and with type IPv6.
- **DHCPv6 relay:** global destinations `V.214.3.2.1` (index
  2.16.bytes.outIfIndex, createAndGo on col 4; the rows are confirmed by a
  walk of the status column, as a GET of it did not read back active); an
  interface's relay is
  `V.214.3.1.1` (col 2) and its destinations `V.214.3.3.1` (col 5). **On VLAN 1
  the interface row is CommitFailed: "DHCPv6 Client feature prevents executing
  DHCPv6 Relay feature."** A link-local or multicast server needs the
  interface it is reached through.


## Multicast group address tables and PVST interface columns (`reads/mcastgroups*.go`, `reads/pvst.go`)

C1300-24MGP-4X (.253), firmware 4.1.9.92, 15 Dec 2026, lab tests `mcast-groups`, `mcast-groups-probe` and `pvst-ports-probe`.

- **MAC Group Address** is the standard `dot1qStaticMulticastTable` (1.3.6.1.2.1.17.7.1.3.2.1, index vlan . 6 MAC octets). A create sends the static (col 3) and forbidden (col 4) port lists with status permanent(3) in one PDU; status invalid(2) removes the row. Running shows `bridge multicast address <mac> add gi1/0/N` under `interface vlan N`.
- **IP Multicast Group Address** is `rlBrgStaticInetMulticastTable` (V.116.5.1, index vlan . InetAddress group . InetAddress source, each as type . length . octets; no source is 0.0.0.0 or :: with the full length, never length 0). Col 6 static and col 7 forbidden port lists, col 8 RowStatus. A create without both lists and createAndGo(4) in the same PDU is refused with "Incompleteness error". Destroy(6) removes.
  - Running shows an IPv4 group without a source as `ip igmp snooping vlan N static <group> interface gi1/0/N`, and one with a source as `bridge multicast source <src> group <group> add gi1/0/N`.
  - **IPv6 groups: the switch makes the row but never lists it.** A create for ff15::fa returns no error, running shows `ipv6 mld snooping vlan 1 static ff15::fa interface gi1/0/4`, and a GET of the exact OID answers (col 8 = 1). But GETNEXT from any point before or inside the row, and GETBULK, skip straight to V.116.6.1, so no walk ever returns an IPv6 static row. The app therefore refuses IPv6 groups (it could not show or remove them); the IP page is IPv4 only. Remove still accepts an IPv6 group by its address.
- The forwarding method per VLAN is V.117.2.1.3.vlan.family (family 1 IPv4, 2 IPv6): 1 MAC group address, 2 IP group address, 3 source-specific IP group address. Bridge Multicast Filtering is V.55.1.0 (1 on, 2 off). Both read 1 and 2 (off) on .253; groups are kept with filtering off and take effect only when it is on.
- **PVST interface columns** (`rlBrgPvstOperPortTable` V.57.9.4.1) answer GET only; a walk returns nothing. .253 now runs RSTP (dot1dStpVersion 2), so every PVST object there is NoSuchInstance. The Mode column's values (pvstBpduType 1 stp, 2 rstp, 3 pvst, 4 rapid-pvst) follow the MIB and are not yet seen on the switch, because turning PVST on would move the uplink's spanning tree.

## Auto Voice VLAN, Auto-Surveillance VLAN, Bandwidth and Notification Filter (`reads/asv.go`, `reads/snmpfilter.go`, `08-vlans.js`, `49-*.js`)

Read and written on .253 (C1300-24MGP-4X, 4.1.9.92) on 15 Dec 2026 with the
`gui-extras-probe` lab test (PASSED, RESTORED OK, unsaved 2 before and after,
pre-existing, nothing saved).

- Auto Voice VLAN: `vlanVoiceAutoOperSource` (`…101.48.54.11.2.3.0`, the MAC
  of the switch whose voice VLAN is in use), `vlanVoiceAutoOperPriority`
  (`.11.2.4.0`: 0 static active, 1 static inactive, 2 UC active, 3 UC inactive,
  6 default, 10 disabled; .253 reads 10) and `vlanVoiceAutoAgreedVlanLastChange`
  (`.11.4.0`, DDMMYYHHMMSS; `000000000000` before any change, shown as N/A).
  "Restart Auto Voice VLAN" is `vlanVoiceAutoRefresh` (`.11.3.0`) = 1; the
  switch takes it and reads 2 again at once.
- Auto-Surveillance VLAN (CISCOSB-vlan, `…101.48`): `.80.0` VLAN (0 = none),
  `.81.0` CoS (.253: 5), `.82.0` aging in minutes, 1 to 43200 (.253: 1440).
  The three go in one PDU. The source table `.83.1` is indexed by a 6-byte
  MAC with no length byte, then IsOUI (1 OUI, 2 MAC): an OUI `00:11:aa` is
  `0.17.170.0.0.0.1`. Columns: 3 description, 4 active, 5 active ports, 6
  RowStatus. The switch took createAndGo with the description in one PDU,
  and createAndGo alone for a MAC; destroy removes the row. Running shows
  them as `surveillance-vlan traffic-source oui 00:11:aa description "…"`
  and `… mac 00:11:aa:01:02:03`, and the VLAN as `surveillance-vlan vlan-id 11`.
  The interface table `.84.1` (by ifIndex): column 1 enable, 2 active
  (TruthValue). Enabling port 4 was taken; active stayed 2 with no camera.
  `.85.0` (restore default OUIs) was not used.
- Rate limit burst: `rlStormCtrlRateLimCfgBurst`, column 5 of the storm table
  `…101.77.12.1` (index ifIndex.traffic, 6 = all). It reads 128000 on the
  "all" row and 0 on the others. Rate (column 2) and burst in one PDU were
  taken (64000 / 5000); rate 0 turns the limit off and leaves the burst, so
  a burst is put back with a non-zero rate first. Running shows the SNMP-made
  row as `rate-limit 64000 burst 5000` under the interface, the CLI's own form.
- Notification filters: SNMP-NOTIFICATION-MIB `snmpNotifyFilterTable`
  (`1.3.6.1.6.3.13.1.3.1`), index the profile name (length first) then the
  subtree (IMPLIED, no length). Columns: 2 mask, 3 type (1 included, 2
  excluded), 4 storage (the switch makes it 3, nonVolatile), 5 RowStatus.
  Type and createAndGo in one PDU were taken; the row read back with an empty
  mask. Destroy removes it. Running shows it as the CLI writes it:
  `snmp-server filter sbslab ip excluded`.
- The `gui-extras-pages` lab test (15 Dec 2026, .253, 26 of 26 checks,
  RESTORED OK, unsaved 2 before and after) drove all of these through the
  app's routes: ASV settings via "together", sources via "createAndGo with the
  description", description change, delete via "destroy", gi1/0/4 membership,
  rate limit with burst, filter add via "type and createAndGo", change, delete.
  Running showed `surveillance-vlan aging-timeout 60`, `surveillance-vlan cos 4`.

## Advanced Security pages (`reads/advsec.go`, `49-advsec.js`)

RADIUS Server (eight pages), Dynamic Authorization Server, Key Management,
Secure Sensitive Data Management, SSH Client, FIPS Properties, Supplicant
Credentials, Locked Clients, Web Authentication Customization and
Certificate Settings, proven on .253 (C1300-24MGP-4X, 4.1.9.92) on 15 Dec
2026 with the `advsec-pages` lab test (38 of 38 checks, RESTORED OK, unsaved 2
before and after, nothing saved). `advsec-probe` is the read-out the decoding
came from.

- RADIUS server (`rlRadiusServ`, `…101.226`): `.1.0` status, `.2.0`
  accounting port, `.3.0` authentication port, `.4.0` default key (write
  only; `.5.0` shows its MD5 as 32 hex characters), `.6.0`-`.8.0` traps.
  Groups (`.9.1`) and users (`.10.1`) are indexed by the **name's bytes
  alone**, though the MIB does not say IMPLIED: with a length byte first
  the switch makes a group named "\x06sbslab" (running shows it so) and
  refuses a user in it ("Cannot add user because group sbslab does not
  exist"). A group with users can't be deleted ("Can not remove group …
  because of bound users"). NAS keys (`.11.1`) are indexed by
  InetAddressType and address; `.6` is "use the default key".
  The logs are `.17.1` rejected users, `.18.1` accounting, `.19.1` unknown
  NAS; `.12.0`, `.13.0`, `.14.0` and `.20.0` = 1 clear accounting, rejected
  users, statistics and unknown NAS. Statistics are RADIUS-AUTH-SERVER-MIB
  and RADIUS-ACC-SERVER-MIB scalars.
- Dynamic Authorization Server (`rlRadiusCoA`, `…101.247`): `.4.0` port,
  `.5.0` default key (`.6.0` its digest), `.7.0` ignore server key, `.8.0`
  drop on event timestamp, `.9.0`/`.10.0` domain stripping and delimiter,
  `.11.0`/`.12.0` ignore disable-port and bounce-port commands (the page
  shows them as "Handle …", so the opposite). Clients are `.1.1` by
  InetAddressType and address, with counters in `.2.1`.
- Key chains (`rlKeyChainMng`, `…101.86.2.1`) are indexed by length-prefixed
  name and key ID; `.4` key string (at most 16 characters, never read),
  `.5`-`.8` accept and send life times as DateAndTime (all 0 for "from
  now", all 0xff for "infinite"), `.11` RowStatus.
- Supplicant credentials are made in the pending table (`…101.95.32.1`,
  length-prefixed name) and take effect when `.95.31.0` = 1; the active
  table (`.95.33.1`) is what the switch uses. The first form can take ~35 s.
- CA certificate revocations (`…101.100.14.1`, issuer and serial, both
  length-prefixed): a createAndGo of the RowStatus alone makes the row.
- SSH client (`…101.78.3`): `.1.0` user name, `.5.0` method, `.6.0` password
  (write only; the default is "anonymous"), `.11.0` server
  authentication, `.13.0`-`.16.0` algorithm lists as in the SSH server.
  **Trusted servers (`.10.1`) can't be changed over SNMP**: a createAndGo
  is refused "SSD: Read Access changing is not supported on current
  management channel" (fingerprint with colons) or InconsistentValue
  (without). The page shows them and names the CLI command. A password
  change on a remote server (`.7.1`, columns 3 user, 4 old, 5 new) makes
  the switch connect before it answers, so the SET times out for a server
  that is not there; status `.6` (1 in progress, 2 done, 3 failed) and
  reason `.7` tell the outcome. 20 s after asking 192.0.2.13 it was still
  in progress.
- Secure Sensitive Data settings (`…101.209.3`, `.4`, `.6`, `.7`) answer
  noSuchInstance and the rules table is empty over SNMP, so the SSD pages
  say so and point to `show ssd`. **They can't be changed over SNMPv2c
  either** (keys-engine-pages, 15 Dec 2026, each SET with the value .253
  already has): `.7` (file integrity) and `.6` (file passphrase control)
  answer NotWritable "SSD: Access is not allowed, Permit Access on current
  management channel is lower then plaintext", `.3` (session read mode)
  GeneralError "SSD: Read Access changing is not supported on current
  management channel". The MIB says they are read-write; the switch's own
  SSD rules shut SNMP out (the default rule for insecure SNMP is Exclude).
  SNMPv3 could not be tried: a v3 user line copied into running over TFTP
  is dropped (the group line is taken), and the app has no other way to
  make one. So the SSD pages stay view-only and name `ssd config`. FIPS mode (`…101.100.17.0`) is read-only.
  Web authentication customization has no language table over SNMP: the
  page shows only its image list. Locked clients (`…101.95.28.1`) are
  shown; the lab could not make one.

## RSPAN VLAN, LLDP Overloading and UDLD Neighbors (`reads/linkpages.go`, `51-link-pages.js`)

Proven on .253 (C1300-24MGP-4X, 4.1.9.92) on 15 Dec 2026 by the lab test
`link-pages`.

- RSPAN VLAN is `rlRspanRemoteVlan` (`…101.48.73.0`, CISCOSB-vlan), 0 for
  none (the MIB's DEFVAL says 4094, the switch answers 0). A SET of the VLAN
  in one PDU makes it the RSPAN VLAN (`remote-span` under the VLAN in the
  running configuration); 0 takes it away. **The switch holds one RSPAN
  VLAN**: a SET of another VLAN while one is set is refused ("VLAN n: cannot
  define as remote SPAN VLAN, since another remote SPAN VLAN is already
  defined."), so the app goes through 0 and puts the old VLAN back if the
  second step is refused. **The switch takes a VLAN that does not exist**
  (3996 read back as the RSPAN VLAN), though the MIB says it must be in the
  static VLAN table, so the app refuses a VLAN with no
  `dot1qVlanStaticRowStatus` row. The page does not offer VLAN 1 or the VLAN the app
  reaches the switch on.
- LLDP Overloading: `rlLldpTLVsTxOverloadingSizeTable` (`…101.110.1.3.2.1`,
  by port: `.2` bytes in use, `.3` overloading TruthValue, `.4` bytes left)
  has a row for every port of all 8 possible units (416 rows); the app GETs
  only the present front ports. `rlLldpTLVsTxOverloadingTable`
  (`.110.1.3.1.1`, by port and the group's place in the frame: `.3` group,
  `.4` size, `.5` overloading, `.6` bytes left after it) is read for one port
  when its details open; the sizes add up to the bytes in use (gi1/0/1: 25 +
  34 + 8 = 67). Which groups a port lists follows what LLDP sends on it.
- UDLD Neighbors: `rlUdldNeighborTable` (`…101.218.2.1`) is indexed by the
  local ifIndex and two length-prefixed strings, the neighbour's device ID
  and port ID (INDEX clause of CISCOSB-UDLD-MIB). Columns `.5` name, `.6`
  message time, `.7` seconds left, `.8` state. The neighbour's MAC address
  (`.4`) is not-accessible, so the page has no Device MAC column. The table
  was empty on .253 (no UDLD neighbour in the lab), so the index decoding is
  proven only offline, against the MIB.

## Port Security, Storm Control, LACP, Port LEDs, PoE traps and point to point (`reads/ports.go`, `28-port-features.js`)

Proven on .253 (C1300-24MGP-4X) on 15 Dec 2026 by the lab test `port-gaps`
(25 of 25 checks, restored OK, port 4):

- **Port Security** (`swIfTable` V.43.1.1): Action on Violation is
  `swIfAdminLockAction` (.20: 1 discard, 2 forward, 3 shutdown), Trap is
  `swIfAdminLockTrapEnable` (.22) and Trap Frequency `swIfLockAdminTrapFrequency`
  (.26, 1 to 1000000 s). All three take a SET on an unlocked port.
- **Storm Control** (`rlStormCtrlRateLimCfgTable` V.77.12.1, index ifIndex and
  traffic type): `...Unit` (.3) is 1 kbit/s, 2 percent; `...Action` (.4) is 1
  none, 2 trap, 3 shutdown, 4 trap and shutdown (RADLAN-STORMCTRL-MIB). The
  rate, unit and action take one SET each; percent rates are 1 to 100. The
  Multicast Type of the GUI is the traffic index: 2 registered, 3
  unregistered, 4 all.
- **LACP**: the system priority is `rlDot3adAggLacpSystemPriority` (V.65.11.0,
  default 1). The port priority is `dot3adAggPortActorPortPriority`
  (1.2.840.10006.300.43.1.2.1.1.15) and the LACP timeout the `lacpTimeout`
  bit (0x40 of the first byte) of `dot3adAggPortActorAdminState` (.20); the
  write keeps the state's other bits. .253's channels are static, so nothing
  renegotiated.
- **Green Ethernet Port LEDs** is `rlGreenEthMaskLedStatus` (V.134.10.0): 0 is
  the GUI's Port LEDs enabled, 1 masks them. Reset Energy Saving Counter is
  `rlGreenEthCumulativePowerSaveMeterReset` (V.134.7.0) set to true(1).
- **PoE Traps** is `pethNotificationControlEnable` (1.3.6.1.2.1.105.1.4.1.1.2,
  per PSE group). The PoE Properties table's software version is
  `rlPethMainPseSwVersion` (V.108.2.1.2, padded with NULs to 20 bytes);
  `rlPethMainPseHwVersion` (.3) is empty on .253.
- **RSTP Point to Point Administrative Status** is
  `dot1dStpPortAdminPointToPoint` (1.3.6.1.2.1.17.2.19.1.4: 0 forceTrue,
  1 forceFalse, 2 auto).
- The GUI's LAG load balance (MAC, or IP and MAC) is not built: the only
  candidate, `rlDot3adAggBalanceLayer` (V.65.2.1.2), is per channel, and a
  probe would have to write Po1's row, the lab switch's uplink.
## CDP Properties, LLDP Statistics, daylight saving by dates, sFlow clear, ARP, MRouter learning and option 82 pass through

Added 15 Dec 2026 from the field-by-field GUI check. Lab test `discovery-gaps` proves each on the switch.

- CDP Properties: CISCO-CDP-MIB cdpGlobalMessageInterval (`9.9.23.1.3.2.0`, 5-254 s), cdpGlobalHoldTime (`.3.0`, 10-255 s), cdpGlobalDeviceIdFormat (`.7.0`: 1 serial number, 2 MAC, 3 hostname) and rlCdp (`101.137`): `.1.0` version (1 v1, 2 v2), `.2.0` source interface ifIndex (0 the default), `.9.0` frames handling while CDP is off (1 filtering, 2 bridging, 3 flooding), `.13.0`/`.14.0`/`.15.0` duplex, voice VLAN and native VLAN mismatch syslog, `.17.0` voice VLAN advertisement, `.18.0` mandatory TLV validation. TruthValue 1 true, 2 false.
- LLDP Statistics Table: LLDP-MIB lldpStatsTxPortTable (`1.0.8802.1.1.2.1.2.6.1` col 2) and lldpStatsRxPortTable (`.7.1` cols 2-7). Read only.
- Daylight Savings Type "By dates": rlDaylightSavingTimeMode (`101.92.1.8.0`) date(2) with the start and end in `.9.0` and `.10.0` as "MM DD YYYY HH:MM". The write tries the 4-digit year first and the 2-digit year second; the lab test logs which the switch took.
- sFlow Statistics Clear: rlsFlowStatisticsReset (`101.147.2.0`) = 2.
- ARP Entry Age Out: rsArpInactiveTimeOut (`101.26.4.2.0`, Unsigned32, seconds, default 60000). Clear ARP Table Entries: rsArpDeleteTable (`101.26.4.1.0`): 1 all, 2 dynamic, 3 static; it reads back 0.
- MRouter Ports Auto Learn: rlIgmpMldSnoopVlanRouterLearn (`101.55.5.5.1.4.<1 IPv4 | 2 IPv6>.<vlan>`).
- Option 82 Pass Through: rlIpDhcpOpt82RxOnUntrustedEnable (`101.112.1.9.0`, 1 enable, 2 disable), the one DHCP snooping scalar the Properties page had left; the CLI calls it `ip dhcp information option allowed-untrusted`.
- Not built: the IPv4 Forwarding Table's Administrative Distance (the switch keeps distances per protocol in rlInetRoutingDistanceTable `101.26.29`, not per route) and System Object ID.
- Log Settings (`101.82.2`): `.14.0` syslog aggregator (TruthValue), `.15.0` max. aggregation time (Unsigned32, 15-3600 s), `.29.0` flash logging threshold (0 off, 1-99 %), `.18.0` originator (1 none, 2 hostname, 3 IPv4, 4 IPv6, 5 user defined) with the text in `.19.0`, `.32.0` milliseconds, `.33.0` show timezone, `.34.0` timestamp (1 local, 2 UTC).
- Remote Log Servers: any server goes in snmpSyslogCollectorTable (`101.82.1.2.4.1`), the one collector table with description (2), facility (6, local0 16 to local7 23) and severity (7). A server by name is address type dns(16) with the name as the address bytes; the MIB says name support is optional, and the lab test logs whether this firmware takes it.
- RADIUS Force Message Authenticator: rlRadiusServerInetMessageAuthForceValidation (`101.80.8.1.15`, TruthValue). TACACS+ Single Connection: rlTacacsServerInetConnectionType (`101.79.40.9.1.4`): 0 single, 1 per session.
- sFlow maximum header size: sFlowFsMaximumHeaderSize (`14706.1.1.5.1.5`), set with the sampler's receiver and rate in one PDU.
- Proven on .253 (C1300-24MGP-4X, 4.1.9.92), 15 Dec 2026: summer time "by dates" took the 2-digit year ("MM DD YY HH:MM"); the 4-digit form was refused with WrongLength. With the mode back at none, `.9.0` and `.10.0` read 14 zero bytes and refuse writes over SNMP as NotWritable ("SSD: Read Access changing is not supported on current management channel"), so summer time goes back off through the mode alone.
- Active HTTPS certificate (`101.66.26.0`): the SET answers at once, but the switch reads the new number only some seconds later. The write waits up to 30 s for it.
- 802.1X VLAN Authentication (rldot1xUnAuthenticatedVlanTable `101.95.7.1`, a row = authentication off): the switch refuses createAndGo on a VLAN that has untagged ports ("VLAN 998 has UnTagged Ports."). The lab test uses a VLAN with no ports.
- Quiet period access profile (`101.79.81.0`): takes only an existing management access list or `console-only`; any other name is refused with CommitFailed.
- Remote log server by name (address type 16): the switch takes it.

## VLAN Interface Settings, IPv6 interface and global settings, PoE Force Power and DHCP Auto Update protocol

Proven on .253 (C1300-24MGP-4X, 4.1.9.92), 15 Dec 2026, lab test `ipv6-vlan-gaps` (30/30, RESTORED OK):

- VLAN Interface Settings: dot1qPortAcceptableFrameTypes (`1.3.6.1.2.1.17.7.1.4.5.1.2`) and
  dot1qPortIngressFiltering (`.3`) per ifIndex. gi1/0/4 (a General port) took ingress filtering
  off and frame type "tagged" and back, one PDU each.
- IPv6 Interfaces (rlIpv6If, `V.26.20.1`): DAD attempts (col 1), ICMPv6 unreachables (col 3),
  MLD version (col 5, Gauge) and redirects (col 7), one PDU each on VLAN 1 (ifIndex 100000).
- Link-local default zone `V.129.3.0`: an ifIndex, 0 for none. DUID `V.214.1.1.0` is read only
  in the app (its write is unproven).
- DHCPv6 client information refresh (`V.214.2.3.1.5` minimum, `.6` refresh, Gauge) took
  86460/90000 and back.
- An EUI-64 address is a rlIpAddressTable row whose index ends `.8.0`; it is made with
  createAndGo from the prefix. rlIpAddressCompleteAddr (col 14) holds the full address: 16 bytes
  for a global address, 20 (address then the 4-byte zone ifIndex) for link-local and multicast
  rows. A walk hands these octets over as spaced hex text, not bytes.
- PoE Force Power: rlPethPsePortForceOn (`V.108.1.1.29.<group>.<port>`), TruthValue; gi1/0/4
  (nothing plugged in) took it on and off, read back through the status walk.
- DHCP Auto Update download protocol `V.76.30.0` (1 tftp, 2 scp, 3 auto by extension) and SCP
  extension `V.76.31.0` (text, "scp" by default) took tftp and "labscp" and back, one PDU each.

## The last GUI field gaps: LLDP 802.1, Ethertype, DHCP snooping bindings, auto mirror, crash export, auto update backup, PoE time range, SPAN and RSPAN

Proven on .253 (C1300-24MGP-4X, 4.1.9.92) on 16 Dec 2026 with the lab test
`field-gaps7`: 37 checks passed, RESTORED OK, no restart, nothing saved.

- **System object ID** reads 1.3.6.1.4.1.9.1.3246. The administrative
  distances (rlInetRoutingDistanceTable, row 1 for IPv4) read connected 0
  and static 1.
- **LLDP 802.1 PVID** (lldpXdot1ConfigPortVlanTxEnable) takes a TruthValue
  in one PDU. gi1/0/4 offers VLAN 1 for the VLAN name and Spanning Tree as
  its only protocol.
- **Ethertype tagging** (V.48.76.1 col 1) takes the Ethertype as a number
  (0x88a8) and reads it back the same way; 8100 is the default.
- **DHCP snooping bindings**: the dynamic table (V.112.1.11.1) refuses a
  static row ("Invalid DHCP snooping entry type") and createAndWait
  ("Incompleteness error"); the static binding table (V.112.1.10.1) takes it,
  and the row then reads in the binding database as type static with lease
  4294967295.
- **Auto mirror** (V.87.13.1.0, 1 on / 2 off) and **export on crash**
  (V.248.5.0, 0 flash / 1 USB) change in one PDU. USB is taken with no USB
  stick in the switch.
- **DHCP auto update backup server** (rlDhcpClManualServerInetAddressType
  and address, V.76.26.1.2.1 / .3.1): an address is taken in one PDU, but
  the switch refuses every way back to "none" (type 0 with an empty address
  in one PDU, the address emptied then type 0, type 0 alone: "out of range or
  of unsupported IP address type"). It takes IPv4 0.0.0.0, which the app
  reads as no backup server. A switch that never had one reads type 0 and an
  empty address; after a clear it reads type 1 and 0.0.0.0. The backup file
  names (V.76.13.0, V.76.26.1.4.1) take an empty string.
- **PoE time range** (rlPethPsePortTimeRangeName, V.108.1.1.10) takes a
  time range's name and an empty string to clear it.
- **SPAN and RSPAN** (rlSpanDestinationTable V.219.2.1, rlSpanSourceTable
  V.219.3.1): the remote VLAN column and a VLAN source's index are
  ifIndexes (100000 + VLAN - 1); the bare VLAN number is refused ("Illegal
  Vlan ifIndex"). A VLAN source is taken only in session 1 ("session ID must
  be 1 if source interface is a VLAN"). A SPAN or RSPAN final session needs
  the remote VLAN column in its createAndGo ("variable ...219.2.1.5 missing")
  and then reads remoteVlan 1 for SPAN; an RSPAN start session takes
  ifIndex, reflector 2 and port type with the RSPAN VLAN in one PDU. A
  session with a Remote VLAN source reads reflector rspan-final on its own.
  Network traffic on the destination is port type 2.
