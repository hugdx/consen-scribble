package settings

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// HostServer is a self-hosted Git server the user configured: GitHub
// Enterprise, GitLab or Gitea. Hosts are matched against remote URLs; WebURL
// is where its web pages live and APIURL, when set, replaces the default API
// base.
type HostServer struct {
	Kind   string   `json:"kind"`
	Hosts  []string `json:"hosts"`
	WebURL string   `json:"webUrl"`
	APIURL string   `json:"apiUrl"`
}

// Avatars chooses where commit author pictures come from. Provider is one of
// off, initials, gravatar and custom; CustomURL is the template for custom.
type Avatars struct {
	Provider  string `json:"provider"`
	CustomURL string `json:"customUrl"`
}

// HostAccount is a saved hosting account. It never holds the secret; tokens
// live in the system keyring (or in memory).
type HostAccount struct {
	Kind   string `json:"kind"`
	Origin string `json:"origin"`
	User   string `json:"user"`
	Login  string `json:"login"`
}

// LinkRule turns text in a commit message into a link: Pattern is an RE2
// expression and URL a template with {0}..{9} and {RepoWebUrl}.
type LinkRule struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
}

// BuildStatusPrefs holds the global switch for build status requests.
type BuildStatusPrefs struct {
	Enabled bool `json:"enabled"`
}

// Integrations is the typed hosting section of settings.json.
type Integrations struct {
	Avatars       Avatars          `json:"avatars"`
	Servers       []HostServer     `json:"servers"`
	Accounts      []HostAccount    `json:"accounts"`
	RevisionLinks []LinkRule       `json:"revisionLinks"`
	BuildStatus   BuildStatusPrefs `json:"buildStatus"`
}

// BuildServerConfig says where a repository's builds are. Type is one of "",
// none, github-actions, gitlab, azure and jenkins.
type BuildServerConfig struct {
	Type        string `json:"type"`
	Remote      string `json:"remote"`
	URL         string `json:"url"`
	Project     string `json:"project"`
	Job         string `json:"job"`
	Definitions string `json:"definitions"`
}

// RepoIntegrations is the integrations section of a repository's consen.json.
type RepoIntegrations struct {
	BuildServer   BuildServerConfig `json:"buildServer"`
	RevisionLinks []LinkRule        `json:"revisionLinks"`
}

// RepoIntegrationsLoad is RepoIntegrations as read, with the file's state.
type RepoIntegrationsLoad struct {
	Integrations RepoIntegrations
	ReadOnly     bool
	Warning      string
}

const (
	maxServers    = 20
	maxLinkRules  = 50
	maxLinkName   = 100
	maxPattern    = 1000
	maxLinkURL    = 2000
	maxAvatarURL  = 500
	avatarURLText = "avatar URL must be http(s) and contain {sha256}, {md5} or {email}"
)

// normalizeIntegrations makes every slice non-nil and maps provider "" to off.
func normalizeIntegrations(i *Integrations) {
	if i.Avatars.Provider == "" {
		i.Avatars.Provider = "off"
	}
	if i.Servers == nil {
		i.Servers = []HostServer{}
	}
	for k := range i.Servers {
		if i.Servers[k].Hosts == nil {
			i.Servers[k].Hosts = []string{}
		}
	}
	if i.Accounts == nil {
		i.Accounts = []HostAccount{}
	}
	if i.RevisionLinks == nil {
		i.RevisionLinks = []LinkRule{}
	}
}

func normalizeRepoIntegrations(ri *RepoIntegrations) {
	if ri.RevisionLinks == nil {
		ri.RevisionLinks = []LinkRule{}
	}
}

// isEmpty is true when nothing is configured; an explicit type "none" is not
// empty.
func (ri RepoIntegrations) isEmpty() bool {
	return ri.BuildServer == (BuildServerConfig{}) && len(ri.RevisionLinks) == 0
}

// absHTTP reports whether s is an absolute http(s) URL with a host.
func absHTTP(s string) (*url.URL, bool) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, false
	}
	return u, true
}

var hostPattern = regexp.MustCompile(`^[a-z0-9.-]+(:[0-9]+)?$`)

