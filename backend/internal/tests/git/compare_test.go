package gittests

import (
	. "consen-scribble/internal/git"

	"sort"
	"strings"
	"testing"
)

func TestCompareFilesAndDiff(t *testing.T) {
	r := newTestRepo(t)
	c1 := commitFile(t, r, "a.txt", "1\n", "c1")
	commitFile(t, r, "ố -x.txt", "x\n", "c2")
	c3 := commitFile(t, r, "a.txt", "2\n", "c3")

	files, err := r.CompareFiles(bctx, c1, c3)
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if len(files) != 2 || files[0].Path != "a.txt" || files[0].State != StateModified ||
		files[0].Added != 1 || files[0].Deleted != 1 ||
		files[1].Path != "ố -x.txt" || files[1].State != StateAdded {
		t.Fatalf("files = %+v", files)
	}
	d, err := r.CompareFileDiff(bctx, c1, c3, "ố -x.txt", "", DiffOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasAddLine(d, "x") {
		t.Fatalf("diff = %+v", d)
	}

	writeFile(t, r, "a.txt", "3\n")
	writeFile(t, r, "u.txt", "untracked\n")
	wt, err := r.CompareFiles(bctx, c3, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(wt) != 1 || wt[0].Path != "a.txt" {
		t.Fatalf("worktree files = %+v", wt)
	}
	wd, err := r.CompareFileDiff(bctx, c3, "", "a.txt", "", DiffOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasAddLine(wd, "3") {
		t.Fatalf("worktree diff = %+v", wd)
	}
	if _, err := r.CompareFiles(bctx, "-x", c3); err == nil {
		t.Fatal("want error for option-like revision")
	}
}

func hasAddLine(d FileDiff, text string) bool {
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			if l.Kind == LineAdd && l.Text == text {
				return true
			}
		}
	}
	return false
}

func TestCompareRename(t *testing.T) {
	r := newTestRepo(t)
	r1 := commitFile(t, r, "old.txt", "l1\nl2\nl3\nl4\nl5\n", "r1")
	mustGit(t, r, "mv", "old.txt", "new.txt")
	mustGit(t, r, "commit", "-q", "-m", "r2")
	r2 := mustGit(t, r, "rev-parse", "HEAD")
	files, err := r.CompareFiles(bctx, r1, r2)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "new.txt" || files[0].OldPath != "old.txt" || files[0].State != StateRenamed {
		t.Fatalf("files = %+v", files)
	}
	d, err := r.CompareFileDiff(bctx, r1, r2, "new.txt", "old.txt", DiffOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if d.State != StateRenamed {
		t.Fatalf("state = %q", d.State)
	}
}

func TestMergeBase(t *testing.T) {
	r := newTestRepo(t)
	base := commitFile(t, r, "a.txt", "1\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "feat")
	commitFile(t, r, "f.txt", "f\n", "feat")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "m.txt", "m\n", "main")
	got, err := r.MergeBase(bctx, "main", "feat")
	if err != nil || got != base {
		t.Fatalf("MergeBase = %q, %v; want %q", got, err, base)
	}
	mustGit(t, r, "checkout", "-q", "--orphan", "lone")
	mustGit(t, r, "rm", "-rfq", ".")
	commitFile(t, r, "l.txt", "l\n", "lone")
	if _, err := r.MergeBase(bctx, "main", "lone"); err == nil || !strings.Contains(err.Error(), "no common ancestor") {
		t.Fatalf("err = %v", err)
	}
	if _, err := r.MergeBase(bctx, "-x", "main"); err == nil {
		t.Fatal("want error for option-like revision")
	}
}

func TestRangeDiff(t *testing.T) {
	t.Setenv("GIT_AUTHOR_DATE", "2020-01-01T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2020-01-01T00:00:00Z")
	r := newTestRepo(t)
	commitFile(t, r, "f1", "1\n", "c1")
	commitFile(t, r, "f2", "2\n", "c2")
	commitFile(t, r, "f3", "3\n", "c3")
	mustGit(t, r, "checkout", "-q", "-b", "v1", "main")
	commitFile(t, r, "f4", "4\n", "c4")
	mustGit(t, r, "checkout", "-q", "-b", "v2", "main")
	mustGit(t, r, "commit", "--amend", "-q", "-m", "c3 reworded")
	mustGit(t, r, "checkout", "-q", "main")

	es, err := r.RangeDiff(bctx, "main", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 1 || es[0].OldIndex != 0 || es[0].OldHash != "" || es[0].Status != ">" ||
		es[0].NewIndex != 1 || es[0].Subject != "c4" {
		t.Fatalf("v1 entries = %+v", es)
	}
	es, err = r.RangeDiff(bctx, "main", "v2")
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 1 || es[0].Status != "!" || es[0].OldIndex != 1 || es[0].NewIndex != 1 ||
		!strings.Contains(es[0].Patch, "c3 reworded") {
		t.Fatalf("v2 entries = %+v", es)
	}
	if _, err := r.RangeDiff(bctx, "-x", "v1"); err == nil {
		t.Fatal("want error for option-like revision")
	}
}
