package settingstests

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	. "consen-scribble/internal/settings"
)

func TestIntegrationsDefaults(t *testing.T) {
	s, _ := newStore(t)
	res, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	i := res.File.Integrations
	if i.Avatars.Provider != "off" {
		t.Fatalf("provider = %q, want off", i.Avatars.Provider)
	}
	if i.Servers == nil || i.Accounts == nil || i.RevisionLinks == nil {
		t.Fatalf("slices must be non-nil: %+v", i)
	}
	if len(i.Servers)+len(i.Accounts)+len(i.RevisionLinks) != 0 {
		t.Fatalf("slices must be empty: %+v", i)
	}
	if i.BuildStatus.Enabled {
		t.Fatal("build status must default to off")
	}
}

func TestIntegrationsNormalizedOnRead(t *testing.T) {
	s, p := newStore(t)
	mustWrite(t, p, []byte(`{"version":1,"integrations":{"avatars":{"provider":""},"servers":[{"kind":"gitlab","webUrl":"https://g"}]}}`), 0o600)
	f, err := s.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if f.Integrations.Avatars.Provider != "off" || f.Integrations.Accounts == nil || f.Integrations.RevisionLinks == nil || f.Integrations.Servers[0].Hosts == nil {
		t.Fatalf("not normalized: %+v", f.Integrations)
	}
}

