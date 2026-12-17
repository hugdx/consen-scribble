package hostingtests

import (
	. "consen-scribble/internal/hosting"
	"consen-scribble/internal/netclient"
	"consen-scribble/internal/settings"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// seen is one request the fake GitHub received.
type seen struct {
	Method, Path, EscapedPath string
	Query                     url.Values
	Header                    http.Header
	Body                      string
}

type fakeGitHub struct {
	srv *httptest.Server
	mux *http.ServeMux
	mu  sync.Mutex
	got []seen
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
		t.Setenv(k, "")
	}
	f := &fakeGitHub{mux: http.NewServeMux()}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.got = append(f.got, seen{r.Method, r.URL.Path, r.URL.EscapedPath(), r.URL.Query(), r.Header.Clone(), string(b)})
		f.mu.Unlock()
		f.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHub) requests() []seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]seen(nil), f.got...)
}

func (f *fakeGitHub) last(t *testing.T) seen {
	t.Helper()
	r := f.requests()
	if len(r) == 0 {
		t.Fatal("the fake received no request")
	}
	return r[len(r)-1]
}

func (f *fakeGitHub) client(t *testing.T, token string) *GitHubClient {
	t.Helper()
	c, err := netclient.New(netclient.Config{UserAgent: "Consen-Scribble/test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	g := &GitHubClient{Client: c, API: f.srv.URL}
	if token != "" {
		g.Auth = netclient.BearerAuth(f.srv.URL, token)
	}
	return g
}

func (f *fakeGitHub) json(path string, status int, body string, header ...string) {
	f.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		for i := 0; i+1 < len(header); i += 2 {
			w.Header().Set(header[i], strings.ReplaceAll(header[i+1], "{api}", f.srv.URL))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, body)
	})
}

var bg = context.Background()

const repoJSON = `{
  "id": 1, "node_id": "R_1", "name": "hello", "full_name": "octo/hello", "private": false,
  "owner": {"login": "octo", "id": 9, "type": "User"},
  "html_url": "https://github.com/octo/hello", "description": "greeter", "fork": false,
  "clone_url": "https://github.com/octo/hello.git", "ssh_url": "git@github.com:octo/hello.git",
  "stargazers_count": 42, "default_branch": "main"
}`

