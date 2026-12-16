package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Shared test helpers. Tests use the real git binary in temporary repositories.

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
