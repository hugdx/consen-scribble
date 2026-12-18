package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RepoRelative returns the root of the repository that contains file and the
// file's path relative to that root, with '/' separators. The file itself need
// not exist, its folder must. r.Dir is ignored: a copy of r runs in the file's
// folder, with one `rev-parse --show-toplevel --show-prefix` call.
func (r *Runner) RepoRelative(ctx context.Context, file string) (root, rel string, err error) {
	dir, base := filepath.Split(file)
	dir = filepath.Clean(dir)
	if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
		return "", "", fmt.Errorf("folder not found: %s", dir)
	}
	rr := *r
	rr.Dir = dir
	out, err := rr.RunString(ctx, "rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil {
		return "", "", ExplainTopLevelError(err, dir)
	}
	// RunString trims trailing newlines, so an empty prefix leaves one line.
	top, prefix, _ := strings.Cut(out, "\n")
	return filepath.Clean(strings.TrimRight(top, "\r")), strings.TrimRight(prefix, "\r") + base, nil
}

// ExplainTopLevelError turns the error of a `rev-parse --show-toplevel` run in
// dir into a short message: git's raw "must be run in a work tree" (inside
// .git, or a bare repository) and "not a git repository". Other errors pass through.
func ExplainTopLevelError(err error, dir string) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "not a git repository"):
		return fmt.Errorf("not a git repository: %s", dir)
	case strings.Contains(msg, "must be run in a work tree"):
		return fmt.Errorf("not in a work tree (inside .git or a bare repository): %s", dir)
	}
	return err
}
