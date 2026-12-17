package main

import (
	"consen-scribble/internal/git"
	"consen-scribble/internal/recent"
	"consen-scribble/internal/settings"
)

// DashboardData is what the start page shows: the saved categories and pins,
// the recent list, and the current branch of every repository in either.
type DashboardData struct {
	Dashboard settings.Dashboard `json:"dashboard"`
	Recent    []string           `json:"recent"`
	Infos     []RecentRepoInfo   `json:"infos"`
	Warning   string             `json:"warning"`
	ReadOnly  bool               `json:"readOnly"` // the settings file is from a newer version; saving is refused
}

// DashboardData reads the recent list and the dashboard section. It only peeks
// at the settings file (App.LoadSettings alone moves a damaged file aside), so
// a damaged file gives an empty dashboard and a warning.
func (a *App) DashboardData() DashboardData {
	out := DashboardData{
		Dashboard: settings.Dashboard{Categories: []settings.Category{}, Pinned: []string{}},
		Recent:    recent.Load(),
	}
	if out.Recent == nil {
		out.Recent = []string{}
	}
	f, err := a.settings.Peek()
	switch {
	case err != nil:
		out.Warning = git.RedactURL(err.Error())
	case f.Version > settings.Version:
		out.ReadOnly = true
		out.Warning = settings.ErrNewerVersion.Error()
		out.Dashboard = f.Dashboard
	default:
		out.Dashboard = f.Dashboard
	}
	seen := map[string]bool{}
	union := []string{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			union = append(union, p)
		}
	}
	for _, p := range out.Recent {
		add(p)
	}
	for _, p := range out.Dashboard.Pinned {
		add(p)
	}
	for _, c := range out.Dashboard.Categories {
		for _, p := range c.Repos {
			add(p)
		}
	}
	out.Infos = a.repoInfos(union)
	return out
}

// SaveDashboard validates and stores the categories and pins.
func (a *App) SaveDashboard(d settings.Dashboard) error { return a.settings.SaveDashboard(d) }
