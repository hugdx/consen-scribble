package main

import (
	"context"
	"fmt"
	"strings"

	"consen-scribble/internal/git"
	"consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"
	"consen-scribble/internal/tokens"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// hostServers returns the configured self-hosted servers. A damaged settings
// file gives none (Peek returns the defaults), never an error.
func (a *App) hostServers() []settings.HostServer {
	f, _ := a.settings.Peek()
	return f.Integrations.Servers
}

// HostedRemotes lists the remotes that are on a known host; [] when none.
func (a *App) HostedRemotes() ([]hosting.HostedRemote, error) {
	r, err := a.repo()
	if err != nil {
		return nil, err
	}
	remotes, err := r.ListRemotes(a.ctx)
	if err != nil {
		return nil, err
	}
	return hosting.DescribeRemotes(remotes, a.hostServers()), nil
}

// DefaultHosted is the remote the hosting menu acts on.
type DefaultHosted struct {
	Remote hosting.HostedRemote `json:"remote"`
	Found  bool                 `json:"found"`
}

// DefaultHostedRemote picks the default hosted remote (see hosting.PickDefault).
func (a *App) DefaultHostedRemote() (DefaultHosted, error) {
	list, err := a.HostedRemotes()
	if err != nil {
		return DefaultHosted{}, err
	}
	r, err := a.repo()
	if err != nil {
		return DefaultHosted{}, err
	}
	h, ok := hosting.PickDefault(list, r.DefaultRemote(a.ctx))
	return DefaultHosted{Remote: h, Found: ok}, nil
}

// WebURL builds the web page address of target t on the named remote.
func (a *App) WebURL(remote string, t hosting.WebTarget) (string, error) {
	list, err := a.HostedRemotes()
	if err != nil {
		return "", err
	}
	for _, h := range list {
		if h.Remote == remote {
			return hosting.WebURL(h.Repo, t)
		}
	}
	return "", fmt.Errorf("remote %q is not on a known host", remote)
}

// OpenURL opens an http(s) address in the system browser. Wails drops some
// URLs silently, so the address is made safe for it first or refused.
func (a *App) OpenURL(url string) error {
	if err := hosting.CheckBrowserURL(url); err != nil {
		return err
	}
	s := hosting.OpenerSafe(url)
	if err := hosting.CheckOpenable(s); err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, s)
	return nil
}

// ---- GitHub: pull requests, fork, search, upstream ---------------------------

// PullRequestDetail is one pull request with its comments and its diff. A diff
// that could not be read leaves Files empty and says why in DiffError.
type PullRequestDetail struct {
	Info          hosting.PullRequestInfo `json:"info"`
	Files         []git.FileDiff          `json:"files"`
	DiffTruncated bool                    `json:"diffTruncated"`
	DiffError     string                  `json:"diffError"`
}

// ForkResult is a created fork and, when asked for, the remote added for it.
// A remote that could not be added is reported in RemoteError: the fork exists.
type ForkResult struct {
	Repo        hosting.RepoInfo `json:"repo"`
	RemoteName  string           `json:"remoteName"`
	RemoteURL   string           `json:"remoteUrl"`
	RemoteError string           `json:"remoteError"`
}

// UpstreamPlan is the remote that would be added for the parent of a fork.
type UpstreamPlan = hosting.UpstreamPlan

// githubRemote resolves a remote name to a GitHub remote of the open
// repository. Every GitHub binding goes through it, so the API base always
// belongs to the remote's own host (github.com or its Enterprise server).
func (a *App) githubRemote(remote string) (r *git.Runner, remotes []git.Remote, h hosting.HostedRemote, err error) {
	if r, err = a.repo(); err != nil {
		return
	}
	if remotes, err = r.ListRemotes(a.ctx); err != nil {
		return
	}
	for _, c := range hosting.DescribeRemotes(remotes, a.hostServers()) {
		if c.Remote == remote {
			if c.Repo.Kind != hosting.GitHub {
				err = fmt.Errorf("pull requests need a GitHub remote; %q is on %s", remote, c.Repo.Kind)
				return
			}
			return r, remotes, c, nil
		}
	}
	err = fmt.Errorf("remote %q is not on a known host", remote)
	return
}

// githubFor builds the client for a remote's host with the token of that
// origin (anonymous when there is none).
func (a *App) githubFor(h hosting.HostedRemote) (*hosting.GitHubClient, error) {
	c, err := a.netClient()
	if err != nil {
		return nil, err
	}
	return &hosting.GitHubClient{Client: c, API: h.Repo.APIURL, Auth: a.authFor(tokens.KindGitHub, h.Repo.APIURL)}, nil
}

func hasRemote(remotes []git.Remote, name string) bool {
	for _, r := range remotes {
		if r.Name == name {
			return true
		}
	}
	return false
}

func remoteURLOf(remotes []git.Remote, name string) string {
	for _, r := range remotes {
		if r.Name == name {
			return r.FetchURL
		}
	}
	return ""
}

