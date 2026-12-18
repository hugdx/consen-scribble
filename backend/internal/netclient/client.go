// Package netclient is the one HTTP client of the app. It binds a credential
// to its own origin (scheme, host and port), refuses https to http redirects,
// caps response sizes, gives every request a timeout and a cancellable
// context, honours git's http.proxy (or the environment), stops sending to a
// rate-limited origin, redacts secrets from every error and records requests
// (never headers or bodies) in the command log.
package netclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"consen-scribble/internal/cmdlog"
	"consen-scribble/internal/git"
)

const (
	// DefaultTimeout bounds a request that sets no Timeout of its own.
	DefaultTimeout = 30 * time.Second
	// DefaultMaxBytes is the response cap of a request that sets none.
	DefaultMaxBytes = 8 << 20

	maxRedirects  = 5
	maxErrorBody  = 64 << 10 // read of a non-2xx answer; only the start is shown
	maxMessage    = 300
	dialTimeout   = 10 * time.Second
	tlsTimeout    = 10 * time.Second
	headerTimeout = 20 * time.Second
)

// Auth is one credential bound to one origin. The zero value is anonymous.
type Auth struct{ Origin, Header, Value string }

// BearerAuth sends `Authorization: Bearer <token>`.
func BearerAuth(origin, token string) Auth {
	return Auth{Origin: normOrigin(origin), Header: "Authorization", Value: "Bearer " + token}
}

// HeaderAuth sends the token in a header of its own (GitLab's PRIVATE-TOKEN).
func HeaderAuth(origin, header, token string) Auth {
	return Auth{Origin: normOrigin(origin), Header: header, Value: token}
}

// BasicAuth sends `Authorization: Basic base64(user:secret)`.
func BasicAuth(origin, user, secret string) Auth {
	return Auth{Origin: normOrigin(origin), Header: "Authorization",
		Value: "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+secret))}
}

// Secrets lists the raw secrets Redact must hide: the token, or for Basic
// user:secret, the secret alone and the base64 form. Never empty strings.
func (a Auth) Secrets() []string {
	if a.Value == "" {
		return nil
	}
	var out []string
	add := func(s string) {
		if s != "" {
			out = append(out, s)
		}
	}
	switch {
	case strings.HasPrefix(a.Value, "Bearer "):
		add(strings.TrimPrefix(a.Value, "Bearer "))
	case strings.HasPrefix(a.Value, "Basic "):
		enc := strings.TrimPrefix(a.Value, "Basic ")
		add(enc)
		if raw, err := base64.StdEncoding.DecodeString(enc); err == nil {
			add(string(raw))
			if _, secret, ok := strings.Cut(string(raw), ":"); ok {
				add(secret)
			}
		}
	default:
		add(a.Value)
	}
	return out
}

// Origin is scheme://host[:port] of an http(s) URL: the scheme and host
// lower-cased, the default port removed.
func Origin(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid address")
	}
	return originOf(u)
}

