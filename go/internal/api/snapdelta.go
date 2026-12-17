package api

import (
	"encoding/json"
	"hash/fnv"
	"sync"

	"github.com/josvitt/sbs-management-tool/go/internal/collector"
	"github.com/josvitt/sbs-management-tool/go/internal/store"
)

// The snapshot route sends a page that already holds a read only the parts
// of the newer read that changed (GET /api/collector/snapshot?have=<token>
// &delta=1): a whole read of .253 is about 800 KB of JSON, most of it the
// same settings as last time. The page names the read it holds by its
// have token; the server remembers the parts of the last few reads it sent
// for each switch, by a hash of each part's JSON.

const deltaKeep = 4

type sentRead struct {
	token string
	parts map[string]uint64
}

type deltaCache struct {
	mu sync.Mutex
	m  map[string][]sentRead // host -> the newest reads sent, newest last
}

func newDeltaCache() *deltaCache { return &deltaCache{m: map[string][]sentRead{}} }

func (d *deltaCache) find(host, token string) map[string]uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, r := range d.m[host] {
		if r.token == token {
			return r.parts
		}
	}
	return nil
}

func (d *deltaCache) note(host, token string, parts map[string]uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	list := d.m[host]
	for _, r := range list {
		if r.token == token {
			return
		}
	}
	list = append(list, sentRead{token, parts})
	if len(list) > deltaKeep {
		list = list[len(list)-deltaKeep:]
	}
	d.m[host] = list
}

func hashOf(b []byte) uint64 {
	h := fnv.New64a()
	h.Write(b)
	return h.Sum64()
}

// snapshotAnswer is the snapshot route's answer to a page that asked for a
// delta: the whole snapshot when the read it holds is not remembered, else
// the snapshot with data holding only the parts that changed and removed
// naming the parts that went. Called under the collector's lock.
func (s *Server) snapshotAnswer(snap *collector.Snapshot, have string, delta bool) []byte {
	pub := snap.Public()
	data, _ := pub["data"].(map[string]any)
	if data == nil {
		return jsonOf(pub)
	}
	parts := make(map[string]json.RawMessage, len(data))
	hashes := make(map[string]uint64, len(data))
	for k, v := range data {
		b := jsonOf(v)
		parts[k] = b
		hashes[k] = hashOf(b)
	}
	token := haveToken(data)
	var base map[string]uint64
	if delta {
		base = s.deltas.find(snap.Host, have)
	}
	// Noted whatever was asked: the page's next look can be a delta.
	s.deltas.note(snap.Host, token, hashes)
	if base == nil {
		pub["data"] = parts
		return jsonOf(pub)
	}
	changed := map[string]json.RawMessage{}
	for k, b := range parts {
		if h, ok := base[k]; !ok || h != hashes[k] {
			changed[k] = b
		}
	}
	removed := []string{}
	for k := range base {
		if _, ok := parts[k]; !ok {
			removed = append(removed, k)
		}
	}
	o := store.Obj{{K: "delta", V: true}, {K: "base", V: have}}
	for _, k := range []string{"at", "host", "target", "error", "probe", "checks"} {
		if v, ok := pub[k]; ok {
			o = append(o, store.Field{K: k, V: v})
		}
	}
	o = append(o, store.Field{K: "data", V: changed}, store.Field{K: "removed", V: removed})
	return jsonOf(o)
}
