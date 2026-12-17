package main

import (
	"context"
	"errors"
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
	if a.bg == nil {
		return
	}
	a.bg.SetInterval(time.Duration(minutes) * time.Minute)
}

// bgBusy skips a tick when no repository is open or a user operation runs.
func (a *App) bgBusy() bool {
	if a.CurrentRepository() == "" {
		return true
	}
	opsMu.Lock()
	defer opsMu.Unlock()
	return len(ops) > 0
}

// cancelBackgroundFetch aborts a fetch still running for the previous repository.
func (a *App) cancelBackgroundFetch() {
	if a.bg != nil {
		a.bg.CancelRunning()
	}
}

func (a *App) backgroundFetch(ctx context.Context) {
	a.mu.RLock()
	root := a.root
	a.mu.RUnlock()
	if root == "" {
		return
	}
	changed, err := (&git.Runner{Dir: root}).BackgroundFetch(ctx, a.bgPrune.Load())
	if errors.Is(err, git.ErrOperationInProgress) || errors.Is(err, git.ErrCancelled) || a.askpassDown.Load() {
		return
	}
	if a.CurrentRepository() != root { // the user switched repositories meanwhile
		return
	}
	ev := BackgroundFetchEvent{Root: root, Changed: changed, At: time.Now().Unix()}
	if err != nil {
		ev.Error = err.Error()
	}
	runtime.EventsEmit(a.ctx, "repo:refreshed", ev)
}
