package netclienttests

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"consen-scribble/internal/cmdlog"
	. "consen-scribble/internal/netclient"
)

// clean empties every proxy variable so no test depends on the machine.
func clean(t *testing.T) {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
		t.Setenv(k, "")
	}
}

func newClient(t *testing.T, cfg Config) *Client {
	t.Helper()
	if cfg.UserAgent == "" {
		cfg.UserAgent = "Consen-Scribble/test"
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// serve starts a server that counts its hits.
func serve(t *testing.T, h http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func mustParse(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func get(c *Client, rawURL string, a Auth) (Response, error) {
	return c.Do(context.Background(), Request{Method: "GET", URL: rawURL, Auth: a})
}

func TestUserAgentAndNoUserData(t *testing.T) {
	clean(t)
	var got http.Header
	srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { got = r.Header.Clone() })
	if _, err := get(newClient(t, Config{}), srv.URL, Auth{}); err != nil {
		t.Fatal(err)
	}
	if ua := got.Get("User-Agent"); ua != "Consen-Scribble/test" {
		t.Fatalf("User-Agent = %q", ua)
	}
	for _, h := range []string{"Cookie", "From", "Authorization", "Referer"} {
		if v := got.Get(h); v != "" {
			t.Errorf("%s header sent: %q", h, v)
		}
	}
}

func TestAuthOnlyToOwnOrigin(t *testing.T) {
	clean(t)
	a, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {})
	b, bHits := serve(t, func(w http.ResponseWriter, r *http.Request) {})
	_, err := get(newClient(t, Config{}), b.URL, BearerAuth(a.URL, "s3cret"))
	if err == nil || !strings.Contains(err.Error(), "refusing to send credentials") {
		t.Fatalf("err = %v", err)
	}
	if bHits.Load() != 0 {
		t.Fatal("the other server was contacted")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Fatal("token in error")
	}
}

func TestAuthAttachedToOwnOrigin(t *testing.T) {
	clean(t)
	var got http.Header
	srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { got = r.Header.Clone() })
	c := newClient(t, Config{})
	cases := []struct {
		auth         Auth
		header, want string
	}{
		{BearerAuth(srv.URL, "tok"), "Authorization", "Bearer tok"},
		{HeaderAuth(srv.URL, "PRIVATE-TOKEN", "tok"), "Private-Token", "tok"},
		{BasicAuth(srv.URL, "bob", "pw"), "Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte("bob:pw"))},
		{BasicAuth(srv.URL, "", "pat"), "Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte(":pat"))},
	}
	for _, tc := range cases {
		if _, err := get(c, srv.URL, tc.auth); err != nil {
			t.Fatal(err)
		}
		if v := got.Get(tc.header); v != tc.want {
			t.Errorf("%s = %q, want %q", tc.header, v, tc.want)
		}
	}
}

func TestCallerHeadersCannotCarryCredentials(t *testing.T) {
	clean(t)
	srv, hits := serve(t, func(w http.ResponseWriter, r *http.Request) {})
	for _, h := range []string{"Authorization", "authorization", "Cookie", "Proxy-Authorization", "User-Agent", "user-agent", "PRIVATE-TOKEN", "private-token"} {
		_, err := newClient(t, Config{}).Do(context.Background(), Request{Method: "GET", URL: srv.URL,
			Auth: HeaderAuth(srv.URL, "PRIVATE-TOKEN", "tok-1234"), Header: map[string]string{h: "x"}})
		if err == nil {
			t.Errorf("%s accepted", h)
		}
	}
	if hits.Load() != 0 {
		t.Fatal("request was sent")
	}
}

func TestRedirectToOtherOriginStops(t *testing.T) {
	clean(t)
	t.Run("bearer", func(t *testing.T) {
		b, bHits := serve(t, func(w http.ResponseWriter, r *http.Request) {})
		a, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, b.URL+"/x", http.StatusFound) })
		_, err := get(newClient(t, Config{}), a.URL, BearerAuth(a.URL, "s3cret"))
		if err == nil || !strings.Contains(err.Error(), "redirected") || strings.Contains(err.Error(), "s3cret") {
			t.Fatalf("err = %v", err)
		}
		if bHits.Load() != 0 {
			t.Fatal("redirect target was contacted")
		}
	})
	t.Run("custom header", func(t *testing.T) {
		// Go copies custom headers such as PRIVATE-TOKEN to other hosts by itself.
		var leaked atomic.Int32
		b, bHits := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("PRIVATE-TOKEN") != "" {
				leaked.Add(1)
			}
		})
		a, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, b.URL+"/x", http.StatusFound) })
		_, err := get(newClient(t, Config{}), a.URL, HeaderAuth(a.URL, "PRIVATE-TOKEN", "s3cret"))
		if err == nil || !strings.Contains(err.Error(), "redirected") {
			t.Fatalf("err = %v", err)
		}
		if bHits.Load() != 0 || leaked.Load() != 0 {
			t.Fatalf("target hits %d, leaked %d", bHits.Load(), leaked.Load())
		}
	})
	t.Run("same origin keeps auth", func(t *testing.T) {
		var got string
		a, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/a" {
				http.Redirect(w, r, "/b", http.StatusFound)
				return
			}
			got = r.Header.Get("Authorization")
		})
		resp, err := get(newClient(t, Config{}), a.URL+"/a", BearerAuth(a.URL, "s3cret"))
		if err != nil || resp.Status != 200 {
			t.Fatalf("status %d err %v", resp.Status, err)
		}
		if got != "Bearer s3cret" {
			t.Fatalf("/b got Authorization %q", got)
		}
	})
	t.Run("anonymous follows", func(t *testing.T) {
		b, bHits := serve(t, func(w http.ResponseWriter, r *http.Request) {})
		a, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, b.URL+"/x", http.StatusFound) })
		resp, err := get(newClient(t, Config{}), a.URL, Auth{})
		if err != nil || resp.Status != 200 || bHits.Load() != 1 {
			t.Fatalf("status %d hits %d err %v", resp.Status, bHits.Load(), err)
		}
	})
}

