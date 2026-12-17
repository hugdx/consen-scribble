package netclient

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"golang.org/x/net/http/httpproxy"
)

// ProxyFunc builds the proxy selector of one client. gitProxy is git's
// effective http.proxy; "" uses HTTP_PROXY / HTTPS_PROXY / NO_PROXY, read now
// (not once per process, as http.ProxyFromEnvironment does). NO_PROXY applies
// to the git value too, as with curl. http.<url>.proxy is not read.
func ProxyFunc(gitProxy string) (func(*http.Request) (*url.URL, error), error) {
	if strings.TrimSpace(gitProxy) == "" {
		cfg := httpproxy.FromEnvironment()
		return func(r *http.Request) (*url.URL, error) { return cfg.ProxyFunc()(r.URL) }, nil
	}
	u, err := parseGitProxy(gitProxy)
	if err != nil {
		return nil, fmt.Errorf(`invalid http.proxy "<redacted>"`) // never echo the value: it may hold a password
	}
	noProxy := os.Getenv("NO_PROXY")
	if noProxy == "" {
		noProxy = os.Getenv("no_proxy")
	}
	cfg := httpproxy.Config{HTTPProxy: u.String(), HTTPSProxy: u.String(), NoProxy: noProxy}
	return func(r *http.Request) (*url.URL, error) { return cfg.ProxyFunc()(r.URL) }, nil
}

// parseGitProxy accepts what git does: a URL, or host[:port] meaning http://.
func parseGitProxy(v string) (*url.URL, error) {
	v = strings.TrimSpace(v)
	if !strings.Contains(v, "://") {
		v = "http://" + v
	}
	u, err := url.Parse(v)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5":
	case "socks5h": // normalise; Go treats both as remote-DNS SOCKS5
		u.Scheme = "socks5"
	default:
		return nil, fmt.Errorf("unsupported scheme")
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("no host")
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("bad port")
		}
	}
	return u, nil
}
