package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"strings"
	"testing"
)

func onBare(t *testing.T, bare string, args ...string) string {
	t.Helper()
	return mustGit(t, &Runner{Dir: bare}, args...)
}

func bareHas(t *testing.T, bare, ref string) bool {
	t.Helper()
	_, err := (&Runner{Dir: bare}).Run(context.Background(), nil, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// pushFixture is a clone with main pushed and local branches a (fa) and b (fb).
func pushFixture(t *testing.T) (*Runner, string) {
	t.Helper()
	bare := newBare(t)
	a := cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	if err := a.Push(context.Background(), PushOptions{SetUpstream: true}, nil); err != nil {
		t.Fatal(err)
	}
	mustGit(t, a, "checkout", "-q", "-b", "a")
	commitFile(t, a, "fa", "a\n", "fa")
	mustGit(t, a, "checkout", "-q", "main")
	mustGit(t, a, "checkout", "-q", "-b", "b")
	commitFile(t, a, "fb", "b\n", "fb")
	mustGit(t, a, "checkout", "-q", "main")
	return a, bare
}

func TestPushRefspecsTwoBranches(t *testing.T) {
	ctx := context.Background()
	a, bare := pushFixture(t)
	err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{
		{Local: "a", Remote: "x"}, {Local: "b", Remote: "refs/heads/team/y"},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := onBare(t, bare, "rev-parse", "refs/heads/x"), mustGit(t, a, "rev-parse", "a"); got != want {
		t.Fatalf("x=%s want %s", got, want)
	}
	if got, want := onBare(t, bare, "rev-parse", "refs/heads/team/y"), mustGit(t, a, "rev-parse", "b"); got != want {
		t.Fatalf("team/y=%s want %s", got, want)
	}
	if bareHas(t, bare, "refs/heads/a") {
		t.Fatal("refs/heads/a must not exist")
	}
}

func TestPushRefspecForceAndDelete(t *testing.T) {
	ctx := context.Background()
	a, bare := pushFixture(t)
	spec := PushRefspec{Local: "a", Remote: "x"}
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{spec}}, nil); err != nil {
		t.Fatal(err)
	}
	mustGit(t, a, "checkout", "-q", "a")
	mustGit(t, a, "commit", "-q", "--amend", "-m", "fa v2")
	err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{spec}}, nil)
	if err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("want rejected, got %v", err)
	}
	spec.Force = true
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{spec}}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := onBare(t, bare, "rev-parse", "refs/heads/x"), mustGit(t, a, "rev-parse", "a"); got != want {
		t.Fatalf("x=%s want %s", got, want)
	}
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{{Remote: "x", Delete: true}}}, nil); err != nil {
		t.Fatal(err)
	}
	if bareHas(t, bare, "refs/heads/x") {
		t.Fatal("x should be deleted")
	}
	// a commit as the source
	commitFile(t, a, "fa2", "a2\n", "fa2")
	prev := mustGit(t, a, "rev-parse", "HEAD~1")
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{{Local: prev, Remote: "from-commit"}}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := onBare(t, bare, "rev-parse", "refs/heads/from-commit"); got != prev {
		t.Fatalf("from-commit=%s want %s", got, prev)
	}
	// F9: a commit source needs a remote name
	err = a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{{Local: prev}}}, nil)
	if err == nil || err.Error() != "choose the remote branch name to push to" {
		t.Fatalf("commit source without remote name: %v", err)
	}
	if bareHas(t, bare, "refs/heads/"+prev) {
		t.Fatal("must not create a branch named after the hash")
	}
	// force-if-includes on an up-to-date branch
	if err := a.Push(ctx, PushOptions{Branch: "main", Force: true, ForceIfIncludes: true}, nil); err != nil {
		t.Fatal(err)
	}
	// validation
	if err := a.Push(ctx, PushOptions{Refspecs: []PushRefspec{{Delete: true}}}, nil); err == nil || err.Error() != "choose the remote branch to delete" {
		t.Fatalf("delete: %v", err)
	}
	if err := a.Push(ctx, PushOptions{Refspecs: []PushRefspec{{Remote: "z"}}}, nil); err == nil || err.Error() != "choose the local branch or commit to push" {
		t.Fatalf("local: %v", err)
	}
}