// ownerAndName splits "owner/name"; "" is the remote's own repository.
func ownerAndName(repo string, h hosting.HostedRemote) (string, string, error) {
	if repo == "" {
		return h.Repo.Owner, h.Repo.Name, nil
	}
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return "", "", fmt.Errorf("invalid repository %q", repo)
	}
	if err := hosting.ValidRepoPath(owner, name); err != nil {
		return "", "", err
	}
	return owner, name, nil
}

// RepositoryInfo reads the repository of a remote from GitHub. Clone addresses
// the server returned that do not belong to that host are dropped.
func (a *App) RepositoryInfo(opID, remote string) (hosting.RepoInfo, error) {
	_, _, h, err := a.githubRemote(remote)
	if err != nil {
		return hosting.RepoInfo{}, err
	}
	g, err := a.githubFor(h)
	if err != nil {
		return hosting.RepoInfo{}, err
	}
	ctx, finish := a.beginNetOp(opID)
	info, err := g.Repo(ctx, h.Repo.Owner, h.Repo.Name)
	if err = finish(err); err != nil {
		return hosting.RepoInfo{}, err
	}
	hosting.SanitizeGitURLs(&info, h.Repo, a.hostServers())
	return info, nil
}

// ListPullRequests lists one page of pull requests of repo ("" = the remote's
// own owner/name); state is open, closed or all.
func (a *App) ListPullRequests(opID, remote, repo, state string, page int) (hosting.PullRequestPage, error) {
	_, _, h, err := a.githubRemote(remote)
	if err != nil {
		return hosting.PullRequestPage{}, err
	}
	owner, name, err := ownerAndName(repo, h)
	if err != nil {
		return hosting.PullRequestPage{}, err
	}
	g, err := a.githubFor(h)
	if err != nil {
		return hosting.PullRequestPage{}, err
	}
	ctx, finish := a.beginNetOp(opID)
	out, err := g.ListPullRequests(ctx, owner, name, state, page)
	if err = finish(err); err != nil {
		return hosting.PullRequestPage{}, err
	}
	return out, nil
}

// GetPullRequest reads a pull request with its comments and its diff. A diff
// that fails does not fail the call: the reason is in DiffError.
func (a *App) GetPullRequest(opID, remote, repo string, number int) (PullRequestDetail, error) {
	_, _, h, err := a.githubRemote(remote)
	if err != nil {
		return PullRequestDetail{}, err
	}
	owner, name, err := ownerAndName(repo, h)
	if err != nil {
		return PullRequestDetail{}, err
	}
	g, err := a.githubFor(h)
	if err != nil {
		return PullRequestDetail{}, err
	}
	ctx, finish := a.beginNetOp(opID)
	info, err := g.PullRequest(ctx, owner, name, number)
	if err != nil {
		return PullRequestDetail{}, finish(err)
	}
	out := PullRequestDetail{Info: info, Files: []git.FileDiff{}}
	diff, truncated, derr := g.PullRequestDiff(ctx, owner, name, number)
	if derr != nil {
		if err := finish(derr); err == git.ErrCancelled {
			return PullRequestDetail{}, err
		}
		out.DiffError = derr.Error()
		return out, nil
	}
	finish(nil)
	if files := git.ParsePatch(diff); files != nil {
		out.Files = files
	}
	out.DiffTruncated = truncated
	return out, nil
}

// PlanPullRequest is the review step of "create pull request": the exact
// request CreatePullRequest will send for in. It makes no request.
func (a *App) PlanPullRequest(remote string, in hosting.PullRequestInput) (hosting.Outgoing, error) {
	_, _, h, err := a.githubRemote(remote)
	if err != nil {
		return hosting.Outgoing{}, err
	}
	g, err := a.githubFor(h)
	if err != nil {
		return hosting.Outgoing{}, err
	}
	return g.PlanPullRequest(h.Repo, in)
}

// CreatePullRequest opens a pull request. The request is rebuilt on this side
// from in; reviewed is the plan the user saw and is only compared with it, never
// sent. If they differ nothing is sent.
func (a *App) CreatePullRequest(opID, remote string, in hosting.PullRequestInput, reviewed hosting.Outgoing) (hosting.PullRequest, error) {
	_, _, h, err := a.githubRemote(remote)
	if err != nil {
		return hosting.PullRequest{}, err
	}
	g, err := a.githubFor(h)
	if err != nil {
		return hosting.PullRequest{}, err
	}
	ctx, finish := a.beginNetOp(opID)
	pr, err := g.CreatePullRequest(ctx, h.Repo, in, reviewed)
	if err = finish(err); err != nil {
		return hosting.PullRequest{}, err
	}
	return pr, nil
}

