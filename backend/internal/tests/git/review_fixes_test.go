package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Regression tests for issues found in the integration review.

func TestSingleRootCommitEdgesNotNull(t *testing.T) {
	rows := LayoutGraph([]Commit{{Hash: "a"}}, nil)
	b, _ := json.Marshal(rows[0])
	if strings.Contains(string(b), `"edges":null`) {
		t.Fatalf("edges serialised as null: %s", b)
	}
}

func TestCommitDetailMergeAndEmpty(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "base.txt", "b\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "feat")
	commitFile(t, r, "feat.txt", "f\n", "feat")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "main.txt", "m\n", "main")
	mustGit(t, r, "merge", "-q", "--no-ff", "-m", "merge", "feat")
	merge := mustGit(t, r, "rev-parse", "HEAD")
	d, err := r.CommitDetail(ctx, merge)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Files) != 1 || d.Files[0].Path != "feat.txt" {
		t.Fatalf("merge files vs first parent: %+v", d.Files)
	}
	mustGit(t, r, "commit", "-q", "--allow-empty", "-m", "empty")
	d, err = r.CommitDetail(ctx, mustGit(t, r, "rev-parse", "HEAD"))
	if err != nil || d.Files == nil {
		t.Fatalf("empty commit: files=%v err=%v", d.Files, err)
	}
}

func TestDiscardRefusesNestedRepo(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "a.txt", "a\n", "init")
	nested := &Runner{Dir: filepath.Join(r.Dir, "sub")}
	if err := os.MkdirAll(nested.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, nested, "init", "-q")
	st, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var p string
	for _, f := range st.Unstaged {
		if strings.HasPrefix(f.Path, "sub") {
			p = f.Path
		}
	}
	if p == "" {
		t.Skip("nested repo not listed by this git version")
	}
	if err := r.Discard(ctx, []string{p}); err == nil {
		t.Fatal("discard of nested repo should be refused")
	}
	if _, err := os.Stat(filepath.Join(nested.Dir, ".git")); err != nil {
		t.Fatal("nested repo was deleted")
	}
}

func TestWorkingDiffConflictedFile(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "f.txt", "base\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "other")
	commitFile(t, r, "f.txt", "other\n", "other")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "f.txt", "main\n", "main")
	_, _ = r.Run(ctx, nil, "merge", "other")
	d, err := r.WorkingDiff(ctx, "f.txt", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Hunks) == 0 {
		t.Fatalf("conflicted file shows no diff: %+v", d)
	}
}
