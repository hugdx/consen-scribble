package gittests

import (
	. "consen-scribble/internal/git"

	"os"
	"path/filepath"
	"testing"
)

func TestInitPersonalAndBare(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new repo")
	if err := (&Runner{}).Init(bctx, dir, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatalf(".git missing: %v", err)
	}

	bare := filepath.Join(t.TempDir(), "central.git")
	if err := (&Runner{}).Init(bctx, bare, true); err != nil {
		t.Fatal(err)
	}
	got, err := (&Runner{Dir: bare}).RunString(bctx, "rev-parse", "--is-bare-repository")
	if err != nil {
		t.Fatal(err)
	}
	if got != "true" {
		t.Fatalf("is-bare = %q, want true", got)
	}
}

func TestCloneBare(t *testing.T) {
	src := newTestRepo(t)
	commitFile(t, src, "a.txt", "a", "first")

	dst := filepath.Join(t.TempDir(), "dst.git")
	if err := (&Runner{}).Clone(bctx, CloneOptions{URL: src.Dir, Directory: dst, Bare: true}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := (&Runner{Dir: dst}).RunString(bctx, "rev-parse", "--is-bare-repository")
	if err != nil {
		t.Fatal(err)
	}
	if got != "true" {
		t.Fatalf("is-bare = %q, want true", got)
	}

	dst2 := filepath.Join(t.TempDir(), "dst2.git")
	err = (&Runner{}).Clone(bctx, CloneOptions{URL: src.Dir, Directory: dst2, Bare: true, Recursive: true}, nil)
	if err == nil {
		t.Fatal("expected error for bare + recursive")
	}
	if _, statErr := os.Stat(dst2); !os.IsNotExist(statErr) {
		t.Fatalf("dst2 should not exist, stat err = %v", statErr)
	}
}
