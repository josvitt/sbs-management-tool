package api

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/health"
	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// What one read of each recorded switch costs the switch, in SNMP requests.
// Every feature added to the collection spends from the ~100 requests a
// second budget (MODULE-STANDARD §B5a) and adds to how long a read takes, so
// the cost of each recorded switch has a ceiling here: a change that makes a
// read quietly dearer fails the tests instead of slowing every poll. When a
// new feature genuinely needs more, raise the number in the same change and
// say why in the release notes. The history of each number is in the
// release notes and in git (test/request-budget.test.js before 2.84.0).
//
// Since 2.112.0 the values the switch sends are budgeted too: the lab
// switch spends about 1 ms on each value and well under that on a request
// (16 Dec 2026, perf-probe), so values are what a read's time is made of.
// 2.112.0 made each walk ask for one row first, so an empty or short table
// no longer brings back the next table's rows: about 15% fewer values for
// one more request per walk. That raised the request budgets below.
var budget = map[string]struct{ health, settings, healthValues, settingsValues int64 }{
	// C1300, 24 ports: the vendor interface table lists what exists. 2.105.0
	// raised settings from 330: +10 for IPv6 first hop security, and the QoS
	// read also takes the DSCP override and out of profile maps (64 rows
	// each), iSCSI, TCP congestion avoidance, VLAN rate limits and the
	// advanced mode tables (about 22 requests). The Watch > Statistics
	// counters (reads/stats.go) raised it from 365: about 58 requests, by
	// GET for the 28 ports and Po1 (interface, Etherlike, RMON, 802.1x EAP
	// while 802.1x is on, sFlow), since each table spans all 424 ifIndexes.
	// The Administration, MAC Address Tables, MSTP and CDP pages added 15,
	// most of it (13) for CDP: each port's CDP status, mismatch syslog
	// choices and CDP packet counters (reads/cdp.go).
	// The IPv4 routing pages (RIPv2, Access List, ARP Proxy, Policy Based
	// Routing, IPDT) added 17: most (about 10) for each port's and LAG's
	// IP device tracking settings by GET, the rest one walk per table
	// (reads/iprouting.go). Private VLAN, multicast TV VLAN and VLAN
	// translation (reads/vlanmore.go): +5 (a walk of its tables, and GETs
	// for each port's mode and multicast TV VLAN). The LLDP pages: +1, each
	// port's LLDP MED SNMP notification.
	// The Bluetooth, Dashboard and Bonjour pages (reads/adminextras.go): +4.
	// The Smartport pages: +10 (Auto Smartport's settings, the eleven types,
	// their macro parameters and each port's and LAG's type, reads/smartport.go).
	// The IPv6 Configuration pages (reads/ipv6cfg.go): +4, one walk of
	// every table's columns and one GET of the ISATAP scalars.
	// The static multicast groups (reads/mcastgroups.go): +4 (the VLAN
	// list, one GET of filtering and each VLAN's forwarding method, and a
	// walk of each group table).
	// The Auto-Surveillance VLAN pages, the notification filters and the
	// rate limit's burst: +6 (reads/asv.go, reads/snmpfilter.go).
	// The IPv4 routing pages: +17.
	// The Multicast pages (reads/multicast.go, multicast_router.go): +14,
	// the bridge settings, each VLAN's forwarding method, router port and
	// Forward All lists (a few VLANs a request, as more is tooBig), and the
	// IGMP and MLD router and proxy rows.
	// The DHCP Server, Option 82 and UDP Relay pages: +6, one GET of the
	// server and option 82 scalars and one GETNEXT for each of its five
	// tables (reads/dhcpserver.go), which are empty here.
	// The advanced Security pages (reads/advsec.go): +23, a walk of each of
	// their 16 tables (empty on most switches) and 7 GETs of their settings.
	// SSH Server Authentication and Engine ID: +4, a walk of the host key
	// fingerprints (reads/access.go), and for the Engine ID one GET of the
	// local ID, a walk of the remote engine IDs and one of the SNMPv3 user
	// names (reads/snmpengine.go).
	// The port settings gaps (LACP, loopback, port security action, PoE unit
	// table, port LEDs): +6.
	// The GUI field gaps (15 Dec 2026): the Remote Log Servers table walks
	// the three syslog collector tables, Log Settings adds its scalars to
	// the log read, and CDP Properties, ARP age out, option 82 pass through
	// and storm control's bytes passed ride existing reads. The SSH Active
	// User Table: +1, a walk of the SSH sessions. The 802.1X VLAN
	// Authentication Table: +1.
	// VLAN Interface Settings (frame type and ingress filtering per port)
	// and the IPv6 global scalars: +2.
	// The last GUI field gaps (16 Dec 2026): the LLDP 802.1 walks (PVID,
	// VLAN names, protocols and the local protocol list), the Ethertype
	// column, the PoE time range column, auto mirror, crash export and the
	// DHCP auto update backup scalars: +8.
	"switch-253": {251, 645, 5011, 11853},
	// C1300X: no vendor interface table, so the list of ports comes from
	// IF-MIB, which lists the whole stack's ifIndex space.
	// 2.105.0: 218 with the QoS additions and IPv6 first hop security together.
	// The Watch > Statistics counters: +23 (802.1x is off here). The
	// Administration, MAC Address Tables, MSTP and CDP pages: +4. Private
	// VLAN, multicast TV VLAN and VLAN translation (reads/vlanmore.go): +2.
	// The Smartport pages: +1 (its recording holds no Smartport rows, so one GET).
	// The IPv6 Configuration pages: +2.
	// The Auto-Surveillance VLAN pages, notification filters and burst: +4.
	// The IPv4 routing pages: +13.
	// The static multicast groups (reads/mcastgroups.go): +4.
	// The Multicast pages: +7.
	// The DHCP Server, Option 82 and UDP Relay pages: +6.
	// The advanced Security pages: +23.
	// The port settings gaps (LACP, loopback, port security action, PoE unit
	// table, port LEDs): +3.
	// The GUI field gaps (15 Dec 2026): the Remote Log Servers table walks
	// the three syslog collector tables, Log Settings adds its scalars to
	// the log read, and CDP Properties, ARP age out, option 82 pass through
	// and storm control's bytes passed ride existing reads. The SSH Active
	// User Table: +1, a walk of the SSH sessions. The 802.1X VLAN
	// Authentication Table: +1.
	// VLAN Interface Settings (frame type and ingress filtering per port)
	// and the IPv6 global scalars: +1.
	// The last GUI field gaps (16 Dec 2026): the LLDP 802.1 walks (PVID,
	// VLAN names, protocols and the local protocol list), the Ethertype
	// column, the PoE time range column, auto mirror, crash export and the
	// DHCP auto update backup scalars: +7.
	"switch-254": {360, 358, 8384, 3665},
	// Two C1300 units as one stack: twice the ports, plus the stack's
	// units, stacking ports and per-unit health (health/stack.go).
	// The Watch > Statistics counters: +41. GVRP and the VLAN groups
	// (reads/vlanextras.go): +4.
	// The Administration, MAC Address Tables, MSTP and CDP pages: +21,
	// mostly CDP for twice the ports. Private VLAN, multicast TV VLAN and
	// VLAN translation (reads/vlanmore.go): +5. The LLDP pages: +2. Bluetooth, Dashboard and Bonjour: +3.
	// The Smartport pages: +14, mostly each port's type for twice the ports.
	// The IPv6 Configuration pages: +3.
	// The Auto-Surveillance VLAN pages, notification filters and burst: +9,
	// most of it the ASV port table.
	// The IPv4 routing pages: +23, mostly IPDT for twice the ports.
	// The static multicast groups (reads/mcastgroups.go): +4.
	// The Multicast pages: +8.
	// The DHCP Server, Option 82 and UDP Relay pages: +6.
	// The advanced Security pages: +23.
	// The port settings gaps (LACP, loopback, port security action, PoE unit
	// table, port LEDs): +10.
	// The GUI field gaps (15 Dec 2026): the Remote Log Servers table walks
	// the three syslog collector tables, Log Settings adds its scalars to
	// the log read, and CDP Properties, ARP age out, option 82 pass through
	// and storm control's bytes passed ride existing reads. The SSH Active
	// User Table: +1, a walk of the SSH sessions. The 802.1X VLAN
	// Authentication Table: +1.
	// VLAN Interface Settings (frame type and ingress filtering per port)
	// and the IPv6 global scalars: +4. PoE Force Power: +1 on the stack,
	// where the PoE column walk takes one more page.
	// The last GUI field gaps (16 Dec 2026): the LLDP 802.1 walks (PVID,
	// VLAN names, protocols and the local protocol list), the Ethertype
	// column, the PoE time range column, auto mirror, crash export and the
	// DHCP auto update backup scalars: +8.
	"switch-stack": {191, 799, 4067, 17333},
}