func originOf(u *url.URL) (string, error) {
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Hostname() == "" {
		return "", fmt.Errorf("not an http(s) address")
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, nil
}

func normOrigin(s string) string {
	if o, err := Origin(s); err == nil {
		return o
	}
	return s
}

// Config configures a Client.
type Config struct {
	UserAgent string
	Proxy     string         // git http.proxy; "" = environment
	RootCAs   *x509.CertPool // nil = system pool; tests pass the httptest TLS server's pool
}

// Client is safe for concurrent use.
type Client struct{ hc *http.Client }

// Close drops idle connections; call it when the client is replaced.
func (c *Client) Close() { c.hc.CloseIdleConnections() }

// New builds a client with a transport of its own.
func New(cfg Config) (*Client, error) {
	proxy, err := ProxyFunc(cfg.Proxy)
	if err != nil {
		return nil, err
	}
	base := &http.Transport{
		Proxy:                 proxy,
		DialContext:           (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   tlsTimeout,
		ResponseHeaderTimeout: headerTimeout,
		TLSClientConfig:       &tls.Config{RootCAs: cfg.RootCAs, MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       60 * time.Second,
	}
	return &Client{hc: &http.Client{
		Transport:     &guardTransport{base: base, ua: cfg.UserAgent},
		CheckRedirect: checkRedirect,
	}}, nil
}

type authKey struct{}

// guardTransport sets the User-Agent and, per hop, the credential: it goes
// only to a request on Auth.Origin, and is removed from every other.
type guardTransport struct {
	base http.RoundTripper
	ua   string
}

func (g *guardTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("User-Agent", g.ua)
	if a, _ := req.Context().Value(authKey{}).(Auth); a.Value != "" {
		req.Header.Del(a.Header)
		got, err := originOf(req.URL)
		if err != nil || got != a.Origin {
			return nil, &guardError{fmt.Sprintf("refusing to send credentials for %s to %s", a.Origin, got)}
		}
		req.Header.Set(a.Header, a.Value)
	}
	return g.base.RoundTrip(req)
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	prev := via[len(via)-1]
	if len(via) > maxRedirects {
		return &guardError{fmt.Sprintf("%s redirected too many times", via[0].URL.Host)}
	}
	if prev.URL.Scheme == "https" && req.URL.Scheme == "http" {
		return &guardError{fmt.Sprintf("insecure redirect from %s to http://%s; the request was stopped", prev.URL.Host, req.URL.Host)}
	}
	if a, _ := req.Context().Value(authKey{}).(Auth); a.Value != "" {
		if o, err := originOf(req.URL); err != nil || o != a.Origin {
			return &guardError{fmt.Sprintf("%s redirected to %s; the request was stopped", prev.URL.Host, req.URL.Host)}
		}
	}
	return nil
}

// Request describes one call. Headers and Body are never logged or put into errors.
type Request struct {
	Method, URL, Accept string
	Header              map[string]string
	Body                []byte
	Auth                Auth
	MaxBytes            int64         // 0 = DefaultMaxBytes
	AllowTruncate       bool          // over MaxBytes: keep the start, Truncated = true
	Timeout             time.Duration // 0 = DefaultTimeout
	NoLog               bool          // avatar fetches are not logged
}

// Response is the answer of a 2xx, or of a non-2xx next to its *HTTPError.
type Response struct {
	Status    int
	Header    http.Header
	Body      []byte
	Truncated bool
}

// Do sends the request. A non-2xx answer returns the Response and an *HTTPError.
func (c *Client) Do(ctx context.Context, r Request) (Response, error) {
	secrets := r.Auth.Secrets()
	method := r.Method
	if method == "" {
		method = http.MethodGet
	}
	u, err := url.Parse(r.URL)
	if err != nil {
		return Response{}, fmt.Errorf("invalid address")
	}
	origin, err := originOf(u)
	if err != nil {
		return Response{}, err
	}
	for k := range r.Header {
		switch strings.ToLower(k) {
		case "authorization", "proxy-authorization", "cookie", "user-agent", strings.ToLower(r.Auth.Header):
			return Response{}, fmt.Errorf("the %s header is set by the client", k)
		}
	}
	if err := checkLimit(origin, u.Host, time.Now()); err != nil {
		return Response{}, err
	}

	timeout := r.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	logID := int64(-1)
	if !r.NoLog {
		logID = cmdlog.Start("http", "", []string{method, Redact(r.URL, secrets...)}, git.OpIDFrom(ctx))
	}
	status := -1
	resp, err := c.do(ctx, method, u, r, secrets, &status)
	if logID >= 0 {
		// A 2xx whose body then failed is a failure; a non-2xx keeps its status.
		var he *HTTPError
		if err != nil && !errors.As(err, &he) {
			status = -1
		}
		out := ""
		if err != nil {
			out = err.Error()
		}
		cmdlog.Finish(logID, status, errors.Is(err, context.Canceled), out)
	}
	if resp.Status > 0 {
		noteLimit(origin, resp.Status, resp.Header, time.Now())
	}
	return resp, err
}

func (c *Client) do(ctx context.Context, method string, u *url.URL, r Request, secrets []string, status *int) (Response, error) {
	var body io.Reader
	if r.Body != nil {
		body = strings.NewReader(string(r.Body))
	}
	req, err := http.NewRequestWithContext(context.WithValue(ctx, authKey{}, r.Auth), method, u.String(), body)
	if err != nil {
		return Response{}, fmt.Errorf("invalid request")
	}
	if r.Accept != "" {
		req.Header.Set("Accept", r.Accept)
	}
	if r.Body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range r.Header {
		req.Header.Set(k, v)
	}

	host := strings.ToLower(u.Host)
	hr, err := c.hc.Do(req)
	if err != nil {
		return Response{}, wrap(err, host, secrets)
	}
	defer hr.Body.Close()
	*status = hr.StatusCode
	out := Response{Status: hr.StatusCode, Header: hr.Header.Clone()}

	if hr.StatusCode < 200 || hr.StatusCode > 299 {
		data, _ := io.ReadAll(io.LimitReader(hr.Body, maxErrorBody))
		out.Body = data
		return out, &HTTPError{Status: hr.StatusCode, Host: host, Message: Redact(errorMessage(data), secrets...)}
	}

	max := r.MaxBytes
	if max <= 0 {
		max = DefaultMaxBytes
	}
	data, err := io.ReadAll(io.LimitReader(hr.Body, max+1))
	if err != nil {
		return Response{Status: out.Status, Header: out.Header}, wrap(err, host, secrets)
	}
	if int64(len(data)) > max {
		if !r.AllowTruncate {
			return Response{Status: out.Status, Header: out.Header},
				fmt.Errorf("response from %s is larger than %s", host, sizeText(max))
		}
		data, out.Truncated = data[:max], true
	}
	out.Body = data
	return out, nil
}

// JSON is Do plus decoding the answer into out (nil = ignore the body).
func (c *Client) JSON(ctx context.Context, r Request, out any) (Response, error) {
	if r.Accept == "" {
		r.Accept = "application/json"
	}
	resp, err := c.Do(ctx, r)
	if err != nil || out == nil {
		return resp, err
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		host := ""
		if u, perr := url.Parse(r.URL); perr == nil {
			host = strings.ToLower(u.Host)
		}
		return resp, fmt.Errorf("unexpected answer from %s", host)
	}
	return resp, nil
}

// wrap redacts a transport or context error without rebuilding it, so
// errors.Is(err, context.DeadlineExceeded) still holds.
func wrap(err error, host string, secrets []string) error {
	var ge *guardError
	switch {
	case errors.As(err, &ge):
		return &redacted{msg: Redact(ge.msg, secrets...), err: ge}
	case errors.Is(err, context.DeadlineExceeded):
		return &redacted{msg: "request to " + host + " timed out", err: err}
	case errors.Is(err, context.Canceled):
		return &redacted{msg: "request to " + host + " was cancelled", err: err}
	}
	return &redacted{msg: Redact(err.Error(), secrets...), err: err}
}

// errorMessage is the JSON "message" of an error answer, else the start of the body.
func errorMessage(body []byte) string {
	var m struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &m) == nil && m.Message != "" {
		return plainText(m.Message, maxMessage)
	}
	return plainText(string(body), maxMessage)
}

func sizeText(n int64) string {
	switch {
	case n%(1<<20) == 0:
		return fmt.Sprintf("%d MiB", n>>20)
	case n%(1<<10) == 0:
		return fmt.Sprintf("%d KiB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// CloseIdleConnections lets http.Client reach the wrapped transport.
func (g *guardTransport) CloseIdleConnections() {
	if c, ok := g.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}
