package collector

import (
	"encoding/hex"
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/confighist"
	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// pullReason is why a pull may find another running config than the last one
// that worked did, as the config history keeps it. A change of the app's own
// since then explains a difference; with none, something else made it.
// Called with c.mu held.
func pullReason(st *swState, changed time.Time) string {
	switch {
	case st.configRebooted:
		return confighist.ReasonRestart
	case st.configHash == "":
		return confighist.ReasonFirst
	case !changed.Before(st.configHashAt):
		return confighist.ReasonApp
	}
	return confighist.ReasonOutside
}

// copyTables is where the switch's file copies are asked for (rlCopy).
const copyTables = "1.3.6.1.4.1.9.6.1.101.87."

// NoteChange is told of what the app changed on a switch: the OIDs it set,
// or none for a file copied over the running configuration. Asking for a
// copy is a SET that changes no setting.
func (c *Collector) NoteChange(host string, oids []string) {
	change := len(oids) == 0
	for _, o := range oids {
		change = change || !strings.HasPrefix(strings.TrimPrefix(o, "."), copyTables)
	}
	if !change {
		return
	}
	c.mu.Lock()
	c.changedAt[host] = c.Now()
	c.mu.Unlock()
}

// BaseMACOf is a base MAC address (dot1dBaseBridgeAddress) as 12 lowercase
// hex digits, or "" for anything that names no switch.
func BaseMACOf(shown string) string {
	s := strings.ToLower(strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(shown))
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 6 || strings.Count(s, "0") == 12 || strings.Count(s, "f") == 12 {
		return ""
	}
	return s
}

// ReadOf is the base MAC address in a full read, and when it was read (the
// read's own collectedAt). A read kept on disk has lost its Go types.
func ReadOf(data map[string]any) (mac, at string) {
	var cell map[string]any
	switch sc := data["scalars"].(type) {
	case map[string]map[string]any:
		cell = sc["dot1dBaseBridgeAddress"]
	case map[string]any:
		cell, _ = sc["dot1dBaseBridgeAddress"].(map[string]any)
	}
	if cell == nil {
		return "", ""
	}
	at, _ = data["collectedAt"].(string)
	return BaseMACOf(reads.String(cell["display"])), at
}

// BaseMAC is the base MAC address the last full read of the switch at
// host:port holds, and when that was; "" when none has been read.
// port "" is any switch at host.
func (c *Collector) BaseMAC(host, port string) (mac, at string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range c.snapOrder {
		s := c.snapshots[k]
		if s.Host == host && s.Data != nil && (port == "" || targetPort(s.Target) == port) {
			return ReadOf(s.Data)
		}
	}
	return "", ""
}
