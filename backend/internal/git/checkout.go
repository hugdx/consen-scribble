package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// switchTarget returns the arguments of `git switch` (after "switch") that
// move to ref: a local branch, a new tracking branch for a remote branch, or a
// detached HEAD for a tag / commit.
func (r *Runner) switchTarget(ctx context.Context, ref string) ([]string, error) {
	if ref == "" {
		return nil, errors.New("ref is empty")
	}
	switch {
	case r.RefExists(ctx, "refs/heads/"+ref):
		return []string{"--", ref}, nil
	case r.RefExists(ctx, "refs/remotes/"+ref):
		i := strings.Index(ref, "/")
		if i < 0 {
			return nil, fmt.Errorf("invalid remote branch %q", ref)
		}
		local := ref[i+1:]
		if r.RefExists(ctx, "refs/heads/"+local) {
			return []string{"--", local}, nil
		}
		return []string{"--track", "-c", local, "--", ref}, nil
	default:
		return []string{"--detach", "--", ref}, nil
	}
}

// Checkout switches to a local branch, tracks a remote branch, or detaches at a tag/commit.
func (r *Runner) Checkout(ctx context.Context, ref string) error {
	target, err := r.switchTarget(ctx, ref)
	if err != nil {
		return err
	}
	_, err = r.Run(ctx, nil, append([]string{"switch"}, target...)...)
	return err
}

func joinOutput(parts ...string) string {
	var res []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			res = append(res, p)
		}
	}
	return strings.Join(res, "\n")
}

// CheckoutWith switches to o.Ref and decides what happens to local changes.
func (r *Runner) CheckoutWith(ctx context.Context, o CheckoutOptions) (OpResult, error) {
	if o.Ref == "" {
		return OpResult{}, errors.New("ref is empty")
	}
	mode := o.LocalChanges
	if mode == "" {
		mode = "keep"
	}
	switch mode {
	case "keep", "merge", "stash", "reset":
	default:
		return OpResult{}, fmt.Errorf("unknown local changes mode %q", o.LocalChanges)
	}
	target, err := r.switchTarget(ctx, o.Ref)
	if err != nil {
		return OpResult{}, err
	}
	switch mode {
	case "merge":
		// `switch --merge` exits 0 even when the merge conflicted, so any
		// non-zero exit is a refusal (e.g. unmerged entries already in the index).
		out, err := r.Run(ctx, nil, append([]string{"switch", "--merge"}, target...)...)
		if err != nil {
			return OpResult{}, err
		}
		// A conflicted merge is not a success: the conflicts are in the
		// working tree. Git 2.55+ also keeps the local changes in a stash
		// entry then (its advice is in the output); that entry is left to the user.
		conflicts := r.conflictPaths(ctx)
		return OpResult{Success: len(conflicts) == 0, Conflicts: conflicts, Output: opOutput(out, nil)}, nil
	case "reset":
		return r.plainSwitch(ctx, append([]string{"switch", "--discard-changes"}, target...))
	case "stash":
		return r.switchStashing(ctx, o, target)
	}
	return r.plainSwitch(ctx, append([]string{"switch"}, target...))
}

func (r *Runner) plainSwitch(ctx context.Context, args []string) (OpResult, error) {
	out, err := r.Run(ctx, nil, args...)
	if err != nil {
		return OpResult{}, err
	}
	return OpResult{Success: true, Conflicts: []string{}, Output: opOutput(out, nil)}, nil
}

