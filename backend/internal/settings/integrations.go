package settings

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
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

// Integrations is the typed hosting section of settings.json. Unknown fields
// inside it that a same-version file carries are dropped when the section is
// saved; that is by design (a newer schema bumps the version and is read-only).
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

var (
	errNotHTTP  = errors.New("not an absolute http(s) URL")
	errUserinfo = errors.New("URLs must not contain a user name or password; add a token in Settings › Hosting")
)

// authorityHasUserinfo reports whether the text between "://" and the first
// "/", "?" or "#" holds an "@". It works on the raw text, so a template with
// placeholders is checked too.
func authorityHasUserinfo(s string) bool {
	rest := s
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		rest = rest[:end]
	}
	return strings.Contains(rest, "@")
}

func hasHTTPPrefix(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// parseHTTP parses an absolute http(s) URL with a host and no user info. The
// error is errNotHTTP or errUserinfo and never echoes the text.
func parseHTTP(s string) (*url.URL, error) {
	if !hasHTTPPrefix(s) {
		return nil, errNotHTTP
	}
	if authorityHasUserinfo(s) {
		return nil, errUserinfo
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, errNotHTTP
	}
	return u, nil
}

// httpURL is parseHTTP with the caller's wording for the "not http(s)" case.
func httpURL(s, notHTTP string) (*url.URL, error) {
	u, err := parseHTTP(s)
	if errors.Is(err, errNotHTTP) {
		return nil, errors.New(notHTTP)
	}
	return u, err
}

// hasDotSegment reports a "." or ".." segment in a decoded URL path.
func hasDotSegment(path string) bool {
	for _, seg := range strings.Split(path, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]+)?$`)

// BuiltinHosts are the public hosts that are detected without configuration
// (the hosting package's table; settings cannot import it, and a test keeps the
// two in step). Every host ending in ".visualstudio.com" is built in as well.
var BuiltinHosts = []string{
	"github.com", "www.github.com", "ssh.github.com", "gitlab.com", "bitbucket.org",
	"dev.azure.com", "ssh.dev.azure.com", "vs-ssh.visualstudio.com", "codeberg.org", "gitea.com",
}

// BuiltinHost reports whether h (without a port) is a built-in host.
func BuiltinHost(h string) bool {
	for _, b := range BuiltinHosts {
		if h == b {
			return true
		}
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
		out.Avatars.CustomURL = ""
	case "initials", "gravatar":
		out.Avatars.CustomURL = "" // a template only belongs to the custom provider
	case "custom":
		u := i.Avatars.CustomURL
		if _, err := httpURL(u, avatarURLText); err != nil {
			return Integrations{}, err
		}
		if utf8.RuneCountInString(u) > maxAvatarURL || !(strings.Contains(u, "{email}") || strings.Contains(u, "{md5}") || strings.Contains(u, "{sha256}")) {
			return Integrations{}, errors.New(avatarURLText)
		}
	default:
		return Integrations{}, fmt.Errorf("unknown avatar provider %q", i.Avatars.Provider)
	}
	if len(i.Servers) > maxServers {
		return Integrations{}, fmt.Errorf("at most %d servers can be configured", maxServers)
	}
	out.Servers = make([]HostServer, 0, len(i.Servers))
	seen := map[string][]string{}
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

func validateServer(s HostServer, seen map[string][]string) (HostServer, error) {
	switch s.Kind {
	case "github", "gitlab", "gitea":
	default:
		return HostServer{}, fmt.Errorf("server kind %q is not supported (github, gitlab or gitea)", s.Kind)
	}
	web := strings.TrimRight(strings.TrimSpace(s.WebURL), "/")
	const webText = "server web URL must be an absolute http(s) URL without query or fragment"
	u, err := httpURL(web, webText)
	if err != nil {
		return HostServer{}, err
	}
	if u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(web, "?#") || hasDotSegment(u.Path) {
		return HostServer{}, errors.New(webText)
	}
	api := strings.TrimSpace(s.APIURL)
	if api != "" {
		const apiText = "server API URL must be an absolute http(s) URL without . or .. segments"
		au, err := httpURL(api, apiText)
		if err != nil {
			return HostServer{}, err
		}
		if hasDotSegment(au.Path) {
			return HostServer{}, errors.New(apiText)
		}
	}
	if len(s.Hosts) == 0 {
		return HostServer{}, fmt.Errorf("a %s server needs at least one host", s.Kind)
	}
	hosts := make([]string, 0, len(s.Hosts))
	for _, h := range s.Hosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if !hostPattern.MatchString(h) {
			return HostServer{}, fmt.Errorf("invalid host %q", h)
		}
		name, port, hasPort := strings.Cut(h, ":")
		if hasPort {
			if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
				return HostServer{}, fmt.Errorf("invalid host %q: the port must be 1 to 65535", h)
			}
		}
		if BuiltinHost(name) {
			return HostServer{}, fmt.Errorf("%s is built in", name)
		}
		// An entry without a port matches every port, so it overlaps any entry
		// with the same name.
		for _, prev := range seen[name] {
			if prev == h {
				return HostServer{}, fmt.Errorf("host %s is listed twice", h)
			}
			if !hasPort || !strings.Contains(prev, ":") {
				return HostServer{}, fmt.Errorf("host %s overlaps %s", h, prev)
			}
		}
		seen[name] = append(seen[name], h)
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
	if utf8.RuneCountInString(r.Name) > maxLinkName {
		return LinkRule{}, fmt.Errorf("link name must be at most %d characters", maxLinkName)
	}
	if r.Pattern == "" {
		return LinkRule{}, fmt.Errorf("link %q: pattern is empty", r.Name)
	}
	if utf8.RuneCountInString(r.Pattern) > maxPattern {
		return LinkRule{}, fmt.Errorf("link %q: pattern must be at most %d characters", r.Name, maxPattern)
	}
	re, err := regexp.Compile(r.Pattern)
	if err != nil {
		return LinkRule{}, fmt.Errorf("link %q: %v", r.Name, err)
	}
	if r.URL == "" || utf8.RuneCountInString(r.URL) > maxLinkURL {
		return LinkRule{}, fmt.Errorf("link %q: URL must be 1 to %d characters", r.Name, maxLinkURL)
	}
	if !hasHTTPPrefix(r.URL) && !strings.HasPrefix(r.URL, "{RepoWebUrl}") {
		return LinkRule{}, fmt.Errorf("link %q: URL must start with http://, https:// or {RepoWebUrl}", r.Name)
	}
	if hasHTTPPrefix(r.URL) && authorityHasUserinfo(r.URL) {
		return LinkRule{}, fmt.Errorf("link %q: %w", r.Name, errUserinfo)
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
			return nil, fmt.Errorf("link name %q is used twice", c.Name)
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
		const urlText = "build server URL must be an absolute http(s) URL without query or fragment"
		u, err := httpURL(b.URL, urlText)
		if err != nil {
			return RepoIntegrations{}, err
		}
		if u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(b.URL, "?#") {
			return RepoIntegrations{}, errors.New(urlText)
		}
	}
	if !definitionsPattern.MatchString(b.Definitions) {
		return RepoIntegrations{}, errors.New("definitions must be numbers separated by commas")
	}
	b.Remote, b.Project, b.Job = strings.TrimSpace(b.Remote), strings.TrimSpace(b.Project), strings.TrimSpace(b.Job)
	if b.Type == "jenkins" {
		for _, seg := range strings.Split(b.Job, "/") {
			if seg == "" || seg == "." || seg == ".." {
				return RepoIntegrations{}, errors.New("a Jenkins job must be folder/job names without empty, . or .. segments")
			}
		}
	}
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

// ReplaceIntegrations stores clean (already validated) as the integrations
// section but keeps the stored Accounts: only the token bindings change them.
func (s *Store) ReplaceIntegrations(clean Integrations) error {
	return s.update(func(f *File) error {
		accounts := f.Integrations.Accounts
		f.Integrations = clean
		f.Integrations.Accounts = accounts
		normalizeIntegrations(&f.Integrations)
		return nil
	})
}
