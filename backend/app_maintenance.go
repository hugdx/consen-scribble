package main

import (
	"context"
	"errors"
	"time"

	"consen-scribble/internal/git"
)

func (a *App) CountObjects() (git.ObjectCounts, error) {
	r, err := a.repo()
	if err != nil {
		return git.ObjectCounts{}, err
	}
	return r.CountObjects(a.ctx)
}

// Gc compresses the object database; it runs as a cancellable operation.
func (a *App) Gc(opID string, opts git.GcOptions) (git.GcResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.GcResult{}, err
	}
	ctx, onLine, finish := a.beginOp(opID)
	res, err := r.Gc(ctx, opts, onLine)
	return res, finish(err)
}

func (a *App) IndexLock() (git.IndexLockInfo, error) {
	r, err := a.repo()
	if err != nil {
		return git.IndexLockInfo{}, err
	}
	return r.IndexLock(a.ctx)
}

// DeleteIndexLock removes index.lock only when nothing started by the app runs.
func (a *App) DeleteIndexLock() error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	opsMu.Lock()
	n := len(ops)
	opsMu.Unlock()
	if n > 0 || (a.bg.Load() != nil && a.bg.Load().Running()) {
		return errors.New("an operation is running in the app; wait for it or cancel it first")
	}
	return r.DeleteIndexLock(a.ctx)
}

func (a *App) RunningGitProcesses() []git.GitProcess {
	return git.RunningProcesses()
}

// KillGitProcesses cancels every app operation and the running background
// fetch, waits up to 2 s for the processes to end, then kills the rest. It
// returns how many processes were alive at the start.
func (a *App) KillGitProcesses() int {
	n := len(git.RunningProcesses())

	opsMu.Lock()
	for _, cancel := range ops {
		cancel()
	}
	opsMu.Unlock()

	if bg := a.bg.Load(); bg != nil {
		// Block first, so no new fetch can start while we wait or if the wait
		// times out; the release is deferred so every path unblocks.
		unblock := bg.Block()
		defer unblock()
		bg.CancelRunning()
		// Hold only waits for the cancelled fetch to end; it gives up after 2 s.
		hctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if rel, err := bg.Hold(hctx); err == nil {
			defer rel()
		}
		cancel()
	}

	deadline := time.Now().Add(2 * time.Second)
	for len(git.RunningProcesses()) > 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	git.KillProcesses()
	return n
}

// LostObjects lists dangling objects; fsck runs as a cancellable operation.
func (a *App) LostObjects(opID string) (git.LostObjectsResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.LostObjectsResult{Objects: []git.LostObject{}}, err
	}
	ctx, onLine, finish := a.beginOp(opID)
	res, err := r.LostObjects(ctx, onLine)
	if res.Objects == nil {
		res.Objects = []git.LostObject{}
	}
	return res, finish(err)
}

func (a *App) ObjectPreview(hash string) (git.ObjectPreview, error) {
	r, err := a.repo()
	if err != nil {
		return git.ObjectPreview{}, err
	}
	return r.ObjectPreview(a.ctx, hash)
}

func (a *App) RecoverObject(hash, kind, name string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.RecoverObject(a.ctx, hash, kind, name)
}

func (a *App) SaveLostBlob(hash, dest string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SaveLostBlob(a.ctx, hash, dest)
}

func (a *App) Reflog(ref string, skip, limit int) ([]git.ReflogEntry, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.Reflog(a.ctx, ref, skip, limit)
}
