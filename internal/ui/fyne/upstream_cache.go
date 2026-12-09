package fyne

import (
	"sync"
	"time"
)

// upstreamEntry caches only the newest upstream tag for one client track. Whether
// that tag is installed is re-resolved on each render, so a download shows without
// waiting for the TTL.
type upstreamEntry struct {
	tag     string
	state   upstreamState
	fetched time.Time
}

// upstreamCache holds the newest upstream tag per client track. Render reads and
// background writes both take the mutex.
type upstreamCache struct {
	mu  sync.Mutex
	m   map[string]upstreamEntry
	ttl time.Duration
	now func() time.Time
}

func newUpstreamCache() *upstreamCache {
	return &upstreamCache{
		m:   make(map[string]upstreamEntry),
		ttl: 10 * time.Minute,
		now: time.Now,
	}
}

// fresh reports whether an entry can skip a refetch. Pending is always fresh; ok
// and failed stay fresh for the TTL, so a failure shows Grey with no retry until
// then. The caller must hold the lock.
func (c *upstreamCache) fresh(e upstreamEntry, ok bool) bool {
	if !ok {
		return false
	}
	switch e.state {
	case pendingUpstream:
		return true
	case okUpstream, failedUpstream:
		return c.now().Sub(e.fetched) < c.ttl
	default:
		return false
	}
}

// get returns the entry and whether it is fresh.
func (c *upstreamCache) get(track string) (upstreamEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[track]
	return e, c.fresh(e, ok)
}

// markPending claims the fetch slot for a track and records a pending entry. It
// returns false if a fresh or pending entry already exists.
func (c *upstreamCache) markPending(track string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[track]
	if c.fresh(e, ok) {
		return false
	}
	c.m[track] = upstreamEntry{state: pendingUpstream, fetched: c.now()}
	return true
}

func (c *upstreamCache) store(track, tag string, state upstreamState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[track] = upstreamEntry{tag: tag, state: state, fetched: c.now()}
}

// versionListCache keeps each client's fetched version list for the editor's
// dropdown, so reopening the editor doesn't refetch it every time.
type versionListCache struct {
	mu      sync.Mutex
	lists   map[string][]string
	fetched map[string]time.Time
}

func (c *versionListCache) get(client string) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.fetched[client]) > 10*time.Minute {
		return nil, false
	}
	list, ok := c.lists[client]
	return list, ok
}

func (c *versionListCache) put(client string, list []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lists == nil {
		c.lists, c.fetched = map[string][]string{}, map[string]time.Time{}
	}
	c.lists[client], c.fetched[client] = list, time.Now()
}

func (c *versionListCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lists, c.fetched = nil, nil
}

// expire drops answers at least minAge old, so they refetch. A pending fetch and a
// younger answer stay, so holding F5 can't flood the release servers.
func (c *upstreamCache) expire(minAge time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, e := range c.m {
		if e.state != pendingUpstream && c.now().Sub(e.fetched) >= minAge {
			delete(c.m, key)
		}
	}
}

// invalidate drops every cached answer, so a changed mirror or API URL cannot
// keep serving tags fetched from the old source for the rest of the TTL.
func (c *upstreamCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = make(map[string]upstreamEntry)
}