// builtinHost reports the public hosts that are detected without
// configuration (the hosting package's table; settings cannot import it).
func builtinHost(h string) bool {
	switch h {
	case "github.com", "www.github.com", "ssh.github.com", "gitlab.com", "bitbucket.org",
		"dev.azure.com", "ssh.dev.azure.com", "vs-ssh.visualstudio.com", "codeberg.org", "gitea.com":
		return true
	}
	return strings.HasSuffix(h, ".visualstudio.com")
}

// ValidateIntegrations returns the cleaned value or the first error. Accounts
// pass through unchanged.
func ValidateIntegrations(i Integrations) (Integrations, error) {
	out := i
	switch i.Avatars.Provider {
	case "", "off":
		out.Avatars.Provider = "off"
	case "initials", "gravatar":
	case "custom":
		u := i.Avatars.CustomURL
		_, ok := absHTTP(u)
		if !ok || len(u) > maxAvatarURL || !(strings.Contains(u, "{email}") || strings.Contains(u, "{md5}") || strings.Contains(u, "{sha256}")) {
			return Integrations{}, errors.New(avatarURLText)
		}
	default:
		return Integrations{}, fmt.Errorf("unknown avatar provider %q", i.Avatars.Provider)
	}
	if len(i.Servers) > maxServers {
		return Integrations{}, fmt.Errorf("at most %d servers can be configured", maxServers)
	}
	out.Servers = make([]HostServer, 0, len(i.Servers))
	seen := map[string]bool{}
	for _, s := range i.Servers {
		c, err := validateServer(s, seen)
		if err != nil {
			return Integrations{}, err
		}
		out.Servers = append(out.Servers, c)
	}
	links, err := ValidateLinkRules(i.RevisionLinks)
	if err != nil {
		return Integrations{}, err
	}
	out.RevisionLinks = links
	normalizeIntegrations(&out)
	return out, nil
}

func validateServer(s HostServer, seen map[string]bool) (HostServer, error) {
	switch s.Kind {
	case "github", "gitlab", "gitea":
	default:
		return HostServer{}, fmt.Errorf("server kind %q is not supported (github, gitlab or gitea)", s.Kind)
	}
	web := strings.TrimRight(strings.TrimSpace(s.WebURL), "/")
	if u, ok := absHTTP(web); !ok || u.RawQuery != "" || u.Fragment != "" || strings.Contains(web, "?") || strings.Contains(web, "#") {
		return HostServer{}, errors.New("server web URL must be an absolute http(s) URL without query or fragment")
	}
	api := strings.TrimSpace(s.APIURL)
	if api != "" {
		if _, ok := absHTTP(api); !ok {
			return HostServer{}, errors.New("server API URL must be an absolute http(s) URL")
		}
	}
	if len(s.Hosts) == 0 {
		return HostServer{}, fmt.Errorf("server %s needs at least one host", web)
	}
	hosts := make([]string, 0, len(s.Hosts))
	for _, h := range s.Hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if !hostPattern.MatchString(h) {
			return HostServer{}, fmt.Errorf("invalid host %q", h)
		}
		name, _, _ := strings.Cut(h, ":")
		if builtinHost(name) {
			return HostServer{}, fmt.Errorf("%s is built in", name)
		}
		if seen[h] {
			return HostServer{}, fmt.Errorf("host %s is listed twice", h)
		}
		seen[h] = true
		hosts = append(hosts, h)
	}
	return HostServer{Kind: s.Kind, Hosts: hosts, WebURL: web, APIURL: api}, nil
}

var groupRef = regexp.MustCompile(`\{([0-9])\}`)

