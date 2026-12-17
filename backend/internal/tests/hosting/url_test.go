package hostingtests

import (
	"consen-scribble/internal/git"
	. "consen-scribble/internal/hosting"
	"consen-scribble/internal/settings"

	"errors"
	"reflect"
	"testing"
)

func TestParseRemoteURLTable(t *testing.T) {
	type want struct{ scheme, user, host, port, path string }
	ok := map[string]want{
		"https://github.com/octo/hello.git":                 {"https", "", "github.com", "", "octo/hello"},
		"https://user:tok3n@github.com/octo/hello.git/":     {"https", "user", "github.com", "", "octo/hello"},
		"git@github.com:octo/hello.git":                     {"scp", "git", "github.com", "", "octo/hello"},
		"github.com:octo/hello":                             {"scp", "", "github.com", "", "octo/hello"},
		"git@github.com:/octo/hello.git":                    {"scp", "git", "github.com", "", "octo/hello"},
		"ssh://git@ssh.github.com:443/octo/hello.git":       {"ssh", "git", "ssh.github.com", "443", "octo/hello"},
		"git+ssh://git@host/x/y":                            {"ssh", "git", "host", "", "x/y"},
		"git://github.com/octo/hello.git":                   {"git", "", "github.com", "", "octo/hello"},
		"https://GitHub.com/Octo/Hello.git":                 {"https", "", "github.com", "", "Octo/Hello"},
		"ssh://git@[::1]:2222/o/r":                          {"ssh", "git", "::1", "2222", "o/r"},
		"org@vs-ssh.visualstudio.com:v3/org/proj/repo":      {"scp", "org", "vs-ssh.visualstudio.com", "", "v3/org/proj/repo"},
		"https://dev.azure.com/org/My%20Project/_git/a%20b": {"https", "", "dev.azure.com", "", "org/My%20Project/_git/a%20b"},
	}
	for in, w := range ok {
		got, err := ParseRemoteURL(in)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		g := want{got.Scheme, got.User, got.Host, got.Port, got.Path}
		if g != w {
			t.Errorf("%q: got %+v, want %+v", in, g, w)
		}
	}
	for _, in := range []string{`/srv/git/r.git`, `../r`, `C:\repos\r`, `C:/repos/r`, `file:///srv/r.git`, ``} {
		if _, err := ParseRemoteURL(in); !errors.Is(err, ErrLocal) {
			t.Errorf("%q: want ErrLocal, got %v", in, err)
		}
	}
}

var corpServers = []settings.HostServer{{Kind: "github", Hosts: []string{"git.corp.example"}, WebURL: "https://git.corp.example:8443"}}

type detectWant struct {
	kind                           Kind
	owner, project, name, web, api string
}

func detect(t *testing.T, in string, servers []settings.HostServer) (Repo, bool) {
	t.Helper()
	u, err := ParseRemoteURL(in)
	if err != nil {
		t.Fatalf("%q: %v", in, err)
	}
	return Detect(u, servers)
}

func checkDetect(t *testing.T, in string, servers []settings.HostServer, w detectWant) Repo {
	t.Helper()
	r, ok := detect(t, in, servers)
	if !ok {
		t.Errorf("%q: not hosted", in)
		return r
	}
	g := detectWant{r.Kind, r.Owner, r.Project, r.Name, r.WebURL, r.APIURL}
	if g != w {
		t.Errorf("%q:\n got %+v\nwant %+v", in, g, w)
	}
	return r
}

