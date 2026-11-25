package fyne

import "sync/atomic"

// debounceGuard lets a delayed check drop its result once a newer one is scheduled;
// time.Timer.Stop cannot cancel a started callback. It is atomic because the test
// driver runs fyne.Do inline, so current() and next() can race off the UI thread.
type debounceGuard struct {
	gen atomic.Int64
}

// next bumps and returns the generation to capture before starting a new check.
func (g *debounceGuard) next() int64 {
	return g.gen.Add(1)
}

// current reports whether gen is still the latest; on false, discard the result.
func (g *debounceGuard) current(gen int64) bool {
	return gen == g.gen.Load()
}
