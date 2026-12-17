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

// pullPair returns clones a and b of a bare repo whose main holds f.txt = "1\n".
func pullPair(t *testing.T) (a, b *Runner, bare string) {
	t.Helper()
	bare = newBare(t)
	a = cloneOf(t, bare)
	commitFile(t, a, "f.txt", "1\n", "first")
	mustGit(t, a, "branch", "-M", "main")
	mustGit(t, a, "push", "-q", "-u", "origin", "main")
	b = cloneOf(t, bare)
	return a, b, bare
}

func headOf(t *testing.T, r *Runner) string {
	t.Helper()
	return strings.TrimSpace(mustGit(t, r, "rev-parse", "HEAD"))
}

// divergedPair: a and b both committed a different new file on top of the same base.
func divergedPair(t *testing.T) (a, b *Runner) {
	t.Helper()
	a, b, _ = pullPair(t)
	commitFile(t, a, "g.txt", "g\n", "a-commit")
	mustGit(t, a, "push", "-q")
	commitFile(t, b, "h.txt", "h\n", "b-commit")
	return a, b
}

func TestPullFFOnlyDiverged(t *testing.T) {
	ctx := context.Background()
	_, b := divergedPair(t)
	head := headOf(t, b)
	_, err := b.Pull(ctx, PullOptions{Mode: "ff-only"}, nil)
	if err == nil || !strings.Contains(err.Error(), "Not possible to fast-forward") {
		t.Fatalf("err=%v", err)
	}
	if headOf(t, b) != head {
		t.Fatal("HEAD moved")
	}
	if st, _ := b.RepoState(ctx); st != RepoClean {
		t.Fatalf("state %v", st)
	}

	a, b2, _ := pullPair(t)
	commitFile(t, a, "g.txt", "g\n", "a-commit")
	mustGit(t, a, "push", "-q")
	res, err := b2.Pull(ctx, PullOptions{Mode: "ff-only"}, nil)
	if err != nil || !res.Success {
		t.Fatalf("ff: %+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(b2.Dir, "g.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestPullModes(t *testing.T) {
	ctx := context.Background()
	a, b := divergedPair(t)
	res, err := b.Pull(ctx, PullOptions{Mode: "rebase"}, nil)
	if err != nil || !res.Success || res.InProgress {
		t.Fatalf("rebase: %+v %v", res, err)
	}
	if n := strings.TrimSpace(mustGit(t, b, "rev-list", "--merges", "--count", "HEAD")); n != "0" {
		t.Fatalf("merges %s", n)
	}
	if got := strings.TrimSpace(mustGit(t, b, "rev-parse", "HEAD~1")); got != headOf(t, a) {
		t.Fatalf("HEAD~1 %s want %s", got, headOf(t, a))
	}

	_, b2 := divergedPair(t)
	res, err = b2.Pull(ctx, PullOptions{Mode: "merge"}, nil)
	if err != nil || !res.Success {
		t.Fatalf("merge: %+v %v", res, err)
	}
	if parents := strings.Fields(mustGit(t, b2, "rev-list", "--parents", "-n1", "HEAD")); len(parents) != 3 {
		t.Fatalf("parents %v", parents)
	}

	a3, b3, _ := pullPair(t)
	head := headOf(t, b3)
	commitFile(t, a3, "g.txt", "g\n", "a-commit")
	mustGit(t, a3, "push", "-q")
	res, err = b3.Pull(ctx, PullOptions{Mode: "fetch"}, nil)
	if err != nil || !res.Success {
		t.Fatalf("fetch: %+v %v", res, err)
	}
	if headOf(t, b3) != head {
		t.Fatal("fetch moved HEAD")
	}
	if got := strings.TrimSpace(mustGit(t, b3, "rev-parse", "origin/main")); got != headOf(t, a3) {
		t.Fatalf("origin/main %s", got)
	}
}

func TestPullAutostashConflict(t *testing.T) {
	ctx := context.Background()
	a, b, _ := pullPair(t)
	commitFile(t, a, "f.txt", "2\n", "a2")
	mustGit(t, a, "push", "-q")
	writeFile(t, b, "f.txt", "local\n")
	res, err := b.Pull(ctx, PullOptions{Mode: "merge", Autostash: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success || res.InProgress || !reflect.DeepEqual(res.Conflicts, []string{"f.txt"}) {
		t.Fatalf("res=%+v", res)
	}
	if strings.TrimSpace(mustGit(t, b, "stash", "list")) == "" {
		t.Fatal("stash was not kept")
	}
	if headOf(t, b) != headOf(t, a) {
		t.Fatal("HEAD not at a's commit")
	}

	// without autostash git refuses and keeps the local change
	a2, b2, _ := pullPair(t)
	commitFile(t, a2, "f.txt", "2\n", "a2")
	mustGit(t, a2, "push", "-q")
	writeFile(t, b2, "f.txt", "local\n")
	_, err = b2.Pull(ctx, PullOptions{Mode: "merge"}, nil)
	if err == nil || !strings.Contains(err.Error(), "would be overwritten") {
		t.Fatalf("err=%v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(b2.Dir, "f.txt")); string(got) != "local\n" {
		t.Fatalf("content %q", got)
	}
}

func TestPullFromURLAndPrune(t *testing.T) {
	ctx := context.Background()
	a, b, bare := pullPair(t)
	mustGit(t, a, "push", "-q", "origin", "main:side")
	mustGit(t, b, "fetch", "-q", "origin")
	mustGit(t, a, "push", "-q", "origin", ":side")
	commitFile(t, a, "g.txt", "g\n", "a-commit")
	mustGit(t, a, "push", "-q")

	res, err := b.Pull(ctx, PullOptions{URL: bare, Branch: "main", Prune: true}, nil)
	if err != nil || !res.Success {
		t.Fatalf("url pull: %+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(b.Dir, "g.txt")); err != nil {
		t.Fatal(err)
	}
	res, err = b.Pull(ctx, PullOptions{Remote: "origin", Prune: true, Mode: "fetch"}, nil)
	if err != nil || !res.Success {
		t.Fatalf("fetch prune: %+v %v", res, err)
	}
	if out := mustGit(t, b, "for-each-ref", "refs/remotes/origin/side"); strings.TrimSpace(out) != "" {
		t.Fatalf("side not pruned: %q", out)
	}
	if _, err := b.Pull(ctx, PullOptions{Remote: "origin", URL: bare}, nil); err == nil {
		t.Fatal("remote+url accepted")
	}
	if _, err := b.Pull(ctx, PullOptions{Mode: "sideways"}, nil); err == nil {
		t.Fatal("unknown mode accepted")
	}
	if _, err := b.Pull(ctx, PullOptions{URL: "  "}, nil); err == nil {
		t.Fatal("blank URL accepted")
	}
}

func TestPullRebaseStopsInProgress(t *testing.T) {
	ctx := context.Background()
	a, b, _ := pullPair(t)
	commitFile(t, a, "f.txt", "a-two\n", "a2")
	mustGit(t, a, "push", "-q")
	commitFile(t, b, "f.txt", "b-two\n", "b2")
	res, err := b.Pull(ctx, PullOptions{Mode: "rebase"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Success || !res.InProgress || !reflect.DeepEqual(res.Conflicts, []string{"f.txt"}) {
		t.Fatalf("res=%+v", res)
	}
	if err := b.AbortOperation(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := b.RepoState(ctx); st != RepoClean {
		t.Fatalf("state %v", st)
	}
}

func TestPullDuringMergeInProgressErrors(t *testing.T) {
	ctx := context.Background()
	a, b, _ := pullPair(t)
	commitFile(t, a, "g.txt", "g\n", "a-commit")
	mustGit(t, a, "push", "-q")
	mustGit(t, b, "checkout", "-q", "-b", "side")
	commitFile(t, b, "s.txt", "s\n", "side")
	mustGit(t, b, "checkout", "-q", "main")
	commitFile(t, b, "m.txt", "m\n", "main")
	mustGit(t, b, "merge", "--no-commit", "--no-ff", "side")
	if _, err := b.Pull(ctx, PullOptions{}, nil); err == nil {
		t.Fatal("pull during an unfinished merge reported no error")
	}
}

func TestPullMergeModeOverridesRebaseConfig(t *testing.T) {
	ctx := context.Background()
	_, b := divergedPair(t)
	mustGit(t, b, "config", "pull.rebase", "true")
	res, err := b.Pull(ctx, PullOptions{Mode: "merge"}, nil)
	if err != nil || !res.Success {
		t.Fatalf("merge: %+v %v", res, err)
	}
	if parents := strings.Fields(mustGit(t, b, "rev-list", "--parents", "-n1", "HEAD")); len(parents) != 3 {
		t.Fatalf("not a merge commit: %v", parents)
	}
}

func TestPullWithPreexistingUnmergedFilesReturnsGitsError(t *testing.T) {
	ctx := context.Background()
	a, b, _ := pullPair(t)
	commitFile(t, a, "g.txt", "g\n", "a-commit")
	mustGit(t, a, "push", "-q")
	// A conflicting stash pop leaves unmerged files without any state file.
	writeFile(t, b, "f.txt", "local\n")
	mustGit(t, b, "stash", "push", "-q")
	commitFile(t, b, "f.txt", "other\n", "b-commit")
	_, _ = b.Run(ctx, nil, "stash", "pop")
	if len(mustStatus(t, b).Conflicts) == 0 {
		t.Skip("could not set up unmerged files")
	}
	res, err := b.Pull(ctx, PullOptions{Mode: "merge"}, nil)
	if err == nil {
		t.Fatalf("expected git's error, got res=%+v", res)
	}
	if len(res.Conflicts) != 0 || res.Success {
		t.Fatalf("res=%+v", res)
	}
}
