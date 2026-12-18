package main

import (
	"runtime"
	"runtime/debug"
)

// Product identity. Shown in the window title and the About dialog.
const (
	appName        = "Consen - Scribble"
	appDescription = "Cross-platform Git GUI: commit graph, staging by hunk, branches, merge/rebase, stash and remotes."
)

// Build metadata, injected at build time:
//
//	-ldflags "-X main.version=1.2.3 -X main.commit=abc1234 -X main.buildDate=2026-12-16T10:00:00Z"
//
// scripts/build*.sh, scripts/build.ps1 and the GitHub workflows set them.
var (
	version   = "dev"
	commit    = ""
	buildDate = ""
)

// AppInfo is what the About dialog shows.
type AppInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	BuildDate   string `json:"buildDate"`
	GoVersion   string `json:"goVersion"`
	Platform    string `json:"platform"`
}

func appInfo() AppInfo {
	c := commit
	if c == "" { // fall back to the VCS stamp Go embeds in `go build` binaries
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" && len(s.Value) >= 7 {
					c = s.Value[:7]
				}
			}
		}
	}
	return AppInfo{
		Name:        appName,
		Description: appDescription,
		Version:     version,
		Commit:      c,
		BuildDate:   buildDate,
		GoVersion:   runtime.Version(),
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
	}
}

// GetAppInfo returns product name and build version for the About dialog.
func (a *App) GetAppInfo() AppInfo { return appInfo() }
