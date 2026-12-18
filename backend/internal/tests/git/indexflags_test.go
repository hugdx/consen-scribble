package gittests

import (
	. "consen-scribble/internal/git"

	"reflect"
	"testing"
)

func TestIndexFlags(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "c1")
	commitFile(t, r, "ố -x.txt", "x\n", "c2")
	if err := r.SetAssumeUnchanged(bctx, []string{"ố -x.txt"}, true); err != nil {
		t.Fatal(err)
	}
	writeFile(t, r, "ố -x.txt", "changed\n")
	if findChange(mustStatus(t, r).Unstaged, "ố -x.txt") != nil {
		t.Fatal("assume-unchanged file still listed")
	}
	if err := r.SetSkipWorktree(bctx, []string{"a.txt"}, true); err != nil {
		t.Fatal(err)
	}
	got, err := r.ListFlaggedFiles(bctx)
	want := []FlaggedFile{{Path: "a.txt", SkipWorktree: true}, {Path: "ố -x.txt", AssumeUnchanged: true}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	_ = r.SetAssumeUnchanged(bctx, []string{"ố -x.txt"}, false)
	_ = r.SetSkipWorktree(bctx, []string{"a.txt"}, false)
	if got, _ := r.ListFlaggedFiles(bctx); len(got) != 0 || got == nil {
		t.Fatalf("not cleared / nil: %+v", got)
	}
	if findChange(mustStatus(t, r).Unstaged, "ố -x.txt") == nil {
		t.Fatal("modified file not shown after clearing")
	}
	writeFile(t, r, "new.txt", "u\n")
	if err := r.SetAssumeUnchanged(bctx, []string{"new.txt"}, true); err == nil {
		t.Fatal("untracked file accepted")
	}
}