func TestPushAllAndTags(t *testing.T) {
	ctx := context.Background()
	a, bare := pushFixture(t)
	mustGit(t, a, "tag", "v1")
	mustGit(t, a, "tag", "-a", "v2", "-m", "two")
	if err := a.Push(ctx, PushOptions{Remote: "origin", AllBranches: true}, nil); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"main", "a", "b"} {
		if !bareHas(t, bare, "refs/heads/"+h) {
			t.Fatalf("missing %s", h)
		}
	}
	if bareHas(t, bare, "refs/tags/v1") || bareHas(t, bare, "refs/tags/v2") {
		t.Fatal("--all must not push tags")
	}
	if err := a.Push(ctx, PushOptions{Remote: "origin", TagName: "v1"}, nil); err != nil {
		t.Fatal(err)
	}
	if !bareHas(t, bare, "refs/tags/v1") || bareHas(t, bare, "refs/tags/v2") {
		t.Fatal("only v1 expected")
	}
	if err := a.Push(ctx, PushOptions{Remote: "origin", AllTags: true}, nil); err != nil {
		t.Fatal(err)
	}
	if !bareHas(t, bare, "refs/tags/v2") {
		t.Fatal("v2 expected")
	}
	for _, o := range []PushOptions{
		{AllBranches: true, TagName: "v1"},
		{Branch: "a", AllTags: true},
		{RecurseSubmodules: "yes"},
		{TagName: "  "},
	} {
		snap := onBare(t, bare, "for-each-ref")
		if err := a.Push(ctx, o, nil); err == nil {
			t.Fatalf("%+v should fail", o)
		}
		if onBare(t, bare, "for-each-ref") != snap {
			t.Fatalf("%+v changed the remote", o)
		}
	}
	if err := a.Push(ctx, PushOptions{Branch: "a", RecurseSubmodules: "check"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPushQuickUsesGitDefault(t *testing.T) {
	ctx := context.Background()
	setup := func(def string) (*Runner, string) {
		bare := newBare(t)
		a := cloneOf(t, bare)
		commitFile(t, a, "f.txt", "1\n", "first")
		mustGit(t, a, "branch", "-M", "main")
		if err := a.Push(ctx, PushOptions{SetUpstream: true}, nil); err != nil {
			t.Fatal(err)
		}
		mustGit(t, a, "config", "push.default", def)
		mustGit(t, a, "checkout", "-q", "-b", "feat", "origin/main")
		commitFile(t, a, "g.txt", "2\n", "feat")
		return a, bare
	}
	a, bare := setup("upstream")
	if err := a.Push(ctx, PushOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := onBare(t, bare, "rev-parse", "refs/heads/main"), mustGit(t, a, "rev-parse", "HEAD"); got != want {
		t.Fatalf("main=%s want %s", got, want)
	}
	if bareHas(t, bare, "refs/heads/feat") {
		t.Fatal("feat must not exist on the remote")
	}
	a, bare = setup("simple")
	before := onBare(t, bare, "rev-parse", "refs/heads/main")
	err := a.Push(ctx, PushOptions{}, nil)
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("want git's refusal, got %v", err)
	}
	if onBare(t, bare, "rev-parse", "refs/heads/main") != before {
		t.Fatal("main moved")
	}
}

func TestPushNoUpstreamSetsUpstream(t *testing.T) {
	ctx := context.Background()
	a, _ := pushFixture(t)
	mustGit(t, a, "checkout", "-q", "-b", "topic")
	commitFile(t, a, "t", "t\n", "topic")
	if err := a.Push(ctx, PushOptions{SetUpstream: true}, nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, a, "rev-parse", "--abbrev-ref", "topic@{u}"); got != "origin/topic" {
		t.Fatalf("upstream=%q", got)
	}
	mustGit(t, a, "checkout", "-q", "--detach")
	if err := a.Push(ctx, PushOptions{}, nil); err == nil || !strings.Contains(err.Error(), "detached") {
		t.Fatalf("detached: %v", err)
	}
}

func TestPushUnicodeRemote(t *testing.T) {
	ctx := context.Background()
	a, bare := pushFixture(t)
	if err := a.RenameRemote(ctx, "origin", "ü-fork"); err != nil {
		t.Fatal(err)
	}
	mustGit(t, a, "checkout", "-q", "-b", "uni")
	commitFile(t, a, "u", "u\n", "uni")
	if err := a.Push(ctx, PushOptions{SetUpstream: true}, nil); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, a, "rev-parse", "--abbrev-ref", "uni@{u}"); got != "ü-fork/uni" {
		t.Fatalf("upstream=%q", got)
	}
	mustGit(t, a, "tag", "v1")
	if err := a.PushTag(ctx, "ü-fork", "v1", nil); err != nil {
		t.Fatal(err)
	}
	if !bareHas(t, bare, "refs/tags/v1") {
		t.Fatal("v1 missing")
	}
}

func TestPushHeadForceKeepsLease(t *testing.T) {
	ctx := context.Background()
	a, bare := pushFixture(t)
	mustGit(t, a, "checkout", "-q", "a")
	row := PushRefspec{Local: "HEAD"}
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{row}}, nil); err != nil {
		t.Fatal(err)
	}
	mustGit(t, a, "commit", "-q", "--amend", "-m", "fa v2")
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{row}}, nil); err == nil {
		t.Fatal("unforced HEAD push should be rejected")
	}
	row.Force = true
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{row}}, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := onBare(t, bare, "rev-parse", "refs/heads/a"), mustGit(t, a, "rev-parse", "a"); got != want {
		t.Fatalf("a=%s want %s", got, want)
	}
	mustGit(t, a, "checkout", "-q", "--detach")
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{row}}, nil); err == nil {
		t.Fatal("detached HEAD without remote name must fail")
	}
}

