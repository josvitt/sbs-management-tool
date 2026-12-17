package checks

import (
	"regexp"
	"testing"

	"github.com/josvitt/sbs-management-tool/go/internal/health"
)

type row = map[string]any

func c(v any, d ...string) map[string]any {
	if len(d) > 0 {
		return map[string]any{"value": v, "display": d[0]}
	}
	return map[string]any{"value": v}
}

// Every health finding reads in words (no "(s)", no " - " clause, no bare
// index where a port name is known) and still belongs to its check, so a
// reworded message never drops out of the Health page's check rows.
func TestAlertWordsAndOwners(t *testing.T) {
	h := map[string]any{
		"scalars": map[string]map[string]any{},
	}
	sc := map[string]map[string]any{
		"rlEnvSystemLed":                  c(3, "amber"),
		"rlCpuUtilDuringLast5Minutes":     c(91),
		"rlFileTotalSizeOfFlash":          c(100),
		"rlFileFreeSizeOfFlash":           c(4),
		"rlRunningCDBequalToStartupCDB":   c(2, "false"),
		"dot1dStpTimeSinceTopologyChange": c(4200),
		"dot1dStpTopChanges":              c(1),
	}
	scalars := map[string]health.Cell{}
	for k, v := range sc {
		scalars[k] = v
	}
	h["scalars"] = scalars
	h["stpRecentChanges"] = 4.0
	h["stpRecentMs"] = 240000.0
	h["psus"] = []health.Row{{"index": "1", "rlEnvMonSupplyState": c(3, "critical"), "rlEnvMonSupplyStatusDescr": c("PS1")}}
	h["fans"] = []health.Row{{"index": "1", "rlEnvMonFanState": c(2, "warning"), "rlEnvMonFanStatusDescr": c("Fan1")}}
	h["sensors"] = []health.Row{{"index": "2", "entPhySensorType": c(8, "celsius"), "entPhySensorValue": c(70)}}
	h["poePorts"] = []health.Row{
		{"index": "1.5", "port": c(5, "gi1/0/5"), "pethPsePortDetectionStatus": c(6, "fault"), "pethPsePortPowerDeniedCounter": c(3)},
		{"index": "1.7", "pethPsePortDetectionStatus": c(3, "deliveringPower"), "pethPsePortPowerDeniedCounter": c(1)},
	}
	h["poe"] = []health.Row{{"index": "1", "pethMainPsePower": c(375), "pethMainPseConsumptionPower": c(350), "pethMainPseOperStatus": c(1, "on")}}
	h["dot1xLocked"] = []health.Row{{"index": "1", "mac": c("x", "00:11:22:33:44:55"), "port": c(1, "gi1/0/1")}}
	h["stpPorts"] = []health.Row{{"index": "3", "dot1dStpPortState": c(6, "broken"), "port": c(3, "gi1/0/3")}}

	alerts := health.BuildAlerts(h)
	want := map[string]bool{"led": false, "cpu5": false, "flash": false, "saved": false, "psu": false, "fans": false, "temp": false,
		"poeFaults": false, "poeBudget": false, "dot1x": false, "stp": false}
	bad := regexp.MustCompile(`\(s\)|\s-\s|\bPSE\b|Port 1\.5\b`)
	for _, a := range alerts {
		msg := a["message"].(string)
		if bad.MatchString(msg) {
			t.Errorf("not in words: %q", msg)
		}
		id := OwnerOf(a)
		if id == "" {
			t.Errorf("no check owns %v: %q", a["area"], msg)
		}
		if _, ok := want[id]; ok {
			want[id] = true
		}
	}
	for id, seen := range want {
		if !seen {
			t.Errorf("no finding for the %s check; got %v", id, alerts)
		}
	}
}
