package gittests

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	. "consen-scribble/internal/git"
)

// samePath compares two paths after resolving symlinks (macOS /var ->
// /private/var) and cleaning; case-insensitive on Windows.
func samePath(t *testing.T, got, want string) {
	t.Helper()
	norm := func(p string) string {
		if e, err := filepath.EvalSymlinks(p); err == nil {
			p = e
		}
		return filepath.Clean(p)
	}
	g, w := norm(got), norm(want)
	if g == w || (runtime.GOOS == "windows" && strings.EqualFold(g, w)) {
		return
	}
	t.Errorf("path = %q, want %q", got, want)
}

// oneCommit returns a repository with a single commit (a.txt).
func oneCommit(t *testing.T) *Runner {
	t.Helper()
	r := newTestRepo(t)
	commitFile(t, r, "a.txt", "a\n", "c1")
	return r
}
