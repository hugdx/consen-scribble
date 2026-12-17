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
