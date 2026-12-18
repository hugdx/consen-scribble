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

// twoBranches: main has a.txt "1\n2\n3\n" and b.txt "b\n"; branch other changes
// a.txt line 3 to "3o". The repository is left on main.
func twoBranches(t *testing.T) *Runner {
	t.Helper()
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1\n2\n3\n", "c1")
	commitFile(t, r, "b.txt", "b\n", "c1b")
	mustGit(t, r, "switch", "-q", "-c", "other")
	commitFile(t, r, "a.txt", "1\n2\n3o\n", "o1")
	mustGit(t, r, "switch", "-q", "main")
	return r
}

func readRepoFile(t *testing.T, r *Runner, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.Dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func stashCount(t *testing.T, r *Runner) int {
	t.Helper()
	out := mustGit(t, r, "stash", "list")
	if out == "" {
		return 0
	}
	return len(strings.Split(out, "\n"))
}

func TestCheckoutWithMerge(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	writeFile(t, r, "a.txt", "1x\n2\n3\n")
	if err := r.Checkout(bctx, "other"); err == nil {
		t.Fatal("plain checkout should be refused by git")
	}
	res, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "merge"})
	if err != nil || !res.Success {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "other" {
		t.Fatalf("branch %q", b)
	}
	if got := readRepoFile(t, r, "a.txt"); got != "1x\n2\n3o\n" {
		t.Fatalf("a.txt %q", got)
	}

	// Conflict: the result is not a success. Git before 2.55 stashes nothing;
	// 2.55+ keeps the local changes in one stash entry of its own.
	mustGit(t, r, "checkout", "-q", "--", "a.txt")
	mustGit(t, r, "switch", "-q", "main")
	writeFile(t, r, "a.txt", "1\n2\nmine\n")
	res, err = r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "merge"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Success || res.InProgress || !reflect.DeepEqual(res.Conflicts, []string{"a.txt"}) {
		t.Fatalf("res=%+v", res)
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "other" {
		t.Fatalf("branch %q", b)
	}
	if st, _ := r.RepoState(bctx); st != RepoClean {
		t.Fatalf("state %v", st)
	}
	wantStash := 0
	if r.VersionAtLeast(bctx, 2, 55) {
		wantStash = 1
	}
	if n := stashCount(t, r); n != wantStash {
		t.Fatalf("stash entries = %d, want %d (merge mode must not stash by itself)", n, wantStash)
	}
}

func TestCheckoutWithStash(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	writeFile(t, r, "b.txt", "local\n")
	res, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "stash"})
	if err != nil || !res.Success {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "other" {
		t.Fatalf("branch %q", b)
	}
	if got := readRepoFile(t, r, "b.txt"); got != "b\n" {
		t.Fatalf("b.txt %q", got)
	}
	list := mustGit(t, r, "stash", "list")
	if stashCount(t, r) != 1 || !strings.Contains(list, "Auto stash before checkout of other") {
		t.Fatalf("stash list %q", list)
	}

	// Pop after switching.
	r = twoBranches(t)
	writeFile(t, r, "b.txt", "local\n")
	res, err = r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "stash", PopStash: true})
	if err != nil || !res.Success || res.InProgress || len(res.Conflicts) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if got := readRepoFile(t, r, "b.txt"); got != "local\n" {
		t.Fatalf("b.txt %q", got)
	}
	if stashCount(t, r) != 0 {
		t.Fatal("stash should be empty after pop")
	}

	// Pop conflicts: success with conflicts, the stash stays.
	r = twoBranches(t)
	writeFile(t, r, "a.txt", "1\n2\nmine\n")
	res, err = r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "stash", PopStash: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success || res.InProgress || !reflect.DeepEqual(res.Conflicts, []string{"a.txt"}) {
		t.Fatalf("res=%+v", res)
	}
	if stashCount(t, r) != 1 {
		t.Fatal("stash must be kept on a conflicting pop")
	}

	// Switch fails: the stash is popped back.
	r = twoBranches(t)
	mustGit(t, r, "switch", "-q", "other")
	commitFile(t, r, "new.txt", "tracked on other\n", "o2")
	mustGit(t, r, "switch", "-q", "main")
	writeFile(t, r, "new.txt", "untracked\n")
	writeFile(t, r, "b.txt", "local\n")
	_, err = r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "stash"})
	if err == nil || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("err=%v", err)
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "main" {
		t.Fatalf("branch %q", b)
	}
	if got := readRepoFile(t, r, "b.txt"); got != "local\n" {
		t.Fatalf("b.txt %q", got)
	}
	if stashCount(t, r) != 0 {
		t.Fatal("stash should be empty after restore")
	}

	// Nothing to stash: behaves like keep.
	r = twoBranches(t)
	res, err = r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "stash"})
	if err != nil || !res.Success || stashCount(t, r) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestCheckoutWithResetAndKeep(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	writeFile(t, r, "a.txt", "changed\n")
	writeFile(t, r, "u.txt", "untracked\n")
	res, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "reset"})
	if err != nil || !res.Success {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "other" {
		t.Fatalf("branch %q", b)
	}
	if got := readRepoFile(t, r, "a.txt"); got != "1\n2\n3o\n" {
		t.Fatalf("a.txt %q", got)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "u.txt")); err != nil {
		t.Fatal("untracked file must survive")
	}

	writeFile(t, r, "b.txt", "kept\n")
	res, err = r.CheckoutWith(bctx, CheckoutOptions{Ref: "main", LocalChanges: "keep"})
	if err != nil || !res.Success {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if got := readRepoFile(t, r, "b.txt"); got != "kept\n" {
		t.Fatalf("b.txt %q", got)
	}

	// Remote-tracking target creates a tracking local branch.
	bare := newBare(t)
	src := cloneOf(t, bare)
	commitFile(t, src, "f.txt", "f\n", "f1")
	mustGit(t, src, "push", "-q", "origin", "HEAD:refs/heads/feat")
	mustGit(t, src, "push", "-q", "origin", "HEAD:refs/heads/main")
	c := cloneOf(t, bare)
	mustGit(t, c, "fetch", "-q", "origin")
	res, err = c.CheckoutWith(bctx, CheckoutOptions{Ref: "origin/feat", LocalChanges: "keep"})
	if err != nil || !res.Success {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if b := mustGit(t, c, "branch", "--show-current"); b != "feat" {
		t.Fatalf("branch %q", b)
	}
	if up := mustGit(t, c, "rev-parse", "--abbrev-ref", "feat@{upstream}"); up != "origin/feat" {
		t.Fatalf("upstream %q", up)
	}

	if _, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: ""}); err == nil {
		t.Fatal("empty ref should fail")
	}
	if _, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "bogus"}); err == nil ||
		!strings.Contains(err.Error(), `unknown local changes mode "bogus"`) {
		t.Fatalf("err=%v", err)
	}
}

