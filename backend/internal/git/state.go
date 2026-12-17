package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// RepoState detects an in-progress merge / rebase / cherry-pick / revert by
// looking for git's marker files (works for worktrees and submodules because
// paths are resolved with `rev-parse --git-path`).
func (r *Runner) RepoState(ctx context.Context) (RepoState, error) {
	out, err := r.RunString(ctx, "rev-parse",
		"--git-path", "rebase-merge",
		"--git-path", "rebase-apply",
		"--git-path", "MERGE_HEAD",
		"--git-path", "CHERRY_PICK_HEAD",
		"--git-path", "REVERT_HEAD")
	if err != nil {
		return RepoClean, err
	}
	paths := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	if len(paths) != 5 {
		return RepoClean, nil
	}
	exists := func(p string) bool {
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.Dir, p)
		}
		_, err := os.Stat(p)
		return err == nil
	}
	switch {
	case exists(paths[0]) || exists(paths[1]):
		return RepoRebasing, nil
	case exists(paths[2]):
		return RepoMerging, nil
	case exists(paths[3]):
		return RepoCherryPick, nil
	case exists(paths[4]):
		return RepoReverting, nil
	}
	return RepoClean, nil
}
