package gittests

import (
	. "consen-scribble/internal/git"

	"reflect"
	"strings"
	"testing"
)

func TestDiffArgs(t *testing.T) {
	ok := []struct {
		o    DiffOptions
		want []string
	}{
		{DiffOptions{}, []string{"--submodule=short"}},
		{DiffOptions{IgnoreWhitespace: "change", Context: 5, TreatAsText: true, Algorithm: "histogram"},
			[]string{"-b", "--unified=5", "--text", "--diff-algorithm=histogram", "--submodule=short"}},
		{DiffOptions{IgnoreWhitespace: "all", FullFile: true, Context: 2}, []string{"-w", "--unified=99999999", "--submodule=short"}},
		{DiffOptions{IgnoreWhitespace: "eol"}, []string{"--ignore-space-at-eol", "--submodule=short"}},
		{DiffOptions{SubmoduleLog: true}, []string{"--submodule=log"}},
	}
	for _, c := range ok {
		got, err := DiffArgs(c.o)
		if err != nil || !reflect.DeepEqual(got, c.want) || got == nil {
			t.Errorf("DiffArgs(%+v) = %#v, %v; want %#v", c.o, got, err, c.want)
		}
	}
	for _, o := range []DiffOptions{{IgnoreWhitespace: "x"}, {Context: -1}, {Context: 10000}, {Algorithm: "bogus"}} {
		if _, err := DiffArgs(o); err == nil {
			t.Errorf("DiffArgs(%+v): want error", o)
		}
	}
}

const tenLines = "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10\n"
const tenEdited = "line1\nline2\nline3\nline4\n  line5\nline6\nline7\nline8\nLINE9\nline10\n"

func TestCommitFileDiffOptions(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", tenLines, "one")
	h := commitFile(t, r, "f.txt", tenEdited, "two")
	ctx := bctx

	d, err := r.CommitFileDiffWith(ctx, h, "f.txt", DiffOptions{})
	if err != nil || len(d.Hunks) != 1 {
		t.Fatalf("default: %v hunks=%d", err, len(d.Hunks))
	}
	d, _ = r.CommitFileDiffWith(ctx, h, "f.txt", DiffOptions{Context: 1})
	if len(d.Hunks) != 2 {
		t.Errorf("context 1: hunks=%d", len(d.Hunks))
	}
	d, _ = r.CommitFileDiffWith(ctx, h, "f.txt", DiffOptions{IgnoreWhitespace: "all"})
	if len(d.Hunks) != 1 {
		t.Fatalf("-w: hunks=%d", len(d.Hunks))
	}
	dels := 0
	for _, l := range d.Hunks[0].Lines {
		if l.Kind == LineDelete {
			dels++
			if l.Text == "line5" {
				t.Errorf("line5 should be ignored with -w")
			}
		}
	}
	if dels != 1 {
		t.Errorf("deletes=%d, want 1 (line9)", dels)
	}
	d, _ = r.CommitFileDiffWith(ctx, h, "f.txt", DiffOptions{FullFile: true})
	if len(d.Hunks) != 1 || d.Hunks[0].OldStart != 1 || d.Hunks[0].OldLines != 10 {
		t.Errorf("full file: %+v", d.Hunks)
	}
	if _, err := r.CommitFileDiffWith(ctx, h, "f.txt", DiffOptions{Algorithm: "bogus"}); err == nil {
		t.Error("bogus algorithm: want error")
	}
}

func TestWorkingDiffOptions(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "f.txt", tenLines, "one")
	writeFile(t, r, "f.txt", tenEdited)
	ctx := bctx

	d, err := r.WorkingDiffWith(ctx, "f.txt", false, DiffOptions{Context: 1})
	if err != nil || len(d.Hunks) != 2 {
		t.Fatalf("unstaged ctx1: %v hunks=%d", err, len(d.Hunks))
	}
	writeFile(t, r, "new.txt", "a\n b\n")
	d, err = r.WorkingDiffWith(ctx, "new.txt", false, DiffOptions{IgnoreWhitespace: "all"})
	if err != nil || len(d.Hunks) != 1 {
		t.Fatalf("untracked: %v hunks=%d", err, len(d.Hunks))
	}
	for _, l := range d.Hunks[0].Lines {
		if l.Kind != LineAdd {
			t.Errorf("untracked line kind %s", l.Kind)
		}
	}
	if err := r.Stage(ctx, []string{"f.txt"}); err != nil {
		t.Fatal(err)
	}
	d, err = r.WorkingDiffWith(ctx, "f.txt", true, DiffOptions{Context: 1})
	if err != nil || len(d.Hunks) != 2 {
		t.Fatalf("staged ctx1: %v hunks=%d", err, len(d.Hunks))
	}
}