func TestUser(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/user", 200, `{"login": "octo", "id": 9, "name": "Octo Cat", "email": null}`)
	acc, err := f.client(t, "t0k").User(bg)
	if err != nil {
		t.Fatal(err)
	}
	if acc.Login != "octo" || acc.Name != "Octo Cat" {
		t.Fatalf("account %+v", acc)
	}
	r := f.last(t)
	if r.Method != "GET" || r.Path != "/user" {
		t.Fatalf("request %s %s", r.Method, r.Path)
	}
	for k, want := range map[string]string{
		"Authorization":        "Bearer t0k",
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
	} {
		if got := r.Header.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestGitHubHeadersIsAFreshMap(t *testing.T) {
	h := GitHubHeaders()
	if h["Accept"] != "application/vnd.github+json" || h["X-GitHub-Api-Version"] != "2022-11-28" || len(h) != 2 {
		t.Fatalf("headers %v", h)
	}
	h["Accept"] = "x"
	if GitHubHeaders()["Accept"] != "application/vnd.github+json" {
		t.Fatal("GitHubHeaders shares its map")
	}
}

func TestRepoWithParent(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/octo/hello", 200, `{
	  "name": "hello", "full_name": "octo/hello", "private": true, "fork": true,
	  "owner": {"login": "octo"}, "default_branch": "dev", "description": null,
	  "html_url": "https://github.com/octo/hello", "clone_url": "https://github.com/octo/hello.git",
	  "ssh_url": "git@github.com:octo/hello.git", "stargazers_count": 3,
	  "parent": {"name": "hello", "full_name": "up/hello", "owner": {"login": "up"}, "fork": false,
	             "html_url": "https://github.com/up/hello", "clone_url": "https://github.com/up/hello.git",
	             "ssh_url": "git@github.com:up/hello.git", "default_branch": "main", "stargazers_count": 900}
	}`)
	repo, err := f.client(t, "t0k").Repo(bg, "octo", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if !repo.Fork || !repo.Private || repo.Owner != "octo" || repo.DefaultBranch != "dev" || repo.Stars != 3 ||
		repo.SSHURL != "git@github.com:octo/hello.git" || repo.CloneURL != "https://github.com/octo/hello.git" {
		t.Fatalf("repo %+v", repo)
	}
	if repo.Parent == nil || repo.Parent.FullName != "up/hello" || repo.Parent.Stars != 900 {
		t.Fatalf("parent %+v", repo.Parent)
	}

	f.json("/repos/octo/plain", 200, repoJSON)
	plain, err := f.client(t, "").Repo(bg, "octo", "plain")
	if err != nil || plain.Parent != nil {
		t.Fatalf("plain %+v %v", plain, err)
	}
}

func TestRepoInfoAndPullRequestInfoJSONNames(t *testing.T) {
	b, _ := json.Marshal(RepoInfo{})
	var m map[string]any
	json.Unmarshal(b, &m)
	for _, k := range []string{"fullName", "owner", "name", "description", "private", "fork", "defaultBranch", "cloneUrl", "sshUrl", "htmlUrl", "stars", "parent"} {
		if _, ok := m[k]; !ok {
			t.Errorf("RepoInfo has no %q (got %v)", k, m)
		}
	}
	if m["parent"] != nil {
		t.Errorf("parent should be null, got %v", m["parent"])
	}
	b, _ = json.Marshal(PullRequestInfo{Comments: []Comment{}})
	m = map[string]any{}
	json.Unmarshal(b, &m)
	for _, k := range []string{"number", "title", "state", "draft", "author", "head", "headRepo", "base", "url", "created", "updated", "comments",
		"body", "additions", "deletions", "changedFiles", "commits", "commentList", "commentsTruncated"} {
		if _, ok := m[k]; !ok {
			t.Errorf("PullRequestInfo has no %q (got %v)", k, m)
		}
	}
	b, _ = json.Marshal(Comment{})
	m = map[string]any{}
	json.Unmarshal(b, &m)
	for _, k := range []string{"author", "body", "path", "line", "created", "url", "review"} {
		if _, ok := m[k]; !ok {
			t.Errorf("Comment has no %q", k)
		}
	}
}

const prList = `[
 {"number": 7, "title": "Merged one", "state": "closed", "draft": false, "merged_at": "2024-05-02T10:00:00Z",
  "user": {"login": "alice"}, "html_url": "https://github.com/octo/hello/pull/7",
  "created_at": "2024-05-01T10:00:00Z", "updated_at": "2024-05-02T10:00:00Z",
  "head": {"ref": "feat", "repo": {"full_name": "alice/hello"}}, "base": {"ref": "main"}},
 {"number": 6, "title": "Closed", "state": "closed", "draft": true, "merged_at": null,
  "user": {"login": "bob"}, "html_url": "https://github.com/octo/hello/pull/6",
  "created_at": "2024-04-01T10:00:00Z", "updated_at": "2024-04-02T10:00:00Z",
  "head": {"ref": "gone", "repo": null}, "base": {"ref": "main"}}
]`

func TestListPullRequestsStateAndPaging(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/octo/hello/pulls", 200, prList,
		"Link", `<{api}/repos/octo/hello/pulls?state=closed&per_page=50&page=3>; rel="next", <{api}/repos/octo/hello/pulls?page=9>; rel="last"`)
	g := f.client(t, "t0k")
	page, err := g.ListPullRequests(bg, "octo", "hello", "closed", 2)
	if err != nil {
		t.Fatal(err)
	}
	q := f.last(t).Query
	if q.Get("state") != "closed" || q.Get("per_page") != "50" || q.Get("page") != "2" {
		t.Fatalf("query %v", q)
	}
	if !page.HasMore || len(page.Items) != 2 {
		t.Fatalf("page %+v", page)
	}
	m, c := page.Items[0], page.Items[1]
	if m.State != "merged" || m.Number != 7 || m.Author != "alice" || m.Head != "feat" || m.HeadRepo != "alice/hello" ||
		m.Base != "main" || m.URL != "https://github.com/octo/hello/pull/7" || m.Created != 1714557600 || m.Updated != 1714644000 {
		t.Fatalf("merged %+v", m)
	}
	if c.State != "closed" || !c.Draft || c.HeadRepo != "" {
		t.Fatalf("closed %+v", c)
	}

	// No Link header: no more pages, and an empty list is a non-nil slice.
	f2 := newFakeGitHub(t)
	f2.json("/repos/octo/hello/pulls", 200, `[]`)
	page, err = f2.client(t, "").ListPullRequests(bg, "octo", "hello", "open", 1)
	if err != nil || page.HasMore || page.Items == nil {
		t.Fatalf("page %+v %v", page, err)
	}

	// An unknown state or a hostile repository never reaches the network.
	before := len(f.requests())
	_, err = g.ListPullRequests(bg, "octo", "hello", "bogus", 1)
	if err == nil || err.Error() != `unknown pull request state "bogus"` {
		t.Fatalf("err %v", err)
	}
	if _, err = g.ListPullRequests(bg, "..", "x", "open", 1); err == nil {
		t.Fatal("'..' owner accepted")
	}
	if len(f.requests()) != before {
		t.Fatal("a refused call made a request")
	}
}

func TestListPullRequestsLinkVariants(t *testing.T) {
	for name, link := range map[string]string{
		"unquoted":    `<http://x/?page=2>; rel=next`,
		"multi-rel":   `<http://x/?page=2>; rel="next last"`,
		"last only":   `<http://x/?page=2>; rel="last"`,
		"prev only":   `<http://x/?page=1>; rel="prev"`,
		"url has rel": `<http://x/?rel="next">; rel="prev"`,
	} {
		want := name == "unquoted" || name == "multi-rel"
		f := newFakeGitHub(t)
		f.json("/repos/o/r/pulls", 200, `[]`, "Link", link)
		page, err := f.client(t, "").ListPullRequests(bg, "o", "r", "open", 1)
		if err != nil || page.HasMore != want {
			t.Errorf("%s: HasMore %v (want %v) err %v", name, page.HasMore, want, err)
		}
	}
}

