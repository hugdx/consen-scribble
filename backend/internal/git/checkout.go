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
		res, err := r.runOp(ctx, append([]string{"switch", "--merge"}, target...)...)
		if err != nil {
			return OpResult{}, err
		}
		// git exits 0 when the merge conflicted. Nothing was stashed, so the
		// result is not a success: the conflicts are in the working tree.
		if len(res.Conflicts) > 0 {
			res.Success = false
		}
		return res, nil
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
	stashOut, err := r.Run(ctx, nil, "stash", "push", "-m", "Auto stash before checkout of "+o.Ref)
	if err != nil {
		return OpResult{}, err
	}
	swOut, err := r.Run(ctx, nil, append([]string{"switch"}, target...)...)
	if err != nil {
		if _, perr := r.Run(ctx, nil, "stash", "pop"); perr != nil {
			return OpResult{}, fmt.Errorf("%w; your changes are in the stash", err)
		}
		return OpResult{}, fmt.Errorf("%w (your changes were restored from the stash)", err)
	}
	output := joinOutput(string(stashOut), string(swOut))
	if !o.PopStash {
		return OpResult{Success: true, Conflicts: []string{}, Output: output}, nil
	}
	popOut, err := r.Run(ctx, nil, "stash", "pop")
	output = joinOutput(output, opOutput(popOut, err))
	conflicts := r.conflictPaths(ctx)
	if err != nil && len(conflicts) == 0 {
		return OpResult{}, fmt.Errorf("%w; your changes are in the stash", err)
	}
	// A conflicting pop keeps the stash; the switch itself succeeded.
	return OpResult{Success: true, Conflicts: conflicts, Output: output}, nil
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
