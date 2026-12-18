package hosting

import (
	"net/url"
	"sort"
	"strings"

	"consen-scribble/internal/git"
	"consen-scribble/internal/settings"
)

// Kind is a hosting service.
type Kind string

const (
	GitHub    Kind = "github"
	GitLab    Kind = "gitlab"
	Azure     Kind = "azure"
	Bitbucket Kind = "bitbucket"
	Gitea     Kind = "gitea"
)

// Repo is a repository on a known host.
type Repo struct {
	Kind Kind `json:"kind"`
	// Host is the host of WebURL.
	Host    string `json:"host"`
	Owner   string `json:"owner"`   // github/gitea/bitbucket owner; gitlab namespace ("a/b"); azure organisation
	Project string `json:"project"` // azure only
	Name    string `json:"name"`
	WebURL  string `json:"webUrl"`
	APIURL  string `json:"apiUrl"`
	// Enterprise is true when the host comes from a configured server.
	Enterprise bool `json:"enterprise"`
}

const (
	azureHost    = "dev.azure.com"
	azureSSHHost = "ssh.dev.azure.com"
	vsSSHHost    = "vs-ssh.visualstudio.com"
	vsSuffix     = ".visualstudio.com"
)

// builtinHosts maps exact public hosts to the kind and the host of their web pages.
var builtinHosts = map[string]struct {
	kind Kind
	web  string
	api  string
}{
	"github.com":     {GitHub, "github.com", "https://api.github.com"},
	"www.github.com": {GitHub, "github.com", "https://api.github.com"},
	"ssh.github.com": {GitHub, "github.com", "https://api.github.com"},
	"gitlab.com":     {GitLab, "gitlab.com", "https://gitlab.com/api/v4"},
	"bitbucket.org":  {Bitbucket, "bitbucket.org", ""},
	"codeberg.org":   {Gitea, "codeberg.org", "https://codeberg.org/api/v1"},
	"gitea.com":      {Gitea, "gitea.com", "https://gitea.com/api/v1"},
}

// Detect recognises the hosting service of a remote. Configured servers are
// matched first, then the built-in public hosts; matching is exact on the
// whole host.
func Detect(u RemoteURL, servers []settings.HostServer) (Repo, bool) {
	segs, ok := splitPath(u.Path)
	if !ok {
		return Repo{}, false
	}
	for _, s := range servers {
		if serverMatches(s, u) {
			return detectServer(s, segs)
		}
	}
	if b, ok := builtinHosts[u.Host]; ok {
		web := "https://" + b.web
		repo, ok := fromSegments(b.kind, segs)
		if !ok {
			return Repo{}, false
		}
		repo.Host, repo.WebURL, repo.APIURL = b.web, web+"/"+joinEscaped(segs), b.api
		return repo, true
	}
	return detectAzure(u.Host, segs)
}

// splitPath splits an escaped path into decoded segments. Empty segments and
// "." / ".." are refused.
func splitPath(p string) ([]string, bool) {
	if p == "" {
		return nil, false
	}
	parts := strings.Split(p, "/")
	for i, s := range parts {
		d, err := url.PathUnescape(s)
		if err != nil || d == "" || d == "." || d == ".." {
			return nil, false
		}
		parts[i] = d
	}
	return parts, true
}

func joinEscaped(segs []string) string {
	e := make([]string, len(segs))
	for i, s := range segs {
		e[i] = url.PathEscape(s)
	}
	return strings.Join(e, "/")
}

// fromSegments applies the path rules of github/bitbucket/gitea (owner/name)
// and gitlab (namespace.../name).
func fromSegments(kind Kind, segs []string) (Repo, bool) {
	switch kind {
	case GitLab:
		if len(segs) < 2 {
			return Repo{}, false
		}
		return Repo{Kind: kind, Owner: strings.Join(segs[:len(segs)-1], "/"), Name: segs[len(segs)-1]}, true
	case GitHub, Bitbucket, Gitea:
		if len(segs) != 2 {
			return Repo{}, false
		}
		return Repo{Kind: kind, Owner: segs[0], Name: segs[1]}, true
	}
	return Repo{}, false
}

// serverMatches: an entry without a port matches the host on any port; an
// entry host:port matches only that port.
func serverMatches(s settings.HostServer, u RemoteURL) bool {
	for _, h := range s.Hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if h == "" {
			continue
		}
		if i := strings.LastIndex(h, ":"); i > 0 && !strings.Contains(h[i:], "]") {
			if h[:i] == u.Host && h[i+1:] == u.Port {
				return true
			}
			continue
		}
		if h == u.Host {
			return true
		}
	}
	return false
}