func measure(t *testing.T, name string, read func(db *mib.DB, target map[string]any)) int64 {
	n, _ := measureBoth(t, name, read)
	return n
}

// measureBoth is the requests and the values the switch sent.
func measureBoth(t *testing.T, name string, read func(db *mib.DB, target map[string]any)) (int64, int64) {
	t.Helper()
	t.Setenv("SNMP_MAX_RPS", "100000")
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	sw, err := testswitch.Load(root, name)
	if err != nil {
		t.Fatal(err)
	}
	a, err := testswitch.Listen(sw, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	db := mib.Load(filepath.Join(root, "public", "mib", "oid-db.json"))
	read(db, map[string]any{"host": "127.0.0.1", "port": float64(a.Port), "version": "2c", "community": "recorded"})
	return a.Requests.Load(), sw.Values.Load()
}

func TestEachRecordedSwitchIsReadWithinItsRequestBudget(t *testing.T) {
	for name, b := range budget {
		n, v := measureBoth(t, name, func(db *mib.DB, target map[string]any) {
			out, err := health.Collect(db, target, "", health.Opts{})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			v := reflect.ValueOf(out["interfaces"])
			if v.Kind() != reflect.Slice || v.Len() == 0 {
				t.Errorf("%s: the collection found no ports", name)
			} else if v.Len() >= 100 {
				// The C1300X lists its whole stack's ifIndex space; only
				// the ports that exist are kept.
				t.Errorf("%s: %d ports, the not-present stack slots were kept", name, v.Len())
			}
		})
		t.Logf("%s: health %d requests, %d values", name, n, v)
		if v > b.healthValues {
			t.Errorf("%s: a full health collection sent %d values, budget %d", name, v, b.healthValues)
		}
		if n > b.health {
			t.Errorf("%s: a full health collection took %d requests, budget %d", name, n, b.health)
		}
		keys := append(append([]string{}, everyCycle...), onSettings...)
		n, v = measureBoth(t, name, func(db *mib.DB, target map[string]any) {
			out, _, err := collector.CollectModules(db, target, keys)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			for _, k := range keys {
				if _, ok := out[k]; !ok {
					t.Errorf("%s: module %s was not read", name, k)
				}
			}
		})
		t.Logf("%s: settings %d requests, %d values", name, n, v)
		if v > b.settingsValues {
			t.Errorf("%s: the settings read sent %d values, budget %d", name, v, b.settingsValues)
		}
		if n > b.settings {
			t.Errorf("%s: the settings read took %d requests, budget %d", name, n, b.settings)
		}
	}
}
