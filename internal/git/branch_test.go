package git

import (
	"context"
	"strings"
	"testing"
)

var bctx = context.Background()

// setupConflict: main and feature both change f.txt differently. Checked out: main.
func setupConflict(t *testing.T) *Runner {
	t.Helper()
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "base\n", "base")
	mustGit(t, r, "switch", "-q", "-c", "feature")
	commitFile(t, r, "f.txt", "feature\n", "feature change")
	mustGit(t, r, "switch", "-q", "main")
	commitFile(t, r, "f.txt", "main\n", "main change")
	return r
}

func resolve(t *testing.T, r *Runner, content string) {
	t.Helper()
	writeFile(t, r, "f.txt", content)
	mustGit(t, r, "add", "f.txt")
}

func TestBranchListUpstreamAheadBehind(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1", "one")
	bare := t.TempDir()
	mustGit(t, &Runner{Dir: bare}, "init", "-q", "--bare")
	mustGit(t, r, "remote", "add", "origin", bare)
	mustGit(t, r, "push", "-q", "-u", "origin", "main")
	commitFile(t, r, "a.txt", "2", "two")
	commitFile(t, r, "a.txt", "3", "three")
	// make the remote ahead by one via a second clone
	other := t.TempDir()
	mustGit(t, &Runner{Dir: other}, "clone", "-q", bare, "o")
	or := &Runner{Dir: other + "/o"}
	mustGit(t, or, "config", "user.name", "x")
	mustGit(t, or, "config", "user.email", "x@x")
	commitFile(t, or, "b.txt", "x", "remote only")
	mustGit(t, or, "push", "-q", "origin", "main")
	mustGit(t, r, "fetch", "-q")

	bs, err := r.ListBranches(bctx)
	if err != nil {
		t.Fatal(err)
	}
	var local, remote *Branch
	for i := range bs {
		switch bs[i].Name {
		case "main":
			local = &bs[i]
		case "origin/main":
			remote = &bs[i]
		case "origin/HEAD":
			t.Fatal("origin/HEAD should be skipped")
		}
	}
	if local == nil || remote == nil {
		t.Fatalf("missing branches: %+v", bs)
	}
	if !local.IsCurrent || local.Upstream != "origin/main" || local.Ahead != 2 || local.Behind != 1 {
		t.Fatalf("bad local: %+v", local)
	}
	if !remote.IsRemote || remote.IsCurrent || local.Subject != "three" {
		t.Fatalf("bad remote: %+v", remote)
	}
}

func TestBranchCheckoutRemoteCreatesTracking(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1", "one")
	mustGit(t, r, "switch", "-q", "-c", "topic")
	commitFile(t, r, "a.txt", "2", "two")
	bare := t.TempDir()
	mustGit(t, &Runner{Dir: bare}, "init", "-q", "--bare")
	mustGit(t, r, "remote", "add", "origin", bare)
	mustGit(t, r, "push", "-q", "origin", "topic")
	mustGit(t, r, "switch", "-q", "main")
	mustGit(t, r, "branch", "-q", "-D", "topic")
	mustGit(t, r, "fetch", "-q")
	if err := r.Checkout(bctx, "origin/topic"); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "rev-parse", "--abbrev-ref", "topic@{upstream}"); got != "origin/topic" {
		t.Fatalf("upstream = %q", got)
	}
	// existing local: plain switch
	mustGit(t, r, "switch", "-q", "main")
	if err := r.Checkout(bctx, "origin/topic"); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "branch", "--show-current"); got != "topic" {
		t.Fatalf("current = %q", got)
	}
	// detach on hash
	if err := r.Checkout(bctx, "main"); err != nil {
		t.Fatal(err)
	}
	h := mustGit(t, r, "rev-parse", "HEAD")
	if err := r.Checkout(bctx, h); err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, r, "branch", "--show-current"); got != "" {
		t.Fatalf("expected detached, on %q", got)
	}
}

