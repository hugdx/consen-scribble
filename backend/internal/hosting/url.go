// Package hosting recognises the Git hosting service behind a remote URL
// (GitHub, GitLab, Azure DevOps, Bitbucket, Gitea) and builds links to its web
// pages. It is pure: nothing here touches the network.
package hosting

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ErrLocal is returned for remote URLs that name a local path or a file:// URL.
var ErrLocal = errors.New("not a network URL")

// RemoteURL is a parsed remote URL. The password is dropped and never stored.
type RemoteURL struct {
	Scheme string // https | http | ssh | git | scp
	User   string
	Host   string // lower-case, without IPv6 brackets
	Port   string // "" = default
	Path   string // escaped as written, without leading "/", one trailing "/" and one trailing ".git"
}

// ParseRemoteURL parses what `git remote get-url` prints.
func ParseRemoteURL(raw string) (RemoteURL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\x00\r\n") {
		return RemoteURL{}, ErrLocal
	}
	if i := strings.Index(raw, "://"); i > 0 {
		return parseSchemeURL(raw, raw[:i])
	}
	// scp-like: the first ":" comes before the first "/" (as git decides).
	colon := strings.Index(raw, ":")
	if colon <= 0 || (strings.Contains(raw, "/") && strings.Index(raw, "/") < colon) {
		return RemoteURL{}, ErrLocal
	}
	if colon == 1 && (strings.HasPrefix(raw[2:], `\`) || strings.HasPrefix(raw[2:], "/")) && isLetter(raw[0]) {
		return RemoteURL{}, ErrLocal // Windows drive
	}
	userHost, path := raw[:colon], raw[colon+1:]
	var out RemoteURL
	out.Scheme = "scp"
	if at := strings.LastIndex(userHost, "@"); at >= 0 {
		out.User, userHost = userHost[:at], userHost[at+1:]
	}
	out.Host = cleanHost(userHost)
	if out.Host == "" || strings.ContainsAny(out.Host, " \t/\\") || strings.HasPrefix(path, ":") {
		return RemoteURL{}, fmt.Errorf("unrecognised remote address")
	}
	out.Path = cleanPath(path)
	return out, nil
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

func parseSchemeURL(raw, scheme string) (RemoteURL, error) {
	switch strings.ToLower(scheme) {
	case "file":
		return RemoteURL{}, ErrLocal
	case "https", "http", "git":
		scheme = strings.ToLower(scheme)
	case "ssh", "git+ssh", "ssh+git":
		scheme = "ssh"
	default:
		return RemoteURL{}, fmt.Errorf("unsupported remote scheme %q", scheme)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return RemoteURL{}, fmt.Errorf("unrecognised remote address")
	}
	out := RemoteURL{Scheme: scheme, Host: cleanHost(u.Hostname()), Port: u.Port(), Path: cleanPath(u.EscapedPath())}
	if u.User != nil {
		out.User = u.User.Username()
	}
	return out, nil
}

func cleanHost(h string) string {
	h = strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
	return strings.ToLower(h)
}

// cleanPath drops one leading "/", one trailing "/" and then one ".git".
func cleanPath(p string) string {
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	return strings.TrimSuffix(p, ".git")
}
