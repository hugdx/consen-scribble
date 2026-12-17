package main

import (
	"fmt"

	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"
)

// RepoIntegrationsSnapshot is the open repository's integrations section.
type RepoIntegrationsSnapshot struct {
	Root         string                    `json:"root"`
	Integrations settings.RepoIntegrations `json:"integrations"`
	ReadOnly     bool                      `json:"readOnly"`
	Warning      string                    `json:"warning"`
}

// GetIntegrations reads the global integrations without touching the file.
func (a *App) GetIntegrations() (settings.Integrations, error) {
	f, err := a.settings.Peek()
	if err != nil {
		return settings.Integrations{}, err
	}
	return f.Integrations, nil
}

// SaveIntegrations validates and stores the global integrations. The stored
// accounts are kept: only the token bindings change them.
func (a *App) SaveIntegrations(i settings.Integrations) error {
	clean, err := settings.ValidateIntegrations(i)
	if err != nil {
		return err
	}
	return a.settings.SaveIntegrations(func(cur *settings.Integrations) error {
		accounts := cur.Accounts
		*cur = clean
		cur.Accounts = accounts
		return nil
	})
	// The avatar handler's provider pointer is refreshed here once it exists.
}

// GetRepoIntegrations reads the open repository's integrations.
func (a *App) GetRepoIntegrations() (RepoIntegrationsSnapshot, error) {
	r, err := a.repo()
	if err != nil {
		return RepoIntegrationsSnapshot{}, err
	}
	loc, err := r.Location(a.ctx)
	if err != nil {
		return RepoIntegrationsSnapshot{}, err
	}
	res, err := settings.LoadRepoIntegrations(loc.CommonDir)
	if err != nil {
		return RepoIntegrationsSnapshot{}, err
	}
	return RepoIntegrationsSnapshot{
		Root: loc.Root, Integrations: res.Integrations, ReadOnly: res.ReadOnly,
		Warning: git.RedactURL(res.Warning),
	}, nil
}

// SaveRepoIntegrations validates and writes the integrations for root, which
// must still be the open repository.
func (a *App) SaveRepoIntegrations(root string, ri settings.RepoIntegrations) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	if !git.SamePath(root, r.Dir) {
		return fmt.Errorf("the repository changed; settings for %s were not saved", root)
	}
	clean, err := settings.ValidateRepoIntegrations(ri)
	if err != nil {
		return err
	}
	loc, err := r.Location(a.ctx)
	if err != nil {
		return err
	}
	return settings.SaveRepoIntegrations(loc.CommonDir, clean)
}