func TestTooManyRedirects(t *testing.T) {
	clean(t)
	var srv *httptest.Server
	srv, hits := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, srv.URL+"/again", http.StatusFound) })
	_, err := get(newClient(t, Config{}), srv.URL, Auth{})
	if err == nil || !strings.Contains(err.Error(), "redirected too many times") {
		t.Fatalf("err = %v", err)
	}
	if hits.Load() > 6 {
		t.Fatalf("%d hits", hits.Load())
	}
}

func TestDowngradeRefused(t *testing.T) {
	clean(t)
	plain, plainHits := serve(t, func(w http.ResponseWriter, r *http.Request) {})
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/x", http.StatusFound)
	}))
	t.Cleanup(secure.Close)
	pool := x509.NewCertPool()
	pool.AddCert(secure.Certificate())
	c := newClient(t, Config{RootCAs: pool})
	for name, auth := range map[string]Auth{"anonymous": {}, "auth": BearerAuth(secure.URL, "s3cret")} {
		_, err := get(c, secure.URL, auth)
		if err == nil || !strings.Contains(err.Error(), "insecure redirect") {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	if plainHits.Load() != 0 {
		t.Fatal("http server was contacted")
	}
}

func TestDowngradeAfterSameOriginHop(t *testing.T) {
	clean(t)
	plain, plainHits := serve(t, func(w http.ResponseWriter, r *http.Request) {})
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			http.Redirect(w, r, "/b", http.StatusFound)
			return
		}
		http.Redirect(w, r, plain.URL+"/x", http.StatusFound)
	}))
	t.Cleanup(secure.Close)
	pool := x509.NewCertPool()
	pool.AddCert(secure.Certificate())
	_, err := get(newClient(t, Config{RootCAs: pool}), secure.URL+"/a", Auth{})
	if err == nil || !strings.Contains(err.Error(), "insecure redirect") || plainHits.Load() != 0 {
		t.Fatalf("err %v, http hits %d", err, plainHits.Load())
	}
}

