package main

import "consen-scribble/internal/git"

func (a *App) ListSubmodules() ([]git.Submodule, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.ListSubmodules(a.ctx)
}

func (a *App) InitSubmodules(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.InitSubmodules(a.ctx, paths)
}

func (a *App) SyncSubmodules(paths []string) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.SyncSubmodules(a.ctx, paths)
}

func (a *App) RemoveSubmodule(path string, force bool) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.RemoveSubmodule(a.ctx, path, force)
}

// AddSubmodule clones and stages a new submodule (progress events, cancellable).
func (a *App) AddSubmodule(opID string, opts git.AddSubmoduleOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	return finish(r.AddSubmodule(ctx, opts, onLine))
}

// UpdateSubmodules updates (and optionally initializes) submodules (progress events, cancellable).
func (a *App) UpdateSubmodules(opID string, opts git.UpdateSubmodulesOptions) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	ctx, onLine, finish := a.beginOp(opID)
	err = r.UpdateSubmodules(ctx, opts, onLine)
	if err == nil {
		a.afterEvent(r, "afterSubmoduleUpdate")
	}
	return finish(err)
}

// ChangedSubmodules lists the direct submodules whose recorded commit differs between two revisions.
func (a *App) ChangedSubmodules(from, to string) ([]string, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.ChangedSubmodules(a.ctx, from, to)
}