func TestCheckoutBranchNameStartingWithPlus(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	mustGit(t, r, "branch", "+plus")
	res, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "+plus", LocalChanges: "keep"})
	if err != nil || !res.Success {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "+plus" {
		t.Fatalf("branch %q", b)
	}
}

func TestCreateOrphanBranch(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	if err := r.CreateOrphanBranch(bctx, "orph", "", false); err != nil {
		t.Fatal(err)
	}
	if h := mustGit(t, r, "symbolic-ref", "HEAD"); h != "refs/heads/orph" {
		t.Fatalf("HEAD %q", h)
	}
	if _, err := r.RunString(bctx, "rev-parse", "--verify", "HEAD"); err == nil {
		t.Fatal("orphan branch must have no commits")
	}
	st := mustStatus(t, r)
	got := map[string]bool{}
	for _, f := range st.Staged {
		got[f.Path] = true
	}
	if !got["a.txt"] || !got["b.txt"] {
		t.Fatalf("staged %+v", st.Staged)
	}

	r = twoBranches(t)
	writeFile(t, r, "u.txt", "u\n")
	if err := r.CreateOrphanBranch(bctx, "empty", "", true); err != nil {
		t.Fatal(err)
	}
	if out := mustGit(t, r, "ls-files"); out != "" {
		t.Fatalf("ls-files %q", out)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "a.txt")); err == nil {
		t.Fatal("a.txt should be gone")
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "u.txt")); err != nil {
		t.Fatal("untracked u.txt must stay")
	}

	r = twoBranches(t)
	writeFile(t, r, "a.txt", "modified\n")
	if err := r.CreateOrphanBranch(bctx, "empty", "", true); err == nil {
		t.Fatal("git should refuse with local changes")
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "main" {
		t.Fatalf("branch %q", b)
	}
	if got := readRepoFile(t, r, "a.txt"); got != "modified\n" {
		t.Fatalf("a.txt %q", got)
	}

	r = twoBranches(t)
	if err := r.CreateOrphanBranch(bctx, "x", "main", true); err == nil {
		t.Fatal("start point with clear must fail")
	}
	if err := r.CreateOrphanBranch(bctx, "bad name", "", false); err == nil {
		t.Fatal("invalid name must fail")
	}
}

