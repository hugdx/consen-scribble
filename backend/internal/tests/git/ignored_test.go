package gittests

import (
	. "consen-scribble/internal/git"

	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestListIgnoredCollapsesDirs(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, ".gitignore", "node_modules/\n*.log\n", "ignore")
	writeFile(t, r, "node_modules/a.js", "a\n")
	writeFile(t, r, "node_modules/b/c.js", "c\n")
	writeFile(t, r, "x.log", "x\n")
	writeFile(t, r, "ố -x.log", "y\n")
	writeFile(t, r, "u.txt", "u\n")

	list, err := r.ListIgnored(bctx)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, c := range list {
		if c.State != StateIgnored || c.Added != -1 || c.Deleted != -1 {
			t.Fatalf("bad entry %+v", c)
		}
		paths = append(paths, c.Path)
	}
	sort.Strings(paths)
	want := []string{"node_modules/", "x.log", "ố -x.log"}
	if len(paths) != len(want) {
		t.Fatalf("got %q want %q", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("got %q want %q", paths, want)
		}
	}
}

func TestListIgnoredNeverNil(t *testing.T) {
	r := newTestRepo(t)
	list, err := r.ListIgnored(bctx)
	if err != nil || list == nil {
		t.Fatalf("list=%v err=%v", list, err)
	}
}

func TestIgnoredFileDiffStageDiscard(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, ".gitignore", "*.log\n", "ignore")
	writeFile(t, r, "x.log", "one\ntwo\n")
	writeFile(t, r, "ố -x.log", "z\n")

	fd, err := r.WorkingDiff(bctx, "x.log", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(fd.Hunks) != 1 {
		t.Fatalf("want 1 hunk, got %+v", fd)
	}
	hasAdd := false
	for _, l := range fd.Hunks[0].Lines {
		if l.Kind == LineAdd {
			hasAdd = true
		}
	}
	if !hasAdd {
		t.Fatalf("no add line: %+v", fd.Hunks[0])
	}

	if err := r.StageIgnored(bctx, []string{"x.log"}); err != nil {
		t.Fatal(err)
	}
	c := findChange(mustStatus(t, r).Staged, "x.log")
	if c == nil || c.State != StateAdded {
		t.Fatalf("want x.log staged as added, got %+v", c)
	}

	if err := r.Discard(bctx, []string{"ố -x.log"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "ố -x.log")); !os.IsNotExist(err) {
		t.Fatalf("file should be removed, stat err=%v", err)
	}
}
