package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"fmt"
	"runtime"
	"testing"
)

func TestLogEmptyRepo(t *testing.T) {
	r := newTestRepo(t)
	for _, o := range []LogOptions{{}, {AllRefs: true}, {AllRefs: true, Reflog: true}, {ShowNotes: true},
		{AllRefs: true, BranchFilter: "x"}, {Author: "x"}} {
		p, err := r.Log(context.Background(), o)
		if err != nil || len(p.Rows) != 0 || p.HasMore {
			t.Fatalf("%+v: %v %+v", o, err, p)
		}
	}
}

func TestLogPagingRefsSearch(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		commitFile(t, r, fmt.Sprintf("f%d.txt", i), "x\n", fmt.Sprintf("commit number %d", i))
	}
	mustGit(t, r, "tag", "light")
	mustGit(t, r, "tag", "-a", "-m", "ann", "v1")
	p, err := r.Log(ctx, LogOptions{Limit: 2})
	if err != nil || len(p.Rows) != 2 || !p.HasMore {
		t.Fatalf("%v %+v", err, p)
	}
	if p.Rows[0].Commit.Subject != "commit number 4" || p.Rows[0].Commit.AuthorName != "Test User" {
		t.Fatalf("%+v", p.Rows[0].Commit)
	}
	kinds := map[string]RefKind{}
	for _, ref := range p.Rows[0].Commit.Refs {
		kinds[ref.Name] = ref.Kind
	}
	if kinds["HEAD"] != RefHead || kinds["main"] != RefLocalBranch || kinds["light"] != RefTag || kinds["v1"] != RefTag {
		t.Fatalf("refs: %+v", p.Rows[0].Commit.Refs)
	}
	p2, _ := r.Log(ctx, LogOptions{Skip: 2, Limit: 10})
	if len(p2.Rows) != 3 || p2.HasMore {
		t.Fatalf("%+v", len(p2.Rows))
	}
	s, _ := r.Log(ctx, LogOptions{Search: "NUMBER 2"})
	if len(s.Rows) != 1 {
		t.Fatalf("search: %d", len(s.Rows))
	}
	s, _ = r.Log(ctx, LogOptions{Search: "author:test user"})
	if len(s.Rows) != 5 {
		t.Fatalf("author search: %d", len(s.Rows))
	}
	f, _ := r.Log(ctx, LogOptions{Path: "f1.txt"})
	if len(f.Rows) != 1 {
		t.Fatalf("path: %d", len(f.Rows))
	}
}

func TestLogAllRefsGraph(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "a", "1", "base")
	mustGit(t, r, "checkout", "-q", "-b", "feat")
	commitFile(t, r, "b", "1", "feat1")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "c", "1", "main1")
	mustGit(t, r, "merge", "-q", "--no-ff", "-m", "merge feat", "feat")
	p, err := r.Log(ctx, LogOptions{AllRefs: true})
	if err != nil || len(p.Rows) != 4 {
		t.Fatalf("%v %d", err, len(p.Rows))
	}
	if len(p.Rows[0].Commit.Parents) != 2 || p.Rows[0].Lanes < 2 {
		t.Fatalf("merge row: %+v", p.Rows[0])
	}
}

func TestLogShowsEveryStash(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "1\n", "base")
	writeFile(t, r, "a.txt", "2\n")
	mustGit(t, r, "stash", "push", "-q", "-m", "first")
	writeFile(t, r, "a.txt", "3\n")
	mustGit(t, r, "add", "a.txt")
	if err := r.StashSave(ctx, StashOptions{Staged: true, Message: "second"}); err != nil {
		t.Fatal(err)
	}
	page, err := r.Log(ctx, LogOptions{Limit: 50, AllRefs: true})
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]bool{}
	for _, row := range page.Rows {
		for _, ref := range row.Commit.Refs {
			if ref.Kind == RefStash {
				labels[ref.Name] = true
			}
		}
	}
	if !labels["stash@{0}"] || !labels["stash@{1}"] || len(labels) != 2 {
		t.Fatalf("stash refs = %v", labels)
	}
	if err := r.StashSave(ctx, StashOptions{Staged: true}); err == nil {
		t.Fatal("want error with nothing staged")
	}
}

func TestLogPathIsLiteral(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("'*' is not allowed in a Windows file name")
	}
	r := newTestRepo(t)
	commitFile(t, r, "a*.txt", "1\n", "star")
	commitFile(t, r, "ab.txt", "2\n", "plain")
	p, err := r.Log(context.Background(), LogOptions{Path: "a*.txt"})
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Commit.Subject != "star" {
		t.Fatalf("%v %+v", err, p.Rows)
	}
}
