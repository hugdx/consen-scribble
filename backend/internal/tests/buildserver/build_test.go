package buildservertests

import (
	. "consen-scribble/internal/buildserver"
	"consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"

	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAggregate(t *testing.T) {
	t.Run("success and failure", func(t *testing.T) {
		st := Aggregate([]Build{
			{Name: "A", Hash: "h", State: Success, URL: "https://a"},
			{Name: "B", Hash: "h", State: Failure, URL: "https://b"},
		})
		if st.State != Failure || st.Summary != "1 succeeded, 1 failed" || st.Count != 2 || st.URL != "" {
			t.Fatalf("got %+v", st)
		}
	})
	t.Run("running beats success", func(t *testing.T) {
		st := Aggregate([]Build{{Name: "A", Hash: "h", State: Running}, {Name: "B", Hash: "h", State: Success}})
		if st.State != Running || st.Summary != "1 succeeded, 1 running" {
			t.Fatalf("got %+v", st)
		}
	})
	t.Run("newest per name", func(t *testing.T) {
		st := Aggregate([]Build{
			{Name: "A", Hash: "h", State: Failure, Started: 10},
			{Name: "A", Hash: "h", State: Success, Started: 20},
		})
		if st.State != Success || st.Count != 1 {
			t.Fatalf("got %+v", st)
		}
		// list order does not matter, Started does
		st = Aggregate([]Build{
			{Name: "A", Hash: "h", State: Success, Started: 20},
			{Name: "A", Hash: "h", State: Failure, Started: 10},
		})
		if st.State != Success {
			t.Fatalf("got %+v", st)
		}
	})
	t.Run("url only for one build", func(t *testing.T) {
		one := Aggregate([]Build{{Name: "A", State: Success, URL: "https://a/1"}})
		if one.URL != "https://a/1" {
			t.Fatalf("got %+v", one)
		}
		two := Aggregate([]Build{{Name: "A", State: Success, URL: "https://a/1"}, {Name: "B", State: Success, URL: "https://a/2"}})
		if two.URL != "" {
			t.Fatalf("got %+v", two)
		}
	})
	t.Run("empty", func(t *testing.T) {
		if st := Aggregate(nil); st.State != Unknown || st.Count != 0 || st.Summary != "" {
			t.Fatalf("got %+v", st)
		}
	})
	t.Run("summary order is fixed", func(t *testing.T) {
		var bs []Build
		for i, s := range []State{Unknown, Skipped, Cancelled, Pending, Running, Failure, Success} {
			bs = append(bs, Build{Name: fmt.Sprint(i), State: s})
		}
		want := "1 succeeded, 1 failed, 1 running, 1 pending, 1 cancelled, 1 skipped, 1 unknown"
		if got := Aggregate(bs).Summary; got != want {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("precedence", func(t *testing.T) {
		order := []State{Failure, Running, Pending, Cancelled, Success, Skipped, Unknown}
		for i := 0; i+1 < len(order); i++ {
			st := Aggregate([]Build{{Name: "x", State: order[i+1]}, {Name: "y", State: order[i]}})
			if st.State != order[i] {
				t.Errorf("%s vs %s gave %s", order[i], order[i+1], st.State)
			}
		}
	})
}

func TestStatusesFrom(t *testing.T) {
	got := StatusesFrom([]Build{
		{Name: "A", Hash: "h1", State: Success}, {Name: "A", Hash: "h2", State: Failure},
	}, []string{"h1", "h3"})
	if len(got) != 1 || got["h1"].State != Success {
		t.Fatalf("got %+v", got)
	}
	if m := StatusesFrom(nil, nil); m == nil {
		t.Fatal("nil map")
	}
}

func TestResolve(t *testing.T) {
	gh := &hosting.Repo{Kind: hosting.GitHub, Owner: "octo", Name: "hello", APIURL: "https://api.github.com"}
	gl := &hosting.Repo{Kind: hosting.GitLab, Owner: "group/sub", Name: "project", APIURL: "https://gitlab.com/api/v4"}
	az := &hosting.Repo{Kind: hosting.Azure, Owner: "org", Project: "proj", Name: "repo", APIURL: "https://dev.azure.com/org"}
	bb := &hosting.Repo{Kind: hosting.Bitbucket, Owner: "o", Name: "r"}

	s, err := Resolve(settings.BuildServerConfig{}, gh)
	want := Spec{Type: "github-actions", APIURL: "https://api.github.com", Owner: "octo", Repo: "hello",
		AuthKind: "github", AuthOrigin: "https://api.github.com", Label: "GitHub Actions (octo/hello)"}
	if err != nil || !reflect.DeepEqual(s, want) {
		t.Fatalf("github: %+v %v", s, err)
	}
	s, err = Resolve(settings.BuildServerConfig{}, gl)
	if err != nil || s.Type != "gitlab" || s.Project != "group/sub/project" || s.AuthKind != "gitlab" || s.AuthOrigin != "https://gitlab.com" {
		t.Fatalf("gitlab: %+v %v", s, err)
	}
	s, err = Resolve(settings.BuildServerConfig{}, az)
	if err != nil || s.Type != "azure" || s.APIURL != "https://dev.azure.com/org" || s.Project != "proj" {
		t.Fatalf("azure: %+v %v", s, err)
	}
	for _, r := range []*hosting.Repo{bb, nil} {
		if s, err = Resolve(settings.BuildServerConfig{}, r); err != nil || s.Type != "none" {
			t.Fatalf("none: %+v %v", s, err)
		}
	}
	if _, err = Resolve(settings.BuildServerConfig{Type: "github-actions"}, gl); err == nil || err.Error() != "GitHub Actions needs a GitHub remote" {
		t.Fatalf("got %v", err)
	}
	s, err = Resolve(settings.BuildServerConfig{Type: "jenkins", URL: "https://ci/", Job: "a/b"}, nil)
	if err != nil || s.APIURL != "https://ci" || s.Job != "a/b" || s.AuthKind != "jenkins" || s.AuthOrigin != "https://ci" {
		t.Fatalf("jenkins: %+v %v", s, err)
	}
	s, err = Resolve(settings.BuildServerConfig{Type: "azure", Definitions: "12, 15"}, az)
	if err != nil || !reflect.DeepEqual(s.Definitions, []int{12, 15}) {
		t.Fatalf("defs: %+v %v", s, err)
	}
	if s, err = Resolve(settings.BuildServerConfig{Type: "none"}, gh); err != nil || s.Type != "none" {
		t.Fatalf("explicit none: %+v %v", s, err)
	}
	a, _ := Resolve(settings.BuildServerConfig{}, gh)
	b, _ := Resolve(settings.BuildServerConfig{Type: "github-actions"}, &hosting.Repo{Kind: hosting.GitHub, Owner: "octo", Name: "other", APIURL: "https://api.github.com"})
	if a.Key() == b.Key() {
		t.Fatal("keys of different repositories must differ")
	}
}

// fakeProvider counts calls; the clock is shared with the service.
type fakeProvider struct {
	mu     sync.Mutex
	recent int
	builds []Build
	err    error
	gate   chan struct{} // when set, Recent waits on it
}

func (f *fakeProvider) Label() string { return "fake" }
func (f *fakeProvider) Recent(ctx context.Context) ([]Build, error) {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recent++
	return f.builds, f.err
}
func (f *fakeProvider) ForCommit(ctx context.Context, hash string) ([]Build, error) { return nil, nil }
func (f *fakeProvider) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.recent
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newSvc() (*Service, *clock) {
	c := &clock{t: time.Unix(1_700_000_000, 0)}
	s := NewService()
	s.Now = c.now
	return s, c
}

func TestServiceCaching(t *testing.T) {
	ctx := context.Background()
	hs := []string{"h1"}
	p := &fakeProvider{builds: []Build{{Name: "A", Hash: "h1", State: Success}}}

	s, c := newSvc()
	pg, err := s.Statuses(ctx, "k", p, hs, false)
	if err != nil || p.calls() != 1 || pg.Statuses["h1"].State != Success || pg.Fetched != c.t.Unix() {
		t.Fatalf("first: %+v %v calls=%d", pg, err, p.calls())
	}
	c.add(30 * time.Second)
	s.Statuses(ctx, "k", p, hs, false)
	if p.calls() != 1 {
		t.Fatalf("30 s: calls=%d", p.calls())
	}
	c.add(31 * time.Second)
	s.Statuses(ctx, "k", p, hs, false)
	if p.calls() != 2 {
		t.Fatalf("61 s: calls=%d", p.calls())
	}

	t.Run("force", func(t *testing.T) {
		s, c := newSvc()
		p := &fakeProvider{}
		s.Statuses(ctx, "k", p, hs, false)
		c.add(5 * time.Second)
		s.Statuses(ctx, "k", p, hs, true)
		if p.calls() != 1 {
			t.Fatalf("forced at 5 s: calls=%d", p.calls())
		}
		c.add(6 * time.Second)
		s.Statuses(ctx, "k", p, hs, true)
		if p.calls() != 2 {
			t.Fatalf("forced at 11 s: calls=%d", p.calls())
		}
	})

	t.Run("error cached", func(t *testing.T) {
		s, c := newSvc()
		boom := errors.New("boom")
		p := &fakeProvider{err: boom}
		_, err1 := s.Statuses(ctx, "k", p, hs, false)
		c.add(20 * time.Second)
		pg, err2 := s.Statuses(ctx, "k", p, hs, false)
		if !errors.Is(err1, boom) || !errors.Is(err2, boom) || p.calls() != 1 || pg.Statuses == nil {
			t.Fatalf("errs %v %v calls=%d", err1, err2, p.calls())
		}
		c.add(41 * time.Second)
		s.Statuses(ctx, "k", p, hs, false)
		if p.calls() != 2 {
			t.Fatalf("after TTL calls=%d", p.calls())
		}
	})

	t.Run("evicts oldest of nine", func(t *testing.T) {
		s, c := newSvc()
		p := &fakeProvider{}
		for i := 0; i < 9; i++ {
			s.Statuses(ctx, fmt.Sprint("k", i), p, hs, false)
			c.add(time.Second)
		}
		if p.calls() != 9 {
			t.Fatalf("calls=%d", p.calls())
		}
		s.Statuses(ctx, "k8", p, hs, false) // still cached
		s.Statuses(ctx, "k1", p, hs, false) // still cached
		if p.calls() != 9 {
			t.Fatalf("recent keys refetched, calls=%d", p.calls())
		}
		s.Statuses(ctx, "k0", p, hs, false) // evicted
		if p.calls() != 10 {
			t.Fatalf("k0 should refetch, calls=%d", p.calls())
		}
	})

	t.Run("concurrent callers share one fetch", func(t *testing.T) {
		s, _ := newSvc()
		p := &fakeProvider{gate: make(chan struct{})}
		var wg sync.WaitGroup
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); s.Statuses(ctx, "k", p, hs, false) }()
		}
		time.Sleep(50 * time.Millisecond)
		close(p.gate)
		wg.Wait()
		if p.calls() != 1 {
			t.Fatalf("calls=%d", p.calls())
		}
	})

	t.Run("cancelled lookup is not cached", func(t *testing.T) {
		s, _ := newSvc()
		p := &fakeProvider{gate: make(chan struct{})}
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := s.Statuses(cctx, "k", p, hs, false); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
		close(p.gate)
		if _, err := s.Statuses(ctx, "k", p, hs, false); err != nil || p.calls() != 1 {
			t.Fatalf("retry: %v calls=%d", err, p.calls())
		}
	})
}

func TestServiceRunningFlag(t *testing.T) {
	ctx := context.Background()
	s, _ := newSvc()
	p := &fakeProvider{builds: []Build{
		{Name: "A", Hash: "h1", State: Success},
		{Name: "B", Hash: "h2", State: Running},
	}}
	if pg, _ := s.Statuses(ctx, "k", p, []string{"h1", "h2"}, false); !pg.Running {
		t.Fatal("running build on a requested hash should set Running")
	}
	if pg, _ := s.Statuses(ctx, "k", p, []string{"h1"}, false); pg.Running {
		t.Fatal("running build on an unrequested hash must not set Running")
	}
	p2 := &fakeProvider{builds: []Build{{Name: "A", Hash: "h1", State: Pending}}}
	if pg, _ := s.Statuses(ctx, "k2", p2, []string{"h1"}, false); !pg.Running {
		t.Fatal("pending counts as running")
	}
}

func TestGateDisabledBuildsNothing(t *testing.T) {
	ctx := context.Background()
	s, _ := newSvc()
	p := &fakeProvider{}
	resolves, builds := 0, 0
	run := func(enabled bool, spec Spec) (StatusPage, error) {
		return Gate(ctx, s, enabled,
			func() (Spec, error) { resolves++; return spec, nil },
			func(Spec) (Provider, error) { builds++; return p, nil },
			[]string{"h"}, false)
	}
	pg, err := run(false, Spec{Type: "github-actions"})
	if err != nil || pg.Statuses == nil || len(pg.Statuses) != 0 || resolves != 0 || builds != 0 || p.calls() != 0 {
		t.Fatalf("disabled: %+v %v r=%d b=%d c=%d", pg, err, resolves, builds, p.calls())
	}
	pg, err = run(true, Spec{Type: "none"})
	if err != nil || pg.Statuses == nil || resolves != 1 || builds != 0 || p.calls() != 0 {
		t.Fatalf("none: %+v %v r=%d b=%d c=%d", pg, err, resolves, builds, p.calls())
	}
	pg, err = run(true, Spec{Type: "github-actions", Owner: "o", Repo: "r"})
	if err != nil || resolves != 2 || builds != 1 || p.calls() != 1 {
		t.Fatalf("enabled: %+v %v r=%d b=%d c=%d", pg, err, resolves, builds, p.calls())
	}
}

func TestReportGate(t *testing.T) {
	ctx := context.Background()
	resolves, builds := 0, 0
	p := &reportProvider{}
	run := func(enabled bool, spec Spec, hash string) ([]Build, error) {
		return Report(ctx, enabled,
			func() (Spec, error) { resolves++; return spec, nil },
			func(Spec) (Provider, error) { builds++; return p, nil }, hash)
	}
	bs, err := run(false, Spec{Type: "jenkins"}, "abcdef1")
	if err != nil || bs == nil || len(bs) != 0 || resolves != 0 || builds != 0 || p.n != 0 {
		t.Fatalf("disabled: %v %v r=%d b=%d c=%d", bs, err, resolves, builds, p.n)
	}
	bs, err = run(true, Spec{Type: "none"}, "abcdef1")
	if err != nil || bs == nil || len(bs) != 0 || resolves != 1 || builds != 0 || p.n != 0 {
		t.Fatalf("none: %v %v r=%d b=%d c=%d", bs, err, resolves, builds, p.n)
	}
	bs, err = run(true, Spec{Type: "jenkins"}, "not-a-hash")
	if err == nil || resolves != 1 || builds != 0 {
		t.Fatalf("bad hash must fail before anything runs: %v r=%d b=%d", err, resolves, builds)
	}
	bs, err = run(true, Spec{Type: "jenkins"}, "abcdef1")
	if err != nil || len(bs) != 1 || resolves != 2 || builds != 1 || p.n != 1 || p.hash != "abcdef1" {
		t.Fatalf("enabled: %v %v r=%d b=%d c=%d", bs, err, resolves, builds, p.n)
	}
}

type reportProvider struct {
	n    int
	hash string
}

func (r *reportProvider) Label() string                           { return "r" }
func (r *reportProvider) Recent(context.Context) ([]Build, error) { return nil, nil }
func (r *reportProvider) ForCommit(_ context.Context, h string) ([]Build, error) {
	r.n++
	r.hash = h
	return []Build{{ID: "x"}}, nil
}

func TestCheckHashes(t *testing.T) {
	if err := CheckHashes([]string{"abcdef1", strings.Repeat("a", 64)}); err != nil {
		t.Fatal(err)
	}
	if err := CheckHashes(nil); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"abcdef", "ABCDEF1", "abcdef1/../x", "", strings.Repeat("a", 65), "ghijklm"} {
		if err := CheckHashes([]string{"abcdef1", bad}); err == nil || err.Error() != "invalid commit hash" {
			t.Errorf("%q: %v", bad, err)
		}
	}
	many := make([]string, 201)
	for i := range many {
		many[i] = "abcdef1"
	}
	if CheckHashes(many) == nil || CheckHashes(many[:200]) != nil {
		t.Fatal("cap is 200")
	}
}

