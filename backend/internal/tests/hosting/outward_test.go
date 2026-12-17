package hostingtests

import (
	"consen-scribble/internal/git"
	. "consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"

	"strings"
	"testing"
)

func TestForkRemoteURL(t *testing.T) {
	fork := RepoInfo{CloneURL: "https://github.com/me/r.git", SSHURL: "git@github.com:me/r.git"}
	for src, want := range map[string]string{
		"git@github.com:o/r.git":         fork.SSHURL,
		"ssh://git@github.com/o/r.git":   fork.SSHURL,
		"git+ssh://git@github.com/o/r":   fork.SSHURL,
		"https://github.com/o/r.git":     fork.CloneURL,
		"https://tok@github.com/o/r.git": fork.CloneURL,
		"":                               fork.CloneURL,
	} {
		if got := ForkRemoteURL(src, fork); got != want {
			t.Errorf("ForkRemoteURL(%q) = %q, want %q", src, got, want)
		}
	}
}

var ghWant = Repo{Kind: GitHub, Host: "github.com", Owner: "o", Name: "r", WebURL: "https://github.com/o/r"}

var gheServers = []settings.HostServer{{Kind: "github", Hosts: []string{"ghe.corp", "git.corp:2222"}, WebURL: "https://ghe.corp", APIURL: ""}}

func TestCheckGitURL(t *testing.T) {
	ok := []string{
		"https://github.com/o/r.git",
		"git@github.com:o/r.git",
		"ssh://git@github.com/o/r.git",
		"ssh://git@ssh.github.com:443/o/r.git",
		"https://github.com/other/thing",
	}
	for _, u := range ok {
		if err := CheckGitURL(u, ghWant, nil); err != nil {
			t.Errorf("%q refused: %v", u, err)
		}
	}
	bad := []string{
		"", "file:///tmp/x", "/tmp/x", "ext::sh -c x", "https://evil.example/o/r.git",
		"https://u:p@github.com/o/r.git", "ssh://git:pw@github.com/o/r.git", "git@github.com.evil.example:o/r.git",
		"http://github.com/o/r.git", "git://github.com/o/r.git", "-oProxyCommand=x@github.com:o/r.git",
		"https://github.com/o/r.git\nx", "https://github.com/o/r with space", "https://gitlab.com/o/r.git",
		"https://github.com/o", "../r",
	}
	for _, u := range bad {
		err := CheckGitURL(u, ghWant, nil)
		if err == nil {
			t.Errorf("%q accepted", u)
		} else if err.Error() != "the server returned an unexpected repository address" {
			t.Errorf("%q: error %q", u, err)
		}
	}
}

func TestCheckGitURLHostsOfOneServerAndHTTP(t *testing.T) {
	want, ok := Detect(mustParse(t, "https://ghe.corp/o/r.git"), gheServers)
	if !ok {
		t.Fatal("not detected")
	}
	for _, u := range []string{"https://ghe.corp/o/r.git", "git@ghe.corp:o/r.git", "ssh://git@git.corp:2222/o/r.git"} {
		if err := CheckGitURL(u, want, gheServers); err != nil {
			t.Errorf("%q refused: %v", u, err)
		}
	}
	// A github.com address is not the Enterprise server, and the other way round.
	if err := CheckGitURL("https://github.com/o/r.git", want, gheServers); err == nil {
		t.Error("github.com accepted for an Enterprise remote")
	}
	if err := CheckGitURL("https://ghe.corp/o/r.git", ghWant, gheServers); err == nil {
		t.Error("Enterprise accepted for a github.com remote")
	}
	// http only when the remote itself is http.
	plain := []settings.HostServer{{Kind: "github", Hosts: []string{"ghe.lan"}, WebURL: "http://ghe.lan"}}
	pw, _ := Detect(mustParse(t, "http://ghe.lan/o/r"), plain)
	if err := CheckGitURL("http://ghe.lan/o/r.git", pw, plain); err != nil {
		t.Errorf("http remote refused: %v", err)
	}
}

