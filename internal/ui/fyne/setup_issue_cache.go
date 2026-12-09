package fyne

import (
	"strconv"
	"strings"
	"sync"

	"fyne.io/fyne/v2"

	apppkg "runttd/internal/app"
	"runttd/internal/domain"
)

// setupIssueEntry caches one profile's ProfileSetupIssue result for signature sig.
// issue is "" for no problem and while a compute is pending, so the marker stays
// hidden until the result lands.
type setupIssueEntry struct {
	sig   string
	issue string
}

// setupIssueCache memoises ProfileSetupIssue off the UI thread; it stats user save
// and config paths, and one on an unreachable network share would freeze the render.
// It is keyed by profile name, so an edited path or mode misses on sig and recomputes.
type setupIssueCache struct {
	mu  sync.Mutex
	gen int
	m   map[string]setupIssueEntry
}

func newSetupIssueCache() *setupIssueCache {
	return &setupIssueCache{m: make(map[string]setupIssueEntry)}
}

// setupIssueSignature fingerprints the fields ProfileSetupIssue reads, plus
// docsBase, which relative paths resolve against.
func setupIssueSignature(p domain.Profile, docsBase string) string {
	return strings.Join([]string{
		docsBase, p.LaunchMode, p.SavePath, p.AutoLatestFilter, p.ServerIpPort, p.ConfigFilePath,
		strconv.FormatBool(p.SaveSearchSubfolders),
	}, "\x00")
}

// lookup reports whether the issue is known for this signature. A pending compute
// counts as known with issue "", so callers show no marker and do not re-enqueue.
func (c *setupIssueCache) lookup(name, sig string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[name]
	if !ok || e.sig != sig {
		return "", false
	}
	return e.issue, true
}

// markPending claims the compute slot for name and sig and returns the generation
// to pass to store; start is false if a fresh or in-flight entry already exists.
func (c *setupIssueCache) markPending(name, sig string) (gen int, start bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.m[name]; ok && e.sig == sig {
		return c.gen, false
	}
	c.m[name] = setupIssueEntry{sig: sig}
	return c.gen, true
}

// store drops a result from before the last invalidate, which a recheck replaces.
func (c *setupIssueCache) store(name, sig, issue string, gen int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen {
		return
	}
	c.m[name] = setupIssueEntry{sig: sig, issue: issue}
}

func (c *setupIssueCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen++
	c.m = make(map[string]setupIssueEntry)
}

// setupIssueFor returns a profile's cached setup issue, enqueueing a background
// compute on a miss and returning "" until it lands. It must not touch the disk;
// ProfileSetupIssue may stat an unreachable network share.
func (um *UIManager) setupIssueFor(profile domain.Profile) string {
	sig := setupIssueSignature(profile, um.Config.DocsBasePath)
	if issue, ok := um.setupIssues.lookup(profile.Name, sig); ok {
		return issue
	}
	um.startSetupIssueCheck(profile, sig)
	return ""
}

// startSetupIssueCheck runs one deduped background ProfileSetupIssue compute, then
// refreshes the list, and the details pane for the selected profile, on the UI thread.
func (um *UIManager) startSetupIssueCheck(profile domain.Profile, sig string) {
	gen, start := um.setupIssues.markPending(profile.Name, sig)
	if !start {
		return
	}
	// Read on the UI thread: settings can write DocsBasePath while the compute runs.
	docsBase := um.Config.DocsBasePath
	um.startAsync(func() {
		issue := apppkg.ProfileSetupIssue(profile, docsBase)
		um.setupIssues.store(profile.Name, sig, issue, gen)
		fyne.Do(func() {
			if um.profileListRefresh != nil {
				um.profileListRefresh()
			}
			if um.detailsRefresh != nil && profile.Name == um.SelectedProfileName {
				um.detailsRefresh()
			}
		})
	})
}
