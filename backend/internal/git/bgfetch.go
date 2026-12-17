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
	_, fetchErr := r.Run(WithoutPrompts(ctx), nil, args...)
	// Even a failed fetch (one remote down) may have moved refs of the others.
	after, err := r.remoteRefSnapshot(context.WithoutCancel(ctx))
	if err != nil {
		return false, cancelled(ctx, firstErr(fetchErr, err))
	}
	return before != after, cancelled(ctx, fetchErr)
}

func firstErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// QuietAskpassAvailable reports whether commands run WithoutPrompts can be
// kept away from the user's own askpass programs and terminal. Without it a
// background fetch must not run.
func QuietAskpassAvailable() bool { return AskpassQuietEnv != nil }

// BackgroundFetchReport decides whether the result of a background fetch is
// shown to the user. ctxErr is the fetch context's error after it returned.
// A timeout is reported; cancellation by the app (repo switch, shutdown) and
// a skipped fetch are not.
func BackgroundFetchReport(ctxErr, err error) (report bool, msg string) {
	switch {
	case errors.Is(err, ErrOperationInProgress):
		return false, ""
	case err != nil && errors.Is(ctxErr, context.DeadlineExceeded):
		return true, "background fetch timed out"
	case err != nil && (errors.Is(ctxErr, context.Canceled) || errors.Is(err, ErrCancelled)):
		return false, ""
	case err != nil:
		return true, err.Error()
	}
	return true, ""
}

func (r *Runner) remoteRefSnapshot(ctx context.Context) (string, error) {
	return r.RunString(ctx, "for-each-ref", "--format=%(refname) %(objectname)", "refs/remotes", "refs/tags")
}