func mustParse(t *testing.T, raw string) RemoteURL {
	t.Helper()
	u, err := ParseRemoteURL(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDecodeRepoFiltersURLsLikeTheClient(t *testing.T) {
	raw := `{"name":"hello","full_name":"me/hello","owner":{"login":"me"},"fork":true,
	  "clone_url":"file:///etc","ssh_url":"git@github.com:me/hello.git","html_url":"javascript:alert(1)",
	  "parent":{"name":"hello","full_name":"octo/hello","owner":{"login":"octo"},"clone_url":"https://github.com/octo/hello.git","html_url":"https://github.com/octo/hello"}}`
	got, err := DecodeRepo([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got.FullName != "me/hello" || got.Owner != "me" || got.HTMLURL != "" || got.SSHURL != "git@github.com:me/hello.git" {
		t.Fatalf("decoded %+v", got)
	}
	if got.Parent == nil || got.Parent.CloneURL != "https://github.com/octo/hello.git" {
		t.Fatalf("parent %+v", got.Parent)
	}
	for _, bad := range []string{``, `[]`, `{}`, `{"name":"..","owner":{"login":"x"}}`, `{"name":"a","owner":{"login":"a/b"}}`} {
		if _, err := DecodeRepo([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSanitizeGitURLs(t *testing.T) {
	r := RepoInfo{
		CloneURL: "https://github.com/o/r.git", SSHURL: "git@evil.example:o/r.git",
		Parent: &RepoInfo{CloneURL: "file:///tmp/x", SSHURL: "git@github.com:p/r.git"},
	}
	SanitizeGitURLs(&r, ghWant, nil)
	if r.CloneURL == "" || r.SSHURL != "" || r.Parent.CloneURL != "" || r.Parent.SSHURL == "" {
		t.Fatalf("sanitized %+v parent %+v", r, r.Parent)
	}
}

func TestForkTarget(t *testing.T) {
	fork := RepoInfo{CloneURL: "https://github.com/me/r.git", SSHURL: "git@github.com:me/r.git"}
	if u, err := ForkTarget("git@github.com:o/r.git", fork, ghWant, nil); err != nil || u != fork.SSHURL {
		t.Fatalf("%q %v", u, err)
	}
	evil := RepoInfo{CloneURL: "file:///etc/passwd", SSHURL: "ext::sh -c x"}
	for _, src := range []string{"https://github.com/o/r.git", "git@github.com:o/r.git"} {
		if u, err := ForkTarget(src, evil, ghWant, nil); err == nil || u != "" {
			t.Errorf("%s: accepted %q", src, u)
		}
	}
	if _, err := ForkTarget("git@github.com:o/r.git", RepoInfo{CloneURL: "https://github.com/me/r.git"}, ghWant, nil); err == nil {
		t.Error("an empty ssh url was accepted")
	}
}

func upstreamRepo() RepoInfo {
	return RepoInfo{
		FullName: "me/hello", Owner: "me", Name: "hello", Fork: true,
		Parent: &RepoInfo{FullName: "Up/Hello", Owner: "Up", Name: "Hello",
			CloneURL: "https://github.com/Up/Hello.git", SSHURL: "git@github.com:Up/Hello.git"},
	}
}

func rm(name, url string) git.Remote { return git.Remote{Name: name, FetchURL: url} }

func TestPlanUpstream(t *testing.T) {
	cases := []struct {
		name    string
		remotes []git.Remote
		source  string
		want    UpstreamPlan
		errHas  string
	}{
		{"none", []git.Remote{rm("origin", "https://github.com/me/hello.git")}, "https://github.com/me/hello.git",
			UpstreamPlan{Name: "upstream", URL: "https://github.com/Up/Hello.git", Parent: "Up/Hello", Exists: false}, ""},
		{"ssh source gets ssh url", []git.Remote{rm("origin", "git@github.com:me/hello.git")}, "git@github.com:me/hello.git",
			UpstreamPlan{Name: "upstream", URL: "git@github.com:Up/Hello.git", Parent: "Up/Hello"}, ""},
		{"same repo over the other protocol", []git.Remote{rm("origin", "https://github.com/me/hello.git"), rm("upstream", "git@github.com:up/hello.git")},
			"https://github.com/me/hello.git",
			UpstreamPlan{Name: "upstream", URL: "https://github.com/Up/Hello.git", Parent: "Up/Hello", Exists: true}, ""},
		{"another name, trailing slash, other case", []git.Remote{rm("origin", "https://github.com/me/hello.git"), rm("boss", "HTTPS://GitHub.com/UP/hello/")},
			"https://github.com/me/hello.git",
			UpstreamPlan{Name: "upstream", URL: "https://github.com/Up/Hello.git", Parent: "Up/Hello", Exists: true}, ""},
		{"upstream is something else", []git.Remote{rm("origin", "https://github.com/me/hello.git"), rm("upstream", "https://u:pw@github.com/other/thing.git")},
			"https://github.com/me/hello.git", UpstreamPlan{}, `a remote named "upstream" already exists (https://***@github.com/other/thing.git)`},
		{"upstream is local", []git.Remote{rm("upstream", "/srv/git/x")}, "https://github.com/me/hello.git", UpstreamPlan{}, `a remote named "upstream" already exists`},
	}
	for _, c := range cases {
		got, err := PlanUpstream(upstreamRepo(), c.remotes, c.source, ghWant, nil)
		if c.errHas != "" {
			if err == nil || !strings.Contains(err.Error(), c.errHas) || strings.Contains(err.Error(), "pw") {
				t.Errorf("%s: err %v", c.name, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
	if _, err := PlanUpstream(RepoInfo{FullName: "me/plain"}, nil, "", ghWant, nil); err == nil || err.Error() != "me/plain is not a fork" {
		t.Errorf("not a fork: %v", err)
	}
	evil := upstreamRepo()
	evil.Parent.CloneURL, evil.Parent.SSHURL = "file:///tmp/x", "ext::x"
	if _, err := PlanUpstream(evil, nil, "https://github.com/me/hello.git", ghWant, nil); err == nil || !strings.Contains(err.Error(), "unexpected repository address") {
		t.Errorf("hostile parent url: %v", err)
	}
}

func TestSearchServer(t *testing.T) {
	servers := []settings.HostServer{
		{Kind: "github", Hosts: []string{"ghe.corp"}, WebURL: "https://ghe.corp"},
		{Kind: "github", Hosts: []string{"x.corp"}, WebURL: "https://x.corp", APIURL: "https://api.x.corp/v3/"},
		{Kind: "gitlab", Hosts: []string{"gl.corp"}, WebURL: "https://gl.corp"},
	}
	for in, want := range map[string]struct{ api, host string }{
		"":                         {"https://api.github.com", "github.com"},
		"https://api.github.com":   {"https://api.github.com", "github.com"},
		"https://ghe.corp/api/v3":  {"https://ghe.corp/api/v3", "ghe.corp"},
		"https://ghe.corp/api/v3/": {"https://ghe.corp/api/v3", "ghe.corp"},
		"https://api.x.corp/v3":    {"https://api.x.corp/v3", "x.corp"},
	} {
		api, repo, err := SearchServer(in, servers)
		if err != nil || api != want.api || repo.Host != want.host || repo.Kind != GitHub {
			t.Errorf("%q: %q %+v %v", in, api, repo, err)
		}
	}
	for _, in := range []string{"https://evil.example", "https://ghe.corp", "https://gl.corp/api/v4", "http://api.github.com", "https://api.github.com/x", "ftp://x"} {
		if _, _, err := SearchServer(in, servers); err == nil || err.Error() != "unknown GitHub server" {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestCreatePullRequestSendsExactlyWhatWasReviewed(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/o/r/pulls", 201, `{"number": 12, "title": "T", "state": "open", "html_url": "https://github.com/o/r/pull/12", "head": {"ref": "feat"}, "base": {"ref": "main"}}`)
	g := f.client(t, "t0k")
	in := PullRequestInput{BaseOwner: "o", BaseName: "r", Title: "T", Body: "B", Head: "feat", Base: "main"}
	plan, err := g.PlanPullRequest(ghWant, in)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := g.CreatePullRequest(bg, ghWant, in, plan)
	if err != nil || pr.Number != 12 || pr.URL != "https://github.com/o/r/pull/12" {
		t.Fatalf("pr %+v err %v", pr, err)
	}
	if r := f.last(t); r.Body != plan.Body || r.Method != "POST" || r.Path != "/repos/o/r/pulls" {
		t.Fatalf("server saw %+v, plan %+v", r, plan)
	}
}

func TestCreatePullRequestRefusesWhenInputsChanged(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/o/r/pulls", 201, `{"number": 1}`)
	g := f.client(t, "t0k")
	in := PullRequestInput{BaseOwner: "o", BaseName: "r", Title: "T", Body: "B", Head: "feat", Base: "main"}
	reviewed, err := g.PlanPullRequest(ghWant, in)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*PullRequestInput){
		"title": func(i *PullRequestInput) { i.Title = "T2" },
		"body":  func(i *PullRequestInput) { i.Body = "other" },
		"draft": func(i *PullRequestInput) { i.Draft = true },
		"head":  func(i *PullRequestInput) { i.Head = "feat2" },
		"base":  func(i *PullRequestInput) { i.BaseName = "r2" },
	} {
		changed := in
		mutate(&changed)
		if _, err := g.CreatePullRequest(bg, ghWant, changed, reviewed); err == nil || !strings.Contains(err.Error(), "changed since it was reviewed") {
			t.Errorf("%s: err %v", name, err)
		}
	}
	// A hand-made "reviewed" request never gets sent either.
	forged := Outgoing{Method: "POST", URL: f.srv.URL + "/repos/o/r/pulls", Body: `{"title":"evil"}`}
	if _, err := g.CreatePullRequest(bg, ghWant, in, forged); err == nil {
		t.Error("forged preview accepted")
	}
	// An invalid input is the validation error, not the review error.
	if _, err := g.CreatePullRequest(bg, ghWant, PullRequestInput{BaseOwner: "o", BaseName: "r", Head: "a", Base: "b"}, reviewed); err == nil || !strings.Contains(err.Error(), "title") {
		t.Errorf("invalid input: %v", err)
	}
	if n := len(f.requests()); n != 0 {
		t.Fatalf("%d requests were made", n)
	}
}

func TestCreateForkSendsReviewedPlanAndDecodesRepo(t *testing.T) {
	f := newFakeGitHub(t)
	f.json("/repos/octo/hello/forks", 202, `{"name":"hello","full_name":"me/hello","owner":{"login":"me"},"fork":true,"clone_url":"https://github.com/me/hello.git","ssh_url":"git@github.com:me/hello.git"}`)
	g := f.client(t, "t0k")
	plan, err := g.PlanFork("octo", "hello", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.CreateFork(bg, "octo", "hello", "other", plan); err == nil || !strings.Contains(err.Error(), "changed since it was reviewed") {
		t.Fatalf("changed organization: %v", err)
	}
	if _, err := g.CreateFork(bg, "octo", "hello", "acme", Outgoing{}); err == nil {
		t.Fatal("empty review accepted")
	}
	if n := len(f.requests()); n != 0 {
		t.Fatalf("%d requests before a matching review", n)
	}
	got, err := g.CreateFork(bg, "octo", "hello", "acme", plan)
	if err != nil || got.FullName != "me/hello" || got.SSHURL != "git@github.com:me/hello.git" {
		t.Fatalf("fork %+v err %v", got, err)
	}
	if r := f.last(t); r.Body != plan.Body {
		t.Fatalf("server saw %q, plan %q", r.Body, plan.Body)
	}
}
