package gittests

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

func sparseHas(r *Runner, rel string) bool {
	_, err := os.Stat(filepath.Join(r.Dir, rel))
	return err == nil
}

func TestSparseSetListDisable(t *testing.T) {
	ctx := context.Background()
	r := newTestRepo(t)
	for _, f := range []string{"d1/f", "d2/x/f", "-dash/f", "sp ố/f", "root.txt"} {
		writeFile(t, r, f, "x\n")
	}
	mustGit(t, r, "add", "-A")
	mustGit(t, r, "commit", "-q", "-m", "c1")

	info, err := r.SparseList(ctx)
	if err != nil || info.Enabled || info.Patterns == nil {
		t.Fatalf("initial list = %+v, %v", info, err)
	}

	if _, err := r.SparseSet(ctx, []string{"d1", "-dash", "sp ố"}, true); err != nil {
		t.Fatal(err)
	}
	info, err = r.SparseList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Enabled || !info.Cone || !reflect.DeepEqual(info.Patterns, []string{"-dash", "d1", "sp ố"}) {
		t.Fatalf("cone list = %+v", info)
	}
	if sparseHas(r, "d2/x/f") {
		t.Error("d2/x/f should be absent")
	}
	if !sparseHas(r, "root.txt") || !sparseHas(r, "sp ố/f") {
		t.Error("root.txt and sp ố/f should be present")
	}

	if _, err := r.SparseSet(ctx, []string{"/d2/", "*.txt"}, false); err != nil {
		t.Fatal(err)
	}
	info, err = r.SparseList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Enabled || info.Cone || !reflect.DeepEqual(info.Patterns, []string{"/d2/", "*.txt"}) {
		t.Fatalf("non-cone list = %+v", info)
	}
	if sparseHas(r, "d1/f") {
		t.Error("d1/f should be absent in non-cone mode")
	}
	if _, err := r.SparseSet(ctx, nil, false); err == nil || err.Error() != "enter at least one pattern" {
		t.Fatalf("empty non-cone = %v", err)
	}

	// Untracked file outside the new cone: a warning, not an error.
	writeFile(t, r, "d2/new", "n\n")
	warn, err := r.SparseSet(ctx, []string{"d1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warn, "untracked") {
		t.Errorf("warnings = %q", warn)
	}
	if err := os.Remove(filepath.Join(r.Dir, "d2/new")); err != nil {
		t.Fatal(err)
	}

	if err := r.SparseDisable(ctx); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"d1/f", "d2/x/f", "-dash/f", "sp ố/f", "root.txt"} {
		if !sparseHas(r, f) {
			t.Errorf("%s missing after disable", f)
		}
	}
	info, err = r.SparseList(ctx)
	if err != nil || info.Enabled {
		t.Fatalf("after disable = %+v, %v", info, err)
	}
}

func TestSparseRefusedDuringMerge(t *testing.T) {
	ctx := context.Background()
	r := setupConflict(t)
	if _, err := r.Merge(ctx, MergeOptions{Branch: "feature"}); err != nil {
		t.Logf("merge: %v", err)
	}
	const msg = "cannot change the sparse checkout while a merge is in progress"
	if _, err := r.SparseSet(ctx, []string{"d"}, true); err == nil || err.Error() != msg {
		t.Errorf("SparseSet = %v", err)
	}
	if err := r.SparseDisable(ctx); err == nil || err.Error() != msg {
		t.Errorf("SparseDisable = %v", err)
	}
}

func TestSparseSetRejectsLineBreak(t *testing.T) {
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "c1")
	for _, cone := range []bool{true, false} {
		for _, p := range []string{"a\nb", "a\rb"} {
			if _, err := r.SparseSet(context.Background(), []string{p}, cone); err == nil || err.Error() != "a pattern cannot contain a line break" {
				t.Errorf("cone=%v %q: %v", cone, p, err)
			}
		}
	}
}
