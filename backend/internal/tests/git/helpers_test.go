package gittests

import (
	"consen-scribble/internal/editor"
	. "consen-scribble/internal/git"

	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Shared test helpers. Tests use the real git binary in temporary repositories.

// TestMain forces core.autocrlf=false and protocol.file.allow=always for every
// git call, clones included. Windows runners default to autocrlf=true: a clone
// would check files out with CRLF, and setting autocrlf=false afterwards makes
// them look modified. Since the October 2022 security releases (2.38.1 and the
// 2.30.6+ backports) git refuses local-path submodule URLs unless
// protocol.file.allow=always, and submodule child processes inherit the
// environment. GIT_CONFIG_PARAMETERS is read by every git version;
// GIT_CONFIG_COUNT/KEY/VALUE only by 2.31+, so it is not used. Existing
// entries are kept.
func TestMain(m *testing.M) {
	if editor.IsHelperInvocation(os.Args[1:]) {
		os.Exit(editor.RunHelper(os.Args[2:]))
	}
	HelperExe, _ = os.Executable()
	os.Setenv("GIT_CONFIG_PARAMETERS", strings.TrimSpace(
		os.Getenv("GIT_CONFIG_PARAMETERS")+" 'core.autocrlf=false' 'protocol.file.allow=always'"))
	os.Exit(m.Run())
}

// newTestRepo creates an empty repository with a fixed identity and returns a Runner.
func newTestRepo(t *testing.T) *Runner {
	t.Helper()
	dir := t.TempDir()
	r := &Runner{Dir: dir}
	mustGit(t, r, "init", "-q", "-b", "main")
	mustGit(t, r, "config", "user.name", "Test User")
	mustGit(t, r, "config", "user.email", "test@example.com")
	mustGit(t, r, "config", "commit.gpgsign", "false")
	mustGit(t, r, "config", "core.autocrlf", "false")
	return r
}

// mustGit runs git and fails the test on error. Returns trimmed stdout.
func mustGit(t *testing.T, r *Runner, args ...string) string {
	t.Helper()
	out, err := r.RunString(context.Background(), args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

// writeFile writes content to a repo-relative path (with '/' separators), creating dirs.
func writeFile(t *testing.T, r *Runner, rel, content string) {
	t.Helper()
	p := filepath.Join(r.Dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// commitFile writes a file, stages it and commits; returns the new HEAD hash.
func commitFile(t *testing.T, r *Runner, rel, content, msg string) string {
	t.Helper()
	writeFile(t, r, rel, content)
	mustGit(t, r, "add", "--", rel)
	mustGit(t, r, "commit", "-q", "-m", msg)
	return mustGit(t, r, "rev-parse", "HEAD")
}
