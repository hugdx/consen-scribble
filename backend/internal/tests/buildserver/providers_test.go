package buildservertests

import (
	. "consen-scribble/internal/buildserver"
	"consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"

	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

type provReq struct {
	path  string // escaped
	query url.Values
	hdr   http.Header
}

type provFake struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []provReq
	path string // the escaped path that answers
	body string
}

func newProvFake(t *testing.T, path, body string) *provFake {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
		t.Setenv(k, "")
	}
	f := &provFake{path: path, body: body}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, provReq{r.URL.EscapedPath(), r.URL.Query(), r.Header.Clone()})
		f.mu.Unlock()
		if r.URL.EscapedPath() != f.path {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(f.body))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func testClient(t *testing.T) *netclient.Client {
	t.Helper()
	c, err := netclient.New(netclient.Config{UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *provFake) last(t *testing.T) provReq {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reqs) == 0 {
		t.Fatal("no request reached the server")
	}
	return f.reqs[len(f.reqs)-1]
}

func (f *provFake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

func TestGitLabPipelines(t *testing.T) {
	f := newProvFake(t, "/api/v4/projects/group%2Fsub%2Fproject/pipelines", `[
	 {"id":5,"sha":"AAAAAAA","ref":"main","status":"running","web_url":"https://gl/p/5","created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-02T03:05:00Z"},
	 {"id":6,"sha":"aaaaaaa","ref":"main","status":"created"},
	 {"id":7,"sha":"aaaaaaa","ref":"main","status":"waiting_for_resource"},
	 {"id":8,"sha":"aaaaaaa","ref":"main","status":"preparing"},
	 {"id":9,"sha":"aaaaaaa","ref":"main","status":"pending"},
	 {"id":10,"sha":"aaaaaaa","ref":"main","status":"scheduled"},
	 {"id":11,"sha":"aaaaaaa","ref":"main","status":"manual"},
	 {"id":12,"sha":"aaaaaaa","ref":"main","status":"success","web_url":"javascript:alert(1)","created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-02T03:09:05Z"},
	 {"id":13,"sha":"aaaaaaa","ref":"main","status":"failed"},
	 {"id":14,"sha":"aaaaaaa","ref":"main","status":"canceled"},
	 {"id":15,"sha":"aaaaaaa","ref":"main","status":"skipped"},
	 {"id":16,"sha":"aaaaaaa","ref":"main","status":"brand_new"},
	 {"id":17,"sha":"../../x","ref":"main","status":"success"}
	]`)
	p := NewGitLab(testClient(t), f.srv.URL+"/api/v4", "group/sub/project", netclient.HeaderAuth(f.srv.URL, "PRIVATE-TOKEN", "t"))
	if p.Label() != "GitLab CI (group/sub/project)" {
		t.Fatalf("label %q", p.Label())
	}
	bs, err := p.Recent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []State{Running, Pending, Pending, Pending, Pending, Pending, Pending, Success, Failure, Cancelled, Skipped, Unknown}
	if len(bs) != len(want) {
		t.Fatalf("got %d builds (a bad hash must be dropped): %+v", len(bs), bs)
	}
	for i, w := range want {
		if bs[i].State != w {
			t.Errorf("pipeline %d: got %s want %s", i+5, bs[i].State, w)
		}
	}
	b := bs[0]
	if b.Name != "Pipeline #5 (main)" || b.Hash != "aaaaaaa" || b.URL != "https://gl/p/5" || b.Started != 1767323045 || b.ID != "pipeline-5" {
		t.Fatalf("pipeline 5: %+v", b)
	}
	if bs[7].URL != "" || bs[7].Finished != 1767323345 || b.Finished != 0 {
		t.Fatalf("url / finished: %+v %+v", bs[7], b)
	}
	r := f.last(t)
	q := r.query
	if q.Get("per_page") != "100" || q.Get("order_by") != "id" || q.Get("sort") != "desc" || q.Has("sha") {
		t.Fatalf("query %v", q)
	}
	if r.hdr.Get("PRIVATE-TOKEN") != "t" {
		t.Fatalf("headers %v", r.hdr)
	}

	if _, err := p.ForCommit(context.Background(), "abcdef1"); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).query.Get("sha"); got != "abcdef1" {
		t.Fatalf("sha %q", got)
	}
	n := f.count()
	if _, err := p.ForCommit(context.Background(), "../x"); err == nil || f.count() != n {
		t.Fatalf("a bad hash must fail without a request: %v", err)
	}
}

func TestAzureBuilds(t *testing.T) {
	f := newProvFake(t, "/org/my%20proj/_apis/build/builds", `{"value":[
	 {"id":1,"buildNumber":"20260102.1","status":"inProgress","sourceVersion":"ABCDEF1","queueTime":"2026-01-02T03:00:00.5Z","startTime":"2026-01-02T03:04:05.25Z","definition":{"name":"CI"},"_links":{"web":{"href":"https://dev/b/1"}}},
	 {"id":2,"buildNumber":"2","status":"cancelling","sourceVersion":"abcdef1","definition":{"name":"CI"}},
	 {"id":3,"buildNumber":"3","status":"notStarted","sourceVersion":"abcdef1","queueTime":"2026-01-02T03:00:00Z","definition":{"name":"CI"}},
	 {"id":4,"buildNumber":"4","status":"postponed","sourceVersion":"abcdef1","definition":{"name":"CI"}},
	 {"id":5,"buildNumber":"5","status":"completed","result":"succeeded","sourceVersion":"abcdef1","definition":{"name":"CI"},"finishTime":"2026-01-02T03:09:05Z","_links":{"web":{"href":"javascript:alert(1)"}}},
	 {"id":6,"buildNumber":"6","status":"completed","result":"partiallySucceeded","sourceVersion":"abcdef1","definition":{"name":"CI"}},
	 {"id":7,"buildNumber":"7","status":"completed","result":"failed","sourceVersion":"abcdef1","definition":{"name":"CI"}},
	 {"id":8,"buildNumber":"8","status":"completed","result":"canceled","sourceVersion":"abcdef1","definition":{"name":"CI"}},
	 {"id":9,"buildNumber":"9","status":"completed","result":"novel","sourceVersion":"abcdef1","definition":{"name":"CI"}},
	 {"id":10,"buildNumber":"10","status":"completed","result":"succeeded","sourceVersion":"zz/..","definition":{"name":"CI"}}
	]}`)
	auth := netclient.BasicAuth(f.srv.URL, "", "pat")
	p := NewAzure(testClient(t), f.srv.URL+"/org", "my proj", []int{12, 15}, auth)
	if p.Label() != "Azure Pipelines (my proj)" {
		t.Fatalf("label %q", p.Label())
	}
	bs, err := p.Recent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []State{Running, Running, Pending, Pending, Success, Failure, Failure, Cancelled, Unknown}
	if len(bs) != len(want) {
		t.Fatalf("got %d builds (a bad hash must be dropped): %+v", len(bs), bs)
	}
	for i, w := range want {
		if bs[i].State != w {
			t.Errorf("build %d: got %s want %s", i+1, bs[i].State, w)
		}
	}
	b := bs[0]
	if b.Name != "CI 20260102.1" || b.Hash != "abcdef1" || b.URL != "https://dev/b/1" || b.Started != 1767323045 || b.ID != "build-1" {
		t.Fatalf("build 1: %+v", b)
	}
	if bs[2].Started != 1767322800 || bs[4].URL != "" || bs[4].Finished != 1767323345 {
		t.Fatalf("times / url: %+v %+v", bs[2], bs[4])
	}
	r := f.last(t)
	q := r.query
	if q.Get("api-version") != "7.1" || q.Get("$top") != "100" || q.Get("queryOrder") != "queueTimeDescending" || q.Get("definitions") != "12,15" {
		t.Fatalf("query %v", q)
	}
	if r.hdr.Get("Authorization") != "Basic OnBhdA==" { // base64(":pat")
		t.Fatalf("headers %v", r.hdr)
	}

	n := f.count()
	got, err := p.ForCommit(context.Background(), "ABCDEF1")
	if err != nil {
		t.Fatal(err)
	}
	if f.count() != n+1 {
		t.Fatal("ForCommit must issue a fresh request")
	}
	if len(got) != len(bs) {
		t.Fatalf("ForCommit kept %d of %d", len(got), len(bs))
	}
	got, err = p.ForCommit(context.Background(), "1234567")
	if err != nil || len(got) != 0 {
		t.Fatalf("other commit: %v %v", got, err)
	}
	n = f.count()
	if _, err := p.ForCommit(context.Background(), "../x"); err == nil || f.count() != n {
		t.Fatalf("a bad hash must fail without a request: %v", err)
	}
}

func TestAzureNoDefinitions(t *testing.T) {
	f := newProvFake(t, "/org/p/_apis/build/builds", `{"value":[]}`)
	p := NewAzure(testClient(t), f.srv.URL+"/org", "p", nil, netclient.Auth{})
	if _, err := p.Recent(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.last(t).query.Has("definitions") {
		t.Fatalf("query %v", f.last(t).query)
	}
}

func TestJenkinsBuilds(t *testing.T) {
	f := newProvFake(t, "/job/folder/job/my%20job/api/json", `{"builds":[
	 {"number":9,"url":"https://j/9/","result":null,"inProgress":true,"timestamp":1767323045123,"duration":0,"displayName":"#9","actions":[{},{"lastBuiltRevision":{"SHA1":"ABCDEF1"}}]},
	 {"number":8,"url":"https://j/8/","result":"SUCCESS","inProgress":false,"timestamp":1767323045000,"duration":60000,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]},
	 {"number":7,"url":"javascript:alert(1)","result":"FAILURE","timestamp":1,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]},
	 {"number":6,"url":"https://j/6/","result":"UNSTABLE","timestamp":1,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]},
	 {"number":5,"url":"https://j/5/","result":"ABORTED","timestamp":1,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]},
	 {"number":4,"url":"https://j/4/","result":"NOT_BUILT","timestamp":1,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]},
	 {"number":3,"url":"https://j/3/","result":"FAILURE","timestamp":1,"actions":[{"_class":"x"}]},
	 {"number":2,"url":"https://j/2/","result":"FAILURE","timestamp":1,"actions":[{"lastBuiltRevision":{"SHA1":"not a hash"}}]},
	 {"number":1,"url":"https://j/1/","result":"WEIRD","timestamp":1,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]}
	]}`)
	auth := netclient.BasicAuth(f.srv.URL, "user", "tok")
	p := NewJenkins(testClient(t), f.srv.URL, "folder/my job", auth)
	if p.Label() != "Jenkins (folder/my job)" {
		t.Fatalf("label %q", p.Label())
	}
	bs, err := p.Recent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []State{Running, Success, Failure, Failure, Cancelled, Skipped, Unknown}
	if len(bs) != len(want) {
		t.Fatalf("got %d builds (no revision / bad hash dropped): %+v", len(bs), bs)
	}
	for i, w := range want {
		if bs[i].State != w {
			t.Errorf("build %d: got %s want %s", i, bs[i].State, w)
		}
	}
	if bs[0].Hash != "abcdef1" || bs[0].URL != "https://j/9/" || bs[0].Started != 1767323045 || bs[0].Name != "folder/my job" || bs[0].ID != "build-9" {
		t.Fatalf("build 9: %+v", bs[0])
	}
	if bs[1].Finished != 1767323105 || bs[0].Finished != 0 {
		t.Fatalf("finished: %+v %+v", bs[1], bs[0])
	}
	if bs[2].URL != "" || bs[3].Description != "Unstable" {
		t.Fatalf("url / unstable: %+v %+v", bs[2], bs[3])
	}
	r := f.last(t)
	tree := r.query.Get("tree")
	if tree != "builds[number,url,result,inProgress,building,timestamp,duration,displayName,actions[lastBuiltRevision[SHA1]]]{0,100}" {
		t.Fatalf("tree %q", tree)
	}
	if r.hdr.Get("Authorization") != "Basic dXNlcjp0b2s=" { // user:tok
		t.Fatalf("headers %v", r.hdr)
	}

	n := f.count()
	got, err := p.ForCommit(context.Background(), "ABCDEF1")
	if err != nil || len(got) != len(bs) || f.count() != n+1 {
		t.Fatalf("ForCommit: %d builds, %v", len(got), err)
	}
	if got, _ = p.ForCommit(context.Background(), "1234567"); len(got) != 0 {
		t.Fatalf("other commit: %v", got)
	}
	n = f.count()
	if _, err := p.ForCommit(context.Background(), "../x"); err == nil || f.count() != n {
		t.Fatalf("a bad hash must fail without a request: %v", err)
	}
}

func TestJenkinsJobPath(t *testing.T) {
	for in, want := range map[string]string{
		"a/b": "/job/a/job/b", "a b": "/job/a%20b", "": "", "a": "/job/a", "a//b/": "/job/a/job/b",
	} {
		if got := JenkinsJobPath(in); got != want {
			t.Errorf("JenkinsJobPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewDispatch(t *testing.T) {
	c := testClient(t)
	for _, tc := range []struct {
		spec  Spec
		label string
	}{
		{Spec{Type: "gitlab", APIURL: "https://gl.example/api/v4", Project: "group/project"}, "GitLab CI (group/project)"},
		{Spec{Type: "azure", APIURL: "https://dev.azure.com/org", Project: "proj"}, "Azure Pipelines (proj)"},
		{Spec{Type: "jenkins", APIURL: "https://ci.example", Job: "a/b"}, "Jenkins (a/b)"},
	} {
		p, err := New(tc.spec, c, netclient.Auth{})
		if err != nil || p.Label() != tc.label {
			t.Errorf("%s: %v %v", tc.spec.Type, p, err)
		}
	}
	if _, err := New(Spec{Type: "x"}, c, netclient.Auth{}); err == nil {
		t.Fatal("expected an error for an unknown type")
	}
}

func TestDisabledSpecNoProvider(t *testing.T) {
	_, err := New(Spec{Type: "none"}, testClient(t), netclient.Auth{})
	if err == nil || err.Error() != "build status is off for this repository" {
		t.Fatalf("got %v", err)
	}
}

func TestServiceResetDropsCache(t *testing.T) {
	calls := 0
	p := countingProvider{n: &calls}
	s := NewService()
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := s.Statuses(ctx, "k", p, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("calls %d", calls)
	}
	s.Reset()
	if _, err := s.Statuses(ctx, "k", p, nil, false); err != nil || calls != 2 {
		t.Fatalf("after Reset: calls %d, %v", calls, err)
	}
}

type countingProvider struct{ n *int }

func (c countingProvider) Label() string { return "c" }
func (c countingProvider) Recent(context.Context) ([]Build, error) {
	*c.n++
	return []Build{}, nil
}
func (c countingProvider) ForCommit(context.Context, string) ([]Build, error) { return nil, nil }

// ---- fix round 1 ----

func TestRerunSupersedesGitLab(t *testing.T) {
	f := newProvFake(t, "/api/v4/projects/g%2Fp/pipelines", `[
	 {"id":10,"sha":"abcdef1","ref":"main","source":"parent_pipeline","status":"failed","created_at":"2026-01-02T04:30:00Z"},
	 {"id":9,"sha":"abcdef1","ref":"main","source":"web","status":"success","created_at":"2026-01-02T04:00:00Z"},
	 {"id":8,"sha":"abcdef1","ref":"main","source":"push","status":"failed","created_at":"2026-01-02T03:00:00Z"}]`)
	bs, err := NewGitLab(testClient(t), f.srv.URL+"/api/v4", "g/p", netclient.Auth{}).Recent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if bs[1].Name != "Pipeline #9 (main)" {
		t.Fatalf("display name changed: %q", bs[1].Name)
	}
	// a failed push pipeline followed by a newer passing web re-run: success
	if st := Aggregate(bs[1:]); st.State != Success || st.Count != 1 {
		t.Fatalf("rerun must supersede: %+v", st)
	}
	// a child pipeline is its own pipeline
	st := Aggregate(bs)
	if st.State != Failure || st.Count != 2 || st.Summary != "1 succeeded, 1 failed" {
		t.Fatalf("child pipeline must stay separate: %+v", st)
	}
}

func TestRerunSupersedesAzure(t *testing.T) {
	f := newProvFake(t, "/org/p/_apis/build/builds", `{"value":[
	 {"id":2,"buildNumber":"2","status":"completed","result":"succeeded","sourceVersion":"abcdef1","queueTime":"2026-01-02T04:00:00Z","definition":{"id":12,"name":"CI"}},
	 {"id":1,"buildNumber":"1","status":"completed","result":"failed","sourceVersion":"abcdef1","queueTime":"2026-01-02T03:00:00Z","definition":{"id":12,"name":"CI"}}]}`)
	bs, err := NewAzure(testClient(t), f.srv.URL+"/org", "p", nil, netclient.Auth{}).Recent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	st := Aggregate(bs)
	if st.State != Success || st.Count != 1 {
		t.Fatalf("got %+v", st)
	}
}

func TestRerunSupersedesJenkinsAndGitHub(t *testing.T) {
	f := newProvFake(t, "/job/a/api/json", `{"builds":[
	 {"number":2,"url":"https://j/2/","result":"SUCCESS","timestamp":2000,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]},
	 {"number":1,"url":"https://j/1/","result":"FAILURE","timestamp":1000,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]}]}`)
	bs, err := NewJenkins(testClient(t), f.srv.URL, "a", netclient.Auth{}).Recent(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st := Aggregate(bs); st.State != Success || st.Count != 1 {
		t.Fatalf("got %+v", st)
	}
}

func TestAggregateGroupFallsBackToName(t *testing.T) {
	st := Aggregate([]Build{
		{Name: "A", Group: "g", Hash: "h", State: Failure, Started: 1},
		{Name: "B", Group: "g", Hash: "h", State: Success, Started: 2},
	})
	if st.State != Success || st.Count != 1 {
		t.Fatalf("same Group, different Name: %+v", st)
	}
	st = Aggregate([]Build{
		{Name: "A", Hash: "h", State: Failure, Started: 1},
		{Name: "A", Hash: "h", State: Success, Started: 2},
	})
	if st.State != Success || st.Count != 1 {
		t.Fatalf("empty Group uses Name: %+v", st)
	}
}

func TestResolveRejectsDecoratedURL(t *testing.T) {
	for _, u := range []string{
		"https://ci.example/?x=1", "https://ci.example#frag", "https://user:pw@ci.example", "https://user@ci.example/jenkins",
		"https://ci.example/jenkins?", "https://ci.example/a#",
	} {
		for _, typ := range []string{"jenkins", "gitlab", "azure"} {
			cfg := settings.BuildServerConfig{Type: typ, URL: u, Job: "j", Project: "p"}
			if _, err := Resolve(cfg, nil); err == nil {
				t.Errorf("%s %q accepted", typ, u)
			}
		}
	}
	cfg := settings.BuildServerConfig{Type: "jenkins", URL: "https://ci.example/jenkins/", Job: "j"}
	if s, err := Resolve(cfg, nil); err != nil || s.APIURL != "https://ci.example/jenkins" {
		t.Fatalf("plain path: %+v %v", s, err)
	}
}

func TestForCommitExactHash(t *testing.T) {
	full1 := "abcdef1" + strings.Repeat("0", 33)
	full2 := "abcdef1" + strings.Repeat("1", 33)
	f := newProvFake(t, "/org/p/_apis/build/builds", `{"value":[
	 {"id":1,"buildNumber":"1","status":"completed","result":"succeeded","sourceVersion":"`+strings.ToUpper(full1)+`","definition":{"id":1,"name":"CI"}},
	 {"id":2,"buildNumber":"2","status":"completed","result":"failed","sourceVersion":"`+full2+`","definition":{"id":1,"name":"CI"}},
	 {"id":3,"buildNumber":"3","status":"completed","result":"failed","sourceVersion":"abcdef1","definition":{"id":1,"name":"CI"}}]}`)
	p := NewAzure(testClient(t), f.srv.URL+"/org", "p", nil, netclient.Auth{})
	got, err := p.ForCommit(context.Background(), full1)
	if err != nil || len(got) != 1 || got[0].ID != "build-1" {
		t.Fatalf("full hash, any case: %+v %v", got, err)
	}
	got, _ = p.ForCommit(context.Background(), "abcdef1")
	if len(got) != 1 || got[0].ID != "build-3" {
		t.Fatalf("a short hash matches only itself: %+v", got)
	}
	got, _ = p.ForCommit(context.Background(), full2)
	if len(got) != 1 || got[0].ID != "build-2" {
		t.Fatalf("got %+v", got)
	}
}

func TestGitLabForCommitLowerCases(t *testing.T) {
	f := newProvFake(t, "/api/v4/projects/g%2Fp/pipelines", `[]`)
	p := NewGitLab(testClient(t), f.srv.URL+"/api/v4", "g/p", netclient.Auth{})
	if _, err := p.ForCommit(context.Background(), "ABCDEF1"); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).query.Get("sha"); got != "abcdef1" {
		t.Fatalf("sha %q", got)
	}
}

func TestJenkinsBuildingFlag(t *testing.T) {
	f := newProvFake(t, "/job/a/api/json", `{"builds":[
	 {"number":2,"url":"https://j/2/","result":null,"building":true,"inProgress":false,"timestamp":2000,"actions":[{"lastBuiltRevision":{"SHA1":"abcdef1"}}]}]}`)
	bs, err := NewJenkins(testClient(t), f.srv.URL, "a", netclient.Auth{}).Recent(context.Background())
	if err != nil || len(bs) != 1 || bs[0].State != Running || bs[0].Finished != 0 {
		t.Fatalf("%+v %v", bs, err)
	}
	if tree := f.last(t).query.Get("tree"); !strings.Contains(tree, "inProgress,building,") {
		t.Fatalf("tree %q", tree)
	}
}

func TestAzureGroupFallsBackToName(t *testing.T) {
	f := newProvFake(t, "/org/p/_apis/build/builds", `{"value":[
	 {"id":1,"buildNumber":"1","status":"completed","result":"failed","sourceVersion":"abcdef1","definition":{"name":"CI"}},
	 {"id":2,"buildNumber":"2","status":"completed","result":"failed","sourceVersion":"abcdef1","definition":{"id":0,"name":"Other"}}]}`)
	bs, err := NewAzure(testClient(t), f.srv.URL+"/org", "p", nil, netclient.Auth{}).Recent(context.Background())
	if err != nil || len(bs) != 2 {
		t.Fatalf("%+v %v", bs, err)
	}
	if bs[0].Group != "" || bs[1].Group != "" {
		t.Fatalf("groups %q %q", bs[0].Group, bs[1].Group)
	}
}

func TestStaleRemoteOnlyMattersWhereNeeded(t *testing.T) {
	list := []hosting.HostedRemote{{Remote: "origin", Repo: hosting.Repo{Kind: hosting.GitHub, Owner: "o", Name: "r"}}}
	remote, rerr := PickBuildRemote(list, "x", "origin")
	if remote != nil || rerr == nil {
		t.Fatalf("setup: %v %v", remote, rerr)
	}
	for name, cfg := range map[string]settings.BuildServerConfig{
		"jenkins": {Type: "jenkins", URL: "https://ci.example", Job: "j", Remote: "x"},
		"gitlab":  {Type: "gitlab", URL: "https://gl.example", Project: "g/p", Remote: "x"},
		"azure":   {Type: "azure", URL: "https://dev.azure.com/org", Project: "p", Remote: "x"},
		"none":    {Type: "none", Remote: "x"},
	} {
		if s, err := ResolveRemote(cfg, remote, rerr); err != nil || (name != "none" && s.Type != name) {
			t.Errorf("%s: %+v %v", name, s, err)
		}
	}
	for name, cfg := range map[string]settings.BuildServerConfig{
		"auto":           {Remote: "x"},
		"github-actions": {Type: "github-actions", Remote: "x"},
		"gitlab":         {Type: "gitlab", Remote: "x"},
		"azure":          {Type: "azure", URL: "https://dev.azure.com/org", Remote: "x"},
	} {
		_, err := ResolveRemote(cfg, remote, rerr)
		if err == nil || err.Error() != `the remote "x" is not on a known host` {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDecoratedURLOnlyMattersForItsType(t *testing.T) {
	gh := &hosting.Repo{Kind: hosting.GitHub, Owner: "o", Name: "r", APIURL: "https://api.github.com"}
	for _, typ := range []string{"github-actions", "none"} {
		cfg := settings.BuildServerConfig{Type: typ, URL: "https://user:pw@ci.example/?x=1#f"}
		if _, err := Resolve(cfg, gh); err != nil {
			t.Errorf("%s: %v", typ, err)
		}
	}
}
