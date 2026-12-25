package collector

import (
	"encoding/json"
	"time"
)

// The last full read of each switch is kept on disk (Deps.SaveLast), so
// after a restart the page shows it at once, marked with when it was read,
// while the first full read of this run is under way (docs/STORAGE.md
// last-read/).

// keepLastLocked hands a finished full read to SaveLast: the JSON is made
// under c.mu (the data is shared with the loop), the file written after.
func (c *Collector) keepLastLocked(key string, data map[string]any) {
	if c.d.SaveLast == nil {
		return
	}
	// moduleCols goes along, so a write made before the next run's first
	// full read is over still finds the panels it touched (runReadBack).
	kept := make(map[string]any, len(data)+1)
	for k, v := range data {
		kept[k] = v
	}
	if st := c.state[key]; st != nil && len(st.moduleCols) > 0 {
		kept["moduleCols"] = st.moduleCols
	}
	js, err := json.Marshal(kept)
	if err != nil {
		logf("Could not keep the last read: %s: %v", key, err)
		return
	}
	at := c.Now()
	go c.d.SaveLast(key, at, js)
}

// restoreLast gives each saved switch with no snapshot yet the read kept on
// disk, as its snapshot until this run's first full read. The kept read is
// display only: the first full read reads everything again (settingsDue).
func (c *Collector) restoreLast(order []string, m map[string]map[string]any) {
	if c.d.LoadLast == nil {
		return
	}
	for _, key := range order {
		c.mu.Lock()
		_, has := c.snapshots[key]
		c.mu.Unlock()
		if has {
			continue
		}
		target, _ := m[key]["target"].(map[string]any)
		host := hostOf(target)
		if host == "" {
			continue
		}
		js, at := c.d.LoadLast(key)
		if js == nil {
			continue
		}
		var data map[string]any
		if err := json.Unmarshal(js, &data); err != nil || data == nil {
			continue
		}
		var cols struct {
			ModuleCols map[string][]string `json:"moduleCols"`
		}
		_ = json.Unmarshal(js, &cols)
		delete(data, "moduleCols")
		data["restored"] = map[string]any{"at": isoNow(at)}
		c.mu.Lock()
		if _, has := c.snapshots[key]; !has {
			st := c.state[key]
			if st == nil {
				st = freshState()
				c.state[key] = st
			}
			if st.lastData == nil {
				st.restored = data
				for k, v := range cols.ModuleCols {
					if st.moduleCols[k] == nil {
						st.moduleCols[k] = v
					}
				}
				c.setSnapshot(key, &Snapshot{At: at.UnixMilli(), Host: host, Target: target, Data: data})
			}
		}
		c.mu.Unlock()
	}
}

// forgetLast deletes the kept read of a switch no longer saved.
func (c *Collector) forgetLast(key string) {
	if c.d.SaveLast != nil {
		go c.d.SaveLast(key, time.Time{}, nil)
	}
}
