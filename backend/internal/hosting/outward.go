package hosting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"

	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"
)

// errBadGitURL is the one message for every refused server-supplied address.
var errBadGitURL = errors.New("the server returned an unexpected repository address")

// ErrChangedSinceReview is returned when an outward request, rebuilt from the
// user's inputs, is not the request that was shown to them.
var ErrChangedSinceReview = errors.New("the request changed since it was reviewed; review it again")

// CheckGitURL accepts a server-supplied clone address only when it is https,
// ssh or scp-like (http only when the remote itself is http), has no
// password, and is a repository of the same kind and host as want (or of the
// same configured server).
func CheckGitURL(raw string, want Repo, servers []settings.HostServer) error {
	if raw == "" || strings.HasPrefix(raw, "-") || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return errBadGitURL
	}
	u, err := ParseRemoteURL(raw)
	if err != nil {
		return errBadGitURL
	}
	switch u.Scheme {
	case "https", "ssh", "scp":
	case "http":
		if !strings.HasPrefix(want.WebURL, "http://") {
			return errBadGitURL
		}
	default:
		return errBadGitURL
	}
	if strings.Contains(u.User, ":") {
		return errBadGitURL
	}
	if strings.Contains(raw, "://") {
		pu, err := url.Parse(raw)
		if err != nil {
			return errBadGitURL
		}
		if pu.User != nil {
			if _, has := pu.User.Password(); has {
				return errBadGitURL
			}
		}
	}
	repo, ok := Detect(u, servers)
	if !ok || repo.Kind != want.Kind || !strings.EqualFold(repo.Host, want.Host) {
		return errBadGitURL
	}
	return nil
}

// SanitizeGitURLs empties every clone address of r (and of its parent) that
// CheckGitURL refuses, so no unchecked server value reaches git.
func SanitizeGitURLs(r *RepoInfo, want Repo, servers []settings.HostServer) {
	for ; r != nil; r = r.Parent {
		if CheckGitURL(r.CloneURL, want, servers) != nil {
			r.CloneURL = ""
		}
		if CheckGitURL(r.SSHURL, want, servers) != nil {
			r.SSHURL = ""
		}
	}
}

// ForkRemoteURL picks the address of fork that matches how the source remote
// is reached: its SSH URL for an ssh or scp-like source, else its clone URL.
func ForkRemoteURL(sourceRemoteURL string, fork RepoInfo) string {
	if u, err := ParseRemoteURL(sourceRemoteURL); err == nil && (u.Scheme == "ssh" || u.Scheme == "scp") {
		return fork.SSHURL
	}
	return fork.CloneURL
}

// ForkTarget is ForkRemoteURL checked with CheckGitURL against want.
func ForkTarget(sourceRemoteURL string, fork RepoInfo, want Repo, servers []settings.HostServer) (string, error) {
	u := ForkRemoteURL(sourceRemoteURL, fork)
	if err := CheckGitURL(u, want, servers); err != nil {
		return "", err
	}
	return u, nil
}

// UpstreamPlan is the remote that would be added for the parent of a fork.
type UpstreamPlan struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Parent string `json:"parent"`
	Exists bool   `json:"exists"`
}

// sameRepo reports whether two detected repositories are one: same kind, host,
// owner and name, ignoring case.
func sameRepo(a, b Repo) bool {
	return a.Kind == b.Kind && strings.EqualFold(a.Host, b.Host) &&
		strings.EqualFold(a.Owner, b.Owner) && strings.EqualFold(a.Name, b.Name)
}

// PlanUpstream plans the "upstream" remote of a fork. A remote is the parent
// when it points at the same repository (any protocol, any URL spelling). An
// "upstream" remote that is not the parent is an error.
func PlanUpstream(repo RepoInfo, remotes []git.Remote, sourceRemoteURL string, want Repo, servers []settings.HostServer) (UpstreamPlan, error) {
	if repo.Parent == nil {
		return UpstreamPlan{}, fmt.Errorf("%s is not a fork", repo.FullName)
	}
	addr, err := ForkTarget(sourceRemoteURL, *repo.Parent, want, servers)
	if err != nil {
		return UpstreamPlan{}, err
	}
	pu, err := ParseRemoteURL(addr)
	if err != nil {
		return UpstreamPlan{}, errBadGitURL
	}
	parent, ok := Detect(pu, servers)
	if !ok {
		return UpstreamPlan{}, errBadGitURL
	}
	plan := UpstreamPlan{Name: "upstream", URL: addr, Parent: repo.Parent.FullName}
	for _, r := range remotes {
		matches := false
		if u, err := ParseRemoteURL(r.FetchURL); err == nil {
			if d, ok := Detect(u, servers); ok && sameRepo(d, parent) {
				matches, plan.Exists = true, true
			}
		}
		if r.Name == plan.Name && !matches {
			return UpstreamPlan{}, fmt.Errorf("a remote named %q already exists (%s)", plan.Name, git.RedactURL(r.FetchURL))
		}
	}
	return plan, nil
}

// SearchServer resolves the API address the repository search was asked to
// use: "" and https://api.github.com are github.com; otherwise it must equal
// the API base of a configured github server. It also returns that server as
// a Repo, for CheckGitURL.
func SearchServer(apiURL string, servers []settings.HostServer) (string, Repo, error) {
	apiURL = strings.TrimRight(strings.TrimSpace(apiURL), "/")
	if apiURL == "" || apiURL == defaultGitHubAPI {
		return defaultGitHubAPI, Repo{Kind: GitHub, Host: "github.com", WebURL: "https://github.com", APIURL: defaultGitHubAPI}, nil
	}
	for _, s := range servers {
		if s.Kind != string(GitHub) {
			continue
		}
		web := strings.TrimRight(strings.TrimSpace(s.WebURL), "/")
		api := strings.TrimRight(strings.TrimSpace(s.APIURL), "/")
		if api == "" {
			api = web + "/api/v3"
		}
		wu, err := url.Parse(web)
		if api != apiURL || err != nil || wu.Hostname() == "" {
			continue
		}
		return api, Repo{Kind: GitHub, Host: cleanHost(wu.Hostname()), WebURL: web, APIURL: api, Enterprise: true}, nil
	}
	return "", Repo{}, errors.New("unknown GitHub server")
}

// CreatePullRequest opens a pull request. The request is rebuilt from in with
// PlanPullRequest and sent only when it equals reviewed, the plan the user was
// shown; reviewed is compared and never sent.
func (g *GitHubClient) CreatePullRequest(ctx context.Context, from Repo, in PullRequestInput, reviewed Outgoing) (PullRequest, error) {
	plan, err := g.PlanPullRequest(from, in)
	if err != nil {
		return PullRequest{}, err
	}
	if plan != reviewed {
		return PullRequest{}, ErrChangedSinceReview
	}
	var a apiPull
	if err := g.Send(ctx, plan, &a); err != nil {
		return PullRequest{}, err
	}
	return a.summary(), nil
}

// CreateFork forks owner/name. As with CreatePullRequest the plan is rebuilt
// and must equal reviewed.
func (g *GitHubClient) CreateFork(ctx context.Context, owner, name, organization string, reviewed Outgoing) (RepoInfo, error) {
	plan, err := g.PlanFork(owner, name, organization)
	if err != nil {
		return RepoInfo{}, err
	}
	if plan != reviewed {
		return RepoInfo{}, ErrChangedSinceReview
	}
	var raw json.RawMessage
	if err := g.Send(ctx, plan, &raw); err != nil {
		return RepoInfo{}, err
	}
	return DecodeRepo(raw)
}
