package gittests

import (
	. "consen-scribble/internal/git"

	"strings"
	"testing"
)

func hasLinePrefix(d FileDiff, prefix string) bool {
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			if strings.HasPrefix(l.Text, prefix) {
				return true
			}
		}
	}
	return false
}

func TestSubmoduleLogDiff(t *testing.T) {
	top, _, _ := superWithSub(t)
	ctx := bctx
	commitFile(t, &Runner{Dir: top.Dir + "/sub ố"}, "s2", "two\n", "s2")

	d, err := top.WorkingDiffWith(ctx, "sub ố", false, DiffOptions{SubmoduleLog: true})
	if err != nil || !d.Submodule || len(d.Hunks) == 0 || len(d.Hunks[0].Lines) == 0 || d.Hunks[0].Lines[0].Text != "> s2" {
		t.Fatalf("log: %v %+v", err, d)
	}
	d, err = top.WorkingDiffWith(ctx, "sub ố", false, DiffOptions{})
	if err != nil || d.Submodule || !hasLinePrefix(d, "Subproject commit ") {
		t.Fatalf("short: %v %+v", err, d)
	}
	mustGit(t, top, "config", "diff.submodule", "log")
	d, err = top.WorkingDiffWith(ctx, "sub ố", false, DiffOptions{})
	if err != nil || d.Submodule || !hasLinePrefix(d, "Subproject commit ") {
		t.Fatalf("short with diff.submodule=log: %v %+v", err, d)
	}

	mustGit(t, top, "add", "sub ố")
	mustGit(t, top, "commit", "-q", "-m", "bump")
	d, err = top.CommitFileDiffWith(ctx, "HEAD", "sub ố", DiffOptions{SubmoduleLog: true})
	if err != nil || !d.Submodule || len(d.Hunks) == 0 || len(d.Hunks[0].Lines) == 0 || d.Hunks[0].Lines[0].Text != "> s2" {
		t.Fatalf("commit log: %v %+v", err, d)
	}
	d, err = top.CommitFileDiffWith(ctx, "HEAD", "sub ố", DiffOptions{})
	if err != nil || d.Submodule || !hasLinePrefix(d, "Subproject commit ") {
		t.Fatalf("commit short with diff.submodule=log: %v %+v", err, d)
	}
	d, err = top.CompareFileDiff(ctx, "HEAD~1", "HEAD", "sub ố", "", DiffOptions{SubmoduleLog: true})
	if err != nil || !d.Submodule || len(d.Hunks) == 0 || len(d.Hunks[0].Lines) == 0 || d.Hunks[0].Lines[0].Text != "> s2" {
		t.Fatalf("compare log: %v %+v", err, d)
	}
	d, err = top.CompareFileDiff(ctx, "HEAD~1", "HEAD", "sub ố", "", DiffOptions{})
	if err != nil || d.Submodule || !hasLinePrefix(d, "Subproject commit ") {
		t.Fatalf("compare short with diff.submodule=log: %v %+v", err, d)
	}
}

// A regular file's diff still parses with diff.submodule=log in the config.
func TestDiffsWithConfigSubmoduleLog(t *testing.T) {
	top, _, _ := superWithSub(t)
	mustGit(t, top, "config", "diff.submodule", "log")
	h := commitFile(t, top, "f.txt", "a\n", "f1")
	commitFile(t, top, "f.txt", "a\nb\n", "f2")
	writeFile(t, top, "f.txt", "a\nb\nc\n")
	d, err := top.WorkingDiffWith(bctx, "f.txt", false, DiffOptions{})
	if err != nil || d.Path != "f.txt" || len(d.Hunks) != 1 {
		t.Fatalf("working: %v %+v", err, d)
	}
	d, err = top.CommitFileDiffWith(bctx, "HEAD", "f.txt", DiffOptions{})
	if err != nil || d.Path != "f.txt" || len(d.Hunks) != 1 {
		t.Fatalf("commit: %v %+v", err, d)
	}
	d, err = top.CompareFileDiff(bctx, h, "HEAD", "f.txt", "", DiffOptions{})
	if err != nil || d.Path != "f.txt" || len(d.Hunks) != 1 {
		t.Fatalf("compare: %v %+v", err, d)
	}
}
