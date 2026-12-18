package main

import "consen-scribble/internal/git"

// GetRebaseTodo returns the todo list git would start the rebase with.
func (a *App) GetRebaseTodo(opts git.RebaseOptions) ([]git.TodoItem, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	return r.RebaseTodo(a.ctx, opts)
}

func (a *App) Rebase(opts git.RebaseOptions) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.RebaseWith(a.ctx, opts)
}

func (a *App) StartInteractiveRebase(opts git.RebaseOptions, todo []git.TodoItem) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.StartInteractiveRebase(a.ctx, opts, todo)
}

func (a *App) RewordCommit(hash, message string) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.RewordCommit(a.ctx, hash, message)
}

func (a *App) EditCommit(hash string) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.EditCommit(a.ctx, hash)
}

// CreateFixupCommit creates a fixup!/squash!/amend! commit for hash and returns its hash.
func (a *App) CreateFixupCommit(hash, kind, message string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.CreateFixupCommit(a.ctx, hash, kind, message)
}

func (a *App) AmendCommit(hash string) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.AmendCommit(a.ctx, hash)
}