const prDetail = `{
 "number": 7, "title": "Add greeting", "state": "open", "draft": false, "merged_at": null, "body": "Please <b>review</b>",
 "user": {"login": "alice"}, "html_url": "https://github.com/octo/hello/pull/7",
 "created_at": "2024-05-01T10:00:00Z", "updated_at": "2024-05-03T10:00:00Z",
 "head": {"ref": "feat", "repo": {"full_name": "alice/hello"}}, "base": {"ref": "main"},
 "comments": 3, "review_comments": 1, "commits": 2, "additions": 10, "deletions": 4, "changed_files": 3
}`

func issueComment(id int, login, created string) string {
	return fmt.Sprintf(`{"id": %d, "user": {"login": %q}, "body": "c%d", "created_at": %q, "html_url": "https://github.com/octo/hello/pull/7#issuecomment-%d"}`,
		id, login, id, created, id)
}

func TestPullRequestWithComments(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/octo/hello/pulls/7", 200, prDetail)
	f.mux.HandleFunc("/repos/octo/hello/issues/7/comments", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("page") {
		case "1":
			w.Header().Set("Link", `<`+f.srv.URL+`/repos/octo/hello/issues/7/comments?per_page=100&page=2>; rel="next"`)
			fmt.Fprint(w, "["+issueComment(1, "bob", "2024-05-01T12:00:00Z")+","+issueComment(2, "carol", "2024-05-01T14:00:00Z")+"]")
		case "2":
			fmt.Fprint(w, "["+issueComment(3, "bob", "2024-05-01T16:00:00Z")+"]")
		default:
			t.Errorf("unexpected issue comments page %q", r.URL.Query().Get("page"))
		}
	})
	f.json("/repos/octo/hello/pulls/7/comments", 200, `[
	  {"id": 10, "user": {"login": "dave"}, "body": "nit", "path": "src/a.go", "line": 12, "original_line": 10,
	   "created_at": "2024-05-01T13:00:00Z", "html_url": "https://github.com/octo/hello/pull/7#discussion_r10"}]`)

	pr, err := f.client(t, "t0k").PullRequest(bg, "octo", "hello", 7)
	if err != nil {
		t.Fatal(err)
	}
	if pr.Number != 7 || pr.Title != "Add greeting" || pr.State != "open" || pr.Body != "Please <b>review</b>" ||
		pr.Additions != 10 || pr.Deletions != 4 || pr.ChangedFiles != 3 || pr.PullRequest.Comments != 4 {
		t.Fatalf("pr %+v", pr)
	}
	if pr.CommentsTruncated {
		t.Fatal("truncated")
	}
	var order []string
	for _, c := range pr.Comments {
		order = append(order, c.Author+":"+c.Body)
	}
	if got := strings.Join(order, ","); got != "bob:c1,dave:nit,carol:c2,bob:c3" {
		t.Fatalf("order %s", got)
	}
	rc := pr.Comments[1]
	if !rc.Review || rc.Path != "src/a.go" || rc.Line != 12 || rc.Created != 1714568400 || !strings.HasSuffix(rc.URL, "#discussion_r10") {
		t.Fatalf("review comment %+v", rc)
	}
	if pr.Comments[0].Review || pr.Comments[0].Path != "" {
		t.Fatalf("issue comment %+v", pr.Comments[0])
	}
	for _, r := range f.requests() {
		if p := r.Query.Get("per_page"); strings.Contains(r.Path, "comments") && p != "100" {
			t.Errorf("%s per_page %q", r.Path, p)
		}
	}
}