func TestDetectTable(t *testing.T) {
	gh := detectWant{GitHub, "octo", "", "hello", "https://github.com/octo/hello", "https://api.github.com"}
	for _, in := range []string{
		"https://github.com/octo/hello.git", "https://user:tok3n@github.com/octo/hello.git/", "git@github.com:octo/hello.git",
		"github.com:octo/hello", "git@github.com:/octo/hello.git", "ssh://git@ssh.github.com:443/octo/hello.git", "git://github.com/octo/hello.git",
		"http://github.com/octo/hello", "https://www.github.com/octo/hello",
	} {
		r := checkDetect(t, in, corpServers, gh)
		if r.Enterprise || r.Host != "github.com" {
			t.Errorf("%q: enterprise %v host %q", in, r.Enterprise, r.Host)
		}
	}
	checkDetect(t, "https://GitHub.com/Octo/Hello.git", nil, detectWant{GitHub, "Octo", "", "Hello", "https://github.com/Octo/Hello", "https://api.github.com"})
	for _, in := range []string{"https://github.com/octo", "https://github.com/octo/hello/extra", "https://github.com.evil.example/o/r",
		"https://evil.example/github.com/o/r", "https://github.com//hello", "https://github.com/o/..", "https://unknown.example/o/r.git"} {
		if r, ok := detect(t, in, corpServers); ok {
			t.Errorf("%q: should not be hosted: %+v", in, r)
		}
	}
	glab := detectWant{GitLab, "group/sub", "", "project", "https://gitlab.com/group/sub/project", "https://gitlab.com/api/v4"}
	checkDetect(t, "https://gitlab.com/group/sub/project.git", nil, glab)
	checkDetect(t, "git@gitlab.com:group/project.git", nil, detectWant{GitLab, "group", "", "project", "https://gitlab.com/group/project", "https://gitlab.com/api/v4"})
	bb := detectWant{Bitbucket, "ws", "", "repo", "https://bitbucket.org/ws/repo", ""}
	checkDetect(t, "https://user@bitbucket.org/ws/repo.git", nil, bb)
	checkDetect(t, "git@bitbucket.org:ws/repo.git", nil, bb)
	checkDetect(t, "https://codeberg.org/o/r.git", nil, detectWant{Gitea, "o", "", "r", "https://codeberg.org/o/r", "https://codeberg.org/api/v1"})
	checkDetect(t, "https://gitea.com/o/r", nil, detectWant{Gitea, "o", "", "r", "https://gitea.com/o/r", "https://gitea.com/api/v1"})

	az := detectWant{Azure, "org", "proj", "repo", "https://dev.azure.com/org/proj/_git/repo", "https://dev.azure.com/org"}
	checkDetect(t, "https://dev.azure.com/org/proj/_git/repo", nil, az)
	checkDetect(t, "https://org@dev.azure.com/org/proj/_git/repo", nil, az)
	for _, in := range []string{"git@ssh.dev.azure.com:v3/org/proj/repo", "ssh://git@ssh.dev.azure.com:22/v3/org/proj/repo",
		"org@vs-ssh.visualstudio.com:v3/org/proj/repo", "ssh://org@vs-ssh.visualstudio.com:22/v3/org/proj/repo"} {
		checkDetect(t, in, nil, az)
	}
	checkDetect(t, "https://dev.azure.com/org/My%20Project/_git/my%20repo", nil,
		detectWant{Azure, "org", "My Project", "my repo", "https://dev.azure.com/org/My%20Project/_git/my%20repo", "https://dev.azure.com/org"})
	checkDetect(t, "https://org.visualstudio.com/proj/_git/repo", nil,
		detectWant{Azure, "org", "proj", "repo", "https://org.visualstudio.com/proj/_git/repo", "https://dev.azure.com/org"})
	checkDetect(t, "https://org.visualstudio.com/DefaultCollection/proj/_git/repo", nil,
		detectWant{Azure, "org", "proj", "repo", "https://org.visualstudio.com/DefaultCollection/proj/_git/repo", "https://dev.azure.com/org"})
	for _, in := range []string{"https://dev.azure.com/org/proj", "https://a.b.visualstudio.com/proj/_git/repo", "https://dev.azure.com/org/proj/_git/repo/x"} {
		if r, ok := detect(t, in, nil); ok {
			t.Errorf("%q: should not be hosted: %+v", in, r)
		}
	}

	ent := detectWant{GitHub, "team", "", "app", "https://git.corp.example:8443/team/app", "https://git.corp.example:8443/api/v3"}
	for _, in := range []string{"https://git.corp.example:8443/team/app.git", "git@git.corp.example:team/app.git", "ssh://git@git.corp.example:2222/team/app.git"} {
		if r := checkDetect(t, in, corpServers, ent); !r.Enterprise {
			t.Errorf("%q: not Enterprise", in)
		}
	}
	withAPI := []settings.HostServer{{Kind: "github", Hosts: []string{"git.corp.example"}, WebURL: "https://git.corp.example:8443/", APIURL: "https://api.corp.example"}}
	ent.api = "https://api.corp.example"
	checkDetect(t, "git@git.corp.example:team/app.git", withAPI, ent)
	// GitLab / Gitea servers derive the API base from the server's web URL.
	glSrv := []settings.HostServer{{Kind: "gitlab", Hosts: []string{"lab.corp"}, WebURL: "https://lab.corp"}}
	checkDetect(t, "git@lab.corp:a/b/c.git", glSrv, detectWant{GitLab, "a/b", "", "c", "https://lab.corp/a/b/c", "https://lab.corp/api/v4"})
	gtSrv := []settings.HostServer{{Kind: "gitea", Hosts: []string{"tea.corp"}, WebURL: "https://tea.corp"}}
	checkDetect(t, "https://tea.corp/a/b", gtSrv, detectWant{Gitea, "a", "", "b", "https://tea.corp/a/b", "https://tea.corp/api/v1"})

	// A host entry with a port matches only that port; one without matches any.
	ported := []settings.HostServer{{Kind: "github", Hosts: []string{"git.corp.example:2222"}, WebURL: "https://git.corp.example"}}
	checkDetect(t, "ssh://git@git.corp.example:2222/team/app.git", ported,
		detectWant{GitHub, "team", "", "app", "https://git.corp.example/team/app", "https://git.corp.example/api/v3"})
	for _, in := range []string{"https://git.corp.example/team/app.git", "git@git.corp.example:team/app.git", "ssh://git@git.corp.example:2223/team/app.git"} {
		if _, ok := detect(t, in, ported); ok {
			t.Errorf("%q: ported host entry must not match", in)
		}
	}
}

