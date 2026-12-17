package gittests

import (
	. "consen-scribble/internal/git"

	"consen-scribble/internal/cmdlog"

	"context"
	"strconv"
	"strings"
	"testing"
)

// prFixture is a bare "GitHub" with main at c1, plus a clone to fetch into.
type prFixture struct {
	bare  string
	br    *Runner // runs git inside the bare repository
	clone *Runner
	pub   *Runner // a second clone used to create commits
	c1    string
}

func newPRFixture(t *testing.T) *prFixture {
	t.Helper()
	isolateGitConfig(t)
	bare := newBare(t)
	pub := cloneOf(t, bare)
	c1 := commitFile(t, pub, "f.txt", "1\n", "first")
	mustGit(t, pub, "branch", "-M", "main")
	mustGit(t, pub, "push", "-q", "-u", "origin", "main")
	f := &prFixture{bare: bare, br: &Runner{Dir: bare}, clone: cloneOf(t, bare), pub: pub, c1: strings.TrimSpace(c1)}
	return f
}

func (f *prFixture) setPull(t *testing.T, n int, hash string) {
	t.Helper()
	mustGit(t, f.br, "update-ref", "refs/pull/"+strconv.Itoa(n)+"/head", hash)
}

func TestFetchPullRequestCreatesBranch(t *testing.T) {
	f := newPRFixture(t)
	f.setPull(t, 7, f.c1)
	if err := f.clone.FetchPullRequest(context.Background(), "origin", 7, "pr/7", nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, f.clone, "rev-parse", "pr/7"); got != f.c1 {
		t.Fatalf("pr/7 = %s, want %s", got, f.c1)
	}
}

func TestFetchPullRequestFastForward(t *testing.T) {
	f := newPRFixture(t)
	f.setPull(t, 7, f.c1)
	ctx := context.Background()
	if err := f.clone.FetchPullRequest(ctx, "origin", 7, "pr/7", nil); err != nil {
		t.Fatal(err)
	}
	c2 := strings.TrimSpace(commitFile(t, f.pub, "g.txt", "2\n", "second"))
	mustGit(t, f.pub, "push", "-q", "origin", "main")
	f.setPull(t, 7, c2)
	if err := f.clone.FetchPullRequest(ctx, "origin", 7, "pr/7", nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, f.clone, "rev-parse", "pr/7"); got != c2 {
		t.Fatalf("pr/7 = %s, want %s", got, c2)
	}
}

func TestFetchPullRequestRefusesNonFastForward(t *testing.T) {
	f := newPRFixture(t)
	f.setPull(t, 7, f.c1)
	ctx := context.Background()
	c2 := strings.TrimSpace(commitFile(t, f.pub, "g.txt", "2\n", "second"))
	mustGit(t, f.pub, "push", "-q", "origin", "main")
	f.setPull(t, 7, c2)
	if err := f.clone.FetchPullRequest(ctx, "origin", 7, "pr/7", nil); err != nil {
		t.Fatal(err)
	}
	// An unrelated history: the pull request was force-pushed to it.
	mustGit(t, f.pub, "checkout", "-q", "--orphan", "other")
	mustGit(t, f.pub, "rm", "-rqf", ".")
	other := strings.TrimSpace(commitFile(t, f.pub, "o.txt", "o\n", "unrelated"))
	mustGit(t, f.pub, "push", "-q", "origin", "other")
	f.setPull(t, 7, other)

	err := f.clone.FetchPullRequest(ctx, "origin", 7, "pr/7", nil)
	if err == nil || !(strings.Contains(err.Error(), "non-fast-forward") || strings.Contains(err.Error(), "rejected")) {
		t.Fatalf("err = %v", err)
	}
	if got := mustGit(t, f.clone, "rev-parse", "pr/7"); got != c2 {
		t.Fatalf("pr/7 moved to %s, want %s", got, c2)
	}
}

func TestFetchPullRequestFromURL(t *testing.T) {
	f := newPRFixture(t)
	f.setPull(t, 7, f.c1)
	fresh := newTestRepo(t)
	if err := fresh.FetchPullRequest(context.Background(), f.bare, 7, "pr/7", nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, fresh, "rev-parse", "pr/7"); got != f.c1 {
		t.Fatalf("pr/7 = %s, want %s", got, f.c1)
	}
}

func TestFetchPullRequestBadBranch(t *testing.T) {
	f := newPRFixture(t)
	f.setPull(t, 7, f.c1)
	cmdlog.Clear()
	for _, b := range []string{"-x", "a..b", "", "a b"} {
		err := f.clone.FetchPullRequest(context.Background(), "origin", 7, b, nil)
		if err == nil {
			t.Errorf("branch %q accepted", b)
		} else if b != "" && !strings.Contains(err.Error(), "invalid branch name") {
			t.Errorf("branch %q: err = %v", b, err)
		}
	}
	if es := logFor(f.clone.Dir, "fetch"); len(es) != 0 {
		t.Fatalf("git fetch ran: %+v", es)
	}
}

func TestFetchPullRequestBadNumber(t *testing.T) {
	f := newPRFixture(t)
	cmdlog.Clear()
	for _, n := range []int{0, -3} {
		err := f.clone.FetchPullRequest(context.Background(), "origin", n, "pr/x", nil)
		if err == nil || !strings.Contains(err.Error(), "invalid pull request number") {
			t.Errorf("number %d: err = %v", n, err)
		}
	}
	if es := logFor(f.clone.Dir, "fetch"); len(es) != 0 {
		t.Fatalf("git fetch ran: %+v", es)
	}
}