func TestErrorsRedactSecrets(t *testing.T) {
	clean(t)
	t.Run("json message", func(t *testing.T) {
		srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(401)
			w.Write([]byte(`{"message": "bad token s3cret"}`))
		})
		resp, err := get(newClient(t, Config{}), srv.URL, BearerAuth(srv.URL, "s3cret"))
		var he *HTTPError
		if !errors.As(err, &he) || he.Status != 401 || resp.Status != 401 {
			t.Fatalf("err = %v", err)
		}
		if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "bad token ***") || strings.Contains(err.Error(), "s3cret") {
			t.Fatalf("error text %q", err.Error())
		}
		if strings.Contains(he.Message, "s3cret") {
			t.Fatalf("Message %q", he.Message)
		}
	})
	t.Run("plain body and basic base64", func(t *testing.T) {
		b64 := base64.StdEncoding.EncodeToString([]byte("bob:pw-secret"))
		srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(403)
			w.Write([]byte("sent Basic " + b64 + " for bob:pw-secret and pw-secret"))
		})
		_, err := get(newClient(t, Config{}), srv.URL, BasicAuth(srv.URL, "bob", "pw-secret"))
		if err == nil {
			t.Fatal("no error")
		}
		for _, leak := range []string{b64, "pw-secret"} {
			if strings.Contains(err.Error(), leak) {
				t.Errorf("%q leaked in %q", leak, err.Error())
			}
		}
	})
	t.Run("empty message uses the status text", func(t *testing.T) {
		srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) })
		_, err := get(newClient(t, Config{}), srv.URL, Auth{})
		if err == nil || !strings.HasSuffix(err.Error(), "answered 404 Not Found") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("anonymous requests are not mangled", func(t *testing.T) {
		srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(500)
			w.Write([]byte("plain failure"))
		})
		_, err := get(newClient(t, Config{}), srv.URL, Auth{})
		if err == nil || !strings.HasSuffix(err.Error(), "answered 500: plain failure") {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestRedact(t *testing.T) {
	if got := Redact("a s3cret b", "s3cret", "", "ab"); got != "a *** b" {
		t.Fatalf("got %q", got)
	}
	if got := Redact("keep ab and abc", "", "ab", "abc"); got != "keep ab and abc" {
		t.Fatalf("short or empty secrets must be skipped, got %q", got)
	}
	b64 := base64.StdEncoding.EncodeToString([]byte("user:tokentoken"))
	if got := Redact("h "+b64, "user:tokentoken"); got != "h ***" {
		t.Fatalf("base64 form not redacted: %q", got)
	}
	if got := Redact("see https://u:pw@h/x"); strings.Contains(got, "pw") {
		t.Fatalf("URL userinfo kept: %q", got)
	}
}

func TestAuthSecrets(t *testing.T) {
	if got := (Auth{}).Secrets(); len(got) != 0 {
		t.Fatalf("anonymous: %q", got)
	}
	has := func(list []string, want string) bool {
		for _, s := range list {
			if s == want {
				return true
			}
		}
		return false
	}
	if s := BearerAuth("https://h", "tok-1234").Secrets(); !has(s, "tok-1234") {
		t.Errorf("bearer: %q", s)
	}
	b64 := base64.StdEncoding.EncodeToString([]byte("bob:apitoken"))
	s := BasicAuth("https://h", "bob", "apitoken").Secrets()
	for _, want := range []string{"bob:apitoken", b64, "apitoken"} {
		if !has(s, want) {
			t.Errorf("basic lacks %q: %q", want, s)
		}
	}
	for _, x := range s {
		if x == "" {
			t.Error("empty secret returned")
		}
	}
}

func TestOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://GitHub.com/a/b":   "https://github.com",
		"https://github.com:443/x": "https://github.com",
		"http://h:80":              "http://h",
		"http://h:8080/p?q=1#f":    "http://h:8080",
		"https://[::1]:8443/x":     "https://[::1]:8443",
		"https://api.github.com":   "https://api.github.com",
	} {
		if got, err := Origin(in); err != nil || got != want {
			t.Errorf("Origin(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "ftp://h/x", "github.com/x", "https://", "://x"} {
		if _, err := Origin(in); err == nil {
			t.Errorf("Origin(%q) accepted", in)
		}
	}
}

func TestBodyCap(t *testing.T) {
	clean(t)
	big := bytes.Repeat([]byte("x"), 9<<20)
	srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { w.Write(big) })
	c := newClient(t, Config{})
	_, err := get(c, srv.URL, Auth{})
	if err == nil || !strings.Contains(err.Error(), "larger than 8 MiB") {
		t.Fatalf("err = %v", err)
	}
	resp, err := c.Do(context.Background(), Request{Method: "GET", URL: srv.URL, MaxBytes: 1024, AllowTruncate: true})
	if err != nil || !resp.Truncated || len(resp.Body) != 1024 {
		t.Fatalf("truncated=%v len=%d err=%v", resp.Truncated, len(resp.Body), err)
	}
	resp, err = c.Do(context.Background(), Request{Method: "GET", URL: srv.URL, MaxBytes: 16 << 20})
	if err != nil || resp.Truncated || len(resp.Body) != len(big) {
		t.Fatalf("a larger cap must let it through: len=%d err=%v", len(resp.Body), err)
	}
}