func TestDescribeAndPickDefault(t *testing.T) {
	remotes := []git.Remote{
		{Name: "up", FetchURL: "https://gitlab.com/g/p.git"},
		{Name: "local", FetchURL: "/srv/x"},
		{Name: "origin", FetchURL: "https://user:pw@github.com/octo/hello.git"},
	}
	list := DescribeRemotes(remotes, nil)
	if len(list) != 2 || list[0].Remote != "origin" || list[1].Remote != "up" {
		t.Fatalf("list: %+v", list)
	}
	if list[0].URL != "https://***@github.com/octo/hello.git" {
		t.Errorf("URL not redacted: %q", list[0].URL)
	}
	if !list[0].API || list[1].API {
		t.Errorf("API flags: %v %v", list[0].API, list[1].API)
	}
	if got := DescribeRemotes(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("must be empty and non-nil: %#v", got)
	}
	if h, ok := PickDefault(list, "up"); !ok || h.Remote != "up" {
		t.Errorf("preferred: %+v %v", h, ok)
	}
	if h, ok := PickDefault(list, "local"); !ok || h.Remote != "origin" {
		t.Errorf("unhosted preferred falls back to origin: %+v %v", h, ok)
	}
	noOrigin := []HostedRemote{list[1]}
	if h, ok := PickDefault(noOrigin, "x"); !ok || h.Remote != "up" {
		t.Errorf("first hosted: %+v %v", h, ok)
	}
	if _, ok := PickDefault([]HostedRemote{}, "x"); ok {
		t.Error("empty list must give false")
	}
	if !reflect.DeepEqual(list[0].Repo.Kind, GitHub) {
		t.Error("kind")
	}
}
