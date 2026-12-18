package main

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"consen-scribble/internal/git"
	"consen-scribble/internal/scripts"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Running long operations, keyed by the frontend-chosen opID.
var (
	opsMu sync.Mutex
	ops   = map[string]context.CancelFunc{}
)

const progressInterval = 50 * time.Millisecond // ~20 events/sec

func (a *App) ListRemotes() ([]git.Remote, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.ListRemotes(a.ctx)
}

func (a *App) AddRemote(name, url string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.AddRemote(a.ctx, name, url)
}

func (a *App) RemoveRemote(name string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	defer a.holdBackground()()
	return r.RemoveRemote(a.ctx, name)
}

func (a *App) SetRemoteURL(name, url string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SetRemoteURL(a.ctx, name, url)
}

func (a *App) RenameRemote(oldName, newName string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	defer a.holdBackground()()
	return r.RenameRemote(a.ctx, oldName, newName)
}

// SetRemotePushURL sets the push URL; "" removes it.
func (a *App) SetRemotePushURL(name, url string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SetRemotePushURL(a.ctx, name, url)
}

func (a *App) SetRemoteFetchRefspecs(name string, refspecs []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	defer a.holdBackground()()
	return r.SetRemoteFetchRefspecs(a.ctx, name, refspecs)
}

// PruneRemote deletes stale remote-tracking branches of remote.
func (a *App) PruneRemote(opID, remote string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	return finish(r.PruneRemote(ctx, remote, onLine))
}

func (a *App) IsShallowRepository() (bool, error) {
	r, err := a.repo()
	if err != nil {
		return false, err
	}
	return r.IsShallow(a.ctx)
}

// ListRemoteBranches lists the branches of a remote name or URL.
func (a *App) ListRemoteBranches(opID, remote string) ([]git.RemoteHead, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	ctx, _, finish := a.beginOp(opID)
	heads, err := r.ListRemoteBranches(ctx, remote)
	return heads, finish(err)
}

// beginOp registers a cancellable context for opID and returns the progress
// callback (throttled) and a finish func that flushes and emits the Done event.
func (a *App) beginOp(opID string) (ctx context.Context, onLine func(string), finish func(error) error) {
	ctx, cancel := context.WithCancel(a.ctx)
	ctx = git.WithOpID(ctx, opID)
	opsMu.Lock()
	ops[opID] = cancel
	opsMu.Unlock()

	var (
		mu      sync.Mutex
		last    time.Time
		pending string
		percent = -1
	)
	emit := func(line string, pct int) {
		runtime.EventsEmit(a.ctx, "git:progress", git.ProgressEvent{OpID: opID, Line: line, Percent: pct})
	}
	// Wait for a running background fetch instead of killing it. Cancelling
	// the op while it waits returns at once (the command then fails as
	// cancelled); the hold is already dropped in that case.
	releaseBg := func() {}
	if bg := a.bg.Load(); bg != nil {
		if bg.Running() {
			emit("Waiting for the background fetch to finish…", -1)
		}
		if rel, err := bg.Hold(ctx); err == nil {
			releaseBg = rel
		}
	}
	onLine = func(line string) {
		mu.Lock()
		defer mu.Unlock()
		if p := git.ParsePercent(line); p >= 0 {
			percent = p
		}
		if time.Since(last) >= progressInterval {
			last, pending = time.Now(), ""
			emit(line, percent)
		} else {
			pending = line
		}
	}
	finish = func(err error) error {
		mu.Lock()
		if pending != "" {
			emit(pending, percent)
		}
		mu.Unlock()
		opsMu.Lock()
		delete(ops, opID)
		opsMu.Unlock()
		cancel()
		releaseBg()
		err = git.AuthHint(err)
		ev := git.ProgressEvent{OpID: opID, Percent: percent, Done: true}
		if err != nil {
			ev.Error = err.Error()
		} else {
			ev.Percent = 100
		}
		runtime.EventsEmit(a.ctx, "git:progress", ev)
		return err
	}
	return
}

func (a *App) Fetch(opID string, opts git.FetchOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	if err := a.beforeEvent(ctx, r, "beforeFetch", onLine); err != nil {
		return finish(err)
	}
	err = finish(r.Fetch(ctx, opts, onLine))
	if err == nil {
		a.afterEvent(r, "afterFetch")
	}
	return err
}

func (a *App) Pull(opID string, opts git.PullOptions) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	ctx, onLine, finish := a.beginOp(opID)
	// A pull in "fetch" mode is a fetch: it fires the fetch events.
	before, after := scripts.PullEvents(opts.Mode)
	fetchOnly := opts.Mode == "fetch"
	if err := a.beforeEvent(ctx, r, before, onLine); err != nil {
		return git.OpResult{Conflicts: []string{}}, finish(err)
	}
	res, err := r.Pull(ctx, opts, onLine)
	err = finish(err)
	if err == nil && (fetchOnly || res.Success && !res.InProgress) {
		a.afterEvent(r, after)
	}
	return res, err
}

func (a *App) Push(opID string, opts git.PushOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	if err := a.beforeEvent(ctx, r, "beforePush", onLine); err != nil {
		return finish(err)
	}
	err = finish(r.Push(ctx, opts, onLine))
	if err == nil {
		a.afterEvent(r, "afterPush")
	}
	return err
}

// PushTag pushes one tag to remote ("" = the default remote).
func (a *App) PushTag(opID, remote, name string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	return finish(r.PushTag(ctx, remote, name, onLine))
}

// DeleteRemoteTag deletes one tag on remote ("" = the default remote).
func (a *App) DeleteRemoteTag(opID, remote, name string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	return finish(r.DeleteRemoteTag(ctx, remote, name, onLine))
}

// DeleteRemoteBranches deletes remote-tracking branches such as "origin/feat"
// on their remotes (`git push origin --delete feat ...`).
func (a *App) DeleteRemoteBranches(opID string, names []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	return finish(r.DeleteRemoteBranches(ctx, names, onLine))
}

// Clone clones a repository and returns the new repository's absolute path,
// WITHOUT opening it (the frontend tabs queue does that); "" for a bare clone.
func (a *App) Clone(opID string, opts git.CloneOptions) (string, error) {
	ctx, onLine, finish := a.beginOp(opID)
	if err := finish((&git.Runner{}).Clone(ctx, opts, onLine)); err != nil {
		return "", err
	}
	if opts.Bare {
		return "", nil
	}
	return filepath.Abs(opts.Directory)
}

// CancelOperation cancels a running long operation by opID.
func (a *App) CancelOperation(opID string) {
	opsMu.Lock()
	cancel := ops[opID]
	opsMu.Unlock()
	if cancel != nil {
		cancel()
	}
}
