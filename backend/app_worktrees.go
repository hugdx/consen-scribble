package main

import "consen-scribble/internal/git"

// RepositoryLocation reports the worktree root, git dirs and superproject.
func (a *App) RepositoryLocation() (git.RepoLocation, error) {
	r, err := a.repo()
	if err != nil {
		return git.RepoLocation{}, err
	}
	return r.Location(a.ctx)
}

func (a *App) ListWorktrees() ([]git.Worktree, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.ListWorktrees(a.ctx)
}

func (a *App) AddWorktree(opts git.AddWorktreeOptions) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.AddWorktree(a.ctx, opts)
}

func (a *App) RemoveWorktree(path string, force bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.RemoveWorktree(a.ctx, path, force)
}

func (a *App) MoveWorktree(from, to string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.MoveWorktree(a.ctx, from, to)
}

func (a *App) LockWorktree(path, reason string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.LockWorktree(a.ctx, path, reason)
}

func (a *App) UnlockWorktree(path string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.UnlockWorktree(a.ctx, path)
}

// PruneWorktrees removes (or with dryRun only lists) stale worktree entries.
func (a *App) PruneWorktrees(dryRun bool) ([]string, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.PruneWorktrees(a.ctx, dryRun)
}
