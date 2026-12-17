package main

import "consen-scribble/internal/git"

// FlowGetConfig reads the git-flow configuration of the repository.
func (a *App) FlowGetConfig() (git.FlowConfig, error) {
	r, err := a.repo()
	if err != nil {
		return git.FlowConfig{}, err
	}
	return r.FlowGetConfig(a.ctx)
}

// FlowInit stores the git-flow configuration, creating develop when missing.
func (a *App) FlowInit(cfg git.FlowConfig) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	return r.FlowInit(a.ctx, cfg)
}

// FlowStart starts a feature, release or hotfix branch and returns its name.
func (a *App) FlowStart(kind, name, base string) (string, error) {
	r, err := a.repo()
	if err != nil {
		return "", err
	}
	return r.FlowStart(a.ctx, kind, name, base)
}

// FlowFinish finishes a feature, release or hotfix branch. It is local and
// short, like Merge, so it is not a cancellable operation.
func (a *App) FlowFinish(kind, name string, opts git.FlowFinishOptions) (git.OpResult, error) {
	r, err := a.repo()
	if err != nil {
		return git.OpResult{}, err
	}
	return r.FlowFinish(a.ctx, kind, name, opts)
}
