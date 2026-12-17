package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// SettingsSnapshot is the global settings file as the frontend sees it.
type SettingsSnapshot struct {
	Values   map[string]json.RawMessage `json:"values"`
	Exists   bool                       `json:"exists"`
	ReadOnly bool                       `json:"readOnly"`
	Warning  string                     `json:"warning"`
	Path     string                     `json:"path"`
}

// RepoSettingsSnapshot is the open repository's consen.json.
type RepoSettingsSnapshot struct {
	Root     string                     `json:"root"`
	Path     string                     `json:"path"`
	Values   map[string]json.RawMessage `json:"values"`
	ReadOnly bool                       `json:"readOnly"`
	Warning  string                     `json:"warning"`
}

// LoadSettings reads the settings file. It is the only caller of Store.Load,
// so a damaged file is moved aside here and the warning reaches the user once.
func (a *App) LoadSettings() (SettingsSnapshot, error) {
	res, err := a.settings.Load()
	if err != nil {
		return SettingsSnapshot{}, err
	}
	return SettingsSnapshot{
		Values: res.File.Values, Exists: res.Exists, ReadOnly: res.ReadOnly,
		Warning: git.RedactURL(res.Warning), Path: a.settings.Path(),
	}, nil
}

// SaveSettings replaces the values section.
func (a *App) SaveSettings(values map[string]json.RawMessage) error {
	return a.settings.SaveValues(values)
}

// LoadRepoSettings reads the open repository's overrides from its common git dir.
func (a *App) LoadRepoSettings() (RepoSettingsSnapshot, error) {
	r, err := a.repo()
	if err != nil {
		return RepoSettingsSnapshot{}, err
	}
	loc, err := r.Location(a.ctx)
	if err != nil {
		return RepoSettingsSnapshot{}, err
	}
	res, err := settings.LoadRepo(loc.CommonDir)
	if err != nil {
		return RepoSettingsSnapshot{}, err
	}
	return RepoSettingsSnapshot{
		Root: loc.Root, Path: filepath.Join(loc.CommonDir, settings.RepoFileName),
		Values: res.Values, ReadOnly: res.ReadOnly, Warning: git.RedactURL(res.Warning),
	}, nil
}

// SaveRepoSettings writes the overrides for root, which must still be the open
// repository (a delayed write must not land in another repository).
func (a *App) SaveRepoSettings(root string, values map[string]json.RawMessage) error {
	r, err := a.repo()
	if err != nil {
		return err
	}
	if !git.SamePath(root, r.Dir) {
		return fmt.Errorf("the repository changed; settings for %s were not saved", root)
	}
	loc, err := r.Location(a.ctx)
	if err != nil {
		return err
	}
	return settings.SaveRepo(loc.CommonDir, values)
}

// SetWindowBackground matches the native window colour to the theme.
func (a *App) SetWindowBackground(dark bool) {
	if dark {
		runtime.WindowSetBackgroundColour(a.ctx, 30, 31, 34, 255)
	} else {
		runtime.WindowSetBackgroundColour(a.ctx, 255, 255, 255, 255)
	}
}