func TestErrorBodyIsBounded(t *testing.T) {
	clean(t)
	srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write(bytes.Repeat([]byte("y"), 1<<20))
	})
	_, err := get(newClient(t, Config{}), srv.URL, Auth{})
	var he *HTTPError
	if !errors.As(err, &he) || len(he.Message) > 300 {
		t.Fatalf("err = %v", err)
	}
}

// hang blocks every request until the client goes away or the test ends.
func hang(t *testing.T) *httptest.Server {
	t.Helper()
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	t.Cleanup(srv.Close)              // runs second
	t.Cleanup(func() { close(stop) }) // runs first, so Close never waits for a handler
	return srv
}

func TestTimeoutOnHangingServer(t *testing.T) {
	clean(t)
	srv := hang(t)
	start := time.Now()
	_, err := newClient(t, Config{}).Do(context.Background(), Request{Method: "GET", URL: srv.URL, Timeout: 200 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("took too long")
	}
}

func TestCancelStopsRequest(t *testing.T) {
	clean(t)
	srv := hang(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	_, err := newClient(t, Config{}).Do(ctx, Request{Method: "GET", URL: srv.URL})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("took too long")
	}
}

func TestProxyFromGitValue(t *testing.T) {
	clean(t)
	var seen []string
	var mu sync.Mutex
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.String())
		mu.Unlock()
	}))
	t.Cleanup(proxy.Close)
	resp, err := get(newClient(t, Config{Proxy: proxy.URL}), "http://example.invalid/x", Auth{})
	if err != nil || resp.Status != 200 {
		t.Fatalf("status %d err %v", resp.Status, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 1 || seen[0] != "http://example.invalid/x" {
		t.Fatalf("proxy saw %q", seen)
	}
}

func TestProxyFunc(t *testing.T) {
	clean(t)
	req := &http.Request{URL: mustParse(t, "http://example.invalid/x")}
	for in, want := range map[string]string{
		"proxy.local:3128":        "http://proxy.local:3128",
		"http://proxy.local:3128": "http://proxy.local:3128",
		"https://proxy.local":     "https://proxy.local",
		"socks5h://h:1":           "socks5://h:1",
		"socks5://h:1":            "socks5://h:1",
	} {
		f, err := ProxyFunc(in)
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		u, err := f(req)
		if err != nil || u == nil || u.String() != want {
			t.Errorf("ProxyFunc(%q) = %v, %v; want %s", in, u, err, want)
		}
	}
	for _, bad := range []string{"ftp://h:1", "http://", "://x", "http://h:99999999"} {
		if _, err := ProxyFunc(bad); err == nil {
			t.Errorf("ProxyFunc(%q) accepted", bad)
		}
	}
}

func TestInvalidProxyHidesCredentials(t *testing.T) {
	clean(t)
	for _, v := range []string{"ftp://user:hunter2@h:1", "user:hunter2@proxy.local:99999", "user:hunter2@proxy local"} {
		_, err := New(Config{Proxy: v})
		if err == nil || err.Error() != `invalid http.proxy "<redacted>"` {
			t.Fatalf("%q: err = %v", v, err)
		}
		if _, err := ProxyFunc(v); err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Fatalf("%q: ProxyFunc err = %v", v, err)
		}
	}
}

