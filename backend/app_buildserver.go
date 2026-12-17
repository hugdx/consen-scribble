package main

import (
	"context"
	"time"

	"consen-scribble/internal/buildserver"
	"consen-scribble/internal/git"
	"consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"
)

const buildTimeout = 30 * time.Second

// BuildServerInfo says whether build status is on for the open repository and
// where it comes from.
type BuildServerInfo struct {
	Enabled bool   `json:"enabled"`
	Type    string `json:"type"`
	Label   string `json:"label"`
	Error   string `json:"error"`
}

// buildEnabled reads the global switch without touching the file.
func (a *App) buildEnabled() bool {
	f, _ := a.settings.Peek()
	return f.Integrations.BuildStatus.Enabled
}

// buildSpec resolves the repository's setting and its hosted remote. It only
// reads: a damaged consen.json is never moved aside (PeekRepoIntegrations).
// A configured remote that is not hosted turns build status off with that reason.
func (a *App) buildSpec(r *git.Runner) (buildserver.Spec, error) {
	loc, err := r.Location(a.ctx)
	if err != nil {
		return buildserver.Spec{}, err
	}
	cfg := settings.PeekRepoIntegrations(loc.CommonDir).BuildServer
	remotes, err := r.ListRemotes(a.ctx)
	if err != nil {
		return buildserver.Spec{}, err
	}
	remote, err := buildserver.PickBuildRemote(hosting.DescribeRemotes(remotes, a.hostServers()), cfg.Remote, r.DefaultRemote(a.ctx))
	if err != nil {
		return buildserver.Spec{}, err
	}
	return buildserver.Resolve(cfg, remote)
}

func (a *App) buildProvider(spec buildserver.Spec) (buildserver.Provider, error) {
	c, err := a.netClient()
	if err != nil {
		return nil, err
	}
	return buildserver.New(spec, c, a.authFor(spec.AuthKind, spec.APIURL))
}

// BuildServerInfo reports the build status setting of the open repository.
// It makes no request.
func (a *App) BuildServerInfo() (BuildServerInfo, error) {
	r, err := a.repo()
	if err != nil {
		return BuildServerInfo{}, err
	}
	if !a.buildEnabled() {
		return BuildServerInfo{}, nil
	}
	spec, err := a.buildSpec(r)
	if err != nil {
		return BuildServerInfo{Error: git.RedactURL(err.Error())}, nil
	}
	return BuildServerInfo{Enabled: spec.Type != "none", Type: spec.Type, Label: spec.Label}, nil
}

// BuildStatuses gives the build status of the visible commits (full lower-case
// hashes) of the repository the grid loaded for (root). Off, no repository or
// another repository: an empty page, and no provider is built.
func (a *App) BuildStatuses(root string, hashes []string, force bool) (buildserver.StatusPage, error) {
	empty := buildserver.StatusPage{Statuses: map[string]buildserver.Status{}}
	if err := buildserver.CheckHashes(hashes); err != nil {
		return empty, err
	}
	r, err := a.repo()
	if err != nil || !git.SamePath(root, r.Dir) {
		return empty, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, buildTimeout)
	defer cancel()
	return buildserver.Gate(ctx, a.builds, a.buildEnabled(),
		func() (buildserver.Spec, error) { return a.buildSpec(r) }, a.buildProvider, hashes, force)
}

// BuildReport lists the builds of one commit (a full lower-case hash) for the
// Build report tab of the repository the tab loaded for (root).
func (a *App) BuildReport(opID, root, hash string) ([]buildserver.Build, error) {
	if err := buildserver.CheckHashes([]string{hash}); err != nil {
		return nil, err
	}
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	if !git.SamePath(root, r.Dir) {
		return []buildserver.Build{}, nil
	}
	ctx, finish := a.beginNetOp(opID)
	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	builds, err := buildserver.Report(ctx, a.buildEnabled(),
		func() (buildserver.Spec, error) { return a.buildSpec(r) }, a.buildProvider, hash)
	if err = finish(err); err != nil {
		return nil, err
	}
	return builds, nil
}
