package main

import "consen-scribble/internal/git"

// BisectStart begins a bisect session.
func (a *App) BisectStart(opts git.BisectStartOptions) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.BisectStart(a.ctx, opts)
}

// BisectMark marks rev (HEAD when empty) as "good", "bad" or "skip".
func (a *App) BisectMark(rev, verdict string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.BisectMark(a.ctx, rev, verdict)
}

// BisectReset ends the bisect session.
func (a *App) BisectReset() error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.BisectReset(a.ctx)
}

// BisectState reads the bisect session of the open worktree.
func (a *App) BisectState() (git.BisectInfo, error) {
	r, err := a.repo()
	if err != nil {
		return git.BisectInfo{}, err
	}
	return r.BisectState(a.ctx)
}

// BisectRun runs a script on each bisect step (progress events, cancellable).
func (a *App) BisectRun(opID, script string, args []string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	ctx, onLine, finish := a.beginOp(opID)
	out, err := r.BisectRun(ctx, script, args, onLine)
	return out, finish(err)
}
