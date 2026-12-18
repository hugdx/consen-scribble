package gittests

import (
	"context"
	"reflect"
	"testing"

	. "consen-scribble/internal/git"
)

func TestChangedSubmodules(t *testing.T) {
	top, _, _ := superWithSub(t)
	ctx := context.Background()
	rev := func() string { return mustGit(t, top, "rev-parse", "HEAD") }
	base := rev()

	commitFile(t, top, "b.txt", "b\n", "plain")
	plain := rev()

	subDir := &Runner{Dir: top.Dir + "/sub ố"}
	commitFile(t, subDir, "x.txt", "x\n", "move")
	mustGit(t, top, "add", "--", "sub ố")
	mustGit(t, top, "commit", "-q", "-m", "moves gitlink")
	moved := rev()

	other := oneCommit(t)
	mustGit(t, top, "submodule", "add", "-q", "--", other.Dir, "added")
	mustGit(t, top, "commit", "-q", "-m", "adds gitlink")
	added := rev()

	mustGit(t, top, "rm", "-q", "-f", "--", "added")
	mustGit(t, top, "commit", "-q", "-m", "removes gitlink")
	removed := rev()

	cases := []struct {
		name     string
		from, to string
		want     []string
	}{
		{"plain commit", base, plain, []string{}},
		{"gitlink moved", plain, moved, []string{"sub ố"}},
		{"gitlink added", moved, added, []string{"added"}},
		{"gitlink deleted", added, removed, []string{"added"}},
		{"several commits", base, added, []string{"added", "sub ố"}},
		{"same revision", moved, moved, []string{}},
	}
	for _, c := range cases {
		got, err := top.ChangedSubmodules(ctx, c.from, c.to)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got == nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %#v, want %#v", c.name, got, c.want)
		}
	}
	if _, err := top.ChangedSubmodules(ctx, "-x", moved); err == nil {
		t.Error("a revision starting with - must be rejected")
	}
	if _, err := top.ChangedSubmodules(ctx, "", moved); err == nil {
		t.Error("an empty revision must be rejected")
	}
}

func TestChangedSubmodulesIgnoreSettings(t *testing.T) {
	top, _, _ := superWithSub(t)
	ctx := context.Background()
	before := mustGit(t, top, "rev-parse", "HEAD")
	mustGit(t, top, "config", "-f", ".gitmodules", "submodule.sub ố.ignore", "all")
	mustGit(t, top, "config", "diff.ignoreSubmodules", "all")
	mustGit(t, top, "config", "submodule.sub ố.ignore", "all")
	subDir := &Runner{Dir: top.Dir + "/sub ố"}
	commitFile(t, subDir, "x.txt", "x\n", "move")
	// Git 2.54+ skips a submodule with ignore = all in `git add` unless -f.
	mustGit(t, top, "add", "-f", "--", "sub ố")
	mustGit(t, top, "commit", "-q", "-m", "moves gitlink")
	after := mustGit(t, top, "rev-parse", "HEAD")
	got, err := top.ChangedSubmodules(ctx, before, after)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"sub ố"}) {
		t.Errorf("got %#v, want the moved gitlink despite ignore=all", got)
	}
}
