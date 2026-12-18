// Package tools locates and builds commands for external helper programs.
package tools

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"consen-scribble/internal/git"
)

// FindGource returns the path of the gource executable, searching PATH plus the
// well-known tool directories a GUI-launched app may lack. "" when not found.
func FindGource() string {
	name := "gource"
	if runtime.GOOS == "windows" {
		name = "gource.exe"
	}
	for _, dir := range filepath.SplitList(git.EnrichedPath(os.Getenv("PATH"))) {
		// A relative entry would be checked here against the app's folder but
		// run against the repository (cmd.Dir), which could supply a program.
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		p := filepath.Join(dir, name)
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
			continue
		}
		return p
	}
	return ""
}

// GourceArgs builds the argument list: a title, the user's extra arguments
// split on whitespace, and the repository root.
func GourceArgs(root string, extra string) []string {
	args := []string{"--title", filepath.Base(root)}
	args = append(args, strings.Fields(extra)...)
	return append(args, root)
}
