package buildserver

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
)

// Spec says which build server to ask and how to authenticate to it.
type Spec struct {
	Type        string // none, github-actions, gitlab, azure, jenkins
	APIURL      string
	Owner, Repo string
	Project     string
	Job         string
	Definitions []int
	AuthKind    string // token kind: github, gitlab, azure, jenkins
	AuthOrigin  string
	Label       string
}

// Key identifies the server and project for the cache.
func (s Spec) Key() string {
	defs := make([]string, len(s.Definitions))
	for i, d := range s.Definitions {
		defs[i] = strconv.Itoa(d)
	}
	return strings.Join([]string{s.Type, s.APIURL, s.Owner, s.Repo, s.Project, s.Job, strings.Join(defs, ",")}, "\x00")
}

var none = Spec{Type: "none"}

// Resolve turns the repository's setting and its hosted remote into a Spec.
// An empty type picks the provider from the remote's kind; an explicit type
// uses the setting's values and falls back to the remote's where the kinds
// agree. Type "none" means nothing applies.
func Resolve(cfg settings.BuildServerConfig, remote *hosting.Repo) (Spec, error) {
	return ResolveRemote(cfg, remote, nil)
}

// ResolveRemote is Resolve with the outcome of PickBuildRemote: remoteErr is
// reported only where the setting needs a remote.
func ResolveRemote(cfg settings.BuildServerConfig, remote *hosting.Repo, remoteErr error) (Spec, error) {
	t := cfg.Type
	if t == "" {
		switch {
		case remote == nil:
			return none, remoteErr
		case remote.Kind == hosting.GitHub:
			t = "github-actions"
		case remote.Kind == hosting.GitLab:
			t = "gitlab"
		case remote.Kind == hosting.Azure:
			t = "azure"
		default:
			return none, nil
		}
	}
	defs, err := parseDefinitions(cfg.Definitions)
	if err != nil {
		return none, err
	}
	var s Spec
	switch t {
	case "none":
		return none, nil
	case "github-actions":
		if remote == nil && remoteErr != nil {
			return none, remoteErr
		}
		if remote == nil || remote.Kind != hosting.GitHub {
			return none, errors.New("GitHub Actions needs a GitHub remote")
		}
		s = Spec{Type: t, APIURL: remote.APIURL, Owner: remote.Owner, Repo: remote.Name, AuthKind: "github",
			Label: fmt.Sprintf("GitHub Actions (%s/%s)", remote.Owner, remote.Name)}
	case "gitlab":
		if err := checkBaseURL(cfg.URL); err != nil {
			return none, err
		}
		api, project := "", cfg.Project
		if u := trimSlash(cfg.URL); u != "" {
			api = strings.TrimSuffix(u, "/api/v4") + "/api/v4"
		}
		if remote != nil && remote.Kind == hosting.GitLab {
			if api == "" {
				api = remote.APIURL
			}
			if project == "" {
				project = remote.Owner + "/" + remote.Name
			}
		}
		if api == "" || project == "" {
			if remoteErr != nil {
				return none, remoteErr
			}
			return none, errors.New("GitLab CI needs a URL and a project")
		}
		s = Spec{Type: t, APIURL: api, Project: project, AuthKind: "gitlab", Label: fmt.Sprintf("GitLab CI (%s)", project)}
	case "azure":
		if err := checkBaseURL(cfg.URL); err != nil {
			return none, err
		}
		api, project := trimSlash(cfg.URL), cfg.Project
		if remote != nil && remote.Kind == hosting.Azure {
			if api == "" {
				api = remote.APIURL
			}
			if project == "" {
				project = remote.Project
			}
		}
		if api == "" || project == "" {
			if remoteErr != nil {
				return none, remoteErr
			}
			return none, errors.New("Azure Pipelines needs an organization URL and a project")
		}
		s = Spec{Type: t, APIURL: api, Project: project, Definitions: defs, AuthKind: "azure", Label: fmt.Sprintf("Azure Pipelines (%s)", project)}
	case "jenkins":
		if err := checkBaseURL(cfg.URL); err != nil {
			return none, err
		}
		api := trimSlash(cfg.URL)
		if api == "" || cfg.Job == "" {
			return none, errors.New("Jenkins needs a URL and a job")
		}
		s = Spec{Type: t, APIURL: api, Job: cfg.Job, AuthKind: "jenkins", Label: fmt.Sprintf("Jenkins (%s)", cfg.Job)}
	default:
		return none, fmt.Errorf("unknown build server type %q", t)
	}
	origin, err := netclient.Origin(s.APIURL)
	if err != nil {
		return none, fmt.Errorf("invalid build server address")
	}
	s.AuthOrigin = origin
	return s, nil
}

func trimSlash(s string) string { return strings.TrimRight(strings.TrimSpace(s), "/") }

func parseDefinitions(s string) ([]int, error) {
	var out []int
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 {
			return nil, errors.New("definitions must be numbers separated by commas")
		}
		out = append(out, n)
	}
	return out, nil
}

// New builds the provider for a Spec.
func New(spec Spec, c *netclient.Client, auth netclient.Auth) (Provider, error) {
	switch spec.Type {
	case "github-actions":
		return NewGitHubActions(c, spec.APIURL, spec.Owner, spec.Repo, auth), nil
	case "gitlab":
		return NewGitLab(c, spec.APIURL, spec.Project, auth), nil
	case "azure":
		return NewAzure(c, spec.APIURL, spec.Project, spec.Definitions, auth), nil
	case "jenkins":
		return NewJenkins(c, spec.APIURL, spec.Job, auth), nil
	case "none":
		return nil, errors.New("build status is off for this repository")
	case "":
		return nil, errors.New("no build server is configured")
	}
	return nil, fmt.Errorf("unknown build server type %q", spec.Type)
}

// checkBaseURL accepts an empty address or one with a path only: a query, a
// fragment or credentials in the setting would reach every request.
func checkBaseURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || strings.ContainsAny(raw, "?#") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("the build server address must be a plain address without credentials, query or fragment")
	}
	return nil
}

// PickBuildRemote chooses the hosted remote a build setting refers to: the
// configured one, which must be a hosted remote, else the default one. With
// nothing hosted the result is nil and no error. A configured remote that is
// missing or not hosted is an error and never falls back to the default, so
// build status stays off with that reason.
func PickBuildRemote(list []hosting.HostedRemote, configured, defaultRemote string) (*hosting.Repo, error) {
	if configured != "" {
		for i := range list {
			if list[i].Remote == configured {
				return &list[i].Repo, nil
			}
		}
		return nil, fmt.Errorf("the remote %q is not on a known host", configured)
	}
	if h, ok := hosting.PickDefault(list, defaultRemote); ok {
		return &h.Repo, nil
	}
	return nil, nil
}
