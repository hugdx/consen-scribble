package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func newBare(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "remote.git")
	r := &Runner{}
	if _, err := r.Run(context.Background(), nil, "init", "-q", "--bare", "-b", "main", dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// cloneOf clones url into a new temp dir and configures identity.
func cloneOf(t *testing.T, url string) *Runner {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	if err := (&Runner{}).Clone(context.Background(), CloneOptions{URL: url, Directory: dir}, nil); err != nil {
		t.Fatal(err)
	}
	r := &Runner{Dir: dir}
	mustGit(t, r, "config", "user.name", "T")
	mustGit(t, r, "config", "user.email", "t@example.com")
	mustGit(t, r, "config", "commit.gpgsign", "false")
	mustGit(t, r, "config", "core.autocrlf", "false")
	return r
}

func TestParsePercent(t *testing.T) {
	cases := map[string]int{
		"Receiving objects:  45% (450/1000)":    45,
		"Resolving deltas: 100% (10/10), done.": 100,
		"Writing objects:  12% (1/8)":           12,
		"remote: Counting objects: 7% (1/14)":   7,
		"From /tmp/x":                           -1,
		"":                                      -1,
		"Receiving objects: 450% (1/1)":         -1,
	}
	for in, want := range cases {
		if got := ParsePercent(in); got != want {
			t.Errorf("ParsePercent(%q)=%d want %d", in, got, want)
		}
	}
}

func TestRemoteManage(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	if l, err := r.ListRemotes(ctx); err != nil || len(l) != 0 {
		t.Fatalf("empty: %v %v", l, err)
	}
	if err := r.AddRemote(ctx, "", "x"); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := r.AddRemote(ctx, "a", " "); err == nil {
		t.Fatal("empty url accepted")
	}
	if err := r.AddRemote(ctx, "origin", "https://example.com/a.git"); err != nil {
		t.Fatal(err)
	}
	if err := r.AddRemote(ctx, "my.fork", "git@example.com:me/a.git"); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r, "config", "remote.origin.pushurl", "ssh://example.com/push.git")
	l, err := r.ListRemotes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []Remote{
		{Name: "my.fork", FetchURL: "git@example.com:me/a.git", PushURL: "git@example.com:me/a.git", FetchRefspecs: []string{"+refs/heads/*:refs/remotes/my.fork/*"}},
		{Name: "origin", FetchURL: "https://example.com/a.git", PushURL: "ssh://example.com/push.git", PushURLSet: true, FetchRefspecs: []string{"+refs/heads/*:refs/remotes/origin/*"}},
	}
	if !reflect.DeepEqual(l, want) {
		t.Fatalf("got %+v", l)
	}
	if err := r.SetRemoteURL(ctx, "origin", "https://example.com/b.git"); err != nil {
		t.Fatal(err)
	}
	l, _ = r.ListRemotes(ctx)
	if l[1].FetchURL != "https://example.com/b.git" {
		t.Fatalf("seturl: %+v", l)
	}
	if err := r.RemoveRemote(ctx, "my.fork"); err != nil {
		t.Fatal(err)
	}
	if l, _ = r.ListRemotes(ctx); len(l) != 1 {
		t.Fatalf("remove: %+v", l)
	}
}

