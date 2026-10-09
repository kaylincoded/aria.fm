package app

import (
	"sync"

	"aria.fm/pkg/types"
)

// stationCache caches resolved station snapshots by the seed the caller
// asked for (see GetStation), so revisiting a radio page is stable: a fresh
// resolve can order tracks differently (aria.fm-q5bs). No path holds this
// lock and a.mu at the same time.
type stationCache struct {
	mu    sync.RWMutex
	views map[string]*types.StationView
}

func newStationCache() *stationCache {
	return &stationCache{views: make(map[string]*types.StationView)}
}

// get returns the cached snapshot for seed, or nil on a miss.
func (c *stationCache) get(seed string) *types.StationView {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.views[seed]
}

// put stores the snapshot under the seed that was asked for. Snapshots are
// immutable; callers never mutate them.
func (c *stationCache) put(seed string, v *types.StationView) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.views[seed] = v
}

// clear drops every snapshot. Called when a station starts via StartRadio,
// whose resolve order differs from any cached snapshot, so stale lists can
// never linger under a seed the user just restarted.
func (c *stationCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.views)
}
