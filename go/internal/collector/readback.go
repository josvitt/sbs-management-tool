package collector

import (
	"strings"
	"time"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

// ---- read back after a write ----
//
// A write from the app changes what the snapshot should show, and a page
// opened after it shows the snapshot. So what each burst of SETs wrote is
// read back a moment after the last one: one GET of the written OIDs,
// patched into the health tables and scalars that hold them, and every
// panel whose last read touched a written column is read again. The
// settings are still flagged for the next full collection, which stays the
// authority. (Node replays a panel's recorded read with the write put in;
// Go reads the panel again, which asks the switch a little more and gives
// the same answer.)

var readbackDelay = envMs("WRITE_READBACK_DELAY_MS", 1000)

type readBack struct {
	oids  []string
	timer *time.Timer
}

// onlyCopyRow says whether every OID is in rlCopyTable, the row a file copy
// is asked for with.
func onlyCopyRow(oids []string) bool {
	for _, o := range oids {
		if !strings.HasPrefix(o, "1.3.6.1.4.1.9.6.1.101.87.2.1.") {
			return false
		}
	}
	return true
}

// AfterWrite is told of each successful write from the app (snmp-core's
// write listener): the OIDs it set.
func (c *Collector) AfterWrite(host string, oids []string) {
	if host == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, pulling := c.pulls[host]; pulling && onlyCopyRow(oids) {
		return // the pull's own request for a copy: it changes no setting
	}
	c.flagSettingsLocked(host)
	c.forgetTargetedLocked(host)
	if !c.running || c.d.ReadBack == nil || len(oids) == 0 {
		return
	}
	rb := c.readbacks[host]
	if rb == nil {
		rb = &readBack{}
		c.readbacks[host] = rb
	}
	rb.oids = append(rb.oids, oids...)
	if rb.timer != nil {
		rb.timer.Stop()
	}
	rb.timer = time.AfterFunc(readbackDelay, func() { c.runReadBack(host) })
}

// healthCell is a value as the health tables keep it.
func healthCell(d map[string]any) map[string]any {
	if disp, ok := d["display"]; ok && disp != nil && reads.String(disp) != reads.String(d["value"]) {
		return map[string]any{"value": d["value"], "display": disp}
	}
	return map[string]any{"value": d["value"]}
}

func (c *Collector) runReadBack(host string) {
	c.mu.Lock()
	rb := c.readbacks[host]
	delete(c.readbacks, host)
	run := c.running
	c.mu.Unlock()
	if rb == nil || !run {
		return
	}
	entry := c.entryForHost(host)
	if entry == nil {
		return
	}
	target, _ := entry["target"].(map[string]any)
	key := KeyOf(target)
	seen := map[string]bool{}
	var oids []string
	for _, o := range rb.oids {
		if !seen[o] {
			seen[o] = true
			oids = append(oids, o)
		}
	}
	cells, err := c.d.ReadBack(target, oids)
	if err != nil {
		logf("Read back after a write failed: host %s: %v", host, err)
		return
	}
	written := map[string]bool{}
	if c.d.ColumnOf != nil {
		for _, o := range oids {
			if col := c.d.ColumnOf(o); col != "" {
				written[col] = true
			}
		}
	}
	c.mu.Lock()
	st := c.state[key]
	var stale []string
	if st != nil {
		for _, k := range append(append([]string{}, c.d.EveryCycle...), c.d.OnSettings...) {
			for _, col := range st.moduleCols[k] {
				if written[col] {
					stale = append(stale, k)
					break
				}
			}
		}
	}
	var datas []map[string]any
	if st != nil && st.lastData != nil {
		datas = append(datas, st.lastData)
	}
	if snap := c.snapshots[key]; snap != nil && snap.Data != nil && (len(datas) == 0 || !sameMap(datas[0], snap.Data)) {
		datas = append(datas, snap.Data)
	}
	for _, data := range datas {
		for _, cell := range cells {
			col, _ := cell["column"].(string)
			if col == "" {
				continue
			}
			idx := reads.String(cell["index"])
			if sc, ok := data["scalars"].(map[string]map[string]any); ok && idx == "0" && sc[col] != nil {
				h := healthCell(cell)
				h["oid"] = cell["oid"]
				sc[col] = h
				continue
			}
			for _, v := range data {
				for _, row := range rows(v) {
					if row != nil && reads.String(row["index"]) == idx {
						if _, has := row[col]; has {
							row[col] = healthCell(cell)
							break
						}
					}
				}
			}
		}
	}
	c.mu.Unlock()
	logf("Read back after a write: host %s, %d OIDs, re-read %s", host, len(oids), strings.Join(stale, ","))
	if len(stale) > 0 {
		c.rereadAfterWrite(key, target, stale)
	}
}

// rereadAfterWrite reads again the panels a write touched, at once: not
// behind the write's hold (WriteQuiet) nor behind a full read in flight.
// A full read that began before the write was stopped by it, and one that
// begins after reads the written values, so neither can overwrite this
// read with older ones. The read gives way to the page's own requests
// (it runs in the background, like the collector's). On the lab switch
// the time zone written while the first full read ran showed after 55 s
// when this waited behind the hold and the next full read.
func (c *Collector) rereadAfterWrite(key string, target map[string]any, modules []string) {
	defer func() {
		if r := recover(); r != nil {
			logf("Read again after a write failed: %s: %v", key, r)
		}
	}()
	c.readPartsInto(key, target, nil, modules, nil, nil)
}
