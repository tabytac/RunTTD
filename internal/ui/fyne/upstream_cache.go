package fyne

import (
	"sync"
	"time"
)

// upstreamEntry is one per-client-track cache record. It caches only the network
// fact (the newest upstream tag); whether that tag is installed on disk is
// re-resolved on each render, so a download is reflected immediately rather than
// waiting for the TTL.
type upstreamEntry struct {
	tag     string // newest upstream tag
	state   upstreamState
	fetched time.Time
}

// upstreamCache holds the newest-upstream result per client track, keyed by
// client ID ("jgrpp", "vanilla", "vanilla-nightly"). Reads (render) and writes
// (background goroutines) both take the mutex.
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

// fresh reports whether an entry should be trusted without re-fetching. Pending
// is always fresh (a fetch is in flight). ok and failed are fresh within the TTL
// (failure is cached as Grey; no retry until TTL expires). Absent is never fresh.
// Caller must hold the lock.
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

// get returns the entry and whether it is fresh (trustworthy without re-fetch).
func (c *upstreamCache) get(track string) (upstreamEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[track]
	return e, c.fresh(e, ok)
}

// markPending atomically claims the fetch slot for a track. It returns true if
// the caller should start the fetch (no fresh entry and none in flight), and
// records a pending entry. Returns false if a fresh/pending entry already exists.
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

// store records a completed fetch result under the lock.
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

// invalidate drops every cached answer, so a changed mirror or API URL cannot
// keep serving tags fetched from the old source for the rest of the TTL.
func (c *upstreamCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = make(map[string]upstreamEntry)
}