func TestCheckoutWithMergeRefusedWithUnmergedIndex(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	writeFile(t, r, "a.txt", "1\n2\nmine\n")
	res, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "merge"})
	if err != nil || res.Success || len(res.Conflicts) != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	// Unmerged entries remain: git refuses, which must surface as an error.
	if _, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "main", LocalChanges: "merge"}); err == nil {
		t.Fatal("second merge-mode switch must be refused")
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "other" {
		t.Fatalf("branch %q", b)
	}
}

func TestCheckoutWithStashNothingStashed(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	// An older, unrelated stash.
	writeFile(t, r, "b.txt", "older\n")
	mustGit(t, r, "stash", "push", "-q", "-m", "older")
	// A dirty submodule is seen by status but ignored by stash push.
	sub := newTestRepo(t)
	commitFile(t, sub, "s.txt", "s\n", "s1")
	mustGit(t, r, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub.Dir, "sm")
	mustGit(t, r, "commit", "-q", "-m", "add sm")
	mustGit(t, r, "switch", "-q", "other")
	mustGit(t, r, "switch", "-q", "main")
	writeFile(t, &Runner{Dir: filepath.Join(r.Dir, "sm")}, "s.txt", "dirty\n")
	if out := mustGit(t, r, "status", "--porcelain", "--untracked-files=no"); out == "" {
		t.Skip("status does not report the dirty submodule")
	}
	res, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "stash", PopStash: true})
	if err != nil || !res.Success || len(res.Conflicts) != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if stashCount(t, r) != 1 || !strings.Contains(mustGit(t, r, "stash", "list"), "older") {
		t.Fatalf("older stash must remain: %q", mustGit(t, r, "stash", "list"))
	}
	if got := readRepoFile(t, r, "b.txt"); got != "b\n" {
		t.Fatalf("older stash was applied: b.txt %q", got)
	}
}

func TestCheckoutWithStashRestoreKeepsIndex(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	mustGit(t, r, "switch", "-q", "other")
	commitFile(t, r, "new.txt", "tracked on other\n", "o2")
	mustGit(t, r, "switch", "-q", "main")
	writeFile(t, r, "new.txt", "untracked\n")
	writeFile(t, r, "b.txt", "staged\n")
	mustGit(t, r, "add", "b.txt")
	writeFile(t, r, "a.txt", "1x\n2\n3\n")
	if _, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "stash"}); err == nil {
		t.Fatal("expected failure")
	}
	if got := mustGit(t, r, "diff", "--cached", "--name-only"); got != "b.txt" {
		t.Fatalf("staged %q", got)
	}
	if got := mustGit(t, r, "diff", "--name-only"); got != "a.txt" {
		t.Fatalf("unstaged %q", got)
	}
}

func TestCheckoutWithStashPopFailsWithoutConflicts(t *testing.T) {
	bctx := context.Background()
	r := twoBranches(t)
	writeFile(t, r, "a.txt", "1x\n2\n3\n")
	// A post-checkout hook dirties a tracked file the stash also touches, so
	// the pop is refused ("would be overwritten") without any conflict.
	hook := filepath.Join(r.Dir, ".git", "hooks", "post-checkout")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho dirty >> a.txt\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := r.CheckoutWith(bctx, CheckoutOptions{Ref: "other", LocalChanges: "stash", PopStash: true})
	if err != nil {
		t.Fatalf("a failed pop after the switch is not an error result: %v", err)
	}
	if !res.Success || len(res.Conflicts) != 0 || !strings.Contains(res.Warning, "kept in the stash") {
		t.Fatalf("res=%+v", res)
	}
	if b := mustGit(t, r, "branch", "--show-current"); b != "other" {
		t.Fatalf("branch %q", b)
	}
	if stashCount(t, r) != 1 {
		t.Fatal("the stash must be kept")
	}
}
