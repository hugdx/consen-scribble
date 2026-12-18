package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResetToHead(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "a.txt", "a\n", "init")
	writeFile(t, r, "a.txt", "staged\n")
	mustGit(t, r, "add", "a.txt")
	writeFile(t, r, "a.txt", "worktree\n")
	writeFile(t, r, "new.txt", "n\n")
	mustGit(t, r, "add", "new.txt")
	writeFile(t, r, "u.txt", "u\n")

	if err := r.ResetToHead(ctx, []string{"a.txt", "new.txt", "u.txt"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.Dir, "a.txt")); string(b) != "a\n" {
		t.Fatalf("a.txt = %q", b)
	}
	for _, p := range []string{"new.txt", "u.txt"} {
		if _, err := os.Stat(filepath.Join(r.Dir, p)); !os.IsNotExist(err) {
			t.Fatalf("%s should be deleted", p)
		}
	}
	st := mustStatus(t, r)
	if len(st.Staged)+len(st.Unstaged) != 0 {
		t.Fatalf("want clean, got %+v", st)
	}
}

func TestDeleteFiles(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "init")
	if err := r.DeleteFiles([]string{"a.txt", "missing.txt"}); err != nil {
		t.Fatal(err)
	}
	if c := findChange(mustStatus(t, r).Unstaged, "a.txt"); c == nil || c.State != StateDeleted {
		t.Fatalf("want deleted, got %+v", c)
	}
	if err := r.DeleteFiles([]string{"../x"}); err == nil {
		t.Fatal("want error for path outside the repository")
	}
}

func TestAddIgnorePatterns(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	writeFile(t, r, ".gitignore", "a.log")
	if err := r.AddIgnorePatterns(ctx, []string{"a.log", "/b.tmp", " ", "/b.tmp"}, false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(r.Dir, ".gitignore"))
	if string(b) != "a.log\n/b.tmp\n" {
		t.Fatalf(".gitignore = %q", b)
	}
	if err := r.AddIgnorePatterns(ctx, []string{"/c.tmp"}, true); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(r.Dir, ".git", "info", "exclude"))
	if !strings.HasSuffix(string(b), "/c.tmp\n") {
		t.Fatalf("exclude = %q", b)
	}
}

func TestBlameWorktree(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "one\n", "init")
	writeFile(t, r, "a.txt", "one\ntwo\n")
	b, err := r.Blame(context.Background(), "", "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Lines) != 2 || b.Lines[1].Hash != strings.Repeat("0", len(b.Lines[1].Hash)) || b.Lines[0].Hash == b.Lines[1].Hash {
		t.Fatalf("unexpected blame %+v", b.Lines)
	}
}

// A path through a symlinked folder of the working tree leads outside the
// repository: deleting or blaming it must be refused.
func TestWorktreePathsThroughSymlinkedFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	r := oneCommit(t)
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(r.Dir, "lnk")); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteFiles([]string{"lnk/victim.txt"}); err == nil {
		t.Error("DeleteFiles followed a symlinked folder")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("victim deleted: %v", err)
	}
	if _, err := r.Blame(context.Background(), "", "lnk/victim.txt"); err == nil {
		t.Error("worktree blame read through a symlinked folder")
	}
	if _, err := r.Blame(context.Background(), "", "../x"); err == nil {
		t.Error("worktree blame accepted ../")
	}
	// Missing files in a missing folder are still ignored.
	if err := r.DeleteFiles([]string{"gone/x.txt"}); err != nil {
		t.Errorf("missing folder: %v", err)
	}
}
