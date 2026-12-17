package buildserver

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
)

const defaultGitHubAPI = "https://api.github.com"

var hexHash = regexp.MustCompile(`^[0-9a-fA-F]{4,64}$`)

type githubActions struct {
	c           *netclient.Client
	api         string
	owner, repo string
	auth        netclient.Auth
}

// NewGitHubActions lists workflow runs (and, for one commit, commit statuses)
// of a GitHub or GitHub Enterprise repository. api is the API base.
func NewGitHubActions(c *netclient.Client, api, owner, repo string, auth netclient.Auth) Provider {
	if api == "" {
		api = defaultGitHubAPI
	}
	return &githubActions{c: c, api: strings.TrimRight(api, "/"), owner: owner, repo: repo, auth: auth}
}

func (g *githubActions) Label() string {
	return fmt.Sprintf("GitHub Actions (%s/%s)", g.owner, g.repo)
}

func (g *githubActions) base() (string, error) {
	if err := hosting.ValidRepoPath(g.owner, g.repo); err != nil {
		return "", err
	}
	return g.api + "/repos/" + url.PathEscape(g.owner) + "/" + url.PathEscape(g.repo), nil
}

func (g *githubActions) get(ctx context.Context, u string, out any) error {
	_, err := g.c.JSON(ctx, netclient.Request{
		URL: u, Header: hosting.GitHubHeaders(), Auth: g.auth, MaxBytes: 4 << 20,
	}, out)
	return err
}

type ghRun struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	DisplayTitle string `json:"display_title"`
	HeadSHA      string `json:"head_sha"`
	Status       string `json:"status"`
	Conclusion   string `json:"conclusion"`
	HTMLURL      string `json:"html_url"`
	CreatedAt    string `json:"created_at"`
	StartedAt    string `json:"run_started_at"`
	UpdatedAt    string `json:"updated_at"`
}

func (g *githubActions) runs(ctx context.Context, sha string) ([]Build, error) {
	base, err := g.base()
	if err != nil {
		return nil, err
	}
	q := url.Values{"per_page": {strconv.Itoa(RecentLimit)}}
	if sha != "" {
		q.Set("head_sha", sha)
	}
	var page struct {
		Runs []ghRun `json:"workflow_runs"`
	}
	if err := g.get(ctx, base+"/actions/runs?"+q.Encode(), &page); err != nil {
		return nil, err
	}
	out := make([]Build, 0, len(page.Runs))
	for _, r := range page.Runs {
		state := runState(r.Status, r.Conclusion)
		started := unix(r.StartedAt)
		if started == 0 {
			started = unix(r.CreatedAt)
		}
		var finished int64
		if r.Status == "completed" {
			finished = unix(r.UpdatedAt)
		}
		desc := r.Conclusion
		if desc == "" {
			desc = r.Status
		}
		out = append(out, Build{
			ID: "run-" + strconv.FormatInt(r.ID, 10), Name: r.Name, Group: r.Name, Hash: strings.ToLower(r.HeadSHA),
			State: state, Description: strings.ReplaceAll(desc, "_", " "), URL: safeURL(r.HTMLURL),
			Started: started, Finished: finished,
		})
	}
	return out, nil
}

func (g *githubActions) Recent(ctx context.Context) ([]Build, error) { return g.runs(ctx, "") }

func (g *githubActions) ForCommit(ctx context.Context, hash string) ([]Build, error) {
	if !hexHash.MatchString(hash) {
		return nil, fmt.Errorf("invalid commit %q", hash)
	}
	builds, err := g.runs(ctx, hash)
	if err != nil {
		return nil, err
	}
	base, _ := g.base() // checked by runs
	var combined struct {
		Statuses []struct {
			Context     string `json:"context"`
			State       string `json:"state"`
			Description string `json:"description"`
			TargetURL   string `json:"target_url"`
			CreatedAt   string `json:"created_at"`
			UpdatedAt   string `json:"updated_at"`
		} `json:"statuses"`
	}
	if err := g.get(ctx, base+"/commits/"+url.PathEscape(hash)+"/status", &combined); err != nil {
		return nil, err
	}
	for i, s := range combined.Statuses {
		st := statusState(s.State)
		var finished int64
		if st != Pending {
			finished = unix(s.UpdatedAt)
		}
		builds = append(builds, Build{
			ID: "status-" + strconv.Itoa(i), Name: s.Context, Group: s.Context, Hash: strings.ToLower(hash), State: st,
			Description: s.Description, URL: safeURL(s.TargetURL), Started: unix(s.CreatedAt), Finished: finished,
		})
	}
	return builds, nil
}

func runState(status, conclusion string) State {
	switch status {
	case "in_progress":
		return Running
	case "queued", "waiting", "requested", "pending":
		return Pending
	}
	switch conclusion {
	case "success", "neutral":
		return Success
	case "failure", "timed_out", "startup_failure", "action_required":
		return Failure
	case "cancelled":
		return Cancelled
	case "skipped", "stale":
		return Skipped
	}
	return Unknown
}

func statusState(s string) State {
	switch s {
	case "success":
		return Success
	case "failure", "error":
		return Failure
	case "pending":
		return Pending
	}
	return Unknown
}

func unix(rfc3339 string) int64 {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return 0
	}
	return t.Unix()
}

// safeURL keeps only http(s) addresses; a server must not hand the UI a
// javascript: or file: link to open.
func safeURL(raw string) string {
	if hosting.CheckBrowserURL(raw) != nil {
		return ""
	}
	return raw
}