// PlanFork is the review step of "fork": the exact request ForkRepository sends.
func (a *App) PlanFork(remote, organization string) (hosting.Outgoing, error) {
	_, _, h, err := a.githubRemote(remote)
	if err != nil {
		return hosting.Outgoing{}, err
	}
	g, err := a.githubFor(h)
	if err != nil {
		return hosting.Outgoing{}, err
	}
	return g.PlanFork(h.Repo.Owner, h.Repo.Name, strings.TrimSpace(organization))
}

// ForkRepository forks the remote's repository from the reviewed plan (see
// CreatePullRequest). When remoteName is not empty it then adds a remote of
// that name for the fork; a failure there is reported in ForkResult.RemoteError.
func (a *App) ForkRepository(opID, remote, organization, remoteName string, reviewed hosting.Outgoing) (ForkResult, error) {
	r, remotes, h, err := a.githubRemote(remote)
	if err != nil {
		return ForkResult{}, err
	}
	g, err := a.githubFor(h)
	if err != nil {
		return ForkResult{}, err
	}
	ctx, finish := a.beginNetOp(opID)
	fork, err := g.CreateFork(ctx, h.Repo.Owner, h.Repo.Name, strings.TrimSpace(organization), reviewed)
	if err = finish(err); err != nil {
		return ForkResult{}, err
	}
	servers := a.hostServers()
	hosting.SanitizeGitURLs(&fork, h.Repo, servers)
	res := ForkResult{Repo: fork, RemoteName: strings.TrimSpace(remoteName)}
	if res.RemoteName == "" {
		return res, nil
	}
	addr, err := hosting.ForkTarget(remoteURLOf(remotes, remote), fork, h.Repo, servers)
	if err == nil {
		res.RemoteURL = git.RedactURL(addr)
		err = r.AddRemote(a.ctx, res.RemoteName, addr)
	}
	if err != nil {
		res.RemoteError = git.RedactURL(err.Error())
	}
	return res, nil
}

// SearchRepositories searches GitHub repositories (apiURL "" = github.com, else
// the API base of a configured GitHub server).
func (a *App) SearchRepositories(opID, apiURL, query string, page int) (hosting.RepoPage, error) {
	return a.repositoryPage(opID, apiURL, func(ctx context.Context, g *hosting.GitHubClient) (hosting.RepoPage, error) {
		return g.SearchRepos(ctx, query, page)
	})
}

// UserRepositories lists the repositories of the token's user on that server.
func (a *App) UserRepositories(opID, apiURL string, page int) (hosting.RepoPage, error) {
	return a.repositoryPage(opID, apiURL, func(ctx context.Context, g *hosting.GitHubClient) (hosting.RepoPage, error) {
		return g.UserRepos(ctx, page)
	})
}

func (a *App) repositoryPage(opID, apiURL string, read func(context.Context, *hosting.GitHubClient) (hosting.RepoPage, error)) (hosting.RepoPage, error) {
	servers := a.hostServers()
	api, want, err := hosting.SearchServer(apiURL, servers)
	if err != nil {
		return hosting.RepoPage{}, err
	}
	c, err := a.netClient()
	if err != nil {
		return hosting.RepoPage{}, err
	}
	g := &hosting.GitHubClient{Client: c, API: api, Auth: a.authFor(tokens.KindGitHub, api)}
	ctx, finish := a.beginNetOp(opID)
	page, err := read(ctx, g)
	if err = finish(err); err != nil {
		return hosting.RepoPage{}, err
	}
	for i := range page.Items {
		hosting.SanitizeGitURLs(&page.Items[i], want, servers)
	}
	return page, nil
}

// UpstreamPlan plans the "upstream" remote for a fork: the parent repository's
// address, in the protocol of the remote.
func (a *App) UpstreamPlan(opID, remote string) (UpstreamPlan, error) {
	_, remotes, h, err := a.githubRemote(remote)
	if err != nil {
		return UpstreamPlan{}, err
	}
	g, err := a.githubFor(h)
	if err != nil {
		return UpstreamPlan{}, err
	}
	ctx, finish := a.beginNetOp(opID)
	info, err := g.Repo(ctx, h.Repo.Owner, h.Repo.Name)
	if err = finish(err); err != nil {
		return UpstreamPlan{}, err
	}
	return hosting.PlanUpstream(info, remotes, remoteURLOf(remotes, remote), h.Repo, a.hostServers())
}

// FetchPullRequest fetches pull request number of the GitHub remote into the
// local branch. source is a remote name of this repository or a clone address
// of the remote's own host; anything else is refused.
func (a *App) FetchPullRequest(opID, remote, source string, number int, branch string) error {
	r, remotes, h, err := a.githubRemote(remote)
	if err != nil {
		return err
	}
	if !hasRemote(remotes, source) {
		if err := hosting.CheckGitURL(source, h.Repo, a.hostServers()); err != nil {
			return err
		}
	}
	ctx, onLine, finish := a.beginOp(opID)
	return finish(r.FetchPullRequest(ctx, source, number, branch, onLine))
}
