package gittests

import (
	"context"
	"testing"
)

func TestListTreeAndFileContent(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "a.txt", "hello\n", "one")
	writeFile(t, r, "dir/sub/b c.txt", "x\ny\n")
	writeFile(t, r, "bin.dat", "ab\x00cd")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "two")
	head := mustGit(t, r, "rev-parse", "HEAD")

	entries, err := r.ListTree(ctx, head)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range entries {
		got[e.Path] = true
	}
	if len(entries) != 3 || !got["a.txt"] || !got["dir/sub/b c.txt"] || !got["bin.dat"] {
		t.Fatalf("%+v", entries)
	}
	old, err := r.ListTree(ctx, head+"^")
	if err != nil || len(old) != 1 {
		t.Fatalf("%v %+v", err, old)
	}

	fc, err := r.FileContent(ctx, head, "dir/sub/b c.txt")
	if err != nil || fc.Text != "x\ny\n" || fc.Size != 4 || fc.Binary {
		t.Fatalf("%v %+v", err, fc)
	}
	fc, err = r.FileContent(ctx, head, "bin.dat")
	if err != nil || !fc.Binary || fc.Text != "" {
		t.Fatalf("%v %+v", err, fc)
	}
	if _, err := r.FileContent(ctx, head, "dir"); err == nil {
		t.Fatal("want error for directory")
	}
	if _, err := r.FileContent(ctx, head, "missing.txt"); err == nil {
		t.Fatal("want error for missing file")
	}
	if _, err := r.ListTree(ctx, "--bad"); err == nil {
		t.Fatal("want error")
	}
}
