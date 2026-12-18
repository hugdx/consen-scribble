package tokens

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
)

// Kinds a token can belong to.
const (
	KindGitHub  = "github"
	KindGitLab  = "gitlab"
	KindAzure   = "azure"
	KindJenkins = "jenkins"
)

// ValidKind reports whether kind is one of the four token kinds.
func ValidKind(kind string) bool {
	switch kind {
	case KindGitHub, KindGitLab, KindAzure, KindJenkins:
		return true
	}
	return false
}

// CheckSecureOrigin refuses a plain-http origin: a token is only ever sent
// over https, to github.com as much as to a self-hosted server.
func CheckSecureOrigin(origin string) error {
	if !strings.HasPrefix(strings.ToLower(origin), "https://") {
		return fmt.Errorf("a token is only sent over https; %s is plain http, use an https:// address", origin)
	}
	return nil
}

// inputOrigin is the origin of an address the user typed: http(s), a host,
// no user info, no query or fragment, and https.
func inputOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New("the address is not valid")
	}
	if u.User != nil {
		return "", errors.New("the address must not contain a user name or password")
	}
	if u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(raw, "?#") {
		return "", errors.New("the address must not contain a query or fragment")
	}
	origin, err := netclient.Origin(raw)
	if err != nil {
		return "", errors.New("the address must be an http(s) address with a host")
	}
	if err := CheckSecureOrigin(origin); err != nil {
		return "", err
	}
	return origin, nil
}

// GitHubOrigin resolves what the user typed for a GitHub account (see
// hosting.GitHubAPIBase) to the API base and the origin the token is bound to.
// A plain-http result is refused.
func GitHubOrigin(input string, servers []settings.HostServer) (api, origin string, err error) {
	api, err = hosting.GitHubAPIBase(input, servers)
	if err != nil {
		return "", "", err
	}
	origin, err = netclient.Origin(api)
	if err != nil {
		return "", "", err
	}
	if err := CheckSecureOrigin(origin); err != nil {
		return "", "", err
	}
	return api, origin, nil
}

// AccountOrigin is the origin a token of kind is bound to for the address the
// user typed (see the Ruling 7 table). Plain http is refused for every kind.
func AccountOrigin(kind, rawURL, user string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	switch kind {
	case KindGitHub:
		_, origin, err := GitHubOrigin(rawURL, nil)
		return origin, err
	case KindGitLab:
		if rawURL == "" {
			return "https://gitlab.com", nil
		}
		return inputOrigin(rawURL)
	case KindAzure:
		if rawURL == "" {
			return "https://dev.azure.com", nil
		}
		origin, err := inputOrigin(rawURL)
		if err != nil {
			return "", err
		}
		host := strings.TrimPrefix(origin, "https://")
		if host == "dev.azure.com" {
			return origin, nil
		}
		if label, ok := strings.CutSuffix(host, ".visualstudio.com"); ok && label != "" && !strings.ContainsAny(label, ".:") {
			// The detected remote always uses dev.azure.com/<org>, so a token
			// saved for <org>.visualstudio.com would never be found.
			return "", errors.New("use https://dev.azure.com/<organization> for Azure DevOps tokens")
		}
		return "", errors.New("an Azure DevOps address is dev.azure.com or <organisation>.visualstudio.com")
	case KindJenkins:
		if strings.TrimSpace(user) == "" {
			return "", errors.New("a Jenkins account needs a user name")
		}
		if rawURL == "" {
			return "", errors.New("a Jenkins account needs the server address")
		}
		return inputOrigin(rawURL)
	}
	return "", fmt.Errorf("unknown account kind %q", kind)
}

// AuthFor returns the credential for a request to apiURL, in the style of
// kind (GitHub: Bearer; GitLab: PRIVATE-TOKEN; Azure: Basic with an empty
// user; Jenkins: Basic with the saved user). The zero Auth means anonymous:
// no token, a plain-http origin, a keyring that cannot be read, or a Jenkins
// account without a user.
func (s *Store) AuthFor(accounts []settings.HostAccount, kind, apiURL string) netclient.Auth {
	if !ValidKind(kind) {
		return netclient.Auth{}
	}
	origin, err := netclient.Origin(apiURL)
	if err != nil || CheckSecureOrigin(origin) != nil {
		return netclient.Auth{}
	}
	// No saved account: anonymous, and the keyring is not asked (no unlock
	// prompt, and an orphan token is never sent).
	saved := false
	for _, a := range accounts {
		if a.Kind == kind && a.Origin == origin {
			saved = true
			break
		}
	}
	if !saved {
		return netclient.Auth{}
	}
	token, _, err := s.Get(kind, origin)
	if err != nil || token == "" {
		return netclient.Auth{}
	}
	switch kind {
	case KindGitHub:
		return netclient.BearerAuth(origin, token)
	case KindGitLab:
		return netclient.HeaderAuth(origin, "PRIVATE-TOKEN", token)
	case KindAzure:
		return netclient.BasicAuth(origin, "", token)
	}
	for _, a := range accounts {
		if a.Kind == kind && a.Origin == origin && a.User != "" {
			return netclient.BasicAuth(origin, a.User, token)
		}
	}
	return netclient.Auth{}
}
