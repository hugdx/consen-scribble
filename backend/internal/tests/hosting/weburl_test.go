package hostingtests

import (
	. "consen-scribble/internal/hosting"

	"errors"
	"strings"
	"testing"
)

func repoOf(t *testing.T, in string) Repo {
	t.Helper()
	r, ok := detect(t, in, nil)
	if !ok {
		t.Fatalf("%q not hosted", in)
	}
	return r
}

func TestWebURLTable(t *testing.T) {
	gh := repoOf(t, "https://github.com/o/r")
	gl := repoOf(t, "https://gitlab.com/g/s/p")
	bb := repoOf(t, "https://bitbucket.org/w/r")
	gt := repoOf(t, "https://codeberg.org/o/r")
	az := repoOf(t, "https://dev.azure.com/org/proj/_git/repo")
	file := func(line int) WebTarget { return WebTarget{Kind: "file", Ref: "abc", Path: "src/a b.go", Line: line} }
	cases := []struct {
		name string
		r    Repo
		t    WebTarget
		want string
	}{
		{"gh repo", gh, WebTarget{Kind: "repo"}, "https://github.com/o/r"},
		{"gl repo", gl, WebTarget{Kind: "repo"}, "https://gitlab.com/g/s/p"},
		{"bb repo", bb, WebTarget{Kind: "repo"}, "https://bitbucket.org/w/r"},
		{"gt repo", gt, WebTarget{Kind: "repo"}, "https://codeberg.org/o/r"},
		{"az repo", az, WebTarget{Kind: "repo"}, "https://dev.azure.com/org/proj/_git/repo"},

		{"gh commit", gh, WebTarget{Kind: "commit", Ref: "abc"}, "https://github.com/o/r/commit/abc"},
		{"gl commit", gl, WebTarget{Kind: "commit", Ref: "abc"}, "https://gitlab.com/g/s/p/-/commit/abc"},
		{"bb commit", bb, WebTarget{Kind: "commit", Ref: "abc"}, "https://bitbucket.org/w/r/commits/abc"},
		{"gt commit", gt, WebTarget{Kind: "commit", Ref: "abc"}, "https://codeberg.org/o/r/commit/abc"},
		{"az commit", az, WebTarget{Kind: "commit", Ref: "abc"}, "https://dev.azure.com/org/proj/_git/repo/commit/abc"},

		{"gh branch", gh, WebTarget{Kind: "branch", Ref: "feature/x"}, "https://github.com/o/r/tree/feature/x"},
		{"gh branch utf8", gh, WebTarget{Kind: "branch", Ref: "feature/ố x"}, "https://github.com/o/r/tree/feature/%E1%BB%91%20x"},
		{"gl branch", gl, WebTarget{Kind: "branch", Ref: "feature/x"}, "https://gitlab.com/g/s/p/-/tree/feature/x"},
		{"bb branch", bb, WebTarget{Kind: "branch", Ref: "feature/x"}, "https://bitbucket.org/w/r/branch/feature/x"},
		{"gt branch", gt, WebTarget{Kind: "branch", Ref: "feature/x"}, "https://codeberg.org/o/r/src/branch/feature/x"},
		{"az branch", az, WebTarget{Kind: "branch", Ref: "feature/x"}, "https://dev.azure.com/org/proj/_git/repo?version=GBfeature%2Fx"},

		{"gh tag", gh, WebTarget{Kind: "tag", Ref: "v1"}, "https://github.com/o/r/releases/tag/v1"},
		{"gl tag", gl, WebTarget{Kind: "tag", Ref: "v1"}, "https://gitlab.com/g/s/p/-/tags/v1"},
		{"bb tag", bb, WebTarget{Kind: "tag", Ref: "v1"}, "https://bitbucket.org/w/r/src/v1"},
		{"gt tag", gt, WebTarget{Kind: "tag", Ref: "v1"}, "https://codeberg.org/o/r/src/tag/v1"},
		{"az tag", az, WebTarget{Kind: "tag", Ref: "v1"}, "https://dev.azure.com/org/proj/_git/repo?version=GTv1"},

		{"gh file", gh, file(7), "https://github.com/o/r/blob/abc/src/a%20b.go#L7"},
		{"gh file no line", gh, file(0), "https://github.com/o/r/blob/abc/src/a%20b.go"},
		{"gl file", gl, file(7), "https://gitlab.com/g/s/p/-/blob/abc/src/a%20b.go#L7"},
		{"bb file", bb, file(7), "https://bitbucket.org/w/r/src/abc/src/a%20b.go#lines-7"},
		{"gt file", gt, file(7), "https://codeberg.org/o/r/src/commit/abc/src/a%20b.go#L7"},
		{"az file", az, file(7), "https://dev.azure.com/org/proj/_git/repo?path=%2Fsrc%2Fa+b.go&version=GCabc&line=7&lineEnd=7&lineStartColumn=1&lineEndColumn=1"},
		{"az file no line", az, file(0), "https://dev.azure.com/org/proj/_git/repo?path=%2Fsrc%2Fa+b.go&version=GCabc"},

		{"gh pulls", gh, WebTarget{Kind: "pulls"}, "https://github.com/o/r/pulls"},
		{"gl pulls", gl, WebTarget{Kind: "pulls"}, "https://gitlab.com/g/s/p/-/merge_requests"},
		{"bb pulls", bb, WebTarget{Kind: "pulls"}, "https://bitbucket.org/w/r/pull-requests"},
		{"gt pulls", gt, WebTarget{Kind: "pulls"}, "https://codeberg.org/o/r/pulls"},
		{"az pulls", az, WebTarget{Kind: "pulls"}, "https://dev.azure.com/org/proj/_git/repo/pullrequests"},

		{"gh new", gh, WebTarget{Kind: "newPullRequest", Ref: "feat", Base: "main"}, "https://github.com/o/r/compare/main...feat?expand=1"},
		{"gh new no base", gh, WebTarget{Kind: "newPullRequest", Ref: "feat"}, "https://github.com/o/r/compare/feat?expand=1"},
		{"gl new", gl, WebTarget{Kind: "newPullRequest", Ref: "feat", Base: "main"}, "https://gitlab.com/g/s/p/-/merge_requests/new?merge_request%5Bsource_branch%5D=feat&merge_request%5Btarget_branch%5D=main"},
		{"gl new no base", gl, WebTarget{Kind: "newPullRequest", Ref: "feat"}, "https://gitlab.com/g/s/p/-/merge_requests/new?merge_request%5Bsource_branch%5D=feat"},
		{"bb new", bb, WebTarget{Kind: "newPullRequest", Ref: "feat", Base: "main"}, "https://bitbucket.org/w/r/pull-requests/new?source=feat&dest=main"},
		{"bb new no base", bb, WebTarget{Kind: "newPullRequest", Ref: "feat"}, "https://bitbucket.org/w/r/pull-requests/new?source=feat"},
		{"gt new", gt, WebTarget{Kind: "newPullRequest", Ref: "feat", Base: "main"}, "https://codeberg.org/o/r/compare/main...feat"},
		{"gt new no base", gt, WebTarget{Kind: "newPullRequest", Ref: "feat"}, "https://codeberg.org/o/r/compare/feat"},
		{"az new", az, WebTarget{Kind: "newPullRequest", Ref: "feat/x", Base: "main"}, "https://dev.azure.com/org/proj/_git/repo/pullrequestcreate?sourceRef=feat%2Fx&targetRef=main"},
		{"az new no base", az, WebTarget{Kind: "newPullRequest", Ref: "feat"}, "https://dev.azure.com/org/proj/_git/repo/pullrequestcreate?sourceRef=feat"},
	}
	for _, c := range cases {
		got, err := WebURL(c.r, c.t)
		if err != nil || got != c.want {
			t.Errorf("%s:\n got %q (%v)\nwant %q", c.name, got, err, c.want)
		}
	}
}

