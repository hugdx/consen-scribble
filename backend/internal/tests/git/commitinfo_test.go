package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"strings"
	"testing"
)

func TestCommitDetailAndDiff(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	root := commitFile(t, r, "dir/a.txt", "one\ntwo\nthree\n", "root")
	d, err := r.CommitDetail(ctx, root)
	if err != nil || len(d.Files) != 1 || d.Files[0].State != StateAdded || d.Files[0].Added != 3 {
		t.Fatalf("%v %+v", err, d.Files)
	}
	fd, err := r.CommitFileDiff(ctx, root, "dir/a.txt")
	if err != nil || len(fd.Hunks) != 1 || fd.State != StateAdded {
		t.Fatalf("%v %+v", err, fd)
	}
	mustGit(t, r, "mv", "dir/a.txt", "b.txt")
	writeFile(t, r, "b.txt", "one\ntwo\nthree\nfour\n")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "rename")
	h := mustGit(t, r, "rev-parse", "HEAD")
	d, err = r.CommitDetail(ctx, h)
	if err != nil || len(d.Files) != 1 {
		t.Fatalf("%v %+v", err, d.Files)
	}
	f := d.Files[0]
	if f.State != StateRenamed || f.OldPath != "dir/a.txt" || f.Path != "b.txt" || f.Added != 1 || f.Deleted != 0 {
		t.Fatalf("%+v", f)
	}
	fd, err = r.CommitFileDiff(ctx, h, "b.txt")
	if err != nil || fd.State != StateRenamed || len(fd.Hunks) != 1 || !strings.Contains(fd.Raw, "+four") {
		t.Fatalf("%v %+v", err, fd)
	}
	if _, err := r.CommitDetail(ctx, "--bad"); err == nil {
		t.Fatal("want error")
	}
}

func TestResolveCommit(t *testing.T) {
	r := newTestRepo(t)
	h := commitFile(t, r, "a.txt", "a\n", "first")
	mustGit(t, r, "tag", "v1")
	for _, rev := range []string{"HEAD", "v1", h[:7], " " + h + " "} {
		got, err := r.ResolveCommit(context.Background(), rev)
		if err != nil || got != h {
			t.Errorf("ResolveCommit(%q) = %q, %v; want %q", rev, got, err, h)
		}
	}
	for _, rev := range []string{"", "nope", "--help"} {
		if _, err := r.ResolveCommit(context.Background(), rev); err == nil {
			t.Errorf("ResolveCommit(%q): want error", rev)
		}
	}
}

func TestUserEmail(t *testing.T) {
	r := newTestRepo(t)
	if got := r.UserEmail(context.Background()); got != "test@example.com" {
		t.Fatalf("got %q", got)
	}
}
