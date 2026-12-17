package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// conflictPaths lists unmerged paths (repo-relative, '/' separated).
func (r *Runner) conflictPaths(ctx context.Context) []string {
	out, err := r.Run(ctx, nil, "diff", "--name-only", "--diff-filter=U", "-z")
	res := []string{}
	if err != nil {
		return res
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			res = append(res, p)
		}
	}
	return res
}

// opOutput builds combined text output from stdout and a possible git error.
func opOutput(stdout []byte, err error) string {
	s := strings.TrimSpace(string(stdout))
	var ge *Error
	if errors.As(err, &ge) {
		if e := strings.TrimSpace(ge.Stderr); e != "" {
			if s != "" {
				s += "\n"
			}
			s += e
		}
	}
	return s
}

// runOp runs a git command that may stop on conflicts.
func (r *Runner) runOp(ctx context.Context, args ...string) (OpResult, error) {
	out, err := r.Run(ctx, nil, args...)
	if err == nil {
		st, _ := r.RepoState(ctx)
		return OpResult{Success: true, InProgress: st != RepoClean, Conflicts: []string{}, Output: opOutput(out, nil)}, nil
	}
	var ge *Error
	if !errors.As(err, &ge) {
		return OpResult{}, err
	}
	st, _ := r.RepoState(ctx)
	inProgress := st != RepoClean
	// A conflicting stash apply leaves conflicts but no state file.
	if c := r.conflictPaths(ctx); len(c) > 0 {
		return OpResult{Success: false, InProgress: inProgress, Conflicts: c, Output: opOutput(out, err)}, nil
	}
	if inProgress {
		return OpResult{Success: false, InProgress: true, Conflicts: []string{}, Output: opOutput(out, err)}, nil
	}
	return OpResult{}, err
}

// Merge merges opts.Branch into the current branch.
func (r *Runner) Merge(ctx context.Context, opts MergeOptions) (OpResult, error) {
	if opts.Branch == "" {
		return OpResult{}, errors.New("branch to merge is empty")
	}
	if strings.HasPrefix(opts.Branch, "-") {
		return OpResult{}, fmt.Errorf("invalid branch %q", opts.Branch)
	}
	args := []string{"merge"}
	if opts.NoFF {
		args = append(args, "--no-ff")
	}
	switch opts.Strategy {
	case "":
	case "resolve", "recursive", "octopus", "ours", "subtree", "ort":
		args = append(args, "--strategy="+opts.Strategy)
	default:
		return OpResult{}, fmt.Errorf("unknown merge strategy %q", opts.Strategy)
	}
	if opts.Squash {
		args = append(args, "--squash")
	}
	if opts.NoCommit {
		args = append(args, "--no-commit")
	}
	if opts.AllowUnrelated {
		args = append(args, "--allow-unrelated-histories")
	}
	if opts.Log > 0 {
		args = append(args, fmt.Sprintf("--log=%d", opts.Log))
	}
	if opts.Message != "" {
		args = append(args, "-m", opts.Message)
	} else {
		args = append(args, "--no-edit")
	}
	args = append(args, opts.Branch)
	return r.runOp(ctx, args...)
}

func (r *Runner) Rebase(ctx context.Context, onto string) (OpResult, error) {
	if onto == "" {
		return OpResult{}, errors.New("rebase target is empty")
	}
	return r.runOp(ctx, "rebase", onto)
}

func (r *Runner) CherryPick(ctx context.Context, hash string) (OpResult, error) {
	if hash == "" {
		return OpResult{}, errors.New("commit is empty")
	}
	return r.runOp(ctx, "cherry-pick", hash)
}

func (r *Runner) Revert(ctx context.Context, hash string) (OpResult, error) {
	if hash == "" {
		return OpResult{}, errors.New("commit is empty")
	}
	return r.runOp(ctx, "revert", "--no-edit", hash)
}

func opCommand(state RepoState) (string, error) {
	switch state {
	case RepoMerging:
		return "merge", nil
	case RepoRebasing:
		return "rebase", nil
	case RepoCherryPick:
		return "cherry-pick", nil
	case RepoReverting:
		return "revert", nil
	}
	return "", errors.New("no merge, rebase, cherry-pick or revert is in progress")
}

// ContinueOperation continues the operation in progress once conflicts are resolved.
func (r *Runner) ContinueOperation(ctx context.Context) (OpResult, error) {
	st, err := r.RepoState(ctx)
	if err != nil {
		return OpResult{}, err
	}
	cmd, err := opCommand(st)
	if err != nil {
		return OpResult{}, err
	}
	if c := r.conflictPaths(ctx); len(c) > 0 {
		return OpResult{Success: false, InProgress: true, Conflicts: c, Output: "unresolved conflicts remain"}, nil
	}
	if st == RepoMerging {
		return r.runOp(ctx, "commit", "--no-edit")
	}
	return r.runOp(ctx, cmd, "--continue")
}

// AbortOperation aborts the operation in progress.
func (r *Runner) AbortOperation(ctx context.Context) error {
	st, err := r.RepoState(ctx)
	if err != nil {
		return err
	}
	cmd, err := opCommand(st)
	if err != nil {
		return err
	}
	_, err = r.Run(ctx, nil, cmd, "--abort")
	return err
}

// SkipOperation skips the current commit of a rebase / cherry-pick / revert.
func (r *Runner) SkipOperation(ctx context.Context) (OpResult, error) {
	st, err := r.RepoState(ctx)
	if err != nil {
		return OpResult{}, err
	}
	cmd, err := opCommand(st)
	if err != nil {
		return OpResult{}, err
	}
	if st == RepoMerging {
		return OpResult{}, errors.New("a merge cannot be skipped; abort it instead")
	}
	return r.runOp(ctx, cmd, "--skip")
}

// ResetTo resets HEAD to hash; mode is soft, mixed or hard.
func (r *Runner) ResetTo(ctx context.Context, hash, mode string) error {
	switch mode {
	case "soft", "mixed", "hard":
	default:
		return fmt.Errorf("invalid reset mode %q", mode)
	}
	if hash == "" {
		return errors.New("commit is empty")
	}
	_, err := r.Run(ctx, nil, "reset", "--"+mode, hash, "--")
	return err
}