func TestCommentPagesAreCappedPerEndpoint(t *testing.T) {
	pagesServed := func(f *fakeGitHub, prefix string) (n int) {
		for _, r := range f.requests() {
			if strings.HasPrefix(r.Path, prefix) {
				n++
			}
		}
		return n
	}
	// Four issue-comment pages exist: three are read, the result says so, and
	// the review endpoint gets its own three pages.
	f := newFakeGitHub(t)
	f.json("/repos/o/r/pulls/1", 200, prDetail)
	f.mux.HandleFunc("/repos/o/r/issues/1/comments", func(w http.ResponseWriter, r *http.Request) {
		p, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if p < 4 {
			w.Header().Set("Link", fmt.Sprintf(`<%s/x?page=%d>; rel="next"`, f.srv.URL, p+1))
		}
		fmt.Fprint(w, "["+issueComment(p, "bob", fmt.Sprintf("2024-05-01T1%d:00:00Z", p))+"]")
	})
	f.json("/repos/o/r/pulls/1/comments", 200, `[]`)
	pr, err := f.client(t, "").PullRequest(bg, "o", "r", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !pr.CommentsTruncated || len(pr.Comments) != 3 {
		t.Fatalf("truncated %v, %d comments", pr.CommentsTruncated, len(pr.Comments))
	}
	if n := pagesServed(f, "/repos/o/r/issues/1/comments"); n != 3 {
		t.Fatalf("issue comment pages read: %d", n)
	}
	if n := pagesServed(f, "/repos/o/r/pulls/1/comments"); n != 1 {
		t.Fatalf("review comment pages read: %d", n)
	}

	// Exactly three pages and no rel="next" after the third: not truncated, and
	// three issue pages plus three review pages are all allowed (per endpoint).
	f = newFakeGitHub(t)
	f.json("/repos/o/r/pulls/1", 200, prDetail)
	paged := func(path string, review bool) {
		f.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			p, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if p < 3 {
				w.Header().Set("Link", fmt.Sprintf(`<%s/x?page=%d>; rel="next"`, f.srv.URL, p+1))
			}
			if review {
				fmt.Fprintf(w, `[{"id": %d, "user": {"login": "d"}, "body": "r", "path": "a", "line": 1, "created_at": "2024-06-0%dT00:00:00Z"}]`, p, p)
				return
			}
			fmt.Fprint(w, "["+issueComment(p, "bob", fmt.Sprintf("2024-05-0%dT00:00:00Z", p))+"]")
		})
	}
	paged("/repos/o/r/issues/1/comments", false)
	paged("/repos/o/r/pulls/1/comments", true)
	pr, err = f.client(t, "").PullRequest(bg, "o", "r", 1)
	if err != nil || pr.CommentsTruncated || len(pr.Comments) != 6 {
		t.Fatalf("truncated %v, %d comments, %v", pr.CommentsTruncated, len(pr.Comments), err)
	}

	// The review endpoint alone running past its limit also truncates.
	f = newFakeGitHub(t)
	f.json("/repos/o/r/pulls/1", 200, prDetail)
	f.json("/repos/o/r/issues/1/comments", 200, `[]`)
	f.mux.HandleFunc("/repos/o/r/pulls/1/comments", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", `<`+f.srv.URL+`/x?page=9>; rel="next"`)
		fmt.Fprint(w, `[]`)
	})
	pr, err = f.client(t, "").PullRequest(bg, "o", "r", 1)
	if err != nil || !pr.CommentsTruncated {
		t.Fatalf("truncated %v, %v", pr.CommentsTruncated, err)
	}
	if n := pagesServed(f, "/repos/o/r/pulls/1/comments"); n != 3 {
		t.Fatalf("review comment pages read: %d", n)
	}
	if _, err := f.client(t, "").PullRequest(bg, "o", "r", 0); err == nil {
		t.Fatal("number 0 accepted")
	}
}

func TestPullRequestDiff(t *testing.T) {
	f := newFakeGitHub(t)
	diff := "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-a\n+b\n"
	f.mux.HandleFunc("/repos/octo/hello/pulls/7", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github.diff" {
			t.Errorf("Accept %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "application/vnd.github.diff")
		io.WriteString(w, diff)
	})
	g := f.client(t, "t0k")
	got, truncated, err := g.PullRequestDiff(bg, "octo", "hello", 7)
	if err != nil || truncated || got != diff {
		t.Fatalf("diff %q truncated %v err %v", got, truncated, err)
	}
	if v := f.last(t).Header.Get("X-GitHub-Api-Version"); v != "2022-11-28" {
		t.Errorf("api version %q", v)
	}

	for _, status := range []int{406, 422} {
		f := newFakeGitHub(t)
		f.json("/repos/octo/hello/pulls/8", status, `{"message": "Sorry, this diff is taking too long to generate."}`)
		_, _, err := f.client(t, "t0k").PullRequestDiff(bg, "octo", "hello", 8)
		if err == nil || err.Error() != "GitHub cannot produce a diff for this pull request; open it in the browser" {
			t.Fatalf("%d: err %v", status, err)
		}
	}
}

func TestPullRequestDiffIsCappedAt32MiB(t *testing.T) {
	f := newFakeGitHub(t)
	big := strings.Repeat("x", 33<<20)
	f.mux.HandleFunc("/repos/o/r/pulls/1", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, big) })
	got, truncated, err := f.client(t, "").PullRequestDiff(bg, "o", "r", 1)
	if err != nil || !truncated || len(got) != 32<<20 {
		t.Fatalf("len %d truncated %v err %v", len(got), truncated, err)
	}
}

