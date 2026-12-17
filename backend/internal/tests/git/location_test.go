package gittests

import (
	"context"
	"path/filepath"
	"testing"

	. "consen-scribble/internal/git"
)

func TestLocationLinkedWorktree(t *testing.T) {
	ctx := context.Background()
	r := oneCommit(t)
	base := t.TempDir()
	wt1 := mustAddWorktree(t, r, AddWorktreeOptions{Path: base + "/wt1", Branch: "f", NewBranch: true})
	w1 := &Runner{Dir: wt1}
	writeFile(t, w1, "a dir ố/x.txt", "x")
	sr := &Runner{Dir: filepath.Join(wt1, "a dir ố")}

	top, err := sr.TopLevel(ctx)
	if err != nil {
		t.Fatal(err)
	}
	samePath(t, top, wt1)
	loc, err := sr.Location(ctx)
	if err != nil {
		t.Fatal(err)
	}
	samePath(t, loc.Root, wt1)
	samePath(t, loc.GitDir, filepath.Join(r.Dir, ".git", "worktrees", "wt1"))
	samePath(t, loc.CommonDir, filepath.Join(r.Dir, ".git"))
	if !loc.LinkedWorktree || loc.Superproject != "" {
		t.Errorf("location = %+v", loc)
	}
	ml, err := r.Location(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ml.LinkedWorktree || ml.GitDir != ml.CommonDir {
		t.Errorf("main location = %+v", ml)
	}

	mustGit(t, r, "checkout", "-q", "-b", "side")
	commitFile(t, r, "s.txt", "s\n", "side")
	mustGit(t, r, "checkout", "-q", "main")
	mustGit(t, r, "merge", "--no-ff", "--no-commit", "side")
	if st, _ := r.RepoState(ctx); st != RepoMerging {
		t.Errorf("main state = %v", st)
	}
	if st, _ := sr.RepoState(ctx); st != RepoClean {
		t.Errorf("linked state = %v", st)
	}
	if b := mustStatus(t, w1).Branch; b != "f" {
		t.Errorf("linked branch = %q", b)
	}
}