// ValidateLinkRule checks one rule: name, pattern, URL and {k} groups. It has
// no count limit, so merged global and repository lists can be checked rule
// by rule.
func ValidateLinkRule(r LinkRule) (LinkRule, error) {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" {
		return LinkRule{}, errors.New("link name is empty")
	}
	if len(r.Name) > maxLinkName {
		return LinkRule{}, fmt.Errorf("link name must be at most %d characters", maxLinkName)
	}
	if r.Pattern == "" {
		return LinkRule{}, fmt.Errorf("link %q: pattern is empty", r.Name)
	}
	if len(r.Pattern) > maxPattern {
		return LinkRule{}, fmt.Errorf("link %q: pattern must be at most %d characters", r.Name, maxPattern)
	}
	re, err := regexp.Compile(r.Pattern)
	if err != nil {
		return LinkRule{}, fmt.Errorf("link %q: %v", r.Name, err)
	}
	if r.URL == "" || len(r.URL) > maxLinkURL {
		return LinkRule{}, fmt.Errorf("link %q: URL must be 1 to %d characters", r.Name, maxLinkURL)
	}
	if !strings.HasPrefix(r.URL, "http://") && !strings.HasPrefix(r.URL, "https://") && !strings.HasPrefix(r.URL, "{RepoWebUrl}") {
		return LinkRule{}, fmt.Errorf("link %q: URL must start with http://, https:// or {RepoWebUrl}", r.Name)
	}
	n := re.NumSubexp()
	for _, m := range groupRef.FindAllStringSubmatch(r.URL, -1) {
		if k := int(m[1][0] - '0'); k > n {
			word := "groups"
			if n == 1 {
				word = "group"
			}
			return LinkRule{}, fmt.Errorf("link %q: {%d} but the pattern has %d %s", r.Name, k, n, word)
		}
	}
	return r, nil
}

// ValidateLinkRules checks a list: at most 50 rules, unique names (ignoring
// case) and every rule valid. It returns the cleaned, non-nil list.
func ValidateLinkRules(list []LinkRule) ([]LinkRule, error) {
	if len(list) > maxLinkRules {
		return nil, fmt.Errorf("at most %d revision links can be configured", maxLinkRules)
	}
	out := make([]LinkRule, 0, len(list))
	names := map[string]bool{}
	for _, r := range list {
		c, err := ValidateLinkRule(r)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(c.Name)
		if names[key] {
			return nil, fmt.Errorf("link name %q is used twice", key)
		}
		names[key] = true
		out = append(out, c)
	}
	return out, nil
}

var definitionsPattern = regexp.MustCompile(`^\s*(\d+\s*(,\s*\d+\s*)*)?$`)

// ValidateRepoIntegrations returns the cleaned value or the first error.
func ValidateRepoIntegrations(ri RepoIntegrations) (RepoIntegrations, error) {
	b := ri.BuildServer
	switch b.Type {
	case "", "none", "github-actions", "gitlab":
	case "azure":
		if strings.TrimSpace(b.URL) == "" {
			return RepoIntegrations{}, errors.New("an Azure build server needs an organisation URL")
		}
		if strings.TrimSpace(b.Project) == "" {
			return RepoIntegrations{}, errors.New("an Azure build server needs a project")
		}
	case "jenkins":
		if strings.TrimSpace(b.URL) == "" {
			return RepoIntegrations{}, errors.New("a Jenkins build server needs a URL")
		}
		if strings.TrimSpace(b.Job) == "" {
			return RepoIntegrations{}, errors.New("a Jenkins build server needs a job")
		}
	default:
		return RepoIntegrations{}, fmt.Errorf("unknown build server type %q", b.Type)
	}
	b.URL = strings.TrimSpace(b.URL)
	if b.URL != "" {
		if _, ok := absHTTP(b.URL); !ok {
			return RepoIntegrations{}, errors.New("build server URL must be an absolute http(s) URL")
		}
	}
	if !definitionsPattern.MatchString(b.Definitions) {
		return RepoIntegrations{}, errors.New("definitions must be numbers separated by commas")
	}
	b.Remote, b.Project, b.Job = strings.TrimSpace(b.Remote), strings.TrimSpace(b.Project), strings.TrimSpace(b.Job)
	links, err := ValidateLinkRules(ri.RevisionLinks)
	if err != nil {
		return RepoIntegrations{}, err
	}
	return RepoIntegrations{BuildServer: b, RevisionLinks: links}, nil
}

// SaveIntegrations lets fn change the integrations section under the store's
// lock, like the other sections. Validation is the caller's job.
func (s *Store) SaveIntegrations(fn func(*Integrations) error) error {
	return s.update(func(f *File) error {
		if err := fn(&f.Integrations); err != nil {
			return err
		}
		normalizeIntegrations(&f.Integrations)
		return nil
	})
}