func TestCloneAndPushSetUpstream(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	var lines []string
	if err := a.Push(ctx, PushOptions{SetUpstream: true}, func(l string) { lines = append(lines, l) }); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, a, "rev-parse", "--abbrev-ref", "@{u}"); got != "origin/main" {
		t.Fatalf("upstream=%q", got)
	}
	// new feature branch
	mustGit(t, a, "checkout", "-q", "-b", "feat")
	commitFile(t, a, "g.txt", "2\n", "second")
	if err := a.Push(ctx, PushOptions{Remote: "origin", Branch: "feat", SetUpstream: true, Tags: true}, nil); err != nil {
		t.Fatal(err)
	}
	if out := mustGit(t, &Runner{Dir: bare}, "branch", "--list", "feat"); !strings.Contains(out, "feat") {
		t.Fatalf("bare missing feat: %q", out)
	}
	// force-with-lease after amend
	mustGit(t, a, "commit", "-q", "--amend", "-m", "second v2")
	if err := a.Push(ctx, PushOptions{}, nil); err == nil {
		t.Fatal("non-ff push should fail")
	}
	if err := a.Push(ctx, PushOptions{Force: true}, nil); err != nil {
		t.Fatal(err)
	}
	// clone with branch + depth
	dir := filepath.Join(t.TempDir(), "c2")
	if err := (&Runner{}).Clone(ctx, CloneOptions{URL: bare, Directory: dir, Branch: "feat", Depth: 1}, nil); err != nil {
		t.Fatal(err)
	}
	if b := mustGit(t, &Runner{Dir: dir}, "rev-parse", "--abbrev-ref", "HEAD"); b != "feat" {
		t.Fatalf("branch=%q", b)
	}
}

