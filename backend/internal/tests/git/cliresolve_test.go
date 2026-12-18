package gittests

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoRelative(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	writeFile(t, r, "sub/ố -x.txt", "x\n")
	writeFile(t, r, "top.txt", "t\n")

	t.Run("existing file in a subfolder", func(t *testing.T) {
		root, rel, err := r.RepoRelative(ctx, filepath.Join(r.Dir, "sub", "ố -x.txt"))
		if err != nil {
			t.Fatal(err)
		}
		samePath(t, root, r.Dir)
		if rel != "sub/ố -x.txt" {
			t.Errorf("rel = %q", rel)
		}
	})
	t.Run("missing file in an existing folder", func(t *testing.T) {
		root, rel, err := r.RepoRelative(ctx, filepath.Join(r.Dir, "sub", "gone.txt"))
		if err != nil {
			t.Fatal(err)
		}
		samePath(t, root, r.Dir)
		if rel != "sub/gone.txt" {
			t.Errorf("rel = %q", rel)
		}
	})
	t.Run("file at the root", func(t *testing.T) {
		root, rel, err := r.RepoRelative(ctx, filepath.Join(r.Dir, "top.txt"))
		if err != nil {
			t.Fatal(err)
		}
		samePath(t, root, r.Dir)
		if rel != "top.txt" {
			t.Errorf("rel = %q", rel)
		}
	})
	t.Run("folder missing", func(t *testing.T) {
		dir := filepath.Join(r.Dir, "nope")
		_, _, err := r.RepoRelative(ctx, filepath.Join(dir, "a.txt"))
		if err == nil || err.Error() != "folder not found: "+dir {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("outside a repository", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
		_, _, err := r.RepoRelative(ctx, filepath.Join(dir, "x.txt"))
		if err == nil || err.Error() != "not a git repository: "+dir {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("a folder that is a file", func(t *testing.T) {
		f := filepath.Join(r.Dir, "top.txt")
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
		_, _, err := r.RepoRelative(ctx, filepath.Join(f, "x.txt"))
		if err == nil || !strings.HasPrefix(err.Error(), "folder not found: ") {
			t.Errorf("err = %v", err)
		}
	})
}
