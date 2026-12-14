package health

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/mib"
	"github.com/josvitt/sbs-management-tool/go/internal/testswitch"
)

// The per-port tables (VLAN port mode, bridge ports, 802.1X, LACP) have rows
// for ports and port channels only. .253 also lists its VLAN interfaces,
// loopback, tunnels, stack-port and Bluetooth interface as present, and each
// of those answered noSuchInstance in every one of those tables (OID survey,
// 12 Dec 2026), so a collection does not ask for them.
func TestPerPortTablesAskOnlyPortsAndPortChannels(t *testing.T) {
	t.Setenv("SNMP_MAX_RPS", "100000")
	root, err := testswitch.Root()
	if err != nil {
		t.Fatal(err)
	}
	sw, err := testswitch.Load(root, "switch-253")
	if err != nil {
		t.Fatal(err)
	}
	a, err := testswitch.Listen(sw, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	db := mib.Load(filepath.Join(root, "public", "mib", "oid-db.json"))
	h, err := Collect(db, map[string]any{"host": "127.0.0.1", "port": float64(a.Port), "version": "2c", "community": "recorded"}, "", Opts{})
	if err != nil {
		t.Fatal(err)
	}
	notPorts := []string{"1800", "7000", "8000", "9000", "20000", "100000", "100997"}
	tables := map[string]string{
		"vlanPortModeState":                  "1.3.6.1.4.1.9.6.1.101.48.22.1.1.",
		"dot1dBasePortIfIndex":               "1.3.6.1.2.1.17.1.4.1.2.",
		"dot1xAuthAuthControlledPortControl": "1.0.8802.1.1.1.1.2.1.1.6.",
		"dot3adAggPortActorAdminKey":         "1.2.840.10006.300.43.1.2.1.1.4.",
	}
	for _, oid := range sw.TakeSent() {
		for name, col := range tables {
			if !strings.HasPrefix(oid, col) {
				continue
			}
			for _, n := range notPorts {
				if oid == col+n {
					t.Errorf("asked %s for ifIndex %s, which is not a port", name, n)
				}
			}
		}
	}
	modes := rowsOf(h, "portModes")
	var ports, lag bool
	for _, r := range modes {
		switch indexOf(r) {
		case "1":
			ports = true
		case "1000":
			lag = true
		}
	}
	if !ports || !lag {
		t.Errorf("port modes lost a port (1: %v) or the port channel (1000: %v): %d rows", ports, lag, len(modes))
	}
}