func detectServer(s settings.HostServer, segs []string) (Repo, bool) {
	kind, suffix := Kind(s.Kind), ""
	switch kind {
	case GitHub:
		suffix = "/api/v3"
	case GitLab:
		suffix = "/api/v4"
	case Gitea:
		suffix = "/api/v1"
	default:
		return Repo{}, false
	}
	repo, ok := fromSegments(kind, segs)
	if !ok {
		return Repo{}, false
	}
	web := strings.TrimRight(strings.TrimSpace(s.WebURL), "/")
	wu, err := url.Parse(web)
	if err != nil || wu.Hostname() == "" {
		return Repo{}, false
	}
	repo.Host = cleanHost(wu.Hostname())
	repo.WebURL = web + "/" + joinEscaped(segs)
	repo.APIURL = strings.TrimRight(strings.TrimSpace(s.APIURL), "/")
	if repo.APIURL == "" {
		repo.APIURL = web + suffix
	}
	repo.Enterprise = true
	return repo, true
}

// detectAzure handles dev.azure.com, *.visualstudio.com and their SSH hosts.
func detectAzure(host string, segs []string) (Repo, bool) {
	var org, project, name, web string
	switch {
	case host == azureHost: // {org}/{project}/_git/{repo}
		if len(segs) != 4 || segs[2] != "_git" {
			return Repo{}, false
		}
		org, project, name = segs[0], segs[1], segs[3]
		web = "https://" + azureHost + "/" + joinEscaped(segs)
	case host == azureSSHHost || host == vsSSHHost: // v3/{org}/{project}/{repo}
		if len(segs) != 4 || segs[0] != "v3" {
			return Repo{}, false
		}
		org, project, name = segs[1], segs[2], segs[3]
		web = "https://" + azureHost + "/" + joinEscaped([]string{org, project, "_git", name})
	case strings.HasSuffix(host, vsSuffix): // [DefaultCollection/]{project}/_git/{repo}
		org = strings.TrimSuffix(host, vsSuffix)
		if org == "" || strings.Contains(org, ".") {
			return Repo{}, false
		}
		rest := segs
		if len(rest) == 4 && strings.EqualFold(rest[0], "DefaultCollection") {
			rest = rest[1:]
		}
		if len(rest) != 3 || rest[1] != "_git" {
			return Repo{}, false
		}
		project, name = rest[0], rest[2]
		web = "https://" + host + "/" + joinEscaped(segs)
	default:
		return Repo{}, false
	}
	webHost := azureHost
	if strings.HasSuffix(host, vsSuffix) && host != vsSSHHost {
		webHost = host
	}
	return Repo{Kind: Azure, Host: webHost, Owner: org, Project: project, Name: name, WebURL: web, APIURL: "https://" + azureHost + "/" + url.PathEscape(org)}, true
}

// HostedRemote is a remote that is on a known host.
type HostedRemote struct {
	Remote string `json:"remote"`
	URL    string `json:"url"` // redacted fetch URL
	Repo   Repo   `json:"repo"`
	API    bool   `json:"api"` // the app has an API client for this host (GitHub)
}

// DescribeRemotes lists the hosted remotes sorted by name; never nil.
func DescribeRemotes(remotes []git.Remote, servers []settings.HostServer) []HostedRemote {
	out := []HostedRemote{}
	for _, rm := range remotes {
		u, err := ParseRemoteURL(rm.FetchURL)
		if err != nil {
			continue
		}
		repo, ok := Detect(u, servers)
		if !ok {
			continue
		}
		out = append(out, HostedRemote{Remote: rm.Name, URL: git.RedactURL(rm.FetchURL), Repo: repo, API: repo.Kind == GitHub})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Remote < out[j].Remote })
	return out
}

// PickDefault returns the remote named preferred if it is hosted, else
// "origin" if hosted, else the first hosted remote.
func PickDefault(list []HostedRemote, preferred string) (HostedRemote, bool) {
	for _, name := range []string{preferred, "origin"} {
		for _, h := range list {
			if h.Remote == name {
				return h, true
			}
		}
	}
	if len(list) > 0 {
		return list[0], true
	}
	return HostedRemote{}, false
}
