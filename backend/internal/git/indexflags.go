package git

import (
	"context"
	"strings"
)

// updateIndexFlag runs `git update-index --[no-]<flag> -z --stdin` with paths on stdin.
func (r *Runner) updateIndexFlag(ctx context.Context, flag string, paths []string, on bool) error {
	if len(paths) == 0 {
		return nil
	}
	opt := "--" + flag
	if !on {
		opt = "--no-" + flag
	}
	_, err := r.Run(ctx, pathspecStdin(paths), "update-index", opt, "-z", "--stdin")
	return err
}

// SetAssumeUnchanged sets or clears the assume-unchanged flag of tracked paths.
func (r *Runner) SetAssumeUnchanged(ctx context.Context, paths []string, on bool) error {
	return r.updateIndexFlag(ctx, "assume-unchanged", paths, on)
}

// SetSkipWorktree sets or clears the skip-worktree flag of tracked paths.
func (r *Runner) SetSkipWorktree(ctx context.Context, paths []string, on bool) error {
	return r.updateIndexFlag(ctx, "skip-worktree", paths, on)
}

// ListFlaggedFiles returns the tracked files marked assume-unchanged or
// skip-worktree, in git's order. Never nil.
func (r *Runner) ListFlaggedFiles(ctx context.Context) ([]FlaggedFile, error) {
	out, err := r.Run(ctx, nil, "ls-files", "-v", "-z")
	if err != nil {
		return nil, err
	}
	files := []FlaggedFile{}
	for _, rec := range strings.Split(string(out), "\x00") {
		if len(rec) < 3 {
			continue
		}
		tag := rec[0]
		f := FlaggedFile{
			Path:            rec[2:],
			AssumeUnchanged: tag >= 'a' && tag <= 'z',
			SkipWorktree:    tag == 'S' || tag == 's',
		}
		if f.AssumeUnchanged || f.SkipWorktree {
			files = append(files, f)
		}
	}
	return files, nil
}