func ghRepo(owner, name string) Repo {
	return Repo{Kind: GitHub, Host: "github.com", Owner: owner, Name: name}
}

func TestPlanPullRequestSameRepoAndFork(t *testing.T) {
	f := newFakeGitHub(t)
	g := f.client(t, "t0k")
	decode := func(o Outgoing) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal([]byte(o.Body), &m); err != nil {
			t.Fatalf("body %q: %v", o.Body, err)
		}
		return m
	}

	in := PullRequestInput{BaseOwner: "octo", BaseName: "hello", Title: "  Add greeting  ", Body: "text <b>", Head: "feat", Base: "main", Draft: true}
	o, err := g.PlanPullRequest(ghRepo("octo", "hello"), in)
	if err != nil {
		t.Fatal(err)
	}
	if o.Method != "POST" || o.URL != f.srv.URL+"/repos/octo/hello/pulls" {
		t.Fatalf("outgoing %+v", o)
	}
	m := decode(o)
	if m["head"] != "feat" || m["base"] != "main" || m["title"] != "Add greeting" || m["body"] != "text <b>" ||
		m["draft"] != true || m["maintainer_can_modify"] != true {
		t.Fatalf("body %v", m)
	}
	if !strings.Contains(o.Body, `"head": "feat"`) || !strings.Contains(o.Body, `"maintainer_can_modify": true`) || strings.Contains(o.Body, "\\u003c") {
		t.Fatalf("body is not readable indented JSON: %s", o.Body)
	}
	if len(f.requests()) != 0 {
		t.Fatal("planning made a request")
	}

	// Base is another repository: the head names the fork owner.
	in.BaseOwner, in.BaseName = "up", "hello"
	o, err = g.PlanPullRequest(ghRepo("octo", "hello"), in)
	if err != nil || o.URL != f.srv.URL+"/repos/up/hello/pulls" || decode(o)["head"] != "octo:feat" {
		t.Fatalf("fork plan %+v %v", o, err)
	}
	// Same branch name in a different repository is fine.
	in.Base = "feat"
	if _, err = g.PlanPullRequest(ghRepo("octo", "hello"), in); err != nil {
		t.Fatalf("cross-repo same branch name: %v", err)
	}

	bad := func(label string, from Repo, edit func(*PullRequestInput), want string) {
		t.Helper()
		in := PullRequestInput{BaseOwner: "octo", BaseName: "hello", Title: "T", Head: "feat", Base: "main"}
		edit(&in)
		_, err := g.PlanPullRequest(from, in)
		if err == nil || (want != "" && err.Error() != want) {
			t.Errorf("%s: err %v, want %q", label, err, want)
		}
	}
	same := ghRepo("octo", "hello")
	bad("same branch", same, func(in *PullRequestInput) { in.Head = "main" }, "head and base are the same branch")
	bad("empty title", same, func(in *PullRequestInput) { in.Title = "  " }, "pull request title is required")
	bad("long title", same, func(in *PullRequestInput) { in.Title = strings.Repeat("t", 257) }, "")
	bad("long body", same, func(in *PullRequestInput) { in.Body = strings.Repeat("b", 65537) }, "")
	bad("head with space", same, func(in *PullRequestInput) { in.Head = "a b" }, `invalid branch name "a b"`)
	bad("empty head", same, func(in *PullRequestInput) { in.Head = "" }, "")
	bad("empty base", same, func(in *PullRequestInput) { in.Base = "" }, "")
	bad("control in base", same, func(in *PullRequestInput) { in.Base = "a\nb" }, "")
	bad("dot dot base repo", same, func(in *PullRequestInput) { in.BaseOwner, in.BaseName = "..", ".." }, `invalid repository "../.."`)
	bad("slash in owner", same, func(in *PullRequestInput) { in.BaseOwner = "o/x" }, "")
	bad("not github", Repo{Kind: GitLab, Owner: "a", Name: "b"}, func(*PullRequestInput) {}, "")
}

func TestPlanPullRequestRefusesEncodedSlashFromDetect(t *testing.T) {
	g := newFakeGitHub(t).client(t, "")
	for _, remote := range []string{"https://github.com/o%2Fx/r.git", "https://github.com/o/r%2F..%2Fy.git"} {
		r, ok := detect(t, remote, nil)
		if !ok {
			continue // Detect refusing it is also fine
		}
		_, err := g.PlanPullRequest(r, PullRequestInput{BaseOwner: "o", BaseName: "r", Title: "T", Head: "a", Base: "b"})
		if err == nil || !strings.Contains(err.Error(), "invalid repository") {
			t.Errorf("%s: detected as %q/%q, err %v", remote, r.Owner, r.Name, err)
		}
		if _, err := g.Repo(bg, r.Owner, r.Name); err == nil {
			t.Errorf("%s: Repo accepted %q/%q", remote, r.Owner, r.Name)
		}
	}
}

