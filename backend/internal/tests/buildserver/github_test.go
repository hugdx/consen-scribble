package buildservertests

import (
	. "consen-scribble/internal/buildserver"
	"consen-scribble/internal/netclient"

	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

type ghFake struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []string // escaped path + "?" + raw query
	hdr  []http.Header
	runs string
	stat string
}

func newGHFake(t *testing.T) *ghFake {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
		t.Setenv(k, "")
	}
	f := &ghFake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, r.URL.EscapedPath()+"?"+r.URL.RawQuery)
		f.hdr = append(f.hdr, r.Header.Clone())
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.EscapedPath() {
		case "/repos/o/r/actions/runs":
			w.Write([]byte(f.runs))
		case "/repos/o/r/commits/abc123/status":
			w.Write([]byte(f.stat))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *ghFake) provider(t *testing.T, auth netclient.Auth) Provider {
	t.Helper()
	c, err := netclient.New(netclient.Config{UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return NewGitHubActions(c, f.srv.URL, "o", "r", auth)
}

func TestActionsRecentMapping(t *testing.T) {
	f := newGHFake(t)
	f.runs = `{"workflow_runs":[
	 {"id":1,"name":"w1","head_sha":"AAA","status":"in_progress","conclusion":null,"html_url":"https://gh/1","run_started_at":"2026-01-02T03:04:05Z","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-02T03:05:00Z"},
	 {"id":2,"name":"w2","head_sha":"aaa","status":"queued"},
	 {"id":3,"name":"w3","head_sha":"aaa","status":"waiting"},
	 {"id":4,"name":"w4","head_sha":"aaa","status":"requested"},
	 {"id":5,"name":"w5","head_sha":"aaa","status":"pending"},
	 {"id":6,"name":"w6","head_sha":"aaa","status":"completed","conclusion":"success"},
	 {"id":7,"name":"w7","head_sha":"aaa","status":"completed","conclusion":"neutral"},
	 {"id":8,"name":"w8","head_sha":"aaa","status":"completed","conclusion":"failure"},
	 {"id":9,"name":"w9","head_sha":"aaa","status":"completed","conclusion":"timed_out"},
	 {"id":10,"name":"w10","head_sha":"aaa","status":"completed","conclusion":"startup_failure"},
	 {"id":11,"name":"w11","head_sha":"aaa","status":"completed","conclusion":"action_required"},
	 {"id":12,"name":"w12","head_sha":"aaa","status":"completed","conclusion":"cancelled"},
	 {"id":13,"name":"w13","head_sha":"aaa","status":"completed","conclusion":"skipped"},
	 {"id":14,"name":"w14","head_sha":"aaa","status":"completed","conclusion":"stale"},
	 {"id":15,"name":"w15","head_sha":"aaa","status":"completed","conclusion":"something_new"}
	]}`
	tok := netclient.BearerAuth(f.srv.URL, "s3cret-token")
	bs, err := f.provider(t, tok).Recent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []State{Running, Pending, Pending, Pending, Pending, Success, Success, Failure, Failure, Failure, Failure,
		Cancelled, Skipped, Skipped, Unknown}
	if len(bs) != len(want) {
		t.Fatalf("got %d builds", len(bs))
	}
	for i, w := range want {
		if bs[i].State != w {
			t.Errorf("run %d: got %s want %s", i+1, bs[i].State, w)
		}
	}
	if bs[0].Started != 1767323045 || bs[0].Hash != "aaa" || bs[0].URL != "https://gh/1" || bs[0].Name != "w1" || bs[0].ID != "run-1" {
		t.Errorf("run 1: %+v", bs[0])
	}
	if bs[0].Finished != 0 || bs[5].Finished != 0 { // updated_at absent -> 0
		t.Errorf("finished: %+v %+v", bs[0], bs[5])
	}
	if len(f.reqs) != 1 || f.reqs[0] != "/repos/o/r/actions/runs?per_page=100" {
		t.Fatalf("requests %v", f.reqs)
	}
	h := f.hdr[0]
	if h.Get("Authorization") != "Bearer s3cret-token" || h.Get("X-GitHub-Api-Version") != "2022-11-28" || !strings.Contains(h.Get("Accept"), "github") {
		t.Fatalf("headers %v", h)
	}
}

func TestActionsForCommitIncludesStatuses(t *testing.T) {
	f := newGHFake(t)
	f.runs = `{"workflow_runs":[{"id":1,"name":"CI","head_sha":"abc123","status":"completed","conclusion":"success","html_url":"https://gh/1"}]}`
	f.stat = `{"statuses":[
	  {"context":"ci/appveyor","state":"failure","description":"Build failed","target_url":"https://ci.appveyor.com/x"},
	  {"context":"ci/other","state":"error","target_url":"javascript:alert(1)"},
	  {"context":"ci/wait","state":"pending"}]}`
	bs, err := f.provider(t, netclient.Auth{}).ForCommit(context.Background(), "abc123")
	if err != nil {
		t.Fatal(err)
	}
	if len(bs) != 4 || bs[0].Name != "CI" || bs[0].State != Success {
		t.Fatalf("builds %+v", bs)
	}
	if bs[1].Name != "ci/appveyor" || bs[1].State != Failure || bs[1].Description != "Build failed" || bs[1].URL != "https://ci.appveyor.com/x" {
		t.Fatalf("status build %+v", bs[1])
	}
	if bs[2].State != Failure || bs[2].URL != "" || bs[3].State != Pending {
		t.Fatalf("status builds %+v %+v", bs[2], bs[3])
	}
	q, _ := url.ParseQuery(strings.SplitN(f.reqs[0], "?", 2)[1])
	if q.Get("head_sha") != "abc123" || f.reqs[1] != "/repos/o/r/commits/abc123/status?" {
		t.Fatalf("requests %v", f.reqs)
	}
}

func TestForCommitRejectsBadHash(t *testing.T) {
	f := newGHFake(t)
	if _, err := f.provider(t, netclient.Auth{}).ForCommit(context.Background(), "../x"); err == nil {
		t.Fatal("expected an error")
	}
	if len(f.reqs) != 0 {
		t.Fatalf("requests %v", f.reqs)
	}
}

func TestActionsEscapesAndValidatesRepo(t *testing.T) {
	f := newGHFake(t)
	c, _ := netclient.New(netclient.Config{UserAgent: "test"})
	if _, err := NewGitHubActions(c, f.srv.URL, "..", "r", netclient.Auth{}).Recent(context.Background()); err == nil {
		t.Fatal("expected an error for ..")
	}
	if len(f.reqs) != 0 {
		t.Fatalf("requests %v", f.reqs)
	}
}

func TestDropsNonHTTPURL(t *testing.T) {
	f := newGHFake(t)
	f.runs = `{"workflow_runs":[{"id":1,"name":"CI","head_sha":"abc","status":"completed","conclusion":"success","html_url":"javascript:x"}]}`
	bs, err := f.provider(t, netclient.Auth{}).Recent(context.Background())
	if err != nil || len(bs) != 1 || bs[0].URL != "" {
		t.Fatalf("%+v %v", bs, err)
	}
}