func TestSaveIntegrationsKeepsOtherSections(t *testing.T) {
	s, _ := newStore(t)
	if err := s.SaveScripts([]Script{{ID: "a", Name: "A"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveValues(map[string]json.RawMessage{"k": raw(`"1"`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveIntegrations(func(i *Integrations) error { i.Avatars.Provider = "gravatar"; return nil }); err != nil {
		t.Fatal(err)
	}
	f, err := s.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Scripts) != 1 || string(f.Values["k"]) != `"1"` || f.Integrations.Avatars.Provider != "gravatar" {
		t.Fatalf("sections lost: %+v", f)
	}
	if err := s.SaveValues(map[string]json.RawMessage{"k": raw(`"2"`)}); err != nil {
		t.Fatal(err)
	}
	f, _ = s.Peek()
	if f.Integrations.Avatars.Provider != "gravatar" || len(f.Scripts) != 1 {
		t.Fatalf("SaveValues changed other sections: %+v", f)
	}
}

func TestSaveIntegrationsFnErrorWritesNothing(t *testing.T) {
	s, p := newStore(t)
	boom := errors.New("boom")
	if err := s.SaveIntegrations(func(i *Integrations) error { i.Avatars.Provider = "gravatar"; return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("a failed fn must not write the file")
	}
}

func TestSaveIntegrationsNewerVersionRefused(t *testing.T) {
	s, p := newStore(t)
	mustWrite(t, p, []byte(`{"version":2,"values":{}}`), 0o600)
	err := s.SaveIntegrations(func(i *Integrations) error { i.Avatars.Provider = "gravatar"; return nil })
	if !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("err = %v, want ErrNewerVersion", err)
	}
	if data, _ := os.ReadFile(p); string(data) != `{"version":2,"values":{}}` {
		t.Fatalf("newer file was rewritten: %s", data)
	}
	err = s.ReplaceIntegrations(Integrations{})
	if !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("ReplaceIntegrations err = %v, want ErrNewerVersion", err)
	}
}

const userinfoMsg = "URLs must not contain a user name or password; add a token in Settings › Hosting"

func okServer() HostServer {
	return HostServer{Kind: "gitlab", Hosts: []string{"git.corp.example"}, WebURL: "https://git.corp.example"}
}

func TestValidateIntegrations(t *testing.T) {
	with := func(mut func(*Integrations)) Integrations {
		i := Integrations{Avatars: Avatars{Provider: "off"}}
		mut(&i)
		return i
	}
	many := func(n int) []HostServer {
		var l []HostServer
		for k := 0; k < n; k++ {
			l = append(l, HostServer{Kind: "gitlab", Hosts: []string{"h" + strings.Repeat("a", k+1) + ".example"}, WebURL: "https://x.example"})
		}
		return l
	}
	bad := []struct {
		name string
		in   Integrations
		want string
	}{
		{"unknown provider", with(func(i *Integrations) { i.Avatars.Provider = "x" }), `unknown avatar provider "x"`},
		{"custom without placeholder", with(func(i *Integrations) { i.Avatars = Avatars{Provider: "custom", CustomURL: "https://a.example/x"} }), "avatar URL must be http(s) and contain {sha256}, {md5} or {email}"},
		{"custom ftp", with(func(i *Integrations) { i.Avatars = Avatars{Provider: "custom", CustomURL: "ftp://a.example/{md5}"} }), "avatar URL must be http(s) and contain {sha256}, {md5} or {email}"},
		{"custom too long", with(func(i *Integrations) {
			i.Avatars = Avatars{Provider: "custom", CustomURL: "https://a.example/{md5}" + strings.Repeat("x", 500)}
		}), "avatar URL must be http(s) and contain {sha256}, {md5} or {email}"},
		{"server kind bitbucket", with(func(i *Integrations) { s := okServer(); s.Kind = "bitbucket"; i.Servers = []HostServer{s} }), `server kind "bitbucket"`},
		{"built in host", with(func(i *Integrations) { s := okServer(); s.Hosts = []string{"github.com"}; i.Servers = []HostServer{s} }), "github.com is built in"},
		{"built in host with port", with(func(i *Integrations) {
			s := okServer()
			s.Hosts = []string{"GitLab.com:8443"}
			i.Servers = []HostServer{s}
		}), "gitlab.com is built in"},
		{"built in visualstudio", with(func(i *Integrations) {
			s := okServer()
			s.Hosts = []string{"acme.visualstudio.com"}
			i.Servers = []HostServer{s}
		}), "acme.visualstudio.com is built in"},
		{"duplicate host", with(func(i *Integrations) {
			a, b := okServer(), okServer()
			b.Kind = "gitea"
			i.Servers = []HostServer{a, b}
		}), "host git.corp.example is listed twice"},
		{"duplicate host in one server", with(func(i *Integrations) {
			s := okServer()
			s.Hosts = []string{"a.example", "A.example"}
			i.Servers = []HostServer{s}
		}), "host a.example is listed twice"},
		{"host with space", with(func(i *Integrations) { s := okServer(); s.Hosts = []string{"a b"}; i.Servers = []HostServer{s} }), `invalid host "a b"`},
		{"no hosts", with(func(i *Integrations) { s := okServer(); s.Hosts = nil; i.Servers = []HostServer{s} }), "needs at least one host"},
		{"webUrl with query", with(func(i *Integrations) {
			s := okServer()
			s.WebURL = "https://git.corp.example/?q=1"
			i.Servers = []HostServer{s}
		}), "web URL must be an absolute http(s) URL without query or fragment"},
		{"webUrl relative", with(func(i *Integrations) { s := okServer(); s.WebURL = "git.corp.example"; i.Servers = []HostServer{s} }), "web URL must be an absolute http(s) URL without query or fragment"},
		{"apiUrl not http", with(func(i *Integrations) { s := okServer(); s.APIURL = "ftp://x"; i.Servers = []HostServer{s} }), "API URL must be an absolute http(s) URL"},
		{"host starts with dash", with(func(i *Integrations) { s := okServer(); s.Hosts = []string{"-a.example"}; i.Servers = []HostServer{s} }), `invalid host "-a.example"`},
		{"host ends with dot", with(func(i *Integrations) { s := okServer(); s.Hosts = []string{"a.example."}; i.Servers = []HostServer{s} }), `invalid host "a.example."`},
		{"port 0", with(func(i *Integrations) { s := okServer(); s.Hosts = []string{"a.example:0"}; i.Servers = []HostServer{s} }), "the port must be 1 to 65535"},
		{"port 65536", with(func(i *Integrations) {
			s := okServer()
			s.Hosts = []string{"a.example:65536"}
			i.Servers = []HostServer{s}
		}), "the port must be 1 to 65535"},
		{"port overlaps bare host", with(func(i *Integrations) {
			a, b := okServer(), okServer()
			a.Hosts, b.Hosts, b.Kind = []string{"a.example"}, []string{"a.example:22"}, "gitea"
			i.Servers = []HostServer{a, b}
		}), "host a.example:22 overlaps a.example"},
		{"bare host overlaps port", with(func(i *Integrations) {
			a, b := okServer(), okServer()
			a.Hosts, b.Hosts, b.Kind = []string{"a.example:22"}, []string{"a.example"}, "gitea"
			i.Servers = []HostServer{a, b}
		}), "host a.example overlaps a.example:22"},
		{"webUrl dot segment", with(func(i *Integrations) {
			s := okServer()
			s.WebURL = "https://git.corp.example/a/../b"
			i.Servers = []HostServer{s}
		}), "web URL must be an absolute http(s) URL without query or fragment"},
		{"webUrl encoded dot segment", with(func(i *Integrations) {
			s := okServer()
			s.WebURL = "https://git.corp.example/%2e%2e/b"
			i.Servers = []HostServer{s}
		}), "web URL must be an absolute http(s) URL without query or fragment"},
		{"apiUrl dot segment", with(func(i *Integrations) {
			s := okServer()
			s.APIURL = "https://git.corp.example/api/./v4"
			i.Servers = []HostServer{s}
		}), "API URL must be an absolute http(s) URL without . or .. segments"},
		{"webUrl userinfo", with(func(i *Integrations) {
			s := okServer()
			s.WebURL = "https://user:pass@git.corp.example"
			i.Servers = []HostServer{s}
		}), userinfoMsg},
		{"apiUrl userinfo", with(func(i *Integrations) {
			s := okServer()
			s.APIURL = "https://tok@git.corp.example/api"
			i.Servers = []HostServer{s}
		}), userinfoMsg},
		{"custom avatar userinfo", with(func(i *Integrations) {
			i.Avatars = Avatars{Provider: "custom", CustomURL: "https://u:p@a.example/{md5}"}
		}), userinfoMsg},
		{"revision link userinfo", with(func(i *Integrations) {
			i.RevisionLinks = []LinkRule{{Name: "a", Pattern: "x", URL: "https://u:p@a.example/{0}"}}
		}), userinfoMsg},
		{"custom avatar too long in runes", with(func(i *Integrations) {
			i.Avatars = Avatars{Provider: "custom", CustomURL: "https://a.example/{md5}" + strings.Repeat("x", 478)}
		}), "avatar URL must be http(s)"},
		{"21 servers", with(func(i *Integrations) { i.Servers = many(21) }), "at most 20 servers"},
		{"bad revision link", with(func(i *Integrations) { i.RevisionLinks = []LinkRule{{Name: "", Pattern: "x", URL: "https://x"}} }), "link name is empty"},
	}
	for _, c := range bad {
		t.Run("rejects "+c.name, func(t *testing.T) {
			_, err := ValidateIntegrations(c.in)
			if c.name == "bad revision link" && (err == nil || err.Error() != c.want) {
				t.Fatalf("err = %v, want exactly %q", err, c.want)
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want containing %q", err, c.want)
			}
		})
	}

	t.Run("20 servers pass", func(t *testing.T) {
		if _, err := ValidateIntegrations(with(func(i *Integrations) { i.Servers = many(20) })); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("cleans hosts and trims webUrl", func(t *testing.T) {
		got, err := ValidateIntegrations(with(func(i *Integrations) {
			s := okServer()
			s.Hosts = []string{" Git.Corp.Example "}
			s.WebURL = "https://git.corp.example/gitlab/"
			s.APIURL = "https://git.corp.example/api/v4"
			i.Servers = []HostServer{s}
		}))
		if err != nil {
			t.Fatal(err)
		}
		if got.Servers[0].Hosts[0] != "git.corp.example" || got.Servers[0].WebURL != "https://git.corp.example/gitlab" {
			t.Fatalf("not cleaned: %+v", got.Servers[0])
		}
	})
	t.Run("empty provider becomes off, slices non-nil", func(t *testing.T) {
		got, err := ValidateIntegrations(Integrations{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Avatars.Provider != "off" || got.Servers == nil || got.Accounts == nil || got.RevisionLinks == nil {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("valid custom avatar and gitea server with port", func(t *testing.T) {
		_, err := ValidateIntegrations(with(func(i *Integrations) {
			i.Avatars = Avatars{Provider: "custom", CustomURL: "https://a.example/{sha256}?s={size}"}
			i.Servers = []HostServer{{Kind: "gitea", Hosts: []string{"git.example:2222"}, WebURL: "http://git.example:3000"}}
		}))
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Run("accounts pass through unchanged", func(t *testing.T) {
		acc := []HostAccount{{Kind: "github", Origin: "https://api.github.com", User: "u", Login: "l"}}
		got, err := ValidateIntegrations(with(func(i *Integrations) { i.Accounts = acc }))
		if err != nil || len(got.Accounts) != 1 || got.Accounts[0] != acc[0] {
			t.Fatalf("got %+v, %v", got.Accounts, err)
		}
	})
}

func TestValidateLinkRules(t *testing.T) {
	good := LinkRule{Name: "a", Pattern: `#(\d+)`, URL: "{RepoWebUrl}/issues/{1}", Enabled: true}
	bad := []struct {
		name string
		in   []LinkRule
		want string
	}{
		{"empty name", []LinkRule{{Name: " ", Pattern: "x", URL: "https://x"}}, "link name is empty"},
		{"duplicate name", []LinkRule{{Name: "Jira", Pattern: "x", URL: "https://x"}, {Name: "jira", Pattern: "y", URL: "https://x"}}, `link name "jira" is used twice`},
		{"bad pattern", []LinkRule{{Name: "a", Pattern: "(", URL: "https://x"}}, `link "a": error parsing regexp`},
		{"empty pattern", []LinkRule{{Name: "a", Pattern: "", URL: "https://x"}}, `link "a": pattern is empty`},
		{"ftp url", []LinkRule{{Name: "a", Pattern: "x", URL: "ftp://x"}}, `link "a": URL must start with`},
		{"group out of range", []LinkRule{{Name: "a", Pattern: `(\d)`, URL: "https://x/{2}"}}, `link "a": {2} but the pattern has 1 group`},
		{"duplicate name shown as typed", []LinkRule{{Name: "Jira", Pattern: "x", URL: "https://x"}, {Name: " JIRA ", Pattern: "y", URL: "https://x"}}, `link name "JIRA" is used twice`},
		{"name too long in runes", []LinkRule{{Name: strings.Repeat("é", 101), Pattern: "x", URL: "https://x"}}, "at most 100"},
		{"name too long", []LinkRule{{Name: strings.Repeat("n", 101), Pattern: "x", URL: "https://x"}}, "at most 100"},
	}
	for _, c := range bad {
		t.Run("rejects "+c.name, func(t *testing.T) {
			_, err := ValidateLinkRules(c.in)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want containing %q", err, c.want)
			}
		})
	}
	t.Run("100 multibyte characters pass", func(t *testing.T) {
		if _, err := ValidateLinkRules([]LinkRule{{Name: strings.Repeat("é", 100), Pattern: "x", URL: "https://x"}}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("rejects 51 rules", func(t *testing.T) {
		var l []LinkRule
		for k := 0; k < 51; k++ {
			g := good
			g.Name = "r" + strings.Repeat("x", k)
			l = append(l, g)
		}
		if _, err := ValidateLinkRules(l); err == nil || !strings.Contains(err.Error(), "at most 50") {
			t.Fatalf("err = %v", err)
		}
		if _, err := ValidateLinkRules(l[:50]); err != nil {
			t.Fatalf("50 rules must pass: %v", err)
		}
	})
	t.Run("valid rule passes, name trimmed, nil gives empty", func(t *testing.T) {
		g := good
		g.Name = " a "
		got, err := ValidateLinkRules([]LinkRule{g})
		if err != nil || got[0].Name != "a" {
			t.Fatalf("got %+v, %v", got, err)
		}
		got, err = ValidateLinkRules(nil)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("nil: got %#v, %v", got, err)
		}
	})
	// Ruling 15: the single-rule validator has no count cap, so a merged
	// global + repository list can be compiled rule by rule.
	t.Run("ValidateLinkRule checks one rule", func(t *testing.T) {
		if _, err := ValidateLinkRule(good); err != nil {
			t.Fatal(err)
		}
		_, err := ValidateLinkRule(LinkRule{Name: "a", Pattern: `(\d)`, URL: "https://x/{2}"})
		if err == nil || !strings.Contains(err.Error(), `link "a": {2} but the pattern has 1 group`) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestValidateRepoIntegrations(t *testing.T) {
	bad := []struct {
		name string
		in   RepoIntegrations
		want string
	}{
		{"unknown type", RepoIntegrations{BuildServer: BuildServerConfig{Type: "x"}}, `unknown build server type "x"`},
		{"azure bad url", RepoIntegrations{BuildServer: BuildServerConfig{Type: "azure", URL: "ftp://dev.azure.com/org"}}, "must be an absolute http(s) URL"},
		{"jenkins without job", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://ci"}}, "needs a job"},
		{"jenkins without url", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", Job: "a"}}, "needs a URL"},
		{"definitions 1,a", RepoIntegrations{BuildServer: BuildServerConfig{Type: "azure", URL: "https://dev.azure.com/o", Project: "p", Definitions: "1,a"}}, "definitions must be numbers separated by commas"},
		{"url not http", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "ftp://ci", Job: "a"}}, "must be an absolute http(s) URL"},
		{"url userinfo", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://u:p@ci", Job: "a"}}, userinfoMsg},
		{"azure url userinfo", RepoIntegrations{BuildServer: BuildServerConfig{Type: "azure", URL: "https://tok@dev.azure.com/o", Project: "p"}}, userinfoMsg},
		{"url with query", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://ci?x=1", Job: "a"}}, "without query or fragment"},
		{"url with fragment", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://ci#x", Job: "a"}}, "without query or fragment"},
		{"jenkins job empty segment", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://ci", Job: "a//b"}}, "Jenkins job must be"},
		{"jenkins job trailing slash", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://ci", Job: "a/"}}, "Jenkins job must be"},
		{"jenkins job dot", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://ci", Job: "a/./b"}}, "Jenkins job must be"},
		{"jenkins job dotdot", RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://ci", Job: "../b"}}, "Jenkins job must be"},
		{"link userinfo", RepoIntegrations{RevisionLinks: []LinkRule{{Name: "a", Pattern: "x", URL: "http://u@a.example"}}}, `link "a": ` + userinfoMsg},
		{"bad link", RepoIntegrations{RevisionLinks: []LinkRule{{Name: "a", Pattern: "(", URL: "https://x"}}}, `link "a": error parsing regexp`},
	}
	for _, c := range bad {
		t.Run("rejects "+c.name, func(t *testing.T) {
			_, err := ValidateRepoIntegrations(c.in)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want containing %q", err, c.want)
			}
		})
	}
	t.Run("valid azure passes", func(t *testing.T) {
		got, err := ValidateRepoIntegrations(RepoIntegrations{BuildServer: BuildServerConfig{Type: "azure", URL: "https://dev.azure.com/org", Project: "p", Definitions: "12, 15"}})
		if err != nil || got.RevisionLinks == nil {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("azure url and project are optional (the Azure remote fills them in)", func(t *testing.T) {
		for _, b := range []BuildServerConfig{
			{Type: "azure"},
			{Type: "azure", URL: "https://dev.azure.com/org"},
			{Type: "azure", Project: "p"},
		} {
			if _, err := ValidateRepoIntegrations(RepoIntegrations{BuildServer: b}); err != nil {
				t.Fatalf("%+v: %v", b, err)
			}
		}
	})
	t.Run("empty and none types pass", func(t *testing.T) {
		for _, ty := range []string{"", "none", "github-actions", "gitlab"} {
			if _, err := ValidateRepoIntegrations(RepoIntegrations{BuildServer: BuildServerConfig{Type: ty}}); err != nil {
				t.Fatalf("type %q: %v", ty, err)
			}
		}
	})
}

func TestRepoIntegrationsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	ri := RepoIntegrations{BuildServer: BuildServerConfig{Type: "jenkins", URL: "https://ci", Job: "a/b"}}
	if err := SaveRepoIntegrations(dir, ri); err != nil {
		t.Fatal(err)
	}
	got, err := LoadRepoIntegrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Integrations.BuildServer != ri.BuildServer || got.ReadOnly || got.Warning != "" {
		t.Fatalf("got %+v", got)
	}
	if got.Integrations.RevisionLinks == nil {
		t.Fatal("RevisionLinks must be non-nil")
	}
}

func TestLoadRepoIntegrationsMissingGivesDefaults(t *testing.T) {
	got, err := LoadRepoIntegrations(t.TempDir())
	if err != nil || got.ReadOnly || got.Integrations.RevisionLinks == nil || got.Integrations.BuildServer != (BuildServerConfig{}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestSaveRepoIntegrationsKeepsValues(t *testing.T) {
	dir := t.TempDir()
	if err := SaveRepo(dir, map[string]json.RawMessage{"tabSize": raw(`"8"`)}); err != nil {
		t.Fatal(err)
	}
	ri := RepoIntegrations{BuildServer: BuildServerConfig{Type: "gitlab"}, RevisionLinks: []LinkRule{{Name: "a", Pattern: "x", URL: "https://x"}}}
	if err := SaveRepoIntegrations(dir, ri); err != nil {
		t.Fatal(err)
	}
	if l, _ := LoadRepo(dir); string(l.Values["tabSize"]) != `"8"` {
		t.Fatalf("values lost after SaveRepoIntegrations: %v", l.Values)
	}
	if err := SaveRepo(dir, map[string]json.RawMessage{"tabSize": raw(`"4"`)}); err != nil {
		t.Fatal(err)
	}
	l, _ := LoadRepo(dir)
	got, _ := LoadRepoIntegrations(dir)
	if string(l.Values["tabSize"]) != `"4"` || got.Integrations.BuildServer.Type != "gitlab" || len(got.Integrations.RevisionLinks) != 1 {
		t.Fatalf("SaveRepo lost integrations: values=%v ri=%+v", l.Values, got.Integrations)
	}
}

func TestRepoFileRemovedOnlyWhenBothEmpty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, RepoFileName)
	exists := func() bool { _, err := os.Stat(path); return err == nil }
	ri := RepoIntegrations{BuildServer: BuildServerConfig{Type: "none"}} // explicit none is not empty
	if err := SaveRepoIntegrations(dir, ri); err != nil {
		t.Fatal(err)
	}
	if err := SaveRepo(dir, map[string]json.RawMessage{}); err != nil {
		t.Fatal(err)
	}
	if !exists() {
		t.Fatal("file removed although integrations are not empty")
	}
	if err := SaveRepoIntegrations(dir, RepoIntegrations{}); err != nil {
		t.Fatal(err)
	}
	if exists() {
		t.Fatal("file kept although values and integrations are both empty")
	}
	// values non-empty, integrations emptied: the file stays.
	if err := SaveRepo(dir, map[string]json.RawMessage{"a": raw(`1`)}); err != nil {
		t.Fatal(err)
	}
	if err := SaveRepoIntegrations(dir, ri); err != nil {
		t.Fatal(err)
	}
	if err := SaveRepoIntegrations(dir, RepoIntegrations{}); err != nil {
		t.Fatal(err)
	}
	if !exists() {
		t.Fatal("file removed although values are not empty")
	}
	if l, _ := LoadRepo(dir); string(l.Values["a"]) != `1` {
		t.Fatalf("values lost: %v", l.Values)
	}
}

func TestRepoIntegrationsCorrupt(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, RepoFileName), []byte("{nope"), 0o644)
	got, err := LoadRepoIntegrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Integrations.RevisionLinks == nil || got.Integrations.BuildServer != (BuildServerConfig{}) || !strings.Contains(got.Warning, "consen.json.corrupt-") {
		t.Fatalf("got %+v", got)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "consen.json.corrupt-*")); len(m) != 1 {
		t.Fatalf("damaged file not moved aside: %v", m)
	}
}

func TestRepoIntegrationsNewerVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, RepoFileName)
	mustWrite(t, path, []byte(`{"version":2,"values":{"a":1},"integrations":{"buildServer":{"type":"jenkins"}}}`), 0o644)
	got, err := LoadRepoIntegrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ReadOnly || got.Integrations.BuildServer.Type != "jenkins" || got.Integrations.RevisionLinks == nil {
		t.Fatalf("got %+v", got)
	}
	if err := SaveRepoIntegrations(dir, RepoIntegrations{}); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("err = %v, want ErrNewerVersion", err)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), `"version":2`) {
		t.Fatal("newer file was rewritten")
	}
	// An unparsable integrations section is ignored, values still read.
	mustWrite(t, path, []byte(`{"version":2,"values":{"a":1},"integrations":"junk"}`), 0o644)
	got, err = LoadRepoIntegrations(dir)
	if err != nil || !got.ReadOnly || got.Integrations.BuildServer != (BuildServerConfig{}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if l, _ := LoadRepo(dir); string(l.Values["a"]) != "1" {
		t.Fatalf("values: %v", l.Values)
	}
}

func TestCustomAvatarURLClearedWhenNotCustom(t *testing.T) {
	for _, p := range []string{"", "off", "initials", "gravatar"} {
		got, err := ValidateIntegrations(Integrations{Avatars: Avatars{Provider: p, CustomURL: "https://u:pw@a.example/{md5}"}})
		if err != nil || got.Avatars.CustomURL != "" {
			t.Fatalf("provider %q: got %+v, %v", p, got.Avatars, err)
		}
	}
	got, err := ValidateIntegrations(Integrations{Avatars: Avatars{Provider: "custom", CustomURL: "https://a.example/{md5}"}})
	if err != nil || got.Avatars.CustomURL != "https://a.example/{md5}" {
		t.Fatalf("custom: got %+v, %v", got.Avatars, err)
	}
}

func TestReplaceIntegrationsKeepsAccounts(t *testing.T) {
	s, _ := newStore(t)
	stored := []HostAccount{{Kind: "github", Origin: "https://api.github.com", User: "", Login: "me"}}
	if err := s.SaveIntegrations(func(i *Integrations) error { i.Accounts = stored; return nil }); err != nil {
		t.Fatal(err)
	}
	clean := Integrations{
		Avatars:  Avatars{Provider: "gravatar"},
		Accounts: []HostAccount{{Kind: "gitlab", Origin: "https://evil.example", Login: "x"}},
	}
	if err := s.ReplaceIntegrations(clean); err != nil {
		t.Fatal(err)
	}
	f, err := s.Peek()
	if err != nil {
		t.Fatal(err)
	}
	if f.Integrations.Avatars.Provider != "gravatar" || len(f.Integrations.Accounts) != 1 || f.Integrations.Accounts[0] != stored[0] {
		t.Fatalf("accounts not kept: %+v", f.Integrations)
	}
	if f.Integrations.Servers == nil || f.Integrations.RevisionLinks == nil {
		t.Fatalf("slices must be non-nil: %+v", f.Integrations)
	}
}

func TestPeekRepoIntegrationsLeavesDamagedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, RepoFileName)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	ri := PeekRepoIntegrations(dir)
	if ri.RevisionLinks == nil || len(ri.RevisionLinks) != 0 {
		t.Errorf("defaults expected, got %#v", ri.RevisionLinks)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "{not json" {
		t.Errorf("a read must leave the damaged file in place: %v %q", err, b)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("nothing may be created beside it: %v", entries)
	}
}