func TestProxyFromEnvironment(t *testing.T) {
	clean(t)
	var seen atomic.Value
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen.Store(r.URL.String()) }))
	t.Cleanup(proxy.Close)
	t.Setenv("HTTP_PROXY", proxy.URL)
	resp, err := get(newClient(t, Config{Proxy: ""}), "http://example.invalid/x", Auth{})
	if err != nil || resp.Status != 200 {
		t.Fatalf("status %d err %v", resp.Status, err)
	}
	if seen.Load() != "http://example.invalid/x" {
		t.Fatalf("proxy saw %v", seen.Load())
	}

	// NO_PROXY applies; the function is only called, nothing is dialled.
	t.Setenv("NO_PROXY", "example.invalid")
	f, err := ProxyFunc("")
	if err != nil {
		t.Fatal(err)
	}
	if u, err := f(&http.Request{URL: mustParse(t, "http://example.invalid/x")}); err != nil || u != nil {
		t.Fatalf("NO_PROXY ignored: %v, %v", u, err)
	}
	// ... and it applies to a git value too, as with curl.
	g, err := ProxyFunc("proxy.local:3128")
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := g(&http.Request{URL: mustParse(t, "http://example.invalid/x")}); u != nil {
		t.Fatalf("NO_PROXY ignored for the git value: %v", u)
	}
}

func TestRateLimitGate(t *testing.T) {
	clean(t)
	cases := map[string]func(w http.ResponseWriter){
		"remaining zero": func(w http.ResponseWriter) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10))
		},
		"secondary limit: 403 and Retry-After": func(w http.ResponseWriter) {
			w.Header().Set("X-RateLimit-Remaining", "4000")
			w.Header().Set("Retry-After", "30")
		},
	}
	for name, mark := range cases {
		t.Run(name, func(t *testing.T) {
			srv, hits := serve(t, func(w http.ResponseWriter, r *http.Request) {
				mark(w)
				w.WriteHeader(403)
			})
			c := newClient(t, Config{})
			_, err := get(c, srv.URL, Auth{})
			var he *HTTPError
			if !errors.As(err, &he) || he.Status != 403 {
				t.Fatalf("first err = %v", err)
			}
			_, err = get(c, srv.URL, Auth{})
			var rl *RateLimitError
			if !errors.As(err, &rl) || !strings.Contains(err.Error(), "rate limit reached; try again after") {
				t.Fatalf("second err = %v", err)
			}
			if !rl.Until.After(time.Now()) {
				t.Fatalf("Until = %v", rl.Until)
			}
			if hits.Load() != 1 {
				t.Fatalf("server hit %d times", hits.Load())
			}
		})
	}
	t.Run("reset in the past falls back to a minute", func(t *testing.T) {
		srv, hits := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10))
			w.WriteHeader(403)
		})
		c := newClient(t, Config{})
		get(c, srv.URL, Auth{})
		_, err := get(c, srv.URL, Auth{})
		var rl *RateLimitError
		if !errors.As(err, &rl) || hits.Load() != 1 {
			t.Fatalf("err %v hits %d", err, hits.Load())
		}
		if d := time.Until(rl.Until); d < 30*time.Second || d > 70*time.Second {
			t.Fatalf("until in %v", d)
		}
	})
	for name, ra := range map[string]string{"one day": "86400", "overflow": "9223372036854775807"} {
		t.Run("Retry-After "+name+" is capped at an hour", func(t *testing.T) {
			srv, hits := serve(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", ra)
				w.WriteHeader(429)
			})
			c := newClient(t, Config{})
			get(c, srv.URL, Auth{})
			_, err := get(c, srv.URL, Auth{})
			var rl *RateLimitError
			if !errors.As(err, &rl) || hits.Load() != 1 {
				t.Fatalf("err %v hits %d", err, hits.Load())
			}
			if d := time.Until(rl.Until); d <= 0 || d > time.Hour+time.Minute {
				t.Fatalf("until in %v", d)
			}
		})
	}
	t.Run("an ordinary 403 does not gate", func(t *testing.T) {
		srv, hits := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) })
		c := newClient(t, Config{})
		get(c, srv.URL, Auth{})
		get(c, srv.URL, Auth{})
		if hits.Load() != 2 {
			t.Fatalf("hits %d", hits.Load())
		}
	})
}