func hasLine(d FileDiff, kind DiffLineKind, text string) bool {
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			if l.Kind == kind && l.Text == text {
				return true
			}
		}
	}
	return false
}

// mergeFixture builds main (c->C) and side (b->B) branches off a base of m.txt.
// A line separates the edits, otherwise the merge would conflict.
func mergeFixture(t *testing.T) *Runner {
	r := newTestRepo(t)
	commitFile(t, r, "m.txt", "a\nb\nm\nc\n", "base")
	mustGit(t, r, "checkout", "-q", "-b", "side")
	commitFile(t, r, "m.txt", "a\nB\nm\nc\n", "side")
	mustGit(t, r, "checkout", "-q", "main")
	commitFile(t, r, "m.txt", "a\nb\nm\nC\n", "main")
	return r
}

func TestCommitDiffMergeParents(t *testing.T) {
	r := mergeFixture(t)
	mustGit(t, r, "merge", "-q", "--no-ff", "-m", "clean", "side")
	m := mustGit(t, r, "rev-parse", "HEAD")
	d, err := r.CommitFileDiffWith(bctx, m, "m.txt", DiffOptions{})
	if err != nil || !hasLine(d, LineDelete, "b") || !hasLine(d, LineAdd, "B") {
		t.Fatalf("parent 1: %v %+v", err, d.Hunks)
	}
	d, err = r.CommitFileDiffWith(bctx, m, "m.txt", DiffOptions{Parent: 2})
	if err != nil || !hasLine(d, LineDelete, "c") || !hasLine(d, LineAdd, "C") {
		t.Fatalf("parent 2: %v %+v", err, d.Hunks)
	}
	if _, err = r.CommitFileDiffWith(bctx, m, "m.txt", DiffOptions{Parent: 3}); err == nil || !strings.Contains(err.Error(), "2 parent") {
		t.Errorf("parent 3: %v", err)
	}
	fs, err := r.CommitFiles(bctx, m, 2)
	if err != nil || len(fs) != 1 || fs[0].Path != "m.txt" || fs[0].State != StateModified {
		t.Errorf("CommitFiles parent 2: %v %+v", err, fs)
	}
}

func TestCommitDiffCombined(t *testing.T) {
	r := mergeFixture(t)
	mustGit(t, r, "merge", "-q", "--no-commit", "side")
	writeFile(t, r, "m.txt", "a\nB2\nm\nC\n")
	mustGit(t, r, "add", "--", "m.txt")
	mustGit(t, r, "commit", "-q", "-m", "evil")
	m := mustGit(t, r, "rev-parse", "HEAD")

	d, err := r.CommitFileDiffWith(bctx, m, "m.txt", DiffOptions{Parent: -1})
	if err != nil || !d.Combined || len(d.Hunks) == 0 || !strings.HasPrefix(d.Hunks[0].Header, "@@@") {
		t.Fatalf("combined: %v %+v", err, d)
	}
	found := false
	for _, l := range d.Hunks[0].Lines {
		if l.Kind == LineAdd && l.Prefix == "++" && l.Text == "B2" {
			found = true
		}
	}
	if !found || !hasLine(d, LineDelete, "b") {
		t.Errorf("combined lines: %+v", d.Hunks[0].Lines)
	}
	fs, err := r.CommitFiles(bctx, m, -1)
	if err != nil || len(fs) == 0 || fs[0].Path != "m.txt" {
		t.Errorf("CommitFiles -1: %v %+v", err, fs)
	}

	// non-merge commit: -1 behaves like parent 1
	first := mustGit(t, r, "rev-parse", "HEAD~1") // main's own commit (non-merge)
	a, err1 := r.CommitFileDiffWith(bctx, first, "m.txt", DiffOptions{Parent: -1})
	b, err2 := r.CommitFileDiffWith(bctx, first, "m.txt", DiffOptions{})
	if err1 != nil || err2 != nil || a.Raw != b.Raw || a.Combined {
		t.Errorf("non-merge -1: %v %v", err1, err2)
	}
}
