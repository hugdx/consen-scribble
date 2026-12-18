package main

import (
	"context"
	"time"

	"consen-scribble/internal/git"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// BackgroundFetchEvent is emitted as "repo:refreshed" after a background fetch.
type BackgroundFetchEvent struct {
	Root    string `json:"root"`
	Changed bool   `json:"changed"`
	Error   string `json:"error"` // "" on success; AuthHint not applied (tooltip only)
	At      int64  `json:"at"`    // unix seconds
}

// SetBackgroundFetch fetches all remotes every `minutes` minutes without
// asking the user for anything; minutes <= 0 disables it.
func (a *App) SetBackgroundFetch(minutes int, prune bool) {
	a.bgPrune.Store(prune)
	d := time.Duration(minutes) * time.Minute
	if d < 0 {
		d = 0
	}
	a.bgEvery.Store(int64(d)) // begin1 applies it when the scheduler does not exist yet
	if bg := a.bg.Load(); bg != nil {
		bg.SetInterval(d)
	}
}

// bgBusy skips a tick when no repository is open, a user operation runs, or
// git could not be kept from prompting (no quiet askpass available).
func (a *App) bgBusy() bool {
	if a.CurrentRepository() == "" || !git.QuietAskpassAvailable() {
		return true // no repo, or no way to keep git from prompting: skip silently
	}
	opsMu.Lock()
	defer opsMu.Unlock()
	return len(ops) > 0
}

func (a *App) backgroundFetch(ctx context.Context) {
	a.mu.RLock()
	root := a.root
	a.mu.RUnlock()
	if root == "" {
		return
	}
	changed, err := (&git.Runner{Dir: root}).BackgroundFetch(ctx, a.bgPrune.Load())
	report, msg := git.BackgroundFetchReport(ctx.Err(), err)
	if !report || a.askpassDown.Load() {
		return
	}
	if a.CurrentRepository() != root { // the user switched repositories meanwhile
		return
	}
	runtime.EventsEmit(a.ctx, "repo:refreshed", BackgroundFetchEvent{Root: root, Changed: changed, Error: msg, At: time.Now().Unix()})
}

// holdBackground keeps background fetches off while a remote is being changed.
// A running fetch is never killed (that could leave refs/remotes/*.lock): the
// caller waits for it, and the UI is told through "bg:waiting" meanwhile.
func (a *App) holdBackground() (release func()) {
	bg := a.bg.Load()
	if bg == nil {
		return func() {}
	}
	if bg.Running() {
		runtime.EventsEmit(a.ctx, "bg:waiting", true)
		defer runtime.EventsEmit(a.ctx, "bg:waiting", false)
	}
	rel, err := bg.Hold(a.ctx)
	if err != nil {
		return func() {}
	}
	return rel
}