func TestWebURLErrors(t *testing.T) {
	gh := repoOf(t, "https://github.com/o/r")
	cases := []struct {
		t    WebTarget
		want string
	}{
		{WebTarget{Kind: "commit"}, "missing ref for a commit link"},
		{WebTarget{Kind: "branch"}, "missing ref for a branch link"},
		{WebTarget{Kind: "tag"}, "missing ref for a tag link"},
		{WebTarget{Kind: "newPullRequest"}, "missing ref for a newPullRequest link"},
		{WebTarget{Kind: "file", Path: "a"}, "missing ref for a file link"},
		{WebTarget{Kind: "file", Ref: "abc"}, "missing path for a file link"},
		{WebTarget{Kind: "x"}, `unknown link kind "x"`},
	}
	for _, c := range cases {
		if _, err := WebURL(gh, c.t); err == nil || err.Error() != c.want {
			t.Errorf("%+v: got %v, want %q", c.t, err, c.want)
		}
	}
	if _, err := WebURL(Repo{}, WebTarget{Kind: "repo"}); err == nil {
		t.Error("a repo without a web address must fail")
	}
}

func TestCheckBrowserURL(t *testing.T) {
	for _, u := range []string{"https://a.b/c?d#e", "http://localhost:8080/x"} {
		if err := CheckBrowserURL(u); err != nil {
			t.Errorf("%q: %v", u, err)
		}
	}
	long := "https://a.b/" + strings.Repeat("a", 9000)
	for _, u := range []string{"javascript:alert(1)", "file:///etc/passwd", "https://", "https://a b.c/", "https://a.b/\n", "data:text/html,x", "vbscript:x", long, "//a.b/c", "", "https://a.b/\x7f", "https://a.b/\u00a0x"} {
		if err := CheckBrowserURL(u); err == nil {
			t.Errorf("%.40q: want an error", u)
		}
	}
}