func (r *Runner) switchStashing(ctx context.Context, o CheckoutOptions, target []string) (OpResult, error) {
	status, err := r.RunString(ctx, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return OpResult{}, err
	}
	if status == "" {
		return r.plainSwitch(ctx, append([]string{"switch"}, target...))
	}
	before := r.stashTop(ctx)
	stashOut, err := r.Run(ctx, nil, "stash", "push", "-m", "Auto stash before checkout of "+o.Ref)
	if err != nil {
		return OpResult{}, err
	}
	// git stash ignores some changes the status check saw (a dirty submodule):
	// "No local changes to save" exits 0 without an entry. Popping then would
	// apply an older, unrelated stash, so behave like keep.
	if r.stashTop(ctx) == before {
		return r.plainSwitch(ctx, append([]string{"switch"}, target...))
	}
	swOut, err := r.Run(ctx, nil, append([]string{"switch"}, target...)...)
	if err != nil {
		if _, perr := r.popStash(ctx); perr != nil {
			return OpResult{}, fmt.Errorf("%w; your changes are in the stash", err)
		}
		return OpResult{}, fmt.Errorf("%w (your changes were restored from the stash)", err)
	}
	output := joinOutput(string(stashOut), string(swOut))
	if !o.PopStash {
		return OpResult{Success: true, Conflicts: []string{}, Output: output}, nil
	}
	popOut, err := r.popStash(ctx)
	output = joinOutput(output, opOutput(popOut, err))
	conflicts := r.conflictPaths(ctx)
	if err != nil && len(conflicts) == 0 {
		// The switch happened; only the pop failed. Not an error result, or the
		// caller would think the checkout did not take place.
		return OpResult{Success: true, Conflicts: []string{}, Output: output,
			Warning: fmt.Sprintf("Switched to %s, but your changes could not be re-applied and are kept in the stash:\n%s", o.Ref, strings.TrimSpace(opOutput(popOut, err)))}, nil
	}
	// A conflicting pop keeps the stash; the switch itself succeeded.
	return OpResult{Success: true, Conflicts: conflicts, Output: output}, nil
}

// stashTop returns the hash of refs/stash ("" when there is no stash).
func (r *Runner) stashTop(ctx context.Context) string {
	out, err := r.RunString(ctx, "rev-parse", "-q", "--verify", "refs/stash")
	if err != nil {
		return ""
	}
	return out
}

// popStash pops the newest stash, keeping the staged / unstaged split
// (--index) when possible. If --index fails without leaving conflicts (the
// index cannot be restored), it retries as a plain pop; with conflicts it does
// not retry, so the conflict result stays unambiguous.
func (r *Runner) popStash(ctx context.Context) ([]byte, error) {
	out, err := r.Run(ctx, nil, "stash", "pop", "--index")
	if err == nil || len(r.conflictPaths(ctx)) > 0 {
		return out, err
	}
	return r.Run(ctx, nil, "stash", "pop")
}

// CreateOrphanBranch creates a branch without history and switches to it. With
// clear the working tree and index are emptied (`switch --orphan`, which git
// refuses when there are local changes); otherwise the current files stay
// staged (`checkout --orphan`, optionally from start).
func (r *Runner) CreateOrphanBranch(ctx context.Context, name, start string, clear bool) error {
	if err := r.validateBranchName(ctx, name); err != nil {
		return err
	}
	if clear {
		if start != "" {
			return errors.New("a start point cannot be used when clearing the working directory")
		}
		_, err := r.Run(ctx, nil, "switch", "--orphan", name)
		return err
	}
	args := []string{"checkout", "--orphan", name}
	if start != "" {
		if err := checkRev(start); err != nil {
			return err
		}
		args = append(args, start)
	}
	_, err := r.Run(ctx, nil, args...)
	return err
}

// MoveFile renames/moves oldPath to newPath using git mv.
func (r *Runner) MoveFile(ctx context.Context, oldPath, newPath string) error {
	if oldPath == "" || newPath == "" {
		return errors.New("empty path in move")
	}
	if oldPath == newPath {
		return nil
	}
	_, err := r.Run(ctx, nil, "mv", "--", oldPath, newPath)
	return err
}

// StopTracking removes paths from the index (git rm --cached) without deleting
// them from the working tree.
func (r *Runner) StopTracking(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.Run(ctx, nil, append([]string{"rm", "--cached", "--"}, paths...)...)
	return err
}
