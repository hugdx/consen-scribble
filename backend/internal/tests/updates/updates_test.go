package updatestests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"
	. "consen-scribble/internal/updates"
)

func TestParseVersionTable(t *testing.T) {
	rows := []struct {
		in   string
		want Version
	}{
		{"1.2.3", Version{Major: 1, Minor: 2, Patch: 3, Pre: "", Dev: false}},
		{"v1.2.3", Version{Major: 1, Minor: 2, Patch: 3, Pre: "", Dev: false}},
		{"1.2.3-beta.1", Version{Major: 1, Minor: 2, Patch: 3, Pre: "beta.1", Dev: false}},
		{"1.2.3-4-gabc1234", Version{Major: 1, Minor: 2, Patch: 3, Pre: "", Dev: true}},
		{"1.2.3-4-gabc1234-dirty", Version{Major: 1, Minor: 2, Patch: 3, Pre: "", Dev: true}},
		{"1.2.3-dirty", Version{Major: 1, Minor: 2, Patch: 3, Pre: "", Dev: true}},
		{"0.1.0-dev", Version{Major: 0, Minor: 1, Patch: 0, Pre: "", Dev: true}},
		{"dev", Version{Dev: true}},
	}
	for _, r := range rows {
		got, err := ParseVersion(r.in)
		if err != nil || got != r.want {
			t.Errorf("ParseVersion(%q) = %+v, %v; want %+v", r.in, got, err, r.want)
		}
	}
	for _, bad := range []string{"1.2", "x", "", "1.2.x", "v"} {
		_, err := ParseVersion(bad)
		if err == nil || err.Error() != `invalid version "`+bad+`"` {
			t.Errorf("ParseVersion(%q) error = %v", bad, err)
		}
	}
}

func TestVersionString(t *testing.T) {
	v, _ := ParseVersion("v1.2.3-beta.1")
	if v.String() != "1.2.3-beta.1" {
		t.Fatal(v.String())
	}
	v, _ = ParseVersion("1.2.3")
	if v.String() != "1.2.3" {
		t.Fatal(v.String())
	}
}

func mustParse(t *testing.T, s string) Version {
	t.Helper()
	v, err := ParseVersion(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCompareTable(t *testing.T) {
	order := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta",
		"1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.9.0", "1.10.0", "2.0.0"}
	for i := range order {
		for j := range order {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := Compare(mustParse(t, order[i]), mustParse(t, order[j])); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", order[i], order[j], got, want)
			}
		}
	}
	if Compare(mustParse(t, "2.0.0"), mustParse(t, "1.99.99")) != 1 {
		t.Error("2.0.0 > 1.99.99")
	}
	if Compare(mustParse(t, "1.2.3"), mustParse(t, "1.2.3-4-gabc")) != 0 {
		t.Error("Dev must be ignored")
	}
}

const releaseJSON = `{"tag_name":"v1.4.0","name":"Consen 1.4","html_url":"https://github.com/hugdx/consen-scribble/releases/tag/v1.4.0","body":"notes","published_at":"2026-12-01T00:00:00Z"}`