func TestOpenerSafe(t *testing.T) {
	in := "https://h/a$b(c)~d!e*f;g?q=[x]#{y}"
	got := OpenerSafe(in)
	if want := "https://h/a%24b%28c%29%7Ed%21e%2Af%3Bg?q=%5Bx%5D#%7By%7D"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if err := CheckOpenable(got); err != nil {
		t.Errorf("encoded URL must be openable: %v", err)
	}
	if err := CheckOpenable(in); !errors.Is(err, ErrOpenerRefuses) {
		t.Errorf("raw URL must be refused: %v", err)
	}
	same := "https://github.com/o/r/tree/feature/%E1%BB%91%20x"
	if got := OpenerSafe(same); got != same {
		t.Errorf("unchanged expected, got %q", got)
	}
	mixed := OpenerSafe("https://h/a~b/ố?q=^\"x\"")
	if want := "https://h/a%7Eb/%E1%BB%91?q=%5E%22x%22"; mixed != want {
		t.Errorf("mixed unsafe and non-ASCII: got %q, want %q", mixed, want)
	}
	if err := CheckOpenable("https://h/a~b/ố"); err == nil {
		t.Errorf("raw mixed URL is refused")
	}
	if err := CheckOpenable(OpenerSafe("https://h/a~b/ố")); err != nil {
		t.Errorf("https://h/a~b/ố must pass CheckOpenable once made safe: %v", err)
	}
	if err := CheckOpenable("https://[::1]:8080/x"); !errors.Is(err, ErrOpenerRefuses) {
		t.Errorf("IPv6 literal: %v", err)
	}
	if err := CheckOpenable("javascript:alert(1)"); err == nil || errors.Is(err, ErrOpenerRefuses) {
		t.Errorf("a bad scheme is CheckBrowserURL's error: %v", err)
	}
}