func TestPushFullTagSourceGoesToTags(t *testing.T) {
	ctx := context.Background()
	a, bare := pushFixture(t)
	mustGit(t, a, "tag", "v1")
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{{Local: "refs/tags/v1", Remote: "rel"}}}, nil); err != nil {
		t.Fatal(err)
	}
	if !bareHas(t, bare, "refs/tags/rel") || bareHas(t, bare, "refs/heads/rel") {
		t.Fatal("expected refs/tags/rel only")
	}
}

func TestPushPlusNamedBranchIsNotForced(t *testing.T) {
	ctx := context.Background()
	a, bare := pushFixture(t)
	mustGit(t, a, "checkout", "-q", "-b", "+foo")
	commitFile(t, a, "p", "p\n", "plus")
	if err := a.Push(ctx, PushOptions{Remote: "origin", Branch: "+foo"}, nil); err != nil {
		t.Fatal(err)
	}
	mustGit(t, a, "commit", "-q", "--amend", "-m", "plus v2")
	if err := a.Push(ctx, PushOptions{Remote: "origin", Branch: "+foo"}, nil); err == nil {
		t.Fatal("Branch +foo must not force")
	}
	err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{{Local: "+foo", Remote: "plus"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mustGit(t, a, "commit", "-q", "--amend", "-m", "plus v3")
	if err := a.Push(ctx, PushOptions{Remote: "origin", Refspecs: []PushRefspec{{Local: "+foo", Remote: "plus"}}}, nil); err == nil {
		t.Fatal("refspec row +foo must not force")
	}
	if !bareHas(t, bare, "refs/heads/+foo") || !bareHas(t, bare, "refs/heads/plus") {
		t.Fatal("expected +foo and plus on the remote")
	}
}

func TestPushPlusNamedCurrentBranchNoTargetIsNotForced(t *testing.T) {
	ctx := context.Background()
	a, bare := pushFixture(t)
	mustGit(t, a, "checkout", "-q", "-b", "+foo")
	commitFile(t, a, "p", "p\n", "plus")
	if err := a.Push(ctx, PushOptions{Remote: "origin", SetUpstream: true}, nil); err != nil {
		t.Fatal(err)
	}
	if !bareHas(t, bare, "refs/heads/+foo") {
		t.Fatal("expected +foo on the remote")
	}
	mustGit(t, a, "commit", "-q", "--amend", "-m", "plus v2")
	if err := a.Push(ctx, PushOptions{Remote: "origin", SetUpstream: true}, nil); err == nil {
		t.Fatal("quick push of +foo must not force")
	}
}
