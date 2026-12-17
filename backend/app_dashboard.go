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
	ReadOnly  bool               `json:"readOnly"` // newer-version or damaged settings file: edits are refused
}

// DashboardData reads the recent list and the dashboard section. It only peeks
// at the settings file (App.LoadSettings alone moves a damaged file aside), so
// a damaged file gives an empty, read-only dashboard and a warning (saving
// would move it aside).
func (a *App) DashboardData() DashboardData {
	f, err := a.settings.Peek()
	v := settings.BuildDashboardView(f, err, recent.Load(), git.RedactURL)
	return DashboardData{
		Dashboard: v.Dashboard, Recent: v.Recent, Infos: a.repoInfos(v.Paths),
		Warning: v.Warning, ReadOnly: v.ReadOnly,
	}
}

// SaveDashboard validates and stores the categories and pins.
func (a *App) SaveDashboard(d settings.Dashboard) error { return a.settings.SaveDashboard(d) }
