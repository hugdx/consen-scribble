package git

import (
	"context"
	"errors"
)

// ErrOperationInProgress is returned when a merge, rebase, cherry-pick or
// revert is in progress, so a background fetch is not started.
var ErrOperationInProgress = errors.New("an operation is in progress")

// BackgroundFetch fetches every remote without ever asking the user and
// without touching FETCH_HEAD, submodules or gc. changed reports whether
// refs/remotes or refs/tags moved.
func (r *Runner) BackgroundFetch(ctx context.Context, prune bool) (changed bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, ErrCancelled
	}
	st, err := r.RepoState(ctx)
	if err != nil {
		return false, err
	}
	if st != RepoClean {
		return false, ErrOperationInProgress
	}
	before, err := r.remoteRefSnapshot(ctx)
	if err != nil {
		return false, cancelled(ctx, err)
	}
	args := []string{"-c", "maintenance.auto=false", "-c", "gc.auto=0",
		"fetch", "--all", "--quiet", "--no-write-fetch-head", "--recurse-submodules=no"}
	if prune {
		args = append(args, "--prune")
	}
	if _, err := r.Run(WithoutPrompts(ctx), nil, args...); err != nil {
		return false, cancelled(ctx, err)
	}
	after, err := r.remoteRefSnapshot(ctx)
	if err != nil {
		return false, cancelled(ctx, err)
	}
	return before != after, nil
}

func (r *Runner) remoteRefSnapshot(ctx context.Context) (string, error) {
	return r.RunString(ctx, "for-each-ref", "--format=%(refname) %(objectname)", "refs/remotes", "refs/tags")
}
