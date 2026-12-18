package main

import (
	"consen-scribble/internal/git"
)

// configRunner returns the Runner for git config calls: the open repository,
// else the neutral temp directory (never the process's current directory).
// "local" needs a repository.
func (a *App) configRunner(scope string) (*git.Runner, error) {
	if r, err := a.repo(); err == nil {
		return r, nil
	}
	if scope == "local" {
		return nil, errNoRepo
	}
	return git.NoRepoRunner()
}

// GitConfigGet reads a key in scope ("" = effective value).
func (a *App) GitConfigGet(scope, key string) (git.ConfigValue, error) {
	r, err := a.configRunner(scope)
	if err != nil {
		return git.ConfigValue{}, err
	}
	return r.GitConfigGet(a.ctx, scope, key)
}

// GitConfigSet sets a key in scope (global, local or system).
func (a *App) GitConfigSet(scope, key, value string) error {
	r, err := a.configRunner(scope)
	if err != nil {
		return err
	}
	return r.GitConfigSet(a.ctx, scope, key, value)
}

// GitConfigUnset removes a key in scope.
func (a *App) GitConfigUnset(scope, key string) error {
	r, err := a.configRunner(scope)
	if err != nil {
		return err
	}
	return r.GitConfigUnset(a.ctx, scope, key)
}

// GitConfigList lists the entries of scope ("" = all scopes).
func (a *App) GitConfigList(scope string) ([]git.ConfigEntry, error) {
	r, err := a.configRunner(scope)
	if err != nil {
		return nil, err
	}
	return r.GitConfigList(a.ctx, scope)
}

// CheckSetup reports problems with the git installation and identity.
func (a *App) CheckSetup() []git.SetupIssue {
	r, err := a.repo()
	if err != nil {
		if r, err = git.NoRepoRunner(); err != nil {
			return []git.SetupIssue{}
		}
	}
	return r.CheckSetup(a.ctx)
}
