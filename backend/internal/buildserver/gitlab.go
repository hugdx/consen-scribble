package buildserver

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"consen-scribble/internal/netclient"
)

type gitlabCI struct {
	c       *netclient.Client
	api     string // ends in /api/v4
	project string // group/sub/project
	auth    netclient.Auth
}

// NewGitLab lists the pipelines of a GitLab project. api is the API base
// (https://host/api/v4); project is the full path, sent as one escaped segment.
func NewGitLab(c *netclient.Client, api, project string, auth netclient.Auth) Provider {
	return &gitlabCI{c: c, api: trimSlash(api), project: project, auth: auth}
}

func (g *gitlabCI) Label() string { return fmt.Sprintf("GitLab CI (%s)", g.project) }

type glPipeline struct {
	ID        int64  `json:"id"`
	SHA       string `json:"sha"`
	Ref       string `json:"ref"`
	Source    string `json:"source"`
	Status    string `json:"status"`
	WebURL    string `json:"web_url"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func (g *gitlabCI) pipelines(ctx context.Context, sha string) ([]Build, error) {
	q := url.Values{"per_page": {strconv.Itoa(RecentLimit)}, "order_by": {"id"}, "sort": {"desc"}}
	if sha != "" {
		q.Set("sha", sha)
	}
	var list []glPipeline
	u := g.api + "/projects/" + url.PathEscape(g.project) + "/pipelines?" + q.Encode()
	if err := getJSON(ctx, g.c, u, g.auth, &list); err != nil {
		return nil, err
	}
	out := make([]Build, 0, len(list))
	for _, p := range list {
		hash := cleanHash(p.SHA)
		if hash == "" {
			continue
		}
		st := gitlabState(p.Status)
		var finished int64
		if st != Running && st != Pending {
			finished = unix(p.UpdatedAt)
		}
		out = append(out, Build{
			ID: "pipeline-" + strconv.FormatInt(p.ID, 10), Name: fmt.Sprintf("Pipeline #%d (%s)", p.ID, p.Ref),
			Hash: hash, Group: glGroup(p), State: st, Description: p.Status, URL: safeURL(p.WebURL),
			Started: unix(p.CreatedAt), Finished: finished,
		})
	}
	return out, nil
}

func (g *gitlabCI) Recent(ctx context.Context) ([]Build, error) { return g.pipelines(ctx, "") }

func (g *gitlabCI) ForCommit(ctx context.Context, hash string) ([]Build, error) {
	if !hexHash.MatchString(hash) {
		return nil, fmt.Errorf("invalid commit %q", hash)
	}
	return g.pipelines(ctx, strings.ToLower(hash))
}

func gitlabState(s string) State {
	switch s {
	case "running":
		return Running
	case "created", "waiting_for_resource", "preparing", "pending", "scheduled", "manual":
		return Pending
	case "success":
		return Success
	case "failed":
		return Failure
	case "canceled":
		return Cancelled
	case "skipped":
		return Skipped
	}
	return Unknown
}

// glGroup names the pipeline a run belongs to. A re-run ("Run pipeline" makes
// a web pipeline) supersedes the earlier run on the same ref, so the ref alone
// is the group; child and downstream pipelines are separate pipelines.
func glGroup(p glPipeline) string {
	if p.Source == "parent_pipeline" || p.Source == "pipeline" {
		return p.Ref + "\x00" + p.Source
	}
	return p.Ref
}
