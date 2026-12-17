package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"testing"
)

func TestRepoStateMerging(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", "base\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "other")
	commitFile(t, r, "f.txt", "other\n", "other")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "f.txt", "main\n", "main")
	ctx := context.Background()
	if s, _ := r.RepoState(ctx); s != RepoClean {
		t.Fatalf("want clean, got %s", s)
	}
	_, _ = r.Run(ctx, nil, "merge", "other") // conflicts
	if s, err := r.RepoState(ctx); s != RepoMerging {
		t.Fatalf("want merging, got %s %v", s, err)
	}
	mustGit(t, r, "merge", "--abort")
	_, _ = r.Run(ctx, nil, "rebase", "other")
	if s, _ := r.RepoState(ctx); s != RepoRebasing {
		t.Fatalf("want rebasing, got %s", s)
	}
}