func TestValidRepoPath(t *testing.T) {
	for _, c := range [][2]string{{"octo", "hello"}, {"a-b_c.d", ".github"}, {"o", "r.js"}, {"...", "x"}} {
		if err := ValidRepoPath(c[0], c[1]); err != nil {
			t.Errorf("%v: %v", c, err)
		}
	}
	for _, c := range [][2]string{{"..", ".."}, {".", "x"}, {"x", ".."}, {"", "x"}, {"x", ""}, {"o/x", "r"}, {"o", "r/s"}, {"o%2Fx", "r"},
		{"o x", "r"}, {"o", "r?x"}, {"o", "r\n"}, {"é", "r"}, {strings.Repeat("a", 101), "r"}} {
		err := ValidRepoPath(c[0], c[1])
		if err == nil {
			t.Errorf("%q accepted", c)
			continue
		}
		if want := fmt.Sprintf("invalid repository %q", c[0]+"/"+c[1]); err.Error() != want {
			t.Errorf("error %q, want %q", err, want)
		}
	}
}

func TestMethodsRefuseBadRepositoryWithoutRequest(t *testing.T) {
	f := newFakeGitHub(t)
	g := f.client(t, "t0k")
	calls := map[string]func() error{
		"Repo":      func() error { _, err := g.Repo(bg, "o", ".."); return err },
		"List":      func() error { _, err := g.ListPullRequests(bg, "..", "x", "open", 1); return err },
		"PR":        func() error { _, err := g.PullRequest(bg, "o/x", "r", 1); return err },
		"Diff":      func() error { _, _, err := g.PullRequestDiff(bg, "o", "r?x=1", 1); return err },
		"Plan fork": func() error { _, err := g.PlanFork("..", "..", ""); return err },
	}
	for name, call := range calls {
		if err := call(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if n := len(f.requests()); n != 0 {
		t.Fatalf("%d requests were made", n)
	}
}

func TestPathSegmentsAreEscaped(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/a.b/c-d_e", 200, repoJSON)
	if _, err := f.client(t, "").Repo(bg, "a.b", "c-d_e"); err != nil {
		t.Fatal(err)
	}
	if r := f.last(t); r.EscapedPath != "/repos/a.b/c-d_e" {
		t.Fatalf("path %q", r.EscapedPath)
	}
}

func TestSendSendsExactlyThePlan(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/octo/hello/pulls", 201, `{"number": 12, "html_url": "https://github.com/octo/hello/pull/12"}`)
	g := f.client(t, "t0k")
	plan, err := g.PlanPullRequest(ghRepo("octo", "hello"), PullRequestInput{BaseOwner: "octo", BaseName: "hello", Title: "T", Body: "B", Head: "feat", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	var pr struct {
		Number  int    `json:"number"`
		HTMLURL string `json:"html_url"`
	}
	if err := g.Send(bg, plan, &pr); err != nil {
		t.Fatal(err)
	}
	r := f.last(t)
	u, _ := url.Parse(plan.URL)
	if r.Method != plan.Method || r.Path != u.Path || r.Body != plan.Body {
		t.Fatalf("server saw %s %s %q, plan %+v", r.Method, r.Path, r.Body, plan)
	}
	if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "Bearer t0k" {
		t.Fatalf("headers %v", r.Header)
	}
	if pr.Number != 12 || !strings.HasSuffix(pr.HTMLURL, "/pull/12") {
		t.Fatalf("decoded %+v", pr)
	}
}

func TestSendRefusesWhatWasNotPlanned(t *testing.T) {
	f := newFakeGitHub(t)
	g := f.client(t, "t0k")
	for name, o := range map[string]Outgoing{
		"empty":         {},
		"get":           {Method: "GET", URL: f.srv.URL + "/repos/o/r/pulls"},
		"delete":        {Method: "DELETE", URL: f.srv.URL + "/repos/o/r"},
		"other host":    {Method: "POST", URL: "https://evil.example/repos/o/r/pulls", Body: "{}"},
		"other path":    {Method: "POST", URL: f.srv.URL + "/user/keys", Body: "{}"},
		"dot dot":       {Method: "POST", URL: f.srv.URL + "/repos/../../pulls", Body: "{}"},
		"merge":         {Method: "POST", URL: f.srv.URL + "/repos/o/r/pulls/1/merge", Body: "{}"},
		"query":         {Method: "POST", URL: f.srv.URL + "/repos/o/r/pulls?x=1", Body: "{}"},
		"encoded slash": {Method: "POST", URL: f.srv.URL + "/repos/o%2Fx/r/pulls", Body: "{}"},
	} {
		if err := g.Send(bg, o, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if n := len(f.requests()); n != 0 {
		t.Fatalf("%d requests were made", n)
	}
}

func TestPlanForkAndSend(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/octo/hello/forks", 202, `{"full_name": "me/hello", "owner": {"login": "me"}, "name": "hello"}`)
	g := f.client(t, "t0k")

	o, err := g.PlanFork("octo", "hello", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Method != "POST" || o.URL != f.srv.URL+"/repos/octo/hello/forks" || o.Body != "" {
		t.Fatalf("plan %+v", o)
	}
	var out struct {
		FullName string `json:"full_name"`
	}
	if err := g.Send(bg, o, &out); err != nil || out.FullName != "me/hello" {
		t.Fatalf("send %+v %v", out, err)
	}
	if r := f.last(t); r.Method != "POST" || r.Path != "/repos/octo/hello/forks" || r.Body != "" {
		t.Fatalf("server saw %+v", r)
	}

	o, err = g.PlanFork("octo", "hello", "acme")
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(o.Body), &body); err != nil || len(body) != 1 || body["organization"] != "acme" {
		t.Fatalf("body %q %v", o.Body, err)
	}
	if err := g.Send(bg, o, nil); err != nil {
		t.Fatal(err)
	}
	if r := f.last(t); r.Body != o.Body {
		t.Fatalf("server saw %q, plan %q", r.Body, o.Body)
	}

	// An organization that is not a name gives an unsendable plan.
	bad, err := g.PlanFork("octo", "hello", `a","x":"y`)
	if err == nil || !strings.Contains(err.Error(), "invalid organization") || bad != (Outgoing{}) {
		t.Fatalf("bad organization planned %+v, %v", bad, err)
	}
	if _, err := g.PlanFork("..", "x", ""); err == nil || !strings.Contains(err.Error(), "invalid repository") {
		t.Fatalf("bad repository: %v", err)
	}
}

func TestSearchRepos(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/search/repositories", 200, `{"total_count": 123, "incomplete_results": false, "items": [`+repoJSON+`]}`,
		"Link", `<{api}/search/repositories?q=hello+world&per_page=30&page=2>; rel="next"`)
	page, err := f.client(t, "").SearchRepos(bg, "hello world", 1)
	if err != nil {
		t.Fatal(err)
	}
	q := f.last(t).Query
	if q.Get("q") != "hello world" || q.Get("per_page") != "30" || q.Get("page") != "1" {
		t.Fatalf("query %v", q)
	}
	if !strings.Contains(f.last(t).Path, "/search/repositories") {
		t.Fatalf("path %q", f.last(t).Path)
	}
	if page.Total != 123 || !page.HasMore || len(page.Items) != 1 || page.Items[0].FullName != "octo/hello" || page.Items[0].Stars != 42 {
		t.Fatalf("page %+v", page)
	}
	if _, err := f.client(t, "").SearchRepos(bg, "   ", 1); err == nil {
		t.Fatal("empty query accepted")
	}
	// Values that look like query syntax stay inside q.
	if _, err := f.client(t, "").SearchRepos(bg, "a&per_page=100#x", 0); err != nil {
		t.Fatal(err)
	}
	if q := f.last(t).Query; q.Get("q") != "a&per_page=100#x" || q.Get("per_page") != "30" || q.Get("page") != "1" {
		t.Fatalf("query %v", q)
	}
}

func TestUserRepos(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/user/repos", 200, `[`+repoJSON+`]`)
	page, err := f.client(t, "t0k").UserRepos(bg, 2)
	if err != nil {
		t.Fatal(err)
	}
	q := f.last(t).Query
	if q.Get("sort") != "updated" || q.Get("per_page") != "50" || q.Get("page") != "2" {
		t.Fatalf("query %v", q)
	}
	if len(page.Items) != 1 || page.HasMore || page.Items[0].CloneURL != "https://github.com/octo/hello.git" {
		t.Fatalf("page %+v", page)
	}
}

func TestDropsUnsafeURLs(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/o/r", 200, `{"name": "r", "full_name": "o/r", "owner": {"login": "o"},
	  "html_url": "javascript:x", "clone_url": "file:///etc", "ssh_url": "git@evil:x\ny"}`)
	repo, err := f.client(t, "").Repo(bg, "o", "r")
	if err != nil {
		t.Fatal(err)
	}
	if repo.HTMLURL != "" || repo.CloneURL != "" || repo.SSHURL != "" {
		t.Fatalf("unsafe URLs kept: %+v", repo)
	}
	f.json("/repos/o/r/pulls", 200, `[{"number": 1, "title": "t", "state": "open", "html_url": "javascript:alert(1)", "head": {"ref": "a"}, "base": {"ref": "b"}}]`)
	page, err := f.client(t, "").ListPullRequests(bg, "o", "r", "open", 1)
	if err != nil || page.Items[0].URL != "" {
		t.Fatalf("page %+v %v", page, err)
	}
	f.json("/repos/o/r/pulls/1", 200, `{"number": 1, "title": "t", "state": "open", "html_url": "https://github.com/o/r/pull/1", "head": {"ref": "a"}, "base": {"ref": "b"}}`)
	f.json("/repos/o/r/issues/1/comments", 200, `[{"user": {"login": "x"}, "body": "b", "created_at": "2024-05-01T10:00:00Z", "html_url": "javascript:x"}]`)
	f.json("/repos/o/r/pulls/1/comments", 200, `[]`)
	pr, err := f.client(t, "").PullRequest(bg, "o", "r", 1)
	if err != nil || len(pr.Comments) != 1 || pr.Comments[0].URL != "" {
		t.Fatalf("pr %+v %v", pr, err)
	}
}

func TestAnonymousHint(t *testing.T) {
	const hint = " (add a token in Settings › Hosting)"
	f := newFakeGitHub(t)
	f.json("/repos/o/private", 404, `{"message": "Not Found"}`)
	f.json("/user", 401, `{"message": "Requires authentication"}`)

	_, err := f.client(t, "").Repo(bg, "o", "private")
	if err == nil || !strings.HasSuffix(err.Error(), hint) {
		t.Fatalf("anonymous 404: %v", err)
	}
	var he *netclient.HTTPError
	if !errors.As(err, &he) || he.Status != 404 {
		t.Fatalf("the HTTP error is lost: %v", err)
	}
	if _, err = f.client(t, "").User(bg); err == nil || !strings.HasSuffix(err.Error(), hint) {
		t.Fatalf("anonymous 401: %v", err)
	}
	// With a token the hint would be wrong.
	if _, err = f.client(t, "t0k").Repo(bg, "o", "private"); err == nil || strings.Contains(err.Error(), "Settings") {
		t.Fatalf("authenticated 404: %v", err)
	}
	// Other statuses never get it.
	f.json("/repos/o/boom", 500, `{"message": "boom"}`)
	if _, err = f.client(t, "").Repo(bg, "o", "boom"); err == nil || strings.Contains(err.Error(), "Settings") {
		t.Fatalf("anonymous 500: %v", err)
	}
}

func TestTokenNeverInErrors(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/user", 401, `{"message": "Bad credentials t0k-secret-value"}`)
	_, err := f.client(t, "t0k-secret-value").User(bg)
	if err == nil || strings.Contains(err.Error(), "t0k-secret-value") || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err %v", err)
	}
}

func TestStartsNoRequestOnConstruction(t *testing.T) {
	f := newFakeGitHub(t)
	g := f.client(t, "t0k")
	_, _ = g.PlanFork("o", "r", "")
	if _, err := g.PlanPullRequest(ghRepo("o", "r"), PullRequestInput{BaseOwner: "o", BaseName: "r", Title: "t", Head: "a", Base: "b"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.requests()); n != 0 {
		t.Fatalf("%d requests", n)
	}
}

func TestContextCancellationStopsCalls(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/user", 200, `{"login": "x"}`)
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := f.client(t, "").User(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func TestGitHubAPIBase(t *testing.T) {
	servers := []settings.HostServer{
		{Kind: "github", Hosts: []string{"git.corp.example"}, WebURL: "https://git.corp.example", APIURL: "https://api.corp.example"},
		{Kind: "github", Hosts: []string{"ghe.corp"}, WebURL: "https://ghe.corp:8443"},
		{Kind: "gitlab", Hosts: []string{"gl.corp"}, WebURL: "https://gl.corp", APIURL: "https://gl.corp/api/v4"},
	}
	for _, c := range []struct {
		in   string
		srv  []settings.HostServer
		want string
	}{
		{"", nil, "https://api.github.com"},
		{"  ", nil, "https://api.github.com"},
		{"https://api.github.com", nil, "https://api.github.com"},
		{"https://github.com", nil, "https://api.github.com"},
		{"https://ghe.corp", nil, "https://ghe.corp/api/v3"},
		{"https://ghe.corp/", nil, "https://ghe.corp/api/v3"},
		{"https://ghe.corp/api/v3/", nil, "https://ghe.corp/api/v3"},
		{"https://ghe.corp/prefix/api/v3", nil, "https://ghe.corp/prefix/api/v3"},
		{"HTTPS://GHE.corp:443", nil, "https://ghe.corp/api/v3"},
		{"https://git.corp.example", servers, "https://api.corp.example"},
		{"https://api.corp.example", servers, "https://api.corp.example"},
		{"https://ghe.corp:8443", servers, "https://ghe.corp:8443/api/v3"},
		{"https://gl.corp", servers, "https://gl.corp/api/v3"}, // a gitlab server is not a github server
	} {
		got, err := GitHubAPIBase(c.in, c.srv)
		if err != nil || got != c.want {
			t.Errorf("%q: %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"ftp://x", "not a url", "https://u:p@ghe.corp", "https://", "https://ghe.corp/?x=1", "https://ghe.corp/#f", "javascript:x"} {
		if got, err := GitHubAPIBase(in, nil); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}