func TestFetchPrune(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	mustGit(t, a, "push", "-q", "origin", "main", "main:gone")
	b := cloneOf(t, bare)
	if out := mustGit(t, b, "branch", "-r"); !strings.Contains(out, "origin/gone") {
		t.Fatalf("setup: %q", out)
	}
	mustGit(t, a, "push", "-q", "origin", ":gone")
	if err := b.Fetch(ctx, FetchOptions{Prune: true}, nil); err != nil {
		t.Fatal(err)
	}
	if out := mustGit(t, b, "branch", "-r"); strings.Contains(out, "origin/gone") {
		t.Fatalf("not pruned: %q", out)
	}
	if err := b.Fetch(ctx, FetchOptions{Remote: "origin", Tags: true}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPullFastForwardAndConflict(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	mustGit(t, a, "push", "-q", "-u", "origin", "main")
	b := cloneOf(t, bare)

	commitFile(t, a, "f.txt", "a-change\n", "a")
	mustGit(t, a, "push", "-q")
	res, err := b.Pull(ctx, PullOptions{}, nil)
	if err != nil || !res.Success || len(res.Conflicts) != 0 {
		t.Fatalf("ff pull: %+v %v", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(b.Dir, "f.txt")); string(got) != "a-change\n" {
		t.Fatalf("content %q", got)
	}

	// conflicting divergent change
	commitFile(t, a, "f.txt", "a-two\n", "a2")
	mustGit(t, a, "push", "-q")
	commitFile(t, b, "f.txt", "b-two\n", "b2")
	res, err = b.Pull(ctx, PullOptions{Remote: "origin", Branch: "main"}, nil)
	if err != nil {
		t.Fatalf("conflict pull should not error: %v", err)
	}
	if res.Success || !reflect.DeepEqual(res.Conflicts, []string{"f.txt"}) {
		t.Fatalf("res=%+v", res)
	}
	mustGit(t, b, "merge", "--abort")

	// rebase conflict
	res, err = b.Pull(ctx, PullOptions{Mode: "rebase"}, nil)
	if err != nil || res.Success || len(res.Conflicts) != 1 {
		t.Fatalf("rebase res=%+v err=%v", res, err)
	}
}

func TestCancelledContext(t *testing.T) {
	bare := newBare(t)
	a := cloneOf(t, bare)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.Fetch(ctx, FetchOptions{}, nil); err == nil || err.Error() != "operation cancelled" {
		t.Fatalf("fetch: %v", err)
	}
	if _, err := a.Pull(ctx, PullOptions{}, nil); err == nil {
		t.Fatal("pull")
	}
	if err := a.Push(ctx, PushOptions{}, nil); err == nil {
		t.Fatal("push")
	}
	dir := filepath.Join(t.TempDir(), "x")
	if err := a.Clone(ctx, CloneOptions{URL: bare, Directory: dir}, nil); err == nil {
		t.Fatal("clone")
	}
}

func TestAuthHint(t *testing.T) {
	e := &Error{Args: []string{"fetch"}, ExitCode: 128, Stderr: "fatal: could not read Username for 'https://x': terminal prompts disabled"}
	if !IsAuthError(e) || !strings.Contains(AuthHint(e).Error(), "credential helper") {
		t.Fatal("auth hint missing")
	}
	if strings.Contains(AuthHint(e).Error(), "ssh-add") {
		t.Fatal("hint must not mention ssh-add")
	}
	if AuthHint(os.ErrNotExist) != os.ErrNotExist {
		t.Fatal("non-auth must pass through")
	}
}

func TestPullRebaseConfigDetection(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull) // ignore the developer's ~/.gitconfig
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "init")
	ctx := context.Background()
	if r.PullRebaseConfigured(ctx) {
		t.Fatal("nothing configured yet")
	}
	mustGit(t, r, "config", "branch.main.rebase", "true")
	if !r.PullRebaseConfigured(ctx) {
		t.Fatal("branch.main.rebase should be detected")
	}
}

func TestCloneWithSSHKeySavesSSHCommand(t *testing.T) {
	ctx := context.Background()
	src := newTestRepo(t)
	commitFile(t, src, "f.txt", "1\n", "first")
	key := filepath.Join(t.TempDir(), "my key's id")
	if err := os.WriteFile(key, []byte("dummy"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "clone")
	if err := (&Runner{}).Clone(ctx, CloneOptions{URL: src.Dir, Directory: dst, SSHKey: key}, nil); err != nil {
		t.Fatal(err)
	}
	got := mustGit(t, &Runner{Dir: dst}, "config", "--get", "core.sshCommand")
	if got != SSHCommandForKey(key) || !strings.Contains(got, `'\''`) {
		t.Fatalf("core.sshCommand=%q", got)
	}
	// A missing key file is rejected before anything is cloned.
	dst2 := filepath.Join(t.TempDir(), "clone2")
	if err := (&Runner{}).Clone(ctx, CloneOptions{URL: src.Dir, Directory: dst2, SSHKey: key + ".missing"}, nil); err == nil {
		t.Fatal("want error for missing key")
	}
	if _, err := os.Stat(dst2); err == nil {
		t.Fatal("clone dir should not exist")
	}
}

func TestDeleteRemoteBranch(t *testing.T) {
	ctx := context.Background()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	mustGit(t, a, "push", "-q", "-u", "origin", "main")
	mustGit(t, a, "push", "-q", "origin", "main:feat/x", "main:other")
	mustGit(t, a, "fetch", "-q")
	if err := a.DeleteRemoteBranches(ctx, []string{"origin/feat/x", "origin/other"}, nil); err != nil {
		t.Fatal(err)
	}
	if out := mustGit(t, &Runner{Dir: bare}, "branch", "--list", "feat/x", "other"); out != "" {
		t.Fatalf("remote still has branches: %q", out)
	}
	if a.RefExists(ctx, "refs/remotes/origin/feat/x") || a.RefExists(ctx, "refs/remotes/origin/other") {
		t.Fatal("remote-tracking ref not removed")
	}
	if !a.RefExists(ctx, "refs/remotes/origin/main") {
		t.Fatal("origin/main should remain")
	}
	for _, bad := range []string{"origin/HEAD", "nosuch/main", "main"} {
		if err := a.DeleteRemoteBranches(ctx, []string{bad}, nil); err == nil {
			t.Fatalf("DeleteRemoteBranch(%q) should fail", bad)
		}
	}
}

// DefaultRemote is the upstream remote of the current branch, else the only
// configured remote.
func TestDefaultRemoteExported(t *testing.T) {
	isolateGitConfig(t)
	ctx := context.Background()
	r := oneCommit(t)
	mustGit(t, r, "remote", "add", "only", "/o")
	if got := r.DefaultRemote(ctx); got != "only" {
		t.Errorf("single remote: %q", got)
	}
	mustGit(t, r, "remote", "add", "zeta", "/z")
	mustGit(t, r, "config", "branch.main.remote", "zeta")
	mustGit(t, r, "config", "branch.main.merge", "refs/heads/main")
	if got := r.DefaultRemote(ctx); got != "zeta" {
		t.Errorf("upstream remote: %q", got)
	}
}