func client(t *testing.T) *netclient.Client {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
		t.Setenv(k, "")
	}
	c, err := netclient.New(netclient.Config{UserAgent: "Consen-Scribble/test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func serve(t *testing.T, body string, status int, seen *http.Header) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			*seen = r.Header.Clone()
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestLatestParses(t *testing.T) {
	var h http.Header
	url := serve(t, releaseJSON, 200, &h)
	rel, found, err := Latest(context.Background(), client(t), url)
	if err != nil || !found {
		t.Fatal(found, err)
	}
	want := Release{Tag: "v1.4.0", Name: "Consen 1.4", Notes: "notes", Published: "2026-12-01T00:00:00Z",
		URL: "https://github.com/hugdx/consen-scribble/releases/tag/v1.4.0"}
	if rel != want {
		t.Fatalf("got %+v", rel)
	}
	if h.Get("Accept") != "application/vnd.github+json" {
		t.Fatalf("Accept = %q", h.Get("Accept"))
	}
	if ua := h.Get("User-Agent"); ua != "Consen-Scribble/test" {
		t.Fatalf("User-Agent = %q", ua)
	}
	if h.Get("Authorization") != "" || h.Get("Cookie") != "" {
		t.Fatal("no credentials may be sent")
	}
}

func TestLatest404NoReleases(t *testing.T) {
	url := serve(t, `{"message":"Not Found"}`, 404, nil)
	rel, found, err := Latest(context.Background(), client(t), url)
	if err != nil || found || rel != (Release{}) {
		t.Fatal(rel, found, err)
	}
}

func TestLatestOtherStatusIsError(t *testing.T) {
	url := serve(t, `{"message":"boom"}`, 500, nil)
	if _, _, err := Latest(context.Background(), client(t), url); err == nil {
		t.Fatal("a 500 must be an error")
	}
}

func TestLatestForeignURL(t *testing.T) {
	for _, u := range []string{"https://evil.example/x", "https://github.com/hugdx/consen-scribble/releasesevil", "javascript:alert(1)", ""} {
		body := `{"tag_name":"v1.4.0","html_url":"` + u + `"}`
		rel, _, err := Latest(context.Background(), client(t), serve(t, body, 200, nil))
		if err != nil || rel.URL != ReleasesPage {
			t.Errorf("html_url %q -> %q, %v", u, rel.URL, err)
		}
	}
}

func TestLatestNotesCapped(t *testing.T) {
	body := `{"tag_name":"v1.4.0","body":"` + strings.Repeat("é", 20000) + `"}`
	rel, _, err := Latest(context.Background(), client(t), serve(t, body, 200, nil))
	if err != nil || len([]rune(rel.Notes)) != 10000 {
		t.Fatal(len([]rune(rel.Notes)), err)
	}
}

func TestLatestBodyCapped(t *testing.T) {
	body := `{"tag_name":"v1.4.0","body":"` + strings.Repeat("a", 2<<20) + `"}`
	if _, _, err := Latest(context.Background(), client(t), serve(t, body, 200, nil)); err == nil {
		t.Fatal("a body over 1 MiB must be refused")
	}
}

func TestEvaluate(t *testing.T) {
	rel := Release{Tag: "v1.1.0", Name: "n", URL: ReleasesPage + "/tag/v1.1.0", Notes: "x", Published: "p"}

	r, err := Evaluate("1.0.0", rel, true, "", false)
	if err != nil || !r.Available || r.Latest != "1.1.0" || r.Current != "1.0.0" || r.NotChecked || r.Skipped ||
		r.Name != "n" || r.URL != rel.URL || r.Notes != "x" || r.Published != "p" {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ := Evaluate("1.1.0", rel, true, "", false); r.Available {
		t.Fatalf("same version: %+v", r)
	}
	if r, _ := Evaluate("1.2.0", rel, true, "", false); r.Available {
		t.Fatalf("older tag: %+v", r)
	}
	r, _ = Evaluate("1.2.0-3-gabc", Release{Tag: "v1.2.0"}, true, "", false)
	if r.Available || !r.Dev {
		t.Fatalf("dev: %+v", r)
	}
	r, _ = Evaluate("1.0.0", rel, true, "1.1.0", false)
	if r.Available || !r.Skipped || r.NotChecked {
		t.Fatalf("skipped auto: %+v", r)
	}
	r, _ = Evaluate("1.0.0", rel, true, "1.1.0", true)
	if !r.Available {
		t.Fatalf("skipped manual: %+v", r)
	}
	r, _ = Evaluate("1.0.0", rel, true, "1.0.5", false)
	if !r.Available || r.Skipped {
		t.Fatalf("other skipped version: %+v", r)
	}
	r, err = Evaluate("1.0.0", Release{}, false, "", true)
	if err != nil || !r.NoReleases || r.Available || r.Current != "1.0.0" {
		t.Fatalf("no releases: %+v %v", r, err)
	}
	r, err = Evaluate("nightly", rel, true, "", true)
	if err != nil || r.Available || !r.Dev || r.Latest != "1.1.0" || r.Current != "nightly" {
		t.Fatalf("unparsable current: %+v %v", r, err)
	}
	_, err = Evaluate("1.0.0", Release{Tag: "banana"}, true, "", false)
	if err == nil || err.Error() != `the latest release has an unexpected version "banana"` {
		t.Fatal(err)
	}
	r, err = Evaluate("dev", rel, true, "", true)
	if err != nil || r.Available || !r.Dev || r.Latest != "1.1.0" {
		t.Fatalf("dev manual: %+v %v", r, err)
	}
}

func TestShouldAutoCheck(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	p := func(mode string, ago time.Duration) settings.UpdatePrefs {
		last := int64(0)
		if ago > 0 {
			last = now.Add(-ago).Unix()
		}
		return settings.UpdatePrefs{Mode: mode, LastCheck: last}
	}
	cases := []struct {
		name string
		p    settings.UpdatePrefs
		cur  string
		want bool
	}{
		{"ask", p("ask", 48*time.Hour), "1.0.0", false},
		{"off", p("off", 48*time.Hour), "1.0.0", false},
		{"unknown mode", p("bogus", 48*time.Hour), "1.0.0", false},
		{"on 25h", p("on", 25*time.Hour), "1.0.0", true},
		{"on 1h", p("on", time.Hour), "1.0.0", false},
		{"on never", p("on", 0), "1.0.0", true},
		{"on future last check", settings.UpdatePrefs{Mode: "on", LastCheck: now.Add(48 * time.Hour).Unix()}, "1.0.0", true},
		{"on dev", p("on", 25*time.Hour), "1.0.0-3-gabc", false},
		{"on dev word", p("on", 25*time.Hour), "dev", false},
		{"on unparsable current", p("on", 25*time.Hour), "weird", false},
	}
	for _, c := range cases {
		if got := ShouldAutoCheck(c.p, now, c.cur); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestGate(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	on := settings.UpdatePrefs{Mode: "on", LastCheck: now.Add(-48 * time.Hour).Unix()}

	var g Gate
	done, res, ok := g.Enter(settings.UpdatePrefs{Mode: "ask"}, now, "1.0.0", false)
	if ok || !res.NotChecked || res.Current != "1.0.0" {
		t.Fatalf("ask: %+v %v", res, ok)
	}
	done()

	done, _, ok = g.Enter(on, now, "1.0.0", false)
	if !ok {
		t.Fatal("first automatic check must proceed")
	}
	if _, res, ok2 := g.Enter(on, now, "1.0.0", false); ok2 || !res.NotChecked {
		t.Fatalf("second automatic check while one runs: %+v %v", res, ok2)
	}
	done()
	done() // idempotent
	done2, _, ok := g.Enter(on, now, "1.0.0", false)
	if !ok {
		t.Fatal("must proceed after the first finished")
	}
	done2()

	// A manual check always proceeds, even while another runs, and blocks automatic ones.
	done, _, _ = g.Enter(on, now, "1.0.0", false)
	d2, _, ok := g.Enter(settings.UpdatePrefs{Mode: "ask"}, now, "dev", true)
	if !ok {
		t.Fatal("manual must proceed")
	}
	done()
	if _, _, ok := g.Enter(on, now, "1.0.0", false); ok {
		t.Fatal("automatic must wait for the manual check")
	}
	d2()
}

func TestGateSingleFlightConcurrent(t *testing.T) {
	now := time.Now()
	on := settings.UpdatePrefs{Mode: "on"}
	var g Gate
	var n atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if done, _, ok := g.Enter(on, now, "1.0.0", false); ok {
				n.Add(1)
				time.Sleep(50 * time.Millisecond)
				done()
			}
		}()
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatalf("%d requests started", n.Load())
	}
}

func TestLatestMalformedJSON(t *testing.T) {
	if _, _, err := Latest(context.Background(), client(t), serve(t, `<html>nope`, 200, nil)); err == nil {
		t.Fatal("malformed JSON must be an error")
	}
}

func TestLatestForbiddenAndRateLimited(t *testing.T) {
	for _, st := range []int{403, 429} {
		rel, found, err := Latest(context.Background(), client(t), serve(t, `{"message":"API rate limit exceeded"}`, st, nil))
		if err == nil || found || rel != (Release{}) {
			t.Errorf("status %d: %+v %v %v", st, rel, found, err)
		}
	}
}

func TestLatestSameHostRedirectFollowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
			return
		}
		_, _ = w.Write([]byte(releaseJSON))
	}))
	t.Cleanup(srv.Close)
	rel, found, err := Latest(context.Background(), client(t), srv.URL+"/old")
	if err != nil || !found || rel.Tag != "v1.4.0" {
		t.Fatal(rel, found, err)
	}
}
