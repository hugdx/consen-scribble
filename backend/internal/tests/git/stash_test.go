package gittests

import (
	. "consen-scribble/internal/git"

	"strings"
	"testing"
)

const stashX = "ố -x.txt"

func stashRepo(t *testing.T) *Runner {
	t.Helper()
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1\n", "base a")
	commitFile(t, r, stashX, "1\n", "base x")
	return r
}

func stashList(t *testing.T, r *Runner) []Stash {
	t.Helper()
	l, err := r.ListStashes(bctx)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestStashKeepIndex(t *testing.T) {
	r := stashRepo(t)
	writeFile(t, r, "a.txt", "2\n")
	mustGit(t, r, "add", "a.txt")
	writeFile(t, r, stashX, "2\n")
	if err := r.StashSave(bctx, StashOptions{KeepIndex: true}); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if findChange(st.Staged, "a.txt") == nil || len(st.Unstaged) != 0 || len(stashList(t, r)) != 1 {
		t.Fatalf("status %+v", st)
	}
}

func TestStashPaths(t *testing.T) {
	r := stashRepo(t)
	writeFile(t, r, "a.txt", "2\n")
	writeFile(t, r, stashX, "2\n")
	if err := r.StashSave(bctx, StashOptions{Message: "only x", Paths: []string{stashX}}); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if len(st.Unstaged) != 1 || findChange(st.Unstaged, "a.txt") == nil {
		t.Fatalf("unstaged %+v", st.Unstaged)
	}
	l := stashList(t, r)
	if len(l) != 1 || !strings.Contains(l[0].Message, "only x") {
		t.Fatalf("stashes %+v", l)
	}
}

func TestStashStagedOnly(t *testing.T) {
	r := stashRepo(t)
	writeFile(t, r, "a.txt", "2\n")
	mustGit(t, r, "add", "a.txt")
	writeFile(t, r, stashX, "2\n")
	if err := r.StashSave(bctx, StashOptions{Staged: true}); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if len(st.Staged) != 0 || findChange(st.Unstaged, stashX) == nil {
		t.Fatalf("status %+v", st)
	}
	if err := r.StashSave(bctx, StashOptions{Staged: true, KeepIndex: true}); err == nil {
		t.Fatal("want error for staged+keepIndex")
	}
	if err := r.StashSave(bctx, StashOptions{Staged: true}); err == nil {
		t.Fatal("want error with nothing staged")
	}
}

func TestStashApplyRestoreIndex(t *testing.T) {
	r := stashRepo(t)
	writeFile(t, r, "a.txt", "2\n")
	mustGit(t, r, "add", "a.txt")
	if err := r.StashSave(bctx, StashOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.StashApply(bctx, 0, false, true); err != nil {
		t.Fatal(err)
	}
	if st := mustStatus(t, r); findChange(st.Staged, "a.txt") == nil {
		t.Fatalf("not staged: %+v", st)
	}
	mustGit(t, r, "reset", "--hard", "-q")
	if _, err := r.StashApply(bctx, 0, true, false); err != nil {
		t.Fatal(err)
	}
	st := mustStatus(t, r)
	if len(st.Staged) != 0 || findChange(st.Unstaged, "a.txt") == nil || len(stashList(t, r)) != 0 {
		t.Fatalf("status %+v", st)
	}
}

func TestStashBranch(t *testing.T) {
	r := stashRepo(t)
	writeFile(t, r, "a.txt", "2\n")
	if err := r.StashSave(bctx, StashOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.StashBranch(bctx, 0, "bad..name"); err == nil {
		t.Fatal("want invalid name error")
	}
	res, err := r.StashBranch(bctx, 0, "from-stash")
	if err != nil || !res.Success {
		t.Fatalf("res %+v err %v", res, err)
	}
	if h := mustGit(t, r, "symbolic-ref", "--short", "HEAD"); h != "from-stash" {
		t.Fatalf("HEAD %q", h)
	}
	if len(stashList(t, r)) != 0 || findChange(mustStatus(t, r).Unstaged, "a.txt") == nil {
		t.Fatal("stash not consumed or change missing")
	}
}

func TestStashRenameKeepsOrder(t *testing.T) {
	r := stashRepo(t)
	for _, m := range []string{"m1", "m2", "m3"} {
		writeFile(t, r, "a.txt", m+"\n")
		if err := r.StashSave(bctx, StashOptions{Message: m}); err != nil {
			t.Fatal(err)
		}
	}
	before := stashList(t, r)
	if err := r.StashRename(bctx, 1, "renamed"); err != nil {
		t.Fatal(err)
	}
	after := stashList(t, r)
	if len(after) != 3 {
		t.Fatalf("len %d", len(after))
	}
	for i := range before {
		if before[i].Hash != after[i].Hash {
			t.Fatalf("order changed at %d", i)
		}
	}
	if after[1].Message != "On main: renamed" || after[0].Message != before[0].Message || after[2].Message != before[2].Message {
		t.Fatalf("messages %+v", after)
	}
	if err := r.StashRename(bctx, 5, "x"); err == nil {
		t.Fatal("want out of range error")
	}
	if err := r.StashRename(bctx, 0, "  "); err == nil {
		t.Fatal("want blank message error")
	}
}

func TestStashClear(t *testing.T) {
	r := stashRepo(t)
	for _, m := range []string{"1", "2"} {
		writeFile(t, r, "a.txt", "v"+m+"\n")
		if err := r.StashSave(bctx, StashOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.StashClear(bctx); err != nil {
		t.Fatal(err)
	}
	if len(stashList(t, r)) != 0 {
		t.Fatal("stashes remain")
	}
}