func TestPickBuildRemote(t *testing.T) {
	gh := hosting.HostedRemote{Remote: "origin", Repo: hosting.Repo{Kind: hosting.GitHub, Owner: "o", Name: "r"}}
	gl := hosting.HostedRemote{Remote: "up", Repo: hosting.Repo{Kind: hosting.GitLab, Owner: "g", Name: "p"}}
	list := []hosting.HostedRemote{gh, gl}
	r, err := PickBuildRemote(list, "up", "origin")
	if err != nil || r == nil || r.Kind != hosting.GitLab {
		t.Fatalf("configured: %+v %v", r, err)
	}
	r, err = PickBuildRemote(list, "", "up")
	if err != nil || r == nil || r.Kind != hosting.GitLab {
		t.Fatalf("default: %+v %v", r, err)
	}
	r, err = PickBuildRemote(nil, "", "origin")
	if err != nil || r != nil {
		t.Fatalf("none hosted: %+v %v", r, err)
	}
	r, err = PickBuildRemote(list, "gone", "origin")
	if r != nil || err == nil || !strings.Contains(err.Error(), `"gone"`) {
		t.Fatalf("missing configured remote: %+v %v", r, err)
	}
	r, err = PickBuildRemote([]hosting.HostedRemote{gh}, "fork", "origin")
	if r != nil || err == nil {
		t.Fatalf("non-hosted configured remote must not fall back to the default: %+v %v", r, err)
	}
}

// A Reset between building the provider and the lookup must not let that
// lookup's (stale-credential) answer into the cache.
func TestGateResetWindow(t *testing.T) {
	ctx := context.Background()
	s, _ := newSvc()
	p := &fakeProvider{}
	_, err := Gate(ctx, s, true,
		func() (Spec, error) { return Spec{Type: "github-actions", Owner: "o", Repo: "r"}, nil },
		func(Spec) (Provider, error) { s.Reset(); return p, nil }, []string{"h"}, false)
	if err != nil || p.calls() != 1 {
		t.Fatalf("first: %v calls=%d", err, p.calls())
	}
	if _, err := Gate(ctx, s, true,
		func() (Spec, error) { return Spec{Type: "github-actions", Owner: "o", Repo: "r"}, nil },
		func(Spec) (Provider, error) { return p, nil }, []string{"h"}, false); err != nil || p.calls() != 2 {
		t.Fatalf("second call must fetch again: %v calls=%d", err, p.calls())
	}
}
