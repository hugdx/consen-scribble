package main

import (
	"errors"
	"os"
	"os/exec"

	"consen-scribble/internal/git"
	"consen-scribble/internal/tools"
)

// LfsInfo reports whether Git LFS is available and what the repository tracks.
func (a *App) LfsInfo() (git.LfsInfo, error) {
	r, err := a.repo()
	if err != nil {
		return git.LfsInfo{Patterns: []git.LfsPattern{}}, err
	}
	return r.LfsInfo(a.ctx)
}

// LfsAvailable is the cheap check behind the menu entry: git-lfs is installed
// (cached `git lfs version`); no repository scan, no error.
func (a *App) LfsAvailable() bool {
	r, err := a.repo()
	if err != nil {
		return false
	}
	return r.LfsAvailable(a.ctx)
}

// LfsInstall installs the LFS hooks for this repository.
func (a *App) LfsInstall() error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.LfsInstall(a.ctx)
}

// LfsTrack tracks patterns with Git LFS.
func (a *App) LfsTrack(patterns []string, lockable bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.LfsTrack(a.ctx, patterns, lockable)
}

// LfsUntrack stops tracking patterns.
func (a *App) LfsUntrack(patterns []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.LfsUntrack(a.ctx, patterns)
}

// LfsLocks lists the file locks on the LFS server; a cancellable operation.
func (a *App) LfsLocks(opID string) ([]git.LfsLock, error) {
	r, err := a.repo()
	if err != nil {
		return []git.LfsLock{}, err
	}
	ctx, _, finish := a.beginOp(opID)
	locks, err := r.LfsLocks(ctx)
	if locks == nil {
		locks = []git.LfsLock{}
	}
	return locks, finish(err)
}

// LfsLock locks a file on the LFS server.
func (a *App) LfsLock(opID, path string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, _, finish := a.beginOp(opID)
	return finish(r.LfsLock(ctx, path))
}

// LfsUnlock releases a lock; force also releases other users' locks.
func (a *App) LfsUnlock(opID, path string, force bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, _, finish := a.beginOp(opID)
	return finish(r.LfsUnlock(ctx, path, force))
}

// LfsFetch downloads LFS objects; a cancellable operation with progress.
func (a *App) LfsFetch(opID string, all bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	return finish(r.LfsFetch(ctx, all, onLine))
}

// LfsPull fetches and checks out LFS objects; a cancellable operation with progress.
func (a *App) LfsPull(opID string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	return finish(r.LfsPull(ctx, onLine))
}

// SparseList reports the sparse-checkout state.
func (a *App) SparseList() (git.SparseInfo, error) {
	r, err := a.repo()
	if err != nil {
		return git.SparseInfo{Patterns: []string{}}, err
	}
	return r.SparseList(a.ctx)
}

// SparseSet enables sparse checkout and returns git's warnings.
func (a *App) SparseSet(patterns []string, cone bool) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.SparseSet(a.ctx, patterns, cone)
}

// SparseDisable turns sparse checkout off.
func (a *App) SparseDisable() error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SparseDisable(a.ctx)
}

// GourcePath returns the gource executable, or "" when it is not installed.
func (a *App) GourcePath() string { return tools.FindGource() }

// RunGource starts gource on the repository. It is not a git process: it
// stays outside the process registry, its output is discarded and it is reaped
// in the background. Only a start error is reported.
func (a *App) RunGource(extraArgs string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	path := tools.FindGource()
	if path == "" {
		return errors.New("Gource was not found. Install it (https://gource.io) and make sure it is on PATH.")
	}
	cmd := exec.Command(path, tools.GourceArgs(r.Dir, extraArgs)...)
	cmd.Dir = r.Dir
	cmd.Env = append(os.Environ(), "PATH="+git.EnrichedPath(os.Getenv("PATH")))
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
