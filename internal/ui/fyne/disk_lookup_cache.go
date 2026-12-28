package fyne

import "sync"

// diskLookupEntry caches one key's resolved folder; "" means not installed. A custom
// path resolves to its executable instead, to itself when it holds none, or to blockedExe.
type diskLookupEntry struct {
	folder  string
	pending bool
}

// diskLookupCache memoises installed-folder and custom-path lookups off the UI
// thread, where a stat on an unreachable network share would hang. A stale answer
// is wrong, so there is no TTL; a launch, library delete, settings save or F5 calls invalidate().
type diskLookupCache struct {
	mu  sync.Mutex
	gen int
	m   map[string]diskLookupEntry
}

func newDiskLookupCache() *diskLookupCache {
	return &diskLookupCache{m: make(map[string]diskLookupEntry)}
}

// lookup reports a pending or missing entry as not known.
func (c *diskLookupCache) lookup(key string) (folder string, known bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || e.pending {
		return "", false
	}
	return e.folder, true
}

// markPending claims the compute slot for key. It returns the generation to pass
// to store; start is false if the key is already known or in flight.
func (c *diskLookupCache) markPending(key string) (gen int, start bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[key]; ok {
		return c.gen, false
	}
	c.m[key] = diskLookupEntry{pending: true}
	return c.gen, true
}

// store records a result only if gen still matches. A compute that started before
// the last invalidate() is dropped, so it cannot overwrite the fresh recompute.
func (c *diskLookupCache) store(key, folder string, gen int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen {
		return
	}
	c.m[key] = diskLookupEntry{folder: folder}
}

// invalidate clears every entry and bumps the generation, so a compute still in
// flight has its store dropped.
func (c *diskLookupCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen++
	c.m = make(map[string]diskLookupEntry)
}
