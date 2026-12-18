package gittests

import (
	. "consen-scribble/internal/git"

	"context"
	"path/filepath"
	"testing"
)

// isolateGitConfig points HOME, XDG_CONFIG_HOME and GIT_CONFIG_GLOBAL at a
// temporary directory and disables the system config, so global writes never
// reach the real ~/.gitconfig. It returns the global file path. git 2.30 and
// 2.31 ignore GIT_CONFIG_GLOBAL, so the path is also <home>/.gitconfig.
func isolateGitConfig(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	global := filepath.Join(home, ".gitconfig")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	return global
}

// isolateSystemConfig redirects the system scope to a temporary file
// (GIT_CONFIG_SYSTEM, git 2.32+) and skips on older git. It returns the path.
func isolateSystemConfig(t *testing.T) string {
	t.Helper()
	if !(&Runner{}).VersionAtLeast(context.Background(), 2, 32) {
		t.Skip("GIT_CONFIG_SYSTEM needs git 2.32")
	}
	p := filepath.Join(t.TempDir(), "gitconfig-system")
	t.Setenv("GIT_CONFIG_SYSTEM", p)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "")
	return p
}
