package gittests

import (
	. "consen-scribble/internal/git"

	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

const uni = "ố -x.txt"

func cleanRepo(t *testing.T) *Runner {
	t.Helper()
	r := newTestRepo(t)
	commitFile(t, r, ".gitignore", "*.log\n", "ignore")
	writeFile(t, r, "u1.txt", "1")
	writeFile(t, r, uni, "2")
	writeFile(t, r, "dir/u3.txt", "3")
	writeFile(t, r, "build.log", "4")
	mustGit(t, r, "init", "-q", "nested")
	n := &Runner{Dir: filepath.Join(r.Dir, "nested")}
	mustGit(t, n, "config", "user.name", "Test User")
	mustGit(t, n, "config", "user.email", "test@example.com")
	mustGit(t, n, "config", "commit.gpgsign", "false")
	commitFile(t, n, "n.txt", "n", "nested")
	return r
}

func sorted(s []string) []string {
	c := append([]string{}, s...)
	sort.Strings(c)
	return c
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func TestCleanPreviewDoesNotDelete(t *testing.T) {
	r := cleanRepo(t)
	got, err := r.CleanPreview(bctx, CleanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := sorted([]string{"u1.txt", uni})
	if !reflect.DeepEqual(sorted(got), want) {
		t.Fatalf("got %q want %q", got, want)
	}
	for _, f := range []string{"u1.txt", uni, "dir/u3.txt", "build.log"} {
		if !exists(r, f) {
			t.Errorf("%s was deleted by preview", f)
		}
	}
}

func TestCleanPreviewOptions(t *testing.T) {
	r := cleanRepo(t)
	got, err := r.CleanPreview(bctx, CleanOptions{Directories: true})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(got, "dir/") || contains(got, "nested/") {
		t.Errorf("directories: %q", got)
	}
	got, _ = r.CleanPreview(bctx, CleanOptions{IgnoredToo: true})
	if !contains(got, "build.log") || !contains(got, "u1.txt") {
		t.Errorf("ignoredToo: %q", got)
	}
	got, _ = r.CleanPreview(bctx, CleanOptions{OnlyIgnored: true})
	if !reflect.DeepEqual(got, []string{"build.log"}) {
		t.Errorf("onlyIgnored: %q", got)
	}
	if _, err := r.CleanPreview(bctx, CleanOptions{IgnoredToo: true, OnlyIgnored: true}); err == nil {
		t.Error("expected error for -x with -X")
	}
	got, _ = r.CleanPreview(bctx, CleanOptions{Paths: []string{"dir"}, Directories: true})
	if !reflect.DeepEqual(got, []string{"dir/"}) {
		t.Errorf("scoped: %q", got)
	}
	got, err = r.CleanPreview(bctx, CleanOptions{Paths: []string{"nope"}})
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("empty preview must be non-nil empty: %#v %v", got, err)
	}
}

func TestCleanDeletesOnlyListedPaths(t *testing.T) {
	r := cleanRepo(t)
	if err := r.Clean(bctx, CleanOptions{Paths: []string{uni}}); err != nil {
		t.Fatal(err)
	}
	if exists(r, uni) || !exists(r, "u1.txt") {
		t.Fatal("expected only the listed file removed")
	}
	prev, _ := r.CleanPreview(bctx, CleanOptions{Directories: true})
	if err := r.Clean(bctx, CleanOptions{Directories: true, Paths: prev}); err != nil {
		t.Fatal(err)
	}
	if exists(r, "dir") || !exists(r, "nested/.git") {
		t.Fatal("dir should be gone, nested repo kept")
	}
	if err := r.Clean(bctx, CleanOptions{}); err == nil || err.Error() != "nothing to clean" {
		t.Fatalf("got %v", err)
	}
	writeFile(t, r, "keep.txt", "k")
	if err := r.Clean(bctx, CleanOptions{Paths: []string{"keep.txt", ""}}); err == nil {
		t.Fatal("empty path must error")
	}
	if !exists(r, "keep.txt") {
		t.Fatal("keep.txt must survive invalid call")
	}
	if err := r.Clean(bctx, CleanOptions{IgnoredToo: true, OnlyIgnored: true, Paths: []string{"keep.txt"}}); err == nil {
		t.Fatal("expected -x/-X error")
	}
}