func TestCommandLogHasNoSecret(t *testing.T) {
	clean(t)
	srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(401)
			w.Write([]byte("bad token s3cret-token"))
		}
	})
	c := newClient(t, Config{})
	cmdlog.Clear()
	if _, err := get(c, srv.URL+"/x", BearerAuth(srv.URL, "s3cret-token")); err != nil {
		t.Fatal(err)
	}
	get(c, srv.URL+"/fail", BearerAuth(srv.URL, "s3cret-token"))
	page := cmdlog.Since(0)
	if len(page.Entries) != 2 {
		t.Fatalf("%d entries", len(page.Entries))
	}
	ok, bad := page.Entries[0], page.Entries[1]
	if ok.Kind != "http" || len(ok.Args) != 2 || ok.Args[0] != "GET" || ok.Args[1] != srv.URL+"/x" || ok.ExitCode != 200 || ok.Duration < 0 {
		t.Fatalf("entry %+v", ok)
	}
	if bad.ExitCode != 401 || !strings.Contains(bad.Output, "401") {
		t.Fatalf("failed entry %+v", bad)
	}
	for _, e := range page.Entries {
		if strings.Contains(strings.Join(e.Args, " ")+e.Output+e.Dir+e.OpID, "s3cret-token") {
			t.Fatalf("secret in %+v", e)
		}
	}
	cmdlog.Clear()
	if _, err := c.Do(context.Background(), Request{Method: "GET", URL: srv.URL, NoLog: true}); err != nil {
		t.Fatal(err)
	}
	if n := len(cmdlog.Since(0).Entries); n != 0 {
		t.Fatalf("NoLog still logged %d entries", n)
	}
}

func TestCommandLogFailedBodyReadIsFailure(t *testing.T) {
	clean(t)
	srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) { w.Write(bytes.Repeat([]byte("x"), 2048)) })
	cmdlog.Clear()
	_, err := newClient(t, Config{}).Do(context.Background(), Request{Method: "GET", URL: srv.URL, MaxBytes: 1024})
	if err == nil {
		t.Fatal("no error")
	}
	es := cmdlog.Since(0).Entries
	if len(es) != 1 || es[0].ExitCode != -1 || es[0].Output == "" {
		t.Fatalf("entries %+v", es)
	}
}

func TestCommandLogRecordsTransportFailure(t *testing.T) {
	clean(t)
	srv := hang(t)
	cmdlog.Clear()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	newClient(t, Config{}).Do(ctx, Request{Method: "GET", URL: srv.URL})
	es := cmdlog.Since(0).Entries
	if len(es) != 1 || es[0].ExitCode != -1 || !es[0].Cancelled {
		t.Fatalf("entries %+v", es)
	}
}

func TestJSON(t *testing.T) {
	clean(t)
	var accept, ctype string
	var body []byte
	srv, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		accept, ctype = r.Header.Get("Accept"), r.Header.Get("Content-Type")
		body, _ = io.ReadAll(r.Body)
		if r.URL.Path == "/bad" {
			w.Write([]byte("<html>s3cret</html>"))
			return
		}
		w.Write([]byte(`{"name":"octo"}`))
	})
	c := newClient(t, Config{})
	var out struct{ Name string }
	if _, err := c.JSON(context.Background(), Request{Method: "POST", URL: srv.URL, Body: []byte(`{"a":1}`)}, &out); err != nil {
		t.Fatal(err)
	}
	if out.Name != "octo" || accept != "application/json" || ctype != "application/json" || string(body) != `{"a":1}` {
		t.Fatalf("out %+v accept %q type %q body %q", out, accept, ctype, body)
	}
	_, err := c.JSON(context.Background(), Request{Method: "GET", URL: srv.URL + "/bad", Auth: BearerAuth(srv.URL, "s3cret")}, &out)
	if err == nil || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("err = %v", err)
	}
}

func TestOnlyHTTPSchemes(t *testing.T) {
	clean(t)
	for _, u := range []string{"file:///etc/passwd", "ftp://h/x", "javascript:1", ""} {
		if _, err := get(newClient(t, Config{}), u, Auth{}); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
}
