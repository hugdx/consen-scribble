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
	// Resolves symlinks and Windows 8.3 short names (t.TempDir is under
	// RUNNER~1 on CI while git prints the long name); for a missing file the
	// longest existing ancestor is resolved.
	var norm func(p string) string
	norm = func(p string) string {
		p = filepath.Clean(p)
		if e, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Clean(e)
		}
		dir, base := filepath.Split(p)
		dir = filepath.Clean(dir)
		if base == "" || dir == p {
			return p
		}
		return filepath.Join(norm(dir), base)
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

// identify gives a repository (a submodule checkout, a clone) the fixed test
// identity and turns off signing and autocrlf, as newTestRepo does.
func identify(t *testing.T, r *Runner) {
	t.Helper()
	mustGit(t, r, "config", "user.name", "Test User")
	mustGit(t, r, "config", "user.email", "test@example.com")
	mustGit(t, r, "config", "commit.gpgsign", "false")
	mustGit(t, r, "config", "core.autocrlf", "false")
}

// superWithSub builds top -> "sub ố" (lib) -> "nest ố" (inner). It returns the
// superproject and the runners on the source repositories lib and inner.
func superWithSub(t *testing.T) (top, lib, inner *Runner) {
	t.Helper()
	inner = oneCommit(t)
	lib = oneCommit(t)
	mustGit(t, lib, "submodule", "add", "-q", "--", inner.Dir, "nest ố")
	mustGit(t, lib, "commit", "-q", "-m", "nest")
	top = oneCommit(t)
	mustGit(t, top, "submodule", "add", "-q", "--", lib.Dir, "sub ố")
	mustGit(t, top, "commit", "-q", "-m", "sub")
	mustGit(t, top, "submodule", "update", "-q", "--init", "--recursive")
	identify(t, &Runner{Dir: top.Dir + "/sub ố"})
	identify(t, &Runner{Dir: top.Dir + "/sub ố/nest ố"})
	return top, lib, inner
}