func TestBranchCreateDeleteRename(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1", "one")
	if err := r.CreateBranch(bctx, "bad name", "", false); err == nil {
		t.Fatal("expected invalid name error")
	}
	if err := r.CreateBranch(bctx, "feat/x", "", true); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "a.txt", "2", "two")
	mustGit(t, r, "switch", "-q", "main")
	if err := r.DeleteBranch(bctx, "feat/x", false); err == nil {
		t.Fatal("expected not-fully-merged error")
	}
	if err := r.RenameBranch(bctx, "feat/x", "feat/y"); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteBranch(bctx, "feat/y", true); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteBranch(bctx, "origin/zzz", false); err == nil {
		t.Fatal("expected error")
	}
}

func TestTagAnnotatedAndLightweight(t *testing.T) {
	r := newTestRepo(t)
	h := commitFile(t, r, "a.txt", "1", "one")
	if err := r.CreateTag(bctx, "light", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.CreateTag(bctx, "ann", h, "release notes"); err != nil {
		t.Fatal(err)
	}
	tags, err := r.ListTags(bctx)
	if err != nil || len(tags) != 2 {
		t.Fatalf("%v %+v", err, tags)
	}
	for _, tg := range tags {
		if tg.Hash != h {
			t.Fatalf("tag %s hash %s want peeled %s", tg.Name, tg.Hash, h)
		}
	}
	if err := r.DeleteTag(bctx, "light"); err != nil {
		t.Fatal(err)
	}
	if tags, _ = r.ListTags(bctx); len(tags) != 1 {
		t.Fatalf("%+v", tags)
	}
}

func TestMergeConflictContinueAndAbort(t *testing.T) {
	r := setupConflict(t)
	res, err := r.Merge(bctx, MergeOptions{Branch: "feature"})
	if err != nil || res.Success || len(res.Conflicts) != 1 || res.Conflicts[0] != "f.txt" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	// continue with unresolved conflicts
	res, err = r.ContinueOperation(bctx)
	if err != nil || res.Success || len(res.Conflicts) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, err := r.SkipOperation(bctx); err == nil {
		t.Fatal("skip on merge must fail")
	}
	resolve(t, r, "merged\n")
	res, err = r.ContinueOperation(bctx)
	if err != nil || !res.Success {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if st, _ := r.RepoState(bctx); st != RepoClean {
		t.Fatalf("state %v", st)
	}

	r2 := setupConflict(t)
	if res, _ := r2.Merge(bctx, MergeOptions{Branch: "feature"}); res.Success {
		t.Fatal("expected conflict")
	}
	if err := r2.AbortOperation(bctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := r2.RepoState(bctx); st != RepoClean {
		t.Fatalf("state %v", st)
	}
	if err := r2.AbortOperation(bctx); err == nil {
		t.Fatal("abort with nothing in progress must fail")
	}
}

func TestMergeOptionsAndError(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1", "one")
	mustGit(t, r, "switch", "-q", "-c", "f")
	commitFile(t, r, "b.txt", "1", "two")
	mustGit(t, r, "switch", "-q", "main")
	res, err := r.Merge(bctx, MergeOptions{Branch: "f", NoFF: true, Message: "custom merge"})
	if err != nil || !res.Success {
		t.Fatalf("%+v %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s"); got != "custom merge" {
		t.Fatalf("subject %q", got)
	}
	if _, err := r.Merge(bctx, MergeOptions{Branch: "nope"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestRebaseConflictSkip(t *testing.T) {
	r := setupConflict(t)
	mustGit(t, r, "switch", "-q", "feature")
	res, err := r.Rebase(bctx, "main")
	if err != nil || res.Success || len(res.Conflicts) == 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if st, _ := r.RepoState(bctx); st != RepoRebasing {
		t.Fatalf("state %v", st)
	}
	res, err = r.SkipOperation(bctx)
	if err != nil || !res.Success {
		t.Fatalf("%+v %v", res, err)
	}
	if st, _ := r.RepoState(bctx); st != RepoClean {
		t.Fatalf("state %v", st)
	}
}

func TestRebaseConflictContinue(t *testing.T) {
	r := setupConflict(t)
	mustGit(t, r, "switch", "-q", "feature")
	if res, _ := r.Rebase(bctx, "main"); res.Success {
		t.Fatal("expected conflict")
	}
	resolve(t, r, "resolved\n")
	res, err := r.ContinueOperation(bctx)
	if err != nil || !res.Success {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestCherryPickAndRevert(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1", "one")
	mustGit(t, r, "switch", "-q", "-c", "f")
	h := commitFile(t, r, "b.txt", "b", "add b")
	mustGit(t, r, "switch", "-q", "main")
	res, err := r.CherryPick(bctx, h)
	if err != nil || !res.Success {
		t.Fatalf("%+v %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s"); got != "add b" {
		t.Fatal(got)
	}
	res, err = r.Revert(bctx, "HEAD")
	if err != nil || !res.Success {
		t.Fatalf("%+v %v", res, err)
	}
	if got := mustGit(t, r, "log", "-1", "--format=%s"); !strings.HasPrefix(got, "Revert") {
		t.Fatal(got)
	}
}

func TestCherryPickConflictAbort(t *testing.T) {
	r := setupConflict(t)
	h := mustGit(t, r, "rev-parse", "feature")
	res, err := r.CherryPick(bctx, h)
	if err != nil || res.Success || len(res.Conflicts) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if st, _ := r.RepoState(bctx); st != RepoCherryPick {
		t.Fatalf("state %v", st)
	}
	resolve(t, r, "cp\n")
	if res, err = r.ContinueOperation(bctx); err != nil || !res.Success {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestRevertConflictAbort(t *testing.T) {
	r := newTestRepo(t)
	h := commitFile(t, r, "f.txt", "one\n", "one")
	commitFile(t, r, "f.txt", "two\n", "two")
	res, err := r.Revert(bctx, h)
	if err != nil || res.Success || len(res.Conflicts) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if err := r.AbortOperation(bctx); err != nil {
		t.Fatal(err)
	}
}

func TestResetTo(t *testing.T) {
	r := newTestRepo(t)
	h := commitFile(t, r, "a.txt", "1", "one")
	commitFile(t, r, "a.txt", "2", "two")
	if err := r.ResetTo(bctx, h, "bogus"); err == nil {
		t.Fatal("expected mode error")
	}
	if err := r.ResetTo(bctx, h, "hard"); err != nil {
		t.Fatal(err)
	}
	if mustGit(t, r, "rev-parse", "HEAD") != h {
		t.Fatal("not reset")
	}
}

func TestStashUntrackedPop(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1", "one")
	if err := r.StashSave(bctx, "", false); err == nil {
		t.Fatal("expected nothing-to-stash error")
	}
	writeFile(t, r, "a.txt", "changed")
	writeFile(t, r, "new.txt", "untracked")
	if err := r.StashSave(bctx, "my stash", true); err != nil {
		t.Fatal(err)
	}
	list, err := r.ListStashes(bctx)
	if err != nil || len(list) != 1 || list[0].Index != 0 || list[0].Ref != "stash@{0}" || !strings.Contains(list[0].Message, "my stash") || list[0].Hash == "" {
		t.Fatalf("%+v %v", list, err)
	}
	res, err := r.StashApply(bctx, 0, true)
	if err != nil || !res.Success {
		t.Fatalf("%+v %v", res, err)
	}
	if list, _ = r.ListStashes(bctx); len(list) != 0 {
		t.Fatal("stash not popped")
	}
	if mustGit(t, r, "status", "--porcelain") == "" {
		t.Fatal("changes not restored")
	}
}

func TestStashApplyConflictAndDrop(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "base\n", "base")
	writeFile(t, r, "f.txt", "stashed\n")
	if err := r.StashSave(bctx, "s", false); err != nil {
		t.Fatal(err)
	}
	commitFile(t, r, "f.txt", "other\n", "other")
	res, err := r.StashApply(bctx, 0, false)
	if err != nil || res.Success || len(res.Conflicts) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	mustGit(t, r, "reset", "-q", "--hard")
	if err := r.StashDrop(bctx, 0); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.ListStashes(bctx); len(list) != 0 {
		t.Fatal("not dropped")
	}
}
