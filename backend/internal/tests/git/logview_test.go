package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"reflect"
	"strings"
	"testing"
)

func rowSubjects(rows []GraphRow) []string {
	s := []string{}
	for _, r := range rows {
		s = append(s, r.Commit.Subject)
	}
	return s
}

func hasRefKind(rows []GraphRow, k RefKind) bool {
	for _, r := range rows {
		for _, ref := range r.Commit.Refs {
			if ref.Kind == k {
				return true
			}
		}
	}
	return false
}

func hasSubject(rows []GraphRow, s string) bool {
	for _, r := range rows {
		if r.Commit.Subject == s {
			return true
		}
	}
	return false
}

func TestLogExcludesNotesCommits(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "c1")
	commitFile(t, r, "b.txt", "b\n", "c2")
	mustGit(t, r, "notes", "add", "-m", "n1", "HEAD~1")
	for _, o := range []LogOptions{{AllRefs: true}, {AllRefs: true, Reflog: true}} {
		p, err := r.Log(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range rowSubjects(p.Rows) {
			if strings.HasPrefix(s, "Notes added by") {
				t.Fatalf("%+v: notes commit listed", o)
			}
		}
		if len(p.Rows) != 2 {
			t.Fatalf("%+v: rows %v", o, rowSubjects(p.Rows))
		}
	}
}

func TestLogHideRefs(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "a.txt", "a\n", "c1")
	mustGit(t, r, "tag", "v1")
	mustGit(t, r, "checkout", "-q", "--detach")
	commitFile(t, r, "b.txt", "b\n", "remote-only")
	mustGit(t, r, "update-ref", "refs/remotes/origin/x", "HEAD")
	mustGit(t, r, "checkout", "-q", "main")
	writeFile(t, r, "a.txt", "changed\n")
	mustGit(t, r, "stash", "push", "-q", "-m", "s")

	p, err := r.Log(ctx, LogOptions{AllRefs: true})
	if err != nil {
		t.Fatal(err)
	}
	if !hasSubject(p.Rows, "remote-only") || !hasRefKind(p.Rows, RefRemoteBranch) ||
		!hasRefKind(p.Rows, RefTag) || !hasRefKind(p.Rows, RefStash) {
		t.Fatalf("baseline: %v", rowSubjects(p.Rows))
	}
	p, _ = r.Log(ctx, LogOptions{AllRefs: true, HideRemotes: true})
	if hasSubject(p.Rows, "remote-only") || hasRefKind(p.Rows, RefRemoteBranch) {
		t.Fatalf("hideRemotes: %v", rowSubjects(p.Rows))
	}
	p, _ = r.Log(ctx, LogOptions{AllRefs: true, HideTags: true})
	if hasRefKind(p.Rows, RefTag) {
		t.Fatal("hideTags: tag label kept")
	}
	p, _ = r.Log(ctx, LogOptions{AllRefs: true, HideStashes: true})
	if hasRefKind(p.Rows, RefStash) {
		t.Fatal("hideStashes: stash label kept")
	}
	for _, s := range rowSubjects(p.Rows) {
		if strings.HasPrefix(s, "On main: s") {
			t.Fatalf("hideStashes: stash commit listed: %s", s)
		}
	}
}

func TestLogReflogUnreachable(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "a.txt", "a\n", "c1")
	commitFile(t, r, "b.txt", "b\n", "c2")
	mustGit(t, r, "checkout", "-q", "--detach")
	commitFile(t, r, "c.txt", "c\n", "lost")
	mustGit(t, r, "checkout", "-q", "main")

	p, _ := r.Log(ctx, LogOptions{AllRefs: true})
	if hasSubject(p.Rows, "lost") {
		t.Fatal("lost visible without reflog")
	}
	for _, o := range []LogOptions{{AllRefs: true, Reflog: true}, {Reflog: true}} {
		p, err := r.Log(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, row := range p.Rows {
			got[row.Commit.Subject] = row.Commit.Unreachable
		}
		if u, ok := got["lost"]; !ok || !u {
			t.Fatalf("%+v: lost %v %v", o, ok, u)
		}
		if u, ok := got["c2"]; !ok || u {
			t.Fatalf("%+v: c2 %v %v", o, ok, u)
		}
	}
}

func TestLogShowNotes(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	commitFile(t, r, "a.txt", "a\n", "c1")
	mustGit(t, r, "notes", "add", "-m", "my note", "HEAD")
	p, err := r.Log(ctx, LogOptions{ShowNotes: true})
	if err != nil || len(p.Rows) != 1 || p.Rows[0].Commit.Notes != "my note" {
		t.Fatalf("%v %+v", err, p.Rows)
	}
	p, _ = r.Log(ctx, LogOptions{})
	if p.Rows[0].Commit.Notes != "" {
		t.Fatalf("notes without ShowNotes: %q", p.Rows[0].Commit.Notes)
	}
	d, err := r.CommitDetail(ctx, "HEAD")
	if err != nil || d.Commit.Notes != "my note" {
		t.Fatalf("%v %+v", err, d.Commit)
	}
}

func TestLogFollowRenames(t *testing.T) {
	r := newTestRepo(t)
	ctx := context.Background()
	base := "the quick brown fox jumps over the lazy dog one\ntwo\nthree\n"
	commitFile(t, r, "old.txt", base, "c1")
	commitFile(t, r, "old.txt", base+"four\n", "c2")
	mustGit(t, r, "mv", "old.txt", "ố -x.txt")
	writeFile(t, r, "ố -x.txt", base+"four\ntweak\n")
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "c3")
	commitFile(t, r, "ố -x.txt", base+"four\ntweak\nfive\n", "c4")

	p, err := r.Log(ctx, LogOptions{Path: "ố -x.txt", Follow: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rowSubjects(p.Rows), []string{"c4", "c3", "c2", "c1"}) {
		t.Fatalf("subjects %v", rowSubjects(p.Rows))
	}
	var paths []string
	for _, row := range p.Rows {
		paths = append(paths, row.Commit.Path)
		if row.Lanes != 1 {
			t.Fatalf("lanes %d", row.Lanes)
		}
	}
	if !reflect.DeepEqual(paths, []string{"ố -x.txt", "ố -x.txt", "old.txt", "old.txt"}) {
		t.Fatalf("paths %q", paths)
	}
	p, _ = r.Log(ctx, LogOptions{Path: "ố -x.txt", Follow: true, FollowExact: true})
	if !reflect.DeepEqual(rowSubjects(p.Rows), []string{"c4", "c3"}) {
		t.Fatalf("exact %v", rowSubjects(p.Rows))
	}
	p, _ = r.Log(ctx, LogOptions{Path: "ố -x.txt"})
	if !reflect.DeepEqual(rowSubjects(p.Rows), []string{"c4", "c3"}) {
		t.Fatalf("nofollow %v", rowSubjects(p.Rows))
	}
	p, _ = r.Log(ctx, LogOptions{Path: "ố -x.txt", Follow: true, Skip: 1, Limit: 2})
	if !reflect.DeepEqual(rowSubjects(p.Rows), []string{"c3", "c2"}) {
		t.Fatalf("paged %v", rowSubjects(p.Rows))
	}
	for _, o := range []LogOptions{{Follow: true}, {Path: "dir/", Follow: true}} {
		if _, err := r.Log(ctx, o); err == nil {
			t.Fatalf("%+v: expected error", o)
		}
	}
}
