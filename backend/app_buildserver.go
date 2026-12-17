package main

import (
	"context"
	"errors"
	"regexp"
	"time"

	"consen-scribble/internal/buildserver"
	"consen-scribble/internal/git"
	"consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"
)

const (
	maxBuildHashes = 200
	buildTimeout   = 30 * time.Second
)

var buildHash = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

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
	list := hosting.DescribeRemotes(remotes, a.hostServers())
	var remote *hosting.Repo
	if cfg.Remote != "" {
		for i := range list {
			if list[i].Remote == cfg.Remote {
				remote = &list[i].Repo
			}
		}
	} else if h, ok := hosting.PickDefault(list, r.DefaultRemote(a.ctx)); ok {
		remote = &h.Repo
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

func checkBuildHashes(hashes []string) error {
	if len(hashes) > maxBuildHashes {
		return errors.New("too many commits")
	}
	for _, h := range hashes {
		if !buildHash.MatchString(h) {
			return errors.New("invalid commit hash")
		}
	}
	return nil
}

// BuildStatuses gives the build status of the visible commits of the
// repository the grid loaded for (root). Off or another repository: an empty
// page, and no provider is built.
func (a *App) BuildStatuses(root string, hashes []string, force bool) (buildserver.StatusPage, error) {
	empty := buildserver.StatusPage{Statuses: map[string]buildserver.Status{}}
	if err := checkBuildHashes(hashes); err != nil {
		return empty, err
	}
	r, err := a.repo()
	if err != nil {
		return empty, err
	}
	if !git.SamePath(root, r.Dir) {
		return empty, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, buildTimeout)
	defer cancel()
	return buildserver.Gate(ctx, a.builds, a.buildEnabled(),
		func() (buildserver.Spec, error) { return a.buildSpec(r) }, a.buildProvider, hashes, force)
}

// BuildReport lists the builds of one commit for the Build report tab.
func (a *App) BuildReport(opID, hash string) ([]buildserver.Build, error) {
	if !buildHash.MatchString(hash) {
		return nil, errors.New("invalid commit hash")
	}
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	if !a.buildEnabled() {
		return []buildserver.Build{}, nil
	}
	spec, err := a.buildSpec(r)
	if err != nil {
		return nil, err
	}
	if spec.Type == "none" || spec.Type == "" {
		return []buildserver.Build{}, nil
	}
	p, err := a.buildProvider(spec)
	if err != nil {
		return nil, err
	}
	ctx, finish := a.beginNetOp(opID)
	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	builds, err := p.ForCommit(ctx, hash)
	if err = finish(err); err != nil {
		return nil, err
	}
	if builds == nil {
		builds = []buildserver.Build{}
	}
	return builds, nil
}
